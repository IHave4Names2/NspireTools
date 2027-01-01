package main

import (
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// a pretend window
type fake struct {
	clip, saveAs, folder string
	link                 string
	open                 []string
	opened, quits, mins  int
	beeps                int
	woke                 atomic.Int64
	full                 bool
}

func (f *fake) openFiles(t, filter string, multi bool) []string { return f.open }
func (f *fake) saveFile(t, n, filter, ext string) string        { return f.saveAs }
func (f *fake) pickFolder(t string) string                      { return f.folder }
func (f *fake) clipboard() string                               { return f.clip }
func (f *fake) setClipboard(s string)                           { f.clip = s }
func (f *fake) openFolder(p string)                             { f.opened++; f.link = p }
func (f *fake) wake()                                           { f.woke.Add(1) }
func (f *fake) minimize()                                       { f.mins++ }
func (f *fake) setFull(on bool)                                 { f.full = on }
func (f *fake) beep(ok bool)                                    { f.beeps++ }
func (f *fake) quit()                                           { f.quits++ }
func (f *fake) restart(e string, a, env []string) error         { return nil }

func testApp(w, h int) (*app, *fake) {
	f := &fake{}
	a := newApp(f)
	a.c = newCanvas(w, h)
	a.handle(input{})
	return a, f
}
func (a *app) settle() {
	for a.runTask() {
	}
}
func (a *app) click(x, y int) {
	a.mx, a.my = x, y
	a.lastX = -99
	a.handle(input{moved: true})
	a.handle(input{down: true})
	a.handle(input{}) // the caret timer
	a.release(a.lost) // what Windows does before the button counts as let go
	a.handle(input{up: true})
	a.settle()
}
func (a *app) press(k int, mods string) {
	a.handle(input{key: k, ctrl: strings.Contains(mods, "c"), shift: strings.Contains(mods, "s")})
	a.settle()
}
func (a *app) type_(s string) {
	for _, r := range s {
		if r == '\n' {
			a.press(keyEnter, "")
		} else {
			a.handle(input{r: r})
		}
	}
}

// use presses a button by name through the keyboard.
func (a *app) use(id string) {
	a.focus = id
	a.press(keyEnter, "")
}

func (a *app) png(file string, scale int) {
	c := a.c
	m := image.NewRGBA(image.Rect(0, 0, c.w*scale, c.h*scale))
	for y := 0; y < c.h*scale; y++ {
		for x := 0; x < c.w*scale; x++ {
			p := c.pix[y/scale*c.w+x/scale]
			m.Set(x, y, color.RGBA{byte(p >> 16), byte(p >> 8), byte(p), 255})
		}
	}
	f, _ := os.Create(file)
	png.Encode(f, m)
	f.Close()
}

func TestScreens(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	for look := 0; look < 2; look++ {
		a, _ := testApp(960, 540)
		a.setLook(look)
		a.page = 0
		a.handle(input{})
		a.png(filepath.Join(dir, "a"+string(rune('0'+look))+".png"), 2)
		abs1, _ := filepath.Abs("testdata/DODGE.8xp")
		abs2, _ := filepath.Abs("testdata/COLORS.8xp")
		a.addFile(abs1)
		a.addFile(abs2)
		a.outDir = t.TempDir()
		a.pickFile(0, false, false)
		a.use("convert")
		if len(a.log.notes) < 3 || a.log.notes[0].kind != 1 {
			t.Fatal(a.log.String())
		}
		a.handle(input{})
		a.png(filepath.Join(dir, "b"+string(rune('0'+look))+".png"), 2)
		a.setPage(1)
		a.handle(input{})
		a.png(filepath.Join(dir, "c"+string(rune('0'+look))+".png"), 2)
		a.press(keyF1, "")
		a.png(filepath.Join(dir, "d"+string(rune('0'+look))+".png"), 2)
		a.press(keyEsc, "")
		a.code.goTo(10)
		a.type_("x = ;\n")
		a.press(keyF5, "")
		if a.msgs.notes[0].kind != 2 || a.code.mark != 10 {
			t.Fatal(a.msgs.String(), a.code.mark)
		}
		a.png(filepath.Join(dir, "e"+string(rune('0'+look))+".png"), 2)
		a.close()
		a.handle(input{})
		a.png(filepath.Join(dir, "f"+string(rune('0'+look))+".png"), 2)
	}
	for _, s := range [][2]int{{683, 384}, {560, 330}, {440, 280}, {1280, 720}} {
		for p := 0; p < 2; p++ {
			a, _ := testApp(s[0], s[1])
			a.setLook(p)
			a.page = p
			a.handle(input{})
			if s[0] < 700 {
				a.png(filepath.Join(dir, "s"+string(rune('0'+p))+"_"+string(rune('0'+s[0]/100))+".png"), 2)
			}
		}
	}
}

func TestEditor(t *testing.T) {
	a, f := testApp(640, 360)
	a.setPage(1)
	e := a.code
	e.set("")
	a.type_("int main() {\nif (1) {\nx++;\n}\n}")
	if got := e.String(); got != "int main() {\n    if (1) {\n        x++;\n    }\n}" {
		t.Fatalf("%q", got)
	}
	for i := 0; i < 200 && len(e.undo) > 0; i++ {
		a.press('Z', "c")
	}
	if e.String() != "" || e.changed() {
		t.Fatalf("undo: %q", e.String())
	}
	for len(e.redo) > 0 {
		a.press('Y', "c")
	}
	if !strings.HasSuffix(e.String(), "    }\n}") {
		t.Fatalf("redo: %q", e.String())
	}
	a.press('A', "c")
	a.press('X', "c")
	if e.String() != "" || !strings.Contains(f.clip, "\r\n") {
		t.Fatal("cut")
	}
	a.press('V', "c")
	a.press(keyHome, "c")
	a.press(keyDown, "s")
	a.press(keyDown, "s")
	a.press(keyTab, "")
	if !strings.HasPrefix(e.String(), "    int main() {\n        if") {
		t.Fatalf("%q", e.String())
	}
	a.press(keyTab, "s")
	if !strings.HasPrefix(e.String(), "int main() {\n    if") {
		t.Fatalf("%q", e.String())
	}
	// saving, and being asked about it
	p := filepath.Join(t.TempDir(), "my game.c")
	f.saveAs = p
	a.press('S', "c")
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "{\r\n") || e.changed() || a.name.String() != "my game" {
		t.Fatal("save")
	}
	e.set("int main() { return 0; }")
	a.press(keyF5, "")
	if b, _ := os.ReadFile(strings.TrimSuffix(p, ".c") + ".tns"); !nativeByUs(b) {
		t.Fatal(a.msgs.String())
	}
	a.type_("/")
	a.close()
	a.handle(input{})
	if f.quits != 0 || a.modal == nil {
		t.Fatal("closed without asking")
	}
	a.press(keyEsc, "")
	if a.modal != nil || f.quits != 0 {
		t.Fatal("cancel")
	}
	a.close()
	a.handle(input{})
	a.use("modal1")
	if f.quits != 1 {
		t.Fatal("did not close")
	}
}

// Any mix of clicks and keys must leave the interface alive.
func TestRandomUse(t *testing.T) {
	for seed := int64(0); seed < 6; seed++ {
		r := rand.New(rand.NewSource(seed))
		w, h := 440+r.Intn(500), 280+r.Intn(300)
		a, f := testApp(w, h)
		f.folder = t.TempDir()
		a.outDir = f.folder
		f.saveAs = filepath.Join(f.folder, "x.c")
		f.open = nil
		for _, n := range []string{"DODGE.8xp", "MATH.txt"} { // copies, because the test also presses Save
			b, _ := os.ReadFile("testdata/" + n)
			os.WriteFile(filepath.Join(f.folder, n), b, 0o644)
			f.open = append(f.open, filepath.Join(f.folder, n))
		}
		keys := []int{keyBack, keyTab, keyEnter, keyEsc, keySpace, keyPageUp, keyPageDown, keyEnd, keyHome, keyLeft, keyUp, keyRight, keyDown, keyDelete, keyF1, keyF5, 'A', 'C', 'X', 'V', 'Z', 'Y', 'N', 'S', 'O'}
		for i := 0; i < 5000; i++ {
			in := input{ctrl: r.Intn(4) == 0, shift: r.Intn(4) == 0}
			switch r.Intn(6) {
			case 0, 1:
				a.mx, a.my = r.Intn(w+20)-10, r.Intn(h+20)-10
				a.handle(input{moved: true})
				in.down = true
				a.handle(in)
				a.mx += r.Intn(30) - 15
				a.handle(input{moved: true})
				in = input{up: true}
			case 2, 3:
				in.key = keys[r.Intn(len(keys))]
			case 4:
				in.r = []rune("a{}\"/*→θ é漢1 (")[r.Intn(14)]
			case 5:
				in.wheel = r.Intn(5) - 2
			}
			a.handle(in)
			a.settle()
			if a.modal != nil && strings.Contains(a.modal.title, "went wrong") {
				t.Fatal(seed, i, a.modal.text)
			}
			if e := a.code; e.cur != e.clamp(e.cur) || e.anchor != e.clamp(e.anchor) {
				t.Fatal("caret outside the text")
			}
		}
	}
}

// Every button has to work with the mouse, not only with the keyboard.
func TestMouseButtons(t *testing.T) {
	find := func(a *app, id string) (int, int) { // looks for the button by pressing everywhere
		for y := 1; y < a.c.h; y += 5 {
			for x := 1; x < a.c.w; x += 5 {
				a.mx, a.my = x, y
				a.in = input{down: true}
				a.active = ""
				a.draw()
				got := a.active
				a.in, a.active, a.todo = input{}, "", nil
				if got == id {
					return x, y
				}
			}
		}
		t.Fatal("no button ", id)
		return 0, 0
	}
	hit := func(a *app, id string) { x, y := find(a, id); a.click(x, y) }
	a, f := testApp(640, 380)
	f.folder = t.TempDir()
	b, _ := os.ReadFile("testdata/DODGE.8xp")
	f.open = []string{filepath.Join(f.folder, "DODGE.8xp")}
	os.WriteFile(f.open[0], b, 0o644)
	for _, look := range []int{1, 0, 1} {
		x := a.lookEnd - 60 + look*20 + 9
		a.click(x, 10)
		if a.look != look {
			t.Error("colors", look, a.look)
		}
	}
	for _, page := range []int{1, 0, 1, 0} { // the tabs
		a.click([2]int{130, 215}[page], 14)
		if a.page != page {
			t.Error("tab", page, a.page)
		}
	}
	hit(a, "min")
	if f.mins != 1 {
		t.Error("minimize")
	}
	hit(a, "window")
	if a.full || f.full {
		t.Error("window")
	}
	hit(a, "add")
	if len(a.files) != 1 {
		t.Error("add")
	}
	hit(a, "screen2")
	hit(a, "combine")
	if a.screen != 2 || !a.combine {
		t.Error("options")
	}
	hit(a, "pick")
	if a.outDir != f.folder {
		t.Error("choose")
	}
	hit(a, "convert")
	hit(a, "open")
	if a.made != f.folder || f.opened != 1 {
		t.Error("convert or open folder", a.log.String())
	}
	f.clip = ""
	hit(a, "copylog")
	if f.clip == "" {
		t.Error("copy")
	}
	hit(a, "same")
	a.pickFile(0, false, false)
	hit(a, "remove")
	if len(a.files) != 0 || a.outDir != "" {
		t.Error("remove or reset")
	}
	hit(a, "add")
	hit(a, "clear")
	if len(a.files) != 0 {
		t.Error("clear")
	}
	hit(a, "update")
	if a.modal == nil {
		t.Fatal("update")
	}
	hit(a, "modal1")
	if a.modal != nil {
		t.Fatal("dialog button")
	}
	a.setPage(1)
	for _, l := range []language{langBasic, langC, langLua} {
		hit(a, "lang"+string(rune('0'+l)))
		if a.lang != l {
			t.Error("language", l, a.lang)
		}
	}
	for want := 3; want > 0; want -= 2 { // clicking on an error message
		a.msgs.set(note{"a", 2, 1, ""}, note{"b", 2, 3, ""})
		a.handle(input{})
		a.click(40, a.c.h-16-max(62, (a.c.h-44)*22/100)+12+8+(want-1)/2*cellH)
		if a.code.cur.l != want-1 {
			t.Error("message", want, a.code.cur.l+1)
		}
	}
	hit(a, "help")
	hit(a, "modal0")
	f.saveAs = filepath.Join(f.folder, "p.lua")
	hit(a, "new")
	hit(a, "save")
	if a.srcFile != f.saveAs {
		t.Error("save")
	}
	hit(a, "compile")
	hit(a, "open2")
	if a.codeMade != f.folder || f.opened != 2 {
		t.Error("compile", a.msgs.String())
	}
	f.open = []string{f.saveAs}
	hit(a, "load")
	hit(a, "copymsgs")
	if !strings.HasPrefix(f.clip, "Opened") {
		t.Error("open")
	}
	hit(a, "close")
	if f.quits != 1 {
		t.Error("close")
	}
}

func TestCustomColors(t *testing.T) {
	for m := uint32(0); m < 27; m++ { // every mix of main and accent stays readable
		for x := uint32(0); x < 27; x++ {
			k := func(n uint32) uint32 { return (n%3)*127<<16 | (n/3%3)*127<<8 | n/9*127 }
			l := makeLook(custom{k(m), k(x)})
			for i, p := range [][2]uint32{{l.text, l.panel}, {l.barText, l.bar}, {l.accText, l.accent}, {l.btnText, l.btn}, {l.selText, l.sel}, {l.bad, l.panel}, {l.code[cString], l.panel}, {l.barText, l.barHi}} {
				if contrast(p[0], p[1]) < 3.4 {
					t.Fatalf("main %s accent %s pair %d: %.1f", hexOf(k(m)), hexOf(k(x)), i, contrast(p[0], p[1]))
				}
			}
			if contrast(l.dim, l.panel) < 3 {
				t.Fatal("dim text", hexOf(k(m)))
			}
		}
	}
	for c := uint32(0); c < 1<<24; c += 4099 {
		if h, s, v := toHSV(c); fromHSV(h, s, v) != c {
			t.Fatal(hexOf(c), hexOf(fromHSV(h, s, v)))
		}
	}
	dir := os.Getenv("SHOTS")
	a, _ := testApp(960, 540)
	file := filepath.Join(t.TempDir(), "n", "settings.txt")
	a.loadSettings(file)
	a.setPage(1)
	plus := func(a *app) (int, int) { return a.lookEnd - 12, 10 }
	a.click(plus(a))
	if a.modal == nil || a.modal.colors == nil {
		t.Fatal("editor did not open")
	}
	e := a.modal.colors
	r := rect4{(960 - 372) / 2, (540 - 214) / 2, 372, 214}
	a.click(r.x+11+100, r.y+13+8+24+96+6+5) // the spectrum
	a.click(r.x+11+160, r.y+13+8+24+4)      // the bright corner
	first := e.c[0]
	if h, s, v := toHSV(first); s < .9 || v < .9 || h < .5 || h > .7 {
		t.Fatal("picker", hexOf(first), h, s, v)
	}
	a.click(r.x+11+84+30, r.y+13+8+9) // Accent
	if e.which != 1 {
		t.Fatal("accent button")
	}
	a.focus = "hex"
	a.press('A', "c")
	a.type_("#ffd24a")
	if e.c[1] != 0xFFD24A || e.c[0] != first {
		t.Fatal("code", hexOf(e.c[1]))
	}
	a.focus = "rgbB"
	a.press(keyRight, "")
	if e.c[1] != 0xFFD24B || e.hex.String() != "#FFD24B" {
		t.Fatal("slider", hexOf(e.c[1]), e.hex.String())
	}
	if dir != "" {
		a.png(filepath.Join(dir, "k0.png"), 2)
	}
	a.click(r.x+r.w-120, r.y+r.h-16) // Save
	if len(a.customs) != 1 || a.look != 2 || a.modal != nil {
		t.Fatal("save", a.customs, a.look)
	}
	if dir != "" {
		a.png(filepath.Join(dir, "k1.png"), 2)
	}
	b, _ := testApp(640, 360) // a new start remembers them
	b.loadSettings(file)
	if len(b.customs) != 1 || b.look != 2 || b.customs[0] != a.customs[0] || b.l.front != first {
		t.Fatal("not remembered", b.customs, b.look)
	}
	b.handle(input{})
	for i, k := range []custom{{0xFFC0CB, 0x8B0045}, {0x102A1C, 0x5BD383}, {0x808080, 0x808080}, {0xFF0000, 0x00FF00}, {0x2B1B0E, 0xF28C28}} {
		b.editColors(-1)
		b.modal.colors.c = [2]uint32{k.main, k.accent}
		b.preview(b.modal.colors)
		b.handle(input{})
		b.use("savecolors")
		b.setPage(i % 2)
		b.handle(input{})
		if dir != "" {
			b.png(filepath.Join(dir, "k"+string(rune('2'+i))+".png"), 2)
		}
	}
	if len(b.customs) != maxCustom {
		t.Fatal(len(b.customs))
	}
	b.click(plus(b))
	if b.modal == nil || b.modal.colors != nil {
		t.Fatal("no limit")
	}
	b.press(keyEsc, "")
	b.editColors(b.look)
	b.handle(input{})
	b.use("deletecolors")
	if len(b.customs) != maxCustom-1 || b.look != b.lookCount()-1 {
		t.Fatal("delete")
	}
	old := b.look
	b.editColors(-1)
	b.handle(input{})
	b.press(keyEsc, "")
	if b.look != old || b.l.front != b.lookAt(old).front {
		t.Fatal("cancel")
	}
	b.setLook(1)
	b.setLook(old)
	c, _ := testApp(560, 330) // little room at the top
	c.loadSettings(file)
	c.handle(input{})
}

func TestSettings(t *testing.T) {
	dir := os.Getenv("SHOTS")
	a, f := testApp(960, 540)
	file := filepath.Join(t.TempDir(), "s.txt")
	a.loadSettings(file)
	a.setPage(1)
	a.handle(input{})
	a.click(a.lookEnd+20, 10) // its own button
	if a.modal == nil || a.modal.settings == nil {
		t.Fatal("did not open")
	}
	for i := range settingsPages {
		a.click((960-560)/2+30, (540-316)/2+13+6+i*21+9)
		if a.modal.settings.page != i {
			t.Fatal("section", i)
		}
		if dir != "" {
			a.png(filepath.Join(dir, "g"+string(rune('0'+i))+".png"), 2)
		}
	}
	section := func(n int) { a.modal.settings.page = n; a.handle(input{}) }
	names := map[int][]string{0: {"tips"}, 1: {"autoindent", "numbers", "colorcode", "currentline", "blink"}, 2: {"openafter", "setgcc", "setcombine", "autoconnect"}, 3: {"reopen", "askunsaved", "updates", "tidy", "sound"}}
	n := 0
	for s, ids := range names {
		section(s)
		for _, id := range ids {
			b := a.prefs.switches()[strings.TrimPrefix(strings.Replace(id, "setgcc", "gccforc", 1), "set")]
			was := *b
			a.use(id)
			if *b == was {
				t.Error(id, "does nothing")
			}
			n++
		}
	}
	if n+2 != len(a.prefs.switches()) { // the ones for Lua and blocks are on the Write page
		t.Error("switches not tested", n)
	}
	section(1)
	a.use("indent0")
	section(2)
	a.use("setscreen2")
	f.folder = t.TempDir()
	a.use("setpick")
	section(3)
	a.use("start1")
	section(0)
	a.use("bigger")
	a.use("look1")
	a.use("full")
	if a.code.tab != 2 || a.code.numbers || a.code.color || a.screen != 2 || !a.combine || a.outDir != f.folder || a.look != 1 || a.zoom != 1 || f.full {
		t.Fatal("not applied", a.prefs)
	}
	a.use("looknew") // making a color set comes back here
	a.use("savecolors")
	if a.modal == nil || a.modal.settings == nil || len(a.customs) != 1 {
		t.Fatal("did not come back")
	}
	a.press(keyEsc, "")
	a.srcFile = filepath.Join(f.folder, "last.c")
	os.WriteFile(a.srcFile, []byte("int main() { return 7; }"), 0o644)
	a.prefs.reopen = true
	a.store()
	b, g := testApp(960, 540)
	b.loadSettings(file)
	b.begin("x", nil)
	b.handle(input{})
	if b.prefs != a.prefs || b.page != 0 || b.zoom != 1 || b.srcFile != a.srcFile || !strings.Contains(b.code.String(), "return 7") || b.outDir != a.outDir {
		t.Fatal("not remembered", b.prefs, b.page, b.srcFile)
	}
	b.png(filepath.Join(t.TempDir(), "x.png"), 1)
	b.setPage(1)
	b.code.set("")
	b.type_("a {\nb")
	if b.code.String() != "a {\nb" {
		t.Fatalf("indent off: %q", b.code.String())
	}
	b.close() // nobody asks any more
	b.handle(input{})
	if g.quits != 1 {
		t.Fatal("asked anyway")
	}
	b.openSettings()
	b.modal.settings.page = 3
	b.settingsAt = 3
	b.handle(input{})
	b.use("reset")
	b.use("modal0")
	if b.prefs != defaultPrefs() || b.zoom != 0 || b.outDir != "" || len(b.customs) != 1 || b.modal == nil || b.modal.settings == nil {
		t.Fatal("reset", b.prefs)
	}
	b.press(keyEsc, "")
	b.compileNow()
	if g.beeps != 1 {
		t.Fatal("sound")
	}
	for _, s := range [][2]int{{520, 320}, {640, 360}} { // small windows
		for p := range settingsPages {
			c, _ := testApp(s[0], s[1])
			c.settingsAt = p
			c.openSettings()
			c.handle(input{})
			if dir != "" && s[0] == 520 {
				c.png(filepath.Join(dir, "h"+string(rune('0'+p))+".png"), 1)
			}
		}
	}
}
