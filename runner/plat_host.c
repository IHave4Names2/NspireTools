/* Test build: runs a game on a PC from a key script and writes screenshots.
   usage: host game.bin save.bin "frame:+key" "frame:-key" "frame:shot=name" ... (key = TI-84 scan code, m = menu) */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "plat.h"
static char **ev;
static int nev, frame, held[64], special;
static const char *savefile;
int plat_init(void) { return 0; }
void plat_exit(void) {}
void plat_show(void) {}
static void shot(const char *n)
{
	FILE *f = fopen(n, "wb");
	fwrite(fb, 1, sizeof fb, f);
	fclose(f);
}
int plat_frame_wait(int ms)
{
	int more = 0;
	frame++;
	for (int i = 0; i < nev; i++) {
		int at = atoi(ev[i]);
		char *c = strchr(ev[i], ':') + 1;
		if (at > frame)
			more = 1;
		if (at != frame)
			continue;
		if (!strncmp(c, "shot=", 5)) shot(c + 5);
		else if (c[1] == 'm') special = c[0] == '+' ? SP_MENU : 0;
		else held[atoi(c + 1)] = c[0] == '+';
	}
	if (!more)
		exit(0);
	return 0;
}
int plat_keys(u8 keys[7])
{
	memset(keys, 0, 7);
	for (int i = 1; i < 57; i++)
		if (held[i])
			keys[(i - 1) >> 3] |= 1 << ((i - 1) & 7);
	return special;
}
#include <time.h>
unsigned plat_time(void) { return getenv("NOW") ? atoi(getenv("NOW")) : time(0); }
int plat_load(void *b, int max) { FILE *f = fopen(savefile, "rb"); if (!f) return 0; int n = fread(b, 1, max, f); fclose(f); return n; }
void plat_save(const void *b, int n) { FILE *f = fopen(savefile, "wb"); fwrite(b, 1, n, f); fclose(f); }
int main(int c, char **v)
{
	static u8 g[4 << 20];
	FILE *f = fopen(v[1], "rb");
	if (!f || !fread(g, 1, sizeof g, f)) return 1;
	savefile = v[2];
	ev = v + 3;
	nev = c - 3;
	player(g);
	printf("left at frame %d\n", frame);
	return 0;
}
#ifdef HOST
#include "/tmp/names.h"
void host_unknown(u32 a, u32 from)
{
	static u32 seen[400]; static int n;
	for (int i = 0; i < n; i++) if (seen[i] == a) return;
	if (n < 400) seen[n++] = a;
	const char *nm = "?";
	for (unsigned i = 0; i < sizeof names / sizeof *names; i++) if (names[i].a == a) nm = names[i].n;
	printf("  missing %06x %s (from %06x) hl=%06x de=%06x bc=%06x a=%02x table:", a, nm, from, z.hl, z.de, z.bc, z.a);
	for (int i = -12; i < 36; i++) printf("%s%02x", i ? " " : " | ", rd8(from + i));
	printf("\n");
}
#endif
#ifdef TRACE
void host_trace(u32 pc) {
	const char *nm = "?";
	for (unsigned i = 0; i < sizeof names / sizeof *names; i++) if (names[i].a == pc) nm = names[i].n;
	fprintf(stderr, "%06x<-%06x %-14s a=%02x hl=%06x de=%06x bc=%06x f=%02x args %06x %06x %06x op1 %02x %.8s\n", pc, rd24(z.spl), nm, z.a, z.hl, z.de, z.bc, z.f, rd24(z.spl+3), rd24(z.spl+6), rd24(z.spl+9), ram[0x5f8], ram + 0x5f9);
}
#endif
