package main

// The Shell page: paint the label a game shows in the shell, and put the shell on the calculator.

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type shellGame struct {
	path   string
	remote string // where it came from on the calculator
	lab    *label
	undo   []label
	redo   []label
	dirty  bool
	unsent bool // saved here, but not on the calculator yet
	fresh  bool // a new game for the calculator: the file itself has to go there
	sure   bool // the shell on the calculator has it in its list
	auto   bool // the label was made from the title
	art    int  // 2 when art.go has a picture for it, 1 when not, 0 not looked yet
}

type shellView struct {
	games  []*shellGame
	sel    int
	top    int
	title  *textEdit
	name   *textEdit // of the shell
	auto   bool      // start with the calculator
	tool   int
	stamp  int
	color  uint32
	recent []uint32
	base   label // the label before the stroke that is being drawn
	from   [2]int
	last   [2]int
	msg    note
	tries  int
	pack   []packItem // the labels that are on the calculator
	hasArt bool       // and the app's own pictures are too
	goal   string     // a file on the calculator to choose when the list is there
}

const (
	toolPen = iota
	toolErase
	toolFill
	toolLine
	toolBox
	toolPick
	toolStamp
)

var toolNames = []struct{ icon, hint string }{{"pen", "Pencil"}, {"erase", "Eraser"}, {"fill", "Fill an area"}, {"line", "Line"}, {"box", "Filled box"}, {"pick", "Take a color from the label"}}

var shellPalette = []uint32{0x000000, 0x3A3F4A, 0x8A93A2, 0xFFFFFF, 0x7A3B1E, 0xC8793A, 0xF2C48D, 0xC02030, 0xFF6A5A, 0xFF9A28, 0xFFE048, 0x2E8A3C,
	0x7EDB4A, 0x1C7F86, 0x4AD8D8, 0x1C48B8, 0x4A9CFF, 0x5030A0, 0xA060F0, 0xE050C8, 0xFFB0D8, 0x14203C, 0x5A2A5A, 0x28C080}

func (a *app) shellPage(r rect4) {
	c, l, v := a.c, a.l, &a.shell
	r.h -= 13
	cv := &a.calc
	if cv.busy != "" {
		c.text(r.x+2, r.y+r.h+5, fit(cv.busy+"...", (r.w-130)/cellW, false), l.text)
		if total := cv.total.Load(); total > 0 {
			bar := rect4{r.x + r.w - 122, r.y + r.h + 4, 120, 9}
			c.fill(bar.x, bar.y, bar.w, bar.h, l.curLine)
			c.fill(bar.x, bar.y, int(int64(bar.w)*min(cv.done.Load(), total)/total), bar.h, l.accent)
			c.frame(bar, l.line)
		}
	} else if v.msg.text != "" {
		c.text(r.x+2, r.y+r.h+5, fit(v.msg.text, r.w/cellW, false), [5]uint32{l.text, l.good, l.bad, l.warn, l.dim}[v.msg.kind])
	}
	left := max(118, min(210, r.w*22/100))
	side := max(150, min(230, r.w*25/100))
	list := rect4{r.x, r.y, left, r.h - 2}
	mid := rect4{r.x + left + 7, r.y, r.w - left - side - 16, r.h - 2}
	opt := rect4{mid.x + mid.w + 7, r.y, side, r.h - 2}
	g := v.current()

	/* the games */
	name := "Games"
	if cv.bus != nil && !cv.on {
		switch {
		case cv.busy != "":
			name = "Connecting..."
		case cv.found.here:
			name = "Games - no answer"
		case cv.found.sick:
			name = "Games - replug cable"
		default:
			name = "Games - not plugged in"
		}
	}
	in := a.panel(list, fit(name, (list.w-10)/cellW, false))
	listB := 26 + 42
	bare := len(v.bare())
	if bare > 0 {
		listB += 21
	}
	rows := rect4{in.x, in.y, in.w - 7, in.h - listB}
	const rowH = 17
	seen := max(1, rows.h/rowH)
	if a.live() {
		a.order = append(a.order, "sgames")
	}
	a.wheel(rows, &v.top)
	if a.focus == "sgames" && a.live() && len(v.games) > 0 && (a.in.key == keyUp || a.in.key == keyDown) {
		n := max(0, min(len(v.games)-1, v.sel+map[int]int{keyUp: -1, keyDown: 1}[a.in.key]))
		a.in.key = 0
		v.top = min(max(v.top, n-seen+1), n)
		a.do(func() { a.chooseGame(n) })
	}
	v.top = a.scroll("sbar", rect4{rows.x + rows.w, rows.y, 7, rows.h}, v.top, len(v.games), seen)
	c.within(rows, func() {
		if len(v.games) == 0 {
			for i, t := range wrap("Connect your calculator and its games show up here. Games you convert or compile do too, and Add takes any other.", (rows.w-12)/cellW) {
				c.text(rows.x+6, rows.y+7+i*cellH, t, l.dim)
			}
		}
		for i := 0; i <= seen && v.top+i < len(v.games); i++ {
			n := v.top + i
			q := v.games[n]
			line := rect4{rows.x, rows.y + i*rowH, rows.w, rowH}
			col := l.text
			if n == v.sel {
				c.fill(line.x, line.y, line.w, line.h, l.sel)
				col = l.selText
			} else if a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
			}
			for y := 0; y < 12; y++ {
				for x := 0; x < 12; x++ {
					p := q.lab.pix[(y*4+2)*labelSize+x*4+2]
					if p >= labelHole {
						p = q.lab.color
					}
					c.dot(line.x+4+x, line.y+2+y, p)
				}
			}
			t := q.lab.title
			if q.dirty || q.unsent || q.inPack() && q.auto && q.art == 2 && !v.hasArt {
				t = "* " + t
			}
			c.text(line.x+20, line.y+5, fit(t, (line.w-24)/cellW, false), col)
			if a.over(line) {
				a.hint = q.path
				if q.remote != "" {
					a.hint = "On the calculator: " + shownPath(q.remote)
					if q.dirty || q.unsent {
						a.hint += "   * the label is not on the calculator yet"
					}
				}
				if a.in.down {
					a.focus = "sgames"
					a.do(func() { a.chooseGame(n) })
				}
			}
		}
	})
	c.fill(in.x, in.y+in.h-listB, in.w, 1, l.btnLo)
	b1 := rect4{in.x + 5, in.y + in.h - listB + 4, in.w - 10, 18}
	if cv.scanning {
		if a.button("sget", b1, "Stop", "", !cv.stop.Load(), false) {
			cv.stop.Store(true)
		}
	} else if a.button("sget", b1, map[bool]string{true: "Get from calculator", false: "Get from calc"}[b1.w >= 19*cellW+8], "", cv.bus != nil && cv.busy == "", false) {
		a.do(a.getGames)
	}
	if a.over(b1) {
		a.hint = "Lists the games on the calculator again. The games are not copied"
	}
	if bare > 0 {
		b1.y += 21
		if a.button("sart", b1, fmt.Sprintf("Add pictures (%d)", bare), "", cv.busy == "", true) {
			a.do(a.usePictures)
		}
		if a.over(b1) {
			a.hint = "The app has pixel art for these games. Puts it on their labels. Labels you made stay as they are"
		}
	}
	wait := v.waiting()
	b1.y += 21
	sendAll := "Send labels"
	if len(wait) > 0 {
		sendAll = fmt.Sprintf("Send labels (%d)", len(wait))
	}
	send := len(wait) > 0 || v.missingArt()
	if a.button("sall", b1, sendAll, "", send && cv.busy == "", send) {
		a.do(a.sendLabels)
	}
	if a.over(b1) {
		a.hint = "Puts all new pictures on the calculator in one small file. The games are not touched"
	}
	half := (in.w - 14) / 2
	if a.button("sadd", rect4{in.x + 5, in.y + in.h - 22, half, 18}, "Add", "add", true, false) {
		a.do(func() {
			for _, f := range a.p.openFiles("Add games", "TI-Nspire files|*.tns;*.lua|All files|*.*||", true) {
				a.addGame(f, "", true)
			}
		})
	}
	if a.button("sdrop", rect4{in.x + 9 + half, in.y + in.h - 22, half, 18}, "Remove", "", g != nil, false) {
		a.do(a.dropGame)
	}
	if a.over(rect4{in.x + 9 + half, in.y + in.h - 22, half, 18}) {
		a.hint = "Takes the game off this list. The file stays where it is"
	}

	/* the painting */
	in = a.panel(mid, "Label")
	zoom := max(2, min((in.w-34)/labelSize, (in.h-40)/labelSize))
	size := zoom * labelSize
	area := rect4{in.x + 26 + (in.w-30-size)/2, in.y + 5 + (in.h-40-size)/2, size, size}
	for i, t := range toolNames {
		b := rect4{in.x + 4, in.y + 5 + i*19, 18, 18}
		if a.toolButton("tool"+t.icon, b, t.icon, t.hint, v.tool == i, g != nil) {
			v.tool = i
		}
	}
	if a.toolButton("toolstamp", rect4{in.x + 4, in.y + 5 + 6*19, 18, 18}, "stamp", "Stamps: small pictures to place", v.tool == toolStamp, g != nil) {
		a.do(a.chooseStamp)
	}
	if a.toolButton("undo", rect4{in.x + 4, in.y + 9 + 7*19, 18, 18}, "undo", "Undo (Ctrl+Z)", false, g != nil && len(g.undo) > 0) {
		a.do(func() { a.undoLabel(false) })
	}
	if a.toolButton("redo", rect4{in.x + 4, in.y + 9 + 8*19, 18, 18}, "redo", "Redo (Ctrl+Y)", false, g != nil && len(g.redo) > 0) {
		a.do(func() { a.undoLabel(true) })
	}
	c.frame(rect4{area.x - 1, area.y - 1, size + 2, size + 2}, l.line)
	if g != nil {
		a.paint(area, zoom, g)
		for y := 0; y < labelSize; y++ {
			for x := 0; x < labelSize; x++ {
				p := g.lab.pix[y*labelSize+x]
				if p >= labelHole { // a checkerboard
					p = blend(g.lab.color, 0, .72)
					if (x/2+y/2)%2 == 0 {
						p = blend(g.lab.color, 0, .62)
					}
				}
				c.fill(area.x+x*zoom, area.y+y*zoom, zoom, zoom, p)
			}
		}
		if zoom > 4 {
			for i := 8; i < labelSize; i += 8 {
				for k := 0; k < size; k += 4 {
					c.dot(area.x+i*zoom, area.y+k, blend(c.pix[(area.y+k)*c.w+area.x+i*zoom], 0x808080, .5))
					c.dot(area.x+k, area.y+i*zoom, blend(c.pix[(area.y+i*zoom)*c.w+area.x+k], 0x808080, .5))
				}
			}
		}
	} else {
		c.fill(area.x, area.y, size, size, l.curLine)
		c.text(area.x+size/2-cells("Pick a game")*cellW/2, area.y+size/2-4, "Pick a game", l.dim)
	}
	/* colors */
	y := in.y + in.h - 29
	c.fill(in.x+4, y, 22, 25, l.line)
	c.fill(in.x+5, y+1, 20, 23, v.color)
	cw := 12
	x := in.x + 30
	for i, p := range shellPalette {
		b := rect4{x + i%12*(cw+1), y + i/12*13, cw, 12}
		c.fill(b.x, b.y, b.w, b.h, l.line)
		c.fill(b.x+1, b.y+1, b.w-2, b.h-2, p)
		if a.over(b) && a.in.down {
			v.color = p
			a.keepTool()
		}
	}
	x += 12*(cw+1) + 3
	if w := in.x + in.w - 5 - x; w > 24 { // every color: across the hue, down from white over full color to black
		b := rect4{x, y, w, 25}
		for j := 0; j < b.h; j++ {
			for i := 0; i < b.w; i++ {
				c.dot(b.x+i, b.y+j, spectrum(float64(i)/float64(b.w), float64(j)/float64(b.h-1)))
			}
		}
		if fx, fy, on := a.dragIn("spectrum", b); on {
			v.color = spectrum(fx*.999, fy)
			a.keepTool()
		}
		if a.over(b) {
			a.hint = "Any color: click or drag"
		}
	}

	/* the cartridge */
	in = a.panel(opt, "Cartridge")
	x, y = in.x+7, in.y+6
	w := in.w - 14
	bottom := in.y + in.h
	const shellH = 88 // the part about the shell at the bottom
	const formH = 19 + 21 + 23
	pic := bottom - shellH - formH - y
	scale := 1
	if pic >= 2*76 && w >= 2*62 {
		scale = 2
	}
	if pic >= 74 && g != nil {
		a.cartridge(x+w/2-31*scale, y+(pic-72*scale)/2, scale, g.lab)
	}
	y = bottom - shellH - formH
	a.edit("stitle", rect4{x, y, w, 16}, v.title)
	if g != nil {
		if t := v.title.String(); t != g.lab.title {
			g.lab.title, g.dirty = t, true
		}
	}
	if a.over(rect4{x, y, w, 16}) {
		a.hint = "The title the shell shows"
	}
	y += 19
	third := (w - 6) / 3
	if a.button("spic", rect4{x, y, third, 18}, "Image", "", g != nil, false) {
		a.do(func() {
			if f := a.p.openFiles("Choose a picture", "Pictures|*.png;*.jpg;*.jpeg;*.gif|All files|*.*||", false); len(f) > 0 {
				a.usePicture(f[0])
			}
		})
	}
	if a.over(rect4{x, y, third, 18}) {
		a.hint = "Make the label from a picture on this computer. Dragging one here works too"
	}
	if a.button("sauto", rect4{x + third + 3, y, third, 18}, "Auto", "", g != nil, false) {
		a.do(func() {
			v.tries++
			n := autoLabel(g.lab.title, v.tries)
			if p := artFor(g); p != nil && p.pix != g.lab.pix && v.tries%2 == 1 {
				n = p
			}
			a.change(func(q *label) { q.pix, q.color = n.pix, n.color })
		})
	}
	if a.over(rect4{x + third + 3, y, third, 18}) {
		a.hint = "Make a label by itself: a picture if the app has one for this game, or one from the title. Press again for another"
	}
	if a.button("scolor", rect4{x + 2*third + 6, y, w - 2*third - 6, 18}, "Case", "", g != nil, false) {
		a.do(func() { a.change(func(q *label) { q.color = v.color }) })
	}
	if a.over(rect4{x + 2*third + 6, y, w - 2*third - 6, 18}) {
		a.hint = "Give the cartridge the chosen color"
	}
	y += 21
	half = (w - 4) / 2
	if a.button("ssave", rect4{x, y, half, 19}, "Save", "save", g != nil, true) {
		a.do(func() { a.saveLabel(g) })
	}
	if a.over(rect4{x, y, half, 19}) {
		a.hint = "Put the label into the game's .tns file (Ctrl+S)"
	}
	if a.button("ssend", rect4{x + half + 4, y, w - half - 4, 19}, "Send", "play", g != nil, false) {
		a.do(func() {
			if a.saveLabel(g) {
				a.sendGame(g)
			}
		})
	}
	if a.over(rect4{x + half + 4, y, w - half - 4, 19}) {
		a.hint = "Save, and put the game on the calculator"
	}

	/* the shell */
	y = bottom - shellH + 2
	c.fill(in.x, y, in.w, 12, l.accent)
	c.text(in.x+6, y+3, "Shell", l.accText)
	y += 17
	c.text(x, y+5, "Name", l.dim)
	a.edit("sname", rect4{x + 28, y, w - 28, 16}, v.name)
	y += 20
	if a.toggle("sboot", rect4{x, y, w, 16}, v.auto) {
		v.auto = !v.auto
	}
	c.text(x, y+5, fit("Start at power-on", (w-30)/cellW, false), l.text)
	if a.over(rect4{x, y, w, 16}) {
		a.hint = "Opens the shell as soon as Ndless loads. Try the shell by hand once before you turn this on"
	}
	y += 21
	if a.button("sinstall", rect4{x, y, w - 44, 24}, "Install", "play", true, true) {
		a.do(a.installShell)
	}
	if a.over(rect4{x, y, w - 44, 24}) {
		a.hint = "Sends the shell to My Documents, in the colors this app has now"
	}
	if a.button("scode", rect4{x + w - 40, y, 40, 24}, "Code", "", true, false) {
		a.do(a.shellCode)
	}
	if a.over(rect4{x + w - 40, y, 40, 24}) {
		a.hint = "Open the shell's program on the Write page, to change it and compile it yourself"
	}
}

func spectrum(fx, fy float64) uint32 {
	if fy < .5 {
		return fromHSV(fx, fy*2, 1)
	}
	return fromHSV(fx, 1, 2-2*fy)
}

func (a *app) toolButton(id string, r rect4, icon, hint string, on, enabled bool) bool {
	hit := a.button(id, r, "", icon, enabled, on)
	if a.over(r) {
		a.hint = hint
	}
	return hit
}

// keepTool goes back to painting after a color was chosen with a tool that does not paint.
func (a *app) keepTool() {
	if a.shell.tool == toolErase || a.shell.tool == toolPick {
		a.shell.tool = toolPen
	}
}

func (v *shellView) current() *shellGame {
	if v.sel >= 0 && v.sel < len(v.games) {
		return v.games[v.sel]
	}
	return nil
}

/* ---- painting ---- */

func set(q *label, x, y int, c uint32) {
	if x >= 0 && y >= 0 && x < labelSize && y < labelSize {
		q.pix[y*labelSize+x] = c
	}
}

func stroke(q *label, x0, y0, x1, y1 int, c uint32) {
	n := max(abs(x1-x0), abs(y1-y0), 1)
	for i := 0; i <= n; i++ {
		set(q, x0+((x1-x0)*i*2+n*sign(x1-x0))/(2*n), y0+((y1-y0)*i*2+n*sign(y1-y0))/(2*n), c)
	}
}

func sign(n int) int {
	if n < 0 {
		return -1
	} else if n > 0 {
		return 1
	}
	return 0
}

func flood(q *label, x, y int, c uint32) {
	was := q.pix[y*labelSize+x]
	if was == c {
		return
	}
	todo := []int{y*labelSize + x}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if q.pix[p] != was {
			continue
		}
		q.pix[p] = c
		if p%labelSize > 0 {
			todo = append(todo, p-1)
		}
		if p%labelSize < labelSize-1 {
			todo = append(todo, p+1)
		}
		if p >= labelSize {
			todo = append(todo, p-labelSize)
		}
		if p < labelSize*(labelSize-1) {
			todo = append(todo, p+labelSize)
		}
	}
}

func (g *shellGame) remember() {
	if g.undo = append(g.undo, *g.lab); len(g.undo) > 100 {
		g.undo = g.undo[1:]
	}
	g.redo = nil
	g.dirty = true
}

func (a *app) paint(area rect4, zoom int, g *shellGame) {
	v := &a.shell
	if !a.live() {
		return
	}
	at := [2]int{floorDiv(a.mx-area.x, zoom), floorDiv(a.my-area.y, zoom)}
	if a.over(area) && a.in.down {
		a.focus = "paint"
		x, y := at[0], at[1]
		if v.tool == toolPick {
			if p := g.lab.pix[y*labelSize+x]; p < labelHole {
				v.color = p
			}
			v.tool = toolPen
			return
		}
		g.remember()
		a.active = "paint"
		v.base, v.from, v.last = *g.lab, at, at
		switch v.tool {
		case toolFill:
			flood(g.lab, x, y, v.color)
			a.active = ""
		case toolStamp:
			placeStamp(g.lab, v.stamp, x, y, v.color)
			a.active = ""
		}
	}
	if a.active != "paint" {
		return
	}
	switch v.tool {
	case toolPen, toolErase:
		c := v.color
		if v.tool == toolErase {
			c = labelHole
			for dy := -1; dy <= 0; dy++ {
				for dx := -1; dx <= 0; dx++ {
					stroke(g.lab, v.last[0]+dx, v.last[1]+dy, at[0]+dx, at[1]+dy, c)
				}
			}
		}
		stroke(g.lab, v.last[0], v.last[1], at[0], at[1], c)
		v.last = at
	case toolLine:
		g.lab.pix = v.base.pix
		stroke(g.lab, v.from[0], v.from[1], at[0], at[1], v.color)
	case toolBox:
		g.lab.pix = v.base.pix
		for y := max(0, min(v.from[1], at[1])); y <= min(labelSize-1, max(v.from[1], at[1])); y++ {
			for x := max(0, min(v.from[0], at[0])); x <= min(labelSize-1, max(v.from[0], at[0])); x++ {
				set(g.lab, x, y, v.color)
			}
		}
	}
}

func floorDiv(a, b int) int {
	if a < 0 {
		return -((-a + b - 1) / b)
	}
	return a / b
}

func (a *app) change(f func(*label)) {
	if g := a.shell.current(); g != nil {
		g.remember()
		f(g.lab)
	}
}

func (a *app) undoLabel(redo bool) {
	g := a.shell.current()
	if g == nil {
		return
	}
	from, to := &g.undo, &g.redo
	if redo {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		t := g.lab.title
		*to = append(*to, *g.lab)
		*g.lab = (*from)[n-1]
		g.lab.title = t
		*from = (*from)[:n-1]
		g.dirty = true
	}
}

/* ---- stamps: # the chosen color, o darker, + lighter, x black, w white ---- */

var stamps = [][]string{
	{"................", "..xxx....xxx....", ".x#++x..x###x...", "x#+w+#xx#####x..", "x#ww+########x..", "x#+w#########x..", "x############x..", "x###########ox..", ".x#########ox...", "..x#######ox....", "...x#####ox.....", "....x###ox......", ".....x#ox.......", "......xx........", "................", "................"},
	{".......xx.......", ".......xx.......", "......x+#x......", "......x+#x......", ".....x+##ox.....", "xxxxxx+##oxxxxxx", "x+++++###ooooo#x", ".x############x.", "..x##########x..", "...x########x...", "...x########x...", "..x####xx###ox..", "..x##ox..xo##x..", ".x##ox....xo##x.", ".x#ox......xo#x.", ".xxx........xxx."},
	{".............xxx", "............xw+x", "...........xw+#x", "..........xw+#x.", ".........xw+#x..", "........xw+#x...", ".......xw+#x....", "..x...xw+#x.....", ".xox.xw+#x......", ".xooxw+#x.......", "..xoo+#x........", "...xoox.........", "..xoxoox........", ".xox.xxox.......", "xox....xx.......", "xx.............."},
	{".....xxxxxx.....", "...xx######xx...", "..x##########x..", ".x############x.", ".x#ww##ww#####x.", "x#wwww#wwww####x", "x#wxxw#wxxw####x", "x#wxxw#wxxw####x", "x##ww###ww#####x", "x##############x", "x##############x", "x##############x", "x##############x", "x###x###xx##x##x", "x##x.x#x..xx.x#x", ".xx...x.......x."},
	{".....xxxxxx.....", "...xxwwwwwwxx...", "..xwwwwwwwwwwx..", ".xwwwwwwwwwwwwx.", ".xwwwwwwwwwwwwx.", "xwwxxxwwwxxxwwwx", "xwwxxxwwwxxxwwwx", "xwwxxxwwwxxxwwwx", "xwwwwwwxwwwwwwwx", ".xwwwwxxxwwwwwx.", ".xwwwwwwwwwwwwx.", "..xxwwwwwwwwxx..", "...xwxwxwxwxx...", "...xwxwxwxwx....", "...xxwwwwwxx....", ".....xxxxx......"},
	{"xxxxxxxxxxxxxxxx", "x++++++++++++++x", "x+############ox", "x+##xx#####xx#ox", "x+##xx#####xx#ox", "x+############ox", "x+############ox", "x+############ox", "x+############ox", "x+############ox", "x+############ox", "x+##xx#####xx#ox", "x+##xx#####xx#ox", "x+############ox", "xooooooooooooo#x", "xxxxxxxxxxxxxxxx"},
	{".......xx.......", "......x+#x......", "......x+#x......", ".....x+##ox.....", ".....xwwoox.....", "....x+wwwwox....", "....x+#ww#ox....", "....x+####ox....", "..x.x+####ox.x..", ".x#xx+####oxx#x.", "x##xx+####oxx##x", "x##############x", "x#oxxx####xxxo#x", "xxx..x####x..xxx", "......x##x......", ".......xx......."},
	{"................", "................", "....xxxxxxxx....", "...x+++x++++x...", "..x+www+wwww+x..", "..x+www+wwww+x..", "xxx+++++++++++xx", "x+#############x", "xw#############x", "x##############x", "x##xxx####xxx##x", "xoxxwxxooxxwxxox", "xxxwwwxxxxwwwxxx", "..xxwxx..xxwxx..", "...xxx....xxx...", "................"},
	{"................", ".xx..........xx.", "x##xxxxxxxxxx##x", "x##############x", "x+##x######w###x", ".x+#x#####w#w#x.", ".xxxxx#####w##x.", ".x##x######w##x.", ".x##x#####w#w#x.", ".x#########w##x.", "x###xxxxxxxx###x", "x##xx......xx##x", "x#ox........xo#x", "xxx..........xxx", "................", "................"},
	{"......xxxx......", "....xx+++#xx....", "...x+w+#####x...", "..x+ww+######x..", "..x+w+#######x..", ".x++########oox.", ".x+#########oox.", ".x##########oox.", "..x########oox..", "..x#######ooox..", "...x####oooox...", "....xxoooxxx....", "...xxxxxxxxxx...", "..xoooooooooox..", "..xxxxxxxxxxxx..", "................"},
	{"................", "..x..........x..", ".x#x........x#x.", ".x##x.xxxx.x##x.", "..x##x####x##x..", "...x########x...", "..x##########x..", ".x#xx####xx###x.", ".x#xwx##xwx###x.", ".x#xxx##xxx###x.", ".x############x.", "..x##xxxxxx##x..", "...x##wxwx##x...", "....x######x....", ".....xxxxxx.....", "................"},
	{"...xxxxxxxxxx...", "...x++######x...", ".xxx+w#####oxxx.", "x#xx+w#####oxx#x", "x#.x+w#####ox.#x", "x#.x+######ox.#x", ".x#x+######ox#x.", "..xx+######oxx..", "....x+####ox....", ".....x+##ox.....", "......x##x......", "......x##x......", ".....x+##ox.....", "....x+####ox....", "...xxxxxxxxxx...", "................"},
}

func placeStamp(q *label, n, cx, cy int, c uint32) {
	cols := map[byte]uint32{'#': c, 'o': blend(c, 0, .35), '+': blend(c, 0xFFFFFF, .45), 'x': 0x101018, 'w': 0xFFFFFF}
	for y, l := range stamps[n] {
		for x := 0; x < len(l); x++ {
			if p, ok := cols[l[x]]; ok {
				for k := 0; k < 4; k++ {
					set(q, cx-16+2*x+k%2, cy-16+2*y+k/2, p)
				}
			}
		}
	}
}

func (a *app) chooseStamp() {
	v := &a.shell
	a.ask("Stamps", "", []string{"Close"}, nil)
	a.modal.w, a.modal.h = 6*40+16, 2*40+48
	a.modal.draw = func(in rect4, done func(int)) {
		for i := range stamps {
			b := rect4{in.x + 7 + i%6*40, in.y + 6 + i/6*40, 38, 38}
			hit, _ := a.pressed(fmt.Sprint("stamp", i), b)
			a.c.fill(b.x, b.y, b.w, b.h, map[bool]uint32{true: a.l.sel, false: a.l.curLine}[a.over(b) || a.focus == fmt.Sprint("stamp", i)])
			var q label
			for k := range q.pix {
				q.pix[k] = labelHole
			}
			placeStamp(&q, i, 16, 16, v.color)
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					if p := q.pix[y*labelSize+x]; p < labelHole {
						a.c.dot(b.x+3+x, b.y+3+y, p)
					}
				}
			}
			if hit {
				a.do(func() { v.stamp, v.tool = i, toolStamp })
				done(0)
			}
		}
	}
}

// cartridge draws a game the way the shell does.
func (a *app) cartridge(x, y, s int, q *label) {
	c := a.c
	hi, lo, edge := blend(q.color, 0xFFFFFF, .34), blend(q.color, 0, .4), blend(q.color, 0, .72)
	w, h := 62*s, 72*s
	c.fill(x+2*s+1, y+3*s, w-1, h, blend(a.l.panel, 0, .25))
	c.fill(x+1, y, w-2, h, edge)
	c.fill(x, y+1, w, h-2, edge)
	c.fill(x+s, y+s, w-2*s, h-2*s, q.color)
	c.fill(x+s+1, y+s, w-2*s-2, s, hi)
	c.fill(x+s, y+s+1, s, h-2*s-2, hi)
	c.fill(x+w-2*s, y+s+1, s, h-2*s-2, lo)
	for i := 0; i < 4; i++ {
		c.fill(x+6*s, y+(4+i*2)*s, 50*s, s, lo)
	}
	lx, ly := x+7*s, y+14*s
	c.fill(lx-2*s, ly-2*s, 52*s, 52*s, edge)
	c.fill(lx, ly, 48*s, 48*s, 0x202428)
	for j := 0; j < labelSize; j++ {
		for i := 0; i < labelSize; i++ {
			if p := q.pix[j*labelSize+i]; p < labelHole {
				c.fill(lx+i*s, ly+j*s, s, s, p)
			}
		}
	}
	for i := 0; i < 9; i++ {
		c.fill(x+(5+i*6)*s, y+h-5*s, 4*s, 4*s, 0xE8BC40)
	}
}

/* ---- games ---- */

func (a *app) chooseGame(n int) {
	v := &a.shell
	v.sel = n
	if g := v.current(); g != nil {
		v.title.set(g.lab.title)
	} else {
		v.title.set("")
	}
}

// addGame puts a game on the list of the Shell page. show also selects it and explains when it cannot be used.
func (a *app) addGame(path, remote string, show bool) bool {
	v := &a.shell
	b, err := os.ReadFile(path)
	why := ""
	switch {
	case err != nil:
		why = filepath.Base(path) + " cannot be opened."
	case isShell(b):
		why = "This is the shell itself."
	case !isNative(b):
		if !show {
			return false
		}
		// a Lua game: make the version that the shell can start, next to it
		prog, _, _, err := luaToNative(path, b)
		if err != nil {
			why = filepath.Base(path) + ": " + err.Error() + "."
			break
		}
		to := ndlessName(path)
		if err = os.WriteFile(to, keepLabel(to, prog), 0o644); err != nil {
			why = filepath.Base(to) + " could not be saved."
			break
		}
		ok := a.addGame(to, "", true)
		v.msg = note{text: "Made " + filepath.Base(to) + " from the Lua game, so that the shell can start it. Paint its label, then press Send.", kind: 1}
		return ok
	}
	if why != "" {
		if show {
			v.msg = note{text: why, kind: 2}
		}
		return false
	}
	at := -1
	for i, g := range v.games {
		if strings.EqualFold(g.path, path) || remote != "" && g.remote == remote {
			at = i
		}
	}
	if at < 0 || !v.games[at].dirty {
		g := &shellGame{path: path, remote: remote, lab: labelOf(b)}
		if g.lab == nil {
			name := path
			if remote != "" {
				name = remote
			}
			g.lab, g.auto = autoLabel(gameTitle(name, b), 0), true
		}
		if g.lab.title == "" {
			g.lab.title = gameTitle(path, b)
		}
		if at < 0 {
			v.games = append(v.games, g)
			at = len(v.games) - 1
		} else {
			if remote == "" {
				g.remote = v.games[at].remote
			}
			v.games[at] = g
		}
	}
	if show || len(v.games) == 1 || at == v.sel {
		a.chooseGame(at)
		if show {
			v.msg = note{text: "Paint a label, or press Image or Auto. Then press Save, or Send to put the game on the calculator.", kind: 4}
		}
	}
	return true
}

func (a *app) dropGame() {
	v := &a.shell
	g := v.current()
	if g == nil {
		return
	}
	gone := func() {
		for i := range v.games {
			if v.games[i] == g {
				v.games = append(v.games[:i:i], v.games[i+1:]...)
				a.chooseGame(max(0, min(i, len(v.games)-1)))
				break
			}
		}
	}
	if !g.dirty {
		gone()
		return
	}
	a.ask("Remove from the list?", "The label of "+g.lab.title+" is not saved.", []string{"Save", "Don't save", "Cancel"}, func(n int) {
		if n == 1 || n == 0 && a.saveLabel(g) {
			gone()
		}
	})
}

// saveLabel puts the label into the game's file. The new file is complete before it replaces the old one.
func (a *app) saveLabel(g *shellGame) bool {
	v := &a.shell
	if g == nil {
		return false
	}
	if strings.TrimSpace(g.lab.title) == "" {
		v.msg = note{text: "Give the game a title first.", kind: 2}
		return false
	}
	if g.inPack() {
		g.unsent, g.dirty, g.auto = true, false, false
		a.keepPending()
		v.msg = note{text: "Saved. Press Send labels when you are done, to put the labels on the calculator.", kind: 1}
		return true
	}
	b, err := os.ReadFile(g.path)
	if err != nil || !isNative(b) {
		v.msg = note{text: filepath.Base(g.path) + " is not there any more. Make or add it again.", kind: 2}
		return false
	}
	part := g.path + ".part"
	if err = os.WriteFile(part, withLabel(b, g.lab), 0o644); err == nil {
		err = os.Rename(part, g.path)
	}
	if err != nil {
		os.Remove(part)
		v.msg = note{text: "The label could not be saved in " + filepath.Dir(g.path) + "." + blocked(err), kind: 2}
		return false
	}
	g.dirty = false
	v.msg = note{text: "Saved the label in " + g.path, kind: 1}
	if g.remote != "" {
		g.unsent = true
		v.msg.text = "Saved. Press Send labels when you are done, to put the labels on the calculator."
	}
	return true
}

func (a *app) usePicture(f string) {
	v := &a.shell
	if v.current() == nil {
		v.msg = note{text: "Pick a game first, then add the picture.", kind: 2}
		return
	}
	b, err := os.ReadFile(f)
	var m image.Image
	if err == nil {
		var c image.Config
		if c, _, err = image.DecodeConfig(bytes.NewReader(b)); err == nil && c.Width*c.Height > 60_000_000 {
			v.msg = note{text: "That picture is too large. Make it smaller first.", kind: 2}
			return
		}
		m, _, err = image.Decode(bytes.NewReader(b))
	}
	if err != nil {
		v.msg = note{text: filepath.Base(f) + " is not a picture this app can read. It takes PNG, JPG and GIF.", kind: 2}
		return
	}
	use := func(fill bool) {
		p := importPicture(m, fill)
		a.change(func(q *label) { q.pix, q.color = p, mainColor(p[:]) })
		v.msg = note{text: "The picture is in. You can paint over it.", kind: 1}
	}
	if w, h := m.Bounds().Dx(), m.Bounds().Dy(); w == h {
		use(true)
		return
	}
	a.ask("Picture", "A label is square and this picture is not.", []string{"Cut the sides", "Show all of it", "Cancel"}, func(n int) {
		if n == 0 || n == 1 {
			use(n == 0)
		}
	})
}

func isPicture(f string) bool {
	switch strings.ToLower(filepath.Ext(f)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

func (a *app) getGames() {
	v := &a.calc
	v.scanned = false
	if !v.on {
		v.tried = false
		if !v.found.here {
			v.notThere()
			a.shell.msg = v.log.notes[0]
			a.shell.msg.text += " The Calculator page tells what to do."
			v.looked = time.Time{}
			return
		}
		a.connectCalc()
	}
}

func (a *app) sendGame(g *shellGame) {
	if g.remote == "" {
		a.toCalc([]string{g.path})
		return
	}
	if g.auto && !g.dirty && g.art != 2 { // nothing was changed; it still gets what is there to see
		g.unsent, g.auto = true, false
	}
	a.sendLabels()
}

/* ---- the shell itself ---- */

func (a *app) installShell() {
	v := &a.shell
	dir, err := os.MkdirTemp("", "NspireTools")
	f := filepath.Join(dir, "Cartridge.tns")
	if err == nil {
		err = os.WriteFile(f, buildShell(v.name.String(), a.l), 0o644)
	}
	if err != nil {
		v.msg = note{text: "The shell could not be made: " + err.Error(), kind: 2}
		return
	}
	a.store()
	tell := []note{{text: "Open Cartridge in My Documents to start the shell."}}
	if v.auto {
		tell = []note{{text: "The shell now opens by itself when Ndless loads. Hold esc on the calculator at that moment to skip it."}}
	}
	a.toCalcAt([]outgoing{{local: f, remote: "Cartridge.tns"}, {local: f, remote: "ndless/startup/cartridge.tns", update: !v.auto}}, tell)
}

// shellCode opens the shell's own program in the editor.
func (a *app) shellCode() {
	src := shellSource(a.shell.name.String(), a.l)
	a.keepSource(func() {
		a.setPage(1)
		a.mine.open, a.sdk.open, a.test.open = false, false, false
		a.lang, a.srcFile, a.far = langC, "", nil
		a.code.set(src)
		a.name.set("Cartridge")
		a.msgs.set(note{text: "This is the shell itself. Change it, press F5, then Send. Save keeps your version on this computer.", kind: 4})
		a.focus = "code"
	})
}

// sendMade sends finished programs. A shell also replaces the copy that starts with the calculator, if there is one.
func (a *app) sendMade(files []string) {
	if len(files) == 1 {
		if b, err := os.ReadFile(files[0]); err == nil && isShell(b) {
			a.toCalcAt([]outgoing{{local: files[0], remote: filepath.Base(files[0])}, {local: files[0], remote: "ndless/startup/cartridge.tns", update: true}},
				[]note{{text: "Open " + titleOf(files[0]) + " in My Documents to start your shell."}})
			return
		}
	}
	a.toCalc(files)
}

const shellHelp = `A GAME SHELL FOR YOUR CALCULATOR

The shell shows every game on the calculator as a cartridge. It needs Ndless.
Press Install on this page, then open Cartridge in My Documents.

LABELS
  Pick a game on the left, or drag its .tns here. Paint its label, press Image to use a
  picture, or Auto to make one from the title. Case colors the cartridge.
  Add pictures puts the app's own pixel art on all games it knows that have no label yet.
  Save puts the label into the game's own file. Send also puts the game on the calculator.

GAMES THAT ARE ON THE CALCULATOR ALREADY
  Connect the calculator while this page is open. Its games appear in the list by themselves, and
  those the app knows have a picture already. The games are not copied to this computer.
  Make as many labels as you like. A * marks those that are not on the calculator yet.
  Then press Send labels: one small file with all pictures goes to the calculator. The games
  themselves are not changed.
  The shell tells the app which files are games. Until it was opened once, documents are listed too,
  and a game that is new on the calculator can be missing here until then.

  Games without a label get one from the shell.

WHICH GAMES WORK
  Everything that needs Ndless: converted assembly and CE games, C programs, and games by others.
  Lua documents have to be made ready first: pick one on the Calculator page and press Label, or
  drag one from this computer here. You get a second file, "Name (Ndless)", which the shell can
  start. The original stays and still opens from My Documents. Protected ones cannot be made ready.

KEYS IN THE SHELL
  left, right    choose a game          enter    play
  a letter       jump to a game         tab      all, favorites, recent
  doc or ctrl    options of the game    menu     settings
  esc            leave

MAKING IT YOUR OWN
  Code opens the shell's program on the Write page. Change it, press F5, then Send.
  Install always puts the original shell on the calculator.

STARTING BY ITSELF
  With Start at power-on the shell opens as soon as Ndless loads. When that is depends on Ndless:
  with its persistent installation (OS 6.2 and 6.4) after every restart; otherwise each time you
  run the Ndless installer. Turning the screen off and on again just continues where you were.
  Hold esc while Ndless loads to skip the shell. If it ever fails to start by itself, it
  stays off the next time until you open it by hand.
`
