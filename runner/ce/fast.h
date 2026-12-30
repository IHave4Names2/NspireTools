/* The everyday instructions of 24-bit code, without prefixes for the other widths. Everything else goes through step().
   Same results and same cycle counts as step(); only quicker. Included by ez80.c. */

static u8 szp[256], incf[256], decf[256];	/* sign, zero and parity; flags after INC and DEC by result */

static void fast_tables(void)
{
	for (int v = 0; v < 256; v++) {
		szp[v] = SZ8(v) | par[v];
		incf[v] = SZ8(v) | ((v & 15) ? 0 : HF) | (v == 0x80 ? PF : 0);
		decf[v] = SZ8(v) | NF | ((v & 15) == 15 ? HF : 0) | (v == 0x7F ? PF : 0);
	}
}

static __attribute__((noinline)) u32 far_read(u32 a, int n)
{
	u32 v = rd8(a);
	if (n > 1) v |= rd8(a + 1) << 8 | rd8(a + 2) << 16;
	return v;
}
static __attribute__((noinline)) void far_write(u32 a, u32 v, int n)
{
	wr8(a, (u8)v);
	if (n > 1) { wr8(a + 1, (u8)(v >> 8)); wr8(a + 2, (u8)(v >> 16)); }
}

/* runs code in the window of memory at win, which holds size bytes from address base and then eight bytes of 40h */
static void run_fast(const u8 *win, u32 base, u32 size)
{
	const u8 *p = win + (z.pc - base);
	int left = z.left;
	u32 count = 0, a, t, o;
	u8 op, v;
	int r;

#define OUT() do { z.pc = base + (u32)(p - win); z.left = left; z.r += count; } while (0)
#define GO(to) do { t = (to) & M24; if (t - base < size) p = win + (t - base); else { z.pc = t; z.left = left; z.r += count; return; } } while (0)
#define W() (p += 3, p[-3] | p[-2] << 8 | p[-1] << 16)
/* memory: RAM directly, the rest with the cycle count up to date */
#define R8(d, at) do { a = (at) & M24; o = a - RAM_BASE; if (o < RAM_SIZE) d = ram[o]; else { z.left = left; d = far_read(a, 1); left = z.left; } } while (0)
#define W8(at, x) do { a = (at) & M24; o = a - RAM_BASE; if (o < RAM_SIZE) ram[o] = (x); else { z.left = left; far_write(a, x, 1); left = z.left; } } while (0)
#define R24(d, at) do { a = (at) & M24; o = a - RAM_BASE; if (o < RAM_SIZE - 2) { const u8 *m = ram + o; d = m[0] | m[1] << 8 | m[2] << 16; } else { z.left = left; d = far_read(a, 3); left = z.left; } } while (0)
#define W24(at, x) do { u32 x_ = (x); a = (at) & M24; o = a - RAM_BASE; if (o < RAM_SIZE - 2) { u8 *m = ram + o; m[0] = (u8)x_; m[1] = (u8)(x_ >> 8); m[2] = (u8)(x_ >> 16); } else { z.left = left; far_write(a, x_, 3); left = z.left; } } while (0)
#define PUSH(x) do { z.spl = (z.spl - 3) & M24; W24(z.spl, x); } while (0)
#define POP(d) do { R24(d, z.spl); z.spl = (z.spl + 3) & M24; } while (0)
#define ADDHL(d, x) do { u32 p_ = (d) & M24, q_ = (x) & M24, r_ = p_ + q_; z.f = (z.f & (SF | ZF | PF | XF | YF)) | (r_ >> 24) | (((p_ ^ q_ ^ r_) >> 8) & HF); d = r_ & M24; } while (0)
#define ADD(x, c) do { u32 v_ = (x); r = z.a + v_ + (c); z.f = (szp[(u8)r] & (SF | ZF)) | UND | ((z.a ^ v_ ^ r) & HF) | (((z.a ^ r) & (v_ ^ r) & 0x80) >> 5) | (r >> 8); z.a = (u8)r; } while (0)
#define SUBF(x, c) do { u32 v_ = (x); r = z.a - v_ - (c); z.f = (szp[(u8)r] & (SF | ZF)) | UND | NF | ((z.a ^ v_ ^ r) & HF) | (((z.a ^ v_) & (z.a ^ r) & 0x80) >> 5) | ((r >> 8) & CF); } while (0)
#define ALU(k, x) do { switch (k) { \
	case 0: ADD(x, 0); break; case 1: ADD(x, z.f & CF); break; case 2: SUBF(x, 0); z.a = (u8)r; break; case 3: SUBF(x, z.f & CF); z.a = (u8)r; break; \
	case 4: z.a &= (x); z.f = szp[z.a] | UND | HF; break; case 5: z.a ^= (x); z.f = szp[z.a] | UND; break; case 6: z.a |= (x); z.f = szp[z.a] | UND; break; \
	default: SUBF(x, 0); } } while (0)
#define INC(x) do { x++; z.f = (z.f & (CF | XF | YF)) | incf[x]; } while (0)
#define DEC(x) do { x--; z.f = (z.f & (CF | XF | YF)) | decf[x]; } while (0)
#define JCC(c) t = W(); left -= 8; if (c) { left -= 4; GO(t); } continue
#define JRCC(c) r = (s8)*p++; if (c) { left -= 4; GO(base + (u32)(p - win) + r); } continue
#define CCC(c) t = W(); left -= 8; if (c) { u32 to = t; left -= 10; PUSH(base + (u32)(p - win)); GO(to); } continue
#define RCC(c) if (c) { u32 to; left -= 12; POP(to); GO(to); } continue
#define ALUROW(b, k) case b: ALU(k, rB); continue; case b + 1: ALU(k, rC); continue; case b + 2: ALU(k, rD); continue; case b + 3: ALU(k, rE); continue; \
	case b + 4: ALU(k, rH); continue; case b + 5: ALU(k, rL); continue; case b + 6: left -= 4; R8(v, z.hl); ALU(k, v); continue
#define LDROW(b, d) case b + 6: left -= 4; { u8 w; R8(w, z.hl); d = w; } continue

	while (left > 0) {
		op = *p++;
		count++;
		left -= 8;
		switch (op) {
		case 0x00: continue;
		case 0x01: z.bc = W(); left -= 8; continue;
		case 0x11: z.de = W(); left -= 8; continue;
		case 0x21: z.hl = W(); left -= 8; continue;
		case 0x31: z.spl = W(); left -= 8; continue;
		case 0x02: W8(z.bc, z.a); continue;
		case 0x12: W8(z.de, z.a); continue;
		case 0x0A: R8(z.a, z.bc); continue;
		case 0x1A: R8(z.a, z.de); continue;
		case 0x22: t = W(); W24(t, z.hl); left -= 14; continue;
		case 0x2A: t = W(); R24(z.hl, t); left -= 20; continue;
		case 0x32: t = W(); W8(t, z.a); left -= 10; continue;
		case 0x3A: t = W(); R8(z.a, t); left -= 12; continue;
		case 0x03: z.bc = (z.bc + 1) & M24; continue;
		case 0x13: z.de = (z.de + 1) & M24; continue;
		case 0x23: z.hl = (z.hl + 1) & M24; continue;
		case 0x33: z.spl = (z.spl + 1) & M24; continue;
		case 0x0B: z.bc = (z.bc - 1) & M24; continue;
		case 0x1B: z.de = (z.de - 1) & M24; continue;
		case 0x2B: z.hl = (z.hl - 1) & M24; continue;
		case 0x3B: z.spl = (z.spl - 1) & M24; continue;
		case 0x09: ADDHL(z.hl, z.bc); continue;
		case 0x19: ADDHL(z.hl, z.de); continue;
		case 0x29: ADDHL(z.hl, z.hl); continue;
		case 0x39: ADDHL(z.hl, z.spl); continue;
		case 0x04: INC(rB); continue; case 0x0C: INC(rC); continue; case 0x14: INC(rD); continue; case 0x1C: INC(rE); continue;
		case 0x24: INC(rH); continue; case 0x2C: INC(rL); continue; case 0x3C: INC(z.a); continue;
		case 0x05: DEC(rB); continue; case 0x0D: DEC(rC); continue; case 0x15: DEC(rD); continue; case 0x1D: DEC(rE); continue;
		case 0x25: DEC(rH); continue; case 0x2D: DEC(rL); continue; case 0x3D: DEC(z.a); continue;
		case 0x34: R8(v, z.hl); INC(v); W8(z.hl, v); left -= 6; continue;
		case 0x35: R8(v, z.hl); DEC(v); W8(z.hl, v); left -= 6; continue;
		case 0x06: rB = *p++; continue; case 0x0E: rC = *p++; continue; case 0x16: rD = *p++; continue; case 0x1E: rE = *p++; continue;
		case 0x26: rH = *p++; continue; case 0x2E: rL = *p++; continue; case 0x3E: z.a = *p++; continue;
		case 0x36: v = *p++; W8(z.hl, v); continue;
		case 0x07: v = z.a >> 7; z.a = z.a << 1 | v; z.f = (z.f & (SF | ZF | PF | XF | YF)) | v; continue;
		case 0x0F: v = z.a & 1; z.a = z.a >> 1 | v << 7; z.f = (z.f & (SF | ZF | PF | XF | YF)) | v; continue;
		case 0x17: v = z.a >> 7; z.a = z.a << 1 | (z.f & CF); z.f = (z.f & (SF | ZF | PF | XF | YF)) | v; continue;
		case 0x1F: v = z.a & 1; z.a = z.a >> 1 | (z.f & CF) << 7; z.f = (z.f & (SF | ZF | PF | XF | YF)) | v; continue;
		case 0x2F: z.a = ~z.a; z.f |= HF | NF; continue;
		case 0x37: z.f = (z.f & ~(HF | NF)) | CF; continue;
		case 0x3F: z.f = (z.f & ~(HF | NF | CF)) | (z.f & CF ? HF : CF); continue;
		case 0x08: v = z.a; z.a = z.a2; z.a2 = v; v = z.f; z.f = z.f2; z.f2 = v; continue;
		case 0xD9: a = z.bc; z.bc = z.bc2; z.bc2 = a; a = z.de; z.de = z.de2; z.de2 = a; a = z.hl; z.hl = z.hl2; z.hl2 = a; continue;
		case 0xEB: a = z.de; z.de = z.hl; z.hl = a; continue;
		case 0x10: r = (s8)*p++; if (--rB) { left -= 4; GO(base + (u32)(p - win) + r); } continue;
		case 0x18: JRCC(1); case 0x20: JRCC(!(z.f & ZF)); case 0x28: JRCC(z.f & ZF); case 0x30: JRCC(!(z.f & CF)); case 0x38: JRCC(z.f & CF);

		case 0x41: rB = rC; continue; case 0x42: rB = rD; continue; case 0x43: rB = rE; continue; case 0x44: rB = rH; continue; case 0x45: rB = rL; continue; case 0x47: rB = z.a; continue;
		case 0x48: rC = rB; continue; case 0x4A: rC = rD; continue; case 0x4B: rC = rE; continue; case 0x4C: rC = rH; continue; case 0x4D: rC = rL; continue; case 0x4F: rC = z.a; continue;
		case 0x50: rD = rB; continue; case 0x51: rD = rC; continue; case 0x53: rD = rE; continue; case 0x54: rD = rH; continue; case 0x55: rD = rL; continue; case 0x57: rD = z.a; continue;
		case 0x58: rE = rB; continue; case 0x59: rE = rC; continue; case 0x5A: rE = rD; continue; case 0x5C: rE = rH; continue; case 0x5D: rE = rL; continue; case 0x5F: rE = z.a; continue;
		case 0x60: rH = rB; continue; case 0x61: rH = rC; continue; case 0x62: rH = rD; continue; case 0x63: rH = rE; continue; case 0x65: rH = rL; continue; case 0x67: rH = z.a; continue;
		case 0x68: rL = rB; continue; case 0x69: rL = rC; continue; case 0x6A: rL = rD; continue; case 0x6B: rL = rE; continue; case 0x6C: rL = rH; continue; case 0x6F: rL = z.a; continue;
		case 0x78: z.a = rB; continue; case 0x79: z.a = rC; continue; case 0x7A: z.a = rD; continue; case 0x7B: z.a = rE; continue; case 0x7C: z.a = rH; continue; case 0x7D: z.a = rL; continue;
		LDROW(0x40, rB); LDROW(0x48, rC); LDROW(0x50, rD); LDROW(0x58, rE); LDROW(0x60, rH); LDROW(0x68, rL);
		case 0x7E: left -= 4; R8(z.a, z.hl); continue;
		case 0x70: left -= 2; W8(z.hl, rB); continue; case 0x71: left -= 2; W8(z.hl, rC); continue; case 0x72: left -= 2; W8(z.hl, rD); continue;
		case 0x73: left -= 2; W8(z.hl, rE); continue; case 0x74: left -= 2; W8(z.hl, rH); continue; case 0x75: left -= 2; W8(z.hl, rL); continue;
		case 0x77: W8(z.hl, z.a); continue;

		ALUROW(0x80, 0); case 0x87: v = z.a; ALU(0, v); continue;
		ALUROW(0x88, 1); case 0x8F: v = z.a; ALU(1, v); continue;
		ALUROW(0x90, 2); case 0x97: v = z.a; ALU(2, v); continue;
		ALUROW(0x98, 3); case 0x9F: v = z.a; ALU(3, v); continue;
		ALUROW(0xA0, 4); case 0xA7: z.f = szp[z.a] | UND | HF; continue;
		ALUROW(0xA8, 5); case 0xAF: z.a = 0; z.f = ZF | PF | UND; continue;
		ALUROW(0xB0, 6); case 0xB7: z.f = szp[z.a] | UND; continue;
		ALUROW(0xB8, 7); case 0xBF: v = z.a; ALU(7, v); continue;
		case 0xC6: v = *p++; ALU(0, v); continue; case 0xCE: v = *p++; ALU(1, v); continue; case 0xD6: v = *p++; ALU(2, v); continue; case 0xDE: v = *p++; ALU(3, v); continue;
		case 0xE6: v = *p++; ALU(4, v); continue; case 0xEE: v = *p++; ALU(5, v); continue; case 0xF6: v = *p++; ALU(6, v); continue; case 0xFE: v = *p++; ALU(7, v); continue;

		case 0xC3: left -= 12; t = W(); GO(t); continue;
		case 0xC2: JCC(!(z.f & ZF)); case 0xCA: JCC(z.f & ZF); case 0xD2: JCC(!(z.f & CF)); case 0xDA: JCC(z.f & CF);
		case 0xE2: JCC(!(z.f & PF)); case 0xEA: JCC(z.f & PF); case 0xF2: JCC(!(z.f & SF)); case 0xFA: JCC(z.f & SF);
		case 0xCD: { u32 to = W(); left -= 18; PUSH(base + (u32)(p - win)); GO(to); continue; }
		case 0xC4: CCC(!(z.f & ZF)); case 0xCC: CCC(z.f & ZF); case 0xD4: CCC(!(z.f & CF)); case 0xDC: CCC(z.f & CF);
		case 0xE4: CCC(!(z.f & PF)); case 0xEC: CCC(z.f & PF); case 0xF4: CCC(!(z.f & SF)); case 0xFC: CCC(z.f & SF);
		case 0xC9: RCC(1);
		case 0xC0: RCC(!(z.f & ZF)); case 0xC8: RCC(z.f & ZF); case 0xD0: RCC(!(z.f & CF)); case 0xD8: RCC(z.f & CF);
		case 0xE0: RCC(!(z.f & PF)); case 0xE8: RCC(z.f & PF); case 0xF0: RCC(!(z.f & SF)); case 0xF8: RCC(z.f & SF);
		case 0xE9: GO(z.hl); continue;
		case 0xC1: POP(z.bc); left -= 10; continue; case 0xD1: POP(z.de); left -= 10; continue; case 0xE1: POP(z.hl); left -= 10; continue;
		case 0xF1: POP(t); z.a = t >> 8; z.f = (u8)t; left -= 10; continue;
		case 0xC5: PUSH(z.bc); left -= 6; continue; case 0xD5: PUSH(z.de); left -= 6; continue; case 0xE5: PUSH(z.hl); left -= 6; continue;
		case 0xF5: PUSH(z.a << 8 | z.f); left -= 6; continue;
		case 0xF9: z.spl = z.hl & M24; continue;

		case 0xDD: case 0xFD: {
			u32 *ip = op == 0xDD ? &z.ix : &z.iy;
#define EAF (*ip + (s8)p[1])
			switch (p[0]) {
			case 0x07: left -= 18; R24(z.bc, EAF); break; case 0x17: left -= 18; R24(z.de, EAF); break; case 0x27: left -= 18; R24(z.hl, EAF); break;
			case 0x0F: left -= 14; W24(EAF, z.bc); break; case 0x1F: left -= 14; W24(EAF, z.de); break; case 0x2F: left -= 14; W24(EAF, z.hl); break;
			case 0x31: left -= 18; R24(t, EAF); if (op == 0xDD) z.iy = t; else z.ix = t; break;
			case 0x37: left -= 18; R24(t, EAF); *ip = t; break;
			case 0x3E: left -= 14; W24(EAF, op == 0xDD ? z.iy : z.ix); break;
			case 0x3F: left -= 14; W24(EAF, *ip); break;
			case 0x46: left -= 12; R8(v, EAF); rB = v; break; case 0x4E: left -= 12; R8(v, EAF); rC = v; break;
			case 0x56: left -= 12; R8(v, EAF); rD = v; break; case 0x5E: left -= 12; R8(v, EAF); rE = v; break;
			case 0x66: left -= 12; R8(v, EAF); rH = v; break; case 0x6E: left -= 12; R8(v, EAF); rL = v; break;
			case 0x7E: left -= 12; R8(z.a, EAF); break;
			case 0x70: left -= 10; W8(EAF, rB); break; case 0x71: left -= 10; W8(EAF, rC); break; case 0x72: left -= 10; W8(EAF, rD); break;
			case 0x73: left -= 10; W8(EAF, rE); break; case 0x74: left -= 10; W8(EAF, rH); break; case 0x75: left -= 10; W8(EAF, rL); break;
			case 0x77: left -= 10; W8(EAF, z.a); break;
			case 0x34: left -= 14; R8(v, EAF); INC(v); W8(EAF, v); break;
			case 0x35: left -= 14; R8(v, EAF); DEC(v); W8(EAF, v); break;
			case 0x36: left -= 14; W8(EAF, p[2]); p += 3; continue;
			case 0x86: left -= 12; R8(v, EAF); ALU(0, v); break; case 0x96: left -= 12; R8(v, EAF); ALU(2, v); break;
			case 0xA6: left -= 12; R8(v, EAF); ALU(4, v); break; case 0xB6: left -= 12; R8(v, EAF); ALU(6, v); break; case 0xBE: left -= 12; R8(v, EAF); ALU(7, v); break;
			case 0x21: left -= 12; p++; t = W(); *ip = t; continue;
			case 0x23: left -= 4; *ip = (*ip + 1) & M24; p++; continue;
			case 0x2B: left -= 4; *ip = (*ip - 1) & M24; p++; continue;
			case 0x09: left -= 4; ADDHL(*ip, z.bc); p++; continue;
			case 0x19: left -= 4; ADDHL(*ip, z.de); p++; continue;
			case 0x39: left -= 4; ADDHL(*ip, z.spl); p++; continue;
			case 0xE1: left -= 14; POP(t); *ip = t; p++; continue;
			case 0xE5: left -= 10; PUSH(*ip); p++; continue;
			case 0xE9: left -= 4; GO(*ip); continue;
			case 0xF9: left -= 4; z.spl = *ip & M24; p++; continue;
			default: goto other;
			}
			p += 2;
			continue;
		}
		case 0xED:
			switch (p[0]) {
			case 0x02: z.bc = (z.ix + (s8)p[1]) & M24; break; case 0x12: z.de = (z.ix + (s8)p[1]) & M24; break;
			case 0x22: z.hl = (z.ix + (s8)p[1]) & M24; break; case 0x32: z.ix = (z.ix + (s8)p[1]) & M24; break;
			case 0x03: z.bc = (z.iy + (s8)p[1]) & M24; break; case 0x13: z.de = (z.iy + (s8)p[1]) & M24; break;
			case 0x23: z.hl = (z.iy + (s8)p[1]) & M24; break; case 0x33: z.iy = (z.iy + (s8)p[1]) & M24; break;
			case 0x07: left -= 12; R24(z.bc, z.hl); p++; continue; case 0x17: left -= 12; R24(z.de, z.hl); p++; continue;
			case 0x27: left -= 12; R24(t, z.hl); z.hl = t; p++; continue;
			case 0x0F: left -= 12; W24(z.hl, z.bc); p++; continue; case 0x1F: left -= 12; W24(z.hl, z.de); p++; continue;
			case 0x2F: left -= 12; W24(z.hl, z.hl); p++; continue;
			case 0x42: case 0x52: case 0x62: case 0x72: {	/* SBC HL */
				u32 x = z.hl & M24, y = (p[0] == 0x42 ? z.bc : p[0] == 0x52 ? z.de : p[0] == 0x62 ? z.hl : z.spl) & M24, q = x - y - (z.f & CF), m = x ^ y;
				z.f = UND | ((q >> 16) & SF) | (q & M24 ? 0 : ZF) | (q >> 24 & 1) | (((m ^ q) >> 8) & HF) | NF | (m & (x ^ q)) >> 23 << 2;
				z.hl = q & M24;
				left -= 4; p++; continue;
			}
			case 0x4B: left -= 20; p++; t = W(); R24(z.bc, t); continue; case 0x5B: left -= 20; p++; t = W(); R24(z.de, t); continue;
			case 0x43: left -= 20; p++; t = W(); W24(t, z.bc); continue; case 0x53: left -= 20; p++; t = W(); W24(t, z.de); continue;
			case 0x4C: z.bc = rB * rC; left -= 4; p++; continue; case 0x5C: z.de = rD * rE; left -= 4; p++; continue; case 0x6C: z.hl = rH * rL; left -= 4; p++; continue;
			default: goto other;
			}
			left -= 4;
			p += 2;
			continue;
		case 0xCB:
			op = *p;
			switch (op & 7) {
			case 0: v = rB; break; case 1: v = rC; break; case 2: v = rD; break; case 3: v = rE; break; case 4: v = rH; break; case 5: v = rL; break;
			case 6: goto other;
			default: v = z.a;
			}
			p++;
			v = cbop(op, v);
			if (op >> 6 == 1) continue;
			switch (op & 7) {
			case 0: rB = v; break; case 1: rC = v; break; case 2: rD = v; break; case 3: rE = v; break; case 4: rH = v; break; case 5: rL = v; break;
			default: z.a = v;
			}
			continue;
		default:
other:			/* the general way */
			p--;
			left += 8;
			count--;
			OUT();
			step();
			if (z.left <= 0 || z.halt || !z.adl || z.pc - base >= size)
				return;
			z.eiwait = 0;
			left = z.left;
			p = win + (z.pc - base);
			count = 0;
		}
	}
	OUT();
}
