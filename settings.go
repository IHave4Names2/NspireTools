package main

// The Settings window, opened with its own button at the top or Ctrl+comma.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// prefs are the choices kept between starts, besides colors, size and folder.
type prefs struct {
	indent                            int // spaces for one step
	numbers, colors, autoIndent       bool
	currentLine, blink                bool
	openAfter, sound                  bool
	reopen, updates, tips, askUnsaved bool
	autoConnect                       bool
	start                             int // page shown first: 0 the last one, 1 Convert, 2 Write, 3 Calculator, 4 Shell, 5 Emulators
	screen                            int
	combine, luaShell, tidy, gccC     bool
	blocks                            bool // C programs are shown as blocks
}

func defaultPrefs() prefs {
	return prefs{indent: 4, numbers: true, colors: true, autoIndent: true, currentLine: true, blink: true, sound: true, reopen: true, updates: true, tidy: true, tips: true, askUnsaved: true, autoConnect: true}
}

// switches gives every on/off choice its name in the settings file.
func (p *prefs) switches() map[string]*bool {
	return map[string]*bool{"numbers": &p.numbers, "colorcode": &p.colors, "autoindent": &p.autoIndent, "currentline": &p.currentLine, "blink": &p.blink,
		"openafter": &p.openAfter, "sound": &p.sound, "reopen": &p.reopen, "updates": &p.updates, "tidy": &p.tidy, "tips": &p.tips, "askunsaved": &p.askUnsaved, "combine": &p.combine, "luashell": &p.luaShell, "gccforc": &p.gccC, "blocks": &p.blocks, "autoconnect": &p.autoConnect}
}

func (a *app) applyPrefs() {
	p := &a.prefs
	if p.indent != 2 && p.indent != 3 && p.indent != 8 {
		p.indent = 4
	}
	p.start, p.screen = max(0, min(pages, p.start)), max(0, min(2, p.screen))
	a.code.tab, a.code.color, a.code.auto = p.indent, p.colors, p.autoIndent
	a.code.numbers, a.code.plain = p.numbers, !p.currentLine
	a.screen, a.combine = p.screen, p.combine
}

type settingsView struct{ page int }

func (a *app) openSettings() {
	a.modal = &modal{title: "Settings", settings: &settingsView{page: a.settingsAt}}
	a.focus = "set" + strconv.Itoa(a.settingsAt)
}

var settingsPages = []string{"Look", "Editor", "Files", "General", "About"}

func (a *app) toggle(id string, r rect4, on bool) bool {
	c, l := a.c, a.l
	hit, _ := a.pressed(id, r)
	b := rect4{r.x + r.w - 28, r.y + (r.h-13)/2, 26, 13}
	face, knob := l.btn, l.btnText
	if on {
		face, knob = l.accent, l.accText
	}
	c.fill(b.x+1, b.y+1, b.w-2, b.h-2, face)
	c.frame(b, l.line)
	k := b.x + 3
	if on {
		k = b.x + b.w - 11
		c.icon(b.x+4, b.y+3, "check", l.accText, 1)
	}
	c.fill(k, b.y+3, 8, 7, knob)
	if a.focus == id && a.live() {
		c.frame(rect4{b.x - 2, b.y - 2, b.w + 4, b.h + 4}, l.dim)
	}
	return hit
}

func (a *app) drawSettings(v *settingsView, done func(int)) {
	c := a.c
	r := rect4{0, 0, min(c.w-24, 560), min(c.h-30, 316)}
	r.x, r.y = (c.w-r.w)/2, (c.h-r.h)/2
	in := a.panel(r, "Settings")
	l := a.l
	const side = 88
	c.fill(in.x, in.y, side, in.h, l.curLine)
	c.fill(in.x+side, in.y, 1, in.h, l.line)
	for i, t := range settingsPages {
		b := rect4{in.x + 5, in.y + 6 + i*21, side - 10, 18}
		id := "set" + strconv.Itoa(i)
		if hit, _ := a.pressed(id, b); hit || a.over(b) && a.in.down {
			a.do(func() { v.page, a.settingsAt = i, i; a.focus = id })
		}
		col := l.text
		if v.page == i {
			c.fill(b.x+1, b.y, b.w-2, b.h, l.accent)
			c.fill(b.x, b.y+1, b.w, b.h-2, l.accent)
			col = l.accText
		} else if a.over(b) {
			c.fill(b.x, b.y, b.w, b.h, l.btn)
		}
		c.text(b.x+8, b.y+6, t, col)
		if a.focus == id {
			c.fill(b.x+8, b.y+15, cells(t)*cellW, 1, col)
		}
	}
	if a.button("setclose", rect4{in.x + 5, in.y + in.h - 25, side - 10, 19}, "Close", "", true, true) {
		done(0)
	}

	x, y, w := in.x+side+12, in.y+8, in.w-side-22
	const step = 27
	label := func(t, sub string, room int) {
		c.text(x, y+3, fit(t, (w-room)/cellW, false), l.text)
		c.text(x, y+13, fit(sub, (w-room)/cellW, false), l.dim)
	}
	changed := false
	sw := func(id, t, sub string, on *bool) {
		label(t, sub, 36)
		if a.toggle(id, rect4{x, y, w, step - 3}, *on) {
			*on = !*on
			changed = true
		}
		y += step
	}
	pick := func(id, t, sub string, names []string, at int) int {
		total := 0
		for _, n := range names {
			total += cells(n)*cellW + 12
		}
		label(t, sub, total+6)
		bx := x + w - total
		for i, n := range names {
			b := rect4{bx, y + 2, cells(n)*cellW + 13, 18}
			if a.button(id+strconv.Itoa(i), b, n, "", true, i == at) && i != at {
				at = i
				changed = true
			}
			bx += b.w - 1
		}
		y += step
		return at
	}
	p := &a.prefs
	switch v.page {
	case 0:
		c.text(x, y+3, "Colors", l.text)
		c.text(x, y+13, "Pick one, or press + to make your own", l.dim)
		y += step
		bx := x
		for i := 0; i < a.lookCount(); i++ {
			q := a.lookAt(i)
			b := rect4{bx, y, 26, 26}
			hit, _ := a.pressed("look"+strconv.Itoa(i), b)
			c.fill(b.x+1, b.y+1, b.w-2, b.h-2, l.btn)
			col := l.btnLo
			if a.look == i {
				col = l.text
				c.frame(b.inset(1), col)
			}
			c.frame(b, col)
			sideCol := q.side
			if contrast(sideCol, l.btn) < 1.4 {
				sideCol = blend(l.btn, l.btnText, .4)
			}
			c.calculator(b.x+7, b.y+5, q.front, sideCol, q.key)
			a.focusBox("look"+strconv.Itoa(i), b)
			if a.over(b) {
				a.hint = q.name + ": " + q.hint
			}
			if hit {
				a.do(func() { a.setLook(i); a.store() })
			}
			bx += 29
		}
		if a.button("looknew", rect4{bx, y, 26, 26}, "", "add", len(a.customs) < maxCustom, false) {
			a.do(func() { a.editColors(-1); a.modal.colors.back = true })
		}
		if a.button("lookedit", rect4{x + w - 52, y + 4, 52, 18}, "Change", "", a.look >= len(looks), false) {
			a.do(func() { a.editColors(a.look); a.modal.colors.back = true })
		}
		y += 34
		label("Pixel size", "Also Ctrl + and Ctrl -", 126)
		name := "Normal"
		if a.zoom != 0 {
			name = fmt.Sprintf("%+d", a.zoom)
		}
		if a.button("smaller", rect4{x + w - 120, y + 2, 24, 18}, "", "remove", a.zoom > -4, false) {
			a.do(func() { a.zoom--; a.store() })
		}
		c.text(x+w-58-cells(name)*cellW/2, y+8, name, l.text)
		if a.button("bigger", rect4{x + w - 24, y + 2, 24, 18}, "", "add", a.zoom < 4, false) {
			a.do(func() { a.zoom++; a.store() })
		}
		y += step
		label("Full screen", "Also F11", 36)
		if a.toggle("full", rect4{x, y, w, step - 3}, a.full) {
			a.do(func() { a.full = !a.full; a.p.setFull(a.full); a.store() })
		}
		y += step
		sw("tips", "Tips at the bottom", "The line with the shortcuts", &p.tips)
	case 1:
		at := map[int]int{2: 0, 3: 1, 4: 2, 8: 3}[p.indent]
		p.indent = []int{2, 3, 4, 8}[pick("indent", "Indentation", "Spaces for each Tab", []string{"2", "3", "4", "8"}, at)]
		sw("autoindent", "Indent by itself", "New lines start where the last one did", &p.autoIndent)
		sw("numbers", "Line numbers", "", &p.numbers)
		sw("colorcode", "Colored code", "Words, text, numbers and notes", &p.colors)
		sw("currentline", "Mark the current line", "", &p.currentLine)
		sw("blink", "Blinking cursor", "", &p.blink)
	case 2:
		c.text(x, y+3, "Save .tns files to", l.text)
		where := a.outDir
		if where == "" {
			where = "The same folder as the original"
		}
		c.text(x, y+13, fit(where, (w-128)/cellW, a.outDir != ""), l.dim)
		if a.button("setpick", rect4{x + w - 122, y + 2, 66, 18}, "Choose", "folder", true, false) {
			a.do(func() {
				if d := a.p.pickFolder("Choose where to save the .tns files"); d != "" {
					a.outDir = d
					a.store()
				}
			})
		}
		if a.button("setsame", rect4{x + w - 52, y + 2, 52, 18}, "Reset", "", a.outDir != "", false) {
			a.do(func() { a.outDir = ""; a.store() })
		}
		y += step
		sw("openafter", "Open the folder when done", "After converting or compiling", &p.openAfter)
		p.screen = pick("setscreen", "Screen of BASIC programs", "", []string{"Auto", "B/W", "Color"}, p.screen)
		sw("setgcc", "Use GCC for every C program", "When it is installed. See Write, Ndless SDK", &p.gccC)
		sw("setcombine", "All BASIC in one .tns", "With a list to choose from", &p.combine)
		sw("autoconnect", "Connect to the calculator by itself", "When it is plugged in and its page is open", &p.autoConnect)
	case 3:
		p.start = pick("start", "Start with", "", []string{"Last", "Convert", "Write", "Calc", "Shell", "Emu"}, p.start)
		sw("reopen", "Open my last program", "When the app starts", &p.reopen)
		sw("askunsaved", "Ask about unsaved changes", "Before they would be lost", &p.askUnsaved)
		sw("updates", "Look for updates", "Only in Downloads. Never goes online", &p.updates)
		sw("tidy", "Delete old versions after an update", "Also the file you downloaded", &p.tidy)
		sw("sound", "Sound when done", "After converting or compiling", &p.sound)
		label("Start over", "Your own colors stay", 70)
		if a.button("reset", rect4{x + w - 64, y + 2, 64, 18}, "Reset", "", true, false) {
			a.do(a.resetSettings)
		}
	case 4:
		c.calculator(x, y+2, l.front, l.line, l.key)
		c.textSize(x+20, y+3, "NspireTools", l.text, 2)
		y += 28
		for _, t := range wrap("Version "+version+"\n\nConverts TI-83 and TI-84 programs and games for the TI-Nspire CX II, and compiles C, C++, assembly, Lua and TI-BASIC. C++ and assembly use the GCC you install; the Ndless SDK, nSDL, nspire-io, zlib and FreeType that go with it keep their own licences (MPL, LGPL, zlib, FTL).\n\nThe calculator link follows what the makers of libnspire, n-link and nspirelink found out. CE games include the CE C libraries by the CE-Programming team (GNU LGPL 3). Lua is Copyright (C) 1994-2006 Lua.org, PUC-Rio (MIT License). Document format based on Luna and Ndless (MPL). Not made by Texas Instruments.", w/cellW) {
			c.text(x, y, t, l.dim)
			y += cellH
		}
		y = in.y + in.h - 25
		if a.button("setupdate", rect4{x, y, 84, 19}, "Update", "update", true, false) {
			a.do(a.checkUpdate)
		}
		if a.button("setfolder", rect4{x + 90, y, 120, 19}, "Settings file", "folder", a.settings != "", false) {
			a.do(func() { a.store(); a.p.openFolder(filepath.Dir(a.settings)) })
		}
		if sys.id == "linux" {
			exe, _ := selfPath()
			if time.Since(menuSeen) > time.Second {
				menuSeen, menuOn = time.Now(), inMenu(exe)
			}
			t := "Add to menu"
			if menuOn {
				t = "In the menu"
			}
			r := rect4{x + 216, y, 100, 19}
			if a.button("setmenu", r, t, "", true, false) {
				a.do(func() {
					menuSeen = time.Time{}
					if err := setMenu(exe, !menuOn); err != nil {
						a.say("Menu", "That did not work: "+err.Error()+".")
					}
				})
			}
			if a.over(r) {
				a.hint = "Puts NspireTools into the list of programs of your desktop, or takes it out again"
			}
		}
	}
	if changed {
		a.do(func() { a.applyPrefs(); a.store() })
	}
}

var menuOn bool // NspireTools is in the desktop's list of programs
var menuSeen time.Time

func (a *app) resetSettings() {
	at := a.settingsAt
	a.ask("Settings", "Put every setting back to how it was at first?\n\nYour own colors and programs stay.", []string{"Reset", "Cancel"}, func(n int) {
		if n == 0 {
			a.prefs, a.zoom, a.outDir = defaultPrefs(), 0, ""
			a.applyPrefs()
			a.setLook(0)
			if !a.full {
				a.full = true
				a.p.setFull(true)
			}
			a.store()
		}
		a.settingsAt = at
		a.openSettings()
	})
}

// finished is the end of converting or compiling.
func (a *app) finished(ok bool, folder string) {
	if a.prefs.sound {
		a.p.beep(ok)
	}
	if ok && a.prefs.openAfter {
		a.p.openFolder(folder)
	}
}

// reopenLast brings back the program of the last time.
func (a *app) reopenLast() {
	if !a.prefs.reopen || a.last == "" || a.srcFile != "" {
		return
	}
	if st, err := os.Stat(a.last); err == nil && !st.IsDir() {
		page := a.page
		a.openSource(a.last)
		a.setPage(page)
	}
}

func (p *prefs) read(k, v string) bool {
	n, _ := strconv.Atoi(v)
	switch k {
	case "indent":
		p.indent = n
	case "start":
		p.start = n
	case "screen":
		p.screen = n
	default:
		b := p.switches()[k]
		if b == nil {
			return false
		}
		*b = n != 0
	}
	return true
}

func (p *prefs) text() string {
	var s strings.Builder
	fmt.Fprintf(&s, "indent=%d\nstart=%d\nscreen=%d\n", p.indent, p.start, p.screen)
	for _, k := range []string{"numbers", "colorcode", "autoindent", "currentline", "blink", "openafter", "sound", "reopen", "updates", "tidy", "tips", "askunsaved", "combine", "luashell", "gccforc", "blocks", "autoconnect"} {
		fmt.Fprintf(&s, "%s=%d\n", k, b2u(*p.switches()[k]))
	}
	return s.String()
}
