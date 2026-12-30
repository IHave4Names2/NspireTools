package main

// Opens a file of the calculator in the editor and puts it back in its place.

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// farFile is the file on the Write page while it belongs to the calculator.
type farFile struct {
	path string // on the calculator
	raw  []byte // as it was read
	was  calcFile
	piece
}

// piece is a text inside a file that can be changed.
type piece struct {
	name string
	lang language
	text string
	put  func(text string) ([]byte, error) // the whole file with the new text
}

// piecesOf finds what can be edited, or says why nothing can.
func piecesOf(name string, b []byte) ([]piece, error) {
	if isShell(b) {
		return nil, errors.New("this is the shell. Code on the Shell page opens its program")
	}
	if isNative(b) {
		return nil, errors.New("this is a finished program, which cannot be turned back into code. Label can give it a picture. If you have its source, open that and compile it again")
	}
	if !bytes.HasPrefix(b, []byte("*TIMLP")) {
		if len(b) > 2<<20 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return nil, errors.New("this file is not text. It is probably data of a program")
		}
		crlf := bytes.Contains(b, []byte("\r\n"))
		return []piece{{name, langText, strings.ReplaceAll(string(b), "\r\n", "\n"), func(t string) ([]byte, error) {
			if crlf {
				t = strings.ReplaceAll(t, "\n", "\r\n")
			}
			return []byte(t), nil
		}}}, nil
	}
	parts, err := tnsParts(b)
	if err != nil {
		return nil, err
	}
	var out []piece
	for _, p := range parts {
		if p.name == "Document.xml" && lockRe.Match(p.data) {
			return nil, errors.New("this document is protected with a password")
		}
		if strings.EqualFold(filepath.Ext(p.name), ".py") && utf8.Valid(p.data) {
			part := p.name
			out = append(out, piece{part, langText, strings.ReplaceAll(string(p.data), "\r\n", "\n"), func(t string) ([]byte, error) { return tnsSwap(b, part, []byte(t)) }})
		}
	}
	if g, err := luaFrom(b); err == nil {
		out = append(out, piece{"Lua program", langLua, g.script, func(t string) ([]byte, error) { return luaSwap(b, t) }})
	} else if err != errNoLua && len(out) == 0 {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("this document has no Lua or Python program. Pages such as Notes, Calculator and Graphs can only be edited on the calculator or in TI's software")
	}
	return out, nil
}

/* ---- changing one part of a document; every other part keeps its bytes ---- */

type tnsEntry struct {
	at, from, size int // the local header, the packed data
	central        int
	method         uint16
	name           string
}

// tnsRebuild gives the document with the packed data of one part exchanged.
func tnsRebuild(b []byte, part string, change func(e tnsEntry, packed []byte) (fresh []byte, crc, size uint32, err error)) ([]byte, error) {
	if _, err := tnsParts(b); err != nil { // checks every position used below
		return nil, err
	}
	le := binary.LittleEndian
	end := bytes.LastIndex(b, []byte("TIPD"))
	n, dir := int(le.Uint16(b[end+10:])), int(le.Uint32(b[end+16:]))
	central := append([]byte{}, b[dir:end]...)
	var list []tnsEntry
	for i, at := 0, 0; i < n; i++ {
		h := central[at:]
		e := tnsEntry{at: int(le.Uint32(h[42:])), central: at, method: le.Uint16(h[10:]), size: int(le.Uint32(h[20:]))}
		nl := int(le.Uint16(h[28:]))
		e.name = string(h[46 : 46+nl])
		sig := 4
		if e.at == 0 {
			sig = 10
		}
		if le.Uint16(b[e.at+sig+2:])&8 != 0 {
			return nil, errDoc
		}
		e.from = e.at + sig + 26 + int(le.Uint16(b[e.at+sig+22:])) + int(le.Uint16(b[e.at+sig+24:]))
		list = append(list, e)
		at += 46 + nl + int(le.Uint16(h[30:])) + int(le.Uint16(h[32:]))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at < list[j].at })
	var out []byte
	done := false
	for i, e := range list {
		stop := dir
		if i+1 < len(list) {
			stop = list[i+1].at
		}
		if e.from+e.size > stop || i == 0 && e.at != 0 {
			return nil, errDoc
		}
		le.PutUint32(central[e.central+42:], uint32(len(out)))
		if e.name != part || done {
			out = append(out, b[e.at:stop]...)
			continue
		}
		fresh, crc, size, err := change(e, b[e.from:e.from+e.size])
		if err != nil {
			return nil, err
		}
		head := append([]byte{}, b[e.at:e.from]...)
		sig := 4
		if e.at == 0 {
			sig = 10
		}
		for _, p := range [][]byte{head[sig+10:], central[e.central+16:]} {
			le.PutUint32(p, crc)
			le.PutUint32(p[4:], uint32(len(fresh)))
			le.PutUint32(p[8:], size)
		}
		out = append(append(append(out, head...), fresh...), b[e.from+e.size:stop]...)
		done = true
	}
	if !done {
		return nil, errDoc
	}
	tail := append([]byte{}, b[end:]...)
	le.PutUint32(tail[16:], uint32(len(out)))
	return append(append(out, central...), tail...), nil
}

func pack(b []byte) []byte {
	var z bytes.Buffer
	w, _ := flate.NewWriter(&z, flate.BestCompression)
	w.Write(b)
	w.Close()
	return z.Bytes()
}

// tnsSwap exchanges a file inside a document.
func tnsSwap(b []byte, part string, data []byte) ([]byte, error) {
	out, err := tnsRebuild(b, part, func(e tnsEntry, _ []byte) ([]byte, uint32, uint32, error) {
		crc, n := crc32.ChecksumIEEE(data), uint32(len(data))
		switch e.method {
		case 0:
			return data, crc, n, nil
		case 8:
			return pack(data), crc, n, nil
		}
		return nil, 0, 0, errDoc
	})
	if err != nil {
		return nil, err
	}
	return out, sameBut(b, out, part, data)
}

// sameBut makes sure that a changed document still opens and that nothing but the one part is different.
func sameBut(old, fresh []byte, part string, data []byte) error {
	p, e1 := tnsParts(old)
	q, e2 := tnsParts(fresh)
	if e1 != nil || e2 != nil || len(p) != len(q) {
		return errBack
	}
	for i := range p {
		want := p[i].data
		if p[i].name == part {
			want = data
		}
		if p[i].name != q[i].name || !bytes.Equal(q[i].data, want) {
			return errBack
		}
	}
	return nil
}

var errBack = errors.New("this document is built in a way that the app cannot put the program back into. Use Save to PC to keep your work")

// luaSwap exchanges the Lua program of a document. The rest of its page is not touched.
func luaSwap(b []byte, script string) ([]byte, error) {
	g, err := luaFrom(b)
	if err != nil {
		return nil, err
	}
	parts, _ := tnsParts(b)
	part, page := "", []byte(nil)
	for _, p := range parts {
		if strings.HasPrefix(p.name, "Problem") && strings.HasSuffix(p.name, ".xml") && bytes.Contains(p.data, []byte("<sc:script")) {
			if part != "" || bytes.Count(p.data, []byte("<sc:script")) != 1 {
				return nil, errors.New("this document has several Lua programs. The app can only put back a program that is alone in its document")
			}
			part, page = p.name, p.data
		}
	}
	at := scriptRe.FindSubmatchIndex(page)
	if at == nil {
		return nil, errBack
	}
	inside := "<![CDATA[" + strings.ReplaceAll(script, "]]>", "]]]]><![CDATA[>") + "]]>"
	want := append(append(append([]byte{}, page[:at[2]]...), inside...), page[at[3]:]...)
	out, err := tnsRebuild(b, part, func(e tnsEntry, packed []byte) ([]byte, uint32, uint32, error) {
		none := func() ([]byte, uint32, uint32, error) { return nil, 0, 0, errBack }
		if e.method != 13 || len(packed) < 40 {
			return none()
		}
		crypt, err := tnsStream(packed)
		if err != nil {
			return nil, 0, 0, err
		}
		x, err := inflate(crypt(packed[40:]))
		if err != nil {
			return none()
		}
		// the program sits between its opening tag and a closing mark; the right mark is the one after which everything is as before
		i := bytes.Index(x, []byte("<sc:script"))
		if i < 0 {
			return none()
		}
		k := bytes.IndexByte(x[i:], '>')
		if k < 0 {
			return none()
		}
		start := i + k + 1
		from := start
		if last := bytes.LastIndex(x, []byte("]]>")); last > start { // skip the inside of CDATA, where any byte may be
			from = last + 3
		}
		for try := 0; try < 60; try++ {
			j := bytes.IndexByte(x[from:], 14)
			if j < 0 {
				break
			}
			from += j
			fresh := append(append(append([]byte{}, x[:start]...), inside...), x[from:]...)
			if got, err := tixcExpand(fresh); err == nil && bytes.Equal(got, want) {
				old := binary.LittleEndian.Uint32(b[e.at+map[bool]int{true: 10, false: 4}[e.at == 0]+10:])
				payload := append(append([]byte{}, packed[:40]...), crypt(pack(fresh))...)
				switch old { // there are three customs for the checksum
				case 0:
					return payload, 0, uint32(len(payload)), nil
				case crc32.ChecksumIEEE(packed):
					return payload, crc32.ChecksumIEEE(payload), uint32(len(payload)), nil
				case crc32.ChecksumIEEE(append([]byte(xmlHead), page...)):
					all := append([]byte(xmlHead), want...)
					return payload, crc32.ChecksumIEEE(all), uint32(len(all)), nil
				}
				break
			}
			from++
		}
		return none()
	})
	if err != nil {
		return nil, err
	}
	if err = sameBut(b, out, part, want); err != nil {
		return nil, err
	}
	if h, err := luaFrom(out); err != nil || h.script != script || len(h.images) != len(g.images) {
		return nil, errBack
	}
	return out, nil
}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" ?>` // the short form leaves it out

/* ---- opening and saving ---- */

func (a *app) editPicked() {
	v := &a.calc
	list := a.pickedItems()
	if len(list) != 1 || list[0].dir || v.busy != "" || !v.on {
		return
	}
	it, path, k := list[0], joinCalc(v.path, list[0].name), v.link
	if it.size > 8<<20 {
		v.log.set(note{text: "X  " + it.name + " is too large to edit.", kind: 2})
		return
	}
	a.job("Opening "+it.name, func() func() {
		b, err := k.receive(path, func(at int) { a.step(int64(at), it.size) })
		var list []piece
		if err == nil {
			list, err = piecesOf(it.name, b)
		}
		return func() {
			if isBroken(err) {
				a.dropLink(err)
				return
			}
			if err != nil {
				v.log.set(note{text: it.name + ": " + err.Error() + ".", kind: 3})
				return
			}
			open := func(p piece) {
				a.keepSource(func() { a.openFar(&farFile{path: path, raw: b, was: it, piece: p}) })
			}
			if len(list) == 1 {
				open(list[0])
				return
			}
			var names []string
			for _, p := range list[:min(4, len(list))] {
				names = append(names, p.name)
			}
			a.ask("Which part?", it.name+" has more than one program.", append(names, "Cancel"), func(n int) {
				if n >= 0 && n < len(names) {
					open(list[n])
				}
			})
		}
	})
}

func (a *app) openFar(f *farFile) {
	a.setPage(1)
	a.mine.open, a.sdk.open, a.test.open = false, false, false
	a.lang, a.srcFile, a.far = f.lang, "", f
	a.code.set(f.text)
	a.name.set(titleOf(f.path))
	a.msgs.set(note{text: "Opened " + shownPath(f.path) + " from the calculator. Ctrl+S puts your changes back there.", kind: 4})
	a.focus = "code"
}

// closeFar leaves the calculator's file and goes back to its folder.
func (a *app) closeFar() {
	a.keepSource(func() {
		a.far, a.lang = nil, langC
		a.code.set(*examples[langC])
		a.name.set("game")
		a.msgs.set(note{text: exampleNote, kind: 4})
		a.setPage(2)
	})
}

// saveFar puts the text back into its file on the calculator. The old file stays on this computer.
func (a *app) saveFar(next func()) {
	v, f := &a.calc, a.far
	bad := func(line int, s string) {
		a.msgs.set(note{text: s, kind: 2, line: line})
		a.finished(false, "")
	}
	if !v.on || v.busy != "" {
		if v.busy != "" {
			bad(0, "The app is still busy with the calculator. Save again in a moment.")
		} else {
			bad(0, "Not saved: the calculator is not connected. Plug it in, open the Calculator page, come back and save again. Or use Save to PC.")
		}
		return
	}
	text := a.code.String()
	if f.lang == langLua {
		if e := checkLua(text); e != nil {
			bad(e.line, srcNote{e.line, e.msg, true}.String()+" Nothing was saved.")
			a.code.goTo(e.line)
			a.focus = "code"
			return
		}
	}
	data, err := f.put(text)
	if err != nil {
		bad(0, "Not saved: "+err.Error()+".")
		return
	}
	keep, err := a.backup(f)
	if err != nil {
		bad(0, "Not saved: a copy of the old file could not be kept on this computer.")
		return
	}
	k, dir, name := v.link, upCalc(f.path), f.path[strings.LastIndexByte(f.path, '/')+1:]
	find := func() (calcFile, bool, error) {
		items, err := k.list(dir)
		for _, it := range items {
			if strings.EqualFold(it.name, name) {
				return it, true, err
			}
		}
		return calcFile{}, false, err
	}
	var send func(sure bool)
	send = func(sure bool) {
		a.msgs.set(note{text: "Saving to the calculator..."})
		a.job("Saving "+name, func() func() {
			now, there, err := find()
			other := there && (now.size != f.was.size || now.date != f.was.date)
			if err == nil && (sure || !other) {
				if err = k.send(f.path, data, func(at int) { a.step(int64(at), int64(len(data))) }); err == nil {
					var back []byte
					if back, err = k.receive(f.path, func(int) {}); err == nil && !bytes.Equal(back, data) {
						err = errors.New("what the calculator has now is not what was sent. Save again")
					}
					if err == nil {
						now, _, err = find()
					}
				}
			} else if err == nil {
				return func() {
					a.ask("Replace it?", name+" was changed on the calculator after you opened it here. Saving replaces it with your version.", []string{"Replace", "Cancel"}, func(n int) {
						if n == 0 {
							send(true)
						}
					})
				}
			}
			return func() {
				if err != nil {
					bad(0, "Not saved: "+err.Error()+". The old file is kept in "+keep)
					if isBroken(err) {
						a.dropLink(err)
					}
					return
				}
				f.raw, f.was, f.text = data, now, text
				if again, e := piecesOf(name, data); e == nil {
					for _, p := range again {
						if p.name == f.name {
							f.put = p.put
						}
					}
				}
				if a.far == f && a.code.String() == text {
					a.code.markSaved()
				}
				if v.path == dir { // the list shows its new size
					for i := range v.items {
						if v.items[i].name == now.name {
							v.items[i] = now
						}
					}
				}
				a.msgs.set(note{text: "Saved on the calculator: " + shownPath(f.path), kind: 1}, note{text: "The version before is kept in " + keep})
				a.finished(true, "")
				if next != nil {
					next()
				}
			}
		})
	}
	send(false)
}

func (a *app) backup(f *farFile) (string, error) {
	dir := filepath.Join(filepath.Dir(a.copyDir()), "backups")
	if a.settings == "" {
		dir = filepath.Join(a.copyDir(), "backups")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s %s.tns", safeName(titleOf(f.path)), time.Now().Format("2006-01-02 15.04.05"))
	p := freeName(dir, name)
	return p, os.WriteFile(p, f.raw, 0o644)
}

// farPanel is the right side of the Write page while the file belongs to the calculator.
func (a *app) farPanel(opt rect4) {
	c, l, f := a.c, a.l, a.far
	x, y, w := opt.x+7, opt.y+6, opt.w-14
	bottom := opt.y + opt.h
	c.calculator(x, y, l.front, l.line, l.key)
	for i, t := range wrap(titleOf(f.path), (w-17)/cellW) {
		if i < 2 {
			c.text(x+17, y+i*9, t, l.text)
		}
	}
	y += 21
	c.text(x, y, fit(f.name, w/cellW, false), l.dim)
	y += 13
	if a.button("farpc", rect4{x, y, w, 18}, "Save to PC", "save", true, false) {
		a.do(func() { a.save(true, nil) })
	}
	y += 21
	if a.button("farclose", rect4{x, y, w, 18}, "Close", "clear", true, false) {
		a.do(a.closeFar)
	}
	y += 23
	busy := a.calc.busy != ""
	top := max(y, bottom-6-40)
	big := rect4{x, top, w, max(18, bottom-6-top)}
	if a.button("farsave", big, "Save", "save", !busy, true) {
		a.do(func() { a.saveFar(nil) })
	}
	if a.over(big) {
		a.hint = "Puts your changes into the file on the calculator"
	}
}
