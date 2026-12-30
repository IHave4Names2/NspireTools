/* The easy functions of NspireTools for C and C++ programs made with GCC: #include <nspiretools.h>
   They can be mixed with the Ndless SDK, which this file includes. Help on the Write page explains them.
   The screen is taken over at the start and given back at the end, and the On key stops the program in
   show, frame, wait and getkey. */
#ifndef NSPIRETOOLS_H
#define NSPIRETOOLS_H
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <math.h>
#include <limits.h>
#include <libndls.h>
#undef BLACK
#undef WHITE
#ifndef __cplusplus
#include <stdbool.h>
#ifndef min
#define min(a,b) ((a) < (b) ? (a) : (b))
#define max(a,b) ((a) > (b) ? (a) : (b))
#endif
#endif
#ifdef __cplusplus
extern "C" {
#endif
#define RGB(r,g,b) ((((r) >> 3) << 11) | (((g) >> 2) << 5) | ((b) >> 3))
enum { WIDTH = 320, HEIGHT = 240 };
enum { BLACK = 0, WHITE = 0xFFFF, RED = 0xF800, GREEN = 0x07E0, BLUE = 0x001F, YELLOW = 0xFFE0, CYAN = 0x07FF, MAGENTA = 0xF81F, ORANGE = 0xFD20, PINK = 0xFDF9, PURPLE = 0x801F, BROWN = 0x8A22, GRAY = 0x8410, LIGHTGRAY = 0xC618, DARKGRAY = 0x4208, DARKGREEN = 0x03E0, NAVY = 0x0010, SKY = 0x867D };
enum { UP = 1, DOWN, LEFT, RIGHT, ENTER, ESC, TAB, DEL, SHIFT, CTRL, MENU, DOC };
void clear(int color); void pixel(int x, int y, int color); int getpixel(int x, int y);
void line(int x0, int y0, int x1, int y1, int color); void rect(int x, int y, int w, int h, int color); void fill(int x, int y, int w, int h, int color);
void circle(int x, int y, int r, int color); void disc(int x, int y, int r, int color);
void sprite(int x, int y, int w, int h, const unsigned short *pixels, int transparent);
void text(int x, int y, const char *text, int color); void bigtext(int x, int y, const char *text, int color, int size);
void textf(int x, int y, int color, const char *format, ...) __attribute__((format(printf, 4, 5)));
void show(void); void frame(int ms); void wait(int ms); unsigned seconds(void);
int key(int key); int pressed(int key); int getkey(void); int input(const char *prompt, char *text, int size); int inputnum(const char *prompt);
int nt_print(const char *format, ...) __attribute__((format(printf, 1, 2))); int nt_puts(const char *s); int nt_putchar(int c);
int randint(int low, int high); int isqrt(int a);
int save(const void *data, int size); int load(void *data, int size);
int filesize(const char *path); int makefolder(const char *path);
int openfolder(const char *path); int nextfile(int folder, char *path, int size); void closefolder(int folder);
const char *documents(void); const char *myself(void); int atstartup(void); int run(const char *path);
typedef struct { char name[34]; char author[26]; unsigned short color; int size; unsigned short logo[2304]; } GAMEINFO;
int gameinfo(const char *path, GAMEINFO *info);
unsigned short *screen(void); int heldkeys(void); int heldchar(void); int blend(int color1, int color2, int part);
#ifdef __cplusplus
}
#endif
/* print is like printf, on the screen */
#ifdef __cplusplus
template <class... A> inline int print(const char *format, A... a) { return nt_print(format, a...); }
#else
#define print nt_print
#define printf nt_print
#define puts nt_puts
#undef putchar
#define putchar nt_putchar
#endif
#endif
