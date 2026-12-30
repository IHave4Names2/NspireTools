package main

import _ "embed"

//go:embed examples/catch.c
var exampleC string

//go:embed examples/ball.lua
var exampleLua string

//go:embed examples/guess.txt
var exampleBasic string

//go:embed examples/meteors.cpp
var exampleCpp string

//go:embed examples/stripes.S
var exampleAsm string

var helpText = [6]string{`C PROGRAMS  (need Ndless on the calculator)

Start with int main() { ... }. No #include lines are needed. The On key always stops a program.

SCREEN: 320 wide, 240 high. x goes right, y goes down. Nothing shows until frame, wait, show or getkey.
  clear(color)                          fill the whole screen
  pixel(x, y, color)                    getpixel(x, y)
  line(x1, y1, x2, y2, color)
  rect(x, y, w, h, color)               outline
  fill(x, y, w, h, color)               solid box
  circle(x, y, r, color)                disc(x, y, r, color) is solid
  text(x, y, "words", color)            bigtext(x, y, "words", color, size)
  textf(x, y, color, "Score %d", n)     text with numbers in it
  sprite(x, y, w, h, pixels, hole)      picture from an unsigned short array; pixels equal to hole are skipped
  Colors: RED GREEN BLUE YELLOW CYAN MAGENTA ORANGE PINK PURPLE BROWN BLACK WHITE GRAY LIGHTGRAY DARKGRAY
          DARKGREEN NAVY SKY, or RGB(r, g, b) with 0 to 255

TIME
  frame(16)        show the picture and keep a steady 60 pictures a second (33 gives 30)
  show()           show the picture now
  wait(ms)         show it and pause; 1000 is one second
  seconds()        the clock

KEYS
  key(LEFT)        1 while the key is down
  pressed(ENTER)   1 once for each press
  getkey()         wait for a key and return it
  UP DOWN LEFT RIGHT ENTER ESC TAB DEL SHIFT CTRL MENU DOC, or 'A' to 'Z', '0' to '9', '+' and so on

TEXT SCREEN
  printf("x is %d\n", x)       input("Name? ", name, sizeof(name))       inputnum("How many? ")

NUMBERS AND MEMORY
  randint(1, 6)   abs   min   max   isqrt   sqrt sin cos tan atan2 pow exp log floor ceil fabs fmod
  save(&data, sizeof(data))   load(&data, sizeof(data))   one save file for each program
  malloc free memcpy memset strlen strcpy strcat strcmp strchr strstr sprintf atoi

FILES AND FOLDERS   names are complete, such as /documents/Games/list.tns, and should end in .tns
  FILE *f = fopen(name, "rb")   "rb" reads, "wb" writes a new file; NULL when that fails
  fread fwrite fgets fputs fgetc fputc fprintf fseek ftell fclose
  filesize(name)     -1 when there is nothing, -2 for a folder
  remove(name)   rename(old, new)   makefolder(name)     Careful: there is no undo
  documents()        "/documents/"          myself()     the name of this program's file
  int d = openfolder(documents());          0 when that fails
  nextfile(d, name, sizeof(name))           1 a file, 2 a folder, 0 no more.  Then closefolder(d)

OTHER PROGRAMS
  run(name)          starts another Ndless program and comes back when it ends; 0 when it cannot start
  GAMEINFO g;        gameinfo(name, &g) gives 0 for files that cannot be started, 2 with a label, 1 without
                     g.name  g.author  g.size  g.color  g.logo: sprite(x, y, 48, 48, g.logo, 0xF81F)
  atstartup()        1 when started from the folder ndless/startup
  #pragma author "Me"      your name in the finished program

  A small launcher:
    char name[256]; GAMEINFO g;
    int main() {
        int d = openfolder(documents());
        while (nextfile(d, name, sizeof(name)))
            if (gameinfo(name, &g)) {
                clear(NAVY); bigtext(20, 100, g.name, WHITE, 2);
                if (getkey() == ENTER) run(name);
            }
        return 0;
    }
  Code on the Shell page opens the whole game shell.

FAST DRAWING AND KEYS
  screen()           the 320 x 240 pixels as unsigned short *, row after row
  blend(a, b, n)     a mixed with n of 32 parts of b
  heldkeys()         all keys at once: heldkeys() & (1 << LEFT)      heldchar()   the letter or digit held, or 0

LIMITS
  No 64-bit numbers. double works like float (about 7 digits). Structs are passed by pointer.
  Arrays bigger than 8 KB go outside functions or get "static". Your own files work with #include "name.h".
`, `LUA PROGRAMS

Compiled normally they are documents that need no Ndless, but the shell cannot start those.
Turn on "For the shell (Ndless)" to get a program for Ndless that the shell can start.

These use TI's own Lua, version 5.1. The program is a set of functions the calculator calls:

  function on.paint(gc)          draw everything here
  function on.timer()            after timer.start(0.05)
  function on.arrowKey(key)      "left" "right" "up" "down"
  function on.charIn(ch)         letters and digits
  function on.enterKey()         also on.escapeKey, on.tabKey, on.backspaceKey
  function on.mouseDown(x, y)

Drawing, inside on.paint:
  gc:setColorRGB(255, 0, 0)            gc:fillRect(x, y, w, h)         gc:drawRect(x, y, w, h)
  gc:drawLine(x1, y1, x2, y2)          gc:fillArc(x, y, w, h, 0, 360)  gc:drawString("Hi", x, y, "top")
  gc:setFont("sansserif", "b", 12)

  platform.window:invalidate()         ask for on.paint again
  platform.window:width()  :height()   size of the page, usually 318 x 212
  document.markChanged()               with on.save and on.restore, keeps data in the document

The compiler checks the grammar. A misspelled function name only shows up when the program runs.
`, `TI-BASIC PROGRAMS  (no Ndless needed)

Type commands the way the calculator shows them: Disp, Input, If, Then, For(, Output(, getKey ...
Capital letters matter. These can be typed instead of symbols:

  ->  store arrow      <=  >=  !=  comparisons      sqrt(   pi   theta   ^2
  // at the start of a line is a note for yourself

Programs with calculator colors such as BLUE get the color screen by themselves.
`, sdkHelp, cppHelp, asmHelp}
