# NspireTools

An app for Windows and Linux for putting games on the **TI-Nspire CX II**: convert them, write them, send them, and give each one its own cartridge.

![The shell on the calculator](docs/images/shell.png)

## What it does

**Convert**
- TI-83 / TI-84 programs and games (`.8xp`, `.8xg`, `.8xv` ...) become `.tns` files: TI-BASIC, assembly, and TI-84 Plus CE games.
- Lua games for the TI-Nspire become programs that the game shell can start.

**Write**
- An editor with a built-in compiler for C, Lua and TI-BASIC. Nothing else to install.
- C with blocks: drag a program together, and switch between blocks and text at any time.
- C++, ARM assembly and whole Ndless SDK projects, built with GCC. The SDK is inside; GCC (the free Arm GNU Toolchain) is downloaded once from Arm.
- Emulators helps you get other people's emulators of old consoles, and puts them and your own games on the calculator. No emulators or games are included.
- Back up saves every file of the calculator in one .zip, and Restore puts them back.
- Test plays a program right in the app, with the PC's keyboard, before it goes on the calculator. When it crashes, the message names the line.
- My games lists every program you made and sends them to the calculator.

**Calculator**
- Connects over USB. Send, save, rename and delete files, make folders, take a picture of the screen.
- Opens Lua and Python programs and text files on the calculator, and saves your changes back in place.

**Shell**
- Puts a game shell on the calculator that shows every game as a cartridge, has a pixel editor for the labels, and comes with pixel art for 72 games.

| | |
|---|---|
| ![Convert page](docs/images/convert.png) | ![Write page](docs/images/write.png) |
| ![Calculator page](docs/images/calculator.png) | ![Shell page](docs/images/shell-page.png) |
| ![Test page](docs/images/test.png) | ![C with blocks](docs/images/blocks.png) |

The games in the pictures are examples and are not included. The pictures of the calculator's screen come from a simulator.

## Get it

**Windows**

1. Download `NspireTools-v....exe` (the newest version) from [Releases](../../releases/latest).
2. Open it. There is no installer.

**Linux**

1. Download `NspireTools-v...-linux.tar.gz` from [Releases](../../releases/latest) and unpack it into a folder of your own.
2. Open `NspireTools`, or start it in a terminal with `./NspireTools`. Nothing has to be installed. It needs a desktop with X11 or XWayland.
3. The first time the calculator is plugged in, the app offers to add the permission Linux wants for its USB cable.

Windows may say that it does not know the app, because it is not signed by a paid certificate. If you got the file from this page, choose **More info**, then **Run anyway**. You can also build it yourself, see below.

To update, download the newer file and press **Update** in the app you already have. The old version and the downloaded file are deleted afterwards. The app never goes online by itself.

## What you need

| | |
|---|---|
| Computer | Windows or Linux, 64-bit |
| Calculator | TI-Nspire CX II or CX II CAS. Older models are not supported by the USB page |
| [Ndless](https://ndless.me) | For assembly, CE, C, C++ and converted Lua games, and for the shell |
| GCC | Only for C++, assembly and SDK projects: the free [Arm GNU Toolchain](https://gitlab.arm.com/tooling/gnu-toolchains-for-arm), `.zip` for Windows or `.tar.xz` for Linux, `arm-none-eabi` |
| No Ndless | Converted TI-BASIC programs and normal Lua documents |

## Please know

- **This is young software.** It was tested with automatic tests, a pretend calculator and a simulator, and hardly on real ones. Back up your calculator first. If something works or fails on yours, please [open an issue](../../issues).
- Not every game converts. [How it works](docs/HOW-IT-WORKS.md) lists what does not.
- Documents that were saved by TI's own software cannot be opened for the Lua conversion. Use the game's `.lua` file, or a `.tns` made with Luna.
- Documents that their maker protected are refused.
- Only convert and share games you are allowed to. Follow your school's rules about calculators.

## Build it

You need a current version of [Go](https://go.dev), and nothing else.

```
go test .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -compressdwarf=false" -o NspireTools-v2.17.0.exe .
```

On Windows, in PowerShell, leave out `GOOS=windows GOARCH=amd64`. For Linux, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-compressdwarf=false" -o NspireTools .`. On macOS, `go build` gives a command-line converter and compiler.

More in [How it works](docs/HOW-IT-WORKS.md) and [Contributing](CONTRIBUTING.md).

## License and thanks

The project's own code is under the [MIT License](LICENSE). These parts have their own:

| Part | License |
|---|---|
| `tns.go`, `zehn.go`, `runner/clib.c`, `runner/plat_nspire.c` (follow Luna and the Ndless SDK) | [MPL 1.1](LICENSES/MPL-1.1.html) |
| `clibs/clibs.8xg`, the CE C libraries by the CE-Programming team | [LGPL 3](clibs/LGPL-3.0.txt) |
| Lua 5.1 in `runner/lua/`, by Lua.org, PUC-Rio | MIT, text in `runner/lua/lua.h` |
| `sdk.zip`: the Ndless SDK, nSDL, nspire-io, zlib and FreeType, for building with GCC | MPL 1.1, LGPL 2.1, LGPL 3, zlib, FTL; the texts are in `licences/` inside of the file |
| `zehnelf.go`, `simcpu.go`, `simsys.go`, `sdk/ours/` (follow the Ndless SDK) | [MPL 1.1](LICENSES/MPL-1.1.html), start code public domain |
| Font pictures in `runner/lua/font.h`, from Liberation and DejaVu | [Font licenses](runner/lua/FONT-LICENSES.txt) |

Thanks to the people behind Ndless, Luna, libnspire, n-link, nspirelink, nspire-driver, CEmu, the CE toolchain and the Hackspire wiki, who worked out how these calculators tick. Details are in [How it works](docs/HOW-IT-WORKS.md).

Most of the code was written with the help of Claude, an AI by Anthropic.

NspireTools is not made, approved or supported by Texas Instruments. TI-Nspire, TI-83 and TI-84 are names that belong to Texas Instruments.
