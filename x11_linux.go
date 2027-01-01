package main

// A small X11 client: only what one window with a picture needs. It speaks the protocol itself, so that the program is
// one file that needs no libraries. On Wayland desktops it talks to XWayland.

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type xconn struct {
	c      net.Conn
	w      *bufio.Writer
	seq    uint16
	nextID uint32
	maxLen int // longest request, in bytes
	root   uint32
	rootW  int
	rootH  int
	visual uint32
	depth  byte
	masks  [3]uint32
	swap   bool   // pictures with the highest byte first
	cmap   uint32 // 0: the same as the root window's
	minKey byte
	maxKey byte
	atoms  map[string]uint32

	mu      sync.Mutex
	queue   [][]byte // events
	news    chan struct{}
	replies chan []byte
	dead    chan struct{}
}

// xAuth finds the password of the display in ~/.Xauthority.
func xAuth(number string) (name string, data []byte) {
	f := os.Getenv("XAUTHORITY")
	if f == "" {
		home, _ := os.UserHomeDir()
		f = filepath.Join(home, ".Xauthority")
	}
	b, _ := os.ReadFile(f)
	host, _ := os.Hostname()
	best := -1
	for len(b) >= 2 {
		family := binary.BigEndian.Uint16(b)
		b = b[2:]
		var part [4][]byte
		for i := range part {
			if len(b) < 2 {
				return
			}
			n := int(binary.BigEndian.Uint16(b))
			if len(b) < 2+n {
				return
			}
			part[i], b = b[2:2+n], b[2+n:]
		}
		if string(part[2]) != "MIT-MAGIC-COOKIE-1" || len(part[1]) > 0 && string(part[1]) != number {
			continue
		}
		score := 0
		if family == 0xFFFF {
			score = 1
		} else if string(part[0]) == host {
			score = 2
		}
		if score > best {
			best, name, data = score, string(part[2]), part[3]
		}
	}
	return
}

// dialX connects to the display in $DISPLAY: [host]:number[.screen]
func dialX(display string) (*xconn, error) {
	i := strings.LastIndex(display, ":")
	if i < 0 {
		return nil, errors.New("there is no X display. NspireTools needs a desktop with X11 or XWayland")
	}
	host, number := display[:i], display[i+1:]
	screen := 0
	if j := strings.Index(number, "."); j >= 0 {
		screen, _ = strconv.Atoi(number[j+1:])
		number = number[:j]
	}
	n, err := strconv.Atoi(number)
	if err != nil {
		return nil, fmt.Errorf("DISPLAY is %q, which makes no sense", display)
	}
	var c net.Conn
	switch {
	case strings.HasPrefix(host, "/"): // a socket of its own, as on macOS
		c, err = net.Dial("unix", display)
	case host == "" || host == "unix":
		name := "/tmp/.X11-unix/X" + number
		if c, err = net.Dial("unix", name); err != nil {
			c, err = net.Dial("unix", "@"+name)
		}
	default:
		c, err = net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(6000+n)), 10*time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("the display %s cannot be reached: %w", display, err)
	}
	x := &xconn{c: c, w: bufio.NewWriterSize(c, 1<<16), atoms: map[string]uint32{}, news: make(chan struct{}, 1), replies: make(chan []byte, 64), dead: make(chan struct{})}
	if err := x.hello(number, screen); err != nil {
		c.Close()
		return nil, err
	}
	go x.reader()
	x.bigRequests()
	return x, nil
}

func pad4(n int) int { return (n + 3) &^ 3 }

func (x *xconn) hello(number string, screen int) error {
	name, data := xAuth(number)
	b := make([]byte, 12, 64)
	b[0] = 'l'
	le.PutUint16(b[2:], 11)
	le.PutUint16(b[6:], uint16(len(name)))
	le.PutUint16(b[8:], uint16(len(data)))
	b = append(b, name...)
	b = append(b, make([]byte, pad4(len(b))-len(b))...)
	b = append(b, data...)
	b = append(b, make([]byte, pad4(len(b))-len(b))...)
	if _, err := x.c.Write(b); err != nil {
		return err
	}
	x.c.SetReadDeadline(time.Now().Add(20 * time.Second))
	defer x.c.SetReadDeadline(time.Time{})
	h := make([]byte, 8)
	if _, err := io.ReadFull(x.c, h); err != nil {
		return fmt.Errorf("the display does not answer: %w", err)
	}
	s := make([]byte, 4*int(le.Uint16(h[6:])))
	if _, err := io.ReadFull(x.c, s); err != nil {
		return err
	}
	if h[0] != 1 {
		return fmt.Errorf("the display said no: %s", strings.TrimSpace(strings.TrimRight(string(s[:min(len(s), int(h[1]))]), "\x00")))
	}
	return x.setup(s, screen)
}

func (x *xconn) setup(s []byte, screen int) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the display's answer is damaged")
		}
	}()
	x.nextID = le.Uint32(s[4:])
	vendor := int(le.Uint16(s[16:]))
	x.maxLen = 4 * int(le.Uint16(s[18:]))
	screens, formats := int(s[20]), int(s[21])
	x.swap = s[22] == 1
	x.minKey, x.maxKey = s[26], s[27]
	p := s[32+pad4(vendor):]
	bits := map[byte]byte{}
	for i := 0; i < formats; i++ {
		bits[p[0]] = p[1]
		p = p[8:]
	}
	for i := 0; i < screens; i++ {
		root, rootVisual, rootDepth := le.Uint32(p), le.Uint32(p[32:]), p[38]
		rw, rh := int(le.Uint16(p[20:])), int(le.Uint16(p[22:]))
		depths := int(p[39])
		p = p[40:]
		best := -1
		for d := 0; d < depths; d++ {
			depth, n := p[0], int(le.Uint16(p[2:]))
			p = p[8:]
			for v := 0; v < n; v++ {
				id, class := le.Uint32(p), p[4]
				m := [3]uint32{le.Uint32(p[8:]), le.Uint32(p[12:]), le.Uint32(p[16:])}
				p = p[24:]
				if i != screen && !(i == 0 && screen >= screens) || class != 4 && class != 5 || bits[depth] != 32 || depth != 24 && id != rootVisual {
					continue
				}
				score := 0
				if id == rootVisual {
					score = 2
				}
				if m == [3]uint32{0xFF0000, 0xFF00, 0xFF} {
					score += 3
				}
				if score > best {
					best = score
					x.root, x.rootW, x.rootH, x.visual, x.depth, x.masks = root, rw, rh, id, depth, m
					x.cmap = 0
					if id != rootVisual || depth != rootDepth {
						x.cmap = 1 // one of its own is made with the window
					}
				}
			}
		}
	}
	if x.visual == 0 {
		return errors.New("this display does not have enough colors")
	}
	return nil
}

// reader sorts what the display sends into answers and events.
func (x *xconn) reader() {
	defer close(x.dead)
	r := bufio.NewReaderSize(x.c, 1<<16)
	for {
		b := make([]byte, 32)
		if _, err := io.ReadFull(r, b); err != nil {
			return
		}
		if b[0] == 1 || b[0]&0x7F == 35 {
			if n := le.Uint32(b[4:]); n > 0 {
				if n > 64<<20 {
					return
				}
				b = append(b, make([]byte, 4*int(n))...)
				if _, err := io.ReadFull(r, b[32:]); err != nil {
					return
				}
			}
		}
		if b[0] <= 1 {
			if b[0] == 0 && os.Getenv("NSPIRETOOLS_X11") != "" {
				fmt.Fprintf(os.Stderr, "X11 error %d, request %d.%d, %x\n", b[1], b[10], le.Uint16(b[8:]), le.Uint32(b[4:]))
			}
			select {
			case x.replies <- b:
			default: // errors nobody waits for
				select {
				case <-x.replies:
				default:
				}
				x.replies <- b
			}
			continue
		}
		x.mu.Lock()
		x.queue = append(x.queue, b)
		x.mu.Unlock()
		select {
		case x.news <- struct{}{}:
		default:
		}
	}
}

// next takes the oldest event, or nil.
func (x *xconn) next() []byte {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.queue) == 0 {
		return nil
	}
	e := x.queue[0]
	x.queue = x.queue[1:]
	return e
}

// peek looks at the oldest event without taking it.
func (x *xconn) peek() []byte {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.queue) == 0 {
		return nil
	}
	return x.queue[0]
}

// take removes and returns the first event that fits. It waits for it a while; the others stay for later.
func (x *xconn) take(wait time.Duration, fits func([]byte) bool) []byte {
	x.w.Flush()
	end := time.After(wait)
	for {
		x.mu.Lock()
		for i, e := range x.queue {
			if fits(e) {
				x.queue = append(x.queue[:i:i], x.queue[i+1:]...)
				left := len(x.queue) > 0
				x.mu.Unlock()
				if left { // the main loop has to look again
					select {
					case x.news <- struct{}{}:
					default:
					}
				}
				return e
			}
		}
		x.mu.Unlock()
		select {
		case <-x.news:
		case <-end:
			select {
			case x.news <- struct{}{}:
			default:
			}
			return nil
		case <-x.dead:
			return nil
		}
	}
}

// req sends a request: its number, the byte after that, and the rest as uint8, uint16, uint32, string or []byte.
func (x *xconn) req(op, detail byte, parts ...any) uint16 {
	n := 4
	for _, p := range parts {
		switch v := p.(type) {
		case byte:
			n++
		case uint16:
			n += 2
		case uint32:
			n += 4
		case string:
			n += len(v)
		case []byte:
			n += len(v)
		default:
			panic(fmt.Sprintf("x11: %T", p))
		}
	}
	size := pad4(n)
	var h [8]byte
	h[0], h[1] = op, detail
	if size/4 > 0xFFFF { // a big request
		le.PutUint32(h[4:], uint32(size/4+1))
		x.w.Write(h[:8])
	} else {
		le.PutUint16(h[2:], uint16(size/4))
		x.w.Write(h[:4])
	}
	for _, p := range parts {
		switch v := p.(type) {
		case byte:
			x.w.WriteByte(v)
		case uint16:
			x.w.Write(le.AppendUint16(h[:0], v))
		case uint32:
			x.w.Write(le.AppendUint32(h[:0], v))
		case string:
			x.w.WriteString(v)
		case []byte:
			x.w.Write(v)
		}
	}
	for ; n < size; n++ {
		x.w.WriteByte(0)
	}
	x.seq++
	return x.seq
}

// answer waits for the reply to a request.
func (x *xconn) answer(seq uint16) ([]byte, error) {
	x.w.Flush()
	end := time.After(20 * time.Second)
	for {
		select {
		case b := <-x.replies:
			if le.Uint16(b[2:]) != seq {
				continue
			}
			if b[0] == 0 {
				return nil, fmt.Errorf("the display refused request %d with error %d", b[10], b[1])
			}
			return b, nil
		case <-x.dead:
			return nil, errors.New("the connection to the display is gone")
		case <-end:
			return nil, errors.New("the display does not answer")
		}
	}
}

func (x *xconn) newID() uint32 { x.nextID++; return x.nextID }

func (x *xconn) extension(name string) (op byte, ok bool) {
	b, err := x.answer(x.req(98, 0, uint16(len(name)), uint16(0), name))
	return func() byte {
		if err != nil {
			return 0
		}
		return b[9]
	}(), err == nil && b[8] != 0
}

func (x *xconn) bigRequests() {
	if op, ok := x.extension("BIG-REQUESTS"); ok {
		if b, err := x.answer(x.req(op, 0)); err == nil {
			x.maxLen = int(min(le.Uint32(b[8:]), 4<<20)) * 4
		}
	}
}

func (x *xconn) atom(name string) uint32 {
	if a, ok := x.atoms[name]; ok {
		return a
	}
	b, err := x.answer(x.req(16, 0, uint16(len(name)), uint16(0), name))
	if err != nil {
		return 0
	}
	x.atoms[name] = le.Uint32(b[8:])
	return x.atoms[name]
}

func (x *xconn) setProp(win, prop, kind uint32, bits byte, data []byte) {
	x.req(18, 0, win, prop, kind, bits, byte(0), uint16(0), uint32(len(data)/int(bits/8)), data)
}

func u32s(v ...uint32) (b []byte) {
	for _, n := range v {
		b = le.AppendUint32(b, n)
	}
	return
}

// getProp reads a property, and removes it if del is set.
func (x *xconn) getProp(win, prop uint32, del bool) (kind uint32, data []byte) {
	for {
		b, err := x.answer(x.req(20, 0, win, prop, uint32(0), uint32(len(data)/4), uint32(1<<18)))
		if err != nil {
			return 0, nil
		}
		kind = le.Uint32(b[8:])
		n := int(le.Uint32(b[16:])) * int(b[1]) / 8
		data = append(data, b[32:min(len(b), 32+n)]...)
		if left := le.Uint32(b[12:]); left == 0 || n == 0 || len(data) > 64<<20 {
			break
		}
	}
	if del {
		x.req(19, 0, win, prop)
	}
	return
}

// message sends a ClientMessage with five numbers. mask is 0 to send it to the program that has the window.
func (x *xconn) message(to, about, kind, mask uint32, v ...uint32) {
	v = append(v, 0, 0, 0, 0, 0)
	e := append([]byte{33, 32, 0, 0}, u32s(about, kind, v[0], v[1], v[2], v[3], v[4])...)
	x.req(25, 0, to, mask, e)
}

/* ---- the keyboard ---- */

type keymap struct {
	min byte
	per int
	sym []uint32
}

func (x *xconn) keymap() (k keymap) {
	n := int(x.maxKey) - int(x.minKey) + 1
	b, err := x.answer(x.req(101, 0, x.minKey, byte(n), uint16(0)))
	if err != nil {
		return
	}
	k.min, k.per = x.minKey, int(b[1])
	for i := 32; i+4 <= len(b); i += 4 {
		k.sym = append(k.sym, le.Uint32(b[i:]))
	}
	return
}

func (k *keymap) at(code byte, i int) uint32 {
	if n := (int(code)-int(k.min))*k.per + i; code >= k.min && i < k.per && n < len(k.sym) {
		return k.sym[n]
	}
	return 0
}

const (
	shiftMask, lockMask, ctrlMask, altMask, numMask, level3Mask = 1, 2, 4, 8, 16, 128
)

func upper(s uint32) uint32 {
	if r := symRune(s); r != 0 {
		if u := strings.ToUpper(string(r)); u != string(r) && len([]rune(u)) == 1 {
			return runeSym([]rune(u)[0])
		}
	}
	return s
}

// symbol finds what a key means together with the keys that are held, and plain, what is printed on it.
func (k *keymap) symbol(code byte, state uint16) (sym, plain uint32) {
	g := 2 * int(state>>13&1) // the second layout
	if g > 0 && k.at(code, 2) == 0 && k.at(code, 3) == 0 {
		g = 0
	}
	plain = k.at(code, g)
	if r := symRune(plain); g == 2 && r > 127 { // shortcuts work with Greek or Russian letters, too
		plain = k.at(code, 0)
	}
	pair := g
	if state&level3Mask != 0 && k.at(code, 4+g) != 0 {
		pair = 4 + g
	}
	low, high := k.at(code, pair), k.at(code, pair+1)
	if high == 0 {
		high = upper(low)
	}
	shift := state&shiftMask != 0
	if n := k.at(code, 1); n >= 0xFF80 && n <= 0xFFBD && state&numMask != 0 { // the number pad
		if shift {
			return k.at(code, 0), plain
		}
		return n, n
	}
	if state&lockMask != 0 && upper(low) != low {
		shift = !shift
	}
	if shift {
		return high, plain
	}
	return low, plain
}

func symRune(s uint32) rune {
	switch {
	case s >= 0x20 && s <= 0x7E, s >= 0xA0 && s <= 0xFF:
		return rune(s)
	case s >= 0x1000100 && s <= 0x110FFFF:
		return rune(s - 0x1000000)
	case s == 0x20AC:
		return '€'
	case s == 0xFF80:
		return ' '
	case s >= 0xFFAA && s <= 0xFFB9: // * + , - . / and numbers of the pad
		return rune(s - 0xFF80)
	case s == 0xFFBD:
		return '='
	}
	return 0
}

func runeSym(r rune) uint32 {
	if r < 0x100 {
		return uint32(r)
	}
	return 0x1000000 + uint32(r)
}

var symKeys = map[uint32]int{
	0xFF08: keyBack, 0xFF09: keyTab, 0xFE20: keyTab, 0xFF0D: keyEnter, 0xFF8D: keyEnter, 0xFF1B: keyEsc, 0x20: keySpace,
	0xFF55: keyPageUp, 0xFF56: keyPageDown, 0xFF57: keyEnd, 0xFF50: keyHome, 0xFF51: keyLeft, 0xFF52: keyUp, 0xFF53: keyRight, 0xFF54: keyDown, 0xFFFF: keyDelete, 0xFF63: 45,
	0xFF9A: keyPageUp, 0xFF9B: keyPageDown, 0xFF9C: keyEnd, 0xFF95: keyHome, 0xFF96: keyLeft, 0xFF97: keyUp, 0xFF98: keyRight, 0xFF99: keyDown, 0xFF9F: keyDelete, 0xFF9E: 45,
	0xFFE1: 0x10, 0xFFE2: 0x10, 0xFFE3: 0x11, 0xFFE4: 0x11, 0xFFE9: 0x12, 0xFFEA: 0x12, 0xFFE5: 0x14,
	0xFFAA: 0x6A, 0xFFAB: keyNumPlus, 0xFFAC: 0x6E, 0xFFAD: keyNumMinus, 0xFFAE: 0x6E, 0xFFAF: 0x6F,
	';': 0xBA, '+': keyPlus, '=': keyPlus, ',': 0xBC, '-': keyMinus, '.': 0xBE, '/': 0xBF, '`': 0xC0, '[': 0xDB, '\\': 0xDC, ']': 0xDD, '\'': 0xDE,
}

// virtualKey gives the number that app.go knows a key by.
func (k *keymap) virtualKey(code byte, plain uint32) int {
	switch {
	case plain >= 'a' && plain <= 'z':
		return int(plain) - 32
	case plain >= 'A' && plain <= 'Z', plain >= '0' && plain <= '9':
		return int(plain)
	case plain >= 0xFFBE && plain <= 0xFFC9: // F1 to F12
		return keyF1 + int(plain-0xFFBE)
	case plain >= 0xFFB0 && plain <= 0xFFB9:
		return keyNum0 + int(plain-0xFFB0)
	}
	if s := k.at(code, 1); s >= '0' && s <= '9' { // the numbers of a French keyboard need Shift
		return int(s)
	}
	return symKeys[plain]
}

// what a dead key and the next letter make together
var accents = map[uint32]string{
	0xFE50: "`aàeèiìoòuùAÀEÈIÌOÒUÙ", 0xFE51: "´aáeéiíoóuúyýAÁEÉIÍOÓUÚYÝcćCĆnńNŃsśSŚzźZŹ", 0xFE52: "^aâeêiîoôuûAÂEÊIÎOÔUÛ",
	0xFE53: "~aãnñoõAÃNÑOÕ", 0xFE57: "¨aäeëiïoöuüyÿAÄEËIÏOÖUÜ", 0xFE58: "°aåAÅuů", 0xFE5B: "¸cçCÇsşSŞ", 0xFE5A: "ˇcčsšzžrřeěnňCČSŠZŽRŘEĚNŇ",
}

// compose joins a dead key with the character after it.
func compose(dead uint32, r rune) []rune {
	t := []rune(accents[dead])
	if len(t) == 0 {
		return []rune{r}
	}
	if r == ' ' {
		return t[:1]
	}
	for i := 1; i+1 < len(t); i += 2 {
		if t[i] == r {
			return t[i+1 : i+2]
		}
	}
	return []rune{t[0], r}
}
