#!/usr/bin/env python3
"""Compiles the calculator-side player and packs it into player.bin (TI-83 Plus and TI-84 Plus games) and
ceplayer.bin (TI-84 Plus CE games) for the converter.
Needs clang and lld. Each file: size of the image with zeroed memory, number of addresses to relocate, the addresses, the code."""
import struct, subprocess, os
os.chdir(os.path.dirname(os.path.abspath(__file__)))
def build(out, flags):
    subprocess.check_call(("clang --target=armv5te-none-eabi -mcpu=arm926ej-s -marm -O2 -ffreestanding -fno-builtin -fno-pic -mfloat-abi=soft "
        "-Wall -Wno-parentheses -Wno-misleading-indentation -Wno-pointer-to-int-cast -Wno-int-to-pointer-cast -Wno-missing-braces -nostdlib -fuse-ld=lld -I. "
        "-Wl,-T,link.ld -Wl,--emit-relocs plat_nspire.c -o player.elf " + flags).split())
    e = open("player.elf", "rb").read()
    shoff, = struct.unpack_from("<I", e, 32)
    n, strx = struct.unpack_from("<HH", e, 48)
    S = [struct.unpack_from("<10I", e, shoff + 40 * i) for i in range(n)]
    nm = lambda s: e[S[strx][4] + s[0]:].split(b"\0", 1)[0].decode()
    img, rel, end = bytearray(), [], 0
    for s in S:
        if s[1] == 1 and s[2] & 2:                      # loaded sections
            img += bytes(s[3] - len(img)) + e[s[4]:s[4] + s[5]]
        if s[1] == 8 and s[2] & 2:                      # zeroed memory
            end = max(end, s[3] + s[5])
        if s[1] == 9 and S[s[7]][2] & 2:                # relocations
            for o in range(s[4], s[4] + s[5], 8):
                a, i = struct.unpack_from("<II", e, o)
                if i & 255 == 2:
                    assert a % 4 == 0
                    rel.append(a)
                else:
                    assert i & 255 in (28, 29), i & 255   # branches inside the image need nothing
    sym = next(s for s in S if s[1] == 2)
    stn = S[sym[6]]
    for o in range(sym[4], sym[4] + sym[5], 16):
        a, v = struct.unpack_from("<II", e, o)
        name = e[stn[4] + a:].split(b"\0", 1)[0]
        if name == b"image_end": end = v
        if name == b"entry": assert v == 0
    assert end % 4 == 0 and end >= len(img)
    img += bytes(-len(img) % 4)
    open(out, "wb").write(struct.pack("<III", end, len(rel), len(img)) + struct.pack("<%dI" % len(rel), *rel) + img)
    if "clib" in out:                                   # where every library function is, for the C compiler
        names = {}
        for o in range(sym[4], sym[4] + sym[5], 16):
            a, v, z, info, oth, sh = struct.unpack_from("<IIIBBH", e, o)
            if info == 0x12: names[e[stn[4] + a:].split(b"\0", 1)[0].decode()] = v
        open("clib.sym", "w").write("".join("%s %d\n" % (n, names[n]) for n in sorted(names)))
    os.remove("player.elf")
    print(out, "image", len(img), "memory", end, "relocations", len(rel))

build("player.bin", "ti.c z80.c")
build("ceplayer.bin", "-DCE ce/ce.c ce/ez80.c")
build("clib.bin", "-DFILES clib.c")
# the player for Lua games: the Lua engine is not changed, so its files need names of their own from lua/inc
src = open("lua/prelude.lua", "rb").read()
open("lua/prelude.h", "w").write("static const char prelude[%d] = {%s};\n" % (len(src), ",".join(str(c - 256 if c > 127 else c) for c in src)))
core = "lapi lauxlib lbaselib lcode ldebug ldo lfunc lgc llex lmathlib lmem lobject lopcodes lparser lstate lstring lstrlib ltable ltablib ltm lvm lzio ldump lundump"
build("luaplayer.bin", "-DLUA -isystem lua/inc -Ilua -w lua/player.c lua/port.c lua/softfp.c " + " ".join("lua/%s.c" % n for n in core.split()))
