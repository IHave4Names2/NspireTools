package main

// Pictures for well-known games. They are original drawings of what a game is about (art/build.py makes them),
// without anybody's characters or logos.

import (
	"embed"
	"fmt"
	"image/png"
	"strings"
	"unicode"
)

//go:embed art/*.png
var artFiles embed.FS

var artNames = func() map[string]string {
	m := map[string]string{}
	l, _ := artFiles.ReadDir("art")
	for _, e := range l {
		m[plain(titleOf(e.Name()))] = "art/" + e.Name()
	}
	return m
}()

// plain leaves only letters and digits, so that small differences in spelling do not matter.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSuffix(s, ndlessMark))
}

// artFor gives a game's picture by its title or the name of its file, or nil.
func artFor(g *shellGame) *label {
	names := []string{g.lab.title, titleOf(g.remote), titleOf(g.path)}
	for _, n := range names {
		if l := artOf(plain(n)); l != nil {
			l.title = g.lab.title
			return l
		}
	}
	return nil
}

func artOf(name string) *label {
	f, ok := artNames[name]
	if !ok || name == "" {
		return nil
	}
	r, err := artFiles.Open(f)
	if err != nil {
		return nil
	}
	defer r.Close()
	m, err := png.Decode(r)
	if err != nil {
		return nil
	}
	l := &label{pix: importPicture(m, true)}
	l.color = mainColor(l.pix[:])
	return l
}

// bare lists the games on this computer that have no label of their own although the app has a picture for them.
func (v *shellView) bare() (out []*shellGame) {
	for _, g := range v.games {
		if g.auto && !g.dirty && !g.inPack() {
			if g.art == 0 { // look once
				if g.art = 1; artFor(g) != nil {
					g.art = 2
				}
			}
			if g.art == 2 {
				out = append(out, g)
			}
		}
	}
	return
}

func (a *app) usePictures() {
	v := &a.shell
	n := 0
	for _, g := range v.bare() {
		if l := artFor(g); l != nil {
			g.undo = append(g.undo, *g.lab)
			g.lab.pix, g.lab.color = l.pix, l.color
			g.dirty, g.auto = true, false
			n++
		}
	}
	v.msg = note{text: fmt.Sprintf("%s in. Change any you like, then press Send.", plural(n, "picture")), kind: 1}
}
