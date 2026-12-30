package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The compiler turns each TI-BASIC statement into one small Lua function that
// returns the index of the next statement, or nothing to fall through.
// That keeps Goto out of loops (which TI-BASIC allows) working.

type compiler struct {
	prog   string
	t      []Tok
	p      int
	stmts  []stmt
	labels map[string]int
	calls  map[string]bool
	warn   map[string]bool
	color  bool
	cur    int
}

type stmt struct {
	t    []Tok
	line int
}

type synErr string

func fail(f string, a ...any) { panic(synErr(fmt.Sprintf(f, a...))) }

type expr struct {
	c string
	k byte // n number, s string, l list, m matrix, ? unknown
}

const (
	tSto, tLBrak, tRBrak, tLBrace, tRBrace     = 0x04, 0x06, 0x07, 0x08, 0x09
	tLPar, tRPar, tSpace, tQuote, tComma       = 0x10, 0x11, 0x29, 0x2A, 0x2B
	tColon, tNL, tA, tZ, tTheta, tPrgm         = 0x3E, 0x3F, 0x41, 0x5A, 0x5B, 0x5F
	tAns, tIf, tThen, tElse, tWhile, tRepeat   = 0x72, 0xCE, 0xCF, 0xD0, 0xD1, 0xD2
	tFor, tEnd, tLbl, tGoto, tListPre, tDelVar = 0xD3, 0xD4, 0xD6, 0xD7, 0xEB, 0xBB54
	tNeg                                       = 0xB0
)

func isVar(t Tok) bool   { return t >= tA && t <= tTheta }
func isDigit(t Tok) bool { return t >= 0x30 && t <= 0x39 }

func vkey(t Tok) string {
	if t == tTheta {
		return "V.TH"
	}
	return "V." + string(rune(t))
}

// split breaks the token stream into statements on newlines and colons outside strings.
func (c *compiler) split(ts []Tok) {
	line := 1
	var cur []Tok
	inStr := false
	flush := func() {
		for len(cur) > 0 && cur[0] == tSpace {
			cur = cur[1:]
		}
		for len(cur) > 0 && cur[len(cur)-1] == tSpace && !inStr {
			cur = cur[:len(cur)-1]
		}
		// "DelVar A" may be followed directly by the next statement
		for len(cur) > 2 && cur[0] == tDelVar {
			n := 2
			if cur[1] == tListPre {
				for n < len(cur) && n < 7 && (isVar(cur[n]) || isDigit(cur[n])) {
					n++
				}
			}
			if n >= len(cur) {
				break
			}
			c.stmts = append(c.stmts, stmt{cur[:n], line})
			cur = cur[n:]
		}
		if len(cur) > 0 {
			c.stmts = append(c.stmts, stmt{cur, line})
		}
		cur = nil
		inStr = false
	}
	for _, t := range ts {
		switch {
		case t == tNL:
			flush()
			line++
			continue
		case t == tColon && !inStr:
			flush()
			continue
		case t == tQuote:
			inStr = !inStr
		case t == tSto:
			inStr = false
		}
		cur = append(cur, t)
	}
	flush()
}

func (c *compiler) peek() Tok {
	if c.p < len(c.t) {
		return c.t[c.p]
	}
	return tNL
}
func (c *compiler) next() Tok  { t := c.peek(); c.p++; return t }
func (c *compiler) more() bool { return c.p < len(c.t) }
func (c *compiler) accept(t Tok) bool {
	if c.more() && c.peek() == t {
		c.p++
		return true
	}
	return false
}
func (c *compiler) note(f string, a ...any) { c.warn[fmt.Sprintf(f, a...)] = true }

// closing brackets are optional at the end of a statement and before →
func (c *compiler) close(t Tok) {
	if c.accept(t) || !c.more() || c.peek() == tSto {
		return
	}
	fail("unexpected %q", c.peek().String())
}

func compileProgram(name string, data []byte, color bool) (lua string, calls []string, warns []string) {
	c := &compiler{prog: name, labels: map[string]int{}, calls: map[string]bool{}, warn: map[string]bool{}, color: color}
	c.split(tokenize(data))
	for i, s := range c.stmts {
		if s.t[0] == tLbl {
			l := labelText(s.t[1:])
			if _, dup := c.labels[l]; !dup {
				c.labels[l] = i + 1
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "P[%s]=function()\nlocal R,V,L,M,S,F,B=R,V,L,M,S,F,B\nlocal c,u,w={},{},{}\n", luaBytes(toFont(name)))
	for i := range c.stmts {
		c.cur = i
		code := c.stmtCode(i)
		if code != "" {
			fmt.Fprintf(&b, "c[%d]=function() %s end\n", i+1, code)
		} else {
			fmt.Fprintf(&b, "c[%d]=B.nop\n", i+1)
		}
	}
	b.WriteString("w={")
	for _, s := range c.stmts {
		fmt.Fprintf(&b, "%.4g,", c.cost(s.t))
	}
	b.WriteString("}\nlocal ln={")
	for _, s := range c.stmts {
		fmt.Fprintf(&b, "%d,", s.line)
	}
	fmt.Fprintf(&b, "}\nreturn {c=c,u=u,w=w,ln=ln,n=%d}\nend\n", len(c.stmts))
	for k := range c.calls {
		calls = append(calls, k)
	}
	for k := range c.warn {
		warns = append(warns, k)
	}
	sort.Strings(calls)
	sort.Strings(warns)
	return b.String(), calls, warns
}

// cost estimates how many milliseconds a real TI-84 Plus spends on a statement.
func (c *compiler) cost(t []Tok) float64 {
	ms := 0.7 + 0.13*float64(len(t))
	switch t[0] {
	case 0xDE, 0xE0, 0x93, 0x9C:
		ms += 4
	case 0xA5, 0x85, 0xDF, 0x98, 0x99:
		ms += 20
	case tLbl, tEnd, tThen:
		ms = 0.5
	}
	if c.color {
		ms *= 0.4
	}
	return ms
}

func labelText(t []Tok) string {
	s := ""
	for _, x := range t {
		if (isVar(x) || isDigit(x)) && len([]rune(s)) < 2 {
			s += x.String()
		} else if x != tSpace {
			break
		}
	}
	return s
}

func opens(t []Tok) bool {
	return t[0] == tThen || t[0] == tWhile || t[0] == tRepeat || t[0] == tFor
}

// match returns the 1-based index of the Else (if wantElse) or End closing the block opened at i.
func (c *compiler) match(i int, wantElse bool) int {
	d := 0
	for j := i + 1; j < len(c.stmts); j++ {
		t := c.stmts[j].t
		switch {
		case opens(t):
			d++
		case t[0] == tElse && d == 0 && wantElse:
			return j + 1
		case t[0] == tEnd:
			if d == 0 {
				return j + 1
			}
			d--
		}
	}
	return len(c.stmts)
}

func (c *compiler) stmtCode(i int) (code string) {
	s := c.stmts[i]
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(synErr)
			if !ok {
				panic(r)
			}
			c.note("line %d: %s", s.line, string(e))
			code = fmt.Sprintf("R.err(%s)", luaBytes(toFont(strings.ToUpper(errKind(string(e))))))
		}
	}()
	c.t, c.p = s.t, 0
	code = c.statement(i)
	if c.more() {
		fail("unexpected %q", c.peek().String())
	}
	return code
}

func errKind(e string) string {
	if strings.HasPrefix(e, "not supported") {
		return "NO SUPPORT"
	}
	if strings.HasPrefix(e, "label") {
		return "LABEL"
	}
	return "SYNTAX"
}

func (c *compiler) cond() string {
	e := c.expr()
	if e.k == 'n' {
		return "(" + e.c + ")~=0"
	}
	return "R.num(" + e.c + ")~=0"
}

func (c *compiler) num() string {
	e := c.expr()
	if e.k == 'n' {
		return e.c
	}
	return "R.num(" + e.c + ")"
}

// args reads the rest of an argument list whose opening parenthesis is part of the command token.
func (c *compiler) args() []expr {
	var out []expr
	if !c.more() || c.accept(tRPar) {
		return out
	}
	out = append(out, c.expr())
	for c.accept(tComma) {
		out = append(out, c.expr())
	}
	c.close(tRPar)
	return out
}

func join(a []expr) string {
	var s []string
	for _, e := range a {
		s = append(s, e.c)
	}
	return strings.Join(s, ",")
}

func (c *compiler) rest() { c.p = len(c.t) }

// listName reads the name after ∟ (or a bare name in a store target).
func (c *compiler) listName() string {
	n := ""
	for k := 0; k < 5 && c.more() && (isVar(c.peek()) || isDigit(c.peek())); k++ {
		n += c.next().String()
	}
	if n == "" {
		fail("list name missing")
	}
	return "@" + n
}

// lval parses a variable reference; it returns the kind and a Lua literal naming it.
// kinds: n real, l list, m matrix, s string, y Y-variable, w window variable
func (c *compiler) lval(bareList bool) (kind byte, key string) {
	t := c.next()
	switch {
	case t == tListPre:
		return 'l', luaBytes(toFont(c.listName()))
	case isVar(t):
		if bareList && c.more() && (isVar(c.peek()) || isDigit(c.peek())) {
			c.p--
			return 'l', luaBytes(toFont(c.listName()))
		}
		return 'n', vkey(t)
	case t>>8 == 0x5D && t&0xFF < 6:
		return 'l', fmt.Sprintf("\"L%d\"", t&0xFF+1)
	case t>>8 == 0x5C && t&0xFF < 10:
		return 'm', fmt.Sprintf("\"M%d\"", t&0xFF)
	case t>>8 == 0xAA && t&0xFF < 10:
		return 's', fmt.Sprintf("%d", (t&0xFF+1)%10)
	case t>>8 == 0x5E && t&0xFF >= 0x10 && t&0xFF < 0x1A:
		return 'y', fmt.Sprintf("%d", (t&0xFF-0x10+1)%10)
	case t>>8 == 0x63:
		if n, ok := winVars[t]; ok {
			return 'w', "\"" + n + "\""
		}
		fail("not supported: %s", t)
	}
	fail("%q is not a variable", t.String())
	return
}

var winVars = map[Tok]string{0x6302: "Xscl", 0x6303: "Yscl", 0x630A: "Xmin", 0x630B: "Xmax", 0x630C: "Ymin", 0x630D: "Ymax",
	0x6326: "dX", 0x6327: "dY", 0x6336: "Xres", 0x631A: "TblStart", 0x6321: "dTbl", 0x630E: "Tmin", 0x630F: "Tmax", 0x6322: "Tstep",
	0x6328: "XFact", 0x6329: "YFact", 0x631F: "nMin", 0x631D: "nMax",
	0x632B: "N", 0x632C: "I", 0x632D: "PV", 0x632E: "PMT", 0x632F: "FV", 0x6330: "PY", 0x6331: "CY"}

// store emits code that assigns Lua expression src to the target at the current position.
func (c *compiler) store(src expr) string {
	t := c.peek()
	if t == 0xAB { // seed the random number generator
		c.p++
		return "R.seed(" + src.c + ")"
	}
	if t == 0xB5 { // dim(
		c.p++
		k, key := c.lval(false)
		c.close(tRPar)
		if k == 'l' {
			return fmt.Sprintf("R.setdim(%s,%s)", key, src.c)
		} else if k == 'm' {
			return fmt.Sprintf("R.setmdim(%s,%s)", key, src.c)
		}
		fail("dim( needs a list or matrix")
	}
	k, key := c.lval(true)
	switch k {
	case 'n':
		if src.k == 'n' {
			return fmt.Sprintf("%s=%s", key, src.c)
		}
		return fmt.Sprintf("%s=R.num(%s)", key, src.c)
	case 'l':
		if c.accept(tLPar) {
			i := c.num()
			c.close(tRPar)
			return fmt.Sprintf("R.setli(%s,%s,%s)", key, i, src.c)
		}
		return fmt.Sprintf("R.setl(%s,%s)", key, src.c)
	case 'm':
		if c.accept(tLPar) {
			i := c.num()
			if !c.accept(tComma) {
				fail("matrix index needs two numbers")
			}
			j := c.num()
			c.close(tRPar)
			return fmt.Sprintf("R.setmi(%s,%s,%s,%s)", key, i, j, src.c)
		}
		return fmt.Sprintf("R.setm(%s,%s)", key, src.c)
	case 's':
		return fmt.Sprintf("S[%s]=R.str(%s)", key, src.c)
	case 'y':
		return fmt.Sprintf("R.sety(%s,%s)", key, src.c)
	default:
		return fmt.Sprintf("R.setw(%s,%s)", key, src.c)
	}
}

// simple commands that take plain arguments and map straight onto a runtime function
var cmds = map[Tok]string{
	0xE0: "output", 0x93: "text", 0x9C: "line", 0xA5: "circle", 0x9E: "pton", 0x9F: "ptoff", 0xA0: "ptchg",
	0xA1: "pxon", 0xA2: "pxoff", 0xA3: "pxchg", 0xA6: "horiz", 0x9D: "vert", 0xE1: "clrhome", 0x85: "clrdraw", 0xDF: "dispgraph",
	0x86: "zstd", 0x8B: "zsq", 0x8C: "zint", 0x8E: "zdec", 0x87: "ztrig",
	0x64: "radian", 0x65: "degree", 0x66: "normal", 0x67: "sci", 0x68: "eng", 0x69: "float", 0x73: "fix",
	0x7E08: "axeson", 0x7E09: "axesoff", 0x96: "fnon", 0x97: "fnoff", 0xD9: "stop", 0xD5: "ret",
	0xBB52: "clrlists", 0xEF67: "textcolor", 0xEF5B: "bgon", 0xEF64: "bgoff",
}

// settings that make no difference to how a converted program runs
var ignored = map[Tok]bool{0x74: true, 0x75: true, 0x76: true, 0x77: true, 0x78: true, 0x79: true, 0x7A: true, 0x7B: true, 0x7C: true, 0x7D: true,
	0x7E00: true, 0x7E01: true, 0x7E02: true, 0x7E03: true, 0x7E04: true, 0x7E05: true, 0x7E06: true, 0x7E07: true, 0x7E0A: true, 0x7E0B: true,
	0x7E0C: true, 0x7E0D: true, 0x7E0E: true, 0x7E0F: true, 0xBB4D: true, 0xBB4E: true, 0xBB4F: true, 0xBB50: true, 0xBB51: true,
	0xBB57: true, 0xBB66: true, 0xBB67: true, 0xBB68: true, 0xBB69: true, 0xE9: true, 0xEA: true, 0xFB: true, 0xBBCE: true, 0xBB45: true,
	0xEF0F: true, 0xEF10: true, 0xEF37: true, 0xEF38: true, 0xEF39: true, 0xEF3A: true, 0xEF3B: true, 0xEF3C: true, 0xEF3D: true,
	0xEF3F: true, 0xEF40: true, 0xEF5A: true, 0xEF65: true, 0xEF6A: true, 0xEF6B: true, 0xEF6C: true, 0x91: true}

func (c *compiler) statement(i int) string {
	n := i + 1 // 1-based index of this statement
	t := c.next()
	if f, ok := cmds[t]; ok {
		var a []expr
		if c.more() {
			if strings.HasSuffix(t.String(), "(") {
				a = c.args()
			} else {
				a = append(a, c.expr())
				for c.accept(tComma) {
					a = append(a, c.expr())
				}
			}
		}
		switch t {
		case 0xD9, 0xD5:
			return fmt.Sprintf("return R.%s()", f)
		}
		return fmt.Sprintf("R.%s(%s)", f, join(a))
	}
	if ignored[t] {
		c.rest()
		return ""
	}
	switch t {
	case tIf:
		cd := c.cond()
		if n < len(c.stmts) && c.stmts[n].t[0] == tThen {
			j := c.match(n, true)
			push := ""
			if c.stmts[j-1].t[0] == tElse {
				push = "B.push(0) "
			}
			return fmt.Sprintf("if %s then B.push(0) return %d else %sreturn %d end", cd, n+2, push, j+1)
		}
		return fmt.Sprintf("if not(%s) then return %d end", cd, n+2)
	case tThen:
		return ""
	case tElse:
		return fmt.Sprintf("B.pop() return %d", c.match(i, false)+1)
	case tWhile:
		return fmt.Sprintf("if %s then B.push(%d) else return %d end", c.cond(), n, c.match(i, false)+1)
	case tRepeat:
		return fmt.Sprintf("B.push(%d) end u[%d]=function() return %s", n, n, c.cond())
	case tFor:
		c.accept(tLPar) // the token already includes one
		k, v := c.lval(false)
		if k != 'n' {
			fail("For( needs a letter variable")
		}
		var a [3]string
		a[2] = "1"
		for q := 0; q < 3; q++ {
			if !c.accept(tComma) {
				if q < 2 {
					fail("For( needs a start and an end")
				}
				break
			}
			a[q] = c.num()
		}
		c.close(tRPar)
		end := c.match(i, false) + 1
		return fmt.Sprintf("local a,z,s=%s,%s,%s %s=a if s==0 then R.err('INCREMENT') end if (s>0 and a>z+1e-11) or (s<0 and a<z-1e-11) then return %d end B.push(%d,z,s) end u[%d]=function(z,s) local x=%s+s if s>0.99 or s<-0.99 then local r=R.floor(x+.5) if x-r<1e-9 and r-x<1e-9 then x=r end end %s=x return (s>0 and x>z+1e-11) or (s<0 and x<z-1e-11)",
			a[0], a[1], a[2], v, end, n, n, v, v)
	case tEnd:
		return "return B.fin(c,u)"
	case tLbl:
		c.rest()
		return ""
	case tGoto:
		l := labelText(c.t[1:])
		c.rest()
		j, ok := c.labels[l]
		if !ok {
			fail("label %s does not exist", l)
		}
		return fmt.Sprintf("return %d", j)
	case 0xDA, 0xDB: // IS>( DS<(
		k, v := c.lval(false)
		if k != 'n' || !c.accept(tComma) {
			fail("bad arguments")
		}
		x := c.num()
		c.close(tRPar)
		if t == 0xDA {
			return fmt.Sprintf("%s=%s+1 if %s>%s then return %d end", v, v, v, x, n+2)
		}
		return fmt.Sprintf("%s=%s-1 if %s<%s then return %d end", v, v, v, x, n+2)
	case 0xDE: // Disp
		if !c.more() {
			return "R.home()"
		}
		a := []expr{c.expr()}
		for c.accept(tComma) {
			a = append(a, c.expr())
		}
		return "R.disp(" + join(a) + ")"
	case 0xD8: // Pause
		if c.more() {
			e := c.expr()
			if c.accept(tComma) {
				return fmt.Sprintf("R.pause(%s,%s)", e.c, c.num())
			}
			return "R.pause(" + e.c + ")"
		}
		return "R.pause()"
	case 0xDC: // Input
		if !c.more() {
			return "R.inputg()"
		}
		prompt := "nil"
		if c.peek() == tQuote || (c.peek()>>8 == 0xAA && c.has(tComma)) {
			prompt = c.expr().c
			if !c.accept(tComma) {
				fail("Input needs a variable")
			}
		}
		return c.input(prompt)
	case 0xDD: // Prompt
		var s []string
		for {
			p := c.p
			end := p
			for end < len(c.t) && c.t[end] != tComma {
				end++
			}
			s = append(s, c.input(luaBytes(append(tokBytes(c.t[p:end]), 0, 0x6A, 0, 0xAF))))
			if !c.accept(tComma) {
				break
			}
		}
		return strings.Join(s, " ")
	case 0xE6: // Menu(
		title := c.expr().c
		var opts []string
		for c.accept(tComma) {
			o := c.expr().c
			if !c.accept(tComma) {
				fail("Menu( option without a label")
			}
			st := c.p
			for c.more() && c.peek() != tComma && c.peek() != tRPar {
				c.p++
			}
			l := labelText(c.t[st:c.p])
			j, ok := c.labels[l]
			if !ok {
				fail("label %s does not exist", l)
			}
			opts = append(opts, o, strconv.Itoa(j))
		}
		c.close(tRPar)
		return fmt.Sprintf("return R.menu(%s,{%s})", title, strings.Join(opts, ","))
	case tPrgm:
		name := ""
		for c.more() && (isVar(c.peek()) || isDigit(c.peek())) {
			name += c.next().String()
		}
		c.calls[name] = true
		return fmt.Sprintf("return R.call(%s)", luaBytes(toFont(name)))
	case 0xBB6A:
		fail("not supported: Asm( starts an assembly program. Open that program's own .tns instead")
	case tDelVar:
		k, key := c.lval(false)
		return fmt.Sprintf("R.del('%c',%s)", k, strings.Replace(strings.Replace(quoteIf(k, key), "V.", "", 1), "'", "\"", 2))
	case 0x98, 0x99: // StorePic RecallPic
		var x string
		if c.peek()>>8 == 0x60 {
			x = strconv.Itoa(int(c.next()&0xFF+1) % 10)
		} else {
			x = c.num()
		}
		if t == 0x98 {
			return "R.stopic(" + x + ")"
		}
		return "R.rclpic(" + x + ")"
	case 0xE3, 0xE4: // SortA( SortD(
		var ks []string
		for {
			k, key := c.lval(false)
			if k != 'l' {
				fail("Sort needs a list")
			}
			ks = append(ks, key)
			if !c.accept(tComma) {
				break
			}
		}
		c.close(tRPar)
		return fmt.Sprintf("R.sort(%v,%s)", t == 0xE4, strings.Join(ks, ","))
	case 0xE2: // Fill(
		x := c.num()
		if !c.accept(tComma) {
			fail("Fill( needs a list or matrix")
		}
		k, key := c.lval(false)
		c.close(tRPar)
		return fmt.Sprintf("R.fill('%c',%s,%s)", k, key, x)
	case 0xFA, 0xBB4A: // ClrList SetUpEditor
		var s []string
		for c.more() {
			_, key := c.lval(true)
			s = append(s, key)
			if !c.accept(tComma) {
				break
			}
		}
		f := "clrlist"
		if t == 0xBB4A {
			f = "setup"
		}
		return fmt.Sprintf("R.%s(%s)", f, strings.Join(s, ","))
	case 0xA9: // DrawF
		return fmt.Sprintf("R.drawf(function() return %s end)", c.num())
	case 0xA4: // Shade(
		lo := c.num()
		if !c.accept(tComma) {
			fail("Shade( needs two functions")
		}
		hi := c.num()
		x := ""
		for c.accept(tComma) {
			x += "," + c.num()
		}
		c.close(tRPar)
		return fmt.Sprintf("R.shade(function() return %s end,function() return %s end%s)", lo, hi, x)
	case 0xBB55, 0xBB56: // Equ►String( String►Equ(
		k1, a := c.lval(false)
		c.accept(tComma)
		k2, b := c.lval(false)
		c.close(tRPar)
		if t == 0xBB55 && k1 == 'y' && k2 == 's' {
			return fmt.Sprintf("S[%s]=R.Y[%s] or R.err('UNDEFINED')", b, a)
		} else if t == 0xBB56 && k1 == 's' && k2 == 'y' {
			return fmt.Sprintf("R.sety(%s,S[%s])", b, a)
		}
		fail("bad arguments")
	}
	switch {
	case t == 0xE7 || t == 0xE8 || t == 0xBB53, t == 0x84, t >= 0x86 && t <= 0x92, t >= 0xEC && t <= 0xEE, t == 0xF2, t == 0xF3,
		t >= 0xF4 && t <= 0xF9, t == 0xFF, t == 0x9A, t == 0x9B, t == 0xA7, t == 0xA8, t == 0xE5,
		t == 0xBB6C, t>>8 == 0xEF && t&0xFF < 0x18 && !isFunc(t), t == 0xBB65:
		fail("not supported: %s", strings.TrimSpace(t.String()))
	}
	// anything else is an expression, optionally stored
	c.p = 0
	e := c.expr()
	if !c.more() {
		return fmt.Sprintf("R.Ans=%s R.last=%d", e.c, n)
	}
	out := ""
	for c.accept(tSto) {
		st := ""
		if e.k == 'n' && isVar(c.peek()) || e.k == 'n' && c.peek() == 0xAB {
			st = c.store(expr{"x", 'n'})
		} else {
			st = c.store(expr{"x", e.k})
		}
		out += " " + st
	}
	return "local x=" + e.c + out + " R.Ans=x"
}

func quoteIf(k byte, key string) string {
	if k == 'n' {
		return "'" + key + "'"
	}
	return key
}

func isFunc(t Tok) bool { _, ok := funcs[t]; return ok }

func (c *compiler) has(t Tok) bool {
	for _, x := range c.t[c.p:] {
		if x == t {
			return true
		}
	}
	return false
}

func (c *compiler) input(prompt string) string {
	save := c.p
	k, _ := c.lval(false)
	c.p = save
	st := c.store(expr{"x", '?'})
	return fmt.Sprintf("do local x=R.input(%s,%v) %s end", prompt, k == 's' || k == 'y', st)
}

// ---- expressions ----

func (c *compiler) expr() expr {
	l := c.andExpr()
	for c.more() && (c.peek() == 0x3C || c.peek() == 0x3D) {
		f := "R.or_"
		if c.next() == 0x3D {
			f = "R.xor"
		}
		l = c.call2(f, l, c.andExpr())
	}
	for c.more() && (c.peek() == 0x02 || c.peek() == 0x03 || c.peek() == 0x01 || c.peek() == 0xEF30 || c.peek() == 0xEF31) {
		c.p++ // display-only conversions
	}
	return l
}

func kind2(a, b byte) byte {
	if a == 'n' && b == 'n' {
		return 'n'
	}
	if a == 'l' && (b == 'n' || b == 'l') || b == 'l' && a == 'n' {
		return 'l'
	}
	return '?'
}

func (c *compiler) call2(f string, a, b expr) expr {
	return expr{f + "(" + a.c + "," + b.c + ")", kind2(a.k, b.k)}
}

func (c *compiler) andExpr() expr {
	l := c.relExpr()
	for c.more() && c.peek() == 0x40 {
		c.p++
		l = c.call2("R.and_", l, c.relExpr())
	}
	return l
}

func (c *compiler) relExpr() expr {
	l := c.addExpr()
	for c.more() && c.peek() >= 0x6A && c.peek() <= 0x6F {
		f := []string{"R.eq", "R.lt", "R.gt", "R.le", "R.ge", "R.ne"}[c.next()-0x6A]
		r := c.addExpr()
		k := kind2(l.k, r.k)
		if l.k == 's' && r.k == 's' {
			k = 'n'
		}
		l = expr{f + "(" + l.c + "," + r.c + ")", k}
	}
	return l
}

func (c *compiler) addExpr() expr {
	l := c.mulExpr()
	for c.more() && (c.peek() == 0x70 || c.peek() == 0x71) {
		op := c.next()
		r := c.mulExpr()
		switch {
		case l.k == 'n' && r.k == 'n' && op == 0x70:
			l = expr{"(" + l.c + "+" + r.c + ")", 'n'}
		case l.k == 'n' && r.k == 'n':
			l = expr{"(" + l.c + "- " + r.c + ")", 'n'}
		case op == 0x70:
			k := kind2(l.k, r.k)
			if l.k == 's' || r.k == 's' {
				k = 's'
			}
			l = expr{"R.add(" + l.c + "," + r.c + ")", k}
		default:
			l = c.call2("R.sub", l, r)
		}
	}
	return l
}

func (c *compiler) startsOperand() bool {
	if !c.more() {
		return false
	}
	t := c.peek()
	if _, ok := funcs[t]; ok {
		return true
	}
	switch {
	case isVar(t), isDigit(t), t == 0x3A, t == 0x3B, t == tLPar, t == tLBrace, t == tLBrak, t == tListPre, t == tAns, t == 0xAC, t == 0xBB31, t == 0xAB,
		t == 0xAD, t == 0x23, t == 0x24, t == 0x25, t == 0x22, t == 0xEF33, t == 0x2C:
		return true
	case t>>8 == 0x5C, t>>8 == 0x5D, t>>8 == 0x5E, t>>8 == 0x63, t>>8 == 0xAA, t>>8 == 0xEF && t >= 0xEF41 && t <= 0xEF4F, t>>8 == 0x62:
		return true
	}
	return false
}

func (c *compiler) mulExpr() expr {
	l := c.nprExpr()
	for c.more() {
		t := c.peek()
		div := false
		switch {
		case t == 0x82:
			c.p++
		case t == 0x83 || t == 0xEF2E || t == 0xEF1E:
			c.p++
			div = true
		case c.startsOperand():
		default:
			return l
		}
		r := c.nprExpr()
		if div {
			l = c.call2("R.div", l, r)
		} else if l.k == 'n' && r.k == 'n' {
			l = expr{"(" + l.c + "*" + r.c + ")", 'n'}
		} else {
			l = c.call2("R.mul", l, r)
		}
	}
	return l
}

func (c *compiler) nprExpr() expr {
	l := c.negExpr()
	for c.more() && (c.peek() == 0x94 || c.peek() == 0x95) {
		f := "R.npr"
		if c.next() == 0x95 {
			f = "R.ncr"
		}
		l = c.call2(f, l, c.negExpr())
	}
	return l
}

func (c *compiler) negExpr() expr {
	if c.accept(tNeg) {
		e := c.negExpr()
		if e.k == 'n' {
			return expr{"(- " + e.c + ")", 'n'}
		}
		return expr{"R.neg(" + e.c + ")", e.k}
	}
	return c.powExpr()
}

func (c *compiler) powExpr() expr {
	l := c.postfix()
	for c.more() && (c.peek() == 0xF0 || c.peek() == 0xF1) {
		root := c.next() == 0xF1
		var r expr
		if c.accept(tNeg) {
			r = c.postfix()
			r = c.call2("R.mul", expr{"-1", 'n'}, r)
		} else {
			r = c.postfix()
		}
		if root {
			l = c.call2("R.pow", r, c.call2("R.div", expr{"1", 'n'}, l))
		} else {
			l = c.call2("R.pow", l, r)
		}
	}
	return l
}

func (c *compiler) postfix() expr {
	e := c.primary()
	for c.more() {
		f := ""
		switch c.peek() {
		case 0x0D:
			f = "sqr"
		case 0x0F:
			f = "cube"
		case 0x0C:
			f = "inv"
		case 0x2D:
			f = "fact"
		case 0x0B:
			f = "deg"
		case 0x0A:
			f = "rad"
		case 0x0E:
			f = "transp"
		default:
			return e
		}
		c.p++
		e = expr{"F." + f + "(" + e.c + ")", e.k}
	}
	return e
}

type fn struct {
	name string
	k    byte // result kind; 'u' means same kind as the argument
}

var funcs = map[Tok]fn{
	0xB1: {"int", 'u'}, 0xB2: {"abs", 'u'}, 0xB8: {"not_", 'u'}, 0xB9: {"ipart", 'u'}, 0xBA: {"fpart", 'u'},
	0xBC: {"sqrt", 'u'}, 0xBD: {"cbrt", 'u'}, 0xBE: {"ln", 'u'}, 0xBF: {"exp", 'u'}, 0xC0: {"log", 'u'}, 0xC1: {"exp10", 'u'},
	0xC2: {"sin", 'u'}, 0xC3: {"asin", 'u'}, 0xC4: {"cos", 'u'}, 0xC5: {"acos", 'u'}, 0xC6: {"tan", 'u'}, 0xC7: {"atan", 'u'},
	0xC8: {"sinh", 'u'}, 0xC9: {"asinh", 'u'}, 0xCA: {"cosh", 'u'}, 0xCB: {"acosh", 'u'}, 0xCC: {"tanh", 'u'}, 0xCD: {"atanh", 'u'},
	0x12: {"round", '?'}, 0x13: {"pxtest", 'n'}, 0x14: {"augment", '?'}, 0x15: {"rowswap", 'm'}, 0x16: {"rowadd", 'm'}, 0x17: {"rowmul", 'm'}, 0x18: {"rowmuladd", 'm'},
	0x19: {"max", '?'}, 0x1A: {"min", '?'}, 0x1B: {"rpr", 'n'}, 0x1C: {"rpth", 'n'}, 0x1D: {"prx", 'n'}, 0x1E: {"pry", 'n'},
	0x1F: {"median", 'n'}, 0x20: {"randm", 'm'}, 0x21: {"mean", 'n'}, 0xB3: {"det", 'n'}, 0xB4: {"identity", 'm'}, 0xB5: {"dim", '?'},
	0xB6: {"sum", 'n'}, 0xB7: {"prod", 'n'},
	0xBB08: {"lcm", 'n'}, 0xBB09: {"gcd", 'n'}, 0xBB0A: {"randint", '?'}, 0xBB0B: {"randbin", '?'}, 0xBB0C: {"sub", 's'}, 0xBB0D: {"stddev", 'n'}, 0xBB0E: {"variance", 'n'},
	0xBB0F: {"instr", 'n'}, 0xBB10: {"normalcdf", 'n'}, 0xBB15: {"binompdf", '?'}, 0xBB1B: {"normalpdf", 'n'}, 0xBB1F: {"randnorm", '?'},
	0xBB26: {"real", 'u'}, 0xBB29: {"cumsum", '?'}, 0xBB2A: {"expr", '?'}, 0xBB2B: {"length", 'n'},
	0xBB2C: {"dlist", 'l'}, 0xBB39: {"matlist", '?'}, 0xBB3A: {"listmat", '?'}, 0xBB2E: {"rref", 'm'},
	0xEF02: {"checktmr", 'n'}, 0xEF06: {"dayofwk", 'n'}, 0xEF32: {"remainder", '?'}, 0xEF34: {"logbase", '?'}, 0xEF35: {"randnorep", 'l'},
	0xEF96: {"eval", 's'}, 0xEF97: {"tostring", 's'},
	0xEF0B: {"starttmr", 'n'}, 0xEF0E: {"clockon", 'n'}, 0xEF09: {"getdate", 'l'}, 0xEF0A: {"gettime", 'l'},
}

func (c *compiler) primary() expr {
	if !c.more() {
		fail("something is missing at the end of the line")
	}
	t := c.next()
	if f, ok := funcs[t]; ok {
		if !strings.HasSuffix(t.String(), "(") {
			return expr{"F." + f.name + "()", f.k}
		}
		a := c.args()
		if t == 0xBB26 && len(a) != 1 || t == 0xB6 && len(a) > 3 || t == 0xB4 && len(a) > 1 || t == 0xB3 && len(a) > 1 {
			fail("not supported: %s with extra arguments (this needs xLIB, Celtic or a similar app)", t)
		}
		if len(a) == 0 {
			fail("%s needs an argument", t)
		}
		k := f.k
		if k == 'u' {
			k = a[0].k
			if k != 'n' && k != 'l' {
				k = '?'
			}
		}
		if (t == 0x19 || t == 0x1A) && len(a) == 2 {
			k = kind2(a[0].k, a[1].k)
			if k == 'n' {
				return expr{fmt.Sprintf("R.%s2(%s)", f.name, join(a)), 'n'}
			}
		} else if (t == 0x19 || t == 0x1A) && len(a) == 1 {
			k = 'n'
		}
		if t == 0xBB0A && len(a) == 2 && a[0].k == 'n' && a[1].k == 'n' {
			k = 'n'
		}
		if (t == 0x12 || t == 0xEF32) && a[0].k == 'n' && (len(a) == 1 || a[1].k == 'n') {
			k = 'n'
		}
		return expr{"F." + f.name + "(" + join(a) + ")", k}
	}
	switch {
	case isDigit(t) || t == 0x3A || t == 0x3B:
		s := ""
		c.p--
		for c.more() && (isDigit(c.peek()) || c.peek() == 0x3A) {
			s += c.next().String()
		}
		if s == "" {
			s = "1"
		}
		if c.accept(0x3B) {
			s += "e"
			if c.accept(tNeg) || c.accept(0x71) {
				s += "-"
			} else {
				c.accept(0x70)
			}
			d := ""
			for c.more() && isDigit(c.peek()) {
				d += c.next().String()
			}
			if d == "" {
				fail("exponent missing")
			}
			s += d
		}
		if s == "." {
			fail("stray decimal point")
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			fail("bad number %s", s)
		}
		return expr{luaNum(f), 'n'}
	case t == tQuote:
		st := c.p
		for c.more() && c.peek() != tQuote && c.peek() != tSto {
			c.p++
		}
		e := expr{luaBytes(tokBytes(c.t[st:c.p])), 's'}
		c.accept(tQuote)
		return e
	case t == tLPar:
		e := c.expr()
		c.close(tRPar)
		return expr{"(" + e.c + ")", e.k}
	case t == tLBrace:
		var s []string
		for {
			s = append(s, c.num())
			if !c.accept(tComma) {
				break
			}
		}
		c.close(tRBrace)
		return expr{"R.list{" + strings.Join(s, ",") + "}", 'l'}
	case t == tLBrak:
		var rows []string
		for c.accept(tLBrak) {
			var s []string
			for {
				s = append(s, c.num())
				if !c.accept(tComma) {
					break
				}
			}
			c.close(tRBrak)
			rows = append(rows, "{"+strings.Join(s, ",")+"}")
		}
		c.close(tRBrak)
		if len(rows) == 0 {
			fail("empty matrix")
		}
		return expr{"R.mat{" + strings.Join(rows, ",") + "}", 'm'}
	case t == tAns:
		if c.more() && c.peek() == tLPar {
			save := c.p
			c.p++
			a := c.args()
			if len(a) == 1 {
				return expr{"R.ansx(" + a[0].c + ")", '?'}
			}
			if len(a) == 2 {
				return expr{"R.mi(R.Ans," + join(a) + ")", 'n'}
			}
			c.p = save
		}
		return expr{"R.Ans", '?'}
	case t == 0xAB: // rand
		if c.accept(tLPar) {
			n := c.num()
			c.close(tRPar)
			return expr{"F.randlist(" + n + ")", 'l'}
		}
		return expr{"R.random()", 'n'}
	case t == 0xAC:
		return expr{"3.1415926535897932", 'n'}
	case t == 0xBB31:
		return expr{"2.7182818284590452", 'n'}
	case t == 0xAD:
		return expr{"R.getkey()", 'n'}
	case t == 0x2C:
		fail("not supported: complex numbers (i)")
	case t == 0x23, t == 0x24, t == 0x25, t == 0x22, t == 0xEF33: // take an unevaluated expression
		e := c.num()
		if !c.accept(tComma) {
			fail("%s needs a variable", t)
		}
		k, v := c.lval(false)
		if k != 'n' {
			fail("%s needs a letter variable", t)
		}
		x := ""
		for c.accept(tComma) {
			x += "," + c.num()
		}
		c.close(tRPar)
		f := map[Tok]string{0x23: "seq", 0x24: "fnint", 0x25: "nderiv", 0x22: "solve", 0xEF33: "sigma"}[t]
		k = 'n'
		if t == 0x23 {
			k = 'l'
		}
		return expr{fmt.Sprintf("F.%s(function() return %s end,\"%s\"%s)", f, e, v[2:], x), k}
	case t >= 0xEF41 && t <= 0xEF4F:
		return expr{strconv.Itoa(int(t) - 0xEF41 + 10), 'n'}
	}
	c.p--
	k, key := c.lval(false)
	switch k {
	case 'n':
		return expr{key, 'n'}
	case 'l':
		if c.accept(tLPar) {
			i := c.num()
			c.close(tRPar)
			return expr{fmt.Sprintf("R.li(L[%s],%s)", key, i), 'n'}
		}
		return expr{fmt.Sprintf("R.gl(L[%s])", key), 'l'}
	case 'm':
		if c.accept(tLPar) {
			a := c.args()
			if len(a) != 2 {
				fail("matrix index needs two numbers")
			}
			return expr{fmt.Sprintf("R.mi(M[%s],%s)", key, join(a)), 'n'}
		}
		return expr{fmt.Sprintf("R.gl(M[%s])", key), 'm'}
	case 's':
		return expr{fmt.Sprintf("R.gs(S[%s])", key), 's'}
	case 'y':
		if c.accept(tLPar) {
			a := c.num()
			c.close(tRPar)
			return expr{fmt.Sprintf("R.yv(%s,%s)", key, a), 'n'}
		}
		return expr{fmt.Sprintf("R.yv(%s,V.X)", key), 'n'}
	}
	return expr{fmt.Sprintf("R.W[%s]", key), 'n'}
}
