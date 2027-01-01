# Changes

## 2.17.0
- Emulators, a new page: programs by other people that play the games of 15 old consoles, PICO-8 and the TI-84 on the calculator. Get opens the download, Send puts it on the calculator, Add games sends your own games with the right names. Nothing of them is part of this app.
- Back up, on the Calculator page: saves every file and folder of the calculator in one .zip on the computer. The app reads the finished backup again to check it.
- Restore puts a backup back: only what is missing, or everything. Files that are not in the backup stay.

### 2.17.0 for Linux
- NspireTools for Linux: the same app with all its pages, in one file that needs nothing installed. It works with X11, and on Wayland through XWayland.
- On Linux the calculator connects over USB after a permission that the app offers to add, files can be dragged in, Update takes the new .tar.gz from Downloads, and Settings, About has a button for the desktop's menu.
- The Ndless SDK tab takes Arm's .tar.xz for Linux.

## 2.16.0
- C with blocks, on the Write page: put a program together by clicking or dragging blocks, and fill in the white places. It is the same program as the text, so you can switch between C and blocks at any time, and every C program can be opened as blocks.
- In small windows the buttons of the Write page no longer cover each other.

## 2.15.0
- Test, a new tab on the Write page: play a program in the app before it goes on the calculator. Test buttons are on Code (F6), My games, Ndless SDK and the Convert page, and Open runs any .tns with a program for Ndless or a Lua game.
- The tester shows the calculator's screen, takes the PC's keyboard and has the touchpad and keys to click. It can pause, start again, fill the window and save pictures. Saves go into a folder of the app.
- When a program crashes there, the message says why and, for C and C++, near which line. A click goes to that line.
- The app's file has its version in the name.

## 2.14.4
- Fixed "multiple definition of malloc", "nothing defines _sbrk" and "nothing defines _fini" when building with the real GCC, above all C++.
- C++ objects with a big alignment work with the calculator's memory.

## 2.14.3
- The tabs at the top have pixel-art logos instead of numbers, and all four fit in a small window.

## 2.14.2
- Download GCC on the Ndless SDK tab gets the right .zip from Arm directly, and the tab notices when it has arrived. Versions opens Arm's page with all of them.

## 2.14.1
- Projects with difficult Makefiles build: Makefiles that call or include others, make files on the way (cp, cat, echo, xxd, objcopy), put their code into libraries, or make several programs. When a rule needs another program, such as Python, the app asks before it runs.
- Opening the folder above the one with the Makefile works, and an empty git submodule is explained.

## 2.14.0
- The Write page does the work of the Ndless SDK: C++, ARM assembly, C with all of GCC's features, and projects of many files, on the new Ndless SDK tab. nSDL, SDL_gfx, SDL_image, nspire-io, zlib and FreeType are included. GCC itself (the Arm GNU Toolchain) has to be downloaded once; the tab shows how and unpacks it.
- Folders with a Makefile for the Ndless SDK can be opened and built on Windows without Linux, make or Python.
- The easy functions (clear, text, key, frame ...) also work in C++ and assembly: `#include <nspiretools.h>`.
- Text files keep the line ends they had.

## 2.13.0
- My games, a second tab on the Write page: every program you saved or compiled, to edit again, to label, or to send to the calculator, several at once. A program that was compiled but never saved keeps its text there.

## 2.12.2
- When Windows does not see the calculator, Connect tells what Windows does see and what to do, also when a device is plugged in that does not answer.

## 2.12.1
- The app keeps trying to connect while the calculator is busy with a game or the shell, instead of giving up until the cable is pulled.
- Clearer messages when the calculator does not answer, with details to copy. The Shell page shows whether it is connected.

## 2.12.0
- After an update the old version and the downloaded files of NspireTools are deleted. Settings, General can turn that off.
- When Windows or Microsoft Defender stops something, the message says so and where to look.

## 2.11.0
- Games are no longer copied to the computer for their pictures, and no longer changed. All pictures go to the calculator in one small file that the shell reads. Install the shell again once; the app offers it.
- Known games get their picture without doing anything: press Send labels once.
- Lua documents on the calculator are made ready one at a time with Label on the Calculator page.

## 2.10.0
- Pixel art for 72 games. Add pictures on the Shell page puts it on every game that has no label yet, and Auto uses it too.
- Games without a name inside are listed under the name of their file. Ndless's own files are left out.

## 2.9.0
- Edit opens a file of the calculator on the Write page: Lua programs, Python programs and text files. Save puts it back in its place. The version before is kept on the computer.
- The Shell page only lists the calculator's files when it is plugged in. A file is copied when you open it, or all with Open all.

## 2.8.0
- Lua games can be converted into programs that the shell can start, with labels, from the Convert, Shell and Calculator pages.
- The Write page can compile Lua "For the shell (Ndless)".

## 2.7.0
- The games on a connected calculator appear on the Shell page by themselves. Send labels puts all changed labels back at once.

## 2.6.0
- The compiler can use files and folders and start other programs. The shell is now compiled by the app itself, and Code opens it.

## 2.5.0
- The game shell for the calculator, and the label editor.

## 2.4.0
- The Calculator page: browse, send and save files over USB.

## 2.0 to 2.3
- The name NspireTools, the compiler for C, Lua and TI-BASIC, the pixel interface, your own colors, and settings.

## 1.x
- As TI2TNS: conversion of TI-83, TI-84 and TI-84 Plus CE programs, and updating in place.
