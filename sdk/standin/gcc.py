#!/usr/bin/env python3
"""Stands in for arm-none-eabi-gcc in the tests, where the real one is not at hand: clang compiles, lld links, and libc.a
is the small library in mini.c. STANDIN_NEWLIB is a folder with newlib's headers (newlib/libc/include)."""
import os, sys, subprocess, shlex
here = os.path.dirname(os.path.realpath(__file__))
def args(a):
    out = []
    for x in a:
        if x.startswith("@"): out += [w for w in shlex.split(open(x[1:]).read())]
        else: out.append(x)
    return out
a = args(sys.argv[1:])
if "-dumpfullversion" in a: print("13.3.1"); sys.exit(0)
T = ["--target=armv5te-none-eabi", "-mfloat-abi=soft", "-D_LDBL_EQ_DBL", "-D_HAVE_LONG_DOUBLE", "-D__NEWLIB__=4", "-D__NEWLIB_MINOR__=4"]
if "-c" in a:
    drop = {"-mno-thumb-interwork", "-fgcse-sm", "-fgcse-las", "-funsafe-loop-optimizations", "-fno-fat-lto-objects", "-frename-registers", "-fprefetch-loop-arrays", "-fmessage-length=0", "-fdiagnostics-color=never", "-funroll-loops", "-ffast-math"}
    a = ["-fno-caret-diagnostics" if x == "-fno-diagnostics-show-caret" else x for x in a if x not in drop]
    src = a[a.index("-c") + 1]
    cxx = src.endswith((".cpp", ".cc"))
    inc = ["-nostdinc", "-isystem", subprocess.check_output(["clang", "-print-resource-dir"], text=True).strip() + "/include", "-isystem", os.environ["STANDIN_NEWLIB"]]
    if cxx:
        v = sorted(os.listdir("/usr/include/c++"))[-1]
        inc = ["-nostdinc", "-isystem", os.environ.get("STANDIN_INC", here + "/inc"), "-isystem", "/usr/include/c++/" + v, "-isystem", "/usr/include/x86_64-linux-gnu/c++/" + v] + inc[1:]
        a += ["-fno-threadsafe-statics", "-D_GLIBCXX_HOSTED=1"]
    t = open(src, errors="replace").read()
    if "p15, 0, r15" in t:                          # clang has another name for the flags
        tmp = a[a.index("-o") + 1] + ".tmp" + os.path.splitext(src)[1]
        open(tmp, "w").write('#line 1 "%s"\n' % src + t.replace("p15, 0, r15", "p15, 0, apsr_nzcv"))
        a[a.index("-c") + 1] = tmp; a += ["-iquote", os.path.dirname(src)]
    if src.endswith("libsyscalls/stdlib.cpp"): a.append("-D__sync_synchronize=not_with_clang")
    r = subprocess.run(["clang++" if cxx else "clang"] + T + inc + a + ["-Wno-unused-command-line-argument"], capture_output=True, text=True)
    sys.stderr.write(r.stderr.replace(": warning: ", ": warning: "))
    sys.exit(r.returncode)
out, i = [], 0
while i < len(a):
    x = a[i]
    if x in ("-D", "-I", "-U"): i += 1
    elif x == "-T" or x == "-L" or x == "-o": out += [x, a[i + 1]]; i += 1
    elif x.startswith("-Wl,"): out += [w for w in x[4:].split(",") if w != "--pic-veneer"]
    elif x == "-lstdc++": out.append("-lsupc")
    elif x.startswith("-l") or not x.startswith("-"): out.append(x)
    i += 1
def gnu(out):
    """lld finds archive members in any order. GNU ld goes through them one after the other, so look for what it would say."""
    dirs = [here + "/lib"]; force = []; items = []; i = 0
    while i < len(out):
        x = out[i]
        if x == "-L": dirs.append(out[i + 1]); i += 1
        elif x in ("-T", "-o"): i += 1
        elif x == "-u": force.append(out[i + 1]); i += 1
        elif x.startswith("-L"): dirs.append(x[2:])
        elif x.startswith("-l"):
            items += [f for f in [d + "/lib" + x[2:] + ".a" for d in reversed(dirs)] if os.path.exists(f)][:1]
        elif x in ("--start-group", "--end-group"): items.append(x)
        elif not x.startswith("-"): items.append(x)
        i += 1
    # dirs later on the line count for libraries before them, too
    def syms(f):
        r, cur = [], None
        for l in subprocess.run(["llvm-nm", "-g", f], capture_output=True, text=True).stdout.split("\n"):
            w = l.split()
            if l.endswith(":"): cur = (l[:-1], {}); r.append(cur)
            elif w:
                if cur is None: cur = (f, {}); r.append(cur)
                cur[1][w[-1]] = w[-2]
        return r
    defined, undef, bad = {}, set(force), []
    def take(name, s):
        for n, k in s.items():
            if k == "U":
                if n not in defined: undef.add(n)
            elif k not in "wv":
                if k not in "WV" and defined.get(n, ("", "W"))[1] not in "WVC":
                    bad.append("ld: %s: multiple definition of `%s'; %s: first defined here" % (name, n, defined[n][0]))
                elif n not in defined or defined[n][1] in "WV" and k not in "WV": defined[n] = (name, k)
                undef.discard(n)
    used = set()
    def archive(f):
        hit = again = False
        while True:
            again = False
            for m, s in cache.setdefault(f, syms(f)):
                if (f, m) not in used and any(k not in "Uwv" and n in undef for n, k in s.items()):
                    used.add((f, m)); take(f + "(" + m + ")", s); again = hit = True
            if not again: return hit
    cache = {}; group = None
    for x in items:
        if x == "--start-group": group = []
        elif x == "--end-group":
            while any([archive(f) for f in group]): pass
            group = None
        elif x.endswith(".a"):
            if group is None: archive(x)
            else: group.append(x)
        else:
            for m, s in syms(x): take(x, s)
    return bad
bad = gnu(out)
if bad: print("\n".join(bad), file=sys.stderr); sys.exit(1)
r = subprocess.run(["ld.lld", "-m", "armelf", "-L", here + "/lib"] + out, capture_output=True, text=True)
t = r.stderr.replace("undefined symbol: ", "undefined reference to `")
for l in t.split("\n"):
    if "undefined reference to `" in l: l += "'"
    print(l, file=sys.stderr)
sys.exit(r.returncode)
