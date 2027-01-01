package main

import (
	"archive/zip"
	"bytes"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackup(t *testing.T) {
	a, f, c := calcApp(t, 960, 540)
	dir := t.TempDir()
	c.dirs["/Empty"] = true
	c.files["/Games/Größe & co (1).tns"] = []byte("name")
	c.files["/Games/none.tns"] = nil
	big := make([]byte, 700000)
	rand.New(rand.NewSource(1)).Read(big)
	c.files["/Games/Old/big.tns"] = big
	a.setPage(2)
	a.calm(t)
	if !a.calc.on {
		t.Fatal(a.calc.log.String())
	}
	if d := os.Getenv("SHOTS"); d != "" {
		a.png(filepath.Join(d, "backup0.png"), 1)
		old := a.c
		a.c = newCanvas(520, 330)
		a.handle(input{})
		a.png(filepath.Join(d, "backup1.png"), 2)
		a.c = old
	}
	want, dirs := maps.Clone(c.files), maps.Clone(c.dirs)
	same := func() {
		t.Helper()
		for p, b := range want {
			if got, ok := c.files[p]; !ok || !bytes.Equal(got, b) {
				t.Fatal("not as before", p, ok, len(got), a.calc.log.String())
			}
		}
		for d := range dirs {
			if !c.dirs[d] {
				t.Fatal("no folder", d)
			}
		}
	}
	f.saveAs = filepath.Join(dir, "all.zip")
	a.use("calcbackup")
	a.calm(t)
	if s := a.calc.log.String(); !strings.Contains(s, "Backed up 7 files") {
		t.Fatal(s)
	}
	if n, err := checkBackup(f.saveAs); n != 7 || err != nil {
		t.Fatal(n, err)
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "*")); len(l) != 1 {
		t.Fatal(l)
	}
	do := func(button string) {
		t.Helper()
		f.open = []string{filepath.Join(dir, "all.zip")}
		a.use("calcrestore")
		if a.modal == nil {
			t.Fatal(a.calc.log.String())
		}
		if d := os.Getenv("SHOTS"); d != "" {
			a.png(filepath.Join(d, "backup2.png"), 1)
		}
		a.use(button)
		a.calm(t)
	}
	do("modal0")
	if s := a.calc.log.String(); !strings.Contains(s, "Nothing to restore") {
		t.Fatal(s)
	}
	// after a reset
	c.files, c.dirs = map[string][]byte{}, map[string]bool{"/": true}
	do("modal0")
	same()
	// a newer save stays with Only missing, and goes with Replace all; other files always stay
	c.files["/Notes.tns"] = []byte("newer")
	c.files["/New.tns"] = []byte("new")
	delete(c.files, "/Games/Tetris.tns")
	do("modal0")
	if string(c.files["/Notes.tns"]) != "newer" || c.files["/Games/Tetris.tns"] == nil {
		t.Fatal(a.calc.log.String())
	}
	do("modal1")
	same()
	if string(c.files["/New.tns"]) != "new" {
		t.Fatal("other file")
	}
	do("modal2") // cancel
	// no room
	delete(c.files, "/Games/Old/big.tns")
	c.free = 1000
	a.refreshCalc()
	a.calm(t)
	do("modal0")
	if s := a.calc.log.String(); !strings.Contains(s, "free") || c.files["/Games/Old/big.tns"] != nil {
		t.Fatal(s)
	}
	c.free = 50 << 20
	a.refreshCalc()
	a.calm(t)
	// a damaged backup changes nothing
	b, _ := os.ReadFile(f.saveAs)
	b[len(b)/2] ^= 0x55
	os.WriteFile(f.saveAs, b, 0o644)
	before := len(c.files)
	do("modal1")
	if s := a.calc.log.String(); !strings.Contains(s, "damaged") || len(c.files) != before {
		t.Fatal(s)
	}
	// some other .zip
	var other bytes.Buffer
	z := zip.NewWriter(&other)
	z.Create("x.txt")
	z.Close()
	os.WriteFile(filepath.Join(dir, "x.zip"), other.Bytes(), 0o644)
	f.open = []string{filepath.Join(dir, "x.zip")}
	a.use("calcrestore")
	if s := a.calc.log.String(); a.modal != nil || !strings.Contains(s, "not a backup") {
		t.Fatal(s)
	}
	// the cable comes out: the older backup is still there
	os.WriteFile(f.saveAs, []byte("older"), 0o644)
	c.cutAfter = c.writes + 60
	a.use("calcbackup")
	a.calm(t)
	if s := a.calc.log.String(); !strings.Contains(s, "No backup was made") {
		t.Fatal(s)
	}
	if b, _ := os.ReadFile(f.saveAs); string(b) != "older" {
		t.Fatal("lost the older backup")
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(l) != 0 {
		t.Fatal(l)
	}
	if len(c.faults) > 0 {
		t.Fatal(c.faults[0])
	}
}
