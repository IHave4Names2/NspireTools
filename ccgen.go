package main

// The C compiler, part 3: ARM code for the calculator's ARM926 processor, and the finished program.

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math/bits"
	"sort"
	"strconv"
	"strings"
)

//go:embed runner/clib.bin
var clibBin []byte

//go:embed runner/clib.sym
var clibSym string

const (
	r0, r1, r2, r3 = 0, 1, 2, 3
	fp, ip, sp, lr = 11, 12, 13, 14
	al             = 14
)

// data processing operations
const (
	oAND, oEOR, oSUB, oRSB, oADD = 0, 1, 2, 3, 4
	oCMP, oORR, oMOV, oBIC, oMVN = 10, 12, 13, 14, 15
)

type literal struct {
	val uint32
	sym *csym
	use []int
}

type fix struct{ at, label int }

type gen struct {
	c      *cc
	code   []uint32
	labels []int // word position of each label
	fixes  []fix
	pool   []literal
	calls  []struct {
		at  int
		sym *csym
	}
	addrs []struct { // words that hold an address
		at  int
		sym *csym
		add uint32
	}
	first   int // position of the oldest use of the pool
	wall    int // a label is here: the instruction before it is off limits
	depth   int // words pushed in this function
	ret     int
	brk     []int
	cont    []int
	named   map[string]int
	opAddr  []opTarget
	freeze  bool
	lib     map[string]int
	libSize int
	lines   []simPlace // for the tester
	in      string
}

type opTarget struct{ depth, off int }

func (g *gen) emit(w uint32) {
	if len(g.pool) > 0 && !g.freeze && len(g.code)-g.first > 900 {
		g.flush(true)
	}
	g.code = append(g.code, w)
}
func (g *gen) flush(jump bool) {
	if len(g.pool) == 0 {
		return
	}
	p := g.pool
	g.pool = nil
	if jump {
		g.code = append(g.code, uint32(al)<<28|5<<25|uint32(len(p)-1)&0xFFFFFF)
	}
	for _, l := range p {
		at := len(g.code)
		for _, u := range l.use {
			g.code[u] |= uint32((at - u - 2) * 4)
		}
		if l.sym != nil {
			g.addrs = append(g.addrs, struct {
				at  int
				sym *csym
				add uint32
			}{at, l.sym, l.val})
		}
		g.code = append(g.code, l.val)
	}
	g.wall = len(g.code)
}
func (g *gen) room(n int) { // the next n instructions stay together
	if len(g.pool) > 0 && len(g.code)+n-g.first > 900 {
		g.flush(true)
	}
}
func (g *gen) lit(rd int, v uint32, s *csym) {
	g.room(2)
	if len(g.pool) == 0 {
		g.first = len(g.code)
	}
	at := len(g.code)
	g.code = append(g.code, uint32(al)<<28|0x059F0000|uint32(rd)<<12)
	for i := range g.pool {
		if g.pool[i].val == v && g.pool[i].sym == s {
			g.pool[i].use = append(g.pool[i].use, at)
			return
		}
	}
	g.pool = append(g.pool, literal{v, s, []int{at}})
}

func (g *gen) label() int { g.labels = append(g.labels, -1); return len(g.labels) - 1 }
func (g *gen) bind(l int) { g.labels[l] = len(g.code); g.wall = len(g.code) }
func (g *gen) branch(cond uint32, l int) {
	g.emit(cond<<28 | 5<<25)
	g.fixes = append(g.fixes, fix{len(g.code) - 1, l})
}

// immediate operands are 8 bits turned by an even amount
func enc(v uint32) (uint32, bool) {
	for r := 0; r < 32; r += 2 {
		if x := bits.RotateLeft32(v, r); x < 256 {
			return 1<<25 | uint32(r/2)<<8 | x, true
		}
	}
	return 0, false
}
func (g *gen) dp(op, rd, rn int, op2 uint32) {
	s := uint32(0)
	if op == oCMP {
		s = 1 << 20
	}
	g.emit(uint32(al)<<28 | uint32(op)<<21 | s | uint32(rn)<<16 | uint32(rd)<<12 | op2)
}
func lsl(r, n int) uint32 { return uint32(r) | uint32(n)<<7 }
func lsr(r, n int) uint32 { return uint32(r) | uint32(n&31)<<7 | 1<<5 }
func asr(r, n int) uint32 { return uint32(r) | uint32(n&31)<<7 | 2<<5 }

func (g *gen) mov(rd, rm int) {
	if rd != rm {
		g.dp(oMOV, rd, 0, uint32(rm))
	}
}
func (g *gen) imm(rd int, v uint32) {
	if e, ok := enc(v); ok {
		g.dp(oMOV, rd, 0, e)
	} else if e, ok := enc(^v); ok {
		g.dp(oMVN, rd, 0, e)
	} else {
		g.lit(rd, v, nil)
	}
}
func (g *gen) addImm(rd, rn int, v int) {
	op, u := oADD, uint32(v)
	if v < 0 {
		op, u = oSUB, uint32(-v)
	}
	if u == 0 {
		g.mov(rd, rn)
		return
	}
	for u != 0 {
		k := bits.TrailingZeros32(u) &^ 1
		part := u & (255 << k)
		e, _ := enc(part)
		g.dp(op, rd, rn, e)
		rn = rd
		u &^= part
	}
}

func (g *gen) push(r int) { g.emit(0xE52D0004 | uint32(r)<<12); g.depth++ }
func (g *gen) pop(r int)  { g.emit(0xE49D0004 | uint32(r)<<12); g.depth-- }

func (g *gen) bl(s *csym) {
	g.emit(0xEB000000)
	g.calls = append(g.calls, struct {
		at  int
		sym *csym
	}{len(g.code) - 1, s})
}
func (g *gen) helper(name string) { // r0 and r1 in, r0 out
	odd := g.depth&1 == 1
	if odd {
		g.addImm(sp, sp, -4)
	}
	g.bl(&csym{k: sFunc, name: name, lib: true})
	if odd {
		g.addImm(sp, sp, 4)
	}
}

// load and store move a value of type t between memory and a register; ip may be used up.
func (g *gen) move(load bool, t *ctype, r, base, off int) {
	small := t.size == 2 || t.size == 1 && load && !t.uns
	limit := 4095
	if small {
		limit = 255
	}
	if off > limit || off < -limit {
		g.addImm(ip, base, off)
		base, off = ip, 0
	}
	u := uint32(1 << 23)
	if off < 0 {
		u, off = 0, -off
	}
	w := uint32(al)<<28 | 1<<24 | u | uint32(base)<<16 | uint32(r)<<12
	if load {
		w |= 1 << 20
	}
	if small {
		w |= 1<<22 | uint32(off&0xF0)<<4 | uint32(off&15) | 0x90
		switch {
		case t.size == 1:
			w |= 0x40
		case load && !t.uns:
			w |= 0x60
		default:
			w |= 0x20
		}
	} else {
		w |= 1<<26 | uint32(off)
		if t.size == 1 {
			w |= 1 << 22
		}
	}
	g.emit(w)
}

func (g *gen) extend(t *ctype, rd, rm int) {
	switch {
	case t.size == 1 && t.uns:
		g.dp(oAND, rd, rm, 1<<25|255)
	case t.size == 1 || t.size == 2:
		n := 32 - 8*t.size
		g.dp(oMOV, rd, 0, lsl(rm, n))
		if t.uns {
			g.dp(oMOV, rd, 0, lsr(rd, n))
		} else {
			g.dp(oMOV, rd, 0, asr(rd, n))
		}
	}
}

func noCast(n *node) bool { // a conversion that needs no code
	f, t := n.a.t, n.t
	return t.k != kFloat && f.k != kFloat && (t.size == 4 || t.size > f.size && (f.uns || !t.uns))
}

func constOp(n *node) (uint32, bool) { // op2 for the right side when it is a fitting constant
	if n.op == "num" {
		return enc(n.v)
	}
	return 0, false
}

// simple expressions can be loaded into any one register without touching the others (except ip).
func (g *gen) simple(n *node) bool {
	switch n.op {
	case "num", "fnum", "lea", "str", "fn", "var", "tmp":
		return true
	case "deref":
		return g.simple(n.a)
	case "cast":
		return n.t.k != kVoid && n.t.k != kFloat && n.a.t.k != kFloat && g.simple(n.a)
	case "+", "-", "&", "|", "^":
		if n.t.k == kFloat || !g.simple(n.a) {
			return false
		}
		if n.op == "+" && n.b.op == "num" {
			return true
		}
		if n.b.op == "var" && n.b.sym.reg != 0 {
			return true
		}
		_, ok := constOp(n.b)
		return ok
	case "<<", ">>":
		return n.b.op == "num" && g.simple(n.a)
	}
	return false
}

var aluOps = map[string]int{"+": oADD, "-": oSUB, "&": oAND, "|": oORR, "^": oEOR}

func (g *gen) shift(op string, uns bool, rm int, k uint32) uint32 {
	k &= 31
	switch {
	case k == 0:
		return uint32(rm)
	case op == "<<":
		return lsl(rm, int(k))
	case uns:
		return lsr(rm, int(k))
	}
	return asr(rm, int(k))
}

func (g *gen) loadS(n *node, rd int) {
	switch n.op {
	case "num", "fnum":
		g.imm(rd, n.v)
	case "lea", "str", "fn":
		if n.sym.k == sVar && !n.sym.global {
			g.addImm(rd, fp, int(int32(n.v))-n.sym.off)
		} else {
			g.lit(rd, n.v, n.sym)
		}
	case "var":
		if n.sym.reg != 0 {
			g.mov(rd, n.sym.reg)
			return
		}
		b, o := g.place(n, rd)
		g.move(true, n.t, rd, b, o)
	case "tmp":
		t := g.opAddr[len(g.opAddr)-1]
		g.emit(0xE59D0000 | uint32(rd)<<12 | uint32((g.depth-t.depth)*4))
		g.move(true, n.t, rd, rd, t.off)
	case "deref":
		b, o := g.place(n, rd)
		g.move(true, n.t, rd, b, o)
	case "cast":
		r := g.regOf(n.a)
		if r < 0 {
			g.loadS(n.a, rd)
			r = rd
		}
		if noCast(n) {
			g.mov(rd, r)
		} else {
			g.extend(n.t, rd, r)
		}
	default:
		r := g.regOf(n.a)
		if r < 0 {
			g.loadS(n.a, rd)
			r = rd
		}
		if n.op == "<<" || n.op == ">>" {
			g.dp(oMOV, rd, 0, g.shift(n.op, n.uns, r, n.b.v))
		} else if n.b.op == "var" {
			g.dp(aluOps[n.op], rd, r, uint32(n.b.sym.reg))
		} else if n.op == "+" {
			g.addImm(rd, r, int(int32(n.b.v)))
		} else {
			e, _ := constOp(n.b)
			g.dp(aluOps[n.op], rd, r, e)
		}
	}
}

// regOf gives the register a variable lives in, or -1.
func (g *gen) regOf(n *node) int {
	for n.op == "cast" && n.t.k != kVoid && noCast(n) {
		n = n.a
	}
	if n.op == "var" && n.sym.reg != 0 {
		return n.sym.reg
	}
	return -1
}

// reach reports whether place needs only one spare register.
func (g *gen) reach(n *node) bool { return n.op == "var" || g.simple(n.a) }

// place finds base and offset of something in memory. Code for anything complicated goes through r0.
func (g *gen) place(n *node, rd int) (base, off int) {
	if n.op == "var" {
		if n.sym.global {
			g.lit(rd, 0, n.sym)
			return rd, 0
		}
		return fp, -n.sym.off
	}
	p := n.a
	if p.op == "+" && p.b.op == "num" && p.t.k != kFloat {
		if o := int(int32(p.b.v)); o > -4000 && o < 4000 {
			off, p = o, p.a
		}
	}
	if (p.op == "lea") && !p.sym.global && p.sym.k == sVar {
		return fp, off + int(int32(p.v)) - p.sym.off
	}
	if r := g.regOf(p); r >= 0 {
		return r, off
	}
	if g.simple(p) {
		g.loadS(p, rd)
		return rd, off
	}
	g.expr(p)
	return r0, off
}

// src leaves the value in r0 or names the register that already has it.
func (g *gen) src(n *node) int {
	if r := g.regOf(n); r >= 0 {
		return r
	}
	g.expr(n)
	return r0
}

// pair evaluates two operands into registers.
func (g *gen) pair(a, b *node, forceB bool) (ra int, op2 uint32) {
	if g.simple(b) {
		ra = g.src(a)
		if !forceB {
			if e, ok := constOp(b); ok {
				return ra, e
			}
		}
		if r := g.regOf(b); r >= 0 {
			return ra, uint32(r)
		}
		g.loadS(b, r1)
		return ra, r1
	}
	if g.simple(a) {
		g.expr(b)
		g.mov(r1, r0)
		if r := g.regOf(a); r >= 0 {
			return r, r1
		}
		g.loadS(a, r0)
		return r0, r1
	}
	g.expr(a)
	g.push(r0)
	g.expr(b)
	g.mov(r1, r0)
	g.pop(r0)
	return r0, r1
}

func (g *gen) two(a, b *node) { // exactly r0 and r1
	ra, rb := g.pair(a, b, true)
	g.mov(r1, int(rb))
	g.mov(r0, ra)
}

var condCodes = map[string][2]uint32{"==": {0, 0}, "!=": {1, 1}, "<": {11, 3}, ">=": {10, 2}, ">": {12, 8}, "<=": {13, 9}} // signed, unsigned

func (g *gen) compare(n *node) uint32 {
	cc := condCodes[n.op]
	if n.a.t.k == kFloat {
		g.two(n.a, n.b)
		g.helper("__fcmp")
		g.dp(oCMP, 0, r0, 1<<25)
		return cc[0]
	}
	if n.b.op == "num" {
		if _, ok := enc(n.b.v); !ok {
			if e, ok := enc(-n.b.v); ok && n.b.v != 0 { // cmn
				g.emit(0xE1700000 | uint32(g.src(n.a))<<16 | e)
				if n.uns {
					return cc[1]
				}
				return cc[0]
			}
		}
	}
	ra, b := g.pair(n.a, n.b, false)
	g.dp(oCMP, 0, ra, b)
	if n.uns {
		return cc[1]
	}
	return cc[0]
}

// jump goes to the label when the condition is as wanted.
func (g *gen) jump(n *node, l int, want bool) {
	switch n.op {
	case "num":
		if (n.v != 0) == want {
			g.branch(al, l)
		}
		return
	case "!":
		g.jump(n.a, l, !want)
		return
	case "&&", "||":
		if (n.op == "&&") == want {
			skip := g.label()
			g.jump(n.a, skip, !want)
			g.jump(n.b, l, want)
			g.bind(skip)
		} else {
			g.jump(n.a, l, want)
			g.jump(n.b, l, want)
		}
		return
	case "==", "!=", "<", ">", "<=", ">=":
		cond := g.compare(n)
		if !want {
			cond ^= 1
		}
		g.branch(cond, l)
		return
	case ",":
		g.effect(n.a)
		g.jump(n.b, l, want)
		return
	}
	r := g.src(n)
	if n.t.k == kFloat {
		g.emit(0xE1B00080 | uint32(r)) // movs r0, r, lsl #1
	} else {
		g.dp(oCMP, 0, r, 1<<25)
	}
	if want {
		g.branch(1, l)
	} else {
		g.branch(0, l)
	}
}

func (g *gen) divide(n *node) {
	k := n.b.v
	if n.b.op == "num" && k&(k-1) == 0 && int32(k) > 0 {
		s := bits.TrailingZeros32(k)
		r := g.src(n.a)
		if s == 0 {
			if n.op == "%" {
				g.imm(r0, 0)
			} else {
				g.mov(r0, r)
			}
			return
		}
		if n.op == "/" {
			if n.uns {
				g.dp(oMOV, r0, 0, lsr(r, s))
				return
			}
			g.dp(oMOV, r1, 0, asr(r, 31))
			g.dp(oADD, r1, r, lsr(r1, 32-s))
			g.dp(oMOV, r0, 0, asr(r1, s))
			return
		}
		if n.uns {
			g.dp(oMOV, r0, 0, lsl(r, 32-s))
			g.dp(oMOV, r0, 0, lsr(r0, 32-s))
			return
		}
		g.dp(oMOV, r1, 0, asr(r, 31))
		g.dp(oADD, r2, r, lsr(r1, 32-s))
		g.dp(oMOV, r2, 0, lsr(r2, s))
		g.dp(oSUB, r0, r, lsl(r2, s))
		return
	}
	g.two(n.a, n.b)
	name := map[string]string{"/": "div", "%": "mod"}[n.op]
	if n.uns {
		g.helper("__u" + name)
	} else {
		g.helper("__s" + name)
	}
}

func (g *gen) address(n *node, rd int) { // of something in memory, exactly in rd; complicated ones only in r0
	b, o := g.place(n, rd)
	g.addImm(rd, b, o)
}

func (g *gen) structCopy(n *node) {
	var from *node
	r := n.b
	for r.op == "," {
		g.effect(r.a)
		r = r.b
	}
	if r.op == "=" {
		g.structCopy(r)
		from = r.a
	} else {
		from = r
	}
	if !lvalue(from) {
		panic(ccErr{n.line, "this struct cannot be copied like this"})
	}
	a, b := g.c.addrOf(n.a), g.c.addrOf(from)
	g.call(g.c.libCall("memcpy", a, b, numNode(uint32(n.t.size))))
}

// effect evaluates an expression whose value nobody needs.
func (g *gen) effect(n *node) {
	switch n.op {
	case "num", "fnum", "var", "lea", "str", "fn":
		return
	case "post":
		if r := g.regOf(n.a); r >= 0 {
			g.addImm(r, r, int(int32(n.v)))
			if n.a.t.size < 4 {
				g.extend(n.a.t, r, r)
			}
			return
		}
	case "=":
		if r := n.a.sym; n.a.op == "var" && r.reg != 0 {
			g.toReg(n.b, r.reg)
			return
		}
	case ",":
		g.effect(n.a)
		g.effect(n.b)
		return
	case "cast":
		g.effect(n.a)
		return
	case "&&", "||":
		l := g.label()
		g.jump(n.a, l, n.op == "||")
		g.effect(n.b)
		g.bind(l)
		return
	case "?":
		l, e := g.label(), g.label()
		g.jump(n.c, l, false)
		g.effect(n.a)
		g.branch(al, e)
		g.bind(l)
		g.effect(n.b)
		g.bind(e)
		return
	}
	g.expr(n)
}

// toReg puts a value into a variable's register.
func (g *gen) toReg(n *node, rd int) {
	if g.simple(n) {
		g.loadS(n, rd)
		return
	}
	g.expr(n)
	// let the last instruction write there directly
	if at := len(g.code) - 1; at >= g.wall && at >= 0 {
		w := g.code[at]
		dest := w >> 12 & 15
		plain := w>>28 == al && (w>>25&7 == 1 || w>>25&7 == 0 && w&0x90 != 0x90) && w>>23&3 != 2 // data processing, not a comparison
		load := w>>28 == al && w>>26&3 == 1 && w>>20&1 == 1 && w>>24&1 == 1 && w>>21&1 == 0
		if dest == r0 && (plain || load) {
			g.code[at] = w&^(15<<12) | uint32(rd)<<12
			return
		}
	}
	g.mov(rd, r0)
}

func (g *gen) expr(n *node) { // value in r0
	if n.t.k != kStruct && g.simple(n) {
		g.loadS(n, r0)
		return
	}
	switch n.op {
	case "deref", "var":
		b, o := g.place(n, r0)
		g.move(true, n.t, r0, b, o)
	case "=":
		g.store(n)
	case "op=":
		b, o := g.place(n.a, r0)
		g.push(b)
		g.opAddr = append(g.opAddr, opTarget{g.depth, o})
		g.expr(n.b)
		g.opAddr = g.opAddr[:len(g.opAddr)-1]
		g.pop(r1)
		g.move(false, n.a.t, r0, r1, o)
	case "post":
		if r := g.regOf(n.a); r >= 0 {
			g.mov(r0, r)
			g.addImm(r, r, int(int32(n.v)))
			if n.a.t.size < 4 {
				g.extend(n.a.t, r, r)
			}
			return
		}
		b, o := g.place(n.a, r0)
		if b == r0 {
			g.mov(r1, r0)
			b = r1
		}
		g.move(true, n.a.t, r0, b, o)
		g.addImm(r2, r0, int(int32(n.v)))
		g.move(false, n.a.t, r2, b, o)
	case ",":
		g.effect(n.a)
		if n.b.t.k == kVoid || n.b.t.k == kStruct {
			g.effect(n.b)
		} else {
			g.expr(n.b)
		}
	case "?":
		l, e := g.label(), g.label()
		g.jump(n.c, l, false)
		if n.t.k == kVoid {
			g.effect(n.a)
		} else {
			g.expr(n.a)
		}
		g.branch(al, e)
		g.bind(l)
		if n.t.k == kVoid {
			g.effect(n.b)
		} else {
			g.expr(n.b)
		}
		g.bind(e)
	case "&&", "||":
		l, e := g.label(), g.label()
		g.jump(n, l, true)
		g.imm(r0, 0)
		g.branch(al, e)
		g.bind(l)
		g.imm(r0, 1)
		g.bind(e)
	case "!":
		if n.a.t.k == kFloat || n.a.op == "&&" || n.a.op == "||" {
			l := g.label()
			g.jumpBool(n.a, l)
			break
		}
		if _, isCmp := condCodes[n.a.op]; isCmp {
			g.setCond(g.compare(n.a) ^ 1)
			break
		}
		g.dp(oCMP, 0, g.src(n.a), 1<<25)
		g.setCond(0)
	case "==", "!=", "<", ">", "<=", ">=":
		g.setCond(g.compare(n))
	case "neg":
		if n.t.k == kFloat {
			g.dp(oEOR, r0, g.src(n.a), 1<<25|1<<8|2) // 0x80000000 is 2 turned by 2
		} else {
			g.dp(oRSB, r0, g.src(n.a), 1<<25)
		}
	case "~":
		g.dp(oMVN, r0, 0, uint32(g.src(n.a)))
	case "cast":
		f, t := n.a.t, n.t
		switch {
		case t.k == kVoid:
			g.effect(n.a)
		case t.k == kFloat && f.k != kFloat:
			g.mov(r0, g.src(n.a))
			if f.uns {
				g.helper("__utof")
			} else {
				g.helper("__itof")
			}
		case f.k == kFloat && t.k != kFloat:
			g.mov(r0, g.src(n.a))
			g.helper("__ftoi")
			g.extend(t, r0, r0)
		case noCast(n) || f.k == kFloat:
			g.mov(r0, g.src(n.a))
		default:
			g.extend(t, r0, g.src(n.a))
		}
	case "call":
		g.call(n)
	case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>":
		g.arith(n)
	default:
		panic(ccErr{n.line, "this cannot be compiled (" + n.op + ")"})
	}
}

func (g *gen) jumpBool(n *node, no int) { // r0 = !n
	e := g.label()
	g.jump(n, no, true)
	g.imm(r0, 1)
	g.branch(al, e)
	g.bind(no)
	g.imm(r0, 0)
	g.bind(e)
}

func (g *gen) setCond(cond uint32) {
	g.room(3)
	g.dp(oMOV, r0, 0, 1<<25)
	g.emit(cond<<28 | 1<<25 | oMOV<<21 | 1)
}

func (g *gen) arith(n *node) {
	if n.t.k == kFloat {
		g.two(n.a, n.b)
		g.helper(map[string]string{"+": "__fadd", "-": "__fsub", "*": "__fmul", "/": "__fdiv"}[n.op])
		return
	}
	switch n.op {
	case "/", "%":
		g.divide(n)
	case "*":
		if k := n.b.v; n.b.op == "num" && k != 0 {
			s := bits.TrailingZeros32(k)
			odd := k >> s
			if odd == 1 {
				g.dp(oMOV, r0, 0, lsl(g.src(n.a), s))
				return
			}
			if (odd-1)&(odd-2) == 0 { // 3, 5, 9, 320 ...
				r := g.src(n.a)
				g.dp(oADD, r0, r, lsl(r, bits.TrailingZeros32(odd-1)))
				if s > 0 {
					g.dp(oMOV, r0, 0, lsl(r0, s))
				}
				return
			}
		}
		ra, rb := g.pair(n.a, n.b, true)
		if ra == r0 {
			ra, rb = int(rb), uint32(ra) // the result may not be the first factor
		}
		if ra == r0 {
			g.mov(r1, r0)
			ra = r1
		}
		g.emit(0xE0000090 | uint32(rb)<<8 | uint32(ra))
	case "<<", ">>":
		if n.b.op == "num" {
			g.dp(oMOV, r0, 0, g.shift(n.op, n.uns, g.src(n.a), n.b.v))
			return
		}
		ra, rb := g.pair(n.a, n.b, true)
		k := uint32(0)
		if n.op == ">>" {
			k = 2
			if n.uns {
				k = 1
			}
		}
		g.dp(oMOV, r0, 0, uint32(ra)|k<<5|1<<4|rb<<8)
	default:
		// array positions: add with a built-in shift
		if b := n.b; n.op == "+" || n.op == "-" {
			if b.op == "*" && b.b.op == "num" && b.b.v&(b.b.v-1) == 0 && b.b.v != 0 {
				ra, rb := g.pair(n.a, b.a, true)
				g.dp(aluOps[n.op], r0, ra, lsl(int(rb), bits.TrailingZeros32(b.b.v)))
				return
			}
			if b.op == "num" {
				v := int(int32(b.v))
				if n.op == "-" {
					v = -v
				}
				g.addImm(r0, g.src(n.a), v)
				return
			}
		}
		ra, b := g.pair(n.a, n.b, false)
		g.dp(aluOps[n.op], r0, ra, b)
	}
}

func (g *gen) store(n *node) {
	l, r := n.a, n.b
	if n.t.k == kStruct || l.t.k == kStruct {
		g.structCopy(n)
		return
	}
	if l.op == "var" && l.sym.reg != 0 {
		g.toReg(r, l.sym.reg)
		g.mov(r0, l.sym.reg)
		return
	}
	switch {
	case g.reach(l):
		v := g.src(r)
		b, o := g.place(l, r1)
		g.move(false, l.t, v, b, o)
		g.mov(r0, v)
	case g.simple(r):
		b, o := g.place(l, r0)
		v := g.regOf(r)
		if v < 0 {
			g.loadS(r, r1)
			v = r1
		}
		g.move(false, l.t, v, b, o)
		g.mov(r0, v)
	default:
		g.expr(r)
		g.push(r0)
		b, o := g.place(l, r0)
		g.pop(r1)
		g.move(false, l.t, r1, b, o)
		g.mov(r0, r1)
	}
}

func (g *gen) call(n *node) {
	args := n.list
	onStack := max(0, len(args)-4)
	direct := n.a.op == "fn"
	start := g.depth
	extra := 0
	if !direct {
		extra = 1
	}
	if (start+extra+onStack)&1 == 1 {
		g.addImm(sp, sp, -4)
		g.depth++
	}
	if !direct {
		g.expr(n.a)
		g.push(r0)
	}
	hard := 0
	for _, a := range args {
		if !g.simple(a) {
			hard++
		}
	}
	if len(args) <= 4 && hard <= 1 {
		for i, a := range args {
			if !g.simple(a) {
				g.expr(a)
				g.mov(i, r0)
			}
		}
		for i, a := range args {
			if g.simple(a) {
				g.loadS(a, i)
			}
		}
	} else {
		for i := len(args) - 1; i >= 0; i-- {
			r := g.src(args[i])
			g.push(r)
		}
		k := min(4, len(args))
		g.emit(0xE8BD0000 | (1<<k - 1))
		g.depth -= k
	}
	if direct {
		g.bl(n.a.sym)
	} else {
		g.emit(0xE59DC000 | uint32(onStack*4))
		g.emit(0xE12FFF3C) // blx ip
	}
	g.addImm(sp, sp, (g.depth-start)*4)
	g.depth = start
}

/* ---- statements ---- */

func (g *gen) stmt(n *node) {
	if n == nil {
		return
	}
	if n.op != "block" && n.line > 0 {
		g.lines = append(g.lines, simPlace{g.libSize + 4 + 4*len(g.code), n.line, g.in})
	}
	switch n.op {
	case "block":
		for _, s := range n.list {
			g.stmt(s)
		}
	case "if":
		no := g.label()
		g.jump(n.a, no, false)
		g.stmt(n.b)
		if n.c != nil {
			end := g.label()
			g.branch(al, end)
			g.bind(no)
			g.stmt(n.c)
			g.bind(end)
		} else {
			g.bind(no)
		}
	case "while", "for", "do":
		top, test, next, end := g.label(), g.label(), g.label(), g.label()
		if n.op != "do" && n.a != nil && n.a.op != "num" {
			g.branch(al, test)
		} else if n.op != "do" && n.a != nil && n.a.v == 0 {
			g.branch(al, end)
		}
		g.bind(top)
		g.brk, g.cont = append(g.brk, end), append(g.cont, next)
		g.stmt(n.b)
		g.brk, g.cont = g.brk[:len(g.brk)-1], g.cont[:len(g.cont)-1]
		g.bind(next)
		if n.op == "for" && n.c != nil {
			g.effect(n.c)
		}
		g.bind(test)
		if n.a == nil {
			g.branch(al, top)
		} else {
			g.jump(n.a, top, true)
		}
		g.bind(end)
	case "switch":
		g.choose(n)
	case "case", "default":
		g.bind(n.lab)
		g.stmt(n.a)
	case "break":
		g.branch(al, g.brk[len(g.brk)-1])
	case "continue":
		g.branch(al, g.cont[len(g.cont)-1])
	case "return":
		if n.a != nil {
			if n.a.t.k == kVoid {
				g.effect(n.a)
			} else {
				g.expr(n.a)
			}
		}
		g.branch(al, g.ret)
	case "goto", "label":
		l, ok := g.named[n.sym.name]
		if !ok {
			l = g.label()
			g.named[n.sym.name] = l
		}
		if n.op == "goto" {
			g.branch(al, l)
		} else {
			g.bind(l)
			g.stmt(n.a)
		}
	default:
		g.effect(n)
	}
}

func (g *gen) choose(n *node) {
	end := g.label()
	other := end
	var cases []*node
	for _, k := range n.list {
		k.lab = g.label()
		if k.op == "default" {
			other = k.lab
		} else {
			cases = append(cases, k)
		}
	}
	sort.Slice(cases, func(i, j int) bool { return int32(cases[i].v) < int32(cases[j].v) })
	g.mov(r0, g.src(n.a))
	if k := len(cases); k > 0 {
		lo, hi := int64(int32(cases[0].v)), int64(int32(cases[k-1].v))
		if span := hi - lo + 1; k >= 6 && span <= int64(3*k) && span < 250 {
			g.addImm(r0, r0, int(-lo))
			g.room(int(span) + 4)
			g.freeze = true
			g.dp(oCMP, 0, r0, 1<<25|uint32(span))
			g.emit(3<<28 | oADD<<21 | 15<<16 | 15<<12 | lsl(r0, 2)) // addlo pc, pc, r0, lsl #2
			g.branch(al, other)
			i := 0
			for v := lo; v <= hi; v++ {
				if int64(int32(cases[i].v)) == v {
					g.branch(al, cases[i].lab)
					i++
				} else {
					g.branch(al, other)
				}
			}
			g.freeze = false
		} else {
			for _, x := range cases {
				if e, ok := enc(x.v); ok {
					g.dp(oCMP, 0, r0, e)
				} else {
					g.imm(r1, x.v)
					g.dp(oCMP, 0, r0, r1)
				}
				g.branch(0, x.lab)
			}
			g.branch(al, other)
		}
	} else {
		g.branch(al, other)
	}
	g.brk = append(g.brk, end)
	g.stmt(n.b)
	g.brk = g.brk[:len(g.brk)-1]
	g.bind(end)
}

func (g *gen) function(f *csym) {
	f.off = len(g.code) * 4
	g.in = f.name
	g.lines = append(g.lines, simPlace{g.libSize + 4 + f.off, f.line, f.name})
	g.depth, g.named, g.ret = 0, map[string]int{}, g.label()
	g.wall = len(g.code)
	// the busiest variables get registers
	var cand []*csym
	for _, v := range f.vars {
		v.reg = 0
		if !v.mem && v.t.scalar() && v.weight > 0 {
			cand = append(cand, v)
		}
	}
	sort.SliceStable(cand, func(i, j int) bool { return cand[i].weight > cand[j].weight })
	saved := uint32(1<<fp | 1<<lr)
	for i, v := range cand {
		if i < 7 {
			v.reg = 4 + i
			saved |= 1 << v.reg
		}
	}
	if bits.OnesCount32(saved)&1 == 1 {
		saved |= 1 << ip
	}
	frame := 0
	for _, v := range f.vars {
		if v.reg == 0 {
			frame = (frame + v.t.size + 3) &^ 3
			v.off = frame
		}
	}
	frame = (frame + 7) &^ 7
	g.emit(0xE92D0000 | saved)
	g.mov(fp, sp)
	if frame > 0 {
		g.addImm(sp, sp, -frame)
	}
	for i, a := range f.args {
		if i < 4 {
			if a.reg != 0 {
				g.mov(a.reg, i)
			} else {
				g.move(false, a.t, i, fp, -a.off)
			}
			continue
		}
		at := 4*bits.OnesCount32(saved) + 4*(i-4)
		if a.reg != 0 {
			g.move(true, tyUInt, a.reg, fp, at)
		} else {
			g.move(true, tyUInt, ip, fp, at)
			g.move(false, a.t, ip, fp, -a.off)
		}
	}
	g.stmt(f.body)
	g.bind(g.ret)
	if frame > 0 {
		g.mov(sp, fp)
	}
	g.emit(0xE8BD0000 | saved&^(1<<lr) | 1<<15)
	g.flush(false)
}

// link lays everything out. Returns the program and the places that need the load address added.
func (g *gen) link() (out []byte, rel []int, err *ccErr) {
	code := len(g.code) * 4
	base := 4 // the first word jumps to main
	pos := base + code
	for _, s := range g.c.globals {
		if s.k == sVar {
			pos = (pos + 7) &^ 7
			s.off = pos
			pos += s.t.size
		}
	}
	pos = (pos + 3) &^ 3
	if pos > 12<<20 {
		return nil, nil, &ccErr{0, "the program's arrays need more memory than the calculator has"}
	}
	out = make([]byte, pos)
	le := binary.LittleEndian
	where := func(s *csym) (int, bool) { // relative to the start of the program
		if s.k == sVar {
			return s.off, s.def
		}
		if s.def {
			return base + s.off, true
		}
		a, ok := g.lib[s.name]
		return a - g.libSize, ok
	}
	missing := func(s *csym) {
		if err == nil {
			err = &ccErr{max(s.line, 0), "the function " + s.name + " is declared but never written"}
			if s.k == sVar {
				err.msg = "the variable " + s.name + " is declared but never defined"
			}
		}
	}
	for _, f := range g.fixes {
		g.code[f.at] |= uint32(g.labels[f.label]-f.at-2) & 0xFFFFFF
	}
	jump := func(at, to int) uint32 { return uint32((to-at-8)>>2) & 0xFFFFFF }
	for _, k := range g.calls {
		to, ok := where(k.sym)
		if !ok {
			missing(k.sym)
			continue
		}
		g.code[k.at] |= jump(base+k.at*4, to)
	}
	for i, w := range g.code {
		le.PutUint32(out[base+4*i:], w)
	}
	addr := func(at int, s *csym, add uint32) {
		to, ok := where(s)
		if !ok {
			missing(s)
			return
		}
		le.PutUint32(out[at:], uint32(g.libSize+to)+add)
		rel = append(rel, at)
	}
	for _, a := range g.addrs {
		addr(base+4*a.at, a.sym, a.add)
	}
	for _, s := range g.c.globals {
		if s.k != sVar {
			continue
		}
		copy(out[s.off:], s.data)
		for _, r := range s.refs {
			if (s.off+r.at)&3 != 0 {
				return nil, nil, &ccErr{s.line, "an address is stored in an odd place"}
			}
			addr(s.off+r.at, r.sym, r.add)
		}
	}
	m := g.c.scopes[0]["main"]
	if m == nil || m.k != sFunc || !m.def {
		return nil, nil, &ccErr{0, "the program needs a main function: int main() { ... }"}
	}
	le.PutUint32(out, 0xEA000000|jump(0, base+m.off))
	return out, rel, err
}

type ccResult struct {
	program     []byte
	rel         []int
	errLine     int
	err         string
	warnings    []ccErr
	code, total int
	lines       []simPlace
}

// compileC turns C source into a program for the calculator.
func compileC(src string, read func(string) (string, bool)) (res ccResult) {
	var c *cc
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ccErr)
			if !ok {
				e = ccErr{0, fmt.Sprintf("something went wrong inside the compiler: %v", r)}
				if c != nil && c.p > 0 && c.p <= len(c.toks) {
					e.line = max(0, c.toks[c.p-1].line)
				}
			}
			res = ccResult{errLine: max(e.line, 0), err: e.msg}
			if c != nil {
				res.warnings = c.warns
			}
		}
	}()
	p := &cpp{macros: map[string]*macro{}, read: read, budget: 3000000}
	toks := p.run(lexC(cPrelude), -1)
	mine := lexC(src)
	depth := 0
	for i, t := range mine { // a function of the user's own replaces a built-in macro such as min
		if t.k == tkPunct && (t.s == "{" || t.s == "(") {
			depth++
		} else if t.k == tkPunct && (t.s == "}" || t.s == ")") {
			depth--
		} else if m := p.macros[t.s]; depth == 0 && i > 0 && t.k == tkIdent && m != nil && m.fn && (mine[i-1].k == tkIdent && mine[i-1].s != "define" || mine[i-1].s == "*") {
			delete(p.macros, t.s)
		}
	}
	toks = append(toks, p.run(mine, 0)...)
	c = newCC(toks)
	c.program()
	g := &gen{c: c, lib: map[string]int{}, libSize: int(binary.LittleEndian.Uint32(clibBin))}
	for _, l := range strings.Split(strings.TrimSpace(clibSym), "\n") {
		n, v, _ := strings.Cut(l, " ")
		g.lib[n], _ = strconv.Atoi(v)
	}
	for _, f := range c.globals {
		if f.k == sFunc {
			g.function(f)
		}
	}
	out, rel, err := g.link()
	if err != nil {
		panic(*err)
	}
	return ccResult{program: out, rel: rel, warnings: c.warns, code: len(g.code) * 4, total: len(out), lines: g.lines}
}

// cPrelude is what every C program can use without #include. The functions are in runner/clib.c.
const cPrelude = `
#define NULL ((void *)0)
enum { false, true };
#define RGB(r,g,b) ((((r) >> 3) << 11) | (((g) >> 2) << 5) | ((b) >> 3))
#define RAND_MAX 2147483647
#define INT_MAX 2147483647
#define M_PI 3.14159265f
#define min(a,b) ((a) < (b) ? (a) : (b))
#define max(a,b) ((a) > (b) ? (a) : (b))
typedef unsigned char bool; typedef unsigned int size_t;
typedef signed char int8_t; typedef unsigned char uint8_t; typedef short int16_t; typedef unsigned short uint16_t; typedef int int32_t; typedef unsigned int uint32_t;
enum { WIDTH = 320, HEIGHT = 240 };
enum { BLACK = 0, WHITE = 0xFFFF, RED = 0xF800, GREEN = 0x07E0, BLUE = 0x001F, YELLOW = 0xFFE0, CYAN = 0x07FF, MAGENTA = 0xF81F, ORANGE = 0xFD20, PINK = 0xFDF9, PURPLE = 0x801F, BROWN = 0x8A22, GRAY = 0x8410, LIGHTGRAY = 0xC618, DARKGRAY = 0x4208, DARKGREEN = 0x03E0, NAVY = 0x0010, SKY = 0x867D };
enum { UP = 1, DOWN, LEFT, RIGHT, ENTER, ESC, TAB, DEL, SHIFT, CTRL, MENU, DOC };
void clear(int color); void pixel(int x, int y, int color); int getpixel(int x, int y);
void line(int x0, int y0, int x1, int y1, int color); void rect(int x, int y, int w, int h, int color); void fill(int x, int y, int w, int h, int color);
void circle(int x, int y, int r, int color); void disc(int x, int y, int r, int color);
void sprite(int x, int y, int w, int h, const unsigned short *pixels, int transparent);
void text(int x, int y, const char *text, int color); void bigtext(int x, int y, const char *text, int color, int size); void textf(int x, int y, int color, const char *format, ...);
void show(void); void frame(int ms); void wait(int ms); unsigned seconds(void); void exit(int code);
int key(int key); int pressed(int key); int getkey(void); int input(const char *prompt, char *text, int size); int inputnum(const char *prompt);
int printf(const char *format, ...); int sprintf(char *out, const char *format, ...); int puts(const char *s); int putchar(int c);
int rand(void); void srand(unsigned seed); int randint(int low, int high); int abs(int a); int isqrt(int a);
int save(const void *data, int size); int load(void *data, int size);
void *malloc(size_t n); void free(void *p); void *calloc(size_t a, size_t b); void *realloc(void *p, size_t n);
void *memcpy(void *to, const void *from, size_t n); void *memmove(void *to, const void *from, size_t n); void *memset(void *p, int v, size_t n); int memcmp(const void *a, const void *b, size_t n);
int strlen(const char *s); char *strcpy(char *to, const char *from); char *strncpy(char *to, const char *from, size_t n); char *strcat(char *to, const char *from);
int strcmp(const char *a, const char *b); int strncmp(const char *a, const char *b, size_t n); char *strchr(const char *s, int c); char *strstr(const char *s, const char *t); int atoi(const char *s);
typedef struct FILE_ FILE;
enum { SEEK_SET, SEEK_CUR, SEEK_END, EOF = -1 };
FILE *fopen(const char *path, const char *mode); int fclose(FILE *f); size_t fread(void *to, size_t size, size_t n, FILE *f); size_t fwrite(const void *from, size_t size, size_t n, FILE *f);
int fseek(FILE *f, int offset, int from); int ftell(FILE *f); int fgetc(FILE *f); int fputc(int c, FILE *f); int fputs(const char *s, FILE *f); char *fgets(char *line, int size, FILE *f); int fprintf(FILE *f, const char *format, ...);
int remove(const char *path); int rename(const char *from, const char *to); int filesize(const char *path); int makefolder(const char *path);
int openfolder(const char *path); int nextfile(int folder, char *path, int size); void closefolder(int folder);
const char *documents(void); const char *myself(void); int atstartup(void); int run(const char *path);
typedef struct { char name[34]; char author[26]; unsigned short color; int size; unsigned short logo[2304]; } GAMEINFO;
int gameinfo(const char *path, GAMEINFO *info);
unsigned short *screen(void); int heldkeys(void); int heldchar(void); int blend(int color1, int color2, int part); int strcasecmp(const char *a, const char *b);
float sqrtf_(float a); float sinf_(float a); float cosf_(float a); float tanf_(float a); float atanf_(float a); float asinf_(float a); float acosf_(float a);
float expf_(float a); float logf_(float a); float floorf_(float a); float ceilf_(float a); float fabsf_(float a); float powf_(float a, float b); float fmodf_(float a, float b); float atan2f_(float a, float b);
#define sqrt(a) sqrtf_(a)
#define sqrtf(a) sqrtf_(a)
#define sin(a) sinf_(a)
#define sinf(a) sinf_(a)
#define cos(a) cosf_(a)
#define cosf(a) cosf_(a)
#define tan(a) tanf_(a)
#define tanf(a) tanf_(a)
#define atan(a) atanf_(a)
#define atanf(a) atanf_(a)
#define asin(a) asinf_(a)
#define acos(a) acosf_(a)
#define asinf(a) asinf_(a)
#define acosf(a) acosf_(a)
#define exp(a) expf_(a)
#define expf(a) expf_(a)
#define log(a) logf_(a)
#define logf(a) logf_(a)
#define floor(a) floorf_(a)
#define floorf(a) floorf_(a)
#define ceil(a) ceilf_(a)
#define ceilf(a) ceilf_(a)
#define fabs(a) fabsf_(a)
#define fabsf(a) fabsf_(a)
#define pow(a,b) powf_(a,b)
#define powf(a,b) powf_(a,b)
#define fmod(a,b) fmodf_(a,b)
#define fmodf(a,b) fmodf_(a,b)
#define atan2(a,b) atan2f_(a,b)
#define atan2f(a,b) atan2f_(a,b)
#define time(p) seconds()
`
