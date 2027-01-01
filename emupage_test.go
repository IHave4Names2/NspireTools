package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEmulators(t *testing.T) {
	seen := map[string]bool{}
	for i := range emulators {
		e := &emulators[i]
		if seen[e.id] || seen[e.folder] || len(e.files) == 0 || len(e.kinds) == 0 || !strings.HasPrefix(e.page, "https://") || e.get != "" && !strings.HasPrefix(e.get, "https://") || e.license == "" {
			t.Error(e.id)
		}
		seen[e.id], seen[e.folder] = true, true
		if e.get != "" { // what the link gives is found again
			ok := false
			for _, f := range e.files {
				ok = ok || strings.HasPrefix(strings.ToLower(filepath.Base(e.get)), f)
			}
			if !ok {
				t.Error(e.id, e.get)
			}
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	down := downloads()
	os.MkdirAll(down, 0o755)
	a, f, c := calcApp(t, 960, 540)
	a.settings = filepath.Join(t.TempDir(), "s", "settings.txt")
	a.calm(t)
	a.setPage(4)
	a.handle(input{})
	look := func() { a.emu.looked = time.Time{}; a.handle(input{}) }
	choose := func(id string) *emulator {
		for i := range emulators {
			if emulators[i].id == id {
				a.emu.sel, a.emu.msg = i, note{}
				a.handle(input{})
				return &emulators[i]
			}
		}
		t.Fatal(id)
		return nil
	}
	shots := os.Getenv("SHOTS")
	shot := func(n string) {
		if shots != "" {
			a.png(filepath.Join(shots, n), 1)
		}
	}
	shot("emu0.png")
	e := choose("gba")
	a.use("emuget")
	if f.link != e.get {
		t.Fatal(f.link)
	}
	prog := small(t, "int main() { return 0; }")
	// a web page with the right name is refused
	os.WriteFile(filepath.Join(down, "gpsp-2.0.tns"), bytes.Repeat([]byte("<html>"), 900), 0o644)
	look()
	a.use("emusend")
	if a.page != 4 || a.emu.msg.kind != 2 {
		t.Fatal(a.emu.msg)
	}
	shot("emu1.png")
	os.WriteFile(filepath.Join(down, "gpsp-2.0 (1).tns"), prog, 0o644)
	os.Chtimes(filepath.Join(down, "gpsp-2.0 (1).tns"), time.Now(), time.Now().Add(time.Hour))
	look()
	a.use("emusend")
	a.calm(t)
	if !bytes.Equal(c.files["/Emulators/GBA/_gpSP.tns"], prog) || a.page != 2 {
		t.Fatal(a.calc.log.String())
	}
	shot("emu2.png")
	// a .zip made on Windows, with a helper file and one to leave out
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, x := range map[string][]byte{"n64nsp-v2.4\\n64nsp.tns": prog, "n64nsp-v2.4\\roms.ini.tns": []byte("ini"), "x\\debug.tns": prog, "x\\README.txt": []byte("hi")} {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
		w.Write(x)
	}
	z.Close()
	b2 := append(b.Bytes(), 0)
	os.WriteFile(filepath.Join(down, "n64nsp-v2.4-calculator.zip"), b2[:len(b2)-1], 0o644)
	a.setPage(4)
	choose("n64")
	look()
	a.use("emusend")
	a.calm(t)
	if c.files["/Emulators/N64/n64nsp.tns"] == nil || string(c.files["/Emulators/N64/roms.ini.tns"]) != "ini" || c.files["/Emulators/N64/debug.tns"] != nil {
		t.Fatal(a.calc.log.String())
	}
	// games
	g := filepath.Join(home, "Homebrew.z64")
	os.WriteFile(g, []byte("rom"), 0o644)
	f.open = []string{g}
	a.setPage(4)
	a.handle(input{})
	a.use("emugames")
	a.calm(t)
	if string(c.files["/Emulators/N64/Homebrew.z64.tns"]) != "rom" {
		t.Fatal(a.calc.log.String())
	}
	a.setPage(4)
	a.handle(input{})
	f.open = []string{filepath.Join(down, "gpsp-2.0.tns")}
	a.use("emugames")
	if a.emu.msg.kind != 2 || a.page != 4 {
		t.Fatal(a.emu.msg)
	}
	// dropped ones find their emulator by themselves, several at once
	for _, n := range []string{"A.nes", "B.nes", "c.p8.png"} {
		p := filepath.Join(home, n)
		os.WriteFile(p, []byte(n), 0o644)
		a.addFile(p)
	}
	a.calm(t)
	if c.files["/Emulators/NES/A.nes.tns"] == nil || c.files["/Emulators/NES/B.nes.tns"] == nil || c.files["/ndless/fake08/p8carts/c.p8.png.tns"] == nil {
		t.Fatal(a.calc.log.String())
	}
	a.c = newCanvas(520, 330)
	a.setPage(4)
	a.setLook(1)
	choose("pkmini")
	shot("emu3.png")
	if len(c.faults) > 0 {
		t.Fatal(c.faults[0])
	}
}

// Real downloads, when they are there.
func TestEmulatorFiles(t *testing.T) {
	dir := os.Getenv("EMUDIR")
	if dir == "" {
		t.Skip()
	}
	found := findEmulators(dir)
	for i := range emulators {
		e := &emulators[i]
		if found[e.id] == "" {
			t.Log("--", e.id)
			continue
		}
		got, err := unpackEmulator(e, found[e.id])
		if err != nil {
			t.Error(e.id, err)
		}
		for n, b := range got {
			t.Log(e.id, n, len(b), isNative(b))
		}
	}
}
