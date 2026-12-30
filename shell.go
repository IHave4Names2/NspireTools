package main

// Labels: the picture and title a game shows in the shell. They are added to the end of the game's own .tns, where Ndless
// does not look, so they work for any game with native code and travel with the file. gameinfo in runner/clib.c reads them.

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	labelSize = 48
	labelTail = 4672
	labelHole = 1 << 24 // a pixel that is not painted
	shellBy   = "NspireTools shell"
)

type label struct {
	title string
	pix   [labelSize * labelSize]uint32
	color uint32 // of the cartridge
}

func to565(c uint32) uint16 {
	if c >= labelHole {
		return 0xF81F
	}
	v := uint16(c>>19&31<<11 | c>>10&63<<5 | c>>3&31)
	if v == 0xF81F {
		v--
	}
	return v
}

func from565(v uint16) uint32 {
	if v == 0xF81F {
		return labelHole
	}
	r, g, b := uint32(v>>11), uint32(v>>5&63), uint32(v&31)
	return (r<<3|r>>2)<<16 | (g<<2|g>>4)<<8 | (b<<3 | b>>2)
}

func (l *label) bytes() []byte {
	b := make([]byte, labelTail)
	copy(b, "NspireLogo1")
	t := asciiOnly(l.title)
	copy(b[12:43], t)
	le := binary.LittleEndian
	for i, c := range l.pix {
		le.PutUint16(b[44+2*i:], to565(c))
	}
	le.PutUint32(b[44+2*len(l.pix):], uint32(to565(l.color)))
	copy(b[labelTail-4:], "NTLG")
	return b
}

func hasLabel(b []byte) bool {
	return len(b) > labelTail+64 && bytes.HasSuffix(b, []byte("NTLG")) && bytes.HasPrefix(b[len(b)-labelTail:], []byte("NspireLogo1\x00"))
}

func labelOf(b []byte) *label {
	if !hasLabel(b) {
		return nil
	}
	b = b[len(b)-labelTail:]
	le := binary.LittleEndian
	l := &label{color: from565(le.Uint16(b[44+2*labelSize*labelSize:]))}
	t, _, _ := bytes.Cut(b[12:44], []byte{0})
	l.title = string(t)
	for i := range l.pix {
		l.pix[i] = from565(le.Uint16(b[44+2*i:]))
	}
	return l
}

func withLabel(b []byte, l *label) []byte {
	if hasLabel(b) {
		b = b[:len(b)-labelTail]
	}
	if l == nil {
		return b
	}
	return append(b[:len(b):len(b)], l.bytes()...)
}

// keepLabel carries the label of the file that is about to be replaced over to the new one.
func keepLabel(path string, fresh []byte) []byte {
	if !isNative(fresh) || hasLabel(fresh) {
		return fresh
	}
	if old, err := os.ReadFile(path); err == nil && hasLabel(old) {
		return append(fresh, old[len(old)-labelTail:]...)
	}
	return fresh
}

// isNative tells whether Ndless, and so the shell, can start the file.
func isNative(b []byte) bool {
	return len(b) > 64 && (string(b[:4]) == "Zehn" || string(b[:4]) == "PRG\x00" || string(b[:4]) == "bFLT")
}

func isShell(b []byte) bool {
	return isNative(b) && bytes.Contains(b[:min(len(b), 20000)], []byte(shellBy))
}

// nativeName is the name written in the program, or empty.
func nativeName(b []byte) string {
	le := binary.LittleEndian
	for at := 0; at+64 < min(len(b), 20<<10); at += 4 {
		if string(b[at:at+4]) != "Zehn" || le.Uint32(b[at+4:]) != 1 {
			continue
		}
		rel, flags, extra := int(le.Uint32(b[at+12:])), int(le.Uint32(b[at+16:])), int(le.Uint32(b[at+20:]))
		p := at + 32 + 4*rel
		if rel > 1<<20 || flags > 64 || extra > 4096 || p+4*flags+extra > len(b) {
			return ""
		}
		for i := 0; i < flags; i++ {
			if f := le.Uint32(b[p+4*i:]); f&255 == 8 && int(f>>8) < extra {
				s, _, _ := bytes.Cut(b[p+4*flags+int(f>>8):p+4*flags+extra], []byte{0})
				if t := strings.TrimSpace(string(s)); t != "(unknown)" && len(t) < 60 {
					return t
				}
			}
		}
		return ""
	}
	return ""
}

func gameTitle(path string, b []byte) string {
	t := nativeName(b)
	if t == "" {
		t = filepath.Base(path)
		for _, e := range []string{".tns", ".prg"} {
			if strings.HasSuffix(strings.ToLower(t), e) {
				t = t[:len(t)-len(e)]
			}
		}
	}
	return fit(asciiOnly(t), 31, false)
}

var labelHues = [...]uint32{0xE05050, 0xE88A3A, 0xD8B430, 0x7CB648, 0x38B078, 0x28A8A8, 0x3C7CD8, 0x5C64D8, 0x8C58D0, 0xBC50C0, 0xD84C84, 0x586070}

// autoLabel paints a label from the title: a pattern and its first letters.
func autoLabel(title string, variant int) *label {
	h := uint32(2166136261)
	for _, r := range title {
		h = (h ^ uint32(r)) * 16777619
	}
	h = (h ^ uint32(variant)) * 16777619
	h ^= h >> 13
	l := &label{title: title, color: labelHues[h%uint32(len(labelHues))]}
	c := newCanvas(labelSize, labelSize)
	a, b := blend(l.color, 0xFFFFFF, .18), blend(l.color, 0, .22)
	dark := blend(l.color, 0, .72)
	for y := 0; y < labelSize; y++ {
		for x := 0; x < labelSize; x++ {
			on := false
			switch h >> 8 % 6 {
			case 0:
				on = (x+y)/6%2 == 0
			case 1:
				on = (x/8+y/8)%2 == 0
			case 2:
				on = ((x-24)*(x-24)+(y-48)*(y-48))/170%2 == 0
			case 3:
				on = y/4%2 == 0
			case 4:
				on = x%8 < 2 || y%8 < 2
			default:
				on = (abs(x-24)+abs(y-24))/7%2 == 0
			}
			col := b
			if on {
				col = a
			}
			c.dot(x, y, blend(col, dark, float64(y)/float64(labelSize)*.7))
		}
	}
	words := strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	t := ""
	for _, w := range words {
		if len(t) < 2 {
			t += strings.ToUpper(w[:1])
		}
	}
	if len(words) == 1 && len(words[0]) > 1 {
		t = strings.ToUpper(words[0][:1]) + strings.ToLower(words[0][1:2])
	}
	if t != "" {
		size := 4
		if len(t) == 1 {
			size = 6
		}
		x, y := (labelSize-(len(t)*6-1)*size)/2, (labelSize-7*size)/2
		for dx := -1; dx <= 2; dx++ {
			for dy := -1; dy <= 2; dy++ {
				c.textSize(x+dx, y+dy, t, dark, size)
			}
		}
		c.textSize(x, y, t, 0xFFFFFF, size)
	}
	copy(l.pix[:], c.pix)
	return l
}

// importPicture shrinks a picture to a label. It keeps its shape; see-through parts stay unpainted.
func importPicture(m image.Image, fillAll bool) (out [labelSize * labelSize]uint32) {
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	for i := range out {
		out[i] = labelHole
	}
	if w < 1 || h < 1 {
		return
	}
	side := float64(max(w, h))
	if fillAll {
		side = float64(min(w, h))
	}
	step := side / labelSize
	x0, y0 := (float64(w)-side)/2, (float64(h)-side)/2
	for y := 0; y < labelSize; y++ {
		for x := 0; x < labelSize; x++ {
			// the average of the pixels underneath, or the nearest one when the picture is small
			var r, g, bl, al, n float64
			ax, ay := x0+float64(x)*step, y0+float64(y)*step
			k := max(1, min(16, int(step+.5)))
			for j := 0; j < k; j++ {
				for i := 0; i < k; i++ {
					px, py := int(floor(ax+(float64(i)+.5)*step/float64(k))), int(floor(ay+(float64(j)+.5)*step/float64(k)))
					n++
					if px < 0 || py < 0 || px >= w || py >= h {
						continue
					}
					q := color.NRGBAModel.Convert(m.At(b.Min.X+px, b.Min.Y+py)).(color.NRGBA)
					t := float64(q.A) / 255
					r, g, bl, al = r+float64(q.R)*t, g+float64(q.G)*t, bl+float64(q.B)*t, al+t
				}
			}
			if al/n >= .5 {
				out[y*labelSize+x] = uint32(r/al+.5)<<16 | uint32(g/al+.5)<<8 | uint32(bl/al+.5)
			}
		}
	}
	return
}

func floor(f float64) float64 {
	n := float64(int(f))
	if n > f {
		n--
	}
	return n
}

// mainColor picks the color that stands out most, for the cartridge.
func mainColor(p []uint32) uint32 {
	count := map[uint32]float64{}
	best, most := uint32(0x586070), 0.0
	for _, c := range p {
		if c >= labelHole {
			continue
		}
		_, s, v := toHSV(c)
		k := c & 0xE0E0E0
		count[k] += .05 + s*v
		if count[k] > most {
			best, most = c, count[k]
		}
	}
	h, s, v := toHSV(best)
	return fromHSV(h, min(s, .8), max(.35, min(v, .85)))
}

//go:embed examples/shell.c
var shellC string

// shellSource is the shell's program with a name and the colors of a look filled in.
func shellSource(name string, l *look) string {
	n := strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' {
			return '\''
		}
		return r
	}, fit(asciiOnly(strings.TrimSpace(name)), 23, false))
	if n == "" {
		n = "Cartridge"
	}
	top, bottom := l.bg, blend(l.bg, l.accent, .3)
	if !l.dark {
		top, bottom = blend(l.bg, 0xFFFFFF, .3), blend(l.bg, l.accent, .18)
	}
	accent := l.accent
	if contrast(accent, l.panel) < 2.5 {
		accent = readable(accent, l.panel, 3)
	}
	var cs []string
	for _, c := range []uint32{top, bottom, accent, l.text, l.dim, l.panel} {
		cs = append(cs, fmt.Sprintf("0x%04X", to565(c)))
	}
	lines := strings.Split(strings.ReplaceAll(shellC, "\r\n", "\n"), "\n")
	for i, t := range lines {
		if strings.HasPrefix(t, "#define SHELL_NAME ") {
			lines[i] = `#define SHELL_NAME "` + n + `"`
		} else if strings.HasPrefix(t, "#define APP_COLORS ") {
			lines[i] = "#define APP_COLORS " + strings.Join(cs, ", ")
		}
	}
	return strings.Join(lines, "\n")
}

// buildShell compiles the shell.
func buildShell(name string, l *look) []byte {
	b, msgs := compileSource(langC, "Cartridge", shellSource(name, l), "")
	if b == nil {
		panic(fmt.Sprint("the shell does not compile: ", msgs))
	}
	return b
}
