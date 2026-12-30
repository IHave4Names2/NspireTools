package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMakeCard fills a folder like a calculator's documents, for runner/sim: CARD=/tmp/card go test -run MakeCard
func TestMakeCard(t *testing.T) {
	dir := os.Getenv("CARD")
	if dir == "" {
		t.Skip()
	}
	put := func(name string, b []byte) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := testApp(960, 540)
	put("shell.tns", buildShell("Cartridge", a.l))
	put("shellcas.tns", buildShell("My Games", &looks[1]))
	src, _ := os.ReadFile("examples/catch.c")
	out, _ := compileSource(langC, "Catch", string(src), "")
	for i, n := range []string{"Catch the Stars", "Tower Wizard", "Pack Opener", "Star Miner", "Ball", "Dungeon Dash", "Dodge", "Moon Farm", "Number Quest", "Road Race"} {
		b := buildZehn(playerBin, n, []byte{1, 2, 3, 4})
		if n == "Tower Wizard" {
			g := &shellGame{lab: &label{title: n}}
			paintWizard(g)
			b = withLabel(b, g.lab)
		} else if i%4 != 3 {
			b = withLabel(b, autoLabel(n, i))
		}
		put([]string{"", "Games/", "Games/Old/"}[i%3]+n+".tns", b)
	}
	put("Games/broken one.tns", out)
	put("Notes.tns", []byte("*TIMLP0700 this is a document and not a game, it must not be in the list........................."))
	put("Games/Tetris.sav.tns", make([]byte, 500))
	put("Games/prg.prg.tns", append(append([]byte("PRG\x00"), make([]byte, 2000)...), out...))
	put("ndless/ndless_resources.tns", append([]byte("PRG\x00"), make([]byte, 2000)...))
}
