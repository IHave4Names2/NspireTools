package main

// The games that are on the calculator, for the list on the Shell page. Each is copied once, because only the whole file
// tells its name and label; the copies are kept next to the settings, and only new or changed files are copied again.

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func (a *app) copyDir() string {
	if a.copies == "" {
		if a.settings != "" {
			a.copies = filepath.Join(filepath.Dir(a.settings), "calculator")
		} else if d, err := os.MkdirTemp("", "NspireTools"); err == nil {
			a.copies = d
		}
	}
	return a.copies
}

// data files of other programs, which are never games themselves
var dataKinds = map[string]bool{"sav": true, "wad": true, "gb": true, "gbc": true, "gba": true, "nes": true, "sms": true, "gg": true, "smc": true, "sfc": true, "rom": true,
	"txt": true, "pdf": true, "bmp": true, "png": true, "jpg": true, "gif": true, "ttf": true, "cfg": true, "dat": true, "zip": true, "img": true, "csv": true, "lua": true, "mod": true, "wav": true, "mp3": true}

func mayBeGame(f calcFile) bool {
	if f.dir || !isTns(f.name) || f.size < 64 || f.size > 32<<20 {
		return false
	}
	if n := strings.ToLower(f.name); strings.HasPrefix(n, "ndless") || n == "cartridge.tns" {
		return false // Ndless itself, and the shell
	}
	return !dataKinds[strings.TrimPrefix(strings.ToLower(filepath.Ext(f.name[:len(f.name)-4])), ".")]
}

func (v *shellView) indexOf(g *shellGame) int {
	for i := range v.games {
		if v.games[i] == g {
			return i
		}
	}
	return -1
}

// ndlessName is the name of the converted version of a Lua game.
func ndlessName(f string) string {
	return strings.TrimSuffix(f, filepath.Ext(f)) + ndlessMark + ".tns"
}

/* ---- copies that versions before 2.11 made of whole games ---- */

var oldCopyRe = regexp.MustCompile(`^[0-9a-f]{16} .*\.tns(\.no2|\.no|\.lua|\.part)?$`)

type oldCopy struct {
	name    string
	lab     *label // the game's own label
	unsent  bool   // changed here and never sent
	useless bool   // not a game
}

// fromCopy looks a file up in those copies: they know its name and label without asking the calculator.
func fromCopy(dir string, f farGame) (o oldCopy, ok bool) {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%d|%d", f.at, f.size, f.date)
	name := strings.TrimRight(safeName(titleOf(f.at)), ". ")
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	p := filepath.Join(dir, fmt.Sprintf("%016x %s.tns", h.Sum64(), name))
	for _, x := range []string{".no2", ".lua"} {
		if _, err := os.Stat(p + x); err == nil {
			return oldCopy{useless: true}, true
		}
	}
	b, err := os.ReadFile(p)
	if err != nil || !isNative(b) {
		return o, false
	}
	o = oldCopy{name: gameTitle(f.at, b), lab: labelOf(b)}
	_, err = os.Stat(p + ".unsent")
	o.unsent = err == nil && o.lab != nil
	return o, true
}

// dropCopies deletes them once the shell's own list does their work.
func dropCopies(dir string) {
	l, _ := os.ReadDir(dir)
	for _, e := range l {
		n := strings.TrimSuffix(e.Name(), ".unsent")
		if oldCopyRe.MatchString(n) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
