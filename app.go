package main

// The whole interface, drawn by the program itself. app_windows.go and app_linux.go only show the picture and pass on keys and the mouse.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	keyBack, keyTab, keyEnter, keyEsc, keySpace         = 8, 9, 13, 27, 32
	keyPageUp, keyPageDown, keyEnd, keyHome             = 33, 34, 35, 36
	keyLeft, keyUp, keyRight, keyDown, keyDelete        = 37, 38, 39, 40, 46
	keyF1, keyF5, keyF6, keyF7, keyF11                  = 0x70, 0x74, 0x75, 0x76, 0x7A
	keyPlus, keyMinus, keyNumPlus, keyNumMinus, keyNum0 = 0xBB, 0xBD, 0x6B, 0x6D, 0x60
)

// input is one thing the user did.
type input struct {
	down, up, moved  bool
	double           bool
	wheel            int
	key              int
	r                rune
	ctrl, shift, alt bool
	keyUp            int  // a key was let go
	blur             bool // another window has the keyboard now
}

type platform interface {
	openFiles(title, filter string, multi bool) []string
	saveFile(title, name, filter, ext string) string
	pickFolder(title string) string
	clipboard() string
	setClipboard(s string)
	openFolder(path string)
	minimize()
	setFull(on bool)
	beep(ok bool)
	quit()
	restart(exe string, args, env []string) error
	wake() // draw again soon; background work has news
}

type look struct {
	name, hint                          string
	dark, custom                        bool
	front, side, key                    uint32 // the handheld itself
	bar, barHi, barText, barDim         uint32
	bg, dot, panel, line, text, dim     uint32
	accent, accentHi, accentLo, accText uint32
	btn, btnHi, btnLo, btnText          uint32
	sel, selText, curLine               uint32
	good, bad, warn                     uint32
	code                                [6]uint32
}

// The two color pairs the TI-Nspire CX II comes in: white with black sides, and black with blue sides (CAS).
var looks = [2]look{
	{name: "CX II", hint: "White + black", front: 0xF6F7F9, side: 0x16181C, key: 0x8B929C,
		bar: 0x16181C, barHi: 0x343941, barText: 0xF6F7F9, barDim: 0x9AA1AB,
		bg: 0xE3E6EA, dot: 0xD3D7DD, panel: 0xFBFCFD, line: 0x16181C, text: 0x16181C, dim: 0x666D77,
		accent: 0x23272E, accentHi: 0x4A515C, accentLo: 0x0A0C0F, accText: 0xFFFFFF,
		btn: 0xEDEFF2, btnHi: 0xFFFFFF, btnLo: 0xB4BAC3, btnText: 0x16181C,
		sel: 0xB9D7F5, selText: 0x16181C, curLine: 0xF0F3F6, good: 0x1D7A3A, bad: 0xC02626, warn: 0x9A5B00,
		code: [6]uint32{0x16181C, 0x1450A8, 0x1D7A3A, 0x7A828D, 0xA0410D, 0x7A2A9E}},
	{name: "CX II CAS", hint: "Black + blue", dark: true, front: 0x15171B, side: 0x1C6FD6, key: 0x5A6270,
		bar: 0x1559B3, barHi: 0x2E86F0, barText: 0xFFFFFF, barDim: 0xB9D5F8,
		bg: 0x0D0F13, dot: 0x181C23, panel: 0x15181E, line: 0x2A7BE0, text: 0xE9EEF5, dim: 0x8B96A6,
		accent: 0x1C6FD6, accentHi: 0x5AA5FF, accentLo: 0x0D3F80, accText: 0xFFFFFF,
		btn: 0x242A33, btnHi: 0x3B4552, btnLo: 0x0A0C0F, btnText: 0xE9EEF5,
		sel: 0x1D4F8F, selText: 0xFFFFFF, curLine: 0x1B2028, good: 0x5BD383, bad: 0xFF7B72, warn: 0xF0B45A,
		code: [6]uint32{0xE9EEF5, 0x6CB2FF, 0x7FDB97, 0x77818F, 0xF5B97A, 0xD9A2FF}},
}

type note struct {
	text string
	kind byte   // 0 plain, 1 good, 2 bad, 3 warning, 4 dim
	line int    // of the program, for messages from the compiler
	file string // when it is not the one in the editor
}

type textView struct {
	notes []note
	top   int
	rows  []note // broken into lines
	cols  int
}

func (v *textView) set(n ...note) { v.notes, v.top, v.cols = n, 0, 0 }
func (v *textView) String() string {
	var s []string
	for _, n := range v.notes {
		s = append(s, n.text)
	}
	return strings.Join(s, "\r\n")
}

type modal struct {
	title, text string
	buttons     []string
	then        func(int) // -1 when closed with Esc
	help        *textView
	colors      *colorEdit
	settings    *settingsView
	entry       *textEdit                      // one line to fill in
	pic         *screenPic                     // the calculator's screen
	draw        func(in rect4, done func(int)) // anything else, in a window of w by h
	w, h        int
}

type app struct {
	c          *canvas
	p          platform
	l          *look
	in         input
	mx         int
	my         int
	page       int
	look       int
	customs    []custom
	prefs      prefs
	settingsAt int
	last       string // the program open last time
	lookEnd    int    // right end of the color buttons
	copies     string // folder with copies of the calculator's games
	settings   string // where settings are kept, empty for nowhere
	zoom       int    // added to the automatic size
	full       bool
	blink      bool

	active  string // pressed with the mouse
	focus   string
	order   []string
	inModal bool
	modal   *modal
	todo    []func()
	task    func() // runs after the screen has been drawn once more
	grab    int
	lastAt  time.Time
	lastX   int
	lastY   int
	hint    string

	files   []string
	picked  map[int]bool
	pivot   int
	fileTop int
	screen  int
	combine bool
	outDir  string
	log     textView
	made    string // folder of the last result
	madeAll []string

	code     *textEdit
	name     *textEdit
	lang     language
	srcFile  string
	far      *farFile // the file of the calculator that is open
	msgs     textView
	codeMade string
	codeFile string

	mine   mineView
	sdk    sdkView
	calc   calcView
	shell  shellView
	test   testView
	blocks blockView
	emu    emuView
	box    inbox
}

const pages = 5

var noText string
var examples = [6]*string{&exampleC, &exampleLua, &exampleBasic, &noText, &exampleCpp, &exampleAsm}
var langNames = [7]string{"C", "Lua", "TI-BASIC", "Text", "C++", "Assembly", "Project"}
var langOrder = [5]language{langC, langCpp, langAsm, langLua, langBasic}
var langHints = [6]string{"Fast games. Needs Ndless.", "No Ndless needed.", "No Ndless needed.", "", "Built with GCC. Needs Ndless.", "Built with GCC. Needs Ndless."}
var langExt = [6]string{".c", ".lua", ".txt", ".txt", ".cpp", ".S"}
var langFilter = [6]string{"C programs|*.c;*.h|All files|*.*||", "Lua programs|*.lua|All files|*.*||", "TI-BASIC text|*.txt|All files|*.*||", "Text|*.txt;*.py|All files|*.*||", "C++ programs|*.cpp;*.cc;*.cxx;*.h;*.hpp|All files|*.*||", "Assembly|*.S;*.s;*.asm;*.inc|All files|*.*||"}

const exampleNote = "This is an example. Change it, or press New for an empty page. F5 compiles it."

func newApp(p platform) *app {
	a := &app{p: p, l: &looks[0], picked: map[int]bool{}, full: true, blink: true, focus: "code", pivot: -1}
	a.code, a.name = newEdit(false), newEdit(true)
	a.calc.bus, a.calc.path, a.calc.picked, a.calc.pivot = theBus, "/", map[int]bool{}, -1
	a.shell.title, a.shell.name, a.shell.color = newEdit(true), newEdit(true), 0xC02030
	a.shell.title.maxSize, a.shell.name.maxSize = 31, 23
	a.shell.name.set("Cartridge")
	a.shell.msg = note{text: "Give your games a picture and start them from a shell of their own. Press F1 for how it works.", kind: 4}
	a.calc.log.set(note{text: "Connect a TI-Nspire CX II with its USB cable to see its files, send .tns files to it and save files from it.", kind: 4})
	a.prefs = defaultPrefs()
	a.applyPrefs()
	a.name.maxSize = 40
	a.name.set("game")
	a.code.set(exampleC)
	a.log.set(note{text: "Add TI-83 / TI-84 files and press Convert. Add a game's level files (.8xv) together with it.", kind: 4})
	a.msgs.set(note{text: exampleNote, kind: 4})
	return a
}

/* ---- settings ---- */

func settingsFile() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "NspireTools", "settings.txt")
}

func (a *app) loadSettings(file string) {
	a.settings = file
	b, _ := os.ReadFile(file)
	chosen := 0
	for _, l := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		n, _ := strconv.Atoi(v)
		if a.prefs.read(k, v) {
			continue
		}
		switch k {
		case "last":
			a.last = v
		case "look":
			chosen = n
		case "colors":
			m, x, _ := strings.Cut(v, ",")
			c1, ok1 := parseHex(m)
			c2, ok2 := parseHex(x)
			if ok1 && ok2 && len(a.customs) < maxCustom {
				a.customs = append(a.customs, custom{c1, c2})
			}
		case "gccfolder":
			a.sdk.folder = v
		case "project":
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				a.sdk.proj = v
			}
		case "shellname":
			a.shell.name.set(v)
		case "shellauto":
			a.shell.auto = n != 0
		case "zoom":
			a.zoom = max(-4, min(4, n))
		case "full":
			a.full = n != 0
		case "page":
			a.page = max(0, min(pages-1, n))
		case "folder":
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				a.outDir = v
			}
		}
	}
	a.setLook(chosen)
	a.applyPrefs()
	if a.prefs.start > 0 {
		a.page = a.prefs.start - 1
	}
}
func (a *app) saveSettings(file string) {
	if file == "" {
		return
	}
	os.MkdirAll(filepath.Dir(file), 0o755)
	own := ""
	for _, c := range a.customs {
		own += "colors=" + hexOf(c.main) + "," + hexOf(c.accent) + "\n"
	}
	os.WriteFile(file, []byte(own+fmt.Sprintf("shellname=%s\nshellauto=%d\nlook=%d\nzoom=%d\nfull=%d\npage=%d\nfolder=%s\nlast=%s\ngccfolder=%s\nproject=%s\n", a.shell.name.String(), b2u(a.shell.auto), a.look, a.zoom, b2u(a.full), a.page, a.outDir, a.srcFile, a.sdk.folder, a.sdk.proj)+a.prefs.text()), 0o644)
}

// store writes the settings right away, so that new colors are not lost.
func (a *app) store() { a.saveSettings(a.settings) }

// scaleFor picks how many screen pixels one drawn pixel takes.
func (a *app) scaleFor(w, h int) int {
	if a.test.big && a.modal == nil { // the real pixels, so that the calculator's fit as often as possible
		return 1
	}
	s := max(2, h/450)
	for s > 1 && (w/s < 560 || h/s < 330) {
		s--
	}
	s = max(1, s+a.zoom)
	for s > 1 && (w/s < 520 || h/s < 320) {
		s--
	}
	return s
}

/* ---- the loop ---- */

// handle takes one input, lets the interface react, and leaves a fresh picture in a.c.
func (a *app) handle(in input) {
	defer func() {
		if r := recover(); r != nil {
			a.inModal, a.todo, a.active = false, nil, ""
			a.modal = &modal{title: "Something went wrong", text: fmt.Sprintf("NspireTools ran into a problem: %v\n\nYour program is still in the editor. Save it, then close and open the app.", r), buttons: []string{"OK"}}
			a.in = input{}
			a.c.clip = rect4{0, 0, a.c.w, a.c.h}
			a.draw()
		}
	}()
	if in.down {
		now := time.Now()
		in.double = now.Sub(a.lastAt) < 400*time.Millisecond && abs(a.mx-a.lastX) < 3 && abs(a.my-a.lastY) < 3
		a.lastAt, a.lastX, a.lastY = now, a.mx, a.my
		if in.double {
			a.lastAt = time.Time{}
		}
	}
	if in.down || in.key != 0 || in.r != 0 {
		a.blink = true
	}
	a.pump()
	a.in = in
	a.draw()
	if in.up {
		a.active = ""
	}
	a.in = input{}
	for n := 0; len(a.todo) > 0 && n < 50; n++ {
		f := a.todo[0]
		a.todo = a.todo[1:]
		f()
	}
	a.draw()
}

// release lets go of the mouse. Windows answers at once that the mouse was lost, which must not cancel
// the click that is just ending, so the button under it is remembered.
func (a *app) release(letGo func()) {
	id := a.active
	letGo()
	a.active = id
}

// lost is called when another window takes the mouse in the middle of a click.
func (a *app) lost() { a.active = "" }

func (a *app) runTask() bool {
	if a.task == nil {
		return false
	}
	t := a.task
	a.task = nil
	a.do(t)
	a.handle(input{})
	return true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (a *app) do(f func()) { a.todo = append(a.todo, f) }
func (a *app) live() bool  { return a.modal == nil || a.inModal }
func (a *app) over(r rect4) bool {
	return a.live() && r.has(a.mx, a.my) && a.c.clip.has(a.mx, a.my)
}

func (a *app) ask(title, text string, buttons []string, then func(int)) {
	a.modal = &modal{title: title, text: text, buttons: buttons, then: then}
	a.focus = "modal0"
}
func (a *app) say(title, text string) { a.ask(title, text, []string{"OK"}, nil) }

func (a *app) draw() {
	c, l := a.c, a.l
	a.order, a.hint = a.order[:0], ""
	if t := &a.test; a.page != 1 || !t.open {
		a.stopTest()
		t.big = false
	} else if t.big {
		a.testBig()
		a.keys()
		if a.modal != nil {
			a.drawModal()
		}
		return
	}
	c.fill(0, 0, c.w, c.h, l.bg)
	for y := 26; y < c.h; y += 6 { // graph paper dots
		for x := 8; x < c.w-6; x += 6 {
			c.dot(x, y, l.dot)
		}
	}
	c.fill(0, 0, 5, c.h, l.side)
	c.fill(c.w-5, 0, 5, c.h, l.side)
	a.topBar()
	body := rect4{11, 28, c.w - 22, c.h - 28 - 16}
	switch a.page {
	case 0:
		a.convertPage(body)
	case 1:
		a.writePage(body)
	case 2:
		a.calcPage(body)
	case 4:
		a.emuPage(body)
	default:
		a.shellPage(body)
	}
	a.keys()
	c.fill(5, c.h-13, c.w-10, 13, l.bar)
	h := a.hint
	if h == "" && a.prefs.tips {
		h = [pages]string{"Drag files anywhere into this screen.   Ctrl+Tab other page   F11 window   Ctrl +/- size", "F5 compile   F6 test   Ctrl+S save   Ctrl+Z undo   F1 help   Ctrl+Tab other page   F11 window   Ctrl +/- size",
			"Enter open   Backspace up   F2 rename   Delete   F5 refresh   Ctrl+A all   Ctrl+Tab other page",
			"Drag a game or a picture here   Ctrl+Z undo   Ctrl+S save   F1 help   Ctrl+Tab other page",
			"Up / down choose   Drag games here to send them   F1 help   Ctrl+Tab other page   F11 window"}[a.page]
		if a.page == 1 && a.test.open {
			h = "F5 again   F6 pause   F4 big screen   F7 back   F8 picture   F2 menu   F3 doc   Home on   F1 help"
		} else if a.page == 1 && !a.sdk.open && !a.mine.open && a.showsBlocks() {
			h = "F5 compile   F6 test   Ctrl+Z undo   Delete   Ctrl+C / V copy   Enter fill in   Ctrl+up / down move   F1 help"
		} else if a.page == 1 && a.sdk.open {
			h = "Enter open   F5 build the project   F6 test it   F1 help   Ctrl+Tab other page   F11 window"
		} else if a.page == 1 && a.mine.open {
			h = "Enter edit   F6 test   Ctrl+click pick more   Delete remove   F1 help   Ctrl+Tab other page   F11 window"
		}
	}
	c.text(12, c.h-10, fit(h, (c.w-24)/cellW, false), l.barDim)
	if a.modal != nil {
		a.drawModal()
	}
	if a.in.key == keyTab && !a.in.ctrl && len(a.order) > 0 {
		at := -1
		for i, id := range a.order {
			if id == a.focus {
				at = i
			}
		}
		n := len(a.order)
		if a.in.shift {
			at = (max(at, 0) + n - 1) % n
		} else {
			at = (at + 1) % n
		}
		a.focus = a.order[at]
	}
}

func (a *app) keys() { // shortcuts for the whole app
	in := &a.in
	if in.key == 0 || !a.live() {
		return
	}
	k := in.key
	in.key = 0
	switch {
	case k == keyF11:
		a.do(func() { a.full = !a.full; a.p.setFull(a.full) })
	case k == keyF1:
		a.do(a.showHelp)
	case a.page == 1 && a.mine.open && (k == keyF5 || in.ctrl && k == 'S'):
		a.mine.looked = time.Time{}
	case a.page == 1 && a.sdk.open && k == keyF5:
		a.do(func() { a.test.next = false; a.buildProject() })
	case k == keyF5 && a.page == 1:
		a.do(func() { a.test.next = false; a.compile() })
	case k == keyF6 && a.page == 1 && a.mine.open:
		a.do(a.testMine)
	case k == keyF6 && a.page == 1 && a.sdk.open:
		a.do(a.testProject)
	case k == keyF6 && a.page == 1:
		a.do(a.testCode)
	case k == keyF5 && a.page == 2:
		a.do(a.refreshCalc)
	case a.page == 3 && in.ctrl && (k == 'Z' || k == 'Y'):
		redo := k == 'Y' || in.shift
		a.do(func() { a.undoLabel(redo) })
	case a.page == 3 && (k == keyF5 || in.ctrl && k == 'S'):
		a.do(func() { a.saveLabel(a.shell.current()) })
	case a.page == 3 && in.ctrl && k == 'O':
		a.focus = "sadd"
	case k == keyF5:
		a.do(a.convert)
	case in.ctrl && k == 0xBC:
		a.do(a.openSettings)
	case in.ctrl && k == keyTab:
		step := 1
		if in.shift {
			step = pages - 1
		}
		a.do(func() { a.setPage((a.page + step) % pages) })
	case in.ctrl && (k == keyPlus || k == keyNumPlus):
		a.do(func() { a.zoom = min(4, a.zoom+1) })
	case in.ctrl && (k == keyMinus || k == keyNumMinus):
		a.do(func() { a.zoom = max(-4, a.zoom-1) })
	case in.ctrl && (k == '0' || k == keyNum0):
		a.do(func() { a.zoom = 0 })
	case in.ctrl && k == 'S' && a.page == 1:
		again := in.shift
		a.do(func() { a.save(again, nil) })
	case in.ctrl && k == 'O' && a.page == 1:
		a.do(a.openDialog)
	case in.ctrl && k == 'N' && a.page == 1:
		a.do(a.newProgram)
	case in.ctrl && k == 'O' && a.page == 2:
		if a.calc.on && a.calc.busy == "" {
			a.do(a.sendDialog)
		}
	case in.ctrl && k == 'O':
		a.do(a.addDialog)
	default:
		in.key = k
	}
}

func (a *app) setPage(n int) {
	a.page = n
	a.focus = a.home()
	a.calc.looked = time.Time{}
}

// home is where the keyboard starts on a page.
func (a *app) home() string {
	if a.page == 1 && a.mine.open {
		return "mylist"
	}
	if a.page == 1 && a.sdk.open {
		return "sdkfiles"
	}
	if a.page == 1 && a.test.open {
		return "test"
	}
	if a.page == 1 && a.showsBlocks() {
		return "blocks"
	}
	return [pages]string{"add", "code", "calc", "sgames", "emus"}[a.page]
}

var pageNames = [pages]string{"Convert", "Write", "Calculator", "Shell", "Emulators"}
var pageHints = [pages]string{"TI-83 and TI-84 games become .tns files", "make your own programs and games", "files on the TI-Nspire", "a menu for your games, with pictures", "play the games of old consoles on the calculator"}

func (a *app) topBar() {
	c, l := a.c, a.l
	c.fill(0, 0, c.w, 22, l.bar)
	c.fill(0, 22, c.w, 1, l.barHi)
	c.calculator(9, 3, l.front, map[bool]uint32{true: l.barHi, false: l.side}[l.side == l.bar], l.key)
	x := 102
	if c.w < 620 { // the tabs need the room
		x = 27
	} else {
		c.text(26, 8, "NspireTools", l.barText)
	}
	for i, t := range pageNames {
		on := a.page == i
		if c.w < 790 && t == "Calculator" {
			t = "Calc"
		} else if c.w < 790 && t == "Emulators" {
			t = "Emu"
		}
		r := rect4{x, 5, cells(t)*cellW + 28, 18}
		if a.over(r) {
			a.hint = pageNames[i] + ": " + pageHints[i]
		}
		if on {
			c.fill(r.x+1, r.y, r.w-2, r.h, l.bg)
			c.fill(r.x, r.y+1, r.w, r.h-1, l.bg)
			c.text(r.x+22, 10, t, l.text)
		} else {
			f := l.barHi
			if a.over(r) {
				f = l.accentHi
			}
			c.fill(r.x+1, r.y+1, r.w-2, r.h-2, f)
			c.fill(r.x, r.y+2, r.w, r.h-3, f)
			c.text(r.x+22, 10, t, l.barText)
		}
		c.logo(r.x+5, 7, i)
		if a.over(r) && a.in.down {
			a.do(func() { a.setPage(i) })
		}
		x += r.w + 3
	}
	left := x + 4
	x = c.w - 8
	for _, b := range []struct {
		icon, hint string
		f          func()
	}{{"close", "Close NspireTools", a.close}, {"window", "Full screen or window (F11)", func() { a.full = !a.full; a.p.setFull(a.full) }}, {"min", "Minimize", func() { a.p.minimize() }}} {
		x -= 18
		r := rect4{x, 3, 16, 16}
		if a.over(r) {
			f := l.barHi
			if b.icon == "close" {
				f = 0xC02626
			}
			c.fill(r.x, r.y, r.w, r.h, f)
			a.hint = b.hint
			if a.in.down {
				a.active = b.icon
			}
			if a.in.up && a.active == b.icon {
				a.do(b.f)
			}
		}
		c.icon(r.x+4, r.y+4, b.icon, l.barText, 1)
	}
	x -= 78
	if a.button("update", rect4{x, 3, 72, 16}, "Update", "update", true, false) {
		a.do(a.checkUpdate)
	}
	wide := c.w >= 760
	w := 20
	if wide {
		w = 78
	}
	x -= w + 4
	if a.button("settings", rect4{x, 3, w, 16}, map[bool]string{true: "Settings"}[wide], "settings", true, false) {
		a.do(a.openSettings)
	}
	if a.over(rect4{x, 3, w, 16}) {
		a.hint = "Settings (Ctrl+comma)"
	}
	a.lookEnd = x - 4
	x = a.lookButtons(a.lookEnd, left)
	if x > left+50 {
		c.text(x-46, 8, "v"+version, l.barDim)
	}
}

/* ---- widgets ---- */

func (a *app) focusBox(id string, r rect4) {
	if a.focus == id && a.live() {
		c := a.c
		for x := r.x + 2; x < r.x+r.w-2; x += 2 {
			c.dot(x, r.y+2, a.l.dim)
			c.dot(x, r.y+r.h-3, a.l.dim)
		}
		for y := r.y + 2; y < r.y+r.h-2; y += 2 {
			c.dot(r.x+2, y, a.l.dim)
			c.dot(r.x+r.w-3, y, a.l.dim)
		}
	}
}

// pressed handles mouse and keyboard for anything that works like a button.
func (a *app) pressed(id string, r rect4) (hit, held bool) {
	if !a.live() {
		return
	}
	a.order = append(a.order, id)
	over := a.over(r)
	if over && a.in.down {
		a.active = id
	}
	held = a.active == id && over
	hit = held && a.in.up
	if a.focus == id && (a.in.key == keyEnter || a.in.key == keySpace) && !a.in.ctrl {
		hit = true
		a.in.key = 0
		a.in.r = 0
	}
	return
}

func (a *app) button(id string, r rect4, label, icon string, enabled, primary bool) bool {
	c, l := a.c, a.l
	hit, held := false, false
	if enabled {
		hit, held = a.pressed(id, r)
	}
	face, hi, lo, txt := l.btn, l.btnHi, l.btnLo, l.btnText
	if primary {
		face, hi, lo, txt = l.accent, l.accentHi, l.accentLo, l.accText
	}
	if enabled && a.over(r) && !held {
		face = hi
		if primary || !a.l.dark {
			face = mix(face, map[bool]uint32{true: l.accent, false: l.btn}[primary])
		}
	}
	if !enabled {
		txt = mix(l.dim, l.btn)
		if primary {
			face, hi, lo = l.btn, l.btnHi, l.btnLo
		}
	}
	if held {
		hi, lo = lo, face
	}
	c.fill(r.x+1, r.y+1, r.w-2, r.h-2, face)
	c.frame(r, l.line)
	c.fill(r.x+1, r.y+1, r.w-2, 1, hi)
	c.fill(r.x+1, r.y+1, 1, r.h-2, hi)
	c.fill(r.x+1, r.y+r.h-2, r.w-2, 1, lo)
	c.fill(r.x+r.w-2, r.y+1, 1, r.h-2, lo)
	size := 1
	w := cells(label) * cellW
	if primary && r.h >= 26 && w*2+34 < r.w {
		size, w = 2, w*2
	}
	iw := 0
	if icon != "" {
		iw = 8
		if label != "" {
			iw = 12 * size
		}
	}
	if w+iw > r.w-6 {
		label = fit(label, (r.w-6-iw)/cellW, false)
		w = cells(label) * cellW
	}
	x, y := r.x+(r.w-w-iw+1)/2, r.y+(r.h-7*size)/2
	if held {
		x, y = x+1, y+1
	}
	if icon != "" {
		c.icon(x, r.y+(r.h-8*size)/2+int(b2u(held)), icon, txt, size)
	}
	c.textSize(x+iw, y, label, txt, size)
	a.focusBox(id, r)
	return hit
}

func mix(a, b uint32) uint32 { return (a>>1)&0x7F7F7F + (b>>1)&0x7F7F7F }

func (a *app) panel(r rect4, title string) rect4 {
	c, l := a.c, a.l
	c.fill(r.x+2, r.y+2, r.w, r.h, l.btnLo) // hard shadow
	c.fill(r.x+1, r.y+1, r.w-2, r.h-2, l.panel)
	c.frame(r, l.line)
	in := r.inset(1)
	if title != "" {
		c.fill(r.x+1, r.y+1, r.w-2, 12, l.accent)
		c.text(r.x+6, r.y+4, fit(title, (r.w-12)/cellW, false), l.accText)
		in.y += 12
		in.h -= 12
	}
	return in
}

func (a *app) choice(id string, r rect4, label string, on, box bool) bool {
	c, l := a.c, a.l
	hit, _ := a.pressed(id, r)
	b := rect4{r.x, r.y + (r.h-9)/2, 9, 9}
	c.fill(b.x+1, b.y+1, 7, 7, l.panel)
	if box {
		c.fill(b.x, b.y, 9, 9, l.line)
		c.fill(b.x+1, b.y+1, 7, 7, l.panel)
	} else {
		c.frame(b, l.line)
		c.dot(b.x+1, b.y+1, l.line)
		c.dot(b.x+7, b.y+1, l.line)
		c.dot(b.x+1, b.y+7, l.line)
		c.dot(b.x+7, b.y+7, l.line)
	}
	if on {
		c.fill(b.x+3, b.y+3, 3, 3, l.accent)
		if box {
			c.fill(b.x+2, b.y+2, 5, 5, l.accent)
		} else {
			c.fill(b.x+2, b.y+3, 5, 3, l.accent)
			c.fill(b.x+3, b.y+2, 3, 5, l.accent)
		}
	}
	col := l.text
	if a.over(r) {
		col = l.code[cWord]
	}
	c.text(r.x+14, r.y+(r.h-7)/2, fit(label, (r.w-14)/cellW, false), col)
	if a.focus == id && a.live() {
		c.fill(r.x+14, r.y+(r.h-7)/2+9, min(cells(label)*cellW, r.w-14), 1, l.dim)
	}
	return hit
}

// scroll draws a bar and returns the new position.
func (a *app) scroll(id string, r rect4, pos, total, seen int) int {
	c, l := a.c, a.l
	limit := max(0, total-seen)
	pos = max(0, min(pos, limit))
	c.fill(r.x, r.y, r.w, r.h, l.curLine)
	if limit == 0 {
		return pos
	}
	k := max(10, r.h*seen/total)
	at := r.y + (r.h-k)*pos/limit
	if a.live() {
		if a.in.down && a.over(r) {
			a.active = id
			a.grab = a.my - at
			if a.grab < 0 || a.grab >= k {
				a.grab = k / 2
			}
		}
		if a.active == id && r.h > k {
			pos = max(0, min(limit, ((a.my-a.grab-r.y)*limit+(r.h-k)/2)/(r.h-k)))
			at = r.y + (r.h-k)*pos/limit
		}
	}
	face := l.btnLo
	if a.l.dark {
		face = l.btnHi
	}
	if a.active == id {
		face = l.accent
	}
	c.fill(r.x+1, at, r.w-2, k, face)
	return pos
}

func (a *app) wheel(r rect4, pos *int) {
	if a.in.wheel != 0 && a.over(r) && !a.in.ctrl {
		*pos -= a.in.wheel * 3
	}
}

func (a *app) view(id string, r rect4, v *textView) {
	c, l := a.c, a.l
	cols := (r.w - 16) / cellW
	if v.cols != cols {
		v.cols, v.rows = cols, nil
		for _, n := range v.notes {
			for _, t := range wrap(n.text, cols) {
				v.rows = append(v.rows, note{t, n.kind, n.line, n.file})
			}
		}
	}
	seen := max(1, (r.h-4)/cellH)
	a.wheel(r, &v.top)
	if a.live() {
		a.order = append(a.order, id)
		if a.focus == id {
			switch a.in.key {
			case keyDown:
				v.top++
			case keyUp:
				v.top--
			case keyPageDown:
				v.top += seen
			case keyPageUp:
				v.top -= seen
			case keyHome:
				v.top = 0
			case keyEnd:
				v.top = len(v.rows)
			}
		}
	}
	v.top = a.scroll(id+"bar", rect4{r.x + r.w - 7, r.y, 7, r.h}, v.top, len(v.rows), seen)
	cols4 := [5]uint32{l.text, l.good, l.bad, l.warn, l.dim}
	c.within(r, func() {
		for i := 0; i <= seen && v.top+i < len(v.rows); i++ {
			n := v.rows[v.top+i]
			y := r.y + 3 + i*cellH
			line := rect4{r.x, y - 1, r.w - 7, cellH}
			if n.line > 0 && a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
				a.hint = fmt.Sprintf("Click to go to line %d", n.line)
				if a.in.down {
					a.do(func() { a.goToNote(n) })
				}
			}
			c.text(r.x+4, y, n.text, cols4[n.kind])
		}
	})
	if a.focus == id && a.live() {
		c.fill(r.x, r.y+r.h-1, r.w-7, 1, l.dim)
	}
}

func (a *app) edit(id string, r rect4, e *textEdit) {
	c, l := a.c, a.l
	bar := 0
	gutter := 3
	if e.single {
		c.fill(r.x+1, r.y+1, r.w-2, r.h-2, l.panel)
		c.frame(r, l.line)
		r = r.inset(1)
	} else {
		bar = 7
		if gutter = 6; e.numbers {
			gutter = max(3, len(strconv.Itoa(len(e.lines))))*cellW + 8
		}
	}
	rows := max(1, (r.h-2)/cellH)
	cols := max(1, (r.w-bar-gutter-4)/cellW)
	area := rect4{r.x, r.y, r.w - bar, r.h}
	at := func() tpos {
		y := a.my - r.y - 2
		if y < 0 {
			y -= cellH
		}
		return e.clamp(tpos{e.top + y/cellH, e.left + max(0, a.mx-r.x-gutter+cellW/2)/cellW})
	}
	if a.live() {
		a.order = append(a.order, id)
		if a.in.down && a.over(area) {
			a.focus, a.active = id, id
			p := at()
			e.cur, e.want = p, -1
			if !a.in.shift {
				e.anchor = p
			}
			if a.in.double {
				e.selectWord()
				a.active = ""
			}
			if n := len(e.undo); n > 0 {
				e.undo[n-1].typing = false
			}
		} else if a.active == id && a.in.moved {
			e.cur, e.reveal = at(), true
		}
		if a.focus == id {
			if a.in.key != 0 && e.key(&a.in, rows, a.p) {
				a.in.key = 0
			}
			if a.in.r >= 32 && a.in.r != 127 {
				s := string(a.in.r)
				// a closing brace goes back one step of indentation
				if b := string(e.lines[e.cur.l][:e.cur.c]); s == "}" && !e.single && e.auto && !e.hasSel() && len(b) >= e.tab && strings.Trim(b, " ") == "" {
					e.replace(tpos{e.cur.l, e.cur.c - e.tab}, e.cur, s, false)
				} else {
					e.insert(s, true)
				}
				a.in.r = 0
			}
		}
		if !e.single {
			a.wheel(area, &e.top)
		}
	}
	if e.reveal {
		e.reveal = false
		if e.cur.l < e.top {
			e.top = e.cur.l
		} else if e.cur.l >= e.top+rows {
			e.top = e.cur.l - rows + 1
		}
	}
	if e.cur.c < e.left {
		e.left = max(0, e.cur.c-min(8, cols/2))
	} else if e.cur.c >= e.left+cols {
		e.left = e.cur.c - cols + min(8, cols/2+1)
	}
	if e.single {
		e.top = 0
	} else {
		e.top = a.scroll(id+"bar", rect4{r.x + r.w - bar, r.y, bar, r.h}, e.top, len(e.lines)+rows/2, rows)
	}
	from, to := e.sel()
	on := a.focus == id && a.live()
	c.within(area, func() {
		if !e.single {
			if e.numbers {
				c.fill(r.x, r.y, gutter-4, r.h, l.curLine)
			}
		}
		for i := 0; i <= rows && e.top+i < len(e.lines); i++ {
			n := e.top + i
			y := r.y + 2 + i*cellH
			if e.single {
				y = r.y + (r.h-7)/2
			}
			if !e.single {
				if e.mark == n+1 {
					c.fill(r.x, y-1, r.w, cellH, mix(l.bad, mix(l.panel, l.panel)))
				} else if n == e.cur.l && on && !e.hasSel() && !e.plain {
					c.fill(r.x+gutter-4, y-1, r.w, cellH, l.curLine)
				}
				s := strconv.Itoa(n + 1)
				col := l.dim
				if n == e.cur.l {
					col = l.text
				}
				if e.numbers {
					c.text(r.x+gutter-7-len(s)*cellW, y, s, col)
				}
			}
			x0 := r.x + gutter
			c.within(rect4{x0 - 1, r.y, r.w, r.h}, func() {
				line := e.lines[n]
				if e.hasSel() && n >= from.l && n <= to.l && (on || !e.single) {
					p, q := 0, len(line)+1
					if n == from.l {
						p = from.c
					}
					if n == to.l {
						q = to.c
					}
					c.fill(x0+(p-e.left)*cellW-1, y-1, (q-p)*cellW, cellH, l.sel)
				}
				paint := e.colors(n)
				for k := e.left; k < len(line) && k <= e.left+cols+1; k++ {
					col := l.text
					if paint != nil {
						col = l.code[paint[k]]
					}
					if line[k] != ' ' && line[k] != '\t' {
						c.char(x0+(k-e.left)*cellW, y, line[k], col, 1)
					}
				}
				if on && n == e.cur.l && (a.blink || !a.prefs.blink) {
					c.fill(x0+(e.cur.c-e.left)*cellW-1, y-1, 1, cellH-1, l.text)
				}
			})
		}
	})
}

func (a *app) drawModal() {
	c, l, m := a.c, a.l, a.modal
	for y := 0; y < c.h; y++ { // a checkerboard dims what is behind
		for x := y & 1; x < c.w; x += 2 {
			c.pix[y*c.w+x] = 0x101216
		}
	}
	a.inModal = true
	done := func(n int) {
		a.do(func() {
			a.modal = nil
			a.focus = a.home()
			if m.colors != nil {
				a.colorsDone(m.colors, n)
			}
			if m.then != nil {
				m.then(n)
			}
		})
	}
	if m.settings != nil {
		a.drawSettings(m.settings, done)
	} else if m.colors != nil {
		a.drawColors(m.colors, done)
	} else if m.help != nil {
		r := rect4{0, 0, min(c.w-30, 700), c.h - 40}
		r.x, r.y = (c.w-r.w)/2, 20
		in := a.panel(r, m.title)
		a.view("help", rect4{in.x, in.y, in.w, in.h - 26}, m.help)
		if a.button("modal0", rect4{r.x + r.w - 86, r.y + r.h - 23, 80, 18}, "Close", "", true, true) {
			done(0)
		}
	} else {
		w := min(c.w-40, 340)
		lines := wrap(m.text, (w-24)/cellW)
		h := 12 + 14 + len(lines)*cellH + 36
		if m.entry != nil {
			h += 20
			if a.focus == "entry" && a.in.key == keyEnter {
				a.in.key = 0
				done(0)
			}
		}
		if m.draw != nil {
			w, h, lines = m.w, m.h, nil
		}
		if m.pic != nil {
			w, h = max(180, m.pic.w+10), 12+m.pic.h+8+28
			lines = nil
		}
		r := rect4{(c.w - w) / 2, max(4, (c.h-h)/2), w, h}
		in := a.panel(r, m.title)
		for i, t := range lines {
			c.text(in.x+10, in.y+10+i*cellH, t, l.text)
		}
		if m.entry != nil {
			a.edit("entry", rect4{in.x + 10, in.y + 14 + len(lines)*cellH, in.w - 20, 16}, m.entry)
		}
		if m.draw != nil {
			m.draw(in, done)
		}
		if p := m.pic; p != nil {
			x0, y0 := in.x+(in.w-p.w)/2, in.y+4
			for i, col := range p.pix {
				c.dot(x0+i%p.w, y0+i/p.w, col)
			}
		}
		x := r.x + r.w - 8
		for i := len(m.buttons) - 1; i >= 0; i-- {
			bw := max(52, cells(m.buttons[i])*cellW+16)
			x -= bw
			if a.button("modal"+strconv.Itoa(i), rect4{x, r.y + r.h - 26, bw, 19}, m.buttons[i], "", true, i == 0) {
				done(i)
			}
			x -= 6
		}
	}
	if a.in.key == keyEsc {
		done(-1)
	}
	a.inModal = false
}
