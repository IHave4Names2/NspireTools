from px import *
import a1
from a1 import bunch,cloud,gem,coin,spark,flame,tree,pawn,ground
A={}
def icon(name,*bg,**k):
    def w(f):
        def go():
            i=Icon(*bg,**k); f(i); return i.im
        A[name]=go; return f
    return w
def fade(i,x,y,w,h,c,k):
    for b in range(max(0,y),min(48,y+h)):
        for a in range(max(0,x),min(48,x+w)): i.im.putpixel((a,b),mix(i.im.getpixel((a,b)),c,k))
@icon('Donkey Kong','3c9858','123c38')
def _(i):
    for x,y,c in((4,4,'2c7c48'),(38,2,'2c7c48'),(20,-2,'348c50')):
        with i.layer(None,False) as L:
            for k in range(6):
                a=k*math.pi/3; L.p([(x,y),(x+16*math.cos(a-.2),y+16*math.sin(a-.2)),(x+20*math.cos(a),y+20*math.sin(a)),(x+16*math.cos(a+.2),y+16*math.sin(a+.2))],c)
    ground(i,41,'6a4a2c','382818')
    with i.layer() as L:
        L.e(4,14,34,20,'d89850'); L.r(5,17,29,24,'b87038'); L.p([(5,17),(2,24),(2,34),(5,41)],'b87038').p([(33,17),(36,24),(36,34),(33,41)],'b87038'); L.e(5,38,33,44,'b87038').shade(.35)
        [L.l([(x,18),(x-(24-x)//12,42)],'7a4420') for x in(10,16,22,28)]; [L.r(2,y,35,3,'8890a0').r(2,y,35,1,'c8d0dc') for y in(22,34)]; L.e(6,13,32,19,'e0a860'); L.e(8,14,30,18,'8a5428')
    with i.layer() as L:
        bunch(L,36,24,9)
@icon('Doom','401010','180408')
def _(i):
    i.glow(24,44,34,'f04010',1.1)
    with i.layer(None,False) as L:
        for x,h in((4,18),(12,26),(20,20),(28,24),(36,28),(44,18)): flame(L,x,48,11,h)
    with i.layer() as L: # a stone gate with a skull on it
        L.ball(24,20,12,'e8dcc0',13); L.r(17,28,14,9,'d8c8a4').shade(.35)
        L.e(14,18,22,26,'200810').e(26,18,34,26,'200810'); L.p([(24,26),(27,31),(21,31)],'200810'); [L.r(x,33,1,5,'200810') for x in(19,22,25,28)]
        L.r(17,21,2,2,'ff6020').r(29,21,2,2,'ff6020'); L.l([(24,8),(26,13),(23,16)],'907858')
@icon('Dune','f87858','f8d088')
def _(i):
    with i.layer(None,False) as L: L.ball(35,12,7,'fff0c0')
    with i.layer(None,False) as L: L.p([(0,30),(12,22),(26,30),(40,23),(48,28),(48,48),(0,48)],'d87858')
    def dune(ph,am,y0,c):
        with i.layer(None,False) as L:
            for x in range(48):
                y=int(y0+am*math.sin(x*.16+ph)); L.r(x,y,1,48-y,c); L.r(x,y,1,1,tone(c,.4))
    dune(1.2,6,34,'c05848'); dune(3.4,5,42,'883848')
    for k in range(9): x=5+k*3; y=int(26-.13*(k*3)*(24-k*3)*.5); i.im.putpixel((x,y),rgb('ffffff'))
    with i.layer() as L: L.ball(32,24,4,'40c8c8')
@icon('Famidash','2828a0','8020a0')
def _(i):
    for x in range(0,48,12):
        with i.layer(None,False) as L: L.r(x,0,1,48,'4838b0')
    for k,h in enumerate((6,12,18,10,22,16,8,14,20,11,5,9)):
        with i.layer(None,False) as L: L.r(k*4,34-h,3,h,'6040c8')
    i.grad(0,36,48,12,'301878','100838',3)
    with i.layer(None,False) as L: L.r(0,36,48,1,'60f0ff')
    with i.layer('60f0ff',False) as L: L.p([(23,36),(28,25),(33,36)],'18103c').p([(33,36),(38,25),(43,36)],'18103c')
    with i.layer() as L: # a jumping gem
        L.p([(16,7),(24,15),(16,23),(8,15)],'f8d030').p([(16,7),(16,15),(8,15)],'fff4a0').p([(16,23),(24,15),(16,15)],'d08818'); L.p([(16,12),(19,15),(16,18),(13,15)],'e04088')
    for x,y in((4,22),(2,26),(6,28),(3,31)): 
        with i.layer(None,False) as L: L.r(x,y,2,2,'f8d030')
@icon('The Final Earth 2','0c1434','243468')
def _(i):
    i.stars(34,21)
    with i.layer(None,False) as L: L.ball(38,9,7,'4898d8'); L.r(34,7,4,2,'60b868').r(38,11,4,2,'60b868')
    with i.layer() as L:
        L.p([(2,34),(42,34),(36,40),(28,42),(22,47),(16,43),(8,40)],'8a6a58').shade(.4); L.r(2,32,41,3,'58b058'); L.r(2,32,41,1,'98e078')
    with i.layer() as L:
        for x,y,w,c in((5,22,7,'e08850'),(13,13,8,'50a8c8'),(22,19,7,'c8d0dc'),(30,24,8,'d05878')):
            L.box(x,y,w,32-y,c)
            for a in range(x+1,x+w-1,2):
                for b in range(y+2,31,3): L.dot('fff0a0' if (a*b)%5 else '304060',(a,b))
        L.r(16,8,1,5,'c8d0dc').r(16,7,1,1,'ff5050')
@icon('Flappy Bird','58b8f0','d0f0f8')
def _(i):
    with i.layer(None,False) as L: cloud(L,1,30); cloud(L,28,36,'eef8ff'); cloud(L,30,3)
    with i.layer() as L: # a feather
        L.p([(9,41),(12,30),(17,19),(27,9),(39,5),(40,14),(35,25),(26,33),(15,37)],'f07848'); L.p([(9,41),(12,30),(17,19),(27,9),(39,5),(24,22)],'f8a868')
        for a,b in(((22,24),(13,27)),((28,17),(20,15)),((26,22),(36,23)),((20,30),(28,31))): L.l([a,b],'b84828')
        L.l([(6,45),(14,33),(24,21),(38,6)],'fff0dc',1)
    with i.layer(None,False) as L: [L.r(x,y,w,1,'ffffff') for x,y,w in((3,12,8),(6,17,6),(33,30,9),(36,26,6))]
@icon('Flappy Dunk','f8d078','f09868')
def _(i):
    with i.layer() as L: L.box(22,5,24,17,'f8f8f8'); L.r(28,9,12,1,'e04848').r(28,9,1,8,'e04848').r(39,9,1,8,'e04848')
    with i.layer() as L: L.box(20,22,22,3,'e85030')
    with i.layer(None,False) as L:
        for k in range(5): L.l([(21+k*5,25),(25+k*3,37)],'ffffff'); L.l([(26+k*4,25),(24+k*3,37)],'ffffff')
    with i.layer() as L:
        L.ball(13,15,9,'e87828'); L.l([(4,15),(22,15)],'602810').l([(13,6),(13,24)],'602810'); L.arc(1,7,11,23,-60,60,'602810').arc(15,7,25,23,120,240,'602810')
    for x,y in((3,34),(5,30),(8,27)): 
        with i.layer(None,False) as L: L.r(x,y,2,2,'fff4d0')
@icon('Five Nights at Freddys','181c30','0c0c18')
def _(i):
    i.glow(24,18,28,'5878a0',.8)
    with i.layer() as L:
        L.r(6,5,36,27,'48506c').shade(.3); L.r(6,5,36,1,'8890b0'); L.r(9,8,30,21,'101c24'); L.r(20,32,8,4,'384058'); L.r(14,36,20,3,'48506c')
        # a hallway on the screen
        L.p([(9,8),(39,8),(29,16),(19,16)],'28443c').p([(9,28),(39,28),(29,20),(19,20)],'3c6458').p([(9,8),(19,16),(19,20),(9,28)],'1c342c').p([(39,8),(29,16),(29,20),(39,28)],'1c342c'); L.r(20,16,9,5,'081010')
        [L.r(9,y,30,1,'1c4038') for y in range(10,29,4)]; L.r(35,10,2,2,'ff4040'); L.r(23,9,3,2,'c0f0d0')
    ground(i,42,'503828','281810')
    with i.layer() as L: L.p([(37,34),(43,34),(42,43),(38,43)],'e8e0d0'); L.r(38,37,4,2,'c04838')
@icon('Five Nights at Freddys 2','241838','100818')
def _(i):
    i.glow(24,28,27,'d8a048',.9)
    with i.layer() as L:
        L.box(8,23,32,21,'5848a8').shade(.3); L.box(6,17,36,8,'7060c8'); L.box(21,17,6,27,'f0c040')
        L.p([(24,17),(12,8),(10,14),(14,18)],'f8d058').p([(24,17),(36,8),(38,14),(34,18)],'f8d058'); L.r(21,13,6,5,'d09828'); [L.r(x,y,2,2,'9088e0') for x,y in((12,29),(16,37),(31,31),(35,38),(12,20),(34,20))]
    with i.layer() as L: L.l([(42,30),(45,30),(45,25)],'c0c8d8',2); L.ball(45,24,2,'e04848')
    with i.layer(None,False) as L: L.r(5,5,1,6,'f0c890').r(5,5,4,1,'f0c890').r(3,10,3,2,'f0c890').r(40,3,1,6,'f0c890').r(38,8,3,2,'f0c890')
@icon('Five Nights at Freddys 3','20301c','080c08')
def _(i):
    with i.layer(None,False) as L: L.p([(0,0),(48,0),(32,16),(16,16)],'283c20').p([(0,48),(48,48),(32,32),(16,32)],'405030').p([(0,0),(16,16),(16,32),(0,48)],'1c2c18').p([(48,0),(32,16),(32,32),(48,48)],'1c2c18'); L.r(16,16,17,17,'0a100a')
    with i.layer() as L: [L.l(p,'8a6038',5) for p in(((8,14),(40,22)),((8,34),(40,27)))]; [L.dot('d0d8dc',p) for p in((10,14),(38,21),(10,34),(38,27))]
    i.glow(15,37,19,'e8f090',1)
    with i.layer() as L: # a lantern
        L.arc(9,21,21,35,180,360,'a0a8b0',1); L.box(9,28,13,3,'707880'); L.r(10,31,11,11,'f8f0a0'); L.r(10,31,1,11,'606870').r(20,31,1,11,'606870'); L.box(8,42,15,4,'707880'); L.p([(15,33),(18,38),(15,41),(12,38)],'f8a030')
@icon('Five Nights at Freddys 4','202c58','14142c')
def _(i):
    with i.layer() as L: L.box(15,3,18,17,'e0d0b0'); L.r(17,5,14,13,'101840'); L.ball(26,10,3.5,'f8f0c8'); L.r(23,5,2,13,'e0d0b0').r(17,11,14,1,'e0d0b0'); L.dot('ffffff',(19,8),(20,15),(29,16))
    ground(i,38,'4c3040','241824')
    with i.layer(None,False) as L: L.p([(17,20),(31,20),(38,38),(10,38)],'2c3c70')
    with i.layer() as L:
        L.box(3,20,4,24,'8a5838'); L.box(41,27,4,17,'8a5838'); L.r(7,32,34,8,'e8e8f0'); L.r(17,30,24,10,'a03848').shade(.3); L.r(17,30,24,1,'e07080'); L.e(7,26,17,34,'f8f8ff'); [L.r(x,34,2,2,'e8b850') for x in(21,28,35)]
    with i.layer(None,False) as L: # something under the bed
        L.r(8,41,33,4,'08060c'); L.r(20,42,2,2,'ffe060').r(26,42,2,2,'ffe060')
@icon('FNAF World','60c0f0','c8f0f0')
def _(i):
    with i.layer(None,False) as L: cloud(L,30,3); cloud(L,-6,8)
    i.grad(0,36,48,12,'3890d0','2060a8',3)
    with i.layer() as L: # an island shaped like a slice of pizza
        L.p([(5,18),(43,18),(24,46)],'f8d058'); L.p([(24,46),(5,18),(12,18)],'e0a838'); L.p([(3,12),(45,12),(44,19),(4,19)],'c87838'); L.r(4,12,40,2,'e8a860')
        for x,y,r in((15,25,3.6),(31,24,3.6),(24,33,3.4)): L.ball(x,y,r,'d84030')
        [L.r(x,y,2,1,'48a040') for x,y in((22,22),(36,21),(20,29),(28,29),(24,39))]
    with i.layer() as L: tree(L,11,12,12,'38a058'); tree(L,38,12,10,'38a058'); L.box(21,4,8,8,'f0e0c8'); L.p([(19,5),(25,-1),(31,5)],'d04868'); L.r(24,8,2,4,'704028')
@icon('Friday Night Funkin','4020a0','e04098')
def _(i):
    with i.layer() as L: L.box(29,16,18,30,'302840'); L.ball(38,23,5,'605878'); L.ball(38,37,7,'605878'); L.ball(38,37,2.6,'d8d0f0'); L.ball(38,23,2,'d8d0f0')
    with i.layer() as L:
        L.l([(20,24),(8,44)],'383848',6); L.l([(18,25),(6,43)],'787890',1); L.ball(24,16,8.5,'c0c8d8')
        for y in range(8,26,2):
            for x in range(16,33,2):
                if (x-24)**2+(y-16)**2<56: L.dot('606880',(x,y))
        L.l([(17,20),(25,24)],'f8c838',2)
    with i.layer(None,False) as L: 
        for x,y in((3,5),(37,3),(4,22)): L.r(x+3,y,1,7,'ffffff').r(x+3,y,4,2,'ffffff').r(x,y+6,4,3,'ffffff')
@icon('2 3 4 Players','ffffff')
def _(i):
    for x,y,a,b in((0,0,'f07070','b83048'),(24,0,'60a8f8','2858b8'),(0,24,'78d868','308840'),(24,24,'f8d858','d08828')): i.grad(x,y,24,24,a,b,4)
    with i.layer(None,False) as L: L.r(23,0,2,48,'ffffff').r(0,23,48,2,'ffffff')
    for x,y,c in((11,9,'f04858'),(36,9,'3888f0'),(11,33,'40b850'),(36,33,'f0b020')):
        with i.layer() as L: pawn(L,x,y,c,1.2)
@icon('2048','283058','141838')
def _(i):
    for k,(t,c) in enumerate((('2','4878c8'),('4','30a8b8'),('8','7858d8'),('16','d84898'))):
        x,y=2+k%2*23,2+k//2*23
        with i.layer() as L:
            L.box(x,y,21,21,c,.4); s=3 if len(t)==1 else 2; w=len(t)*4*s-s; x0=x+(21-w)//2; y0=y+(21-5*s)//2
            for q,ch in enumerate(t): digit(L,ch,x0+q*4*s+1,y0+1,tone(c,-.5),s)
            for q,ch in enumerate(t): digit(L,ch,x0+q*4*s,y0,'ffffff',s)
@icon('Hill Climb Racing','68c0f0','e0f4f0')
def _(i):
    with i.layer(None,False) as L: cloud(L,3,4); L.p([(20,30),(34,14),(48,28),(48,40),(20,40)],'90b8d0')
    with i.layer() as L: L.p([(0,43),(12,40),(26,30),(38,20),(48,17),(48,48),(0,48)],'88583c'); L.p([(0,43),(12,40),(26,30),(38,20),(48,17),(48,21),(39,24),(27,34),(13,44),(0,47)],'68c048')
    t=math.radians(-37); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(21+x*ca-y*sa,24+x*sa+y*ca)
    with i.layer() as L:
        L.p([R(-14,-3),R(13,-3),R(15,3),R(-14,3)],'8850d0'); L.p([R(-8,-3),R(-5,-10),R(4,-10),R(7,-3)],'8850d0').p([R(-5,-4),R(-3,-8),R(3,-8),R(4,-4)],'c0ecf8'); L.l([R(-14,-3),R(13,-3)],'c8a0f8'); L.l([R(-14,-3),R(-17,-7)],'d0d8e0')
    with i.layer() as L:
        for x in(-9,9): q=R(x,6); L.ball(q[0],q[1],5.2,'383840'); L.e(q[0]-2,q[1]-2,q[0]+2,q[1]+2,'d0d8e0')
    with i.layer() as L: coin(L,41,9,4)
@icon('Hollow Knight: Fungal Wastes','103038','081820')
def _(i):
    i.glow(24,20,28,'48c0a0',.8)
    with i.layer(None,False) as L: L.p([(0,0),(9,0),(5,14),(0,22)],'0a2028').p([(48,0),(38,0),(43,12),(48,24)],'0a2028')
    ground(i,41,'2c5848','102820')
    for x,y,r,c in((35,24,9,'c89038'),(17,17,14,'e0a848'),(39,36,6,'b0d060'),(6,35,5,'b0d060')):
        with i.layer() as L:
            L.p([(x-r*.22,y),(x+r*.22,y),(x+r*.3,43),(x-r*.3,43)],'e8dcb0').shade(.5); L.ball(x,y,r*.72,c,r)
            px=L.im.load()
            for b in range(int(y)+2,48):
                for a in range(48):
                    if abs(a-x)>r*.34: px[a,b]=(0,0,0,0)
            L.r(int(x-r*.9),int(y)+1,int(r*1.8)+1,2,tone(c,-.45)); L.r(int(x-r*.4),int(y-r*.4),2,2,'fff4c8').r(int(x+r*.3),int(y-r*.25),2,2,'fff4c8')
    for x,y in((10,6),(29,10),(26,31),(45,14),(3,24),(28,38)): spark(i,x,y,'c8ffe0',1)
@icon('Hollow Knight','182848','080c1c')
def _(i):
    i.glow(30,15,26,'88b8f0',1)
    with i.layer(None,False) as L: [L.l([(x,y),(x-1,y+4)],'5878a8') for x,y in((4,4),(10,14),(17,3),(40,28),(44,8),(6,28),(20,30),(37,38),(14,36),(24,8))]
    ground(i,41,'304468','101830')
    with i.layer() as L: # an old street lamp and a sword in the ground
        L.r(29,20,3,22,'48587c'); L.r(26,40,9,3,'48587c'); L.p([(24,8),(37,8),(35,20),(26,20)],'fff4c0'); L.p([(22,8),(39,8),(30.5,1)],'58688c'); L.r(30,8,1,12,'58688c'); L.r(25,19,11,2,'58688c')
    with i.layer() as L: L.p([(11,42),(9,24),(12,18),(15,24),(13,42)],'d8e4f4').p([(12,18),(15,24),(13,42),(12,42)],'98a8c8'); 
    with i.layer() as L: L.r(6,17,13,2,'7088a8'); L.r(11,8,3,9,'604838'); L.ball(12.5,7,2,'a8c0d8')
@icon('Imposter','f0e4c8','c0a888')
def _(i):
    for x,c in((8,'5888c8'),(24,'5888c8'),(40,'5888c8')):
        with i.layer() as L: pawn(L,x,31,c,1.5)
    with i.layer() as L: pawn(L,24,19,'e04048',1.7)
    with i.layer(None,False) as L:
        pass
    with i.layer() as L: # a magnifying glass over the odd one out
        L.l([(34,30),(44,42)],'7a4a28',5); L.ring(11,4,37,30,'e0b040',3)
    fade(i,16,9,6,3,'ffffff',.35); fade(i,14,12,3,5,'ffffff',.35)
@icon('Space Invaders','0c0c30','301860')
def _(i):
    i.stars(30,31,h=34)
    with i.layer(None,False) as L: L.p([(17,18),(31,18),(39,41),(9,41)],'50c8a0'); L.p([(20,18),(28,18),(33,41),(15,41)],'a0f8c8')
    with i.layer() as L:
        L.ball(24,10,7,'70d8f0'); L.e(5,10,43,21,'9090b8').shade(.5); L.r(9,14,30,1,'d8d8f0'); [L.ball(x,17,1.8,c) for x,c in((12,'f05060'),(20,'f8d040'),(28,'f05060'),(36,'f8d040'))]
    with i.layer() as L:
        for x,h in((0,8),(7,11),(35,12),(42,7)): L.r(x,48-h,6,h,'282048'); L.r(x+1,50-h,1,2,'ffe070').r(x+4,53-h,1,2,'ffe070')
        L.r(14,42,21,6,'384878')
    with i.layer() as L: L.box(19,38,11,5,'60a0e0'); L.r(23,34,3,4,'a0c8f0')
@icon('The Binding of Isaac','503828','20140c')
def _(i):
    for y in range(6):
        for x in range(5):
            with i.layer(None,False) as L: L.box(x*12-(y%2)*6,y*8,12,8,'5c4230',.2)
    with i.layer() as L: L.box(9,20,30,24,'8a6844'); L.r(12,23,24,18,'0c0808'); [L.r(16,24+k*5,16,2,'a87848') for k in range(3)]; L.r(16,23,2,16,'c89058').r(30,23,2,14,'c89058')
    i.glow(24,40,14,'000000',.7)
    with i.layer() as L: L.p([(9,20),(39,20),(36,6),(12,6)],'a87848'); [L.l([(x,7),(x+(x-24)//6,19)],'70482c') for x in(18,24,30)]; L.ring(21,9,27,15,'d0d4dc')
    with i.layer() as L: L.r(3,36,4,9,'f0e8d0')
    i.glow(5,32,9,'ffc050',.8)
    with i.layer(None,False) as L: flame(L,5,36,5,8)
@icon('Jetpack Joyride','383c58','181c30')
def _(i):
    for x in range(0,48,16):
        with i.layer(None,False) as L: L.box(x,0,16,40,'404868',.15)
    with i.layer(None,False) as L: L.r(0,24,48,2,'f0c030'); [L.p([(x,24),(x+3,24),(x+1,25),(x-2,25)],'202030') for x in range(0,48,8)]
    with i.layer(None,False) as L: flame(L,17,33,9,10); flame(L,31,33,9,10); 
    with i.layer(None,False) as L:
        for x in(17,31): L.p([(x-4,33),(x+4,33),(x,46)],'ff7818').p([(x-2,33),(x+2,33),(x,42)],'ffe860')
    with i.layer() as L:
        for x in(11,25): L.r(x,10,12,20,'d84040').r(x+2,10,2,20,'f88878').r(x+9,10,3,20,'902838'); L.e(x,4,x+11,15,'e8e8f0'); L.r(x,10,12,2,'b0b4c8'); L.p([(x+1,30),(x+10,30),(x+12,34),(x-1,34)],'606880')
        L.box(20,15,9,10,'707890'); L.r(22,17,5,3,'60f0a0')
    with i.layer() as L: [coin(L,x,y,3.6) for x,y in((41,10),(5,41),(42,40))]
@icon('Kingdom Rush','70b850','3c7838')
def _(i):
    with i.layer(None,False) as L: L.p([(0,30),(18,36),(30,44),(48,40),(48,48),(0,48)],'d8b478'); L.l([(0,30),(18,36),(30,44),(48,40)],'a87c48')
    with i.layer() as L: tree(L,7,26,16); tree(L,42,34,14)
    with i.layer() as L:
        L.p([(15,40),(17,18),(33,18),(35,40)],'b8b0b8').shade(.45); [L.r(x,y,4,1,'8c8490') for x,y in((19,25),(27,29),(20,34),(28,36))]; L.box(13,14,24,6,'d0c8cc'); [L.box(13+k*7,9,5,6,'d0c8cc') for k in range(4)]; L.p([(22,40),(22,33),(25,30),(28,33),(28,40)],'403030'); L.r(24,22,2,6,'302838')
        L.r(24,0,1,10,'806040'); L.p([(25,0),(36,3),(25,7)],'3878d8')
    with i.layer() as L: L.l([(39,10),(47,20)],'e8d0a0'); L.p([(37,8),(41,9),(38,12)],'c8d0dc')
@icon('Level Devil','f89038','c04828')
def _(i):
    i.grad(0,34,48,14,'682030','38101c',4)
    with i.layer(None,False) as L: L.r(0,34,48,1,'f8c060')
    with i.layer() as L: L.r(17,34,16,14,'20060e'); [L.p([(17+k*4,47),(21+k*4,47),(19+k*4,38)],'d8d8e0') for k in range(4)]
    with i.layer() as L: L.box(35,15,12,19,'f8f0e0'); L.r(37,17,8,17,'683828'); L.r(38,18,3,7,'884c34').r(42,18,2,7,'884c34'); L.ball(39,27,1.4,'f8d040')
    with i.layer() as L: # a trident
        L.r(8,8,3,26,'802030'); L.r(8,8,1,26,'c04050'); L.r(2,10,15,3,'e04048').r(2,3,3,8,'e04048').r(14,3,3,8,'e04048').r(8,2,3,8,'e04048'); L.p([(1,4),(3,0),(6,4)],'e04048').p([(13,4),(15,0),(18,4)],'e04048')
    with i.layer(None,False) as L: [L.r(x,y,3,1,'fff0c0') for x,y in((20,24),(24,20),(29,21))]
@icon('Mahjong','287858','104038')
def _(i):
    def tile(x,y):
        L=i.layer(); L.r(x,y+3,16,21,'d8a838').r(x,y+2,16,20,'e0d4b8').r(x,y,16,20,'fcf6e4'); return L
    with tile(3,3) as L:
        for a,b,c in((7,8,'d83848'),(14,8,'3868c0'),(7,17,'3868c0'),(14,17,'d83848')): L.ball(a,b,3,c); L.dot('fcf6e4',(a,b))
    with tile(28,3) as L:
        for a,b in((36,5),(32,14),(40,14)): L.r(a-1,b,2,7,'38a058').r(a-2,b+3,4,1,'206838')
    with tile(16,21) as L: L.r(23,24,2,15,'d82838').r(18,28,12,2,'d82838').r(18,28,2,7,'d82838').r(28,28,2,7,'d82838').r(18,33,12,2,'d82838')
@icon('Meowdoku','f8ecd8','e8d0b0')
def _(i):
    G=["aabb","abbb","ccdb","cddd"]; C=dict(a='f8a0a8',b='90c8f0',c='a8dc90',d='f8d478')
    with i.layer() as L:
        for y in range(4):
            for x in range(4): L.box(2+x*11,2+y*11,11,11,C[G[y][x]],.22)
    for x,y,c in((1,0,'f0983c'),(3,1,'585870'),(0,2,'f4f0f0'),(2,3,'b08060')):
        X,Y=2+x*11,2+y*11
        with i.layer(None,False) as L:
            L.p([(X+1,Y+1),(X+4,Y+4),(X+1,Y+6)],c).p([(X+9,Y+1),(X+6,Y+4),(X+9,Y+6)],c); L.r(X+1,Y+4,9,5,c).r(X+2,Y+9,7,1,c); e='f8e060' if c=='585870' else '302028'; L.r(X+3,Y+5,1,2,e).r(X+7,Y+5,1,2,e); L.r(X+5,Y+7,1,1,'e86080')
@icon('Minesweeper','6888a8','385070')
def _(i):
    with i.layer(None,False) as L:
        for y in range(4):
            for x in range(4):
                if (x,y) in((0,0),(1,0),(0,1),(3,3),(3,2),(0,3)): L.r(x*12,y*12,11,11,'d8e0e8')
                else: L.box(x*12,y*12,11,11,'88a8c8',.5)
        for x,y,t,c in((0,0,'1','3060d0'),(1,0,'2','289048'),(0,1,'2','289048'),(3,3,'1','3060d0'),(3,2,'3','d03040'),(0,3,'1','3060d0')): digit(L,t,x*12+3 ,y*12+1,c,2) if 0 else digit(L,t,x*12+(4),y*12+3,c,1)
        px=0
    with i.layer() as L: L.ball(23,27,9,'404860'); [L.l([(23+9*math.cos(a),27+9*math.sin(a)),(23+13*math.cos(a),27+13*math.sin(a))],'404860',2) for a in [k*math.pi/4 for k in range(8)]]; L.r(18,21,4,4,'ffffff')
    with i.layer() as L: L.r(37,4,2,17,'e8e8f0'); L.p([(37,4),(27,8),(37,12)],'f04050'); L.r(33,20,10,2,'404860')
@icon('Monkey Mart','78c8e8','c8ecd8')
def _(i):
    ground(i,38,'d8c090','a88858')
    with i.layer() as L: L.box(5,14,3,28,'8a5a34'); L.box(40,14,3,28,'8a5a34'); L.r(8,18,32,10,'604028'); L.box(3,28,42,14,'c88848'); [L.r(3,y,42,1,'8a5a30') for y in(33,38)]
    with i.layer() as L:
        for k in range(6): c='f05858' if k%2 else 'fff8f0'; L.p([(8+k*5.4,4),(13.4+k*5.4,4),(9+k*7.5-6+7.5,14),(9+k*7.5-6,14)],c); L.e(3+k*7.2,11,3+k*7.2+6,18,c)
    with i.layer() as L:
        bunch(L,14,18,6.5)
    with i.layer() as L: [L.ball(x,y,3.2,'e04840') for x,y in((27,29),(33,29),(30,25))]; [L.dot('48a040',(x,y-3)) for x,y in((27,29),(33,29),(30,25))]
@icon('Moto X3M','f8b048','f8e0a0')
def _(i):
    with i.layer(None,False) as L: L.p([(0,36),(10,22),(22,34),(34,20),(48,34),(48,48),(0,48)],'d88848')
    with i.layer() as L: L.p([(0,48),(0,45),(16,42),(26,33),(29,48)],'a86038'); L.l([(0,45),(16,42),(26,33)],'f0d090',2)
    t=math.radians(-24); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(23+x*ca-y*sa,19+x*sa+y*ca)
    with i.layer() as L:
        for x in(-12,12): q=R(x,6); L.ring(q[0]-6,q[1]-6,q[0]+6,q[1]+6,'303038',2); L.e(q[0]-1,q[1]-1,q[0]+1,q[1]+1,'c0c8d0')
        L.l([R(-12,6),R(-2,2),R(6,4)],'707888',2); L.l([R(12,6),R(7,-7),R(3,-9)],'a0a8b8',2); L.p([R(-13,-4),R(-3,-3),R(7,-6),R(8,0),R(2,3),R(-4,1)],'30a060'); L.p([R(-12,-5),R(-2,-4),R(-3,-2),R(-12,-3)],'303038'); L.ball(*R(1,3),3,'8890a0')
    with i.layer(None,False) as L: [L.r(x,y,w,1,'ffffff') for x,y,w in((1,14,7),(0,19,5),(3,24,5))]
@icon('Mr Bullet','a83848','40142c')
def _(i):
    with i.layer() as L:
        for r,c in((13,'f8f0e8'),(10,'e04048'),(7,'f8f0e8'),(4,'e04048'),(1.5,'f8f0e8')): L.e(33-r,15-r,33+r,15+r,c)
    with i.layer() as L: L.box(0,42,48,6,'707888')
    with i.layer(None,False) as L: [L.r(int(3+k*2.6),int(20+k*2.6),1,1,'ffe8a0') for k in range(9)]; [L.r(int(26+k),int(41-k*3),1,1,'ffe8a0') for k in range(0)]
    spark(i,24,41,'ffe860',5)
    t=math.radians(-60); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(20+x*ca-y*sa+5,30+x*sa+y*ca-1)
    t=math.radians(-55); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(26+x*ca-y*sa,28+x*sa+y*ca)
    with i.layer() as L: L.p([R(-8,-3),R(2,-3),R(7,-1.5),R(9,0),R(7,1.5),R(2,3),R(-8,3)],'e8b848').p([R(-8,1),R(7,1),R(2,3),R(-8,3)],'a87828').p([R(2,-3),R(7,-1.5),R(9,0),R(7,1.5),R(2,3)],'d88858')
@icon('NumBlocks','302050','141028')
def _(i):
    i.glow(30,14,24,'9060e0',.7)
    def cube(L,x,y,c,s=8):
        L.p([(x,y),(x+s,y-s//2),(x+2*s,y),(x+s,y+s//2)],tone(c,.3)).p([(x,y),(x+s,y+s//2),(x+s,y+s//2+s),(x,y+s)],c).p([(x+2*s,y),(x+s,y+s//2),(x+s,y+s//2+s),(x+2*s,y+s)],tone(c,-.35))
    with i.layer() as L:
        cube(L,16,20,'70809c'); cube(L,0,28,'8090a8'); cube(L,16,36-0,'607088'); cube(L,32,28,'a87848'); cube(L,8,32,'70809c'); cube(L,24,32,'a87848'); cube(L,24,24-0,'70809c') if 0 else None
        cube(L,8,24,'48b8a0'); 
        L.dot('b0f8e8',(12,28),(13,29),(12,31),(19,31),(20,29)); L.dot('f8d050',(28,40),(29,41),(36,39),(37,38))
    with i.layer() as L: L.l([(22,25),(38,9)],'9a6438',3); L.l([(22,24),(37,9)],'c89058'); L.p([(26,5),(32,3),(41,7),(45,16),(43,22),(39,13),(34,8)],'b0f0f8'); L.l([(27,5),(33,4),(40,8)],'ffffff')
@icon('NumDash','f08848','a02868')
def _(i):
    for k in range(7):
        with i.layer(None,False) as L: L.p([(k*8,0),(k*8+4,0),(k*8-12,36),(k*8-16,36)],'f8a058')
    i.grad(0,36,48,12,'501848','240c28',3)
    with i.layer(None,False) as L: L.r(0,36,48,1,'ffe0a0')
    with i.layer('ffe0a0',False) as L: [L.p([(x,36),(x+4,28),(x+8,36)],'34103c') for x in(28,36)]
    with i.layer() as L: # a leaping ball with a trail
        L.ball(27,14,7.5,'30c0c8'); L.r(23,13,8,2,'104858').r(26,10,2,8,'104858')
    with i.layer(None,False) as L: [L.r(x,y,w,2,c) for x,y,w,c in((9,14,9,'b0f8f8'),(3,18,11,'70d8e0'),(8,22,8,'50b0c8'),(1,27,7,'4090b0'))]
@icon('NumDrive','a0d8f0','f0f0d8')
def _(i):
    with i.layer() as L: L.p([(0,40),(9,40),(9,48),(0,48)],'686878').p([(39,30),(48,30),(48,48),(39,48)],'686878')
    with i.layer() as L:
        pts=[(6,40),(14,42),(22,42),(30,38),(40,30)]
        L.l(pts,'a87040',4); L.l(pts,'d8a068',1)
    with i.layer(None,False) as L: [L.l([a,b],'808898') for a,b in(((8,40),(8,18)),((41,30),(41,10)),((8,18),(14,41)),((41,10),(31,37)),((8,18),(24,30)),((41,10),(24,30)))] if 0 else None
    t=math.radians(-16); ca,sa=math.cos(t),math.sin(t); R=lambda x,y:(23+x*ca-y*sa,24+x*sa+y*ca)
    with i.layer() as L: L.p([R(-16,-2),R(16,-2),R(16,5),R(-16,5)],'f0a020').p([R(2,-2),R(4,-12),R(12,-12),R(14,-2)],'f0a020').p([R(5,-4),R(6,-10),R(11,-10),R(12,-4)],'b8ecf8'); L.l([R(-16,-2),R(2,-2)],'ffe080'); L.p([R(-15,-2),R(-13,-8),R(0,-8),R(1,-2)],'8898a8')
    with i.layer() as L:
        for x in(-10,10): q=R(x,8); L.ball(q[0],q[1],7,'383844'); L.e(q[0]-3,q[1]-3,q[0]+3,q[1]+3,'c8d0d8'); L.dot('f0a020',(int(q[0]),int(q[1])))
@icon('NumPowder','14142c','080814')
def _(i):
    r=7
    def grains(x0,w,base,f,cs):
        nonlocal r
        for x in range(x0,x0+w):
            h=f(x)
            for y in range(int(base-h),base):
                r=(r*1103515245+12345)&0x7fffffff; 
                if 0<=x<48 and 0<=y<48: i.im.putpixel((x,y),rgb(cs[(r>>12)%len(cs)]))
    grains(0,26,44,lambda x:22-abs(x-12)*1.1,['f0c868','e0b050','d09a40','f8dc88'])
    grains(24,24,44,lambda x:12+1.2*math.sin(x),['3888e8','50a0f8','2870d0'])
    grains(11,3,24,lambda x:24,['f0c868','14142c','e0b050','14142c'])
    grains(35,3,32,lambda x:32,['58a8f8','3888e8','14142c'])
    i.glow(20,43,10,'ff7020',.9)
    with i.layer(None,False) as L: flame(L,21,44,11,15)
    with i.layer() as L: L.box(0,44,48,4,'707888'); L.box(8,0,9,3,'a0a8b8'); L.box(32,0,9,3,'a0a8b8')
    for x,y in((26,26),(23,22),(28,20),(20,24)): i.im.putpixel((x,y),rgb('f8a040'))
@icon('NumVisuals','14103c','401058')
def _(i):
    for q,(c,am,ph) in enumerate((('4048d0',9,0),('9040d8',8,1),('e84898',7,2.1),('f8a050',5,3))):
        for x in range(48):
            y=30+q*3+am*math.sin(x*.17+ph)
            for k in range(3): 
                if 0<=int(y)+k<48: i.im.putpixel((x,int(y)+k),mix(i.im.getpixel((x,int(y)+k)),c,[1,.6,.3][k]))
    i.stars(14,8,h=16)
    with i.layer() as L: L.e(12,4,36,28,'f8f0ff'); L.e(14,6,34,26,'2c1c58'); [L.r(int(24+8*math.cos(k*math.pi/2)),int(16+8*math.sin(k*math.pi/2)),1,1,'ffffff') for k in range(4)]; L.l([(24,16),(24,10)],'ffffff',2).l([(24,16),(29,18)],'f8a050',2)
@icon('Pac-Man','241858','100828')
def _(i):
    i.glow(24,18,24,'a040d0',.7); ground(i,42,'382060','1c1038')
    with i.layer() as L: # an arcade machine
        L.p([(12,3),(36,3),(38,10),(35,13),(35,24),(39,30),(39,45),(9,45),(9,30),(13,24),(13,13),(10,10)],'2888b8').shade(.4)
        L.r(12,4,24,6,'f8d048').r(12,4,24,1,'fff4a8'); [L.r(x,6,3,2,'e04868') for x in(16,22,28)]; L.r(15,12,18,12,'0c1020'); L.p([(13,25),(35,25),(38,30),(10,30)],'384060')
        L.r(17,14,14,1,'50e0a0').r(17,18,6,1,'50e0a0').r(26,18,5,1,'50e0a0').r(17,21,14,1,'50e0a0'); L.dot('ffffff',(19,16),(22,16),(25,16),(28,16)); L.r(17,24,2,4,'c0c8d8'); L.ball(18,24,1.8,'f04858'); [L.r(x,27,2,1,c) for x,c in((24,'f8d048'),(28,'60e070'),(32,'60b0f8'))]
        L.r(19,33,10,8,'1c2848').r(21,35,2,3,'f8a040').r(25,35,2,3,'f8a040')
@icon('Universal Paperclips','d8e4ec','98acc0')
def _(i):
    for k,(x,y) in enumerate(((3,6),(35,3),(38,33),(4,35),(20,2))): 
        with i.layer(None,False) as L: L.ring(x,y,x+4,y+8,'b4c4d4')
    P=[(16,33),(16,14),(17,11),(20,9),(27,9),(30,11),(31,14),(31,37),(30,40),(27,42),(24,42),(21,40),(20,37),(20,18),(21,16),(23,15),(25,16),(26,18),(26,33)]
    with i.layer() as L: L.l(P,'5878a0',3)
    with i.layer(None,False) as L: L.l([(x-1,y-1) for x,y in P],'b8d0ec')
@icon('PolyTrack','80c0f0','e8f0f0')
def _(i):
    with i.layer(None,False) as L: L.p([(0,28),(11,12),(20,28)],'7098b8').p([(11,12),(20,28),(12,28)],'587c9c').p([(26,28),(38,9),(48,28)],'88acc8').p([(38,9),(48,28),(37,28)],'688cac')
    ground(i,28,'90d068','50a048')
    with i.layer() as L: L.p([(20,28),(27,28),(46,48),(2,48)],'505868'); L.p([(20,28),(21,28),(6,48),(2,48)],'f05050').p([(26,28),(27,28),(46,48),(42,48)],'f05050'); [L.p([(23.4-k*.2,30+k*6),(24.4+k*.2,30+k*6),(24.6+k*.3,33+k*6),(23.2-k*.3,33+k*6)],'f8f8f8') for k in range(3)]
    with i.layer() as L: # low-polygon racer from behind
        L.p([(13,37),(18,32),(30,32),(35,37),(35,43),(13,43)],'2878d8').p([(18,32),(30,32),(27,27),(21,27)],'5098f0').p([(24,32),(30,32),(35,37),(35,43),(24,43)],'1c58a8').p([(21,28),(27,28),(28,31),(20,31)],'183050'); L.r(10,38,5,7,'282c38').r(33,38,5,7,'282c38'); L.r(15,38,4,2,'ff6060').r(29,38,4,2,'ff6060'); L.r(12,30,24,2,'f8d040')
@icon('Portal Returns','202838','0c1018')
def _(i):
    for x in range(0,48,12):
        for y in range(0,48,12):
            with i.layer(None,False) as L: L.box(x,y,12,12,'303c50',.18)
    i.glow(24,22,24,'9040e0',.9)
    with i.layer() as L: L.e(10,3,38,41,'e0b8ff')
    for y in range(4,41):
        for x in range(10,39):
            u,v=(x-24)/12.5,(y-22)/17.5; r=math.hypot(u,v)
            if r<1: 
                k=(math.atan2(v,u)*3/(2*math.pi)+r*2.4)%1; i.im.putpixel((x,y),rgb(['20083c','5018a0','9038e0','d890ff'][int(k*4)]) if r>.18 else rgb('ffffff'))
    with i.layer() as L: L.box(5,41,38,6,'586880'); L.r(8,43,32,1,'60f0c0')
@icon('Plants vs. Zombies','283868','5868a0')
def _(i):
    i.stars(12,4,h=20)
    with i.layer(None,False) as L: L.ball(38,9,5.5,'f8f4d0')
    i.grad(0,32,48,16,'60a840','2c6828',4)
    with i.layer() as L: L.r(29,20,15,20,'9098a8').e(29,13,43,27,'9098a8').shade(.4); L.r(35,20,3,10,'5c6478').r(32,23,9,3,'5c6478')
    with i.layer() as L: # a seedling in a pot
        L.r(14,20,3,14,'48a840'); L.p([(15,22),(5,20),(3,11),(11,12)],'70d050').p([(16,20),(27,17),(28,7),(19,9)],'88e060'); L.l([(15,22),(6,14)],'38883c').l([(16,20),(26,10)],'48a040')
        L.p([(7,34),(24,34),(21,46),(10,46)],'c86838').shade(.2); L.box(5,31,21,5,'e08850')
@icon('PackOpener','301860','100828')
def _(i):
    for k in range(14):
        a=k*math.pi/7
        with i.layer(None,False) as L: L.p([(24,20),(24+45*math.cos(a),20+45*math.sin(a)),(24+45*math.cos(a+.2),20+45*math.sin(a+.2))],'583098')
    i.glow(24,16,20,'fff0a0',1)
    with i.layer() as L: L.p([(15,8),(33,8),(33,30),(15,30)],'fff8e8'); L.r(17,10,14,18,'40b0e0'); s=[]; [s.append((24+(6 if k%2==0 else 2.6)*math.cos(-math.pi/2+k*math.pi/5),18+(6 if k%2==0 else 2.6)*math.sin(-math.pi/2+k*math.pi/5))) for k in range(10)]; L.p(s,'ffe050')
    with i.layer() as L:
        L.p([(10,24),(14,21),(18,25),(22,21),(26,25),(30,21),(34,25),(38,22),(38,46),(10,46)],'d83880').shade(.35); L.p([(12,25),(16,28),(14,46),(12,46)],'f890c0'); L.r(10,43,29,3,'a02060'); [L.r(x,43,1,3,'f070a8') for x in range(11,38,3)]; gem(L,25,35,'60e8f0',6)
    for x,y in((8,9),(40,12),(6,24),(43,28),(36,4)): spark(i,x,y,'fff8c0',2)
