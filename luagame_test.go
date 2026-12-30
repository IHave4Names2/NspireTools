package main

import (
	"bytes"
	"image"
	_ "image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMakeLua turns every .lua and .tns in a folder into programs for runner/sim: LUA=/tmp/lg go test -run MakeLua
func TestMakeLua(t *testing.T) {
	dir := os.Getenv("LUA")
	if dir == "" {
		t.Skip()
	}
	l, _ := os.ReadDir(dir)
	for _, e := range l {
		if x := filepath.Ext(e.Name()); x == ".lua" || x == ".tns" {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			g, err := luaFile(e.Name(), b)
			if err != nil {
				t.Error(e.Name(), err)
				continue
			}
			pics, _ := filepath.Glob(filepath.Join(dir, "IMG", "*.png"))
			for _, p := range pics {
				if f, err := os.Open(p); err == nil {
					m, _, _ := image.Decode(f)
					f.Close()
					b := m.Bounds()
					g.images = append(g.images, tnsPart{strings.TrimSuffix(filepath.Base(p), ".png"), lua1555(b.Dx(), b.Dy(), func(x, y int) (uint16, bool) {
						r, gr, bl, a := m.At(b.Min.X+x, b.Min.Y+y).RGBA()
						return uint16(r>>11<<11 | gr>>10<<5 | bl>>11), a > 0x7FFF
					})})
				}
			}
			t.Log(e.Name(), len(g.script), len(g.images))
			os.WriteFile(filepath.Join(dir, "out", titleOf(e.Name())+x[1:2]+".tns"), buildLuaGame(titleOf(e.Name()), g), 0o644)
		}
	}
}

func TestLuaDoc(t *testing.T) {
	doc := buildTNS("x = '<a&b> ü ]]' -- one\nfunction on.paint(gc) end")
	g, err := luaFrom(doc)
	if err != nil || g.script != "x = '<a&b> ü ]]' -- one\nfunction on.paint(gc) end" {
		t.Fatal(err, g)
	}
	// TI's short form: tags and attributes by number, packed letters, two-byte letters
	x := []byte("TIXC0100-1.0?><prob a=\"1\"><sc:script>")
	x = append(x, 0xA0+4, 0x5A, 0, 0xFC, 0x80, 0x22, 0x64, '=', 0xF1, 0x2F, 14, 1, 12, 1, 'k', 14, 1, 14, 0)
	out, err := tixcExpand(x)
	if want := "<prob a=\"1\"><sc:script>ioü≤=12</sc:script><sc:script>k</sc:script></prob>"; err != nil || string(out) != want {
		t.Fatalf("%v %s", err, out)
	}
	// damaged files never bring the app down
	r := rand.New(rand.NewSource(5))
	for i := 0; i < 3000; i++ {
		b := append([]byte{}, doc...)
		for k := 0; k < 1+i%4; k++ {
			b[r.Intn(len(b))] = byte(r.Int())
		}
		luaFrom(b[:len(b)-r.Intn(2)*r.Intn(200)])
		y := append([]byte{}, x...)
		y[14+r.Intn(len(y)-14)] = byte(r.Int())
		tixcExpand(y[:len(y)-r.Intn(9)])
	}
	img := luaImages("AACAADa.jAABZ", []tnsPart{{"a.j", append(append([]byte("BM"), make([]byte, 60)...), 0)}})
	if img != nil {
		t.Fatal(img)
	}
	if w := luaWarnings(&luaGame{script: "-- physics.x\nrequire 'physics'\nimage.new(_R.IMG.a)"}); len(w) != 2 {
		t.Fatal(w)
	}
}

func TestLuaConvert(t *testing.T) {
	dir := t.TempDir()
	in := func(n string) string { return filepath.Join(dir, n) }
	doc := buildTNS("function on.paint(gc) end")
	os.WriteFile(in("Snake.tns"), doc, 0o644)
	os.WriteFile(in("Snake.lua"), []byte(exampleLua), 0o644)
	os.WriteFile(in("Bad.lua"), []byte("x = = 1"), 0o644)
	a, _ := testApp(960, 540)
	for _, n := range []string{"Snake.tns", "Snake.lua", "Bad.lua"} {
		a.addFile(in(n))
	}
	if len(a.files) != 3 || a.page != 0 {
		t.Fatal(a.files, a.page)
	}
	a.use("convert")
	a.handle(input{})
	b, err := os.ReadFile(in("Snake (Ndless).tns"))
	b2, _ := os.ReadFile(in("Snake 2 (Ndless).tns"))
	if err != nil || nativeName(b) != "Snake" || !isNative(b2) || len(a.shell.games) != 2 || !strings.Contains(a.log.String(), "Bad.lua: line 1") {
		t.Fatal(err, a.log.String())
	}
	if now, _ := os.ReadFile(in("Snake.tns")); !bytes.Equal(now, doc) {
		t.Fatal("the original was changed")
	}
	// dropped on the Shell page
	os.WriteFile(in("Pac.tns"), doc, 0o644)
	a.setPage(3)
	a.addFile(in("Pac.tns"))
	if g := a.shell.current(); g == nil || g.lab.title != "Pac" || !strings.HasSuffix(g.path, "Pac (Ndless).tns") || a.shell.msg.kind != 1 {
		t.Fatal(a.shell.msg)
	}
	// the Write page
	a.setPage(1)
	a.use("lang1")
	a.use("luashell")
	a.outDir = dir
	a.name.set("Ball")
	a.use("compile")
	a.handle(input{})
	if b, _ := os.ReadFile(in("Ball.tns")); !isNative(b) {
		t.Fatal(a.msgs.String())
	}
	if s := os.Getenv("SHOTS"); s != "" {
		a.png(filepath.Join(s, "lua1.png"), 2)
		a.setPage(0)
		a.handle(input{})
		a.png(filepath.Join(s, "lua0.png"), 2)
	}
}
