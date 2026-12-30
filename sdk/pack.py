#!/usr/bin/env python3
"""Packs what the Write page needs to build programs with GCC into ../sdk.zip.
usage: pack.py NDLESS NSPIRE-IO ZLIB FREETYPE NSDL   (folders with the sources, from git clone --depth 1)
  https://github.com/ndless-nspire/Ndless   https://github.com/Vogtinator/nspire-io   https://github.com/madler/zlib
  https://github.com/freetype/freetype (VER-2-13-3)   https://github.com/hoffa/nSDL (only for its licence)
Files are copied as they are. What NspireTools changes is in ours/ and in the lines marked CHANGED here."""
import os, sys, zipfile
here = os.path.dirname(os.path.abspath(__file__))
nd, nio, zl, ft, nsdl = [os.path.abspath(a) for a in sys.argv[1:6]]
sdk = nd + "/ndless-sdk/"
out = {}
def put(name, data): out[name] = data if isinstance(data, bytes) else data.encode()
def copy(src, dst): put(dst, open(src, "rb").read())
def tree(src, dst, ext=None, skip=()):
    for d, dirs, files in os.walk(src):
        dirs.sort()
        for f in sorted(files):
            p = os.path.join(d, f); r = os.path.relpath(p, src).replace(os.sep, "/")
            if not os.path.islink(p) and (ext is None or f.endswith(ext)) and not any(r.startswith(s) for s in skip): copy(p, dst + r)

tree(sdk + "include", "include/", (".h", ".txt"))
tree(sdk + "libndls", "libndls/", (".c", ".cpp"))
tree(sdk + "libsyscalls", "libsyscalls/", (".c", ".cpp"))
for l in ("SDL", "SDL_gfx", "SDL_image"): copy(sdk + "lib/lib%s.a" % l, "lib/lib%s.a" % l)
tree(nio + "/include", "include/", (".h", ".hpp", ".ipp"))
tree(nio + "/common", "nspire-io/common/", (".c", ".h", ".cpp"))
tree(nio + "/arch-nspire", "nspire-io/arch-nspire/", (".c", ".h"))
for f in "adler32 compress crc32 deflate infback inffast inflate inftrees trees uncompr zutil gzclose gzlib gzread gzwrite".split(): copy("%s/%s.c" % (zl, f), "zlib/%s.c" % f)
for f in sorted(os.listdir(zl)):
    if f.endswith(".h"): copy(zl + "/" + f, ("include/" if f in ("zlib.h", "zconf.h") else "zlib/") + f)
tree(ft + "/include", "include/freetype2/", (".h",), ("dlg/",))
MODULES = "truetype type1 cff psaux psnames pshinter sfnt smooth raster".split()
for m in ["base"] + MODULES: tree(ft + "/src/" + m, "freetype/src/%s/" % m, (".c", ".h"))
# CHANGED: fewer font formats, and no packed fonts
put("include/freetype2/freetype/config/ftmodule.h", "/* changed for NspireTools: fewer modules */\n" + "".join("FT_USE_MODULE( %s )\n" % m for m in (
    "FT_Driver_ClassRec, tt_driver_class", "FT_Driver_ClassRec, t1_driver_class", "FT_Driver_ClassRec, cff_driver_class", "FT_Module_Class, psaux_module_class",
    "FT_Module_Class, psnames_module_class", "FT_Module_Class, pshinter_module_class", "FT_Module_Class, sfnt_module_class",
    "FT_Renderer_Class, ft_smooth_renderer_class", "FT_Renderer_Class, ft_raster1_renderer_class")))
k = "include/freetype2/freetype/config/ftoption.h"
o = out[k].decode()
for w in ("FT_CONFIG_OPTION_USE_LZW", "FT_CONFIG_OPTION_USE_ZLIB"):
    assert "\n#define " + w + "\n" in o
    o = o.replace("\n#define " + w + "\n", "\n/* changed for NspireTools: #define " + w + " */\n")
put(k, o)
# the start code, the linker script and the easy functions
tree(here + "/ours", "")
out["include/nspiretools.h"] = out.pop("nspiretools.h")
for f in ("clib.c", "plat_nspire.c", "plat.h", "fonts.h"): copy(here + "/../runner/" + f, "nt/" + f)
for s in "colors dialog helloworld-cpp helloworld-sdl newlib newlib-c++ ngc particles".split():
    tree(sdk + "samples/" + s, "samples/%s/" % s, (".c", ".h", ".cpp", ".html", "Makefile"))
copy(sdk + "samples/LICENSE.txt", "samples/LICENSE.txt")
copy(nd + "/Mozilla-Public-License-v1.1.html", "licences/Ndless MPL 1.1.html")
copy(nio + "/LICENSE", "licences/nspire-io LGPL 3.txt")
copy(zl + "/LICENSE", "licences/zlib.txt")
copy(ft + "/docs/FTL.TXT", "licences/FreeType FTL.txt")
copy(nsdl + "/COPYING", "licences/SDL LGPL 2.1.txt")
put("licences/READ ME.txt", """What NspireTools hands to GCC, and whose it is

Ndless SDK: libndls, libsyscalls, headers   Mozilla Public License 1.1; samples, headers and start code are public domain
                                            https://github.com/ndless-nspire/Ndless
nspire-io                                   GNU LGPL 3            https://github.com/Vogtinator/nspire-io
nSDL, SDL_gfx, SDL_image (ready-made .a)    GNU LGPL 2.1, zlib    the source is at https://github.com/hoffa/nSDL
zlib                                        zlib licence          https://zlib.net
FreeType                                    FreeType Project Licence, https://freetype.org; with fewer modules than the original
nt, system                                  NspireTools, from Ndless; Mozilla Public License 1.1 and public domain

A program only contains the libraries it uses. If you give a program with SDL or nspire-io to other people, the LGPL asks
you to say so, to include the licence, and to let them link it with another version of the library: giving the source is enough.
""")
with zipfile.ZipFile(here + "/../sdk.zip", "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for n in sorted(out):
        i = zipfile.ZipInfo(n, (2026, 12, 30, 0, 0, 0)); i.compress_type = zipfile.ZIP_DEFLATED; i.external_attr = 0o644 << 16
        z.writestr(i, out[n])
print(len(out), "files", sum(map(len, out.values())), "bytes, packed", os.path.getsize(here + "/../sdk.zip"))
