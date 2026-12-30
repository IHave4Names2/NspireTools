/* TI-Nspire CX and CX II with Ndless. No C library: only Ndless system calls.
   System call numbers and hardware addresses follow the Ndless SDK
   (https://github.com/ndless-nspire/Ndless, Mozilla Public License 1.1),
   and this file is under the same license (LICENSES/MPL-1.1.html). */
#include "plat.h"

#ifndef NTLIB
int player_main(int argc, char **argv);
/* must stay first in the image: Ndless jumps here */
__attribute__((section(".entry"), used)) int entry(int argc, char **argv) { return player_main(argc, argv); }
#endif

#define SYS_EXT 0x200000
#define SYS_VAR 0x800000
#define CALL(name, nr) \
	static __attribute__((noinline)) int name(int a, int b, int c, int d) { \
		register int r0 __asm__("r0") = a; register int r1 __asm__("r1") = b; \
		register int r2 __asm__("r2") = c; register int r3 __asm__("r3") = d; \
		__asm__ volatile("swi %[n]" : "+r"(r0), "+r"(r1), "+r"(r2), "+r"(r3) : [n] "i"(nr) : "memory", "r4", "r12", "lr", "cc"); \
		return r0; }
CALL(sys_fopen, 0)
CALL(sys_fread, 1)
CALL(sys_fwrite, 2)
CALL(sys_fclose, 3)
CALL(sys_touchpad_read, 75)
CALL(sys_touchpad_write, 76)
CALL(sys_hwtype, SYS_EXT | 2)
CALL(sys_ndless_rev, SYS_EXT | 6)
CALL(sys_hwsubtype, SYS_EXT | 9)
CALL(sys_lcd_blit, SYS_EXT | 13)
CALL(sys_lcd_init, SYS_EXT | 15)

#define REG(a) (*(volatile unsigned *)(a))
#define KEYROW(r) (*(volatile unsigned short *)(0x900E0000 + (r)))

static void (*blit)(void *);
static int cx2, pad_w, pad_h, timing;
static unsigned saved_load, saved_control;
static char savepath[300];

#ifndef NTLIB
void *memcpy(void *d, const void *s, unsigned long n)
{
	u8 *a = d;
	const u8 *b = s;
	if (!(((unsigned)a | (unsigned)b) & 3))
		for (; n >= 4; n -= 4, a += 4, b += 4)
			*(unsigned *)a = *(const unsigned *)b;
	while (n--)
		*a++ = *b++;
	return d;
}
void *memmove(void *d, const void *s, unsigned long n)
{
	u8 *a = d;
	const u8 *b = s;
	if (a <= b || a >= b + n)
		while (n--) *a++ = *b++;
	else
		while (n--) a[n] = b[n];
	return d;
}
void *memset(void *d, int v, unsigned long n)
{
	u8 *a = d;
	while (n--) *a++ = (u8)v;
	return d;
}
int memcmp(const void *p, const void *q, unsigned long n)
{
	const u8 *a = p, *b = q;
	for (; n--; a++, b++)
		if (*a != *b)
			return *a - *b;
	return 0;
}
void __aeabi_memcpy(void *d, const void *s, unsigned long n) { memcpy(d, s, n); }
void __aeabi_memcpy4(void *d, const void *s, unsigned long n) { memcpy(d, s, n); }
void __aeabi_memcpy8(void *d, const void *s, unsigned long n) { memcpy(d, s, n); }
void __aeabi_memmove(void *d, const void *s, unsigned long n) { memmove(d, s, n); }
void __aeabi_memset(void *d, unsigned long n, int v) { memset(d, v, n); }
void __aeabi_memset4(void *d, unsigned long n, int v) { memset(d, v, n); }
void __aeabi_memset8(void *d, unsigned long n, int v) { memset(d, v, n); }
void __aeabi_memclr(void *d, unsigned long n) { memset(d, 0, n); }
void __aeabi_memclr4(void *d, unsigned long n) { memset(d, 0, n); }
void __aeabi_memclr8(void *d, unsigned long n) { memset(d, 0, n); }

#endif
static void touchpad_size(void)
{
	static u8 page[2] = { 0x10, 0x04 };
	u16 info[2] = { 0, 0 };
	unsigned cpsr;
	__asm__ volatile("mrs %0, cpsr" : "=r"(cpsr));
	__asm__ volatile("msr cpsr_c, %0" : : "r"(cpsr | 0xC0));
	sys_touchpad_write(0xFF, 0xFF, (int)&page[0], 0);
	sys_touchpad_read(4, 7, (int)info, 0);
	sys_touchpad_write(0xFF, 0xFF, (int)&page[1], 0);
	__asm__ volatile("msr cpsr_c, %0" : : "r"(cpsr));
	pad_w = (info[0] & 255) << 8 | info[0] >> 8;
	pad_h = (info[1] & 255) << 8 | info[1] >> 8;
	if (!pad_w || !pad_h) {
		pad_w = 2918;
		pad_h = 1970;
	}
}

int plat_init(void)
{
	if (sys_hwtype(0, 0, 0, 0) < 1 || sys_ndless_rev(0, 0, 0, 0) < 2004)
		return 1;
	cx2 = sys_hwsubtype(0, 0, 0, 0) == 2;
	blit = (void (*)(void *))sys_lcd_blit(0, 0, 0, 0);	/* 0: 320x240, 16 bits */
	if (!blit)
		return 1;
	sys_lcd_init(0, 0, 0, 0);
	touchpad_size();
	return 0;
}
void plat_exit(void)
{
	if (timing) {
		REG(0x900D0008) = 0;
		REG(0x900D000C) = 1;
		REG(0x900D0008) = saved_control & 0x7F;
		REG(0x900D0000) = saved_load;
		REG(0x900D0008) = saved_control;
	}
	sys_lcd_init(-1, 0, 0, 0);
}
void plat_show(void) { blit(fb); }

int plat_frame_wait(int ms)	/* a one-shot 32 kHz timer runs from one call to the next */
{
	int late = 0;
	if (!timing) {
		saved_control = REG(0x900D0008);
		saved_load = REG(0x900D0000);
		timing = 1;
	} else {
		late = REG(0x900D0010) & 1;
		for (unsigned guard = 0; !(REG(0x900D0010) & 1) && guard < 4000000; guard++) ;
	}
	REG(0x900D0008) = 0;
	REG(0x900D000C) = 1;
	REG(0x900D0000) = 32 * ms;
	REG(0x900D0008) = 0x63;
	REG(0x900D0008) = 0xE3;
	return late;
}

struct keymap { u8 row; u16 col; u8 scan; };
static const struct keymap map[] = {
	{ 0x10, 0x002, 9 }, { 0x10, 0x001, 9 },			/* enter, return */
	{ 0x1C, 0x080, 15 }, { 0x1C, 0x200, 54 }, { 0x1E, 0x200, 54 },	/* esc = CLEAR, tab and ctrl = 2nd */
	{ 0x1E, 0x100, 48 }, { 0x1A, 0x200, 56 }, { 0x1C, 0x008, 55 },	/* shift = ALPHA, del, doc = MODE */
	{ 0x1C, 0x004, 10 }, { 0x1A, 0x004, 11 }, { 0x18, 0x100, 12 }, { 0x16, 0x100, 13 }, { 0x18, 0x200, 14 },	/* + - * / ^ */
	{ 0x10, 0x008, 17 }, { 0x12, 0x008, 18 }, { 0x14, 0x008, 19 }, { 0x16, 0x008, 20 }, { 0x1A, 0x008, 21 },	/* (-) 3 6 9 ) */
	{ 0x1A, 0x010, 25 }, { 0x1C, 0x010, 26 }, { 0x1A, 0x040, 27 }, { 0x1C, 0x040, 28 }, { 0x1A, 0x020, 29 },	/* . 2 5 8 ( */
	{ 0x10, 0x080, 33 }, { 0x12, 0x080, 34 }, { 0x14, 0x080, 35 }, { 0x16, 0x080, 36 }, { 0x1E, 0x400, 37 },	/* 0 1 4 7 , */
	{ 0x1A, 0x002, 42 }, { 0x14, 0x200, 45 },			/* var = STO, x squared */
	{ 0x18, 0x080, 53 }, { 0x1A, 0x400, 52 }, { 0x12, 0x200, 51 }, { 0x1A, 0x100, 50 }, { 0x1A, 0x080, 49 },	/* = Y=, scratchpad WINDOW, trig ZOOM, fraction TRACE, book GRAPH */
	/* letters press the key that carries them on a TI-84 */
	{ 0x18, 0x040, 47 }, { 0x18, 0x020, 39 }, { 0x18, 0x010, 31 }, { 0x18, 0x004, 46 }, { 0x18, 0x002, 38 }, { 0x18, 0x001, 30 },	/* A-F */
	{ 0x16, 0x040, 22 }, { 0x16, 0x020, 14 }, { 0x16, 0x010, 45 }, { 0x16, 0x004, 37 }, { 0x16, 0x002, 29 }, { 0x16, 0x001, 21 },	/* G-L */
	{ 0x14, 0x040, 13 }, { 0x14, 0x020, 44 }, { 0x14, 0x010, 36 }, { 0x14, 0x004, 28 }, { 0x14, 0x002, 20 }, { 0x14, 0x001, 12 },	/* M-R */
	{ 0x12, 0x040, 43 }, { 0x12, 0x020, 35 }, { 0x12, 0x010, 27 }, { 0x12, 0x004, 19 }, { 0x12, 0x002, 11 }, { 0x12, 0x001, 42 },	/* S-X */
	{ 0x10, 0x040, 34 }, { 0x10, 0x020, 26 }, { 0x10, 0x010, 33 },	/* Y Z space */
};

int plat_keys(u8 keys[7])
{
	u8 r[12] __attribute__((aligned(4)));
	int s = 0;
	memset(keys, 0, 7);
	for (unsigned i = 0; i < sizeof map / sizeof *map; i++)
		if (KEYROW(map[i].row) & map[i].col)
			keys[(map[i].scan - 1) >> 3] |= 1 << ((map[i].scan - 1) & 7);
	if (KEYROW(0x1C) & 0x020)
		s |= SP_MENU;
	if (cx2 ? !(REG(0x90140810) & 0x100) : !(REG(0x900B0028) & 16))
		s |= SP_QUIT;
	/* the touchpad ring: contact, proximity, x, y (high byte first), speeds, -, -, pressed */
	memset(r, 0, sizeof r);
	if (sys_touchpad_read(0, 10, (int)r, 0) && r[10]) {
		int x = r[2] << 8 | r[3], y = r[4] << 8 | r[5];
		int left = x * 3 <= pad_w, right = x * 3 >= pad_w * 2, down = y * 3 <= pad_h, up = y * 3 >= pad_h * 2;
		keys[0] |= down | left << 1 | right << 2 | up << 3;
		if (!(left | right | up | down))
			keys[1] |= 1;		/* the middle works as ENTER */
	}
	return s;
}

unsigned plat_time(void) { return REG(0x90090000); }

int plat_load(void *b, int max)
{
	int f = sys_fopen((int)savepath, (int)"rb", 0, 0), n;
	if (!f)
		return 0;
	n = sys_fread((int)b, 1, max, f);
	sys_fclose(f, 0, 0, 0);
	return n;
}
void plat_save(const void *b, int n)
{
	int f = sys_fopen((int)savepath, (int)"wb", 0, 0);
	if (!f)
		return;
	sys_fwrite((int)b, 1, n, f);
	sys_fclose(f, 0, 0, 0);
}

#ifdef FILES	/* files, folders and other programs, for clib.c */
CALL(sys_mkdir, 15)
CALL(sys_stat, 18)
CALL(sys_unlink, 19)
CALL(sys_rename, 20)
CALL(sys_fseek, 33)
CALL(sys_ftell, 89)
CALL(sys_opendir, 95)
CALL(sys_readdir, 96)
CALL(sys_closedir, 97)
CALL(sys_documents, 297)
CALL(sys_isstartup, SYS_EXT | 3)
CALL(sys_exec, SYS_EXT | 10)
char plat_self[300];
int plat_open(const char *p, const char *mode) { return sys_fopen((int)p, (int)mode, 0, 0); }
int plat_read(int f, void *b, int n) { return sys_fread((int)b, 1, n, f); }
int plat_write(int f, const void *b, int n) { return sys_fwrite((int)b, 1, n, f); }
void plat_close(int f) { sys_fclose(f, 0, 0, 0); }
int plat_seek(int f, int at, int from) { return sys_fseek(f, at, from, 0); }
int plat_tell(int f) { return sys_ftell(f, 0, 0, 0); }
int plat_mkdir(const char *p) { return sys_mkdir((int)p, 0755, 0, 0); }
int plat_unlink(const char *p) { return sys_unlink((int)p, 0, 0, 0); }
int plat_rename(const char *a, const char *b) { return sys_rename((int)a, (int)b, 0, 0); }
int plat_opendir(const char *p) { return sys_opendir((int)p, 0, 0, 0); }
const char *plat_readdir(int d) { return (const char *)sys_readdir(d, 0, 0, 0); }
void plat_closedir(int d) { sys_closedir(d, 0, 0, 0); }
const char *plat_documents(void) { return (const char *)sys_documents(0, 0, 0, 0); }
int plat_isstartup(void) { return sys_isstartup(0, 0, 0, 0); }
int plat_size(const char *p, int *dir)	/* -1 when there is nothing */
{
	unsigned s[16];
	memset(s, 0, sizeof s);
	if (sys_stat((int)p, (int)s, 0, 0))
		return -1;
	if (dir)
		*dir = (s[2] & 0170000) == 0040000;
	return s[5];
}
int plat_exec(const char *p)		/* gives the screen, the timer and the keys to another program */
{
	static u8 page = 0x04;
	int r;
	plat_exit();
	timing = 0;
	r = sys_exec((int)p, 0, 0, 0);
	sys_lcd_init(0, 0, 0, 0);
	sys_touchpad_write(0xFF, 0xFF, (int)&page, 0);
	return r;
}
#endif
#ifdef LUA	/* memory, a clock and the touchpad, for lua/player.c */
CALL(sys_malloc, 5)
CALL(sys_free, 6)
CALL(sys_realloc, 50)
void *malloc(unsigned n) { return (void *)sys_malloc(n, 0, 0, 0); }
void free(void *p) { if (p) sys_free((int)p, 0, 0, 0); }
void *realloc(void *p, unsigned n) { return p ? (void *)sys_realloc((int)p, n, 0, 0) : malloc(n); }
unsigned plat_ms(void)		/* the 32 kHz timer counts down all the time */
{
	if (!timing) {
		saved_control = REG(0x900D0008);
		saved_load = REG(0x900D0000);
		timing = 1;
		REG(0x900D0008) = 0;
		REG(0x900D000C) = 1;
		REG(0x900D0000) = 0xFFFFFFFF;
		REG(0x900D0008) = 0x02;
		REG(0x900D0008) = 0x82;
	}
	return (unsigned)((unsigned long long)~REG(0x900D0004) * 125 >> 12);
}
int plat_touch(int *x, int *y)	/* 0 no finger, 1 finger, 2 pressed; x and y from 0 to 1023, y up */
{
	u8 r[12] __attribute__((aligned(4)));
	memset(r, 0, sizeof r);
	if (!sys_touchpad_read(0, 10, (int)r, 0) || !(r[0] | r[10]))
		return 0;
	*x = (int)(((unsigned)(r[2] << 8 | r[3]) << 10) / (unsigned)pad_w);
	*y = (int)(((unsigned)(r[4] << 8 | r[5]) << 10) / (unsigned)pad_h);
	return r[10] ? 2 : 1;
}
int plat_on_key(void) { return cx2 ? !(REG(0x90140810) & 0x100) : !(REG(0x900B0028) & 16); }
#endif
#ifndef NTLIB
extern const u8 image_end[];	/* the converter puts the game here */

int player_main(int argc, char **argv)
{
	int n = 0;
	if (argc > 0 && argv && argv[0])
		for (; argv[0][n] && n < 280; n++)
			savepath[n] = argv[0][n];
	if (n > 4 && !memcmp(savepath + n - 4, ".tns", 4))
		n -= 4;
	memcpy(savepath + n, ".sav.tns", 9);
#ifdef FILES
	if (argc > 0 && argv && argv[0])
		for (n = 0; argv[0][n] && n < 299; n++)
			plat_self[n] = argv[0][n];
#endif
	if (plat_init())
		return 0;
	player(image_end);
	plat_exit();
	return 0;
}
#endif
