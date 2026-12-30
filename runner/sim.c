/* Runs a program made by NspireTools on a PC, to test it: the steps of Ndless' loader, the ARM9 instructions a compiler uses, and
   as much of a CX II as the programs touch.   gcc -O2 sim.c -lz -o sim
   sim FOLDER /documents/x.tns [startup] FRAME:shot=file FRAME:+SLOT,ROW,COL FRAME:-SLOT,0,0 FRAME:tp=X,Y ...
   FOLDER stands for the calculator's documents. Pictures are 320x240 in RGB565. */
#include <dirent.h>
#include <sys/stat.h>
#include <unistd.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <zlib.h>
typedef uint32_t u32; typedef int32_t s32; typedef uint8_t u8; typedef uint64_t u64;
#define LOW 0x11300000u
#define BASE 0x11300010u
#define TOP  0x13000000u
#define MAGIC 0x10000100u
static u8 ram[TOP-LOW]; static u32 r[16]; static int N,Z,C,V; static u64 count; static int frames;
static char **ev; static int nev; static int down[64]; static int tpx=-1,tpy=-1; static u32 tload,tctl;
static FILE *fh[16]; static DIR *dh[32]; static const char *fsdir; static int boot; static int rtc=1798500000;
static char *real(const char*p){static char q[4][700];static int k;char*o=q[k=(k+1)&3];if(!strncmp(p,"./",2))p+=2;else if(!strncmp(p,"/documents/",11))p+=11;else{printf("outside: %s\n",p);p="_outside_";}snprintf(o,700,"%s/%s",fsdir,p);return o;}
static u8 last[153600]; static int drawn;
u32 lowsp=~0u;static u32 HEAP,*FL;static void step_events(void);
static void die(const char*m,u32 a){fprintf(stderr,"SIM ERROR %s %08x pc=%08x (image %x) n=%llu\n",m,a,r[15],r[15]-BASE,(unsigned long long)count);exit(3);}
static u8 vram[153600]; static u32 lcd=0xA8000000,lcdc=0x1829;	/* the screen of programs that write to it directly */
static u8*P(u32 a,int n){ if(a>=0xA8000000&&a+n<=0xA8000000+sizeof vram)return vram+(a-0xA8000000); if(a<LOW||a+n>TOP)die("bad address",a); if(a&(n-1))die("unaligned",a); return ram+(a-LOW);}
static void shot(const char*n){FILE*f=fopen(n,"wb");fwrite(last,1,sizeof last,f);fclose(f);}
static u32 hw_r(u32 a){
 static u64 step;
 if((a&~0x1f)==0x900E0000){if(count-step>4000000){if(step&&!drawn)memcpy(last,vram,sizeof last);step=count;step_events();}	/* programs that never wait */
  u32 row=a&0x1f,v=0;for(int k=0;k<64;k++)if(down[k]&&(u32)(down[k]>>16)==row)v|=down[k]&0xffff;return v;}
 if(a==0x90140810)return 0x100; if(a==0x900D0008)return tctl;if(a==0x900D0000)return tload;
 if(a==0x900D0010)return 1;
 if(a==0x900D0004){static u32 ticks;ticks+=24;u32 busy=count/5000;static u32 last_;ticks+=busy-last_;last_=busy;while(tctl==0x82&&(u32)frames<ticks/1092)step_events();return ~ticks;}
 if(a==0x90090000)return rtc+frames/30;
 if(a>>16==0x900C){static u32 t,l;t+=8;if(count/40000!=l){l=count/40000;if(!(l&7))step_events();}return ~(t+frames*550);}	/* the first timer, for SDL */
 if(a==0xC0000010)return lcd; if(a==0xC0000018||a==0xC000001C)return lcdc;
 if(a>>24==0xDC||a>>16==0x900B)return 0;
 die("hw read",a);return 0;}
static void step_events(void){frames++;int more=0;
 for(int i=0;i<nev;i++){int at=atoi(ev[i]);char*c=strchr(ev[i],':')+1;if(at>frames)more=1;if(at!=frames)continue;
  if(!strncmp(c,"shot=",5))shot(c+5);
  else if(!strncmp(c,"tp=",3))sscanf(c+3,"%d,%d",&tpx,&tpy);
  else{int slot,row,col;sscanf(c+1,"%d,%i,%i",&slot,&row,&col);down[slot]=c[0]=='+'?row<<16|col:0;}}
 if(!more){printf("stack %u, ",TOP-0x1000-lowsp);printf("frames %d, %.1f M instructions, %.2f M per frame\n",frames,count/1e6,count/1e6/frames);exit(0);}}
static void hw_w(u32 a,u32 v){ if(a==0x900D0008){if(v==0xE3)step_events();tctl=v;return;} if(a==0x900D0000){tload=v;return;} if(a==0x900D000C||a>>24==0xDC||a>>16==0x900B||a>>16==0x900C)return; if(a==0xC0000010){lcd=a?v:0;return;} if(a==0xC0000018||a==0xC000001C){lcdc=v;return;} die("hw write",a);}
static u32 L32(u32 a){if(a<64)return 0x10;/* the end-of-file mark in a FILE */ if(a>=0x90000000&&a>>27!=21)return hw_r(a);u32 v;memcpy(&v,P(a,4),4);return v;}
static u32 L16(u32 a){ if(a>=0x90000000&&a>>27!=21)return hw_r(a)&0xffff;uint16_t v;memcpy(&v,P(a,2),2);return v;}
static void S32(u32 a,u32 v){ if(a>=0x90000000&&a>>27!=21){hw_w(a,v);return;}memcpy(P(a,4),&v,4);}
static const char*str(u32 a){return (char*)P(a,1);}
static void swi(u32 n){ u32 a=r[0];{extern u32 lowsp;if(r[13]<lowsp)lowsp=r[13];}
 switch(n){
 case 0x200002:r[0]=1;break; case 0x200006:r[0]=2030;break; case 0x200009:r[0]=2;break;
 case 0x20000D:r[0]=MAGIC;break; case 0x20000F:r[0]=1;break;
 case 75: memset(P(r[2],1),0,r[1]-r[0]+1); if(r[0]==4){u8 i[4]={0x0b,0x66,0x07,0xb2};memcpy(P(r[2],1),i,4);} else if(tpx>=0){u8*b=P(r[2],1);b[0]=1;b[2]=tpx>>8;b[3]=tpx;b[4]=tpy>>8;b[5]=tpy;b[10]=1;} r[0]=1;break;
 case 76:r[0]=1;break;
 case 0:{int i=1;while(i<14&&fh[i])i++;if(i>13)die("too many open files",0);fh[i]=fopen(real(str(r[0])),str(r[1]));struct stat t;if(fh[i]&&!fstat(fileno(fh[i]),&t)&&S_ISDIR(t.st_mode)){fclose(fh[i]);fh[i]=0;}r[0]=fh[i]?i:0;break;}
 case 1:{u32 k=r[1]*r[2];r[0]=k?fread(P(a,1),1,k,fh[r[3]])/r[1]:0;break;} case 2:r[0]=fwrite(P(a,1),r[1],r[2],fh[r[3]]);break; case 3:fclose(fh[a]);fh[a]=0;r[0]=0;break;
 case 5:case 50:{static u32 brk;static u32 fl[24];if(!brk)brk=(HEAP+7)&~7u;u32 old=n==50?a:0,want=n==50?r[1]:a;int k=4;while((1u<<k)<want+8)k++;u32 o=0;
  if(old&&(1u<<L32(old-8))>=want+8){r[0]=old;break;}
  if(k<24&&fl[k]){o=fl[k];fl[k]=L32(o);}else if(brk+(1u<<k)<TOP-0x30000){o=brk+8;brk+=1u<<k;}
  if(o){S32(o-8,k);if(old){u32 c0=(1u<<L32(old-8))-8;memcpy(P(o,1),P(old,1),c0<want?c0:want);u32 q=L32(old-8);S32(old,fl[q]);fl[q]=old;}FL=fl;}r[0]=o;break;}
 case 6:{u32 q=L32(a-8);if(q>23)die("free",a);S32(a,FL[q]);FL[q]=a;r[0]=0;break;}
 case 89:r[0]=ftell(fh[a]);break;
 case 33:r[0]=fseek(fh[a],(s32)r[1],r[2]);break;
 case 15:r[0]=mkdir(real(str(a)),0755);break; case 19:r[0]=unlink(real(str(a)));break; case 20:r[0]=rename(real(str(a)),real(str(r[1])));break;
 case 18:{struct stat t;int e=stat(real(str(a)),&t);if(!e){u32 b=r[1];memset(P(b,4),0,36);S32(b+8,S_ISDIR(t.st_mode)?0040755:0100644);S32(b+20,t.st_size);}r[0]=e;break;}
 case 95:{int i=1;while(i<32&&dh[i])i++;if(i>31)die("too many open folders",0);dh[i]=opendir(real(str(a)));r[0]=dh[i]?i:0;break;}
 case 96:{struct dirent*e=readdir(dh[a]);if(!e)r[0]=0;else{strcpy((char*)P(TOP-0x400,1),e->d_name);r[0]=TOP-0x400;}break;}
 case 97:closedir(dh[a]);dh[a]=0;r[0]=0;break;
 case 297:strcpy((char*)P(TOP-0x500,1),"/documents/");r[0]=TOP-0x500;break;
 /* what programs with the Ndless SDK's C library ask for */
 case 0x800047:case 0x800048:case 0x800049:if(!fh[14])fh[14]=fopen("/dev/null","r"),fh[15]=stdout;r[0]=n==0x800047?14:15;break;
 case 61:r[0]=TOP-0x600;break; case 7:memset(P(a,1),r[1],r[2]);break; case 34:strcpy((char*)P(r[1],1),"documents");r[0]=0;break; case 14:r[0]=0;break;
 case 52:r[0]=fgetc(fh[a]);break; case 65:r[0]=0;break; case 22:puts(str(a));break; case 13:break; case 30:case 47:case 48:puts("(a message box)");r[0]=1;break; case 0x20000C:r[0]=1;break;
 case 0x20000E:r[0]=0;break; case 0x80003B:P(TOP-0x580,1)[0]=3;r[0]=TOP-0x580;break;
 case 0x200003:r[0]=boot;break;
 case 0x20000A:printf("exec %s at frame %d\n",str(a),frames);rtc+=600;r[0]=strstr(str(a),"broken")?0xDEAD:0;break;
 default:die("swi",n);}
 r[1]=0xdead0001;r[2]=0xdead0002;r[3]=0xdead0003;r[4]=0xdead0004;r[12]=0xdead000c;r[14]=0xdead000e;}
static int cond(u32 c){switch(c){case 0:return Z;case 1:return !Z;case 2:return C;case 3:return !C;case 4:return N;case 5:return !N;case 6:return V;case 7:return !V;case 8:return C&&!Z;case 9:return !C||Z;case 10:return N==V;case 11:return N!=V;case 12:return !Z&&N==V;case 13:return Z||N!=V;default:return 1;}}
static u32 sh(u32 v,int t,int n,int imm,int*c){
 if(imm&&!n){if(t==1||t==2)n=32;else if(t==3){u32 x=(u32)C<<31|v>>1;*c=v&1;return x;}else return v;}
 if(!n)return v;
 switch(t){case 0:if(n>32){*c=0;return 0;}*c=v>>(32-n)&1;return n==32?0:v<<n;case 1:if(n>32){*c=0;return 0;}*c=v>>(n-1)&1;return n==32?0:v>>n;
 case 2:if(n>=32){*c=v>>31;return (s32)v>>31;}*c=v>>(n-1)&1;return (s32)v>>n;default:n&=31;if(!n){*c=v>>31;return v;}*c=v>>(n-1)&1;return v>>n|v<<(32-n);}}
static void setpc(u32 v){if(v&3)die("thumb/bad pc",v);r[15]=v;}
static void run(void){for(;;){
 u32 pc=r[15]; if(pc==0xFFFFFFF0u){for(int i=0;i<nev;i++)if(!strncmp(ev[i],"end:shot=",9))shot(ev[i]+9);printf("returned %d at frame %d\n",(int)r[0],frames);exit(0);}
 if(pc==MAGIC){drawn=1;memcpy(last,P(r[0],2),153600);r[15]=r[14];continue;}
 u32 op=L32(pc);count++; if(count>20000000000ull)die("too long",0);
 r[15]=pc+4; if(op>>28==15)die("uncond",op); if(!cond(op>>28))continue;
#define RG(n) ((n)==15?pc+8:r[n])
 if((op&0x0ffffff0)==0x012fff10){setpc(RG(op&15));continue;}
 if((op&0x0ffffff0)==0x012fff30){u32 t=RG(op&15);r[14]=pc+4;setpc(t);continue;}
 if((op&0x0fff0ff0)==0x016f0f10){u32 v=r[op&15];r[op>>12&15]=v?__builtin_clz(v):32;continue;}
 if((op&0x0fbf0fff)==0x010f0000){r[op>>12&15]=0x13;continue;}
 if((op&0x0db0f000)==0x0120f000)continue;
 if((op&0x0f0000f0)==0x00000090){ u32 d=op>>16&15,n=op>>12&15,s=op>>8&15,m=op&15;int o=op>>21&7;
  if(o<2){r[d]=r[m]*r[s]+(o?r[n]:0);if(op>>20&1){N=r[d]>>31;Z=!r[d];}}
  else if(o>=4){u64 v=o<6?(u64)r[m]*r[s]:(u64)((int64_t)(s32)r[m]*(s32)r[s]);if(o&1)v+=(u64)r[d]<<32|r[n];r[n]=(u32)v;r[d]=v>>32;if(op>>20&1){N=v>>63;Z=!v;}}
  else die("mul",op);continue;}
 if((op&0x0f900090)==0x01000080){
  int o=op>>21&3;u32 d=op>>16&15,n=op>>12&15,s=op>>8&15,m=op&15;s32 x=(op&32)?(s32)r[m]>>16:(int16_t)r[m],y=(op&64)?(s32)r[s]>>16:(int16_t)r[s];
  if(o==0)r[d]=x*y+r[n];else if(o==3)r[d]=x*y;else if(o==1){int64_t t=(int64_t)(s32)r[m]*y>>16;r[d]=(u32)t+((op&32)?0:r[n]);}else die("smlal",op);continue;}
 if((op&0x0e000090)==0x00000090){ u32 n=op>>16&15,d=op>>12&15,off=(op>>22&1)?((op>>4&0xf0)|(op&15)):r[op&15],b=RG(n),a;int h=op>>5&3,l=op>>20&1,p=op>>24&1;
  if(!(op>>23&1))off=-off;a=p?b+off:b;
  if(!l&&h>=2){ if(d&1||a&7)die("ldrd",a); if(h==2){u32 x=L32(a),y=L32(a+4);if(!p)r[n]=b+off;else if(op>>21&1)r[n]=a;r[d]=x;r[d+1]=y;continue;}S32(a,r[d]);S32(a+4,r[d+1]);}
  else if(l){u32 v=h==1?L16(a):h==2?(u32)(int8_t)*P(a,1):(u32)(int16_t)L16(a);if(!p)r[n]=b+off;else if(op>>21&1)r[n]=a;r[d]=v;continue;}
  else {uint16_t v=r[d];memcpy(P(a,2),&v,2);}
  if(!p)r[n]=b+off;else if(op>>21&1)r[n]=a;continue;}
 switch(op>>25&7){
 case 0:case 1:{int c=C;u32 b;if(op>>25&1){int k=(op>>8&15)*2;b=op&255;if(k){b=b>>k|b<<(32-k);c=b>>31;}}
  else if(op&16){u32 m=op&15;b=sh(m==15?pc+12:r[m],op>>5&3,r[op>>8&15]&255,0,&c);}else b=sh(RG(op&15),op>>5&3,op>>7&31,1,&c);
  u32 a=RG(op>>16&15),x=0;int s=op>>20&1,o=op>>21&15,d=op>>12&15,w=1,ar=0;u64 t;
  if(!s&&o>=8&&o<=11)die("misc",op);
#define ADD(p,q,ci) do{u32 p_=(p),q_=(q);t=(u64)p_+q_+(ci);x=(u32)t;if(s){C=t>>32;V=(~(p_^q_)&(p_^x))>>31;}ar=1;}while(0)
  int ci=C;
  switch(o){case 0:x=a&b;break;case 1:x=a^b;break;case 2:ADD(a,~b,1);break;case 3:ADD(b,~a,1);break;case 4:ADD(a,b,0);break;case 5:ADD(a,b,ci);break;case 6:ADD(a,~b,ci);break;case 7:ADD(b,~a,ci);break;
  case 8:x=a&b;w=0;break;case 9:x=a^b;w=0;break;case 10:ADD(a,~b,1);w=0;break;case 11:ADD(a,b,0);w=0;break;case 12:x=a|b;break;case 13:x=b;break;case 14:x=a&~b;break;default:x=~b;}
  if(s){N=x>>31;Z=!x;if(!ar)C=c;}
  if(w){if(d==15)setpc(x);else r[d]=x;}break;}
 case 2:case 3:{int c=C;u32 off=op>>25&1?sh(r[op&15],op>>5&3,op>>7&31,1,&c):op&4095,n=op>>16&15,d=op>>12&15,b=RG(n),a;if(!(op>>23&1))off=-off;int p=op>>24&1,by=op>>22&1;a=p?b+off:b;
  u32 v=RG(d);if(op>>20&1)v=by?(a>=0x90000000&&a>>27!=21?hw_r(a)&255:*P(a,1)):L32(a);else if(by)*P(a,1)=v;else S32(a,v);
  if(!p)r[n]=b+off;else if(op>>21&1)r[n]=a;
  if(op>>20&1){if(d==15)setpc(v);else r[d]=v;}break;}
 case 4:{u32 n=op>>16&15,b=r[n],k=__builtin_popcount(op&65535),a;int up=op>>23&1,p=op>>24&1;a=up?b+(p?4:0):b-4*k+(p?0:4);u32 nb=up?b+4*k:b-4*k;int l=op>>20&1;
  if(!l)for(int i=0;i<16;i++)if(op>>i&1){S32(a,RG(i));a+=4;}
  if(op>>21&1)r[n]=nb;
  if(l)for(int i=0;i<16;i++)if(op>>i&1){u32 v=L32(a);a+=4;if(i==15)setpc(v);else r[i]=v;}break;}
 case 5:{s32 o=(s32)(op<<8)>>6;if(op>>24&1)r[14]=pc+4;r[15]=pc+8+o;break;}
 case 7:if(op>>24&1){swi(op&0xffffff);break;}
  if((op&0x0f000010)==0x0e000010){if((op&0x0fff0fff)==0x0e070f90){if(!drawn)memcpy(last,vram,sizeof last);step_events();}else if((op>>12&15)==15)Z=1;break;}
 default:die("opcode",op);
}}}
int main(int c,char**v){fsdir=v[1];int arg=3;if(c>3&&!strcmp(v[3],"startup")){boot=1;arg=4;}FILE*f=fopen(real(v[2]),"rb");if(!f){puts("no such file");return 2;}static u8 b[1<<20];int n=fread(b,1,sizeof b,f);u32*h=(u32*)b;
 if(h[0]!=0x6e68655a||h[1]!=1||h[2]>h[6]||h[2]>(u32)n){puts("bad header");return 2;}
 u32 pos=32+4*h[3]+4*h[4]+h[5],mem=h[6]-pos;u32*rel=h+8;uLongf dl=mem;
 if((rel[0]&255)!=3||rel[0]>>8){puts("not compressed");return 2;}
 memset(ram,0xEE,sizeof ram);
 if(uncompress(ram+(BASE-LOW),&dl,b+pos,h[2]-pos)!=Z_OK){puts("inflate");return 2;}
 memset(ram+(BASE-LOW)+dl,0,mem-dl);HEAP=BASE+mem;
 for(u32 i=1;i<h[3];i++){u32 o=rel[i]>>8,k=rel[i]&255,v;if(o>=mem||k>4||k==3){puts("reloc");return 2;}if(k==4)continue;u8*p=ram+(BASE-LOW)+o;
  if(k==1){for(;memcpy(&v,p,4),v!=~0u;p+=4){v+=BASE;memcpy(p,&v,4);}continue;}
  memcpy(&v,p,4);v=k==2?0:v+BASE;memcpy(p,&v,4);}
 u32*fl=rel+h[3];for(u32 i=0;i<h[4];i++)if((fl[i]&255)==8)printf("name %s, %u bytes of memory\n",b+32+4*h[3]+4*h[4]+(fl[i]>>8),mem);
 ev=v+arg;nev=c-arg; strcpy((char*)P(TOP-0x800,1),v[2]);S32(TOP-0x900,TOP-0x800);S32(TOP-0x8fc,0);
 for(int i=0;i<13;i++)r[i]=0xbad00000+i; r[0]=1;r[1]=TOP-0x900;r[13]=TOP-0x1000;/* 128 KB, as Ndless gives */r[14]=0xFFFFFFF0u;r[15]=BASE+h[7];run();}
