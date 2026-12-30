package main

// Lua games as Ndless programs: reads the program out of a TI-Nspire document (or takes a .lua file) and packs it with the
// player in runner/lua. The layout of documents follows docs/tns-format.md of nspire-driver (MattFor, MIT License).

import (
	"bytes"
	"compress/flate"
	"crypto/des"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed runner/luaplayer.bin
var luaPlayerBin []byte

// The first 40 bytes of a part of a document hold its own keys, packed with this one. The public source does not have it:
// without it the app opens documents made with Luna or with this app, which all begin alike, and says so for others.
// A file of your own, headerkey_local.go, can set it in an init function. Git leaves that file out.
var tnsHeaderKey []byte

type tnsPart struct {
	name string
	data []byte
}

var (
	errDoc = errors.New("the document is damaged or of a kind this app does not know")
	errKey = errors.New("this document was saved by TI's own software, which this version of the app cannot open. Use the game's .lua file instead")
)

// tnsParts takes a document apart. Its shape is a ZIP file with two signatures of TI.
func tnsParts(b []byte) ([]tnsPart, error) {
	le := binary.LittleEndian
	end := bytes.LastIndex(b, []byte("TIPD"))
	if !bytes.HasPrefix(b, []byte("*TIMLP")) || end < 0 || end+22 > len(b) {
		return nil, errDoc
	}
	n, at := int(le.Uint16(b[end+10:])), int(le.Uint32(b[end+16:]))
	var out []tnsPart
	total := 0
	for i := 0; i < n && i < 2000; i++ {
		if at < 0 || at+46 > len(b) || string(b[at:at+4]) != "PK\x01\x02" {
			return nil, errDoc
		}
		h := b[at:]
		method, size, nl := le.Uint16(h[10:]), int(le.Uint32(h[20:])), int(le.Uint16(h[28:]))
		skip, from := int(le.Uint16(h[30:]))+int(le.Uint16(h[32:])), int(le.Uint32(h[42:]))
		if at+46+nl > len(b) {
			return nil, errDoc
		}
		name := string(h[46 : 46+nl])
		at += 46 + nl + skip
		sig := 4
		if from == 0 {
			sig = 10
		}
		if from < 0 || from+sig+26 > len(b) {
			return nil, errDoc
		}
		from += sig + 26 + int(le.Uint16(b[from+sig+22:])) + int(le.Uint16(b[from+sig+24:]))
		if size < 0 || from+size > len(b) {
			return nil, errDoc
		}
		d := b[from : from+size]
		var err error
		switch method {
		case 0:
		case 8:
			d, err = io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(d)), 32<<20))
		case 13:
			d, err = tnsOpen(d)
		default:
			err = errDoc
		}
		if err == errKey {
			return nil, err
		}
		if total += len(d); err != nil || total > 64<<20 {
			return nil, errDoc
		}
		out = append(out, tnsPart{name, d})
	}
	return out, nil
}

// tnsOpen decrypts, unpacks and expands one XML part.
func tnsOpen(d []byte) ([]byte, error) {
	if len(d) < 40 {
		return nil, errDoc
	}
	if tnsHeaderKey == nil && bytes.Equal(d[:40], tnsDefaultDocument[:40]) {
		return nil, nil // the settings every document of Luna has; nothing in them matters here
	}
	crypt, err := tnsStream(d)
	if err != nil {
		return nil, err
	}
	x, err := inflate(crypt(d[40:]))
	if err != nil {
		return nil, errDoc
	}
	return tixcExpand(x)
}

func inflate(b []byte) ([]byte, error) {
	return io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(b)), 32<<20))
}

// tnsStream reads the first 40 bytes of a part. What it returns both locks and unlocks the rest.
func tnsStream(d []byte) (func([]byte) []byte, error) {
	if bytes.Equal(d[:40], tnsCryptHeader) {
		return tnsCrypt, nil
	}
	if tnsHeaderKey == nil {
		return nil, errKey
	}
	outer, _ := des.NewTripleDESCipher(tnsHeaderKey)
	var h [40]byte
	for i := 0; i < 40; i += 8 {
		outer.Decrypt(h[i:], d[i:i+8])
	}
	le := binary.LittleEndian
	period, seed := le.Uint32(h[8:]), le.Uint32(h[12:])
	if string(h[:8]) != "TIEN0100" || period == 0 || period > 1<<20 {
		return nil, errDoc
	}
	key := make([]byte, 24)
	for k := 0; k < 3; k++ {
		v := uint64(0)
		for _, c := range h[16+7*k : 23+7*k] {
			v = v<<8 | uint64(c)
		}
		for i := 7; i >= 0; i-- {
			key[8*k+i] = byte(v&127) << 1
			v >>= 7
		}
	}
	c, err := des.NewTripleDESCipher(key)
	if err != nil {
		return nil, errDoc
	}
	return func(in []byte) []byte {
		body := append([]byte{}, in...)
		var iv, ks [8]byte
		for i := 0; i < len(body); i += 8 {
			le.PutUint32(iv[4:], seed+uint32(i/8)%period)
			c.Encrypt(ks[:], iv[:])
			for j := i; j < i+8 && j < len(body); j++ {
				body[j] ^= ks[j-i]
			}
		}
		return body
	}, nil
}

const tixcLetters = " etaionsrh\x00lcdu\x00" + "mfpgybwvkxqjz,.'"

var tixcMath = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "", "−", ",", ".", "\uF000", "", "x", ";", " ", "(", ")", "{", "}", "[", "]", "^", "+", "-", "/", "*", "))", "]["}

// tixcExpand turns TI's short form of XML back into plain XML.
func tixcExpand(b []byte) (out []byte, err error) {
	defer func() {
		if recover() != nil { // ran past the end
			out, err = nil, errDoc
		}
	}()
	i := bytes.Index(b[:min(len(b), 40)], []byte("?>"))
	if !bytes.HasPrefix(b, []byte("TIXC0100-")) || i < 0 {
		return nil, errDoc
	}
	i += 2
	var tags, attrs []string
	text := func() { // one character or packed run
		c := b[i]
		switch {
		case c < 8:
			out = utf8.AppendRune(out, rune(c)<<8|rune(b[i+1]))
			i += 2
		case c == 8:
			out = utf8.AppendRune(out, rune(b[i+1])<<16|rune(b[i+2])<<8|rune(b[i+3]))
			i += 4
		case c >= 0x80 && c < 0x90:
			n := int(c&15) + 1
			for i++; n > 0; n-- {
				out = utf8.AppendRune(out, rune(b[i])<<8|rune(b[i+1]))
				i += 2
			}
		case c >= 0xA0 && c < 0xB0 || c >= 0xF0:
			end, shift := byte(10), byte(15)
			if c >= 0xF0 {
				end, shift = 15, 10
			}
			up, code, high := false, c&15, false
			for {
				if up || code != end && code != shift {
					n := int(code)
					if up {
						n += 16
					}
					if up = false; c >= 0xF0 {
						out = append(out, tixcMath[n]...)
					} else {
						out = append(out, tixcLetters[n])
					}
				} else if code == shift {
					up = true
				} else {
					break
				}
				if high {
					code, high = b[i]&15, false
				} else {
					i++
					code, high = b[i]>>4, true
				}
			}
			i++
		case c == 9 || c == 10 || c == 13 || c >= 32 && c < 127:
			out = append(out, c)
			i++
		default:
			panic("reserved")
		}
	}
	for i < len(b) {
		c := b[i]
		open := false
		switch {
		case bytes.HasPrefix(b[i:], []byte("<![CDATA[")):
			n := bytes.Index(b[i:], []byte("]]>")) + 3
			if n < 3 {
				return nil, errDoc
			}
			out = append(out, b[i:i+n]...)
			i += n
		case c == '<' && b[i+1] == '/':
			n := bytes.IndexByte(b[i:], '>') + 1
			out = append(out, b[i:i+n]...)
			i += max(n, 1)
		case c == '<':
			j := i + 1
			for b[j] != 14 && b[j] != 15 && b[j] != ' ' && b[j] != '/' && b[j] != '>' {
				j++
			}
			if len(tags) < 256 {
				tags = append(tags, string(b[i+1:j]))
			}
			out = append(out, b[i:j]...)
			i, open = j, true
		case c == 12:
			out = append(append(out, '<'), tags[b[i+1]]...)
			if i += 2; i < len(b) && (b[i] == ' ' || b[i] == 15 || b[i] == '/' && b[i+1] == '>') {
				open = true
			} else {
				out = append(out, '>')
			}
		case c == 14:
			out = append(append(append(out, "</"...), tags[b[i+1]]...), '>')
			i += 2
		default:
			text()
		}
		for open {
			switch c := b[i]; {
			case c == ' ' || c == 15:
				out = append(out, ' ')
				if c == 15 {
					out = append(append(out, attrs[b[i+1]]...), '=', '"')
					i += 2
				} else {
					n := bytes.IndexByte(b[i:], '"')
					a := string(b[i+1 : i+n-1])
					if len(attrs) < 256 {
						attrs = append(attrs, a)
					}
					out = append(append(out, a...), '=', '"')
					i += n + 1
				}
				for b[i] != '"' {
					text()
				}
				out = append(out, '"')
				i++
			case c == '>':
				out = append(out, '>')
				i++
				open = false
			case c == '/' && b[i+1] == '>':
				out = append(out, "/>"...)
				i += 2
				open = false
			case c == 14: // <name> directly closed
				out = append(out, '>')
				open = false
			default:
				return nil, errDoc
			}
		}
	}
	return out, nil
}

type luaGame struct {
	script string
	images []tnsPart
	basic  bool // made by this app from TI-BASIC
}

var (
	wdgtRe   = regexp.MustCompile(`(?s)<wdgt[^>]*TI\.ScriptApp.*?</wdgt>`)
	scriptRe = regexp.MustCompile(`(?s)<sc:script[^>]*>(.*?)</sc:script>`)
	cryRe    = regexp.MustCompile(`<sc:cry>\s*([^<]*?)\s*</sc:cry>`)
	lockRe   = regexp.MustCompile(`(?i)<[\w:]*(passw|pwd)[^>]*>\s*[^<\s]`)
	resRe    = regexp.MustCompile(`(?s)<sc:mde name="_RES"[^>]*>([^<]*)</sc:mde>`)
	errNoLua = errors.New("there is no Lua program in this document")
)

// luaFrom finds the Lua program of a document. Protected ones stay closed.
func luaFrom(b []byte) (*luaGame, error) {
	if hasLabel(b) {
		b = b[:len(b)-labelTail]
	}
	parts, err := tnsParts(b)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		if !strings.HasPrefix(p.name, "Problem") || !strings.HasSuffix(p.name, ".xml") {
			if p.name == "Document.xml" && lockRe.Match(p.data) {
				return nil, errors.New("this document is protected with a password")
			}
			continue
		}
		for _, w := range wdgtRe.FindAllString(string(p.data), -1) {
			if m := cryRe.FindStringSubmatch(w); m != nil && m[1] != "" && m[1] != "0" {
				return nil, errors.New("the maker of this game protected its program, so it cannot be converted")
			}
			m := scriptRe.FindStringSubmatch(w)
			if m == nil {
				continue
			}
			g := &luaGame{script: xmlText(m[1])}
			if strings.TrimSpace(g.script) == "" {
				continue
			}
			if r := resRe.FindStringSubmatch(w); r != nil {
				g.images = luaImages(html.UnescapeString(r[1]), parts)
			}
			return g, nil
		}
	}
	return nil, errNoLua
}

// xmlText gives the characters of an element: escaped text and CDATA mixed.
func xmlText(s string) string {
	var o strings.Builder
	for {
		a, rest, ok := strings.Cut(s, "<![CDATA[")
		o.WriteString(html.UnescapeString(a))
		if !ok {
			return strings.ReplaceAll(strings.ReplaceAll(o.String(), "\r\n", "\n"), "\r", "\n")
		}
		c, after, _ := strings.Cut(rest, "]]>")
		o.WriteString(c)
		s = after
	}
}

// luaImages turns the pictures that belong to a script into the text form image.new takes.
func luaImages(res string, parts []tnsPart) (out []tnsPart) {
	pos := 0
	num := func() int { // three letters A to P, a hexadecimal number
		v := 0
		for i := 0; i < 3; i++ {
			if pos >= len(res) || res[pos] < 'A' || res[pos] > 'P' {
				return -1
			}
			v = v<<4 | int(res[pos]-'A')
			pos++
		}
		return v
	}
	n := num()
	var words []string
	for i := 0; i < n; i++ {
		l := num()
		if l < 0 || pos+l > len(res) {
			return
		}
		words = append(words, res[pos:pos+l])
		pos += l
	}
	for i := 0; i+1 < len(words); i += 2 {
		for _, p := range parts {
			if strings.EqualFold(p.name, words[i]) {
				if s := luaBMP(p.data); s != nil {
					out = append(out, tnsPart{words[i+1], s})
				}
			}
		}
	}
	return
}

func luaBMP(b []byte) []byte {
	le := binary.LittleEndian
	if len(b) < 54 || string(b[:2]) != "BM" || le.Uint16(b[28:]) != 16 {
		return nil
	}
	off, w, h := int(le.Uint32(b[10:])), int(int32(le.Uint32(b[18:]))), int(int32(le.Uint32(b[22:])))
	down := h < 0
	if down {
		h = -h
	}
	if w < 1 || h < 1 || w > 4096 || h > 4096 || off < 54 || off > len(b) {
		return nil
	}
	row, alpha := (w*2+3)&^3, -1
	if len(b)-off < row*h {
		row = w * 2
	}
	if len(b)-off < row*h {
		return nil
	}
	if le.Uint32(b[30:]) == 0x00010007 && len(b)-off >= row*h+w*h {
		alpha = off + row*h
	}
	return lua1555(w, h, func(x, y int) (uint16, bool) {
		if !down {
			y = h - 1 - y
		}
		v := le.Uint16(b[off+y*row+2*x:])
		return v, alpha < 0 || b[alpha+y*w+x] >= 128
	})
}

func lua1555(w, h int, at func(x, y int) (uint16, bool)) []byte {
	le := binary.LittleEndian
	o := le.AppendUint32(le.AppendUint32(nil, uint32(w)), uint32(h))
	o = append(o, 0, 0, 0, 0)
	o = le.AppendUint32(o, uint32(w*2))
	o = append(o, 16, 0, 1, 0)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c, on := at(x, y)
			v := c>>1&0x7FE0 | c&31
			if on {
				v |= 0x8000
			}
			o = le.AppendUint16(o, v)
		}
	}
	return o
}

// buildLuaGame packs a Lua program with the player.
func buildLuaGame(title string, g *luaGame) []byte {
	le := binary.LittleEndian
	b := make([]byte, 32)
	copy(b[:31], asciiOnly(title))
	b = append(b, "NLUA"...)
	b = le.AppendUint32(b, uint32(len(g.script)))
	b = append(b, g.script...)
	b = le.AppendUint32(b, uint32(len(g.images)))
	for _, p := range g.images {
		b = le.AppendUint32(b, uint32(len(p.name)))
		b = le.AppendUint32(b, uint32(len(p.data)))
		b = append(append(b, p.name...), p.data...)
	}
	return buildZehnBy(luaPlayerBin, title, "TI2TNS", b)
}

// luaFile reads a .lua file or a document and checks the program.
func luaFile(path string, b []byte) (*luaGame, error) {
	var g *luaGame
	if strings.EqualFold(filepath.Ext(path), ".tns") {
		var err error
		if g, err = luaFrom(b); err != nil {
			return nil, err
		}
	} else {
		g = &luaGame{script: strings.TrimPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\ufeff")}
	}
	if e := checkLua(g.script); e != nil {
		return nil, fmt.Errorf("line %d: %s", e.line, e.msg)
	}
	return g, nil
}

const ndlessMark = " (Ndless)" // what the names of converted Lua games end with

// luaToNative makes the program for Ndless out of a .lua file or a document, with remarks on what may go wrong.
func luaToNative(path string, b []byte) (out []byte, title string, warns []string, err error) {
	g, err := luaFile(path, b)
	if err != nil {
		return nil, "", nil, err
	}
	title = strings.TrimSpace(titleOf(path))
	return buildLuaGame(title, g), title, luaWarnings(g), nil
}

var luaMissing = []struct {
	re  *regexp.Regexp
	msg string
}{
	{regexp.MustCompile(`\bphysics\s*\.|require\s*\(?\s*["']physics`), "it uses TI's physics library, which is not built in"},
	{regexp.MustCompile(`\bD2Editor\b`), "it uses TI's text boxes, which are not built in"},
	{regexp.MustCompile(`\bble\s*\.|\basi\s*\.`), "it talks to other devices, which does not work"},
}

func luaWarnings(g *luaGame) (out []string) {
	code := luaCode(g.script)
	for _, m := range luaMissing {
		if m.re.MatchString(code) {
			out = append(out, m.msg)
		}
	}
	if len(g.images) == 0 && regexp.MustCompile(`\b_R\s*\.`).MatchString(code) {
		out = append(out, "its pictures are not in this file. Convert the finished .tns of the game instead")
	}
	return
}

// luaCode is the program without its notes, so that words in them do not count. Good enough for the remarks above.
func luaCode(s string) string {
	return regexp.MustCompile(`(?s)--\[\[.*?\]\]|--[^\n]*`).ReplaceAllString(s, " ")
}
