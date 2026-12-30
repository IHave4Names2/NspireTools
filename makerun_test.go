package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func putFiles(t *testing.T, d string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(d, n)), 0o755)
		if err := os.WriteFile(filepath.Join(d, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// a project that does what the first version could not follow
var bigProject = map[string]string{
	"Makefile": `include config.mk
SUBDIRS := engine assets
PROGRAMS := game editor
.PHONY: all sub $(SUBDIRS)
all: sub $(PROGRAMS:%=build/%.tns)

sub:
	@for d in $(SUBDIRS); do $(MAKE) -C $$d OPT=$(OPT) || exit 1; done

define program
$(1)_OBJS := $$(patsubst %.c,build/$(1)/%.o,$$(notdir $$(wildcard src/$(1)/*.c)))
build/$(1)/%.o: src/$(1)/%.c gen/version.h | build/$(1)
	$$(GCC) $$(GCCFLAGS) -DPROGRAM=\"$(1)\" -c $$< -o $$@
build/$(1):
	mkdir -p $$@
build/$(1).elf: $$($(1)_OBJS) build/level.o engine/libengine.a
	$$(LD) $$^ -o $$@ -Lengine -lengine
endef
$(foreach p,$(PROGRAMS),$(eval $(call program,$(p))))

build/level.o: assets/level.bin
	cd assets && arm-none-eabi-objcopy -I binary -O elf32-littlearm -B arm level.bin ../$@
gen/version.h: config.mk
	mkdir -p gen && echo "#define VERSION \"$(VERSION)\"" > $@
	@echo '#define YEAR 2026' >> $@
build/%.tns: build/%.elf
	genzehn --input $< --output $@.zehn --name "$* $(VERSION)"
	make-prg $@.zehn $@
	rm $@.zehn
upload:
	tilp build/game.tns
`,
	"config.mk":          "VERSION = 1.5\nOPT ?= 2\nGCC := nspire-gcc\nLD := nspire-ld\nGCCFLAGS = -marm -O$(OPT) -Wall -Iengine -Igen -Iassets\n",
	"engine/Makefile":    "CC = nspire-gcc\nAR = \"$(shell which arm-none-eabi-ar | head -1)\"\nCFLAGS = -O$(OPT) -marm -DENGINE\nOBJ = add.o mul.o\nlibengine.a: $(OBJ)\n\t$(AR) rcs $@ $^\n\tranlib $@\n",
	"engine/add.c":       "#ifndef ENGINE\n#error flags\n#endif\nint add(int a, int b) { return a + b; }\n",
	"engine/mul.c":       "int mul(int a, int b) { return a * b; }\n",
	"engine/engine.h":    "int add(int, int); int mul(int, int);\n",
	"assets/Makefile":    "all: pic.h level.bin words.h\npic.h: pic.dat\n\txxd -i $< > $@\nlevel.bin: one.txt two.txt\n\tcat $^ > $@\nwords.h: words.py one.txt\n\tpython3 words.py < one.txt > $@\n",
	"assets/words.py":    "import sys\nprint('static const char *words[] = {%s};' % ', '.join('\"%s\"' % w for w in sys.stdin.read().split()))\n",
	"assets/pic.dat":     "\x01\x02\x03Pic",
	"assets/one.txt":     "alpha beta ",
	"assets/two.txt":     "gamma",
	"src/game/main.c":    "#include <nspiretools.h>\n#include <engine.h>\n#include <version.h>\n#include <pic.h>\n#include <words.h>\nextern const char _binary_level_bin_start[], _binary_level_bin_end[];\nconst char *other(void);\nint main(void) {\n\tchar b[100];\n\tint n = sprintf(b, \"%s %s %d %d %d %s %s %d\", PROGRAM, VERSION, YEAR, add(2, mul(3, 4)), (int)pic_dat_len + pic_dat[1], words[1], other(), (int)(_binary_level_bin_end - _binary_level_bin_start));\n\tsave(b, n);\n\treturn 0;\n}\n",
	"src/game/other.c":   "const char *other(void) { return \"other\"; }\n",
	"src/editor/main.c":  "#include <nspiretools.h>\n#include <engine.h>\nint main(void) { char b[60]; save(b, sprintf(b, \"%s %d\", PROGRAM, add(1, 1))); return 0; }\n",
	"src/editor/note.md": "",
}

func TestMakeRun(t *testing.T) {
	d := t.TempDir()
	putFiles(t, d, bigProject)
	p, jobs, err := planProject(d)
	if err != nil || len(p.notes)+len(p.missing) > 0 || len(jobs) != 2 {
		t.Fatal(err, p.notes, p.missing, len(jobs))
	}
	if g, e := jobs[0], jobs[1]; g.name != "game" || e.name != "editor" || g.pack.name != "game 1.5" || g.folder != filepath.Join(d, "build") || len(g.plan) != 3 || len(g.libs) != 1 || len(g.libs[0].items) != 2 || !has(g.libs[0].items[0].flags, "-DENGINE") {
		t.Fatalf("%+v %+v", g, e)
	}
	run, err := p.ask()
	if err != nil || len(run) != 1 || run[0].args[0] != "python3" {
		t.Fatal(err, run)
	}
	say := func(string) {}
	p.do(context.Background(), false, say)
	if isFile(filepath.Join(d, "assets/words.h")) {
		t.Fatal("ran a program without a yes")
	}
	p, jobs, _ = planProject(d)
	if err := p.do(context.Background(), true, say); err != nil {
		t.Fatal(err)
	}
	read := func(f string) string { b, _ := os.ReadFile(filepath.Join(d, f)); return string(b) }
	if read("gen/version.h") != "#define VERSION \"1.5\"\n#define YEAR 2026\n" || read("assets/level.bin") != "alpha beta gamma" || !strings.HasPrefix(read("assets/words.h"), `static const char *words[] = {"alpha", "beta"};`) || read("assets/pic.h") != "unsigned char pic_dat[] = {\n  0x01, 0x02, 0x03, 0x50, 0x69, 0x63\n};\nunsigned int pic_dat_len = 6;\n" {
		t.Errorf("%q %q %q %q", read("gen/version.h"), read("assets/level.bin"), read("assets/words.h"), read("assets/pic.h"))
	}
	if q, _, _ := planProject(d); len(q.others) != 1 {
		t.Error("others")
	} else if run, _ := q.ask(); len(run) != 0 {
		t.Error("would run again", run)
	}
	// and now for real
	tc, sim := standin(t), simulator(t)
	s, err := openSDK(tc, filepath.Join(os.TempDir(), "nspiretools-sdk"))
	if err != nil {
		t.Fatal(err)
	}
	docs := t.TempDir()
	for i, want := range []string{"game 1.5 2026 14 8 beta other 16", "editor 2"} {
		j := jobs[i]
		j.work = filepath.Join(d, "obj")
		r, err := s.build(context.Background(), j, say)
		if err != nil {
			t.Fatal(err, r.notes)
		}
		os.WriteFile(filepath.Join(docs, j.name+".tns"), r.tns, 0o644)
		out, err := exec.Command(sim, docs, "/documents/"+j.name+".tns").CombinedOutput()
		if b, _ := os.ReadFile(filepath.Join(docs, j.name+".sav.tns")); string(b) != want {
			t.Errorf("%q %v %s", b, err, out)
		}
	}
}

func TestMakeOdd(t *testing.T) {
	plan := func(files map[string]string) (*planner, []*sdkJob, error) {
		d := filepath.Join(t.TempDir(), "in", "project")
		putFiles(t, d, files)
		return planProject(d)
	}
	main := "int main(void) { return 0; }\n"
	pic := "a.tns: a.o pic.h\n\tnspire-ld a.o -o a.elf\n\tgenzehn --input a.elf --output a.tns\npic.h: pic.png\n\tNoSuchConverter $< $@\n"
	// an empty submodule, and a tool that is not there
	p, _, _ := plan(map[string]string{"Makefile": pic, "a.c": main, "pic.png": "x", ".gitmodules": "[submodule \"x\"]\n\tpath = lib/x\n"})
	if len(p.notes) != 1 || !strings.Contains(p.notes[0], "lib/x") {
		t.Error(p.notes)
	}
	if _, err := p.ask(); err == nil || !strings.Contains(err.Error(), "NoSuchConverter") {
		t.Error(err)
	}
	// the same, but its result came with the project
	p, jobs, err := plan(map[string]string{"Makefile": pic, "a.c": main, "pic.png": "x", "pic.h": "y"})
	if run, e := p.ask(); err != nil || e != nil || len(run) != 0 || len(jobs) != 1 {
		t.Error(err, e, run)
	}
	// steps never write outside of the project
	p, _, _ = plan(map[string]string{"Makefile": "a.tns: a.o\n\techo hi > ../../outside.txt\n\tcp a.c ../stolen.c\n\tnspire-ld a.o -o a.elf\n\tgenzehn --input a.elf --output a.tns\n", "a.c": main})
	if err := p.do(context.Background(), true, func(string) {}); err != nil || len(p.notes) != 2 || isFile(filepath.Join(p.root, "../stolen.c")) || isFile(filepath.Join(p.root, "../../outside.txt")) {
		t.Error(err, p.notes)
	}
	// circles come to an end
	plan(map[string]string{"Makefile": "A = $(B)\nB = $(A)\nall: x\n\t$(MAKE) $(A)\nx: all\n", "a.c": main})
	// a library, old suffix rules, a missing file
	_, jobs, err = plan(map[string]string{"Makefile": "CC = nspire-gcc\nS = a.c\\\n  b.c\nlibx.a: $(S:.c=.o)\n\tarm-none-eabi-ar cr $@ $^\n.c.o:\n\t$(CC) -Os -c $< -o $@\n", "a.c": main, "b.c": ""})
	if err != nil || len(jobs) != 1 || !jobs[0].onlyLib || len(jobs[0].libs[0].items) != 2 {
		t.Error(err, len(jobs))
	}
	p, _, _ = plan(map[string]string{"Makefile": "a.tns: a.o gone.o\n\tnspire-ld $^ -o a.elf\n\tgenzehn --input a.elf --output a.tns\n%.o: %.c\n\tnspire-gcc -c $<\n", "a.c": main})
	if !has(p.missing, "gone.o") {
		t.Error(p.missing)
	}
}

// TestRealProjects reads projects of other people: REALPROJ is a folder of folders.
func TestRealProjects(t *testing.T) {
	if os.Getenv("REALPROJ") == "" {
		t.Skip("REALPROJ is not set")
	}
	l, _ := filepath.Glob(os.Getenv("REALPROJ") + "/*")
	for _, d := range l {
		p, jobs, err := planProject(d)
		t.Log("==", filepath.Base(d), err, "missing", p.missing, "notes", p.notes)
		for _, j := range jobs {
			t.Log("  ", j.name, len(j.plan), "files", len(j.libs), "libraries", j.ld, "in", p.short(j.folder), j.pack.name, j.onlyLib)
			if len(j.plan) > 0 {
				t.Log("     ", j.plan[0].flags)
			}
		}
		run, e := p.ask()
		t.Log("  ask", len(run), run, e)
		if os.Getenv("REALBUILD") == "" || err != nil {
			continue
		}
		s, _ := openSDK(standin(t), filepath.Join(os.TempDir(), "nspiretools-sdk"))
		if err := p.do(context.Background(), false, func(string) {}); err != nil {
			t.Log(err)
		}
		for _, j := range jobs {
			j.work = filepath.Join(os.TempDir(), "real-"+filepath.Base(d))
			r, err := s.build(context.Background(), j, func(string) {})
			t.Log("  built", j.name, len(r.tns), err)
			for i, n := range r.notes {
				if n.fatal && i < 200 {
					t.Log("    ", n.line(d))
				}
			}
		}
	}
}
