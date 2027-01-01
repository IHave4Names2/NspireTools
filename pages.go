package main

// The two pages and everything their buttons do.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

/* ---- Convert ---- */

func (a *app) convertPage(r rect4) {
	c, l := a.c, a.l
	side := max(190, min(250, r.w*36/100))
	logH := max(56, min(r.h*32/100, r.h-214))
	list := rect4{r.x, r.y, r.w - side - 9, r.h - logH - 9}
	opt := rect4{list.x + list.w + 7, r.y, side, list.h}

	in := a.panel(list, fmt.Sprintf("Files (%d)", len(a.files)))
	btns := rect4{in.x, in.y + in.h - 25, in.w, 25}
	rows := rect4{in.x, in.y, in.w - 7, in.h - 26}
	c.fill(btns.x, btns.y, btns.w, 1, l.btnLo)
	seen := max(1, (rows.h-2)/12)
	if a.live() {
		a.order = append(a.order, "files")
	}
	a.wheel(rows, &a.fileTop)
	if a.focus == "files" && a.live() && len(a.files) > 0 {
		at := max(a.pivot, 0)
		switch a.in.key {
		case keyUp, keyDown:
			at = max(0, min(len(a.files)-1, a.pivot+map[int]int{keyUp: -1, keyDown: 1}[a.in.key]))
			a.pivot, a.picked = at, map[int]bool{at: true}
			a.fileTop = min(max(a.fileTop, at-seen+1), at)
			a.in.key = 0
		case keyDelete:
			a.do(a.removePicked)
		case 'A':
			if a.in.ctrl {
				for i := range a.files {
					a.picked[i] = true
				}
			}
		}
	}
	a.fileTop = a.scroll("filebar", rect4{in.x + in.w - 7, in.y, 7, rows.h}, a.fileTop, len(a.files), seen)
	c.within(rows, func() {
		if len(a.files) == 0 {
			cx, cy := rows.x+rows.w/2, rows.y+rows.h/2
			c.calculator(cx-26, cy-26, 0x4A515C, 0x23272E, 0xD0D4DA)
			c.icon(cx-4, cy-22, "convert", l.dim, 1)
			c.calculator(cx+14, cy-26, l.front, l.side, l.key)
			for i, t := range []string{"Drag TI-83 / TI-84 files or", "Lua games (.lua, .tns) here,", "or press Add files"} {
				c.text(cx-cells(t)*cellW/2, cy+2+i*12, t, l.dim)
			}
		}
		for i := 0; i <= seen && a.fileTop+i < len(a.files); i++ {
			n := a.fileTop + i
			line := rect4{rows.x, rows.y + 1 + i*12, rows.w, 12}
			col, dim := l.text, l.dim
			if a.picked[n] {
				c.fill(line.x, line.y, line.w, line.h, l.sel)
				col, dim = l.selText, l.selText
			} else if a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
			}
			name := filepath.Base(a.files[n])
			wide := (rows.w - 12) / cellW
			name = fit(name, max(12, wide*2/3), false)
			c.text(line.x+5, line.y+3, name, col)
			if left := wide - cells(name) - 2; left > 6 {
				d := fit(filepath.Dir(a.files[n]), left, true)
				c.text(line.x+rows.w-6-cells(d)*cellW, line.y+3, d, dim)
			}
			if a.over(line) && a.in.down {
				a.pickFile(n, a.in.ctrl, a.in.shift)
				a.focus = "files"
			}
		}
	})
	if a.focus == "files" && a.live() {
		c.frame(rect4{rows.x + 1, rows.y + 1, rows.w - 1, rows.h - 1}, l.dim)
	}
	bw := (btns.w - 20) / 3
	if a.button("add", rect4{btns.x + 5, btns.y + 4, bw, 18}, "Add files", "add", true, false) {
		a.do(a.addDialog)
	}
	if a.button("remove", rect4{btns.x + 10 + bw, btns.y + 4, bw, 18}, "Remove", "remove", len(a.picked) > 0, false) {
		a.do(a.removePicked)
	}
	if a.button("clear", rect4{btns.x + 15 + 2*bw, btns.y + 4, bw, 18}, "Clear", "clear", len(a.files) > 0, false) {
		a.do(func() { a.files, a.picked, a.pivot = nil, map[int]bool{}, -1 })
	}

	in = a.panel(opt, "Options")
	x, y, w := in.x+7, in.y+6, in.w-14
	c.text(x, y, "Screen of BASIC programs", l.dim)
	y += 11
	for i, t := range []string{"Find out by itself", "Black and white", "Color (84 Plus C / CE)"} {
		if a.choice(fmt.Sprint("screen", i), rect4{x, y, w, 12}, t, a.screen == i, false) {
			a.screen, a.prefs.screen = i, i
		}
		y += 12
	}
	y += 5
	if a.choice("combine", rect4{x, y, w, 12}, "All BASIC in one .tns", a.combine, true) {
		a.combine = !a.combine
		a.prefs.combine = a.combine
	}
	y += 18
	a.saveTo(x, y, w)
	bottom := in.y + in.h
	third := (w - 8) / 3
	if a.button("open", rect4{x, bottom - 23, third, 18}, "Folder", "", a.made != "", false) {
		a.do(func() { a.p.openFolder(a.made) })
	}
	try := rect4{x + third + 4, bottom - 23, third, 18}
	if a.button("trymade", try, "Test", "calc", len(a.madeAll) > 0, false) {
		a.do(a.testMade)
	}
	if a.over(try) {
		a.hint = "Play the converted game here, without the calculator"
	}
	a.sendButton("tocalc", rect4{x + 2*third + 8, bottom - 23, w - 2*third - 8, 18}, a.madeAll)
	top := max(y+46, bottom-27-min(40, bottom-27-(y+46)))
	if a.button("convert", rect4{x, top, w, max(18, bottom-28-top)}, "Convert", "play", true, true) {
		a.do(a.convert)
	}

	in = a.panel(rect4{r.x, r.y + r.h - logH, r.w - 2, logH - 2}, "Messages")
	a.view("log", in, &a.log)
	a.copyButton("copylog", in, &a.log)
}

func (a *app) sendButton(id string, r rect4, files []string) {
	if a.button(id, r, "Send", "play", len(files) > 0, false) {
		a.do(func() { a.sendMade(files) })
	}
	if a.over(r) {
		a.hint = "Send the .tns to a connected TI-Nspire CX II"
	}
}

func (a *app) saveTo(x, y, w int) {
	c, l := a.c, a.l
	c.text(x, y, "Save to", l.dim)
	where := a.outDir
	if where == "" {
		where = [2]string{"Same folder as each file", "Folder of the program"}[a.page]
	}
	c.text(x, y+11, fit(where, w/cellW, a.outDir != ""), l.text)
	if rect4x := (rect4{x, y, w, 20}); a.over(rect4x) && a.outDir != "" {
		a.hint = a.outDir
	}
	half := (w - 4) / 2
	if a.button("pick", rect4{x, y + 22, half, 18}, "Choose", "folder", true, false) {
		a.do(func() {
			if d := a.p.pickFolder("Choose where to save the .tns files"); d != "" {
				a.outDir = d
			}
		})
	}
	if a.button("same", rect4{x + half + 4, y + 22, w - half - 4, 18}, "Reset", "same", a.outDir != "", false) {
		a.do(func() { a.outDir = "" })
	}
}

func (a *app) copyButton(id string, in rect4, v *textView) {
	if a.button(id, rect4{in.x + in.w - 48, in.y - 12, 46, 12}, "Copy", "", true, false) {
		a.do(func() { a.p.setClipboard(v.String()) })
	}
}

func (a *app) pickFile(n int, ctrl, shift bool) {
	switch {
	case shift && a.pivot >= 0:
		a.picked = map[int]bool{}
		for i := min(n, a.pivot); i <= max(n, a.pivot); i++ {
			a.picked[i] = true
		}
		return
	case ctrl:
		if a.picked[n] {
			delete(a.picked, n)
		} else {
			a.picked[n] = true
		}
	default:
		a.picked = map[int]bool{n: true}
	}
	a.pivot = n
}

func (a *app) removePicked() {
	var keep []string
	for i, f := range a.files {
		if !a.picked[i] {
			keep = append(keep, f)
		}
	}
	a.files, a.picked, a.pivot = keep, map[int]bool{}, -1
}

func (a *app) addDialog() {
	for _, f := range a.p.openFiles("Add games", "TI-83 / TI-84 files and Lua games|*.lua;*.tns;*.8xp;*.83p;*.8xg;*.83g;*.8xl;*.83l;*.8xm;*.83m;*.8xs;*.83s;*.8xi;*.83i;*.8xn;*.83n;*.8xy;*.83y;*.8xv|All files|*.*||", true) {
		a.addFile(f)
	}
}

// addFile takes anything dropped on the window: calculator files, folders, programs in text form, updates.
func (a *app) addFile(f string) {
	st, err := os.Stat(f)
	if err != nil {
		return
	}
	if !st.IsDir() && a.dropRom(f) {
		return
	}
	if a.page == 3 && isPicture(f) {
		a.usePicture(f)
		return
	}
	if a.page == 3 && !st.IsDir() && isLuaFile(f) {
		a.addGame(f, "", true)
		return
	}
	if a.page == 0 && !st.IsDir() && a.wantsLua(f) {
		a.listFile(f)
		return
	}
	if st.IsDir() && a.page == 2 || !st.IsDir() && isTns(f) {
		a.toCalc([]string{f})
		return
	}
	if st.IsDir() && a.page == 1 {
		a.openProject(f)
		return
	}
	if st.IsDir() { // take the calculator files directly inside a dropped folder
		es, _ := os.ReadDir(f)
		for _, e := range es {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !e.IsDir() && (strings.HasPrefix(ext, ".8x") || strings.HasPrefix(ext, ".83")) {
				a.addFile(filepath.Join(f, e.Name()))
			}
		}
		return
	}
	switch strings.ToLower(filepath.Ext(f)) {
	case ".exe", ".gz":
		if u, err := readUpdate(f); err != nil {
			a.say("Update", filepath.Base(f)+": "+err.Error()+".")
		} else {
			a.offerUpdate(u)
		}
		return
	case ".c", ".h", ".lua", ".txt", ".cpp", ".cc", ".cxx", ".hpp", ".s":
		a.openSource(f)
		return
	}
	a.listFile(f)
}

func (a *app) listFile(f string) {
	for _, x := range a.files {
		if strings.EqualFold(x, f) {
			return
		}
	}
	a.files = append(a.files, f)
	a.page = 0
}

// wantsLua picks out Lua games for the Convert page. Other documents go to the calculator as they are.
func (a *app) wantsLua(f string) bool {
	if !isTns(f) {
		return isLuaFile(f)
	}
	b, err := os.ReadFile(f)
	if err != nil || isNative(b) {
		return false
	}
	_, err = luaFrom(b)
	return err != errNoLua
}

func safeConvert(f []string, o options, log func(string)) (made []result) {
	defer func() {
		if r := recover(); r != nil {
			log(fmt.Sprintf("X  Something went wrong inside the converter: %v", r))
		}
	}()
	return convert(f, o, log)
}

func (a *app) convert() {
	if len(a.files) == 0 {
		a.say("Convert", "Add at least one TI-83, TI-84 or Lua file first.")
		return
	}
	a.log.set(note{text: "Converting..."})
	a.task = func() {
		var lines []string
		made := safeConvert(a.files, options{outDir: a.outDir, screen: a.screen, combine: a.combine}, func(s string) { lines = append(lines, s) })
		head := note{text: fmt.Sprintf("%d .tns file(s) made.", len(made)), kind: 1}
		if len(made) == 0 {
			head.kind = 2
		} else {
			a.made, a.madeAll = filepath.Dir(made[0].path), nil
			for _, m := range made {
				a.madeAll = append(a.madeAll, m.path)
				a.addGame(m.path, "", false)
			}
			head.text += " Press Send to put them on the calculator."
			if strings.Contains(strings.Join(lines, "\n"), "needs Ndless") {
				head.text += " Assembly, CE and Lua games run through Ndless, so the shell can start them."
			}
		}
		out := []note{head}
		for _, s := range lines {
			k := byte(0)
			switch t := strings.TrimSpace(s); {
			case strings.HasPrefix(t, "OK"):
				k = 1
			case strings.HasPrefix(t, "X"):
				k = 2
			case strings.HasPrefix(t, "!"):
				k = 3
			}
			out = append(out, note{text: s, kind: k})
		}
		a.log.set(out...)
		a.finished(len(made) > 0, a.made)
	}
}

/* ---- Write ---- */

func (a *app) writePage(r rect4) {
	c, l := a.c, a.l
	if a.test.open {
		a.testPage(r)
		return
	}
	if r = a.writeTabs(r); a.mine.open {
		a.minePage(r)
		return
	} else if a.sdk.open {
		a.sdkPage(r)
		return
	}
	side := max(136, min(170, r.w*24/100))
	logH := max(62, r.h*22/100)
	ed := rect4{r.x, r.y, r.w - side - 9, r.h - logH - 9}
	title := "example" + langExt[a.lang]
	if a.srcFile != "" {
		title = a.srcFile
	} else if a.far != nil {
		title = shownPath(a.far.path)
	} else if s := a.code.String(); s != *examples[a.lang] {
		title = "not saved yet"
	}
	if a.code.changed() {
		title = "* " + title
	}
	in := a.panel(ed, fit(title, (ed.w-90)/cellW, true))
	later := func() {}
	defer func() { later() }() // a block in the hand lies on top of everything
	where := fmt.Sprintf("%d:%d", a.code.cur.l+1, a.code.cur.c+1)
	if a.showsBlocks() {
		where = "blocks"
	}
	c.text(ed.x+ed.w-8-cells(where)*cellW, ed.y+4, where, l.accText)
	a.code.lang = a.lang
	if a.showsBlocks() {
		body := in
		later = func() { a.blockPage(body) }
	} else {
		a.edit("code", in, a.code)
	}

	opt := a.panel(rect4{ed.x + ed.w + 7, r.y, side, ed.h}, map[bool]string{false: "Program", true: "On the calculator"}[a.far != nil])
	if a.far != nil {
		a.farPanel(opt)
		in = a.panel(rect4{r.x, r.y + r.h - logH, r.w - 2, logH - 2}, "Messages")
		a.view("msgs", in, &a.msgs)
		a.copyButton("copymsgs", in, &a.msgs)
		return
	}
	x, y, w := opt.x+7, opt.y+5, opt.w-14
	tight, langH := opt.h < 215, 12 // small windows have no room for the hints
	if tight {
		langH = 10
	}
	for _, i := range langOrder {
		if a.choice(fmt.Sprint("lang", int(i)), rect4{x, y, w, langH}, langNames[i], a.lang == i && !(i == langC && a.prefs.blocks), false) && (a.lang != i || i == langC) {
			a.do(func() {
				if i == langC {
					a.setBlocks(false)
				}
				if a.lang != i {
					a.changeLanguage(i)
				}
			})
		}
		y += langH
		if i == langC {
			if a.choice("langblocks", rect4{x, y, w, langH}, "C with blocks", a.lang == i && a.prefs.blocks, false) {
				a.do(func() {
					a.setBlocks(true)
					if a.lang != i {
						a.changeLanguage(i)
					}
					a.focus = a.home()
				})
			}
			if a.over(rect4{x, y, w, langH}) {
				a.hint = "Put C programs together from blocks. The text stays the same program, and you can switch at any time"
			}
			y += langH
		}
	}
	if a.lang == langLua {
		if a.choice("luashell", rect4{x, y, w, 12}, "For the shell (Ndless)", a.prefs.luaShell, true) {
			a.prefs.luaShell = !a.prefs.luaShell
			a.store()
		}
		y += 9
	} else {
		hint := langHints[a.lang]
		if a.showsBlocks() {
			hint = "The same C. Choose C to see the text."
		}
		if a.inProject(a.srcFile) {
			hint = "Part of the project " + filepath.Base(a.sdk.proj) + "."
		}
		for _, t := range wrap(hint, w/cellW) {
			if tight {
				break
			}
			c.text(x, y+1, t, l.dim)
			y += 9
		}
	}
	y += 5
	half := (w - 4) / 2
	if a.button("new", rect4{x, y, half, 18}, "New", "new", true, false) {
		a.do(a.newProgram)
	}
	if a.button("load", rect4{x + half + 4, y, w - half - 4, 18}, "Open", "folder", true, false) {
		a.do(a.openDialog)
	}
	y += 21
	if a.button("save", rect4{x, y, half, 18}, "Save", "save", true, false) {
		a.do(func() { a.save(false, nil) })
	}
	if a.button("help", rect4{x + half + 4, y, w - half - 4, 18}, "Help", "help", true, false) {
		a.do(a.showHelp)
	}
	y += 23
	bottom := opt.y + opt.h
	c.text(x, y+5, "Name", l.dim)
	a.edit("name", rect4{x + 28, y, w - 28, 16}, a.name)
	y += 20
	if bottom-y > 46+27+24+20 {
		a.saveTo(x, y, w)
		y += 44
	}
	if a.button("open2", rect4{x, bottom - 23, half, 18}, "Folder", "folder", a.codeMade != "", false) {
		a.do(func() { a.p.openFolder(a.codeMade) })
	}
	send := []string{a.codeFile}
	if a.codeFile == "" {
		send = nil
	}
	a.sendButton("tocalc2", rect4{x + half + 4, bottom - 23, w - half - 4, 18}, send)
	top := max(y, bottom-27-40)
	label := "Compile"
	if a.sdk.busy != "" {
		label = "Stop"
	} else if a.inProject(a.srcFile) {
		label = "Build"
	}
	tw := w * 40 / 100
	if a.button("compile", rect4{x, top, w - tw - 4, max(18, bottom-28-top)}, label, "play", true, true) {
		a.do(func() { a.test.next = false; a.compile() })
	}
	test := rect4{x + w - tw, top, tw, max(18, bottom-28-top)}
	if a.button("test", test, "Test", "calc", a.sdk.busy == "", false) {
		a.do(a.testCode)
	}
	if a.over(test) {
		a.hint = "Compile it and play it here, without the calculator (F6)"
	}

	in = a.panel(rect4{r.x, r.y + r.h - logH, r.w - 2, logH - 2}, "Compiler")
	a.view("msgs", in, &a.msgs)
	a.copyButton("copymsgs", in, &a.msgs)
}

// keepSource offers to save changes before going on.
func (a *app) keepSource(next func()) {
	if !a.code.changed() || !a.prefs.askUnsaved {
		next()
		return
	}
	a.ask("Save first?", "Your program has changes that are not saved.", []string{"Save", "Don't save", "Cancel"}, func(n int) {
		switch n {
		case 0:
			a.save(false, next)
		case 1:
			next()
		}
	})
}

func (a *app) changeLanguage(n language) {
	a.keepSource(func() {
		a.lang, a.srcFile, a.far = n, "", nil
		a.code.set(*examples[n])
		a.msgs.set(note{text: exampleNote, kind: 4})
	})
}

func (a *app) newProgram() {
	a.keepSource(func() {
		a.mine.open, a.sdk.open, a.test.open = false, false, false
		if a.srcFile, a.far = "", nil; a.lang == langText {
			a.lang = langC
		}
		a.code.set([6]string{"int main() {\n    clear(WHITE);\n    text(10, 10, \"Hello!\", BLACK);\n    getkey();\n    return 0;\n}\n",
			"platform.apilevel = \"2.0\"\n\nfunction on.paint(gc)\n  gc:drawString(\"Hello!\", 10, 10, \"top\")\nend\n", "ClrHome\nDisp \"HELLO\"\n", "",
			"#include <nspiretools.h>\n\nint main() {\n    clear(WHITE);\n    text(10, 10, \"Hello!\", BLACK);\n    getkey();\n    return 0;\n}\n",
			"        .text\n        .arm\n        .global main\n\nmain:   push    {r4, lr}\n        ldr     r3, =0x0000         @ text(10, 10, hello, BLACK)\n        ldr     r2, =hello\n        mov     r1, #10\n        mov     r0, #10\n        bl      text\n        bl      getkey\n        mov     r0, #0\n        pop     {r4, pc}\n\n        .data\nhello:  .asciz  \"Hello!\"\n"}[a.lang])
		a.name.set("game")
		a.msgs.set()
		a.focus = "code"
	})
}

func (a *app) openDialog() {
	if f := a.p.openFiles("Open a program", "Programs|*.c;*.h;*.cpp;*.cc;*.hpp;*.s;*.lua;*.txt|All files|*.*||", false); len(f) > 0 {
		a.openSource(f[0])
	}
}

func (a *app) openSource(f string) { a.openThen(f, nil) }

func (a *app) openThen(f string, then func()) {
	b, err := os.ReadFile(f)
	if err != nil {
		a.say("Open", filepath.Base(f)+" cannot be opened.")
		return
	}
	if len(b) > 4<<20 || strings.ContainsRune(string(b), 0) {
		a.say("Open", filepath.Base(f)+" is not a text file.")
		return
	}
	a.setPage(1)
	a.keepSource(func() {
		a.mine.open, a.sdk.open, a.test.open = false, false, false
		a.lang, a.srcFile, a.far = langOf(f), f, nil
		a.code.set(strings.ToValidUTF8(string(b), "?"))
		a.name.set(titleOf(f))
		a.msgs.set(note{text: "Opened " + f, kind: 4})
		a.focus = "code"
		if then != nil {
			then()
		}
	})
}

func (a *app) programName() string {
	n := strings.TrimRight(safeName(strings.TrimSpace(a.name.String())), ". ")
	if n == "" {
		n = "game"
	}
	return n
}

// save writes the program and then carries on with next, unless the user cancels.
func (a *app) save(ask bool, next func()) {
	if a.far != nil {
		if !ask {
			a.saveFar(next)
			return
		}
		ext := langExt[a.lang]
		if e := filepath.Ext(a.far.name); e == ".py" {
			ext = e
		}
		// a copy for the computer; the editor stays with the calculator's file
		f := a.p.saveFile("Save a copy on this computer", a.programName()+ext, langFilter[a.lang], ext[1:])
		if f == "" {
			return
		}
		if err := os.WriteFile(f, []byte(strings.ReplaceAll(a.code.String(), "\n", "\r\n")), 0o644); err != nil {
			a.say("Save", "The copy could not be saved there. Pick another folder.")
			return
		}
		a.msgs.set(note{text: "Saved a copy: " + f, kind: 1})
		return
	}
	f := a.srcFile
	if f == "" || ask {
		if f = a.p.saveFile("Save the program", a.programName()+langExt[a.lang], langFilter[a.lang], langExt[a.lang][1:]); f == "" {
			return
		}
	}
	if err := os.WriteFile(f, fileText(f, a.code.String()), 0o644); err != nil {
		a.srcFile = ""
		a.say("Save", "The program could not be saved there. Pick another folder."+blocked(err))
		return
	}
	if a.srcFile != f {
		a.srcFile = f
		a.name.set(titleOf(f))
	}
	a.code.markSaved()
	if !a.inProject(f) && a.lang != langText {
		a.remember(f, "", "", a.lang, a.programName())
	}
	a.sdk.read = false
	a.msgs.set(note{text: "Saved " + f, kind: 1})
	if next != nil {
		next()
	}
}

func (a *app) target() string {
	switch {
	case a.outDir != "":
		return a.outDir
	case a.srcFile != "":
		return filepath.Dir(a.srcFile)
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, d := range []string{"Documents", "Downloads", ""} {
			if st, err := os.Stat(filepath.Join(home, d)); err == nil && st.IsDir() {
				return filepath.Join(home, d)
			}
		}
	}
	return "."
}

func (a *app) compile() {
	if a.far != nil {
		a.saveFar(nil)
		return
	}
	if a.sdk.busy != "" {
		a.sdk.stop()
		return
	}
	if a.srcFile != "" && a.code.changed() {
		a.save(false, a.compile)
		return
	}
	if a.inProject(a.srcFile) {
		a.buildProject()
		return
	}
	if a.wantsGCC(a.lang, a.code.String()) {
		a.compileGCC()
		return
	}
	a.msgs.set(note{text: "Compiling..."})
	a.task = a.compileNow
}

func (a *app) compileNow() {
	dir := ""
	if a.srcFile != "" {
		dir = filepath.Dir(a.srcFile)
	}
	name, text, folder := a.programName(), a.code.String(), a.target()
	path, lines, ok := a.build(a.lang, name, text, dir, folder, a.prefs.luaShell)
	if !ok {
		a.test.next = false
		a.msgs.set(lines...)
		a.finished(false, "")
		if l := lines[0].line; l > 0 {
			a.code.goTo(l)
			a.focus = "code"
		}
		return
	}
	a.code.mark = 0
	a.codeMade, a.codeFile = folder, path
	if text != *examples[a.lang] {
		a.remember(a.srcFile, path, text, a.lang, name)
	}
	head := "OK  " + path
	tail := "Press Send to put it on the calculator."
	if a.lang == langC || a.lang == langLua && a.prefs.luaShell {
		tail += " It needs Ndless."
	}
	a.msgs.set(append([]note{{text: head, kind: 1}, {text: tail}}, lines...)...)
	if !a.tested(path, "code") {
		a.finished(true, folder)
	}
}

// build compiles a program and writes the .tns into folder. When it fails, the first line says why.
func (a *app) build(lang language, name, text, dir, folder string, native bool) (path string, lines []note, ok bool) {
	out, msgs := compileSource(lang, name, text, dir)
	for _, m := range msgs {
		k := byte(3)
		if m.fatal {
			k = 2
		}
		lines = append(lines, note{m.String(), k, m.line, ""})
	}
	if out == nil {
		return "", lines, false
	}
	if lang == langLua && native {
		g := &luaGame{script: strings.ReplaceAll(text, "\r\n", "\n")}
		out = buildLuaGame(name, g)
		for _, w := range luaWarnings(g) {
			lines = append(lines, note{text: "Note: " + w + ".", kind: 3})
		}
	}
	return a.finishBuild(name, folder, out, lines)
}

// finishBuild writes the .tns of a program that was compiled.
func (a *app) finishBuild(name, folder string, out []byte, lines []note) (string, []note, bool) {
	path := filepath.Join(folder, name+".tns")
	if old, err := os.ReadFile(path); err == nil && !madeByUs(old) && !nativeByUs(old) {
		path = filepath.Join(folder, name+" (NspireTools).tns") // leave someone else's file alone
	}
	if err := os.WriteFile(path, keepLabel(path, out), 0o644); err != nil {
		return "", []note{{text: "The .tns could not be saved in " + folder + ". Choose another folder under Save to on the Convert page." + blocked(err), kind: 2}}, false
	}
	a.addGame(path, "", false)
	return path, lines, true
}

func (a *app) showHelp() {
	v := &textView{}
	if a.page == 0 {
		v.set(note{text: convertHelp})
	} else if a.page == 4 {
		v.set(note{text: emuHelp})
	} else if a.page == 3 {
		v.set(note{text: shellHelp})
	} else if a.page == 2 {
		v.set(note{text: calcHelp})
	} else if a.test.open {
		v.set(note{text: testHelp})
	} else if a.mine.open {
		v.set(note{text: mineHelp})
	} else if a.sdk.open || a.lang == langText {
		v.set(note{text: sdkHelp})
	} else if a.far != nil && a.lang == langText {
		v.set(note{text: calcHelp})
	} else if a.showsBlocks() {
		v.set(note{text: blockHelp})
	} else {
		v.set(note{text: helpText[a.lang]})
	}
	a.modal = &modal{title: "Help", help: v}
	a.focus = "help"
}

const convertHelp = `CONVERT TI-83 / TI-84 FILES AND LUA GAMES

1. Drag the files into the window, or press Add files.
2. Add everything that came with a game: level files, .8xv files, programs it calls.
3. Press Convert. The .tns files appear next to the originals, or in the folder you chose.

TI-BASIC programs work without Ndless.
Assembly games (TI-83 Plus, TI-84 Plus) and TI-84 Plus CE games need Ndless on the calculator.

LUA GAMES FOR THE SHELL
  Lua games for the TI-Nspire run without converting, but the shell cannot start those documents.
  Add the game's .tns or .lua here and press Convert. You get "Name (Ndless).tns", a program with
  the game and its own Lua engine inside, which the shell can start and which can have a label.
  The original stays as it is. Games whose maker protected them cannot be converted, and games that
  use TI's physics library or text boxes do not work. Fonts can look a little different.
  Menu shows the game's menu and Leave. On always leaves. A finger on the touchpad moves the pointer.

KEYS ON THE CALCULATOR, FOR CONVERTED TI-83 / TI-84 GAMES
  Tab or Ctrl    2nd              Esc     CLEAR
  Shift          ALPHA            doc     MODE
  Menu           speed, restart, quit
  On             quit

THIS APP
  F11            full screen or window
  Ctrl + and -   bigger or smaller pixels, Ctrl+0 for normal size
  Ctrl+Tab       the next page
  Ctrl+comma     settings
  Tab, Enter     move between buttons and press them
  The small calculators at the top change the colors. Press + next to them to make
  your own from a main and an accent color. Click yours again to change or delete it.
`

/* ---- closing and updating ---- */

func (a *app) close() {
	if a.calc.on && a.calc.busy != "" {
		a.ask("Close NspireTools?", "The app is still working with the calculator. A file that is on its way would be cut off.", []string{"Wait", "Close anyway"}, func(n int) {
			if n == 1 {
				a.keepSource(func() { a.p.quit() })
			}
		})
		return
	}
	for i, g := range a.shell.games {
		if g.dirty {
			a.setPage(3)
			a.chooseGame(i)
			a.ask("Save the label first?", "The label of "+g.lab.title+" is not saved.", []string{"Save", "Don't save", "Cancel"}, func(n int) {
				if n == 1 || n == 0 && a.saveLabel(g) {
					g.dirty = false
					a.close()
				}
			})
			return
		}
	}
	a.keepSource(func() { a.p.quit() })
}

var downloadRe = regexp.MustCompile(`(?m)^XDG_DOWNLOAD_DIR="(.+)"`)

func isFolder(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func downloads() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if c, err := os.UserConfigDir(); err == nil && sys.id == "linux" { // where it has its name in the user's language
		b, _ := os.ReadFile(filepath.Join(c, "user-dirs.dirs"))
		if m := downloadRe.FindStringSubmatch(string(b)); m != nil {
			if d := strings.Replace(m[1], "$HOME", home, 1); isFolder(d) && filepath.Clean(d) != filepath.Clean(home) {
				return filepath.Clean(d)
			}
		}
	}
	return filepath.Join(home, "Downloads")
}

var renamed string // where this program is, when it changed its own name

func selfPath() (string, error) {
	if renamed != "" {
		return renamed, nil
	}
	return os.Executable()
}

// checkUpdate looks for a newer copy next to the program and in Downloads, and asks for the file if there is none.
func (a *app) checkUpdate() {
	exe, err := selfPath()
	if err != nil {
		a.say("Update", "The program cannot find its own file.")
		return
	}
	if u := findUpdate(downloads(), filepath.Dir(exe)); u != nil {
		a.offerUpdate(u)
		return
	}
	a.ask("Update", "This is version "+version+". There is no newer "+sys.updateName+" in your Downloads folder.\n\nIs the new file somewhere else?", []string{"Choose file", "Close"}, func(n int) {
		if n != 0 {
			return
		}
		f := a.p.openFiles("Choose the new "+sys.updateName, "NspireTools update|*"+sys.updateExt+"||", false)
		if len(f) == 0 {
			return
		}
		u, err := readUpdate(f[0])
		if err != nil {
			a.say("Update", err.Error()+".")
			return
		}
		a.offerUpdate(u)
	})
}

func (a *app) offerUpdate(u *update) {
	exe, err := selfPath()
	if err != nil || strings.EqualFold(exe, u.path) {
		return
	}
	if u.version == version {
		a.say("Update", "You already have version "+version+".")
		return
	}
	q := "Update to version "
	if !newer(u.version, version) {
		q = "This file is older. Go back to version "
	}
	gone := ""
	if a.prefs.tidy && newer(u.version, version) {
		gone = " The old version and the downloaded file are deleted afterwards."
	}
	a.ask("Update", q+u.version+"? You have "+version+".\n\nNspireTools will close and open again."+gone+"\n"+u.path, []string{"Update", "Not now"}, func(n int) {
		if n == 0 {
			a.keepSource(func() { a.install(u, exe) })
		}
	})
}

func (a *app) install(u *update, exe string) {
	a.log.set(note{text: "Updating..."})
	a.msgs.set(note{text: "Updating..."})
	a.task = func() {
		if err := u.install(exe); err != nil {
			a.log.set()
			a.msgs.set()
			a.say("Update", "The update did not work: "+err.Error()+".")
			return
		}
		args, n := []string{}, 0
		for _, f := range a.files { // open the new version with the same list
			if n += len(f) + 3; n > 20000 {
				break
			}
			args = append(args, f)
		}
		if a.srcFile != "" {
			args = append(args, a.srcFile)
		}
		if err := a.p.restart(exe, args, []string{"TI2TNS_UPDATED=" + version, "TI2TNS_OUT=" + a.outDir, "TI2TNS_FILE=" + u.path}); err != nil {
			a.ask("Update", "The update is in place. Open NspireTools again to use it.", []string{"OK"}, func(int) { a.p.quit() })
			return
		}
		a.p.quit()
	}
}

// begin is called once, with the files given to the program.
func (a *app) begin(exe string, args []string) {
	if from := os.Getenv("TI2TNS_UPDATED"); from != "" {
		if n := filepath.Join(filepath.Dir(exe), "NspireTools.exe"); strings.HasPrefix(strings.ToLower(filepath.Base(exe)), "ti2tns") {
			if _, err := os.Stat(n); os.IsNotExist(err) && os.Rename(exe, n) == nil { // the app has a new name
				renamed = n
			}
		}
		if d := os.Getenv("TI2TNS_OUT"); d != "" {
			a.outDir = d
		}
		t := "Updated from version " + from + " to " + version + "."
		a.log.set(note{text: t, kind: 1})
		a.msgs.set(note{text: t, kind: 1})
		if a.prefs.tidy {
			go func(from string) {
				files := leftovers(exe, from, downloads(), filepath.Dir(exe))
				left := throwAway(files)
				a.post(func() {
					var n []note
					if k := len(files) - len(left); k > 0 {
						n = append(n, note{text: "Deleted " + plural(k, "old file") + " of NspireTools."})
					}
					for _, f := range left {
						n = append(n, note{text: "This old file could not be deleted: " + f, kind: 3})
					}
					if len(a.log.notes) == 1 {
						a.log.set(append([]note{{text: t, kind: 1}}, n...)...)
					}
					if len(a.msgs.notes) == 1 && a.msgs.notes[0].text == t {
						a.msgs.set(append([]note{{text: t, kind: 1}}, n...)...)
					}
				})
			}(os.Getenv("TI2TNS_FILE"))
		}
		os.Unsetenv("TI2TNS_UPDATED")
		os.Unsetenv("TI2TNS_FILE")
	} else if u := a.findNew(); u != nil {
		t := "Version " + u.version + " is in your Downloads folder. Press Update at the top to switch to it."
		a.log.set(note{text: t, kind: 3})
		a.msgs.set(note{text: t, kind: 3})
	}
	sort.SliceStable(args, func(i, j int) bool { return langKind(args[i]) < langKind(args[j]) })
	for _, f := range args {
		if p, err := filepath.Abs(f); err == nil {
			a.addFile(p)
		}
	}
	a.reopenLast()
}

func (a *app) findNew() *update {
	if !a.prefs.updates {
		return nil
	}
	return findUpdate(downloads())
}

func langKind(f string) int { // programs in text form last, so that their page is the one shown
	switch strings.ToLower(filepath.Ext(f)) {
	case ".c", ".h", ".lua", ".txt":
		return 1
	}
	return 0
}

var calcHelp = forSystem(`FILES ON YOUR TI-NSPIRE CX II

1. Plug the calculator in with its USB cable and turn it on.
2. Close TI's software and any browser tab that uses the calculator. Only one program can have it at a time.
3. The app connects by itself while this page is open. If not, press Connect.

SENDING
  Drag .tns files or whole folders into the window, or press Send files.
  They go into the folder that is open here. After converting or compiling, press Send there.

OPENING AND EDITING
  Double-click a file, or click it and press Edit. It opens on the Write page. Change it and press
  Save: it goes back to its place on the calculator. Nothing else is copied or changed.
  This works for documents with a Lua or Python program and for text files. The version before is
  kept on this computer, in the folder backups next to the settings file.
  Finished programs for Ndless and TI's own pages (Notes, Graphs, Calculator) cannot be edited here.

SAVING TO THE COMPUTER
  Click a file and press Save to PC. Ctrl and Shift pick more than one.

BACKUP
  Back up saves every file and folder in one .zip on this computer, game saves too. Restore puts it back:
  Only missing leaves everything that is on the calculator alone. Replace all puts the old versions over it.
  Neither deletes anything else. The calculator's system and its settings are not part of a backup. After a full
  reset, restore first and then install Ndless again.

KEYS
  Enter          open a folder or a file
  Backspace      the folder above
  F2             rename
  Delete         delete, after asking
  F5             look again
  Ctrl+A         all files

IF IT DOES NOT CONNECT
  Leave the game or the shell that is open on the calculator (esc leaves the shell).
  While a program for Ndless runs, the calculator cannot use the cable at all. If the shell starts
  by itself at power-on, leave it first with esc. The app keeps trying by itself.
  Pull the cable out, wait a moment, and plug it back in.
  Try another USB port or cable. Some cables only charge.
{DRIVER}  The message at the bottom says what went wrong. Copy puts it on the clipboard.

This app cannot install or change the calculator's operating system.
`)
