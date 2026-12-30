/* A TI-84 Plus CE for games, without TI's operating system.
   Hardware registers are imitated; the system and boot routines that games call are rewritten here. */
#include "../plat.h"
#include "../fonts.h"

enum {
	flags = 0xD00080, kbdScanCode = 0xD00587, kbdKey = 0xD0058C, curRow = 0xD00595, curCol = 0xD00596,
	OP1 = 0xD005F8, OP2 = 0xD00603, OP3 = 0xD0060E, OP4 = 0xD00619, OP5 = 0xD00624, OP6 = 0xD0062F,
	textShadow = 0xD006C0, penCol = 0xD008D2, penRow = 0xD008D5, asm_prgm_size = 0xD0118C, basic_prog = 0xD0230E,
	tempMem = 0xD02587, fpBase = 0xD0258A, FPS = 0xD0258D, OPBase = 0xD02590, OPS = 0xD02593, pTemp = 0xD0259A, progPtr = 0xD0259D,
	textFG = 0xD02688, textBG = 0xD0268A, drawBG = 0xD026AA, drawFG = 0xD026AC, fillColor = 0xD02AC0,
	onSP = 0xD007FA, stackTop = 0xD1A87E, userMem = 0xD1A881, symTable = 0xD3FFFF, vRam = 0xD40000,
};

u16 fb[FB_W * FB_H];
static u8 keys[7], key_last, key_wait, quit, waiting;
static int speed = 1;
static u32 rnd = 0x2545F491;
static u32 unknown[8];
static int n_unknown;
static const u8 *game;
static u32 freemem, arcfree;
static u32 cycles_done, slice;		/* emulated time */

#define M(a) ram[(a) - RAM_BASE]
static inline u32 g16(const u8 *p) { return p[0] | p[1] << 8; }
static inline u32 g24(const u8 *p) { return p[0] | p[1] << 8 | p[2] << 16; }
static inline u8 fl(int byte, int bit) { return M(flags + byte) >> bit & 1; }
static u32 random32(void) { rnd ^= rnd << 13; rnd ^= rnd >> 17; rnd ^= rnd << 5; return rnd; }
static inline void setf(u8 bit, int on) { if (on) z.f |= bit; else z.f &= ~bit; }

#ifdef HOST
void host_unknown(u32 a, u32 from);
#endif
static void note_unknown(u32 a)
{
#ifdef HOST
	host_unknown(a, rd24(z.spl));
#endif
	for (int i = 0; i < n_unknown; i++)
		if (unknown[i] == a)
			return;
	if (n_unknown < 8)
		unknown[n_unknown++] = a;
}

/* ---- hardware ---- */

static struct {
	u32 timing[4], base, lpbase, ctrl;
	u8 imsc, ris, pal[512], cregs[0x40];
	u32 frame_start;
} lcd;
static struct { u32 count[3], load[3], m1[3], m2[3], ctl, stat, mask, frac, last, seen; } tm;
static struct { u32 stat, mask, latch, inv; } ic;
static struct { u8 regs[0x40]; u16 data[8]; u8 mode; } kp;
static u8 ctlports[256], misc[256];
static u32 rtc_sec, rtc_frac;

enum { I_ON = 1, I_T1 = 2, I_T2 = 4, I_T3 = 8, I_OS = 16, I_KEY = 1 << 10, I_LCD = 1 << 11, I_RTC = 1 << 12 };

static u32 now(void) { return cycles_done + (slice - z.left); }

static u32 udiv(u32 n, u32 d, u32 *rem)
{
	u32 q = 0, r = 0;
	if (!d) { if (rem) *rem = n; return 0xFFFFFFFF; }
	for (int b = 31; b >= 0; b--) {
		u32 c = r >> 31;
		r = r << 1 | (n >> b & 1);
		if (c || r >= d) { r -= d; q |= 1u << b; }
	}
	if (rem) *rem = r;
	return q;
}

static void timers_sync(void)
{
	u32 t = now(), d = t - tm.last, slow;
	if ((int)d <= 0)
		return;
	tm.last = t;
	if (d > 0x40000) d = 0x40000;
	tm.frac += d * 11185;			/* 32768 Hz out of 48 MHz */
	slow = tm.frac >> 24;
	tm.frac &= 0xFFFFFF;
	for (int i = 0; i < 3; i++) {
		if (!(tm.ctl >> (i * 3) & 1))
			continue;
		u32 n = tm.ctl >> (i * 3 + 1) & 1 ? slow : d, a = tm.count[i], b, hit = 0;
		if (!n)
			continue;
		if (tm.ctl >> (9 + i) & 1) {	/* up */
			b = a + n;
			if (tm.m1[i] - a - 1 < n) hit |= 1;
			if (tm.m2[i] - a - 1 < n) hit |= 2;
			if (b < a) { hit |= 4; b += tm.load[i]; }
		} else {
			b = a - n;
			if (a - tm.m1[i] - 1 < n) hit |= 1;
			if (a - tm.m2[i] - 1 < n) hit |= 2;
			if (a < n) {		/* start again from the reload value */
				hit |= 4;
				u32 over = n - a - 1;
				if (tm.load[i]) {
					if (over > tm.load[i]) udiv(over, tm.load[i] + 1, &over);
					b = tm.load[i] - over;
				} else
					b = 0;
			}
		}
		tm.count[i] = b;
		if (!(tm.ctl >> (i * 3 + 2) & 1)) hit &= 3;
		tm.stat |= hit << (i * 3);
	}
	for (int i = 0; i < 3; i++) {
		if (tm.stat & ~tm.mask & 7u << (i * 3)) ic.stat |= I_T1 << i;
		else ic.stat &= ~(I_T1 << i);
	}
}

static u8 part(u32 v, u32 a) { return v >> ((a & 3) * 8); }
static void setpart(u32 *v, u32 a, u8 b) { int s = (a & 3) * 8; *v = (*v & ~(0xFFu << s)) | (u32)b << s; }

static void keypad_scan(void)
{
	static const u8 grp[8] = { 9, 6, 5, 4, 3, 2, 1, 0 };	/* same key groups as older models, other way round */
	u16 any = 0;
	for (int r = 1; r < 8; r++) {
		kp.data[r] = keys[grp[r]];
		any |= kp.data[r];
	}
	if (any) ic.stat |= I_KEY; else ic.stat &= ~I_KEY;
	kp.regs[8] = any ? 7 : 1;
}

/* A program that keeps reading a value that cannot change before the next time slice may as well skip to it. */
static void polled(u32 what, u32 value)
{
	static u32 last, old, when;
	static int times;
	u32 t = now();
	if (what != last || value != old || t - when > 400) times = 0;
	last = what; old = value; when = t;
	if (++times > 12 && z.left > 0) z.left = 0;
}

u8 slow_read(u32 a)
{
	a &= 0xFFFFFF;
	if (a - ARC_BASE < ARC_SIZE)
		return arc[a - ARC_BASE];
	if (a < 0xD00000)
		return a == 0x7E || a == 0x7F ? 0 : a < 0x100000 ? 0xC9 : 0xFF;
	switch (a >> 16) {
	case 0xE0: a &= 255; return a == 2 ? 0 : a == 8 ? 0x7F : a == 0x1C ? 0x80 : ctlports[a];
	case 0xE3: {
		u32 r = a & 0xFFF;
		if (r < 0x10) return part(lcd.timing[r >> 2], r);
		if (r < 0x14) return part(lcd.base, r);
		if (r < 0x18) return part(lcd.lpbase, r);
		if (r < 0x1C) return part(lcd.ctrl, r);
		if (r == 0x1C) return lcd.imsc;
		if (r == 0x20) { polled(0x1000, lcd.ris); return lcd.ris; }
		if (r == 0x24) return lcd.ris & lcd.imsc;
		if (r >= 0x2C && r < 0x30) {	/* where the beam is: 800000 cycles a frame */
			u32 t = (now() - lcd.frame_start) >> 5, m = (lcd.ctrl >> 1 & 7) == 3 ? 1 : 2;
			t = t * 7 >> 1;		/* the last eighth of the time is between frames */
			return part(lcd.base + ((t > 76800 ? 76800 : t) * m & ~3u), r);
		}
		if (r >= 0x200 && r < 0x400) return lcd.pal[r - 0x200];
		if (r >= 0x800 && r < 0xC00) return fastmem[r - 0x800];
		if (r >= 0xC00 && r < 0xC40) return lcd.cregs[r - 0xC00];
		return 0;
	}
	case 0xF0:
		a &= 0x1F;
		switch (a >> 2) {
		case 0: return part(ic.stat, a); case 1: return part(ic.mask, a); case 3: return part(ic.latch, a);
		case 4: return part(ic.inv, a); case 5: return part(ic.stat & ic.mask, a);
		}
		return 0;
	case 0xF2:
		a &= 0x3F;
		timers_sync();
		if (a < 0x30) {
			int i = a >> 4;
			return part((a >> 2 & 3) == 0 ? tm.count[i] : (a >> 2 & 3) == 1 ? tm.load[i] : (a >> 2 & 3) == 2 ? tm.m1[i] : tm.m2[i], a);
		}
		if (a >= 0x34 && a < 0x38) tm.seen |= tm.stat & 0xFFu << (a & 3) * 8;
		return part(a < 0x34 ? tm.ctl : a < 0x38 ? tm.stat : a < 0x3C ? tm.mask : 0x00010801, a);
	case 0xF3: {
		static u32 at = ~0u, s, m, h, d, mm;
		a &= 0xFF;
		if (at != rtc_sec) {
			at = rtc_sec;
			d = udiv(at, 86400, &h);
			h = udiv(h, 3600, &m); mm = udiv(m, 60, &s);
		}
		if (a == 0) return s;
		if (a == 4) return mm;
		if (a == 8) return h;
		if (a == 0xC || a == 0xD) return d >> (a & 1) * 8;
		if (a >= 0x44 && a < 0x48) return part(s | mm << 6 | h << 12 | d << 17, a);
		return 0;
	}
	case 0xF5:
		a &= 0x7F;
		if (a >= 0x10 && a < 0x30) return kp.data[(a - 0x10) >> 1 & 7] >> (a & 1) * 8;
		if (a == 0) return (kp.regs[0] & ~3) | kp.mode;
		return a < 0x40 ? kp.regs[a] : 0;
	case 0xF6: return misc[a & 255];
	case 0xF8: return (a & 255) == 0xC ? 2 : 0;	/* display serial port: idle */
	case 0xF9: case 0xFA: return 0;
	case 0xFF: return ((u8)(a >> 8)) == 0xFF ? 0 : 0;
	}
	return 0;
}

void slow_write(u32 a, u8 v)
{
	a &= 0xFFFFFF;
	switch (a >> 16) {
	case 0xE0: ctlports[a & 255] = v; return;
	case 0xE3: {
		u32 r = a & 0xFFF;
		if (r < 0x10) setpart(&lcd.timing[r >> 2], r, v);
		else if (r < 0x14) { setpart(&lcd.base, r, v); lcd.base &= ~7u; }
		else if (r < 0x18) setpart(&lcd.lpbase, r, v);
		else if (r < 0x1C) setpart(&lcd.ctrl, r, v);
		else if (r == 0x1C) lcd.imsc = v;
		else if (r == 0x28) { lcd.ris &= ~v; if (!(lcd.ris & lcd.imsc)) ic.stat &= ~I_LCD; }
		else if (r >= 0x200 && r < 0x400) lcd.pal[r - 0x200] = v;
		else if (r >= 0x800 && r < 0xC00) fastmem[r - 0x800] = v;
		else if (r >= 0xC00 && r < 0xC40) lcd.cregs[r - 0xC00] = v;
		return;
	}
	case 0xF0:
		a &= 0x1F;
		switch (a >> 2) {
		case 1: setpart(&ic.mask, a, v); return;
		case 2: ic.stat &= ~((u32)v << (a & 3) * 8 & ic.latch); return;
		case 3: setpart(&ic.latch, a, v); return;
		case 4: setpart(&ic.inv, a, v); return;
		}
		return;
	case 0xF2:
		a &= 0x3F;
		timers_sync();
		if (a < 0x30) {
			int i = a >> 4;
			setpart((a >> 2 & 3) == 0 ? &tm.count[i] : (a >> 2 & 3) == 1 ? &tm.load[i] : (a >> 2 & 3) == 2 ? &tm.m1[i] : &tm.m2[i], a, v);
		} else if (a < 0x34) setpart(&tm.ctl, a, v);
		else if (a < 0x38) {
			u32 keep = 0;		/* a match holds for a whole tick: clearing it unseen does not lose it */
			for (int i = 0; i < 3; i++) if ((tm.ctl >> (i * 3) & 3) == 3 && !(ic.mask & I_T1 << i)) {
				if (tm.count[i] == tm.m1[i]) keep |= 1 << (i * 3);
				if (tm.count[i] == tm.m2[i]) keep |= 2 << (i * 3);
			}
			tm.stat &= ~((u32)v << (a & 3) * 8) | (keep & tm.stat & ~tm.seen);
			tm.seen &= tm.stat;
		}
		else if (a < 0x3C) setpart(&tm.mask, a, v);
		return;
	case 0xF5:
		a &= 0x7F;
		if (a == 0) {
			kp.regs[0] = v;
			kp.mode = v & 3;
			if (kp.mode) keypad_scan();
			if (kp.mode == 2) { kp.mode = 0; z.left -= 1000; }	/* a single scan takes a moment */
		} else if (a == 8) kp.regs[8] &= ~v;
		else if (a < 0x40) kp.regs[a] = v;
		return;
	case 0xF6: misc[a & 255] = v; return;
	}
}

static u32 port_addr(u16 p)
{
	static const u32 base[16] = { 0xE00000, 0xE10000, 0xE20000, 0xE20000, 0xE30000, 0xF00000, 0xF10000, 0xF20000,
		0xF30000, 0xF40000, 0xF50000, 0xF60000, 0xF70000, 0xF80000, 0xF90000, 0xFF0000 };
	return base[p >> 12] | (p & 0xFFF);
}
u8 io_in(u16 p) { return slow_read(port_addr(p)); }
void io_out(u16 p, u8 v) { slow_write(port_addr(p), v); }

/* ---- the system's screen: 320x240, 16 bits ---- */

static inline void dot(int x, int y, u16 c)
{
	if ((unsigned)x < 320 && (unsigned)y < 240) {
		u32 o = vRam - RAM_BASE + (y * 320 + x) * 2;
		ram[o] = (u8)c; ram[o + 1] = c >> 8;
	}
}
static void fill(int x1, int y1, int x2, int y2, u16 c)
{
	for (int y = y1; y <= y2; y++)
		for (int x = x1; x <= x2; x++)
			dot(x, y, c);
}
static u16 col(u32 a) { return M(a) | M(a + 1) << 8; }

static void put_big(int c, int row, int cl)	/* 26 columns of 12x20 */
{
	int inv = fl(5, 3), x0 = 2 + cl * 12, y0 = 37 + row * 20;
	u16 f = inv ? 0xFFFF : col(textFG), b = inv ? 0 : col(textBG);
	if (row > 9 || cl > 25)
		return;
	for (int y = 0; y < 18; y++)
		for (int x = 0; x < 12; x++)
			dot(x0 + x, y0 + y, x < 10 && y >= 2 && y < 16 && font_big[c][x >> 1] >> ((y - 2) >> 1) & 1 ? f : b);
	M(textShadow + row * 26 + cl) = c;
}
static void scroll_text(void)
{
	u32 o = vRam - RAM_BASE + 37 * 640;
	memmove(ram + o, ram + o + 20 * 640, 180 * 640);
	fill(0, 217, 319, 239, col(textBG));
	memmove(&M(textShadow), &M(textShadow + 26), 234);
	memset(&M(textShadow + 234), ' ', 26);
}
static void newline(void)
{
	M(curCol) = 0;
	if (M(curRow) < 9) M(curRow)++;
	else if (fl(13, 2)) scroll_text();
	else M(curRow) = 10;
}
static void putc_(int c)
{
	if (c == 0xD6) { newline(); return; }
	if (M(curCol) > 25) newline();
	put_big(c, M(curRow), M(curCol));
	if (++M(curCol) > 25) newline();
}
static int small_width(int c) { return c == ' ' ? 4 : font_big[c][4] | font_big[c][3] ? 8 : 5; }
static void vput(int c)				/* small font, 12 pixels high */
{
	int x = rd24(penCol), y = M(penRow), w = small_width(c), inv = fl(5, 3);
	u16 f = col(drawFG), b = col(drawBG);
	if (inv) { u16 t = f; f = b; b = t; }
	static const u8 cm[8] = { 0, 0, 1, 2, 3, 4, 4, 9 }, rm[12] = { 9, 0, 0, 1, 2, 2, 3, 4, 4, 5, 6, 6 };
	if (x + w > 320) { z.f |= CF; return; }
	z.f &= ~CF;
	for (int j = 0; j < 12; j++)
		for (int i = 0; i < w; i++) {
			int cx = w == 5 ? (i < 4 ? i + (font_big[c][0] ? 0 : 1) : 9) : cm[i];
			dot(x + i, y + j, cx < 5 && rm[j] < 7 && font_big[c][cx] >> rm[j] & 1 ? f : b);
		}
	x += w;
	wr24(penCol, x);
}
static u32 vputs(u32 p) { u8 c; while ((c = rd8(p))) { p++; vput(c); if (z.f & CF) break; } return p + 1; }
static u32 puts_(u32 p) { u8 c; while ((c = rd8(p)) && M(curRow) < 10) { putc_(c); p++; } setf(CF, !c); return p + 1; }
static void clear_lcd(void) { memset(ram + (vRam - RAM_BASE), 0xFF, 153600); }
static void clear_text(void) { memset(&M(textShadow), ' ', 260); }
static void line(int x1, int y1, int x2, int y2, u16 c)
{
	int dx = x2 > x1 ? x2 - x1 : x1 - x2, dy = y2 > y1 ? y2 - y1 : y1 - y2, sx = x2 > x1 ? 1 : -1, sy = y2 > y1 ? 1 : -1, e = dx - dy;
	for (int n = 0; n < 2000; n++) {
		dot(x1, y1, c);
		if (x1 == x2 && y1 == y2) break;
		int e2 = 2 * e;
		if (e2 > -dy) { e -= dy; x1 += sx; }
		if (e2 < dx) { e += dx; y1 += sy; }
	}
}

/* ---- keys ---- */

static int scan_key(void)		/* the scan codes of GetCSC */
{
	for (int g = 0; g < 7; g++)
		for (int b = 0; b < 8; b++)
			if (keys[g] >> b & 1)
				return g * 8 + b + 1;
	return 0;
}
static void key_tick(void)
{
	int k = scan_key();
	if (k != key_last) {
		key_last = k;
		key_wait = 28;
		if (k) M(kbdScanCode) = k;
	} else if (k && (k <= 4 || k == 0x38) && !--key_wait) {
		key_wait = 6;
		M(kbdScanCode) = k;
	}
}
static const u8 getkey_codes[57] = { 0, 4, 2, 1, 3, 0, 0, 0, 0, 5, 0x80, 0x81, 0x82, 0x83, 0x84, 9, 0,
	0x8C, 0x91, 0x94, 0x97, 0x86, 0xBB, 0x35, 0, 0x8D, 0x90, 0x93, 0x96, 0x85, 0xB9, 0x2D, 0x31,
	0x8E, 0x8F, 0x92, 0x95, 0x8B, 0xB7, 0x2C, 0xB4, 0, 0x8A, 0xBF, 0xC1, 0xBD, 0xB6, 0x32, 0,
	0x44, 0x5A, 0x2E, 0x48, 0x49, 0, 0x45, 0x0A };
static const char alpha[57] = "\0\0\0\0\0\0\0\0\0\0\"WRMH\0\0?\0VQLG\0\0:ZUPKFC\0 YTOJEB\0\0XSNIDA\0\0\0\0\0\0\0\0";

static int getkey(void)			/* 0 while waiting */
{
	int k = M(kbdScanCode), a;
	u8 *sh = &M(flags + 18);
	M(kbdScanCode) = 0;
	if (k == 0x36) { *sh ^= 8; k = 0; }
	if (k == 0x30) { *sh ^= 16; k = 0; }
	if (!k || k > 56)
		return 0;
	a = getkey_codes[k];
	if (*sh & 16) {
		char c = alpha[k];
		if (c >= 'A' && c <= 'Z') a = 0x9A + c - 'A';
		else if (c == ' ') a = 0x99;
	} else if ((*sh & 8) && k == 0x37)
		a = 0x40;
	*sh &= ~(8 | 16);
	M(kbdKey) = a;
	return a;
}

/* ---- variables ---- */

/* Symbol table entries run downwards: type, type2, version, address (3), name length, name. */
#define EACH_VAR(p) (u32 p = rd24(progPtr), low_ = rd24(pTemp), left_ = 400; p > low_ && p <= symTable && p > userMem && left_; p -= 7 + (M(p - 6) & 15), left_--)
static int is_named(u8 t) { t &= 63; return t == 5 || t == 6 || t == 0x15 || t == 0x16 || t == 0x17; }
static u32 vat_data(u32 p) { return M(p - 3) | M(p - 4) << 8 | M(p - 5) << 16; }
static void vat_setdata(u32 p, u32 d) { M(p - 3) = d; M(p - 4) = d >> 8; M(p - 5) = d >> 16; }
static int in_ram(u32 d) { return d >= RAM_BASE; }
static u32 var_size_at(u32 d) { if (!in_ram(d)) d += 9 + 1 + rd8(d + 9); return d; }	/* where the size word is */
static u32 vat_find(u8 type, const u8 *name)
{
	int app = (type & 63) == 0x15;
	for EACH_VAR(p) {
		int n = M(p - 6) & 15, i;
		for (i = 0; i < n && M(p - 7 - i) == name[i]; i++) ;
		if (i == n && (n >= 8 || !name[n]) && is_named(type) == is_named(M(p)) && app == ((M(p) & 63) == 0x15))
			return p;
	}
	return 0;
}
static void sync_free(void) { wr24(tempMem, freemem); wr24(fpBase, freemem); wr24(FPS, freemem); }
static u32 vat_entry(u8 type, const u8 *name, u32 data)
{
	int n = 0;
	u32 p = rd24(pTemp), e;
	while (n < 8 && name[n]) n++;
	e = p - 7 - n;
	M(p) = type; M(p - 1) = 0; M(p - 2) = 0;
	vat_setdata(p, data);
	M(p - 6) = n;
	for (int i = 0; i < n; i++) M(p - 7 - i) = name[i];
	wr24(pTemp, e); wr24(OPBase, e); wr24(OPS, e);
	return p;
}
static u32 room(void) { u32 p = rd24(pTemp); return p > freemem + 200 && p <= symTable ? p - freemem - 200 : 0; }
static u32 var_new(u8 type, const u8 *name, u32 size)	/* zeroed, in RAM */
{
	if (size > 65535 || size + 20 > room())
		return 0;
	u32 d = freemem;
	M(d) = size; M(d + 1) = size >> 8;
	memset(&M(d + 2), 0, size);
	freemem += size + 2;
	sync_free();
	return vat_entry(type, name, d);
}
static void arc_collect(void)		/* closes the gaps that deleted variables left */
{
	u32 from = 0, to = 0;
	while (from + 12 < arcfree) {
		u32 len = 3 + (arc[from + 1] | arc[from + 2] << 8);
		if (from + len > arcfree) break;
		if (arc[from] == 0xFC) {
			if (from != to) {
				memmove(arc + to, arc + from, len);
				arc[to + 6] = to; arc[to + 7] = to >> 8; arc[to + 8] = (ARC_BASE + to) >> 16;
				for EACH_VAR(p) if (vat_data(p) == ARC_BASE + from) vat_setdata(p, ARC_BASE + to);
			}
			to += len;
		}
		from += len;
	}
	arcfree = to;
}
static u32 arc_put(u8 type, const u8 *name, const u8 *data, u32 size)	/* copies into the archive; returns its address */
{
	int n = 0;
	while (n < 8 && name[n]) n++;
	if (arcfree + size + 24 > ARC_SIZE)
		arc_collect();
	u32 a = arcfree;
	if (a + size + 24 > ARC_SIZE)
		return 0;
	u8 *q = arc + a;
	u32 total = size + 2 + 7 + n;
	*q++ = 0xFC; *q++ = total; *q++ = total >> 8;
	*q++ = type; *q++ = 0; *q++ = 0;
	*q++ = a; *q++ = a >> 8; *q++ = (ARC_BASE + a) >> 16;
	*q++ = n;
	for (int i = 0; i < n; i++) *q++ = name[i];
	*q++ = size; *q++ = size >> 8;
	memcpy(q, data, size);
	arcfree = a + 12 + n + size;
	return ARC_BASE + a;
}
static void shift_mem(u32 at, int by)
{
	if (at < userMem || at > freemem || freemem + by < at || freemem + by + 100 > rd24(pTemp))
		return;
	if (by > 0) memmove(&M(at + by), &M(at), freemem - at);
	else memmove(&M(at), &M(at - by), freemem - at + by);
	freemem += by;
	sync_free();
	for EACH_VAR(p) {
		u32 d = vat_data(p);
		if (in_ram(d) && d >= at) vat_setdata(p, d + by);
	}
}
static void vat_delete(u32 p)
{
	int ok = 0;
	for EACH_VAR(q) ok |= q == p;
	if (!ok) return;
	u32 d = vat_data(p), end = p - 7 - (M(p - 6) & 15), low = rd24(pTemp), len = p - end;
	if (in_ram(d)) shift_mem(d, -(int)(rd16(d) + 2));
	else if (d - ARC_BASE < ARC_SIZE) arc[d - ARC_BASE] = 0xF0;
	memmove(&M(low + 1 + len), &M(low + 1), end - low);
	wr24(pTemp, low + len); wr24(OPBase, low + len); wr24(OPS, low + len);
}
static void arc_unarc(void)		/* moves the variable named in OP1 the other way */
{
	u32 p = vat_find(M(OP1), &M(OP1 + 1)), d, s, size;
	u8 name[8], t;
	if (!p) return;
	t = M(p);
	memset(name, 0, 8);
	for (int i = 0; i < (M(p - 6) & 15) && i < 8; i++) name[i] = M(p - 7 - i);
	d = vat_data(p);
	s = var_size_at(d);
	size = rd16(s);
	if (in_ram(d)) {
		u32 a = arc_put(t, name, &M(d + 2), size);
		if (!a) return;
		shift_mem(d, -(int)(size + 2));
		vat_setdata(p, a);
	} else {
		if (size + 20 > room()) return;
		u32 n = freemem;
		for (u32 i = 0; i < size + 2; i++) M(n + i) = rd8(s + i);
		freemem += size + 2;
		sync_free();
		arc[d - ARC_BASE] = 0xF0;
		vat_setdata(p, n);
	}
}
static void found(u32 p)
{
	if (p) { z.hl = p; z.de = vat_data(p); z.a = M(p); z.bc = (z.bc & 0xFF) | (z.de >> 16) << 8; }
	setf(CF, !p);
}

/* ---- numbers ---- */

static int op_digits(u32 v, char *t)
{
	char r[12];
	int n = 0, k = 0;
	do { u32 m; v = udiv(v, 10, &m); r[n++] = '0' + m; } while (v);
	while (n) t[k++] = r[--n];
	t[k] = 0;
	return k;
}
static void op_set(u32 op, u32 v)
{
	char t[12];
	int n = op_digits(v, t);
	memset(&M(op), 0, 9);
	M(op + 1) = v ? 0x80 + n - 1 : 0x80;
	for (int i = 0; i < n && i < 14; i++)
		M(op + 2 + (i >> 1)) |= (t[i] - '0') << (i & 1 ? 0 : 4);
}
static u32 op_int(u32 op)
{
	int e = M(op + 1) - 0x80;
	u32 v = 0;
	for (int i = 0; i <= e && i < 9; i++) v = v * 10 + (M(op + 2 + (i >> 1)) >> (i & 1 ? 0 : 4) & 15);
	return v;
}
static u32 fps[64][3];
static int nfps;
static void fpush(u32 op) { if (nfps < 64) memcpy(fps[nfps++], &M(op), 11); }
static void fpop(u32 op) { if (nfps) memcpy(&M(op), fps[--nfps], 11); }

#include "../flt.h"

#define EUHL (z.hl | (u32)rE << 24)
#define AUBC (z.bc | (u32)z.a << 24)
static void euhl(u32 v) { z.hl = v & 0xFFFFFF; rE = v >> 24; }
static void aubc(u32 v) { z.bc = v & 0xFFFFFF; z.a = v >> 24; }
static int sx24(u32 v) { return (int)(v << 8) >> 8; }
static int sx16(u32 v) { return (int)(v << 16) >> 16; }
static void szflags(u32 v, int bits) { v <<= 32 - bits; z.f = (v >> 24 & SF) | (v ? 0 : ZF); }
static void cmpflags(u32 a, u32 b)	/* signed answer in S (overflow already folded in), unsigned in C */
{
	z.f = (a == b ? ZF : 0) | (a < b ? CF : 0) | ((int)a < (int)b ? SF : 0) | NF;
}
static u32 sdiv(int a, int b, int *rem)
{
	u32 r, q = udiv(a < 0 ? -(u32)a : a, b < 0 ? -(u32)b : b, &r);
	if (rem) *rem = a < 0 ? -(int)r : (int)r;
	return (a < 0) != (b < 0) ? -q : q;
}

/* C calling convention: arguments on the stack above the return address, 3 bytes each */
static u32 arg(int i) { return rd24(z.spl + 3 + 3 * i); }

static u32 format(u32 out, u32 f, u32 ap, int toscreen)
{
	u32 n = 0;
	char t[24];
	u8 c;
#define OUT(ch) do { u8 q_ = (ch); if (toscreen) putc_(q_ == '\n' ? 0xD6 : q_); else wr8(out + n, q_); n++; } while (0)
	while ((c = rd8(f++))) {
		int left = 0, zero = 0, width = 0, prec = -1, lng = 0, neg = 0, k = 0, plus = 0;
		if (c != '%') { OUT(c); continue; }
		for (;; f++) {
			c = rd8(f);
			if (c == '-') left = 1; else if (c == '0') zero = 1; else if (c == '+') plus = 1; else if (c != ' ' && c != '#') break;
		}
		if (c == '*') { width = sx24(rd24(ap)); ap += 3; f++; }
		else while ((c = rd8(f)) >= '0' && c <= '9') { width = width * 10 + c - '0'; f++; }
		if (rd8(f) == '.') { prec = 0; f++; while ((c = rd8(f)) >= '0' && c <= '9') { prec = prec * 10 + c - '0'; f++; } }
		while ((c = rd8(f)) == 'l' || c == 'h' || c == 'z' || c == 't' || c == 'j') { lng += c == 'l'; f++; }
		f++;
		if (width > 200) width = 200;
		if (c == 's') {
			u32 s = rd24(ap), len = 0;
			ap += 3;
			while (rd8(s + len) && (prec < 0 || (int)len < prec) && len < 4000) len++;
			if (!left) for (int i = len; i < width; i++) OUT(' ');
			for (u32 i = 0; i < len; i++) OUT(rd8(s + i));
			if (left) for (int i = len; i < width; i++) OUT(' ');
			continue;
		}
		if (c == 'c') t[k++] = rd8(ap), ap += 3;
		else if (c == '%') t[k++] = '%';
		else if (c == 'd' || c == 'i' || c == 'u' || c == 'x' || c == 'X' || c == 'p' || c == 'o') {
			u32 v = rd24(ap);
			ap += 3;
			if (lng) { v |= (u32)rd8(ap) << 24; ap += 3; }
			if (c == 'd' || c == 'i') { int sv = lng ? (int)v : sx24(v); neg = sv < 0; v = neg ? -(u32)sv : (u32)sv; }
			if (c == 'd' || c == 'i' || c == 'u') k = op_digits(v, t);
			else {
				char r[12];
				int j = 0, sh = c == 'o' ? 3 : 4;
				do { int d = v & ((1 << sh) - 1); r[j++] = d < 10 ? '0' + d : (c == 'X' ? 'A' : 'a') + d - 10; v >>= sh; } while (v);
				while (j) t[k++] = r[--j];
			}
			int pad = prec > k ? prec - k : 0, len = k + pad + (neg || plus);
			if (zero && !left && prec < 0) { if (width > len) pad += width - len; len = k + pad + (neg || plus); }
			if (!left) for (int i = len; i < width; i++) OUT(' ');
			if (neg) OUT(toscreen ? 0x1A : '-'); else if (plus) OUT('+');
			while (pad-- > 0) OUT('0');
			for (int i = 0; i < k; i++) OUT(t[i]);
			if (left) for (int i = len; i < width; i++) OUT(' ');
			continue;
		} else { OUT(c); continue; }
		if (!left) for (int i = k; i < width; i++) OUT(' ');
		for (int i = 0; i < k; i++) OUT(t[i]);
		if (left) for (int i = k; i < width; i++) OUT(' ');
	}
	if (!toscreen) wr8(out + n, 0);
	return n;
}

static u32 clen(u32 s) { u32 n = 0; while (rd8(s + n) && n < 0x100000) n++; return n; }
static int ccmp(u32 a, u32 b, u32 n) { u8 x, y; for (; n; n--, a++, b++) { x = rd8(a); y = rd8(b); if (x != y) return x < y ? -1 : 1; if (!x) break; } return 0; }
static void copy(u32 d, u32 s, u32 n)
{
	if (n > 0x100000) return;
	if (d - RAM_BASE < RAM_SIZE && s - RAM_BASE < RAM_SIZE && n <= RAM_BASE + RAM_SIZE - d && n <= RAM_BASE + RAM_SIZE - s) memmove(&M(d), &M(s), n);
	else if (d > s) while (n--) wr8(d + n, rd8(s + n));
	else for (u32 i = 0; i < n; i++) wr8(d + i, rd8(s + i));
}
static void set(u32 d, u8 v, u32 n) { if (n > 0x100000) return; if (d - RAM_BASE < RAM_SIZE && n <= RAM_BASE + RAM_SIZE - d) memset(&M(d), v, n); else while (n--) wr8(d++, v); }

static void leave(void) { quit = 1; z.left = 0; }

#include "calls.h"

void rom_trap(void)
{
	u32 pc = z.pc;
	int r;
	waiting = 0;
	if (!pc) { leave(); return; }
#ifdef TRACE
	{ extern void host_trace(u32); host_trace(pc); }
#endif
	z.left -= 60;
	r = pc < 0x20000 ? bootcall(pc) : syscall(pc);
	if (r == 2) return;			/* it set the program counter itself */
	if (r == 1) {				/* waits for a key: try again after the next tick */
		waiting = 1;
		z.left = 0;
		return;
	}
	if (!quit)
		z.pc = pop24();
}

/* ---- window ---- */

static int force;
#define RGB(r, g, b) (u16)((r) >> 3 << 11 | (g) >> 2 << 5 | (b) >> 3)
static void box(int x, int y, int w, int h, u16 c) { for (int j = y; j < y + h; j++) for (int i = x; i < x + w; i++) fb[j * FB_W + i] = c; }
static void text(int x, int y, const char *s, int k, u16 c)
{
	for (; *s; s++, x += 6 * k)
		for (int i = 0; i < 5; i++)
			for (int j = 0; j < 7; j++)
				if (font_big[(u8)*s][i] >> j & 1 && x + i * k + k <= FB_W)
					box(x + i * k, y + j * k, k, k, c);
}
static u16 to565(u32 c) { return (c & 0x7FE0) << 1 | (c & 31) | (c >> 15 & 1) << 5; }
static void present(void)
{
	u32 o = lcd.base - RAM_BASE;
	int mode = lcd.ctrl >> 1 & 7, swap = !(lcd.ctrl & 0x100), bits = mode == 0 ? 1 : mode == 1 ? 2 : mode == 2 ? 4 : mode == 3 ? 8 : 16;
	u16 pal[256];
	if (!(lcd.ctrl & 1) || o >= RAM_SIZE) { memset(fb, 0, sizeof fb); plat_show(); return; }
	const u8 *s = ram + o;
	u32 avail = RAM_SIZE - o;
	if (bits <= 8)
		for (int i = 0; i < 1 << bits; i++) {
			u32 c = lcd.pal[i * 2] | lcd.pal[i * 2 + 1] << 8;
			if (swap) c = (c & 0x83E0) | (c >> 10 & 31) | (c & 31) << 10;
			pal[i] = to565(c);
		}
	u32 need = 76800 * bits / 8;
	if (need > avail) need = avail;
	u16 *d = fb;
	if (bits == 16) {
		if (mode == 6 && !swap) memcpy(fb, s, need);
		else for (u32 i = 0; i < need; i += 2) {
			u32 c = s[i] | s[i + 1] << 8;
			if (mode == 6) *d++ = (c & 0x7E0) | c >> 11 | (c & 31) << 11;
			else if (mode == 7) *d++ = (c & 0xF00) << 4 | (c & 0xF0) << 3 | (c & 15) << 1;
			else *d++ = to565(swap ? (c & 0x83E0) | (c >> 10 & 31) | (c & 31) << 10 : c);
		}
	} else if (bits == 8) {
		const u32 *w = (const u32 *)s;		/* the frame address is always a multiple of 8 */
		u32 *q = (u32 *)d;
		for (u32 i = 0; i < need >> 2; i++) {
			u32 v = *w++;
			*q++ = pal[v & 255] | pal[v >> 8 & 255] << 16;
			*q++ = pal[v >> 16 & 255] | pal[v >> 24] << 16;
		}
	} else
		for (u32 i = 0; i < need; i++)		/* the first pixel is in the low bits */
			for (int b = 0; b < 8; b += bits)
				*d++ = pal[s[i] >> b & ((1 << bits) - 1)];
	plat_show();
}

static void wait_release(void)
{
	int s;
	do { s = plat_keys(keys); plat_frame_wait(20); } while (s || scan_key());
}
static void hex6(char *t, u32 v) { for (int i = 0; i < 6; i++) t[i] = "0123456789ABCDEF"[v >> (20 - 4 * i) & 15]; t[6] = 0; }

static int menu(int ended)		/* 0 to go on, 1 to restart, 2 to leave */
{
	static const char *const sp[3] = { "Speed: normal", "Speed: 2x", "Speed: 4x" };
	int sel = ended ? 1 : 0;
	wait_release();
	for (;;) {
		char t[25];
		box(40, 40, 240, 160, RGB(20, 40, 80));
		box(43, 43, 234, 154, RGB(240, 243, 250));
		memcpy(t, game + 4, 24);
		t[18] = 0;
		text(52, 50, t, 2, RGB(20, 40, 80));
		for (int i = ended ? 1 : 0; i < 4; i++) {
			if (i == sel) box(48, 74 + i * 20, 224, 19, RGB(200, 218, 250));
			text(56, 77 + i * 20, i == 0 ? "Keep playing" : i == 1 ? (ended ? "Play again" : "Restart") : i == 2 ? sp[speed == 1 ? 0 : speed == 2 ? 1 : 2] : "Quit", 2, 0);
		}
		if (n_unknown) {
			char h[8];
			text(52, 160, "Missing TI-84 routines:", 1, RGB(190, 60, 0));
			for (int i = 0; i < n_unknown && i < 5; i++) { hex6(h, unknown[i]); text(52 + i * 42, 172, h, 1, RGB(190, 60, 0)); }
		}
		text(52, 185, "Arrows and Enter", 1, RGB(110, 110, 120));
		plat_show();
		int k, q;
		do { q = plat_keys(keys); k = scan_key(); plat_frame_wait(20); } while (!k && !q);
		wait_release();
		if (k == 4) sel = sel > (ended ? 1 : 0) ? sel - 1 : 3;
		else if (k == 1) sel = sel < 3 ? sel + 1 : (ended ? 1 : 0);
		else if (k == 9 || k == 3 || k == 2) {
			if (sel == 2) speed = speed == 4 ? 1 : speed * 2;
			else if (k == 9) return sel == 3 ? 2 : sel;
		} else if (q || k == 15) return ended ? 2 : 0;
		if (q & SP_QUIT) return 2;
	}
}

/* ---- loading and saving ---- */

/* Game data from the converter: "TICE", title (24), count (2), then for every variable:
   type (1), name (8), size (3), bytes. The first one is the program, with its EF 7B. */
#define VAR_HEAD 12
static u8 sv[400 * 1024];

static void boot(void)
{
	const u8 *p = game + 30;
	int count = g16(game + 28);
	u32 size = g24(p + 9), e, saved;
	memset(ram, 0, RAM_SIZE);
	memset(&z, 0, sizeof z);
	memset(&lcd, 0, sizeof lcd);
	memset(&tm, 0, sizeof tm);
	memset(&ic, 0, sizeof ic);
	memset(&kp, 0, sizeof kp);
	memset(ctlports, 0, sizeof ctlports);
	arcfree = 0;
	cycles_done = slice = 0;
	quit = nfps = n_unknown = key_last = waiting = 0;
	lcd.base = vRam;
	lcd.ctrl = 0x92D;
	ctlports[5] = 4;
	misc[0x24] = 0x80;
	ic.mask = I_ON | I_OS | I_KEY;
	kp.regs[4] = 8; kp.regs[5] = 8;
	kp.mode = 3;
	clear_lcd();
	clear_text();
	wr16(textBG, 0xFFFF); wr16(drawBG, 0xFFFF);
	M(flags + 13) = 6;			/* text goes to the text buffer; scroll */
	M(flags + 0x4C) = 0;
	wr24(progPtr, symTable); wr24(pTemp, symTable); wr24(OPBase, symTable); wr24(OPS, symTable);
	wr24(onSP, stackTop);

	u32 code = size - 2;
	memcpy(&M(userMem), p + VAR_HEAD + 2, code);
	wr24(asm_prgm_size, code);
	freemem = userMem + code;
	sync_free();

	saved = plat_load(sv, sizeof sv);
	if (saved > 6 && !memcmp(sv, "CE1S", 4)) {	/* what the game wrote last time */
		const u8 *q = sv + 6, *end = sv + saved;
		for (int c = g16(sv + 4); c > 0 && q + VAR_HEAD <= end && q + VAR_HEAD + g24(q + 9) <= end; c--, q += VAR_HEAD + g24(q + 9)) {
			e = arc_put(q[0], q + 1, q + VAR_HEAD, g24(q + 9));
			if (e) vat_entry(q[0], q + 1, e);
		}
	}
	for (int c = 0; c < count; c++, p += VAR_HEAD + g24(p + 9)) {
		if (vat_find(p[0], p + 1)) continue;
		e = arc_put(p[0], p + 1, p + VAR_HEAD, g24(p + 9));
		if (e) vat_entry(p[0], p + 1, e);
	}
	p = game + 30;
	memcpy(&M(OP1), p, 9);
	memcpy(&M(basic_prog), p, 9);
	z.adl = 1;
	z.mb = 0xD00000;
	z.im = 1;
	z.iff1 = z.iff2 = 1;
	z.iy = flags;
	z.spl = stackTop;
	push24(0);
	z.pc = userMem;
	z.a = 0;
	force = 1;
}

static int same_as_game(u8 type, const u8 *name, u32 data, u32 size)	/* unchanged files are not worth saving */
{
	const u8 *p = game + 30;
	for (int c = g16(game + 28); c > 0; c--, p += VAR_HEAD + g24(p + 9)) {
		if (p[0] != type || memcmp(p + 1, name, 8)) continue;
		if (g24(p + 9) != size) return 0;
		for (u32 i = 0; i < size; i++) if (rd8(data + i) != p[VAR_HEAD + i]) return 0;
		return 1;
	}
	return 0;
}
static void save(void)
{
	u32 n = 6;
	int c = 0;
	memcpy(sv, "CE1S", 4);
	for EACH_VAR(p) {
		u32 d = var_size_at(vat_data(p)), s = rd16(d);
		int k = M(p - 6) & 15;
		u8 name[8];
		if (k > 8 || n + VAR_HEAD + s > sizeof sv) break;
		memset(name, 0, 8);
		for (int i = 0; i < k; i++) name[i] = M(p - 7 - i);
		if (same_as_game(M(p), name, d + 2, s)) continue;
		sv[n] = M(p);
		memcpy(sv + n + 1, name, 8);
		sv[n + 9] = s; sv[n + 10] = s >> 8; sv[n + 11] = 0;
		for (u32 i = 0; i < s; i++) sv[n + VAR_HEAD + i] = rd8(d + 2 + i);
		n += VAR_HEAD + s;
		c++;
	}
	sv[4] = c; sv[5] = c >> 8;
	if (c) plat_save(sv, n);
}

void player(const u8 *g)
{
	int again, skip = 0, late = 0, os = 0;
	game = g;
	rtc_sec = plat_time();
	for (;;) {
		boot();
		while (!quit) {
			int s = plat_keys(keys);
			rnd += z.r + 1;
			if (s & (SP_MENU | SP_QUIT)) {
				again = s & SP_QUIT ? 2 : menu(0);
				if (again) {
					save();
					if (again == 2) return;
					break;
				}
			}
			key_tick();
			if (kp.mode & 3) keypad_scan();		/* otherwise the program decides when to look */
			/* one sixtieth of a second in eight parts */
			for (int i = 0; i < 8 * speed && !quit; i++) {
				if ((i & 7) == 0) {
					lcd.frame_start = cycles_done;
					lcd.ris |= 0x0C;
					if (lcd.ris & lcd.imsc) ic.stat |= I_LCD;
					if ((rtc_frac += 1) >= 60) { rtc_frac = 0; rtc_sec++; }
				}
				if (++os >= 4) { os = 0; ic.stat |= I_OS; }	/* the system's own tick */
				slice = z.left + 100000;
				ez80_run(100000);
				cycles_done += slice - z.left;
				slice = z.left;
				timers_sync();
				if (ic.stat & ic.mask) {
					if (z.halt) { z.halt = 0; if (!z.iff1) z.halt = 1; }
					ez80_irq();
				}
			}
			if (!late || ++skip >= 3) { present(); skip = 0; }
			late = plat_frame_wait(16);
		}
		if (quit) {
			save();
			present();
			if (menu(1) == 2) return;
		}
	}
}
