/* Z80 processor, written for TI2TNS. */
#ifndef Z80_H
#define Z80_H
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef signed char s8;

typedef struct {
	u8 r[8];	/* B C D E H L F A */
	u8 alt[8];
	u16 ix, iy, sp, pc;
	u8 i, rr, iff1, iff2, im, halt, eidelay;
	int left;	/* cycles left in this slice */
} Z80;

extern Z80 z;
extern u8 mem[65536];
extern unsigned rom_top;	/* addresses below this are the (absent) calculator ROM */

u8 port_in(u8 p);
void port_out(u8 p, u8 v);
void rom_trap(void);		/* called when the program enters the ROM area */

void z80_run(int cycles);
int z80_irq(void);
void push16(u16 v);
u16 pop16(void);

enum { rB, rC, rD, rE, rH, rL, rF, rA };
enum { CF = 1, NF = 2, PF = 4, XF = 8, HF = 16, YF = 32, ZF = 64, SF = 128 };
#define PAIR(h) ((u16)(z.r[h] << 8 | z.r[(h) + 1]))
#define SETPAIR(h, v) do { u16 v_ = (u16)(v); z.r[h] = v_ >> 8; z.r[(h) + 1] = (u8)v_; } while (0)
#define rBC PAIR(rB)
#define rDE PAIR(rD)
#define rHL PAIR(rH)
#endif
