package main

// Colors the user makes: a main and an accent color become a whole look, with text that stays readable.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const maxCustom = 6

type custom struct{ main, accent uint32 }

func rgb(c uint32) (r, g, b float64) {
	return float64(c >> 16 & 255), float64(c >> 8 & 255), float64(c & 255)
}
func toRGB(r, g, b float64) uint32 {
	k := func(v float64) uint32 { return uint32(math.Round(max(0, min(255, v)))) }
	return k(r)<<16 | k(g)<<8 | k(b)
}

// blend goes from a to b; t is 0 to 1.
func blend(a, b uint32, t float64) uint32 {
	r, g, bl := rgb(a)
	x, y, z := rgb(b)
	return toRGB(r+(x-r)*t, g+(y-g)*t, bl+(z-bl)*t)
}

func luminance(c uint32) float64 {
	f := func(v float64) float64 {
		if v /= 255; v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b := rgb(c)
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}
func contrast(a, b uint32) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// ink is near-black or white, whichever is easier to read on a color.
func ink(on uint32) uint32 {
	if contrast(0xFFFFFF, on) >= contrast(0x101216, on) {
		return 0xFFFFFF
	}
	return 0x101216
}

// readable moves a color towards black or white until it stands out enough.
func readable(c, on uint32, want float64) uint32 {
	t := ink(on)
	for i := 0; i <= 20; i++ {
		if d := blend(c, t, float64(i)/20); contrast(d, on) >= want {
			return d
		}
	}
	if t == 0x101216 {
		return 0
	}
	return t
}

func makeLook(c custom) look {
	m, x := c.main&0xFFFFFF, c.accent&0xFFFFFF
	t := ink(m)
	l := look{name: "Custom", hint: hexOf(m) + " + " + hexOf(x), front: m, side: x, dark: t == 0xFFFFFF, custom: true}
	l.key = readable(blend(m, t, .35), m, 1.8)
	l.panel, l.text = m, t
	l.dim = readable(blend(m, t, .6), m, 3.2)
	l.bg, l.dot = blend(m, t, .1), blend(m, t, .17)
	if l.dark {
		l.bg, l.dot = blend(m, 0, .35), blend(m, 0, .1)
	}
	l.curLine = blend(m, t, .06)
	l.line = readable(x, m, 1.8)
	l.accent, l.accText = x, ink(x)
	l.accentHi, l.accentLo = blend(x, 0xFFFFFF, .35), blend(x, 0, .45)
	l.bar, l.barText = x, ink(x)
	l.barHi = blend(x, l.barText, .22)
	if contrast(l.barText, l.barHi) < 4 {
		l.barHi = blend(x, 0xFFFFFF-l.barText&0xFFFFFF, .22)
	}
	l.barDim = readable(blend(x, l.barText, .65), x, 3.2)
	l.btn = blend(m, t, .1)
	l.btnText = readable(t, l.btn, 4.5)
	l.btnHi, l.btnLo = blend(l.btn, 0xFFFFFF, .3), blend(l.btn, 0, .3)
	l.sel = blend(m, x, .45)
	if contrast(l.sel, m) < 1.25 {
		l.sel = blend(m, t, .25)
	}
	l.selText = ink(l.sel)
	base := looks[0]
	if l.dark {
		base = looks[1]
	}
	l.good, l.bad, l.warn = readable(base.good, m, 4), readable(base.bad, m, 4), readable(base.warn, m, 4)
	for i, k := range base.code {
		l.code[i] = readable(k, m, 4)
	}
	l.code[cText], l.code[cComment] = t, l.dim
	return l
}

func hexOf(c uint32) string { return fmt.Sprintf("#%06X", c&0xFFFFFF) }
func parseHex(s string) (uint32, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	return uint32(v), err == nil
}

// hue 0 to 1, saturation 0 to 1, brightness 0 to 1
func fromHSV(h, s, v float64) uint32 {
	h = math.Mod(h, 1) * 6
	f := h - math.Floor(h)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	k := [6][3]float64{{v, t, p}, {q, v, p}, {p, v, t}, {p, q, v}, {t, p, v}, {v, p, q}}[int(h)%6]
	return toRGB(k[0]*255, k[1]*255, k[2]*255)
}
func toHSV(c uint32) (h, s, v float64) {
	r, g, b := rgb(c)
	hi, lo := max(r, g, b), min(r, g, b)
	v = hi / 255
	if d := hi - lo; d > 0 {
		s = d / hi
		switch hi {
		case r:
			h = math.Mod((g-b)/d+6, 6)
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h /= 6
	}
	return
}

/* ---- the looks and their buttons ---- */

func (a *app) lookAt(i int) look {
	if i < len(looks) {
		return looks[i]
	}
	return makeLook(a.customs[i-len(looks)])
}
func (a *app) lookCount() int { return len(looks) + len(a.customs) }

func (a *app) setLook(n int) {
	if n < 0 || n >= a.lookCount() {
		n = 0
	}
	a.look = n
	l := a.lookAt(n)
	a.l = &l
}

// lookButtons draws one small calculator for every look, and the + for a new one, ending at x.
func (a *app) lookButtons(right, left int) (start int) {
	c, l := a.c, a.l
	n := a.lookCount()
	fits := max(0, (right-left)/20-1)
	if fits < 1 {
		return right
	}
	first := 0
	if n > fits { // not enough room: show the ones around the current look
		first = max(0, min(a.look-fits/2, n-fits))
		n = fits
	}
	x := right - (n+1)*20
	start = x
	for k := 0; k < n; k++ {
		i := first + k
		q := a.lookAt(i)
		r := rect4{x + k*20, 1, 18, 20}
		if a.look == i {
			c.fill(r.x+2, r.y+19, 14, 2, l.barText)
		} else if a.over(r) {
			c.fill(r.x, r.y, r.w, r.h, l.barHi)
		}
		side := q.side
		if contrast(side, l.bar) < 1.4 {
			side = blend(l.bar, l.barText, .35)
		}
		c.calculator(r.x+3, r.y+2, q.front, side, q.key)
		if a.over(r) {
			a.hint = "Colors: " + q.name + ", " + strings.ToLower(q.hint)
			if q.custom {
				a.hint = "Your colors: " + q.hint
				if a.look == i {
					a.hint += "   Click again to change or delete"
				}
			}
			if a.in.down {
				a.do(func() {
					if a.look == i && i >= len(looks) {
						a.editColors(i)
						return
					}
					a.setLook(i)
					a.store()
				})
			}
		}
	}
	r := rect4{x + n*20, 3, 16, 16}
	if a.over(r) {
		c.fill(r.x, r.y, r.w, r.h, l.barHi)
		a.hint = "Make your own colors"
		if a.in.down {
			a.do(func() { a.editColors(-1) })
		}
	}
	c.icon(r.x+4, r.y+4, "add", l.barText, 1)
	return
}

/* ---- the color editor ---- */

type colorEdit struct {
	at      int // which look is changed, -1 for a new one
	old     int // the look to go back to
	c       [2]uint32
	h, s, v [2]float64
	which   int
	hex     *textEdit
	typed   string
	back    bool // return to the settings afterwards
}

func (a *app) editColors(at int) {
	if at < 0 && len(a.customs) >= maxCustom {
		a.say("Colors", fmt.Sprintf("There is room for %d color sets of your own. Click one of them twice to change or delete it.", maxCustom))
		return
	}
	e := &colorEdit{at: at, old: a.look, hex: newEdit(true)}
	e.hex.maxSize = 7
	e.c = [2]uint32{0xF29D38, 0x3A1F6B} // something cheerful to start from
	if at >= 0 {
		k := a.customs[at-len(looks)]
		e.c = [2]uint32{k.main, k.accent}
	}
	for i := range e.c {
		e.h[i], e.s[i], e.v[i] = toHSV(e.c[i])
	}
	e.sync()
	a.modal = &modal{title: "Your colors", colors: e}
	a.focus = "main"
	a.preview(e)
}

func (e *colorEdit) sync() {
	e.typed = hexOf(e.c[e.which])
	e.hex.set(e.typed)
}

func (a *app) preview(e *colorEdit) {
	l := makeLook(custom{e.c[0], e.c[1]})
	a.l = &l
}

// drag reports a position from 0 to 1 while the mouse is held on something.
func (a *app) dragIn(id string, r rect4) (fx, fy float64, on bool) {
	if a.over(r) && a.in.down {
		a.active = id
	}
	if a.active != id || !(a.in.down || a.in.moved) {
		return
	}
	fx = float64(max(0, min(a.mx-r.x, r.w-1))) / float64(r.w-1)
	fy = float64(max(0, min(a.my-r.y, r.h-1))) / float64(r.h-1)
	return fx, fy, true
}

func (a *app) drawColors(e *colorEdit, done func(int)) {
	c := a.c
	r := rect4{0, 0, 372, 214}
	r.x, r.y = (c.w-r.w)/2, max(4, (c.h-r.h)/2)
	in := a.panel(r, a.modal.title)
	l := a.l
	k := e.which
	x, y := in.x+10, in.y+8
	changed := false

	// main or accent
	for i, t := range []string{"Main", "Accent"} {
		b := rect4{x + i*84, y, 80, 18}
		if hit, _ := a.pressed([2]string{"main", "accent"}[i], b); hit || a.over(b) && a.in.down {
			a.do(func() { e.which = i; e.sync() })
		}
		c.fill(b.x+1, b.y+1, b.w-2, b.h-2, l.btn)
		c.frame(b, l.line)
		if e.which == i {
			c.frame(b.inset(1), l.text)
		}
		c.fill(b.x+5, b.y+4, 14, 10, l.text)
		c.fill(b.x+6, b.y+5, 12, 8, e.c[i])
		c.text(b.x+25, b.y+6, t, l.btnText)
		a.focusBox([2]string{"main", "accent"}[i], b)
	}
	y += 24

	// saturation and brightness, in blocks of 4 pixels
	const cw, ch, cell = 41, 24, 4
	sq := rect4{x, y, cw * cell, ch * cell}
	c.fill(sq.x-1, sq.y-1, sq.w+2, sq.h+2, l.text)
	for j := 0; j < ch; j++ {
		for i := 0; i < cw; i++ {
			c.fill(sq.x+i*cell, sq.y+j*cell, cell, cell, fromHSV(e.h[k], float64(i)/(cw-1), 1-float64(j)/(ch-1)))
		}
	}
	if fx, fy, on := a.dragIn("square", sq); on {
		e.s[k], e.v[k] = fx, 1-fy
		changed = true
	}
	mx, my := sq.x+int(e.s[k]*float64(sq.w-1)), sq.y+int((1-e.v[k])*float64(sq.h-1))
	c.within(sq, func() {
		c.frame(rect4{mx - 4, my - 4, 9, 9}, 0)
		c.frame(rect4{mx - 3, my - 3, 7, 7}, 0xFFFFFF)
	})
	y += sq.h + 6

	// the spectrum
	bar := rect4{x, y, sq.w, 14}
	c.fill(bar.x-1, bar.y-1, bar.w+2, bar.h+2, l.text)
	for i := 0; i < bar.w; i += 2 {
		c.fill(bar.x+i, bar.y, 2, bar.h, fromHSV(float64(i)/float64(bar.w), 1, 1))
	}
	if fx, _, on := a.dragIn("spectrum", bar); on {
		e.h[k] = min(fx, .999)
		if e.s[k] < .05 { // a gray has no hue to show, so give it some color
			e.s[k] = 1
		}
		if e.v[k] < .1 {
			e.v[k] = 1
		}
		changed = true
	}
	hx := bar.x + int(e.h[k]*float64(bar.w-1))
	c.fill(hx-2, bar.y-2, 5, bar.h+4, 0)
	c.fill(hx-1, bar.y-1, 3, bar.h+2, 0xFFFFFF)
	if changed {
		e.c[k] = fromHSV(e.h[k], e.s[k], e.v[k])
	}

	// red, green, blue
	x2, w2 := sq.x+sq.w+14, in.x+in.w-10-(sq.x+sq.w+14)
	y = in.y + 8
	for i, n := range []string{"R", "G", "B"} {
		shift := uint(16 - 8*i)
		v := int(e.c[k] >> shift & 255)
		id := "rgb" + n
		s := rect4{x2 + 12, y, w2 - 12 - 24, 12}
		c.text(x2, y+3, n, l.text)
		for q := 0; q < s.w; q += 2 {
			c.fill(s.x+q, s.y+3, 2, 6, e.c[k]&^(255<<shift)|uint32(q*255/(s.w-1))<<shift)
		}
		c.frame(rect4{s.x - 1, s.y + 2, s.w + 2, 8}, l.text)
		at := s.x + v*(s.w-3)/255
		c.fill(at-1, s.y, 5, 12, l.text)
		c.fill(at, s.y+1, 3, 10, l.panel)
		nv := v
		if fx, _, on := a.dragIn(id, rect4{s.x - 2, s.y, s.w + 4, s.h}); on {
			nv = int(math.Round(fx * 255))
		}
		a.order = append(a.order, id)
		if a.focus == id {
			c.fill(s.x, s.y+12, s.w, 1, l.dim)
			switch a.in.key {
			case keyLeft, keyDown:
				nv--
			case keyRight, keyUp:
				nv++
			case keyPageDown:
				nv -= 16
			case keyPageUp:
				nv += 16
			}
			nv = max(0, min(255, nv))
		}
		t := strconv.Itoa(v)
		c.text(x2+w2-len(t)*cellW+1, y+3, t, l.text)
		if nv != v {
			e.c[k] = e.c[k]&^(255<<shift) | uint32(nv)<<shift
			h, sa, va := toHSV(e.c[k])
			if sa > 0 && va > 0 { // black and grays keep the hue that was chosen
				e.h[k] = h
			}
			e.s[k], e.v[k] = sa, va
			changed = true
		}
		y += 15
	}
	c.text(x2, y+5, "Code", l.dim)
	a.edit("hex", rect4{x2 + 30, y, 68, 16}, e.hex)
	if t := e.hex.String(); !changed && t != e.typed {
		e.typed = t
		if v, ok := parseHex(t); ok {
			e.c[k] = v
			e.h[k], e.s[k], e.v[k] = toHSV(v)
			a.preview(e)
		}
	}
	y += 23

	// what it will look like
	c.calculator(x2, y+4, e.c[0], readable(e.c[1], l.panel, 1.3), l.key)
	p := rect4{x2 + 20, y, w2 - 20, 44}
	c.fill(p.x, p.y, p.w, p.h, l.bg)
	c.frame(p, l.line)
	c.fill(p.x+1, p.y+1, p.w-2, 11, l.bar)
	c.text(p.x+5, p.y+3, "Preview", l.barText)
	c.text(p.x+5, p.y+17, "Text", l.text)
	c.text(p.x+35, p.y+17, "Word", l.code[cWord])
	c.text(p.x+65, p.y+17, "123", l.code[cNumber])
	c.fill(p.x+4, p.y+28, 40, 12, l.sel)
	c.text(p.x+7, p.y+31, "Picked", l.selText)
	c.fill(p.x+49, p.y+28, 38, 12, l.accent)
	c.text(p.x+53, p.y+31, "Press", l.accText)

	if changed {
		e.sync()
		a.preview(e)
	}
	by := r.y + r.h - 26
	if a.button("savecolors", rect4{r.x + r.w - 154, by, 70, 19}, "Save", "check", true, true) {
		done(0)
	}
	if a.button("cancelcolors", rect4{r.x + r.w - 78, by, 70, 19}, "Cancel", "", true, false) {
		done(-1)
	}
	if e.at >= 0 && a.button("deletecolors", rect4{r.x + 8, by, 70, 19}, "Delete", "clear", true, false) {
		done(1)
	}
}

// colorsDone ends the editor: 0 saves, 1 deletes, anything else goes back.
func (a *app) colorsDone(e *colorEdit, n int) {
	i := e.at - len(looks)
	switch {
	case n == 0 && e.at < 0:
		a.customs = append(a.customs, custom{e.c[0], e.c[1]})
		a.setLook(a.lookCount() - 1)
	case n == 0:
		a.customs[i] = custom{e.c[0], e.c[1]}
		a.setLook(e.at)
	case n == 1:
		a.customs = append(a.customs[:i:i], a.customs[i+1:]...)
		a.setLook(e.at - 1)
	default:
		a.setLook(e.old)
	}
	a.store()
	if e.back {
		a.openSettings()
	}
}
