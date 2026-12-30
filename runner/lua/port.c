/* The C library functions Lua needs. Written for this project; HOST gives them other names to compare with a PC. */
#include "inc/port.h"
typedef unsigned long long u64;
typedef unsigned u32;
typedef unsigned char u8;
typedef union { double d; u64 u; } D;
static u64 bits(double d) { D x; x.d = d; return x.u; }
static double real(u64 u) { D x; x.u = u; return x.d; }
#ifdef HOST
#define N(n) t_##n
#define udm(a, b, r) (*(r) = (a) % (b), (a) / (b))
#else
#define N(n) n
static u32 udm(u32 n, u32 d, u32 *r)
{
	u32 q = 0;
	if (d && n >= d) {
		int s = __builtin_clz(d) - __builtin_clz(n);
		for (d <<= s; s >= 0; s--, d >>= 1) { q <<= 1; if (n >= d) { n -= d; q |= 1; } }
	}
	*r = n;
	return q;
}
u64 __aeabi_uidivmod(u32 a, u32 b) { u32 r, q = udm(a, b, &r); return (u64)r << 32 | q; }
u32 __aeabi_uidiv(u32 a, u32 b) { u32 r; return udm(a, b, &r); }
u64 __aeabi_idivmod(int a, int b) { u32 r, q = udm(a < 0 ? -(u32)a : a, b < 0 ? -(u32)b : b, &r); if ((a ^ b) < 0) q = -q; if (a < 0) r = -r; return (u64)r << 32 | q; }
int __aeabi_idiv(int a, int b) { return (int)__aeabi_idivmod(a, b); }

void *memchr(const void *p, int c, size_t n) { const u8 *s = p; for (; n; n--, s++) if (*s == (u8)c) return (void *)s; return 0; }
size_t strlen(const char *s) { size_t n = 0; while (s[n]) n++; return n; }
char *strcpy(char *d, const char *s) { char *r = d; while ((*d++ = *s++)) ; return r; }
char *strncpy(char *d, const char *s, size_t n) { size_t i = 0; for (; i < n && s[i]; i++) d[i] = s[i]; for (; i < n; i++) d[i] = 0; return d; }
char *strcat(char *d, const char *s) { strcpy(d + strlen(d), s); return d; }
char *strncat(char *d, const char *s, size_t n) { char *e = d + strlen(d); while (n-- && *s) *e++ = *s++; *e = 0; return d; }
int strncmp(const char *a, const char *b, size_t n) { for (; n; n--, a++, b++) { if (*a != *b) return (u8)*a - (u8)*b; if (!*a) break; } return 0; }
int strcmp(const char *a, const char *b) { return strncmp(a, b, ~(size_t)0); }
char *strchr(const char *s, int c) { for (;; s++) { if (*s == (char)c) return (char *)s; if (!*s) return 0; } }
char *strstr(const char *s, const char *t) { size_t n = strlen(t); for (;; s++) { if (!strncmp(s, t, n)) return (char *)s; if (!*s) return 0; } }
size_t strspn(const char *s, const char *t) { size_t n = 0; while (s[n] && strchr(t, s[n])) n++; return n; }
size_t strcspn(const char *s, const char *t) { size_t n = 0; while (s[n] && !strchr(t, s[n])) n++; return n; }
char *strpbrk(const char *s, const char *t) { s += strcspn(s, t); return *s ? (char *)s : 0; }
int isalpha(int c) { return ((unsigned)c | 32) - 'a' < 26; }
int isalnum(int c) { return isalpha(c) || isdigit(c); }
int isspace(int c) { return c == 32 || (unsigned)c - 9 < 5; }
int iscntrl(int c) { return (unsigned)c < 32 || c == 127; }
int ispunct(int c) { return c > 32 && c < 127 && !isalnum(c); }
int isxdigit(int c) { return isdigit(c) || ((unsigned)c | 32) - 'a' < 6; }
int tolower(int c) { return isupper(c) ? c + 32 : c; }
int toupper(int c) { return islower(c) ? c - 32 : c; }
FILE *no_file;
static u32 seed = 1;
int rand(void) { seed ^= seed << 13; seed ^= seed >> 17; seed ^= seed << 5; return seed >> 1; }
void srand(unsigned s) { seed = s * 2654435761u + 12345; if (!seed) seed = 1; }
unsigned long strtoul(const char *s, char **e, int base)
{
	unsigned long v = 0;
	const char *b = s;
	int neg = 0, any = 0;
	while (isspace((u8)*s)) s++;
	if (*s == '-' || *s == '+') neg = *s++ == '-';
	if ((base == 16 || !base) && *s == '0' && (s[1] | 32) == 'x' && isxdigit((u8)s[2])) { s += 2; base = 16; }
	if (!base) base = *s == '0' ? 8 : 10;
	for (;; s++, any = 1) {
		int d = isdigit(*s) ? *s - '0' : isalpha((u8)*s) ? (*s | 32) - 'a' + 10 : 99;
		if (d >= base) break;
		v = v * base + d;
	}
	if (e) *e = (char *)(any ? s : b);
	return neg ? -v : v;
}
__asm__(".text\n.arm\n.globl setjmp\n.type setjmp,%function\nsetjmp:\n stmia r0, {r4-r11, sp, lr}\n mov r0, #0\n bx lr\n"
	".globl longjmp\n.type longjmp,%function\nlongjmp:\n mov r2, r0\n movs r0, r1\n moveq r0, #1\n ldmia r2, {r4-r11, sp, lr}\n bx lr\n");
#endif

/* ---- numbers as text. A value here is m * 2^e with the top bit of m set, good to about 19 digits. ---- */

typedef struct { u64 m; int e; } X;
static u64 mulhi(u64 a, u64 b, u32 *low)
{
	u32 a1 = a >> 32, a0 = a, b1 = b >> 32, b0 = b;
	u64 l = (u64)a0 * b0, m1 = (u64)a1 * b0, m2 = (u64)a0 * b1, c = (l >> 32) + (u32)m1 + (u32)m2;
	*low = (u32)c;
	return (u64)a1 * b1 + (m1 >> 32) + (m2 >> 32) + (c >> 32);
}
static X norm(X x) { while (x.m && !(x.m >> 63)) { x.m <<= 1; x.e--; } return x; }
static X mul(X a, X b)
{
	u32 low;
	X r = { mulhi(a.m, b.m, &low), a.e + b.e + 64 };
	if (!(r.m >> 63)) { r.m = r.m << 1 | low >> 31; low <<= 1; r.e--; }
	if (low >> 31 && ++r.m == 0) { r.m = 1ull << 63; r.e++; }
	return r;
}
static X ten(int k)		/* 10^k */
{
	static const X p[9] = { { 0xA000000000000000ull, -60 }, { 0xC800000000000000ull, -57 }, { 0x9C40000000000000ull, -50 }, { 0xBEBC200000000000ull, -37 },
		{ 0x8E1BC9BF04000000ull, -10 }, { 0x9DC5ADA82B70B59Eull, 43 }, { 0xC2781F49FFCFA6D5ull, 149 }, { 0x93BA47C980E98CE0ull, 362 }, { 0xAA7EEBFB9DF9DE8Eull, 787 } };
	static const X q[9] = { { 0xCCCCCCCCCCCCCCCDull, -67 }, { 0xA3D70A3D70A3D70Aull, -70 }, { 0xD1B71758E219652Cull, -77 }, { 0xABCC77118461CEFDull, -90 },
		{ 0xE69594BEC44DE15Bull, -117 }, { 0xCFB11EAD453994BAull, -170 }, { 0xA87FEA27A539E9A5ull, -276 }, { 0xDDD0467C64BCE4A1ull, -489 }, { 0xC0314325637A193Aull, -914 } };
	X r = { 1ull << 63, -63 };
	const X *t = k < 0 ? q : p;
	if (k < 0) k = -k;
	for (int i = 0; k && i < 9; i++, k >>= 1) if (k & 1) r = mul(r, t[i]);
	return r;
}
static u64 div10(u64 v, int *r)
{
	u32 lo, h;
	u64 q = mulhi(v, 0xCCCCCCCCCCCCCCCDull, &lo) >> 3;
	(void)h;
	*r = (int)(v - q * 10);
	return q;
}
/* n digits (1 to 17) of d > 0 into t; returns the power of ten of the first one */
static int digits(double d, int n, char *t)
{
	u64 u = bits(d);
	int e = u >> 52 & 2047, p, r;
	X x = { u & ((1ull << 52) - 1), e ? e - 1075 : -1074 };
	if (e) x.m |= 1ull << 52;
	x = norm(x);
	p = (int)((x.e + 63) * 1233 >> 12);		/* about log10 */
	for (int tries = 0;; tries++) {
		X y = mul(x, ten(n - 1 - p));
		int s = -y.e;
		u64 v = s > 63 ? 0 : s <= 0 ? ~0ull : y.m >> s, rest = s == 64 ? y.m : s > 0 && s < 64 ? y.m << (64 - s) : 0, max = 1;
		for (int i = 0; i < n; i++) max *= 10;
		if (rest > 1ull << 63 || (rest == 1ull << 63 && (v & 1))) v++;
		if (tries < 4 && v >= max) { p++; continue; }
		if (tries < 4 && v * 10 < max) { p--; continue; }
		for (int i = n - 1; i >= 0; i--) { v = div10(v, &r); t[i] = '0' + r; }
		return p;
	}
}

double N(strtod)(const char *s, char **end)
{
	const char *b = s;
	u64 m = 0;
	int neg = 0, e = 0, any = 0, n = 0;
	while (isspace((u8)*s)) s++;
	if (*s == '-' || *s == '+') neg = *s++ == '-';
	if (*s == '0' && (s[1] | 32) == 'x' && isxdigit((u8)s[2])) {
		double v = 0;
		for (s += 2; isxdigit((u8)*s); s++) v = v * 16 + (isdigit(*s) ? *s - '0' : (*s | 32) - 'a' + 10);
		if (end) *end = (char *)s;
		return neg ? -v : v;
	}
	for (int dot = 0;; s++) {
		if (*s == '.' && !dot) { dot = 1; continue; }
		if (!isdigit(*s)) break;
		any = 1;
		if (n < 19) { m = m * 10 + *s - '0'; if (m) n++; e -= dot; } else e += !dot;
	}
	if (!any) { if (end) *end = (char *)b; return 0; }
	if ((*s | 32) == 'e' && (isdigit(s[1]) || ((s[1] == '-' || s[1] == '+') && isdigit(s[2])))) {
		int x = 0, ng = 0;
		s++;
		if (*s == '-' || *s == '+') ng = *s++ == '-';
		for (; isdigit(*s); s++) if (x < 9999) x = x * 10 + *s - '0';
		e += ng ? -x : x;
	}
	if (end) *end = (char *)s;
	u64 r = 0;
	if (m && e > 310) r = 0x7FF0000000000000ull;
	else if (m && e > -345) {
		if (e >= 0 && e < 23 && !(m >> 53)) {	/* exact */
			double v = (double)m, p = 1, q = 10;
			for (int k = e; k; k >>= 1, q *= q) if (k & 1) p *= q;
			r = bits(v * p);
		} else {
			X x = { m, 0 };
			x = norm(x);
			if (e) x = mul(x, ten(e));
			int ex = x.e + 63 + 1023, cut = 11;
			if (ex <= 0) { cut += 1 - ex; ex = 0; }
			if (cut < 64) {
				u64 v = x.m >> cut, rest = x.m << (64 - cut);
				if (rest > 1ull << 63 || (rest == 1ull << 63 && (v & 1))) v++;
				r = ex ? ((u64)ex << 52) + (v - (1ull << 52)) : v;
			} else r = cut == 64 && x.m > 1ull << 63;
			if (r >= 0x7FF0000000000000ull) r = 0x7FF0000000000000ull;
		}
	}
	return real(r | (u64)neg << 63);
}

static int number(char *o, double d, int prec, char how, int alt, char sign)	/* without padding */
{
	char t[20];
	int k = 0, n, p;
	u64 u = bits(d);
	if (u >> 63) { o[k++] = '-'; d = real(u << 1 >> 1); } else if (sign) o[k++] = sign;
	if (d != d || (u << 1) == 0xFFE0000000000000ull) { const char *s = d != d ? "nan" : "inf"; while (*s) o[k++] = how < 'a' ? *s++ - 32 : *s++; return k; }
	if (prec < 0) prec = 6;
	if ((how | 32) == 'f') {
		if (prec > 60) prec = 60;
		p = d ? digits(d, 17, t) : 0;
		n = p + 1 + prec;			/* digits that matter */
		if (!d || n < 0) { n = 0; p = d ? p : -1; } else if (n > 17) n = 17;
		if (d) {
			if (n > 0) { int q = digits(d, n, t); if (q > p) { p = q; for (int i = n; i < 18; i++) t[i] = '0'; n = p + 1 + prec > 17 ? 17 : p + 1 + prec; } }
			else { double h = 0.5; for (int i = 0; i < prec; i++) h /= 10; if (d > h) { t[0] = '1'; n = 1; p = -prec; } }
		}
		if (p < 0) o[k++] = '0'; else for (int i = 0; i <= p; i++) o[k++] = i < n ? t[i] : '0';
		if (prec || alt) o[k++] = '.';
		for (int i = 1; i <= prec; i++) { int at = p + i; o[k++] = at >= 0 && at < n ? t[at] : '0'; }
		return k;
	}
	int g = (how | 32) == 'g';
	if (g && !prec) prec = 1;
	n = g ? prec : prec + 1;
	int have = n > 17 ? 17 : n;
	if (d) p = digits(d, have, t); else { p = 0; for (int i = 0; i < have; i++) t[i] = '0'; }
	if (g) {
		int last = have;
		if (!alt) while (last > 1 && t[last - 1] == '0') last--;
		if (p >= -4 && p < prec) {
			if (p < 0) { o[k++] = '0'; o[k++] = '.'; for (int i = -1; i > p; i--) o[k++] = '0'; for (int i = 0; i < last; i++) o[k++] = t[i]; }
			else for (int i = 0; i < last || i <= p; i++) { if (i == p + 1) o[k++] = '.'; o[k++] = i < last ? t[i] : '0'; }
			return k;
		}
		have = n = last;
	}
	o[k++] = t[0];
	if (n > 1 || alt) o[k++] = '.';
	for (int i = 1; i < n && i < 70; i++) o[k++] = i < have ? t[i] : '0';
	o[k++] = how < 'a' ? 'E' : 'e';
	o[k++] = p < 0 ? '-' : '+';
	if (p < 0) p = -p;
	if (p > 99) { o[k++] = '0' + p / 100; p %= 100; }
	o[k++] = '0' + p / 10;
	o[k++] = '0' + p % 10;
	return k;
}

int N(vsprintf)(char *o, const char *f, va_list a)
{
	char *b = o;
	for (; *f; f++) {
		int left = 0, zero = 0, alt = 0, wide = 0, prec = -1, n = 0;
		char sign = 0, t[420];
		const char *s = t;
		if (*f != '%') { *o++ = *f; continue; }
		for (f++;; f++) if (*f == '-') left = 1; else if (*f == '0') zero = 1; else if (*f == '+') sign = '+'; else if (*f == ' ') sign = sign ? sign : ' '; else if (*f == '#') alt = 1; else break;
		if (*f == '*') { wide = va_arg(a, int); f++; } else while (isdigit(*f)) wide = wide * 10 + *f++ - '0';
		if (*f == '.') { prec = 0; f++; if (*f == '*') { prec = va_arg(a, int); f++; } else while (isdigit(*f)) prec = prec * 10 + *f++ - '0'; }
		int big = 0;
		while (*f == 'l' || *f == 'h') big += *f++ == 'l';
		switch (*f) {
		case 'd': case 'i': case 'u': case 'x': case 'X': case 'o': case 'p': {
			unsigned long v = big ? va_arg(a, unsigned long) : *f == 'p' ? (unsigned long)va_arg(a, void *) : (*f == 'd' || *f == 'i') ? (unsigned long)(long)va_arg(a, int) : va_arg(a, unsigned);
			u32 base = *f == 'o' ? 8 : (*f | 32) == 'x' || *f == 'p' ? 16 : 10;
			char r[70], c = 0;
			int k = 0;
			if (*f == 'd' || *f == 'i') { if ((long)v < 0) { v = -v; c = '-'; } else c = sign; }
			while (v) { int d = (int)(v % base); v /= base; r[k++] = d < 10 ? '0' + d : (*f == 'X' ? 'A' : 'a') + d - 10; }
			if (prec > 60) prec = 60;
			while (k < (prec < 0 ? 1 : prec)) r[k++] = '0';
			if (c) t[n++] = c;
			if ((alt && base == 16 && k) || *f == 'p') { t[n++] = '0'; t[n++] = *f == 'X' ? 'X' : 'x'; }
			if (zero && !left && prec < 0) while (n + k < wide && n < 300) t[n++] = '0';
			while (k) t[n++] = r[--k];
			break; }
		case 'c': t[n++] = (char)va_arg(a, int); break;
		case 's': s = va_arg(a, const char *); if (!s) s = "(null)"; while ((prec < 0 || n < prec) && s[n]) n++; break;
		case 'e': case 'E': case 'f': case 'g': case 'G': {
			n = number(t, va_arg(a, double), prec, *f, alt, sign);
			if (zero && !left && n < wide && wide < 400) { int at = t[0] == '-' || t[0] == '+' || t[0] == ' ', m = wide - n; for (int i = n - 1; i >= at; i--) t[i + m] = t[i]; for (int i = 0; i < m; i++) t[at + i] = '0'; n = wide; }
			break; }
		case '%': t[n++] = '%'; break;
		default: *o++ = '%'; f--; continue;
		}
		if (!left) for (int i = n; i < wide; i++) *o++ = ' ';
		for (int i = 0; i < n; i++) *o++ = s[i];
		if (left) for (int i = n; i < wide; i++) *o++ = ' ';
	}
	*o = 0;
	return (int)(o - b);
}
int N(sprintf)(char *o, const char *f, ...) { va_list a; va_start(a, f); int n = N(vsprintf)(o, f, a); va_end(a); return n; }

/* ---- mathematics ---- */

double N(fabs)(double x) { return real(bits(x) << 1 >> 1); }
double N(floor)(double x)
{
	u64 u = bits(x), f;
	int e = (int)(u >> 52 & 2047) - 1023;
	if (e >= 52) return x;
	if (e < 0) return u >> 63 ? ((u << 1) ? -1.0 : x) : 0.0;
	f = ((1ull << 52) - 1) >> e;
	if (!(u & f)) return x;
	if (u >> 63) u += 1ull << (52 - e);
	return real(u & ~f);
}
double N(ceil)(double x) { return -N(floor)(-x); }
double N(modf)(double x, double *i) { double w = bits(x) >> 63 ? N(ceil)(x) : N(floor)(x); *i = w; return N(fabs)(x) == HUGE_VAL ? 0 : x - w; }
double N(frexp)(double x, int *e)
{
	u64 u = bits(x);
	int k = u >> 52 & 2047;
	*e = 0;
	if (!(u << 1) || k == 2047) return x;
	if (!k) { u = bits(x * 18014398509481984.0); k = (int)(u >> 52 & 2047) - 54; }
	*e = k - 1022;
	return real((u & ~(0x7FFull << 52)) | 1022ull << 52);
}
static double two(int e) { return real((u64)(e + 1023) << 52); }
double N(ldexp)(double x, int e)
{
	if (e > 2100) e = 2100;
	if (e < -2200) e = -2200;
	while (e > 1000) { x *= two(1000); e -= 1000; }
	while (e < -1000) { x *= two(-1000); e += 1000; }
	return x * two(e);
}
double N(sqrt)(double x)
{
	u64 u = bits(x), r = 0, b, rem;
	int e = u >> 52 & 2047;
	if (!(u << 1) || x != x) return x;
	if (u >> 63) return real(0x7FF8000000000000ull);
	if (e == 2047) return x;
	if (!e) return N(sqrt)(x * 18014398509481984.0) / 134217728.0;
	rem = (u & ((1ull << 52) - 1)) | 1ull << 52;
	e -= 1023;
	if (e & 1) rem <<= 1;
	e >>= 1;
	rem <<= 1;				/* digit by digit, 54 bits */
	u64 s = 0;
	for (b = 1ull << 53; b; b >>= 1) {
		u64 t = s + b;
		if (t <= rem) { s = t + b; rem -= t; r += b; }
		rem <<= 1;
	}
	if (rem) r += r & 1;
	return real((r >> 1) + ((u64)(e + 1022) << 52));
}
double N(fmod)(double x, double y)
{
	u64 a = bits(x) << 1 >> 1, b = bits(y) << 1 >> 1, s = bits(x) >> 63 << 63;
	if (!b || a >= 0x7FF0000000000000ull || b > 0x7FF0000000000000ull) return real(0x7FF8000000000000ull);
	if (a < b) return x;
	int e = a >> 52, f = b >> 52;
	a &= (1ull << 52) - 1; b &= (1ull << 52) - 1;
	if (e) a |= 1ull << 52; else e = 1;
	if (f) b |= 1ull << 52; else f = 1;
	for (; e > f; e--) { if (a >= b) a -= b; a <<= 1; }
	if (a >= b) a -= b;
	if (!a) return real(s);
	while (!(a >> 52) && e > 1) { a <<= 1; e--; }
	return real(s | (a >> 52 ? ((u64)e << 52) + (a - (1ull << 52)) : a));
}
double N(exp)(double x)
{
	if (x != x) return x;
	if (x > 709.79) return HUGE_VAL;
	if (x < -745.2) return 0;
	double k = N(floor)(x * 1.4426950408889634074 + 0.5), r = (x - k * 6.93147180369123816490e-1) - k * 1.90821492927058770002e-10, s = 1;
	r *= 0.0625;
	for (int i = 10; i > 0; i--) s = 1 + r * s * (1.0 / i);
	/* s - 1 keeps more digits while it is squared back */
	double t = 0;
	{ double q = 1; for (int i = 10; i > 1; i--) q = 1 + r * q * (1.0 / i); t = r * q; }
	for (int i = 0; i < 4; i++) t = t * (2 + t);
	(void)s;
	return N(ldexp)(1 + t, (int)k);
}
double N(log)(double x)
{
	int e;
	if (x != x || bits(x) == 0x7FF0000000000000ull) return x;
	if (x == 0) return -HUGE_VAL;
	if (x < 0) return real(0x7FF8000000000000ull);
	double m = N(frexp)(x, &e);
	if (m < 0.70710678118654752440) { m *= 2; e--; }
	double f = m - 1, s = f / (2 + f), z = s * s, r = 0;
	for (int i = 23; i >= 3; i -= 2) r = (r + 1.0 / i) * z;
	double h = 0.5 * f * f, k = e;		/* log(1+f) = f - h + s*(h + R) */
	r = 2 * r;
	return k * 6.93147180369123816490e-1 - ((h - (s * (h + r) + k * 1.90821492927058770002e-10)) - f);
}
double N(log10)(double x) { double e = N(log)(x) * 0.43429448190325182765, n = N(floor)(e + 0.5); if (N(fabs)(e - n) < 1e-13 && N(fabs)(n) < 23) { double p = 1; for (int i = (int)N(fabs)(n); i; i--) p *= 10; if ((n < 0 ? 1 / p : p) == x) return n; } return e; }
/* x less a multiple of a quarter turn; the rest is in *y and *z */
static int quarter(double x, double *y, double *z)
{
	double n = N(floor)(x * 6.36619772367581382433e-01 + 0.5);
	double a = x - n * 1.57079632673412561417e+00, b = n * 6.07710050630396597660e-11, c = n * 2.02226624879595063154e-21;
	double w = a - b;
	c -= (a - w) - b;			/* what the subtraction lost */
	*y = w - c;
	*z = (w - *y) - c;
	return (int)(n - 4 * N(floor)(n * 0.25));
}
static double ksin(double x, double t)
{
	double z = x * x, r = -2.50507602534068634195e-08 + z * 1.58969099521155010221e-10;
	r = 8.33333333332248946124e-03 + z * (-1.98412698298579493134e-04 + z * (2.75573137070700676789e-06 + z * r));
	return x - ((z * (0.5 * t - z * x * r) - t) + z * x * 1.66666666666666324348e-01);
}
static double kcos(double x, double t)
{
	double z = x * x, r = z * (4.16666666666666019037e-02 + z * (-1.38888888888741095749e-03 + z * (2.48015872894767294178e-05 + z * (-2.75573143513906633035e-07 + z * (2.08757232129817482790e-09 + z * -1.13596475577881948265e-11)))));
	double h = 0.5 * z, w = 1 - h;
	return w + (((1 - w) - h) + (z * r - x * t));
}
static int wild(double x) { return !(N(fabs)(x) < 1e15); }
double N(sin)(double x) { double y, z; if (wild(x)) return x - x; int q = quarter(x, &y, &z); y = q & 1 ? kcos(y, z) : ksin(y, z); return q & 2 ? -y : y; }
double N(cos)(double x) { double y, z; if (wild(x)) return x - x; int q = quarter(x, &y, &z); y = q & 1 ? ksin(y, z) : kcos(y, z); return (q + 1) & 2 ? -y : y; }
double N(tan)(double x) { return N(sin)(x) / N(cos)(x); }
double N(atan)(double x)
{
	static const double hi[4] = { 4.63647609000806093515e-01, 7.85398163397448278999e-01, 9.82793723247329054082e-01, 1.57079632679489655800e+00 };
	static const double lo[4] = { 2.26987774529616870924e-17, 3.06161699786838301793e-17, 1.39033110312309984516e-17, 6.12323399573676603587e-17 };
	static const double c[11] = { 3.33333333333329318027e-01, -1.99999999998764832476e-01, 1.42857142725034663711e-01, -1.11111104054623557880e-01, 9.09088713343650656196e-02,
		-7.69187620504482999495e-02, 6.66107313738753120669e-02, -5.83357013379057348645e-02, 4.97687799461593236017e-02, -3.65315727442169155270e-02, 1.62858201153657823623e-02 };
	double a = N(fabs)(x), r = 0;
	int k = -1;
	if (x != x) return x;
	if (a > 1e17) return x < 0 ? -1.5707963267948966 : 1.5707963267948966;
	if (a >= 0.4375) {
		if (a < 0.6875) { k = 0; a = (2 * a - 1) / (2 + a); } else if (a < 1.1875) { k = 1; a = (a - 1) / (a + 1); }
		else if (a < 2.4375) { k = 2; a = (a - 1.5) / (1 + 1.5 * a); } else { k = 3; a = -1 / a; }
	}
	double z = a * a;
	for (int i = 10; i >= 0; i--) r = (r + c[i]) * z;
	a = k < 0 ? a - a * r : hi[k] - ((a * r - lo[k]) - a);
	return bits(x) >> 63 ? -a : a;
}
double N(atan2)(double y, double x)
{
	const double pi = 3.14159265358979311600;
	if (x != x || y != y) return x + y;
	int neg = bits(y) >> 63;
	double r;
	if (y == 0) r = bits(x) >> 63 ? pi : 0;
	else if (x == 0) r = pi / 2;
	else {
		double ax = N(fabs)(x), ay = N(fabs)(y);
		if (ax == HUGE_VAL) r = ay == HUGE_VAL ? pi / 4 : 0; else r = N(atan)(ay / ax);
		if (x < 0) r = pi - (r - 1.2246467991473531772e-16);
	}
	return neg ? -r : r;
}
double N(asin)(double x) { double a = N(fabs)(x); if (a > 1) return real(0x7FF8000000000000ull); return N(atan2)(x, N(sqrt)((1 - x) * (1 + x))); }
double N(acos)(double x) { double a = N(fabs)(x); if (a > 1) return real(0x7FF8000000000000ull); return N(atan2)(N(sqrt)((1 - x) * (1 + x)), x); }
double N(pow)(double x, double y)
{
	double n = N(fabs)(y), w = N(floor)(n), r = 1;
	if (y == 0 || x == 1) return 1;
	if (x != x || y != y) return x + y;
	if (w == n && n <= 1024) {			/* whole powers by multiplying */
		double b = x;
		for (int k = (int)n; k; k >>= 1) { if (k & 1) r *= b; if (k > 1) b *= b; }
		return y < 0 ? 1 / r : r;
	}
	if (y == 0.5) return N(sqrt)(x);
	int odd = w == n && n < 9007199254740992.0 && N(fmod)(n, 2) == 1;
	if (x == 0) return y > 0 ? (odd ? x : 0) : HUGE_VAL;
	if (x < 0 && w != n) return real(0x7FF8000000000000ull);
	double a = N(fabs)(x);
	if (a == HUGE_VAL || n == HUGE_VAL) r = (a > 1) == (y > 0) ? HUGE_VAL : a == 1 ? 1 : 0;
	else {						/* the whole part apart, for more digits */
		double f = n - w, k = N(log)(a) * n;
		if (k > 800) r = y > 0 ? HUGE_VAL : 0;
		else { r = N(exp)(N(log)(a) * f); double b = a, m = w; for (; m >= 1; ) { double h = N(floor)(m / 2); if (m - 2 * h > 0) r *= b; m = h; if (m >= 1) b *= b; } if (y < 0) r = 1 / r; }
	}
	return x < 0 && odd ? -r : r;
}
double N(sinh)(double x) { double e = N(exp)(N(fabs)(x)); double r = N(fabs)(x) < 1e-3 ? N(fabs)(x) * (1 + x * x / 6) : (e - 1 / e) / 2; return x < 0 ? -r : r; }
double N(cosh)(double x) { double e = N(exp)(N(fabs)(x)); return (e + 1 / e) / 2; }
double N(tanh)(double x) { if (N(fabs)(x) > 22) return x < 0 ? -1 : 1; return N(sinh)(x) / N(cosh)(x); }
