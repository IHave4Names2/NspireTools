package main

import (
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCompilers(t *testing.T) {
	for _, f := range []string{"examples/catch.c", "examples/ball.lua", "examples/guess.txt"} {
		b, _ := os.ReadFile(f)
		out, msgs := compileSource(langOf(f), titleOf(f), string(b), "")
		if out == nil || len(msgs) > 0 {
			t.Fatal(f, msgs)
		}
		if !madeByUs(out) && !nativeByUs(out) {
			t.Fatal(f, "not recognized")
		}
	}
	for i, h := range helpText {
		if len(h) < 300 || i == 0 && !strings.Contains(h, "getkey") {
			t.Fatal("help")
		}
	}
	for src, line := range map[string]int{"int main() {\n int a;\n a = 5\n}": 3, "int main() { x = 1; }": 1, "\n\nint main() {": 3, "int f(void) { return 1; }": 0, "#include \"no.h\"\nint main() {}": 1} {
		out, m := compileSource(langC, "t", src, "")
		if out != nil || m[0].line != line || !m[0].fatal {
			t.Errorf("%q: %v", src, m)
		}
	}
	if _, m := compileSource(langLua, "t", "x = 1\ny = (2\nz=3", ""); len(m) != 1 || m[0].line != 3 {
		t.Error(m)
	}
}

// Damaged programs must give an answer, never crash or hang.
func TestMangledSource(t *testing.T) {
	c, _ := os.ReadFile("examples/catch.c")
	srcs := []string{string(c), "struct A { int x, y[3]; struct A *n; } a = {1, {2, 3}, &a}; typedef int (*F)(int); enum { P, Q = 5 };\n#define M(a, b) ((a) + (b))\n" +
		"int f(int x) { switch (x) { case 1: return 2; default: goto e; } e: return x ? M(x, 2) : -1; }\nint main() { F g = f; float q = 1.5; char s[] = \"ab\\n\"; for (int i = 0; i < 3; i++) { a.y[i] += g(i) * q; s[0]++; } return sizeof(struct A) + *s; }"}
	r := rand.New(rand.NewSource(1))
	words := []string{"{", "}", "(", ")", "[", "]", ";", "*", "&", "=", "int", "struct", "A", "0", "1", "-1", "99999999", "#define M M", "#if", "\n", "\"", "'", ",", "?", ":", "->", ".", "sizeof", "float", "f", "main", "...", "case", "static", "void", "\n#define X(a) a a\n", "{ 0 }"}
	for i := 0; i < 3000; i++ {
		s := srcs[r.Intn(2)]
		for k := r.Intn(4) + 1; k > 0; k-- {
			a := r.Intn(len(s))
			b := min(len(s), a+r.Intn(12))
			s = s[:a] + words[r.Intn(len(words))] + s[b:]
		}
		start := time.Now()
		if out := compileC(s, nil); strings.Contains(out.err, "inside the compiler") || out.program == nil && out.err == "" {
			t.Fatalf("%s\n%s", out.err, s)
		}
		if time.Since(start) > 3*time.Second {
			t.Fatal("slow", s)
		}
	}
	for _, s := range []string{strings.Repeat("(", 100000), "int main(){" + strings.Repeat("{", 100000), "int a = " + strings.Repeat("-", 100000) + "1;", "int main(){return 1" + strings.Repeat("+1", 200000) + ";}",
		"int " + strings.Repeat("*", 100000) + "p; int main(){}", "int x; int main(){x=x" + strings.Repeat("+x", 50000) + ";}", "#define A B B\n#define B C C\n#define C D D\n#define D E E\nint main(){A;}"} {
		compileC(s, nil)
		checkLua(s)
	}
}

// Names of newer library functions must stay free for programs that use them for something else.
func TestOwnNames(t *testing.T) {
	for _, s := range []string{
		"int run(int a) { return a * 2; }\nint blend; int screen[4];\nvoid remove(int i) { blend = i; }\nstruct game { int x; } g;\nint main() { int filesize = run(4); remove(filesize); g.x = screen[1]; return blend; }",
		"#define EOF 0\n#define SEEK_END 9\nint keys; int main() { char *documents = \"x\"; keys = SEEK_END; text(0, 0, documents, EOF); return 0; }",
		"typedef struct { int a; } FILE; FILE f; int main() { f.a = 2; return f.a; }",
	} {
		if out, m := compileSource(langC, "t", s, ""); out == nil {
			t.Error(m, s)
		}
	}
}

func TestShellCompiles(t *testing.T) {
	src := shellSource("Mine \"\\ x", &looks[1])
	out, msgs := compileSource(langC, "Mine", src, "")
	if out == nil || len(msgs) > 0 || !isShell(out) || !strings.Contains(src, `"Mine '' x"`) || strings.Contains(src, "0x3C7F, 0xFFFF, 0x9D17") {
		t.Fatal(msgs)
	}
	i := strings.Index(helpText[langC], "    char name[256]")
	j := strings.Index(helpText[langC], "  Code on the Shell page")
	if out, m := compileSource(langC, "t", helpText[langC][i:j], ""); out == nil || len(m) > 0 {
		t.Fatal("the example in the help", m)
	}
}

func TestBracket(t *testing.T) {
	a, b := newCanvas(6, 8), newCanvas(6, 8)
	a.text(0, 0, "[", 1)
	b.text(0, 0, "θ", 1)
	same, n := true, 0
	for i := range a.pix {
		same = same && a.pix[i] == b.pix[i]
		n += int(a.pix[i])
	}
	if same || n < 8 {
		t.Fatal("[ looks like theta")
	}
}
