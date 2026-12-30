/* 32-bit floats with integer arithmetic only */
static u32 fpack(u32 s, int e, u64 m)	/* m has its top bit at 62 or below; value m * 2^(e-150-32) */
{
	if (!m) return s << 31;
	while (!(m >> 55)) { m <<= 1; e--; }
	while (m >> 56) { m = m >> 1 | (m & 1); e++; }
	/* now bit 55 is the top one: the result keeps 24 bits */
	u32 q = (u32)(m >> 32), r = (u32)m;
	if (r > 0x80000000u || (r == 0x80000000u && (q & 1))) { q++; if (q >> 24) { q >>= 1; e++; } }
	if (e <= 0) return s << 31;
	if (e >= 255) return s << 31 | 0x7F800000;
	return s << 31 | (u32)e << 23 | (q & 0x7FFFFF);
}
static int fexp(u32 a) { return a >> 23 & 255; }
static u64 fman(u32 a) { return fexp(a) ? (u64)((a & 0x7FFFFF) | 0x800000) << 32 : 0; }
static u32 f_add(u32 a, u32 b)
{
	int ea = fexp(a), eb = fexp(b);
	u64 ma, mb;
	if (ea < eb || (ea == eb && (a & 0x7FFFFF) < (b & 0x7FFFFF))) { u32 t = a; a = b; b = t; ea = fexp(a); eb = fexp(b); }
	ma = fman(a); mb = fman(b);
	if (ea - eb > 31) return a;
	for (int d = ea - eb; d > 0; d--) mb = mb >> 1 | (mb & 1);
	if (a >> 31 == b >> 31) return fpack(a >> 31, ea, ma + mb);
	return ma == mb ? 0 : fpack(a >> 31, ea, ma - mb);
}
static u32 f_mul(u32 a, u32 b)
{
	u32 s = (a ^ b) >> 31;
	if (!fexp(a) || !fexp(b)) return s << 31;
	return fpack(s, fexp(a) + fexp(b) - 127 + 9, (u64)((a & 0x7FFFFF) | 0x800000) * ((b & 0x7FFFFF) | 0x800000));
}
static u32 f_div(u32 a, u32 b)
{
	u32 s = (a ^ b) >> 31, n = (a & 0x7FFFFF) | 0x800000, d = (b & 0x7FFFFF) | 0x800000;
	u64 q = 0;
	if (!fexp(a)) return s << 31;
	if (!fexp(b)) return s << 31 | 0x7F800000;
	for (int i = 0; i < 32; i++) { q <<= 1; if (n >= d) { n -= d; q |= 1; } n <<= 1; }
	return fpack(s, fexp(a) - fexp(b) + 127 + 24, q << 0 | (n != 0));
}
static u32 f_from(int v, int uns) { u32 s = !uns && v < 0, m = s ? -(u32)v : (u32)v; return m ? fpack(s, 150 + 32, m) : 0; }
static int f_to(u32 a)
{
	int e = fexp(a) - 150;
	u32 m = (a & 0x7FFFFF) | 0x800000;
	if (e < -24) return 0;
	if (e > 8) return a >> 31 ? (int)0x80000000 : 0x7FFFFFFF;
	m = e < 0 ? m >> -e : m << e;
	return a >> 31 ? -(int)m : (int)m;
}
static u32 f_sqrt(u32 a)
{
	u32 x = 0x1FBD1DF5 + (a >> 1);
	if (!fexp(a) || a >> 31) return 0;
	for (int i = 0; i < 4; i++) x = f_mul(0x3F000000, f_add(x, f_div(a, x)));
	return x;
}
static int f_cmp(u32 a, u32 b)
{
	if (!((a | b) << 1)) return 0;
	int x = a >> 31 ? -(int)(a & 0x7FFFFFFF) : (int)a, y = b >> 31 ? -(int)(b & 0x7FFFFFFF) : (int)b;
	return x < y ? -1 : x > y;
}


/* mathematics, from the routines above */
#define FNEG(x) ((x) ^ 0x80000000u)
static u32 m_trunc(u32 a) { return fexp(a) >= 150 ? a : f_from(f_to(a), 0); }
static u32 m_floor(u32 a) { u32 t = m_trunc(a); return f_cmp(a, t) < 0 ? f_add(t, 0xBF800000) : t; }
static u32 poly(u32 x, const u32 *c, int n) { u32 r = c[0]; for (int i = 1; i < n; i++) r = f_add(f_mul(r, x), c[i]); return r; }
static u32 m_sin(u32 x)
{
	static const u32 c[5] = { 0x3638EF1D, 0xB9500D01, 0x3C088889, 0xBE2AAAAB, 0x3F800000 };	/* 1/9!, -1/7!, 1/5!, -1/3!, 1 */
	u32 k = m_floor(f_add(f_mul(x, 0x3EA2F983), 0x3F000000)), s = x;	/* nearest multiple of pi */
	s = f_add(s, FNEG(f_mul(k, 0x40490000)));
	s = f_add(s, FNEG(f_mul(k, 0x3A7DAA22)));
	s = f_mul(s, poly(f_mul(s, s), c, 5));
	return f_to(k) & 1 ? FNEG(s) : s;
}
static u32 m_atan(u32 x)
{
	static const u32 c[5] = { 0x3DE38E39, 0xBE124925, 0x3E4CCCCD, 0xBEAAAAAB, 0x3F800000 };
	u32 a = x & 0x7FFFFFFF, add = 0, inv = 0;
	if (f_cmp(a, 0x3F800000) > 0) { a = f_div(0x3F800000, a); inv = 1; }
	if (f_cmp(a, 0x3E8930A3) > 0) {	/* above tan 15 degrees: subtract 30 degrees */
		a = f_div(f_add(f_mul(a, 0x3FDDB3D7), 0xBF800000), f_add(a, 0x3FDDB3D7));
		add = 0x3F060A92;
	}
	a = f_add(f_mul(a, poly(f_mul(a, a), c, 5)), add);
	if (inv) a = f_add(0x3FC90FDB, FNEG(a));
	return x >> 31 ? FNEG(a) : a;
}
static u32 m_atan2(u32 y, u32 x)
{
	if (!(x << 1)) return !(y << 1) ? 0 : y >> 31 ? 0xBFC90FDB : 0x3FC90FDB;
	u32 a = m_atan(f_div(y, x));
	return x >> 31 ? f_add(a, y >> 31 ? 0xC0490FDB : 0x40490FDB) : a;
}
static u32 m_asin(u32 x) { return m_atan2(x, f_sqrt(f_add(0x3F800000, FNEG(f_mul(x, x))))); }
static u32 m_log(u32 x)
{
	static const u32 c[5] = { 0x3DE38E39, 0x3E124925, 0x3E4CCCCD, 0x3EAAAAAB, 0x3F800000 };
	if (!fexp(x) || x >> 31) return 0xFF800000;
	int e = fexp(x) - 127;
	u32 m = (x & 0x7FFFFF) | 0x3F800000;
	if (m > 0x3FB504F3) { m -= 0x800000; e++; }
	m = f_div(f_add(m, 0xBF800000), f_add(m, 0x3F800000));
	return f_add(f_mul(f_mul(m, 0x40000000), poly(f_mul(m, m), c, 5)), f_mul(f_from(e, 0), 0x3F317218));
}
static u32 m_exp(u32 x)
{
	static const u32 c[7] = { 0x3AB60B61, 0x3C088889, 0x3D2AAAAB, 0x3E2AAAAB, 0x3F000000, 0x3F800000, 0x3F800000 };
	u32 k = m_floor(f_add(f_mul(x, 0x3FB8AA3B), 0x3F000000)), r = poly(f_add(x, FNEG(f_mul(k, 0x3F317218))), c, 7);
	int e = fexp(r) + f_to(k);
	return e <= 0 ? 0 : e >= 255 ? 0x7F800000 : (r & 0x7FFFFF) | (u32)e << 23;
}
static u32 m_pow(u32 a, u32 b)
{
	u32 t = m_trunc(b), r = 0x3F800000;
	if (t == b && (b & 0x7FFFFFFF) < 0x42800000) {
		int n = f_to(b), k = n < 0 ? -n : n;
		for (; k; k >>= 1, a = f_mul(a, a)) if (k & 1) r = f_mul(r, a);
		return n < 0 ? f_div(0x3F800000, r) : r;
	}
	return fexp(a) && !(a >> 31) ? m_exp(f_mul(b, m_log(a))) : 0;
}
