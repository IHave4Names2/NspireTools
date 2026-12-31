package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// play runs a program for a while. press gets the time since the start.
func play(t *testing.T, name string, b []byte, root string, d time.Duration, during func(*simIO, time.Duration)) (*simIO, int32, error) {
	t.Helper()
	if root == "" {
		root = t.TempDir()
	}
	os.MkdirAll(filepath.Join(root, "documents"), 0o755)
	io := &simIO{began: time.Now()}
	done := make(chan bool)
	var code int32
	var err error
	go func() {
		code, err = simRun(io, b, root, "/documents/"+name+".tns", nil, false, 0)
		close(done)
	}()
	for start := time.Now(); ; {
		select {
		case <-done:
			savePic(io, name)
			return io, code, err
		case <-time.After(5 * time.Millisecond):
		}
		if s := time.Since(start); s > d {
			savePic(io, name)
			io.quit.Store(true)
		} else if during != nil {
			during(io, s)
		}
	}
}

func savePic(io *simIO, name string) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	io.mu.Lock()
	defer io.mu.Unlock()
	m := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for i, v := range io.screen {
		c := from565(v)
		m.Set(i%320, i/320, color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
	}
	f, _ := os.Create(filepath.Join(dir, "sim-"+name+".png"))
	png.Encode(f, m)
	f.Close()
}

func (io *simIO) differs() int {
	io.mu.Lock()
	defer io.mu.Unlock()
	seen := map[uint16]bool{}
	for _, v := range io.screen {
		seen[v] = true
	}
	return len(seen)
}

func TestSimGames(t *testing.T) {
	for _, f := range simExamples(t) {
		t.Run(filepath.Base(f), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out, msgs := b, []srcNote(nil)
			if !strings.HasSuffix(f, ".tns") {
				out, msgs = compileSource(langOf(f), titleOf(f), string(b), filepath.Dir(f))
			}
			if out == nil {
				t.Skip(msgs)
			}
			if !isNative(out) {
				g, err := luaFrom(out)
				if err != nil {
					t.Fatal(err)
				}
				out = buildLuaGame(titleOf(f), g)
			}
			io, code, err := play(t, titleOf(f), out, "", 3*time.Second, nil)
			t.Logf("code %d, %v, %d pictures, %.0f M instructions, %d colors, out %.200q", code, err, io.frames.Load(), float64(io.steps.Load())/1e6, io.differs(), io.out)
			if err != nil && err.Error() != "" {
				t.Fatal(err)
			}
			if io.frames.Load() < 1 || io.differs() < 2 {
				t.Fatal("nothing on the screen")
			}
		})
	}
}

func simExamples(t *testing.T) (out []string) {
	for _, p := range []string{"examples/*.c", "examples/*.lua", "examples/*.txt"} {
		l, _ := filepath.Glob(p)
		out = append(out, l...)
	}
	if x := os.Getenv("SIMFILES"); x != "" {
		out = strings.Split(x, ",")
	}
	return out
}

func BenchmarkSim(b *testing.B) {
	src := "int a[4096];\nint main(void){ unsigned s=1; for(int k=0;k<5000;k++) for(int i=0;i<4096;i++){ s=s*1103515245+12345; a[i]+=s>>16; if(a[i]&1) s^=a[(i*7)&4095]; } return s&1; }\n"
	out, msgs := compileSource(langC, "bench", src, b.TempDir())
	if out == nil {
		b.Fatal(msgs)
	}
	root := b.TempDir()
	for i := 0; i < b.N; i++ {
		io := &simIO{began: time.Now()}
		if _, err := simRun(io, out, root, "/documents/bench.tns", nil, false, 0); err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(io.steps.Load())/1e6/time.Since(io.began).Seconds(), "MIPS")
	}
}

func small(t *testing.T, src string) []byte {
	t.Helper()
	out, msgs := compileSource(langC, "t", src, t.TempDir())
	if out == nil {
		t.Fatal(msgs)
	}
	return out
}

func TestSimShell(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "documents")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(docs, "Game.tns"), small(t, "int main(void){ int n=5; clear(0xF800); show(); save(&n,4); return 0; }"), 0o644)
	src, _ := os.ReadFile("examples/shell.c")
	red := 0
	_, _, err := play(t, "shell", small(t, string(src)), root, 12*time.Second, func(io *simIO, d time.Duration) {
		io.rows[8].Store(0)
		if d > 3*time.Second && d%time.Second < 300*time.Millisecond {
			io.rows[8].Store(2) // enter
		}
		io.mu.Lock()
		if io.screen[0] == 0xF800 && io.screen[76000] == 0xF800 {
			red++
		}
		io.mu.Unlock()
	})
	if err == nil || err.Error() != "" {
		t.Error(err)
	}
	l, _ := filepath.Glob(filepath.Join(docs, "*"))
	if _, err := os.Stat(filepath.Join(docs, "Game.sav.tns")); err != nil {
		t.Error("the game was not started from the shell", red, l)
	}
}

func TestSimTrouble(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644)
	for _, c := range []struct{ src, want string }{
		{"int main(void){ int *p=0; return *p; }", "NULL"},
		{"int main(void){ void (*f)(void)=(void*)0x20000000; f(); return 0; }", "no program"},
		{"int a[4]; int main(void){ int i; for(i=0;;i++) a[i]=1; return 0; }", ""},
	} {
		_, code, err := play(t, "t", small(t, c.src), "", 3*time.Second, nil)
		t.Log(code, err)
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Error(c.src, code, err)
		}
	}
	m := &simMachine{simSystem: simSystem{root: "/r", cwd: "/documents"}}
	for in, want := range map[string]string{"../../../etc/passwd": "/r/etc/passwd", "a.tns": "/r/documents/a.tns", `A:\documents\b.tns`: "/r/documents/b.tns", "/documents/../../..": "/r", "./x/y": "/r/documents/x/y"} {
		if p, _ := m.real(in); p != filepath.FromSlash(want) {
			t.Error(in, p)
		}
	}
	// a pause holds the program, and its clock
	io := &simIO{began: time.Now()}
	io.pause.Store(true)
	go func() { time.Sleep(1500 * time.Millisecond); io.pause.Store(false) }()
	if _, err := simRun(io, small(t, "int main(void){ int i; for(i=0;i<9000000;i++); return 0; }"), root, "/documents/t.tns", nil, false, 0); err != nil || io.resting < 250*time.Millisecond {
		t.Error(err, io.resting)
	}
}
