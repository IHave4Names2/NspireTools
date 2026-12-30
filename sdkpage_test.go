package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (a *app) waitSDK(t *testing.T) {
	t.Helper()
	for i := 0; i < 6000; i++ {
		a.handle(input{})
		a.settle()
		if a.sdk.busy == "" && !a.sdk.looking {
			a.handle(input{})
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never finished", a.sdk.busy)
}

func TestSDKPage(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	home := t.TempDir()
	path := os.Getenv("PATH")
	t.Setenv("HOME", home)
	docs := filepath.Join(home, "Documents")
	os.Mkdir(docs, 0o755)
	t.Setenv("PATH", "/nowhere")
	a, f, _ := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "set", "settings.txt")
	a.prefs.askUnsaved = false
	a.setPage(1)

	// without GCC
	a.use("lang4")
	if a.lang != langCpp || a.code.String() != exampleCpp {
		t.Fatal("C++", a.lang)
	}
	a.press(keyF5, "")
	a.waitSDK(t)
	if a.modal == nil || !strings.Contains(a.modal.title, "GCC") {
		t.Fatal("no question about GCC", a.msgs.String())
	}
	a.png(filepath.Join(dir, "sdk-need.png"), 2)
	a.use("modal0")
	a.waitSDK(t)
	if !a.sdk.open || a.sdk.tc != nil {
		t.Fatal("tab")
	}
	a.png(filepath.Join(dir, "sdk0.png"), 2)
	a.use("gccget")
	if f.opened != 1 {
		t.Error("page")
	}
	dl := filepath.Join(home, "Downloads")
	os.Mkdir(dl, 0o755)
	z := filepath.Join(dl, "arm-gnu-toolchain-15.3.rel1-mingw-w64-x86_64-arm-none-eabi.zip")
	os.WriteFile(z+".crdownload", nil, 0o644)
	a.sdk.peeked = time.Time{}
	a.handle(input{})
	if a.sdk.zip != "" {
		t.Error("not finished yet")
	}
	os.WriteFile(z, make([]byte, 200), 0o644)
	a.sdk.peeked = time.Time{}
	a.handle(input{})
	a.handle(input{})
	a.png(filepath.Join(dir, "sdk-zip.png"), 2)
	if a.sdk.zip != z {
		t.Error("arrival not seen", a.sdk.zip)
	}
	os.Remove(z)
	a.sdk.zip = ""
	// C with #include still gets an answer
	a.use("sub0")
	a.use("lang0")
	a.code.set("#include <stdio.h>\nint main() { return 0; }\n")
	a.press(keyF5, "")
	a.waitSDK(t)
	t.Log(a.msgs.String())

	t.Setenv("PATH", path)
	tc := standin(t)
	f.folder = filepath.Dir(tc.bin)
	a.use("sub2")
	a.waitSDK(t)
	a.use("gccfind")
	a.waitSDK(t)
	if a.sdk.tc == nil {
		t.Fatal(a.sdk.msg)
	}
	a.png(filepath.Join(dir, "sdk1.png"), 2)

	// one file of C++, never saved
	a.use("sub0")
	a.use("lang4")
	a.name.set("Meteors")
	a.code.set(strings.Replace(exampleCpp, "NAVY", "BLACK", 1))
	a.press(keyF5, "")
	a.handle(input{})
	a.png(filepath.Join(dir, "sdk2.png"), 2)
	a.waitSDK(t)
	if !strings.HasPrefix(a.msgs.String(), "OK") || !isFile(filepath.Join(docs, "Meteors.tns")) {
		t.Fatal(a.msgs.String())
	}
	a.png(filepath.Join(dir, "sdk3.png"), 2)
	a.code.set("#include <nspiretools.h>\nint main() {\n    text(1, 2, 3, 4);\n}\n")
	a.press(keyF5, "")
	a.waitSDK(t)
	if a.code.cur.l != 2 || !strings.HasPrefix(a.msgs.String(), "Error in line 3") && !strings.Contains(a.msgs.String(), "line 3") {
		t.Error(a.code.cur, a.msgs.String())
	}
	t.Log(a.msgs.String())

	// a project
	a.use("sub2")
	a.sdk.at = 1
	a.press(keyEnter, "")
	a.focus = "entry"
	a.type_("Orbit")
	a.use("modal0")
	a.waitSDK(t)
	p := filepath.Join(docs, "Nspire projects", "Orbit")
	if a.sdk.proj != p || len(a.sdk.files) != 4 {
		t.Fatal(a.sdk.proj, a.sdk.files, a.sdk.msg)
	}
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	a.waitSDK(t)
	if !isFile(filepath.Join(p, "Orbit.tns")) {
		t.Fatal(a.msgs.String())
	}
	a.png(filepath.Join(dir, "sdk4.png"), 2)
	// a mistake in a file that is not open
	b, _ := os.ReadFile(filepath.Join(p, "player.c"))
	os.WriteFile(filepath.Join(p, "player.c"), []byte(strings.Replace(string(b), "2.5;", "2.5 speed;", 1)), 0o644)
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	a.waitSDK(t)
	n := a.msgs.notes[0]
	if n.kind != 2 || filepath.Base(n.file) != "player.c" || n.line != 5 {
		t.Fatal(a.msgs.String())
	}
	a.goToNote(n)
	a.handle(input{})
	if a.sdk.open || filepath.Base(a.srcFile) != "player.c" || a.code.cur.l != 4 || len(a.msgs.notes) == 0 || a.msgs.notes[0].kind != 2 {
		t.Fatal(a.srcFile, a.code.cur)
	}
	a.png(filepath.Join(dir, "sdk5.png"), 2)
	a.code.set(strings.Replace(a.code.String(), " speed", "", 1))
	a.code.saved = -1
	a.press(keyF5, "")
	a.waitSDK(t)
	if a.msgs.notes[0].kind != 1 {
		t.Fatal(a.msgs.String())
	}
	if b, _ := os.ReadFile(filepath.Join(p, "player.c")); strings.Contains(string(b), "\r") {
		t.Error("line ends changed")
	}
	// the Makefile keeps its tabs
	was, _ := os.ReadFile(filepath.Join(p, "Makefile"))
	a.openSource(filepath.Join(p, "Makefile"))
	a.handle(input{})
	if a.lang != langText {
		t.Error("Makefile", a.lang)
	}
	a.code.set(strings.Replace(a.code.String(), "-O2", "-Os", 2))
	a.code.saved = -1
	a.press(keyF5, "")
	a.waitSDK(t)
	if now, _ := os.ReadFile(filepath.Join(p, "Makefile")); string(now) != strings.Replace(string(was), "-O2", "-Os", 2) || a.msgs.notes[0].kind != 1 {
		t.Error("Makefile", string(now), a.msgs.String())
	}
	// both are on the list, and the project opens from there
	a.use("sub1")
	a.handle(input{})
	a.png(filepath.Join(dir, "sdk6.png"), 2)
	if len(a.mine.list) != 3 {
		t.Fatal(len(a.mine.list))
	}
	for _, g := range a.mine.list {
		if g.name == "Orbit" {
			a.openMine(g)
		}
	}
	a.handle(input{})
	if !a.sdk.open || a.sdk.proj != p {
		t.Error("project from the list")
	}
	// samples
	a.use("projnew")
	a.sdk.at = 4
	a.focus = "sdkfiles"
	a.press(keyEnter, "")
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	a.waitSDK(t)
	if a.msgs.notes[0].kind != 1 {
		t.Error(a.msgs.String())
	}
	a.png(filepath.Join(dir, "sdk7.png"), 1)
	a.showHelp()
	a.handle(input{})
	a.png(filepath.Join(dir, "sdk8.png"), 2)
	// a project with several programs, which wants to run Python
	big := filepath.Join(docs, "big")
	putFiles(t, big, bigProject)
	a.modal = nil
	a.openProject(big)
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	if a.modal == nil || !strings.Contains(a.modal.text, "python3 words.py") {
		t.Fatal("no question", a.msgs.String())
	}
	a.handle(input{})
	a.png(filepath.Join(dir, "sdk10.png"), 2)
	a.use("modal1")
	if a.sdk.busy != "" || isFile(filepath.Join(big, "assets", "words.h")) {
		t.Fatal("went on after no")
	}
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	a.use("modal0")
	a.waitSDK(t)
	if len(a.sdk.made) != 2 || !isFile(filepath.Join(big, "build", "game.tns")) || !isFile(filepath.Join(big, "build", "editor.tns")) {
		t.Fatal(a.sdk.made, a.msgs.String())
	}
	a.png(filepath.Join(dir, "sdk11.png"), 2)
	a.focus = "sdkfiles"
	a.press(keyF5, "")
	a.waitSDK(t)
	if a.modal != nil || a.msgs.notes[0].kind != 1 {
		t.Error("second time", a.msgs.String())
	}
	b2, _ := testApp(520, 330)
	b2.settings = a.settings
	a.store()
	b2.loadSettings(a.settings)
	b2.showSDK()
	b2.waitSDK(t)
	b2.png(filepath.Join(dir, "sdk9.png"), 2)
	if b2.sdk.tc == nil || b2.sdk.proj == "" {
		t.Error("not remembered")
	}
}
