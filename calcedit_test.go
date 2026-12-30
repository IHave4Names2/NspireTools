package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// withFile adds an attachment to a document, the way TI's software stores them.
func withFile(b []byte, name string, data []byte) []byte {
	le := binary.LittleEndian
	end := bytes.LastIndex(b, []byte("TIPD"))
	dir := int(le.Uint32(b[end+16:]))
	z := pack(data)
	m := le.AppendUint16(nil, 20)
	m = append(m, 0, 0, 8, 0, 0, 0, 33, 0)
	m = le.AppendUint32(m, crc32.ChecksumIEEE(data))
	m = le.AppendUint32(m, uint32(len(z)))
	m = le.AppendUint32(m, uint32(len(data)))
	m = le.AppendUint16(m, uint16(len(name)))
	m = append(m, 0, 0)
	out := append([]byte{}, b[:dir]...)
	out = append(append(append(append(out, "PK\x03\x04"...), m...), name...), z...)
	at := len(out)
	out = append(out, b[dir:end]...)
	out = append(append(append(out, "PK\x01\x02\x14\x00"...), m...), make([]byte, 10)...)
	out = append(le.AppendUint32(out, uint32(dir)), name...)
	tail := append([]byte{}, b[end:]...)
	le.PutUint16(tail[8:], 3)
	le.PutUint16(tail[10:], 3)
	le.PutUint32(tail[12:], uint32(len(out)-at))
	le.PutUint32(tail[16:], uint32(at))
	return append(out, tail...)
}

func TestDocEdit(t *testing.T) {
	doc := withFile(buildTNS("x = 1 -- ]]> ü"), "hi.py", []byte("print('a')\n"))
	ps, err := piecesOf("x.tns", doc)
	if err != nil || len(ps) != 2 || ps[0].text != "print('a')\n" || ps[1].text != "x = 1 -- ]]> ü" {
		t.Fatal(err, ps)
	}
	for _, s := range []string{"y = 2\nz = ']]>' .. '\x0e' -- <a&b>", "", strings.Repeat("local a = 1 -- é\n", 9000)} {
		b, err := ps[1].put(s)
		if s == "" { // an empty program cannot be told from none
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if g, _ := luaFrom(b); g.script != s {
			t.Fatal("script")
		}
		if q, _ := piecesOf("x.tns", b); q[0].text != ps[0].text {
			t.Fatal("the other part changed")
		}
		if b, err = ps[0].put(s); err != nil {
			t.Fatal(err)
		}
		if q, _ := piecesOf("x.tns", b); q[0].text != s || q[1].text != ps[1].text {
			t.Fatal("python")
		}
	}
	for _, f := range strings.Fields(os.Getenv("DOCS")) { // real ones
		b, _ := os.ReadFile(f)
		ps, err := piecesOf(f, b)
		t.Log(f, len(ps), err)
		for _, p := range ps {
			n, err := p.put(p.text + "\n-- more")
			q, e := piecesOf(f, n)
			t.Log("  ", p.name, len(p.text), err, e, len(q))
		}
	}
}

func TestCalcEdit(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f, c := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "settings.txt")
	doc := withFile(buildTNS(exampleLua), "extra.bin", []byte{1, 0, 2, 255})
	c.files["/Ball.tns"], c.files["/list.txt.tns"], c.files["/Prog.tns"] = doc, []byte("one\r\ntwo\r\n"), buildZehn(playerBin, "Prog", []byte{1})
	open := func(n string) {
		a.setPage(2)
		a.calm(t)
		a.pickName(t, n)
		a.handle(input{})
		a.use("calcedit")
		a.calm(t)
	}
	open("Ball.tns")
	if a.page != 1 || a.far == nil || a.lang != langLua || a.code.String() != exampleLua || c.reads != 1 {
		t.Fatal(a.page, a.calc.log.String(), c.reads)
	}
	a.code.set("local x = 1\nfunction on.paint(gc) gc:drawString('hi', x, 1) end\n")
	a.handle(input{})
	a.png(filepath.Join(dir, "edit0.png"), 2)
	a.press('S', "") // no Ctrl: nothing
	a.use("farsave")
	a.calm(t)
	a.png(filepath.Join(dir, "edit1.png"), 2)
	g, err := luaFrom(c.files["/Ball.tns"])
	if err != nil || !strings.Contains(g.script, "'hi'") || a.code.changed() {
		t.Fatal(err, a.msgs.String())
	}
	if p, _ := tnsParts(c.files["/Ball.tns"]); len(p) != 3 || !bytes.Equal(p[2].data, []byte{1, 0, 2, 255}) {
		t.Fatal("the rest of the document changed")
	}
	b, _ := filepath.Glob(filepath.Join(filepath.Dir(a.settings), "backups", "Ball *.tns"))
	if len(b) != 1 {
		t.Fatal(b)
	}
	if old, _ := os.ReadFile(b[0]); !bytes.Equal(old, doc) {
		t.Fatal("backup")
	}
	// a mistake is not saved
	now := c.files["/Ball.tns"]
	a.code.set("x = = 2")
	a.use("farsave")
	a.calm(t)
	if !bytes.Equal(c.files["/Ball.tns"], now) || !strings.Contains(a.msgs.String(), "line 1") {
		t.Fatal(a.msgs.String())
	}
	// changed on the calculator meanwhile
	c.files["/Ball.tns"] = buildTNS("other = 1")
	a.code.set("mine = 1")
	a.use("farsave")
	a.calm(t)
	if a.modal == nil {
		t.Fatal("replaced a newer file without asking")
	}
	a.use("modal1")
	a.calm(t)
	if g, _ := luaFrom(c.files["/Ball.tns"]); g.script[:5] != "other" {
		t.Fatal("cancel")
	}
	a.use("farsave")
	a.calm(t)
	a.use("modal0")
	a.calm(t)
	if g, _ := luaFrom(c.files["/Ball.tns"]); g.script != "mine = 1" {
		t.Fatal(a.msgs.String())
	}
	a.use("farclose")
	a.calm(t)
	if a.far != nil || a.page != 2 {
		t.Fatal("close")
	}
	// text keeps its kind of line ends
	open("list.txt.tns")
	if a.lang != langText || a.code.String() != "one\ntwo\n" {
		t.Fatal(a.code.String())
	}
	a.code.set("one\nthree\n")
	f.saveAs = filepath.Join(t.TempDir(), "copy.txt")
	a.use("farpc")
	a.press(keyF5, "")
	a.calm(t)
	if string(c.files["/list.txt.tns"]) != "one\r\nthree\r\n" {
		t.Fatalf("%q %s", c.files["/list.txt.tns"], a.msgs.String())
	}
	if b, _ := os.ReadFile(f.saveAs); string(b) != "one\r\nthree\r\n" {
		t.Fatalf("%q", b)
	}
	a.use("farclose")
	a.calm(t)
	// a finished program only gets an explanation
	open("Prog.tns")
	if a.page != 2 || a.far != nil || !strings.Contains(a.calc.log.String(), "finished program") {
		t.Fatal(a.calc.log.String())
	}
	a.png(filepath.Join(dir, "edit2.png"), 2)
	// without the calculator nothing is lost
	open("list.txt.tns")
	a.code.set("four")
	c.unplug()
	a.use("farsave")
	a.calm(t)
	time.Sleep(3 * time.Millisecond)
	if a.code.String() != "four" || a.msgs.notes[0].kind != 2 {
		t.Fatal(a.msgs.String())
	}
	if len(c.faults) > 0 {
		t.Fatal(c.faults)
	}
}
