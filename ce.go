package main

// TI-84 Plus CE machine code games: which files go with them, and how runner/ce/ce.c gets them.

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"path/filepath"
)

//go:embed runner/ceplayer.bin
var cePlayerBin []byte

// The C libraries for the CE that most games load when they start.
// From the CE C toolchain, https://github.com/CE-Programming/toolchain, GNU LGPL version 3 (see clibs/).
//
//go:embed clibs/clibs.8xg
var clibsGroup []byte

func isCE(body []byte) bool {
	return len(body) > 2 && body[0] == 0xEF && (body[1] == 0x7B || body[1] == 0x7A)
}

const ceRoom = 1500000 // room for the program and its files in the player's archive

// ceFiles adds the C libraries to a game's own files. A newer copy the user added wins.
func ceFiles(extra []TIVar) []TIVar {
	libs, _ := parseTIFile(clibsGroup, "clibs.8xg")
	var out []TIVar
	at := map[string]int{}
	for _, v := range libs {
		if v.Type == 0x15 {
			at[v.Name] = len(out)
			out = append(out, v)
		}
	}
	for _, v := range extra {
		b := progBody(v)
		i, dup := at[v.Name]
		if !dup || v.Type != 0x15 {
			if !dup {
				at[v.Name] = len(out)
			}
			out = append(out, v)
			continue
		}
		ours := progBody(out[i])
		isLib := len(b) > 2 && len(ours) > 2 && b[0] == ours[0] && b[1] == ours[1]
		if out[i].File != "clibs.8xg" || isLib && b[2] > ours[2] {
			out[i] = v
		}
	}
	return out
}

// ceData packs a CE program and the files it needs the way runner/ce/ce.c reads them.
func ceData(prog TIVar, code []byte, extra []TIVar) []byte {
	b := []byte("TICE")
	t := make([]byte, 24)
	copy(t[:23], asciiOnly(prog.Name))
	b = append(b, t...)
	b = binary.LittleEndian.AppendUint16(b, uint16(1+len(extra)))
	add := func(typ byte, name [8]byte, d []byte) {
		b = append(append(b, typ), name[:]...)
		b = append(b, byte(len(d)), byte(len(d)>>8), byte(len(d)>>16))
		b = append(b, d...)
	}
	add(6, prog.Raw, append([]byte{0xEF, 0x7B}, code...))
	for _, v := range extra {
		add(v.Type, v.Raw, progBody(v))
	}
	return b
}

func ceTooBig(code []byte, extra []TIVar) string {
	n := len(code)
	for _, v := range extra {
		n += len(v.Data) + 24
	}
	if n > ceRoom {
		return fmt.Sprintf("the game and the files added with it need %d KB, more than the %d KB there is room for. Convert it with fewer extra files", n/1000, ceRoom/1000)
	}
	return ""
}

// filesFor picks the AppVars that go with a game. With several games in one batch, a file goes to the games
// that mention its name; failing that (compression can hide names) to the games in its folder, or to all.
func filesFor(g asmGame, games []asmGame, data []TIVar) []TIVar {
	var out []TIVar
	seen := map[string]bool{}
	dir := func(v TIVar) string { return filepath.Dir(v.File) }
	for _, v := range data {
		if v.Type != 0x15 || len(v.Data) < 2 || seen[v.Name] {
			continue
		}
		named, near := false, false
		for _, o := range games {
			named = named || mentions(o, v)
			near = near || dir(o.v) == dir(v)
		}
		if named && !mentions(g, v) || !named && near && dir(g.v) != dir(v) {
			continue
		}
		seen[v.Name] = true
		out = append(out, v)
	}
	return out
}

func mentions(g asmGame, v TIVar) bool {
	return len(v.Name) > 1 && bytes.Contains(g.code, []byte(v.Name))
}
