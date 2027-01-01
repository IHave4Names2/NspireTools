package main

// The Emulators page: emulators of old consoles that other people made for the TI-Nspire. Nothing of them is in this app.
// The browser gets them from their makers, and the app finds them in Downloads and puts them on the calculator.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type emulator struct {
	id, console, name, by string
	get                   string   // the file itself, empty when only the page has it
	page                  string   // where it lives
	files                 []string // how the download is called: beginnings, in lower case
	put                   string   // the program's name on the calculator, when the download has another one
	folder                string   // for the program
	games                 string   // for the games, when it is another folder
	kinds                 []string // the files of games
	old                   bool     // made for the first CX; nobody says it runs on a CX II
	slow                  bool
	about, license        string
}

const ticalcGames = "https://www.ticalc.org/pub/nspire/asm/games/"

var emulators = []emulator{
	{id: "nes", console: "NES", name: "NesNspire", by: "mihkeymouse", page: "https://github.com/mihkeymouse/NesNspire/releases/latest",
		files: []string{"nesnspire"}, folder: "NES", kinds: []string{".nes"}, license: "Apache 2.0",
		about: "Made for the CX II. Ctrl is A, Shift is B, Enter is Start, Esc is Select, S and L save and load a state, Home leaves. Get opens the page with the newest version: take the .tns under Assets."},
	{id: "snes", console: "Super Nintendo", name: "PocketSNES 4.0", by: "gameblabla, jadenmcdaniels", get: "https://github.com/jadenmcdaniels/pocketsnes-nspire/releases/download/v4.0/_PocketSNES.tns", page: "https://github.com/jadenmcdaniels/pocketsnes-nspire/releases",
		files: []string{"_pocketsnes"}, put: "_PocketSNES.tns", folder: "SNES", kinds: []string{".smc", ".sfc"}, license: "not for commercial use",
		about: "Tested by its maker on a CX II. Many games run at full speed. Save states and a game list."},
	{id: "n64", console: "Nintendo 64", name: "n64nsp 2.4", by: "N1col4s21", get: "https://github.com/N1col4s21/n64nsp/releases/download/v2.4/n64nsp-v2.4-calculator.zip", page: "https://github.com/N1col4s21/n64nsp/releases",
		files: []string{"n64nsp"}, folder: "N64", kinds: []string{".z64", ".n64", ".v64"}, slow: true, license: "GPL",
		about: "Only for the CX II. It works, but slowly: Mario Kart 64 runs at about 10 pictures a second. Look at Turbo smooth in its options."},
	{id: "gb", console: "Game Boy, Color", name: "gbc4nspire", by: "calc84maniac", page: "https://tiplanet.org/forum/archives_voir.php?id=1649",
		files: []string{"gbc4nspire", "gbc"}, folder: "GameBoy", kinds: []string{".gb", ".gbc"}, license: "not stated",
		about: "An older program that people use on the CX II as well. Get opens its page on TI-Planet, in French: the download button is on it."},
	{id: "gba", console: "Game Boy Advance", name: "gpSP 2.0", by: "andymcca, jadenmcdaniels", get: "https://github.com/jadenmcdaniels/lr-gpsp-nspire/releases/download/v2.0/gpsp-2.0.tns", page: "https://github.com/jadenmcdaniels/lr-gpsp-nspire/releases",
		files: []string{"gpsp-", "_gpsp"}, put: "_gpSP.tns", folder: "GBA", kinds: []string{".gba"}, license: "GPL 2, Bluetooth part not for commercial use",
		about: "Tested by its maker on a CX II. Saves, save states and a list with pictures. Its settings are inside the program: sending it again resets them."},
	{id: "nds", console: "Nintendo DS", name: "NDSpire 1.0", by: "jadenmcdaniels", get: "https://github.com/jadenmcdaniels/NDSpire/releases/download/v1.0/_NDSpire.tns", page: "https://github.com/jadenmcdaniels/NDSpire/releases",
		files: []string{"_ndspire"}, put: "_NDSpire.tns", folder: "NDS", kinds: []string{".nds", ".ndz"}, slow: true, license: "GPL 3",
		about: "Only for the CX II. Simple games come close to full speed, 3D games are slow. Big games may not fit in the calculator's memory. Its settings are inside the program: sending it again resets them."},
	{id: "pkmini", console: "Pokemon Mini", name: "PokeMini", by: "JustBurn, gameblabla", get: "https://github.com/gameblabla/PokeMini/raw/master/platform/nspire/pokemini.tns", page: "https://github.com/gameblabla/PokeMini",
		files: []string{"pokemini"}, folder: "PokeMini", kinds: []string{".min"}, old: true, license: "GPL 3"},
	{id: "md", console: "Genesis, Mega Drive", name: "PicoDrive", by: "notaz, gameblabla", get: "https://github.com/gameblabla/picodrive-nspire/raw/master/platform/nspire/picodrive.tns", page: "https://github.com/gameblabla/picodrive-nspire",
		files: []string{"picodrive"}, folder: "Genesis", kinds: []string{".md", ".gen", ".bin", ".smd"}, license: "not for commercial use",
		about: "The version from 2020, which was made to work on the CX II. Ctrl is A, Shift is B, Var is C."},
	{id: "sms", console: "Master System, Game Gear", name: "SMS Plus", by: "Charles MacDonald, gameblabla", get: ticalcGames + "smsplus_nspire.zip", page: ticalcGames,
		files: []string{"smsplus"}, folder: "SMS", kinds: []string{".sms", ".gg"}, old: true, license: "not for commercial use"},
	{id: "pce", console: "TurboGrafx-16, PC Engine", name: "Temper", by: "Exophase, gameblabla", get: ticalcGames + "temper_nspire.zip", page: ticalcGames,
		files: []string{"temper"}, folder: "PCEngine", kinds: []string{".pce"}, old: true, license: "see its web page"},
	{id: "ngp", console: "Neo Geo Pocket, Color", name: "RACE 1.0", by: "mootjedepro", get: "https://github.com/mootjedepro/RACE-Nspire/releases/download/latest/ngpc.tns", page: "https://github.com/mootjedepro/RACE-Nspire",
		files: []string{"ngpc"}, folder: "ngpc", kinds: []string{".ngp", ".ngc"}, license: "GPL 3",
		about: "Made for the CX and the CX II, from December 2026."},
	{id: "ws", console: "WonderSwan, Color", name: "Oswan", by: "gameblabla", get: ticalcGames + "oswannspire.zip", page: ticalcGames,
		files: []string{"oswan"}, folder: "WonderSwan", kinds: []string{".ws", ".wsc"}, old: true, license: "GPL 2"},
	{id: "sv", console: "Watara Supervision", name: "Potator", by: "Cal2, gameblabla", get: "https://github.com/gameblabla/potator/raw/master/potator-nspire.zip", page: "https://github.com/gameblabla/potator",
		files: []string{"potator"}, folder: "Supervision", kinds: []string{".sv"}, old: true, license: "not stated"},
	{id: "psx", console: "PlayStation", name: "PCSX4Nspire", by: "Franxis, Chui, gameblabla", get: "https://github.com/gameblabla/pcsx4nspire/raw/master/pcsx4nspire.zip", page: "https://github.com/gameblabla/pcsx4nspire",
		files: []string{"pcsx4nspire", "pscx_release"}, folder: "PSX", kinds: []string{".bin", ".iso", ".img"}, old: true, slow: true, license: "GPL",
		about: "An experiment from 2016 and very slow. Most PlayStation games are bigger than the calculator's whole memory."},
	{id: "jag", console: "Atari Jaguar", name: "Virtual Jaguar", by: "gameblabla", get: "https://github.com/gameblabla/virtualjaguar-nspire/raw/master/virtualjaguar-nspire.zip", page: "https://github.com/gameblabla/virtualjaguar-nspire",
		files: []string{"virtualjaguar"}, folder: "Jaguar", kinds: []string{".j64", ".jag"}, old: true, slow: true, license: "GPL",
		about: "An experiment: very slow, and many games do not start. Esc leaves, Ctrl is C, Shift is B, Del is A."},
	{id: "pico8", console: "PICO-8", name: "FAKE-08 (alpha)", by: "jtothebell, FerdinandoPH", get: "https://github.com/FerdinandoPH/fake-08-nspire/releases/download/v0.0.0.0.2_alpha/fake08.tns", page: "https://github.com/FerdinandoPH/fake-08-nspire",
		files: []string{"fake08"}, folder: "PICO-8", games: "ndless/fake08/p8carts", kinds: []string{".p8", ".png"}, license: "MIT",
		about: "No real console, but a pretend one with thousands of free games on lexaloffle.com. Tested by its maker on a CX II. Games are .p8 or .p8.png files."},
	{id: "ti84", console: "TI-83 and TI-84 Plus (CE)", name: "N84 (alpha)", by: "FerdinandoPH", get: "https://github.com/FerdinandoPH/N84/releases/download/v0.1.1-alpha/N84-v0.1.1-alpha.zip", page: "https://github.com/FerdinandoPH/N84",
		files: []string{"n84"}, folder: "N84", kinds: []string{".rom"}, license: "GPL 3",
		about: "The other calculators. Good for games that the Convert page cannot do. It needs the ROM of a TI-83 or TI-84 that you own."},
}

func init() {
	for i := range emulators {
		if e := &emulators[i]; e.about == "" {
			e.about = "Made years ago for the first CX. It may not run right on a CX II, so save your work on the calculator first."
		}
	}
}

type emuView struct {
	sel     int
	top     int
	info    textView
	infoOf  string
	msg     note
	found   map[string]string // id to the file in Downloads
	looked  time.Time
	dropped time.Time
}

// findEmulators looks for the downloads. The newest file counts.
func findEmulators(dir string) map[string]string {
	out, when := map[string]string{}, map[string]time.Time{}
	l, _ := os.ReadDir(dir)
	for _, d := range l {
		n := strings.ToLower(d.Name())
		if ext := filepath.Ext(n); ext != ".tns" && ext != ".zip" || d.IsDir() {
			continue
		}
		st, err := d.Info()
		if err != nil || st.Size() < 2000 { // Firefox makes an empty file while it is downloading
			continue
		}
		for i := range emulators {
			e := &emulators[i]
			for _, f := range e.files {
				if strings.HasPrefix(n, f) && !isGameFile(strings.TrimSuffix(n, ".tns"), nil) && (out[e.id] == "" || st.ModTime().After(when[e.id])) {
					out[e.id], when[e.id] = filepath.Join(dir, d.Name()), st.ModTime()
				}
			}
		}
	}
	return out
}

// isGameFile goes by the ending; without an emulator, any of them.
func isGameFile(n string, e *emulator) bool {
	n = strings.ToLower(n)
	for i := range emulators {
		if x := &emulators[i]; e == nil || x == e {
			for _, k := range x.kinds {
				if strings.HasSuffix(n, k) {
					return true
				}
			}
		}
	}
	return false
}

// unpackEmulator takes the programs out of a download: names on the calculator and their contents.
func unpackEmulator(e *emulator, file string) (map[string][]byte, error) {
	out := map[string][]byte{}
	wrong := errors.New(filepath.Base(file) + " is not the emulator. Maybe the browser saved a web page, or the download is not finished")
	if strings.EqualFold(filepath.Ext(file), ".tns") {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if !isNative(b) {
			return nil, wrong
		}
		name := e.put
		if name == "" {
			name = strings.ToLower(filepath.Base(file))
			if i := strings.IndexAny(name, " ("); i > 0 { // the browser counts: name (1).tns
				name = name[:i] + ".tns"
			}
		}
		out[name] = b
		return out, nil
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, wrong
	}
	defer z.Close()
	program := false
	for _, f := range z.File {
		n := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		low := strings.ToLower(n)
		if !isTns(n) || f.UncompressedSize64 > 64<<20 || strings.Contains(low, "debug") || strings.Contains(low, "bench") || strings.Contains(low, "nodsp") || len(out) > 30 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, wrong
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, wrong
		}
		out[n] = b
		program = program || isNative(b)
	}
	if !program {
		return nil, wrong
	}
	return out, nil
}

func (e *emulator) dir() string { return "Emulators/" + e.folder }
func (e *emulator) gameDir() string {
	if e.games != "" {
		return e.games
	}
	return e.dir()
}

func (a *app) getEmulator(e *emulator) {
	link := e.get
	if link == "" {
		link = e.page
	}
	a.p.openFolder(link)
	a.emu.looked = time.Time{}
	a.emu.msg = note{text: "Your browser gets it. Leave the file in Downloads, then press Send.", kind: 4}
}

func (a *app) sendEmulator(e *emulator) {
	v := &a.emu
	got, err := unpackEmulator(e, v.found[e.id])
	if err != nil {
		v.msg = note{text: err.Error() + ".", kind: 2}
		return
	}
	dir := filepath.Join(a.bigDir(), "emulators", e.id)
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		v.msg = note{text: "The files could not be unpacked." + blocked(err), kind: 2}
		return
	}
	var list []outgoing
	for n, b := range got {
		p := filepath.Join(dir, safeName(n))
		if err := os.WriteFile(p, b, 0o644); err != nil {
			v.msg = note{text: n + " could not be unpacked." + blocked(err), kind: 2}
			return
		}
		list = append(list, outgoing{local: p, remote: e.dir() + "/" + n})
	}
	a.sendThere(list, note{text: e.name + " is in " + e.dir() + ". Ndless has to be installed to open it.", kind: 1})
}

func (a *app) sendThere(list []outgoing, tell note) {
	need := uint64(0)
	for _, o := range list {
		if st, err := os.Stat(o.local); err == nil {
			need += uint64(st.Size())
		}
	}
	if c := &a.calc; c.on && c.in.total > 0 && need > c.in.free {
		a.emu.msg = note{text: fmt.Sprintf("Not enough room: this needs %s and the calculator has %s free.", size(need), size(c.in.free)), kind: 2}
		return
	}
	a.toCalcAt(list, []note{tell})
}

// sendGames puts games next to their emulator. The calculator only takes names that end in .tns.
func (a *app) sendGames(e *emulator) {
	want := "*" + strings.Join(e.kinds, ";*")
	files := a.p.openFiles("Choose games for "+e.name, "Games|"+want+"|All files|*.*||", true)
	if len(files) > 0 {
		a.putGames(e, files)
	}
}

func (a *app) putGames(e *emulator, files []string) {
	var list []outgoing
	wrong := ""
	for _, f := range files {
		n := filepath.Base(f)
		if !isGameFile(strings.TrimSuffix(strings.ToLower(n), ".tns"), e) {
			wrong = n
			continue
		}
		if !isTns(n) {
			n += ".tns"
		}
		list = append(list, outgoing{local: f, remote: e.gameDir() + "/" + n})
	}
	if wrong != "" {
		a.emu.msg = note{text: wrong + " is no game for " + e.name + ". It takes " + strings.Join(e.kinds, ", ") + ". Unpack a .zip first.", kind: 2}
		return
	}
	a.emu.msg = note{}
	a.sendThere(list, note{text: "The games are in " + e.gameDir() + ".", kind: 1})
}

// dropRom takes a game dropped on this page. Several come one after the other, when the page has changed already.
func (a *app) dropRom(f string) bool {
	v := &a.emu
	if a.page != 4 && time.Since(v.dropped) > 2*time.Second || !isGameFile(f, nil) {
		return false
	}
	e := &emulators[v.sel]
	for i := 0; i < len(emulators) && !isGameFile(f, e); i++ {
		e = &emulators[i]
	}
	v.dropped = time.Now()
	a.putGames(e, []string{f})
	return true
}

func (a *app) emuPage(r rect4) {
	c, l, v := a.c, a.l, &a.emu
	if time.Since(v.looked) > 1500*time.Millisecond {
		v.looked = time.Now()
		v.found = findEmulators(downloads())
	}
	side := max(200, min(330, r.w*42/100))
	in := a.panel(rect4{r.x, r.y, r.w - side - 9, r.h - 2}, "Emulators for the TI-Nspire")
	const rowH = 22
	rows := rect4{in.x, in.y, in.w - 7, in.h}
	seen := rows.h / rowH
	if a.live() {
		a.order = append(a.order, "emus")
		if a.focus == "emus" {
			if d := map[int]int{keyUp: -1, keyDown: 1, keyPageUp: -seen, keyPageDown: seen, keyHome: -99, keyEnd: 99}[a.in.key]; d != 0 {
				a.in.key = 0
				v.sel = max(0, min(len(emulators)-1, v.sel+d))
				v.top, v.msg = min(max(v.top, v.sel-seen+1), v.sel), note{}
			}
		}
	}
	a.wheel(rows, &v.top)
	v.top = a.scroll("emubar", rect4{rows.x + rows.w, rows.y, 7, rows.h}, v.top, len(emulators), seen)
	c.within(rows, func() {
		for i := 0; i <= seen && v.top+i < len(emulators); i++ {
			n := v.top + i
			e := &emulators[n]
			q := rect4{rows.x, rows.y + i*rowH, rows.w, rowH}
			col, dim := l.text, l.dim
			if n == v.sel {
				c.fill(q.x, q.y, q.w, q.h, l.sel)
				col, dim = l.selText, l.selText
			} else if a.over(q) {
				c.fill(q.x, q.y, q.w, q.h, l.curLine)
			}
			t := ""
			switch {
			case v.found[e.id] != "":
				t = "downloaded"
			case e.old:
				t = "may not run"
			case e.slow:
				t = "slow"
			}
			c.text(q.x+8, q.y+3, fit(e.console, (q.w-24)/cellW-cells(t), false), col)
			c.text(q.x+8, q.y+12, fit(e.name+"  by "+e.by, (q.w-16)/cellW, false), dim)
			c.text(q.x+q.w-8-cells(t)*cellW, q.y+3, t, dim)
			if a.over(q) && a.in.down {
				v.sel, v.msg = n, note{}
				a.focus = "emus"
			}
		}
	})

	e := &emulators[v.sel]
	in = a.panel(rect4{r.x + r.w - side - 2, r.y, side, r.h - 2}, fit(e.console, (side-10)/cellW, false))
	x, w := in.x+7, in.w-14
	y := in.y + 7
	half := (w - 4) / 2
	have := v.found[e.id]
	if a.button("emuget", rect4{x, y, half, 22}, "1 Get", "", true, have == "") {
		a.do(func() { a.getEmulator(e) })
	}
	if a.over(rect4{x, y, half, 22}) {
		a.hint = "Opens " + hostOf(e.get+e.page) + " in your browser"
	}
	if a.button("emusend", rect4{x + half + 4, y, w - half - 4, 22}, "2 Send", "play", have != "" && a.calc.busy == "", have != "") {
		a.do(func() { a.sendEmulator(e) })
	}
	if a.over(rect4{x + half + 4, y, w - half - 4, 22}) {
		a.hint = "Puts it on the calculator, into My Documents/" + e.dir()
	}
	y += 26
	if a.button("emugames", rect4{x, y, half, 18}, "Add games", "add", a.calc.busy == "", false) {
		a.do(func() { a.sendGames(e) })
	}
	if a.over(rect4{x, y, half, 18}) {
		a.hint = "Sends " + strings.Join(e.kinds, ", ") + " files from your computer, with the right names"
	}
	if a.button("emuweb", rect4{x + half + 4, y, w - half - 4, 18}, "Web page", "", true, false) {
		a.do(func() { a.p.openFolder(e.page) })
	}
	y += 24
	c.fill(in.x, y, in.w, 1, l.btnLo)
	key := e.id + have + v.msg.text
	if v.infoOf != key {
		v.infoOf = key
		var n []note
		if v.msg.text != "" {
			n = append(n, v.msg, note{})
		}
		if have != "" {
			n = append(n, note{text: "In Downloads: " + filepath.Base(have), kind: 1}, note{})
		}
		n = append(n, note{text: e.name + " by " + e.by}, note{}, note{text: e.about, kind: map[bool]byte{true: 3}[e.old]}, note{},
			note{text: "Games: " + strings.Join(e.kinds, ", ") + ". None are included. Use copies of games you own."}, note{text: "License: " + e.license, kind: 4}, note{},
			note{text: "All of them need Ndless. They are the work of other people and not part of NspireTools.", kind: 4})
		v.info.set(n...)
	}
	a.view("emuinfo", rect4{in.x, y + 1, in.w, in.y + in.h - y - 1}, &v.info)
}

func hostOf(link string) string {
	h, _, _ := strings.Cut(strings.TrimPrefix(link, "https://"), "/")
	return h
}

const emuHelp = `EMULATORS

Other people have made programs that play the games of old consoles on a TI-Nspire. This page gets them onto your
calculator. They need Ndless.

  1. Choose a console on the left.
  2. Get opens the download in your browser. Leave the file in Downloads. No need to unzip it.
  3. Send puts it on the calculator, into the folder Emulators.
  4. Add games sends your games into the right folder, with the .tns at the end that the calculator wants.
  5. On the calculator, open the emulator in its folder and choose a game.

GAMES
  No games are included, and this app does not link to any. Use copies of games you own, or free homebrew games.

WHICH ONES WORK
  Without a remark: its maker or other users say it runs on the CX II.
  Slow: it runs, but far from full speed.
  May not run: made years ago for the first CX. Nobody has confirmed it for the CX II. It can freeze the calculator;
  then press the reset button on its back. Ndless has to be installed again after that.

  The ports for the Atari 2600 and 7800 are left out, because their own maker says they do not work.

IF SOMETHING GOES WRONG
  The emulators are the work of other people. Web page shows where to report problems and to look for newer versions.
  If Send says the file is not the emulator, download it again from its web page.
`
