/* The part of the C library that Lua uses, for the calculator. The functions are in ../port.c */
#ifndef PORT_H
#define PORT_H
#include <stddef.h>
#include <stdarg.h>
#include <limits.h>
void *memcpy(void *, const void *, size_t), *memmove(void *, const void *, size_t), *memset(void *, int, size_t), *memchr(const void *, int, size_t);
int memcmp(const void *, const void *, size_t);
size_t strlen(const char *), strspn(const char *, const char *), strcspn(const char *, const char *);
char *strcpy(char *, const char *), *strncpy(char *, const char *, size_t), *strcat(char *, const char *), *strncat(char *, const char *, size_t);
int strcmp(const char *, const char *), strncmp(const char *, const char *, size_t);
char *strchr(const char *, int), *strstr(const char *, const char *), *strpbrk(const char *, const char *);
#define strcoll strcmp
#define strerror(n) "error"
#define errno 0
void *malloc(size_t), *realloc(void *, size_t);
void free(void *);
double strtod(const char *, char **);
unsigned long strtoul(const char *, char **, int);
int sprintf(char *, const char *, ...), vsprintf(char *, const char *, va_list);
#define EXIT_FAILURE 1
void exit(int);
#define abs(a) __builtin_abs(a)
int rand(void);
void srand(unsigned);
#define RAND_MAX 2147483647
typedef struct { int x; } FILE;
extern FILE *no_file;
#define stdin no_file
#define stdout no_file
#define stderr no_file
#define EOF (-1)
#define BUFSIZ 512
#define fopen(a, b) ((FILE *)0)
#define freopen(a, b, c) ((FILE *)0)
#define fclose(f) ((void)(f), 0)
#define getc(f) ((void)(f), EOF)
#define ungetc(c, f) ((void)(c))
#define fread(p, a, b, f) ((void)(f), 0)
#define feof(f) 1
#define ferror(f) 0
#define fgets(b, n, f) ((void)(b), (char *)0)
#define fputs(s, f) ((void)(s))
#define fflush(f) ((void)0)
#define fprintf(f, ...) ((void)0)
double floor(double), ceil(double), fabs(double), sqrt(double), sin(double), cos(double), tan(double), asin(double), acos(double), atan(double), atan2(double, double);
double exp(double), log(double), log10(double), pow(double, double), fmod(double, double), modf(double, double *), frexp(double, int *), ldexp(double, int), sinh(double), cosh(double), tanh(double);
#define HUGE_VAL __builtin_huge_val()
#define isdigit(c) ((unsigned)(c) - '0' < 10)
#define islower(c) ((unsigned)(c) - 'a' < 26)
#define isupper(c) ((unsigned)(c) - 'A' < 26)
int isalpha(int), isalnum(int), isspace(int), iscntrl(int), ispunct(int), isxdigit(int), tolower(int), toupper(int);
typedef int jmp_buf[10];
int setjmp(jmp_buf) __attribute__((returns_twice));
void longjmp(jmp_buf, int) __attribute__((noreturn));
struct lconv { char *decimal_point; };
#define localeconv() (&(struct lconv){ "." })
#define assert(x) ((void)0)
#endif
