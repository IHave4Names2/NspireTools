package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLabels(t *testing.T) {
	g := buildZehn(playerBin, "Tetris", []byte{1, 2, 3})
	if hasLabel(g) || labelOf(g) != nil || nativeName(g) != "Tetris" || !isNative(g) || isShell(g) || !isShell(buildShell("x", &looks[0])) {
		t.Fatal("kinds")
	}
	l := autoLabel("Tetris", 0)
	l.pix[5] = labelHole
	b := withLabel(withLabel(g, autoLabel("Old", 1)), l)
	if len(b) != len(g)+labelTail || !bytes.HasPrefix(b, g) || !nativeByUs(b) {
		t.Fatal("tail")
	}
	q := labelOf(b)
	if q.title != "Tetris" || q.pix[5] != labelHole || to565(q.color) != to565(l.color) || to565(q.pix[700]) != to565(l.pix[700]) {
		t.Fatal(q.title, q.color)
	}
	if to565(0xFF00FF) == 0xF81F {
		t.Fatal("pink becomes a hole")
	}
	if !bytes.Equal(withLabel(b, nil), g) {
		t.Fatal("taking it off")
	}
	p := filepath.Join(t.TempDir(), "a.tns")
	os.WriteFile(p, b, 0o644)
	if labelOf(keepLabel(p, g)) == nil || !bytes.Equal(keepLabel(p, []byte("*TIMLP a document")), []byte("*TIMLP a document")) {
		t.Fatal("keeping it")
	}
	r := rand.New(rand.NewSource(4))
	for i := 0; i < 2000; i++ { // damaged files
		c := append([]byte{}, b[:200]...)
		c = append(c, b[len(b)-labelTail:]...)
		for k := 0; k < 6; k++ {
			c[r.Intn(len(c))] = byte(r.Intn(256))
		}
		labelOf(c)
		nativeName(c)
		nativeName(c[:r.Intn(len(c))])
	}
	m := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for x := 0; x < 300; x++ {
		for y := 0; y < 100; y++ {
			m.Set(x, y, color.NRGBA{200, 30, 30, 255})
		}
	}
	all, cut := importPicture(m, false), importPicture(m, true)
	if all[0] != labelHole || all[24*48+24] != 0xC81E1E || cut[0] != 0xC81E1E {
		t.Fatalf("%x %x %x", all[0], all[24*48+24], cut[0])
	}
}

func TestShellPage(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f, c := calcApp(t, 960, 540)
	c.plugged = false
	tmp := t.TempDir()
	a.setPage(3)
	a.handle(input{})
	a.png(filepath.Join(dir, "shell0.png"), 2)
	var files []string
	for _, n := range []string{"Tower Wizard", "Pack Opener", "nDoom", "Snake"} {
		p := filepath.Join(tmp, n+".tns")
		os.WriteFile(p, buildZehn(playerBin, n, []byte{1, 2, 3}), 0o644)
		files = append(files, p)
	}
	doc := filepath.Join(tmp, "lua.tns")
	os.WriteFile(doc, []byte("*TIMLP0700"+strings.Repeat("x", 200)), 0o644)
	for _, p := range append([]string{doc}, files...) {
		a.addFile(p)
	}
	if len(a.shell.games) != 4 || a.page != 3 || a.shell.sel != 3 {
		t.Fatal(len(a.shell.games), a.page)
	}
	a.addFile(doc)
	if a.shell.msg.kind != 2 {
		t.Fatal("document taken")
	}
	a.chooseGame(0)
	g := a.shell.current()
	a.handle(input{})
	// find the picture: it is the square drawn at zoom 8 or so
	drag := func(x0, y0, x1, y1 int) {
		a.mx, a.my = x0, y0
		a.handle(input{moved: true})
		a.handle(input{down: true})
		a.mx, a.my = x1, y1
		a.handle(input{moved: true})
		a.release(a.lost)
		a.handle(input{up: true})
	}
	was := g.lab.pix
	a.shell.color = 0x00FF00
	drag(480, 200, 520, 240)
	if g.lab.pix == was || !g.dirty || len(g.undo) != 1 {
		t.Fatal("pencil")
	}
	a.press('Z', "c")
	if g.lab.pix != was {
		t.Fatal("undo")
	}
	a.press('Y', "c")
	if g.lab.pix == was {
		t.Fatal("redo")
	}
	for i := 0; i < 5; i++ {
		b := g.lab.pix
		a.use("tool" + toolNames[i].icon)
		if a.shell.tool != i {
			t.Fatal("tool", i)
		}
		a.shell.color = uint32(0x102030 * (i + 3))
		drag(450+i*5, 150, 540, 300)
		if g.lab.pix == b {
			t.Fatal("tool does nothing", toolNames[i].hint)
		}
	}
	a.use("toolstamp")
	a.png(filepath.Join(dir, "shell1.png"), 2)
	a.use("stamp3")
	if a.modal != nil || a.shell.tool != toolStamp || a.shell.stamp != 3 {
		t.Fatal("stamp")
	}
	drag(500, 250, 500, 250)
	// a picture
	m := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for i := range m.Pix {
		m.Pix[i] = byte(i / 100)
	}
	pic := filepath.Join(tmp, "p.png")
	w, _ := os.Create(pic)
	png.Encode(w, m)
	w.Close()
	a.addFile(pic)
	if a.modal == nil {
		t.Fatal("did not ask")
	}
	a.use("modal0")
	if a.shell.msg.kind != 1 || len(a.files) != 0 {
		t.Fatal(a.shell.msg)
	}
	a.addFile(doc)
	f.open = []string{doc}
	a.use("spic")
	if a.shell.msg.kind != 2 {
		t.Fatal("not a picture")
	}
	// a pretty one for the picture of this page
	paintWizard(g)
	a.focus = "stitle"
	a.shell.title.set("")
	a.type_("Tower Wizard 2")
	a.use("ssave")
	b, _ := os.ReadFile(files[0])
	if q := labelOf(b); q == nil || q.title != "Tower Wizard 2" || g.dirty {
		t.Fatal(a.shell.msg)
	}
	a.shell.tool = toolPen
	a.chooseGame(0)
	a.handle(input{})
	a.png(filepath.Join(dir, "shell2.png"), 2)
	// closing with a label that is not saved
	a.use("sauto")
	a.close()
	if a.modal == nil || f.quits != 0 {
		t.Fatal("lost a label")
	}
	a.press(keyEsc, "")
	// to the calculator
	c.mu.Lock()
	c.plugged = true
	c.mu.Unlock()
	a.use("ssend")
	a.calm(t)
	if q := labelOf(c.files["/Tower Wizard.tns"]); q == nil || q.title != "Tower Wizard 2" {
		t.Fatal(a.calc.log.String())
	}
	a.setPage(3)
	a.shell.name.set("My Games")
	a.use("sinstall")
	a.calm(t)
	if !isShell(c.files["/Cartridge.tns"]) || c.files["/ndless/startup/cartridge.tns"] != nil || a.modal != nil {
		t.Fatal(a.calc.log.String())
	}
	a.setPage(3)
	a.use("sboot")
	a.use("sinstall")
	a.calm(t)
	if !isShell(c.files["/ndless/startup/cartridge.tns"]) || !strings.Contains(a.calc.log.String(), "opens by itself") {
		t.Fatal(a.calc.log.String())
	}
	c.files["/ndless/startup/cartridge.tns"] = []byte("old")
	a.setPage(3)
	a.use("sboot")
	a.use("sinstall") // off, but the copy that is there must not stay behind
	a.calm(t)
	if !isShell(c.files["/ndless/startup/cartridge.tns"]) {
		t.Fatal(a.calc.log.String())
	}
	// the shell's own program: opened, changed, compiled, sent
	c.files["/ndless/startup/cartridge.tns"] = []byte("old")
	a.setPage(3)
	a.outDir = tmp
	a.use("scode")
	if a.page != 1 || !strings.Contains(a.code.String(), `SHELL_NAME "My Games"`) {
		t.Fatal(a.page, a.msgs.String())
	}
	a.handle(input{})
	a.png(filepath.Join(dir, "shell3.png"), 2)
	a.press(keyF5, "")
	if a.codeFile == "" || a.msgs.notes[0].kind != 1 {
		t.Fatal(a.msgs.String())
	}
	a.use("tocalc2")
	a.calm(t)
	if !isShell(c.files["/Cartridge.tns"]) || !isShell(c.files["/ndless/startup/cartridge.tns"]) || a.modal != nil {
		t.Fatal(a.calc.log.String())
	}
	// a game that is only on the calculator
	c.files["/Games/Doom.tns"] = append(append([]byte("PRG\x00"), make([]byte, 60)...), buildZehn(playerBin, "Doom", []byte{1})...)
	a.openCalcFolder("/Games")
	a.calm(t)
	a.pickName(t, "Doom.tns")
	a.use("calclabel")
	a.calm(t)
	if g = a.shell.current(); a.page != 3 || g.remote != "/Games/Doom.tns" || g.lab.title != "Doom" {
		t.Fatal(a.calc.log.String())
	}
	a.use("sauto")
	a.use("ssend")
	a.calm(t)
	if len(readPack(c.files[packPath])) != 73 || labelOf(c.files["/Games/Doom.tns"]) != nil || a.modal != nil {
		t.Fatal(a.calc.log.String())
	}
	a.setPage(2)
	a.pickName(t, "Tetris.tns")
	a.use("calclabel")
	a.calm(t)
	if a.page != 2 || !strings.Contains(a.calc.log.String(), "document") {
		t.Fatal(a.calc.log.String())
	}
	if len(c.faults) > 0 {
		t.Fatal(c.faults)
	}
	for _, s := range [][2]int{{560, 330}, {440, 280}, {683, 384}, {1280, 720}} {
		b, _ := testApp(s[0], s[1])
		b.setLook(1)
		b.setPage(3)
		b.addGame(files[0], "", true)
		b.handle(input{})
		b.png(filepath.Join(dir, fmt.Sprint("shells", s[0], ".png")), 2)
	}
	// anything anywhere
	r := rand.New(rand.NewSource(2))
	f.open, f.saveAs = []string{pic}, filepath.Join(tmp, "out.tns")
	a.setPage(3)
	for i := 0; i < 2500; i++ {
		switch r.Intn(6) {
		case 0, 1:
			a.mx, a.my = r.Intn(a.c.w), 24+r.Intn(a.c.h-24)
			a.handle(input{down: true})
		case 2, 3:
			a.mx, a.my = r.Intn(a.c.w), r.Intn(a.c.h)
			a.handle(input{moved: true})
		case 4:
			a.handle(input{up: true})
		case 5:
			a.press([]int{keyUp, keyDown, keyEnter, keyEsc, keyTab, 'Z', 'Y'}[r.Intn(7)], []string{"", "c"}[r.Intn(2)])
		}
		if a.modal != nil && a.modal.title == "Something went wrong" {
			t.Fatal(a.modal.text)
		}
	}
	for i := 0; a.calc.busy != "" && i < 5000; i++ {
		a.handle(input{})
		time.Sleep(time.Millisecond)
	}
}

// paintWizard makes a label by hand, with the tools of the page.
func paintWizard(g *shellGame) {
	q := g.lab
	q.color = 0x5A3FA8
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			set(q, x, y, blend(0x1A1440, 0x6A3C8C, float64(y)/48))
		}
	}
	for _, s := range [][2]int{{5, 6}, {12, 14}, {40, 5}, {43, 17}, {33, 10}, {8, 24}, {29, 4}} {
		set(q, s[0], s[1], 0xFFF2B0)
	}
	for y := -5; y <= 5; y++ {
		for x := -5; x <= 5; x++ {
			if x*x+y*y < 28 {
				set(q, 38+x, 11+y, 0xFFF0C0)
			}
		}
	}
	for y := 20; y < 48; y++ {
		for x := 14; x < 30; x++ {
			c := uint32(0x5C6478)
			if (y/3+(x+y/3*2)/4)%2 == 0 {
				c = 0x6C7488
			}
			if x > 25 {
				c = blend(c, 0, .35)
			}
			set(q, x, y, c)
		}
	}
	for y := 0; y < 16; y++ {
		for x := -y * 11 / 16; x <= y*11/16; x++ {
			set(q, 22+x, 5+y, blend(0xC03A50, 0, float64(x+11)/40))
		}
	}
	for y := 26; y < 33; y++ {
		for x := 19; x < 24; x++ {
			set(q, x, y, 0xFFD860)
		}
	}
	for y := 38; y < 48; y++ {
		for x := 18; x < 26; x++ {
			set(q, x, y, 0x2A1A18)
		}
	}
	for x := 0; x < 48; x++ {
		for y := 43 + (x/5)%2; y < 48; y++ {
			if x < 18 || x > 25 {
				set(q, x, y, 0x24502C)
			}
		}
	}
	placeStamp(q, 9, 39, 34, 0x58B8FF)
	g.dirty = true
}

func TestCalcGames(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f, c := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "settings.txt")
	names := []string{"Tower Wizard", "Pack Opener", "Block Dude", "Chess", "Pong"}
	for i, n := range names {
		b := buildZehn(playerBin, n, []byte{1, 2, 3})
		if i == 1 {
			b = withLabel(b, autoLabel("Packs!", 5))
		}
		c.files["/"+[]string{"", "Games/", "Games/Old/"}[i%3]+n+".tns"] = b
	}
	c.files["/hk.tns"] = buildZehn(playerBin, "Hollow Knight", []byte{1})
	c.files["/Games/doom.wad.tns"] = make([]byte, 90000)
	c.files["/ndless/x.tns"] = buildZehn(playerBin, "hidden", []byte{1})
	c.files["/Cartridge.tns"] = buildZehnBy(clibBin, "Cartridge", shellBy, []byte{1, 2, 3, 4}) // an old one
	before := map[string]string{}
	for n, b := range c.files {
		before[n] = string(b)
	}
	untouched := func() {
		t.Helper()
		for n, b := range before {
			if n != "/Cartridge.tns" && c.files[n] != nil && string(c.files[n]) != b {
				t.Fatal("changed a game", n)
			}
		}
	}
	reads := func() int { c.mu.Lock(); defer c.mu.Unlock(); return c.reads }
	settle := func() {
		for i := 0; i < 5; i++ {
			a.calm(t)
			time.Sleep(3 * time.Millisecond)
		}
	}
	find := func(n string) *shellGame {
		t.Helper()
		for i, g := range a.shell.games {
			if strings.HasSuffix(g.remote, "/"+n+".tns") {
				a.chooseGame(i)
				return g
			}
		}
		t.Fatal("not listed", n)
		return nil
	}
	a.setPage(3)
	settle()
	// everything is listed at once, those with known names have their picture, and nothing was copied
	if reads() != 0 || !a.calc.scanned || len(a.shell.games) != 8 || find("Chess").art != 2 || len(a.shell.waiting()) != 2 {
		t.Fatal(reads(), len(a.shell.games), len(a.shell.waiting()), a.shell.msg)
	}
	a.handle(input{})
	a.png(filepath.Join(dir, "shell7.png"), 2)
	a.use("sall")
	settle()
	pack := readPack(c.files[packPath])
	if len(pack) != 72 || a.modal == nil || reads() != 1 || len(a.shell.waiting()) != 0 {
		t.Fatal(len(pack), reads(), a.shell.msg)
	}
	a.png(filepath.Join(dir, "shell6.png"), 2)
	untouched()
	a.use("modal0") // the old shell is replaced
	settle()
	if !shellReadsPack(c.files["/Cartridge.tns"]) || c.files["/ndless/startup/cartridge.tns"] != nil {
		t.Fatal(a.shell.msg)
	}
	// what the shell leaves behind after it was opened
	var l []byte
	add := func(id uint32, labeled uint16, name string) {
		l = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint32(l, id), labeled), 0)
		l = append(append(l, name...), make([]byte, 36-len(name))...)
	}
	add(6, 0, "NSHLIST1")
	add(gameID("/Tower Wizard.tns"), 0, "Tower Wizard")
	add(gameID("/Games/Pack Opener.tns"), 1, "Packs!")
	add(gameID("/Games/Old/Block Dude.tns"), 0, "Block Dude")
	add(gameID("/Chess.tns"), 0, "Chess")
	add(gameID("/Games/Pong.tns"), 0, "Pong")
	add(gameID("/hk.tns"), 0, "Hollow Knight")
	c.files[listPath] = l
	n := reads()
	a.use("sget")
	settle()
	if len(a.shell.games) != 6 || reads() != n+2 || find("Pack Opener").lab.title != "Packs!" || find("hk").art != 2 || find("hk").lab.title != "Hollow Knight" {
		t.Fatal(len(a.shell.games), reads()-n, a.shell.msg)
	}
	// labels for two of them, one saved and one not, sent together
	g := find("Tower Wizard")
	paintWizard(g)
	a.use("ssave")
	find("Pong")
	a.use("sauto")
	if n := len(a.shell.waiting()); n != 2 {
		t.Fatal(n)
	}
	find("Tower Wizard")
	a.handle(input{})
	a.png(filepath.Join(dir, "shell4.png"), 2)
	// the app is closed before sending: the saved one is remembered
	b, _ := testApp(960, 540)
	b.settings, b.calc.bus = a.settings, c
	c.mu.Lock()
	c.resumed = true
	c.mu.Unlock()
	a.dropLink(nil) // the first app lets go of the calculator
	b.setPage(3)
	for i := 0; i < 5; i++ {
		b.calm(t)
		time.Sleep(3 * time.Millisecond)
	}
	if n := len(b.shell.waiting()); n != 1 || to565(b.shell.waiting()[0].lab.color) != to565(g.lab.color) {
		t.Fatal("forgot a label", n, b.shell.msg)
	}
	b.dropLink(nil)
	a.use("sget")
	settle()
	a.use("sall")
	settle()
	pack = readPack(c.files[packPath])
	if len(a.shell.waiting()) != 0 || len(pack) != 74 || a.page != 3 || a.modal != nil || a.shell.msg.kind != 1 {
		t.Fatal(a.shell.msg, len(a.shell.waiting()), len(pack))
	}
	untouched()
	// it is still there the next time, and one more label keeps the others
	a.use("sget")
	settle()
	if find("Tower Wizard").auto || to565(find("Tower Wizard").lab.pix[100]) != to565(g.lab.pix[100]) {
		t.Fatal("lost the label")
	}
	find("hk")
	a.use("sauto")
	a.use("ssend")
	settle()
	if pack = readPack(c.files[packPath]); len(pack) != 75 {
		t.Fatal(len(pack), a.shell.msg)
	}
	// deleted on the calculator: gone from the list, and from the file the next time it is sent
	delete(c.files, "/Games/Pong.tns")
	a.use("sget")
	settle()
	if len(a.shell.games) != 5 {
		t.Fatal("a deleted game stays", len(a.shell.games))
	}
	find("Chess")
	a.use("sauto")
	a.use("sall")
	settle()
	if pack = readPack(c.files[packPath]); len(pack) != 75 {
		t.Fatal(len(pack))
	}
	// Label on the Calculator page: a Lua document gets a version of its own, a new file
	lua := buildTNS("function on.paint(gc) end")
	c.files["/Snake.tns"] = lua
	a.setPage(2)
	a.use("calcfresh")
	settle()
	a.pickName(t, "Snake.tns")
	a.handle(input{})
	a.use("calclabel")
	settle()
	if g := a.shell.current(); a.page != 3 || g == nil || !g.fresh || g.lab.title != "Snake" {
		t.Fatal(a.calc.log.String())
	}
	a.use("sall")
	settle()
	if b := c.files["/Snake (Ndless).tns"]; !isNative(b) || !bytes.Equal(c.files["/Snake.tns"], lua) || len(a.shell.waiting()) != 0 {
		t.Fatal(a.shell.msg)
	}
	// and a known game is chosen without reading it
	n = reads()
	a.setPage(2)
	settle()
	a.pickName(t, "hk.tns")
	a.handle(input{})
	a.use("calclabel")
	settle()
	if a.page != 3 || a.shell.current().remote != "/hk.tns" || reads() != n {
		t.Fatal(a.page, reads()-n)
	}
	untouched()
	if len(c.faults) > 0 || f.quits > 0 {
		t.Fatal(c.faults)
	}
	c.unplug()
	a.calc.looked = time.Time{}
	settle()
	if a.calc.on || a.shell.msg.kind != 2 {
		t.Fatal(a.shell.msg)
	}
	find("hk")
	a.use("sauto")
	a.use("sall")
	settle()
	if !strings.Contains(a.shell.msg.text, "Connect") || len(a.shell.waiting()) != 1 {
		t.Fatal(a.shell.msg)
	}
}

// TestOldCopies: versions up to 2.10 copied whole games. Their names and labels are used once, then the copies go.
func TestOldCopies(t *testing.T) {
	a, _, c := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "settings.txt")
	b := buildZehn(playerBin, "Hollow Knight", []byte{1})
	c.files["/hk.tns"], c.files["/my.tns"] = b, buildZehn(playerBin, "My Game", []byte{1})
	var date int64
	for _, f := range c.kids("/") {
		if f.name == "hk.tns" {
			date = f.date
		}
	}
	at := func(n string, size int) string {
		h := fnv.New64a()
		fmt.Fprintf(h, "/%s.tns|%d|%d", n, size, date)
		return filepath.Join(a.copyDir(), fmt.Sprintf("%016x %s.tns", h.Sum64(), n))
	}
	os.MkdirAll(a.copyDir(), 0o755)
	os.WriteFile(at("hk", len(b)), b, 0o644)
	mine := autoLabel("Mine", 3)
	os.WriteFile(at("my", len(c.files["/my.tns"])), withLabel(c.files["/my.tns"], mine), 0o644)
	os.WriteFile(at("my", len(c.files["/my.tns"]))+".unsent", nil, 0o644)
	os.WriteFile(at("Notes", len(c.files["/Notes.tns"]))+".no2", nil, 0o644)
	run := func() {
		a.setPage(3)
		for i := 0; i < 5; i++ {
			a.calm(t)
			time.Sleep(3 * time.Millisecond)
		}
	}
	run()
	var got []string
	for _, g := range a.shell.games {
		got = append(got, fmt.Sprint(g.lab.title, g.art, g.unsent))
	}
	if s := strings.Join(got, ","); !strings.Contains(s, "Hollow Knight2 false") || !strings.Contains(s, "Mine0 true") || strings.Contains(s, "Notes") {
		t.Fatal(s)
	}
	l1 := append(append([]byte{1, 0, 0, 0, 0, 0, 0, 0}, "NSHLIST1"...), make([]byte, 28)...)
	l1 = append(append(binary.LittleEndian.AppendUint32(l1, gameID("/my.tns")), 0, 0, 0, 0), append([]byte("My Game"), make([]byte, 29)...)...)
	c.files[listPath] = l1
	a.calc.scanned = false
	run()
	l, _ := os.ReadDir(a.copyDir())
	if len(l) != 1 || l[0].Name() != "waiting.pack" {
		t.Fatal(l)
	}
}

func TestArt(t *testing.T) {
	if len(artNames) != 72 {
		t.Fatal(len(artNames))
	}
	dir := t.TempDir()
	a, _ := testApp(960, 540)
	for i, n := range []string{"Chess", "Hollow Knight: Fungal Wastes", "2 3 4 Players", "Something Else", "UNO", "Plants vs. Zombies"} {
		b := buildZehn(playerBin, n, []byte{1})
		if n == "UNO" { // has a label already
			b = withLabel(b, autoLabel("UNO", 7))
		}
		f := filepath.Join(dir, string(rune('a'+i))+".tns")
		os.WriteFile(f, b, 0o644)
		a.addGame(f, "", false)
	}
	a.setPage(3)
	a.handle(input{})
	if n := len(a.shell.bare()); n != 4 {
		t.Fatal(n)
	}
	mine := a.shell.games[4].lab.pix
	a.use("sart")
	if len(a.shell.bare()) != 0 || !a.shell.games[1].dirty || a.shell.games[3].dirty || a.shell.games[4].lab.pix != mine || a.shell.games[1].lab.title != "Hollow Knight: Fungal Wastes" {
		t.Fatal(a.shell.msg)
	}
	if s := os.Getenv("SHOTS"); s != "" {
		a.handle(input{})
		a.png(filepath.Join(s, "art.png"), 2)
	}
	if !a.saveLabel(a.shell.games[0]) {
		t.Fatal(a.shell.msg)
	}
	if b, _ := os.ReadFile(a.shell.games[0].path); labelOf(b).pix[24*48+20] == autoLabel("Chess", 0).pix[24*48+20] {
		t.Fatal("not stored")
	}
	if g := (&shellGame{remote: "/x/gpsp_libretro.tns", lab: &label{}}); artFor(g) == nil {
		t.Fatal("by file name")
	}
}
