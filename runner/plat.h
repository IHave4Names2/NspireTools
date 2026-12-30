/* What the player needs from the machine it runs on. */
#ifndef PLAT_H
#define PLAT_H
#ifdef NTLIB
typedef unsigned char u8; typedef unsigned short u16; typedef unsigned int u32;
#elif defined CE
#include "ce/ez80.h"
#else
#include "z80.h"
#endif
#define FB_W 320
#define FB_H 240
enum { SP_MENU = 1, SP_QUIT = 2 };
extern u16 fb[FB_W * FB_H];
int plat_init(void);
void plat_exit(void);
void plat_show(void);				/* copy fb to the screen */
int plat_frame_wait(int ms);			/* wait until ms have passed since the last call; 1 if they already had */
int plat_keys(u8 keys[7]);			/* TI-84 key groups, 1 = pressed; returns SP_ bits */
unsigned plat_time(void);			/* seconds since 1970 */
int plat_load(void *buf, int max);		/* saved data; returns the size or 0 */
void plat_save(const void *buf, int size);
#ifndef NTLIB
void *memcpy(void *d, const void *s, unsigned long n);
void *memset(void *d, int v, unsigned long n);
void *memmove(void *d, const void *s, unsigned long n);
int memcmp(const void *a, const void *b, unsigned long n);
#endif
void player(const u8 *game);
#endif
