from px import *
A={}
def icon(name,*bg,**k):
    def w(f):
        def go():
            i=Icon(*bg,**k); f(i); return i.im
        A[name]=go; return f
    return w
def cloud(L,x,y,c='ffffff',s=1):
    L.e(x,y+3*s,x+8*s,y+9*s,c).e(x+4*s,y,x+13*s,y+9*s,c).e(x+10*s,y+3*s,x+18*s,y+9*s,c)
def gem(L,x,y,c,r=4):
    L.p([(x,y-r),(x+r,y),(x,y+r),(x-r,y)],c); L.p([(x,y-r),(x-r,y),(x,y)],tone(c,.45)); L.p([(x,y+r),(x+r,y),(x,y)],tone(c,-.3))
def coin(L,x,y,r=4): L.ball(x,y,r,'f0b020'); L.r(int(x)-0,int(y)-r//2,1,r,'fff0a0')
def spark(i,x,y,c='ffffff',r=2):
    for k in range(-r,r+1):
        for p in((x+k,y),(x,y+k)):
            if 0<=p[0]<48 and 0<=p[1]<48: i.im.putpixel(p,mix(i.im.getpixel(p),c,1-abs(k)/(r+1.5)))
def banana(L,x,y,r,a,c):
    "a crescent hanging from its stem at x,y"
    t=math.radians(a); cx,cy=x+r*math.cos(t),y+r*math.sin(t)
    ix,iy=cx+r*.62*math.cos(t+.9),cy+r*.62*math.sin(t+.9)
    for b in range(48):
        for q in range(48):
            d=math.hypot(q-cx,b-cy); e=math.hypot(q-ix,b-iy)
            if d<=r and e>r*.86: L.dot(tone(c,.35) if e<r*1.0 else (tone(c,-.25) if d>r-1.1 else c),(q,b))
def bunch(L,x,y,r):
    for a,c in((20,'d8a020'),(48,'f0c030'),(78,'ffdc48')): banana(L,x,y,r,a,c)
    L.r(x-2,y-3,4,5,'6a5020'); L.r(x-2,y-3,4,1,'a08038')
def flame(L,x,y,w,h):
    for k,c in((1,'e0381c'),(.7,'ff8c1c'),(.4,'ffe25a')):
        ww,hh=w*k,h*k; L.p([(x-ww/2,y-hh*.3),(x-ww/4,y-hh*.55),(x-ww*.1,y-hh),(x+ww*.15,y-hh*.6),(x+ww*.35,y-hh*.75),(x+ww/2,y-hh*.3),(x+ww*.3,y),(x-ww*.3,y)],c)
def tree(L,x,y,h,c='2f8f4a'):
    L.r(x-1,y-4,3,4,'6b4226')
    for k in range(3): L.p([(x-7+k*2,y-4-k*h//4),(x+7-k*2,y-4-k*h//4),(x,y-4-k*h//4-h//2)],tone(c,k*.15))
def window(L,x,y,c='ffd860'): L.r(x,y,2,2,c)
def pawn(L,x,y,c,s=1):
    L.p([(x-3*s,y+7*s),(x+3*s,y+7*s),(x+s,y),(x-s,y)],tone(c,-.1)); L.box(int(x-4*s),int(y+7*s),int(8*s+1),max(2,int(2*s)),c); L.ball(x,y-1*s,3.4*s,c)
def ground(i,y,a,b): i.grad(0,y,48,48-y,a,b,4)

@icon('gpsp_libretro','6a4fc0','2a1f66')
def _(i):
    i.glow(24,22,26,'a890ff',.8)
    with i.layer() as L:
        L.e(2,11,18,36,'28b0a8').e(29,11,45,36,'28b0a8').r(10,11,28,26,'28b0a8').shade(.45); L.r(9,12,29,1,'8cf0e0')
        L.box(13,14,22,19,'18323c'); L.r(15,16,18,15,'9ad06a'); L.r(15,26,18,5,'4c9a48'); L.p([(18,26),(22,20),(26,26)],'2f6f50'); L.r(28,18,3,3,'f8f8c0')
        L.r(5,20,2,7,'10303a').r(3,22,6,3,'10303a'); L.ball(41,20,2.5,'f06078'); L.ball(38,26,2.5,'f0c040')
        L.r(21,35,3,1,'10303a').r(26,35,3,1,'10303a')
@icon('n84','2f7fb8','123a62')
def _(i):
    with i.layer() as L:
        L.r(12,3,24,42,'3c4452').r(11,5,26,38,'3c4452').shade(.4); L.r(13,3,22,1,'8a96aa')
        L.box(14,7,20,15,'c8dcb8',.2)
        for x in range(15,33): L.dot('5a7a5a',(x,14))
        for y in range(8,21): L.dot('5a7a5a',(24,y))
        for x in range(15,33):
            y=round(14-5*math.sin((x-24)*.45)); L.dot('d02850',(x,y),(x,min(20,y+1)))
        for r in range(4):
            for q in range(4): L.box(14+q*5+(q>1),25+r*4,4,3,['4a90e0','7ad060','e8eaf0','e8eaf0'][r] if q<3 else 'f0a030',.25)
@icon('colors','f4efe2','d2c4a8')
def _(i):
    with i.layer() as L:
        L.e(4,8,43,42,'c08850'); L.e(5,9,42,39,'dca468'); L.e(26,29,34,36,'a87040')
        for x,y,c in((13,18,'e83848'),(22,13,'f8a020'),(32,14,'f8e040'),(37,22,'40c060'),(11,27,'9048d8'),(18,34,'3080f0')): L.ball(x,y,3.6,c)
    with i.layer() as L:
        L.l([(24,28),(40,44)],'7a4a28',3); L.l([(24,27),(39,42)],'b87840'); L.l([(20,24),(24,28)],'c0c8d0',4); L.p([(14,18),(21,21),(18,25)],'30b8c8')
@icon('Chess','3a5a78','182c44')
def _(i):
    for y in range(4):
        for x in range(8):
            if (x+y)%2: i.grad(x*6,32+y*4,6,4,'e8d8b0','c8b080',2)
            else: i.grad(x*6,32+y*4,6,4,'70482c','50301c',2)
    i.glow(24,18,22,'8cc0e8',.8)
    with i.layer() as L:
        L.p([(17,34),(19,27),(16,24),(12,25),(10,21),(17,12),(18,6),(22,9),(29,11),(34,19),(33,34)],'f0e8d8').shade(.35)
        L.p([(29,11),(34,19),(33,34),(29,34),(30,20)],'b0a090'); L.r(18,16,2,2,'20182c'); L.dot('20182c',(12,22)); L.l([(23,14),(26,20),(26,27)],'cfc4b0')
        L.box(14,34,23,4,'e8dcc4'); L.box(11,38,29,5,'d8c8a8')
@icon('Doodle Jump','58c4f0','c8f0f8')
def _(i):
    with i.layer(None,False) as L: cloud(L,2,7); cloud(L,28,14,'f0faff')
    with i.layer() as L:
        L.box(4,40,18,5,'e07838'); L.box(27,31,17,5,'8858d8')
        for k in range(4): L.l([(9+(k%2)*6,40-k*3),(15-(k%2)*6,37-k*3)],'c0c8d8',2)
        L.box(7,26,11,3,'f04860')
    for k,(x,y) in enumerate(((16,23),(20,17),(26,12),(32,11))):
        i.im.putpixel((x,y),rgb('ffffff')); i.im.putpixel((x+1,y),rgb('ffffff'))
    with i.layer() as L:
        s=[]
        for k in range(10):
            r=7 if k%2==0 else 3; a=-math.pi/2+k*math.pi/5; s.append((36+r*math.cos(a),18+r*math.sin(a)))
        L.p(s,'ffd030').p([s[0],s[1],(36,18),s[9]],'fff090')
@icon('Suika Game','ffe0b0','f0a870')
def _(i):
    with i.layer() as L:
        L.e(3,5,43,45,'1f7a3c'); L.e(5,7,41,43,'70c858'); L.e(6,8,40,42,'e8f4c0'); L.e(8,10,38,40,'f04858')
        L.p([(0,0),(47,0),(47,20),(0,20)],'000000'); 
        px=L.im.load()
        for y in range(21):
            for x in range(48): px[x,y]=(0,0,0,0)
        L.r(4,21,39,1,'2f9a4c').r(8,21,31,1,'ff9088')
        for x,y in((14,26),(20,30),(26,26),(32,29),(23,35),(16,33),(30,34)): L.r(x,y,1,2,'2a1420')
    with i.layer() as L:
        L.ball(12,13,5.5,'e83040'); L.l([(12,8),(14,4)],'50702c'); L.ball(27,11,7,'f89828'); L.dot('b86010',(25,8),(29,13),(24,13)); L.p([(27,4),(32,2),(30,6)],'48a840'); L.ball(39,15,4,'8848c8')
@icon('Temple Run','f8b860','a04838')
def _(i):
    i.glow(24,10,26,'fff0b0',.9)
    with i.layer() as L:
        L.p([(2,46),(8,16),(40,16),(46,46)],'b89868')
        for k in range(5): L.r(6-k*0,18+k*6,36,1,'8a6c48')
        for k in range(6): L.r(8+(k*7)%32,18+(k%5)*6,1,6,'8a6c48')
        L.r(6,12,36,5,'d8bc88').r(10,7,28,5,'c8a870').r(16,3,16,4,'d8bc88').shade(.35)
        for x in(12,20,28): L.box(x,8,6,3,'3aa890')
        L.p([(16,46),(17,26),(20,22),(28,22),(31,26),(32,46)],'241428'); L.p([(20,46),(22,34),(26,34),(28,46)],'f0a838')
        L.r(8,26,4,3,'6a4a30').r(36,26,4,3,'6a4a30')
    with i.layer() as L: flame(L,10,26,8,11); flame(L,38,26,8,11)
@icon('Tomb of the Mask','2a1050','0c0424')
def _(i):
    for y in range(0,48,8):
        for x in range(0,48,8):
            if (x*3+y*5)//8%4 in(0,1) : 
                with i.layer(None,False) as L: L.box(x,y,8,8,'4a2888')
    i.glow(24,24,22,'20c8c0',.75)
    with i.layer() as L:
        L.p([(11,8),(17,5),(31,5),(37,8),(38,24),(33,37),(24,44),(15,37),(10,24)],'2a9a88').shade(.4)
        L.p([(20,5),(28,5),(26,17),(22,17)],'e86838'); L.r(23,9,2,6,'ffd050')
        L.p([(13,18),(22,20),(21,25),(14,24)],'10182c').p([(35,18),(26,20),(27,25),(34,24)],'10182c'); L.r(17,21,2,2,'ffe060').r(29,21,2,2,'ffe060')
        L.p([(24,20),(27,30),(21,30)],'70d8c0'); L.box(17,33,14,5,'10182c')
        for x in(18,21,24,27): L.r(x,33,2,3,'f4ecd0')
        for x,y in((13,28),(14,31),(35,28),(34,31)): L.r(x-1,y,2,2,'f0c040')
@icon('Tower Blocks','78c8f0','e8f4f0')
def _(i):
    with i.layer(None,False) as L: cloud(L,-4,20); cloud(L,34,26)
    with i.layer() as L:
        for k,(x,c) in enumerate(((14,'e86850'),(16,'f0a840'),(13,'50a8d8'))):
            y=38-k*9; L.box(x,y,20,9,c); [L.box(x+3+q*6,y+2,4,5,'fff0b0',.2) for q in range(3)]
        L.r(24,0,1,6,'404858'); L.arc(21,4,27,9,270,180,'505868',2)
    with i.layer() as L:
        L.l([(24,8),(16,12)],'606878'); L.l([(24,8),(33,12)],'606878'); L.box(14,11,20,8,'78c060'); [L.box(17+q*6,13,4,4,'fff0b0',.2) for q in range(3)]
@icon('2 Players','3060c0','c03848',steps=1)
def _(i):
    for y in range(48):
        for x in range(48): i.im.putpixel((x,y),mix(*(('4888f0','1c3c98') if x+y<48 else ('f06060','90203c')),(y//8)/6))
    with i.layer(None,False) as L: L.l([(47,0),(0,47)],'ffffff',2)
    for x,y,c in((13,12,'60b0ff'),(34,31,'ff8080')):
        with i.layer() as L:
            L.box(x-8,y+6,17,7,'303848'); L.r(x-1,y-3,3,9,'a8b0c0'); L.ball(x,y-5,5,c); L.r(x+4,y+5,3,2,'ffe050')
@icon('Undertale','181030','382050')
def _(i):
    with i.layer(None,False) as L: L.p([(16,0),(30,0),(38,40),(8,40)],'6a60a0'); L.p([(19,0),(27,0),(33,40),(14,40)],'a8a0d8')
    with i.layer() as L:
        L.p([(0,0),(15,0),(11,12),(13,22),(7,34),(0,38)],'483868').p([(47,0),(32,0),(37,14),(34,24),(41,36),(47,36)],'483868').shade(.4)
    with i.layer() as L:
        for k in range(4): L.box(12-k*3,35+k*3,24+k*6,4,['b0a8d0','8c84b4','6c6498','50487c'][k])
    with i.layer() as L:
        for x in(13,31): L.box(x,18,5,17,'c8c0e0'); L.box(x-1,16,7,3,'e0d8f4'); L.r(x+2,20,1,14,'908ab8')
        L.p([(11,16),(24,8),(37,16)],'b0a8d0'); L.p([(17,15),(24,11),(31,15)],'685c98')
@icon('UNO','287858','0c3c34')
def _(i):
    i.glow(24,26,26,'60c890',.7)
    for k,(a,c) in enumerate(((-32,'f08030'),(-11,'20a8b8'),(11,'9050d0'),(32,'f05890'))):
        t=math.radians(a); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(24+x*ca-y*sa,50+x*sa+y*ca)
        with i.layer() as L:
            L.p([R(-9,-46),R(9,-46),R(9,-18),R(-9,-18)],'fffaf0'); L.p([R(-7,-44),R(7,-44),R(7,-18),R(-7,-18)],c)
            L.p([R(0,-40),R(5,-34),R(0,-28),R(-5,-34)],'fffaf0'); L.p([R(-6,-43),R(-3,-43),R(-3,-40),R(-6,-40)],tone(c,.5))
@icon('Ultimate Tic-Tac-Toe','24305c','101632')
def _(i):
    with i.layer(None,False) as L:
        for a in range(3):
            for b in range(3):
                x,y=2+a*15,2+b*15; L.r(x,y,14,14,'34447c')
                for k in(4,9): L.r(x+k,y+1,1,12,'7088d0').r(x+1,y+k,12,1,'7088d0')
        for a,b,cs in((1,0,'XO..X...O'),(0,1,'.O..X.X..'),(2,1,'X.O.O...X'),(1,2,'O...X..XO'),(0,2,'..X.O.X..')):
            for k,q in enumerate(cs):
                x,y=2+a*15+1+k%3*5,2+b*15+1+k//3*5
                if q=='X': L.dot('ff6878',(x,y),(x+1,y+1),(x+2,y+2),(x+2,y),(x,y+2))
                if q=='O': L.dot('60e0d0',(x+1,y),(x,y+1),(x+2,y+1),(x+1,y+2))
    with i.layer() as L:
        for a,b in((0,0),(2,2)): x,y=2+a*15,2+b*15; L.l([(x+2,y+2),(x+11,y+11)],'ff4860',3).l([(x+11,y+2),(x+2,y+11)],'ff4860',3)
        for a,b in((1,1),(2,0)): x,y=2+a*15,2+b*15; L.ring(x+1,y+1,x+12,y+12,'30d8c0',3)
@icon('Among Us','101838','283060')
def _(i):
    i.stars(40,3)
    with i.layer() as L: L.ball(38,10,6,'c87850'); L.l([(28,14),(47,6)],'f0c890',1)
    with i.layer() as L:
        L.e(4,16,40,38,'a8b4c8'); L.r(20,17,20,21,'a8b4c8'); L.p([(8,20),(16,8),(24,17)],'7888a8').p([(8,34),(16,45),(24,37)],'7888a8'); L.box(38,20,5,14,'586480').shade(.4)
        L.e(8,21,20,31,'2c4868').e(9,22,18,28,'70d0f0'); L.r(11,23,3,1,'ffffff')
        for x in(24,30): L.r(x,24,4,5,'ffe070'); L.r(x,24,4,1,'fff8d0')
        L.r(22,32,14,1,'e04850')
    with i.layer(None,False) as L: L.p([(43,22),(47,25),(47,29),(43,32)],'60c8ff'); L.p([(43,25),(46,27),(43,29)],'ffffff')
@icon('Angry Birds','68c0e8','d8f0e0')
def _(i):
    ground(i,37,'78b848','3c7c34')
    with i.layer() as L: # a catapult and what it is aimed at
        L.box(32,17,4,21,'c89050'); L.box(41,17,4,21,'c89050'); L.box(30,13,17,4,'d8a868'); L.box(30,26,17,3,'a8b0b8'); L.p([(32,13),(38,5),(45,13)],'e05848')
    with i.layer() as L:
        L.l([(4,38),(14,28)],'8a5a30',3).l([(22,38),(13,28)],'8a5a30',3); L.r(3,36,21,3,'a87040'); L.l([(13,30),(5,14)],'c08850',3); L.ball(7,39,4,'70482c'); L.ball(20,39,4,'70482c'); L.dot('e8c890',(7,39),(20,39)); L.e(1,10,8,15,'6a4424')
    for x,y in((10,8),(14,5),(18,4),(22,5)): i.im.putpixel((x,y),rgb('ffffff'))
    with i.layer() as L: L.ball(27,9,3.6,'808890')
@icon('Bad Time Simulator','20204c','60286c')
def _(i):
    i.glow(24,24,26,'c050a0',.7)
    with i.layer() as L:
        L.ball(13,9,5,'d8a030').ball(35,9,5,'d8a030'); L.l([(12,40),(8,45)],'b88020',3).l([(36,40),(40,45)],'b88020',3); L.box(21,3,6,4,'b88020')
        L.ball(24,26,18,'e0a838'); L.e(9,11,39,41,'f8f4e8')
        for k in range(12):
            a=k*math.pi/6; L.r(int(24+13*math.cos(a)-.5),int(26+13*math.sin(a)-.5),2 if k%3==0 else 1,2 if k%3==0 else 1,'403050')
        L.l([(24,26),(24,16)],'301838',2).l([(24,26),(31,30)],'d02848',2)
        L.l([(38,17),(33,21),(35,25),(29,27),(31,34),(27,40)],'301838')
@icon('Balatro','286048','0c2c2c')
def _(i):
    i.glow(24,22,26,'50a078',.7)
    def card(cx,cy,a,su,c):
        t=math.radians(a); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(cx+x*ca-y*sa,cy+x*sa+y*ca)
        with i.layer() as L:
            L.p([R(-9,-13),R(9,-13),R(9,13),R(-9,13)],'fbf6e8'); x,y=R(0,0)
            if su=='h': L.ball(x-2.5,y-2,3,c).ball(x+2.5,y-2,3,c); L.p([(x-5.5,y-1),(x+5.5,y-1),(x,y+7)],c)
            if su=='s': L.p([(x-6,y+2),(x+6,y+2),(x,y-7)],c); L.ball(x-3,y+2,3,c).ball(x+3,y+2,3,c); L.p([(x,y+2),(x+2,y+8),(x-2,y+8)],c)
            if su=='d': gem(L,int(x),int(y),c,6)
            q=R(-6,-10); L.r(int(q[0]),int(q[1]),2,3,c)
    card(13,22,-18,'d','e04060'); card(35,22,18,'h','d82848'); card(24,19,0,'s','281c40')
    with i.layer() as L:
        for x,y,c in((14,40,'3068d8'),(24,42,'e03848'),(34,40,'f0a020')):
            L.ball(x,y,5.5,c); L.ring(x-3,y-3,x+3,y+3,'fff4e0'); L.dot('fff4e0',(x-5,y),(x+5,y),(x,y-5),(x,y+5))
@icon('Block Blast','383070','1c1444')
def _(i):
    with i.layer(None,False) as L:
        for y in range(6):
            for x in range(6): L.r(x*8,y*8,7,7,'4a4090' if (x+y)%2 else '443888')
    M=["....OO","....O.","GG..O.","G.....","PPBBYY","RRRYBB"]; C=dict(O='f88830',G='48c860',P='b050f0',B='3090f8',Y='f8d030',R='f04858')
    for y,row in enumerate(M):
        for x,q in enumerate(row):
            if q in C:
                with i.layer('1c1040',False) as L: L.box(x*8,y*8,8,8,C[q],.5); L.r(x*8+2,y*8+2,4,4,tone(C[q],.18))
    i.glow(24,36,15,'ffffff',1.1)
    for x,y in((8,28),(17,24),(30,23),(39,28),(12,45),(36,45),(24,20)): spark(i,x,y,'ffe880',3)
@icon('Block Breaker','141c40','2c1848')
def _(i):
    i.stars(18,9)
    for y,c in enumerate(('f04860','f89030','f8d840','48c868')):
        for x in range(5):
            if (x,y) in((3,3),(2,3),(3,2)): continue
            with i.layer('0c0c24',False) as L: L.box(1+x*9+(x>4),3+y*6,9,5,c,.45)
    for k in range(5): i.im.putpixel((22+k*2,38-k*3),mix('60d8ff','141c40',.7-k*.12)); i.im.putpixel((23+k*2,38-k*3),mix('60d8ff','141c40',.7-k*.12))
    with i.layer() as L: L.ball(32,24,3.5,'c8f0ff')
    with i.layer() as L: L.box(11,40,22,5,'50a8f0'); L.box(11,40,5,5,'f05070'); L.box(28,40,5,5,'f05070')
@icon('Buckshot Roulette','203828','080c10')
def _(i):
    i.glow(24,2,34,'78c878',.7)
    i.grad(0,30,48,18,'35614a','142c26',5)
    with i.layer(None,False) as L: L.r(0,30,48,1,'68a880'); L.l([(24,31),(24,47)],'1c4034')
    for k,(x,y,c) in enumerate(((5,13,'d83038'),(14,13,'7088a0'),(23,13,'d83038'),(32,13,'d83038'),(41-1,13,'7088a0'))):
        with i.layer() as L:
            x=3+k*9; L.r(x,y,6,14,c).r(x+1,y,1,14,tone(c,.45)).r(x+5,y,1,14,tone(c,-.35)); L.r(x,y-1,6,1,tone(c,-.4)); L.box(x-1+1,y+14,6,8,'e0b048',.35); L.r(x,y+21,6,1,'8a6420')
    with i.layer() as L: L.box(14,40,20,4,'c8ccd0'); L.r(17,41,14,1,'50585c')
@icon('Cat Ninja','e05848','401830')
def _(i):
    with i.layer(None,False) as L: L.ball(24,20,17,'ffd080')
    ground(i,40,'2c1830','180c20')
    with i.layer() as L: # a throwing star and a paw
        for a in range(4):
            t=a*math.pi/2+.35; P=lambda r,q:(33+r*math.cos(t+q),14+r*math.sin(t+q)); L.p([P(12,0),P(4,.8),(33,14),P(4,-.8)],'c8d0dc' if a%2 else '98a4b8')
        L.e(31,12,35,16,'303848')
    with i.layer() as L:
        L.ball(17,33,9,'3c3850',10); L.ball(6,24,4,'3c3850').ball(13,18,4.4,'3c3850').ball(22,19,4.4,'3c3850').ball(28,26,4,'3c3850')
        L.ball(17,34,5.5,'f090a0',6.5); [L.ball(x,y,2.2,'f090a0') for x,y in((6,25),(13,19),(22,20),(28,27))]
@icon('Celeste','20285c','8868b0')
def _(i):
    i.stars(26,5,h=24)
    with i.layer(None,False) as L: L.ball(9,9,4.5,'fff0d0')
    with i.layer(None,False) as L: L.p([(0,40),(12,24),(22,38),(34,26),(47,40),(47,47),(0,47)],'60609c')
    with i.layer() as L:
        L.p([(4,47),(16,27),(20,24),(27,9),(33,20),(36,24),(46,47)],'4a6ca8'); L.p([(27,9),(33,20),(36,24),(46,47),(30,47),(26,30),(29,20)],'304880')
        L.p([(27,9),(33,20),(30,19),(28,23),(25,20),(22,24),(20,24)],'f4f8ff'); L.p([(27,9),(33,20),(30,19),(29,16)],'b8cce8')
        L.p([(13,32),(16,27),(18,29),(17,34),(15,31)],'e0ecff')
        L.r(27,2,1,8,'e8e0d0'); L.p([(28,2),(35,4),(28,7)],'f0485c')
    for x,y in((5,20),(12,16),(39,12),(42,24),(20,13),(8,33),(37,34),(24,40),(14,42)): i.im.putpixel((x,y),rgb('ffffff'))
@icon('Champion Island','f8a878','f8e0a0')
def _(i):
    with i.layer(None,False) as L: L.ball(24,20,11,'f86050')
    i.grad(0,31,48,17,'3890c0','1c4c88',5)
    with i.layer(None,False) as L: [L.r(x,y,w,1,'a0e0f0') for x,y,w in((2,35,6),(38,34,7),(6,43,9),(33,42,8),(40,46,6))]
    with i.layer() as L: L.e(8,31,40,43,'58a850').e(10,30,38,39,'80cc60')
    with i.layer() as L:
        L.box(14,16,4,20,'c83838').box(30,16,4,20,'c83838'); L.box(12,20,24,3,'c83838'); L.p([(7,10),(12,12),(36,12),(41,10),(39,16),(9,16)],'e04840'); L.l([(7,9),(12,11),(36,11),(41,9)],'382838',2)
    with i.layer() as L: L.p([(20,25),(28,25),(27,31),(25,33),(23,33),(21,31)],'f8c830'); L.r(23,33,2,2,'c89020'); L.r(21,35,6,2,'e0a828'); L.r(22,26,1,4,'fff4b0')
@icon('circloO','f8f0e0','e0d0c0')
def _(i):
    with i.layer(None,False) as L: L.ball(24,24,21,'3888c8')
    with i.layer(None,False) as L: L.ring(3,3,45,45,'184878',2); L.e(9,9,39,39,'c8e8f8'); L.ring(9,9,39,39,'184878',2)
    with i.layer() as L: L.box(11,28,13,3,'184878',.3); L.p([(36,18),(30,20),(35,24)],'184878')
    with i.layer() as L: L.ball(18,23,4.5,'f08038')
    with i.layer() as L: L.ball(30,33,3,'50c870')
    for x,y in((23,18),(27,17),(31,20)): i.im.putpixel((x,y),rgb('f08038'))
@icon('Clash Royale','5090e0','203c88')
def _(i):
    for k in range(12):
        a=k*math.pi/6
        with i.layer(None,False) as L:
            if k%2: L.p([(24,22),(24+50*math.cos(a),22+50*math.sin(a)),(24+50*math.cos(a+.52),22+50*math.sin(a+.52))],'70a8f0')
    ground(i,40,'60a848','306830')
    with i.layer() as L:
        for s in(1,-1): L.l([(24-s*19,40),(24+s*17,8)],'d0dae8',3); L.l([(24-s*19,40),(24-s*15,34)],'8a5a30',3); L.l([(24-s*18,31),(24-s*11,36)],'f0c040',2)
    with i.layer() as L:
        L.r(14,20,20,24,'c0b8b0').shade(.45); [L.r(x,y,4,1,'8c8488') for x,y in((16,27),(28,24),(27,32),(15,36),(29,39))]
        [L.box(12+k*8,12,6,8,'d8d0c4') for k in range(3)]; L.box(12,18,22+2,4,'d8d0c4'); L.p([(19,44),(19,34),(24,29),(29,34),(29,44)],'483028'); L.r(23,32,1,12,'70503c')
        L.p([(20,22),(28,22),(28,28),(24,26),(20,28)],'e04858')
@icon('Connect Four','f0c890','c88858')
def _(i):
    with i.layer() as L:
        L.r(3,8,42,34,'209890').shade(.35); L.r(3,8,42,1,'90f0e0'); L.box(1,6,4,40,'187870'); L.box(43,6,4,40,'187870')
        M=["......","......","..Y.R.","Y.RYRR".replace('R','R'),]
        M=[".....",".....","..Y..",".YRY.","RRYRY"][1:]
        for y in range(4):
            for x in range(5):
                q=M[y][x]; cx,cy=9.5+x*7.2,14+y*7.6; c={'.':'e0b478','Y':'5048c8','R':'e8489c'}[q]; x0,y0=int(cx)-2,int(cy)-2; L.r(x0+1,y0,4,6,c).r(x0,y0+1,6,4,c); q!='.' and L.r(x0+1,y0+1,2,1,tone(c,.6)); q=='.' and L.r(x0+1,y0,4,1,'a87840')
    with i.layer() as L: L.ball(24,4,3.6,'e050a0')
@icon('Cookie Clicker','4870a8','1c2c58')
def _(i):
    i.glow(22,22,27,'c0e0ff',.8)
    with i.layer() as L:
        L.ball(22,23,18,'d09048')
        for x,y in((13,15),(24,12),(32,19),(17,25),(27,27),(12,31),(22,35),(33,31),(9,22)): L.ball(x,y,2.6,'5c3018')
        for x,y in((19,18),(29,14),(22,30),(35,25),(15,36)): L.dot('f0c888',(x,y),(x+1,y))
    with i.layer() as L: # pointing arrow
        L.p([(27,25),(27,44),(32,40),(35,47),(39,45),(36,38),(42,38)],'ffffff'); L.p([(36,34),(42,38),(36,38),(39,45),(37,46)],'c0c8d8')
@icon('Core Ball','f4f4ec','c8d4dc')
def _(i):
    with i.layer(None,False) as L:
        for k in range(9):
            if k==2: continue
            a=k*2*math.pi/9; x,y=24+18*math.cos(a),21+18*math.sin(a); L.l([(24,21),(x,y)],'283048'); 
    with i.layer('283048') as L:
        for k in range(9):
            if k==2: continue
            a=k*2*math.pi/9; L.ball(24+18*math.cos(a),21+18*math.sin(a),3,['e84858','30a0e0','f0b028'][k%3])
        L.ball(24,21,8.5,'384468')
    with i.layer('283048') as L: L.r(27,41,1,7,'283048'); L.ball(27,42,3,'48b868')
@icon('Crossy Road','78c850','58a838')
def _(i):
    i.grad(0,10,48,15,'585c6c','484c5c',2); i.grad(0,34,48,9,'48b0e8','2880c0',3)
    with i.layer(None,False) as L: [L.r(x,17,6,1,'e8e8d8') for x in range(2,48,11)]; L.r(0,10,48,1,'8c90a0').r(0,24,48,1,'303440')
    with i.layer() as L: L.box(5,11,18,8,'f05850'); L.r(9,8,10,5,'f88878'); L.r(10,9,8,3,'b0e4f8'); [L.r(x,18,4,3,'20242c') for x in(7,16)]; L.r(22,14,1,2,'fff0a0')
    with i.layer() as L: L.box(30,18,15,6,'f0b830'); L.r(33,15,8,4,'f8d870'); L.r(34,16,6,2,'b0e4f8'); [L.r(x,22,3,3,'20242c') for x in(32,40)]
    with i.layer() as L: L.box(8,36,19,5,'9a6238'); L.box(34,36,14,5,'9a6238'); L.r(8,37,2,3,'d8a870')
    with i.layer() as L:
        for x,y in((6,8),(38,8),(24,33),(43,33)): L.r(x-1,y-2,3,3,'6b4226'); L.box(x-4,y-8,8,7,'2f8f3c')
@icon('Deltarune','141c3c','3c2060')
def _(i):
    i.stars(24,12,h=30)
    with i.layer(None,False) as L: L.e(36,3,46,13,'e8ecff'); L.r(38,6,3,2,'c0c8ec').r(42,9,2,2,'c0c8ec')
    with i.layer() as L:
        L.p([(0,47),(0,34),(10,28),(20,34),(47,38),(47,47)],'402c6c')
    with i.layer() as L:
        L.box(8,20,8,22,'5c5098'); L.box(20,14,10,28,'6c60ac'); L.box(33,23,7,19,'5c5098'); L.p([(6,20),(12,9),(18,20)],'c04880').p([(18,14),(25,2),(32,14)],'d05890').p([(31,23),(36.5,14),(42,23)],'c04880')
        [L.r(x,y,2,3,'ffe070') for x,y in((11,24),(24,18),(24,25),(36,27),(11,32))]; L.p([(22,42),(22,35),(25,32),(28,35),(28,42)],'201438')
@icon('Chrome Dino','f89868','f8d8a0')
def _(i):
    with i.layer(None,False) as L: L.ball(36,13,8,'fff0c0'); L.p([(0,34),(0,26),(8,20),(17,20),(21,30),(30,30),(34,25),(44,25),(47,30),(47,36),(0,36)],'c86858')
    ground(i,34,'e0a868','a86848')
    with i.layer() as L:
        L.r(13,10,7,32,'38985c').r(14,9,5,1,'38985c'); L.r(5,18,4,11,'38985c').r(5,26,9,4,'38985c'); L.r(25,14,4,12,'38985c').r(19,23,9,4,'38985c')
        L.r(14,11,1,30,'80d890').r(6,19,1,9,'80d890').r(26,15,1,9,'80d890').r(18,11,1,30,'206848'); [L.dot('e8f8c8',(x,y)) for x,y in((16,15),(17,21),(16,29),(16,36))]; L.r(15,7,3,2,'f05890')
    with i.layer('5c3428',False) as L: # footprints
        for x,y in((36,41),(42,36)): L.r(x,y,2,3,'8a5038').r(x-2,y-2,1,3,'8a5038').r(x+3,y-2,1,3,'8a5038').r(x,y-3,1,3,'8a5038')
