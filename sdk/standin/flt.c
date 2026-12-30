/* 32-bit floats for the tests' C library */
typedef unsigned u32; typedef unsigned char u8; typedef unsigned long long u64;
static u32 udiv(u32 n, u32 d, u32 *r) { u32 q = n / d; if (r) *r = n % d; return q; }
#include "../../runner/flt.h"
u32 __aeabi_fadd(u32 a, u32 b) { return f_add(a, b); }
u32 __aeabi_fsub(u32 a, u32 b) { return f_add(a, FNEG(b)); }
u32 __aeabi_fmul(u32 a, u32 b) { return f_mul(a, b); }
u32 __aeabi_fdiv(u32 a, u32 b) { return f_div(a, b); }
int __aeabi_fcmpeq(u32 a, u32 b) { return f_cmp(a, b) == 0; }
int __aeabi_fcmplt(u32 a, u32 b) { return f_cmp(a, b) == -1; }
int __aeabi_fcmple(u32 a, u32 b) { int c = f_cmp(a, b); return c == 0 || c == -1; }
int __aeabi_fcmpgt(u32 a, u32 b) { return f_cmp(a, b) == 1; }
int __aeabi_fcmpge(u32 a, u32 b) { int c = f_cmp(a, b); return c == 0 || c == 1; }
u32 __aeabi_i2f(int a) { return f_from(a, 0); }
u32 __aeabi_ui2f(u32 a) { return f_from(a, 1); }
int __aeabi_f2iz(u32 a) { return f_to(a); }
u32 __aeabi_f2uiz(u32 a) { return f_to(a); }
u64 __aeabi_f2d(u32 a) { u64 s = (u64)(a >> 31) << 63; int e = a >> 23 & 255; if (!e) return s; return s | (u64)(e == 255 ? 2047 : e + 896) << 52 | (u64)(a & 0x7FFFFF) << 29; }
u32 __aeabi_d2f(u64 a) { u32 s = (u32)(a >> 63) << 31; int e = (int)(a >> 52 & 2047) - 896; if (e <= 0) return s; if (e >= 255) return s | 0x7F800000; return s | ((u32)e << 23 | (u32)(a >> 29 & 0x7FFFFF)) + (u32)(a >> 28 & 1); }
