/* The drawing and key functions of NspireTools' own C compiler, for programs made with GCC and the Ndless SDK.
   Under the Mozilla Public License 1.1 like the files it is made of. */
#define NTLIB
#define FILES
#include "nt.h"
#include "plat_nspire.c"
#include "clib.c"

extern int __crt0_argc;
extern char **__crt0_argv;

static void nt_stop(void)
{
	if (con_used) {			/* something was printed at the end: leave time to read it */
		u8 k[7];
		plat_show();
		while (any() && !(plat_keys(k) & SP_QUIT)) plat_frame_wait(10);
		while (!any() && !(plat_keys(k) & SP_QUIT)) plat_frame_wait(10);
	}
	plat_exit();
}
__attribute__((constructor(101))) static void nt_start(void)
{
	int n = 0;
	const char *me = __crt0_argc > 0 && __crt0_argv ? __crt0_argv[0] : 0;
	if (me)
		for (; me[n] && n < 280; n++) savepath[n] = plat_self[n] = me[n];
	if (n > 4 && !memcmp(savepath + n - 4, ".tns", 4)) n -= 4;
	memcpy(savepath + n, ".sav.tns", 9);
	if (plat_init()) exit(1);
	clear(0xFFFF);
	con_on = 1;
	atexit(nt_stop);
}
int nt_vprintf(const char *f, va_list a)
{
	char small[200], *t = small;
	va_list b;
	va_copy(b, a);
	int n = vsnprintf(small, sizeof small, f, a);
	if (n >= (int)sizeof small && (t = malloc(n + 1))) vsnprintf(t, n + 1, f, b);
	va_end(b);
	if (t) for (const char *p = t; *p; p++) con_put(*p);
	if (t != small) free(t);
	return n;
}
int nt_print(const char *f, ...) { va_list a; va_start(a, f); int n = nt_vprintf(f, a); va_end(a); return n; }
int nt_puts(const char *s) { while (*s) con_put(*s++); con_put('\n'); return 0; }
int nt_putchar(int c) { con_put(c); return c; }
void textf(int x, int y, int c, const char *f, ...)
{
	char t[1024];
	va_list a;
	va_start(a, f);
	vsnprintf(t, sizeof t, f, a);
	va_end(a);
	text(x, y, t, c);
}
