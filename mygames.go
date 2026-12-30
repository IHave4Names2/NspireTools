package main

// My games, on the Write page: every program that was written and compiled here, ready to open again or to send.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// myGame is one program. Either file can be missing.
type myGame struct {
	src, tns string
	auto     bool // src is a copy the app keeps, because the program was never saved
	lang     language
	name     string
	when     int64 // last compiled or saved

	// found out by lookMine
	lab         *label
	size        int64
	stale       bool // changed after it was compiled
	hasSrc, has bool // the files are there
}

type mineView struct {
	open   bool // instead of the editor
	list   []*myGame
	picked map[*myGame]bool
	sel    *myGame
	top    int
	read   bool
	looked time.Time
	msg    note
}

func (a *app) mineFile() string {
	if a.settings == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings), "mygames.txt")
}

// readMine loads the list. The first time it looks for programs from before there was a list.
func (a *app) readMine() {
	v := &a.mine
	if v.read {
		return
	}
	v.read = true
	if v.picked == nil {
		v.picked = map[*myGame]bool{}
	}
	f := a.mineFile()
	if f == "" {
		return
	}
	b, err := os.ReadFile(f)
	if err != nil {
		dirs := []string{a.outDir, a.target(), downloads()}
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(home, "Documents"), filepath.Join(home, "Desktop"))
		}
		for _, s := range []string{a.srcFile, a.last} {
			if s != "" {
				dirs = append(dirs, filepath.Dir(s))
			}
		}
		if v.list = findMine(dirs); len(v.list) > 0 {
			a.storeMine()
		}
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		p := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(p) != 6 {
			continue
		}
		n, _ := strconv.Atoi(p[3])
		w, _ := strconv.ParseInt(p[4], 10, 64)
		if n < 0 || n > int(langProject) || n == int(langText) || p[0] == "" && p[1] == "" {
			continue
		}
		v.list = append(v.list, &myGame{src: p[0], tns: p[1], auto: p[2] == "1", lang: language(n), when: w, name: p[5]})
	}
}

func (a *app) storeMine() {
	f := a.mineFile()
	if f == "" {
		return
	}
	var s strings.Builder
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	for _, g := range a.mine.list {
		auto := "0"
		if g.auto {
			auto = "1"
		}
		fmt.Fprintf(&s, "%s\t%s\t%s\t%d\t%d\t%s\n", clean.Replace(g.src), clean.Replace(g.tns), auto, g.lang, g.when, clean.Replace(g.name))
	}
	if os.MkdirAll(filepath.Dir(f), 0o755) == nil && os.WriteFile(f+".part", []byte(s.String()), 0o644) == nil {
		os.Rename(f+".part", f)
	}
}

// findMine collects programs whose text and .tns lie next to each other in these folders.
func findMine(dirs []string) (out []*myGame) {
	seen := map[string]bool{}
	for _, d := range dirs {
		if d = filepath.Clean(d); d == "." || seen[strings.ToLower(d)] {
			continue
		}
		seen[strings.ToLower(d)] = true
		l, _ := os.ReadDir(d)
		for _, e := range l {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".c" && ext != ".cpp" && ext != ".s" && ext != ".lua" && ext != ".txt" || !e.Type().IsRegular() {
				continue
			}
			src := filepath.Join(d, e.Name())
			tns := filepath.Join(d, titleOf(e.Name())+".tns")
			b, err := os.ReadFile(tns)
			if err != nil || !madeByUs(b) && !nativeByUs(b) {
				continue
			}
			g := &myGame{src: src, tns: tns, lang: langOf(src), name: titleOf(src)}
			if st, err := os.Stat(tns); err == nil {
				g.when = st.ModTime().Unix()
			}
			out = append(out, g)
		}
	}
	return
}

func samePath(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// remember puts a program on the list, or brings its line up to date.
func (a *app) remember(src, tns, text string, lang language, name string) {
	a.readMine()
	v := &a.mine
	auto := false
	if src == "" { // never saved: keep the text, or it would be gone with the window
		if f := a.mineFile(); f != "" {
			dir := filepath.Join(filepath.Dir(f), "programs")
			for _, g := range v.list {
				if g.auto && samePath(g.tns, tns) && langOf(g.src) == lang {
					src = g.src
				}
			}
			if os.MkdirAll(dir, 0o755) == nil {
				if src == "" {
					src = freeName(dir, name+langExt[lang])
				}
				if os.WriteFile(src, []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o644) == nil {
					auto = true
				} else {
					src = ""
				}
			}
		}
	}
	var g *myGame
	var rest []*myGame
	for _, x := range v.list {
		if samePath(x.src, src) || samePath(x.tns, tns) {
			if g == nil {
				g = x
				rest = append(rest, x)
			}
			continue // two lines that turned out to be the same program
		}
		rest = append(rest, x)
	}
	if g == nil {
		g = &myGame{}
		rest = append(rest, g)
	}
	if src != "" {
		g.src, g.auto = src, auto
	}
	if tns != "" {
		g.tns = tns
	}
	g.lang, g.name, g.when = lang, name, time.Now().Unix()
	v.list, v.looked = rest, time.Time{}
	a.storeMine()
}

// lookMine checks the files, so that the list tells the truth.
func (a *app) lookMine() {
	v := &a.mine
	if time.Since(v.looked) < 3*time.Second {
		return
	}
	v.looked = time.Now()
	for _, g := range v.list {
		s1, e1 := os.Stat(g.src)
		s2, e2 := os.Stat(g.tns)
		g.hasSrc, g.has = e1 == nil && g.src != "", e2 == nil && g.tns != ""
		g.stale, g.size = false, 0
		if g.has {
			g.size = s2.Size()
			if g.lang == langProject && e1 == nil {
				if t := newestSource(filepath.Dir(g.src)); t.After(s1.ModTime()) {
					g.stale = t.Sub(s2.ModTime()) > 2*time.Second
				}
			}
			g.stale = g.stale || g.hasSrc && !g.auto && s1.ModTime().Sub(s2.ModTime()) > 2*time.Second
		}
		l := &label{title: g.name}
		if b, err := os.ReadFile(g.tns); err == nil && g.has {
			if own := labelOf(b); own != nil {
				l = own
			}
		}
		if l.color == 0 && l.pix == (label{}).pix {
			if p := artOf(plain(g.name)); p != nil {
				l = p
			} else {
				l = autoLabel(g.name, 0)
			}
		}
		g.lab = l
	}
	sort.SliceStable(v.list, func(i, j int) bool { return v.list[i].when > v.list[j].when })
	if v.sel == nil && len(v.list) > 0 {
		a.pickMine(v.list[0], false)
	}
}

func (a *app) showMine(on bool) {
	v := &a.mine
	a.setPage(1)
	v.open, a.sdk.open, a.test.open = on, false, false
	a.focus = a.home()
	if on {
		a.readMine()
		v.looked, v.msg = time.Time{}, note{}
	}
}

func (a *app) pickMine(g *myGame, more bool) {
	v := &a.mine
	if !more {
		v.picked = map[*myGame]bool{}
	}
	if more && v.picked[g] && len(v.picked) > 1 {
		delete(v.picked, g)
		return
	}
	v.picked[g], v.sel = true, g
}

func (v *mineView) chosen() (out []*myGame) {
	for _, g := range v.list {
		if v.picked[g] {
			out = append(out, g)
		}
	}
	return
}

// openMine puts a program into the editor.
func (a *app) openMine(g *myGame) {
	if !g.hasSrc {
		a.mine.msg = note{text: "The program text of " + g.name + " is gone. Only the finished .tns is left, which can be sent.", kind: 3}
		return
	}
	if g.lang == langProject {
		a.openProject(filepath.Dir(g.src))
		return
	}
	if !g.auto {
		a.openSource(g.src)
		return
	}
	b, err := os.ReadFile(g.src)
	if err != nil {
		a.mine.msg = note{text: g.name + " cannot be opened.", kind: 2}
		return
	}
	a.keepSource(func() {
		a.showMine(false)
		a.lang, a.srcFile, a.far = g.lang, "", nil
		a.code.set(strings.ReplaceAll(string(b), "\r\n", "\n"))
		a.name.set(g.name)
		a.msgs.set(note{text: "This is the text as it was compiled last. It has no file of its own yet: Save gives it one.", kind: 4})
	})
}

// sendMine sends the chosen programs, after compiling those that were changed.
func (a *app) sendMine() {
	v := &a.mine
	var files []string
	for _, g := range v.chosen() {
		if !g.has || g.stale {
			if !g.hasSrc {
				v.msg = note{text: g.name + " is gone from this computer: " + g.tns, kind: 2}
				return
			}
			b, err := os.ReadFile(g.src)
			if err != nil {
				v.msg = note{text: g.name + " cannot be opened.", kind: 2}
				return
			}
			native := a.prefs.luaShell
			if old, err := os.ReadFile(g.tns); err == nil {
				native = isNative(old)
			}
			folder := filepath.Dir(g.src)
			if g.tns != "" {
				folder = filepath.Dir(g.tns)
			}
			if g.tns == "" && a.outDir != "" {
				folder = a.outDir
			}
			text := strings.ToValidUTF8(strings.ReplaceAll(string(b), "\r\n", "\n"), "?")
			if g.lang == langProject || a.wantsGCC(g.lang, text) {
				a.mineGCC(g, text, folder)
				return
			}
			path, lines, ok := a.build(g.lang, g.name, text, filepath.Dir(g.src), folder, native)
			if !ok { // show the mistake where it can be repaired
				why := "it could not be compiled"
				if len(lines) > 0 {
					why = lines[0].text
				}
				v.msg = note{text: g.name + ": " + why + "  Press Edit, then F5.", kind: 2}
				a.pickMine(g, false)
				return
			}
			g.tns, g.when = path, time.Now().Unix()
			a.storeMine()
		}
		files = append(files, g.tns)
	}
	if len(files) > 0 {
		v.looked = time.Time{}
		a.toCalc(files)
	}
}

func (a *app) removeMine() {
	v := &a.mine
	l := v.chosen()
	if len(l) == 0 {
		return
	}
	what := l[0].name
	if len(l) > 1 {
		what = plural(len(l), "game")
	}
	text := "Only the line in this list goes. The files stay on your computer."
	for _, g := range l {
		if g.auto {
			text = "The .tns stays on your computer, but the text of a program that was never saved is deleted."
		}
	}
	a.ask("Remove "+what+"?", text, []string{"Remove", "Cancel"}, func(n int) {
		if n != 0 {
			return
		}
		var rest []*myGame
		for _, g := range v.list {
			if !v.picked[g] {
				rest = append(rest, g)
			} else if g.auto {
				os.Remove(g.src)
			}
		}
		v.list, v.sel, v.picked, v.looked = rest, nil, map[*myGame]bool{}, time.Time{}
		a.storeMine()
	})
}

func (a *app) labelMine() {
	g := a.mine.sel
	if g == nil || !g.has {
		return
	}
	if b, err := os.ReadFile(g.tns); err == nil && !isNative(b) {
		a.mine.msg = note{text: g.name + " is a document, which the shell cannot start. Lua: turn on For the shell under Code and compile it again.", kind: 3}
		return
	}
	a.setPage(3)
	a.addGame(g.tns, "", true)
}

// onCalc tells whether a file of that name is on the connected calculator, as far as the app has seen it.
func (a *app) onCalc(g *myGame) bool {
	if !a.calc.on || g.tns == "" {
		return false
	}
	n := filepath.Base(g.tns)
	for _, x := range a.shell.games {
		if x.remote != "" && !x.fresh && strings.EqualFold(x.remote[strings.LastIndexByte(x.remote, '/')+1:], n) {
			return true
		}
	}
	for _, f := range a.calc.items {
		if !f.dir && strings.EqualFold(f.name, n) {
			return true
		}
	}
	return false
}

/* ---- how it looks ---- */

// writeTabs draws Code and My games above the Write page and returns what is left.
func (a *app) writeTabs(r rect4) rect4 {
	c, l, v := a.c, a.l, &a.mine
	x := r.x + 4
	for i, t := range []string{"Code", "My games", "Ndless SDK", "Test"} {
		on := i == map[bool]int{true: 1}[v.open]+map[bool]int{true: 2}[a.sdk.open]+map[bool]int{true: 3}[a.test.open]
		show := func() {
			if i == 3 {
				a.showTest()
			} else if i == 2 {
				a.showSDK()
			} else {
				a.showMine(i == 1)
			}
		}
		b := rect4{x, r.y - 3, cells(t)*cellW + 14, 14}
		if a.live() {
			a.order = append(a.order, fmt.Sprint("sub", i))
		}
		col := l.dim
		if on {
			c.fill(b.x, b.y, b.w, b.h, l.accent)
			col = l.accText
		} else if a.over(b) {
			c.fill(b.x, b.y, b.w, b.h, l.curLine)
			col = l.text
		}
		c.frame(b, l.line)
		c.text(b.x+7, b.y+4, t, col)
		if a.focus == fmt.Sprint("sub", i) && a.live() {
			c.fill(b.x+3, b.y+b.h-2, b.w-6, 1, col)
			if a.in.key == keyEnter || a.in.key == keySpace {
				a.in.key = 0
				a.do(show)
			}
		}
		if a.over(b) && a.in.down {
			a.do(show)
		}
		x += b.w + 4
	}
	r.y += 14
	r.h -= 14
	return r
}

func (a *app) minePage(r rect4) {
	c, l, v := a.c, a.l, &a.mine
	a.readMine()
	a.lookMine()
	side := max(150, min(200, r.w*28/100))
	list := rect4{r.x, r.y, r.w - side - 9, r.h - 15}
	in := a.panel(list, fmt.Sprintf("My games (%d)", len(v.list)))
	rows := rect4{in.x, in.y, in.w - 7, in.h}
	const rowH = 29
	seen := max(1, rows.h/rowH)
	at := -1
	for i, g := range v.list {
		if g == v.sel {
			at = i
		}
	}
	if a.live() {
		a.order = append(a.order, "mylist")
	}
	a.wheel(rows, &v.top)
	if a.focus == "mylist" && a.live() && len(v.list) > 0 {
		switch k := a.in.key; k {
		case keyUp, keyDown:
			a.in.key = 0
			n := max(0, min(len(v.list)-1, at+map[int]int{keyUp: -1, keyDown: 1}[k]))
			v.top = min(max(v.top, n-seen+1), n)
			a.do(func() { a.pickMine(v.list[n], false) })
		case keyEnter:
			a.in.key = 0
			if v.sel != nil {
				a.do(func() { a.openMine(v.sel) })
			}
		case keyDelete:
			a.in.key = 0
			a.do(a.removeMine)
		}
	}
	v.top = a.scroll("mybar", rect4{rows.x + rows.w, rows.y, 7, rows.h}, v.top, len(v.list), seen)
	c.within(rows, func() {
		if len(v.list) == 0 {
			for i, t := range wrap("Every program you save or compile under Code shows up here by itself. For older ones press Add.", (rows.w-16)/cellW) {
				c.text(rows.x+8, rows.y+8+i*cellH, t, l.dim)
			}
		}
		for i := 0; i <= seen && v.top+i < len(v.list); i++ {
			g := v.list[v.top+i]
			line := rect4{rows.x, rows.y + i*rowH, rows.w, rowH}
			col, dim := l.text, l.dim
			if v.picked[g] {
				c.fill(line.x, line.y, line.w, line.h, l.sel)
				col, dim = l.selText, l.selText
			} else if a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
			}
			if g.lab != nil {
				a.smallLabel(g.lab, line.x+4, line.y+2, 2)
			}
			c.text(line.x+35, line.y+6, fit(g.name, (line.w-40)/cellW, false), col)
			t := langNames[g.lang]
			switch {
			case !g.has && !g.hasSrc:
				t += "   the files are gone"
			case !g.has:
				t += "   not compiled yet"
			case g.stale:
				t += "   changed, compiled again when sent"
			default:
				t += "   " + size(uint64(g.size))
			}
			if a.onCalc(g) {
				t += "   on the calculator"
			}
			c.text(line.x+35, line.y+17, fit(t, (line.w-40)/cellW, false), dim)
			if a.over(line) {
				a.hint = "Double-click to edit. Ctrl+click picks more than one"
				if a.in.down {
					a.focus = "mylist"
					more, twice := a.in.ctrl, a.in.double
					a.do(func() {
						if a.pickMine(g, more); twice && !more {
							a.openMine(g)
						}
					})
				}
			}
		}
	})

	opt := a.panel(rect4{list.x + list.w + 7, r.y, side, list.h}, "Game")
	x, y, w := opt.x+7, opt.y+6, opt.w-14
	bottom := opt.y + opt.h
	l1 := v.chosen()
	free := a.calc.busy == ""
	half := (w - 4) / 2
	if v.sel != nil && len(l1) == 1 {
		g := v.sel
		if room := bottom - y - 23*4 - 58; room >= 48 && g.lab != nil {
			k := min(2, room/48)
			a.smallLabel(g.lab, x+(w-48*k)/2, y, -k)
			y += 48*k + 6
		}
		for i, t := range wrap(g.name, w/cellW) {
			if i < 2 {
				c.text(x, y, t, l.text)
				y += 10
			}
		}
		if g.when > 0 {
			c.text(x, y, fit(time.Unix(g.when, 0).Format("2 Jan 2006 15:04"), w/cellW, false), l.dim)
			y += 10
		}
		where := g.src
		if g.auto || where == "" {
			where = g.tns
		}
		c.text(x, y, fit(where, w/cellW, true), l.dim)
		if a.over(rect4{x, y, w, 9}) {
			a.hint = where
		}
	} else if len(l1) > 1 {
		c.text(x, y, plural(len(l1), "game")+" picked", l.text)
	}
	one := v.sel != nil && len(l1) == 1
	b := func(row, col int) rect4 {
		return rect4{x + col*(half+4), bottom - 23*row, half + col*(w-2*half-4), 18}
	}
	if a.button("myadd", b(1, 0), "Add", "add", true, false) {
		a.do(a.addMine)
	}
	if a.button("mydrop", b(1, 1), "Remove", "", len(l1) > 0, false) {
		a.do(a.removeMine)
	}
	if a.button("myfolder", b(2, 0), "Folder", "folder", one && (v.sel.has || v.sel.hasSrc), false) {
		a.do(func() {
			f := v.sel.tns
			if !v.sel.has {
				f = v.sel.src
			}
			a.p.openFolder(filepath.Dir(f))
		})
	}
	if a.button("mylabel", b(2, 1), "Label", "pen", one && v.sel.has, false) {
		a.do(a.labelMine)
	}
	if a.button("myedit", b(3, 0), "Edit", "new", one && v.sel.hasSrc, false) {
		a.do(func() { a.openMine(v.sel) })
	}
	if a.button("mytest", b(3, 1), "Test", "calc", one && (v.sel.has || v.sel.hasSrc) && a.sdk.busy == "", false) {
		a.do(a.testMine)
	}
	if a.over(b(3, 1)) {
		a.hint = "Play it here, without the calculator (F6)"
	}
	send := "Send to calculator"
	if len(l1) > 1 {
		send = fmt.Sprintf("Send %d games", len(l1))
	}
	if a.button("mysend", rect4{x, bottom - 97, w, 23}, send, "play", len(l1) > 0 && free, true) {
		a.do(a.sendMine)
	}
	m := v.msg
	if m.text == "" {
		m = note{text: "Programs you write and compile are kept here. Send puts the picked ones on the calculator.", kind: 4}
	}
	c.text(r.x+2, r.y+r.h-9, fit(m.text, r.w/cellW, false), [5]uint32{l.text, l.good, l.bad, l.warn, l.dim}[m.kind])
}

func (a *app) addMine() {
	n := 0
	for _, f := range a.p.openFiles("Add programs you wrote", "Programs|*.c;*.cpp;*.cc;*.s;*.lua;*.txt|All files|*.*||", true) {
		ext := strings.ToLower(filepath.Ext(f))
		b, err := os.ReadFile(f)
		if err != nil || ext != ".c" && ext != ".cpp" && ext != ".cc" && ext != ".s" && ext != ".lua" && ext != ".txt" || strings.ContainsRune(string(b), 0) {
			continue
		}
		tns := filepath.Join(filepath.Dir(f), titleOf(f)+".tns")
		if t, err := os.ReadFile(tns); err != nil || !madeByUs(t) && !nativeByUs(t) {
			tns = ""
		}
		a.remember(f, tns, "", langOf(f), titleOf(f))
		n++
	}
	if n > 0 {
		a.mine.sel = nil
		a.mine.msg = note{text: "Added " + plural(n, "program") + ".", kind: 1}
	}
}

// smallLabel draws a label shrunk by k, or made larger by -k.
func (a *app) smallLabel(lab *label, x, y, k int) {
	n, up := labelSize, 1
	if k > 0 {
		n = labelSize / k
	} else {
		up, k = -k, 1
	}
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			p := lab.pix[(j*k+k/2)*labelSize+i*k+k/2]
			if p >= labelHole {
				p = lab.color
			}
			if up == 1 {
				a.c.dot(x+i, y+j, p)
			} else {
				a.c.fill(x+i*up, y+j*up, up, up, p)
			}
		}
	}
}

const mineHelp = `MY GAMES

Every program you save or compile under Code is in this list, the newest first. A program that you
only compiled and never saved is there too: the app keeps its text for you.

  Send to calculator   sends the picked games. One that you changed is compiled first
  Edit                 opens the program under Code. Double-click and Enter do the same
  Label                opens its picture on the Shell page, for programs that need Ndless
  Folder               shows where the .tns is
  Add                  puts programs on the list that you wrote before
  Remove               takes them off the list. Your files stay

Ctrl and click picks more than one, to send them together.
"On the calculator" means that the connected calculator has a file of that name.
`
