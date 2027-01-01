package main

import (
	"archive/zip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// standin gives a compiler for the tests: a real arm-none-eabi-gcc if there is one, or clang dressed up as one (sdk/standin).
func standin(t *testing.T) *toolchain {
	t.Helper()
	if tc := findGCC(os.Getenv("GCC_DIR"), ""); tc != nil {
		return tc
	}
	if os.Getenv("STANDIN_NEWLIB") == "" {
		t.Skip("no arm-none-eabi-gcc, and STANDIN_NEWLIB does not say where newlib's headers are")
	}
	d := filepath.Join(os.TempDir(), "nspiretools-standin")
	if out, err := exec.Command("sdk/standin/build.sh", d).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	tc := findGCC(d, "")
	if tc == nil {
		t.Fatal("not found")
	}
	return tc
}

func simulator(t *testing.T) string {
	t.Helper()
	sim := filepath.Join(t.TempDir(), "sim")
	if out, err := exec.Command("gcc", "-O2", "-w", "runner/sim.c", "-lz", "-o", sim).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, out)
	}
	return sim
}

func TestSDKBuild(t *testing.T) {
	tc := standin(t)
	sim := simulator(t)
	base := filepath.Join(os.TempDir(), "nspiretools-sdk")
	shots := os.Getenv("SHOTS")
	if shots == "" {
		shots = t.TempDir()
	}
	if os.Getenv("KEEPSDK") == "" {
		os.RemoveAll(base)
	}
	s, err := openSDK(tc, base)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	say := func(string) {}
	docs := t.TempDir()
	run := func(name string, tns []byte, ev ...string) string {
		t.Helper()
		os.WriteFile(filepath.Join(docs, name+".tns"), tns, 0o644)
		ev = append([]string{docs, "/documents/" + name + ".tns"}, ev...)
		c := exec.Command(sim, ev...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v %s", name, err, out)
		}
		alsoInApp(t, name, tns, docs)
		return string(out)
	}
	one := func(name, file, src string, easy bool) (*sdkResult, error) {
		d := t.TempDir()
		f := filepath.Join(d, file)
		os.WriteFile(f, []byte(src), 0o644)
		return s.build(ctx, &sdkJob{dir: d, work: filepath.Join(d, "obj"), sources: []string{f}, name: name, easy: easy, flags: []string{"-O2", "-marm", "-Wall"}, cxx: []string{"-fno-rtti"}}, say)
	}
	must := func(r *sdkResult, err error) []byte {
		t.Helper()
		if err != nil {
			n := ""
			for _, x := range r.notes {
				n += x.line("") + "\n"
			}
			t.Fatalf("%v\n%s", err, n)
		}
		return r.tns
	}
	shot := func(n string) string { return "30:shot=" + filepath.Join(shots, n+".rgb") }
	// the easy functions, in C without any #include
	run("catch", must(one("catch", "catch.c", exampleC, true)), shot("sdk-catch"), "31:+1,0x1C,0x80", "40:-1,0,0")
	// C++ with everything the small compiler cannot do
	run("cpp", must(one("cpp", "cpp.cpp", exampleCpp, false)), shot("sdk-cpp"), "31:+1,0x1C,0x80", "40:-1,0,0")
	// what comes from the C++ library, and memory for things with a big alignment
	run("cpplib", must(one("cpplib", "cpplib.cpp", `#include <cstdlib>
#include <memory>
#include <vector>
#include <nspiretools.h>
struct alignas(32) Wide { int v[8]; };
static int ended;
struct End { ~End() { ended++; save(&ended, sizeof ended); } } atEnd;
int main() {
	std::vector<int> v;
	for (int i = 0; i < 1000; i++) v.push_back(i);
	std::unique_ptr<Wide> w(new Wide), w2(new Wide);
	void *p = realloc(malloc(10), 5000);
	int ok = v[999] == 999 && !((unsigned)w.get() & 31) && !((unsigned)w2.get() & 31) && p;
	free(p);
	ended = ok ? 100 : 200;
	return 0;
}
`, false)))
	if b, _ := os.ReadFile(filepath.Join(docs, "cpplib.sav.tns")); len(b) != 4 || b[0] != 101 {
		t.Error("C++ library", b)
	}
	// a crash in a file that GCC built names the line, also when a library function was called with a bad address
	crash := must(one("crash", "crash.cpp", "#include <string.h>\n#include <nspiretools.h>\nint main() {\n\tclear(WHITE);\n\tchar *p = (char *)load;\n\tp = 0;\n\tstrcpy(p + 4, myself());\n\treturn 0;\n}\n", false))
	if _, _, err := play(t, "crash", crash, "", 3*time.Second, nil); err == nil || !strings.Contains(err.Error(), "near line 7 of crash.cpp") {
		t.Error("line of a crash", err)
	}
	// message boxes
	box := must(one("box", "box.c", "#include <libndls.h>\nint main(void) {\n  int n = show_msgbox_2b(\"Title\", \"Do you want to play this game again, or go back to the menu?\", \"Again\", \"Menu\");\n  return n * 10;\n}\n", false))
	if io, code, err := play(t, "box", box, "", 3*time.Second, func(io *simIO, d time.Duration) {
		if b := io.message(); b != nil && d > 100*time.Millisecond {
			if b.title != "Title" || len(b.buttons) != 2 || b.buttons[1] != "Menu" {
				t.Error(b.title, b.buttons)
			}
			b.pick(io, 2)
		}
	}); err != nil || code != 20 {
		t.Error("message box", code, err, io.frames.Load())
	}
	if b := os.Getenv("SHOTS"); b != "" {
		os.WriteFile(filepath.Join(b, "box.tns"), box, 0o644)
	}
	// assembly
	run("asm", must(one("asm", "asm.S", exampleAsm, false)), shot("sdk-asm"), "31:+1,0x1C,0x80", "40:-1,0,0")
	// the start of an SDL project
	run("sdl", must(one("sdl", "sdl.c", sdlMain, false)), shot("sdk-sdl"), "60:+1,0x1C,0x80", "90:-1,0,0")
	// the libraries that are only built when a program includes them
	run("libs", must(one("libs", "libs.c", `#include <ft2build.h>
#include FT_FREETYPE_H
#include <zlib.h>
#include <nspiretools.h>
static double third = 1 / 3.0;
int main(void) {
	FT_Library lib;
	unsigned char in[600], out[700], back[600];
	uLongf n = sizeof out, m = sizeof back;
	for (int i = 0; i < 600; i++) in[i] = i % 7;
	int ft = FT_Init_FreeType(&lib), z = compress(out, &n, in, 600), y = uncompress(back, &m, out, n);
	clear(WHITE);
	textf(10, 10, BLACK, "FreeType %d zlib %d %d %d %d crc %08x third %.12f", ft, z, y, (int)m, memcmp(in, back, 600), (unsigned)crc32(0, in, 600), third);
	save(back, (ft | z | y | (n > 100) | (m != 600)) ? 1 : 7);
	getkey();
	return 0;
}
`, false)), shot("sdk-libs"), "60:+1,0x1C,0x80", "90:-1,0,0")
	if b, _ := os.ReadFile(filepath.Join(docs, "libs.sav.tns")); len(b) != 7 {
		t.Error("libraries", len(b))
	}
	// mistakes
	r, err := one("bad", "bad.c", "#include <libndls.h>\nint main(void) {\n  int x = ;\n  return 0;\n}\n", false)
	if err == nil || len(r.notes) == 0 || r.notes[0].srcNote.line != 3 || !r.notes[0].fatal {
		t.Error(err, r.notes)
	}
	r, err = one("bad", "bad.c", "void nowhere(void);\nint main(void) { nowhere(); return 0; }\n", false)
	if err == nil || len(r.notes) == 0 || r.notes[0].text != "nothing defines nowhere" {
		t.Error(err, r.notes)
	}
	// the SDK's own samples, from their Makefiles
	list := []string{"colors", "helloworld-cpp", "helloworld-sdl", "particles", "dialog", "newlib"}
	if os.Getenv("STANDIN_NEWLIB") == "" { // things that only the real GCC knows
		list = append(list, "ngc", "newlib-c++")
	}
	for _, n := range list {
		dir := filepath.Join(s.root, "samples", n)
		p, jobs, err := planProject(dir)
		if err != nil || len(p.notes)+len(p.missing) > 0 || len(jobs) != 1 || !jobs[0].planned {
			t.Fatal(n, err, p.notes, p.missing, len(jobs))
		}
		j := jobs[0]
		j.work = filepath.Join(base, "obj-"+n)
		start := time.Now()
		b := must(s.build(ctx, j, say))
		t.Log(n, len(b), j.plan[0].flags, j.ld, j.pack.name, time.Since(start))
		if n == "dialog" || n == "ngc" { // draws with the calculator's own system
			continue
		}
		at := shot("sdk-" + n)
		if n == "helloworld-sdl" {
			at = "end:" + strings.TrimPrefix(at, "30:")
		}
		out := run(n, b, at, "40:+1,0x1C,0x80", "80:-1,0,0", "120:+1,0x1C,0x80", "160:-1,0,0")
		if n == "newlib-c++" { // it asks for a name
			continue
		}
		if !strings.Contains(out, "returned 0") {
			t.Error(n, out)
		}
	}
}

func TestMakefile(t *testing.T) {
	d := t.TempDir()
	w := func(n, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(d, n)), 0o755)
		os.WriteFile(filepath.Join(d, n), []byte(s), 0o644)
	}
	w("src/main.c", "")
	w("src/a b/not.txt", "")
	w("src/draw.cpp", "")
	w("src/fast.S", "")
	w("old/unused.c", "")
	w("Makefile", `DEBUG = FALSE
GCCFLAGS := -Wall -Werror -I include \
	-DNAME="\"Tower\""
ifeq ($(DEBUG),FALSE)
	GCCFLAGS += -Os
else
	GCCFLAGS += -O0 -g
endif
ifdef NOTHING
GCCFLAGS += -DNO
endif
SRC = $(wildcard src/*.c) $(shell find src -name \*.cpp) # note
OBJS = $(SRC:.c=.o)
OBJS := $(patsubst %.cpp,obj/%.o,$(OBJS)) src/fast.o
EXE = Tower
all: $(EXE).tns
%.o: %.c
	nspire-gcc $(GCCFLAGS) -wrapper evil,x -B. -specs=bad -fplugin=x.so -c $< -o $@
obj/%.o: %.cpp
	@nspire-g++ $(GCCFLAGS) -std=c++11 -c $< -o $@
src/fast.o: src/fast.S
	nspire-as -c $< -o $@
$(EXE).elf: $(OBJS)
	nspire-ld $^ -o $@ -Wl,--nspireio,--gc-sections -lSDL -T evil.ld
$(EXE).tns: $(EXE).elf
	genzehn --input $^ --output $@.zehn --name "Tower One" --author=Me --version 3 --uses-lcd-blit true --240x320-support false
clean:
	rm -rf /
`)
	p, jobs, err := planProject(d)
	if err != nil || len(p.notes) > 0 || len(jobs) != 1 {
		t.Fatal(err, p.notes, len(jobs))
	}
	j := jobs[0]
	inc := filepath.ToSlash(filepath.Join(d, "include"))
	var src []string
	for _, f := range j.plan {
		r, _ := filepath.Rel(d, f.src)
		src = append(src, filepath.ToSlash(r))
	}
	if !reflect.DeepEqual(src, []string{"src/main.c", "src/draw.cpp", "src/fast.S"}) {
		t.Error(src)
	}
	if !reflect.DeepEqual(j.plan[0].flags, []string{"-Wall", "-I", inc, `-DNAME="Tower"`, "-Os"}) {
		t.Errorf("%q", j.plan[0].flags)
	}
	if !reflect.DeepEqual(j.plan[1].flags, []string{"-Wall", "-I", inc, `-DNAME="Tower"`, "-Os", "-std=c++11"}) {
		t.Errorf("%q", j.plan[1].flags)
	}
	if !reflect.DeepEqual(j.ld, []string{"--nspireio", "-Wl,--gc-sections", "-lSDL"}) {
		t.Errorf("%q", j.ld)
	}
	if j.name != "Tower" || j.pack.name != "Tower One" || j.pack.author != "Me" || j.pack.version != 3 || !*j.pack.blit || *j.pack.hww {
		t.Errorf("%+v", j.pack)
	}
}

func TestGCCNotes(t *testing.T) {
	n := gccNotes("In file included from a.c:1:\nC:/My Games/a.c:12:5: error: expected ';' before 'x'\nC:/My Games/a.c:12:5: note: here\nb.c:3:1: warning: unused\n"+
		"c:/gcc/bin/ld.exe: a.o: in function `main':\na.c:(.text+0x10): undefined reference to `jump'\na.c:(.text+0x18): undefined reference to `jump'\ncollect2.exe: error: ld returned 1 exit status\nld: cannot find -lfoo: No such file\n", "/p")
	if len(n) != 4 || n[0].srcNote.line != 12 || !n[0].fatal || n[1].fatal || n[2].text != "nothing defines jump" || !strings.Contains(n[3].text, "foo") {
		t.Errorf("%+v", n)
	}
	if d := depFiles("a.o: C:/My\\ Games/a.c \\\r\n C:/x/b.h\n"); !reflect.DeepEqual(d, []string{"C:/My Games/a.c", "C:/x/b.h"}) {
		t.Error(d)
	}
}

func TestGCCZip(t *testing.T) {
	asWindows(t)
	d := t.TempDir()
	z := filepath.Join(d, "arm-gnu-toolchain-14.2.rel1-mingw-w64-x86_64-arm-none-eabi.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	top := "arm-gnu-toolchain-14.2.rel1/"
	for _, n := range []string{"bin/arm-none-eabi-gcc", "bin/arm-none-eabi-gdb", "arm-none-eabi/lib/libc.a", "arm-none-eabi/lib/thumb/v7-m/nofp/libc.a", "arm-none-eabi/lib/thumb/nofp/libc.a", "arm-none-eabi/lib/arm/v5te/softfp/libc.a",
		"arm-none-eabi/include/c++/14.2.1/vector", "arm-none-eabi/include/c++/14.2.1/arm-none-eabi/thumb/v8-a/x.h", "arm-none-eabi/include/machine/arm-features.h", "lib/gcc/arm-none-eabi/14.2.1/libgcc.a", "share/doc/x.pdf"} {
		h := &zip.FileHeader{Name: top + n, Method: zip.Deflate}
		h.SetMode(0o755)
		o, _ := w.CreateHeader(h)
		o.Write([]byte("#!/bin/sh\necho 14.2.1\n"))
	}
	w.Close()
	f.Close()
	if g := findGCCZip(d); g == "" && exeName("x") == "x" {
		t.Fatal("zip not seen")
	}
	to := filepath.Join(d, "gcc")
	tc, err := installGCC(context.Background(), z, to, func(int) {})
	if err != nil || tc.version != "14.2.1" {
		t.Fatal(err, tc)
	}
	var got []string
	for _, n := range projectFiles(to) {
		got = append(got, strings.TrimPrefix(n, top))
	}
	if want := []string{"arm-none-eabi/include/c++/14.2.1/vector", "arm-none-eabi/include/machine/arm-features.h", "arm-none-eabi/lib/libc.a", "arm-none-eabi/lib/thumb/nofp/libc.a", "bin/arm-none-eabi-gcc", "lib/gcc/arm-none-eabi/14.2.1/libgcc.a"}; !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
	if _, err := installGCC(context.Background(), filepath.Join(d, "nothing.zip"), to, nil); err == nil || !isFile(tc.tool("gcc")) {
		t.Error("a bad zip must not take the old one away", err)
	}
}

// alsoInApp runs the same program in the app's own tester, and leaves it with esc.
func alsoInApp(t *testing.T, name string, tns []byte, docs string) {
	t.Helper()
	root := t.TempDir()
	os.CopyFS(filepath.Join(root, "documents"), os.DirFS(docs))
	io, code, err := play(t, name, tns, root, 8*time.Second, func(io *simIO, d time.Duration) {
		v := uint32(0)
		if d > 1200*time.Millisecond && d%(400*time.Millisecond) > 200*time.Millisecond {
			v = 0x80
		}
		io.rows[0x1C/2].Store(v)
		io.mu.Lock()
		if io.box != nil {
			io.box.answer = 1
		}
		io.mu.Unlock()
	})
	if err != nil {
		t.Errorf("%s in the app: %q, %d pictures, printed %q", name, err, io.frames.Load(), io.out)
	}
	t.Logf("%s in the app: returned %d, %d pictures, %d colors, %.0f M instructions, printed %.80q", name, code, io.frames.Load(), io.differs(), float64(io.steps.Load())/1e6, io.out)
}
