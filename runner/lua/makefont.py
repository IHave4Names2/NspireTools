#!/usr/bin/env python3
"""Makes font.h: the letters of the player for Lua games, drawn from the Liberation fonts (SIL Open Font License), with DejaVu for symbols.
Every glyph: width to move on, size and place of the picture, 2 bits for each pixel."""
import os
from PIL import Image, ImageFont, ImageDraw
D="/usr/share/fonts/truetype/"
faces=[("liberation/LiberationSans-Regular.ttf","dejavu/DejaVuSans.ttf"),("liberation/LiberationSans-Bold.ttf","dejavu/DejaVuSans-Bold.ttf"),("liberation/LiberationSerif-Regular.ttf","dejavu/DejaVuSans.ttf")]
sizes=[7,9,10,11,12,16,24]
chars=list(range(32,127))+list(range(0xA0,0x100))+[ord(c) for c in "ŒœŠšŸŽžπθαβγδελμρσφωΔΩΣ∑∫√∞≤≥≠≈−×÷→←↑↓↔▶◀▲▼►◄●○■□★☆♥♦♣♠♪…–—‘’“”•€™∂∈∪∩"]
chars=sorted(set(chars))
from fontTools.ttLib import TTFont
data=bytearray(); index=[]; heights=[]
for f,(a,b) in enumerate(faces):
    has=set(TTFont(D+a).getBestCmap())
    for s in sizes:
        px=round(s*4/3)
        A=ImageFont.truetype(D+a,px); B=ImageFont.truetype(D+b,px)
        up,down=A.getmetrics(); heights.append((up,down))
        for c in chars:
            F=A if c in has else B; t=chr(c)
            w=round(F.getlength(t)); x0,y0,x1,y1=F.getbbox(t,anchor="ls")
            W,H=x1-x0,y1-y0
            if c in(32,0xA0) or W<=0 or H<=0: index.append((len(data),w,0,0,0,0)); continue
            im=Image.new("L",(W,H)); ImageDraw.Draw(im).text((-x0,-y0),t,255,font=F,anchor="ls")
            index.append((len(data),w,W,H,x0,up+y0))
            bits=0;n=0
            for p in im.getdata():
                bits|=(min(3,(p*3+127)//255))<<n; n+=2
                if n==8: data.append(bits); bits=n=0
            if n: data.append(bits)
o=open(os.path.join(os.path.dirname(os.path.abspath(__file__)),"font.h"),"w")
o.write("/* made by makefont.py from Liberation Sans and Serif (SIL Open Font License 1.1) and DejaVu Sans */\n")
o.write("#define NCHARS %d\nstatic const unsigned short font_chars[NCHARS] = {%s};\n"%(len(chars),",".join(map(str,chars))))
o.write("static const unsigned char font_sizes[%d] = {%s};\n"%(len(sizes),",".join(map(str,sizes))))
o.write("static const unsigned char font_metrics[%d][2] = {%s};\n"%(len(heights),",".join("{%d,%d}"%h for h in heights)))
o.write("static const struct { unsigned at; unsigned char step, w, h; signed char x, y; } font_glyphs[%d][NCHARS] = {\n"%len(heights))
for i in range(len(heights)): o.write("{"+",".join("{%d,%d,%d,%d,%d,%d}"%g for g in index[i*len(chars):(i+1)*len(chars)])+"},\n")
o.write("};\nstatic const unsigned char font_bits[%d] = {"%len(data)+",".join(map(str,data))+"};\n"); o.close()
print(len(chars),"characters",len(data),"bytes",heights)
