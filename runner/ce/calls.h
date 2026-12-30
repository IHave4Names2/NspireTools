/* The boot and system routines, by address (names from the community's ti84pce.inc). Returns 0 when done, 1 to wait, 2 if it moved the program counter. */

static u32 strtok_at, fg_buf;

static int cret(u32 v) { z.hl = v & 0xFFFFFF; return 0; }

#define FARG(i) (arg(i) | arg((i) + 1) << 24)
static int lower(int c) { c &= 255; return c >= 'A' && c <= 'Z' ? c + 32 : c; }
static u32 m_atof(u32 p, u32 end)
{
	u32 r = 0, scale = 0x3F800000;
	int neg = 0, dot = 0;
	while (rd8(p) == ' ') p++;
	if (rd8(p) == '-') { neg = 1; p++; } else if (rd8(p) == '+') p++;
	for (;; p++) {
		u8 c = rd8(p);
		if (c == '.' && !dot) dot = 1;
		else if (c >= '0' && c <= '9') { r = f_add(f_mul(r, 0x41200000), f_from(c - '0', 0)); if (dot) scale = f_mul(scale, 0x41200000); }
		else break;
	}
	if (end) wr24(end, p);
	r = f_div(r, scale);
	return neg ? FNEG(r) : r;
}

static u32 rtc_part(u32 mod, u32 div) { u32 rest; udiv(rtc_sec, mod, &rest); return udiv(rest, div, 0); }
static u32 days_from(int y, int m, int d)	/* days since 1970 of a date from 1970 on */
{
	static const u16 before[12] = { 0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334 };
	u32 n = d - 1 + before[m >= 1 && m <= 12 ? m - 1 : 0];
	if (m > 2 && !(y & 3)) n++;
	for (int i = 1970; i < y && i < 2100; i++) n += i & 3 ? 365 : 366;
	return n;
}
static void date_of(u32 n, int *d, int *m, u32 *y)
{
	*y = 1970;
	while (n >= (*y & 3 ? 365 : 366)) n -= *y & 3 ? 365 : 366, ++*y;
	for (*m = 12; *m > 1 && days_from(*y, *m, 1) > days_from(*y, 1, 1) + n; --*m) ;
	*d = n + 1 - (days_from(*y, *m, 1) - days_from(*y, 1, 1));
}

static int bootcall(u32 pc)
{
	u32 a, b, n;
	int r, s;
	switch (pc) {
	case 0x38:					/* the system's interrupt handler */
		ic.stat &= ~(I_OS | I_KEY | I_ON);
		if (ic.stat & I_LCD) { lcd.ris = 0; ic.stat &= ~I_LCD; }
		ic.stat &= ~(I_T1 | I_T2 | I_T3);
		keypad_scan();
		z.iff1 = z.iff2 = 1;
		return 0;
	case 0x08: memmove(&M(OP2), &M(OP1), 11); return 0;
	case 0x10: found(vat_find(M(OP1), &M(OP1 + 1))); return 0;
	case 0x18: fpush(OP1); return 0;
	case 0x20: for (a = 0; a < 9; a++) M(OP1 + a) = rd8(z.hl + a); z.hl += 9; z.de = OP1 + 9; z.bc = 0; return 0;

	/* C library, arguments on the stack */
	case 0x09C: for (a = arg(0), n = arg(2); n; n--, a++) if (rd8(a) == (u8)arg(1)) return cret(a); return cret(0);
	case 0x0A0: for (a = arg(0), b = arg(1), n = arg(2); n; n--, a++, b++) if ((r = rd8(a) - rd8(b))) return cret(r); return cret(0);
	case 0x0A4: case 0x0A8: copy(arg(0), arg(1), arg(2)); z.left -= arg(2) * 7; return cret(arg(0));
	case 0x0AC: set(arg(0), arg(1), arg(2)); z.left -= arg(2) * 7; return cret(arg(0));
	case 0x0B0: set(arg(0), 0, arg(1)); z.left -= arg(1) * 7; return cret(arg(0));
	case 0x0B4: return cret(format(0, arg(0), z.spl + 6, 1));
	case 0x0BC: return cret(format(arg(0), arg(1), z.spl + 9, 0));
	case 0x0B8:					/* setjmp: IX, SP, return address */
		a = arg(0); wr24(a, z.ix); wr24(a + 3, z.spl + 3); wr24(a + 6, rd24(z.spl)); return cret(0);
	case 0x098:					/* longjmp */
		a = arg(0); b = arg(1); z.ix = rd24(a); z.spl = rd24(a + 3); z.pc = rd24(a + 6); cret(b ? b : 1); return 2;
	case 0x0C0: a = arg(0); copy(a + clen(a), arg(1), clen(arg(1)) + 1); return cret(a);
	case 0x0C4: for (a = arg(0);; a++) { if (rd8(a) == (u8)arg(1)) return cret(a); if (!rd8(a)) return cret(0); }
	case 0x0C8: return cret(ccmp(arg(0), arg(1), 0xFFFFFF));
	case 0x0CC: copy(arg(0), arg(1), clen(arg(1)) + 1); return cret(arg(0));
	case 0x0D0: case 0x0E4: case 0x0EC:		/* strcspn, strpbrk, strspn */
		for (a = arg(0); rd8(a); a++) {
			for (b = arg(1); rd8(b) && rd8(b) != rd8(a); b++) ;
			if ((rd8(b) != 0) == (pc != 0x0EC)) break;
		}
		return cret(pc == 0x0E4 ? (rd8(a) ? a : 0) : a - arg(0));
	case 0x0D4: return cret(clen(arg(0)));
	case 0x0D8: a = arg(0) + clen(arg(0)); b = arg(1); for (n = arg(2); n && rd8(b); n--) wr8(a++, rd8(b++)); wr8(a, 0); return cret(arg(0));
	case 0x0DC: return cret(ccmp(arg(0), arg(1), arg(2)));
	case 0x0E0: a = arg(0); b = arg(1); for (n = arg(2); n; n--) { wr8(a++, rd8(b)); if (rd8(b)) b++; } return cret(arg(0));
	case 0x0E8: for (a = arg(0), b = 0;; a++) { if (rd8(a) == (u8)arg(1)) b = a; if (!rd8(a)) return cret(b); }
	case 0x0F0: n = clen(arg(1)); for (a = arg(0);; a++) { if (!ccmp(a, arg(1), n)) return cret(a); if (!rd8(a)) return cret(0); }
	case 0x0F4:
		a = arg(0) ? arg(0) : strtok_at;
		if (!a) return cret(0);
		for (;; a++) { for (b = arg(1); rd8(b) && rd8(b) != rd8(a); b++) ; if (!rd8(b)) break; }
		if (!rd8(a)) { strtok_at = 0; return cret(0); }
		n = a;
		for (;; a++) { for (b = arg(1); rd8(b) && rd8(b) != rd8(a); b++) ; if (rd8(b) || !rd8(a)) break; }
		if (rd8(a)) { wr8(a, 0); strtok_at = a + 1; } else strtok_at = 0;
		return cret(n);
	case 0x0F8: return 0;
	/* switch tables that follow the call: a count, then value and address pairs (or addresses only), then the default */
	case 0x110: case 0x124: n = 1; goto cases;
	case 0x114: n = 2; goto cases;
	case 0x11C: n = 3;
cases:		a = pop24(); r = rd16(a); a += 2;
		for (; r; r--, a += n + 3) {
			b = rd24(a) & (0xFFFFFF >> (24 - 8 * n));
			if (b == (n == 1 ? z.a : n == 2 ? z.hl & 0xFFFF : z.hl)) { a += n; break; }
		}
		z.pc = rd24(a); z.left -= 200; return 2;
	case 0x210:					/* consecutive values: a count, the first value, addresses, the default */
		a = pop24(); n = rd16(a); b = (z.hl - rd24(a + 2)) & 0xFFFFFF;
		z.pc = rd24(a + 5 + 3 * (b < n ? b : n)); z.left -= 60; return 2;
	case 0x598: rtc_sec = days_from(arg(2) & 0xFFFF, arg(1) & 255, arg(0) & 255) * 86400 + rtc_part(86400, 1); return 0;	/* boot_SetDate */
	case 0x5A8: date_of(udiv(rtc_sec, 86400, 0), &r, &s, &n); wr8(arg(0), r); wr8(arg(1), s); wr16(arg(2), n); return 0;
	case 0x5B0: wr8(arg(0), rtc_part(60, 1)); wr8(arg(1), rtc_part(3600, 60)); wr8(arg(2), rtc_part(86400, 3600)); return 0;

	/* arithmetic helpers of the C compiler */
	case 0x100: z.a = rB > 7 ? 0 : z.a << rB; return 0;
	case 0x104: z.a = rB > 7 ? 0 : z.a >> rB; return 0;
	case 0x12C: case 0x130:				/* frameset: the return address is under the new frame */
		a = pop24(); push24(z.ix); z.ix = z.spl;
		if (pc == 0x12C) z.spl = (z.spl + z.hl) & 0xFFFFFF;
		z.de = z.hl; z.hl = a; z.pc = a; return 2;
	case 0x134: z.hl &= z.bc; szflags(z.hl, 24); return 0;
	case 0x138: szflags(z.hl, 24); return 0;
	case 0x13C: z.hl = sdiv(sx24(z.hl), sx24(z.bc), 0) & 0xFFFFFF; return 0;
	case 0x140: z.hl = udiv(z.hl, z.bc, 0) & 0xFFFFFF; return 0;
	case 0x144: a = udiv(z.hl, z.bc, &b); z.de = a & 0xFFFFFF; z.hl = b; return 0;
	case 0x150: z.hl = (z.hl * z.a) & 0xFFFFFF; return 0;
	case 0x154: case 0x158: z.hl = (z.hl * z.bc) & 0xFFFFFF; return 0;
	case 0x15C: z.pc = z.iy; return 2;		/* indcall */
	case 0x160: z.hl = -z.hl & 0xFFFFFF; return 0;
	case 0x164: z.hl = ~z.hl & 0xFFFFFF; return 0;
	case 0x168: z.hl |= z.bc; szflags(z.hl, 24); return 0;
	case 0x16C: sdiv(sx24(z.hl), sx24(z.bc), &r); z.hl = r & 0xFFFFFF; return 0;
	case 0x170: udiv(z.hl, z.bc, &b); z.hl = b; return 0;
	case 0x174: z.hl = rC > 23 ? 0 : (z.hl << rC) & 0xFFFFFF; return 0;
	case 0x178: z.hl = z.a > 23 ? 0 : (z.hl << z.a) & 0xFFFFFF; return 0;
	case 0x17C: z.hl = (sx24(z.hl) >> (rC > 23 ? 23 : rC)) & 0xFFFFFF; return 0;
	case 0x180: z.hl = (sx24(z.hl) >> (z.a > 23 ? 23 : z.a)) & 0xFFFFFF; return 0;
	case 0x184: z.hl = rC > 23 ? 0 : z.hl >> rC; return 0;
	case 0x188: z.hl = z.a > 23 ? 0 : z.hl >> z.a; return 0;
	case 0x194: z.a = z.bc >> 23 ? 0xFF : 0; return 0;
	case 0x198: z.hl ^= z.bc; szflags(z.hl, 24); return 0;
	case 0x19C: euhl(EUHL + AUBC); return 0;
	case 0x1A0: euhl(EUHL + z.a); return 0;
	case 0x1A4: euhl(EUHL & AUBC); return 0;
	case 0x1A8: case 0x1AC: cmpflags(EUHL, AUBC); return 0;
	case 0x1B0: szflags(EUHL, 32); return 0;
	case 0x1B4: euhl(sdiv(EUHL, AUBC, 0)); return 0;
	case 0x1B8: euhl(udiv(EUHL, AUBC, 0)); return 0;
	case 0x1BC: a = udiv(EUHL, AUBC, &b); BYTE(z.iy, 1) = z.a; BYTE(z.iy, 0) = 0; z.ix = a & 0xFFFFFF; rE = a >> 24; z.hl = b & 0xFFFFFF; z.a = b >> 24; return 0;
	case 0x1C8: case 0x1CC: euhl(EUHL * AUBC); return 0;
	case 0x1D0: euhl(-EUHL); return 0;
	case 0x1D4: euhl(~EUHL); return 0;
	case 0x1D8: euhl(EUHL | AUBC); return 0;
	case 0x1DC: sdiv(EUHL, AUBC, &r); euhl(r); return 0;
	case 0x1E0: udiv(EUHL, AUBC, &b); euhl(b); return 0;
	case 0x1E4: aubc(rL > 31 ? 0 : AUBC << rL); return 0;
	case 0x1E8: aubc((int)AUBC >> (rL > 31 ? 31 : rL)); return 0;
	case 0x1EC: aubc(rL > 31 ? 0 : AUBC >> rL); return 0;
	case 0x1F8: euhl(EUHL - AUBC); return 0;
	case 0x1FC: euhl(EUHL ^ AUBC); return 0;
	case 0x200: z.hl = z.hl & z.bc & 0xFFFF; szflags(z.hl, 16); return 0;
	case 0x204: szflags(z.hl & 0xFFFF, 16); return 0;
	case 0x208: z.hl = sdiv(sx16(z.hl), sx16(z.bc), 0) & 0xFFFF; return 0;
	case 0x20C: z.hl = udiv(z.hl & 0xFFFF, z.bc & 0xFFFF, 0) & 0xFFFF; return 0;
	case 0x218: if (z.f & PF) z.f ^= SF; return 0;
	case 0x224: case 0x228: z.hl = (z.hl * z.bc) & 0xFFFF; return 0;
	case 0x22C: z.hl = -z.hl & 0xFFFF; return 0;
	case 0x230: z.hl = ~z.hl & 0xFFFF; return 0;
	case 0x234: z.hl = (z.hl | z.bc) & 0xFFFF; szflags(z.hl, 16); return 0;
	case 0x238: sdiv(sx16(z.hl), sx16(z.bc), &r); z.hl = r & 0xFFFF; return 0;
	case 0x23C: udiv(z.hl & 0xFFFF, z.bc & 0xFFFF, &b); z.hl = b; return 0;
	case 0x240: z.hl = rC > 15 ? 0 : (z.hl << rC) & 0xFFFF; return 0;
	case 0x244: z.hl = z.a > 15 ? 0 : (z.hl << z.a) & 0xFFFF; return 0;
	case 0x248: z.hl = (sx16(z.hl) >> (rC > 15 ? 15 : rC)) & 0xFFFF; return 0;
	case 0x24C: z.hl = (sx16(z.hl) >> (z.a > 15 ? 15 : z.a)) & 0xFFFF; return 0;
	case 0x250: z.hl = rC > 15 ? 0 : (z.hl & 0xFFFF) >> rC; return 0;
	case 0x254: z.hl = z.a > 15 ? 0 : (z.hl & 0xFFFF) >> z.a; return 0;
	case 0x260: z.hl = sx16(z.bc) & 0xFFFFFF; return 0;
	case 0x264: z.hl = z.bc & 0xFFFF; return 0;
	case 0x268: z.hl = (z.hl ^ z.bc) & 0xFFFF; szflags(z.hl, 16); return 0;

	/* floating point: E:HL and A:BC in, A:BC out */
	case 0x270: aubc(f_add(AUBC, EUHL)); z.left -= 1500; return 0;
	case 0x274: s = f_cmp(EUHL, AUBC); z.f = s == 0 ? ZF : s < 0 ? SF | CF : 0; return 0;
	case 0x278: aubc(f_div(AUBC, EUHL)); z.left -= 5000; return 0;
	case 0x27C: aubc(f_to(AUBC)); z.left -= 800; return 0;
	case 0x280: aubc(f_from(AUBC, 1)); z.left -= 800; return 0;
	case 0x284: aubc(f_from(AUBC, 0)); z.left -= 800; return 0;
	case 0x288: aubc(f_mul(AUBC, EUHL)); z.left -= 2000; return 0;
	case 0x28C: aubc(AUBC ^ 0x80000000u); return 0;
	case 0x290: aubc(f_add(AUBC, EUHL ^ 0x80000000u)); z.left -= 1500; return 0;
	case 0x298: a = f_sqrt(arg(0) | arg(1) << 24); euhl(a); return 0;
	case 0x2B8: aubc(f_from(sx24(z.bc), 0)); return 0;			/* int to float */

	case 0x374: set(vRam, 0xFF, 153600); return 0;
	case 0x3B4: z.left -= 480000; return 0;
	case 0x3B8: z.left -= z.a * 480000; return 0;
	case 0x084: z.a = 1; return 0;
	case 0x080: z.a = 5; return 0;
	case 0x3A0: case 0x3A8: case 0x39C: case 0x3A4: case 0x3AC: case 0x4F0: case 0x4F4: case 0x4F8: case 0x2F0: case 0x2CC: return 0;
	case 0x3B0: z.a = 4; return 0;
	case 0x148: z.hl = rd24((z.ix + z.bc) & 0xFFFFFF); return 0;		/* locals far from the frame pointer */
	case 0x14C: z.hl = rd24((z.iy + z.bc) & 0xFFFFFF); return 0;
	case 0x18C: wr24((z.ix + z.bc) & 0xFFFFFF, z.hl); return 0;
	case 0x190: wr24((z.iy + z.bc) & 0xFFFFFF, z.hl); return 0;
	case 0x1C0: case 0x1C4: a = ((pc == 0x1C0 ? z.ix : z.iy) + z.bc) & 0xFFFFFF; euhl(rd24(a) | (u32)rd8(a + 3) << 24); return 0;
	case 0x1F0: case 0x1F4: a = ((pc == 0x1F0 ? z.ix : z.iy) + z.bc) & 0xFFFFFF; wr24(a, z.hl); wr8(a + 3, rE); return 0;
	case 0x21C: case 0x220: z.hl = rd16(((pc == 0x21C ? z.ix : z.iy) + z.bc) & 0xFFFFFF); return 0;
	case 0x258: case 0x25C: wr16(((pc == 0x258 ? z.ix : z.iy) + z.bc) & 0xFFFFFF, z.hl); return 0;
	case 0x0FC: z.a = rd8((z.iy + z.bc) & 0xFFFFFF); return 0;
	case 0x108: wr8((z.iy + z.bc) & 0xFFFFFF, z.a); return 0;
	case 0x10C: wr8((z.ix + z.bc) & 0xFFFFFF, z.a); return 0;
	case 0x348: z.hl = (z.de & 0xFFFF) * z.a; return 0;			/* Mult16By8 */
	case 0x34C: z.hl = udiv(z.hl & 0xFFFF, z.a, &b); z.a = b; return 0;	/* Div16By8 */
	case 0x3D0: case 0x3D4: keypad_scan(); return 0;
	case 0x3CC: z.a = 0; z.f |= ZF; return 0;
	}
	note_unknown(pc);
	return 0;
}

#define OPMOVE(a, to, from) case a: memmove(&M(to), &M(from), 11); return 0;
#define OPSWAP(a, p, q) case a: memcpy(t, &M(p), 11); memcpy(&M(p), &M(q), 11); memcpy(&M(q), t, 11); return 0;

static int syscall(u32 pc)
{
	u32 a, b, n;
	int x, y;
	u8 t[12];
	switch (pc) {
	/* screen */
	case 0x20808: case 0x2080C: case 0x21A10: clear_lcd(); z.left -= 300000; return 0;	/* ClrLCDFull, ClrLCD, ClrLCDAll */
	case 0x20810: case 0x20814: clear_lcd(); clear_text(); z.left -= 300000; return 0;	/* ClrScrn(Full) */
	case 0x20818: clear_text(); return 0;
	case 0x20828: M(curRow) = M(curCol) = 0; return 0;
	case 0x20820: for (x = M(curCol); x < 26; x++) put_big(' ', M(curRow), x); return 0;
	case 0x207B4: put_big(z.a, M(curRow), M(curCol)); z.left -= 4000; return 0;	/* PutMap */
	case 0x207B8: putc_(z.a); z.left -= 4000; return 0;
	case 0x207C0: a = puts_(z.hl); z.left -= (a - z.hl) * 4000; z.hl = a; return 0;
	case 0x207C8: for (x = rd8(z.hl++); x; x--) putc_(rd8(z.hl++)); return 0;
	case 0x207F0: newline(); return 0;
	case 0x21EE0: case 0x207BC:							/* DispHL */
		x = op_digits(pc == 0x207BC ? z.hl & 0xFFFF : z.hl, (char *)t);
		for (y = x; y < (pc == 0x207BC ? 5 : 8); y++) putc_(' ');
		for (y = 0; y < x; y++) putc_(t[y]);
		return 0;
	case 0x20830: case 0x21F44: case 0x21B40: vput(z.a); z.left -= 2500; return 0;
	case 0x20834: a = vputs(z.hl); z.left -= (a - z.hl) * 2500; z.hl = a; return 0;
	case 0x20838: for (x = rB; x; x--) vput(rd8(z.hl++)); return 0;
	case 0x21A3C: case 0x21500: case 0x21B0C: case 0x21AB4: case 0x21F68: return 0;	/* the status bar */
	case 0x20844: case 0x20848: return 0;
	case 0x21A28: wr16(drawFG, 0); return 0;
	case 0x21BC8: wr16(drawBG, 0xFFFF); return 0;
	case 0x21D2C: case 0x21D30: a = puts_(arg(0)); z.a = z.f & CF; return cret(z.a);
	case 0x21D38: a = getkey(); if (!a) return 1; return cret(a);
	case 0x21D3C: z.a = M(kbdScanCode); M(kbdScanCode) = 0; z.left -= 300; return cret(z.a);
	case 0x21E00: case 0x22178: wr24(penCol, arg(1)); M(penRow) = arg(2); vputs(arg(0)); return cret(rd24(penCol));
	case 0x21E14: return cret(12);
	case 0x21E18: for (a = arg(0), n = 0; rd8(a); a++) n += small_width(rd8(a)); return cret(n);
	case 0x21FA4: z.bc = small_width(z.a); return 0;
	case 0x21E20: wr16(drawBG, arg(0)); return 0;
	case 0x21E24: wr16(drawFG, arg(0)); return 0;
	case 0x21EE8: return cret(col(drawFG));
	case 0x21E28: fg_buf = arg(0); return 0;
	case 0x21EEC: return cret(fg_buf);
	case 0x21220: fill(z.hl & 0x1FF, rB, z.de & 0x1FF, rC, col(fillColor)); return 0;	/* FillRect */
	case 0x20B78: line(z.hl, rB, z.de, rC, col(drawFG)); return 0;

	/* keys */
	case 0x2014C: z.a = M(kbdScanCode); M(kbdScanCode) = 0; setf(ZF, !z.a); z.left -= 300; return 0;
	case 0x20148: return 0;
	case 0x20D8C: case 0x20868: case 0x21488: a = getkey(); if (!a) return 1; z.a = a; return 0;
	case 0x20160: case 0x20164: case 0x20154: case 0x20790: case 0x2012C: case 0x20768: leave(); return 0;	/* back to the home screen, or an error */
	case 0x20798: case 0x2079C: case 0x21C78: case 0x21C7C: return 0;	/* error handlers: nothing here raises errors */
	case 0x21134: case 0x21138: case 0x21144: return 0;

	/* memory */
	case 0x21D48: setf(ZF, !z.bc); return 0; case 0x21D4C: setf(ZF, !z.de); return 0; case 0x21D50: setf(ZF, !z.hl); return 0;
	case 0x21D54: z.a = z.bc >> 16; return 0; case 0x21D58: z.a = z.de >> 16; return 0; case 0x21D5C: z.a = z.hl >> 16; return 0;
	case 0x21D60: BYTE(z.bc, 2) = z.a; return 0; case 0x21D64: BYTE(z.bc, 2) = rB; return 0;
	case 0x21D68: BYTE(z.de, 2) = z.a; return 0; case 0x21D6C: BYTE(z.de, 2) = rB; return 0;
	case 0x21D70: BYTE(z.hl, 2) = z.a; return 0; case 0x21D74: BYTE(z.hl, 2) = rB; return 0;
	case 0x21D78: BYTE(z.bc, 2) = rB >> 7 ? 0xFF : 0; return 0; case 0x21D7C: BYTE(z.de, 2) = rD >> 7 ? 0xFF : 0; return 0;
	case 0x21D80: BYTE(z.hl, 2) = rH >> 7 ? 0xFF : 0; return 0;
	case 0x21D84: BYTE(z.bc, 2) = 0; return 0; case 0x21D88: BYTE(z.de, 2) = 0; return 0; case 0x21D8C: BYTE(z.hl, 2) = 0; return 0;
	case 0x21D90: z.hl = udiv(z.hl, z.a, &b); z.a = b; return 0;
	case 0x21D94: cmpflags(z.hl & 0xFFFF, z.de & 0xFFFF); return 0; case 0x21D98: cmpflags(z.hl, z.de); return 0;
	case 0x21D9C: z.de = rd16(z.hl); z.hl += 2; return 0;
	case 0x21DA0: z.de = rd24(z.hl); z.hl += 3; return 0;
	case 0x21DA8: z.bc = -z.bc & 0xFFFFFF; return 0; case 0x21DAC: z.de = -z.de & 0xFFFFFF; return 0;
	case 0x21DB4: z.hl = (z.hl + z.a) & 0xFFFFFF; return 0;
	case 0x206A0: if (nfps) memcpy(&M(OP1), fps[nfps - 1], 11); return 0;
	case 0x20E5C: return 0;
	case 0x20138: z.hl = rd16(z.hl); return 0;					/* LoadHLInd_s */
	case 0x2013C: cmpflags(z.hl, z.de); return 0;		/* CpHLDE */
	case 0x20140: z.hl = udiv(z.hl & 0xFFFF, 10, &b); z.a = b; return 0;
	case 0x20144: z.hl = udiv(z.hl & 0xFFFF, z.a, &b); z.a = b; return 0;
	case 0x210DC: set(z.hl, 0, z.bc); z.hl += z.bc; z.bc = 0; return 0;
	case 0x210E0: set(z.hl, z.a, z.bc); z.hl += z.bc; z.bc = 0; return 0;
	case 0x210EC: z.bc = clen(z.hl); return 0;
	case 0x207A0: do { x = rd8(z.hl++); wr8(z.de++, x); } while (x); z.hl--; z.de--; return 0;
	case 0x20B70: n = 18; goto move; case 0x202F4: n = 11; goto move; case 0x202F8: n = 10; goto move; case 0x202FC: case 0x20300: n = 9; goto move;
	case 0x20304: n = 8; goto move; case 0x20308: case 0x2030C: n = 7;
move:		copy(z.de, z.hl, n); z.hl += n; z.de += n; z.bc = 0; return 0;
	case 0x20320: for (n = 0; n < 9; n++) M(OP1 + n) = rd8(z.hl + n); z.hl += 9; z.de = OP1 + 9; z.bc = 0; return 0;
	case 0x20328: for (n = 0; n < 9; n++) M(OP2 + n) = rd8(z.hl + n); z.hl += 9; z.de = OP2 + 9; z.bc = 0; return 0;
	case 0x20324: for (n = 0; n < 9; n++) { M(OP1 + n) = rd8(z.hl + n); M(OP2 + n) = rd8(z.hl + 9 + n); } return 0;
	case 0x22074: for (n = 0; n < 11; n++) M(OP1 + n) = rd8(z.hl + n); z.hl += 11; return 0;
	case 0x2032C: for (n = 0; n < 9; n++) wr8(z.de + n, M(OP1 + n)); z.de += 9; z.hl = OP1 + 9; z.bc = 0; return 0;
	case 0x20384: memset(&M(OP1), 0, 11); return 0; case 0x20388: memset(&M(OP2), 0, 11); return 0; case 0x2038C: memset(&M(OP3), 0, 11); return 0;
	OPMOVE(0x202BC, OP2, OP1) OPMOVE(0x202AC, OP3, OP1) OPMOVE(0x2029C, OP4, OP1) OPMOVE(0x202EC, OP5, OP1) OPMOVE(0x202E8, OP6, OP1)
	OPMOVE(0x202F0, OP1, OP2) OPMOVE(0x20310, OP3, OP2) OPMOVE(0x202A0, OP4, OP2) OPMOVE(0x202E0, OP5, OP2) OPMOVE(0x202E4, OP6, OP2)
	OPMOVE(0x202D0, OP1, OP3) OPMOVE(0x202A8, OP2, OP3) OPMOVE(0x20298, OP4, OP3) OPMOVE(0x202DC, OP5, OP3)
	OPMOVE(0x202C8, OP1, OP4) OPMOVE(0x202A4, OP2, OP4) OPMOVE(0x20314, OP3, OP4) OPMOVE(0x202D8, OP5, OP4) OPMOVE(0x2031C, OP6, OP4)
	OPMOVE(0x202CC, OP1, OP5) OPMOVE(0x202B0, OP2, OP5) OPMOVE(0x20318, OP3, OP5) OPMOVE(0x202B8, OP4, OP5) OPMOVE(0x202B4, OP6, OP5)
	OPMOVE(0x202C4, OP1, OP6) OPMOVE(0x202C0, OP2, OP6) OPMOVE(0x202D4, OP5, OP6)
	OPSWAP(0x203FC, OP1, OP2) OPSWAP(0x203F4, OP1, OP3) OPSWAP(0x203F8, OP1, OP4) OPSWAP(0x203E4, OP1, OP5) OPSWAP(0x203E8, OP1, OP6)
	case 0x20628: case 0x20614: fpush(OP1); return 0;
	case 0x205C4: case 0x205DC: fpop(OP1); return 0;
	case 0x20620: fpush(OP3); return 0; case 0x205C0: fpop(OP3); return 0;
	case 0x2061C: fpush(OP5); return 0; case 0x205BC: fpop(OP5); return 0;
	case 0x20B08: op_set(OP1, z.a); return 0;
	case 0x20B0C: op_set(OP2, z.a); return 0;
	case 0x20B10: op_set(OP2, z.hl & 0xFFFF); return 0;
	case 0x20F70: z.de = op_int(OP1); z.a = z.de; return 0;
	case 0x21030: memset(&M(OP1), 0, 9); M(OP1 + 1) = 0x7F; for (n = 0; n < 7; n++) M(OP1 + 2 + n) = (random32() & 7) << 4 | (random32() & 7); return 0;

	/* variables */
	case 0x2050C: case 0x20510: found(vat_find(M(OP1), &M(OP1 + 1))); z.left -= 3000; return 0;	/* ChkFindSym, FindSym */
	case 0x21F98: setf(ZF, in_ram(z.de)); return 0;						/* ChkInRam */
	case 0x21448: case 0x2153C: arc_unarc(); found(vat_find(M(OP1), &M(OP1 + 1))); return 0;
	case 0x20588: case 0x21434: case 0x21438: case 0x2058C: case 0x2178C: vat_delete(z.hl); return 0;
	case 0x21FAC: vat_delete(arg(0)); return 0;
	case 0x21330: x = 0x15; goto create; case 0x20568: x = 5; goto create; case 0x21334: x = 6; goto create; case 0x21338: x = z.a;
create:		M(OP1) = x;
		a = var_new(x, &M(OP1 + 1), z.hl & 0xFFFF);
		if (!a) { leave(); return 0; }
		z.hl = a; z.de = vat_data(a); return 0;
	case 0x204FC: z.hl = room(); return 0;							/* MemChk */
	case 0x21FF0: if (arg(0)) wr24(arg(0), freemem); return cret(room());
	case 0x2051C: setf(CF, z.hl > room()); z.de = z.hl; return 0;				/* EnoughMem */
	case 0x20514: if (z.hl > room()) leave(); else shift_mem(z.de, z.hl); return 0;		/* InsertMem */
	case 0x20590: a = z.de; shift_mem(z.hl, -(int)a); return 0;				/* DelMem */
	case 0x22078: setf(ZF, arcfree + z.hl + 64 > ARC_SIZE); z.hl = 0x200000 + arcfree; return 0;	/* FindFreeArcSpot */
	case 0x215D0: case 0x21A50: return 0;
	case 0x2072C: if (z.hl > room()) leave(); return 0;
	case 0x20394: return 0;
	/* C mathematics: arguments on the stack, answers in E:HL */
	case 0x220D8: a = FARG(0); x = fexp(a) ? fexp(a) - 126 : 0; wr24(arg(2), x & 0xFFFFFF); euhl(fexp(a) ? (a & 0x807FFFFF) | 126 << 23 : 0); return 0;	/* frexp */
	case 0x220DC: a = FARG(0); x = fexp(a) + sx24(arg(2)); euhl(!fexp(a) || x <= 0 ? 0 : x >= 255 ? (a & 0x80000000u) | 0x7F800000 : (a & 0x807FFFFF) | (u32)x << 23); return 0;
	case 0x22180: b = arg(0); t[0] = 0x15; memset(t + 1, 0, 8); for (n = 0; n < 8 && rd8(b + n); n++) t[1 + n] = rd8(b + n);
		a = vat_find(0x15, t + 1); if (!a) return cret(0);
		a = vat_data(a); if (arg(1)) wr24(arg(1), !in_ram(a)); return cret(var_size_at(a));
	case 0x220E0: case 0x22110: euhl(m_atof(arg(0), pc == 0x220E0 ? arg(1) : 0)); return 0;
	case 0x220E4: euhl(m_log(FARG(0))); goto slow;
	case 0x220E8: euhl(f_mul(m_log(FARG(0)), 0x3EDE5BD9)); goto slow;
	case 0x220EC: a = m_trunc(FARG(0)); wr24(arg(2), a); wr8(arg(2) + 3, a >> 24); euhl(f_add(FARG(0), a ^ 0x80000000u)); return 0;
	case 0x220F0: euhl(FARG(0) & 0x7FFFFFFF); return 0;
	case 0x220F4: euhl(m_floor(FARG(0))); return 0;
	case 0x22114: a = m_floor(FARG(0) ^ 0x80000000u); euhl(a << 1 ? a ^ 0x80000000u : 0); return 0;
	case 0x220F8: euhl(m_pow(FARG(0), FARG(2))); goto slow;
	case 0x220FC: a = FARG(0); b = FARG(2); euhl(f_add(a, f_mul(m_trunc(f_div(a, b)), b) ^ 0x80000000u)); goto slow;
	case 0x22100: euhl(f_add(0x3FC90FDB, m_asin(FARG(0)) ^ 0x80000000u)); goto slow;
	case 0x22104: euhl(m_asin(FARG(0))); goto slow;
	case 0x22108: euhl(m_atan(FARG(0))); goto slow;
	case 0x2210C: euhl(m_atan2(FARG(0), FARG(2))); goto slow;
	case 0x22118: euhl(m_sin(FARG(0))); goto slow;
	case 0x2211C: euhl(m_sin(f_add(FARG(0), 0x3FC90FDB))); goto slow;
	case 0x22120: euhl(f_div(m_sin(FARG(0)), m_sin(f_add(FARG(0), 0x3FC90FDB)))); goto slow;
	case 0x22124: euhl(m_exp(FARG(0))); goto slow;
	case 0x2213C: euhl(f_sqrt(FARG(0)));
slow:		z.left -= 20000; return 0;
	case 0x21E3C: for (a = arg(0), b = arg(1);; a++, b++) { x = lower(rd8(a)); y = lower(rd8(b)); if (x != y || !x) return cret(x - y); }
	case 0x21E34: x = arg(0); return cret(lower(x)); case 0x21E38: x = arg(0) & 255; return cret(x >= 'a' && x <= 'z' ? x - 32 : x);
	}
	if (!(pc & 3) && pc < 0x22400) { note_unknown(pc); return 0; }
	note_unknown(pc);
	return 0;
}
