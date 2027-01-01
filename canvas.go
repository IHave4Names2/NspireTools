package main

// Drawing in big square pixels: a small picture that the window shows enlarged.

import "strings"

type rect4 struct{ x, y, w, h int }

func (r rect4) has(x, y int) bool { return x >= r.x && y >= r.y && x < r.x+r.w && y < r.y+r.h }
func (r rect4) inset(n int) rect4 { return rect4{r.x + n, r.y + n, max(0, r.w-2*n), max(0, r.h-2*n)} }
func (r rect4) and(o rect4) rect4 {
	x, y := max(r.x, o.x), max(r.y, o.y)
	return rect4{x, y, max(0, min(r.x+r.w, o.x+o.w)-x), max(0, min(r.y+r.h, o.y+o.h)-y)}
}

type canvas struct {
	w, h int
	pix  []uint32
	clip rect4
}

func newCanvas(w, h int) *canvas {
	return &canvas{w, h, make([]uint32, w*h), rect4{0, 0, w, h}}
}

func (c *canvas) dot(x, y int, col uint32) {
	if c.clip.has(x, y) {
		c.pix[y*c.w+x] = col
	}
}

func (c *canvas) fill(x, y, w, h int, col uint32) {
	r := rect4{x, y, w, h}.and(c.clip)
	for j := r.y; j < r.y+r.h; j++ {
		row := c.pix[j*c.w+r.x : j*c.w+r.x+r.w]
		for i := range row {
			row[i] = col
		}
	}
}

// within draws with everything outside r cut off.
func (c *canvas) within(r rect4, f func()) {
	old := c.clip
	c.clip = old.and(r)
	f()
	c.clip = old
}

// frame is a box with its corner pixels missing.
func (c *canvas) frame(r rect4, col uint32) {
	c.fill(r.x+1, r.y, r.w-2, 1, col)
	c.fill(r.x+1, r.y+r.h-1, r.w-2, 1, col)
	c.fill(r.x, r.y+1, 1, r.h-2, col)
	c.fill(r.x+r.w-1, r.y+1, 1, r.h-2, col)
}

const cellW, cellH = 6, 10

func fontByte(r rune) byte {
	if r == '[' { // TI's fonts have theta in its place
		return 0xC1
	}
	if b, ok := fontCode[r]; ok {
		return b
	}
	if r >= 32 && r < 127 {
		return byte(r)
	}
	return '?'
}

func (c *canvas) char(x, y int, r rune, col uint32, size int) {
	if x > c.clip.x+c.clip.w || x+6*size < c.clip.x {
		return
	}
	for i, bits := range pixelFont[fontByte(r)] {
		for j := 0; bits != 0; j++ {
			if bits&1 != 0 {
				if size == 1 {
					c.dot(x+i, y+j, col)
				} else {
					c.fill(x+i*size, y+j*size, size, size, col)
				}
			}
			bits >>= 1
		}
	}
}

func (c *canvas) text(x, y int, s string, col uint32) { c.textSize(x, y, s, col, 1) }
func (c *canvas) textSize(x, y int, s string, col uint32, size int) {
	for _, r := range s {
		c.char(x, y, r, col, size)
		x += cellW * size
	}
}

func cells(s string) int { return len([]rune(s)) }

// fit shortens text to n characters, keeping the end of paths.
func fit(s string, n int, keepEnd bool) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 4 {
		return string(r[:max(0, n)])
	}
	if keepEnd {
		return ".." + string(r[len(r)-n+2:])
	}
	return string(r[:n-2]) + ".."
}

// wrap breaks text into lines of at most n characters.
func wrap(s string, n int) []string {
	n = max(n, 8)
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		r := []rune(l)
		indent := 0
		for indent < len(r) && r[indent] == ' ' {
			indent++
		}
		indent = min(indent, n/2)
		first := true
		for first || len(r) > 0 {
			room := n
			pre := ""
			if !first {
				pre = strings.Repeat(" ", indent)
				room -= indent
			}
			first = false
			if len(r) <= room {
				out = append(out, pre+string(r))
				break
			}
			cut := room
			for cut > room/3 && r[cut] != ' ' {
				cut--
			}
			if cut <= room/3 {
				cut = room
			}
			out = append(out, pre+string(r[:cut]))
			r = r[cut:]
			for len(r) > 0 && r[0] == ' ' {
				r = r[1:]
			}
		}
	}
	return out
}

/* ---- icons: letters pick a color, see icon ---- */

var icons = map[string][]string{
	"add":      {"...##...", "...##...", "...##...", "########", "########", "...##...", "...##...", "...##..."},
	"remove":   {"........", "........", "........", "########", "########", "........", "........", "........"},
	"clear":    {"#......#", ".#....#.", "..#..#..", "...##...", "...##...", "..#..#..", ".#....#.", "#......#"},
	"folder":   {"........", ".###....", "########", "#......#", "#......#", "#......#", "########", "........"},
	"play":     {".##.....", ".####...", ".######.", ".#######", ".######.", ".####...", ".##.....", "........"},
	"save":     {"#######.", "#.###.##", "#.###..#", "#......#", "#.####.#", "#.#..#.#", "#.####.#", "########"},
	"new":      {".#####..", ".#...##.", ".#....#.", ".#....#.", ".#....#.", ".#....#.", ".#....#.", ".######."},
	"help":     {"..####..", ".#....#.", "......#.", "....##..", "...#....", "........", "...#....", "........"},
	"update":   {"...##...", "..####..", ".######.", "...##...", "...##...", "...##...", "........", "########"},
	"settings": {"...##...", ".#.##.#.", "..####..", "###..###", "###..###", "..####..", ".#.##.#.", "...##..."},
	"min":      {"........", "........", "........", "........", "........", "........", ".######.", "........"},
	"window":   {"........", ".######.", ".######.", ".#....#.", ".#....#.", ".#....#.", ".######.", "........"},
	"close":    {"........", ".#....#.", "..#..#..", "...##...", "...##...", "..#..#..", ".#....#.", "........"},
	"same":     {"#######.", "#.....#.", "#.....#.", "#.....#.", "#######.", "........", "########", "........"},
	"copy":     {"#####...", "#...#...", "#.######", "#.#....#", "###....#", "..#....#", "..#....#", "..######"},
	"check":    {"........", ".......#", "......##", "#....##.", "##..##..", ".####...", "..##....", "........"},
	"pen":      {".....##.", "....###.", "...###..", "..###...", ".###....", ".##.....", "#.......", "........"},
	"erase":    {"...####.", "..#...##", ".#...#.#", "#####..#", "#...#.#.", "#...##..", "#####...", "........"},
	"fill":     {"..#.....", ".###....", "#####...", ".#####.#", "..###..#", "...#...#", ".......#", "........"},
	"line":     {".......#", "......#.", ".....#..", "....#...", "...#....", "..#.....", ".#......", "#......."},
	"box":      {"########", "########", "########", "########", "########", "########", "########", "########"},
	"pick":     {".....##.", "....####", "...####.", "...###..", "..#.#...", ".#.#....", "#.#.....", "##......"},
	"stamp":    {"...##...", "...##...", "########", ".######.", "..####..", ".######.", ".##..##.", "#......#"},
	"undo":     {"..#.....", ".##.....", "######..", ".##...#.", "..#....#", ".......#", "......#.", "..####.."},
	"redo":     {".....#..", ".....##.", "..######", ".#...##.", "#....#..", "#.......", ".#......", "..####.."},
	"calc":     {".######.", ".#....#.", ".#....#.", ".######.", ".#.#.##.", ".######.", ".#.#.##.", ".######."},
	"convert":  {"..#.....", ".##.....", "#######.", ".##.....", "..#..#..", ".....##.", ".#######", ".....##."},
}

func (c *canvas) icon(x, y int, name string, col uint32, size int) {
	for j, l := range icons[name] {
		for i := range l {
			if l[i] == '#' {
				c.fill(x+i*size, y+j*size, size, size, col)
			}
		}
	}
}

// calculator draws a small handheld in the colors of a look: front, sides, screen.
func (c *canvas) calculator(x, y int, front, side, key uint32) {
	pic := []string{
		".sffffffffs.", "sffffffffffs", "sfkkkkkkkkfs", "sfkbbbbbbkfs", "sfkbwwbbbkfs", "sfkbbbwwbkfs", "sfkkkkkkkkfs", "sffffffffffs",
		"sfoofkkfoofs", "sffffkkffffs", "sfoofffffofs", "sfofofofofos", "sffffffffffs", "sfofofofofos", "sffffffffffs", ".sffffffffs."}
	for j, l := range pic {
		for i := range l {
			switch l[i] {
			case 'f':
				c.dot(x+i, y+j, front)
			case 's':
				c.dot(x+i, y+j, side)
			case 'k':
				c.dot(x+i, y+j, 0x20242A)
			case 'o':
				c.dot(x+i, y+j, key)
			case 'b':
				c.dot(x+i, y+j, 0x7EC8F2)
			case 'w':
				c.dot(x+i, y+j, 0xFFFFFF)
			}
		}
	}
}

/* ---- the logos of the pages ---- */

var logoColors = map[byte]uint32{'k': 0x20242A, 'w': 0xFFFFFF, 'g': 0xC9CFD8, 'd': 0x7D8694, 'b': 0x3D8BEA, 'c': 0x8FD3FF, 'y': 0xFFCC33, 'o': 0xF08A24, 'r': 0xE2483D, 'p': 0xF7A8B0, 'n': 0x3FB65F, 'm': 0x8E5BD6}

// Each one has a dark edge, so that it can be seen on light and dark tabs.
var logos = [pages][]string{
	{ // two arrows around: one thing becomes another
		".........k....",
		"........kok...",
		".kkkkkkkkook..",
		"kooooooooooyk.",
		"kooooooooooook",
		"kookkkkkkoook.",
		"kook....kok...",
		"...kck...kbbk.",
		"..kbbk...kbbk.",
		".kbbbkkkkkbbk.",
		"kbbbbbbbbbbbk.",
		".kcbbbbbbbbbk.",
		"..kbbkkkkkkk..",
		"...kbk........",
	},
	{ // a page and a pencil
		"kkkkkkkkk.kk..",
		"kwwwwwwwkkppk.",
		"kwbbbbwkgkpppk",
		"kwwwwwkyygkpk.",
		"kwnnwkyyykgk..",
		"kwwwkyyyokwk..",
		"kwbkyyyokwwk..",
		"kwkyyyokwwwk..",
		"kwkpyokbbwwk..",
		"kwkkkkwwwwwk..",
		"kwwwwwwwwwwk..",
		"kwmmmwbbbbwk..",
		"kwwwwwwwwwwk..",
		"kkkkkkkkkkkk..",
	},
	{ // the handheld with a graph
		"..kkkkkkkkkk..",
		".kwwwwwwwwwwk.",
		".kwkkkkkkkkwk.",
		".kwkcccccckwk.",
		".kwkccccrckwk.",
		".kwkcrcrcckwk.",
		".kwkccrccckwk.",
		".kwkkkkkkkkwk.",
		".kwwwwkkwwwwk.",
		".kwbgwkkwgbwk.",
		".kwwwwwwwwwwk.",
		".kwgwgwgwgwwk.",
		".kwwwwwwwwwwk.",
		"..kkkkkkkkkk..",
	},
	{ // a cartridge with a picture on it
		".kkkkkkkkkkkk.",
		"kddddddddddddk",
		"kdkgkgkgkgkgdk",
		"kddddddddddddk",
		"kdkkkkkkkkkkdk",
		"kdkmmmmmmyykdk",
		"kdkmmmmmmyykdk",
		"kdkmmnmmmmmkdk",
		"kdkmnnnmmnmkdk",
		"kdknnnnnnnnkdk",
		"kdkkkkkkkkkkdk",
		"kddddddddddddk",
		".kdkykykykydk.",
		"..kkkkkkkkkk..",
	},
	{ // a game controller
		"..............",
		"..............",
		"..kkkk..kkkk..",
		".kwwwwkkwwwwk.",
		"kwwkwwwwwwrwwk",
		"kwkkkwwwwrwrwk",
		"kwwkwwkkwwrwwk",
		"kwwwwwwwwwwwwk",
		"kwwwwwwwwwwwwk",
		"kwwwkkkkkkwwwk",
		"kwwk......kwwk",
		".kk........kk.",
		"..............",
		"..............",
	},
}

func (c *canvas) logo(x, y, n int) {
	for j, l := range logos[n] {
		for i := range l {
			if col, ok := logoColors[l[i]]; ok {
				c.dot(x+i, y+j, col)
			}
		}
	}
}
