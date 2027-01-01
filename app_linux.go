package main

// The Linux side: one window that shows the picture app.go draws, and the keyboard, mouse and clipboard. The file
// dialogs are in dialogs_linux.go.

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const osName = "Linux"

//go:embed res/app.ico
var iconFile []byte

// iconPNG gives the picture with that width from the .ico file.
func iconPNG(size int) []byte {
	for i := 0; i < int(iconFile[4]); i++ {
		e := iconFile[6+16*i:]
		if int(e[0]) == size&255 {
			at := le.Uint32(e[12:])
			return iconFile[at : at+le.Uint32(e[8:])]
		}
	}
	return nil
}

// window is the one window, and what app.go knows as its platform.
type window struct {
	x       *xconn
	h, gc   uint32
	a       *app
	w, ht   int
	scale   int
	busy    bool // inside app code: events that arrive meanwhile only repaint
	started bool
	done    bool
	skip    bool // the space that pressed a button is not text
	held    bool // the mouse button
	keys    keymap
	dead    uint32 // a key like ^ that waits for its letter
	shown   []uint32
	sw, ss  int // width and scale of what is shown
	buf     []byte
	woken   chan struct{}
	stop    chan os.Signal
	ready   chan struct{} // closed when the window is there
	clip    []byte        // what this program copied
	ours    bool
	clipAt  uint32
	now     uint32 // the display's time
	dropper uint32
	folder  string // of the last file dialog
	picking *picker
}

func newWindow() *window {
	return &window{scale: 2, w: 1320, ht: 860, woken: make(chan struct{}, 1), stop: make(chan os.Signal, 1), ready: make(chan struct{})}
}

var win = newWindow()

/* ---- showing the picture ---- */

func (w *window) resize() {
	w.scale = w.a.scaleFor(w.w, w.ht)
	nw, nh := (w.w+w.scale-1)/w.scale, (w.ht+w.scale-1)/w.scale
	if w.a.c == nil || w.a.c.w != nw || w.a.c.h != nh {
		w.a.c = newCanvas(nw, nh)
	}
}

// show sends the parts of the picture that changed.
func (w *window) show() {
	c := w.a.c
	if c == nil || w.h == 0 {
		return
	}
	if len(w.shown) != len(c.pix) || w.sw != c.w || w.ss != w.scale {
		w.shown, w.sw, w.ss = nil, c.w, w.scale
	}
	all := w.shown == nil
	if all {
		w.shown = make([]uint32, len(c.pix))
	}
	for y := 0; y < c.h; {
		x0, x1 := c.w, 0
		top := y
		for ; y < c.h; y++ { // rows that belong together
			now, was := c.pix[y*c.w:(y+1)*c.w], w.shown[y*c.w:(y+1)*c.w]
			a, b := 0, c.w
			if !all {
				for a < b && now[a] == was[a] {
					a++
				}
				for b > a && now[b-1] == was[b-1] {
					b--
				}
			}
			if a == b {
				break
			}
			x0, x1 = min(x0, a), max(x1, b)
			copy(was, now)
		}
		if y == top {
			y++
			continue
		}
		w.put(c, x0, top, x1, y)
	}
	w.x.w.Flush()
}

func (w *window) put(c *canvas, x0, y0, x1, y1 int) {
	s := w.scale
	pw := (x1 - x0) * s
	rows := max(1, min(1<<20, w.x.maxLen-64)/(4*pw*s)) // rows of the canvas in one request
	m := w.x.masks
	plain := m == [3]uint32{0xFF0000, 0xFF00, 0xFF} && !w.x.swap
	for y0 < y1 {
		n := min(rows, y1-y0)
		w.buf = w.buf[:0]
		for y := y0; y < y0+n; y++ {
			at := len(w.buf)
			for _, p := range c.pix[y*c.w+x0 : y*c.w+x1] {
				if !plain {
					p = spread(p>>16&255, m[0]) | spread(p>>8&255, m[1]) | spread(p&255, m[2])
					if w.x.swap {
						p = p>>24 | p>>8&0xFF00 | p<<8&0xFF0000 | p<<24
					}
				}
				for i := 0; i < s; i++ {
					w.buf = append(w.buf, byte(p), byte(p>>8), byte(p>>16), byte(p>>24))
				}
			}
			row := w.buf[at:len(w.buf):len(w.buf)]
			for i := 1; i < s; i++ {
				w.buf = append(w.buf, row...)
			}
		}
		if len(w.buf)+28 > w.x.maxLen { // one row does not fit: only on very old displays
			w.slices(w.buf, x0*s, y0*s, pw, n*s)
		} else {
			w.x.req(72, 2, w.h, w.gc, uint16(pw), uint16(n*s), uint16(x0*s), uint16(y0*s), byte(0), w.x.depth, uint16(0), w.buf)
		}
		y0 += n
	}
}

func (w *window) slices(b []byte, x, y, pw, h int) {
	n := max(1, (w.x.maxLen-64)/(4*pw))
	for ; h > 0; h, y = h-n, y+n {
		k := min(n, h)
		w.x.req(72, 2, w.h, w.gc, uint16(pw), uint16(k), uint16(x), uint16(y), byte(0), w.x.depth, uint16(0), b[:4*pw*k])
		b = b[4*pw*k:]
	}
}

// spread puts a color value of 8 bits where the display wants it.
func spread(v, mask uint32) uint32 {
	if mask == 0 {
		return 0
	}
	low := mask & -mask
	return uint32(uint64(v)*uint64(mask/low)/255) * low
}

// send hands one input to the app and shows the result.
func (w *window) send(in input) {
	if w.busy || !w.started || w.done {
		return
	}
	w.busy = true
	w.resize()
	w.a.handle(in)
	w.resize() // the size of a pixel may have changed
	w.a.handle(input{})
	w.show()
	for !w.done && w.a.runTask() {
		w.show()
	}
	w.busy = false
}

/* ---- what the app can ask for ---- */

func (w *window) openFolder(path string) {
	if !strings.HasPrefix(path, "https://") && !isDir(path) {
		path = filepath.Dir(path)
	}
	for _, c := range [][]string{{"xdg-open", path}, {"gio", "open", path}} {
		if _, err := exec.LookPath(c[0]); err == nil && launch(c[0], c[1:], nil) == nil {
			return
		}
	}
	w.a.do(func() {
		w.a.say("Open", "This computer has no xdg-open, so NspireTools cannot open this by itself:\n\n"+path)
	})
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

// launch starts a program that goes on by itself.
func launch(name string, args, env []string) error {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err := c.Start()
	if err == nil {
		go c.Wait()
	}
	return err
}

func (w *window) restart(exe string, args, env []string) error { return launch(exe, args, env) }

func (w *window) beep(ok bool) {
	name := "complete"
	if !ok {
		name = "dialog-warning"
	}
	f := "/usr/share/sounds/freedesktop/stereo/" + name + ".oga"
	if isFile(f) {
		for _, p := range []string{"pw-play", "paplay"} {
			if _, err := exec.LookPath(p); err == nil && launch(p, []string{f}, nil) == nil {
				return
			}
		}
	}
	w.x.req(104, 0)
}

func (w *window) wake() {
	select {
	case w.woken <- struct{}{}:
	default:
	}
}

func (w *window) quit() {
	w.done = true
	w.a.saveSettings(settingsFile())
}

const toManager = 0x180000 // SubstructureNotify and SubstructureRedirect

func (w *window) minimize() {
	w.x.message(w.x.root, w.h, w.x.atom("WM_CHANGE_STATE"), toManager, 3)
}

func (w *window) setFull(on bool) {
	full := w.x.atom("_NET_WM_STATE_FULLSCREEN")
	if !w.started { // before the window is there, this is how to ask
		if on {
			w.x.setProp(w.h, w.x.atom("_NET_WM_STATE"), 4, 32, u32s(full))
		}
		return
	}
	add := uint32(0)
	if on {
		add = 1
	}
	if k, _ := w.x.getProp(w.x.root, w.x.atom("_NET_SUPPORTING_WM_CHECK"), false); k == 0 { // nobody manages windows here
		g := u32s(80, 60, 1320, 860)
		if on {
			g = u32s(0, 0, uint32(w.x.rootW), uint32(w.x.rootH))
		}
		w.x.req(12, 0, w.h, uint16(15), uint16(0), g)
		return
	}
	w.x.message(w.x.root, w.h, w.x.atom("_NET_WM_STATE"), toManager, add, full, 0, 1)
}

/* ---- the clipboard ---- */

func (w *window) setClipboard(s string) {
	w.clip, w.ours, w.clipAt = []byte(strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), "\r\n", "\n")), true, w.now
	w.x.req(22, 0, w.h, w.x.atom("CLIPBOARD"), w.now)
}

func (w *window) clipboard() string {
	if w.ours {
		return string(w.clip)
	}
	for _, kind := range []string{"UTF8_STRING", "STRING"} {
		if b, ok := w.convert(w.x.atom("CLIPBOARD"), w.x.atom(kind)); ok {
			if kind == "STRING" { // Latin-1
				r := make([]rune, len(b))
				for i, c := range b {
					r[i] = rune(c)
				}
				return string(r)
			}
			return strings.ToValidUTF8(strings.TrimRight(string(b), "\x00"), "?")
		}
	}
	return ""
}

// convert asks the program that owns a selection for it.
func (w *window) convert(sel, kind uint32) ([]byte, bool) {
	x := w.x
	prop := x.atom("NSPIRETOOLS")
	x.req(19, 0, w.h, prop)
	x.req(24, 0, w.h, sel, kind, prop, w.now)
	e := x.take(3*time.Second, func(e []byte) bool { return e[0]&0x7F == 31 && le.Uint32(e[12:]) == sel })
	if e == nil || le.Uint32(e[20:]) == 0 {
		return nil, false
	}
	isNew := func(e []byte) bool {
		return e[0]&0x7F == 28 && le.Uint32(e[4:]) == w.h && le.Uint32(e[8:]) == prop && e[16] == 0
	}
	for x.take(0, isNew) != nil { // the news about the first part
	}
	k, b := x.getProp(w.h, prop, true)
	if k != x.atom("INCR") {
		return b, k != 0
	}
	b = nil // a long text comes in pieces
	for len(b) < 32<<20 {
		if x.take(3*time.Second, isNew) == nil {
			return nil, false
		}
		_, part := x.getProp(w.h, prop, true)
		if len(part) == 0 {
			return b, true
		}
		b = append(b, part...)
	}
	return nil, false
}

// serve gives the copied text to another program.
func (w *window) serve(e []byte) {
	x := w.x
	at, who, sel, kind, prop := le.Uint32(e[4:]), le.Uint32(e[12:]), le.Uint32(e[16:]), le.Uint32(e[20:]), le.Uint32(e[24:])
	if prop == 0 {
		prop = kind
	}
	utf8, mime := x.atom("UTF8_STRING"), x.atom("text/plain;charset=utf-8")
	switch {
	case !w.ours || sel != x.atom("CLIPBOARD"):
		prop = 0
	case kind == x.atom("TARGETS"):
		x.setProp(who, prop, 4, 32, u32s(kind, x.atom("TIMESTAMP"), utf8, mime, 31))
	case kind == x.atom("TIMESTAMP"):
		x.setProp(who, prop, 19, 32, u32s(w.clipAt))
	case kind == utf8 || kind == mime:
		if len(w.clip)+64 > x.maxLen {
			prop = 0
			break
		}
		x.setProp(who, prop, kind, 8, w.clip)
	case kind == 31: // STRING is Latin-1
		var b []byte
		for _, r := range string(w.clip) {
			if r > 255 {
				r = '?'
			}
			b = append(b, byte(r))
		}
		if len(b)+64 > x.maxLen {
			prop = 0
			break
		}
		x.setProp(who, prop, 31, 8, b)
	default:
		prop = 0
	}
	x.req(25, 0, who, uint32(0), append([]byte{31, 0, 0, 0}, u32s(at, who, sel, kind, prop, 0, 0)...))
}

/* ---- events ---- */

func mods(state uint16) input {
	return input{ctrl: state&ctrlMask != 0, shift: state&shiftMask != 0, alt: state&altMask != 0}
}

func (w *window) mouse(e []byte) {
	x, y := int(int16(le.Uint16(e[24:]))), int(int16(le.Uint16(e[26:])))
	w.a.mx, w.a.my = x/w.scale, y/w.scale
	if x < 0 {
		w.a.mx = -1
	}
	if y < 0 {
		w.a.my = -1
	}
}

func (w *window) key(e []byte) {
	state := le.Uint16(e[28:])
	sym, plain := w.keys.symbol(e[1], state)
	in := mods(state)
	if vk := w.keys.virtualKey(e[1], plain); vk != 0 && !in.alt {
		f := w.a.focus
		w.skip = vk == keySpace && (w.a.modal != nil || f != "code" && f != "name" && f != "stitle" && f != "sname") && f != "entry"
		k := in
		k.key = vk
		w.send(k)
		if w.done || vk == keySpace && w.skip {
			return
		}
	}
	if in.ctrl || in.alt {
		return
	}
	if sym >= 0xFE50 && sym <= 0xFE6F {
		if w.dead == sym {
			w.text(compose(w.dead, ' '))
			w.dead = 0
		} else {
			w.dead = sym
		}
		return
	}
	if r := symRune(sym); r >= 32 && r != 127 {
		out := []rune{r}
		if w.dead != 0 {
			out = compose(w.dead, r)
			w.dead = 0
		}
		w.text(out)
	}
}

func (w *window) text(l []rune) {
	for _, r := range l {
		w.send(input{r: r})
	}
}

// event handles one event. While the app waits for a dialog, only some count.
func (w *window) event(e []byte) {
	x := w.x
	switch e[0] & 0x7F {
	case 2, 3, 4, 5, 6:
		w.now = le.Uint32(e[4:])
	case 28:
		w.now = le.Uint32(e[12:])
	}
	switch e[0] & 0x7F {
	case 12: // a part has to be drawn again
		if le.Uint16(e[16:]) == 0 {
			w.shown = nil
			w.show()
		}
		return
	case 22: // the size
		if n := x.peek(); n != nil && n[0]&0x7F == 22 {
			return
		}
		if nw, nh := int(le.Uint16(e[20:])), int(le.Uint16(e[22:])); nw > 0 && nh > 0 && (nw != w.w || nh != w.ht) {
			w.w, w.ht = nw, nh
			w.send(input{})
		}
		return
	case 29: // another program copied something
		if le.Uint32(e[12:]) == x.atom("CLIPBOARD") && le.Uint32(e[4:]) >= w.clipAt {
			w.ours, w.clip = false, nil
		}
		return
	case 30:
		w.serve(e)
		return
	case 34:
		if e[4] != 2 {
			w.keys = x.keymap()
		}
		return
	case 33:
		w.message(e)
		return
	}
	if w.picking != nil {
		w.picking.event(w, e)
		return
	}
	if w.busy {
		return
	}
	switch e[0] & 0x7F {
	case 2:
		w.key(e)
	case 3:
		if w.a.test.open {
			if n := x.peek(); n != nil && n[0]&0x7F == 2 && n[1] == e[1] && le.Uint32(n[4:])-le.Uint32(e[4:]) < 3 { // it only repeats
				return
			}
			_, plain := w.keys.symbol(e[1], le.Uint16(e[28:]))
			if vk := w.keys.virtualKey(e[1], plain); vk != 0 {
				w.send(input{keyUp: vk})
			}
		}
	case 4:
		w.mouse(e)
		in := mods(le.Uint16(e[28:]))
		switch e[1] {
		case 1:
			in.down, w.held = true, true
			w.send(in)
		case 4, 5:
			in.wheel = 9 - 2*int(e[1]) // 4 is up
			for n := x.peek(); n != nil && (n[0]&0x7F == 5 || n[0]&0x7F == 4) && n[1] == e[1]; n = x.peek() {
				if x.next(); n[0]&0x7F == 4 {
					in.wheel += 9 - 2*int(e[1])
				}
			}
			w.send(in)
		}
	case 5:
		if e[1] == 1 {
			w.mouse(e)
			w.held = false
			in := mods(le.Uint16(e[28:]))
			in.up = true
			w.send(in)
		}
	case 6:
		if n := x.peek(); n != nil && n[0]&0x7F == 6 { // only the last place counts
			return
		}
		w.mouse(e)
		in := mods(le.Uint16(e[28:]))
		in.moved = true
		w.send(in)
	case 8: // the mouse left the window
		if !w.held && e[30] == 0 {
			w.a.mx, w.a.my = -1, -1
			w.send(input{moved: true})
		}
	case 10: // another window has the keyboard now
		w.dead = 0
		if w.held && e[8] == 0 {
			w.held = false
			w.a.lost()
		}
		if w.a.test.open {
			w.send(input{blur: true})
		}
	}
}

// message handles the window manager's messages and files that are dropped.
func (w *window) message(e []byte) {
	x := w.x
	kind := le.Uint32(e[8:])
	arg := func(i int) uint32 { return le.Uint32(e[12+4*i:]) }
	switch kind {
	case x.atom("WM_PROTOCOLS"):
		switch arg(0) {
		case x.atom("WM_DELETE_WINDOW"):
			if w.picking != nil {
				w.picking.over = true
			} else if !w.busy {
				w.a.do(w.a.close)
				w.send(input{})
			}
		case x.atom("_NET_WM_PING"):
			x.message(x.root, x.root, kind, toManager, arg(0), arg(1), arg(2), arg(3), arg(4))
		}
	case x.atom("XdndEnter"):
		w.dropper = arg(0)
	case x.atom("XdndPosition"):
		yes := uint32(0)
		if !w.busy && w.a.modal == nil {
			yes = 1
		}
		x.message(arg(0), arg(0), x.atom("XdndStatus"), 0, w.h, yes, 0, 0, x.atom("XdndActionCopy"))
	case x.atom("XdndLeave"):
		w.dropper = 0
	case x.atom("XdndDrop"):
		from := arg(0)
		var list []string
		if !w.busy && w.a.modal == nil {
			w.now = arg(2)
			b, _ := w.convert(x.atom("XdndSelection"), x.atom("text/uri-list"))
			list = droppedFiles(string(b))
		}
		ok := uint32(0)
		if len(list) > 0 {
			ok = 1
		}
		x.message(from, from, x.atom("XdndFinished"), 0, w.h, ok, x.atom("XdndActionCopy"))
		if len(list) > 0 {
			w.a.do(func() {
				for _, f := range list {
					w.a.addFile(f)
				}
			})
			w.send(input{})
		}
	}
}

// droppedFiles reads a list of file: addresses.
func droppedFiles(s string) (out []string) {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if u, err := url.Parse(l); err == nil && u.Scheme == "file" && u.Path != "" {
			out = append(out, filepath.Clean(u.Path))
		}
	}
	return
}

// turn waits for something to happen and handles it. It is false when the display is gone.
func (w *window) turn(blink <-chan time.Time, extra <-chan struct{}) bool {
	if w.x.w.Flush() != nil {
		return false
	}
	select {
	case <-w.x.news:
		for e := w.x.next(); e != nil && !w.done; e = w.x.next() {
			w.event(e)
		}
	case <-w.woken:
		if !w.busy {
			w.send(input{})
		}
	case <-blink:
		if !w.busy {
			w.a.blink = !w.a.blink
			w.send(input{})
		}
	case <-extra:
	case <-w.stop:
		w.quit()
	case <-w.x.dead:
		return false
	}
	return true
}

/* ---- the start ---- */

func (w *window) create() error {
	x, err := dialX(os.Getenv("DISPLAY"))
	if err != nil {
		return err
	}
	w.x, w.h, w.gc = x, x.newID(), x.newID()
	if x.cmap != 0 {
		x.cmap = x.newID()
		x.req(78, 0, x.cmap, x.root, x.visual)
	}
	w.w, w.ht = min(w.w, x.rootW), min(w.ht, x.rootH)
	const events = 1 | 2 | 4 | 8 | 1<<5 | 1<<6 | 1<<15 | 1<<17 | 1<<21 | 1<<22 // keys, buttons, leaving, moving, drawing, size, focus, properties
	// no background, a border color, keep the picture at the top left, events, colors
	seq := x.req(1, x.depth, w.h, x.root, uint16(max(0, min(80, x.rootW-w.w))), uint16(max(0, min(60, x.rootH-w.ht))), uint16(w.w), uint16(w.ht), uint16(0), uint16(1), x.visual,
		uint32(1|8|16|1<<11|1<<13), uint32(0), uint32(0), uint32(1), uint32(events), x.cmap)
	x.req(55, 0, w.gc, w.h, uint32(1<<16), uint32(0)) // no events about copying
	if _, err := x.answer(x.req(14, 0, w.h)); err != nil {
		return fmt.Errorf("the window could not be created (%d): %w", seq, err)
	}
	text := x.atom("UTF8_STRING")
	x.setProp(w.h, 39, 31, 8, []byte("NspireTools"))
	x.setProp(w.h, x.atom("_NET_WM_NAME"), text, 8, []byte("NspireTools"))
	x.setProp(w.h, 67, 31, 8, []byte("nspiretools\x00NspireTools\x00"))
	x.setProp(w.h, x.atom("WM_PROTOCOLS"), 4, 32, u32s(x.atom("WM_DELETE_WINDOW"), x.atom("_NET_WM_PING")))
	x.setProp(w.h, x.atom("XdndAware"), 4, 32, u32s(5))
	x.setProp(w.h, x.atom("_NET_WM_PID"), 6, 32, u32s(uint32(os.Getpid())))
	if host, err := os.Hostname(); err == nil {
		x.setProp(w.h, 36, 31, 8, []byte(host))
	}
	hints := make([]uint32, 18)
	hints[0], hints[5], hints[6] = 16|8, uint32(min(620, x.rootW)), uint32(min(400, x.rootH)) // the smallest size
	hints[3], hints[4] = uint32(w.w), uint32(w.ht)
	x.setProp(w.h, 40, 41, 32, u32s(hints...))
	x.setProp(w.h, 35, 35, 32, u32s(1, 1, 1, 0, 0, 0, 0, 0, 0)) // it wants the keyboard
	var icon []uint32
	for _, n := range []int{16, 32, 48, 256} {
		p, err := png.Decode(bytes.NewReader(iconPNG(n)))
		if err != nil {
			continue
		}
		b := p.Bounds()
		icon = append(icon, uint32(b.Dx()), uint32(b.Dy()))
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for xx := b.Min.X; xx < b.Max.X; xx++ {
				r, g, bl, al := p.At(xx, y).RGBA()
				if al > 0 {
					r, g, bl = r*0xFFFF/al, g*0xFFFF/al, bl*0xFFFF/al
				}
				icon = append(icon, al>>8<<24|r>>8<<16|g>>8<<8|bl>>8)
			}
		}
	}
	if 4*len(icon)+64 < x.maxLen {
		x.setProp(w.h, x.atom("_NET_WM_ICON"), 6, 32, u32s(icon...))
	}
	w.keys = x.keymap()
	return nil
}

func startWindow(args []string) error {
	exe, _ := os.Executable()
	a := newApp(win)
	win.a = a
	if err := win.create(); err != nil {
		return err
	}
	a.loadSettings(settingsFile())
	a.setPage(a.page)
	a.begin(exe, args)
	go cleanUp(exe)
	signal.Notify(win.stop, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	if a.full {
		win.setFull(true)
	}
	win.resize()
	win.x.req(8, 0, win.h) // show it
	win.started = true
	if a.full {
		if k, _ := win.x.getProp(win.x.root, win.x.atom("_NET_SUPPORTING_WM_CHECK"), false); k == 0 {
			win.setFull(true)
		}
	}
	if id := os.Getenv("DESKTOP_STARTUP_ID"); id != "" {
		win.x.setProp(win.h, win.x.atom("_NET_STARTUP_ID"), win.x.atom("UTF8_STRING"), 8, []byte(id))
		os.Unsetenv("DESKTOP_STARTUP_ID")
	}
	win.send(input{})
	close(win.ready)
	t := time.NewTicker(530 * time.Millisecond)
	for !win.done {
		if !win.turn(t.C, nil) { // the desktop ended
			a.saveSettings(settingsFile())
			return nil
		}
	}
	win.x.w.Flush()
	win.x.c.Close()
	return nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--check" {
		os.Exit(selfCheck())
	}
	for _, s := range os.Args[1:] {
		if strings.HasPrefix(s, "-") {
			commandLine()
			return
		}
	}
	if err := startWindow(os.Args[1:]); err != nil {
		if os.Getenv("DISPLAY") == "" && len(os.Args) > 1 { // without a desktop it converts the files
			commandLine()
			return
		}
		fmt.Fprintln(os.Stderr, "NspireTools: "+err.Error()+".\nNspireTools -h shows what it can do without a window.")
		os.Exit(1)
	}
}
