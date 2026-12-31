package main

// C as blocks: reads a C program into a tree of blocks and writes it back. The text stays the program; blocks are only
// another way to look at it and to change it. What has no block of its own becomes a block with the C text in it.

import (
	"regexp"
	"slices"
	"strings"
)

// blockKind describes one kind of block. In the label {0:num} is a place to fill in, in the code $0 is where it goes.
type blockKind struct {
	id, cat, label string
	code           string
	args           []string // what a new one has
	rest           bool     // the last place takes all remaining arguments of a call
	body           bool     // other blocks go inside
	top            bool     // allowed outside of functions
	hint           string

	parts []labelPart
	fn    string // the function it calls
}

type labelPart struct {
	text string
	slot int // -1 for text
	kind string
}

type block struct {
	k     *blockKind
	args  []string
	head  string // for a loop: how it was written
	raw   []string
	tail  string // a comment at the end of the line
	gap   bool   // an empty line before it
	body  []*block
	other []*block // else
	els   bool
	line  int // where it starts and ends in the text, counted from 1
	end   int
}

var blockCats = []struct {
	name  string
	color uint32
}{{"Start", 0xB8860B}, {"Control", 0xC96A12}, {"Draw", 0x2F6FD0}, {"Keys", 0x1C8A8A}, {"Numbers", 0xC2452D}, {"Values", 0x3E8E3E}, {"Memory", 0x7A4BB5}, {"Mine", 0xB23A78}}

var blockKinds = []*blockKind{
	{id: "main", cat: "Start", label: "when the program starts", code: "$0 main($1)", args: []string{"int", ""}, body: true, top: true, hint: "Every program needs one. It begins here"},
	{id: "func", cat: "Start", label: "function {1:name} ( {2:text} ) gives {0:type}", code: "$0 $1($2)", args: []string{"void", "jump", ""}, body: true, top: true, hint: "Blocks with a name of their own. Use it from the Mine list"},
	{id: "return", cat: "Start", label: "end with {0:num}", code: "return $0;", args: []string{"0"}, hint: "Leaves the function and gives back a value. In the start block it ends the program"},
	{id: "leave", cat: "Start", label: "end here", code: "return;", hint: "Leaves the function"},
	{id: "note", cat: "Start", label: "note {0:text}", code: "//$0", args: []string{" what this does"}, top: true, hint: "Only for people who read the program"},
	{id: "raw", cat: "Start", label: "C {0:text}", code: "$0", args: []string{"srand(seconds());"}, top: true, hint: "Any line of C. Click it to write"},

	{id: "if", cat: "Control", label: "if {0:cond}", code: "if ($0)", args: []string{"x > 10"}, body: true, hint: "The blocks inside run only when this is true"},
	{id: "ifelse", cat: "Control", label: "if {0:cond}", code: "if ($0)", args: []string{"x > 10"}, body: true, hint: "One or the other"},
	{id: "forever", cat: "Control", label: "forever", code: "while (true)", body: true, hint: "Again and again, until stop or the end of the program"},
	{id: "while", cat: "Control", label: "as long as {0:cond}", code: "while ($0)", args: []string{"!key(ESC)"}, body: true, hint: "Again and again while this is true"},
	{id: "repeat", cat: "Control", label: "repeat {1:num} times, count with {0:name}", code: "for (int $0 = 0; $0 < $1; $0++)", args: []string{"i", "10"}, body: true, hint: "The counter goes 0, 1, 2 ..."},
	{id: "for", cat: "Control", label: "for {0:text}", code: "for ($0)", args: []string{"int i = 10; i > 0; i--"}, body: true, hint: "Start; go on while; after each round"},
	{id: "break", cat: "Control", label: "stop this loop", code: "break;", hint: "Goes on after the loop"},
	{id: "continue", cat: "Control", label: "next round", code: "continue;", hint: "Skips the rest of this round of the loop"},
	{label: "show the picture, {0:num} ms a round", cat: "Control", code: "frame($0);", args: []string{"33"}, hint: "At the end of a game's loop. 33 gives 30 pictures a second"},
	{label: "wait {0:num} ms", cat: "Control", code: "wait($0);", args: []string{"500"}, hint: "1000 is one second"},
	{label: "end the program, {0:num}", cat: "Control", code: "exit($0);", args: []string{"0"}},

	{label: "clear the screen {0:color}", cat: "Draw", code: "clear($0);", args: []string{"BLACK"}},
	{label: "write {2:text} at {0:num} {1:num} {3:color}", cat: "Draw", code: "text($0, $1, $2, $3);", args: []string{"10", "10", "\"Hello!\"", "WHITE"}, hint: "x goes 0 to 319 to the right, y goes 0 to 239 down"},
	{label: "write big {2:text} at {0:num} {1:num} {3:color} size {4:num}", cat: "Draw", code: "bigtext($0, $1, $2, $3, $4);", args: []string{"70", "100", "\"GAME OVER\"", "RED", "3"}},
	{label: "write {3:text} with values, at {0:num} {1:num} {2:color}", cat: "Draw", code: "textf($0, $1, $2, $3);", rest: true, args: []string{"5", "5", "WHITE", "\"Score %d\", score"}, hint: "%d is where the number goes"},
	{label: "box at {0:num} {1:num} size {2:num} {3:num} {4:color}", cat: "Draw", code: "fill($0, $1, $2, $3, $4);", args: []string{"100", "100", "40", "20", "GREEN"}, hint: "x, y, width, height"},
	{label: "frame at {0:num} {1:num} size {2:num} {3:num} {4:color}", cat: "Draw", code: "rect($0, $1, $2, $3, $4);", args: []string{"100", "100", "40", "20", "WHITE"}, hint: "Only the outline. x, y, width, height"},
	{label: "disc at {0:num} {1:num} radius {2:num} {3:color}", cat: "Draw", code: "disc($0, $1, $2, $3);", args: []string{"160", "120", "10", "YELLOW"}},
	{label: "circle at {0:num} {1:num} radius {2:num} {3:color}", cat: "Draw", code: "circle($0, $1, $2, $3);", args: []string{"160", "120", "10", "WHITE"}, hint: "Only the outline"},
	{label: "line from {0:num} {1:num} to {2:num} {3:num} {4:color}", cat: "Draw", code: "line($0, $1, $2, $3, $4);", args: []string{"0", "0", "319", "239", "WHITE"}},
	{label: "dot at {0:num} {1:num} {2:color}", cat: "Draw", code: "pixel($0, $1, $2);", args: []string{"160", "120", "WHITE"}},
	{label: "sprite {4:num} at {0:num} {1:num} size {2:num} {3:num} see-through {5:color}", cat: "Draw", code: "sprite($0, $1, $2, $3, $4, $5);", args: []string{"x", "y", "16", "16", "player", "MAGENTA"}, hint: "A list of colors, see Help"},
	{label: "show the picture", cat: "Draw", code: "show();", hint: "Nothing is seen before this, a wait or frame"},
	{label: "print {0:text}", cat: "Draw", code: "printf($0);", rest: true, args: []string{"\"x is %d\\n\", x"}, hint: "Line under line, like on a typewriter"},

	{label: "wait for any key", cat: "Keys", code: "getkey();"},
	{label: "ask {0:text}, put {2:num} letters into {1:var}", cat: "Keys", code: "input($0, $1, $2);", args: []string{"\"Your name?\"", "name", "20"}, hint: "The answer goes into a list of char"},

	{id: "int", cat: "Numbers", label: "new number {0:name} = {1:num}", code: "int $0 = $1;", args: []string{"score", "0"}, top: true, hint: "Make it before you use it. Outside of all functions, every function can use it"},
	{id: "decl", cat: "Numbers", label: "new {0:type} {1:text}", code: "$0 $1;", args: []string{"int", "list[10]"}, top: true, hint: "Other kinds: a list, a float, a text"},
	{id: "set", cat: "Numbers", label: "set {0:var} to {1:num}", code: "$0 = $1;", args: []string{"score", "0"}},
	{id: "add", cat: "Numbers", label: "add {1:num} to {0:var}", code: "$0 += $1;", args: []string{"score", "10"}},
	{id: "sub", cat: "Numbers", label: "take {1:num} from {0:var}", code: "$0 -= $1;", args: []string{"lives", "10"}},
	{id: "inc", cat: "Numbers", label: "one more {0:var}", code: "$0++;", args: []string{"score"}},
	{id: "dec", cat: "Numbers", label: "one less {0:var}", code: "$0--;", args: []string{"lives"}},

	{label: "save {0:var}, {1:num} bytes", cat: "Memory", code: "save($0, $1);", args: []string{"&best", "sizeof(best)"}, hint: "Stays on the calculator for the next time"},
	{label: "load into {0:var}, {1:num} bytes", cat: "Memory", code: "load($0, $1);", args: []string{"&best", "sizeof(best)"}, hint: "What was saved the last time. Without a save nothing changes"},
	{label: "mix the random numbers with {0:num}", cat: "Memory", code: "srand($0);", args: []string{"seconds()"}},
}

// blockValues can be dropped on any place of a block. @ becomes what was there.
var blockValues = []struct{ code, hint string }{
	{"key(LEFT)", "True while the key is held"}, {"key(RIGHT)", "True while the key is held"}, {"key(UP)", "True while the key is held"}, {"key(DOWN)", "True while the key is held"},
	{"pressed(ENTER)", "True once each time the key goes down"}, {"pressed('a')", "Letters and digits go in ' '"}, {"getkey()", "Waits for a key and gives it"},
	{"randint(1, 6)", "A random number, from the first to the last"},
	{"@ > 0", "Is it more"}, {"@ < 0", "Is it less"}, {"@ == 0", "Is it the same. Two ="}, {"@ != 0", "Is it something else"},
	{"@ && true", "Both must be true"}, {"@ || true", "One must be true"}, {"!(@)", "The opposite"},
	{"@ + 1", "Plus"}, {"@ - 1", "Minus"}, {"@ * 2", "Times"}, {"@ / 2", "Divided, without the rest"}, {"@ % 2", "What is left over after dividing"},
	{"min(@, 100)", "The smaller one"}, {"max(@, 0)", "The bigger one"}, {"abs(@)", "Without the minus"},
	{"seconds()", "The calculator's clock"}, {"getpixel(x, y)", "The color of a dot"}, {"WIDTH", "320"}, {"HEIGHT", "240"}, {"RGB(255, 128, 0)", "Any color: red, green, blue, each 0 to 255"},
}

var blockColors = strings.Fields("BLACK WHITE RED GREEN BLUE YELLOW CYAN MAGENTA ORANGE PINK PURPLE BROWN GRAY LIGHTGRAY DARKGRAY DARKGREEN NAVY SKY")
var blockColorOf = map[string]uint16{"BLACK": 0, "WHITE": 0xFFFF, "RED": 0xF800, "GREEN": 0x07E0, "BLUE": 0x001F, "YELLOW": 0xFFE0, "CYAN": 0x07FF, "MAGENTA": 0xF81F, "ORANGE": 0xFD20, "PINK": 0xFDF9, "PURPLE": 0x801F, "BROWN": 0x8A22, "GRAY": 0x8410, "LIGHTGRAY": 0xC618, "DARKGRAY": 0x4208, "DARKGREEN": 0x03E0, "NAVY": 0x0010, "SKY": 0x867D}

var kindByID, kindByFn = map[string]*blockKind{}, map[string]*blockKind{}
var labelRe = regexp.MustCompile(`\{(\d):(\w+)\}`)

func init() {
	for _, k := range blockKinds {
		k.prepare()
		if k.id != "" {
			kindByID[k.id] = k
		} else {
			k.fn = k.code[:strings.IndexByte(k.code, '(')]
			kindByFn[k.fn] = k
		}
	}
}

func (k *blockKind) prepare() {
	at := 0
	for _, m := range labelRe.FindAllStringSubmatchIndex(k.label, -1) {
		if t := strings.TrimSpace(k.label[at:m[0]]); t != "" {
			k.parts = append(k.parts, labelPart{t, -1, ""})
		}
		k.parts = append(k.parts, labelPart{"", int(k.label[m[2]] - '0'), k.label[m[4]:m[5]]})
		at = m[1]
	}
	if t := strings.TrimSpace(k.label[at:]); t != "" {
		k.parts = append(k.parts, labelPart{t, -1, ""})
	}
}

// callKind is the block for a function without one of its own.
func callKind(fn string, n int) *blockKind {
	k := &blockKind{cat: "Mine", label: "do " + fn, fn: fn, code: fn + "("}
	for i := range min(n, 10) {
		k.label += " {" + string(rune('0'+i)) + ":num}"
		if i > 0 {
			k.code += ", "
		}
		k.code += "$" + string(rune('0'+i))
	}
	k.code += ");"
	k.prepare()
	return k
}

func (k *blockKind) fresh() *block {
	b := &block{k: k, args: append([]string{}, k.args...)}
	if k.id == "ifelse" {
		b.k, b.els = kindByID["if"], true
	}
	return b
}

/* ---- reading ---- */

type blockReader struct {
	s    string
	i    int
	line int // of upto
	upto int
}

type cannotRead struct{}

func (p *blockReader) lineAt(i int) int {
	if i < p.upto {
		p.line, p.upto = 1, 0
	}
	p.line += strings.Count(p.s[p.upto:i], "\n")
	p.upto = i
	return p.line
}

// skip goes over one string, comment or bracket that starts at i, or one character.
func (p *blockReader) skip(i int) int {
	s := p.s
	switch c := s[i]; {
	case c == '"' || c == '\'':
		for i++; i < len(s) && s[i] != c && s[i] != '\n'; i++ {
			if s[i] == '\\' {
				i++
			}
		}
		if i >= len(s) || s[i] != c {
			panic(cannotRead{})
		}
		return i + 1
	case strings.HasPrefix(s[i:], "//"):
		if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
			return i + n
		}
		return len(s)
	case strings.HasPrefix(s[i:], "/*"):
		if n := strings.Index(s[i:], "*/"); n >= 0 {
			return i + n + 2
		}
		panic(cannotRead{})
	case c == '(' || c == '[' || c == '{':
		end := map[byte]byte{'(': ')', '[': ']', '{': '}'}[c]
		for i++; i < len(s) && s[i] != end; {
			if s[i] == ')' || s[i] == ']' || s[i] == '}' {
				panic(cannotRead{})
			}
			i = p.skip(i)
		}
		if i >= len(s) {
			panic(cannotRead{})
		}
		return i + 1
	}
	return i + 1
}

func (p *blockReader) space() (lines int) {
	for p.i < len(p.s) && strings.IndexByte(" \t\n", p.s[p.i]) >= 0 {
		if p.s[p.i] == '\n' {
			lines++
		}
		p.i++
	}
	return
}

// until finds the first of the characters outside of strings, comments and brackets.
func (p *blockReader) until(i int, set string) int {
	for i < len(p.s) && strings.IndexByte(set, p.s[i]) < 0 {
		if strings.IndexByte(")]}", p.s[i]) >= 0 {
			break
		}
		i = p.skip(i)
	}
	return i
}

func (p *blockReader) word() string {
	j := p.i
	for j < len(p.s) && (p.s[j] == '_' || p.s[j]|32 >= 'a' && p.s[j]|32 <= 'z' || p.s[j] >= '0' && p.s[j] <= '9') {
		j++
	}
	return p.s[p.i:j]
}

func (p *blockReader) rawBlock(from, to int) *block {
	text := strings.TrimRight(p.s[from:to], " \t\n")
	b := &block{k: kindByID["raw"], line: p.lineAt(from), end: p.lineAt(from + len(text))}
	l := strings.Split(text, "\n")
	if len(l) == 1 {
		b.args = []string{text}
		return b
	}
	// the lines after the first lose the indentation that the first one had
	col := from - strings.LastIndexByte(p.s[:from], '\n') - 1
	for i := 1; i < len(l); i++ {
		for n := 0; n < col && strings.HasPrefix(l[i], " "); n++ {
			l[i] = l[i][1:]
		}
	}
	b.raw = l
	return b
}

// list reads until the closing brace or the end of the file.
func (p *blockReader) list(top bool) (out []*block) {
	add := func(b *block, blank int) {
		b.gap = blank > 1
		b.end = max(b.end, p.lineAt(p.i))
		out = append(out, b)
	}
	first := true
	for {
		blank := p.space()
		if first && !top {
			blank = min(blank, 1)
		}
		if p.i >= len(p.s) {
			if !top {
				panic(cannotRead{})
			}
			return
		}
		if p.s[p.i] == '}' {
			if top {
				panic(cannotRead{})
			}
			return
		}
		at := p.i
		if strings.HasPrefix(p.s[at:], "//") || strings.HasPrefix(p.s[at:], "/*") {
			p.i = p.skip(at)
			text := p.s[at:p.i]
			if blank == 0 && len(out) > 0 && !strings.Contains(text, "\n") && out[len(out)-1].tail == "" && !out[len(out)-1].k.body && out[len(out)-1].raw == nil && out[len(out)-1].k.id != "note" {
				out[len(out)-1].tail = text
			} else if strings.HasPrefix(text, "//") {
				add(&block{k: kindByID["note"], args: []string{strings.TrimRight(text[2:], " ")}, line: p.lineAt(at)}, blank)
			} else {
				add(p.rawBlock(at, p.i), blank)
			}
			first = false
			continue
		}
		b := p.statement(top)
		add(b, blank)
		first = false
	}
}

func plainText(s string) (string, bool) {
	if strings.Contains(s, "//") || strings.Contains(s, "/*") {
		p := &blockReader{s: s}
		for i := 0; i < len(s); { // only when it is not inside a string
			if strings.HasPrefix(s[i:], "//") || strings.HasPrefix(s[i:], "/*") {
				return "", false
			}
			if s[i] == '(' || s[i] == '[' || s[i] == '{' {
				i++
			} else {
				i = p.skip(i)
			}
		}
	}
	if strings.Contains(s, "\\\n") {
		return "", false
	}
	if strings.Contains(s, "\n") {
		l := strings.Split(s, "\n")
		for i := range l {
			l[i] = strings.TrimSpace(l[i])
		}
		s = strings.Join(l, " ")
	}
	return strings.TrimSpace(s), true
}

var headTailRe = regexp.MustCompile(`(?s)^(.*\))\s*(//[^\n]*|/\*[^\n]*\*/)$`)
var repeatRe = regexp.MustCompile(`^int\s+(\w+)\s*=\s*0\s*;\s*(\w+)\s*<\s*([^;&|?<>=]+);\s*(\w+)\s*\+\+$`)
var headRe = regexp.MustCompile(`^((?:\w+[\s*]+)+)(\w+)\s*\(([^()]*)\)$`)

func (p *blockReader) statement(top bool) *block {
	at := p.i
	b := &block{line: p.lineAt(at)}
	rawTo := func(to int) *block {
		p.i = to
		return p.rawBlock(at, to)
	}
	if p.s[at] == '#' {
		j := at
		for {
			n := strings.IndexByte(p.s[j:], '\n')
			if n < 0 {
				return rawTo(len(p.s))
			}
			if j += n; j > 0 && p.s[j-1] == '\\' {
				j++
				continue
			}
			return rawTo(j)
		}
	}
	if top {
		j := p.until(at, ";{")
		if j >= len(p.s) || p.s[j] == ';' {
			return p.simple(at, j)
		}
		if p.s[j] == '{' {
			head := strings.TrimRight(p.s[at:j], " \n")
			if m := headTailRe.FindStringSubmatch(head); m != nil {
				head, b.tail = m[1], m[2]
			}
			if h, ok := plainText(head); ok {
				if m := headRe.FindStringSubmatch(h); m != nil {
					b.k, b.args = kindByID["func"], []string{strings.TrimSpace(m[1]), m[2], strings.TrimSpace(m[3])}
					if m[2] == "main" {
						b.k, b.args = kindByID["main"], []string{b.args[0], b.args[2]}
					}
					p.i = j + 1
					p.headTail(b)
					b.body = p.list(false)
					p.i++
					return b
				}
			}
			if strings.HasSuffix(head, ")") { // a function with a difficult first line
				return rawTo(p.skip(j))
			}
			return p.simple(at, p.until(j, ";"))
		}
		panic(cannotRead{})
	}
	cond := func() (string, bool) {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '(' {
			panic(cannotRead{})
		}
		j := p.skip(p.i)
		s, ok := plainText(p.s[p.i+1 : j-1])
		p.i = j
		return s, ok
	}
	switch w := p.word(); w {
	case "if", "while", "for":
		p.i += len(w)
		c, ok := cond()
		b.args = []string{c}
		b.k = kindByID[w]
		if m := repeatRe.FindStringSubmatch(c); w == "for" && m != nil && m[1] == m[2] && m[1] == m[4] {
			b.k, b.args = kindByID["repeat"], []string{m[1], strings.TrimSpace(m[3])}
		} else if w == "while" && (c == "1" || c == "true") || w == "for" && strings.Join(strings.Fields(c), "") == ";;" {
			b.k, b.args, b.head = kindByID["forever"], nil, w+" ("+c+")"
		}
		b.body = p.inside(b)
		if w == "if" {
			save := p.i
			var notes []*block
			for {
				blank := p.space()
				if strings.HasPrefix(p.s[p.i:], "//") {
					q := p.i
					p.i = p.skip(q)
					notes = append(notes, &block{k: kindByID["note"], args: []string{strings.TrimRight(p.s[q+2:p.i], " ")}, line: p.lineAt(q), gap: blank > 1})
					continue
				}
				if strings.HasPrefix(p.s[p.i:], "/*") {
					q := p.i
					p.i = p.skip(q)
					notes = append(notes, p.rawBlock(q, p.i))
					continue
				}
				break
			}
			if p.word() == "else" {
				p.i += 4
				b.body = append(b.body, notes...)
				b.els = true
				b.other = p.inside(nil)
			} else {
				p.i = save
			}
		}
		if !ok { // a comment in the middle of the condition
			return rawTo(p.i)
		}
		return b
	case "do":
		p.i += 2
		p.inside(nil)
		j := p.until(p.i, ";")
		if j >= len(p.s) {
			panic(cannotRead{})
		}
		return rawTo(j + 1)
	case "switch":
		p.i += 6
		cond()
		p.space()
		return rawTo(p.skip(p.i))
	case "else":
		panic(cannotRead{})
	}
	if p.s[at] == '{' {
		return rawTo(p.skip(at))
	}
	if j := p.until(at, ";{"); j < len(p.s) && p.s[j] == '{' && strings.HasSuffix(strings.TrimRight(p.s[at:j], " \n"), ")") { // a loop made by a macro
		return rawTo(p.skip(j))
	}
	return p.simple(at, p.until(at, ";"))
}

// headTail takes a comment behind the opening brace.
func (p *blockReader) headTail(b *block) {
	i := p.i
	for i < len(p.s) && p.s[i] == ' ' {
		i++
	}
	if b != nil && b.tail == "" && (strings.HasPrefix(p.s[i:], "//") || strings.HasPrefix(p.s[i:], "/*")) {
		if j := p.skip(i); !strings.Contains(p.s[i:j], "\n") {
			p.i, b.tail = j, p.s[i:j]
		}
	}
}

// inside reads what belongs to an if or a loop: a list in braces or one statement.
func (p *blockReader) inside(b *block) []*block {
	i := p.i
	p.space()
	if p.i >= len(p.s) {
		panic(cannotRead{})
	}
	if p.s[p.i] == '{' {
		p.i++
		p.headTail(b)
		l := p.list(false)
		p.i++
		return l
	}
	if p.s[p.i] == ';' {
		p.i++
		return []*block{{k: kindByID["raw"], args: []string{";"}, line: p.lineAt(p.i - 1), end: p.lineAt(p.i)}}
	}
	if strings.HasPrefix(p.s[p.i:], "//") || strings.HasPrefix(p.s[p.i:], "/*") {
		p.i = i
		panic(cannotRead{})
	}
	s := p.statement(false)
	s.end = p.lineAt(p.i)
	if !s.k.body && s.raw == nil { // its comment
		j := p.i
		for j < len(p.s) && p.s[j] == ' ' {
			j++
		}
		if strings.HasPrefix(p.s[j:], "//") {
			p.i = p.skip(j)
			s.tail = p.s[j:p.i]
		}
	}
	return []*block{s}
}

var declRe = regexp.MustCompile(`^((?:(?:static|const|unsigned|signed|volatile|extern)\s+)*(?:int|char|short|long|float|double|unsigned|bool|size_t|u?int(?:8|16|32)_t|FILE|GAMEINFO|(?:struct|enum|union)\s+\w+))\s+([\w*].*)$`)
var setRe = regexp.MustCompile(`^(\**[A-Za-z_]\w*(?:\[[^\[\]]*\]|\.\w+|->\w+)*)\s*(=|\+=|-=)\s*([^=].*)$`)
var stepRe = regexp.MustCompile(`^([A-Za-z_]\w*(?:\[[^\[\]]*\]|\.\w+|->\w+)*)\s*(\+\+|--)$`)
var callRe = regexp.MustCompile(`^([A-Za-z_]\w*)\s*\((.*)\)$`)

// simple reads a statement that ends with ; at to.
func (p *blockReader) simple(at, to int) *block {
	if to >= len(p.s) || p.s[to] != ';' {
		panic(cannotRead{})
	}
	p.i = to + 1
	s, ok := plainText(p.s[at:to])
	if !ok || strings.ContainsAny(s, "{}") && strings.Contains(p.s[at:to], "\n") {
		return p.rawBlock(at, to+1)
	}
	b := simpleBlock(s)
	b.line, b.end = p.lineAt(at), p.lineAt(to)
	return b
}

// simpleBlock finds the block for one statement, without its ;
func simpleBlock(s string) *block {
	mk := func(id string, args ...string) *block { return &block{k: kindByID[id], args: args} }
	switch s {
	case "break", "continue":
		return mk(s)
	case "return":
		return mk("leave")
	}
	if r, ok := strings.CutPrefix(s, "return"); ok && !wordRune(rune(r[0])) {
		return mk("return", strings.TrimSpace(r))
	}
	if m := declRe.FindStringSubmatch(s); m != nil {
		t := strings.Join(strings.Fields(m[1]), " ")
		if n, v, ok := strings.Cut(m[2], "="); ok && t == "int" && len(commaParts(m[2])) == 1 && isName(strings.TrimSpace(n)) && !strings.HasPrefix(v, "=") {
			return mk("int", strings.TrimSpace(n), strings.TrimSpace(v))
		}
		return mk("decl", t, m[2])
	}
	if len(commaParts(s)) == 1 {
		if m := setRe.FindStringSubmatch(s); m != nil {
			return mk(map[string]string{"=": "set", "+=": "add", "-=": "sub"}[m[2]], m[1], m[3])
		}
		if m := stepRe.FindStringSubmatch(s); m != nil {
			return mk(map[string]string{"++": "inc", "--": "dec"}[m[2]], m[1])
		}
	}
	if m := callRe.FindStringSubmatch(s); m != nil && closedText(m[2]) && !keywords[m[1]] {
		args := commaParts(m[2])
		k := kindByFn[m[1]]
		if k != nil && k.rest && len(args) >= len(k.args) {
			n := len(k.args) - 1
			args = append(args[:n:n], strings.Join(args[n:], ", "))
		}
		if k == nil || len(args) != len(k.args) {
			k = nil
			if len(args) <= 10 {
				k = callKind(m[1], len(args))
			}
		}
		if k != nil {
			return &block{k: k, args: args}
		}
	}
	return mk("raw", s+";")
}

func isName(s string) bool {
	for i, r := range s {
		if !wordRune(r) || i == 0 && r >= '0' && r <= '9' {
			return false
		}
	}
	return s != "" && !keywords[s]
}

// commaParts cuts at the commas outside of brackets and strings.
func commaParts(s string) (out []string) {
	defer func() {
		if recover() != nil {
			out = []string{s}
		}
	}()
	if strings.TrimSpace(s) == "" {
		return nil
	}
	p := &blockReader{s: s}
	at := 0
	for i := 0; i < len(s); {
		if s[i] == ',' {
			out = append(out, strings.TrimSpace(s[at:i]))
			at = i + 1
		}
		i = p.skip(i)
	}
	return append(out, strings.TrimSpace(s[at:]))
}

func closedText(s string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	p := &blockReader{s: s}
	for i := 0; i < len(s); {
		if strings.IndexByte(")]}", s[i]) >= 0 {
			return false
		}
		i = p.skip(i)
	}
	return true
}

// readBlocks gives nil when the text cannot be read, for example because a bracket is missing.
func readBlocks(text string) (out []*block) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(cannotRead); !ok {
				if _, ok := r.(error); !ok {
					panic(r)
				}
			}
			out = nil
		}
	}()
	p := &blockReader{s: strings.TrimRight(text, " \t\n") + "\n", line: 1}
	l := p.list(true)
	if l == nil {
		l = []*block{}
	}
	if bare(text) != bare(writeBlocks(l)) { // nothing may get lost
		return nil
	}
	return p.again(l, text)
}

// again puts the lines of the text itself back, after writeBlocks counted its own.
func (p *blockReader) again(l []*block, text string) []*block {
	if writeBlocks(l) == strings.TrimRight(text, " \t\n") {
		return l
	}
	q := &blockReader{s: p.s, line: 1}
	return q.list(true)
}

// bare is the text without spaces and braces: what blocks must not change.
func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\n{}", r) {
			return -1
		}
		return r
	}, s)
}

/* ---- writing ---- */

func (b *block) code() string {
	if b.head != "" {
		return b.head
	}
	var s strings.Builder
	for i := 0; i < len(b.k.code); i++ {
		if c := b.k.code[i]; c == '$' && i+1 < len(b.k.code) {
			i++
			if n := int(b.k.code[i] - '0'); n < len(b.args) {
				s.WriteString(b.args[n])
			}
		} else {
			s.WriteByte(c)
		}
	}
	return s.String()
}

func writeBlocks(l []*block) string {
	var s strings.Builder
	line := 1
	put := func(depth int, t string) {
		if t != "" {
			s.WriteString(strings.Repeat("    ", depth) + t)
		}
		s.WriteByte('\n')
		line++
	}
	var list func(l []*block, depth int)
	var one func(b *block, depth int, before string)
	one = func(b *block, depth int, before string) {
		b.line = line
		tail := ""
		if b.tail != "" {
			tail = "  " + b.tail
		}
		switch {
		case b.raw != nil:
			for _, t := range b.raw {
				put(depth, t)
			}
		case !b.k.body:
			put(depth, before+b.code()+tail)
		default:
			put(depth, before+b.code()+" {"+tail)
			list(b.body, depth+1)
			if b.els {
				if len(b.other) == 1 && b.other[0].k.id == "if" {
					one(b.other[0], depth, "} else ")
					b.end = line - 1
					return
				}
				put(depth, "} else {")
				list(b.other, depth+1)
			}
			put(depth, "}")
		}
		b.end = line - 1
	}
	list = func(l []*block, depth int) {
		for _, b := range l {
			if b.gap && line > 1 {
				put(0, "")
			}
			one(b, depth, "")
		}
	}
	list(l, 0)
	return strings.TrimSuffix(s.String(), "\n")
}

// text is the C of one block. The lines the blocks know stay those of the whole program.
func (b *block) text() string {
	type at struct{ line, end int }
	was := map[*block]at{}
	var walk func(b *block)
	walk = func(b *block) {
		was[b] = at{b.line, b.end}
		for _, x := range append(slices.Clip(b.body), b.other...) {
			walk(x)
		}
	}
	walk(b)
	gap := b.gap
	b.gap = false
	t := writeBlocks([]*block{b})
	b.gap = gap
	for x, l := range was {
		x.line, x.end = l.line, l.end
	}
	return t
}
