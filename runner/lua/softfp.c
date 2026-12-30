/* Arithmetic with 64-bit floating point numbers on a processor that has none. Rounds to nearest, even on ties.
   The names are what compilers for ARM call; compiled with -DHOST they get other names, to compare with a PC. */
typedef unsigned long long u64;
typedef long long s64;
typedef unsigned u32;
#ifdef HOST
#define F(n) t_##n
#else
#define F(n) __aeabi_##n
#endif
typedef union { double d; u64 u; } D;
#define SIGN (1ull << 63)
#define INF 0x7FF0000000000000ull
#define NAN_ 0x7FF8000000000000ull
#define HID (1ull << 52)
static inline u64 U(double d) { D x; x.d = d; return x.u; }
static inline double V(u64 u) { D x; x.u = u; return x.d; }
static inline int nlz(u64 v) { u32 h = v >> 32; return h ? __builtin_clz(h) : 32 + __builtin_clz((u32)v | 0) ; }

/* m has its top bit anywhere below 63; the value is m * 2^(e - 1075 - 10), the lowest bit also stands for anything lost */
static double pack(u64 s, int e, u64 m)
{
	if (!m) return V(s);
	int n = nlz(m) - 1;			/* top bit to 62 */
	if (n < 0) { m = m >> 1 | (m & 1); e++; }
	else if (n) { m <<= n; e -= n; }
	if (e >= 2047) return V(s | INF);
	if (e <= 0) {
		int k = 1 - e;
		if (k > 62) m = 1; else m = m >> k | ((m & ((1ull << k) - 1)) != 0);
		e = 0;
	}
	u32 low = m & 1023;
	m >>= 10;
	if (low > 512 || (low == 512 && (m & 1))) m++;
	if (e == 0) return V(s | m);		/* may just have become a normal number, which fits */
	return V(s | (((u64)e << 52) + (m - HID)));
}
static double addsub(u64 a, u64 b)
{
	u64 s, x = a & ~SIGN, y = b & ~SIGN;
	if (x < y) { u64 t = a; a = b; b = t; t = x; x = y; y = t; }
	s = a & SIGN;
	int e = x >> 52, f = y >> 52;
	if (e == 2047) { if (x > INF || (y == INF && ((a ^ b) & SIGN))) return V(NAN_); return V(a); }
	if (!y) return x ? V(a) : V(a & b);
	u64 m = x & (HID - 1), n = y & (HID - 1);
	if (e) m |= HID; else e = 1;
	if (f) n |= HID; else f = 1;
	m <<= 10; n <<= 10;
	int k = e - f;
	if (k) n = k > 62 ? 1 : n >> k | ((n & ((1ull << k) - 1)) != 0);
	if ((a ^ b) & SIGN) { m -= n; if (!m) return V(0); } else m += n;
	return pack(s, e, m);
}
double F(dadd)(double a, double b) { return addsub(U(a), U(b)); }
double F(dsub)(double a, double b) { return addsub(U(a), U(b) ^ SIGN); }
double F(drsub)(double a, double b) { return addsub(U(b), U(a) ^ SIGN); }
double F(dmul)(double p, double q)
{
	u64 a = U(p), b = U(q), s = (a ^ b) & SIGN;
	a &= ~SIGN; b &= ~SIGN;
	int e = a >> 52, f = b >> 52;
	if (e == 2047 || f == 2047) { if (a > INF || b > INF || !a || !b) return V(NAN_); return V(s | INF); }
	if (!a || !b) return V(s);
	a &= HID - 1; b &= HID - 1;
	if (e) a |= HID; else { int n = nlz(a) - 11; a <<= n; e = 1 - n; }
	if (f) b |= HID; else { int n = nlz(b) - 11; b <<= n; f = 1 - n; }
	a <<= 11; b <<= 10;			/* top bits 63 and 62: the product's top 64 bits begin at 61 or 62 */
	u32 a1 = a >> 32, a0 = a, b1 = b >> 32, b0 = b;
	u64 lo = (u64)a0 * b0, m1 = (u64)a1 * b0, m2 = (u64)a0 * b1, hi = (u64)a1 * b1;
	u64 c = (lo >> 32) + (u32)m1 + (u32)m2;
	hi += (m1 >> 32) + (m2 >> 32) + (c >> 32);
	if ((u32)c | (u32)lo) hi |= 1;
	return pack(s, e + f - 1022, hi);
}
double F(ddiv)(double p, double q)
{
	u64 a = U(p), b = U(q), s = (a ^ b) & SIGN, r = 0;
	a &= ~SIGN; b &= ~SIGN;
	int e = a >> 52, f = b >> 52;
	if (a > INF || b > INF || (a == INF && b == INF) || (!a && !b)) return V(NAN_);
	if (a == INF || !b) return V(s | INF);
	if (!a || b == INF) return V(s);
	a &= HID - 1; b &= HID - 1;
	if (e) a |= HID; else { int n = nlz(a) - 11; a <<= n; e = 1 - n; }
	if (f) b |= HID; else { int n = nlz(b) - 11; b <<= n; f = 1 - n; }
	if (a < b) { a <<= 1; e--; }
	u32 rh = 0, rl = 0;			/* 56 bits of the quotient, one by one */
	for (int i = 0; i < 24; i++) { rh <<= 1; if (a >= b) { a -= b; rh |= 1; } a <<= 1; }
	for (int i = 0; i < 32; i++) { rl <<= 1; if (a >= b) { a -= b; rl |= 1; } a <<= 1; }
	r = (u64)rh << 32 | rl;
	r = r << 7 | (a != 0);			/* top bit 55 to 62 */
	return pack(s, e - f + 1023, r);
}
static int cmp(double p, double q)		/* -1 0 1, 2 when they cannot be compared */
{
	u64 a = U(p), b = U(q);
	if ((a & ~SIGN) > INF || (b & ~SIGN) > INF) return 2;
	if (!((a | b) & ~SIGN) || a == b) return 0;
	if ((a ^ b) & SIGN) return a & SIGN ? -1 : 1;
	return (a < b) ^ (a >> 63) ? -1 : 1;
}
int F(dcmpeq)(double a, double b) { return cmp(a, b) == 0; }
int F(dcmplt)(double a, double b) { return cmp(a, b) == -1; }
int F(dcmple)(double a, double b) { int c = cmp(a, b); return c <= 0; }
int F(dcmpge)(double a, double b) { int c = cmp(a, b); return c == 0 || c == 1; }
int F(dcmpgt)(double a, double b) { return cmp(a, b) == 1; }
int F(dcmpun)(double a, double b) { return cmp(a, b) == 2; }
double F(ui2d)(u32 a) { if (!a) return V(0); int n = __builtin_clz(a); return V(((u64)(1054 - n) << 52) + (((u64)a << (21 + n)) - HID)); }
double F(i2d)(int a) { double d = F(ui2d)(a < 0 ? -(u32)a : (u32)a); return a < 0 ? V(U(d) | SIGN) : d; }
double F(ul2d)(u64 a) { return a >> 63 ? pack(0, 1086, a >> 1 | (a & 1)) : pack(0, 1085, a); }
double F(l2d)(s64 a) { return a < 0 ? V(U(F(ul2d)(-(u64)a)) | SIGN) : F(ul2d)(a); }
u64 F(d2ulz)(double d) { u64 a = U(d); int e = (a >> 52 & 2047) - 1023; if (e < 0 || a >> 63) return 0; if (e > 63) return ~0ull; a = (a & (HID - 1)) | HID; return e > 52 ? a << (e - 52) : a >> (52 - e); }
u32 F(d2uiz)(double d) { u64 v = F(d2ulz)(d); return v >> 32 ? ~0u : (u32)v; }
int F(d2iz)(double d)
{
	u64 a = U(d);
	int e = (a >> 52 & 2047) - 1023, neg = a >> 63;
	if (e < 0) return 0;
	if (e > 30) return neg ? (int)0x80000000 : e == 1024 && (a & (HID - 1)) ? 0 : 0x7FFFFFFF;
	u32 v = ((a & (HID - 1)) | HID) >> (52 - e);
	return neg ? -(int)v : (int)v;
}
#ifndef HOST
u64 __aeabi_uidivmod(u32 a, u32 b);
#endif
