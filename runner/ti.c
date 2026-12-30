/* A TI-83 Plus for assembly programs, without TI's operating system.
   The system routines and shell libraries that games call are rewritten here. */
#include "plat.h"
#include "fonts.h"

#define A z.r[rA]
#define F z.r[rF]

enum {
	kbdScanCode = 0x843F, kbdKey = 0x8444, contrast = 0x8447, curRow = 0x844B, curCol = 0x844C, OP1 = 0x8478, OP2 = 0x8483, OP3 = 0x848E,
	OP4 = 0x8499, OP5 = 0x84A4, OP6 = 0x84AF, textShadow = 0x8508, penCol = 0x86D7, penRow = 0x86D8, saveSScreen = 0x86EC,
	flags = 0x89F0, statVars = 0x8A3A, plotSScreen = 0x9340, cmdShadow = 0x966E, winTop = 0x97A5, winBtm = 0x97A6,
	tempMem = 0x9820, fpBase = 0x9822, OPBase = 0x9826, OPS = 0x9828, pTemp = 0x982E, progPtr = 0x9830, userMem = 0x9D95, symTable = 0xFE66,
};

u16 fb[FB_W * FB_H];
static u8 lcd[64][12];			/* 1 = dark */
static struct { u8 x, y, z, mode, wide, on, latch; } drv;	/* the T6A04 display chip */
static u8 keys[7], keymask, key_last, key_wait, port3, port4, ports[256], int_pending;
static int speed = 1, fast15, quit;
static u32 rnd = 0x2545F491;
static u16 freemem;			/* first free byte after the variables */
static u16 unknown[8];
static int n_unknown;
static const u8 *game;
static u8 shell;

static inline u8 fl(int byte, int bit) { return mem[flags + byte] >> bit & 1; }
static inline u16 w16(u16 a) { return mem[a] | mem[(u16)(a + 1)] << 8; }
static inline void sw16(u16 a, u16 v) { mem[a] = (u8)v; mem[(u16)(a + 1)] = v >> 8; }
static inline void store(u16 a, u8 v) { if (a >= 0x8000) mem[a] = v; }
static u32 random32(void) { rnd ^= rnd << 13; rnd ^= rnd >> 17; rnd ^= rnd << 5; return rnd; }

static void note_unknown(u16 id)
{
	for (int i = 0; i < n_unknown; i++)
		if (unknown[i] == id)
			return;
	if (n_unknown < 8)
		unknown[n_unknown++] = id;
}

/* ---- display chip ---- */

static void lcd_command(u8 v)
{
	if (v >= 0xC0) mem[contrast] = v & 0x3F;
	else if (v >= 0x80) drv.x = v & 0x3F;
	else if (v >= 0x40) drv.z = v & 0x3F;
	else if (v >= 0x20) drv.y = v & 0x1F;
	else if (v >= 4 && v < 8) drv.mode = v;
	else if (v == 2 || v == 3) drv.on = v & 1;
	else if (v < 2) drv.wide = v;
}
static void lcd_advance(void)
{
	int cols = drv.wide ? 15 : 20;
	switch (drv.mode) {
	case 4: drv.x = (drv.x - 1) & 63; break;
	case 5: drv.x = (drv.x + 1) & 63; break;
	case 6: drv.y = drv.y ? drv.y - 1 : cols - 1; break;
	default: drv.y = drv.y + 1 >= cols ? 0 : drv.y + 1; break;
	}
}
static u8 lcd_peek(void)
{
	u8 *r = lcd[drv.x];
	if (drv.wide)
		return drv.y < 12 ? r[drv.y] : 0;
	int b = drv.y * 6, i = b >> 3;
	if (i >= 12)
		return 0;
	return ((r[i] << 8 | (i < 11 ? r[i + 1] : 0)) >> (10 - (b & 7))) & 63;
}
static void lcd_data(u8 v)
{
	u8 *r = lcd[drv.x];
	if (drv.wide) {
		if (drv.y < 12)
			r[drv.y] = v;
	} else {
		int b = drv.y * 6, i = b >> 3, s = 10 - (b & 7);
		if (i < 12) {
			int w = r[i] << 8 | (i < 11 ? r[i + 1] : 0);
			w = (w & ~(63 << s)) | (v & 63) << s;
			r[i] = w >> 8;
			if (i < 11)
				r[i + 1] = (u8)w;
		}
	}
	lcd_advance();
}
static void lcd_from(u16 a) { for (int i = 0; i < 768; i++) lcd[i / 12][i % 12] = mem[(u16)(a + i)]; }

/* ---- ports ---- */

u8 port_in(u8 p)
{
	u8 v = 0;
	switch (p) {
	case 0: return 3;
	case 1:
		for (int i = 0; i < 7; i++)
			if (!(keymask >> i & 1))
				v |= keys[i];
		return ~v;
	case 2: return 0x03;		/* a plain TI-83 Plus, screen ready */
	case 3: return port3;
	case 4: return 8 | (int_pending ? 2 : 0);
	case 0x10: case 0x12: return drv.wide << 6 | drv.on << 5 | (drv.mode & 3);
	case 0x11: case 0x13: v = drv.latch; drv.latch = lcd_peek(); lcd_advance(); return v;
	}
	return ports[p];
}
void port_out(u8 p, u8 v)
{
	switch (p) {
	case 1: keymask = v; break;
	case 3: port3 = v; if (!(v & 2)) int_pending = 0; break;
	case 4: port4 = v; break;
	case 0x10: case 0x12: lcd_command(v); break;
	case 0x11: case 0x13: lcd_data(v); break;
	case 0x20: fast15 = v & 1; ports[p] = v; break;
	default: ports[p] = v;
	}
}

/* ---- drawing on the 96x64 screen or the graph buffer ---- */

enum { TO_LCD = 1, TO_BUF = 2 };
static int pixel(int x, int y, int op, int where)	/* op: 0 clear, 1 set, 2 flip, 3 test */
{
	if ((unsigned)x > 95 || (unsigned)y > 63)
		return 0;
	u8 bit = 0x80 >> (x & 7), *t[2] = { &lcd[y][x >> 3], &mem[plotSScreen + y * 12 + (x >> 3)] };
	if (op == 3)
		return (*t[where == TO_LCD ? 0 : 1] & bit) != 0;
	for (int i = 0; i < 2; i++)
		if (where & 1 << i) {
			if (op == 0) *t[i] &= ~bit;
			else if (op == 1) *t[i] |= bit;
			else *t[i] ^= bit;
		}
	return 0;
}
static void line(int x1, int y1, int x2, int y2, int op, int where)
{
	int dx = x2 > x1 ? x2 - x1 : x1 - x2, dy = y2 > y1 ? y2 - y1 : y1 - y2;
	int sx = x2 > x1 ? 1 : -1, sy = y2 > y1 ? 1 : -1, e = dx - dy;
	for (int n = 0; n < 1024; n++) {
		if (op != 4 || !(n & 1))
			pixel(x1, y1, op == 4 ? 1 : op, where);
		if (x1 == x2 && y1 == y2)
			break;
		int e2 = 2 * e;
		if (e2 > -dy) { e -= dy; x1 += sx; }
		if (e2 < dx) { e += dx; y1 += sy; }
	}
}
static void rect(int x1, int y1, int x2, int y2, int op, int fill, int where)
{
	for (int y = y1; y <= y2; y++)
		for (int x = x1; x <= x2; x++)
			if (fill || y == y1 || y == y2 || x == x1 || x == x2)
				pixel(x, y, op, where);
}
static int plot_where(void) { return fl(2, 1) ? TO_LCD : TO_LCD | TO_BUF; }

static void sprite(int x, int y, int h, int wbytes, u16 p)	/* XOR into the graph buffer */
{
	for (int r = 0; r < h; r++)
		for (int b = 0; b < wbytes; b++) {
			u8 v = mem[p++];
			for (int i = 0; v; i++, v <<= 1)
				if (v & 0x80)
					pixel(x + b * 8 + i, y + r, 2, TO_BUF);
		}
}

/* ---- text ---- */

static void put_big(int c, int row, int col, int inv)
{
	if (row > 7 || col > 15)
		return;
	for (int x = 0; x < 6; x++)
		for (int y = 0; y < 8; y++)
			pixel(col * 6 + x, row * 8 + y, ((x < 5 && font_big[c][x] >> y & 1) != 0) ^ inv, TO_LCD);
	mem[textShadow + row * 16 + col] = c;
}
static void scroll_text(void)
{
	memmove(lcd[0], lcd[8], 56 * 12);
	memset(lcd[56], 0, 96);
	memmove(mem + textShadow, mem + textShadow + 16, 112);
	memset(mem + textShadow + 112, ' ', 16);
}
static void newline(void)
{
	mem[curCol] = 0;
	if (mem[curRow] < 7)
		mem[curRow]++;
	else if (fl(13, 2))
		scroll_text();
	else
		mem[curRow] = 8;
}
static void putc_(int c)
{
	if (c == 0xD6) {
		newline();
		return;
	}
	if (mem[curCol] > 15)
		newline();
	put_big(c, mem[curRow], mem[curCol], fl(5, 3));
	if (++mem[curCol] > 15)
		newline();
}
static void vput(int c)
{
	const u8 *g = font_small[c];
	int w = g[0] ? g[0] : 4, x = mem[penCol], y = mem[penRow], inv = fl(5, 3), where = fl(20, 7) ? TO_BUF : TO_LCD;
	if (x + w > 96) {
		F |= CF;
		return;
	}
	F &= ~CF;
	for (int r = 0; r < (fl(5, 1) ? 7 : 6); r++)
		for (int i = 0; i < w; i++)
			pixel(x + i, y + r, ((r < 5 && i < 3 && g[r + 1] >> (2 - i) & 1) != 0) ^ inv, where);
	mem[penCol] = x + w;
}
static u16 vputs(u16 p) { while (mem[p]) { vput(mem[p++]); if (F & CF) break; } return p + 1; }
static int number(char *t, u32 v)	/* right to left; returns the first digit's place in t[5] */
{
	int i = 5;
	do {
		u32 q = 0, r = 0;
		for (int b = 31; b >= 0; b--) {	/* small divide, the ARM9 has no divide instruction */
			r = r << 1 | (v >> b & 1);
			q <<= 1;
			if (r >= 10) { r -= 10; q |= 1; }
		}
		t[--i] = '0' + r;
		v = q;
	} while (v && i);
	return i;
}

/* ---- keys ---- */

static int scan_key(void)
{
	for (int g = 0; g < 7; g++)
		for (int b = 0; b < 8; b++)
			if (keys[g] >> b & 1)
				return g * 8 + b + 1;
	return 0;
}
static void system_interrupt(void)
{
	int k = scan_key();
	int_pending = 0;
	if (k != key_last) {
		key_last = k;
		key_wait = 50;
		if (k)
			mem[kbdScanCode] = k;
	} else if (k && (k <= 4 || k == 0x38) && !--key_wait) {
		key_wait = 10;
		mem[kbdScanCode] = k;
	}
}
static const u8 getkey_codes[57] = { 0,
	4, 2, 1, 3, 0, 0, 0, 0,
	5, 0x80, 0x81, 0x82, 0x83, 0x84, 9, 0,
	0x8C, 0x91, 0x94, 0x97, 0x86, 0xBB, 0x35, 0,
	0x8D, 0x90, 0x93, 0x96, 0x85, 0xB9, 0x2D, 0x31,
	0x8E, 0x8F, 0x92, 0x95, 0x8B, 0xB7, 0x2C, 0xB4,
	0, 0x8A, 0xBF, 0xC1, 0xBD, 0xB6, 0x32, 0,
	0x44, 0x5A, 0x2E, 0x48, 0x49, 0, 0x45, 0x0A };
/* which letter each key types with ALPHA */
static const char alpha[57] = "\0\0\0\0\0\0\0\0\0\0\"WRMH\0\0?\0VQLG\0\0:ZUPKFC\0 YTOJEB\0\0XSNIDA\0\0\0\0\0\0\0\0";

/* ---- variables in calculator memory ---- */

/* An entry in the symbol table runs downwards: type, type2, version, address low, high, page, name length, name. */
static int is_named(u8 t) { t &= 31; return t == 5 || t == 6 || t == 0x15 || t == 0x16 || t == 0x17; }
/* A walk over the symbol table that survives a game scribbling on it. */
#define EACH_VAR(p) (int p = w16(progPtr), low_ = w16(pTemp), left_ = 200; p > low_ && p > 0x9E00 && left_ > 0; p -= 7 + (mem[p - 6] & 15), left_--)
static u16 vat_find(u8 type, const u8 *name)	/* name: up to 8 bytes, zero padded */
{
	for EACH_VAR(p) {
		int n = mem[p - 6] & 15, i;
		for (i = 0; i < n && mem[p - 7 - i] == name[i]; i++) ;
		if (i == n && (n == 8 || !name[n]) && (is_named(type) == is_named(mem[p])) && ((type & 31) == 0x15) == ((mem[p] & 31) == 0x15))
			return p;
	}
	return 0;
}
static u16 vat_add(u8 type, const u8 *name, u32 size)
{
	int n = 0;
	u16 p = w16(pTemp);
	while (n < 8 && name[n])
		n++;
	if (freemem < userMem || p > symTable || freemem + size + 2 + 7 + n + 64 > p)
		return 0;
	u16 e = p - 7 - n;
	mem[p] = type; mem[p - 1] = 0; mem[p - 2] = 0;
	mem[p - 3] = (u8)freemem; mem[p - 4] = freemem >> 8; mem[p - 5] = 0; mem[p - 6] = n;
	for (int i = 0; i < n; i++)
		mem[p - 7 - i] = name[i];
	sw16(freemem, size);
	memset(mem + freemem + 2, 0, size);
	freemem += 2 + size;
	sw16(pTemp, e);
	sw16(OPBase, e);
	sw16(OPS, e);
	sw16(tempMem, freemem);
	sw16(fpBase, freemem);
	return p;
}
static u16 vat_data(u16 p) { return mem[p - 3] | mem[p - 4] << 8; }
static void shift_mem(u16 at, int by)	/* open (by > 0) or close a gap */
{
	if (at < userMem || at > freemem || freemem + by < at || freemem + by > symTable)
		return;
	if (by > 0)
		memmove(mem + at + by, mem + at, freemem - at);
	else
		memmove(mem + at, mem + at - by, freemem - at + by);
	freemem += by;
	sw16(tempMem, freemem);
	sw16(fpBase, freemem);
	for EACH_VAR(p) {
		u16 d = vat_data(p);
		if (d >= at) { d += by; mem[p - 3] = (u8)d; mem[p - 4] = d >> 8; }
	}
}
static void vat_delete(u16 p)
{
	int ok = 0;
	for EACH_VAR(q)
		ok |= q == p;
	if (!ok)
		return;
	u16 d = vat_data(p), end = p - 7 - (mem[p - 6] & 15), low = w16(pTemp);
	int size = w16(d) + 2, len = p - end;
	memmove(mem + low + 1 + len, mem + low + 1, end - low);
	sw16(pTemp, low + len);
	sw16(OPBase, low + len);
	sw16(OPS, low + len);
	shift_mem(d, -size);
}

/* ---- system routines, by the number after RST 28h ---- */

static void op_copy(u16 to, u16 from) { memmove(mem + to, mem + from, 11); }
static void op_set(u16 op, int v)	/* 0 to 9999 as a TI real number */
{
	char t[6];
	int s = number(t, v), n = 5 - s;
	memset(mem + op, 0, 9);
	mem[op + 1] = 0x80 + n - 1;
	if (!v)
		mem[op + 1] = 0x80;
	for (int i = 0; i < n; i++)
		mem[op + 2 + (i >> 1)] |= (t[s + i] - '0') << (i & 1 ? 0 : 4);
}
static int op_int(u16 op)
{
	int e = mem[op + 1] - 0x80, v = 0;
	for (int i = 0; i <= e && i < 5; i++)
		v = v * 10 + (mem[op + 2 + (i >> 1)] >> (i & 1 ? 0 : 4) & 15);
	return v;
}
static int op_text(u16 op, char *t)	/* a TI real as text, without exponents; returns the length */
{
	int e = mem[op + 1] - 0x80, n = 0, last = 13;
#define DIGIT(i) (mem[op + 2 + ((i) >> 1)] >> ((i) & 1 ? 0 : 4) & 15)
	while (last > 0 && !DIGIT(last)) last--;
	if (mem[op] & 0x80) t[n++] = 0x1A;
	if (e < 0) {
		if (e < -6) e = -6;
		t[n++] = '.';
		for (int i = -1; i > e; i--) t[n++] = '0';
	}
	for (int i = 0; i <= last || i <= e; i++) {
		if (i > 13 || n > 16) break;
		t[n++] = '0' + DIGIT(i);
		if (i == e && i < last) t[n++] = '.';
	}
	t[n] = 0;
	return n;
}
static u8 fps[32][9];		/* the calculator's stack of real numbers */
static int nfps;
static void fpush(u16 op) { if (nfps < 32 && op < 0xFFF0) memcpy(fps[nfps++], mem + op, 9); }
static void fpop(u16 op) { if (nfps && op >= 0x8000 && op < 0xFFF0) memcpy(mem + op, fps[--nfps], 9); }
static void leave(void) { quit = 1; z.left = 0; }
static void div_hl(int by)
{
	u32 v = rHL, q = 0, r = 0;
	for (int b = 15; b >= 0; b--) {
		r = r << 1 | (v >> b & 1);
		q <<= 1;
		if (r >= (u32)by) { r -= by; q |= 1; }
	}
	SETPAIR(rH, q);
	A = r;
}

/* Returns 1 to call the routine again later (it is waiting for a key). */
static int syscall(u16 id)
{
	u16 hl = rHL;
	int x, y;
	switch (id) {
	case 0x4540: case 0x4543:				/* ClrLCDFull, ClrLCD */
		memset(lcd, 0, 768); z.left -= 20000; break;
	case 0x4546: case 0x4549:				/* ClrScrnFull, ClrScrn */
		memset(lcd, 0, 768); memset(mem + textShadow, ' ', 128); mem[curRow] = mem[curCol] = 0; z.left -= 20000; break;
	case 0x454C: memset(mem + textShadow, ' ', 128); break;	/* ClrTxtShd */
	case 0x4558: mem[curRow] = mem[curCol] = 0; break;	/* HomeUp */
	case 0x4552:						/* EraseEOL */
		for (x = mem[curCol]; x < 16; x++) put_big(' ', mem[curRow], x, 0);
		break;
	case 0x4501: put_big(A, mem[curRow], mem[curCol], fl(5, 3)); z.left -= 2000; break;	/* PutMap */
	case 0x4504: putc_(A); z.left -= 2500; break;		/* PutC */
	case 0x450A:						/* PutS */
		while (mem[hl] && mem[curRow] < 8) { putc_(mem[hl++]); z.left -= 2500; }
		SETPAIR(rH, hl + 1); F = mem[hl] ? F & ~CF : F | CF; break;
	case 0x4510:						/* PutPS */
		for (x = mem[hl++]; x; x--) putc_(mem[hl++]);
		SETPAIR(rH, hl); break;
	case 0x452E: newline(); break;				/* NewLine */
	case 0x4507: {						/* DispHL */
		char t[6];
		int s = number(t, hl);
		for (x = 0; x < 5; x++) putc_(x < s ? ' ' : t[x]);
		z.left -= 10000; break;
	}
	case 0x455E: vput(A); z.left -= 2000; break;		/* VPutMap */
	case 0x4561: x = vputs(hl); SETPAIR(rH, x); z.left -= 8000; break;	/* VPutS */
	case 0x4564:						/* VPutSN */
		for (x = z.r[rB]; x && !(F & CF); x--) vput(mem[hl++]);
		SETPAIR(rH, hl); break;
	case 0x4786: x = font_small[mem[hl]][0]; z.r[rB] = A = x ? x : 4; break;	/* SFont_Len */
	case 0x486A: lcd_from(plotSScreen); z.left -= 55000; break;	/* GrBufCpy */
	case 0x4BD0: memset(mem + plotSScreen, 0, 768); z.left -= 16000; break;	/* GrBufClr */
	case 0x5071: lcd_from(hl); z.left -= 55000; break;	/* BufCpy */
	case 0x5074: if (hl >= 0x8000 && hl < 0xFD00) memset(mem + hl, 0, 768); z.left -= 16000; break;	/* BufClr */
	case 0x4C7B:						/* SaveDisp */
		for (x = 0; x < 768; x++) store(hl + x, lcd[x / 12][x % 12]);
		z.left -= 50000; break;
	case 0x4870:						/* RestoreDisp */
		for (x = 0; x < z.r[rB] * 12 && x < 768; x++) lcd[x / 12][x % 12] = mem[(u16)(hl + x)];
		z.left -= 50000; break;
	case 0x4D9B:						/* DisplayImage */
		for (y = 0; y < mem[hl]; y++)
			for (x = 0; x < mem[(u16)(hl + 1)]; x++)
				pixel(z.r[rE] + x, z.r[rD] + y, mem[(u16)(hl + 2 + y * ((mem[(u16)(hl + 1)] + 7) >> 3) + (x >> 3))] >> (7 - (x & 7)) & 1, TO_LCD);
		z.left -= 20000; break;

	case 0x4018: case 0x4744: A = mem[kbdScanCode]; mem[kbdScanCode] = 0; F = A ? F & ~ZF : F | ZF; z.left -= 200; break;	/* GetCSC, GetK */
	case 0x4972: {						/* GetKey */
		int k = mem[kbdScanCode];
		mem[kbdScanCode] = 0;
		z.iff1 = z.iff2 = 1;
		if (!k) { z.halt = 1; return 1; }
		u8 *sh = &mem[flags + 18];
		if (k == 0x36) { *sh ^= 8; z.halt = 1; return 1; }	/* 2nd */
		if (k == 0x30) { *sh ^= 16; z.halt = 1; return 1; }	/* ALPHA */
		A = k < 57 ? getkey_codes[k] : 0;
		if (*sh & 16) {
			char c = alpha[k];
			if (c >= 'A' && c <= 'Z') A = 0x9A + c - 'A';
			else if (c == ' ') A = 0x99;
		} else if ((*sh & 8) && k == 0x37)
			A = 0x40;
		*sh &= ~(8 | 16);
		mem[kbdKey] = A;
		break;
	}
	case 0x4027: case 0x402A: case 0x4B9D: leave(); break;	/* JForceCmd */

	case 0x400C: x = hl - rDE; F = (F & ~(ZF | CF)) | (x ? 0 : ZF) | (x < 0 ? CF : 0); break;	/* CpHLDE */
	case 0x4009: x = w16(hl); SETPAIR(rH, x); A = z.r[rL]; break;	/* LdHLind */
	case 0x400F: div_hl(10); z.left -= 400; break;		/* DivHLBy10 */
	case 0x4012: div_hl(A ? A : 1); z.left -= 400; break;	/* DivHLByA */
	case 0x4276: x = z.r[rH] * z.r[rL]; SETPAIR(rH, x); break;	/* HTimesL */
	case 0x4C30: case 0x4C33:				/* MemClear, MemSet */
		for (x = rBC; x; x--) store(hl++, id == 0x4C30 ? 0 : A);
		break;
	case 0x4C3F: for (x = 0; mem[(u16)(hl + x)]; x++) ; SETPAIR(rB, x); break;	/* StrLength */
	case 0x44E3: { u16 d = rDE; do store(d++, mem[hl]); while (mem[hl++]); SETPAIR(rD, d - 1); SETPAIR(rH, hl - 1); break; }	/* StrCopy */

	case 0x47E0: line(z.r[rB], 63 - z.r[rC], z.r[rD], 63 - z.r[rE], z.r[rH] > 2 ? 1 : z.r[rH], plot_where()); z.left -= 8000; break;	/* ILine */
	case 0x47DD: line(z.r[rB], 63 - z.r[rC], z.r[rD], 63 - z.r[rE], 1, plot_where()); z.left -= 8000; break;	/* DarkLine */
	case 0x47DA: line(z.r[rB], 63 - z.r[rC], z.r[rD], 63 - z.r[rE], 0, plot_where()); z.left -= 8000; break;	/* ClearLine */
	case 0x47E3:						/* IPoint */
		x = pixel(z.r[rB], 63 - z.r[rC], z.r[rD] > 2 ? 3 : z.r[rD], z.r[rD] > 2 ? TO_BUF : plot_where());
		F = x ? F & ~ZF : F | ZF; z.left -= 500; break;
	case 0x47F2: pixel(z.r[rB], 63 - z.r[rC], 1, plot_where()); break;	/* DarkPnt */
	case 0x4C60: F = z.r[rB] < 96 && z.r[rC] < 64 ? F & ~CF : F | CF; break;	/* IBounds */
	case 0x4C63: x = (63 - z.r[rC]) * 12 + (z.r[rB] >> 3); SETPAIR(rH, x); A = 7 - (z.r[rB] & 7); break;	/* IOffset */
	case 0x4D62: rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 1, 1, TO_LCD); z.left -= 10000; break;	/* FillRect */
	case 0x4D5C: rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 0, 1, TO_LCD); z.left -= 10000; break;	/* ClearRect */
	case 0x4D5F: rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 2, 1, TO_LCD); z.left -= 10000; break;	/* InvertRect */
	case 0x4D7D: rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 1, 0, TO_LCD); break;	/* DrawRectBorder */
	case 0x4D86: rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 0, 0, TO_LCD); break;	/* EraseRectBorder */
	case 0x4D8C:						/* DrawRectBorderClear */
		rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 0, 1, TO_LCD); rect(z.r[rL], z.r[rH], z.r[rE], z.r[rD], 1, 0, TO_LCD); break;

	case 0x42F1: case 0x42F4:				/* ChkFindSym, FindSym */
		x = vat_find(mem[OP1], mem + OP1 + 1);
		if (x) { SETPAIR(rH, x); SETPAIR(rD, vat_data(x)); z.r[rB] = 0; A = mem[x]; F &= ~CF; } else F |= CF;
		z.left -= 3000; break;
	case 0x4E6A: case 0x4339: case 0x4E6D:			/* CreateAppVar, CreateProg, CreateProtProg */
		x = id == 0x4E6A ? 0x15 : id == 0x4339 ? 5 : 6;
		mem[OP1] = x;
		x = vat_add(x, mem + OP1 + 1, hl);
		if (!x) { leave(); break; }
		SETPAIR(rH, x); SETPAIR(rD, vat_data(x)); break;
	case 0x4351: case 0x4354: case 0x4FC6:			/* DelVar and friends */
		vat_delete(hl); break;
	case 0x4FD8: break;					/* Arc_Unarc: everything stays in RAM */
	case 0x42E5: SETPAIR(rH, w16(pTemp) - freemem - 64); break;	/* MemChk */
	case 0x42FD: F = hl > w16(pTemp) - freemem - 64 ? F | CF : F & ~CF; SETPAIR(rD, hl); break;	/* EnoughMem */
	case 0x42F7: if (freemem + hl + 64 > w16(pTemp)) leave(); else shift_mem(rDE, hl); break;	/* InsertMem */
	case 0x4357: shift_mem(hl, -rDE); break;		/* DelMem */
	case 0x5017: { u16 d = rDE; for (x = rBC; x; x--) store(d++, mem[hl++]); break; }	/* FlashToRam */
	case 0x501D: z.r[rC] = mem[hl]; break;			/* LoadCIndPaged */
	case 0x501A: x = w16(hl); SETPAIR(rD, x); SETPAIR(rH, hl + 1); break;	/* LoadDEIndPaged */

	case 0x417A: case 0x4177: if (id == 0x417A) { for (x = 0; x < 9; x++) mem[OP1 + x] = mem[(u16)(hl + x)]; SETPAIR(rH, hl + 9); } else op_copy(OP6, OP4); break;
	case 0x417D: for (x = 0; x < 9; x++) { mem[OP1 + x] = mem[(u16)(hl + x)]; mem[OP2 + x] = mem[(u16)(hl + 9 + x)]; } break;
	case 0x412F: op_copy(OP2, OP1); break; case 0x4123: op_copy(OP3, OP1); break; case 0x4117: op_copy(OP4, OP1); break;
	case 0x4153: op_copy(OP5, OP1); break; case 0x4150: op_copy(OP6, OP1); break; case 0x4156: op_copy(OP1, OP2); break;
	case 0x416E: op_copy(OP3, OP2); break; case 0x411A: op_copy(OP4, OP2); break; case 0x414A: op_copy(OP5, OP2); break;
	case 0x414D: op_copy(OP6, OP2); break; case 0x413E: op_copy(OP1, OP3); break; case 0x4120: op_copy(OP2, OP3); break;
	case 0x4114: op_copy(OP4, OP3); break; case 0x4147: op_copy(OP5, OP3); break; case 0x4138: op_copy(OP1, OP4); break;
	case 0x411D: op_copy(OP2, OP4); break; case 0x4171: op_copy(OP3, OP4); break; case 0x4144: op_copy(OP5, OP4); break;
	case 0x413B: op_copy(OP1, OP5); break; case 0x4126: op_copy(OP2, OP5); break; case 0x4174: op_copy(OP3, OP5); break;
	case 0x412C: op_copy(OP4, OP5); break; case 0x4129: op_copy(OP6, OP5); break; case 0x4135: op_copy(OP1, OP6); break;
	case 0x4132: op_copy(OP2, OP6); break; case 0x4141: op_copy(OP5, OP6); break;
	case 0x421F: { u8 t[11]; memcpy(t, mem + OP1, 11); op_copy(OP1, OP2); memcpy(mem + OP2, t, 11); break; }	/* OP1ExOP2 */
	case 0x41C5: memset(mem + OP1, 0, 11); break;		/* ZeroOP1 */
	case 0x41BF: op_set(OP1, 0); break; case 0x419B: op_set(OP1, 1); break; case 0x41A7: op_set(OP1, 2); break;
	case 0x41A1: op_set(OP1, 3); break; case 0x419E: op_set(OP1, 4); break;
	case 0x478C: op_set(OP1, A); break;			/* SetXXOP1 */
	case 0x4792: op_set(OP2, hl > 9999 ? 9999 : hl); break;	/* SetXXXXOP2 */
	case 0x4BF7: {						/* DispOP1A: small font at the pen */
		char t[20];
		op_text(OP1, t);
		for (x = 0; t[x]; x++) vput((u8)t[x]);
		z.left -= 10000; break;
	}
	case 0x4999: {						/* FormReal: text in OP3 */
		char t[20];
		x = op_text(OP1, t);
		memcpy(mem + OP3, t, x + 1);
		SETPAIR(rB, x); break;
	}
	case 0x4390: fpop(OP1); break; case 0x438D: fpop(OP2); break; case 0x438A: fpop(OP3); break;
	case 0x4387: fpop(OP4); break; case 0x4384: fpop(OP5); break; case 0x4381: fpop(OP6); break;

	case 0x437E: fpop(OP1); break; case 0x43C9: fpush(OP1); break; case 0x4393: fpop(rDE); break; case 0x43BD: fpush(hl); break;
	case 0x43BA: fpush(OP1); break; case 0x43B7: fpush(OP2); break; case 0x43B4: fpush(OP3); break;
	case 0x43B1: fpush(OP4); break; case 0x43AE: fpush(OP5); break; case 0x43AB: fpush(OP6); break;
	case 0x4AEF: x = op_int(OP1); SETPAIR(rD, x); A = x; break;	/* ConvOP1 */
	case 0x4B79:						/* Random: 0 to 1 in OP1 */
		op_set(OP1, 0); mem[OP1 + 1] = 0x7F;
		for (x = 0; x < 7; x++) { u32 r = random32(); y = (r & 15) % 10; mem[OP1 + 2 + x] = y << 4 | (r >> 8 & 7); }
		if (mem[OP1 + 2] < 16) mem[OP1 + 2] |= 16;
		break;

	/* power saving, busy indicator, menus: nothing to do here */
	case 0x456D: case 0x4570: case 0x4C84: case 0x4C87: case 0x4C93: case 0x50B3: case 0x4C00: case 0x45BE: case 0x45C4: case 0x4783:
	case 0x4AD7: case 0x4B52: case 0x4A1A: case 0x4FCC: break;
	default: note_unknown(id);
	}
	return 0;
}

/* ---- Ion and MirageOS libraries ---- */

static void shell_call(int n)	/* n counts from ionVersion */
{
	u16 hl = rHL, de = rDE;
	int x, y;
	switch (n) {
	case 0: SETPAIR(rH, 0x0100); A = 0; z.r[rD] = 0; z.r[rE] = 8; break;
	case 1: A = z.r[rB] ? (random32() >> 8 & 0xFFFF) * z.r[rB] >> 16 : 0; z.r[rB] = 0; z.left -= 200; break;	/* random */
	case 2: sprite(A, z.r[rL], z.r[rB], 1, z.ix); z.ix += z.r[rB]; z.left -= 200 + 120 * z.r[rB]; z.r[rB] = 0; break;
	case 3: sprite(A, z.r[rL], z.r[rB], z.r[rC], z.ix); z.ix += z.r[rB] * z.r[rC]; z.left -= 200 + 100 * z.r[rB] * z.r[rC]; z.r[rB] = 0; break;
	case 4: x = A; SETPAIR(rH, plotSScreen + z.r[rE] * 12 + (x >> 3)); A = 0x80 >> (x & 7); z.left -= 150; break;	/* get pixel */
	case 5: lcd_from(plotSScreen); z.left -= 52000; break;	/* fast copy */
	case 6: {						/* detect: search the symbol table */
		F &= ~ZF;
		for (int p = hl; p > w16(pTemp) && p <= symTable && p > 0x9E00; p -= 7 + (mem[p - 6] & 15)) {
			if (!is_named(mem[p]))
				continue;
			u16 d = vat_data(p) + 2, s = z.ix;
			while (mem[s] && mem[s] == mem[d]) { s++; d++; }
			if (!mem[s]) { SETPAIR(rH, d); SETPAIR(rD, p - 7 - (mem[p - 6] & 15)); F |= ZF; break; }
		}
		z.left -= 2000; break;
	}
	case 7: {						/* decompress: 1, 2 or 4 bits per output byte */
		int bits = z.r[rC] == 1 ? 1 : z.r[rC] == 3 ? 2 : 4;
		for (y = z.r[rB]; y; y--, hl++)
			for (x = 8 - bits; x >= 0; x -= bits)
				store(de++, mem[hl] >> x & z.r[rC]);
		SETPAIR(rH, hl); SETPAIR(rD, de); break;
	}
	case 8: port_out(1, 0xFF); port_out(1, A); A = port_in(1); F = A == 0xFF ? F | ZF : F & ~ZF; z.left -= 60; break;	/* directin */
	case 9: break;						/* sendbyte: no cable */
	case 10: F |= ZF; A = 0; break;				/* getbyte */
	case 11: SETPAIR(rH, 0x0102); A = 0; break;		/* version */
	case 12: mem[penRow] = z.r[rD]; mem[penCol] = z.r[rE]; x = vputs(hl); SETPAIR(rH, x); z.left -= 8000; break;
	case 13: pixel(A, z.r[rE], 1, TO_BUF); break;
	case 14: lcd_from(plotSScreen); z.left -= 52000; break;	/* fastcopys */
	case 15: z.left -= rBC * 26; SETPAIR(rB, 0); break;	/* delayb */
	case 16: x = z.r[rH] * z.r[rE]; SETPAIR(rH, x); break;
	case 17: x = z.r[rH] * z.r[rL]; SETPAIR(rH, x); break;
	case 18: leave(); break;				/* quittoshell */
	case 19: line(z.r[rH], z.r[rL], z.r[rD], z.r[rE], A == 3 ? 4 : A, TO_BUF); z.left -= 3000; break;
	case 20: pixel(z.r[rH], z.r[rL], 1, TO_BUF); break;
	case 21: pixel(A, z.r[rE], 0, TO_BUF); break;
	case 22: pixel(A, z.r[rE], 2, TO_BUF); break;
	case 23: x = pixel(A, z.r[rE], 3, TO_BUF); F = x ? F & ~ZF : F | ZF; break;
	case 24: pixel(z.r[rH], z.r[rL], 0, TO_BUF); break;
	case 25: pixel(z.r[rH], z.r[rL], 2, TO_BUF); break;
	case 26: x = pixel(z.r[rH], z.r[rL], 3, TO_BUF); F = x ? F & ~ZF : F | ZF; break;
	case 27: case 28: case 29: line(z.r[rH], z.r[rL], z.r[rD], z.r[rE], n == 27 ? 1 : n == 28 ? 0 : 2, TO_BUF); z.left -= 3000; break;
	case 30: pixel(A, z.r[rE], 1, TO_BUF); break;
	case 31: pixel(A, z.r[rE], 0, TO_BUF); break;
	case 32: pixel(A, z.r[rE], 2, TO_BUF); break;
	case 33:						/* centertext */
		for (x = 0, y = hl; mem[y]; y++) x += font_small[mem[y]][0];
		mem[penCol] = x < 96 ? (96 - x) >> 1 : 0; x = vputs(hl); SETPAIR(rH, x); break;
	case 34: x = hl - rBC; F = (F & ~(ZF | CF)) | (x ? 0 : ZF) | (x < 0 ? CF : 0); break;
	case 35: sprite(A, z.r[rL], 8, 1, z.ix); z.ix += 8; z.left -= 1200; break;
	case 36: lcd_from(hl); z.left -= 52000; break;
	case 37: x = vputs(hl); SETPAIR(rH, x); break;
	case 38: memmove(mem + plotSScreen, mem + plotSScreen + 84, 684); memset(mem + plotSScreen + 684, 0, 84); break;
	case 39: mem[penCol] = 0; if (mem[penRow] + 7 > 57) shell_call(38); else mem[penRow] += 7; break;
	case 40: A = random32() >> 9 & 127; break;
	case 41: {						/* disprle: 91h, byte, count */
		int left = 768;
		while (left > 0) {
			u8 v = mem[hl++];
			if (v == 0x91) { v = mem[hl++]; for (x = mem[hl++]; x && left; x--, left--) store(de++, v); }
			else { store(de++, v); left--; }
		}
		SETPAIR(rH, hl); SETPAIR(rD, de); break;
	}
	case 42: x = hl - de; F = (F & ~(ZF | CF)) | (x ? 0 : ZF) | (x < 0 ? CF : 0); break;
	case 44: line(z.r[rH], z.r[rL], z.r[rD], z.r[rE], 4, TO_BUF); break;
	case 50:						/* compstrs */
		while (mem[hl] && mem[hl] == mem[de]) { hl++; de++; }
		F = mem[hl] == mem[de] ? F | ZF : F & ~ZF; SETPAIR(rH, hl); SETPAIR(rD, de); break;
	case 51: while (mem[hl++]) ; SETPAIR(rH, hl); break;	/* nextstr */
	case 53: case 56: rect(z.r[rH], z.r[rL], z.r[rD], z.r[rE], A == 3 ? 1 : A, 0, TO_BUF); break;
	case 57: {						/* vputa */
		char t[6];
		for (x = number(t, A); x < 5; x++) vput(t[x]);
		break;
	}
	case 62: case 84: rect(z.r[rH], z.r[rL], z.r[rD], z.r[rE], A == 3 ? 1 : A, 1, TO_BUF); z.left -= 3000; break;
	case 69:						/* compstrsn */
		for (x = z.r[rB]; x && mem[hl] == mem[de]; x--) { hl++; de++; }
		F = x ? F & ~ZF : F | ZF; break;
	case 90: z.im = 1; z.iff1 = z.iff2 = 1; break;		/* setupint */
	case 92: sprite(A, z.r[rL], z.r[rB], z.r[rC], hl); x = hl + z.r[rB] * z.r[rC]; SETPAIR(rH, x); break;
	default: note_unknown(0x4083 + n * 3);
	}
}

void rom_trap(void)
{
	u16 pc = z.pc, id;
	switch (pc) {
	case 0x0000: leave(); return;
	case 0x0028:
		id = w16(w16(z.sp));
		if (syscall(id)) {	/* wait here until the next interrupt */
			return;
		}
		id = w16(z.sp) + 2;
		z.sp += 2;
		z.pc = id;
		z.left -= 300;
		return;
	case 0x0038: case 0x003A:
		system_interrupt();
		z.iff1 = z.iff2 = 1;
		break;
	case 0x0008: op_copy(OP2, OP1); break;
	case 0x0010: syscall(0x42F4); break;
	case 0x0018: fpush(OP1); break;
	case 0x0020: syscall(0x417A); break;
	case 0x0030: note_unknown(0x4072); break;
	case 0x000B: break;		/* wait for the display chip */
	default:
		if (pc >= 0x4083 && pc < 0x41A8 && (pc - 0x4083) % 3 == 0) {
			shell_call((pc - 0x4083) / 3);
			break;
		}
		note_unknown(pc);
	}
	z.left -= 10;
	if (!quit)
		z.pc = pop16();
}

/* ---- drawing the window ---- */

static u8 lv[64][96];			/* 0 white .. 32 black, fading like the real screen */
static int force;
#define RGB(r, g, b) (u16)((r) >> 3 << 11 | (g) >> 2 << 5 | (b) >> 3)
#define PAPER RGB(196, 208, 184)

static void box(int x, int y, int w, int h, u16 c)
{
	for (int j = y; j < y + h; j++)
		for (int i = x; i < x + w; i++)
			fb[j * FB_W + i] = c;
}
static void text(int x, int y, const char *s, int k, u16 c)
{
	for (; *s; s++, x += 6 * k)
		for (int i = 0; i < 5; i++)
			for (int j = 0; j < 7; j++)
				if (font_big[(u8)*s][i] >> j & 1 && x + i * k + k <= FB_W)
					box(x + i * k, y + j * k, k, k, c);
}
static void present(void)
{
	static u16 ramp[33];
	int changed = force;
	if (!ramp[0])
		for (int i = 0; i <= 32; i++)
			ramp[i] = RGB(196 - (i * 170 >> 5), 208 - (i * 180 >> 5), 184 - (i * 150 >> 5));
	for (int y = 0; y < 64; y++) {
		u8 *row = lcd[(y + drv.z) & 63];
		for (int x = 0; x < 96; x++) {
			int t = drv.on && row[x >> 3] >> (7 - (x & 7)) & 1 ? 32 : 0, v = lv[y][x], d = t - v;
			if (!d && !force)
				continue;
			v = d > 3 || d < -3 ? v + d / 2 : t;
			lv[y][x] = v;
			changed = 1;
			u16 *p = &fb[(24 + y * 3) * FB_W + 16 + x * 3], c = ramp[v];
			p[0] = p[1] = p[2] = c; p += FB_W;
			p[0] = p[1] = p[2] = c; p += FB_W;
			p[0] = p[1] = p[2] = c;
		}
	}
	force = 0;
	if (changed)
		plat_show();
}

/* ---- loading, saving, menu ---- */

static u16 g16(const u8 *p) { return p[0] | p[1] << 8; }

/* Game data made by the converter: "TI84", start offset (2), shell (1), flags (1), title (24), count (2),
   then for every variable: type (1), name (8), size (2), bytes. The first one is the program itself. */
static const u8 *var_next(const u8 *p) { return p + 11 + g16(p + 9); }

static void boot(void)
{
	const u8 *p = game + 34;
	int size = g16(p + 9), count = g16(game + 32);
	memset(mem, 0, sizeof mem);
	memset(&z, 0, sizeof z);
	memset(lcd, 0, sizeof lcd);
	memset(&drv, 0, sizeof drv);
	drv.wide = drv.on = 1;
	drv.mode = 5;
	shell = game[6];
	mem[contrast] = 0x18;
	mem[winBtm] = 8;
	memset(mem + textShadow, ' ', 128);
	mem[flags + 13] = 4;		/* scroll when text runs off the bottom */
	mem[flags + 8] = 4;
	mem[flags + 20] = 0;
	sw16(progPtr, symTable);
	sw16(pTemp, symTable);
	sw16(OPBase, symTable);
	sw16(OPS, symTable);
	for (int i = 0; i < 8; i++) {	/* Ion's own table of its eight routines */
		mem[cmdShadow + 80 + i * 3] = 0xC3;
		sw16(cmdShadow + 81 + i * 3, 0x4083 + i * 3);
	}
	memcpy(mem + userMem, p + 11, size);
	freemem = userMem + size;
	sw16(tempMem, freemem);
	sw16(fpBase, freemem);

	/* variables: the saved copy wins over the one that came with the game */
	static u8 sv[32768];
	int n = plat_load(sv, sizeof sv);
	if (n > 6 && !memcmp(sv, "T84S", 4)) {
		const u8 *q = sv + 6, *end = sv + n;
		for (int c = g16(sv + 4); c > 0 && q + 11 <= end && var_next(q) <= end; c--, q = var_next(q)) {
			if (q[0] == 0) {	/* the program with its high scores */
				if (g16(q + 9) == size && shell)
					memcpy(mem + userMem, q + 11, size);
				continue;
			}
			u16 e = vat_add(q[0], q + 1, g16(q + 9));
			if (e)
				memcpy(mem + vat_data(e) + 2, q + 11, g16(q + 9));
		}
	}
	for (int c = 1; c < count; c++) {
		p = var_next(p);
		if (!vat_find(p[0], p + 1)) {
			u16 e = vat_add(p[0], p + 1, g16(p + 9));
			if (e)
				memcpy(mem + vat_data(e) + 2, p + 11, g16(p + 9));
		}
	}
	z.sp = 0xFFF8;
	push16(0);			/* returning from the program lands in rom_trap */
	z.pc = userMem + g16(game + 4);
	z.iy = flags;
	z.im = 1;
	z.iff1 = z.iff2 = 1;
	port3 = 0x0B;
	int_pending = 0;
	quit = nfps = n_unknown = fast15 = 0;
	keymask = 0xFF;
	key_last = 0;
	z.left = 0;
	force = 1;
	for (int i = 0; i < FB_W * FB_H; i++)
		fb[i] = RGB(60, 66, 60);
	memset(lv, 0, sizeof lv);
	box(16, 24, 288, 192, PAPER);
}

static void save(int finished)
{
	static u8 sv[32768];
	int n = 6, c = 0, size = g16(game + 34 + 9);
	memcpy(sv, "T84S", 4);
	if (finished && shell) {
		memset(sv + n, 0, 9);
		sv[n + 9] = (u8)size; sv[n + 10] = size >> 8;
		memcpy(sv + n + 11, mem + userMem, size);
		n += 11 + size;
		c++;
	}
	for EACH_VAR(p) {
		u16 d = vat_data(p);
		int s = w16(d), k = mem[p - 6] & 15;
		if (k > 8 || n + 11 + s > (int)sizeof sv || d + 2 + s > 65536)
			break;
		memset(sv + n, 0, 9);
		sv[n] = mem[p];
		for (int i = 0; i < k; i++)
			sv[n + 1 + i] = mem[p - 7 - i];
		sv[n + 9] = (u8)s; sv[n + 10] = s >> 8;
		memcpy(sv + n + 11, mem + d + 2, s);
		n += 11 + s;
		c++;
	}
	sv[4] = c; sv[5] = c >> 8;
	if (c)
		plat_save(sv, n);
}

static void hex4(char *t, u16 v) { for (int i = 0; i < 4; i++) t[i] = "0123456789ABCDEF"[v >> (12 - 4 * i) & 15]; t[4] = 0; }

static void wait_release(void)
{
	int s;
	do {
		s = plat_keys(keys);
		plat_frame_wait(20);
	} while (s || scan_key());
}

/* Returns 0 to go on, 1 to restart, 2 to leave. */
static int menu(int ended)
{
	static const char *const sp[4] = { "Speed: normal", "Speed: 2x", "Speed: 4x", "Speed: 8x" };
	int sel = ended ? 1 : 0, s = 0;
	wait_release();
	for (;;) {
		char t[25];
		box(40, 40, 240, 160, RGB(20, 40, 80));
		box(43, 43, 234, 154, RGB(240, 243, 250));
		memcpy(t, game + 8, 24);
		t[18] = 0;
		text(52, 50, t, 2, RGB(20, 40, 80));
		for (int i = ended ? 1 : 0; i < 4; i++) {
			const char *it = i == 0 ? "Keep playing" : i == 1 ? (ended ? "Play again" : "Restart") : i == 2 ? sp[s = speed == 1 ? 0 : speed == 2 ? 1 : speed == 4 ? 2 : 3] : "Quit";
			if (i == sel)
				box(48, 74 + i * 20, 224, 19, RGB(200, 218, 250));
			text(56, 77 + i * 20, it, 2, RGB(0, 0, 0));
		}
		if (n_unknown) {
			char h[6];
			text(52, 160, "Missing TI-84 routines:", 1, RGB(190, 60, 0));
			for (int i = 0; i < n_unknown; i++) {
				hex4(h, unknown[i]);
				text(52 + (i & 7) * 28, 172, h, 1, RGB(190, 60, 0));
			}
		}
		text(52, 185, "Arrows and Enter", 1, RGB(110, 110, 120));
		plat_show();
		int k, q;
		do {
			q = plat_keys(keys);
			k = scan_key();
			plat_frame_wait(20);
		} while (!k && !q);
		wait_release();
		if (k == 4) sel = sel > (ended ? 1 : 0) ? sel - 1 : 3;
		else if (k == 1) sel = sel < 3 ? sel + 1 : (ended ? 1 : 0);
		else if (k == 9 || k == 3 || k == 2) {
			if (sel == 2) speed = speed == 8 ? 1 : speed * 2;
			else if (k == 9) return sel == 3 ? 2 : sel;
		} else if (q || k == 15) return ended ? 2 : 0;
		if (q & SP_QUIT) return 2;
	}
}

void player(const u8 *g)
{
	int tick = 0, again;
	game = g;
	for (;;) {
		boot();
		while (!quit) {
			int s = plat_keys(keys);
			rnd += z.rr + 1;
			if (s & (SP_MENU | SP_QUIT)) {
				again = s & SP_QUIT ? 2 : menu(0);
				if (again) {
					save(0);
					if (again == 2)
						return;
					break;
				}
				for (int i = 0; i < FB_W * FB_H; i++)
					fb[i] = RGB(60, 66, 60);
				force = 1;
			}
			/* one fiftieth of a second in five parts; about 125 interrupts a second as on the real one */
			for (int i = 0; i < 10 * speed && !quit; i++) {
				z80_run(fast15 ? 30000 : 12000);
				if (++tick >= 4) {
					tick = 0;
					int_pending = 1;
					if (port3 & 2)
						z80_irq();
				}
			}
			present();
			plat_frame_wait(20);
		}
		if (quit) {
			save(1);
			for (int i = 0; i < 6; i++)
				present();
			if (menu(1) == 2)
				return;
		}
	}
}
