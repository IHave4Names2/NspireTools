package main

// The Blocks view of the Write page: C programs as blocks that are dragged together. Every change becomes a change of
// the text in the editor, so undo, saving and compiling work as with text.

import (
	"slices"
	"strconv"
	"strings"
)

type blockView struct {
	text  string // the text the blocks were made from
	list  []*block
	bad   bool // the text cannot be shown as blocks
	rows  []blockRow
	high  int
	top   int
	cat   int
	pTop  int
	sel   *block
	see   bool // scroll to the chosen block
	slots []slotPlace

	ed     *textEdit // fills in a place
	edB    *block
	edAt   int
	edKind string
	edTop  int
	wrong  string

	press struct { // the mouse button went down here
		on   bool
		x, y int
		b    *block
		k    *blockKind
		val  string
		slot int
	}
	drag   bool
	moving *block // the block in the hand
	from   *block // where it is still lying
	val    string // a value in the hand
	mark   int
	area   rect4
}

type blockRow struct {
	b     *block
	part  byte // 'h' head, 't' more lines of C text, 'e' else, 'f' foot, 'x' room in an empty list
	n     int
	y, h  int
	path  []*block // the blocks around it
	in    *block   // the list it belongs to, nil outside of functions
	sec   int      // 1 for the list of else
	index int
}

type slotPlace struct {
	b *block
	n int
	r rect4
}

type dropAt struct {
	in    *block
	sec   int
	index int
	y     int
	depth int
	ok    bool
}

const blockH, blockStep = 16, 9

func (a *app) showsBlocks() bool { return a.lang == langC && a.far == nil && a.prefs.blocks }

// setBlocks switches between text and blocks. The program stays.
func (a *app) setBlocks(on bool) {
	if a.prefs.blocks == on {
		return
	}
	a.prefs.blocks = on
	a.blocks = blockView{}
	a.focus = a.home()
	a.store()
}

func (v *blockView) listOf(in *block, sec int) *[]*block {
	switch {
	case in == nil:
		return &v.list
	case sec == 1:
		return &in.other
	}
	return &in.body
}

func (v *blockView) each(f func(b, in *block, sec, index int) bool) {
	var walk func(in *block, sec int) bool
	walk = func(in *block, sec int) bool {
		for i, b := range *v.listOf(in, sec) {
			if f(b, in, sec, i) || walk(b, 0) || walk(b, 1) {
				return true
			}
		}
		return false
	}
	walk(nil, 0)
}

func (v *blockView) find(want *block) (in *block, sec, index int, ok bool) {
	v.each(func(b, i *block, s, n int) bool {
		if b == want {
			in, sec, index, ok = i, s, n, true
		}
		return ok
	})
	return
}

// sync reads the text again when something changed it.
func (v *blockView) sync(e *textEdit) {
	t := e.String()
	if v.list != nil && t == v.text || v.bad && t == v.text {
		return
	}
	line := 0
	if v.sel != nil {
		line = v.sel.line
	}
	v.text, v.ed, v.drag, v.moving, v.from, v.val, v.press.on = t, nil, false, nil, nil, "", false
	v.list = readBlocks(t)
	v.bad = v.list == nil
	v.pick(line)
	v.layout()
}

// pick chooses the innermost block at a line.
func (v *blockView) pick(line int) {
	v.sel = nil
	v.each(func(b, _ *block, _, _ int) bool {
		if line >= b.line && line <= b.end && line > 0 {
			v.sel = b
		}
		return false
	})
}

func (v *blockView) layout() {
	v.rows = v.rows[:0]
	y := 6
	put := func(r blockRow) { r.y = y; y += r.h; v.rows = append(v.rows, r) }
	var walk func(in *block, sec int, path []*block)
	walk = func(in *block, sec int, path []*block) {
		l := *v.listOf(in, sec)
		if len(l) == 0 && in != nil {
			put(blockRow{part: 'x', h: 11, path: path, in: in, sec: sec})
		}
		for i, b := range l {
			if (in == nil && i > 0 && (b.gap || b.k.body)) || b.gap && i > 0 {
				y += 7
			}
			put(blockRow{b: b, part: 'h', h: blockH, path: path, in: in, sec: sec, index: i})
			for n := 1; n < len(b.raw); n++ {
				put(blockRow{b: b, part: 't', n: n, h: cellH, path: path, in: in, sec: sec, index: i})
			}
			if b.raw != nil {
				y += 3
			}
			if b.k.body {
				inner := append(slices.Clip(path), b)
				walk(b, 0, inner)
				if b.els {
					put(blockRow{b: b, part: 'e', h: blockH - 3, path: path, in: in, sec: sec, index: i})
					walk(b, 1, inner)
				}
				put(blockRow{b: b, part: 'f', h: 8, path: path, in: in, sec: sec, index: i})
			}
		}
	}
	walk(nil, 0, nil)
	v.high = y + 40
}

// changeBlocks writes the tree back into the editor's text as one step that can be undone.
func (a *app) changeBlocks(sel *block) {
	v := &a.blocks
	t := writeBlocks(v.list)
	line := 0
	if sel != nil {
		line = sel.line
	}
	old, fresh := strings.Split(a.code.String(), "\n"), strings.Split(t, "\n")
	i, j := 0, 0
	for i < len(old) && i < len(fresh) && old[i] == fresh[i] {
		i++
	}
	for j < len(old)-i && j < len(fresh)-i && old[len(old)-1-j] == fresh[len(fresh)-1-j] {
		j++
	}
	if i < len(old) || i < len(fresh) {
		from, to, mid := tpos{i, 0}, tpos{len(old) - j, 0}, strings.Join(fresh[i:len(fresh)-j], "\n")
		if len(fresh)-j > i {
			mid += "\n"
		}
		if j == 0 { // up to the end of the text
			from, to, mid = tpos{}, a.code.end(), t
		}
		a.code.replace(from, to, mid, false)
	}
	v.sync(a.code)
	if line > 0 {
		v.pick(line)
		v.see = true
	}
}

func (v *blockView) take(b *block) {
	if in, sec, i, ok := v.find(b); ok {
		l := v.listOf(in, sec)
		*l = slices.Delete(slices.Clone(*l), i, i+1)
	}
}

func (a *app) putBlock(b *block, d dropAt) {
	v := &a.blocks
	if v.from != nil {
		if in, sec, i, ok := v.find(v.from); ok {
			if in == d.in && sec == d.sec && i < d.index {
				d.index--
			}
			v.take(v.from)
		}
	}
	l := v.listOf(d.in, d.sec)
	d.index = min(d.index, len(*l))
	if d.in == nil && d.index > 0 && (b.k.body || (*l)[d.index-1].k.body) {
		b.gap = true
	}
	*l = slices.Insert(slices.Clone(*l), d.index, b)
	a.changeBlocks(b)
}

// addBlock puts a new block after the chosen one: what a click in the list does.
func (a *app) addBlock(b *block) {
	v := &a.blocks
	v.from = nil
	d := dropAt{}
	if b.k.id == "main" || b.k.id == "func" {
		d.index = len(v.list)
	} else if in, sec, i, ok := v.find(v.sel); ok && (in != nil || b.k.top && !v.sel.k.body) {
		d = dropAt{in: in, sec: sec, index: i + 1}
		if len(v.sel.body) == 0 && v.sel.k.body {
			d = dropAt{in: v.sel}
		}
	} else {
		home := v.sel
		if home == nil || !home.k.body {
			home = nil
			for _, x := range v.list {
				if x.k.id == "main" {
					home = x
				}
			}
		}
		if home == nil && !b.k.top {
			a.say("Blocks", "This block goes into a function. Take \"when the program starts\" from Start first.")
			return
		}
		if d.in = home; home != nil {
			if d.index = len(home.body); d.index > 0 && home.body[d.index-1].k.id == "return" {
				d.index--
			}
		} else {
			d.index = len(v.list)
		}
	}
	a.putBlock(b, d)
}

func (a *app) deleteBlock(b *block) {
	v := &a.blocks
	in, sec, i, ok := v.find(b)
	if !ok {
		return
	}
	v.take(b)
	var next *block
	if l := *v.listOf(in, sec); len(l) > 0 {
		next = l[min(i, len(l)-1)]
	} else if in != nil {
		next = in
	}
	a.changeBlocks(next)
}

/* ---- filling in ---- */

func (a *app) editSlot(b *block, n int) {
	v := &a.blocks
	if b.raw != nil {
		a.editRaw(b)
		return
	}
	if n >= len(b.args) {
		return
	}
	v.edB, v.edAt, v.edKind, v.wrong, v.edTop = b, n, "text", "", 0
	for _, p := range b.k.parts {
		if p.slot == n {
			v.edKind = p.kind
		}
	}
	v.sel = b
	v.ed = newEdit(true)
	v.ed.lang = langC
	v.ed.set(b.args[n])
	v.ed.anchor = tpos{}
	a.focus = "entry"
}

// fits tells why a text cannot stand in a place, or nothing.
func fits(b *block, n int, t string) string {
	kind := ""
	for _, p := range b.k.parts {
		if p.slot == n {
			kind = p.kind
		}
	}
	id := b.k.id
	switch {
	case id == "note":
		return ""
	case t == "" && !(id == "func" && n == 2):
		return "This cannot be empty"
	case !closedText(t):
		return "A bracket or a quote is missing"
	case (kind == "name" || kind == "var" && t != "" && t[0] >= '0' && t[0] <= '9') && !isName(t):
		return "A name has only letters, digits and _, and starts with a letter"
	case id == "raw":
		return ""
	case id != "for" && strings.Contains(t, ";") && !strings.Contains(t, "\""):
		return "No ; in here"
	case b.k.fn != "" && !(b.k.rest && n == len(b.k.args)-1) && len(commaParts(t)) > 1:
		return "No comma in here"
	}
	return ""
}

// endSlot takes over what was typed. It reports false when that cannot be.
func (a *app) endSlot(keep bool) bool {
	v := &a.blocks
	if v.ed == nil {
		return true
	}
	t := v.ed.String()
	if v.edB.k.id != "note" {
		t = strings.TrimSpace(t)
	}
	if keep && t != v.edB.args[v.edAt] {
		if v.edKind == "text" && v.edB.k.cat == "Draw" && t != "" && !strings.ContainsAny(t, "\"()[]") && !(isName(t) && slices.Contains(v.names(), t)) {
			t = strconv.Quote(t) // words without quotes
		}
		if v.wrong = fits(v.edB, v.edAt, t); v.wrong != "" {
			return false
		}
		b := v.edB
		if b.args[v.edAt] = t; b.k.id == "raw" && !strings.HasPrefix(t, "#") && !strings.HasSuffix(t, ";") && !strings.HasSuffix(t, "}") && !strings.HasSuffix(t, "*/") {
			b.args[v.edAt] = t + ";"
		}
		v.ed = nil
		a.changeBlocks(b)
	}
	v.ed, v.wrong = nil, ""
	a.focus = "blocks"
	return true
}

func (a *app) editRaw(b *block) {
	e := newEdit(false)
	e.lang, e.numbers = langC, false
	e.color, e.auto, e.tab = a.code.color, a.code.auto, a.code.tab
	e.set(strings.Join(b.raw, "\n"))
	if b.raw == nil {
		e.set(b.args[0])
	}
	w, h := min(a.c.w-40, 520), min(a.c.h-50, 300)
	a.modal = &modal{title: "C text", w: w, h: h, buttons: []string{"OK", "Cancel"}, draw: func(in rect4, _ func(int)) {
		a.edit("entry", rect4{in.x, in.y, in.w, in.h - 30}, e)
	}, then: func(n int) {
		if n != 0 {
			return
		}
		t := strings.Trim(e.String(), "\n")
		if !closedText(t) {
			a.say("C text", "A bracket or a quote is missing, so this was not changed.")
			return
		}
		b.args, b.raw = []string{t}, nil
		if strings.Contains(t, "\n") {
			b.raw = strings.Split(t, "\n")
		}
		if strings.TrimSpace(t) == "" {
			a.deleteBlock(b)
			return
		}
		a.changeBlocks(b)
	}}
	a.focus = "entry"
}

// choices are the texts offered under a place.
func (v *blockView) choices() (out []string) {
	add := func(s string) {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	names := func() {
		for _, n := range v.names() {
			add(n)
		}
	}
	switch v.edKind {
	case "color":
		out = append(out, blockColors...)
	case "var", "num":
		names()
	case "cond":
		for _, k := range []string{"LEFT", "RIGHT", "UP", "DOWN", "ENTER", "ESC"} {
			add("key(" + k + ")")
		}
		names()
	case "type":
		for _, t := range []string{"int", "float", "char", "unsigned", "void", "const unsigned short"} {
			add(t)
		}
	}
	return
}

// names are the variables of the program.
func (v *blockView) names() (out []string) {
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	v.each(func(b, _ *block, _, _ int) bool {
		switch b.k.id {
		case "int", "repeat":
			add(b.args[0])
		case "decl":
			for _, p := range commaParts(b.args[1]) {
				n, _, _ := strings.Cut(p, "=")
				n, _, _ = strings.Cut(n, "[")
				if n = strings.Trim(n, " *"); isName(n) {
					add(n)
				}
			}
		case "func":
			for _, p := range commaParts(b.args[2]) {
				if i := strings.LastIndexAny(p, " *"); i > 0 && isName(p[i+1:]) {
					add(p[i+1:])
				}
			}
		}
		return false
	})
	return
}

/* ---- how it looks ---- */

func catColor(cat string) uint32 {
	for _, c := range blockCats {
		if c.name == cat {
			return c.color
		}
	}
	return 0x808080
}

func shade(c uint32, up bool) uint32 {
	if up {
		return mix(c, 0xFFFFFF)&0xFEFEFE>>1 + c&0xFEFEFE>>1
	}
	return c&0xFEFEFE>>1 + c&0xFCFCFC>>2
}

// drawBlock draws one line of a block and tells how wide it is. With places it also notes where they are.
func (a *app) drawBlock(b *block, x, y, room int, places bool) int {
	c, l, v := a.c, a.l, &a.blocks
	col := catColor(b.k.cat)
	type piece struct {
		t    string
		slot int
		kind string
		w    int
	}
	var ps []piece
	limit := max(6, (room-30)/cellW)
	w := 6
	if b.raw != nil {
		ps = append(ps, piece{"C  " + b.raw[0], -1, "", 0})
	}
	for _, p := range b.k.parts {
		if b.raw != nil {
			break
		}
		q := piece{p.text, p.slot, p.kind, 0}
		if p.slot >= 0 && p.slot < len(b.args) {
			q.t = fit(b.args[p.slot], min(limit, 60), false)
		}
		ps = append(ps, q)
	}
	for i := range ps {
		q := &ps[i]
		q.w = cells(q.t) * cellW
		if q.slot >= 0 {
			if q.w = max(q.w, 6) + 8; q.kind == "color" && blockHas(q.t) {
				q.w += 10
			}
			if places && v.ed != nil && v.edB == b && v.edAt == q.slot {
				q.w = max(84, min(240, (cells(v.ed.String())+3)*cellW))
			}
		}
		w += q.w + 5
	}
	tail := ""
	if b.tail != "" {
		tail = strings.TrimLeft(b.tail, "/* ")
	}
	w = min(w+1, room)
	c.fill(x, y+1, w, blockH-2, col)
	c.fill(x+1, y, w-2, blockH, col)
	c.fill(x+1, y, w-2, 1, shade(col, true))
	c.fill(x+1, y+blockH-1, w-2, 1, shade(col, false))
	if b.k.id != "main" && b.k.id != "func" { // where it clicks onto the one above
		c.fill(x+8, y, 8, 2, shade(col, false))
	}
	at := x + 6
	c.within(rect4{x, y, w, blockH}, func() {
		for _, q := range ps {
			if q.slot < 0 {
				c.text(at, y+5, q.t, 0xFFFFFF)
			} else {
				s := rect4{at, y + 2, q.w, blockH - 4}
				face, ink := uint32(0xFFFFFF), uint32(0x16181C)
				if a.over(s) && places && !v.drag {
					face = 0xFFF3C4
				}
				if v.val != "" && v.drag && s.has(a.mx, a.my) && places {
					face = 0xFFD65A
				}
				c.fill(s.x+1, s.y, s.w-2, s.h, face)
				c.fill(s.x, s.y+1, s.w, s.h-2, face)
				tx := s.x + 4
				if q.kind == "color" && blockHas(q.t) {
					c.fill(tx, s.y+2, 8, 8, 0x16181C)
					c.fill(tx+1, s.y+3, 6, 6, rgbOf(blockColorOf[q.t]))
					tx += 10
				}
				c.text(tx, y+5, q.t, ink)
				if places {
					v.slots = append(v.slots, slotPlace{b, q.slot, s})
				}
			}
			at += q.w + 5
		}
	})
	if tail != "" && places && x+w+8+12*cellW < x+room {
		c.text(x+w+8, y+5, fit(tail, (room-w-8)/cellW, false), l.dim)
	}
	return w
}

func blockHas(t string) bool { _, ok := blockColorOf[t]; return ok }

// dropPlace finds where a block would go.
func (v *blockView) dropPlace(y int, b *block) (d dropAt) {
	if len(v.rows) == 0 {
		return dropAt{ok: b.k.top, y: 6}
	}
	inner := func(p *block) bool { return p == v.from }
	r := v.rows[len(v.rows)-1]
	for _, q := range v.rows {
		if y < q.y+q.h {
			r = q
			break
		}
	}
	low := y >= r.y+r.h/2
	d = dropAt{in: r.in, sec: r.sec, index: r.index, y: r.y - 1, depth: len(r.path), ok: true}
	after := func() { d.index++; d.y = r.y + r.h }
	switch r.part {
	case 'x':
		d.y = r.y + 4
	case 'h', 't':
		if r.b.k.body && low {
			d = dropAt{in: r.b, y: r.y + r.h - 1, depth: len(r.path) + 1, ok: true}
		} else if low && !r.b.k.body {
			after()
		}
	case 'e':
		if low {
			d = dropAt{in: r.b, sec: 1, y: r.y + r.h - 1, depth: len(r.path) + 1, ok: true}
		} else {
			d = dropAt{in: r.b, index: len(r.b.body), y: r.y - 1, depth: len(r.path) + 1, ok: true}
		}
	case 'f':
		if low {
			after()
		} else if d = (dropAt{in: r.b, index: len(r.b.body), y: r.y - 1, depth: len(r.path) + 1, ok: true}); r.b.els {
			d.sec, d.index = 1, len(r.b.other)
		}
	}
	whole := b.k.id == "main" || b.k.id == "func"
	if whole && d.in != nil || !b.k.top && d.in == nil { // functions stand alone, the others are inside of one
		if !whole {
			d.ok = false
			return
		}
		top := r.b
		if len(r.path) > 0 {
			top = r.path[0]
		}
		for i, x := range v.list {
			if x == top {
				d = dropAt{index: i, ok: true}
				first, last := 0, 0
				for _, q := range v.rows {
					if q.b == x && q.part == 'h' {
						first = q.y
					}
					if q.b == x || len(q.path) > 0 && q.path[0] == x {
						last = q.y + q.h
					}
				}
				if d.y = first - 1; y > (first+last)/2 {
					d.index, d.y = i+1, last+1
				}
			}
		}
	}
	if slices.ContainsFunc(r.path, inner) || r.b != nil && r.b == v.from || d.in != nil && d.in == v.from {
		d.ok = false
	}
	return
}

func (a *app) blockPage(r rect4) {
	c, l, v := a.c, a.l, &a.blocks
	v.sync(a.code)
	if a.focus == "code" {
		a.focus = "blocks"
	}
	if v.mark = a.code.mark; v.mark > 0 && (v.sel == nil || v.sel.line > v.mark || v.sel.end < v.mark || a.code.reveal) {
		v.pick(v.mark)
		v.see = true
	}
	a.code.reveal = false
	if v.bad {
		for i, t := range wrap("This program cannot be shown as blocks. Usually a bracket, a quote or a ; is missing. Choose C on the right to see the text, and press Compile to find the place.", (r.w-24)/cellW) {
			c.text(r.x+12, r.y+14+i*cellH, t, l.text)
		}
		return
	}
	pw := max(122, min(236, r.w*34/100))
	pal := rect4{r.x, r.y, pw, r.h}
	area := rect4{r.x + pw + 1, r.y, r.w - pw - 1, r.h}
	c.fill(area.x-1, r.y, 1, r.h, l.line)
	view := rect4{area.x, area.y, area.w - 7, area.h}
	v.area = view
	if a.live() {
		a.order = append(a.order, "blocks")
	}
	if v.ed == nil {
		a.wheel(view, &v.top)
	}
	free := a.live() && v.ed == nil
	if a.focus == "blocks" && free {
		a.blockKeys(view.h)
	}
	if v.drag && a.live() { // near the edge the list moves along
		if a.my < view.y+10 && view.has(a.mx, a.my) {
			v.top -= 4
		} else if a.my > view.y+view.h-10 && view.has(a.mx, a.my) {
			v.top += 4
		}
	}
	if v.see && v.sel != nil {
		for _, q := range v.rows {
			if q.b == v.sel && q.part == 'h' {
				if q.y < v.top+4 {
					v.top = q.y - 20
				} else if q.y+q.h > v.top+view.h-6 {
					v.top = q.y + q.h - view.h + 40
				}
			}
		}
		v.see = false
	}
	v.top = a.scroll("blockbar", rect4{view.x + view.w, view.y, 7, view.h}, v.top, v.high, view.h)

	// the program
	v.slots = v.slots[:0]
	var hit *blockRow
	c.within(view, func() {
		if len(v.list) == 0 {
			c.text(view.x+10, view.y+12, "Click a block on the left, or drag it here.", l.dim)
		}
		for i := range v.rows {
			q := &v.rows[i]
			y := view.y + q.y - v.top
			if y+q.h+8 < view.y || y > view.y+view.h {
				continue
			}
			x := view.x + 8
			for _, p := range q.path {
				ph := q.h
				if i+1 < len(v.rows) {
					ph = max(ph, v.rows[i+1].y-q.y)
				}
				c.fill(x, y, blockStep-3, ph, catColor(p.k.cat))
				x += blockStep
			}
			room := view.x + view.w - x - 4
			w := 0
			switch q.part {
			case 'h':
				if v.mark > 0 && q.b == v.sel {
					c.fill(view.x, y-1, view.w, q.h+2, mix(l.bad, l.panel))
				}
				w = a.drawBlock(q.b, x, y, room, true)
				if q.b == v.sel && a.focus != "" {
					c.frame(rect4{x - 1, y - 1, w + 2, q.h + 2}, l.text)
					c.frame(rect4{x - 2, y - 2, w + 4, q.h + 4}, l.accentHi)
				}
				if q.b.k.body {
					c.fill(x, y+q.h-1, blockStep-3, 1, catColor(q.b.k.cat))
				}
			case 't':
				w = min(room, 200)
				c.fill(x, y, room, q.h, mix(catColor("Start"), l.panel))
				c.text(x+6, y+1, fit(q.b.raw[q.n], (room-10)/cellW, false), l.text)
				w = room
			case 'e':
				col := catColor(q.b.k.cat)
				w = 48
				c.fill(x, y, w, q.h, col)
				c.text(x+6, y+3, "else", 0xFFFFFF)
			case 'f':
				col := catColor(q.b.k.cat)
				w = 48
				c.fill(x, y, w, q.h-2, col)
				c.fill(x+1, y+q.h-3, w-2, 1, shade(col, false))
			case 'x':
				w = 60
			}
			if v.from != nil && v.drag && (q.b == v.from || slices.Contains(q.path, v.from)) { // it is in the hand
				for j := max(y, view.y); j < min(y+q.h, view.y+view.h); j++ {
					for k := view.x + 6 + j&1; k < view.x+view.w; k += 2 {
						c.dot(k, j, l.panel)
					}
				}
			}
			if q.b != nil && a.over(rect4{x, y, w, q.h}) {
				hit = q
			}
		}
	})

	// the list of blocks to take
	a.blockPalette(pal)

	in := &a.in
	if v.ed != nil {
		a.slotEditor(view)
	} else if free {
		if in.down && a.over(view) {
			a.focus = "blocks"
			if hit != nil {
				v.sel = hit.b
				v.press.on, v.press.x, v.press.y, v.press.b, v.press.k, v.press.val, v.press.slot = true, a.mx, a.my, hit.b, nil, "", -1
				for _, s := range v.slots {
					if s.r.has(a.mx, a.my) {
						v.press.slot = s.n
					}
				}
				if hit.b.raw != nil {
					v.press.slot = 0
				}
				if in.double && hit.b.raw == nil && v.press.slot < 0 && len(hit.b.args) > 0 {
					v.press.slot = 0
				}
			} else {
				v.sel = nil
			}
		}
		if hit != nil && !v.drag {
			if a.hint = hit.b.k.hint; a.hint == "" {
				a.hint = hit.b.code()
			}
			if t := hit.b.tail; t != "" {
				a.hint = t
			}
		}
	}
	if v.press.on && !v.drag && in.moved && abs(a.mx-v.press.x)+abs(a.my-v.press.y) > 4 {
		v.drag = true
		switch {
		case v.press.val != "":
			v.val = v.press.val
		case v.press.k != nil:
			v.moving, v.from = v.press.k.fresh(), nil
		default:
			v.moving, v.from = v.press.b, v.press.b
		}
	}
	dragged := v.drag
	if v.drag {
		a.dragBlock(view, pal)
	}
	if in.up && v.press.on {
		p := v.press
		v.press.on = false
		if !dragged && a.live() {
			switch {
			case p.k != nil:
				a.do(func() { a.addBlock(p.k.fresh()) })
			case p.val != "":
				a.hintValue()
			case p.slot >= 0:
				a.do(func() { a.editSlot(p.b, p.slot) })
			}
		}
	}
}

func (a *app) hintValue() {
	a.msgs.set(note{text: "Drag a value onto a white place of a block.", kind: 4})
}

func (a *app) dragBlock(view, pal rect4) {
	c, l, v := a.c, a.l, &a.blocks
	end := a.in.up
	if v.val != "" {
		var to *slotPlace
		for i := range v.slots {
			if v.slots[i].r.has(a.mx, a.my) && view.has(a.mx, a.my) {
				to = &v.slots[i]
			}
		}
		shown := strings.ReplaceAll(v.val, "@", "_")
		w := cells(shown)*cellW + 8
		c.fill(a.mx-4, a.my-6, w, 12, 0xFFFFFF)
		c.frame(rect4{a.mx - 4, a.my - 6, w, 12}, catColor("Values"))
		c.text(a.mx, a.my-3, shown, 0x16181C)
		if end {
			val := v.val
			v.drag, v.val = false, ""
			if to != nil {
				b, n := to.b, to.n
				old := b.args[n]
				if t := strings.TrimSpace(old); strings.ContainsAny(t, " ") && strings.Contains(val, "@") && !strings.Contains(val, "(@") {
					old = "(" + t + ")"
				}
				val = strings.ReplaceAll(val, "@", old)
				if why := fits(b, n, val); why != "" {
					a.msgs.set(note{text: why + ".", kind: 3})
					return
				}
				a.do(func() { b.args[n] = val; a.changeBlocks(b) })
			}
		}
		return
	}
	b := v.moving
	d := dropAt{}
	if view.has(a.mx, a.my) {
		d = v.dropPlace(a.my-view.y+v.top, b)
	}
	if d.ok {
		x, y := view.x+8+d.depth*blockStep, view.y+d.y-v.top
		c.within(view, func() {
			c.fill(x, y-1, 90, 3, l.text)
			c.fill(x, y, 90, 1, l.accentHi)
		})
	}
	away := pal.has(a.mx, a.my) && v.from != nil
	a.drawBlock(b, a.mx+8, a.my+3, c.w, false)
	switch {
	case away:
		c.fill(a.mx+8, a.my+21, 13*cellW, 11, l.bad)
		c.text(a.mx+12, a.my+23, "Throw away", 0xFFFFFF)
		a.hint = "Let go to delete it. Ctrl+Z brings it back"
	case !d.ok && view.has(a.mx, a.my) && v.from == nil:
		a.hint = "This block goes inside of a function"
	}
	if end {
		v.drag, v.moving = false, nil
		from := v.from
		switch {
		case d.ok:
			a.do(func() { v.from = from; a.putBlock(b, d); v.from = nil })
		case away:
			a.do(func() { a.deleteBlock(from) })
		}
		v.from = nil
	}
}

func (a *app) blockKeys(high int) {
	v, in := &a.blocks, &a.in
	at := -1
	var heads []*blockRow
	for i := range v.rows {
		if q := &v.rows[i]; q.part == 'h' {
			if q.b == v.sel {
				at = len(heads)
			}
			heads = append(heads, q)
		}
	}
	k := in.key
	used := true
	switch {
	case k == keyEsc && v.drag:
		v.drag, v.moving, v.from, v.val, v.press.on = false, nil, nil, "", false
	case (k == keyUp || k == keyDown) && len(heads) > 0:
		d := map[int]int{keyUp: -1, keyDown: 1}[k]
		if in.ctrl && v.sel != nil {
			if p, sec, i, ok := v.find(v.sel); ok {
				if l := v.listOf(p, sec); i+d >= 0 && i+d < len(*l) {
					b := v.sel
					a.do(func() {
						(*l)[i], (*l)[i+d] = (*l)[i+d], (*l)[i]
						a.changeBlocks(b)
					})
				}
			}
			break
		}
		v.sel, v.see = heads[max(0, min(len(heads)-1, at+d))].b, true
	case k == keyPageUp:
		v.top -= high - 20
	case k == keyPageDown:
		v.top += high - 20
	case k == keyHome:
		v.top = 0
	case k == keyEnd:
		v.top = v.high
	case k == keyEnter && v.sel != nil:
		b := v.sel
		a.do(func() { a.editSlot(b, 0) })
	case (k == keyDelete || k == keyBack) && v.sel != nil:
		b := v.sel
		a.do(func() { a.deleteBlock(b) })
	case in.ctrl && k == 'Z' && !in.shift:
		a.do(a.code.undoOne)
	case in.ctrl && (k == 'Y' || k == 'Z'):
		a.do(a.code.redoOne)
	case in.ctrl && (k == 'C' || k == 'X' || k == 'D') && v.sel != nil:
		b := v.sel
		a.do(func() {
			t := b.text()
			if k != 'D' {
				a.p.setClipboard(t)
			}
			if k == 'X' {
				a.deleteBlock(b)
			}
			if k == 'D' {
				a.pasteBlocks(t)
			}
		})
	case in.ctrl && k == 'V':
		a.do(func() { a.pasteBlocks(a.p.clipboard()) })
	default:
		used = false
	}
	if used {
		in.key = 0
	}
}

// pasteBlocks puts C text after the chosen block.
func (a *app) pasteBlocks(t string) {
	v := &a.blocks
	t = cleanText(t)
	in, sec, i, ok := v.find(v.sel)
	var l []*block
	if ok && in != nil {
		if w := readBlocks("void f() {\n" + t + "\n}"); len(w) == 1 {
			l = w[0].body
		}
	} else {
		l = readBlocks(t)
		if !ok {
			i = len(v.list) - 1
		}
	}
	if len(l) == 0 {
		a.msgs.set(note{text: "What is in the clipboard is no C that fits here. Choose the block it should come after.", kind: 3})
		return
	}
	p := v.listOf(in, sec)
	*p = slices.Insert(slices.Clone(*p), i+1, l...)
	a.changeBlocks(l[0])
}

func (a *app) slotEditor(view rect4) {
	c, l, v := a.c, a.l, &a.blocks
	var r rect4
	for _, s := range v.slots {
		if s.b == v.edB && s.n == v.edAt {
			r = rect4{s.r.x, s.r.y - 2, s.r.w, blockH}
		}
	}
	if r.w == 0 { // scrolled away
		r = rect4{view.x + 8, view.y + 4, 120, blockH}
	}
	r.x = min(r.x, view.x+view.w-r.w-2)
	list := v.choices()
	in := &a.in
	next := func(d int) {
		b, n, line := v.edB, v.edAt, v.edB.line
		order := []int{}
		for _, p := range b.k.parts {
			if p.slot >= 0 {
				order = append(order, p.slot)
			}
		}
		at := slices.Index(order, n)
		if !a.endSlot(true) || at < 0 || at+d < 0 || at+d >= len(order) {
			return
		}
		if v.pick(line); v.sel != nil && order[at+d] < len(v.sel.args) {
			a.editSlot(v.sel, order[at+d])
		}
	}
	if a.live() && a.focus == "entry" {
		switch in.key {
		case keyEnter:
			in.key = 0
			a.do(func() { a.endSlot(true) })
		case keyEsc:
			in.key = 0
			a.do(func() { a.endSlot(false) })
		case keyTab:
			if !in.ctrl {
				in.key = 0
				d := 1
				if in.shift {
					d = -1
				}
				a.do(func() { next(d) })
			}
		case 0x74, 0x75: // compile and test with what was typed
			a.endSlot(true)
		}
	}
	if v.ed == nil {
		return
	}
	// what can be chosen
	const rowH = 11
	seen := min(len(list), 9)
	w := 60
	for _, s := range list {
		w = max(w, cells(s)*cellW+26)
	}
	w = min(w, 170)
	h := seen*rowH + 3
	if v.wrong != "" {
		h, w = 14, cells(v.wrong)*cellW+10
	}
	box := rect4{r.x, r.y + r.h + 1, w, h}
	if box.y+box.h > view.y+view.h {
		box.y = r.y - h - 1
	}
	box.x = max(view.x, min(box.x, view.x+view.w-box.w-2))
	picked := false
	if v.wrong != "" {
		c.fill(box.x, box.y, box.w, box.h, l.bad)
		c.text(box.x+5, box.y+4, v.wrong, 0xFFFFFF)
	} else if seen > 0 {
		c.fill(box.x+2, box.y+2, box.w, box.h, l.btnLo)
		c.fill(box.x, box.y, box.w, box.h, l.panel)
		c.frame(box, l.line)
		a.wheel(box, &v.edTop)
		v.edTop = max(0, min(v.edTop, len(list)-seen))
		if len(list) > seen {
			k := max(6, (box.h-2)*seen/len(list))
			c.fill(box.x+box.w-4, box.y+1+(box.h-2-k)*v.edTop/(len(list)-seen), 3, k, l.dim)
		}
		for i := range seen {
			s := list[v.edTop+i]
			q := rect4{box.x + 1, box.y + 1 + i*rowH, box.w - 6, rowH}
			col := l.text
			if a.over(q) {
				c.fill(q.x, q.y, q.w, q.h, l.sel)
				col = l.selText
				if in.down {
					picked = true
					a.do(func() { v.ed.set(s); a.endSlot(true) })
				}
			}
			x := q.x + 4
			if v.edKind == "color" && blockHas(s) {
				c.fill(x, q.y+1, 8, 8, l.line)
				c.fill(x+1, q.y+2, 6, 6, rgbOf(blockColorOf[s]))
				x += 12
			}
			c.text(x, q.y+2, fit(s, (q.w-16)/cellW, false), col)
		}
	}
	if in.down && a.live() && !picked && !r.has(a.mx, a.my) && !box.has(a.mx, a.my) {
		if view.has(a.mx, a.my) { // a click elsewhere takes it over
			in.down = false
		}
		a.do(func() {
			if !a.endSlot(true) {
				a.focus = "entry"
			}
		})
	}
	old := v.ed.String()
	a.edit("entry", r, v.ed)
	if v.ed.String() != old {
		v.wrong = ""
	}
}

// mine are the functions of the program, as blocks to use them.
func (v *blockView) mine() (out []*blockKind) {
	for _, b := range v.list {
		if b.k.id != "func" {
			continue
		}
		ps := commaParts(b.args[2])
		if len(ps) == 1 && ps[0] == "void" {
			ps = nil
		}
		if len(ps) > 10 {
			continue
		}
		k := callKind(b.args[1], len(ps))
		for _, p := range ps {
			i := strings.LastIndexAny(p, " *")
			k.args = append(k.args, p[i+1:])
		}
		k.hint = b.args[0] + " " + b.args[1] + "(" + b.args[2] + ")"
		out = append(out, k)
	}
	return
}

func (a *app) blockPalette(r rect4) {
	c, l, v := a.c, a.l, &a.blocks
	c.fill(r.x, r.y, r.w, r.h, l.curLine)
	cw := (r.w - 9) / 2
	for i, t := range blockCats {
		b := rect4{r.x + 3 + i%2*(cw+3), r.y + 3 + i/2*14, cw, 12}
		id := "cat" + strconv.Itoa(i)
		on, _ := a.pressed(id, b)
		if on || a.in.down && a.over(b) {
			v.cat, v.pTop = i, 0
		}
		face, ink := l.btn, l.btnText
		if v.cat == i {
			face, ink = t.color, 0xFFFFFF
		}
		c.fill(b.x, b.y, b.w, b.h, face)
		c.fill(b.x, b.y, 4, b.h, t.color)
		c.text(b.x+8, b.y+3, t.name, ink)
		if a.focus == id && a.live() {
			c.fill(b.x+8, b.y+b.h-2, cells(t.name)*cellW, 1, ink)
		}
	}
	in := rect4{r.x, r.y + 3 + 4*14 + 2, r.w, r.h - 3 - 4*14 - 2}
	c.fill(in.x, in.y-1, in.w, 1, l.line)
	name := blockCats[v.cat].name
	const step = blockH + 5
	free := a.live() && v.ed == nil && !v.drag
	n := 0
	item := func(i int) rect4 { return rect4{in.x + 4, in.y + 5 + i*step - v.pTop, in.w - 14, blockH} }
	begin := func(k *blockKind, val string) {
		v.press.on, v.press.x, v.press.y, v.press.b, v.press.k, v.press.val, v.press.slot = true, a.mx, a.my, nil, k, val, -1
		a.focus = "blocks"
	}
	c.within(in, func() {
		if name == "Values" {
			for i, t := range blockValues {
				q := item(i)
				s := strings.ReplaceAll(t.code, "@", "_")
				w := min(cells(s)*cellW+8, q.w)
				b := rect4{q.x, q.y, w, 13}
				c.fill(b.x, b.y+1, b.w, b.h-2, 0xFFFFFF)
				c.fill(b.x+1, b.y, b.w-2, b.h, 0xFFFFFF)
				c.frame(b, blockCats[v.cat].color)
				c.text(b.x+4, b.y+3, fit(s, (w-8)/cellW, false), 0x16181C)
				if a.over(q) {
					a.hint = t.hint + ". Drag it onto a white place"
					if a.in.down && free {
						begin(nil, t.code)
					}
				}
				n++
			}
			return
		}
		list := blockKinds
		if name == "Mine" {
			if list = v.mine(); len(list) == 0 {
				for i, t := range wrap("Your own functions show up here. Take \"function\" from Start and give it a name.", (in.w-12)/cellW) {
					c.text(in.x+6, in.y+8+i*cellH, t, l.dim)
				}
			}
		}
		for _, k := range list {
			if k.cat != name || k.id == "main" && slices.ContainsFunc(v.list, func(b *block) bool { return b.k.id == "main" }) {
				continue
			}
			q := item(n)
			n++
			b := k.fresh()
			shown := b
			if k.id == "ifelse" {
				t := *k
				t.parts = append(slices.Clip(k.parts), labelPart{"else", -1, ""})
				shown = &block{k: &t, args: b.args}
			}
			a.drawBlock(shown, q.x, q.y, q.w, false)
			if a.over(q) && !v.drag {
				a.hint = "Click to add it after the chosen block, or drag it"
				if k.hint != "" {
					a.hint = k.hint
				}
				if a.in.down && free {
					begin(k, "")
				}
			}
		}
	})
	if v.ed == nil {
		a.wheel(in, &v.pTop)
	}
	v.pTop = a.scroll("palbar", rect4{in.x + in.w - 7, in.y, 7, in.h}, v.pTop, n*step+8, in.h)
}
