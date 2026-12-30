package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestZehn(t *testing.T) {
	code := append([]byte{0xC9, 0x30, 0x05, 'T', 'e', 's', 't', 0}, make([]byte, 40)...)
	if s, sh, d := asmStart(code); s != 1 || sh != 1 || d != "Test" {
		t.Fatal(s, sh, d)
	}
	mos := append(append([]byte{0xC9, 1}, make([]byte, 30)...), 'H', 'i', 0, 0x3E)
	if s, sh, _ := asmStart(mos); s != 35 || sh != 2 {
		t.Fatal(s, sh)
	}
	g := gameData("TEST", code, nil)
	b := buildZehn(playerBin, "TEST", g)
	le := binary.LittleEndian
	h := func(i int) int { return int(le.Uint32(b[4*i:])) }
	if h(2) != len(b) || h(2) > h(6) || h(5)%4 != 0 || !nativeByUs(b) {
		t.Fatal("bad header")
	}
	at := 32 + 4*h(3) + 4*h(4) + h(5)
	z, err := zlib.NewReader(bytes.NewReader(b[at:]))
	if err != nil {
		t.Fatal(err)
	}
	img, _ := io.ReadAll(z)
	if len(img) != h(6)-at || !bytes.HasSuffix(img, g) {
		t.Fatal("bad image")
	}
	for _, v := range [][]byte{{0xEF, 0x69, 0, 0}, {0xE7, 0x39, 0, 0}} {
		if _, why := asmCode(v); why == "" {
			t.Fatal("should be refused")
		}
	}
	if c, why := asmCode(assemble("AsmPrgm\nEF4045\nC9\nEnd")); why != "" || !bytes.Equal(c, []byte{0xEF, 0x40, 0x45, 0xC9}) {
		t.Fatal(why, c)
	}
}

func TestCE(t *testing.T) {
	libs, err := parseTIFile(clibsGroup, "clibs.8xg")
	if err != nil || len(libs) < 10 {
		t.Fatal(err, len(libs))
	}
	mk := func(name string, b ...byte) TIVar {
		v := TIVar{Type: 0x15, Name: name, Data: append([]byte{byte(len(b)), byte(len(b) >> 8)}, b...), File: "x.8xv"}
		copy(v.Raw[:], name)
		return v
	}
	var graphx TIVar
	for _, v := range libs {
		if v.Name == "GRAPHX" {
			graphx = v
		}
	}
	g := progBody(graphx)
	old, new := mk("GRAPHX", g[0], g[1], 1), mk("GRAPHX", g[0], g[1], 255)
	find := func(vs []TIVar) (n int, last TIVar) {
		for _, v := range vs {
			if v.Name == "GRAPHX" {
				n, last = n+1, v
			}
		}
		return
	}
	if n, v := find(ceFiles([]TIVar{old, mk("LEVELS", 1, 2)})); n != 1 || len(v.Data) != len(graphx.Data) {
		t.Fatal("an old library replaced the bundled one")
	}
	if n, v := find(ceFiles([]TIVar{new})); n != 1 || len(v.Data) != 5 {
		t.Fatal("a newer library was ignored")
	}
	p := TIVar{Type: 6, Name: "GAME", Data: []byte{4, 0, 0xEF, 0x7B, 0xC9, 0}}
	copy(p.Raw[:], "GAME")
	code, why := asmCode(progBody(p))
	if why != "" || !isCE(progBody(p)) {
		t.Fatal(why)
	}
	d := ceData(p, code, ceFiles(nil))
	if string(d[:4]) != "TICE" || d[28] != byte(1+len(ceFiles(nil))) || !bytes.Equal(d[30:46], []byte{6, 'G', 'A', 'M', 'E', 0, 0, 0, 0, 4, 0, 0, 0xEF, 0x7B, 0xC9, 0}) {
		t.Fatal(d[:46])
	}
	a, b := asmGame{TIVar{Name: "A"}, []byte("..LEVELS..")}, asmGame{TIVar{Name: "B"}, []byte("....")}
	data := []TIVar{mk("LEVELS", 1), mk("OTHER", 2)}
	if x, y := filesFor(a, []asmGame{a, b}, data), filesFor(b, []asmGame{a, b}, data); len(x) != 2 || len(y) != 1 || y[0].Name != "OTHER" {
		t.Fatal(x, y)
	}
}
