/* The library that C programs made with NspireTools' compiler use. cc.go declares these functions for the programmer.
   This file is under the Mozilla Public License 1.1 (LICENSES/MPL-1.1.html), like the Ndless SDK it follows. */
#include "plat.h"
#include "fonts.h"
#ifdef NTLIB	/* as a library for programs made with GCC: see sdk/nt/nt.c */
#include "nt.h"
#endif

u16 fb[FB_W * FB_H];
#define KEYROW(r) (*(volatile unsigned short *)(0x900E0000 + (r)))

static __attribute__((noinline)) u32 udiv(u32 n, u32 d, u32 *rem)
{
	u32 q = 0;
	if (d && n >= d) {
		int s = __builtin_clz(d) - __builtin_clz(n);
		for (d <<= s; s >= 0; s--, d >>= 1) {
			q <<= 1;
			if (n >= d) { n -= d; q |= 1; }
		}
	}
	if (rem) *rem = n;
	return q;
}
#ifndef NTLIB
typedef unsigned long long u64;
#include "flt.h"

/* what the compiler calls for operators */
u32 __udiv(u32 a, u32 b) { return udiv(a, b, 0); }
u32 __umod(u32 a, u32 b) { u32 r; udiv(a, b, &r); return r; }
int __sdiv(int a, int b) { u32 q = udiv(a < 0 ? -(u32)a : a, b < 0 ? -(u32)b : b, 0); return (a ^ b) < 0 ? -q : q; }
int __smod(int a, int b) { u32 r; udiv(a < 0 ? -(u32)a : a, b < 0 ? -(u32)b : b, &r); return a < 0 ? -r : r; }
u32 __fadd(u32 a, u32 b) { return f_add(a, b); }
u32 __fsub(u32 a, u32 b) { return f_add(a, FNEG(b)); }
u32 __fmul(u32 a, u32 b) { return f_mul(a, b); }
u32 __fdiv(u32 a, u32 b) { return f_div(a, b); }
int __fcmp(u32 a, u32 b) { return f_cmp(a, b); }
u32 __itof(int a) { return f_from(a, 0); }
u32 __utof(u32 a) { return f_from(a, 1); }
int __ftoi(u32 a) { return f_to(a); }

/* starting, stopping */
void run_user(const void *entry);
void leave_user(void);
__asm__(".text\n.arm\n.globl run_user\n.type run_user,%function\nrun_user:\n push {r4-r11,lr}\n sub sp,sp,#4\n ldr r1,1f\n str sp,[r1]\n blx r0\n"
	".globl leave_user\n.type leave_user,%function\nleave_user:\n ldr r1,1f\n ldr sp,[r1]\n add sp,sp,#4\n pop {r4-r11,pc}\n1: .word user_sp\n");
u32 user_sp;
#endif
static u8 con_x, con_y, con_used, con_on;
static u32 seed;
#ifndef NTLIB
#define QUIT leave_user
#endif
#ifndef NTLIB
int getkey(void);
#endif

static void check_quit(void)
{
	u8 k[7];
	if (plat_keys(k) & SP_QUIT) QUIT();
}
#ifndef NTLIB
void exit(int code) { (void)code; leave_user(); }
#endif

/* drawing */
void clear(int c)
{
	u32 v = (c & 0xFFFF) * 0x10001u, *p = (u32 *)fb;
	for (int i = 0; i < FB_W * FB_H / 2; i += 4, p += 4) p[0] = p[1] = p[2] = p[3] = v;
	con_x = con_y = 0;
	con_on = 1;
}
void pixel(int x, int y, int c) { if ((unsigned)x < FB_W && (unsigned)y < FB_H) fb[y * FB_W + x] = c; }
int getpixel(int x, int y) { return (unsigned)x < FB_W && (unsigned)y < FB_H ? fb[y * FB_W + x] : 0; }
void fill(int x, int y, int w, int h, int c)
{
	if (x < 0) { w += x; x = 0; }
	if (y < 0) { h += y; y = 0; }
	if (x >= FB_W || y >= FB_H) return;
	if (w > FB_W - x) w = FB_W - x;
	if (h > FB_H - y) h = FB_H - y;
	for (; h > 0; h--, y++) { u16 *p = fb + y * FB_W + x; for (int i = 0; i < w; i++) p[i] = c; }
}
void rect(int x, int y, int w, int h, int c)
{
	if (w <= 0 || h <= 0) return;
	fill(x, y, w, 1, c); fill(x, y + h - 1, w, 1, c); fill(x, y, 1, h, c); fill(x + w - 1, y, 1, h, c);
}
void line(int x0, int y0, int x1, int y1, int c)
{
	int dx = x1 > x0 ? x1 - x0 : x0 - x1, dy = y1 > y0 ? y0 - y1 : y1 - y0, sx = x0 < x1 ? 1 : -1, sy = y0 < y1 ? 1 : -1, e = dx + dy;
	for (int n = 0; n < 100000; n++) {
		pixel(x0, y0, c);
		if (x0 == x1 && y0 == y1) return;
		int t = 2 * e;
		if (t >= dy) { e += dy; x0 += sx; }
		if (t <= dx) { e += dx; y0 += sy; }
	}
}
static void ring(int x, int y, int r, int c, int solid)
{
	int a = r, b = 0, e = 1 - r;
	if (r < 0 || r > 2000) return;
	while (a >= b) {
		if (solid) { fill(x - a, y - b, 2 * a + 1, 1, c); fill(x - a, y + b, 2 * a + 1, 1, c); fill(x - b, y - a, 2 * b + 1, 1, c); fill(x - b, y + a, 2 * b + 1, 1, c); }
		else { pixel(x + a, y + b, c); pixel(x - a, y + b, c); pixel(x + a, y - b, c); pixel(x - a, y - b, c); pixel(x + b, y + a, c); pixel(x - b, y + a, c); pixel(x + b, y - a, c); pixel(x - b, y - a, c); }
		b++;
		if (e < 0) e += 2 * b + 1; else { a--; e += 2 * (b - a) + 1; }
	}
}
void circle(int x, int y, int r, int c) { ring(x, y, r, c, 0); }
void disc(int x, int y, int r, int c) { ring(x, y, r, c, 1); }
void sprite(int x, int y, int w, int h, const u16 *p, int hole)
{
	for (int j = 0; j < h; j++)
		for (int i = 0; i < w; i++, p++)
			if (*p != (u16)hole || hole < 0) pixel(x + i, y + j, *p);
}
static void glyph(int x, int y, int ch, int c, int s)
{
	if (ch < 32 || ch > 126) return;
	static const u8 bracket[5] = { 0x00, 0x7F, 0x41, 0x41, 0x00 };	/* TI's fonts have theta in this place */
	for (int i = 0; i < 5; i++)
		for (int b = ch == '[' ? bracket[i] : font_big[ch][i], j = 0; b; b >>= 1, j++)
			if (b & 1) { if (s == 1) pixel(x + i, y + j, c); else fill(x + i * s, y + j * s, s, s, c); }
}
void bigtext(int x, int y, const char *t, int c, int s)
{
	if (s < 1) s = 1;
	for (int x0 = x; *t; t++) if (*t == '\n') { x = x0; y += 9 * s; } else { glyph(x, y, (u8)*t, c, s); x += 6 * s; }
}
void text(int x, int y, const char *t, int c) { bigtext(x, y, t, c, 1); }

#ifndef NTLIB
/* strings and memory */
int strlen(const char *s) { int n = 0; while (s[n]) n++; return n; }
char *strcpy(char *d, const char *s) { char *r = d; while ((*d++ = *s++)) ; return r; }
char *strncpy(char *d, const char *s, u32 n) { u32 i = 0; for (; i < n && s[i]; i++) d[i] = s[i]; for (; i < n; i++) d[i] = 0; return d; }
char *strcat(char *d, const char *s) { strcpy(d + strlen(d), s); return d; }
int strncmp(const char *a, const char *b, u32 n) { for (; n; n--, a++, b++) { if (*a != *b) return (u8)*a - (u8)*b; if (!*a) break; } return 0; }
int strcmp(const char *a, const char *b) { return strncmp(a, b, ~0u); }
char *strchr(const char *s, int c) { for (;; s++) { if (*s == (char)c) return (char *)s; if (!*s) return 0; } }
char *strstr(const char *s, const char *t) { int n = strlen(t); for (;; s++) { if (!strncmp(s, t, n)) return (char *)s; if (!*s) return 0; } }
int atoi(const char *s) { int v = 0, neg = 0; while (*s == ' ') s++; if (*s == '-') { neg = 1; s++; } while (*s >= '0' && *s <= '9') v = v * 10 + *s++ - '0'; return neg ? -v : v; }

#define HEAP (1 << 20)
static u32 heap[HEAP / 4];		/* blocks: size in words with the header, low bit = in use */
void *malloc(u32 n)
{
	u32 want = ((n + 7) / 8) * 2 + 2;
	if (n > HEAP) return 0;
	if (!heap[1]) heap[1] = (HEAP / 4 - 2) << 1;
	for (u32 i = 1; i < HEAP / 4 - 1;) {
		u32 s = heap[i] >> 1, k;
		if (!(heap[i] & 1)) {
			while ((k = i + s) < HEAP / 4 - 1 && !(heap[k] & 1)) s += heap[k] >> 1;
			heap[i] = s << 1;
			if (s >= want) {
				if (s > want) { heap[i + want] = (s - want) << 1; s = want; }
				heap[i] = s << 1 | 1;
				return heap + i + 1;
			}
		}
		i += s;
	}
	return 0;
}
void free(void *p) { if (p) ((u32 *)p)[-1] &= ~1u; }
void *calloc(u32 a, u32 b) { void *p = malloc(a * b); if (p) memset(p, 0, a * b); return p; }
void *realloc(void *p, u32 n)
{
	if (!p) return malloc(n);
	u32 old = (((u32 *)p)[-1] >> 1) * 4 - 4;
	if (n <= old) return p;
	void *q = malloc(n);
	if (q) { memcpy(q, p, old); free(p); }
	return q;
}

#endif
/* printing */
#ifndef NTLIB
struct out { char *p; int n; };
#endif
static void con_put(int c)
{
	if (!con_on) clear(0xFFFF);
	con_used = 1;
	if (c == '\n' || con_x > 52) {
		con_x = 0;
		if (++con_y > 29) {
			memmove(fb, fb + 8 * FB_W, (FB_H - 8) * FB_W * 2);
			for (int i = (FB_H - 8) * FB_W; i < FB_H * FB_W; i++) fb[i] = 0xFFFF;
			con_y = 29;
		}
		if (c == '\n') return;
	}
	fill(con_x * 6, con_y * 8, 6, 8, 0xFFFF);
	glyph(con_x * 6 + 1, con_y * 8, c, 0, 1);
	con_x++;
}
#ifndef NTLIB
static void put(struct out *o, int c) { if (o->p) o->p[o->n] = c; else con_put(c); o->n++; }
static int digits(char *t, u32 v, int base, int up)
{
	char r[12];
	int n = 0, k = 0;
	do { u32 m; v = udiv(v, base, &m); r[n++] = m < 10 ? '0' + m : (up ? 'A' : 'a') + m - 10; } while (v);
	while (n) t[k++] = r[--n];
	return k;
}
static int ftext(char *t, u32 a, int prec)
{
	int k = 0;
	if (prec < 0) prec = 6;
	if (prec > 9) prec = 9;
	if (a >> 31) t[k++] = '-';
	a &= 0x7FFFFFFF;
	if (a >= 0x7F800000) { t[k++] = 'i'; t[k++] = 'n'; t[k++] = 'f'; return k; }
	if (a >= 0x4F800000) {			/* too big for 32 bits: digits, then zeros */
		int z = 0;
		while (a >= 0x4F000000) { a = f_div(a, 0x41200000); z++; }
		k += digits(t + k, f_from(1, 0) ? (u32)f_to(a) : 0, 10, 0);
		while (z-- && k < 48) t[k++] = '0';
		if (prec) t[k++] = '.';
		while (prec--) t[k++] = '0';
		return k;
	}
	/* exact: a is m * 2^e */
	int e = fexp(a) - 150;
	u64 m = fexp(a) ? (a & 0x7FFFFF) | 0x800000 : 0, frac = 0;
	u32 whole = 0;
	if (e >= 0) whole = (u32)m << e;
	else if (e > -64) { int s = -e; whole = s < 32 ? (u32)m >> s : 0; frac = s >= 60 ? m >> (s - 60) : (m << (60 - s)) & ((1ull << 60) - 1); }
	char d[12];
	for (int i = 0; i < prec; i++) { frac *= 10; d[i] = '0' + (int)(frac >> 60); frac &= (1ull << 60) - 1; }
	int last = prec ? d[prec - 1] : (int)whole;
	if (frac > 1ull << 59 || (frac == 1ull << 59 && (last & 1))) {	/* round, exact halves to even */
		int i = prec - 1;
		for (; i >= 0; i--) { if (d[i] != '9') { d[i]++; break; } d[i] = '0'; }
		if (i < 0) whole++;
	}
	k += digits(t + k, whole, 10, 0);
	if (prec) t[k++] = '.';
	for (int i = 0; i < prec; i++) t[k++] = d[i];
	return k;
}
static int format(struct out *o, const char *f, const u32 *ap)
{
	for (char c; (c = *f++);) {
		int left = 0, zero = 0, plus = 0, width = 0, prec = -1, k = 0;
		char t[80];
		const char *s = t;
		if (c != '%') { put(o, c); continue; }
		for (;; f++) if (*f == '-') left = 1; else if (*f == '0') zero = 1; else if (*f == '+') plus = 1; else if (*f != ' ' && *f != '#') break;
		if (*f == '*') { width = *ap++; f++; } else while (*f >= '0' && *f <= '9') width = width * 10 + *f++ - '0';
		if (*f == '.') { prec = 0; f++; if (*f == '*') { prec = *ap++; f++; } else while (*f >= '0' && *f <= '9') prec = prec * 10 + *f++ - '0'; }
		while (*f == 'l' || *f == 'h' || *f == 'z') f++;
		c = *f;
		if (c) f++;
		if (c == 'd' || c == 'i') { int v = *ap++; if (v < 0) t[k++] = '-'; else if (plus) t[k++] = '+'; k += digits(t + k, v < 0 ? -(u32)v : v, 10, 0); }
		else if (c == 'u') k = digits(t, *ap++, 10, 0);
		else if (c == 'x' || c == 'X' || c == 'p') k = digits(t, *ap++, 16, c == 'X');
		else if (c == 'o') k = digits(t, *ap++, 8, 0);
		else if (c == 'f' || c == 'g' || c == 'e') { if (plus && !(*ap >> 31)) t[k++] = '+'; k += ftext(t + k, *ap++, prec); }
		else if (c == 'c') t[k++] = *ap++;
		else if (c == 's') { s = (const char *)*ap++; if (!s) s = "(null)"; while (s[k] && (prec < 0 || k < prec)) k++; zero = 0; }
		else if (c == '%') t[k++] = '%';
		else { put(o, '%'); if (c) put(o, c); continue; }
		int i = 0;
		if (zero && !left && k && (*s == '-' || *s == '+')) put(o, s[i++]);
		if (!left) for (int j = k; j < width; j++) put(o, zero ? '0' : ' ');
		for (; i < k; i++) put(o, s[i]);
		if (left) for (int j = k; j < width; j++) put(o, ' ');
	}
	return o->n;
}
int printf(const char *f, ...) { __builtin_va_list a; __builtin_va_start(a, f); struct out o = { 0, 0 }; return format(&o, f, *(u32 **)&a); }
int sprintf(char *d, const char *f, ...) { __builtin_va_list a; __builtin_va_start(a, f); struct out o = { d, 0 }; int n = format(&o, f, *(u32 **)&a); d[n] = 0; return n; }
void textf(int x, int y, int c, const char *f, ...)
{
	static char t[1024];
	__builtin_va_list a; __builtin_va_start(a, f);
	struct out o = { t, 0 };
	int n = strlen(f) > 700 ? 0 : format(&o, f, *(u32 **)&a);
	t[n] = 0;
	text(x, y, t, c);
}
#endif
#ifndef NTLIB
int puts(const char *s) { while (*s) con_put(*s++); con_put('\n'); return 0; }
int putchar(int c) { con_put(c); return c; }

#endif

/* time */
void show(void) { check_quit(); plat_show(); }
void wait(int ms) { plat_show(); for (; ms > 0; ms -= 20) { check_quit(); plat_frame_wait(ms < 20 ? ms : 20); } }
void frame(int ms) { show(); plat_frame_wait(ms < 1 ? 1 : ms > 200 ? 200 : ms); }
u32 seconds(void) { return plat_time(); }

/* keys: 1 up, 2 down, 3 left, 4 right, 5 enter, 6 esc, 7 tab, 8 del, 9 shift, 10 ctrl, 11 menu, 12 doc; other keys by character */
static const struct { u8 code, row; u16 col; } keymap[] = {
	{ 5, 0x10, 2 }, { 5, 0x10, 1 }, { 6, 0x1C, 0x80 }, { 7, 0x1C, 0x200 }, { 8, 0x1A, 0x200 }, { 9, 0x1E, 0x100 }, { 10, 0x1E, 0x200 }, { 11, 0x1C, 0x20 }, { 12, 0x1C, 8 },
	{ '0', 0x10, 0x80 }, { '1', 0x12, 0x80 }, { '4', 0x14, 0x80 }, { '7', 0x16, 0x80 }, { '2', 0x1C, 0x10 }, { '5', 0x1A, 0x40 }, { '8', 0x1C, 0x40 },
	{ '3', 0x12, 8 }, { '6', 0x14, 8 }, { '9', 0x16, 8 }, { '-', 0x10, 8 }, { '.', 0x1A, 0x10 }, { '(', 0x1A, 0x20 }, { ')', 0x1A, 8 },
	{ '+', 0x1C, 4 }, { '-', 0x1A, 4 }, { '*', 0x18, 0x100 }, { '/', 0x16, 0x100 }, { '^', 0x18, 0x200 }, { '=', 0x18, 0x80 }, { ',', 0x1E, 0x400 },
	{ 'A', 0x18, 0x40 }, { 'B', 0x18, 0x20 }, { 'C', 0x18, 0x10 }, { 'D', 0x18, 4 }, { 'E', 0x18, 2 }, { 'F', 0x18, 1 },
	{ 'G', 0x16, 0x40 }, { 'H', 0x16, 0x20 }, { 'I', 0x16, 0x10 }, { 'J', 0x16, 4 }, { 'K', 0x16, 2 }, { 'L', 0x16, 1 },
	{ 'M', 0x14, 0x40 }, { 'N', 0x14, 0x20 }, { 'O', 0x14, 0x10 }, { 'P', 0x14, 4 }, { 'Q', 0x14, 2 }, { 'R', 0x14, 1 },
	{ 'S', 0x12, 0x40 }, { 'T', 0x12, 0x20 }, { 'U', 0x12, 0x10 }, { 'V', 0x12, 4 }, { 'W', 0x12, 2 }, { 'X', 0x12, 1 },
	{ 'Y', 0x10, 0x40 }, { 'Z', 0x10, 0x20 }, { ' ', 0x10, 0x10 },
};
#define NKEYS (sizeof keymap / sizeof *keymap)
int key(int code)
{
	if (code >= 'a' && code <= 'z') code -= 32;
	if (code <= 5) {
		u8 k[7];
		plat_keys(k);
		if (code < 5) return code == 1 ? k[0] >> 3 & 1 : code == 2 ? k[0] & 1 : code == 3 ? k[0] >> 1 & 1 : code == 4 ? k[0] >> 2 & 1 : 0;
		if (k[1] & 1) return 1;
	}
	for (u32 i = 0; i < NKEYS; i++) if (keymap[i].code == code && (KEYROW(keymap[i].row) & keymap[i].col)) return 1;
	return 0;
}
static u8 was[128];
int pressed(int code)		/* 1 once for every press */
{
	if (code >= 'a' && code <= 'z') code -= 32;
	if ((unsigned)code > 127) return 0;
	int d = key(code), r = d && !was[code];
	was[code] = d;
	return r;
}
static int any(void)
{
	for (int i = 1; i <= 4; i++) if (key(i)) return i;
	if (key(5)) return 5;
	for (u32 i = 2; i < NKEYS; i++) if (KEYROW(keymap[i].row) & keymap[i].col && keymap[i].code != 9 && keymap[i].code != 10) return keymap[i].code;
	return 0;
}
int getkey(void)		/* waits for a new press */
{
	int k;
	plat_show();
	while (any()) { check_quit(); plat_frame_wait(10); }
	while (!(k = any())) { check_quit(); plat_frame_wait(10); }
	con_used = 0;
	return k;
}
int input(const char *prompt, char *b, int max)
{
	int n = 0, k;
	if (!con_on) clear(0xFFFF);
	while (*prompt) con_put(*prompt++);
	for (;;) {
		con_put('_');
		k = getkey();
		con_x--;
		fill(con_x * 6, con_y * 8, 6, 8, 0xFFFF);
		if (k == 5) break;
		if (k == 8) { if (n && con_x) { n--; con_x--; fill(con_x * 6, con_y * 8, 6, 8, 0xFFFF); } }
		else if (k >= 32 && n < max - 1 && con_x < 51) { if (k >= 'A' && k <= 'Z' && !key(9)) k += 32; b[n++] = k; con_put(k); }
	}
	con_put('\n');
	b[n] = 0;
	return n;
}
int inputnum(const char *prompt) { char b[24]; input(prompt, b, sizeof b); return atoi(b); }

/* numbers */
static u32 next(void) { if (!seed) seed = plat_time() * 2654435761u | 1; seed ^= seed << 13; seed ^= seed >> 17; seed ^= seed << 5; return seed; }
#ifndef NTLIB
int rand(void) { return next() >> 1; }
void srand(u32 s) { seed = s * 2654435761u + 12345; if (!seed) seed = 1; }
#endif
int randint(int a, int b) { if (b < a) { int t = a; a = b; b = t; } u32 r; udiv(next() >> 1, b - a + 1, &r); return a + (int)r; }
#ifndef NTLIB
int abs(int a) { return a < 0 ? -a : a; }
#endif
int isqrt(int n) { u32 v = n < 0 ? 0 : n, r = 0, b = 1u << 30; while (b > v) b >>= 2; for (; b; b >>= 2) { if (v >= r + b) { v -= r + b; r = r >> 1 | b; } else r >>= 1; } return r; }
#ifndef NTLIB
u32 sqrtf_(u32 a) { return f_sqrt(a); }
u32 sinf_(u32 a) { return m_sin(a); }
u32 cosf_(u32 a) { return m_sin(f_add(a, 0x3FC90FDB)); }
u32 tanf_(u32 a) { return f_div(sinf_(a), cosf_(a)); }
u32 atan2f_(u32 a, u32 b) { return m_atan2(a, b); }
u32 atanf_(u32 a) { return m_atan(a); }
u32 asinf_(u32 a) { return m_asin(a); }
u32 acosf_(u32 a) { return f_add(0x3FC90FDB, FNEG(m_asin(a))); }
u32 expf_(u32 a) { return m_exp(a); }
u32 logf_(u32 a) { return m_log(a); }
u32 powf_(u32 a, u32 b) { return m_pow(a, b); }
u32 floorf_(u32 a) { return m_floor(a); }
u32 ceilf_(u32 a) { return FNEG(m_floor(FNEG(a))); }
u32 fabsf_(u32 a) { return a & 0x7FFFFFFF; }
u32 fmodf_(u32 a, u32 b) { return f_add(a, FNEG(f_mul(m_trunc(f_div(a, b)), b))); }

#endif
/* one save file per program */
int save(const void *p, int n) { plat_save(p, n); return n; }
int load(void *p, int n) { return plat_load(p, n); }

/* files and folders. A file is Ndless' own handle; reading and writing go straight to the calculator's system. */
extern char plat_self[];
int plat_open(const char *, const char *), plat_read(int, void *, int), plat_write(int, const void *, int), plat_seek(int, int, int), plat_tell(int);
int plat_mkdir(const char *), plat_unlink(const char *), plat_rename(const char *, const char *), plat_opendir(const char *);
int plat_isstartup(void), plat_size(const char *, int *), plat_exec(const char *);
const char *plat_readdir(int), *plat_documents(void);
void plat_close(int), plat_closedir(int);

#ifndef NTLIB
int fopen(const char *p, const char *mode) { return plat_open(p, mode); }
int fclose(int f) { if (f) plat_close(f); return 0; }
u32 fread(void *b, u32 size, u32 n, int f) { u32 r; int got = f && size * n ? plat_read(f, b, size * n) : 0; return got > 0 ? udiv(got, size, &r) : 0; }
u32 fwrite(const void *b, u32 size, u32 n, int f) { u32 r; int got = f && size * n ? plat_write(f, b, size * n) : 0; return got > 0 ? udiv(got, size, &r) : 0; }
int fseek(int f, int at, int from) { return f ? plat_seek(f, at, from) : -1; }
int ftell(int f) { return f ? plat_tell(f) : -1; }
int fgetc(int f) { u8 c; return fread(&c, 1, 1, f) == 1 ? c : -1; }
int fputc(int c, int f) { u8 b = c; return fwrite(&b, 1, 1, f) == 1 ? b : -1; }
int fputs(const char *s, int f) { int n = strlen(s); return (int)fwrite(s, 1, n, f) == n ? n : -1; }
char *fgets(char *b, int max, int f)
{
	int n = 0, c;
	while (n < max - 1 && (c = fgetc(f)) >= 0) { b[n++] = c; if (c == '\n') break; }
	if (max > 0) b[n] = 0;
	return n ? b : 0;
}
int fprintf(int f, const char *t, ...)
{
	static char b[1024];
	__builtin_va_list a; __builtin_va_start(a, t);
	struct out o = { b, 0 };
	int n = strlen(t) > 700 ? 0 : format(&o, t, *(u32 **)&a);
	b[n] = 0;
	return fputs(b, f);
}
int remove(const char *p) { return plat_unlink(p); }
int rename(const char *a, const char *b) { return plat_rename(a, b); }
#endif
int makefolder(const char *p) { return plat_mkdir(p); }
int filesize(const char *p) { int d = 0, n = plat_size(p, &d); return n < 0 ? -1 : d ? -2 : n; }
const char *documents(void)			/* always ends with / */
{
	static char d[128];
	if (!d[0]) {
		const char *p = plat_documents();
		strncpy(d, p && *p ? p : "/documents/", 126);
		if (d[strlen(d) - 1] != '/') strcat(d, "/");
	}
	return d;
}
const char *myself(void) { return plat_self; }
int atstartup(void) { return plat_isstartup() != 0; }

#define NDIRS 16
static struct { int d; char path[256]; } dirs[NDIRS];
int openfolder(const char *p)			/* 1 and up, or 0 */
{
	for (int i = 0; i < NDIRS; i++) if (!dirs[i].d) {
		int n = strlen(p);
		if (!n || n > 250 || !(dirs[i].d = plat_opendir(p))) return 0;
		strcpy(dirs[i].path, p);
		if (p[n - 1] != '/') strcat(dirs[i].path, "/");
		return i + 1;
	}
	return 0;
}
void closefolder(int h) { if (h > 0 && h <= NDIRS && dirs[h - 1].d) { plat_closedir(dirs[h - 1].d); dirs[h - 1].d = 0; } }
int nextfile(int h, char *path, int max)	/* 0 at the end, 1 a file, 2 a folder; path gets the full name */
{
	if (h < 1 || h > NDIRS || !dirs[h - 1].d) return 0;
	for (;;) {
		const char *e = plat_readdir(dirs[h - 1].d);
		int n = strlen(dirs[h - 1].path), d = 0;
		if (!e) return 0;
		if (!strcmp(e, ".") || !strcmp(e, "..") || n + strlen(e) + 1 > max) continue;
		strcpy(path, dirs[h - 1].path);
		strcat(path, e);
		if (plat_size(path, &d) >= 0) return d ? 2 : 1;
	}
}
int run(const char *path)			/* 1 when it ran, 0 when it could not start */
{
	int r = plat_exec(path);
	memset(was, 1, sizeof was);		/* keys still held are not new presses */
	return r != 0xDEAD;
}
u16 *screen(void) { return fb; }

/* what is known about a program: see shell.go for the label */
struct game { char name[34], author[26]; u16 color; int size; u16 logo[48 * 48]; };
#define TAIL 4672
static int plain(const u8 *s, int room) { int i = 0; for (; i < room && s[i]; i++) if (s[i] < 32 || s[i] == 127) return 0; return i > 0 && i < room; }
int gameinfo(const char *path, struct game *g)	/* 0: Ndless cannot start it, 1: it can, 2: and it has a label */
{
	static u32 buf[5120];			/* 20 KB, how far Ndless looks for a program inside a file */
	u8 *b = (u8 *)buf;
	int size = filesize(path), f, n, at = -1, kind = 1;
	const char *file = path;
	memset(g, 0, sizeof *g);
	if (size < 64 || !(f = plat_open(path, "rb"))) return 0;
	buf[0] = 0;
	n = plat_read(f, b, 64);
	if (n < 32) { plat_close(f); return 0; }
	if (buf[0] == 0x6E68655A) at = 0;	/* "Zehn" */
	else if (buf[0] == 0x00475250) {	/* "PRG": often with a Zehn inside */
		n += plat_read(f, b + 64, sizeof buf - 64);
		for (int i = 0; i + 8 < n / 4; i++) if (buf[i] == 0x6E68655A && buf[i + 1] == 1) { at = i * 4; break; }
	} else if (buf[0] != 0x544C4662) { plat_close(f); return 0; }	/* "bFLT" */
	for (const char *p = path; *p; p++) if (*p == '/') file = p + 1;
	strncpy(g->name, file, 33);
	n = strlen(g->name);
	if (n > 4 && !strcmp(g->name + n - 4, ".tns")) g->name[n -= 4] = 0;
	if (n > 4 && !strcmp(g->name + n - 4, ".prg")) g->name[n -= 4] = 0;
	g->size = size;
	if (at >= 0) {				/* name and author are written in the file */
		u32 rel = buf[at / 4 + 3], flags = buf[at / 4 + 4], extra = buf[at / 4 + 5], name = ~0u, by = ~0u;
		if (rel < 1000000 && flags < 64 && extra < 4000 && !plat_seek(f, at + 32 + rel * 4, 0)) {
			memset(buf, 0, 5000);
			plat_read(f, b, flags * 4 + extra);
			for (u32 i = 0; i < flags; i++) { if ((buf[i] & 255) == 8) name = buf[i] >> 8; if ((buf[i] & 255) == 9) by = buf[i] >> 8; }
			u8 *x = b + flags * 4;
			if (by < extra && plain(x + by, 60)) strncpy(g->author, (char *)x + by, 25);
			if (name < extra && plain(x + name, 60) && strcmp((char *)x + name, "(unknown)")) { memset(g->name, 0, 34); strncpy(g->name, (char *)x + name, 33); }
		}
	}
	if (size > TAIL && !plat_seek(f, size - TAIL, 0)) {
		buf[0] = 0;
		if (plat_read(f, b, TAIL) == TAIL && !strcmp((char *)b, "NspireLogo1") && buf[TAIL / 4 - 1] == 0x474C544E) {
			if (plain(b + 12, 32)) { memset(g->name, 0, 34); strncpy(g->name, (char *)b + 12, 32); }
			memcpy(g->logo, b + 44, sizeof g->logo);
			g->color = buf[(44 + 48 * 48 * 2) / 4];
			kind = 2;
		}
	}
	plat_close(f);
	return kind;
}

/* every key at once, with one look at the touchpad: bit 1 is UP and so on */
int heldkeys(void)
{
	u8 k[7];
	int m = 0;
	plat_keys(k);
	m = (k[0] >> 3 & 1) << 1 | (k[0] & 1) << 2 | (k[0] >> 1 & 1) << 3 | (k[0] >> 2 & 1) << 4 | (k[1] & 1) << 5;
	for (u32 i = 0; i < NKEYS; i++) if (keymap[i].code < 32 && (KEYROW(keymap[i].row) & keymap[i].col)) m |= 1 << keymap[i].code;
	return m;
}
int heldchar(void) { for (u32 i = 0; i < NKEYS; i++) if (keymap[i].code >= 32 && (KEYROW(keymap[i].row) & keymap[i].col)) return keymap[i].code; return 0; }
#ifndef NTLIB
int strcasecmp(const char *a, const char *b)
{
	for (;; a++, b++) {
		int x = (u8)*a, y = (u8)*b;
		if (x >= 'A' && x <= 'Z') x += 32;
		if (y >= 'A' && y <= 'Z') y += 32;
		if (x != y || !x) return x - y;
	}
}
#endif
int blend(int a, int b, int t)			/* t of 32 parts b */
{
	u32 x = (u16)a, y = (u16)b;
	x = (x | x << 16) & 0x07E0F81F;
	y = (y | y << 16) & 0x07E0F81F;
	x = (x * (32 - t) + y * t) >> 5 & 0x07E0F81F;
	return (u16)(x | x >> 16);
}

#ifndef NTLIB
void player(const u8 *g)
{
	clear(0xFFFF);
	con_on = 1;
	run_user(g);
	if (con_used) {			/* something was printed at the end: leave time to read it */
		u8 k[7];
		plat_show();
		while (any() && !(plat_keys(k) & SP_QUIT)) plat_frame_wait(10);
		while (!any() && !(plat_keys(k) & SP_QUIT)) plat_frame_wait(10);
	}
}
#endif
