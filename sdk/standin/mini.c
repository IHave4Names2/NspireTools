/* As much of a C library as the tests need, on top of newlib's headers. Only for tests, never in the app. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdarg.h>
#include <reent.h>
#include <math.h>
#include <fcntl.h>
#include <ctype.h>
#undef errno
int errno;
int *__errno(void) { return &errno; }
static __FILE files[20];
static struct _reent R = { ._stdin = &files[0], ._stdout = &files[1], ._stderr = &files[2] };
struct _reent *_impure_ptr = &R;
void _reclaim_reent(struct _reent *r) { (void)r; }
__attribute__((constructor(100))) static void init(void) { for (int i = 0; i < 20; i++) files[i]._file = i < 3 ? i : -1; }
int _open(const char *, int), _close(int), _read(int, char *, int), _write(int, char *, int), _lseek(int, int, int), _unlink(const char *), _rename(const char *, const char *);
void _exit(int) __attribute__((noreturn));
FILE *fopen(const char *p, const char *m)
{
	int fl = *m == 'r' ? (strchr(m, '+') ? O_RDWR : O_RDONLY) : *m == 'w' ? O_WRONLY | O_CREAT | O_TRUNC : O_WRONLY | O_CREAT | O_APPEND;
	for (int i = 3; i < 20; i++) if (files[i]._file < 0) { int f = _open(p, fl); if (f < 0) return 0; files[i]._file = f; return &files[i]; }
	return 0;
}
int fclose(FILE *f) { int r = _close(f->_file); f->_file = -1; return r; }
size_t fread(void *b, size_t s, size_t n, FILE *f) { int r = s * n ? _read(f->_file, b, s * n) : 0; return r > 0 ? r / s : 0; }
size_t fwrite(const void *b, size_t s, size_t n, FILE *f) { int r = s * n ? _write(f->_file, (char *)b, s * n) : 0; return r > 0 ? r / s : 0; }
int fseek(FILE *f, long a, int w) { return _lseek(f->_file, a, w) < 0 ? -1 : 0; }
long ftell(FILE *f) { return _lseek(f->_file, 0, 1); }
int fflush(FILE *f) { (void)f; return 0; }
int fputs(const char *s, FILE *f) { return fwrite(s, 1, strlen(s), f); }
int fputc(int c, FILE *f) { char b = c; fwrite(&b, 1, 1, f); return c; }
int puts(const char *s) { fputs(s, stdout); fputc('\n', stdout); return 1; }
int putchar(int c) { return fputc(c, stdout); }
int remove(const char *p) { return _unlink(p); }
int rename(const char *a, const char *b) { return _rename(a, b); }
int N_vsprintf(char *, const char *, va_list);
int vsnprintf(char *d, size_t n, const char *f, va_list a) { static char t[8192]; int k = N_vsprintf(t, f, a); if (n) { size_t m = (size_t)k < n ? (size_t)k : n - 1; memcpy(d, t, m); d[m] = 0; } return k; }
int vsprintf(char *d, const char *f, va_list a) { return N_vsprintf(d, f, a); }
int sprintf(char *d, const char *f, ...) { va_list a; va_start(a, f); int n = N_vsprintf(d, f, a); va_end(a); return n; }
int snprintf(char *d, size_t s, const char *f, ...) { va_list a; va_start(a, f); int n = vsnprintf(d, s, f, a); va_end(a); return n; }
int vfprintf(FILE *o, const char *f, va_list a) { char t[2048]; int n = vsnprintf(t, sizeof t, f, a); fputs(t, o); return n; }
int fprintf(FILE *o, const char *f, ...) { va_list a; va_start(a, f); int n = vfprintf(o, f, a); va_end(a); return n; }
int printf(const char *f, ...) { va_list a; va_start(a, f); int n = vfprintf(stdout, f, a); va_end(a); return n; }
static void (*ex[40])(void *); static void *exa[40]; static int nex;
int atexit(void (*f)(void)) { ex[nex] = (void (*)(void *))f; exa[nex++] = 0; return 0; }
int __cxa_atexit(void (*f)(void *), void *a, void *d) { (void)d; ex[nex] = f; exa[nex++] = a; return 0; }
int __aeabi_atexit(void *a, void (*f)(void *), void *d) { return __cxa_atexit(f, a, d); }
void __call_exitprocs(void);
void exit(int c) { __call_exitprocs(); while (nex) { nex--; ex[nex](exa[nex]); } _exit(c); }
void *memcpy(void *d, const void *s, size_t n) { char *a = d; const char *b = s; if (!(((unsigned)a | (unsigned)b) & 3)) for (; n >= 4; n -= 4, a += 4, b += 4) *(unsigned *)a = *(unsigned *)b; while (n--) *a++ = *b++; return d; }
void *memmove(void *d, const void *s, size_t n) { char *a = d; const char *b = s; if (a <= b) while (n--) *a++ = *b++; else while (n--) a[n] = b[n]; return d; }
void *memset(void *d, int v, size_t n) { char *a = d; while (n--) *a++ = v; return d; }
int memcmp(const void *p, const void *q, size_t n) { const unsigned char *a = p, *b = q; for (; n--; a++, b++) if (*a != *b) return *a - *b; return 0; }
void __aeabi_memcpy(void *d, const void *s, size_t n) { memcpy(d, s, n); }
void __aeabi_memcpy4(void *d, const void *s, size_t n) { memcpy(d, s, n); }
void __aeabi_memcpy8(void *d, const void *s, size_t n) { memcpy(d, s, n); }
void __aeabi_memmove(void *d, const void *s, size_t n) { memmove(d, s, n); }
void __aeabi_memmove4(void *d, const void *s, size_t n) { memmove(d, s, n); }
void __aeabi_memset(void *d, size_t n, int v) { memset(d, v, n); }
void __aeabi_memset4(void *d, size_t n, int v) { memset(d, v, n); }
void __aeabi_memset8(void *d, size_t n, int v) { memset(d, v, n); }
void __aeabi_memclr(void *d, size_t n) { memset(d, 0, n); }
void __aeabi_memclr4(void *d, size_t n) { memset(d, 0, n); }
void __aeabi_memclr8(void *d, size_t n) { memset(d, 0, n); }
int atoi(const char *s) { int v = 0, n = 0; while (*s == ' ') s++; if (*s == '-') { n = 1; s++; } while (*s >= '0' && *s <= '9') v = v * 10 + *s++ - '0'; return n ? -v : v; }
char *strrchr(const char *s, int c) { const char *r = 0; do if (*s == (char)c) r = s; while (*s++); return (char *)r; }
int strcasecmp(const char *a, const char *b) { for (;; a++, b++) { int x = *a | 32 * (*a >= 'A' && *a <= 'Z'), y = *b | 32 * (*b >= 'A' && *b <= 'Z'); if (x != y || !x) return x - y; } }
size_t strlcpy(char *d, const char *s, size_t n) { size_t k = strlen(s); if (n) { size_t m = k < n ? k : n - 1; memcpy(d, s, m); d[m] = 0; } return k; }
size_t strlcat(char *d, const char *s, size_t n) { size_t k = strlen(d); return k + strlcpy(d + k, s, n > k ? n - k : 0); }
int _stat(const char *, void *); int stat(const char *p, struct stat *s) { return _stat(p, s); }
int abs(int a) { return a < 0 ? -a : a; }
void qsort(void *b, size_t n, size_t s, int (*c)(const void *, const void *)) { char *p = b, t; for (size_t i = 1; i < n; i++) for (size_t j = i; j && c(p + (j - 1) * s, p + j * s) > 0; j--) for (size_t k = 0; k < s; k++) { t = p[j * s + k]; p[j * s + k] = p[(j - 1) * s + k]; p[(j - 1) * s + k] = t; } }
double fmin(double a, double b) { return a < b ? a : b; } double fmax(double a, double b) { return a > b ? a : b; }
char *strerror(int e) { (void)e; return "error"; } char *strdup(const char *s) { return strcpy(malloc(strlen(s) + 1), s); } char *strndup(const char *s, size_t n) { size_t k = strlen(s); if (k > n) k = n; char *d = malloc(k + 1); memcpy(d, s, k); d[k] = 0; return d; }
int fgetc(FILE *f) { unsigned char c; return fread(&c, 1, 1, f) == 1 ? c : -1; }
char *fgets(char *b, int n, FILE *f) { int i = 0, c; while (i < n - 1 && (c = fgetc(f)) >= 0) { b[i++] = c; if (c == 10) break; } b[i] = 0; return i ? b : 0; }
long strtol(const char *s, char **e, int b) { while (*s == 32) s++; return *s == 45 ? -(long)strtoul(s + 1, e, b) : (long)strtoul(s, e, b); }
char *getenv(const char *n) { (void)n; return 0; }
double rint(double x) { return floor(x + .5); }
#undef __locale_ctype_ptr
static char ct[257]; const char _ctype_[257]; const char *__locale_ctype_ptr(void) { return ct; }
long long __aeabi_dummy;
/* 64-bit division, floats */
typedef unsigned long long u64;
static u64 ud(u64 n, u64 d, u64 *r) { u64 q = 0, m = 0; for (int i = 63; i >= 0; i--) { m = m << 1 | (n >> i & 1); if (m >= d) { m -= d; q |= 1ull << i; } } *r = m; return q; }
u64 mini_uldiv(u64 n, u64 d, u64 *r) { return ud(n, d, r); }
long long mini_ldiv(long long n, long long d, long long *r) { u64 m; u64 q = ud(n < 0 ? -(u64)n : n, d < 0 ? -(u64)d : d, &m); *r = n < 0 ? -m : m; return (n ^ d) < 0 ? -q : q; }
__asm__(".text\n.arm\n.globl __aeabi_uldivmod\n.type __aeabi_uldivmod,%function\n__aeabi_uldivmod:\n push {r11,lr}\n sub sp,sp,#16\n add r12,sp,#8\n str r12,[sp]\n bl mini_uldiv\n ldr r2,[sp,#8]\n ldr r3,[sp,#12]\n add sp,sp,#16\n pop {r11,pc}\n"
	".globl __aeabi_ldivmod\n.type __aeabi_ldivmod,%function\n__aeabi_ldivmod:\n push {r11,lr}\n sub sp,sp,#16\n add r12,sp,#8\n str r12,[sp]\n bl mini_ldiv\n ldr r2,[sp,#8]\n ldr r3,[sp,#12]\n add sp,sp,#16\n pop {r11,pc}\n");
