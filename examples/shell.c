// A game shell. Every program Ndless can start is a cartridge with its own label.
// This is the shell that Install on the Shell page puts on the calculator. Change anything you like,
// press F5, then Send. Useful places to start: the colors in themes[], and draw_home.

#pragma author "NspireTools shell"

#define SHELL_NAME "Cartridge"
#define APP_COLORS 0x10A4, 0x1A6B, 0x3C7F, 0xFFFF, 0x9D17, 0x1907

typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
#define FB_W 320
#define FB_H 240
static u16 *fb;

static void copy(char *d, const char *s, int room) { int i = 0; for (; i < room - 1 && s[i]; i++) d[i] = s[i]; d[i] = 0; }
static void add(char *d, const char *s, int room) { int n = strlen(d); if (n < room) copy(d + n, s, room - n); }
static int same(const char *a, const char *b) { return !strcmp(a, b); }
static void number(char *d, u32 v) { sprintf(d, "%u", v); }
static u32 hash(const char *s) { u32 h = 2166136261u; for (; *s; s++) h = (h ^ (u8)*s) * 16777619u; return h ? h : 1; }

/* ---- games ---- */

#define L 48			/* a label is 48x48 */
#define HOLE 0xF81F
#define MAXG 240
enum { FAV = 1, HIDDEN = 2 };
typedef struct {
	char path[256], name[34], by[26];
	u16 color, plays;
	u8 flags, labeled;
	u32 last, size, id;
} Game;
static Game games[MAXG];
static u16 labels[MAXG][L * L];
static int ngames, shown[MAXG], nshown, more;
static const char *docs;	/* the folder My Documents */
static GAMEINFO info;

static struct {
	char magic[8];
	u8 theme, view, back, tab, clock, idle, hidden, sound;
	u32 last;		/* the game played last */
	u32 n;
	struct { u32 id, last; u16 plays, flags; } g[1000];
} data;
#define MAGIC "NSHELL1"

static const char shellname[24] = SHELL_NAME;
typedef struct { const char *name; u16 top, bottom, accent, text, dim, panel; } Theme;
static Theme themes[8] = {
	{ "NspireTools", APP_COLORS },	/* name, top, bottom, accent, text, dim, panel */
	{ "Midnight", 0x0843, 0x192C, 0x4D7F, 0xFFFF, 0x8CB4, 0x10A6 },
	{ "Sunset", 0x2826, 0xC22A, 0xFD6A, 0xFFFF, 0xDD55, 0x38A8 },
	{ "Forest", 0x08E3, 0x1B88, 0x9F2C, 0xFFFF, 0x9DD3, 0x1165 },
	{ "Candy", 0x5010, 0xDA97, 0xFFE9, 0xFFFF, 0xF65C, 0x6812 },
	{ "Paper", 0xEF5B, 0xCE57, 0xD983, 0x18E3, 0x73AE, 0xFFDF },
	{ "Gameboy", 0x9DE1, 0x8D61, 0x0A81, 0x09A1, 0x3306, 0xAE64 },
	{ "Arcade", 0x0000, 0x2004, 0xF810, 0x07FF, 0x7BEF, 0x1002 },
};
static const Theme *T = themes;

static const u16 hues[12] = { 0xE28A, 0xEC47, 0xD5A6, 0x7DA9, 0x3D8F, 0x2D55, 0x3BFA, 0x5B3B, 0x8ADA, 0xBA98, 0xD270, 0x8410 };

/* ---- drawing ---- */

static inline u16 halve(u16 c) { return c >> 1 & 0x7BEF; }
static u16 ink(u16 c) { return (c >> 11) * 2 + (c >> 5 & 63) * 2 + (c & 31) > 130 ? 0x0841 : 0xFFFF; }	/* readable on c */
static void shade(int x, int y, int w, int h, u16 c)	/* halfway to a color */
{
	if (x < 0) { w += x; x = 0; }
	if (y < 0) { h += y; y = 0; }
	if (w > FB_W - x) w = FB_W - x;
	if (h > FB_H - y) h = FB_H - y;
	c = halve(c);
	for (; h > 0; h--, y++) { u16 *p = fb + y * FB_W + x; for (int i = 0; i < w; i++) p[i] = halve(p[i]) + c; }
}
static void box(int x, int y, int w, int h, int r, u16 c)	/* round corners, r pixels in steps */
{
	for (int i = 0; i < r; i++) {
		int in = r - i - (i > 0) * (r > 2);
		if (in < 1) in = i ? 0 : 1;
		fill(x + in, y + i, w - 2 * in, 1, c);
		fill(x + in, y + h - 1 - i, w - 2 * in, 1, c);
	}
	fill(x, y + r, w, h - 2 * r, c);
}
static void border(int x, int y, int w, int h, int t, u16 c)
{
	fill(x, y, w, t, c); fill(x, y + h - t, w, t, c); fill(x, y + t, t, h - 2 * t, c); fill(x + w - t, y + t, t, h - 2 * t, c);
}
static void words(int x, int y, const char *t, int size, u16 color) { bigtext(x, y, t, color, size); }
static int wide(const char *t, int s) { int n = 0; for (; *t; t++) n += (*t & 0xC0) != 0x80; return n * 6 * s - s; }
static void center(int x, int y, const char *t, int s, u16 c) { words(x - wide(t, s) / 2, y, t, s, c); }
static void right(int x, int y, const char *t, u16 c) { words(x - wide(t, 1), y, t, 1, c); }
static void star(int x, int y, u16 c)
{
	static const u8 s[9] = { 0x10, 0x10, 0x38, 0xFE, 0x7C, 0x38, 0x6C, 0x44, 0 };
	for (int j = 0; j < 9; j++) for (int i = 0; i < 8; i++) if (s[j] >> i & 1) fill(x + i, y + j, 1, 1, c);
}

static u16 sky[FB_H];
static struct { short x, y, v; } stars[70];
static u32 seed = 1;
static u32 rnd(void) { seed ^= seed << 13; seed ^= seed >> 17; seed ^= seed << 5; return seed; }
static void set_theme(void)
{
	T = themes + (data.theme & 7);
	for (int y = 0; y < FB_H; y++) sky[y] = blend(T->top, T->bottom, y * 32 / FB_H);
}
static void background(int tick, int slide)
{
	for (int y = 0; y < FB_H; y++) {
		u32 v = sky[y] * 0x10001u, *p = (u32 *)(fb + y * FB_W);
		for (int i = 0; i < FB_W / 2; i += 4, p += 4) p[0] = p[1] = p[2] = p[3] = v;
	}
	if (data.back == 0)
		for (int i = 0; i < 70; i++) {
			int s = stars[i].v, x = (stars[i].x * 16 - tick * s - slide * s / 8) >> 4;
			x %= FB_W;
			if (x < 0) x += FB_W;
			fill(x, stars[i].y, 1 + (s > 5), 1 + (s > 5), blend(sky[stars[i].y], T->text, 6 + s * 2));
		}
	else if (data.back == 1) {
		u16 c = blend(T->bottom, T->accent, 14);
		int o = (tick >> 1) & 15;
		for (int k = 0; k < 9; k++) {		/* a floor that runs towards you */
			int d = 9 * 16 - k * 16 - o, y = 150 + 90 * 24 / (d + 24);
			if (y < FB_H) fill(0, y, FB_W, 1, blend(sky[y], c, 32 - d / 6));
		}
		for (int k = -9; k <= 9; k++)
			for (int y = 168; y < FB_H; y += 1) {
				int x = 160 + k * (y - 145) * 40 / 90 - (slide * (y - 145) >> 13) % 40;
				if ((unsigned)x < FB_W) fb[y * FB_W + x] = blend(sky[y], c, (y - 160) / 3);
			}
	}
}

/* scale: 256 is one screen pixel for one label pixel */
static void picture(int x, int y, int scale, const u16 *p, int dark)
{
	int n = L * scale >> 8, step = (L << 16) / (n ? n : 1);
	for (int j = 0, v = step / 2; j < n; j++, v += step) {
		int py = y + j;
		if ((unsigned)py >= FB_H) continue;
		const u16 *q = p + (v >> 16) * L;
		u16 *o = fb + py * FB_W + x;
		for (int i = 0, u = step / 2; i < n; i++, u += step) {
			u16 c = q[u >> 16];
			if (c == HOLE || (unsigned)(x + i) >= FB_W) continue;
			o[i] = dark ? halve(c) + (dark < 2 ? halve(halve(c)) : 0) : c;
		}
	}
}
static void cartridge(int cx, int cy, int s, const Game *g, const u16 *label, int dark)
{
#define U(n) ((n) * s >> 8)
	u16 c = g->color, hi = blend(c, 0xFFFF, 11), lo = blend(c, 0, 13), edge = blend(c, 0, 23);
	if (dark) { int d = dark * 7; c = blend(c, 0, d); hi = blend(hi, 0, d); lo = blend(lo, 0, d); edge = blend(edge, 0, d); }
	int w = U(62), h = U(72), x = cx - w / 2, y = cy - h / 2, t = U(1) ? U(1) : 1;
	box(x + 2 * t, y + 3 * t, w, h, 3, halve(sky[cy < 0 ? 0 : cy > 239 ? 239 : cy]));
	box(x, y, w, h, 3, edge);
	box(x + t, y + t, w - 2 * t, h - 2 * t, 2, c);
	fill(x + t + 1, y + t, w - 2 * t - 2, t, hi);
	fill(x + t, y + t + 1, t, h - 2 * t - 2, hi);
	fill(x + w - 2 * t, y + t + 1, t, h - 2 * t - 2, lo);
	for (int i = 0; i < 4; i++) {			/* the grip */
		fill(x + U(6), y + U(4 + i * 2), U(50), t, lo);
	}
	int lx = cx - U(L) / 2, ly = y + U(14);
	fill(lx - 2 * t, ly - 2 * t, U(L) + 4 * t, U(L) + 4 * t, edge);
	fill(lx, ly, U(L), U(L), dark ? 0x1082 : 0x2124);
	picture(lx, ly, s, label, dark);
	for (int i = 0; i < 9; i++) fill(cx + U(i * 6 - 26), y + h - U(5), U(4), U(4), blend(0xE5C8, 0, dark * 7));
}

/* ---- finding games ---- */

static void own_label(Game *g, u16 *p)		/* for a game that has none */
{
	u32 h = hash(g->name);
	u16 a = blend(g->color, 0, 16), b = blend(g->color, 0xFFFF, 6);
	char t[3] = { 0, 0, 0 };
	for (int j = 0; j < L; j++) for (int i = 0; i < L; i++) {
		int on = (h & 3) == 0 ? (i + j) >> 3 & 1 : (h & 3) == 1 ? ((i >> 3) ^ (j >> 3)) & 1 : (h & 3) == 2 ? (i * i + (j - L) * (j - L)) >> 7 & 1 : (i - j + 64) >> 2 & 1;
		p[j * L + i] = blend(on ? b : g->color, a, j * 20 / L);
	}
	const char *s = g->name;
	t[0] = *s;
	while (*s && *s != ' ' && *s != '-' && *s != '_') s++;
	if (*s && s[1]) t[1] = s[1]; else if (t[0]) t[1] = g->name[1];
	for (int i = 0; i < 2; i++) if (t[i] >= 'a' && t[i] <= 'z') t[i] -= 32;
	int size = t[1] > ' ' ? 4 : 5, x = t[1] > ' ' ? 2 : 12;
	for (int j = 0; j < L; j++) memcpy(fb + j * FB_W, p + j * L, L * 2);	/* the letters are drawn on the screen and taken from there */
	for (int i = 0; i < 2 && t[i] > ' '; i++) {
		char one[2] = { t[i], 0 };
		words(x + i * 23 + 2, 11, one, size, blend(g->color, 0, 22));
		words(x + i * 23, 9, one, size, 0xFFFF);
	}
	for (int j = 0; j < L; j++) memcpy(p + j * L, fb + j * FB_W, L * 2);
}

/* Pictures that NspireTools sent for games, all in one file, so that the games themselves stay as they are.
   After a head of 16 bytes comes a list of Art, then the pixels of each, in the same order. */
#define ARTFILE "ndless/cartridge.art.tns"
#define LISTFILE "ndless/cartridge.list.tns"
#define MAXART 700
typedef struct { u32 id, file; u16 kind, color; char title[32]; } Art;	/* kind 1: made for one game, 2: for any game of that name */
static Art art[MAXART];
static struct { char magic[8]; u32 n, zero; } arthead;
static FILE *artfile;
static char *place(char *p, const char *name);
static void open_art(void)
{
	char p[256];
	int n;
	arthead.n = 0;
	artfile = fopen(place(p, ARTFILE), "rb");
	if (!artfile) return;
	n = fread(&arthead, 1, 16, artfile);
	if (n != 16 || !same(arthead.magic, "NSHART1") || arthead.n > MAXART || fread(art, sizeof(Art), arthead.n, artfile) != (int)arthead.n) arthead.n = 0;
}
static void close_art(void) { if (artfile) fclose(artfile); artfile = 0; }
static int take_art(int i, Game *g, u16 *p)		/* reads the pixels of one picture */
{
	if (fseek(artfile, 16 + arthead.n * sizeof(Art) + i * (L * L * 2), 0) || fread(p, 1, L * L * 2, artfile) != L * L * 2) return 0;
	g->color = art[i].color;
	return 1;
}
static u32 name_id(const char *s)		/* only letters and digits count */
{
	u32 h = 2166136261u;
	for (; *s && !(s[0] == '(' && s[1] == 'N' && s[2] == 'd' && s[3] == 'l'); s++) {
		int c = (u8)*s;
		if (c >= 'A' && c <= 'Z') c += 32;
		if (c >= 'a' && c <= 'z' || c >= '0' && c <= '9') h = (h ^ c) * 16777619u;
	}
	return h;
}
static const char *last_slash(const char *s);
static int find_art(int kind, const Game *g)
{
	const char *file = last_slash(g->path) + 1;
	int hit = -1;
	if (kind == 1) {
		u32 f = hash(file);
		for (int i = 0; i < (int)arthead.n; i++) if (art[i].kind == 1) { if (art[i].id == g->id) return i; if (art[i].file == f) hit = i; }	/* the second: it was moved */
		return hit;
	}
	char t[256];
	copy(t, file, 256);
	int n = strlen(t);
	if (n > 4) t[n - 4] = 0;		/* .tns */
	u32 a = name_id(g->name), b = name_id(t);
	for (int i = 0; i < (int)arthead.n; i++) if (art[i].kind == 2) { if (art[i].id == a) return i; if (art[i].id == b) hit = i; }
	return hit;
}

/* what NspireTools shows without copying a single game: the names of all games */
typedef struct { u32 id; u16 labeled, zero; char name[36]; } Known;
static Known known[MAXG + 1], before_[MAXG + 1];
static void write_list(void)
{
	char p[256];
	u32 n = (ngames + 1) * sizeof(Known);
	memset(before_, 0, sizeof before_);
	copy(known[0].name, "NSHLIST1", 36);
	known[0].id = ngames; known[0].labeled = more > 0;
	FILE *f = fopen(place(p, LISTFILE), "rb");
	if (f) { int k = fread(before_, 1, n, f); int all = filesize(p); fclose(f); if (k == (int)n && all == (int)n && !memcmp(before_, known, n)) return; }
	makefolder(place(p, "ndless"));
	f = fopen(place(p, LISTFILE), "wb");
	if (f) { fwrite(known, 1, n, f); fclose(f); }
}

static void meter(void);
static const char *last_slash(const char *s) { const char *at = s; for (; *s; s++) if (*s == '/') at = s; return at; }	/* the last / */

static void look_at(const char *path)
{
	Game *g = games + ngames;
	int kind = gameinfo(path, &info);
	if (!kind || same(info.author, "NspireTools shell")) return;	/* not a program, or this very one */
	if (ngames >= MAXG) { more++; return; }
	memset(g, 0, sizeof *g);
	copy(g->path, path, sizeof g->path);
	copy(g->name, info.name, sizeof g->name);
	copy(g->by, info.author, sizeof g->by);
	g->size = info.size;
	g->id = hash(path + strlen(docs));
	g->labeled = kind == 2;
	g->color = hues[hash(g->name) % 11];
	Known *w = known + ngames + 1;
	memset(w, 0, sizeof *w);
	w->id = g->id; w->labeled = g->labeled;
	copy(w->name, g->name, sizeof w->name);
	int a = find_art(1, g);
	if (a >= 0 && take_art(a, g, labels[ngames])) { if (art[a].title[0]) copy(g->name, art[a].title, 32); g->labeled = 1; }
	else if (g->labeled) { memcpy(labels[ngames], info.logo, sizeof info.logo); g->color = info.color; }
	else if ((a = find_art(2, g)) < 0 || !take_art(a, g, labels[ngames])) own_label(g, labels[ngames]);
	for (u32 i = 0; i < data.n; i++) if (data.g[i].id == g->id) { g->plays = data.g[i].plays; g->flags = data.g[i].flags; g->last = data.g[i].last; }
	ngames++;
	meter();
}

static void walk(const char *dir, int depth)
{
	char p[256];
	int d = openfolder(dir), kind;
	if (!d) return;
	for (int guard = 0; guard < 3000 && (kind = nextfile(d, p, sizeof p)); guard++) {
		const char *name = last_slash(p) + 1;
		if (name[0] == '.') continue;
		if (kind == 1) look_at(p);
		else if (depth < 8 && !(depth == 0 && same(name, "ndless"))) walk(p, depth + 1);
	}
	closefolder(d);
}

static int before(const Game *a, const Game *b)
{
	if (data.tab == 2 && a->last != b->last) return a->last > b->last;
	int o = strcasecmp(a->name, b->name);
	return o ? o < 0 : a->id < b->id;
}
static int sel;
static void refresh(u32 keep)
{
	nshown = 0;
	for (int i = 0; i < ngames; i++) {
		if (games[i].flags & HIDDEN && !data.hidden) continue;
		if (data.tab == 1 && !(games[i].flags & FAV)) continue;
		if (data.tab == 2 && !games[i].last) continue;
		int k = nshown++;
		for (; k > 0 && before(games + i, games + shown[k - 1]); k--) shown[k] = shown[k - 1];
		shown[k] = i;
	}
	if (sel >= nshown) sel = nshown ? nshown - 1 : 0;
	for (int i = 0; i < nshown; i++) if (games[shown[i]].id == keep) sel = i;
}
static Game *current(void) { return nshown ? games + shown[sel] : 0; }

/* ---- what is remembered ---- */

static char *place(char *p, const char *name) { copy(p, docs, 256); add(p, name, 256); return p; }

static void load_data(void)
{
	char p[256];
	FILE *f = fopen(place(p, "ndless/cartridge.dat.tns"), "rb");
	int n = 0;
	if (f) { n = fread(&data, 1, sizeof data, f); fclose(f); }
	if (n < 24 || !same(data.magic, MAGIC) || data.n > 1000 || n < (int)(24 + data.n * 12)) {
		memset(&data, 0, sizeof data);
		copy(data.magic, MAGIC, 8);
		data.clock = 1;
		data.idle = 1;
	}
	if (data.tab > 2) data.tab = 0;
}
static void save_data(void)
{
	char p[256];
	for (int i = 0; i < ngames; i++) {
		Game *g = games + i;
		u32 k = 0;
		if (!g->plays && !g->flags && !g->last) {
			for (; k < data.n && data.g[k].id != g->id; k++) ;
			if (k == data.n) continue;
		} else
			for (; k < data.n && data.g[k].id != g->id; k++) ;
		if (k == 1000) continue;
		if (k == data.n) data.n++;
		data.g[k].id = g->id; data.g[k].last = g->last; data.g[k].plays = g->plays; data.g[k].flags = g->flags;
	}
	makefolder(place(p, "ndless"));
	FILE *f = fopen(place(p, "ndless/cartridge.dat.tns"), "wb");
	if (f) { fwrite(&data, 1, 24 + data.n * 12, f); fclose(f); }
}

/* ---- keys ---- */

enum { K_UP = 1, K_DOWN = 2, K_LEFT = 4, K_RIGHT = 8, K_OK = 16, K_ESC = 32, K_MENU = 64, K_TAB = 128, K_INFO = 256, K_ARROWS = 15 };
static int held, repeat, typed, lastchar, quiet;
static int unused(void) { return data.idle && quiet > (data.idle == 1 ? 9000 : 27000); }
static int keys(void)		/* new presses; arrows repeat */
{
	int m = heldkeys(), ch = heldchar(), now = 0, hit;
	if (m & 1 << UP) now |= K_UP;
	if (m & 1 << DOWN) now |= K_DOWN;
	if (m & 1 << LEFT) now |= K_LEFT;
	if (m & 1 << RIGHT) now |= K_RIGHT;
	if (m & 1 << ENTER) now |= K_OK;
	if (m & 1 << ESC) now |= K_ESC;
	if (m & 1 << TAB) now |= K_TAB;
	if (m & (1 << DOC | 1 << CTRL)) now |= K_INFO;
	if (m & 1 << MENU) now |= K_MENU;
	if (!(ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9')) ch = 0;
	typed = ch && ch != lastchar ? ch : 0;
	lastchar = ch;
	hit = now & ~held;
	if (now & K_ARROWS && (now & K_ARROWS) == (held & K_ARROWS)) { if (++repeat > 11) { hit |= now & K_ARROWS; repeat = 8; } }
	else repeat = 0;
	held = now;
	if (now || ch) quiet = 0; else quiet++;
	return unused() ? K_ESC : hit;	/* closes any window that is open */
}
static void settle(void) { do { keys(); frame(20); } while (held || lastchar); }

/* ---- screens ---- */

#define RING 7		/* with this many games the row goes round */
static int tick, pos;		/* pos: where the row of cartridges is, 256 for each */

static void meter(void)
{
	char t[40];
	background(tick += 3, 0);
	center(160, 92, shellname, 3, T->text);
	number(t, ngames);
	add(t, ngames == 1 ? " game" : " games", 40);
	center(160, 126, t, 1, T->dim);
	fill(100, 142, 120, 4, T->panel);
	int w = ngames * 5 % 240;
	if (w > 120) w = 240 - w;
	fill(100 + w * 100 / 120, 142, 20, 4, T->accent);
	show();
}

static void clock_text(char *t)
{
	u32 s = seconds() / 60, m = s % 60, h = s / 60 % 24;
	const char *half_ = "";
	if (data.clock == 2) { half_ = h < 12 ? " AM" : " PM"; h %= 12; if (!h) h = 12; }
	number(t, h);
	add(t, m < 10 ? ":0" : ":", 20);
	number(t + strlen(t), m);
	add(t, half_, 20);
}

static void top_bar(void)
{
	static const char *const tabs[3] = { "All", "Favorites", "Recent" };
	int x = 160 - 74;
	shade(0, 0, FB_W, 18, T->panel);
	fill(0, 18, FB_W, 1, T->accent);
	char name[14];
	copy(name, shellname, 14);
	words(6, 6, name, 1, T->text);
	if (strlen(name) > 12) x += 10;
	for (int i = 0; i < 3; i++) {
		int w = wide(tabs[i], 1) + 12;
		if (data.tab == i) { box(x, 2, w, 14, 2, T->accent); words(x + 6, 6, tabs[i], 1, ink(T->accent)); }
		else words(x + 6, 6, tabs[i], 1, T->dim);
		x += w + 2;
	}
	if (data.clock) { char t[20]; clock_text(t); right(314, 6, t, T->text); }
}

static const char *nothing(void)
{
	if (data.tab == 1) return "No favorites yet: press doc on a game";
	if (data.tab == 2) return "Nothing played yet";
	return "Send games to the calculator with NspireTools";
}

static void draw_home(int drop)		/* drop: how far the chosen cartridge has gone into the slot */
{
	Game *g = current();
	background(tick, pos);
	if (!g) {
		center(160, 100, "No games here", 2, T->text);
		center(160, 126, nothing(), 1, T->dim);
	} else if (data.view == 0) {
		int mid = (pos + 128) >> 8;
		for (int away = 3; away >= 0; away--)
			for (int side = 0; side < 2; side++) {
				int i = side ? mid + away : mid - away;
				if (side && !away) continue;
				int d = i * 256 - pos, a = d < 0 ? -d : d, x, s, dark;
				if (nshown >= RING) i = i < 0 ? i + nshown : i >= nshown ? i - nshown : i;	/* the row has no ends */
				if (i < 0 || i >= nshown) continue;
				if (a < 256) { x = a * 104 >> 8; s = 512 - (a * 232 >> 8); }
				else { x = 104 + ((a - 256) * 66 >> 8); s = 280 - ((a - 256) * 40 >> 8); }
				if (s < 160) s = 160;
				if (d < 0) x = -x;
				dark = a > 420 ? 2 : a > 128 ? 1 : 0;
				Game *q = games + shown[i];
				int y = 100;
				if (drop) { if (i == sel) y += drop; else continue; }
				else if (!a) { static const signed char bob[16] = { 0, 0, 1, 1, 2, 2, 2, 1, 1, 0, 0, -1, -1, -1, -1, 0 }; y += bob[tick >> 2 & 15]; }
				cartridge(160 + x, y, s, q, labels[shown[i]], dark);
			}
		if (drop) { fill(70, 206, 180, 34, T->panel); fill(70, 206, 180, 2, T->accent); fill(92, 212, 136, 5, 0x0000); }
	} else {
		int row = sel / 5, first = (pos + 128) >> 8;
		(void)row;
		for (int j = 0; j < 3; j++) for (int i = 0; i < 5; i++) {
			int k = (first + j) * 5 + i, x = 15 + i * 60, y = 27 + j * 54;
			if (k >= nshown) break;
			Game *q = games + shown[k];
			fill(x + 3, y + 3, L, L, halve(sky[y + 20]));
			fill(x, y, L, L, blend(q->color, 0, 16));
			picture(x, y, 256, labels[shown[k]], 0);
			if (q->flags & FAV) { fill(x + L - 11, y + 1, 10, 10, 0x0000); star(x + L - 10, y + 2, 0xFEA0); }
			if (k == sel) { border(x - 3, y - 3, L + 6, L + 6, 2, tick & 16 ? T->accent : blend(T->accent, 0xFFFF, 14)); }
		}
		int rows = (nshown + 4) / 5;
		if (rows > 3) { fill(314, 27, 2, 156, T->panel); fill(314, 27 + 156 * first / rows, 2, 156 * 3 / rows, T->accent); }
	}
	if (g && !drop) {
		char t[64];
		int s = wide(g->name, 2) < 300 ? 2 : 1, y = data.view ? 191 : 184;
		if (data.view) { shade(0, 187, FB_W, 40, T->panel); }
		int w = wide(g->name, s) + (g->flags & FAV ? 14 : 0), x = 160 - w / 2;
		words(x + 1, y + 1, g->name, s, T->top);
		words(x, y, g->name, s, T->text);
		if (g->flags & FAV) star(x + w - 8, y + 3, T->accent);
		t[0] = 0;
		if (g->by[0] && !same(g->by, "TI2TNS")) { add(t, "by ", 64); add(t, g->by, 64); }
		if (g->plays) {
			char n[12];
			if (t[0]) add(t, "  -  ", 64);
			add(t, "played ", 64);
			number(n, g->plays);
			add(t, n, 64);
			add(t, g->plays == 1 ? " time" : " times", 64);
		}
		center(160, y + 19, t, 1, T->dim);
	}
	top_bar();
	if (!drop) {
		shade(0, 228, FB_W, 12, T->panel);
		words(6, 231, g ? "enter play   doc options   tab lists" : "tab lists", 1, T->dim);
		right(314, 231, "menu settings", T->dim);
	}
}

static void follow(void)
{
	int to = data.view == 0 ? sel * 256 : 0;
	if (data.view) {
		int row = sel / 5, first = (pos + 128) >> 8, rows = (nshown + 4) / 5;
		if (row < first) first = row;
		if (row > first + 2) first = row - 2;
		if (first > rows - 3) first = rows - 3;
		if (first < 0) first = 0;
		pos = first * 256;
		return;
	}
	int d = to - pos, all = nshown * 256;
	if (nshown >= RING) { if (d > all / 2) pos += all; else if (d < -all / 2) pos -= all; }
	if (to - pos > 1024) pos = to - 1024;
	if (to - pos < -1024) pos = to + 1024;
	d = to - pos;
	pos += d / 4;
	if (d > -4 && d < 4) pos = to; else if (d / 4 == 0) pos += d > 0 ? 1 : -1;
}

static void panel(int x, int y, int w, int h, const char *title)
{
	shade(0, 0, FB_W, FB_H, T->top);
	box(x + 3, y + 3, w, h, 3, halve(T->top));
	box(x, y, w, h, 3, T->accent);
	box(x + 1, y + 1, w - 2, h - 2, 2, T->panel);
	words(x + 10, y + 8, title, 1, T->accent);
	fill(x + 10, y + 19, w - 20, 1, blend(T->panel, T->accent, 12));
}

static int say(const char *title, const char *a, const char *b, int question)	/* 1 = enter */
{
	settle();
	for (;;) {
		draw_home(0);
		panel(36, 78, 248, 82, title);
		words(46, 106, a, 1, T->text);
		words(46, 119, b, 1, T->text);
		words(46, 142, question ? "enter  yes        esc  no" : "enter  OK", 1, T->dim);
		frame(33);
		tick++;
		int k = keys();
		if (k & K_OK) return 1;
		if (k & K_ESC) return 0;
	}
}

/* ---- starting with the calculator ---- */

#define AUTO "ndless/startup/cartridge.tns"
#define GUARD "ndless/cartridge.boot.tns"
static int auto_on(void) { char p[256]; return filesize(place(p, AUTO)) >= 0; }
static int set_auto(int on)
{
	char p[256], q[256];
	place(p, AUTO);
	if (!on) {
		if (atstartup()) {			/* this is the copy that starts: do not lose the last one */
			place(q, "Cartridge.tns");
			if (filesize(q) < 0) return rename(p, q) == 0;
		}
		return remove(p) == 0;
	}
	static char part[4096];
	FILE *from = fopen(myself(), "rb"), *to;
	int n, ok = 1, total = 0;
	if (!from) return 0;
	makefolder(place(q, "ndless"));
	makefolder(place(q, "ndless/startup"));
	if (!(to = fopen(p, "wb"))) { fclose(from); return 0; }
	while ((n = fread(part, 1, sizeof part, from)) > 0) { total += n; if (fwrite(part, 1, n, to) != n) { ok = 0; break; } }
	fclose(from);
	fclose(to);
	if (!ok || !total || total != filesize(myself())) { remove(p); return 0; }
	return 1;
}

static void scan(void)
{
	u32 keep = current() ? current()->id : data.last;
	ngames = more = 0;
	meter();
	open_art();
	walk(docs, 0);
	close_art();
	write_list();
	refresh(keep);
	pos = sel * 256;
}

/* returns 1 to leave the shell */
static int settings(void)
{
	static const char *const names[] = { "Colors", "View", "Background", "Clock", "Start with calculator", "Leave when not used", "Hidden games", "Look for games again", "Leave" };
	static const char *const views[] = { "Cartridges", "Grid" }, *const backs[] = { "Stars", "Grid", "Plain" }, *const clocks[] = { "Off", "24 hours", "12 hours" }, *const idles[] = { "Never", "5 minutes", "15 minutes" };
	int at = 0, leave = 0, autos = auto_on();
	settle();
	for (;;) {
		draw_home(0);
		panel(30, 26, 260, 190, "Settings");
		for (int i = 0; i < 9; i++) {
			const char *v = i == 0 ? T->name : i == 1 ? views[data.view & 1] : i == 2 ? backs[data.back % 3] : i == 3 ? clocks[data.clock % 3] : i == 4 ? (autos ? "On" : "Off") : i == 5 ? idles[data.idle % 3] : i == 6 ? (data.hidden ? "Shown" : "Not shown") : "";
			int y = 52 + i * 17;
			if (i == at) { box(36, y - 4, 248, 15, 2, blend(T->panel, T->accent, 12)); words(41, y, ">", 1, T->accent); }
			words(51, y, names[i], 1, i == at ? T->text : T->dim);
			right(276, y, v, i == at ? T->text : T->dim);
		}
		words(40, 204, "left / right change   esc back", 1, T->dim);
		frame(33);
		tick++;
		int k = keys(), d = k & K_LEFT ? -1 : k & (K_RIGHT | K_OK) ? 1 : 0;
		if (k & K_UP) at = (at + 8) % 9;
		if (k & K_DOWN) at = (at + 1) % 9;
		if (k & (K_ESC | K_MENU)) break;
		if (!d) continue;
		if (at == 0) { data.theme = (data.theme + d) & 7; set_theme(); }
		else if (at == 1) { data.view = !(data.view & 1); pos = data.view ? 0 : sel * 256; follow(); }
		else if (at == 2) data.back = (data.back + 3 + d) % 3;
		else if (at == 3) data.clock = (data.clock + 3 + d) % 3;
		else if (at == 4) {
			if (!autos && !say("Start with calculator", "The shell opens as soon as Ndless", "loads. Hold esc then to skip it.", 1)) { settle(); continue; }
			if (!set_auto(!autos)) say("Start with calculator", "That did not work.", "There may be no room left.", 0);
			autos = auto_on();
			settle();
		}
		else if (at == 5) data.idle = (data.idle + 3 + d) % 3;
		else if (at == 6) { data.hidden = !data.hidden; refresh(current() ? current()->id : 0); pos = sel * 256; follow(); }
		else if (k & K_OK && at == 7) { scan(); break; }
		else if (k & K_OK && at == 8) { leave = 1; break; }
	}
	save_data();
	settle();
	return leave;
}

static int options(void)		/* 1 = play */
{
	Game *g = current();
	int at = 0, play = 0;
	if (!g) return 0;
	settle();
	for (;;) {
		char t[64], d[24];
		draw_home(0);
		panel(40, 40, 240, 158, g->name);
		const char *names[3] = { "Play", g->flags & FAV ? "Remove from favorites" : "Add to favorites", g->flags & HIDDEN ? "Show in the lists again" : "Hide from the lists" };
		for (int i = 0; i < 3; i++) {
			int y = 66 + i * 17;
			if (i == at) { box(46, y - 4, 228, 15, 2, blend(T->panel, T->accent, 12)); words(51, y, ">", 1, T->accent); }
			words(61, y, names[i], 1, i == at ? T->text : T->dim);
		}
		number(d, (g->size + 1023) / 1024);
		copy(t, "Size    ", 64); add(t, d, 64); add(t, " KB", 64);
		words(51, 124, t, 1, T->dim);
		number(d, g->plays);
		copy(t, "Played  ", 64); add(t, d, 64);
		words(51, 137, t, 1, T->dim);
		if (g->by[0] && !same(g->by, "TI2TNS")) { copy(t, "By      ", 64); add(t, g->by, 64); words(51, 150, t, 1, T->dim); }
		const char *p = g->path + strlen(docs);
		int n = strlen(p);
		copy(t, n > 35 ? "..." : "", 64);
		add(t, n > 35 ? p + n - 32 : p, 64);
		words(51, 163, t, 1, T->dim);
		words(51, 183, "enter choose   esc back", 1, T->dim);
		frame(33);
		tick++;
		int k = keys();
		if (k & K_UP) at = (at + 2) % 3;
		if (k & K_DOWN) at = (at + 1) % 3;
		if (k & (K_ESC | K_INFO)) break;
		if (k & K_OK) {
			if (at == 0) { play = 1; break; }
			g->flags ^= at == 1 ? FAV : HIDDEN;
			refresh(g->id);
			save_data();
			break;
		}
	}
	if (!play) settle();
	pos = data.view ? pos : sel * 256;
	follow();
	return play;
}

static void play(void)
{
	Game *g = current();
	u32 id = g->id;
	char p[256];
	if (data.view == 0)
		for (int i = 1, v = 3; i < 11; i++, v += 3 + i) { draw_home(v > 170 ? 170 : v); frame(25); }
	for (int i = 0; i < 4; i++) { shade(0, 0, FB_W, FB_H, 0); frame(25); }
	copy(p, g->path, sizeof p);
	if (g->plays < 65535) g->plays++;
	g->last = seconds();
	if (!g->last) g->last = 1;
	data.last = id;
	save_data();			/* before the game, in case it never comes back */
	int ran = run(p);
	held = -1;
	quiet = 0;
	set_theme();
	refresh(id);
	pos = sel * 256;
	follow();
	if (!ran) say("This one does not start", "Ndless could not load the file.", "It may be damaged or too big.", 0);
	settle();
}

int main()
{
	char p[256];
	fb = screen();
	docs = documents();
	/* If the last start at power-on never got as far as the first picture, do not try again by itself. */
	int boot = atstartup();
	place(p, GUARD);
	if (boot && filesize(p) >= 0) return 0;
	if (boot) { FILE *f = fopen(p, "wb"); if (f) { fputs("starting", f); fclose(f); } }
	else if (filesize(p) >= 0) remove(p);

	load_data();
	set_theme();
	seed = seconds() | 1;
	for (int i = 0; i < 70; i++) { stars[i].x = rnd() % FB_W; stars[i].y = 20 + rnd() % 206; stars[i].v = 1 + rnd() % 8; }
	scan();
	if (data.tab && !nshown) { data.tab = 0; refresh(data.last); pos = sel * 256; }
	follow();
	if (boot) { draw_home(0); show(); remove(place(p, GUARD)); }
	held = -1;
	if (more) say("Many games", "Only the first 240 are shown.", "", 0);

	for (;;) {
		draw_home(0);
		frame(33);
		tick++;
		int k = keys(), n = nshown;
		if (unused()) break;	/* the calculator can turn itself off only on its own screen */
		int step = data.view ? 5 : 1;
		if (k & K_LEFT && n) sel = sel ? sel - 1 : n - 1;
		if (k & K_RIGHT && n) sel = sel < n - 1 ? sel + 1 : 0;
		if (k & K_UP && n) { if (data.view) { if (sel >= 5) sel -= 5; } else k |= K_INFO; }
		if (k & K_DOWN && n && data.view && sel + step < n + (step - 1 - (n - 1) % step)) sel = sel + 5 < n ? sel + 5 : n - 1;
		if (typed && n)
			for (int i = 1; i <= n; i++) { int j = (sel + i) % n; if ((games[shown[j]].name[0] & ~32) == (typed & ~32)) { sel = j; break; } }
		if (k & K_TAB) { data.tab = (data.tab + 1) % 3; sel = 0; refresh(0); pos = 0; }
		follow();
		if (k & K_MENU && settings()) break;
		if (k & K_INFO && options()) play();
		if (k & K_OK && n) play();
		if (k & K_ESC) { if (say("Leave", "Go to the calculator's own screen?", "", 1)) break; settle(); }
	}
	save_data();
	return 0;
}
