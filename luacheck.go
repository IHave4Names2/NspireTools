package main

// Checks the grammar of Lua 5.1, so that mistakes show up here and not on the calculator.

import (
	"fmt"
	"strings"
)

type luaTok struct {
	s    string // keyword, symbol, or "name", "string", "number", "" at the end
	text string
	line int
}

type luaParser struct {
	t      []luaTok
	p      int
	depth  int
	loops  int
	vararg bool
}

var luaKeywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields("and break do else elseif end false for function if in local nil not or repeat return then true until while") {
		luaKeywords[k] = true
	}
}

func checkLua(src string) (err *ccErr) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ccErr)
			if !ok {
				panic(r)
			}
			err = &e
		}
	}()
	p := &luaParser{t: lexLua(src), vararg: true}
	p.block()
	if p.t[p.p].s != "" {
		p.bad("\"%s\" does not belong here", p.t[p.p].text)
	}
	return nil
}

func lexLua(src string) []luaTok {
	var out []luaTok
	line, i := 1, 0
	if strings.HasPrefix(src, "#") {
		for i < len(src) && src[i] != '\n' {
			i++
		}
	}
	bad := func(l int, f string, a ...any) { panic(ccErr{l, fmt.Sprintf(f, a...)}) }
	long := func() (string, bool) { // [[ ]] and [=[ ]=]
		j := i + 1
		for j < len(src) && src[j] == '=' {
			j++
		}
		if j >= len(src) || src[j] != '[' {
			return "", false
		}
		end := "]" + src[i+1:j] + "]"
		k := strings.Index(src[j+1:], end)
		if k < 0 {
			bad(line, "this long text or comment is never closed with %s", end)
		}
		s := src[j+1 : j+1+k]
		line += strings.Count(s, "\n")
		i = j + 1 + k + len(end)
		return s, true
	}
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case strings.HasPrefix(src[i:], "--"):
			i += 2
			if i < len(src) && src[i] == '[' {
				if _, ok := long(); ok {
					break
				}
			}
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '"' || c == '\'':
			l := line
			for i++; ; i++ {
				if i >= len(src) || src[i] == '\n' {
					bad(l, "this text is missing its closing %c", c)
				}
				if src[i] == '\\' {
					i++
					if i < len(src) && src[i] == '\r' {
						i++
					}
					if i < len(src) && src[i] == '\n' {
						line++
					}
					continue
				}
				if src[i] == c {
					i++
					break
				}
			}
			out = append(out, luaTok{"string", "text", l})
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			j := i
			hex := strings.HasPrefix(strings.ToLower(src[i:]), "0x")
			for i < len(src) && (isIdent(src[i], false) || src[i] == '.' || (src[i] == '-' || src[i] == '+') && !hex && (src[i-1] == 'e' || src[i-1] == 'E')) {
				i++
			}
			s := src[j:i]
			ok := true
			if hex {
				ok = len(s) > 2 && strings.Trim(s[2:], "0123456789abcdefABCDEF") == ""
			} else {
				var f float64
				n, e := fmt.Sscanf(s+" ", "%g ", &f)
				ok = n == 1 && e == nil && strings.Trim(s, "0123456789.eE+-") == "" && strings.Count(s, ".") < 2
			}
			if !ok {
				bad(line, "%s is not a number", s)
			}
			out = append(out, luaTok{"number", s, line})
		case isIdent(c, true):
			j := i
			for i < len(src) && isIdent(src[i], false) {
				i++
			}
			if s := src[j:i]; luaKeywords[s] {
				out = append(out, luaTok{s, s, line})
			} else {
				out = append(out, luaTok{"name", s, line})
			}
		default:
			if c == '[' {
				l := line
				if _, ok := long(); ok {
					out = append(out, luaTok{"string", "text", l})
					break
				}
			}
			s := string(c)
			for _, k := range []string{"...", "..", "==", "~=", "<=", ">="} {
				if strings.HasPrefix(src[i:], k) {
					s = k
					break
				}
			}
			if len(s) == 1 && !strings.Contains("+-*/%^#<>=(){}[];:,.", s) {
				if c >= 0x80 {
					bad(line, "a character here is not allowed in a program. Curly quotes from a web page are a common cause")
				}
				if c == '!' {
					bad(line, "! is not Lua. Use \"not\", and ~= for \"is not equal\"")
				}
				bad(line, "the character %s does not belong here", s)
			}
			i += len(s)
			out = append(out, luaTok{s, s, line})
		}
	}
	return append(out, luaTok{"", "the end of the program", line})
}

func (p *luaParser) bad(f string, a ...any) { panic(ccErr{p.t[p.p].line, fmt.Sprintf(f, a...)}) }
func (p *luaParser) is(s string) bool       { return p.t[p.p].s == s }
func (p *luaParser) accept(s string) bool {
	if p.is(s) {
		p.p++
		return true
	}
	return false
}
func (p *luaParser) want(s string, from int) {
	if p.accept(s) {
		return
	}
	if from > 0 && from != p.t[p.p].line {
		p.bad("expected \"%s\" to close line %d, but found %s", s, from, p.t[p.p].text)
	}
	p.bad("expected \"%s\" before %s", s, p.t[p.p].text)
}
func (p *luaParser) deeper() func() {
	if p.depth++; p.depth > 180 {
		p.bad("this is nested too deeply")
	}
	return func() { p.depth-- }
}

func (p *luaParser) block() {
	for {
		switch p.t[p.p].s {
		case "", "end", "else", "elseif", "until":
			return
		case "return", "break":
			ret := p.is("return")
			if !ret && p.loops == 0 {
				p.bad("break is not inside a loop")
			}
			p.p++
			if s := p.t[p.p].s; ret && s != "" && s != "end" && s != "else" && s != "elseif" && s != "until" && s != ";" {
				p.exprs()
			}
			p.accept(";")
			if s := p.t[p.p].s; s != "" && s != "end" && s != "else" && s != "elseif" && s != "until" {
				p.bad("nothing may follow return or break in the same block")
			}
			return
		}
		p.statement()
		p.accept(";")
	}
}

func (p *luaParser) loop() {
	p.loops++
	p.block()
	p.loops--
}

func (p *luaParser) statement() {
	defer p.deeper()()
	from := p.t[p.p].line
	switch {
	case p.accept("if"):
		p.expr(0)
		p.want("then", 0)
		p.block()
		for p.accept("elseif") {
			p.expr(0)
			p.want("then", 0)
			p.block()
		}
		if p.accept("else") {
			p.block()
		}
		p.want("end", from)
	case p.accept("while"):
		p.expr(0)
		p.want("do", 0)
		p.loop()
		p.want("end", from)
	case p.accept("do"):
		p.block()
		p.want("end", from)
	case p.accept("for"):
		p.want("name", 0)
		if p.accept("=") {
			p.expr(0)
			p.want(",", 0)
			p.expr(0)
			if p.accept(",") {
				p.expr(0)
			}
		} else {
			for p.accept(",") {
				p.want("name", 0)
			}
			p.want("in", 0)
			p.exprs()
		}
		p.want("do", 0)
		p.loop()
		p.want("end", from)
	case p.accept("repeat"):
		p.loop()
		p.want("until", from)
		p.expr(0)
	case p.accept("function"):
		p.want("name", 0)
		for p.accept(".") {
			p.want("name", 0)
		}
		if p.accept(":") {
			p.want("name", 0)
		}
		p.body(from)
	case p.accept("local"):
		if p.accept("function") {
			p.want("name", 0)
			p.body(from)
			return
		}
		p.want("name", 0)
		for p.accept(",") {
			p.want("name", 0)
		}
		if p.accept("=") {
			p.exprs()
		}
	default:
		kind := p.suffixed()
		if p.is("=") || p.is(",") {
			for {
				if kind != 'v' {
					p.bad("a value cannot be stored in this")
				}
				if !p.accept(",") {
					break
				}
				kind = p.suffixed()
			}
			p.want("=", 0)
			p.exprs()
		} else if kind != 'c' {
			p.bad("this line does nothing. Expected = or a function call before %s", p.t[p.p].text)
		}
	}
}

func (p *luaParser) body(from int) {
	loops, va := p.loops, p.vararg
	p.loops, p.vararg = 0, false
	p.want("(", 0)
	for !p.accept(")") {
		if p.accept("...") {
			p.vararg = true
			p.want(")", 0)
			break
		}
		p.want("name", 0)
		if !p.accept(",") {
			p.want(")", 0)
			break
		} else if p.is(")") {
			p.bad("a name is missing before )")
		}
	}
	p.block()
	p.want("end", from)
	p.loops, p.vararg = loops, va
}

func (p *luaParser) exprs() {
	p.expr(0)
	for p.accept(",") {
		p.expr(0)
	}
}

func (p *luaParser) suffixed() byte { // 'v' can be assigned to, 'c' is a call, 'e' is neither
	kind := byte('v')
	from := p.t[p.p].line
	if p.accept("(") {
		p.expr(0)
		p.want(")", from)
		kind = 'e'
	} else if !p.accept("name") {
		p.bad("%s does not belong here", quoted(p.t[p.p]))
	}
	for {
		switch {
		case p.accept("."):
			p.want("name", 0)
			kind = 'v'
		case p.accept("["):
			p.expr(0)
			p.want("]", 0)
			kind = 'v'
		case p.accept(":"):
			p.want("name", 0)
			p.args()
			kind = 'c'
		case p.is("("), p.is("string"), p.is("{"):
			p.args()
			kind = 'c'
		default:
			return kind
		}
	}
}

func quoted(t luaTok) string {
	if t.s == "" {
		return t.text
	}
	return "\"" + t.text + "\""
}

func (p *luaParser) args() {
	from := p.t[p.p].line
	switch {
	case p.accept("string"):
	case p.is("{"):
		p.table()
	case p.is("("):
		if p.p > 0 && p.t[p.p-1].line != from {
			p.bad("this ( could belong to the line before. Put ; in front of it")
		}
		p.p++
		if !p.accept(")") {
			p.exprs()
			p.want(")", from)
		}
	default:
		p.bad("expected ( after the function name")
	}
}

func (p *luaParser) table() {
	from := p.t[p.p].line
	p.want("{", 0)
	for !p.accept("}") {
		if p.accept("[") {
			p.expr(0)
			p.want("]", 0)
			p.want("=", 0)
		} else if p.is("name") && p.t[p.p+1].s == "=" {
			p.p += 2
		}
		p.expr(0)
		if !p.accept(",") && !p.accept(";") {
			p.want("}", from)
			return
		}
	}
}

var luaPrec = map[string][2]int{"or": {1, 1}, "and": {2, 2}, "<": {3, 3}, ">": {3, 3}, "<=": {3, 3}, ">=": {3, 3}, "~=": {3, 3}, "==": {3, 3},
	"..": {5, 4}, "+": {6, 6}, "-": {6, 6}, "*": {7, 7}, "/": {7, 7}, "%": {7, 7}, "^": {10, 9}}

func (p *luaParser) expr(limit int) {
	defer p.deeper()()
	from := p.t[p.p].line
	switch {
	case p.accept("not"), p.accept("-"), p.accept("#"):
		p.expr(8)
	case p.accept("nil"), p.accept("true"), p.accept("false"), p.accept("number"), p.accept("string"):
	case p.is("..."):
		if !p.vararg {
			p.bad("... only works in a function that has ... in its parameters")
		}
		p.p++
	case p.accept("function"):
		p.body(from)
	case p.is("{"):
		p.table()
	case p.is("name"), p.is("("):
		p.suffixed()
	default:
		p.bad("expected a value before %s", quoted(p.t[p.p]))
	}
	for {
		b, ok := luaPrec[p.t[p.p].s]
		if !ok || b[0] <= limit {
			return
		}
		p.p++
		p.expr(b[1])
	}
}
