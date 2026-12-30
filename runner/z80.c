/* Z80 processor, written for TI2TNS. */
#include "z80.h"

Z80 z;
u8 mem[65536] __attribute__((aligned(4)));
unsigned rom_top = 0x8000;
static u8 szp[256];	/* S, Z, Y, X and parity for a result */
static u8 ready;

static void tables(void)
{
	for (int i = 0; i < 256; i++) {
		int p = i ^ i >> 4;
		p ^= p >> 2;
		p ^= p >> 1;
		szp[i] = (i & (SF | YF | XF)) | (i ? 0 : ZF) | (p & 1 ? 0 : PF);
	}
	ready = 1;
}

#define A z.r[rA]
#define F z.r[rF]
#define SZ(v) (szp[(u8)(v)] & ~PF)

static inline u8 rd(u16 a) { return mem[a]; }
static inline void wr(u16 a, u8 v) { if (a >= rom_top) mem[a] = v; }
static inline u16 rd16(u16 a) { return mem[a] | mem[(u16)(a + 1)] << 8; }
static inline void wr16(u16 a, u16 v) { wr(a, (u8)v); wr(a + 1, v >> 8); }
static inline u8 fetch(void) { return mem[z.pc++]; }
static inline u16 fetch16(void) { u16 v = rd16(z.pc); z.pc += 2; return v; }
void push16(u16 v) { z.sp -= 2; wr16(z.sp, v); }
u16 pop16(void) { u16 v = rd16(z.sp); z.sp += 2; return v; }

static void add8(u8 v, int c)
{
	int r = A + v + c;
	F = SZ(r) | ((A ^ v ^ r) & HF) | (((A ^ r) & (v ^ r) & 0x80) >> 5) | (r >> 8);
	A = (u8)r;
}
static u8 cmp8(u8 v, int c)	/* flags of A - v - c; returns the difference */
{
	int r = A - v - c;
	F = SZ(r) | NF | ((A ^ v ^ r) & HF) | (((A ^ v) & (A ^ r) & 0x80) >> 5) | ((r >> 8) & CF);
	return (u8)r;
}
static void alu(int op, u8 v)
{
	switch (op) {
	case 0: add8(v, 0); break;
	case 1: add8(v, F & CF); break;
	case 2: A = cmp8(v, 0); break;
	case 3: A = cmp8(v, F & CF); break;
	case 4: A &= v; F = szp[A] | HF; break;
	case 5: A ^= v; F = szp[A]; break;
	case 6: A |= v; F = szp[A]; break;
	default: cmp8(v, 0); F = (F & ~(XF | YF)) | (v & (XF | YF)); break;
	}
}
static u8 inc8(u8 v) { v++; F = (F & CF) | SZ(v) | ((v & 15) ? 0 : HF) | (v == 0x80 ? PF : 0); return v; }
static u8 dec8(u8 v) { v--; F = (F & CF) | SZ(v) | NF | ((v & 15) == 15 ? HF : 0) | (v == 0x7F ? PF : 0); return v; }
static u16 add16(u16 a, u16 b)
{
	u32 r = (u32)a + b;
	F = (F & (SF | ZF | PF)) | (r >> 16) | ((r >> 8) & (XF | YF)) | (((a ^ b ^ r) >> 8) & HF);
	return (u16)r;
}
static void adc16(u16 b)
{
	u16 a = rHL;
	u32 r = (u32)a + b + (F & CF);
	F = ((r >> 8) & (SF | XF | YF)) | ((u16)r ? 0 : ZF) | (r >> 16) | (((a ^ b ^ r) >> 8) & HF) | (((a ^ r) & (b ^ r) & 0x8000) >> 13);
	SETPAIR(rH, r);
}
static void sbc16(u16 b)
{
	u16 a = rHL;
	u32 r = (u32)a - b - (F & CF);
	F = ((r >> 8) & (SF | XF | YF)) | ((u16)r ? 0 : ZF) | NF | ((r >> 16) & CF) | (((a ^ b ^ r) >> 8) & HF) | (((a ^ b) & (a ^ r) & 0x8000) >> 13);
	SETPAIR(rH, r);
}
static u8 rot(int op, u8 v)
{
	int c;
	switch (op) {
	case 0: c = v >> 7; v = v << 1 | c; break;
	case 1: c = v & 1; v = v >> 1 | c << 7; break;
	case 2: c = v >> 7; v = v << 1 | (F & CF); break;
	case 3: c = v & 1; v = v >> 1 | (F & CF) << 7; break;
	case 4: c = v >> 7; v = v << 1; break;
	case 5: c = v & 1; v = v >> 1 | (v & 0x80); break;
	case 6: c = v >> 7; v = v << 1 | 1; break;
	default: c = v & 1; v = v >> 1; break;
	}
	F = szp[v] | c;
	return v;
}
static inline int cond(int c)
{
	static const u8 mask[4] = { ZF, CF, PF, SF };
	return !(F & mask[c >> 1]) == !(c & 1);
}

static void cb(void)
{
	u8 op = fetch();
	int y = op >> 3 & 7, n = op & 7;
	u16 hl = rHL;
	u8 v = n == 6 ? rd(hl) : z.r[n];
	z.rr++;
	z.left -= n == 6 ? 15 : 8;
	switch (op >> 6) {
	case 0: v = rot(y, v); break;
	case 1:
		F = (F & CF) | HF | (v & (XF | YF)) | ((v & 1 << y) ? (y == 7 ? SF : 0) : ZF | PF);
		if (n == 6)
			z.left += 3;
		return;
	case 2: v &= ~(1 << y); break;
	default: v |= 1 << y; break;
	}
	if (n == 6)
		wr(hl, v);
	else
		z.r[n] = v;
}

static void cbidx(u16 base)
{
	u16 a = base + (s8)fetch();
	u8 op = fetch(), v = rd(a);
	int y = op >> 3 & 7;
	z.left -= 19;
	switch (op >> 6) {
	case 0: v = rot(y, v); break;
	case 1:
		F = (F & CF) | HF | ((a >> 8) & (XF | YF)) | ((v & 1 << y) ? (y == 7 ? SF : 0) : ZF | PF);
		z.left += 3;
		return;
	case 2: v &= ~(1 << y); break;
	default: v |= 1 << y; break;
	}
	wr(a, v);
	if ((op & 7) != 6)
		z.r[op & 7] = v;
}

static void block(u8 op)	/* LDI, CPI, INI, OUTI and their repeating and downward forms */
{
	int d = op & 8 ? -1 : 1, again = 0;
	u16 hl = rHL, bc = rBC, de = rDE;
	u8 v;
	z.left -= 12;
	switch (op & 3) {
	case 0:
		v = rd(hl);
		wr(de, v);
		SETPAIR(rD, de + d);
		SETPAIR(rB, --bc);
		v += A;
		F = (F & (SF | ZF | CF)) | (bc ? PF : 0) | (v & XF) | (v << 4 & YF);
		again = bc != 0;
		break;
	case 1: {
		u8 c = F & CF;
		v = cmp8(rd(hl), 0);
		SETPAIR(rB, --bc);
		if (F & HF)
			v--;
		F = (F & (SF | ZF | HF)) | NF | c | (bc ? PF : 0) | (v & XF) | (v << 4 & YF);
		again = bc && !(F & ZF);
		break;
	}
	case 2:
		v = port_in(z.r[rC]);
		wr(hl, v);
		z.r[rB]--;
		F = SZ(z.r[rB]) | (v & 0x80 ? NF : 0);
		again = z.r[rB] != 0;
		break;
	default:
		v = rd(hl);
		z.r[rB]--;
		port_out(z.r[rC], v);
		F = SZ(z.r[rB]) | (v & 0x80 ? NF : 0);
		again = z.r[rB] != 0;
		break;
	}
	SETPAIR(rH, hl + d);
	if ((op & 16) && again) {
		z.pc -= 2;
		z.left -= 5;
	}
}

static u16 getrp(int p) { return p == 3 ? z.sp : PAIR(p * 2); }
static void setrp(int p, u16 v) { if (p == 3) z.sp = v; else SETPAIR(p * 2, v); }

static void ed(void)
{
	u8 op = fetch(), v;
	int y = op >> 3 & 7, p = y >> 1;
	u16 a;
	z.rr++;
	z.left -= 4;
	if (op >= 0xA0 && op < 0xC0) {
		if ((op & 7) < 4)
			block(op);
		else
			z.left -= 4;
		return;
	}
	if (op < 0x40 || op >= 0x80) {
		z.left -= 4;
		return;
	}
	switch (op & 7) {
	case 0:
		v = port_in(z.r[rC]);
		F = (F & CF) | szp[v];
		if (y != 6)
			z.r[y] = v;
		z.left -= 8;
		break;
	case 1: port_out(z.r[rC], y == 6 ? 0 : z.r[y]); z.left -= 8; break;
	case 2:
		if (y & 1)
			adc16(getrp(p));
		else
			sbc16(getrp(p));
		z.left -= 11;
		break;
	case 3:
		a = fetch16();
		if (y & 1)
			setrp(p, rd16(a));
		else
			wr16(a, getrp(p));
		z.left -= 16;
		break;
	case 4: v = A; A = 0; A = cmp8(v, 0); z.left -= 4; break;
	case 5: z.pc = pop16(); z.iff1 = z.iff2; z.left -= 10; break;
	case 6: z.im = (y & 3) < 2 ? 0 : (y & 3) - 1; z.left -= 4; break;
	default:
		z.left -= 5;
		a = rHL;
		switch (y) {
		case 0: z.i = A; break;
		case 1: z.rr = A; break;
		case 2: A = z.i; F = (F & CF) | SZ(A) | (z.iff2 ? PF : 0); break;
		case 3: A = z.rr; F = (F & CF) | SZ(A) | (z.iff2 ? PF : 0); break;
		case 4: v = rd(a); wr(a, v >> 4 | A << 4); A = (A & 0xF0) | (v & 15); F = (F & CF) | szp[A]; z.left -= 9; break;
		case 5: v = rd(a); wr(a, v << 4 | (A & 15)); A = (A & 0xF0) | v >> 4; F = (F & CF) | szp[A]; z.left -= 9; break;
		}
	}
}

static void daa(void)
{
	u8 d = 0, c = F & CF, a = A;
	if ((F & HF) || (a & 15) > 9)
		d = 6;
	if (c || a > 0x99) {
		d |= 0x60;
		c = CF;
	}
	A = F & NF ? a - d : a + d;
	F = szp[A] | (F & NF) | c | ((a ^ A) & HF);
}

/* DD/FD prefix: handles what really uses IX or IY; returns 0 to run the opcode as if unprefixed. */
static int indexed(u16 *ip)
{
	u8 op = rd(z.pc);
	int y = op >> 3 & 7, n = op & 7, x = op >> 6;
	u16 i = *ip, a;
	u8 v;
#define IH (i >> 8)
#define HALF(n) ((n) == 4 ? (u8)(i >> 8) : (n) == 5 ? (u8)i : z.r[n])
#define SETHALF(n, v) do { if ((n) == 4) *ip = (i & 0xFF) | (v) << 8; else if ((n) == 5) *ip = (i & 0xFF00) | (v); else z.r[n] = (v); } while (0)
	if (x == 1) {
		if (op == 0x76 || (y != 6 && n != 6 && y != 4 && y != 5 && n != 4 && n != 5))
			return 0;
		z.pc++;
		if (n == 6) {
			z.r[y] = rd(i + (s8)fetch());
			z.left -= 15;
		} else if (y == 6) {
			wr(i + (s8)fetch(), z.r[n]);
			z.left -= 15;
		} else {
			v = HALF(n);
			SETHALF(y, v);
			z.left -= 4;
		}
		return 1;
	}
	if (x == 2) {
		if (n < 4 || n > 6)
			return 0;
		z.pc++;
		if (n == 6) {
			alu(y, rd(i + (s8)fetch()));
			z.left -= 15;
		} else {
			alu(y, HALF(n));
			z.left -= 4;
		}
		return 1;
	}
	z.pc++;
	switch (op) {
	case 0x09: *ip = add16(i, rBC); z.left -= 11; return 1;
	case 0x19: *ip = add16(i, rDE); z.left -= 11; return 1;
	case 0x29: *ip = add16(i, i); z.left -= 11; return 1;
	case 0x39: *ip = add16(i, z.sp); z.left -= 11; return 1;
	case 0x21: *ip = fetch16(); z.left -= 10; return 1;
	case 0x22: wr16(fetch16(), i); z.left -= 16; return 1;
	case 0x2A: *ip = rd16(fetch16()); z.left -= 16; return 1;
	case 0x23: ++*ip; z.left -= 6; return 1;
	case 0x2B: --*ip; z.left -= 6; return 1;
	case 0x24: case 0x2C: v = inc8(HALF(y)); SETHALF(y, v); z.left -= 4; return 1;
	case 0x25: case 0x2D: v = dec8(HALF(y)); SETHALF(y, v); z.left -= 4; return 1;
	case 0x26: case 0x2E: v = fetch(); SETHALF(y, v); z.left -= 7; return 1;
	case 0x34: a = i + (s8)fetch(); wr(a, inc8(rd(a))); z.left -= 19; return 1;
	case 0x35: a = i + (s8)fetch(); wr(a, dec8(rd(a))); z.left -= 19; return 1;
	case 0x36: a = i + (s8)fetch(); wr(a, fetch()); z.left -= 15; return 1;
	case 0xCB: cbidx(i); return 1;
	case 0xE1: *ip = pop16(); z.left -= 10; return 1;
	case 0xE3: a = rd16(z.sp); wr16(z.sp, i); *ip = a; z.left -= 19; return 1;
	case 0xE5: push16(i); z.left -= 11; return 1;
	case 0xE9: z.pc = i; z.left -= 4; return 1;
	case 0xF9: z.sp = i; z.left -= 6; return 1;
	}
	z.pc--;
	return 0;
}

static void step(void)
{
	u8 op = fetch(), v;
	int y, n;
	u16 a;
	z.rr = (z.rr & 0x80) | ((z.rr + 1) & 0x7F);
	if (op == 0xDD || op == 0xFD) {
		z.left -= 4;
		if (indexed(op == 0xDD ? &z.ix : &z.iy))
			return;
		op = rd(z.pc);
		if (op == 0xDD || op == 0xFD)
			return;
		z.pc++;
	}
	y = op >> 3 & 7;
	n = op & 7;
	switch (op >> 6) {
	case 1:
		if (op == 0x76) {
			z.halt = 1;
			z.left -= 4;
		} else if (n == 6) {
			z.r[y] = rd(rHL);
			z.left -= 7;
		} else if (y == 6) {
			wr(rHL, z.r[n]);
			z.left -= 7;
		} else {
			z.r[y] = z.r[n];
			z.left -= 4;
		}
		return;
	case 2:
		if (n == 6) {
			alu(y, rd(rHL));
			z.left -= 7;
		} else {
			alu(y, z.r[n]);
			z.left -= 4;
		}
		return;
	case 0:
		switch (n) {
		case 0:
			if (y == 0) {
				z.left -= 4;
			} else if (y == 1) {
				v = A; A = z.alt[rA]; z.alt[rA] = v;
				v = F; F = z.alt[rF]; z.alt[rF] = v;
				z.left -= 4;
			} else {
				s8 e = (s8)fetch();
				int go = y == 3 ? 1 : y == 2 ? --z.r[rB] != 0 : cond(y - 4);
				z.left -= y == 2 ? 8 : 7;
				if (go) {
					z.pc += e;
					z.left -= 5;
				}
			}
			return;
		case 1:
			if (y & 1) {
				SETPAIR(rH, add16(rHL, getrp(y >> 1)));
				z.left -= 11;
			} else {
				setrp(y >> 1, fetch16());
				z.left -= 10;
			}
			return;
		case 2:
			switch (y) {
			case 0: wr(rBC, A); z.left -= 7; break;
			case 1: A = rd(rBC); z.left -= 7; break;
			case 2: wr(rDE, A); z.left -= 7; break;
			case 3: A = rd(rDE); z.left -= 7; break;
			case 4: wr16(fetch16(), rHL); z.left -= 16; break;
			case 5: a = rd16(fetch16()); SETPAIR(rH, a); z.left -= 16; break;
			case 6: wr(fetch16(), A); z.left -= 13; break;
			default: A = rd(fetch16()); z.left -= 13; break;
			}
			return;
		case 3: setrp(y >> 1, getrp(y >> 1) + (y & 1 ? -1 : 1)); z.left -= 6; return;
		case 4:
			if (y == 6) { a = rHL; wr(a, inc8(rd(a))); z.left -= 11; }
			else { v = inc8(z.r[y]); z.r[y] = v; z.left -= 4; }
			return;
		case 5:
			if (y == 6) { a = rHL; wr(a, dec8(rd(a))); z.left -= 11; }
			else { v = dec8(z.r[y]); z.r[y] = v; z.left -= 4; }
			return;
		case 6:
			v = fetch();
			if (y == 6) { wr(rHL, v); z.left -= 10; }
			else { z.r[y] = v; z.left -= 7; }
			return;
		default:
			z.left -= 4;
			if (y < 4) {
				u8 k = F & (SF | ZF | PF);
				A = rot(y, A);
				F = k | (F & CF) | (A & (XF | YF));
			} else if (y == 4) {
				daa();
			} else if (y == 5) {
				A = ~A;
				F = (F & (SF | ZF | PF | CF)) | HF | NF | (A & (XF | YF));
			} else if (y == 6) {
				F = (F & (SF | ZF | PF)) | CF | (A & (XF | YF));
			} else {
				F = (F & (SF | ZF | PF)) | (F & CF ? HF : CF) | (A & (XF | YF));
			}
			return;
		}
	}
	switch (n) {
	case 0:
		z.left -= 5;
		if (cond(y)) { z.pc = pop16(); z.left -= 6; }
		return;
	case 1:
		if (!(y & 1)) {
			a = pop16();
			if (y == 6) { A = a >> 8; F = (u8)a; } else SETPAIR(y, a);
			z.left -= 10;
		} else if (y == 1) {
			z.pc = pop16(); z.left -= 10;
		} else if (y == 3) {
			for (n = 0; n < 6; n++) { v = z.r[n]; z.r[n] = z.alt[n]; z.alt[n] = v; }
			z.left -= 4;
		} else if (y == 5) {
			z.pc = rHL; z.left -= 4;
		} else {
			z.sp = rHL; z.left -= 6;
		}
		return;
	case 2: a = fetch16(); if (cond(y)) z.pc = a; z.left -= 10; return;
	case 3:
		switch (y) {
		case 0: z.pc = fetch16(); z.left -= 10; break;
		case 1: cb(); break;
		case 2: port_out(fetch(), A); z.left -= 11; break;
		case 3: A = port_in(fetch()); z.left -= 11; break;
		case 4: a = rd16(z.sp); wr16(z.sp, rHL); SETPAIR(rH, a); z.left -= 19; break;
		case 5: a = rDE; SETPAIR(rD, rHL); SETPAIR(rH, a); z.left -= 4; break;
		case 6: z.iff1 = z.iff2 = 0; z.left -= 4; break;
		default: z.iff1 = z.iff2 = 1; z.eidelay = 1; z.left -= 4; break;
		}
		return;
	case 4:
		a = fetch16();
		z.left -= 10;
		if (cond(y)) { push16(z.pc); z.pc = a; z.left -= 7; }
		return;
	case 5:
		if (!(y & 1)) {
			push16(y == 6 ? A << 8 | F : PAIR(y));
			z.left -= 11;
		} else if (y == 1) {
			a = fetch16(); push16(z.pc); z.pc = a; z.left -= 17;
		} else if (y == 5) {
			ed();
		}
		return;
	case 6: alu(y, fetch()); z.left -= 7; return;
	default: push16(z.pc); z.pc = op & 0x38; z.left -= 11; return;
	}
}

void z80_run(int cycles)
{
	if (!ready)
		tables();
	z.left += cycles;
	while (z.left > 0) {
		if (z.halt) {
			z.left = 0;
			return;
		}
		z.eidelay = 0;
		if (z.pc < rom_top)
			rom_trap();
		else
			step();
	}
}

/* Returns 1 if the interrupt was taken. */
int z80_irq(void)
{
	if (!z.iff1)
		return 0;
	if (z.eidelay)
		step();
	z.halt = 0;
	z.iff1 = z.iff2 = 0;
	push16(z.pc);
	z.pc = z.im == 2 ? rd16(z.i << 8 | 0xFF) : 0x38;
	z.left -= 19;
	return 1;
}
