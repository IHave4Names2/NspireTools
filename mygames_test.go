package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMyGames(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	docs := filepath.Join(home, "Documents")
	os.Mkdir(docs, 0o755)
	in := func(n string) string { return filepath.Join(docs, n) }
	// from before there was a list
	old, _ := compileSource(langC, "Old One", "int main(){return 0;}", "")
	os.WriteFile(in("Old One.c"), []byte("int main(){return 0;}"), 0o644)
	os.WriteFile(in("Old One.tns"), old, 0o644)
	os.WriteFile(in("letter.txt"), []byte("Dear all"), 0o644)
	os.WriteFile(in("foreign.lua"), []byte("x=1"), 0o644)
	os.WriteFile(in("foreign.tns"), []byte("someone else's"), 0o644)

	a, f, c := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "set", "settings.txt")
	a.prefs.askUnsaved = false
	a.setPage(1)
	a.use("sub1")
	a.handle(input{})
	if len(a.mine.list) != 1 || a.mine.list[0].name != "Old One" || !a.mine.list[0].has {
		t.Fatal(a.mine.list)
	}
	// compiled and never saved
	a.use("sub0")
	if a.mine.open {
		t.Fatal("tab")
	}
	a.code.set("int main() { text(1, 1, \"one\", 0); return 0; }")
	a.name.set("Tower")
	a.press(keyF5, "")
	a.settle()
	a.code.set("int main() { text(1, 1, \"two\", 0); return 0; }")
	a.press(keyF5, "")
	a.settle()
	// saved
	a.code.set("int main() { return 1; }")
	a.name.set("Chess")
	f.saveAs = in("Chess.c")
	a.use("save")
	a.press(keyF5, "")
	a.settle()
	a.use("sub1")
	a.handle(input{})
	if len(a.mine.list) != 3 {
		t.Fatal(len(a.mine.list))
	}
	get := func(n string) *myGame {
		t.Helper()
		for _, g := range a.mine.list {
			if g.name == n {
				a.pickMine(g, false)
				a.handle(input{})
				return g
			}
		}
		t.Fatal("no", n)
		return nil
	}
	if g := get("Tower"); !g.auto || !g.has || g.stale || !g.hasSrc {
		t.Fatal(*g)
	}
	a.png(filepath.Join(dir, "mine0.png"), 2)
	// the list survives a restart
	b, _ := testApp(520, 330)
	b.settings = a.settings
	b.showMine(true)
	b.handle(input{})
	b.png(filepath.Join(dir, "mine1.png"), 2)
	if len(b.mine.list) != 3 || b.mine.list[0].lang != langC {
		t.Fatal(b.mine.list)
	}
	b.use("sub0")
	b.handle(input{})
	b.png(filepath.Join(dir, "mine2.png"), 2)
	// edit
	get("Tower")
	a.use("myedit")
	if a.mine.open || a.srcFile != "" || !strings.Contains(a.code.String(), "two") || a.name.String() != "Tower" {
		t.Fatal(a.code.String())
	}
	a.showMine(true)
	a.handle(input{})
	get("Chess")
	a.press(keyEnter, "")
	if a.mine.open || a.srcFile != in("Chess.c") {
		t.Fatal(a.srcFile)
	}
	// changed outside: compiled again and sent, two together
	os.WriteFile(in("Chess.c"), []byte("int main() { text(1,1,\"new\",0); return 2; }"), 0o644)
	later := time.Now().Add(time.Minute)
	os.Chtimes(in("Chess.c"), later, later)
	was, _ := os.ReadFile(in("Chess.tns"))
	a.setPage(2)
	a.calm(t)
	a.showMine(true)
	a.handle(input{})
	if g := get("Chess"); !g.stale {
		t.Fatal("not noticed")
	}
	for _, g := range a.mine.list {
		if g.name == "Old One" {
			a.pickMine(g, true)
		}
	}
	a.handle(input{})
	a.use("mysend")
	a.calm(t)
	now, _ := os.ReadFile(in("Chess.tns"))
	if string(now) == string(was) || string(c.files["/Chess.tns"]) != string(now) || c.files["/Old One.tns"] == nil {
		t.Fatal(a.calc.log.String())
	}
	a.showMine(true)
	a.handle(input{})
	if !a.onCalc(get("Chess")) || a.onCalc(get("Tower")) {
		t.Fatal("on the calculator")
	}
	// a mistake is not sent
	os.WriteFile(in("Chess.c"), []byte("int main() { return x; }"), 0o644)
	os.Chtimes(in("Chess.c"), later.Add(time.Hour), later.Add(time.Hour))
	a.mine.looked = time.Time{}
	a.handle(input{})
	get("Chess")
	a.use("mysend")
	if a.page != 1 || a.mine.msg.kind != 2 {
		t.Fatal(a.mine.msg)
	}
	get("Tower")
	src := a.mine.sel.src
	a.use("mydrop")
	a.use("modal0")
	if _, err := os.Stat(src); err == nil || len(a.mine.list) != 2 {
		t.Fatal("remove")
	}
	get("Old One")
	a.use("mylabel")
	if a.page != 3 || a.shell.current() == nil || a.shell.current().lab.title != "Old One" {
		t.Fatal(a.shell.msg)
	}
	if _, err := os.Stat(in("Old One.c")); err != nil {
		t.Fatal("deleted a program")
	}
}
