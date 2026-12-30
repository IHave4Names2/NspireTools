/* eZ80 processor of the TI-84 Plus CE, written for TI2TNS. */
#ifndef EZ80_H
#define EZ80_H
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef signed char s8;
typedef unsigned long long u64;

typedef struct {
	u32 bc, de, hl, ix, iy;		/* 24 bits each */
	u32 pc, sps, spl;
	u32 bc2, de2, hl2;
	u8 a, f, a2, f2;
	u32 mb;				/* MBASE, already shifted to bits 16-23 */
	u16 i;
	u8 r, iff1, iff2, im, adl, madl, halt, eiwait;
	int left;			/* cycles left in this slice */
} EZ80;
extern EZ80 z;

#define RAM_BASE 0xD00000u
#define RAM_SIZE 0x65800u
#define ARC_BASE 0x200000u		/* where archived variables are placed */
#define ARC_SIZE 0x180000u
#define ROM_END 0x100000u		/* the TI system lives below; it is not here */
extern u8 ram[RAM_SIZE + 8], arc[ARC_SIZE + 8], fastmem[1024 + 8];

#define BYTE(v, n) (((u8 *)&(v))[n])	/* both machines this runs on are little-endian */
#define rB BYTE(z.bc, 1)
#define rC BYTE(z.bc, 0)
#define rD BYTE(z.de, 1)
#define rE BYTE(z.de, 0)
#define rH BYTE(z.hl, 1)
#define rL BYTE(z.hl, 0)
enum { CF = 1, NF = 2, PF = 4, XF = 8, HF = 16, YF = 32, ZF = 64, SF = 128 };

u8 slow_read(u32 a);			/* anything outside RAM */
void slow_write(u32 a, u8 v);
u8 io_in(u16 p);
void io_out(u16 p, u8 v);
void rom_trap(void);			/* the program called the system */

static inline u8 rd8(u32 a) { u32 o = a - RAM_BASE; return o < RAM_SIZE ? ram[o] : slow_read(a); }
static inline void wr8(u32 a, u8 v) { u32 o = a - RAM_BASE; if (o < RAM_SIZE) ram[o] = v; else slow_write(a, v); }
static inline u32 rd16(u32 a) { return rd8(a) | rd8(a + 1) << 8; }
static inline u32 rd24(u32 a)
{
	u32 o = a - RAM_BASE;
	if (o < RAM_SIZE - 2)
		return ram[o] | ram[o + 1] << 8 | ram[o + 2] << 16;
	return rd8(a) | rd8(a + 1) << 8 | rd8(a + 2) << 16;
}
static inline void wr16(u32 a, u32 v) { wr8(a, (u8)v); wr8(a + 1, (u8)(v >> 8)); }
static inline void wr24(u32 a, u32 v)
{
	u32 o = a - RAM_BASE;
	if (o < RAM_SIZE - 2) {
		ram[o] = (u8)v; ram[o + 1] = (u8)(v >> 8); ram[o + 2] = (u8)(v >> 16);
	} else {
		wr8(a, (u8)v); wr8(a + 1, (u8)(v >> 8)); wr8(a + 2, (u8)(v >> 16));
	}
}
static inline void push24(u32 v) { z.spl = (z.spl - 3) & 0xFFFFFF; wr24(z.spl, v); }
static inline u32 pop24(void) { u32 v = rd24(z.spl); z.spl = (z.spl + 3) & 0xFFFFFF; return v; }

void ez80_run(int cycles);
int ez80_irq(void);
#endif
