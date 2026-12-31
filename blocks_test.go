package main

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func countBlocks(l []*block) (n, raw int) {
	for _, b := range l {
		n++
		if b.k.id == "raw" {
			raw++
		}
		a, r := countBlocks(b.body)
		c, q := countBlocks(b.other)
		n, raw = n+a+c, raw+r+q
	}
	return
}

func TestBlocksRead(t *testing.T) {
	fs, _ := filepath.Glob("examples/*.c")
	more, _ := filepath.Glob(os.Getenv("CFILES"))
	for _, f := range append(fs, more...) {
		b, _ := os.ReadFile(f)
		text := strings.ReplaceAll(string(b), "\t", "    ")
		l := readBlocks(text)
		if l == nil {
			t.Errorf("%s cannot be read", f)
			continue
		}
		n, raw := countBlocks(l)
		out := writeBlocks(l)
		again := readBlocks(out)
		if again == nil || writeBlocks(again) != out {
			t.Errorf("%s changes when it is read again", f)
		}
		t.Log(f, n, "blocks,", raw, "with C text")
		// the same program: the same code for the calculator
		a, _ := compileSource(langC, "x", string(b), filepath.Dir(f))
		c, m := compileSource(langC, "x", out, filepath.Dir(f))
		if a != nil && string(a) != string(c) {
			t.Errorf("%s compiles to something else: %v", f, m)
		}
	}
	for _, s := range []string{"int main() {", "int main() { if (x { } }", "}", "int main() { \"abc }", "/* no end", "int main() { else x = 1; }"} {
		if readBlocks(s) != nil {
			t.Error("read", s)
		}
	}
	if l := readBlocks(""); l == nil || len(l) != 0 {
		t.Error("empty")
	}
	// every block in the palette is C that compiles, and is recognized again
	src := "unsigned short player[256]; char name[20]; int x, y, score, lives, best;\n"
	for _, k := range blockKinds {
		b := k.fresh()
		if k.top {
			continue
		}
		s := b.code()
		if k.body {
			s += " { x++; "
			if k.id == "forever" {
				s += "break; "
			}
			s += "}"
			if b.els {
				s += " else { x--; }"
			}
		}
		if k.id == "break" || k.id == "continue" {
			s = "while (x) { " + s + " }"
		}
		if k.id == "leave" {
			continue
		}
		if o, m := compileSource(langC, "x", src+"int main() { "+s+" return 0; }", ""); o == nil {
			t.Error(k.label, s, m)
		}
		l := readBlocks("int main() { " + s + " }")
		if l == nil || len(l[0].body) != 1 {
			t.Error("not read", s)
			continue
		}
		got := l[0].body[0]
		if s[:3] == "whi" && k.id != "while" && k.id != "forever" {
			got = got.body[0]
		}
		if got.k != b.k || got.code() != b.code() {
			t.Error(k.label, "became", got.k.label, got.code())
		}
	}
	for _, v := range blockValues {
		s := "int main() { int x = 1, y = 2; x = " + strings.ReplaceAll(v.code, "@", "x") + "; return x + y; }"
		if o, m := compileSource(langC, "x", s, ""); o == nil {
			t.Error(v.code, m)
		}
	}
}

func (a *app) dragTo(x, y, x2, y2 int) {
	a.mx, a.my, a.lastX = x, y, -99
	a.handle(input{moved: true})
	a.handle(input{down: true})
	for i := 1; i <= 4; i++ {
		a.mx, a.my = x+(x2-x)*i/4, y+(y2-y)*i/4
		a.handle(input{moved: true})
	}
}
func (a *app) drop() { a.handle(input{up: true}); a.settle() }

// rowOf gives the middle of the first line of the block with this code, on the screen.
func (a *app) rowOf(t *testing.T, code string) (int, int) {
	t.Helper()
	v := &a.blocks
	for _, s := range v.rows {
		if s.b != nil && s.part == 'h' && s.b.code() == code {
			v.sel, v.see = s.b, true
			a.handle(input{})
			for _, q := range v.rows {
				if q.b == v.sel && q.part == 'h' {
					ox, oy := a.blockOrigin()
					return ox + 8 + len(q.path)*blockStep + 4, oy + q.y - v.top + 8
				}
			}
		}
	}
	t.Fatalf("no block %q in\n%s", code, a.code.String())
	return 0, 0
}

func (a *app) blockOrigin() (int, int) {
	r := a.blocks.area
	return r.x, r.y
}

func (a *app) clickPalette(t *testing.T, cat, code string) (int, int) {
	t.Helper()
	v := &a.blocks
	for i, c := range blockCats {
		if c.name == cat {
			v.cat, v.pTop = i, 0
		}
	}
	a.handle(input{})
	n := 0
	if cat == "Values" {
		for _, k := range blockValues {
			if k.code == code {
				break
			}
			n++
		}
	} else {
		list := blockKinds
		if cat == "Mine" {
			list = v.mine()
		}
		for _, k := range list {
			if k.cat != cat || k.id == "main" && strings.Contains(a.code.String(), "main") {
				continue
			}
			if k.code == code {
				break
			}
			n++
		}
	}
	v.pTop = max(0, n*(blockH+5)-60)
	a.handle(input{})
	_, y := a.blockOrigin()
	return v.area.x - 60, y + 3 + 4*14 + 2 + 5 + n*(blockH+5) - v.pTop + 6
}

func TestBlocksPage(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f := testApp(960, 540)
	a.settings = filepath.Join(t.TempDir(), "set", "settings.txt")
	a.outDir = t.TempDir()
	a.prefs.askUnsaved = false
	a.setPage(1)
	a.handle(input{})
	before := a.code.String()
	a.use("langblocks")
	a.handle(input{})
	if !a.showsBlocks() || a.focus != "blocks" || a.code.String() != before || a.code.changed() || len(a.blocks.rows) < 30 {
		t.Fatal(a.focus, len(a.blocks.rows))
	}
	a.png(filepath.Join(dir, "blocks0.png"), 1)

	// a program from nothing, with the mouse
	a.newProgram()
	a.code.set("")
	a.handle(input{})
	want := func(s string) {
		t.Helper()
		if got := a.code.String(); got != s {
			t.Fatalf("got\n%s\nwant\n%s", got, s)
		}
	}
	a.click(a.clickPalette(t, "Start", "$0 main($1)"))
	want("int main() {\n}")
	a.click(a.clickPalette(t, "Numbers", "int $0 = $1;"))
	want("int main() {\n    int score = 0;\n}")
	a.click(a.clickPalette(t, "Control", "while (true)"))
	a.click(a.clickPalette(t, "Draw", "clear($0);"))
	want("int main() {\n    int score = 0;\n    while (true) {\n        clear(BLACK);\n    }\n}")
	// drag one into place
	x, y := a.clickPalette(t, "Control", "frame($0);")
	x2, y2 := a.rowOf(t, "clear(BLACK);")
	a.dragTo(x, y, x2, y2+5)
	a.png(filepath.Join(dir, "blocks1.png"), 1)
	a.drop()
	want("int main() {\n    int score = 0;\n    while (true) {\n        clear(BLACK);\n        frame(33);\n    }\n}")
	// move it before the other one
	x, y = a.rowOf(t, "frame(33);")
	x2, y2 = a.rowOf(t, "clear(BLACK);")
	a.dragTo(x, y, x2, y2-5)
	a.drop()
	want("int main() {\n    int score = 0;\n    while (true) {\n        frame(33);\n        clear(BLACK);\n    }\n}")
	a.press('Z', "c")
	want("int main() {\n    int score = 0;\n    while (true) {\n        clear(BLACK);\n        frame(33);\n    }\n}")
	// a loop does not go into itself
	x, y = a.rowOf(t, "while (true)")
	x2, y2 = a.rowOf(t, "frame(33);")
	a.dragTo(x, y, x2, y2)
	a.drop()
	want("int main() {\n    int score = 0;\n    while (true) {\n        clear(BLACK);\n        frame(33);\n    }\n}")
	// fill in: click the color, choose one
	slot := func(code string, n int) (int, int) {
		a.rowOf(t, code)
		for _, s := range a.blocks.slots {
			if s.b.code() == code && s.n == n {
				return s.r.x + s.r.w - 4, s.r.y + 6
			}
		}
		t.Fatal("no place", code)
		return 0, 0
	}
	a.click(slot("clear(BLACK);", 0))
	if a.blocks.ed == nil {
		t.Fatal("not open")
	}
	a.png(filepath.Join(dir, "blocks2.png"), 1)
	a.type_("NAVY")
	a.press(keyEnter, "")
	a.click(slot("int score = 0;", 0))
	a.type_("x")
	a.press(keyTab, "")
	if a.blocks.ed == nil || a.blocks.edAt != 1 {
		t.Fatal("tab")
	}
	a.type_("140")
	a.press(keyEnter, "")
	want("int main() {\n    int x = 140;\n    while (true) {\n        clear(NAVY);\n        frame(33);\n    }\n}")
	// mistakes are not taken
	a.click(slot("frame(33);", 0))
	a.type_("3)")
	a.press(keyEnter, "")
	if a.blocks.ed == nil || a.blocks.wrong == "" {
		t.Fatal("taken")
	}
	a.png(filepath.Join(dir, "blocks3.png"), 1)
	a.press(keyEsc, "")
	// values are dropped on a place
	x, y = a.rowOf(t, "clear(NAVY);")
	a.click(x, y)
	a.click(a.clickPalette(t, "Draw", "disc($0, $1, $2, $3);"))
	x2, y2 = slot("disc(160, 120, 10, YELLOW);", 0)
	a.png(filepath.Join(dir, "blocks9.png"), 1)
	x, y = a.clickPalette(t, "Values", "@ + 1")
	a.dragTo(x-50, y, x2, y2)
	a.png(filepath.Join(dir, "blocks4.png"), 1)
	a.drop()
	want("int main() {\n    int x = 140;\n    while (true) {\n        clear(NAVY);\n        disc(160 + 1, 120, 10, YELLOW);\n        frame(33);\n    }\n}")
	// a function, and its block
	a.click(a.clickPalette(t, "Start", "$0 $1($2)"))
	x, y = a.rowOf(t, "disc(160 + 1, 120, 10, YELLOW);")
	a.click(x, y)
	a.click(a.clickPalette(t, "Mine", "jump();"))
	want("int main() {\n    int x = 140;\n    while (true) {\n        clear(NAVY);\n        disc(160 + 1, 120, 10, YELLOW);\n        jump();\n        frame(33);\n    }\n}\n\nvoid jump() {\n}")
	// keyboard: copy, paste, move, delete, throw away
	a.press('D', "c")
	a.press('C', "c")
	if f.clip != "jump();" {
		t.Fatal(f.clip)
	}
	a.press(keyUp, "c")
	a.press(keyDelete, "")
	x, y = a.rowOf(t, "jump();")
	a.dragTo(x, y, a.blocks.area.x-50, y)
	a.png(filepath.Join(dir, "blocks5.png"), 1)
	a.drop()
	want("int main() {\n    int x = 140;\n    while (true) {\n        clear(NAVY);\n        disc(160 + 1, 120, 10, YELLOW);\n        frame(33);\n    }\n}\n\nvoid jump() {\n}")
	// compile errors choose the block
	a.click(slot("frame(33);", 0))
	a.type_("nothing")
	a.press(keyF5, "")
	if a.blocks.sel == nil || a.blocks.sel.code() != "frame(nothing);" {
		t.Fatal(a.msgs.String(), a.code.String())
	}
	a.png(filepath.Join(dir, "blocks6.png"), 1)
	for a.code.String() != "" && len(a.code.undo) > 0 {
		a.press('Z', "c")
	}
	want("")
	// back to text, and a text that is broken
	a.use("lang0")
	if a.showsBlocks() || a.focus != "code" {
		t.Fatal(a.focus)
	}
	a.code.set("int main() {")
	a.use("langblocks")
	a.handle(input{})
	if !a.blocks.bad {
		t.Fatal("bad")
	}
	a.png(filepath.Join(dir, "blocks7.png"), 1)
	b, _ := os.ReadFile("examples/shell.c")
	a.code.set(string(b))
	a.c = newCanvas(520, 330)
	a.setLook(1)
	a.handle(input{})
	a.blocks.top = 4000
	a.handle(input{})
	a.png(filepath.Join(dir, "blocks8.png"), 2)
}

// Damaged programs are refused or shown whole, and never change by being looked at.
func TestBlocksMangled(t *testing.T) {
	src, _ := os.ReadFile("examples/shell.c")
	text := strings.ReplaceAll(string(src), "\t", "    ")
	r := rand.New(rand.NewSource(3))
	bad := 0
	for range 600 {
		at := r.Intn(len(text) - 3000)
		s := []byte(text[at : at+200+r.Intn(2500)])
		for range r.Intn(4) {
			s[r.Intn(len(s))] = ";{}()\"'/ *,\n"[r.Intn(12)]
		}
		l := readBlocks("void f() {\n" + string(s) + "\n}")
		if l == nil {
			bad++
			continue
		}
		out := writeBlocks(l)
		if k := readBlocks(out); k == nil || bare(writeBlocks(k)) != bare(out) {
			t.Fatalf("not stable:\n%s\n----\n%s", s, out)
		}
	}
	t.Log(bad, "of 600 refused")
}
