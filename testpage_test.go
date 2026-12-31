package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (a *app) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 6000; i++ {
		a.handle(input{})
		a.settle()
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s did not happen. %s | %s", what, a.test.log.String(), a.msgs.String())
}

func TestTestPage(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f := testApp(960, 540)
	a.settings = filepath.Join(t.TempDir(), "set", "settings.txt")
	a.outDir = t.TempDir()
	a.prefs.askUnsaved = false
	a.setPage(1)
	a.png(filepath.Join(dir, "test-code.png"), 1)
	a.use("sub3")
	a.handle(input{})
	a.png(filepath.Join(dir, "test-empty.png"), 1)
	a.use("sub0")
	a.press(keyF6, "")
	a.until(t, "start", func() bool { return a.test.run != nil && a.test.run.frames.Load() > 20 })
	if !a.test.open || a.test.name != "game" {
		t.Fatal(a.test.name)
	}
	red := func() bool { return a.test.last.differs() > 2 }
	if !red() {
		t.Fatal("no picture")
	}
	// keys
	a.press(keyLeft, "")
	if p := a.test.run.pad.Load(); p>>32 != 3 || p>>16&0xFFFF > 900 {
		t.Fatalf("%x", p)
	}
	a.press('Q', "")
	if a.test.run.rows[10].Load() != 2 {
		t.Fatal("q")
	}
	a.handle(input{keyUp: 'Q'})
	a.until(t, "key up", func() bool { return a.test.run.rows[10].Load() == 0 })
	a.png(filepath.Join(dir, "test-run.png"), 1)
	a.handle(input{blur: true})
	if a.test.run.pad.Load() != 0 {
		t.Fatal("blur")
	}
	a.press(keyF6, "")
	n := a.test.run.frames.Load()
	time.Sleep(200 * time.Millisecond)
	if a.handle(input{}); a.test.run.frames.Load() > n+1 || !a.test.paused {
		t.Fatal("pause")
	}
	a.png(filepath.Join(dir, "test-pause.png"), 1)
	a.press(keyF6, "")
	f.saveAs = filepath.Join(dir, "test-pic.png")
	a.press(0x77, "")
	if st, err := os.Stat(f.saveAs); err != nil || st.Size() < 200 {
		t.Fatal(err)
	}
	// big, and back
	a.press(0x73, "")
	if a.scaleFor(1920, 1080) != 1 {
		t.Fatal("scale")
	}
	a.png(filepath.Join(dir, "test-big.png"), 1)
	a.press(0x73, "")
	// the program asks for a new picture itself, once per picture
	woke := f.woke.Load()
	for i := 0; i < 60; i++ {
		if w := f.woke.Load(); w != woke {
			woke = w
			a.handle(input{})
		}
		time.Sleep(5 * time.Millisecond)
	}
	if d := f.woke.Load(); d < 10 {
		t.Fatal("wakes", d)
	}
	start := time.Now()
	for range 20 {
		a.handle(input{})
	}
	t.Log("drawing takes", time.Since(start)/20)
	// another page ends it
	old := a.test.run
	a.press(keyF7, "")
	if a.test.open || a.test.run != nil || !old.quit.Load() {
		t.Fatal("back")
	}
	// a crash names the line, and a click goes there
	a.code.set("int *p;\nint main() {\n  clear(WHITE);\n  show();\n  puts(\"before\");\n  *p = 5;\n  return 0;\n}\n")
	a.press(keyF6, "")
	a.until(t, "crash", func() bool { return a.test.last != nil && a.test.run == nil })
	if s := a.test.log.String(); !strings.Contains(s, "line 6, in main") || a.test.log.notes[0].line != 6 {
		t.Fatal(s)
	}
	a.png(filepath.Join(dir, "test-crash.png"), 1)
	a.goToNote(a.test.log.notes[0])
	if a.test.open || a.code.cur.l != 5 {
		t.Fatal(a.code.cur)
	}
	// Lua and TI-BASIC
	a.changeLanguage(langLua)
	a.press(keyF6, "")
	a.until(t, "lua", func() bool { return a.test.run != nil && a.test.run.frames.Load() > 5 && red() })
	a.testBack()
	a.changeLanguage(langBasic)
	a.press(keyF6, "")
	a.until(t, "basic", func() bool { return a.test.run != nil && a.test.run.frames.Load() > 0 && red() })
	// from My games
	a.testBack()
	a.changeLanguage(langC)
	a.code.set("int main() { clear(RED); show(); getkey(); return 0; }")
	a.name.set("Red")
	a.press(keyF5, "")
	a.use("sub1")
	a.handle(input{})
	a.png(filepath.Join(dir, "test-mine.png"), 1)
	for _, g := range a.mine.list {
		if g.name == "Red" {
			a.pickMine(g, false)
		}
	}
	a.press(keyF6, "")
	a.until(t, "mine", func() bool { return a.test.name == "Red" && a.test.run != nil && a.test.run.frames.Load() > 0 })
	tick := 0
	a.until(t, "end", func() bool { // press and let go until the program looks
		if a.test.run != nil {
			if tick++; tick%40 < 20 {
				a.handle(input{key: keyEnter})
			} else {
				a.handle(input{keyUp: keyEnter})
			}
		}
		return a.test.run == nil
	})
	if s := a.test.log.String(); !strings.Contains(s, "Red has ended.") {
		t.Fatal(s)
	}
	// a message box, drawn by the window
	a.testBack()
	a.handle(input{})
	a.png(filepath.Join(dir, "test-code.png"), 1)
	if b, err := os.ReadFile(filepath.Join(dir, "box.tns")); err == nil {
		os.WriteFile(filepath.Join(a.outDir, "box.tns"), b, 0o644)
		a.testFile(filepath.Join(a.outDir, "box.tns"), "")
		a.until(t, "box", func() bool { return a.test.run != nil && a.test.run.message() != nil })
		a.handle(input{})
		a.png(filepath.Join(dir, "test-box.png"), 1)
		a.press(keyEsc, "")
		a.until(t, "answer", func() bool { return a.test.run == nil })
		if s := a.test.log.String(); !strings.Contains(s, "returned 20") {
			t.Fatal(s)
		}
		a.name.set("Red")
	}
	// small windows and the other colors
	a.c = newCanvas(520, 330)
	a.look = 1
	a.setLook(1)
	a.showTest()
	a.startTest()
	a.until(t, "small", func() bool { return a.test.run != nil && a.test.run.frames.Load() > 0 })
	a.png(filepath.Join(dir, "test-small.png"), 2)
	a.c = newCanvas(660, 410)
	a.handle(input{})
	a.png(filepath.Join(dir, "test-mid.png"), 1)
	if i := a.testDir(); !strings.Contains(i, "set") {
		t.Fatal(i)
	}
}
