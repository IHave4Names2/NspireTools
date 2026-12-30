package main

const cppHelp = `C++ PROGRAMS  (built with GCC, need Ndless on the calculator)

Everything GCC knows works: classes, templates, lambdas, exceptions, double with 15 digits, 64-bit
numbers, std::vector, std::string, std::map and the rest of the C++ library. The first time, get GCC
on the Ndless SDK tab.

#include <nspiretools.h>     the easy functions: clear text textf fill disc sprite key pressed getkey frame
                             save load ... The help for C explains them all. They work in C++, too
#include <libndls.h>         the Ndless SDK: lcd_init lcd_blit isKeyPressed show_msgbox touchpad_scan msleep ...
#include <SDL/SDL.h>         nSDL, with SDL_gfx and SDL_image
#include <ngc.h>             drawing with the calculator's own functions
#include <nspireio/nspireio.h>  a text screen       #include <zlib.h>       #include <ft2build.h>  FreeType

  #pragma link "-Wl,--nspireio"     printf, cout and cin on a text screen (without nspiretools.h)
  #pragma author "Me"               your name in the finished program

print("x is %d\n", x) writes on the screen. min and max are std::min and std::max.
With nspiretools.h the program takes over the screen, and the On key stops it in frame, show, wait and getkey.

Programs that use iostream or exceptions get a few hundred KB bigger. printf and textf are small.
Your own files work with #include "name.h". For several .cpp files make a project on the Ndless SDK tab.
`

const asmHelp = `ASSEMBLY PROGRAMS  (built with GCC, need Ndless on the calculator)

Written the way GNU as wants it, for the ARM926EJ-S (ARMv5TE). The program starts at main.

        .text
        .arm
        .global main
main:   push    {r4, lr}
        ...
        mov     r0, #0
        pop     {r4, pc}

  @ or // starts a note                 #include, #define and #if work as in C
  ldr r0, =0x1234                       any number or address into a register
  bl  text                              calls a function: r0 to r3 are the arguments, more go on the stack,
                                        r0 is the answer. r0-r3 and r12 can be changed by it

All functions of the C library, the Ndless SDK and nspiretools.h can be called, for example
  screen      gives the address of the 320 x 240 pixels, 2 bytes each
  frame(ms)   shows them and waits            key(code)   1 while a key is down: 1 up 2 down 3 left 4 right 5 enter 6 esc

In a project, .S files and C or C++ files can be mixed. A mistake can crash the calculator. That only
costs a restart: press the reset button on the back, then start Ndless again.
`

const sdkHelp = `NDLESS SDK

This tab does the work of the Ndless SDK with the same compiler, GCC: C, C++ and ARM assembly, programs
of many files, and the libraries that come with the SDK. No Linux, make or Python is needed.

GCC, ONCE
  1. Download GCC gets the .zip from Arm with your browser. Leave it in Downloads and do not unzip it.
     If that link stops working, Versions opens Arm's page. Click a version there and take the .zip for
     Windows (mingw-w64) with arm-none-eabi in its name. The installer works, too: then press Look again.
  2. Unpack takes the .zip from Downloads, without the parts for other processors. It needs a few hundred MB.
  Everything else is in this app: headers, nSDL, SDL_gfx, SDL_image, nspire-io, zlib, FreeType and the start
  code. The first build makes the libraries, which takes up to a minute.
  NspireTools never goes online by itself.

PROJECTS
  A project is a folder. Open takes any program made for the Ndless SDK, or drag its folder in here.
  Double-click a file to edit it. F5 builds the whole project, only the files that changed.
  The .tns appears in the project's folder, or where Save to on the Convert page says.
  Click a message to go to the line it is about.

THE MAKEFILE
  NspireTools follows its rules by itself, without make or a shell: other Makefiles it calls or includes,
  libraries and several programs in one project, and files that are made on the way with cp, cat, echo, xxd -i
  or objcopy. Without a Makefile all .c, .cpp and .S files are used.
  When a rule needs another program, such as Python or an image converter, you are asked before it runs.
  It has to be installed. Files are only written inside of the project's folder.
  EXE         the name of the .tns
  GCCFLAGS    -O2 is fast, -Os small. -I folder  and -D NAME=1 as usual
  LDFLAGS     -Wl,--nspireio gives a text screen for printf and cout
  ZEHNFLAGS   --name --author --version --notice --uses-lcd-blit true --240x320-support true
  A project made here also builds with the original SDK, if it does not use nspiretools.h.

ONE FILE
  Under Code, C++ and Assembly always use GCC. C uses it when the program has #include <...>, or always with
  "Use it for all C programs". Without that, C is compiled by the quick compiler inside of the app.

WHAT TO KNOW
  Programs written for old calculators may not support the CX II. In that case Ndless says so, or the
  picture is wrong: programs should use lcd_init and lcd_blit, not SCREEN_BASE_ADDRESS.
  nSDL and nspire-io are under the GNU LGPL. If you share a program that uses them, say so and add the source.
`
