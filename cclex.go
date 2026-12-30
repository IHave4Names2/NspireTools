package main

// The C compiler, part 1: reading source text and the preprocessor.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type ccErr struct {
	line int
	msg  string
}

type tokKind byte

const (
	tkEOF tokKind = iota
	tkIdent
	tkNum
	tkFloat
	tkStr
	tkPunct
)

type ctok struct {
	k     tokKind
	s     string // identifier, punctuation, or the bytes of a string
	v     uint32
	uns   bool
	line  int
	bol   bool // first on its line
	space bool // white space before it
}

func (t ctok) show() string {
	switch t.k {
	case tkEOF:
		return "the end of the program"
	case tkStr:
		return "a string"
	case tkNum:
		return "the number " + strconv.FormatInt(int64(int32(t.v)), 10)
	case tkFloat:
		return "a number"
	}
	return "\"" + t.s + "\""
}

var puncts = []string{"<<=", ">>=", "...", "->", "++", "--", "<<", ">>", "<=", ">=", "==", "!=", "&&", "||", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "##"}

func isIdent(c byte, first bool) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || !first && c >= '0' && c <= '9'
}

func lexC(src string) []ctok {
	var out []ctok
	line, bol, space := 1, true, false
	bad := func(f string, a ...any) { panic(ccErr{line, fmt.Sprintf(f, a...)}) }
	i := 0
	at := func(k int) byte {
		if i+k < len(src) {
			return src[i+k]
		}
		return 0
	}
	escape := func() uint32 { // after the backslash
		c := at(0)
		i++
		switch c {
		case 'n':
			return 10
		case 't':
			return 9
		case 'r':
			return 13
		case 'a':
			return 7
		case 'b':
			return 8
		case 'x':
			v, n := uint32(0), 0
			for ; strings.IndexByte("0123456789abcdefABCDEF", at(0)) >= 0 && at(0) != 0; n++ {
				d, _ := strconv.ParseUint(string(at(0)), 16, 8)
				v = v*16 + uint32(d)
				i++
			}
			return v & 255
		case '0', '1', '2', '3', '4', '5', '6', '7':
			v := uint32(c - '0')
			for n := 0; n < 2 && at(0) >= '0' && at(0) <= '7'; n++ {
				v = v*8 + uint32(at(0)-'0')
				i++
			}
			return v & 255
		}
		return uint32(c)
	}
	add := func(t ctok) {
		t.line, t.bol, t.space = line, bol, space
		bol, space = false, false
		out = append(out, t)
	}
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			i++
			line++
			bol, space = true, true
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
			space = true
		case c == '\\' && (at(1) == '\n' || at(1) == '\r' && at(2) == '\n'):
			i += 2
			if src[i-1] == '\r' {
				i++
			}
			line++
			space = true
		case c == '/' && at(1) == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && at(1) == '*':
			start := line
			for i += 2; ; i++ {
				if i >= len(src) {
					line = start
					bad("this comment is never closed with */")
				}
				if src[i] == '\n' {
					line++
				}
				if src[i] == '*' && at(1) == '/' {
					i += 2
					break
				}
			}
			space = true
		case isIdent(c, true):
			j := i
			for i < len(src) && isIdent(src[i], false) {
				i++
			}
			add(ctok{k: tkIdent, s: src[j:i]})
		case c >= '0' && c <= '9' || c == '.' && at(1) >= '0' && at(1) <= '9':
			j := i
			hex := c == '0' && (at(1) == 'x' || at(1) == 'X')
			for i < len(src) && (isIdent(src[i], false) || src[i] == '.' || (src[i] == '+' || src[i] == '-') && !hex && (src[i-1] == 'e' || src[i-1] == 'E')) {
				i++
			}
			s := src[j:i]
			if !hex && strings.ContainsAny(s, ".eE") || !hex && strings.HasSuffix(strings.ToLower(s), "f") {
				f, err := strconv.ParseFloat(strings.TrimRight(s, "fFlL"), 64)
				if err != nil && math.Abs(f) < 1e300 {
					bad("%s is not a number", s)
				}
				add(ctok{k: tkFloat, s: s, v: math.Float32bits(float32(f))})
				break
			}
			d := strings.TrimRight(s, "uUlL")
			if strings.Contains(strings.ToLower(s[len(d):]), "ll") {
				bad("64-bit numbers (long long) are not supported")
			}
			if strings.HasPrefix(d, "0b") || strings.HasPrefix(d, "0B") {
				hex = true
			}
			v, err := strconv.ParseUint(d, 0, 64)
			if err != nil {
				bad("%s is not a number", s)
			}
			if v > 0xFFFFFFFF {
				bad("%s is too big: numbers go up to 4294967295", s)
			}
			add(ctok{k: tkNum, s: s, v: uint32(v), uns: strings.ContainsAny(s[len(d):], "uU") || v > 0x7FFFFFFF})
		case c == '"' || c == '\'':
			i++
			var b []byte
			for {
				if i >= len(src) || src[i] == '\n' {
					bad("missing closing %c", c)
				}
				if src[i] == c {
					i++
					break
				}
				if src[i] == '\\' {
					i++
					b = append(b, byte(escape()))
				} else {
					b = append(b, src[i])
					i++
				}
			}
			if c == '"' {
				if n := len(out); n > 0 && out[n-1].k == tkStr && !(n > 1 && out[n-2].k == tkIdent && out[n-2].s == "include") {
					out[n-1].s += string(b)
					bol, space = false, false
				} else {
					add(ctok{k: tkStr, s: string(b)})
				}
				break
			}
			if len(b) != 1 {
				bad("single quotes hold exactly one character. Use double quotes for text")
			}
			add(ctok{k: tkNum, s: "'" + string(b) + "'", v: uint32(int32(int8(b[0])))})
		default:
			s := string(c)
			for _, p := range puncts {
				if strings.HasPrefix(src[i:], p) {
					s = p
					break
				}
			}
			if len(s) == 1 && !strings.Contains("+-*/%&|^~!<>=()[]{},;:?.#", s) {
				if c >= 0x80 {
					bad("a character here is not allowed in a program. Curly quotes or special dashes from a web page are a common cause")
				}
				bad("the character %q does not belong here", s)
			}
			i += len(s)
			add(ctok{k: tkPunct, s: s})
		}
	}
	return out
}

type macro struct {
	fn     bool
	params []string
	body   []ctok
}

type cpp struct {
	macros map[string]*macro
	read   func(name string) (string, bool) // files next to the source
	budget int
	depth  int
}

func (p *cpp) spend(n, line int) {
	if p.budget -= n; p.budget < 0 {
		panic(ccErr{line, "the macros expand to far too much text"})
	}
}

func (p *cpp) expand(in []ctok, off map[string]bool) []ctok {
	var out []ctok
	for i := 0; i < len(in); i++ {
		t := in[i]
		m := p.macros[t.s]
		if t.k != tkIdent || m == nil || off[t.s] || m.fn && (i+1 >= len(in) || in[i+1].k != tkPunct || in[i+1].s != "(") {
			out = append(out, t)
			p.spend(1, t.line)
			continue
		}
		body := m.body
		if m.fn {
			var args [][]ctok
			var cur []ctok
			depth, j := 1, i+2
			for ; depth > 0; j++ {
				if j >= len(in) {
					panic(ccErr{t.line, "the macro " + t.s + " is missing a )"})
				}
				if x := in[j]; x.k == tkPunct {
					if x.s == "(" || x.s == "[" || x.s == "{" {
						depth++
					} else if x.s == ")" || x.s == "]" || x.s == "}" {
						if depth--; depth == 0 {
							break
						}
					} else if x.s == "," && depth == 1 {
						args, cur = append(args, cur), nil
						continue
					}
				}
				cur = append(cur, in[j])
			}
			if len(m.params) > 0 || len(cur) > 0 {
				args = append(args, cur)
			}
			if len(args) != len(m.params) {
				panic(ccErr{t.line, fmt.Sprintf("the macro %s needs %d value(s), not %d", t.s, len(m.params), len(args))})
			}
			for k := range args {
				args[k] = p.expand(args[k], off)
			}
			i = j
			var b []ctok
			for _, x := range body {
				k := -1
				for q, n := range m.params {
					if x.k == tkIdent && x.s == n {
						k = q
					}
				}
				if k >= 0 {
					p.spend(len(args[k]), t.line)
					b = append(b, args[k]...)
				} else {
					b = append(b, x)
				}
			}
			body = b
		}
		inner := map[string]bool{t.s: true}
		for k := range off {
			inner[k] = true
		}
		if len(inner) > 200 {
			panic(ccErr{t.line, "the macros are nested too deeply"})
		}
		for _, x := range p.expand(body, inner) {
			x.line, x.bol = t.line, false
			out = append(out, x)
		}
	}
	return out
}

// run carries out the # lines and replaces macros.
func (p *cpp) run(in []ctok, keepLine int) []ctok {
	var out, text []ctok
	flush := func() { out = append(out, p.expand(text, nil)...); text = nil }
	type cond struct{ on, done, outer, elsed bool }
	var conds []cond
	on := true
	for i := 0; i < len(in); {
		t := in[i]
		if !(t.bol && t.k == tkPunct && t.s == "#") {
			if on {
				if keepLine != 0 {
					t.line = keepLine
				}
				text = append(text, t)
			}
			i++
			continue
		}
		j := i + 1
		for j < len(in) && !in[j].bol {
			j++
		}
		l := in[i+1 : j]
		i = j
		if len(l) == 0 {
			continue
		}
		bad := func(f string, a ...any) { panic(ccErr{t.line, fmt.Sprintf(f, a...)}) }
		name := func() string {
			if len(l) < 2 || l[1].k != tkIdent {
				bad("#%s needs a name", l[0].s)
			}
			return l[1].s
		}
		eval := func(l []ctok) bool {
			var e []ctok
			for k := 0; k < len(l); k++ {
				if l[k].k == tkIdent && l[k].s == "defined" {
					k++
					par := k < len(l) && l[k].s == "("
					if par {
						k++
					}
					if k >= len(l) || l[k].k != tkIdent {
						bad("defined needs a name")
					}
					v := uint32(0)
					if p.macros[l[k].s] != nil {
						v = 1
					}
					if par {
						k++
					}
					e = append(e, ctok{k: tkNum, v: v, line: t.line})
				} else {
					e = append(e, l[k])
				}
			}
			e = p.expand(e, nil)
			for k := range e {
				if e[k].k == tkIdent {
					e[k] = ctok{k: tkNum, line: t.line}
				}
			}
			c := newCC(e)
			v := c.constInt("#if")
			if c.t().k != tkEOF {
				bad("the #if line does not make sense")
			}
			return v != 0
		}
		switch d := l[0].s; d {
		case "ifdef", "ifndef", "if":
			v := false
			if on {
				if d == "if" {
					v = eval(l[1:])
				} else {
					v = (p.macros[name()] != nil) == (d == "ifdef")
				}
			}
			conds = append(conds, cond{v, v, on, false})
			on = on && v
		case "elif", "else", "endif":
			if len(conds) == 0 {
				bad("#%s without #if", d)
			}
			c := &conds[len(conds)-1]
			if d == "endif" {
				on = c.outer
				conds = conds[:len(conds)-1]
				break
			}
			if c.elsed {
				bad("#%s after #else", d)
			}
			c.elsed = d == "else"
			c.on = c.outer && !c.done && (d == "else" || eval(l[1:]))
			c.done = c.done || c.on
			on = c.on
		default:
			if !on {
				break
			}
			flush()
			switch d {
			case "define":
				m := &macro{}
				n := name()
				b := l[2:]
				if len(b) > 0 && b[0].s == "(" && b[0].k == tkPunct && !b[0].space {
					m.fn = true
					k := 1
					for ; k < len(b) && b[k].s != ")"; k++ {
						if b[k].k == tkIdent {
							m.params = append(m.params, b[k].s)
						} else if b[k].s != "," {
							bad("macros with ... are not supported")
						}
					}
					if k >= len(b) {
						bad("missing ) in #define")
					}
					b = b[k+1:]
				}
				for _, x := range b {
					if x.k == tkPunct && (x.s == "#" || x.s == "##") {
						bad("# and ## inside a macro are not supported")
					}
				}
				m.body = b
				p.macros[n] = m
			case "undef":
				delete(p.macros, name())
			case "include":
				if len(l) > 1 && l[1].k == tkStr {
					if stdHeader(l[1].s) {
						break
					}
					src, ok := "", false
					if p.read != nil {
						src, ok = p.read(l[1].s)
					}
					if !ok {
						bad("cannot find %s. Save your program in the same folder as that file first", l[1].s)
					}
					if p.depth++; p.depth > 20 {
						bad("the #include files include each other")
					}
					func() {
						defer func() {
							if r := recover(); r != nil {
								if e, is := r.(ccErr); is {
									bad("in %s, line %d: %s", l[1].s, e.line, e.msg)
								}
								panic(r)
							}
						}()
						out = append(out, p.run(lexC(src), t.line)...)
					}()
					p.depth--
				} else {
					h := ""
					for _, x := range l[1:] {
						if x.s != "<" && x.s != ">" {
							h += x.s
						}
					}
					if !stdHeader(h) {
						bad("there is no <%s> here. Everything that is available needs no #include", h)
					}
				}
			case "pragma":
			case "error":
				m := "#error"
				for _, x := range l[1:] {
					m += " " + x.s
				}
				bad("%s", m)
			default:
				bad("#%s is not supported", d)
			}
		}
	}
	flush()
	if len(conds) > 0 {
		panic(ccErr{in[len(in)-1].line, "an #if is missing its #endif"})
	}
	return out
}

func stdHeader(n string) bool {
	switch strings.TrimSuffix(n, ".h") {
	case "stdio", "stdlib", "string", "math", "stdint", "stdbool", "time", "nspire", "stddef", "ctype", "limits":
		return true
	}
	return false
}
