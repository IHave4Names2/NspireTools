package main

// Labels of games that are on the calculator travel in one small file, ndless/cartridge.art.tns, which the shell reads
// (examples/shell.c describes it). The games themselves are neither copied nor changed. The shell in turn leaves a list
// of the games it found in ndless/cartridge.list.tns.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	packPath  = "/ndless/cartridge.art.tns"
	listPath  = "/ndless/cartridge.list.tns"
	packMagic = "NSHART1\x00"
	packMax   = 700
	packEntry = 44
	packPix   = labelSize * labelSize * 2
)

type packItem struct {
	id, file uint32
	kind     uint16 // 1: made for one game, 2: for any game of that name
	lab      label
}

func hash32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	if h == 0 {
		h = 1
	}
	return h
}

// gameID is how the shell knows a file: by its place below My Documents.
func gameID(remote string) uint32 { return hash32(strings.TrimPrefix(remote, "/")) }
func fileID(remote string) uint32 { return hash32(remote[strings.LastIndexByte(remote, '/')+1:]) }

func nameID(s string) uint32 {
	h := uint32(2166136261)
	for _, r := range []byte(plain(s)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			h = (h ^ uint32(r)) * 16777619
		}
	}
	return h
}

func buildPack(items []packItem) []byte {
	if len(items) > packMax {
		items = items[:packMax]
	}
	le := binary.LittleEndian
	b := append([]byte(packMagic), 0, 0, 0, 0, 0, 0, 0, 0)
	le.PutUint32(b[8:], uint32(len(items)))
	for _, p := range items {
		b = le.AppendUint32(le.AppendUint32(b, p.id), p.file)
		b = le.AppendUint16(le.AppendUint16(b, p.kind), to565(p.lab.color))
		t := make([]byte, 32)
		copy(t[:31], asciiOnly(p.lab.title))
		b = append(b, t...)
	}
	for i := range items {
		for _, c := range items[i].lab.pix {
			b = le.AppendUint16(b, to565(c))
		}
	}
	return b
}

func readPack(b []byte) (out []packItem) {
	le := binary.LittleEndian
	if len(b) < 16 || string(b[:8]) != packMagic {
		return nil
	}
	n := int(le.Uint32(b[8:]))
	if n > packMax || len(b) < 16+n*(packEntry+packPix) {
		return nil
	}
	for i := 0; i < n; i++ {
		e, px := b[16+i*packEntry:], b[16+n*packEntry+i*packPix:]
		p := packItem{id: le.Uint32(e), file: le.Uint32(e[4:]), kind: le.Uint16(e[8:])}
		p.lab.color = from565(le.Uint16(e[10:]))
		t, _, _ := bytes.Cut(e[12:44], []byte{0})
		p.lab.title = string(t)
		for k := range p.lab.pix {
			p.lab.pix[k] = from565(le.Uint16(px[2*k:]))
		}
		out = append(out, p)
	}
	return
}

// artPack holds the app's own pictures for the shell, which finds them by the names inside the games.
func artPack() (out []packItem) {
	var names []string
	for n := range artNames {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if l := artOf(n); l != nil {
			out = append(out, packItem{id: nameID(n), kind: 2, lab: *l})
		}
	}
	return
}

type knownGame struct {
	name    string
	labeled bool // the game's own file has a label
}

// readList reads what the shell found; all is false when it had to leave some out.
func readList(b []byte) (m map[uint32]knownGame, all bool) {
	le := binary.LittleEndian
	if len(b) < 44 || !bytes.HasPrefix(b[8:], []byte("NSHLIST1\x00")) || len(b) < 44*(int(le.Uint32(b))+1) || le.Uint32(b) > 5000 {
		return nil, false
	}
	m = map[uint32]knownGame{}
	for i := 1; i <= int(le.Uint32(b)); i++ {
		e := b[44*i:]
		t, _, _ := bytes.Cut(e[8:44], []byte{0})
		m[le.Uint32(e)] = knownGame{string(t), le.Uint16(e[4:]) != 0}
	}
	return m, le.Uint16(b[4:]) == 0
}

/* ---- the games on the calculator ---- */

type farGame struct {
	at         string
	size, date int64
}

func (a *app) pendingFile() string { return filepath.Join(a.copyDir(), "waiting.pack") }

// keepPending remembers labels that are not on the calculator yet, for the next time the app starts.
func (a *app) keepPending() {
	var items []packItem
	for _, g := range a.shell.games {
		if g.inPack() && (g.unsent || g.dirty) {
			items = append(items, packItem{gameID(g.remote), fileID(g.remote), 1, *g.lab})
		}
	}
	f := a.pendingFile()
	if len(items) == 0 {
		os.Remove(f)
	} else if os.MkdirAll(filepath.Dir(f), 0o755) == nil {
		os.WriteFile(f, buildPack(items), 0o644)
	}
}

// scanCalc lists the games on the calculator. It reads two small files of the shell and no game.
func (a *app) scanCalc() {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	k := v.link
	v.scanning = true
	a.job("Looking at the calculator", func() func() {
		var list []farGame
		var walk func(path string, depth int) error
		walk = func(path string, depth int) error {
			items, err := k.list(path)
			if isBroken(err) {
				return err
			}
			for _, f := range items {
				p := joinCalc(path, f.name)
				if v.stop.Load() {
					return nil
				}
				if f.dir {
					if depth < 10 && p != "/ndless" {
						if err = walk(p, depth+1); err != nil {
							return err
						}
					}
				} else if mayBeGame(f) {
					list = append(list, farGame{p, f.size, f.date})
				}
			}
			return nil
		}
		err := walk("/", 0)
		dir := a.copyDir()
		var pack []packItem
		var known map[uint32]knownGame
		all, listDate := false, int64(0)
		if err == nil && !v.stop.Load() {
			var items []calcFile
			items, e := k.list("/ndless")
			if isBroken(e) {
				err = e
			}
			for _, f := range items {
				p := joinCalc("/ndless", f.name)
				if err != nil || f.dir || f.size > 8<<20 || p != packPath && p != listPath {
					continue
				}
				b, e := k.receive(p, func(at int) { a.step(int64(at), f.size) })
				if isBroken(e) {
					err = e
				} else if e == nil && p == packPath {
					pack = readPack(b)
				} else if e == nil {
					known, all = readList(b)
					listDate = f.date
				}
			}
		}
		copies := map[string]oldCopy{}
		for _, f := range list {
			if o, ok := fromCopy(dir, f); ok {
				copies[f.at] = o
			}
		}
		stopped := v.stop.Load()
		return func() {
			v.scanning = false
			if err != nil {
				a.dropLink(err)
				return
			}
			if stopped && len(v.queue)+len(v.direct) > 0 {
				return // something more important came; the rest follows later
			}
			v.scanned = true
			if stopped {
				a.shell.msg = note{text: "Stopped. Press Get from calculator to see the games.", kind: 3}
				return
			}
			a.showGames(list, pack, known, all, listDate, copies)
		}
	})
}

func (a *app) showGames(list []farGame, pack []packItem, known map[uint32]knownGame, all bool, listDate int64, copies map[string]oldCopy) {
	v := &a.shell
	v.pack, v.hasArt = pack, false
	byID, byFile, waiting := map[uint32]*label{}, map[uint32]*label{}, map[uint32]*label{}
	art := 0
	for i := range pack {
		if p := &pack[i]; p.kind == 1 {
			byID[p.id], byFile[p.file] = &p.lab, &p.lab
		} else {
			art++
		}
	}
	v.hasArt = art >= len(artNames)
	if b, err := os.ReadFile(a.pendingFile()); err == nil {
		for _, p := range readPack(b) {
			lab := p.lab
			waiting[p.id] = &lab
		}
	}
	was, now := map[string]*shellGame{}, v.current()
	var games, far []*shellGame
	for _, g := range v.games {
		if g.inPack() {
			was[g.remote] = g
		} else {
			games = append(games, g)
		}
	}
	for _, o := range list {
		id := gameID(o.at)
		q, sure := known[id]
		if !sure && all && o.date <= listDate {
			continue // the shell saw this file and it is not a game
		}
		old := copies[o.at]
		if old.useless && !sure {
			continue
		}
		if g := was[o.at]; g != nil && (g.dirty || g.unsent) {
			far = append(far, g)
			continue
		}
		title := q.name
		if title == "" {
			title = old.name
		}
		if title == "" {
			title = fit(asciiOnly(titleOf(o.at)), 31, false)
		}
		g := &shellGame{remote: o.at, sure: sure}
		mine := byID[id]
		if mine == nil {
			mine = byFile[fileID(o.at)]
		}
		if w := waiting[id]; w != nil {
			g.lab, g.unsent = w, true
		} else if old.unsent {
			g.lab, g.unsent = old.lab, true
		} else if mine != nil {
			c := *mine
			g.lab = &c
		} else if old.lab != nil {
			g.lab = old.lab
		} else {
			g.lab, g.auto = &label{title: title}, true
			if p := artFor(g); p != nil {
				g.lab, g.art = p, 2
			} else {
				g.lab = autoLabel(title, 0)
			}
		}
		if g.lab.title == "" {
			g.lab.title = title
		}
		far = append(far, g)
	}
	sort.SliceStable(far, func(i, j int) bool { return strings.ToLower(far[i].lab.title) < strings.ToLower(far[j].lab.title) })
	v.games = append(games, far...)
	at := v.indexOf(now)
	if at < 0 && now != nil {
		for i, g := range v.games {
			if g.remote != "" && g.remote == now.remote {
				at = i
			}
		}
	}
	for i, g := range v.games {
		if v.goal != "" && g.remote == v.goal {
			at = i
		}
	}
	a.chooseGame(max(0, at))
	if known != nil {
		a.keepPending()
		dropCopies(a.copyDir())
	}
	goal := v.goal
	v.goal = ""
	switch n := len(far); {
	case n == 0:
		v.msg = note{text: "There are no programs on the calculator that the shell could start.", kind: 3}
	case goal != "" && v.current() != nil && v.current().remote == goal:
		v.msg = note{text: "Change the label, then press Send labels. The game itself is not copied or changed.", kind: 4}
	case len(v.waiting()) > 0 || v.missingArt():
		v.msg = note{text: fmt.Sprintf("%s on the calculator. Press Send labels to put the pictures there. The games are not copied or changed.", plural(n, "game")), kind: 1}
	case known == nil:
		v.msg = note{text: fmt.Sprintf("%s on the calculator. Open the shell there once, so that it can tell games and documents apart.", plural(n, "file")), kind: 4}
	default:
		v.msg = note{text: fmt.Sprintf("%s on the calculator. All their pictures are there.", plural(n, "game")), kind: 1}
	}
}

// inPack tells whether the label goes into the one file, because the game itself is on the calculator already.
func (g *shellGame) inPack() bool { return g.remote != "" && !g.fresh }

// waiting lists the calculator's games whose labels are not there yet.
func (v *shellView) waiting() (out []*shellGame) {
	for _, g := range v.games {
		if g.remote != "" && (g.dirty || g.unsent || g.inPack() && g.auto && g.art == 2 && !v.hasArt) {
			out = append(out, g)
		}
	}
	return
}

// missingArt: the shell there cannot look for the app's pictures yet, whatever the names of the files say.
func (v *shellView) missingArt() bool {
	for _, g := range v.games {
		if g.inPack() {
			return !v.hasArt
		}
	}
	return false
}

// sendLabels puts everything that waits on the calculator: one file with pictures, and games that are new there.
func (a *app) sendLabels() {
	v, s := &a.calc, &a.shell
	var fresh []outgoing
	for _, g := range s.waiting() {
		if strings.TrimSpace(g.lab.title) == "" {
			a.chooseGame(s.indexOf(g))
			s.msg = note{text: "Give the game a title first.", kind: 2}
			return
		}
		if g.fresh {
			if g.dirty && !a.saveLabel(g) {
				a.chooseGame(s.indexOf(g))
				return
			}
			fresh = append(fresh, outgoing{local: g.path, remote: strings.TrimPrefix(g.remote, "/"), done: func() { g.unsent, g.fresh = false, false }})
		}
	}
	if !v.on {
		if len(fresh) > 0 {
			a.toCalcAt(fresh, nil)
			return
		}
		s.msg = note{text: "Connect the calculator first. Your labels are kept until then.", kind: 3}
		a.keepPending()
		return
	}
	if v.busy != "" {
		return
	}
	a.keepPending()
	done := map[uint32]bool{}
	there := map[uint32]bool{}
	var items []packItem
	sent := map[*shellGame]label{}
	for _, g := range s.games {
		if !g.inPack() {
			continue
		}
		there[gameID(g.remote)], there[fileID(g.remote)] = true, true
		if g.dirty || g.unsent {
			id := gameID(g.remote)
			items = append(items, packItem{id, fileID(g.remote), 1, *g.lab})
			done[id], sent[g] = true, *g.lab
		}
	}
	for _, p := range s.pack {
		if p.kind == 1 && !done[p.id] && (there[p.id] || there[p.file]) {
			items = append(items, p)
		}
	}
	if len(items)+len(artNames) > packMax {
		s.msg = note{text: "There are too many labels for the shell.", kind: 2}
		return
	}
	items = append(items, artPack()...)
	data := buildPack(items)
	k := v.link
	a.job("Sending the labels", func() func() {
		err := k.mkdir("/ndless")
		if !isBroken(err) { // it is usually there already
			err = k.send(packPath, data, func(at int) { a.step(int64(at), int64(len(data))) })
		}
		old, none := false, true
		for _, f := range []string{"/Cartridge.tns", "/ndless/startup/cartridge.tns"} { // is the shell there new enough to read it?
			if err != nil {
				break
			}
			b, e := k.receive(f, func(int) {})
			if isBroken(e) {
				err = e
			} else if e == nil && isShell(b) {
				none, old = false, old || !shellReadsPack(b)
			}
		}
		return func() {
			if err != nil {
				s.msg = note{text: "The labels were not sent: " + err.Error() + ". They are kept here. Try again.", kind: 2}
				if isBroken(err) {
					a.dropLink(err)
				}
				return
			}
			for g, l := range sent {
				if g.unsent = false; *g.lab == l {
					g.dirty = false
				}
			}
			s.pack, s.hasArt = readPack(data), true
			a.keepPending()
			s.msg = note{text: "All pictures are on the calculator. Open the shell there to see them.", kind: 1}
			if none {
				s.msg.text = "All pictures are on the calculator. Now press Install to put the shell there too."
			}
			a.finished(true, "")
			if len(fresh) > 0 {
				a.toCalcAt(fresh, nil)
			}
			if old {
				a.ask("Update the shell too?", "The shell on your calculator is an older one that cannot show these pictures. The new one takes its place. Favorites and settings stay.", []string{"Update it", "Not now"}, func(n int) {
					if n == 0 {
						a.installShell()
					}
				})
			}
		}
	})
}

// shellReadsPack looks for the name of the file inside the shell's code.
func shellReadsPack(b []byte) bool { return bytes.Contains(unzehn(b), []byte("cartridge.art.tns")) }
