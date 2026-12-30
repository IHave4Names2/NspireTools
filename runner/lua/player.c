/* Runs a Lua game made for TI's own Lua as an Ndless program: window, drawing, keys, touchpad, timer. prelude.lua has the rest.
   The Lua engine next to this file is Lua 5.1 by Lua.org, PUC-Rio (see lua.h for its license). */
#include <string.h>
#include <stdlib.h>
#include <stdio.h>
#include <math.h>
#include <setjmp.h>
#include "lua.h"
#include "lauxlib.h"
#include "lualib.h"
#include "font.h"
#include "prelude.h"
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned u32;

#define SW 320
#define SH 240
#define W 318
#define H 212
#define X0 1
#define Y0 27
u16 fb[SW * SH];
void plat_show(void), plat_save(const void *, int);
int plat_load(void *, int), plat_touch(int *, int *), plat_on_key(void);
unsigned plat_ms(void);
#define KEYROW(r) (*(volatile u16 *)(0x900E0000 + (r)))

static lua_State *L;
static int cx0, cy0, cx1, cy1;		/* where drawing is allowed, x1 and y1 not included */
static int nothing;			/* only measuring */
static u16 ink, paper = 0xFFFF;
static int font, italic, fake, pen = 1, dash;	/* font: line of font_metrics */
static int dirty, period, next_tick, quit, again, pointer = 1, px = W / 2, py = H / 2, seen;
static char title[40];

static u16 rgb(u32 c) { return (c >> 19 & 31) << 11 | (c >> 10 & 63) << 5 | (c >> 3 & 31); }
static u16 blend(u16 a, u16 b, int t)	/* t of 32 parts b */
{
	u32 x = (a | a << 16) & 0x07E0F81F, y = (b | b << 16) & 0x07E0F81F;
	x = (x * (32 - t) + y * t) >> 5 & 0x07E0F81F;
	return x | x >> 16;
}
static inline void dot(int x, int y) { if (x >= cx0 && x < cx1 && y >= cy0 && y < cy1) fb[(y + Y0) * SW + x + X0] = ink; }
static void span(int x, int y, int n)
{
	if (y < cy0 || y >= cy1) return;
	if (x < cx0) { n += x - cx0; x = cx0; }
	if (n > cx1 - x) n = cx1 - x;
	for (u16 *p = fb + (y + Y0) * SW + x + X0; n > 0; n--) *p++ = ink;
}
static void block(int x, int y, int w, int h)
{
	if (nothing) return;
	if (y < cy0) { h += y - cy0; y = cy0; }
	if (h > cy1 - y) h = cy1 - y;
	for (; h > 0; h--) span(x, y++, w);
}
static void allow(int x, int y, int w, int h) { cx0 = x < 0 ? 0 : x; cy0 = y < 0 ? 0 : y; cx1 = x + w > W ? W : x + w; cy1 = y + h > H ? H : y + h; }

static int dashes;
static void brush(int x, int y)
{
	if (dash) { int k = dashes++ >> (pen > 1); if (dash == 1 ? k & 1 : k % 6 > 3) return; }
	if (pen == 1) dot(x, y); else for (int i = 0; i < pen; i++) span(x - pen / 2, y - pen / 2 + i, pen);
}
static int lim(int v) { return v < -4000 ? -4000 : v > 4000 ? 4000 : v; }
static void line(int x0, int y0, int x1, int y1)
{
	if (nothing) return;
	x0 = lim(x0); y0 = lim(y0); x1 = lim(x1); y1 = lim(y1);
	int dx = x1 > x0 ? x1 - x0 : x0 - x1, dy = y1 > y0 ? y0 - y1 : y1 - y0, sx = x0 < x1 ? 1 : -1, sy = y0 < y1 ? 1 : -1, e = dx + dy;
	if (!dash && (!dx || !dy)) { block((x0 < x1 ? x0 : x1) - pen / 2, (y0 < y1 ? y0 : y1) - pen / 2, dx + pen, -dy + pen); return; }
	for (;;) {
		brush(x0, y0);
		if (x0 == x1 && y0 == y1) return;
		int t = 2 * e;
		if (t >= dy) { e += dy; x0 += sx; }
		if (t <= dx) { e += dx; y0 += sy; }
	}
}

/* ---- text ---- */

static int letter(const u8 **s)		/* one character of UTF-8 */
{
	const u8 *p = *s;
	int c = *p++, n = c >= 0xF0 ? 3 : c >= 0xE0 ? 2 : c >= 0xC0 ? 1 : 0;
	if (n) { c &= 63 >> n; while (n-- && (*p & 0xC0) == 0x80) c = c << 6 | (*p++ & 63); }
	*s = p;
	return c;
}
static int glyph(int c)
{
	int a = 0, b = NCHARS - 1;
	if (c >= 32 && c < 127) return c - 32;
	if (c == 0x2003 || c == 9) return 0;
	while (a <= b) { int m = (a + b) >> 1; if (font_chars[m] == c) return m; if (font_chars[m] < c) a = m + 1; else b = m - 1; }
	return -1;
}
static int width(const char *t)
{
	const u8 *s = (const u8 *)t;
	int w = 0, best = 0;
	while (*s) { int c = letter(&s), g; if (c == '\n') { if (w > best) best = w; w = 0; continue; } g = glyph(c); if (g >= 0) w += font_glyphs[font][g].step + fake; }
	return w > best ? w : best;
}
static int height(void) { return font_metrics[font][0] + font_metrics[font][1]; }
static int write_(int x, int y, const char *t)
{
	const u8 *s = (const u8 *)t;
	int x0 = x, up = font_metrics[font][0];
	while (*s) {
		int c = letter(&s), g;
		if (c == '\n') { x = x0; y += height(); continue; }
		if ((g = glyph(c)) < 0) continue;
		const u8 *b = font_bits + font_glyphs[font][g].at;
		int w = font_glyphs[font][g].w, h = font_glyphs[font][g].h, gx = x + font_glyphs[font][g].x, gy = y + font_glyphs[font][g].y, n = 0;
		if (!nothing && gx < W && gy < H && gx + w + 8 > 0 && gy + h > cy0)
			for (int j = 0; j < h; j++) {
				int lean = italic ? (y + up - gy - j) >> 2 : 0;
				for (int i = 0; i < w; i++, n++) {
					int v = b[n >> 2] >> (n & 3) * 2 & 3;
					if (v) for (int k = 0; k <= fake; k++) {
						int qx = gx + i + lean + k, qy = gy + j;
						if (qx < cx0 || qx >= cx1 || qy < cy0 || qy >= cy1) continue;
						u16 *p = fb + (qy + Y0) * SW + qx + X0;
						*p = v == 3 ? ink : blend(*p, ink, v * 11);
					}
				}
			}
		x += font_glyphs[font][g].step + fake;
	}
	return x;
}

/* ---- gc ---- */

static int num(int i) { return (int)floor(luaL_checknumber(L, i) + 0.5); }	/* numbers come in halves too */
static int opt(int i, int d) { return lua_isnoneornil(L, i) ? d : num(i); }
#define FN(n) static int n(lua_State *l) { L = l;

FN(g_color)
	u32 c;
	if (lua_istable(L, 2)) { lua_rawgeti(L, 2, 1); lua_rawgeti(L, 2, 2); lua_rawgeti(L, 2, 3); c = (num(-3) & 255) << 16 | (num(-2) & 255) << 8 | (num(-1) & 255); }
	else if (lua_isnoneornil(L, 3)) c = (u32)(int)luaL_optnumber(L, 2, 0);
	else { int r = num(2), g = num(3), b = opt(4, 0); r = r < 0 ? 0 : r > 255 ? 255 : r; g = g < 0 ? 0 : g > 255 ? 255 : g; b = b < 0 ? 0 : b > 255 ? 255 : b; c = r << 16 | g << 8 | b; }
	ink = rgb(c);
	return 0;
}
FN(g_font)
	static int size = 11, face, bold;
	int was = size, wasf = face, wasb = bold | italic << 1;
	const char *f = luaL_optstring(L, 2, "sansserif"), *s = luaL_optstring(L, 3, "r");
	size = opt(4, 11);
	face = !strcmp(f, "serif");
	bold = strchr(s, 'b') != 0;
	italic = strchr(s, 'i') != 0;
	int k = 0;
	while (k < 6 && font_sizes[k + 1] <= size) k++;
	fake = face && bold;
	font = (face ? 14 : bold ? 7 : 0) + k;
	lua_pushstring(L, wasf ? "serif" : "sansserif");
	lua_pushstring(L, &"r\0\0b\0\0i\0\0bi"[wasb * 3]);
	lua_pushinteger(L, was);
	return 3;
}
FN(g_pen)
	const char *a = lua_isstring(L, 2) ? lua_tostring(L, 2) : "thin", *b = luaL_optstring(L, 3, "smooth");
	pen = *a == 'm' ? 2 : !strcmp(a, "thick") ? 3 : 1;
	dash = !strcmp(b, "dotted") ? 1 : !strcmp(b, "dashed") ? 2 : 0;
	return 0;
}
FN(g_line) dashes = 0; line(num(2), num(3), num(4), num(5)); return 0; }
FN(g_rect)
	int x = num(2), y = num(3), w = num(4), h = num(5);
	dashes = 0;
	line(x, y, x + w, y); line(x, y + h, x + w, y + h); line(x, y, x, y + h); line(x + w, y, x + w, y + h);
	return 0;
}
FN(g_fill) block(num(2), num(3), num(4), num(5)); return 0; }
static int points(int i, int *p, int max)
{
	int n;
	luaL_checktype(L, i, LUA_TTABLE);
	n = (int)lua_objlen(L, i);
	if (n > max) n = max;
	for (int k = 0; k < n; k++) { lua_rawgeti(L, i, k + 1); p[k] = lim(num(-1)); lua_pop(L, 1); }
	return n / 2;
}
#define MAXP 1024
static int pt[MAXP * 2];
FN(g_poly)
	int n = points(2, pt, MAXP * 2);
	dashes = 0;
	for (int i = 1; i < n; i++) line(pt[2 * i - 2], pt[2 * i - 1], pt[2 * i], pt[2 * i + 1]);
	return 0;
}
FN(g_fillpoly)
	static int xs[MAXP];
	int n = points(2, pt, MAXP * 2);
	if (nothing || n < 2) return 0;
	for (int y = cy0; y < cy1; y++) {
		int k = 0;
		for (int i = 0, j = n - 1; i < n; j = i++) {
			int ay = pt[2 * i + 1], by = pt[2 * j + 1];
			if ((ay <= y) == (by <= y)) continue;
			int ax = pt[2 * i], x = ax + (int)(((2 * (y - ay) + 1) * (pt[2 * j] - ax)) / (2 * (by - ay))), m = k++;
			for (; m > 0 && xs[m - 1] > x; m--) xs[m] = xs[m - 1];
			xs[m] = x;
		}
		for (int i = 0; i + 1 < k; i += 2) span(xs[i], y, xs[i + 1] - xs[i] + 1);
	}
	return 0;
}
static int side(int x, int y, int ax, int ay) { return ax * y - ay * x; }	/* > 0: counterclockwise from a */
static void arc(int x, int y, int w, int h, double from, double sweep, int solid)
{
	if (nothing || w <= 0 || h <= 0) return;
	if (w > 2000) w = 2000;
	if (h > 2000) h = 2000;
	if (sweep < 0) { from += sweep; sweep = -sweep; }
	int all = sweep >= 360, wide = sweep > 180;
	double k = 3.14159265358979 / 180, a = from * k, b = (from + sweep) * k;
	int ax = (int)(cos(a) * 1024), ay = (int)(sin(a) * 1024), bx = (int)(cos(b) * 1024), by = (int)(sin(b) * 1024);
	if (solid) {
		for (int j = 0; j < h; j++) {
			int dy = 2 * j + 1 - h, n = 0;		/* in halves of a pixel */
			if (y + j < cy0 || y + j >= cy1) continue;
			double r = 1 - (double)(dy * dy) / ((double)h * h);
			n = r > 0 ? (int)(sqrt(r) * w + 0.5) : 0;	/* length of this row */
			int l = x + (w - n + 1) / 2;
			if (all) { span(l, y + j, n); continue; }
			for (int i = 0; i < n; i++) {
				int u = (2 * (l + i - x) + 1 - w) * (h > w ? h : 1), v = -dy * (w > h || h == w ? 1 : 1);
				u = 2 * (l + i - x) + 1 - w;
				v = -dy;
				int p = side(u * h, v * w, ax, ay) >= 0, q = side(u * h, v * w, bx, by) <= 0;
				if (wide ? p || q : p && q) dot(l + i, y + j);
			}
		}
		return;
	}
	int n = (int)(sweep / 6) + 4, ox = 0, oy = 0;
	if (w + h > 100) n *= 2;
	double cx = x + w * 0.5, cy = y + h * 0.5;
	dashes = 0;
	for (int i = 0; i <= n; i++) {
		double t = (from + (all ? 360 : sweep) * i / n) * k;
		int qx = (int)floor(cx + cos(t) * w * 0.5 + 0.5), qy = (int)floor(cy - sin(t) * h * 0.5 + 0.5);
		if (i) line(ox, oy, qx, qy);
		ox = qx; oy = qy;
	}
}
FN(g_arc) arc(num(2), num(3), num(4), num(5), luaL_optnumber(L, 6, 0), luaL_optnumber(L, 7, 360), 0); return 0; }
FN(g_fillarc) arc(num(2), num(3), num(4), num(5), luaL_optnumber(L, 6, 0), luaL_optnumber(L, 7, 360), 1); return 0; }
FN(g_text)
	const char *t = luaL_checkstring(L, 2), *v = luaL_optstring(L, 5, "none");
	int x = opt(3, 0), y = opt(4, 0);
	if (*v == 't') ; else if (*v == 'm') y -= height() / 2; else if (!strcmp(v, "baseline")) y -= font_metrics[font][0]; else y -= height();
	lua_pushinteger(L, write_(x, y, t));
	return 1;
}
FN(g_textw) lua_pushinteger(L, width(luaL_checkstring(L, 2))); return 1; }
FN(g_texth) lua_pushinteger(L, height()); return 1; }
FN(g_clip)
	const char *m = luaL_checkstring(L, 2);
	int x = opt(3, 0), y = opt(4, 0), w = opt(5, W), h = opt(6, H);
	if (*m == 'r') allow(0, 0, W, H);
	else if (*m == 'n') allow(0, 0, 0, 0);
	else if (*m == 'i') { int a = cx0, b = cy0, c = cx1, d = cy1; allow(x, y, w, h); if (cx0 < a) cx0 = a; if (cy0 < b) cy0 = b; if (cx1 > c) cx1 = c; if (cy1 > d) cy1 = d; }
	else allow(x, y, w, h);
	return 0;
}
FN(g_none) return 0; }

/* ---- pictures: 15 bits of color and one that says whether to draw ---- */

typedef struct { int w, h; u16 p[1]; } Pic;
static Pic *newpic(int w, int h)
{
	if (w < 1 || h < 1 || w > 4096 || h > 4096 || w * h > 4000000) luaL_error(L, "bad size of an image");
	Pic *p = lua_newuserdata(L, sizeof(Pic) + w * h * 2);
	p->w = w;
	p->h = h;
	luaL_getmetatable(L, "TI.Image");
	lua_setmetatable(L, -2);
	return p;
}
static u32 le(const char *s, int n) { u32 v = 0; while (n--) v = v << 8 | (u8)s[n]; return v; }
FN(i_new)
	size_t n;
	if (lua_isnumber(L, 1) && lua_isnumber(L, 2)) { int a = num(1), b = num(2); Pic *p = newpic(a, b); for (int i = 0; i < p->w * p->h; i++) p->p[i] = 0xFFFF; return 1; }
	const char *s = luaL_checklstring(L, 1, &n);
	if (n < 20) return luaL_error(L, "bad image");
	int w = (int)le(s, 4), h = (int)le(s + 4, 4), row = (int)le(s + 12, 4);
	Pic *p = newpic(w, h);
	if (row < w * 2) row = w * 2;
	for (int y = 0; y < h; y++) for (int x = 0; x < w; x++) { u32 at = 20 + y * row + x * 2; p->p[y * w + x] = at + 2 <= n ? (u16)le(s + at, 2) : 0; }
	return 1;
}
#define PIC(i) ((Pic *)luaL_checkudata(L, i, "TI.Image"))
FN(i_width) lua_pushinteger(L, PIC(1)->w); return 1; }
FN(i_height) lua_pushinteger(L, PIC(1)->h); return 1; }
FN(i_copy)
	Pic *a = PIC(1);
	int w = opt(2, a->w), h = opt(3, a->h);
	Pic *b = newpic(w, h);
	for (int y = 0; y < b->h; y++) for (int x = 0; x < b->w; x++) b->p[y * b->w + x] = a->p[(2 * y + 1) * a->h / (2 * b->h) * a->w + (2 * x + 1) * a->w / (2 * b->w)];
	return 1;
}
FN(i_rotate)
	Pic *a = PIC(1);
	double t = luaL_checknumber(L, 2) * 3.14159265358979 / 180, s = sin(t), c = cos(t);
	int w = (int)(fabs(a->w * c) + fabs(a->h * s) + 0.999), h = (int)(fabs(a->w * s) + fabs(a->h * c) + 0.999);
	Pic *b = newpic(w, h);
	int si = (int)floor(s * 65536 + 0.5), ci = (int)floor(c * 65536 + 0.5);
	for (int y = 0; y < b->h; y++) for (int x = 0; x < b->w; x++) {
		int u = 2 * x + 1 - b->w, v = 2 * y + 1 - b->h;		/* halves of a pixel, from the middle */
		int p = ((u * ci - v * si) >> 16) + a->w, q = ((u * si + v * ci) >> 16) + a->h;
		p >>= 1; q >>= 1;
		b->p[y * b->w + x] = p >= 0 && q >= 0 && p < a->w && q < a->h ? a->p[q * a->w + p] : 0;
	}
	return 1;
}
FN(g_image)
	Pic *a = PIC(2);
	int x = opt(3, 0), y = opt(4, 0);
	if (nothing) return 0;
	for (int j = 0; j < a->h; j++) {
		int qy = y + j;
		if (qy < cy0 || qy >= cy1) continue;
		const u16 *s = a->p + j * a->w;
		u16 *o = fb + (qy + Y0) * SW + X0 + x;
		int i = x < cx0 ? cx0 - x : 0, e = cx1 - x < a->w ? cx1 - x : a->w;
		for (; i < e; i++) { u16 v = s[i]; if (v >> 15) o[i] = (v & 0x7FE0) << 1 | (v & 31) | (v >> 4 & 0x20); }
	}
	return 0;
}

/* ---- the machine ---- */

FN(n_invalidate) dirty = 1; return 0; }
FN(n_ms) lua_pushnumber(L, (lua_Number)plat_ms()); return 1; }
FN(n_timer) period = num(1); next_tick = (int)plat_ms() + period; return 0; }
FN(n_cursor) pointer = lua_toboolean(L, 1); return 0; }
FN(n_background) paper = rgb((u32)(int)luaL_optnumber(L, 1, 0xFFFFFF)); dirty = 1; return 0; }
FN(n_measure) lua_pushboolean(L, nothing); nothing = lua_toboolean(L, 1); return 1; }
FN(n_leave) quit = 1; again = lua_toboolean(L, 1); return 0; }

static const luaL_Reg gc[] = { { "setColorRGB", g_color }, { "setFont", g_font }, { "setPen", g_pen }, { "drawLine", g_line }, { "drawRect", g_rect }, { "fillRect", g_fill },
	{ "drawPolyLine", g_poly }, { "fillPolygon", g_fillpoly }, { "drawArc", g_arc }, { "fillArc", g_fillarc }, { "drawString", g_text }, { "getStringWidth", g_textw }, { "getStringHeight", g_texth },
	{ "clipRect", g_clip }, { "drawImage", g_image }, { "setAlpha", g_none }, { "begin", g_none }, { "finish", g_none }, { 0, 0 } };
static const luaL_Reg img[] = { { "width", i_width }, { "height", i_height }, { "copy", i_copy }, { "rotate", i_rotate }, { 0, 0 } };
static const luaL_Reg nat[] = { { "invalidate", n_invalidate }, { "ms", n_ms }, { "timer", n_timer }, { "cursor", n_cursor }, { "background", n_background }, { "measure", n_measure }, { "leave", n_leave }, { "image", i_new }, { 0, 0 } };
static const luaL_Reg libs[] = { { "", luaopen_base }, { "table", luaopen_table }, { "string", luaopen_string }, { "math", luaopen_math }, { 0, 0 } };

static void stopkey(lua_State *l, lua_Debug *d)
{
	(void)d;
	if (plat_on_key()) { quit = 1; lua_pushliteral(l, "stopped"); lua_error(l); }
}

/* a report nobody can miss */
static void report(const char *what)
{
	char b[300];
	const char *head = "";
	if (what && !strncmp(what, "game:", 5)) { what += 5; head = "Line "; }
	strcpy(b, head);
	strncat(b, what ? what : "(no message)", 280);
	b[299] = 0;
	nothing = italic = fake = 0;
	allow(0, 0, W, H);
	ink = 0xFFFF; block(0, 0, W, H);
	ink = 0xC104; font = 7 + 4; write_(10, 8, "The game stopped with an error");
	ink = 0x18E3; font = 3;
	char *s = b;
	for (int y = 38; *s && y < 180; y += 17) {	/* break into lines */
		int n = strlen(s), k = n;
		for (;;) { char c = s[k]; s[k] = 0; int w = width(s); s[k] = c; if (w <= 296 || k < 2) break; int j = k - 1; while (j > 1 && s[j] != ' ') j--; k = j > 1 ? j : k - 1; }
		char c = s[k];
		s[k] = 0;
		write_(10, y, s);
		s[k] = c;
		s += k;
		while (*s == ' ' || *s == '\n') s++;
	}
	ink = 0x7BEF; write_(10, 188, "Press esc to leave");
	plat_show();
	while (KEYROW(0x1C) & 0x80) plat_ms();
	while (!(KEYROW(0x1C) & 0x80) && !plat_on_key()) plat_ms();
	quit = 1;
	again = 0;
}

static int trace(lua_State *l)		/* adds where it happened */
{
	lua_Debug d;
	int n = 1;
	if (!lua_isstring(l, 1)) { lua_pushliteral(l, "the game raised an error that is not a text"); lua_replace(l, 1); }
	lua_newtable(l);
	lua_pushvalue(l, 1); lua_setfield(l, -2, "text");
	while (lua_getstack(l, n++, &d)) { lua_getinfo(l, "Sl", &d); if (d.currentline > 0 && d.source[0] == '=' && d.source[1] == 'g') { lua_pushinteger(l, d.currentline); lua_setfield(l, -2, "line"); break; } }
	return 1;
}
static int events;			/* the table prelude.lua returned, in the registry */
static void failed(void)		/* the table of trace is on top of the stack */
{
	if (quit) { lua_settop(L, 0); return; }
	int t = lua_gettop(L);
	if (!lua_istable(L, t)) { report(lua_isstring(L, t) ? lua_tostring(L, t) : "out of memory"); lua_settop(L, 0); return; }
	lua_getfield(L, t, "text");
	lua_getfield(L, t, "line");
	lua_rawgeti(L, LUA_REGISTRYINDEX, events);
	if (lua_istable(L, -1)) {
		lua_getfield(L, -1, "failed");
		lua_pushinteger(L, lua_tointeger(L, t + 2)); lua_pushvalue(L, t + 1); lua_pushliteral(L, "");
		if (!lua_pcall(L, 3, 1, 0) && lua_toboolean(L, -1)) { lua_settop(L, 0); return; }
	}
	report(lua_tostring(L, t + 1));
	lua_settop(L, 0);
}
/* calls a function of prelude.lua with n values that are on the stack */
static int tell(const char *f, int n, int results)
{
	lua_pushcfunction(L, trace);
	lua_insert(L, 1);
	lua_rawgeti(L, LUA_REGISTRYINDEX, events);
	lua_getfield(L, -1, f);
	lua_remove(L, -2);
	lua_insert(L, 2);
	if (lua_pcall(L, n, results, 1)) { failed(); return 0; }
	return 1;
}
static void ev(const char *name) { if (quit) return; lua_settop(L, 0); lua_pushstring(L, name); tell("event", 1, 0); lua_settop(L, 0); }
static void ev1(const char *name, const char *a) { if (quit) return; lua_settop(L, 0); lua_pushstring(L, name); lua_pushstring(L, a); tell("event", 2, 0); lua_settop(L, 0); }
static void evxy(const char *name, int x, int y) { if (quit) return; lua_settop(L, 0); lua_pushstring(L, name); lua_pushinteger(L, x); lua_pushinteger(L, y); tell("event", 3, 0); lua_settop(L, 0); }

static u16 under[12 * 12];
static void arrow(int on)		/* the pointer, over the finished picture */
{
	static const char *const m[11] = { "x", "xx", "x.x", "x..x", "x...x", "x....x", "x.....x", "x...xxx", "x.x.x", "xx x.x", "    xx" };
	for (int j = 0; j < 11; j++) for (int i = 0; m[j][i]; i++) {
		int x = px + X0 + i, y = py + Y0 + j;
		if (x >= SW || y >= SH) continue;
		u16 *p = fb + y * SW + x;
		if (!on) *p = under[j * 12 + i]; else { under[j * 12 + i] = *p; if (m[j][i] != ' ') *p = m[j][i] == 'x' ? 0 : 0xFFFF; }
	}
}
static void header(void)
{
	int f = font, i = italic, k = fake, n = nothing;
	u16 c = ink;
	for (int x = 0; x < SW * SH; x++) if (x < SW * Y0 || x >= SW * (Y0 + H) || x % SW < X0 || x % SW >= X0 + W) fb[x] = 0x2126;
	allow(0, 0, W, H);
	cy0 = -Y0;
	cy1 = 0;
	nothing = italic = fake = 0;
	ink = 0xFFFF; font = 7 + 2; write_(8, -21, title);
	ink = 0x9CF3; font = 1; write_(W - 8 - width("menu  options    on  leave"), -20, "menu  options    on  leave");
	font = f; italic = i; fake = k; nothing = n; ink = c;
	allow(0, 0, W, H);
}
static void paint(void)
{
	static int shown;
	dirty = 0;
	allow(0, 0, W, H);
	nothing = 0;
	ink = paper; block(0, 0, W, H);
	ink = 0; pen = 1; dash = 0;
	font = 3; italic = fake = 0;
	lua_settop(L, 0);
	lua_pushstring(L, "paint");
	lua_getfield(L, LUA_REGISTRYINDEX, "gc");
	lua_pushinteger(L, 0); lua_pushinteger(L, 0); lua_pushinteger(L, W); lua_pushinteger(L, H);
	tell("event", 6, 0);
	lua_settop(L, 0);
	(void)shown;
	if (quit) return;
	int on = pointer && seen;
	if (on) arrow(1);
	plat_show();
	if (on) arrow(0);
}

/* ---- keys ---- */

enum { UP = 1, DOWN, LEFT, RIGHT, ENTER, RETURN, ESC, TAB, DEL, MENU, SHIFT = 32, CTRL = 64 };
static const struct { u8 code, row; u16 col; } keymap[] = {
	{ ENTER, 0x10, 2 }, { RETURN, 0x10, 1 }, { ESC, 0x1C, 0x80 }, { TAB, 0x1C, 0x200 }, { DEL, 0x1A, 0x200 }, { MENU, 0x1C, 0x20 },
	{ '0', 0x10, 0x80 }, { '1', 0x12, 0x80 }, { '4', 0x14, 0x80 }, { '7', 0x16, 0x80 }, { '2', 0x1C, 0x10 }, { '5', 0x1A, 0x40 }, { '8', 0x1C, 0x40 },
	{ '3', 0x12, 8 }, { '6', 0x14, 8 }, { '9', 0x16, 8 }, { '_', 0x10, 8 }, { '.', 0x1A, 0x10 }, { '(', 0x1A, 0x20 }, { ')', 0x1A, 8 },
	{ '+', 0x1C, 4 }, { '-', 0x1A, 4 }, { '*', 0x18, 0x100 }, { '/', 0x16, 0x100 }, { '^', 0x18, 0x200 }, { '=', 0x18, 0x80 }, { ',', 0x1E, 0x400 }, { '2' + 128, 0x14, 0x200 }, { 'p' + 128, 0x12, 0x100 }, { '?', 0x10, 0x100 },
	{ 'a', 0x18, 0x40 }, { 'b', 0x18, 0x20 }, { 'c', 0x18, 0x10 }, { 'd', 0x18, 4 }, { 'e', 0x18, 2 }, { 'f', 0x18, 1 },
	{ 'g', 0x16, 0x40 }, { 'h', 0x16, 0x20 }, { 'i', 0x16, 0x10 }, { 'j', 0x16, 4 }, { 'k', 0x16, 2 }, { 'l', 0x16, 1 },
	{ 'm', 0x14, 0x40 }, { 'n', 0x14, 0x20 }, { 'o', 0x14, 0x10 }, { 'p', 0x14, 4 }, { 'q', 0x14, 2 }, { 'r', 0x14, 1 },
	{ 's', 0x12, 0x40 }, { 't', 0x12, 0x20 }, { 'u', 0x12, 0x10 }, { 'v', 0x12, 4 }, { 'w', 0x12, 2 }, { 'x', 0x12, 1 },
	{ 'y', 0x10, 0x40 }, { 'z', 0x10, 0x20 }, { ' ', 0x10, 0x10 },
};
#define NKEYS (int)(sizeof keymap / sizeof *keymap)
static int idle_since;
static void press(int k)
{
	int shift = KEYROW(0x1E) & 0x100, ctrl = KEYROW(0x1E) & 0x200;
	char t[4] = { 0 };
	static const char *const ar[] = { "up", "down", "left", "right" };
	if (k <= RIGHT) { ev1("arrowKey", ar[k - 1]); return; }
	switch (k) {
	case ENTER: ev("enterKey"); return;
	case RETURN: ev("returnKey"); return;
	case ESC: ev("escapeKey"); return;
	case TAB: ev(shift ? "backtabKey" : "tabKey"); return;
	case DEL: ev(ctrl ? "clearKey" : shift ? "deleteKey" : "backspaceKey"); return;
	case MENU: ev(ctrl ? "contextMenu" : "menuKey"); return;
	case '_': ev1("charIn", "\xE2\x88\x92"); return;
	case '2' + 128: ev1("charIn", "\xC2\xB2"); return;
	case 'p' + 128: ev1("charIn", "\xCF\x80"); return;
	}
	if (ctrl) { if (k == 'c') ev("copy"); else if (k == 'x') ev("cut"); else if (k == 'v') ev("paste"); return; }
	t[0] = shift && k >= 'a' && k <= 'z' ? k - 32 : k;
	ev1("charIn", t);
}
static void input(void)
{
	static u8 was[NKEYS];
	static int hold, since, lx, ly, touching, down;
	int now = (int)plat_ms(), x = 0, y = 0, t = plat_touch(&x, &y), dir = 0;
	if (t == 2) {
		if (x < 340) dir = LEFT; else if (x > 684) dir = RIGHT; else if (y > 684) dir = UP; else if (y < 340) dir = DOWN;
		if (!dir && !down) { down = 1; seen = pointer; evxy("mouseDown", px, py); }
	} else if (down) { down = 0; evxy("mouseUp", px, py); }
	if (t == 1 && !dir) {
		if (touching && (x != lx || y != ly)) {		/* a finger that slides moves the pointer */
			px += (x - lx) * 3 >> 3; py -= (y - ly) * 9 >> 5;
			px = px < 0 ? 0 : px >= W ? W - 1 : px;
			py = py < 0 ? 0 : py >= H ? H - 1 : py;
			seen = 1;
			dirty = 1;
			evxy("mouseMove", px, py);
		}
		if (!touching || ((x - lx) * 3 >> 3) || ((y - ly) * 9 >> 5)) { lx = x; ly = y; }
		touching = 1;
	} else touching = 0;
	int k = dir, first = 0;
	static int lastdir;
	if (dir && dir != lastdir) first = 1;
	lastdir = dir;
	for (int i = 0; i < NKEYS; i++) {
		int d = (KEYROW(keymap[i].row) & keymap[i].col) != 0;
		if (d && !was[i]) { k = keymap[i].code; first = 1; }
		was[i] = d;
		if (d && !k && hold == keymap[i].code) k = hold;
	}
	if (k || t) idle_since = now;
	if (!k) { hold = 0; return; }
	if (first) { hold = k; since = now + 350; seen = 0; press(k); }
	else if (k == hold && now - since >= 0 && (k <= RIGHT || k == DEL || k >= 32)) { since = now + 70; press(k); }
}

static jmp_buf out;
void exit(int n) { (void)n; longjmp(out, 1); }	/* the engine only calls this when there is no way on */
static int panic(lua_State *l) { (void)l; return 0; }
static void *mem(void *ud, void *p, size_t o, size_t n) { (void)ud; (void)o; if (!n) { free(p); return 0; } return realloc(p, n); }
static char saved[200000];

static int prepare(lua_State *l)
{
	const u8 *g = lua_touserdata(l, 1);
	for (const luaL_Reg *r = libs; r->func; r++) { lua_pushcfunction(l, r->func); lua_pushstring(l, r->name); lua_call(l, 1, 0); }
	luaL_newmetatable(l, "TI.Image");
	lua_pushvalue(l, -1); lua_setfield(l, -2, "__index");
	luaL_register(l, 0, img);
	lua_newuserdata(l, 4);
	luaL_newmetatable(l, "TI.GC");
	lua_pushvalue(l, -1); lua_setfield(l, -2, "__index");
	luaL_register(l, 0, gc);
	lua_setmetatable(l, -2);
	lua_setfield(l, LUA_REGISTRYINDEX, "gc");
	lua_settop(l, 1);
	if (luaL_loadbuffer(l, prelude, sizeof prelude, "=player")) lua_error(l);
	lua_newtable(l);
	luaL_register(l, 0, nat);
	lua_getfield(l, LUA_REGISTRYINDEX, "gc"); lua_setfield(l, -2, "gc");
	lua_newtable(l);				/* pictures that came with the document */
	u32 n = le((const char *)g + 4, 4);
	const u8 *p = g + 8 + n;
	for (u32 i = le((const char *)p, 4), k = (p += 4, 0); k < i; k++) { u32 a = le((const char *)p, 4), b = le((const char *)p + 4, 4); lua_pushlstring(l, (const char *)p + 8, a); lua_pushlstring(l, (const char *)p + 8 + a, b); lua_settable(l, -3); p += 8 + a + b; }
	lua_setfield(l, -2, "images");
	lua_call(l, 1, 1);
	events = luaL_ref(l, LUA_REGISTRYINDEX);
	return 0;
}

void player(const u8 *g)	/* "NLUA", length and text of the program, pictures; before it a title of 32 letters */
{
	memcpy(title, g, 31);
	g += 32;
	if (setjmp(out)) { report("The game used more memory than there is."); return; }
	do {
		quit = again = period = 0;
		paper = 0xFFFF;
		pointer = 1;
		font = 3;
		allow(0, 0, W, H);
		header();
		if (!(L = lua_newstate(mem, 0))) { report("There is not enough memory."); return; }
		lua_atpanic(L, panic);
		idle_since = (int)plat_ms();
		srand(plat_ms());
		if (lua_cpcall(L, prepare, (void *)g)) report(lua_tostring(L, -1));
		else {
			lua_settop(L, 0);
			lua_sethook(L, stopkey, LUA_MASKCOUNT, 20000);
			lua_pushcfunction(L, trace);
			if (luaL_loadbuffer(L, (const char *)g + 8, le((const char *)g + 4, 4), "=game")) report(lua_tostring(L, -1));
			else if (lua_pcall(L, 0, 0, 1)) failed();
			lua_settop(L, 0);
			if (!quit) {
				int n = plat_load(saved, sizeof saved - 1);
				if (n > 0) lua_pushlstring(L, saved, n); else lua_pushnil(L);
				tell("start", 1, 0);
				lua_settop(L, 0);
			}
			dirty = 1;
			while (!quit) {
				int now = (int)plat_ms();
				if (plat_on_key()) { quit = 1; break; }
				input();
				if (period && !quit && now - next_tick >= 0) {
					next_tick += period;
					if (now - next_tick > 0) next_tick = now + period;	/* too slow: do not pile up */
					ev("timer");
				}
				if (dirty && !quit) paint();
				if (now - idle_since > 900000) quit = 1;	/* nobody there: back, so that the calculator can turn off */
				while (!quit && (int)plat_ms() - now < 10) ;
			}
			lua_sethook(L, 0, 0, 0);
			lua_settop(L, 0);
			int was = again;
			quit = 0;
			if (tell("save", 0, 1) && lua_isstring(L, -1)) { size_t n; const char *s = lua_tolstring(L, -1, &n); if (n < sizeof saved) plat_save(s, (int)n); }
			again = was;
		}
		lua_close(L);
		while (plat_on_key()) plat_ms();
	} while (again);
}
