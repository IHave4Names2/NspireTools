# How NspireTools works

A Windows and Linux program for the TI-Nspire CX II (it was called TI2TNS before version 2.0). It has five pages:
- **Convert** turns TI-83 / TI-84 family programs and games into `.tns` files, and Lua games for the TI-Nspire into programs that the shell can start.
- **Write programs (compiler)** is an editor that compiles C, Lua or TI-BASIC into a `.tns`. Nothing else needs to be installed.
- **Calculator** connects to a TI-Nspire CX II with its USB cable: browse, send, save to the computer, rename, delete, make folders, take a picture of the screen.
- **Shell** paints labels for games and puts a game shell on the calculator, where every game is a cartridge.
- **Emulators** lists other people's emulators of old consoles and puts them on the calculator.

## The shell
`examples/shell.c` is the program on the calculator. The app compiles it with its own compiler when Install is pressed, and Code opens it on the Write page. It looks through all folders for programs Ndless can start and shows them
as cartridges or in a grid, with favorites, recently played games, colors, and a setting to open by itself when Ndless loads
(a copy of it in `ndless/startup`). If such a start ever fails before the first picture, it does not try again until it is opened by hand.
What it remembers is in `ndless/cartridge.dat.tns`. Documents are not listed, because Ndless cannot start them; Lua games have to be converted first (see below).
A label is 4672 bytes at the end of a game's `.tns`, which the program loader of Ndless ignores (`shell.go` describes and reads it, `shellpage.go` is the painter).
Labels of games that are on the calculator travel in one file, `ndless/cartridge.art.tns` (`labelpack.go`), so no game is copied or changed.
It also holds the app's own pictures, which the shell matches with the names inside the games. A label for one game wins over one inside its file, and that over the app's pictures.
The shell writes the names of all games it finds to `ndless/cartridge.list.tns`, which is how the app knows them without reading them.
The pictures in `art/` are original drawings of what each game is about, without characters or logos of the games. `python3 art/build.py` draws them again (needs Pillow), and `art.go` finds them by title.
`runner/sim.c` runs the shell and other programs made here on a PC, with pretend files and keys. It was written with the simulator only, so reports from real calculators are welcome.

## The Emulators page
`emupage.go` has the list: where each emulator lives, how its download is called, where it goes and which games it takes. The app itself downloads nothing. The browser
opens the link, and the page looks in Downloads. To add one, add an entry, and only if its maker or users say that it runs on a CX II leave `old` out.

## The tester
The Test tab runs the finished `.tns` itself. `simcpu.go` is the processor (ARMv5TE and Thumb), the memory and the hardware that programs for Ndless touch:
screen, keys, touchpad, timers, clock. `simsys.go` loads a program the way Ndless does and answers its system calls: files, memory, message boxes and
Ndless' own functions. Nothing of TI's system is included, so programs that draw or calculate with TI's functions stop with a message that names the function.
Files live in the `test` folder of the app's data, and a name cannot lead out of it. Lua documents are played by the app's own Lua engine.
`simwhere.go` finds the line of a crash: the built-in compiler hands over its line table, and GCC writes one with `-g1`, which does not end up in the `.tns`.

## The link to the calculator
`usb_windows.go` opens the calculator through WinUSB, the general driver Windows gives a CX II by itself. On Linux `usb_linux.go` uses the kernel's `/dev/bus/usb`, which needs a udev rule once. `calclink.go` speaks its language,
`calcpage.go` is the page. Only one program can have the calculator at a time, so close TI's software and browser tabs that are connected to it.
Only the CX II family (USB 0451:E022) is supported, not older models. It cannot install an operating system.
`calc_test.go` has a pretend calculator that everything is tested against; it was written without a real one at hand.

`calcedit.go` opens one file of the calculator in the editor. In a document it exchanges only the Lua or Python program and checks that every
other part still has the same bytes; after sending, it reads the file back and compares. The version before goes to `NspireTools/backups`.

## Blocks
"C with blocks" is another view of the C text, not another language. `blocks.go` reads the text into a tree and writes it back; `blockpage.go` draws it and
changes the text through the editor, so undo, saving and compiling are the same. A program is only shown as blocks when writing it back would keep every
character except spaces, line ends and braces. C without a block of its own is kept as it is, in a block with text.

## The compiler
The window is drawn by the app itself in large pixels (`app.go`, `pages.go`, `canvas.go`, `textedit.go`; only `app_windows.go` is Windows code). On Linux, `x11_linux.go` speaks the X11 protocol itself and `app_linux.go` is the window; file dialogs come from zenity or kdialog, or from `dialogs_linux.go` when neither is there. `system.go` has the other differences.
It opens full screen; F11 switches to a normal window and Ctrl with + or - changes the pixel size. The two small calculators at the top
switch between the colors of the CX II (white and black) and the CX II CAS (black and blue); + makes your own (`colors.go`).
Settings (`settings.go`) has its own button at the top. They are kept in `NspireTools/settings.txt` in the user's config folder (`%AppData%`).

Pick a language, write or open a program, give it a name and press F5. Mistakes are shown with their line number. Help lists
everything a program can use, and `examples/` has one program for each language.
- **C** becomes a native Ndless program. It is a compiler written for this app, for a large part of C: all statements, pointers, structs, unions,
  enums, typedefs, function pointers, float, macros, #include of your own files. Not included: 64-bit integers, real double precision,
  passing or returning whole structs, bit fields, functions of your own with `...`. The library is `runner/clib.c`.
- **Lua** becomes a normal document for TI's Lua 5.1, or with "For the shell (Ndless)" a program for Ndless. The grammar is checked first.
- **TI-BASIC** goes through the same translator as converted programs.

## GCC and the Ndless SDK

`sdk.go` does what `nspire-gcc`, `nspire-ld`, `genzehn` and `make-prg` do in the Ndless SDK, so that it works on Windows without a shell.

- `sdk.zip` holds the SDK's headers and sources, nSDL, nspire-io, zlib, FreeType, and the start code. `sdk/pack.py` makes it from the original projects; what NspireTools changes is in `sdk/ours`.
- It is unpacked to `%LocalAppData%\NspireTools\sdk`. The first build compiles the libraries with your GCC. Libraries a program does not include are not built.
- `sdkproj.go` reads a project's Makefile, and `makerun.go` follows its rules without a shell. Commands for GCC, ar, the linker and genzehn become a plan, simple commands that make files are done by the app, and other programs only run after a question. GCC options that start other programs are left out.
- `zehnelf.go` turns the linker's ELF file into a Zehn file, which Ndless loads.
- The tests use a real `arm-none-eabi-gcc` when there is one. Without it, set `STANDIN_NEWLIB` to newlib's `newlib/libc/include` and clang takes its place (`sdk/standin`).

## Two kinds of games
**TI-BASIC programs** are translated to Lua. The `.tns` is a normal document, so Ndless is not required.

**Assembly games** for the TI-83 Plus and TI-84 Plus (black and white), including ones made for Ion, MirageOS and Doors CS,
and games for the **TI-84 Plus CE** (C, ICE and assembly) become a native Ndless program: a TI-84 imitation written in C with the game inside. Ndless is required. No TI ROM is needed,
because the TI system routines and shell libraries that games use are rewritten in `runner/ti.c` and `runner/ce/`.
Add a game's level files and AppVars (.8xv) together with the game; the converter packs them in.
The CE C libraries (graphx, fileioc, keypadc, ...) are built in. Very old games also need `graphc.8xv`; add it if they came with it.

## Lua games for the shell
`luadoc.go` takes the program and its pictures out of a document (or reads a `.lua`) and packs it with `runner/luaplayer.bin`:
the Lua 5.1 engine, written in C, plus `runner/lua/player.c` and `prelude.lua`, which stand in for TI's window, drawing, timer, keys and menus.
So the result is a native program, but the game inside is still Lua; it is not turned into C code to read or change.
Nothing in the game is changed. `on.save` and `on.restore` use a file `NAME.sav.tns` next to the program.
- Not built in: TI's physics library, its text boxes (`D2Editor`), clipboard, links to other pages and sensors. `math.eval` only knows plain arithmetic.
- Documents that their maker protected are refused, and stay refused.
- Fonts are drawn from Liberation and DejaVu, so texts can be a little wider or narrower than on the calculator's own pages.
- Changes to the engine: `lcode.c` has the official fix for constant folding, `ldo.c` allows 85 nested C calls instead of 200 because a program has 128 KB of stack.
- `softfp.c` and `port.c` hold the arithmetic and the parts of the C library that Lua needs.

## Keys on the Nspire
- Arrows, Enter, numbers and math signs: the same keys. Tab (or Ctrl in assembly games) = 2nd, Esc = CLEAR, Del = DEL.
- ALPHA is Shift in assembly games and Space in BASIC programs. MODE is the doc key in assembly games.
- Assembly games: = is Y=, scratchpad is WINDOW, trig is ZOOM, the fraction key is TRACE, the book key is GRAPH, var is STO, pi is X,T.
- A letter key acts as the TI-84 key that has that letter on it (A = MATH, Q = 9, ...).
- Menu key: speed, restart, quit. In assembly games the On key also quits.
- High scores: assembly games write `NAME.sav.tns` next to the game. BASIC programs keep them if you save with Ctrl+S.

## Does not convert
- Assembly games for the TI-84 Plus C Silver Edition (the one before the CE), and assembly programs for the original TI-83 without Plus
- Flash apps (.8xk, .8ek), CE Python programs, CE games that use USB or start other programs, Axe and Grammer source (the compiled games are fine)
- BASIC programs that rely on xLIB, Celtic or Doors CS functions, complex numbers, stat plots, link commands, color pictures
- Assembly games that use TI system routines this player does not have. Its menu lists the missing routine numbers.

## Updating
Download the newer `NspireTools-v....exe` (on Linux `NspireTools-v...-linux.tar.gz`) and press **Update** in the app you already have. It looks in the Downloads folder and otherwise
asks for the file; dropping the file on the window works too. The new version is tried first, then takes the place of the old one
and opens again with your file list. Older copies of the app and the file you downloaded are deleted afterwards (Settings, General turns that off). Files you added and converted are not touched. The app never goes online by itself.
For a new release, raise `version` in `update.go` and the four numbers in `res/app.rc`; see CONTRIBUTING.md.

## Building
    go test .
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -compressdwarf=false" -o NspireTools-v2.17.0.exe .
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-compressdwarf=false" -o NspireTools .
On Linux or macOS `go build` gives a command-line version; `-compile game.c` runs the compiler.
The calculator-side players are prebuilt in `runner/player.bin`, `runner/ceplayer.bin`, `runner/clib.bin` and `runner/luaplayer.bin`; `python3 runner/build.py` rebuilds them (clang and lld).
`gcc runner/plat_host.c runner/ti.c runner/z80.c -o host` makes a version that runs on a PC for testing
(for the CE: `gcc -DCE runner/plat_host.c runner/ce/ce.c runner/ce/ez80.c -o cehost`).
The icon and manifest are compiled into `rsrc_windows_amd64.syso` from `res/`.

## Credits and license
Lua is Copyright (C) 1994-2006 Lua.org, PUC-Rio, under the MIT License; the text is at the end of `runner/lua/lua.h`.
The font pictures come from Liberation Sans and Serif and DejaVu Sans; see `runner/lua/FONT-LICENSES.txt`.
How documents are packed was learned from `docs/tns-format.md` of nspire-driver by MattFor (MIT License); no code of it is included.
Documents saved by TI's own software are locked with a key of TI's. It is not part of this source, so this version opens documents
made with Luna or with NspireTools, and says so for others. `luadoc.go` tells where a build of your own could set one.

How the calculator talks over USB was worked out by tangrs and Vogtinator (libnspire), lights0123 (n-link), CalcPlex (nspirelink) and the Hackspire wiki.
`calclink.go` was written anew from what they found out; no code of theirs is included.

`tns.go` follows the document format worked out in Luna by Olivier Armand
(https://github.com/ndless-nspire/Luna, Mozilla Public License 1.1) and stays under that license:
http://www.mozilla.org/MPL/

The Zehn program format, system call numbers and keypad and screen access in `zehn.go`, `runner/clib.c` and `runner/plat_nspire.c` follow the
Ndless SDK (https://github.com/ndless-nspire/Ndless, Mozilla Public License 1.1), and those files are under that license too.
The behaviour of Ion's library routines follows Ion by Joe Wingbermuehle (https://github.com/joewing/ti83).
The CE part of the player was written for this project. Hardware behaviour was checked against the CEmu emulator
(https://github.com/CE-Programming/CEmu) and routine names come from `ti84pce.inc`; no CEmu code is included.
`clibs/clibs.8xg` holds the CE C libraries from the CE C/C++ Toolchain (https://github.com/CE-Programming/toolchain),
unmodified, copied from https://github.com/ashbit06/CE-Games. They are under the GNU LGPL version 3 (texts in `clibs/`).
They are put inside every converted CE game. You can swap them: add your own newer library files along with the game,
or replace `clibs/clibs.8xg` and rebuild.
