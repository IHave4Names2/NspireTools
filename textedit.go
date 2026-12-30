package main

// The text editor of the "Write" page. The same code runs one-line boxes.

import (
	"regexp"
	"strings"
	"unicode"
)

type tpos struct{ l, c int }

func (a tpos) before(b tpos) bool { return a.l < b.l || a.l == b.l && a.c < b.c }

type change struct {
	at       tpos
	old, new string
	cur      tpos
	typing   bool
}

type textEdit struct {
	lines                [][]rune
	cur                  tpos
	anchor               tpos // the other end of the selection
	top                  int  // first line shown
	left                 int
	want                 int // column to keep when moving up and down
	single               bool
	undo                 []change
	redo                 []change
	saved                int // length of undo when last saved, -1 if that state is gone
	lang                 language
	color                bool
	state                []byte // multi-line comment state at the start of each line
	valid                int
	drag                 bool
	reveal               bool
	mark                 int // line with a mistake, counted from 1
	maxSize              int
	tab                  int // spaces for one step
	auto, numbers, plain bool
}

func newEdit(single bool) *textEdit {
	return &textEdit{lines: [][]rune{{}}, single: single, want: -1, maxSize: 4 << 20, tab: 4, auto: true, numbers: true}
}

func (e *textEdit) String() string {
	var b strings.Builder
	for i, l := range e.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(string(l))
	}
	return b.String()
}

func cleanText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' || r == 127 || r == 0xFEFF {
			return -1
		}
		return r
	}, s)
}

func (e *textEdit) set(s string) {
	s = cleanText(s)
	if e.single {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	e.lines = nil
	for _, l := range strings.Split(s, "\n") {
		n := 0
		for n < len(l) && l[n] == '\t' { // tabs in front of a line become spaces
			n++
		}
		e.lines = append(e.lines, []rune(strings.Repeat(" ", n*e.tab)+l[n:]))
	}
	e.cur, e.anchor, e.top, e.left, e.want = tpos{}, tpos{}, 0, 0, -1
	e.undo, e.redo, e.saved, e.valid, e.mark = nil, nil, 0, 0, 0
	if e.single {
		e.cur = e.end()
		e.anchor = e.cur
	}
}

func (e *textEdit) changed() bool { return len(e.undo) != e.saved }
func (e *textEdit) markSaved() {
	e.saved = len(e.undo)
	if n := len(e.undo); n > 0 {
		e.undo[n-1].typing = false
	}
}
func (e *textEdit) end() tpos { n := len(e.lines) - 1; return tpos{n, len(e.lines[n])} }
func (e *textEdit) sel() (tpos, tpos) {
	if e.anchor.before(e.cur) {
		return e.anchor, e.cur
	}
	return e.cur, e.anchor
}
func (e *textEdit) hasSel() bool { return e.cur != e.anchor }

func (e *textEdit) get(a, b tpos) string {
	if a.l == b.l {
		return string(e.lines[a.l][a.c:b.c])
	}
	var s strings.Builder
	s.WriteString(string(e.lines[a.l][a.c:]))
	for i := a.l + 1; i < b.l; i++ {
		s.WriteByte('\n')
		s.WriteString(string(e.lines[i]))
	}
	s.WriteByte('\n')
	s.WriteString(string(e.lines[b.l][:b.c]))
	return s.String()
}

// swap puts text in the place of a to b and returns where the new text ends.
func (e *textEdit) swap(a, b tpos, text string) tpos {
	parts := strings.Split(text, "\n")
	tail := append([]rune{}, e.lines[b.l][b.c:]...)
	fresh := make([][]rune, len(parts))
	for i, p := range parts {
		fresh[i] = []rune(p)
	}
	fresh[0] = append(append([]rune{}, e.lines[a.l][:a.c]...), fresh[0]...)
	last := len(fresh) - 1
	end := tpos{a.l + last, len(fresh[last])}
	fresh[last] = append(fresh[last], tail...)
	if a.l == b.l && len(fresh) == 1 {
		e.lines[a.l] = fresh[0]
	} else {
		e.lines = append(e.lines[:a.l:a.l], append(fresh, e.lines[b.l+1:]...)...)
	}
	e.valid = min(e.valid, a.l)
	e.mark = 0
	return end
}

func (e *textEdit) replace(a, b tpos, text string, typing bool) {
	old := e.get(a, b)
	if old == "" && text == "" {
		return
	}
	if e.saved > len(e.undo) {
		e.saved = -1
	}
	n := len(e.undo)
	before := e.cur
	end := e.swap(a, b, text)
	if n > 0 && typing && e.undo[n-1].typing && old == "" && n != e.saved && !strings.HasPrefix(text, " ") {
		u := &e.undo[n-1]
		if p := advance(u.at, u.new); p == a {
			u.new += text
			e.redo = nil
			e.cur, e.anchor, e.want, e.reveal = end, end, -1, true
			return
		}
	}
	e.undo = append(e.undo, change{a, old, text, before, typing})
	if len(e.undo) > 3000 {
		e.undo = append([]change{}, e.undo[500:]...)
		e.saved = max(-1, e.saved-500)
	}
	e.redo = nil
	e.cur, e.anchor, e.want, e.reveal = end, end, -1, true
}

func advance(p tpos, s string) tpos {
	for _, r := range s {
		if r == '\n' {
			p = tpos{p.l + 1, 0}
		} else {
			p.c++
		}
	}
	return p
}

func (e *textEdit) insert(s string, typing bool) {
	a, b := e.sel()
	s = cleanText(s)
	if e.single {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	if e.maxSize < 1000 && len(e.lines[0])-cells(e.get(a, b))+cells(s) > e.maxSize {
		return
	}
	e.replace(a, b, s, typing)
}

func (e *textEdit) undoOne() {
	if n := len(e.undo); n > 0 {
		u := e.undo[n-1]
		e.undo = e.undo[:n-1]
		e.swap(u.at, advance(u.at, u.new), u.old)
		e.redo = append(e.redo, u)
		e.cur, e.anchor, e.reveal = u.cur, u.cur, true
	}
}
func (e *textEdit) redoOne() {
	if n := len(e.redo); n > 0 {
		u := e.redo[n-1]
		e.redo = e.redo[:n-1]
		end := e.swap(u.at, advance(u.at, u.old), u.new)
		e.undo = append(e.undo, u)
		e.cur, e.anchor, e.reveal = end, end, true
	}
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func (e *textEdit) step(p tpos, d int) tpos {
	if d < 0 {
		if p.c > 0 {
			return tpos{p.l, p.c - 1}
		}
		if p.l > 0 {
			return tpos{p.l - 1, len(e.lines[p.l-1])}
		}
		return p
	}
	if p.c < len(e.lines[p.l]) {
		return tpos{p.l, p.c + 1}
	}
	if p.l < len(e.lines)-1 {
		return tpos{p.l + 1, 0}
	}
	return p
}

func (e *textEdit) word(p tpos, d int) tpos {
	at := func(p tpos) rune {
		if d < 0 {
			p.c--
		}
		if p.c < 0 || p.c >= len(e.lines[p.l]) {
			return '\n'
		}
		return e.lines[p.l][p.c]
	}
	q := e.step(p, d)
	if at(p) == '\n' {
		return q
	}
	p = q
	for at(p) == ' ' {
		p = e.step(p, d)
	}
	if w := at(p); wordRune(w) {
		for wordRune(at(p)) {
			p = e.step(p, d)
		}
	}
	return p
}

func (e *textEdit) clamp(p tpos) tpos {
	p.l = max(0, min(p.l, len(e.lines)-1))
	p.c = max(0, min(p.c, len(e.lines[p.l])))
	return p
}

func (e *textEdit) goTo(line int) {
	p := e.clamp(tpos{line - 1, 0})
	for p.c < len(e.lines[p.l]) && e.lines[p.l][p.c] == ' ' {
		p.c++
	}
	e.cur, e.anchor, e.mark, e.reveal = p, p, line, true
	e.top = max(0, p.l-6)
}

func (e *textEdit) selectWord() {
	p := e.cur
	l := e.lines[p.l]
	a, b := p.c, p.c
	for a > 0 && wordRune(l[a-1]) {
		a--
	}
	for b < len(l) && wordRune(l[b]) {
		b++
	}
	e.anchor, e.cur = tpos{p.l, a}, tpos{p.l, b}
}

func (e *textEdit) indent(back bool) {
	a, b := e.sel()
	if a.l == b.l && !back {
		e.insert(strings.Repeat(" ", e.tab-a.c%e.tab), true)
		return
	}
	if b.c == 0 && b.l > a.l {
		b = tpos{b.l - 1, len(e.lines[b.l-1])}
	}
	var out []string
	for i := a.l; i <= b.l; i++ {
		s := string(e.lines[i])
		if back {
			for k := 0; k < e.tab && strings.HasPrefix(s, " "); k++ {
				s = s[1:]
			}
		} else if s != "" {
			s = strings.Repeat(" ", e.tab) + s
		}
		out = append(out, s)
	}
	from, to := tpos{a.l, 0}, tpos{b.l, len(e.lines[b.l])}
	col := e.cur.c
	if s := strings.Join(out, "\n"); s != e.get(from, to) {
		multi := a.l != b.l
		e.replace(from, to, s, false)
		if multi {
			e.anchor = from
		} else {
			e.cur = e.clamp(tpos{a.l, max(0, col-e.tab)})
			e.anchor = e.cur
		}
	}
}

// key carries out a key press; rows is how many lines are visible. It reports whether the key was used.
func (e *textEdit) key(in *input, rows int, p platform) bool {
	k := in.key
	move := func(to tpos) {
		e.cur = e.clamp(to)
		if !in.shift {
			e.anchor = e.cur
		}
		e.reveal = true
		if n := len(e.undo); n > 0 {
			e.undo[n-1].typing = false
		}
	}
	vertical := func(d int) {
		if e.want < 0 {
			e.want = e.cur.c
		}
		w := e.want
		move(tpos{e.cur.l + d, w})
		e.want = w
	}
	if k != keyUp && k != keyDown && k != keyPageUp && k != keyPageDown {
		defer func() { e.want = -1 }()
	}
	a, b := e.sel()
	switch k {
	case keyLeft:
		if in.ctrl {
			move(e.word(e.cur, -1))
		} else if e.hasSel() && !in.shift {
			move(a)
		} else {
			move(e.step(e.cur, -1))
		}
	case keyRight:
		if in.ctrl {
			move(e.word(e.cur, 1))
		} else if e.hasSel() && !in.shift {
			move(b)
		} else {
			move(e.step(e.cur, 1))
		}
	case keyUp, keyDown, keyPageUp, keyPageDown:
		if e.single {
			return false
		}
		d := map[int]int{keyUp: -1, keyDown: 1, keyPageUp: -max(1, rows-1), keyPageDown: max(1, rows-1)}[k]
		if in.ctrl && (k == keyUp || k == keyDown) {
			e.top = max(0, min(e.top+d, len(e.lines)-1))
			return true
		}
		vertical(d)
	case keyHome:
		if in.ctrl {
			move(tpos{})
			break
		}
		n := 0
		for l := e.lines[e.cur.l]; n < len(l) && l[n] == ' '; n++ {
		}
		if e.cur.c == n {
			n = 0
		}
		move(tpos{e.cur.l, n})
	case keyEnd:
		if in.ctrl {
			move(e.end())
		} else {
			move(tpos{e.cur.l, len(e.lines[e.cur.l])})
		}
	case keyBack:
		if e.hasSel() {
			e.replace(a, b, "", false)
			break
		}
		from := e.step(e.cur, -1)
		if in.ctrl {
			from = e.word(e.cur, -1)
		} else if s := string(e.lines[a.l][:a.c]); !e.single && s != "" && strings.Trim(s, " ") == "" {
			from = tpos{a.l, (a.c - 1) / e.tab * e.tab} // back to the last indentation step
		}
		e.replace(from, e.cur, "", false)
	case keyDelete:
		if in.shift {
			return false
		}
		if !e.hasSel() {
			b = e.step(e.cur, 1)
			if in.ctrl {
				b = e.word(e.cur, 1)
			}
		}
		e.replace(a, b, "", false)
	case keyEnter:
		if e.single {
			return false
		}
		l := e.lines[a.l]
		n := 0
		for n < a.c && l[n] == ' ' {
			n++
		}
		t := strings.TrimRight(string(l[:a.c]), " ")
		if (e.lang == langC || e.lang == langCpp) && strings.HasSuffix(t, "{") {
			n += e.tab
		}
		if !e.auto {
			n = 0
		}
		e.insert("\n"+strings.Repeat(" ", n), false)
	case keyTab:
		if e.single || in.ctrl {
			return false
		}
		e.indent(in.shift)
	default:
		if !in.ctrl {
			return false
		}
		switch k {
		case 'A':
			e.anchor, e.cur = tpos{}, e.end()
		case 'C', 'X':
			if e.hasSel() {
				p.setClipboard(strings.ReplaceAll(e.get(a, b), "\n", "\r\n"))
				if k == 'X' {
					e.replace(a, b, "", false)
				}
			}
		case 'V':
			if s := p.clipboard(); s != "" {
				e.insert(s, false)
			}
		case 'Z':
			if in.shift {
				e.redoOne()
			} else {
				e.undoOne()
			}
		case 'Y':
			e.redoOne()
		default:
			return false
		}
	}
	return true
}

/* ---- colors for the parts of a program ---- */

const (
	cText = iota
	cWord
	cString
	cComment
	cNumber
	cLibrary
)

var armReg = regexp.MustCompile(`^(?i:r\d\d?|sp|lr|pc|cpsr)$`)

var cppWords, luaLibrary, cLibraryWords = map[string]bool{}, map[string]bool{}, map[string]bool{}

func init() {
	for _, w := range strings.Fields("bool catch class const_cast constexpr decltype delete dynamic_cast explicit false final friend inline mutable namespace new noexcept nullptr operator override private protected public reinterpret_cast static_assert static_cast template this throw true try typeid typename using virtual auto std register volatile restrict extern asm") {
		cppWords[w] = true
	}
	for _, w := range strings.Fields("platform gc document timer on string table math cursor clipboard toolpalette print pairs ipairs tostring tonumber type") {
		luaLibrary[w] = true
	}
	for _, w := range strings.FieldsFunc(cPrelude, func(r rune) bool { return !wordRune(r) }) {
		if !strings.HasSuffix(w, "_") && len(w) > 1 {
			cLibraryWords[w] = true
		}
	}
	for _, w := range strings.Fields("format text pixels transparent color size seed data low high prompt out to from code define x0 y0 x1 y1") {
		delete(cLibraryWords, w)
	}
	cLibraryWords["text"] = true
}

// paint gives a color to each character of a line; in is the state left by the line before.
func paintLine(l []rune, lang language, in byte) (col []byte, out byte) {
	col = make([]byte, len(l))
	set := func(a, b int, c byte) {
		for ; a < b && a < len(l); a++ {
			col[a] = c
		}
	}
	at := func(i int, s string) bool {
		for k, r := range s {
			if i+k >= len(l) || l[i+k] != r {
				return false
			}
		}
		return true
	}
	cpp, asm := lang == langCpp, lang == langAsm
	if cpp {
		lang = langC
	}
	closer := map[language]string{langC: "*/", langAsm: "*/", langLua: "]]"}[lang]
	i := 0
	if lang == langText {
		return
	}
	if in == 0 && lang == langBasic && at(0, "//") {
		set(0, len(l), cComment)
		return
	}
	for i < len(l) || in != 0 {
		if in != 0 {
			kind := byte(cComment)
			if in == 2 {
				kind = cString
			}
			j := i
			for j < len(l) && !at(j, closer) {
				j++
			}
			if j >= len(l) {
				set(i, len(l), kind)
				return col, in
			}
			set(i, j+2, kind)
			i, in = j+2, 0
			continue
		}
		r := l[i]
		switch {
		case (lang == langC || asm) && at(i, "//") || asm && (r == '@' || r == '#' && i == 0 && !at(i, "#include") && !at(i, "#define") && !at(i, "#if") && !at(i, "#e")) || lang == langLua && at(i, "--") && !at(i, "--[["):
			set(i, len(l), cComment)
			return
		case (lang == langC || asm) && at(i, "/*"):
			set(i, i+2, cComment)
			i, in = i+2, 1
		case lang == langLua && at(i, "--[["):
			set(i, i+4, cComment)
			i, in = i+4, 1
		case lang == langLua && at(i, "[["):
			set(i, i+2, cString)
			i, in = i+2, 2
		case r == '"' || r == '\'' && lang != langBasic:
			j := i + 1
			for j < len(l) && l[j] != r && !(lang == langBasic && (l[j] == '→' || at(j, "->"))) {
				if l[j] == '\\' && lang != langBasic {
					j++
				}
				j++
			}
			if lang != langBasic || j < len(l) && l[j] == r {
				j++
			}
			set(i, j, cString)
			i = j
		case r >= '0' && r <= '9':
			j := i
			for j < len(l) && (wordRune(l[j]) || l[j] == '.') && !(lang == langBasic && l[j] > '9') {
				j++
			}
			set(i, max(j, i+1), cNumber)
			i = max(j, i+1)
		case lang == langC && r == '#', asm && r == '.':
			j := i + 1
			for j < len(l) && wordRune(l[j]) {
				j++
			}
			set(i, j, cWord)
			i = j
		case wordRune(r):
			j := i
			for j < len(l) && wordRune(l[j]) {
				j++
			}
			w := string(l[i:j])
			switch {
			case lang == langC && keywords[w], cpp && cppWords[w], asm && at(j, ":"), lang == langLua && luaKeywords[w], lang == langBasic && len(w) > 1:
				set(i, j, cWord)
			case lang == langC && cLibraryWords[w], asm && armReg.MatchString(w), lang == langLua && luaLibrary[w]:
				set(i, j, cLibrary)
			}
			i = j
		default:
			i++
		}
	}
	return
}

func (e *textEdit) colors(line int) []byte {
	if !e.color {
		return nil
	}
	if len(e.state) != len(e.lines)+1 {
		old := e.state
		e.state = make([]byte, len(e.lines)+1)
		copy(e.state, old)
	}
	for e.valid < line {
		_, e.state[e.valid+1] = paintLine(e.lines[e.valid], e.lang, e.state[e.valid])
		e.valid++
	}
	c, _ := paintLine(e.lines[line], e.lang, e.state[line])
	return c
}
