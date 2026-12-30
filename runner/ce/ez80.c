/* eZ80 processor of the TI-84 Plus CE, written for TI2TNS. */
#include "ez80.h"
void *memset(void *d, int v, unsigned long n), *memcpy(void *d, const void *s, unsigned long n);

EZ80 z;
u8 ram[RAM_SIZE + 8] __attribute__((aligned(4)));
u8 arc[ARC_SIZE + 8] __attribute__((aligned(4)));
u8 fastmem[1024 + 8] __attribute__((aligned(4)));
static u8 par[256], ready;

#define M24 0xFFFFFFu
#define UND (z.f & (XF | YF))
#define SZ8(v) (((v) & 0x80) | ((u8)(v) ? 0 : ZF))
static int L, IL;			/* data and address width of this instruction: 1 = 24 bits */

#define MASK(v) (L ? (v) & M24 : (v) & 0xFFFF)
#define ADDR(v) (L ? (v) & M24 : z.mb | ((v) & 0xFFFF))

static inline u8 f8(void)
{
	u8 v = rd8(z.pc);
	z.pc = z.adl ? (z.pc + 1) & M24 : (z.pc & 0xFF0000) | ((z.pc + 1) & 0xFFFF);
	return v;
}
static inline u32 fw(void)
{
	if (z.adl && IL) {
		u32 v = rd24(z.pc);
		z.pc = (z.pc + 3) & M24;
		return v;
	}
	u32 v = f8();
	v |= f8() << 8;
	if (IL)
		v |= f8() << 16;
	return v;
}
static inline u32 rdw(u32 a) { return L ? rd24(a) : rd16(a); }
static inline void wrw(u32 a, u32 v) { if (L) wr24(a, v); else wr16(a, v); }
static inline u32 getsp(void) { return L ? z.spl : z.sps; }
static inline void setsp(u32 v) { if (L) z.spl = v & M24; else z.sps = v & 0xFFFF; }
static void pushw(u32 v)
{
	if (L) push24(v);
	else { z.sps = (z.sps - 2) & 0xFFFF; wr16(z.mb | z.sps, v); }
}
static u32 popw(void)
{
	if (L) return pop24();
	u32 v = rd16(z.mb | z.sps);
	z.sps = (z.sps + 2) & 0xFFFF;
	return v;
}
static void pushb(u8 v, int l) { if (l) { z.spl = (z.spl - 1) & M24; wr8(z.spl, v); } else { z.sps = (z.sps - 1) & 0xFFFF; wr8(z.mb | z.sps, v); } }
static u8 popb(int l) { u8 v; if (l) { v = rd8(z.spl); z.spl = (z.spl + 1) & M24; } else { v = rd8(z.mb | z.sps); z.sps = (z.sps + 1) & 0xFFFF; } return v; }
static inline void jump(u32 a, int mode) { z.adl = mode; z.pc = mode ? a & M24 : z.mb | (a & 0xFFFF); }

static void call(u32 a, int suffix)
{
	if (!suffix) {
		pushw(z.adl ? z.pc : z.pc & 0xFFFF);
		jump(a, IL);
		return;
	}
	int st = IL || (L && !z.adl);
	u8 mark = z.madl << 1 | z.adl;
	if (z.adl) {
		pushb(z.pc >> 16, 1);
		if (!IL)
			pushb(mark, 1);
	}
	pushb(z.pc >> 8, st);
	pushb(z.pc, st);
	if (IL || !z.adl)
		pushb(mark, 1);
	jump(a, IL);
}
static void ret(int suffix)
{
	int mode = z.adl;
	u32 a;
	if (suffix) {
		mode = popb(1) & 1;
		a = popb(z.adl);
		a |= popb(z.adl) << 8;
		if (mode)
			a |= popb(1) << 16;
	} else
		a = popw();
	jump(a, mode);
}

static void alu(int op, u8 v)
{
	int r, a = z.a, c;
	switch (op) {
	case 0: case 1:
		c = op ? z.f & CF : 0;
		r = a + v + c;
		z.f = SZ8(r) | UND | ((a ^ v ^ r) & HF) | (((a ^ r) & (v ^ r) & 0x80) >> 5) | (r >> 8);
		z.a = (u8)r;
		return;
	case 2: case 3: case 7:
		c = op == 3 ? z.f & CF : 0;
		r = a - v - c;
		z.f = SZ8(r) | UND | NF | ((a ^ v ^ r) & HF) | (((a ^ v) & (a ^ r) & 0x80) >> 5) | ((r >> 8) & CF);
		if (op != 7)
			z.a = (u8)r;
		return;
	case 4: z.a &= v; z.f = SZ8(z.a) | UND | HF | par[z.a]; return;
	case 5: z.a ^= v; z.f = SZ8(z.a) | UND | par[z.a]; return;
	default: z.a |= v; z.f = SZ8(z.a) | UND | par[z.a]; return;
	}
}
static inline u8 inc8(u8 v) { v++; z.f = (z.f & (CF | XF | YF)) | SZ8(v) | ((v & 15) ? 0 : HF) | (v == 0x80 ? PF : 0); return v; }
static inline u8 dec8(u8 v) { v--; z.f = (z.f & (CF | XF | YF)) | SZ8(v) | NF | ((v & 15) == 15 ? HF : 0) | (v == 0x7F ? PF : 0); return v; }
static u32 addw(u32 a, u32 b)
{
	int top = L ? 24 : 16;
	a = MASK(a); b = MASK(b);
	u32 r = a + b;
	z.f = (z.f & (SF | ZF | PF | XF | YF)) | (r >> top & 1) | (((a ^ b ^ r) >> 8) & HF);
	return MASK(r);
}
static void adcw(u32 b, int sub)
{
	int top = L ? 24 : 16;
	u32 a = MASK(z.hl), c = z.f & CF, r;
	b = MASK(b);
	r = sub ? a - b - c : a + b + c;
	z.f = UND | ((r >> (top - 8)) & SF) | (MASK(r) ? 0 : ZF) | (r >> top & 1) | (((a ^ b ^ r) >> 8) & HF) | (sub ? NF : 0)
		| ((sub ? (a ^ b) & (a ^ r) : (a ^ r) & (b ^ r)) >> (top - 1) & 1) << 2;
	z.hl = MASK(r);
}
static u8 rot(int op, u8 v)
{
	int c;
	switch (op) {
	case 0: c = v >> 7; v = v << 1 | c; break;
	case 1: c = v & 1; v = v >> 1 | c << 7; break;
	case 2: c = v >> 7; v = v << 1 | (z.f & CF); break;
	case 3: c = v & 1; v = v >> 1 | (z.f & CF) << 7; break;
	case 4: c = v >> 7; v <<= 1; break;
	case 5: c = v & 1; v = v >> 1 | (v & 0x80); break;
	case 6: return v;		/* not an eZ80 instruction */
	default: c = v & 1; v >>= 1; break;
	}
	z.f = SZ8(v) | UND | par[v] | c;
	return v;
}
static inline int cond(int c)
{
	static const u8 m[4] = { ZF, CF, PF, SF };
	return !(z.f & m[c >> 1]) == !(c & 1);
}
static u8 get8(int n)
{
	switch (n) {
	case 0: return rB; case 1: return rC; case 2: return rD; case 3: return rE; case 4: return rH; case 5: return rL;
	case 6: z.left -= 4; return rd8(ADDR(z.hl));
	default: return z.a;
	}
}
static void set8(int n, u8 v)
{
	switch (n) {
	case 0: rB = v; return; case 1: rC = v; return; case 2: rD = v; return; case 3: rE = v; return; case 4: rH = v; return; case 5: rL = v; return;
	case 6: z.left -= 2; wr8(ADDR(z.hl), v); return;
	default: z.a = v;
	}
}
static inline u32 getrp(int p) { return p == 0 ? z.bc : p == 1 ? z.de : p == 2 ? z.hl : getsp(); }
static inline void setrp(int p, u32 v)
{
	v = MASK(v);
	if (p == 0) z.bc = v; else if (p == 1) z.de = v; else if (p == 2) z.hl = v; else setsp(v);
}
static u8 cbop(u8 op, u8 v)
{
	int y = op >> 3 & 7;
	switch (op >> 6) {
	case 0: return rot(y, v);
	case 1:
		z.f = (z.f & (CF | XF | YF)) | HF | ((v & 1 << y) ? (y == 7 ? SF : 0) : ZF | PF);
		return v;
	case 2: return v & ~(1 << y);
	default: return v | 1 << y;
	}
}

static inline void step_ptr(u32 *p, int d) { *p = L ? (*p + d) & M24 : (*p & 0xFF0000) | ((*p + d) & 0xFFFF); }

static void block(u8 op)
{
	int d = op & 8 ? -1 : 1, again = 0, k = op & 7;
	u8 v;
	z.left -= 6;
	if (op == 0xB8 && L && z.bc) {		/* LDDR */
		u32 n = z.bc, s = z.hl - RAM_BASE, t = z.de - RAM_BASE;
		if (s < RAM_SIZE && t < RAM_SIZE && n <= s && n <= t) {
			u8 *p = ram + s, *q = ram + t;
			z.left -= n * 7;
			z.hl -= n; z.de -= n; z.bc = 0;
			while (n--) *q-- = *p--;
			z.f &= ~(HF | PF | NF);
			return;
		}
	}
	if (op == 0xB0 && L && z.hl - ARC_BASE < ARC_SIZE) {	/* out of the archive */
		u32 n = z.bc, s = z.hl - ARC_BASE, t = z.de - RAM_BASE;
		if (n && t < RAM_SIZE && n <= ARC_SIZE - s && n <= RAM_SIZE - t) {
			z.left -= n * 7;
			z.hl += n; z.de += n; z.bc = 0;
			memcpy(ram + t, arc + s, n);
			z.f &= ~(HF | PF | NF);
			return;
		}
	}
	if (op == 0xB0 && L) {			/* LDIR, the workhorse: do it in one go */
		u32 n = z.bc ? z.bc : 0x1000000, s = z.hl - RAM_BASE, t = z.de - RAM_BASE;
		if (s < RAM_SIZE && t < RAM_SIZE && n <= RAM_SIZE - s && n <= RAM_SIZE - t) {
			u8 *p = ram + s, *q = ram + t;
			z.left -= n * 7;
			z.hl += n; z.de += n; z.bc = 0;
			if (q > p && q - p < 4) {	/* repeating pattern */
				if (q - p == 1) {
					u8 c = *p;
					while (n && (((unsigned long)q) & 3)) { *q++ = c; n--; }
					u32 w = c * 0x01010101u;
					for (; n >= 4; n -= 4, q += 4) *(u32 *)q = w;
					while (n--) *q++ = c;
				} else
					while (n--) *q++ = *p++;
			} else {
				if (!((((unsigned long)p) ^ ((unsigned long)q)) & 3) && (q < p || q - p >= 4)) {
					while (n && (((unsigned long)q) & 3)) { *q++ = *p++; n--; }
					for (; n >= 4; n -= 4, q += 4, p += 4) *(u32 *)q = *(u32 *)p;
				}
				while (n--) *q++ = *p++;
			}
			z.f &= ~(HF | PF | NF);
			return;
		}
	}
	switch (k) {
	case 0:
		v = rd8(ADDR(z.hl));
		wr8(ADDR(z.de), v);
		step_ptr(&z.hl, d);
		step_ptr(&z.de, d);
		step_ptr(&z.bc, -1);
		again = MASK(z.bc) != 0;
		z.f = (z.f & (SF | ZF | CF | XF | YF)) | (again ? PF : 0);
		break;
	case 1: {
		v = rd8(ADDR(z.hl));
		u8 r = z.a - v;
		step_ptr(&z.hl, d);
		step_ptr(&z.bc, -1);
		again = MASK(z.bc) != 0;
		z.f = (z.f & (CF | XF | YF)) | SZ8(r) | NF | ((z.a ^ v ^ r) & HF) | (again ? PF : 0);
		again = again && r;
		break;
	}
	case 2:
		v = io_in(z.bc);
		wr8(ADDR(z.hl), v);
		step_ptr(&z.hl, d);
		rB--;
		again = rB != 0;
		z.f = (z.f & ~(ZF | NF)) | (rB ? 0 : ZF) | (v & 0x80 ? NF : 0);
		break;
	case 3:
		v = rd8(ADDR(z.hl));
		rB--;
		io_out(z.bc, v);
		step_ptr(&z.hl, d);
		again = rB != 0;
		z.f = (z.f & ~(ZF | NF)) | (rB ? 0 : ZF) | (v & 0x80 ? NF : 0);
		break;
	case 4:			/* INI2 / OUTI2 families: port address moves too */
		if (op & 0x20) {
			v = rd8(ADDR(z.hl));
			io_out(op & 16 ? z.de : z.bc, v);
		} else {
			v = io_in(op & 16 ? z.de : z.bc);
			wr8(ADDR(z.hl), v);
		}
		step_ptr(&z.hl, d);
		if (op & 16) {
			z.de = (z.de & 0xFF0000) | ((z.de + d) & 0xFFFF);
			step_ptr(&z.bc, -1);
			again = MASK(z.bc) != 0;
			z.f = (z.f & ~(ZF | NF)) | (again ? 0 : ZF) | (v & 0x80 ? NF : 0);
		} else {
			rC += d;
			rB--;
			z.f = (z.f & ~(ZF | NF)) | (rB ? 0 : ZF) | (v & 0x80 ? NF : 0);
		}
		break;
	}
	if ((op & 16) && again) {	/* run the whole instruction again, prefixes included */
		z.pc = z.adl ? (z.pc - 2 - (L != z.adl || IL != z.adl)) & M24 : (z.pc & 0xFF0000) | ((z.pc - 2 - (L != z.adl || IL != z.adl)) & 0xFFFF);
	}
}

static void ed(void)
{
	u8 op = f8(), v;
	int y = op >> 3 & 7, p = y >> 1;
	u32 a;
	z.left -= 4;
	if (op < 0x40) {
		switch (op & 7) {
		case 0: v = io_in(f8()); if (y != 6) set8(y, v); z.f = (z.f & (CF | XF | YF)) | SZ8(v) | par[v]; return;
		case 1:
			if (y == 6) { z.iy = MASK(rdw(ADDR(z.hl))); z.left -= 12; }
			else io_out(f8(), get8(y));
			return;
		case 2: a = MASK(z.ix + (s8)f8()); if (p == 3) z.ix = a; else setrp(p, a); return;
		case 3: a = MASK(z.iy + (s8)f8()); if (p == 3) z.iy = a; else setrp(p, a); return;
		case 4: v = z.a & get8(y); z.f = SZ8(v) | UND | HF | par[v]; return;
		case 6: if (y == 7) wrw(ADDR(z.hl), z.iy); z.left -= 6; return;
		case 7:
			a = ADDR(z.hl);
			z.left -= 8;
			if (y & 1) wrw(a, p == 3 ? z.ix : getrp(p));
			else if (p == 3) z.ix = MASK(rdw(a));
			else setrp(p, rdw(a));
			return;
		}
		return;
	}
	if (op >= 0x80) {
		switch (op) {
		case 0xC7: z.i = z.hl; return;
		case 0xD7: z.hl = MASK(z.i | z.mb); return;
		case 0xC3: case 0xCB: case 0xC2: case 0xCA:	/* OTIRX, OTDRX, INIRX, INDRX: port address stays in DE */
			do {
				if (op & 1) io_out(z.de, rd8(ADDR(z.hl))); else wr8(ADDR(z.hl), io_in(z.de));
				step_ptr(&z.hl, op & 8 ? -1 : 1);
				step_ptr(&z.bc, -1);
			} while (MASK(z.bc));
			z.f |= ZF;
			return;
		}
		if (op < 0xC0 && ((op & 0xE4) == 0xA0 || (op & 7) == 4))
			block(op);
		return;
	}
	switch (op & 7) {
	case 0: v = io_in(z.bc); if (y != 6) set8(y, v); z.f = (z.f & (CF | XF | YF)) | SZ8(v) | par[v]; return;
	case 1: io_out(z.bc, y == 6 ? 0 : get8(y)); return;
	case 2: adcw(getrp(p), !(y & 1)); return;
	case 3:
		a = ADDR(fw());
		z.left -= 16;
		if (y & 1) setrp(p, rdw(a)); else wrw(a, getrp(p));
		return;
	case 4:
		if (y & 1) {			/* MLT */
			a = getrp(p);
			setrp(p, (a & 255) * (a >> 8 & 255));
			return;
		}
		switch (y) {
		case 0: v = z.a; z.a = 0; alu(2, v); return;
		case 2: z.ix = MASK(z.iy + (s8)f8()); return;
		case 4: v = z.a & f8(); z.f = SZ8(v) | UND | HF | par[v]; return;
		case 6: v = f8() & io_in(rC); z.f = SZ8(v) | UND | HF | par[v]; return;
		}
		return;
	case 5:
		switch (y) {
		case 0: case 1: z.iff1 = z.iff2; ret(L != z.adl || IL != z.adl); return;
		case 2: z.iy = MASK(z.ix + (s8)f8()); return;
		case 4: a = MASK(z.ix + (s8)f8()); pushw(a); return;
		case 5: z.mb = z.a << 16; return;
		case 7: z.madl = 1; return;
		}
		return;
	case 6:
		switch (y) {
		case 0: z.im = 0; return;
		case 2: case 3: z.im = y - 1; return;
		case 4: a = MASK(z.iy + (s8)f8()); pushw(a); return;
		case 5: z.a = z.mb >> 16; return;
		case 6: z.halt = 1; return;	/* SLP */
		case 7: z.madl = 0; return;
		}
		return;
	default:
		switch (y) {
		case 0: z.i = (z.i & 0xFF00) | z.a; return;
		case 1: z.r = z.a; return;
		case 2: z.a = (u8)z.i; z.f = (z.f & (CF | XF | YF)) | SZ8(z.a) | (z.iff1 ? PF : 0); return;
		case 3: z.a = z.r; z.f = (z.f & (CF | XF | YF)) | SZ8(z.a) | (z.iff1 ? PF : 0); return;
		case 4: a = ADDR(z.hl); v = rd8(a); wr8(a, v >> 4 | z.a << 4); z.a = (z.a & 0xF0) | (v & 15); z.f = (z.f & (CF | XF | YF)) | SZ8(z.a) | par[z.a]; return;
		case 5: a = ADDR(z.hl); v = rd8(a); wr8(a, v << 4 | (z.a & 15)); z.a = (z.a & 0xF0) | v >> 4; z.f = (z.f & (CF | XF | YF)) | SZ8(z.a) | par[z.a]; return;
		}
	}
}

/* DD or FD: works on IX or IY. Opcodes that do not use the index register run as if unprefixed. */
static int indexed(u32 *ip, u32 *other)
{
	u8 op = rd8(z.pc), v;
	int y = op >> 3 & 7, n = op & 7, p = y >> 1;
	u32 a;
#define NEXT() z.pc = z.adl ? (z.pc + 1) & M24 : (z.pc & 0xFF0000) | ((z.pc + 1) & 0xFFFF)
#define EA() ADDR(*ip + (s8)f8())
#define HALF(k) ((k) == 4 ? BYTE(*ip, 1) : (k) == 5 ? BYTE(*ip, 0) : get8(k))
	z.left -= 4;
	if (op >= 0x40 && op < 0x80) {
		if (op == 0x76)
			return 0;
		if (n == 6) { NEXT(); v = rd8(EA()); set8(y, v); z.left -= 8; return 1; }
		if (y == 6) { NEXT(); a = EA(); wr8(a, get8(n)); z.left -= 6; return 1; }
		if ((n & 6) != 4 && (y & 6) != 4)
			return 0;
		NEXT();
		v = HALF(n);
		if (y == 4) BYTE(*ip, 1) = v; else if (y == 5) BYTE(*ip, 0) = v; else set8(y, v);
		return 1;
	}
	if (op >= 0x80 && op < 0xC0) {
		if (n < 4 || n == 7)
			return 0;
		NEXT();
		if (n == 6) { v = rd8(EA()); z.left -= 8; } else v = HALF(n);
		alu(y, v);
		return 1;
	}
	NEXT();
	switch (op) {
	case 0x09: case 0x19: *ip = addw(*ip, getrp(p)); return 1;
	case 0x29: *ip = addw(*ip, *ip); return 1;
	case 0x39: *ip = addw(*ip, getsp()); return 1;
	case 0x21: *ip = MASK(fw()); z.left -= 8; return 1;
	case 0x22: a = ADDR(fw()); wrw(a, *ip); z.left -= 14; return 1;
	case 0x2A: a = ADDR(fw()); *ip = MASK(rdw(a)); z.left -= 20; return 1;
	case 0x23: *ip = MASK(*ip + 1); return 1;
	case 0x2B: *ip = MASK(*ip - 1); return 1;
	case 0x24: BYTE(*ip, 1) = inc8(BYTE(*ip, 1)); return 1;
	case 0x2C: BYTE(*ip, 0) = inc8(BYTE(*ip, 0)); return 1;
	case 0x25: BYTE(*ip, 1) = dec8(BYTE(*ip, 1)); return 1;
	case 0x2D: BYTE(*ip, 0) = dec8(BYTE(*ip, 0)); return 1;
	case 0x26: BYTE(*ip, 1) = f8(); return 1;
	case 0x2E: BYTE(*ip, 0) = f8(); return 1;
	case 0x34: a = EA(); wr8(a, inc8(rd8(a))); z.left -= 10; return 1;
	case 0x35: a = EA(); wr8(a, dec8(rd8(a))); z.left -= 10; return 1;
	case 0x36: a = EA(); wr8(a, f8()); z.left -= 10; return 1;
	case 0x07: case 0x17: case 0x27: a = EA(); setrp(p, rdw(a)); z.left -= 14; return 1;
	case 0x0F: case 0x1F: case 0x2F: a = EA(); wrw(a, getrp(p)); z.left -= 10; return 1;
	case 0x31: a = EA(); a = MASK(rdw(a)); *other = a; z.left -= 14; return 1;
	case 0x37: a = EA(); a = MASK(rdw(a)); *ip = a; z.left -= 14; return 1;
	case 0x3E: a = EA(); wrw(a, *other); z.left -= 10; return 1;
	case 0x3F: a = EA(); wrw(a, *ip); z.left -= 10; return 1;
	case 0xCB:
		a = EA();
		op = f8();
		v = cbop(op, rd8(a));
		if (op >> 6 != 1)
			wr8(a, v);
		z.left -= 12;
		return 1;
	case 0xE1: *ip = MASK(popw()); z.left -= 10; return 1;
	case 0xE5: pushw(*ip); z.left -= 6; return 1;
	case 0xE3: a = ADDR(getsp()); { u32 t = rdw(a); wrw(a, *ip); *ip = L ? t : (*ip & 0xFF0000) | t; } z.left -= 16; return 1;
	case 0xE9: jump(*ip, L); return 1;
	case 0xF9: setsp(*ip); return 1;
	}
	z.pc = z.adl ? (z.pc - 1) & M24 : (z.pc & 0xFF0000) | ((z.pc - 1) & 0xFFFF);
	return 0;
}

static void daa(void)
{
	u8 v = 0, old = z.a;
	if ((old & 15) > 9 || (z.f & HF))
		v = 6;
	if (((old + v) >> 4) > 9 || (z.f & CF))
		v += 0x60;
	z.a = z.f & NF ? old - v : old + v;
	z.f = SZ8(z.a) | UND | par[z.a] | (z.f & NF) | (v >= 0x60 ? CF : 0) | ((old ^ v ^ z.a) & HF);
}

static void step(void)
{
	int suffix = 0;
	u8 op, v;
	u32 a;
	L = IL = z.adl;
	op = f8();
	z.r++;
again:
	z.left -= 8;
	switch (op) {
	/* ---- 00-3F ---- */
	case 0x00: return;
	case 0x01: z.bc = MASK(fw()); z.left -= 8; return;
	case 0x11: z.de = MASK(fw()); z.left -= 8; return;
	case 0x21: z.hl = MASK(fw()); z.left -= 8; return;
	case 0x31: setsp(fw()); z.left -= 8; return;
	case 0x02: wr8(ADDR(z.bc), z.a); return;
	case 0x12: wr8(ADDR(z.de), z.a); return;
	case 0x0A: z.a = rd8(ADDR(z.bc)); return;
	case 0x1A: z.a = rd8(ADDR(z.de)); return;
	case 0x22: a = ADDR(fw()); wrw(a, z.hl); z.left -= 14; return;
	case 0x2A: a = ADDR(fw()); z.hl = MASK(rdw(a)); z.left -= 20; return;
	case 0x32: a = ADDR(fw()); wr8(a, z.a); z.left -= 10; return;
	case 0x3A: a = ADDR(fw()); z.a = rd8(a); z.left -= 12; return;
	case 0x03: z.bc = MASK(z.bc + 1); return;
	case 0x13: z.de = MASK(z.de + 1); return;
	case 0x23: z.hl = MASK(z.hl + 1); return;
	case 0x33: setsp(getsp() + 1); return;
	case 0x0B: z.bc = MASK(z.bc - 1); return;
	case 0x1B: z.de = MASK(z.de - 1); return;
	case 0x2B: z.hl = MASK(z.hl - 1); return;
	case 0x3B: setsp(getsp() - 1); return;
	case 0x09: z.hl = addw(z.hl, z.bc); return;
	case 0x19: z.hl = addw(z.hl, z.de); return;
	case 0x29: z.hl = addw(z.hl, z.hl); return;
	case 0x39: z.hl = addw(z.hl, getsp()); return;
	case 0x04: rB = inc8(rB); return; case 0x0C: rC = inc8(rC); return;
	case 0x14: rD = inc8(rD); return; case 0x1C: rE = inc8(rE); return;
	case 0x24: rH = inc8(rH); return; case 0x2C: rL = inc8(rL); return;
	case 0x3C: z.a = inc8(z.a); return;
	case 0x34: a = ADDR(z.hl); wr8(a, inc8(rd8(a))); z.left -= 6; return;
	case 0x05: rB = dec8(rB); return; case 0x0D: rC = dec8(rC); return;
	case 0x15: rD = dec8(rD); return; case 0x1D: rE = dec8(rE); return;
	case 0x25: rH = dec8(rH); return; case 0x2D: rL = dec8(rL); return;
	case 0x3D: z.a = dec8(z.a); return;
	case 0x35: a = ADDR(z.hl); wr8(a, dec8(rd8(a))); z.left -= 6; return;
	case 0x06: rB = f8(); return; case 0x0E: rC = f8(); return;
	case 0x16: rD = f8(); return; case 0x1E: rE = f8(); return;
	case 0x26: rH = f8(); return; case 0x2E: rL = f8(); return;
	case 0x3E: z.a = f8(); return;
	case 0x36: v = f8(); wr8(ADDR(z.hl), v); return;
	case 0x07: case 0x0F: case 0x17: case 0x1F: {
		u8 k = z.f & (SF | ZF | PF);
		z.a = rot(op >> 3, z.a);
		z.f = k | UND | (z.f & CF);
		return;
	}
	case 0x27: daa(); return;
	case 0x2F: z.a = ~z.a; z.f |= HF | NF; return;
	case 0x37: z.f = (z.f & ~(HF | NF)) | CF; return;
	case 0x3F: z.f = (z.f & ~(HF | NF | CF)) | (z.f & CF ? HF : CF); return;
	case 0x08: v = z.a; z.a = z.a2; z.a2 = v; v = z.f; z.f = z.f2; z.f2 = v; return;
	case 0x10: { s8 e = f8(); if (--rB) { z.pc = z.adl ? (z.pc + e) & M24 : (z.pc & 0xFF0000) | ((z.pc + e) & 0xFFFF); z.left -= 4; } return; }
	case 0x18: case 0x20: case 0x28: case 0x30: case 0x38: {
		s8 e = f8();
		if (op == 0x18 || cond((op >> 3 & 7) - 4)) {
			z.pc = z.adl ? (z.pc + e) & M24 : (z.pc & 0xFF0000) | ((z.pc + e) & 0xFFFF);
			z.left -= 4;
		}
		return;
	}
	/* ---- width suffixes ---- */
	case 0x40: case 0x49: case 0x52: case 0x5B:
		L = op == 0x49 || op == 0x5B;
		IL = op == 0x52 || op == 0x5B;
		suffix = 1;
		op = f8();
		if (op == 0xDD || op == 0xFD || op == 0xCB || op == 0xED || (op != 0x40 && op != 0x49 && op != 0x52 && op != 0x5B))
			goto again;
		return;
	/* ---- 40-7F ---- */
	case 0x76: z.halt = 1; return;
	case 0x7E: z.a = rd8(ADDR(z.hl)); z.left -= 4; return;
	case 0x77: wr8(ADDR(z.hl), z.a); return;
	case 0x78: z.a = rB; return; case 0x79: z.a = rC; return; case 0x7A: z.a = rD; return; case 0x7B: z.a = rE; return;
	case 0x7C: z.a = rH; return; case 0x7D: z.a = rL; return;
	case 0x47: rB = z.a; return; case 0x4F: rC = z.a; return; case 0x57: rD = z.a; return; case 0x5F: rE = z.a; return;
	case 0x67: rH = z.a; return; case 0x6F: rL = z.a; return;
	/* ---- C0-FF ---- */
	case 0xC9: z.left -= 12; ret(suffix); return;
	case 0xC0: case 0xC8: case 0xD0: case 0xD8: case 0xE0: case 0xE8: case 0xF0: case 0xF8:
		if (cond(op >> 3 & 7)) { z.left -= 12; ret(suffix); }
		return;
	case 0xC3: z.left -= 12; jump(fw(), L); return;
	case 0xC2: case 0xCA: case 0xD2: case 0xDA: case 0xE2: case 0xEA: case 0xF2: case 0xFA:
		a = fw(); z.left -= 8; if (cond(op >> 3 & 7)) { z.left -= 4; jump(a, L); } return;
	case 0xCD: a = fw(); z.left -= 18; call(a, suffix); return;
	case 0xC4: case 0xCC: case 0xD4: case 0xDC: case 0xE4: case 0xEC: case 0xF4: case 0xFC:
		a = fw(); z.left -= 8; if (cond(op >> 3 & 7)) { z.left -= 10; call(a, suffix); } return;
	case 0xC1: z.bc = MASK(popw()); z.left -= 10; return;
	case 0xD1: z.de = MASK(popw()); z.left -= 10; return;
	case 0xE1: z.hl = MASK(popw()); z.left -= 10; return;
	case 0xF1: a = popw(); z.a = a >> 8; z.f = (u8)a; z.left -= 10; return;
	case 0xC5: pushw(z.bc); z.left -= 6; return;
	case 0xD5: pushw(z.de); z.left -= 6; return;
	case 0xE5: pushw(z.hl); z.left -= 6; return;
	case 0xF5: pushw(z.a << 8 | z.f); z.left -= 6; return;
	case 0xC7: case 0xCF: case 0xD7: case 0xDF: case 0xE7: case 0xEF: case 0xF7: case 0xFF:
		IL = z.adl;
		call(op & 0x38, suffix);
		return;
	case 0xCB: v = f8(); { int n = v & 7; u8 w = cbop(v, get8(n)); if (v >> 6 != 1) set8(n, w); } return;
	case 0xD3: v = f8(); io_out(z.a << 8 | v, z.a); return;
	case 0xDB: v = f8(); z.a = io_in(z.a << 8 | v); return;
	case 0xD9: a = z.bc; z.bc = z.bc2; z.bc2 = a; a = z.de; z.de = z.de2; z.de2 = a; a = z.hl; z.hl = z.hl2; z.hl2 = a; return;
	case 0xE3: a = ADDR(getsp()); { u32 t = rdw(a); wrw(a, z.hl); z.hl = L ? t : (z.hl & 0xFF0000) | t; } z.left -= 16; return;
	case 0xE9: jump(z.hl, L); return;
	case 0xEB: a = MASK(z.de); z.de = MASK(z.hl); z.hl = a; return;
	case 0xF3: z.iff1 = z.iff2 = 0; return;
	case 0xFB: z.iff1 = z.iff2 = 1; z.eiwait = 1; return;
	case 0xF9: setsp(z.hl); return;
	case 0xDD: if (indexed(&z.ix, &z.iy)) return; op = f8(); if (op == 0xDD || op == 0xFD) return; goto again;
	case 0xFD: if (indexed(&z.iy, &z.ix)) return; op = f8(); if (op == 0xDD || op == 0xFD) return; goto again;
	case 0xED: ed(); return;
	case 0xC6: case 0xCE: case 0xD6: case 0xDE: case 0xE6: case 0xEE: case 0xF6: case 0xFE: alu(op >> 3 & 7, f8()); return;
	case 0xB7: z.f = SZ8(z.a) | UND | par[z.a]; return;
	case 0xAF: z.a = 0; z.f = ZF | PF | UND; return;
	default:
		if (op < 0x80)
			set8(op >> 3 & 7, get8(op & 7));
		else
			alu(op >> 3 & 7, get8(op & 7));
	}
}

#include "fast.h"

void ez80_run(int cycles)
{
	if (!ready) {
		for (int i = 0; i < 256; i++) {
			int p = i ^ i >> 4;
			p ^= p >> 2;
			p ^= p >> 1;
			par[i] = p & 1 ? 0 : PF;
		}
		fast_tables();
		memset(ram + RAM_SIZE, 0x40, 8);
		memset(fastmem + 1024, 0x40, 8);
		memset(arc + ARC_SIZE, 0x40, 8);
		ready = 1;
	}
	z.left += cycles;
	while (z.left > 0) {
		if (z.halt) {
			z.left = 0;
			return;
		}
		z.eiwait = 0;
		if (z.pc < ROM_END && z.adl)
			rom_trap();
#ifndef NOFAST
		else if (z.adl && z.pc - RAM_BASE < RAM_SIZE)
			run_fast(ram, RAM_BASE, RAM_SIZE);
		else if (z.adl && z.pc - ARC_BASE < ARC_SIZE)
			run_fast(arc, ARC_BASE, ARC_SIZE);
		else if (z.adl && z.pc - 0xE30800u < 1024)	/* games keep their tightest loops in the cursor memory */
			run_fast(fastmem, 0xE30800, 1024);
#endif
		else
			step();
	}
}

int ez80_irq(void)
{
	if (!z.iff1)
		return 0;
	if (z.eiwait) {
		z.eiwait = 0;
		if (!(z.pc < ROM_END && z.adl))
			step();
	}
	z.halt = 0;
	z.iff1 = z.iff2 = 0;
	push24(z.pc);
	z.pc = z.im == 2 ? rd24(z.mb | (z.i & 0xFF) << 8 | 0xFF) : 0x38;
	return 1;
}
