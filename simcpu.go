package main

// A TI-Nspire CX II for trying out programs: the ARM processor, memory and the parts of the hardware that programs for
// Ndless use. simsys.go has the system calls. No code of TI is needed or included, because nothing of the calculator's
// own system runs here. This file is under the Mozilla Public License 1.1, like the Ndless SDK it follows.

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	simLow   = 0x11300000
	simBase  = 0x11300010
	simTop   = 0x13300000
	simSize  = simTop - simLow
	simVram  = 0xA8000000
	simVsize = 153600
	simBlit  = 0x10000100 // calls of lcd_blit end up here, 4 bytes for each kind of picture
	simExit  = 0xFFFFFFF0
	simStack = simTop - 0x1000
)

var le = binary.LittleEndian

// simStop ends a program: a crash, or something the tester does not have.
type simStop struct {
	why  string
	line int // in the source, if known
}

// simIO is what the program and the window share.
type simIO struct {
	rows    [16]atomic.Uint32 // the key matrix
	on      atomic.Bool
	pad     atomic.Uint64 // touchpad: contact<<33 | pressed<<32 | x<<16 | y
	quit    atomic.Bool
	pause   atomic.Bool
	fresh   atomic.Bool  // a picture that the window has not shown
	drawn   atomic.Int64 // when the window last drew, counted from began
	frames  atomic.Int64
	steps   atomic.Int64
	mu      sync.Mutex
	screen  [320 * 240]uint16
	out     []byte // what was printed
	box     *simBox
	wake    func()
	began   time.Time
	resting time.Duration // paused
}

type simBox struct {
	title, text string
	buttons     []string
	answer      int
}

func (io *simIO) print(b []byte) {
	io.mu.Lock()
	if io.out = append(io.out, b...); len(io.out) > 60000 {
		io.out = append([]byte("...\n"), io.out[len(io.out)-40000:]...)
	}
	io.mu.Unlock()
}

func (io *simIO) now() time.Duration { return time.Since(io.began) - io.resting }

// check is called often: it holds the program while it is paused, and ends it.
func (io *simIO) check() {
	if io.pause.Load() && !io.quit.Load() {
		t := time.Now()
		for io.pause.Load() && !io.quit.Load() {
			time.Sleep(10 * time.Millisecond)
		}
		io.resting += time.Since(t)
	}
	if io.quit.Load() {
		panic(simStop{})
	}
}

func (io *simIO) sleep(d time.Duration) {
	for d > 0 {
		io.check()
		n := min(d, 20*time.Millisecond)
		time.Sleep(n)
		d -= n
	}
	io.check()
}

func (io *simIO) shown() { // the picture is complete
	io.frames.Add(1)
	if !io.fresh.Swap(true) && io.wake != nil { // once, until the window has drawn it
		// not more than about 80 times a second, or the window would have no time for the keyboard
		if d := 12*time.Millisecond - (time.Since(io.began) - time.Duration(io.drawn.Load())); d > 0 {
			time.AfterFunc(d, io.wake)
		} else {
			io.wake()
		}
	}
}

type simMachine struct {
	r          [16]uint32
	n, z, c, v bool
	thumb      bool
	ram        []byte
	vram       []byte
	count      int64
	pc         uint32 // of the instruction that runs
	places     []simPlace
	io         *simIO

	// hardware
	lcd, lcdc  uint32
	palette    [512]byte
	drawn      bool // it has written to the screen's memory since the last picture
	lastLook   int64
	load, ctl  uint32
	due        time.Duration // of the one-shot timer
	polls      int
	clockSince time.Duration
	reads      int

	simSystem
}

func (m *simMachine) die(f string, a ...any) {
	s := simStop{why: fmt.Sprintf(f, a...)}
	if p := m.where(); p != nil {
		s.why = strings.TrimSuffix(s.why, ".") + ". It happened near " + p.String()
		if !strings.Contains(p.name, ".") {
			s.line = p.line
		}
	}
	panic(s)
}

func (m *simMachine) bad(a uint32, what string) {
	if a < 4096 {
		m.die("it %s address %d. That is usually a NULL pointer", what, a)
	}
	m.die("it %s address 0x%08X, where there is nothing. An array or pointer may have gone too far", what, a)
}

// mem gives n bytes at an address.
func (m *simMachine) mem(a uint32, n int) []byte {
	if o := a - simLow; o < simSize && int(o)+n <= simSize {
		return m.ram[o : int(o)+n]
	}
	if o := a - simVram; o < simVsize && int(o)+n <= simVsize {
		return m.vram[o : int(o)+n]
	}
	m.bad(a, "used")
	return nil
}

func (m *simMachine) load32(a uint32) uint32 {
	if o := (a &^ 3) - simLow; o < simSize {
		return bits.RotateLeft32(le.Uint32(m.ram[o:]), -int(a&3)*8)
	}
	if o := (a &^ 3) - simVram; o < simVsize {
		return le.Uint32(m.vram[o:])
	}
	if a >= 0x90000000 {
		return m.hwRead(a &^ 3)
	}
	m.bad(a, "read")
	return 0
}

func (m *simMachine) load16(a uint32) uint32 {
	a &^= 1
	if o := a - simLow; o < simSize {
		return uint32(le.Uint16(m.ram[o:]))
	}
	if o := a - simVram; o < simVsize {
		return uint32(le.Uint16(m.vram[o:]))
	}
	if a >= 0x90000000 {
		return m.hwRead(a&^3) >> (a & 2 * 8) & 0xFFFF
	}
	m.bad(a, "read")
	return 0
}

func (m *simMachine) load8(a uint32) uint32 {
	if o := a - simLow; o < simSize {
		return uint32(m.ram[o])
	}
	if o := a - simVram; o < simVsize {
		return uint32(m.vram[o])
	}
	if a >= 0x90000000 {
		return m.hwRead(a&^3) >> (a & 3 * 8) & 0xFF
	}
	m.bad(a, "read")
	return 0
}

func (m *simMachine) store32(a, v uint32) {
	a &^= 3
	if o := a - simLow; o < simSize {
		le.PutUint32(m.ram[o:], v)
		return
	}
	if o := a - simVram; o < simVsize {
		m.drawn = true
		le.PutUint32(m.vram[o:], v)
		return
	}
	if a >= 0x90000000 {
		m.hwWrite(a, v)
		return
	}
	m.bad(a, "wrote to")
}

func (m *simMachine) store16(a, v uint32) {
	a &^= 1
	if o := a - simLow; o < simSize {
		le.PutUint16(m.ram[o:], uint16(v))
		return
	}
	if o := a - simVram; o < simVsize {
		m.drawn = true
		le.PutUint16(m.vram[o:], uint16(v))
		return
	}
	if o := a - 0xC0000200; o < 512 {
		le.PutUint16(m.palette[o:], uint16(v))
		return
	}
	if a >= 0x90000000 {
		m.hwWrite(a&^3, v)
		return
	}
	m.bad(a, "wrote to")
}

func (m *simMachine) store8(a, v uint32) {
	if o := a - simLow; o < simSize {
		m.ram[o] = byte(v)
		return
	}
	if o := a - simVram; o < simVsize {
		m.drawn = true
		m.vram[o] = byte(v)
		return
	}
	if a >= 0x90000000 {
		m.hwWrite(a&^3, v)
		return
	}
	m.bad(a, "wrote to")
}

/* ---- hardware ---- */

func ticks32k(d time.Duration) uint32 { return uint32(int64(d) * 32768 / int64(time.Second)) }

func (m *simMachine) hwRead(a uint32) uint32 {
	switch {
	case a&^0x1F == 0x900E0000: // keys
		i := a & 0x1F >> 1
		return m.io.rows[i].Load() | m.io.rows[i+1].Load()<<16
	case a == 0x90140810:
		if m.io.on.Load() {
			return 0
		}
		return 0x100
	case a == 0x900B0028:
		if m.io.on.Load() {
			return 0
		}
		return 0x10
	case a == 0x900D0008:
		return m.ctl
	case a == 0x900D0000:
		return m.load
	case a == 0x900D0010: // has the time passed
		left := m.due - m.io.now()
		if left <= 0 {
			return 1
		}
		if m.polls++; m.polls < 2 {
			return 0
		}
		m.io.sleep(left)
		return 1
	case a == 0x900D0004: // counts down all the time
		m.lazy()
		return ^ticks32k(m.io.now() - m.clockSince)
	case a>>16 == 0x900C:
		m.lazy()
		return ^ticks32k(m.io.now())
	case a == 0x90090000:
		t := time.Now()
		_, zone := t.Zone()
		return uint32(t.Unix() + int64(zone)) // the calculator's clock shows local time
	case a == 0x900A0000:
		return 0x202 // a CX II
	case a == 0xC0000010:
		return m.lcd
	case a == 0xC0000018 || a == 0xC000001C:
		return m.lcdc
	case a>>9 == 0xC0000200>>9:
		return le.Uint32(m.palette[a&0x1FF:])
	}
	return 0
}

// lazy lets the computer rest when a program does nothing but look at the clock.
func (m *simMachine) lazy() {
	if m.count-m.lastLook < 3000 {
		if m.reads++; m.reads > 40 {
			m.io.sleep(500 * time.Microsecond)
		}
	} else {
		m.reads = 0
	}
	m.lastLook = m.count
}

func (m *simMachine) hwWrite(a, v uint32) {
	switch {
	case a == 0x900D0008:
		m.ctl = v
		if v&0x80 != 0 {
			m.polls, m.clockSince = 0, m.io.now()
			m.due = m.clockSince + time.Duration(m.load)*time.Second/32768
			if m.load == 0xFFFFFFFF {
				m.due = 0
			}
			if v&0x20 != 0 && m.drawn {
				m.direct()
			}
		}
	case a == 0x900D0000:
		m.load = v
	case a == 0xC0000010:
		m.lcd, m.drawn = v, true
	case a == 0xC0000018 || a == 0xC000001C:
		m.lcdc, m.drawn = v, true
	case a>>9 == 0xC0000200>>9:
		le.PutUint32(m.palette[a&0x1FF:], v)
	}
}

// direct shows what is in the memory of the screen itself.
func (m *simMachine) direct() {
	m.drawn, m.lastPic = m.lcd != simVram, time.Now()
	if m.lcd != 0 {
		m.picture(m.lcd, m.lcdc>>1&7)
	}
}

// blit is lcd_blit: a copy to the memory of the screen, turned when the buffer is on its side.
func (m *simMachine) blit(at, kind uint32) {
	size := simVsize
	switch kind {
	case 1:
		size = 38400
	case 4:
		size = 76800
	}
	in, out := m.mem(at, size), m.mem(m.lcd, size)
	if kind == 2 || kind == 6 {
		for x := range 320 {
			for y := range 240 {
				i, o := 2*(x*240+y), 2*(y*320+x)
				out[o], out[o+1] = in[i], in[i+1]
			}
		}
	} else {
		copy(out, in)
	}
	// the calculator needs a few milliseconds for this
	if d := 5*time.Millisecond - time.Since(m.lastPic); d > 0 {
		m.io.sleep(d)
	}
	m.direct()
}

// picture copies the memory of the screen to the window; mode is that of the LCD controller.
func (m *simMachine) picture(at, mode uint32) {
	size := simVsize
	switch mode {
	case 2:
		size = 38400
	case 3:
		size = 76800
	}
	b := m.mem(at, size)
	m.io.mu.Lock()
	s := &m.io.screen
	fix := func(v uint16) uint16 { return v&0x7FE0<<1 | v&31 | v>>4&0x20 } // 555 to 565
	switch mode {
	case 2: // 16 grays, two pixels in a byte
		for i, v := range b {
			for k, g := range [2]uint16{uint16(v >> 4), uint16(v & 15)} {
				s[2*i+k] = (g<<1|g>>3)<<11 | (g<<2|g>>2)<<5 | g<<1 | g>>3
			}
		}
	case 3:
		for i, v := range b {
			s[i] = fix(le.Uint16(m.palette[int(v)*2:]))
		}
	case 4:
		for i := range s {
			s[i] = fix(le.Uint16(b[2*i:]))
		}
	default:
		for i := range s {
			s[i] = le.Uint16(b[2*i:])
		}
	}
	m.io.mu.Unlock()
	m.io.shown()
}

/* ---- the processor: ARMv5TE without the parts that only an operating system uses ---- */

func (m *simMachine) jump(v uint32) {
	if m.thumb = v&1 != 0; m.thumb {
		m.r[15] = v &^ 1
	} else {
		m.r[15] = v &^ 3
	}
}

func (m *simMachine) cond(c uint32) bool {
	r := true
	switch c >> 1 {
	case 0:
		r = m.z
	case 1:
		r = m.c
	case 2:
		r = m.n
	case 3:
		r = m.v
	case 4:
		r = m.c && !m.z
	case 5:
		r = m.n == m.v
	case 6:
		r = !m.z && m.n == m.v
	}
	return r != (c&1 != 0) || c == 14
}

// shift does one of the four shifts and gives the bit that falls out.
func (m *simMachine) shift(v, kind, n uint32, now bool) (uint32, bool) {
	if n == 0 {
		if !now || kind == 0 {
			return v, m.c
		}
		if kind == 3 { // RRX
			x := v >> 1
			if m.c {
				x |= 1 << 31
			}
			return x, v&1 != 0
		}
		n = 32
	}
	switch kind {
	case 0:
		if n > 32 {
			return 0, false
		}
		return v << n, v>>(32-n)&1 != 0
	case 1:
		if n > 32 {
			return 0, false
		}
		return v >> n, v>>(n-1)&1 != 0
	case 2:
		if n >= 32 {
			return uint32(int32(v) >> 31), v>>31 != 0
		}
		return uint32(int32(v) >> n), v>>(n-1)&1 != 0
	}
	if n &= 31; n == 0 {
		return v, v>>31 != 0
	}
	return bits.RotateLeft32(v, -int(n)), v>>(n-1)&1 != 0
}

func (m *simMachine) add(a, b, carry uint32, set bool) uint32 {
	t := uint64(a) + uint64(b) + uint64(carry)
	x := uint32(t)
	if set {
		m.c, m.v = t>>32 != 0, (^(a^b)&(a^x))>>31 != 0
		m.n, m.z = x>>31 != 0, x == 0
	}
	return x
}

func (m *simMachine) nz(x uint32) { m.n, m.z = x>>31 != 0, x == 0 }

func sat(v int64) uint32 { return uint32(int32(max(-1<<31, min(1<<31-1, v)))) }

func half(v uint32, top bool) int32 {
	if top {
		return int32(v) >> 16
	}
	return int32(int16(v))
}

// run goes on until the program ends, and gives what main returned.
func (m *simMachine) run() int32 {
	r := &m.r
	for {
		if m.count++; m.count&0x3FFF == 0 {
			m.io.steps.Add(0x4000)
			m.io.check()
			if m.drawn && time.Since(m.lastPic) > 16*time.Millisecond { // programs that write to the screen themselves
				m.direct()
			}
		}
		pc := r[15]
		m.pc = pc
		o := pc - simLow
		if o >= simSize-4 {
			switch {
			case pc == simExit:
				return int32(r[0])
			case pc-simBlit < 28:
				m.blit(r[0], (pc-simBlit)/4)
				m.jump(r[14])
				continue
			}
			m.die("it jumped to address 0x%08X, where there is no program. A function pointer may be wrong, or the stack was overwritten", pc)
		}
		if m.thumb {
			m.thumbStep(uint32(le.Uint16(m.ram[o:])), pc)
			continue
		}
		op := le.Uint32(m.ram[o:])
		r[15] = pc + 8 // what instructions see when they use it
		next := pc + 4
		if cc := op >> 28; cc != 14 {
			if cc == 15 {
				if op>>25 == 0x7D { // blx to Thumb code
					r[14] = next
					m.thumb = true
					r[15] = pc + 8 + uint32(int32(op<<8)>>6) + op>>23&2
					continue
				}
				r[15] = next // preload hints
				if op&0x0D70F000 != 0x0550F000 {
					m.unknown(op)
				}
				continue
			}
			if !m.cond(cc) {
				r[15] = next
				continue
			}
		}
		switch op >> 25 & 7 {
		case 0, 1:
			if op>>25&1 == 0 && op&0x90 == 0x90 {
				m.multiplyOrHalf(op)
				r[15] = m.after(op, next)
				continue
			}
			if op&0x01900000 == 0x01000000 {
				if m.misc(op, next) {
					continue
				}
				r[15] = next
				continue
			}
			var b uint32
			c := m.c
			if op>>25&1 != 0 {
				b = op & 255
				if k := op >> 7 & 30; k != 0 {
					b = bits.RotateLeft32(b, -int(k))
					c = b>>31 != 0
				}
			} else if op&16 != 0 {
				v := r[op&15]
				if op&15 == 15 {
					v += 4
				}
				b, c = m.shift(v, op>>5&3, r[op>>8&15]&255, false)
			} else if op&0xFF0 == 0 {
				b = r[op&15]
			} else {
				b, c = m.shift(r[op&15], op>>5&3, op>>7&31, true)
			}
			a, d, s := r[op>>16&15], op>>12&15, op>>20&1 != 0
			if op>>16&15 == 15 && op&0x02000010 == 16 {
				a += 4
			}
			var x uint32
			carry := uint32(0)
			if m.c {
				carry = 1
			}
			write, logic := true, false
			switch op >> 21 & 15 {
			case 0:
				x, logic = a&b, true
			case 1:
				x, logic = a^b, true
			case 2:
				x = m.add(a, ^b, 1, s)
			case 3:
				x = m.add(b, ^a, 1, s)
			case 4:
				x = m.add(a, b, 0, s)
			case 5:
				x = m.add(a, b, carry, s)
			case 6:
				x = m.add(a, ^b, carry, s)
			case 7:
				x = m.add(b, ^a, carry, s)
			case 8:
				x, logic, write = a&b, true, false
			case 9:
				x, logic, write = a^b, true, false
			case 10:
				m.add(a, ^b, 1, true)
				write = false
			case 11:
				m.add(a, b, 0, true)
				write = false
			case 12:
				x, logic = a|b, true
			case 13:
				x, logic = b, true
			case 14:
				x, logic = a&^b, true
			default:
				x, logic = ^b, true
			}
			if logic && s {
				m.nz(x)
				m.c = c
			}
			r[15] = next
			if write {
				if d == 15 {
					m.jump(x &^ 1)
				} else {
					r[d] = x
				}
			}
		case 2, 3:
			if op>>25&1 != 0 && op&16 != 0 {
				m.unknown(op)
			}
			off := op & 4095
			if op>>25&1 != 0 {
				off, _ = m.shift(r[op&15], op>>5&3, op>>7&31, true)
			}
			n, d := op>>16&15, op>>12&15
			b := r[n]
			if op>>23&1 == 0 {
				off = -off
			}
			a := b
			if op>>24&1 != 0 {
				a += off
			}
			v := r[d]
			if d == 15 {
				v += 4
			}
			r[15] = next
			if op>>20&1 != 0 {
				if op>>22&1 != 0 {
					v = m.load8(a)
				} else {
					v = m.load32(a)
				}
			} else if op>>22&1 != 0 {
				m.store8(a, v)
			} else {
				m.store32(a, v)
			}
			if op>>24&1 == 0 {
				r[n] = b + off
			} else if op>>21&1 != 0 {
				r[n] = a
			}
			if op>>20&1 != 0 {
				if d == 15 {
					m.jump(v)
				} else {
					r[d] = v
				}
			}
		case 4:
			if op>>22&1 != 0 {
				m.unknown(op)
			}
			n := op >> 16 & 15
			b, k := r[n], uint32(bits.OnesCount16(uint16(op)))*4
			a, nb := b, b+k
			if op>>23&1 == 0 {
				a, nb = b-k, b-k
				if op>>24&1 == 0 {
					a += 4
				}
			} else if op>>24&1 != 0 {
				a += 4
			}
			if op>>20&1 == 0 {
				for i := uint32(0); i < 16; i++ {
					if op>>i&1 != 0 {
						v := r[i]
						if i == 15 {
							v += 4
						}
						m.store32(a, v)
						a += 4
					}
				}
				if op>>21&1 != 0 {
					r[n] = nb
				}
				r[15] = next
				continue
			}
			if op>>21&1 != 0 {
				r[n] = nb
			}
			r[15] = next
			for i := uint32(0); i < 15; i++ {
				if op>>i&1 != 0 {
					r[i] = m.load32(a)
					a += 4
				}
			}
			if op>>15&1 != 0 {
				m.jump(m.load32(a))
			}
		case 5:
			if op>>24&1 != 0 {
				r[14] = next
			}
			r[15] = pc + 8 + uint32(int32(op<<8)>>6)
		case 7:
			r[15] = next
			if op>>24&1 != 0 {
				m.call(op & 0xFFFFFF)
				continue
			}
			m.coprocessor(op)
		default:
			m.unknown(op)
		}
	}
}

// after gives the next address, unless the instruction itself was a jump.
func (m *simMachine) after(op, next uint32) uint32 {
	if op&0x60 != 0 && op>>12&15 == 15 && op>>20&1 != 0 {
		return m.r[15]
	}
	return next
}

func (m *simMachine) coprocessor(op uint32) {
	if op&0x0FFF0FFF == 0x0E070F90 { // wait for an interrupt
		if m.drawn {
			m.direct()
		}
		left := m.due - m.io.now()
		if left <= 0 || left > 10*time.Millisecond || m.ctl&0x80 == 0 {
			left = 10 * time.Millisecond
		}
		m.io.sleep(left)
		return
	}
	if op&0x0F000010 == 0x0E000010 { // caches and the like
		if op>>20&1 != 0 {
			if op>>12&15 == 15 {
				m.z = true
			} else {
				m.r[op>>12&15] = 0
			}
		}
		return
	}
	m.unknown(op)
}

func (m *simMachine) unknown(op uint32) {
	m.die("it reached something that is not an instruction the tester knows (%08X). The program may have overwritten itself", op)
}

func (m *simMachine) misc(op, next uint32) bool {
	r := &m.r
	switch {
	case op&0x0FFFFFF0 == 0x012FFF10: // bx
		m.jump(r[op&15])
		return true
	case op&0x0FFFFFF0 == 0x012FFF30: // blx
		t := r[op&15]
		r[14] = next
		m.jump(t)
		return true
	case op&0x0FFF0FF0 == 0x016F0F10:
		r[op>>12&15] = uint32(bits.LeadingZeros32(r[op&15]))
	case op&0x0FBF0FFF == 0x010F0000: // mrs
		v := uint32(0x13)
		for i, f := range [4]bool{m.v, m.c, m.z, m.n} {
			if f {
				v |= 1 << (28 + i)
			}
		}
		r[op>>12&15] = v
	case op&0x0DB0F000 == 0x0120F000: // msr
		if op>>19&1 != 0 && op>>22&1 == 0 {
			v := r[op&15]
			if op>>25&1 != 0 {
				v = bits.RotateLeft32(op&255, -int(op>>7&30))
			}
			m.n, m.z, m.c, m.v = v>>31 != 0, v>>30&1 != 0, v>>29&1 != 0, v>>28&1 != 0
		}
	case op&0x0F900FF0 == 0x01000050: // saturating
		a, b := int64(int32(r[op&15])), int64(int32(r[op>>16&15]))
		if op>>22&1 != 0 {
			b = int64(int32(sat(2 * b)))
		}
		if op>>21&1 != 0 {
			b = -b
		}
		r[op>>12&15] = sat(a + b)
	case op&0x0F900090 == 0x01000080 && op>>25&1 == 0:
		d, n, x := op>>16&15, op>>12&15, r[op&15]
		y := half(r[op>>8&15], op>>6&1 != 0)
		switch op >> 21 & 3 {
		case 0:
			r[d] = uint32(half(x, op>>5&1 != 0)*y) + r[n]
		case 1:
			v := uint32(int64(int32(x)) * int64(y) >> 16)
			if op>>5&1 == 0 {
				v += r[n]
			}
			r[d] = v
		case 2:
			v := int64(uint64(r[d])<<32|uint64(r[n])) + int64(half(x, op>>5&1 != 0)*y)
			r[n], r[d] = uint32(v), uint32(v>>32)
		default:
			r[d] = uint32(half(x, op>>5&1 != 0) * y)
		}
	case op&0x0FF000F0 == 0x01200070:
		m.die("it stopped itself with a breakpoint")
	default:
		m.unknown(op)
	}
	return false
}

func (m *simMachine) multiplyOrHalf(op uint32) {
	r := &m.r
	if op&0x60 == 0 {
		d, n, a, b, s := op>>16&15, op>>12&15, r[op&15], r[op>>8&15], op>>20&1 != 0
		switch op >> 21 & 15 {
		case 0, 1:
			x := a * b
			if op>>21&1 != 0 {
				x += r[n]
			}
			if r[d] = x; s {
				m.nz(x)
			}
		case 4, 5, 6, 7:
			v := uint64(a) * uint64(b)
			if op>>22&1 != 0 {
				v = uint64(int64(int32(a)) * int64(int32(b)))
			}
			if op>>21&1 != 0 {
				v += uint64(r[d])<<32 | uint64(r[n])
			}
			r[n], r[d] = uint32(v), uint32(v>>32)
			if s {
				m.n, m.z = v>>63 != 0, v == 0
			}
		case 8: // swp
			at := r[d]
			v := m.load32(at)
			m.store32(at, a)
			r[n] = v
		case 10:
			at := r[d]
			v := m.load8(at)
			m.store8(at, a)
			r[n] = v
		default:
			m.unknown(op)
		}
		return
	}
	n, d := op>>16&15, op>>12&15
	off := r[op&15]
	if op>>22&1 != 0 {
		off = op>>4&0xF0 | op&15
	}
	if op>>23&1 == 0 {
		off = -off
	}
	b := r[n]
	a := b
	if op>>24&1 != 0 {
		a += off
	}
	back := func() {
		if op>>24&1 == 0 {
			r[n] = b + off
		} else if op>>21&1 != 0 {
			r[n] = a
		}
	}
	switch h := op >> 5 & 3; {
	case op>>20&1 != 0:
		var v uint32
		switch h {
		case 1:
			v = m.load16(a)
		case 2:
			v = uint32(int32(int8(m.load8(a))))
		default:
			v = uint32(int32(int16(m.load16(a))))
		}
		back()
		r[d] = v
	case h == 1:
		m.store16(a, r[d])
		back()
	case d&1 != 0:
		m.unknown(op)
	case h == 2:
		x, y := m.load32(a), m.load32(a+4)
		back()
		r[d], r[d+1] = x, y
	default:
		m.store32(a, r[d])
		m.store32(a+4, r[d+1])
		back()
	}
}

func (m *simMachine) thumbStep(op, pc uint32) {
	r := &m.r
	r[15] = pc + 4
	next := pc + 2
	d, s := op&7, op>>3&7
	switch op >> 12 {
	case 0, 1:
		if op>>11 == 3 {
			b := r[op>>6&7]
			if op>>10&1 != 0 {
				b = op >> 6 & 7
			}
			if op>>9&1 != 0 {
				r[d] = m.add(r[s], ^b, 1, true)
			} else {
				r[d] = m.add(r[s], b, 0, true)
			}
			break
		}
		var c bool
		r[d], c = m.shift(r[s], op>>11&3, op>>6&31, true)
		m.c = c
		m.nz(r[d])
	case 2, 3:
		d, v := op>>8&7, op&255
		switch op >> 11 & 3 {
		case 0:
			r[d] = v
			m.nz(v)
		case 1:
			m.add(r[d], ^v, 1, true)
		case 2:
			r[d] = m.add(r[d], v, 0, true)
		default:
			r[d] = m.add(r[d], ^v, 1, true)
		}
	case 4:
		if op>>11 == 9 {
			r[op>>8&7] = m.load32((pc+4)&^3 + op&255*4)
			break
		}
		if op>>10 == 0x11 {
			d, s := op&7|op>>4&8, op>>3&15
			switch op >> 8 & 3 {
			case 0:
				v := r[d] + r[s]
				if d == 15 {
					r[15] = v &^ 1
					return
				}
				r[d] = v
			case 1:
				m.add(r[d], ^r[s], 1, true)
			case 2:
				if d == 15 {
					r[15] = r[s] &^ 1
					return
				}
				r[d] = r[s]
			default:
				t := r[s]
				if op>>7&1 != 0 {
					r[14] = next | 1
				}
				m.jump(t)
				return
			}
			break
		}
		a, b := r[d], r[s]
		carry := uint32(0)
		if m.c {
			carry = 1
		}
		var x uint32
		c := m.c
		switch op >> 6 & 15 {
		case 0:
			x = a & b
		case 1:
			x = a ^ b
		case 2:
			x, c = m.shift(a, 0, b&255, false)
		case 3:
			x, c = m.shift(a, 1, b&255, false)
		case 4:
			x, c = m.shift(a, 2, b&255, false)
		case 5:
			r[d] = m.add(a, b, carry, true)
			r[15] = next
			return
		case 6:
			r[d] = m.add(a, ^b, carry, true)
			r[15] = next
			return
		case 7:
			x, c = m.shift(a, 3, b&255, false)
		case 8:
			m.nz(a & b)
			r[15] = next
			return
		case 9:
			r[d] = m.add(0, ^b, 1, true)
			r[15] = next
			return
		case 10:
			m.add(a, ^b, 1, true)
			r[15] = next
			return
		case 11:
			m.add(a, b, 0, true)
			r[15] = next
			return
		case 12:
			x = a | b
		case 13:
			x = a * b
		case 14:
			x = a &^ b
		default:
			x = ^b
		}
		r[d], m.c = x, c
		m.nz(x)
	case 5:
		a := r[s] + r[op>>6&7]
		switch op >> 9 & 7 {
		case 0:
			m.store32(a, r[d])
		case 1:
			m.store16(a, r[d])
		case 2:
			m.store8(a, r[d])
		case 3:
			r[d] = uint32(int32(int8(m.load8(a))))
		case 4:
			r[d] = m.load32(a)
		case 5:
			r[d] = m.load16(a)
		case 6:
			r[d] = m.load8(a)
		default:
			r[d] = uint32(int32(int16(m.load16(a))))
		}
	case 6:
		if a := r[s] + op>>6&31*4; op>>11&1 != 0 {
			r[d] = m.load32(a)
		} else {
			m.store32(a, r[d])
		}
	case 7:
		if a := r[s] + op>>6&31; op>>11&1 != 0 {
			r[d] = m.load8(a)
		} else {
			m.store8(a, r[d])
		}
	case 8:
		if a := r[s] + op>>6&31*2; op>>11&1 != 0 {
			r[d] = m.load16(a)
		} else {
			m.store16(a, r[d])
		}
	case 9:
		if a := r[13] + op&255*4; op>>11&1 != 0 {
			r[op>>8&7] = m.load32(a)
		} else {
			m.store32(a, r[op>>8&7])
		}
	case 10:
		if op>>11&1 != 0 {
			r[op>>8&7] = r[13] + op&255*4
		} else {
			r[op>>8&7] = (pc+4)&^3 + op&255*4
		}
	case 11:
		switch {
		case op>>8 == 0xB0:
			if v := op & 127 * 4; op>>7&1 != 0 {
				r[13] -= v
			} else {
				r[13] += v
			}
		case op&0xFE00 == 0xB400: // push
			a := r[13] - uint32(bits.OnesCount16(uint16(op&0x1FF)))*4
			r[13] = a
			for i := uint32(0); i < 8; i++ {
				if op>>i&1 != 0 {
					m.store32(a, r[i])
					a += 4
				}
			}
			if op>>8&1 != 0 {
				m.store32(a, r[14])
			}
		case op&0xFE00 == 0xBC00:
			a := r[13]
			for i := uint32(0); i < 8; i++ {
				if op>>i&1 != 0 {
					r[i] = m.load32(a)
					a += 4
				}
			}
			if op>>8&1 != 0 {
				r[13] = a + 4
				m.jump(m.load32(a))
				return
			}
			r[13] = a
		case op>>8 == 0xBE:
			m.die("it stopped itself with a breakpoint")
		default:
			m.unknown(op)
		}
	case 12:
		n := op >> 8 & 7
		a := r[n]
		load := op>>11&1 != 0
		for i := uint32(0); i < 8; i++ {
			if op>>i&1 != 0 {
				if load {
					r[i] = m.load32(a)
				} else {
					m.store32(a, r[i])
				}
				a += 4
			}
		}
		if !load || op>>n&1 == 0 {
			r[n] = a
		}
	case 13:
		cc := op >> 8 & 15
		if cc == 15 {
			r[15] = next
			m.call(op & 255)
			return
		}
		if cc == 14 {
			m.unknown(op)
		}
		if m.cond(cc) {
			r[15] = pc + 4 + uint32(int32(int8(op)))*2
			return
		}
	case 14:
		if op>>11&1 != 0 { // second half of blx
			t := (r[14] + op&0x7FF*2) &^ 3
			r[14] = next | 1
			m.jump(t)
			return
		}
		r[15] = pc + 4 + uint32(int32(op<<21)>>20)
		return
	default:
		if op>>11&1 == 0 {
			r[14] = pc + 4 + uint32(int32(op<<21)>>9)
		} else {
			t := r[14] + op&0x7FF*2
			r[14] = next | 1
			r[15] = t &^ 1
			return
		}
	}
	r[15] = next
}
