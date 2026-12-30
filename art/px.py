import math, colorsys
from PIL import Image, ImageDraw
N=48
B=[[0,8,2,10],[12,4,14,6],[3,11,1,9],[15,7,13,5]]
def rgb(h): return tuple(int(h[i:i+2],16) for i in (0,2,4)) if isinstance(h,str) else h
def mix(a,b,t): a,b=rgb(a),rgb(b); return tuple(round(a[i]+(b[i]-a[i])*t) for i in range(3))
def tone(c,k):
    "k<0 darker and bluer, k>0 lighter and warmer"
    c=rgb(c); return mix(c,'140c2c',-k) if k<0 else mix(c,'fff6d8',k)
class Icon:
    def __init__(s,top,bottom=None,steps=6):
        s.im=Image.new('RGB',(N,N)); s.grad(0,0,N,N,top,bottom or top,steps)
    def grad(s,x,y,w,h,a,b,steps=6):
        for j in range(h):
            for i in range(w):
                if not(0<=x+i<N and 0<=y+j<N): continue
                t=j/max(1,h-1)*steps; k=int(t); k+= (t-k)*16>B[j%4][i%4]+.5
                s.im.putpixel((x+i,y+j),mix(a,b,min(1,k/steps)))
    def glow(s,cx,cy,r,c,power=1.0):
        for y in range(N):
            for x in range(N):
                t=1-math.hypot(x-cx,y-cy)/r
                if t<=0: continue
                t=t*power*5; k=int(t)+((t-int(t))*16>B[y%4][x%4]+.5)
                s.im.putpixel((x,y),mix(s.im.getpixel((x,y)),c,min(1,k/5)))
    def stars(s,n,seed=1,c='ffffff',h=N):
        r=seed*7919+13
        for _ in range(n):
            r=(r*1103515245+12345)&0x7fffffff; x=r>>8&0xffff; r=(r*1103515245+12345)&0x7fffffff; y=r>>8&0xffff
            p=(x%N,y%h); s.im.putpixel(p,mix(s.im.getpixel(p),c,[.4,.7,1][r>>5&1 or (r>>9)%3]))
    def layer(s,out='120c20',shadow=True): return Layer(s,out,shadow)
class Layer:
    def __init__(s,ic,out='120c20',shadow=True):
        s.ic=ic; s.im=Image.new('RGBA',(N,N),(0,0,0,0)); s.d=ImageDraw.Draw(s.im); s.out=out; s.shadow=shadow
    def __enter__(s): return s
    def __exit__(s,*a):
        if a[0]: return
        src=s.im.load(); g=s.ic.im
        on=lambda x,y:0<=x<N and 0<=y<N and src[x,y][3]>0
        if s.shadow:
            for y in range(N):
                for x in range(N):
                    if not on(x,y) and (on(x-2,y-2) or on(x-1,y-2) or on(x-2,y-1)): g.putpixel((x,y),mix(g.getpixel((x,y)),'0a0618',.45))
        if s.out:
            for y in range(N):
                for x in range(N):
                    if not on(x,y) and (on(x-1,y) or on(x+1,y) or on(x,y-1) or on(x,y+1)): g.putpixel((x,y),rgb(s.out))
        g.paste(s.im,(0,0),s.im)
    def r(s,x,y,w,h,c): s.d.rectangle((x,y,x+w-1,y+h-1),fill=rgb(c)); return s
    def p(s,pts,c): s.d.polygon(pts,fill=rgb(c)); return s
    def l(s,pts,c,w=1): s.d.line(pts,fill=rgb(c),width=w); return s
    def e(s,x0,y0,x1,y1,c): s.d.ellipse((x0,y0,x1,y1),fill=rgb(c)); return s
    def ring(s,x0,y0,x1,y1,c,w=1): s.d.ellipse((x0,y0,x1,y1),outline=rgb(c),width=w); return s
    def arc(s,x0,y0,x1,y1,a,b,c,w=1): s.d.arc((x0,y0,x1,y1),a,b,fill=rgb(c),width=w); return s
    def dot(s,c,*ps):
        for x,y in ps:
            if 0<=x<N and 0<=y<N: s.im.putpixel((x,y),rgb(c)+(255,))
        return s
    def box(s,x,y,w,h,c,k=.35):
        s.r(x,y,w,h,c); s.r(x,y,w,1,tone(c,k)); s.r(x,y,1,h,tone(c,k*.8)); s.r(x,y+h-1,w,1,tone(c,-k)); s.r(x+w-1,y,1,h,tone(c,-k*.8)); return s
    def ball(s,cx,cy,r,c,rx=None):
        rx=rx or r
        for y in range(int(cy-r)-1,int(cy+r)+2):
            for x in range(int(cx-rx)-1,int(cx+rx)+2):
                u,v=(x-cx)/rx,(y-cy)/r; q=u*u+v*v
                if q>1.0 or not(0<=x<N and 0<=y<N): continue
                z=math.sqrt(max(0,1-q)); l=-.5*u-.6*v+.62*z; t=(l+.45)*3.6; k=int(t)+((t-int(t))*16>B[y%4][x%4]+.5)
                s.im.putpixel((x,y),tone(c,[-.55,-.35,-.15,0,.22,.45,.7][max(0,min(6,k))])+(255,))
        return s
    def shade(s,k=.35,vert=True):
        "darkens what is drawn so far towards the bottom (or right), with dither"
        px=s.im.load()
        for y in range(N):
            for x in range(N):
                if px[x,y][3]:
                    t=(y if vert else x)/47*k*8; q=int(t)+((t-int(t))*16>B[y%4][x%4]+.5)
                    px[x,y]=tone(px[x,y][:3],-q/8)+(255,)
        return s
F={'0':'757','1':'','2':''}
DIG={'0':["111","101","101","101","111"],'1':["010","110","010","010","111"],'2':["111","001","111","100","111"],'3':["111","001","011","001","111"],'4':["101","101","111","001","001"],'5':["111","100","111","001","111"],'6':["111","100","111","101","111"],'7':["111","001","010","010","010"],'8':["111","101","111","101","111"],'9':["111","101","111","001","111"],'?':["111","001","011","000","010"],'X':["101","101","010","101","101"]}
def digit(L,ch,x,y,c,s=1):
    for j,row in enumerate(DIG[ch]):
        for i,v in enumerate(row):
            if v=='1': L.r(x+i*s,y+j*s,s,s,c)
