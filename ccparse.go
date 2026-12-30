package main

// The C compiler, part 2: types, declarations, statements and expressions.

import (
	"fmt"
	"math"
	"sort"
)

type tkind byte

const (
	kVoid tkind = iota
	kInt
	kFloat
	kPtr
	kArr
	kStruct
	kFunc
)

type field struct {
	name string
	t    *ctype
	off  int
}

type ctype struct {
	k           tkind
	size, align int
	uns         bool
	to          *ctype // pointer target, array element, function result
	n           int    // array length, -1 when not known yet
	fields      []field
	union       bool
	tag         string
	params      []*ctype
	names       []string
	variadic    bool
}

var (
	tyVoid   = &ctype{k: kVoid, size: 1, align: 1}
	tyChar   = &ctype{k: kInt, size: 1, align: 1}
	tyUChar  = &ctype{k: kInt, size: 1, align: 1, uns: true}
	tyShort  = &ctype{k: kInt, size: 2, align: 2}
	tyUShort = &ctype{k: kInt, size: 2, align: 2, uns: true}
	tyInt    = &ctype{k: kInt, size: 4, align: 4}
	tyUInt   = &ctype{k: kInt, size: 4, align: 4, uns: true}
	tyFloat  = &ctype{k: kFloat, size: 4, align: 4}
)

func ptrTo(t *ctype) *ctype { return &ctype{k: kPtr, size: 4, align: 4, uns: true, to: t} }
func arrOf(t *ctype, n int) *ctype {
	return &ctype{k: kArr, size: t.size * max(n, 0), align: t.align, to: t, n: n}
}
func (t *ctype) scalar() bool { return t.k == kInt || t.k == kFloat || t.k == kPtr }

func (t *ctype) String() string {
	switch t.k {
	case kVoid:
		return "void"
	case kInt:
		s := map[int]string{1: "char", 2: "short", 4: "int"}[t.size]
		if t.uns {
			s = "unsigned " + s
		}
		return s
	case kFloat:
		return "float"
	case kPtr:
		return t.to.String() + " *"
	case kArr:
		return "array of " + t.to.String()
	case kStruct:
		if t.union {
			return "union " + t.tag
		}
		return "struct " + t.tag
	}
	return "function"
}

func sameType(a, b *ctype) bool {
	if a == b {
		return true
	}
	if a.k != b.k || a.k == kStruct {
		return false
	}
	switch a.k {
	case kInt:
		return a.size == b.size && a.uns == b.uns
	case kPtr:
		return sameType(a.to, b.to)
	case kArr:
		return sameType(a.to, b.to) && (a.n == b.n || a.n < 0 || b.n < 0)
	case kFunc:
		if len(a.params) != len(b.params) || a.variadic != b.variadic || !sameType(a.to, b.to) {
			return false
		}
		for i := range a.params {
			if !sameType(a.params[i], b.params[i]) {
				return false
			}
		}
	}
	return true
}

type symKind byte

const (
	sVar symKind = iota
	sFunc
	sType
	sConst
)

type csym struct {
	k      symKind
	name   string
	t      *ctype
	val    uint32
	global bool
	lib    bool // from the built-in library
	mem    bool // needs an address
	weight int
	line   int
	// where it lives
	reg  int // 0: memory
	off  int // locals: distance below the frame; globals: place in the output
	data []byte
	refs []dataRef
	body *node
	used bool
	def  bool
	args []*csym
	vars []*csym
}

type dataRef struct {
	at  int
	sym *csym
	add uint32
}

type node struct {
	op      string
	a, b, c *node
	t       *ctype
	v       uint32
	uns     bool
	sym     *csym
	list    []*node
	line    int
	lab     int
}

type cc struct {
	toks    []ctok
	p       int
	scopes  []map[string]*csym
	tags    []map[string]*ctype
	globals []*csym
	fn      *csym
	loop    int // weight of variables used here
	nest    int
	brk     int // inside something break can leave
	cont    int
	sw      *node
	labels  map[string]int
	gotos   map[string]int
	warns   []ccErr
	strs    map[string]*csym
}

func newCC(t []ctok) *cc {
	return &cc{toks: t, scopes: []map[string]*csym{{}}, tags: []map[string]*ctype{{}}, strs: map[string]*csym{}, loop: 1}
}

func (c *cc) t() ctok {
	if c.p < len(c.toks) {
		return c.toks[c.p]
	}
	l := 1
	if n := len(c.toks); n > 0 {
		l = c.toks[n-1].line
	}
	return ctok{line: l}
}
func (c *cc) line() int {
	if c.p > 0 && c.p <= len(c.toks) && c.t().k == tkEOF {
		return c.toks[c.p-1].line
	}
	return c.t().line
}
func (c *cc) bad(f string, a ...any) { panic(ccErr{c.line(), fmt.Sprintf(f, a...)}) }
func (c *cc) warn(line int, f string, a ...any) {
	if line > 0 && len(c.warns) < 20 {
		c.warns = append(c.warns, ccErr{line, fmt.Sprintf(f, a...)})
	}
}
func (c *cc) is(s string) bool {
	t := c.t()
	return t.s == s && (t.k == tkPunct || t.k == tkIdent)
}
func (c *cc) accept(s string) bool {
	if c.is(s) {
		c.p++
		return true
	}
	return false
}
func (c *cc) want(s string) {
	if c.accept(s) {
		return
	}
	// a missing ; or ) belongs to the line before
	l := c.t().line
	if c.p > 0 {
		l = c.toks[c.p-1].line
	}
	panic(ccErr{l, fmt.Sprintf("expected %q before %s", s, c.t().show())})
}
func (c *cc) ident() string {
	t := c.t()
	if t.k != tkIdent || keywords[t.s] {
		c.bad("expected a name, found %s", t.show())
	}
	c.p++
	return t.s
}
func (c *cc) deeper() func() {
	if c.nest++; c.nest > 400 {
		c.bad("this is nested too deeply")
	}
	return func() { c.nest-- }
}
func (c *cc) push() {
	c.scopes = append(c.scopes, map[string]*csym{})
	c.tags = append(c.tags, map[string]*ctype{})
}
func (c *cc) pop() {
	c.scopes = c.scopes[:len(c.scopes)-1]
	c.tags = c.tags[:len(c.tags)-1]
}
func (c *cc) find(n string) *csym {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if s := c.scopes[i][n]; s != nil {
			return s
		}
	}
	return nil
}

var keywords = map[string]bool{}

func init() {
	for _, k := range []string{"void", "char", "short", "int", "long", "float", "double", "signed", "unsigned", "_Bool", "struct", "union", "enum", "typedef",
		"static", "extern", "const", "volatile", "register", "inline", "auto", "restrict", "if", "else", "for", "while", "do", "switch", "case", "default",
		"break", "continue", "return", "goto", "sizeof"} {
		keywords[k] = true
	}
}

func (c *cc) typeAhead() bool { return c.typeAt(c.p) }
func (c *cc) typeAt(p int) bool {
	if p >= len(c.toks) || c.toks[p].k != tkIdent {
		return false
	}
	switch s := c.toks[p].s; s {
	case "void", "char", "short", "int", "long", "float", "double", "signed", "unsigned", "_Bool", "struct", "union", "enum", "typedef",
		"static", "extern", "const", "volatile", "register", "inline", "auto", "restrict":
		return true
	default:
		y := c.find(s)
		return y != nil && y.k == sType
	}
}

type storage struct{ typedef, static, extern bool }

func (c *cc) specs() (t *ctype, st storage) {
	var base string
	long, short, uns, sig := 0, false, false, false
	start := c.t()
	for {
		x := c.t()
		if x.k != tkIdent {
			break
		}
		switch x.s {
		case "const", "volatile", "register", "inline", "auto", "restrict":
		case "typedef":
			st.typedef = true
		case "static":
			st.static = true
		case "extern":
			st.extern = true
		case "long":
			long++
		case "short":
			short = true
		case "unsigned":
			uns = true
		case "signed":
			sig = true
		case "void", "char", "int", "float", "double", "_Bool":
			if base != "" || t != nil {
				c.bad("two types in a row: %s", x.s)
			}
			base = x.s
		case "struct", "union":
			c.p++
			t = c.structType(x.s == "union")
			continue
		case "enum":
			c.p++
			c.enumType()
			t = tyInt
			continue
		default:
			y := c.find(x.s)
			if y == nil || y.k != sType || t != nil || base != "" || long > 0 || short || uns || sig {
				goto done
			}
			t = y.t
		}
		c.p++
	}
done:
	if t != nil {
		return
	}
	if long > 1 {
		c.bad("64-bit numbers (long long) are not supported")
	}
	switch base {
	case "void":
		t = tyVoid
	case "float", "double":
		t = tyFloat
	case "_Bool":
		t = tyUChar
	case "char":
		t = tyChar
		if uns {
			t = tyUChar
		}
	default:
		if base == "" && long == 0 && !short && !uns && !sig {
			if start.k == tkIdent && !keywords[start.s] {
				panic(ccErr{start.line, fmt.Sprintf("unknown type or misplaced word \"%s\"", start.s)})
			}
			panic(ccErr{start.line, fmt.Sprintf("expected a type such as int before %s", c.t().show())})
		}
		t = tyInt
		if short && uns {
			t = tyUShort
		} else if short {
			t = tyShort
		} else if uns {
			t = tyUInt
		}
	}
	return
}

func (c *cc) structType(union bool) *ctype {
	tag := ""
	if c.t().k == tkIdent && !keywords[c.t().s] {
		tag = c.ident()
	}
	var t *ctype
	if tag != "" {
		for i := len(c.tags) - 1; i >= 0 && t == nil; i-- {
			if i == len(c.tags)-1 || !c.is("{") {
				t = c.tags[i][tag]
			}
		}
	}
	if t == nil {
		t = &ctype{k: kStruct, align: 1, n: -1, tag: tag, union: union}
		if tag != "" {
			c.tags[len(c.tags)-1][tag] = t
		}
	}
	if !c.accept("{") {
		if tag == "" {
			c.bad("expected { after struct")
		}
		return t
	}
	if t.n >= 0 {
		c.bad("struct %s is defined twice", tag)
	}
	for !c.accept("}") {
		b, _ := c.specs()
		if c.is(";") && b.k == kStruct { // unnamed member: its fields belong to this one
			c.place(t, field{"", b, 0})
			c.p++
			continue
		}
		for {
			n, ft := c.declarator(b)
			if n == "" {
				c.bad("a member needs a name")
			}
			if c.is(":") {
				c.bad("bit fields (:) are not supported")
			}
			if ft.k == kFunc || ft.size == 0 || ft.k == kStruct && ft.n < 0 || ft.k == kVoid {
				c.bad("the member %s has no known size", n)
			}
			for _, f := range t.fields {
				if f.name == n {
					c.bad("two members are called %s", n)
				}
			}
			c.place(t, field{n, ft, 0})
			if !c.accept(",") {
				break
			}
		}
		c.want(";")
	}
	t.size = (t.size + t.align - 1) / t.align * t.align
	t.n = 0
	return t
}

func (c *cc) place(t *ctype, f field) {
	off := (t.size + f.t.align - 1) / f.t.align * f.t.align
	if t.union {
		off = 0
	}
	t.align = max(t.align, f.t.align)
	t.size = max(t.size, off+f.t.size)
	if t.size > 1<<24 {
		c.bad("this struct is too big")
	}
	if f.name == "" {
		for _, g := range f.t.fields {
			g.off += off
			t.fields = append(t.fields, g)
		}
		return
	}
	f.off = off
	t.fields = append(t.fields, f)
}

func (c *cc) enumType() {
	if c.t().k == tkIdent && !keywords[c.t().s] {
		c.p++
	}
	if !c.accept("{") {
		return
	}
	v := uint32(0)
	for !c.accept("}") {
		n := c.ident()
		if c.accept("=") {
			v = c.constInt("this enum")
		}
		c.declare(&csym{k: sConst, name: n, t: tyInt, val: v})
		v++
		if !c.accept(",") && !c.is("}") {
			c.want("}")
		}
	}
}

func (c *cc) declarator(t *ctype) (string, *ctype) {
	defer c.deeper()()
	for c.accept("*") {
		t = ptrTo(t)
		for c.accept("const") || c.accept("volatile") || c.accept("restrict") {
		}
	}
	if c.is("(") && c.p+1 < len(c.toks) && (c.toks[c.p+1].s == "*" || c.toks[c.p+1].s == "(") { // (*name)(...)
		c.p++
		start := c.p
		c.declarator(tyInt)
		c.want(")")
		t = c.suffix(t)
		end := c.p
		c.p = start
		n, r := c.declarator(t)
		c.p = end
		return n, r
	}
	n := ""
	if c.t().k == tkIdent && !keywords[c.t().s] {
		n = c.ident()
	}
	return n, c.suffix(t)
}

func (c *cc) suffix(t *ctype) *ctype {
	if c.accept("[") {
		n := -1
		if !c.is("]") {
			n = int(int32(c.constInt("the size of an array")))
			if n <= 0 {
				c.bad("an array needs at least one element")
			}
		}
		c.want("]")
		t = c.suffix(t)
		if t.k == kFunc || t.k == kVoid || t.k == kStruct && t.n < 0 || t.k == kArr && t.n < 0 {
			c.bad("an array cannot be made of this type")
		}
		if n > 0 && t.size > (16<<20)/n {
			c.bad("this array is too big for the calculator")
		}
		return arrOf(t, n)
	}
	if c.accept("(") {
		f := &ctype{k: kFunc, size: 1, align: 4, to: t}
		if t.k == kArr || t.k == kFunc {
			c.bad("a function cannot return an array")
		}
		if c.accept(")") {
			return f
		}
		if c.is("void") && c.p+1 < len(c.toks) && c.toks[c.p+1].s == ")" {
			c.p += 2
			return f
		}
		for {
			if c.accept("...") {
				f.variadic = true
				break
			}
			b, _ := c.specs()
			n, p := c.declarator(b)
			if p.k == kArr {
				p = ptrTo(p.to)
			} else if p.k == kFunc {
				p = ptrTo(p)
			}
			if p.k == kVoid {
				c.bad("a parameter cannot be void")
			}
			f.params, f.names = append(f.params, p), append(f.names, n)
			if !c.accept(",") {
				break
			}
		}
		c.want(")")
		return f
	}
	return t
}

func (c *cc) typeName() *ctype {
	b, _ := c.specs()
	n, t := c.declarator(b)
	if n != "" {
		c.bad("a type was expected here, not the name %s", n)
	}
	return t
}

func (c *cc) declare(s *csym) *csym {
	m := c.scopes[len(c.scopes)-1]
	s.line = c.line()
	s.lib = s.lib || s.line < 0
	if o := m[s.name]; o != nil && !o.lib {
		if o.k == s.k && (s.k == sFunc || s.k == sVar && s.global && o.global && len(c.scopes) == 1) && sameType(o.t, s.t) {
			if o.t.k == kArr && o.t.n < 0 {
				o.t = s.t
			}
			if s.k == sFunc {
				o.t = s.t
			}
			return o
		}
		if o.k == sType && s.k == sType && sameType(o.t, s.t) {
			return o
		}
		c.bad("%s is already defined on line %d", s.name, o.line)
	}
	m[s.name] = s
	return s
}

func (c *cc) program() {
	for c.t().k != tkEOF {
		c.external()
	}
}

func (c *cc) external() {
	if c.accept(";") {
		return
	}
	b, st := c.specs()
	if c.accept(";") {
		return
	}
	for first := true; ; first = false {
		n, t := c.declarator(b)
		if n == "" {
			c.bad("expected a name before %s", c.t().show())
		}
		if t.k == kFunc && !st.typedef {
			f := c.declare(&csym{k: sFunc, name: n, t: t, global: true, lib: libReading(c)})
			if c.is("{") {
				if !first {
					c.bad("a function cannot start here")
				}
				c.function(f, t)
				return
			}
		} else {
			c.variable(n, t, st, true)
		}
		if !c.accept(",") {
			break
		}
	}
	c.want(";")
}

func libReading(c *cc) bool { return c.t().line < 0 }

func (c *cc) function(f *csym, t *ctype) {
	if f.def {
		c.bad("the function %s is defined twice", f.name)
	}
	if t.variadic {
		c.bad("your own functions cannot use ...")
	}
	if t.to.k == kStruct {
		c.bad("a function cannot return a whole struct here. Pass a pointer to one instead")
	}
	f.def, f.t = true, t
	c.globals = append(c.globals, f)
	c.fn, c.labels, c.gotos = f, map[string]int{}, map[string]int{}
	c.push()
	for i, p := range t.params {
		if p.k == kStruct {
			c.bad("a whole struct cannot be passed here. Pass a pointer to it instead")
		}
		s := &csym{k: sVar, name: t.names[i], t: p}
		if s.name != "" {
			c.declare(s)
		}
		f.args, f.vars = append(f.args, s), append(f.vars, s)
	}
	c.p++
	f.body = c.block()
	c.pop()
	for l, line := range c.gotos {
		if _, ok := c.labels[l]; !ok {
			panic(ccErr{line, "there is no label " + l + ": in this function"})
		}
	}
	c.fn = nil
}

func (c *cc) variable(n string, t *ctype, st storage, top bool) *node {
	if st.typedef {
		c.declare(&csym{k: sType, name: n, t: t})
		return nil
	}
	if t.k == kFunc {
		c.declare(&csym{k: sFunc, name: n, t: t, global: true})
		return nil
	}
	if t.k == kVoid {
		c.bad("the variable %s cannot be void", n)
	}
	if t.k == kStruct && t.n < 0 {
		c.bad("struct %s is not defined yet", t.tag)
	}
	s := &csym{k: sVar, name: n, t: t, global: top || st.static || st.extern, mem: !t.scalar()}
	if !top && !st.static && !st.extern && t.k == kArr && t.n < 0 && !c.is("=") {
		c.bad("the array %s needs a size", n)
	}
	s = c.declare(s)
	if st.extern && !c.is("=") {
		if !top {
			g := c.scopes[0][n]
			if g == nil {
				c.bad("there is no global variable %s", n)
			}
			c.scopes[len(c.scopes)-1][n] = g
		}
		return nil
	}
	var init *node
	if s.global {
		if !s.def {
			s.def = true
			c.globals = append(c.globals, s)
		}
		if c.accept("=") {
			if s.data != nil {
				c.bad("%s already has a value", n)
			}
			items := c.initList()
			s.t = c.sizeFrom(s.t, items)
			s.data = make([]byte, s.t.size)
			c.fill(s.t, 0, &items, func(off int, t *ctype, e *node) { c.constInto(s, off, t, e) })
			c.leftover(items)
		} else if s.t.k == kArr && s.t.n < 0 {
			c.bad("the array %s needs a size", n)
		}
		return nil
	}
	c.fn.vars = append(c.fn.vars, s)
	if c.accept("=") {
		if s.t.scalar() && !c.is("{") || s.t.k == kStruct && !c.is("{") {
			return c.assign(c.varNode(s), c.assignExpr())
		}
		items := c.initList()
		s.t = c.sizeFrom(s.t, items)
		c.frameCheck(s)
		init = &node{op: "block", line: c.line()}
		if !s.t.scalar() {
			init.list = append(init.list, c.libCall("memset", c.lea(s, 0), numNode(0), numNode(uint32(s.t.size))))
		}
		c.fill(s.t, 0, &items, func(off int, t *ctype, e *node) {
			if s.t.scalar() {
				init.list = append(init.list, c.assign(c.varNode(s), e))
				return
			}
			if e.op == "num" && e.v == 0 {
				return
			}
			init.list = append(init.list, c.assign(c.deref(retype(c.lea(s, off), ptrTo(t))), e))
		})
		c.leftover(items)
	}
	c.frameCheck(s)
	return init
}

func (c *cc) frameCheck(s *csym) {
	if s.t.size > 8192 {
		c.bad("%s is too big to live inside a function. Write static in front of it, or move it outside the function", s.name)
	}
}

type initItem struct {
	expr  *node
	list  []initItem
	brace bool
	field string
	index int
	at    bool // has a [n] or .name in front
	line  int
}

func (c *cc) initList() []initItem { return []initItem{c.initOne()} }

func (c *cc) initOne() initItem {
	defer c.deeper()()
	it := initItem{line: c.line()}
	if !c.accept("{") {
		it.expr = c.assignExpr()
		return it
	}
	it.brace = true
	for !c.accept("}") {
		f, idx, at := "", 0, false
		if c.accept(".") {
			f, at = c.ident(), true
			c.want("=")
		} else if c.accept("[") {
			idx, at = int(int32(c.constInt("this position"))), true
			c.want("]")
			c.want("=")
		}
		x := c.initOne()
		x.field, x.index, x.at = f, idx, at
		it.list = append(it.list, x)
		if !c.accept(",") && !c.is("}") {
			c.want("}")
		}
	}
	return it
}

func (c *cc) leftover(items []initItem) {
	if len(items) > 0 {
		panic(ccErr{items[0].line, "there are more values here than places for them"})
	}
}

func (c *cc) sizeFrom(t *ctype, items []initItem) *ctype {
	if t.k != kArr || t.n >= 0 {
		return t
	}
	n := 0
	if it := items[0]; it.expr != nil && it.expr.op == "str" {
		n = len(it.expr.sym.data)
	} else if !it.brace {
		c.bad("this array needs a list of values in { }")
	} else if len(it.list) == 1 && it.list[0].expr != nil && it.list[0].expr.op == "str" && t.to.k == kInt {
		n = len(it.list[0].expr.sym.data)
	} else {
		rest := it.list
		for i := 0; len(rest) > 0; i++ {
			if rest[0].at {
				i = rest[0].index
				rest[0].at = false
				defer func(p *initItem) { p.at = true }(&rest[0])
			}
			if i < 0 || i > 1<<22 {
				c.bad("this array is too big")
			}
			c.fill(t.to, 0, &rest, func(int, *ctype, *node) {})
			n = max(n, i+1)
		}
	}
	if n == 0 || n*t.to.size > 16<<20 {
		c.bad("this array has no usable size")
	}
	return arrOf(t.to, n)
}

func (c *cc) fill(t *ctype, off int, items *[]initItem, put func(int, *ctype, *node)) {
	if len(*items) == 0 {
		return
	}
	it := (*items)[0]
	fail := func(m string) { panic(ccErr{it.line, m}) }
	if t.scalar() {
		*items = (*items)[1:]
		if it.brace {
			if len(it.list) != 1 || it.list[0].brace {
				fail("one value was expected here")
			}
			it = it.list[0]
		}
		put(off, t, it.expr)
		return
	}
	if t.k == kArr && t.to.k == kInt && t.to.size == 1 {
		s := it.expr
		if it.brace && len(it.list) == 1 {
			s = it.list[0].expr
		}
		if s != nil && s.op == "str" {
			*items = (*items)[1:]
			if len(s.sym.data)-1 > t.n {
				fail("this text is longer than its array")
			}
			for i, b := range s.sym.data {
				if i < t.n {
					put(off+i, t.to, numNode(uint32(int32(int8(b)))))
				}
			}
			return
		}
	}
	if t.k == kStruct && !it.brace && it.expr.t == t {
		*items = (*items)[1:]
		put(off, t, it.expr)
		return
	}
	rest := items
	if it.brace {
		*items = (*items)[1:]
		rest = &it.list
	}
	if t.k == kArr {
		for i := 0; i < t.n && len(*rest) > 0; i++ {
			if r := &(*rest)[0]; r.at {
				if !it.brace {
					return
				}
				if r.field != "" || r.index < 0 || r.index >= t.n {
					fail("this position is outside the array")
				}
				i = r.index
				r.at = false
				c.fill(t.to, off+i*t.to.size, rest, put)
				r.at = true
				continue
			}
			c.fill(t.to, off+i*t.to.size, rest, put)
		}
		if it.brace && len(*rest) > 0 && (*rest)[0].at { // going back to an earlier position
			again := []initItem{{brace: true, list: *rest, line: it.line}}
			c.fill(t, off, &again, put)
			*rest = nil
		}
	} else {
		for i := 0; i < len(t.fields) && len(*rest) > 0; i++ {
			if r := &(*rest)[0]; r.at {
				if !it.brace {
					return
				}
				for i = 0; i < len(t.fields) && t.fields[i].name != r.field; i++ {
				}
				if i == len(t.fields) {
					fail("there is no member called " + r.field)
				}
				r.at = false
				c.fill(t.fields[i].t, off+t.fields[i].off, rest, put)
				r.at = true
			} else {
				c.fill(t.fields[i].t, off+t.fields[i].off, rest, put)
			}
			if t.union {
				break
			}
		}
		if it.brace && !t.union && len(*rest) > 0 && (*rest)[0].at {
			again := []initItem{{brace: true, list: *rest, line: it.line}}
			c.fill(t, off, &again, put)
			*rest = nil
		}
	}
	if it.brace {
		c.leftover(*rest)
	}
}

// constInto stores a constant in a global variable.
func (c *cc) constInto(s *csym, off int, t *ctype, e *node) {
	if t.k == kStruct {
		panic(ccErr{e.line, "a global variable must start with fixed values"})
	}
	e = c.convert(e, t, "the variable")
	v := e.v
	switch e.op {
	case "num", "fnum":
	case "lea", "str", "fn":
		if e.sym.global || e.sym.k == sFunc {
			if t.size != 4 {
				panic(ccErr{e.line, "an address does not fit here"})
			}
			e.sym.used = true
			s.refs = append(s.refs, dataRef{off, e.sym, e.v})
			break
		}
		fallthrough
	default:
		panic(ccErr{e.line, "a global or static variable must start with a fixed value, not something calculated while the program runs"})
	}
	for i := 0; i < t.size; i++ {
		s.data[off+i] = byte(v >> (8 * i))
	}
}

/* ---- statements ---- */

func (c *cc) block() *node {
	n := &node{op: "block", line: c.line()}
	for !c.accept("}") {
		if c.t().k == tkEOF {
			c.bad("a } is missing at the end")
		}
		if s := c.statement(); s != nil {
			n.list = append(n.list, s)
		}
	}
	return n
}

func (c *cc) localDecl() *node {
	n := &node{op: "block", line: c.line()}
	b, st := c.specs()
	if c.accept(";") {
		return n
	}
	for {
		name, t := c.declarator(b)
		if name == "" {
			c.bad("expected a name before %s", c.t().show())
		}
		if x := c.variable(name, t, st, false); x != nil {
			n.list = append(n.list, x)
		}
		if !c.accept(",") {
			break
		}
	}
	c.want(";")
	return n
}

func (c *cc) condition() *node {
	n := c.expr()
	if n.op == "=" {
		c.warn(n.line, "this is =, which stores a value. Use == to compare")
	}
	return c.test(n)
}

func (c *cc) test(n *node) *node {
	n = c.decay(n)
	if !n.t.scalar() {
		panic(ccErr{n.line, "this cannot be used as a condition"})
	}
	return n
}

func (c *cc) inLoop(f func() *node) *node {
	old := c.loop
	c.loop = min(c.loop*8, 100000)
	c.brk++
	c.cont++
	n := f()
	c.brk--
	c.cont--
	c.loop = old
	return n
}

func (c *cc) statement() *node {
	defer c.deeper()()
	t := c.t()
	n := &node{line: t.line}
	if t.k == tkIdent && c.p+1 < len(c.toks) && c.toks[c.p+1].k == tkPunct && c.toks[c.p+1].s == ":" && !keywords[t.s] {
		if _, dup := c.labels[t.s]; dup {
			c.bad("the label %s is there twice", t.s)
		}
		c.labels[t.s] = t.line
		c.p += 2
		n.op, n.sym = "label", &csym{name: t.s}
		if !c.is("}") {
			n.a = c.statement()
		}
		return n
	}
	if c.typeAhead() {
		return c.localDecl()
	}
	if c.accept(";") {
		return nil
	}
	if c.accept("{") {
		c.push()
		n = c.block()
		c.pop()
		return n
	}
	if t.k != tkIdent || !keywords[t.s] || t.s == "sizeof" {
		e := c.expr()
		c.want(";")
		return e
	}
	c.p++
	n.op = t.s
	switch t.s {
	case "if":
		c.want("(")
		n.a = c.condition()
		c.want(")")
		if c.is(";") {
			c.warn(t.line, "the ; right after this if makes it do nothing")
		}
		n.b = c.statement()
		if c.accept("else") {
			n.c = c.statement()
		}
	case "while":
		c.want("(")
		return c.inLoop(func() *node {
			n.a = c.condition()
			c.want(")")
			n.b = c.statement()
			return n
		})
	case "do":
		return c.inLoop(func() *node {
			n.b = c.statement()
			c.want("while")
			c.want("(")
			n.a = c.condition()
			c.want(")")
			c.want(";")
			return n
		})
	case "for":
		c.want("(")
		c.push()
		defer c.pop()
		outer := &node{op: "block", line: t.line}
		if c.typeAhead() {
			outer.list = append(outer.list, c.localDecl())
		} else if !c.accept(";") {
			outer.list = append(outer.list, c.expr())
			c.want(";")
		}
		outer.list = append(outer.list, c.inLoop(func() *node {
			if !c.is(";") {
				n.a = c.condition()
			}
			c.want(";")
			if !c.is(")") {
				n.c = c.expr()
			}
			c.want(")")
			n.b = c.statement()
			return n
		}))
		return outer
	case "switch":
		c.want("(")
		n.a = c.promote(c.decay(c.expr()))
		if n.a.t.k != kInt {
			c.bad("switch needs a whole number")
		}
		c.want(")")
		old := c.sw
		c.sw = n
		c.brk++
		n.b = c.statement()
		c.brk--
		c.sw = old
	case "case", "default":
		if c.sw == nil {
			c.bad("%s belongs inside a switch", t.s)
		}
		if t.s == "case" {
			n.v = c.constInt("case")
		}
		for _, o := range c.sw.list {
			if o.op == n.op && o.v == n.v {
				c.bad("this %s is there twice", t.s)
			}
		}
		c.sw.list = append(c.sw.list, n)
		c.want(":")
		if !c.is("}") {
			n.a = c.statement()
		}
	case "break", "continue":
		if t.s == "break" && c.brk == 0 || t.s == "continue" && c.cont == 0 {
			panic(ccErr{t.line, t.s + " is not inside a loop"})
		}
		c.want(";")
	case "return":
		if !c.is(";") {
			n.a = c.expr()
			if c.fn.t.to.k == kVoid {
				if n.a.t.k != kVoid {
					panic(ccErr{t.line, "this function is void, so it cannot return a value"})
				}
			} else {
				n.a = c.convert(n.a, c.fn.t.to, "the result")
			}
		} else if c.fn.t.to.k != kVoid && c.fn.name != "main" {
			c.warn(t.line, "return needs a value here")
		}
		c.want(";")
	case "goto":
		l := c.ident()
		n.sym = &csym{name: l}
		c.gotos[l] = t.line
		c.want(";")
	case "else":
		panic(ccErr{t.line, "else without an if. Check the { } before it"})
	default:
		panic(ccErr{t.line, fmt.Sprintf("%s does not belong here", t.s)})
	}
	return n
}

/* ---- expressions ---- */

func numNode(v uint32) *node { return &node{op: "num", t: tyInt, v: v} }
func retype(n *node, t *ctype) *node {
	x := *n
	x.t = t
	return &x
}

func (c *cc) constInt(what string) uint32 {
	n := c.condExpr()
	if n.op != "num" {
		panic(ccErr{n.line, what + " needs a fixed whole number"})
	}
	return n.v
}

func (c *cc) varNode(s *csym) *node {
	s.weight += c.loop
	s.used = true
	return &node{op: "var", t: s.t, sym: s, line: c.line()}
}
func (c *cc) lea(s *csym, off int) *node {
	s.used = true
	if s.k == sVar {
		s.mem = true
	}
	return &node{op: "lea", t: ptrTo(s.t), sym: s, v: uint32(off), line: c.line()}
}

func (c *cc) deref(p *node) *node {
	t := p.t.to
	if t.k == kFunc {
		return retype(p, t)
	}
	if t.k == kVoid || t.k == kStruct && t.n < 0 {
		panic(ccErr{p.line, "this points to something of unknown type"})
	}
	return &node{op: "deref", a: p, t: t, line: p.line}
}

// addrOf is & without the checks.
func (c *cc) addrOf(n *node) *node {
	switch n.op {
	case "var":
		return c.lea(n.sym, 0)
	case "deref":
		return retype(n.a, ptrTo(n.t))
	case "str":
		return retype(n, ptrTo(n.t))
	}
	panic(ccErr{n.line, "this has no address"})
}

func lvalue(n *node) bool { return n.op == "var" || n.op == "deref" }

func (c *cc) decay(n *node) *node {
	if n.t.k == kArr {
		return retype(c.addrOf(n), ptrTo(n.t.to))
	}
	if n.t.k == kFunc {
		return retype(n, ptrTo(n.t))
	}
	return n
}

func (c *cc) promote(n *node) *node {
	if n.t.k == kInt && n.t.size < 4 {
		return c.cast(n, tyInt)
	}
	return n
}

func f32(v uint32) float32 { return math.Float32frombits(v) }

func (c *cc) cast(n *node, t *ctype) *node {
	if t.k == kVoid {
		return &node{op: "cast", a: n, t: t, line: n.line}
	}
	f := n.t
	if f.k == kFloat && t.k == kPtr || f.k == kPtr && t.k == kFloat || !f.scalar() || !t.scalar() {
		panic(ccErr{n.line, fmt.Sprintf("%s cannot become %s", f, t)})
	}
	if n.op == "num" {
		x := retype(n, t)
		if t.k == kFloat {
			x.op = "fnum"
			if f.uns {
				x.v = math.Float32bits(float32(n.v))
			} else {
				x.v = math.Float32bits(float32(int32(n.v)))
			}
		} else {
			x.v = narrow(n.v, t)
		}
		return x
	}
	if n.op == "fnum" && t.k != kFloat {
		x := retype(n, t)
		x.op = "num"
		d := float64(f32(n.v))
		x.v = narrow(uint32(int64(max(-2147483648, min(4294967295, d)))), t)
		return x
	}
	if f.k == kFloat && t.k == kFloat || f.k != kFloat && t.k != kFloat && f.size == 4 && t.size == 4 {
		return retype(n, t)
	}
	if f.k == kInt && t.k == kInt && f.size == t.size && f.uns == t.uns {
		return n
	}
	return &node{op: "cast", a: n, t: t, line: n.line}
}

func narrow(v uint32, t *ctype) uint32 {
	switch {
	case t.size == 1 && t.uns:
		return v & 255
	case t.size == 1:
		return uint32(int32(int8(v)))
	case t.size == 2 && t.uns:
		return v & 65535
	case t.size == 2:
		return uint32(int32(int16(v)))
	}
	return v
}

// convert is the automatic conversion when a value is stored or passed.
func (c *cc) convert(n *node, t *ctype, what string) *node {
	n = c.decay(n)
	line := n.line
	if line == 0 {
		line = c.line()
	}
	if n.t.k == kVoid {
		panic(ccErr{line, "this has no value to use for " + what})
	}
	if t.k == kStruct || n.t.k == kStruct {
		if n.t != t {
			panic(ccErr{line, fmt.Sprintf("%s cannot be used as %s", n.t, t)})
		}
		return n
	}
	if t.k == kPtr && n.t.k == kFloat || t.k == kFloat && n.t.k == kPtr {
		panic(ccErr{line, fmt.Sprintf("%s cannot be used as %s", n.t, t)})
	}
	if t.k == kPtr && n.t.k == kInt && !(n.op == "num" && n.v == 0) {
		c.warn(line, "%s gets a number but should get a pointer", what)
	} else if t.k == kInt && n.t.k == kPtr {
		c.warn(line, "%s gets a pointer but should get a number", what)
	} else if t.k == kPtr && n.t.k == kPtr && t.to.k != kVoid && n.t.to.k != kVoid && !sameType(t.to, n.t.to) && !(t.to.k == kInt && n.t.to.k == kInt && t.to.size == n.t.to.size) {
		c.warn(line, "%s has type %s, but this is %s", what, t, n.t)
	}
	return c.cast(n, t)
}

func (c *cc) usual(a, b *node) (*node, *node, *ctype) {
	a, b = c.promote(a), c.promote(b)
	t := tyInt
	if a.t.k == kFloat || b.t.k == kFloat {
		t = tyFloat
	} else if a.t.uns || b.t.uns {
		t = tyUInt
	}
	return c.cast(a, t), c.cast(b, t), t
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// binary builds an operation, with constants worked out right away.
func (c *cc) binary(op string, a, b *node, line int) *node {
	a, b = c.decay(a), c.decay(b)
	bad := func() {
		panic(ccErr{line, fmt.Sprintf("%s does not work between %s and %s", op, a.t, b.t)})
	}
	if !a.t.scalar() || !b.t.scalar() {
		bad()
	}
	cmp := op == "<" || op == ">" || op == "<=" || op == ">=" || op == "==" || op == "!="
	mk := func(t *ctype) *node { return &node{op: op, a: a, b: b, t: t, uns: a.t.uns, line: line} }
	if a.t.k == kPtr || b.t.k == kPtr {
		switch {
		case cmp:
			if a.t.k == kFloat || b.t.k == kFloat {
				bad()
			}
			a, b = c.cast(a, tyUInt), c.cast(b, tyUInt)
			return mk(tyInt)
		case op == "-" && a.t.k == kPtr && b.t.k == kPtr:
			sz := a.t.to.size
			a, b = c.cast(a, tyInt), c.cast(b, tyInt)
			n := mk(tyInt)
			if sz > 1 {
				return c.binary("/", n, numNode(uint32(sz)), line)
			}
			return n
		case op == "+" && b.t.k == kPtr && a.t.k == kInt:
			a, b = b, a
			fallthrough
		case (op == "+" || op == "-") && a.t.k == kPtr && b.t.k == kInt:
			if a.t.to.k == kStruct && a.t.to.n < 0 {
				panic(ccErr{line, "this points to a struct that is not defined yet"})
			}
			sz := a.t.to.size
			if a.t.to.k == kFunc {
				bad()
			}
			b = c.cast(c.promote(b), tyInt)
			if sz != 1 {
				b = c.binary("*", b, numNode(uint32(sz)), line)
			}
			if op == "-" {
				if b.op == "num" {
					b, op = numNode(-b.v), "+"
				}
			}
			return c.addConst(mk(a.t))
		}
		bad()
	}
	if op == "<<" || op == ">>" {
		a, b = c.promote(a), c.promote(b)
		if a.t.k != kInt || b.t.k != kInt {
			bad()
		}
		if a.op == "num" && b.op == "num" && b.v < 32 {
			v := a.v << b.v
			if op == ">>" {
				if v = a.v >> b.v; !a.t.uns {
					v = uint32(int32(a.v) >> b.v)
				}
			}
			return &node{op: "num", t: a.t, v: v, line: line}
		}
		return mk(a.t)
	}
	var t *ctype
	a, b, t = c.usual(a, b)
	rt := t
	if cmp {
		rt = tyInt
	}
	if t.k == kFloat {
		if op == "%" || op == "&" || op == "|" || op == "^" {
			panic(ccErr{line, op + " only works with whole numbers"})
		}
		if a.op == "fnum" && b.op == "fnum" {
			x, y := f32(a.v), f32(b.v)
			r := float32(0)
			switch op {
			case "+":
				r = x + y
			case "-":
				r = x - y
			case "*":
				r = x * y
			case "/":
				r = x / y
			default:
				k := map[string]bool{"<": x < y, ">": x > y, "<=": x <= y, ">=": x >= y, "==": x == y, "!=": x != y}[op]
				return &node{op: "num", t: tyInt, v: b2u(k), line: line}
			}
			return &node{op: "fnum", t: tyFloat, v: math.Float32bits(r), line: line}
		}
		return mk(rt)
	}
	if b.op == "num" && b.v == 0 && (op == "/" || op == "%") {
		panic(ccErr{line, "division by zero"})
	}
	if a.op == "num" && b.op == "num" {
		x, y := a.v, b.v
		sx, sy := int64(int32(x)), int64(int32(y))
		if t.uns {
			sx, sy = int64(x), int64(y)
		}
		var v uint32
		switch op {
		case "+":
			v = x + y
		case "-":
			v = x - y
		case "*":
			v = x * y
		case "/":
			v = uint32(sx / sy)
		case "%":
			v = uint32(sx % sy)
		case "&":
			v = x & y
		case "|":
			v = x | y
		case "^":
			v = x ^ y
		case "<":
			v = b2u(sx < sy)
		case ">":
			v = b2u(sx > sy)
		case "<=":
			v = b2u(sx <= sy)
		case ">=":
			v = b2u(sx >= sy)
		case "==":
			v = b2u(x == y)
		case "!=":
			v = b2u(x != y)
		}
		return &node{op: "num", t: rt, v: v, line: line}
	}
	if a.op == "num" && (op == "+" || op == "*" || op == "&" || op == "|" || op == "^" || op == "==" || op == "!=") {
		a, b = b, a
	}
	n := mk(rt)
	if op == "-" && b.op == "num" {
		n.op, n.b = "+", &node{op: "num", t: b.t, v: -b.v}
	}
	if op == "*" && b.op == "num" && b.v == 1 {
		return a
	}
	return c.addConst(n)
}

// addConst joins constants: (x + 4) + 8 and &array + 4.
func (c *cc) addConst(n *node) *node {
	if n.op != "+" || n.b.op != "num" {
		return n
	}
	a := n.a
	if a.op == "lea" || a.op == "str" {
		x := retype(a, n.t)
		x.v += n.b.v
		return x
	}
	if a.op == "+" && a.b.op == "num" {
		x := *n
		x.a = a.a
		x.b = &node{op: "num", t: n.b.t, v: a.b.v + n.b.v}
		if x.b.v == 0 {
			return retype(x.a, n.t)
		}
		return &x
	}
	if n.b.v == 0 {
		return retypeSafe(a, n.t)
	}
	return n
}

func retypeSafe(n *node, t *ctype) *node {
	if n.t.size == t.size && n.t.k != kFloat {
		return retype(n, t)
	}
	return n
}

func (c *cc) assign(l, r *node) *node {
	line := l.line
	if !lvalue(l) {
		panic(ccErr{line, "a value cannot be stored in this"})
	}
	if l.t.k == kArr {
		panic(ccErr{line, "a whole array cannot be stored with =. Use strcpy for text or a loop"})
	}
	what := "this"
	if l.op == "var" {
		what = l.sym.name
	}
	return &node{op: "=", a: l, b: c.convert(r, l.t, what), t: l.t, line: line}
}

func cheap(n *node, left int) bool { // no side effects, and quick to work out twice
	if left == 0 {
		return false
	}
	switch n.op {
	case "num", "var", "lea", "str":
		return true
	case "deref":
		return cheap(n.a, left-1)
	case "+":
		return n.b.op == "num" && cheap(n.a, left-1)
	}
	return false
}

func (c *cc) modify(op string, l, r *node, line int) *node { // l op= r
	if !lvalue(l) || !l.t.scalar() {
		panic(ccErr{line, op + "= needs a variable on its left"})
	}
	if l.op == "var" || cheap(l.a, 3) {
		if l.op == "var" {
			l.sym.weight += c.loop
		}
		x := c.assign(l, c.binary(op, l, r, line))
		x.line = line
		return x
	}
	tmp := &node{op: "tmp", t: l.t, line: line}
	return &node{op: "op=", a: l, b: c.convert(c.binary(op, tmp, r, line), l.t, "this"), c: tmp, t: l.t, line: line}
}

func (c *cc) expr() *node {
	n := c.assignExpr()
	for c.is(",") {
		l := c.line()
		c.p++
		b := c.decay(c.assignExpr())
		n = &node{op: ",", a: n, b: b, t: b.t, line: l}
	}
	return n
}

func (c *cc) assignExpr() *node {
	defer c.deeper()()
	l := c.condExpr()
	t := c.t()
	if t.k != tkPunct {
		return l
	}
	switch t.s {
	case "=":
		c.p++
		if l.line == 0 || l.line > t.line {
			l.line = t.line
		}
		x := c.assign(l, c.assignExpr())
		x.line = t.line
		return x
	case "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=":
		c.p++
		return c.modify(t.s[:len(t.s)-1], l, c.assignExpr(), t.line)
	}
	return l
}

func (c *cc) condExpr() *node {
	n := c.orExpr(0)
	if !c.is("?") {
		return n
	}
	line := c.line()
	c.p++
	n = c.test(n)
	a := c.decay(c.expr())
	c.want(":")
	b := c.decay(c.condExpr())
	var t *ctype
	switch {
	case a.t.k == kVoid || b.t.k == kVoid:
		t = tyVoid
	case a.t.k == kStruct || b.t.k == kStruct:
		c.bad("? : cannot choose between whole structs")
	case a.t.k == kPtr:
		t = a.t
		b = c.convert(b, t, "the last part of ? :")
	case b.t.k == kPtr:
		t = b.t
		a = c.convert(a, t, "the middle part of ? :")
	default:
		a, b, t = c.usual(a, b)
	}
	if n.op == "num" && a.op == "num" && b.op == "num" {
		if n.v != 0 {
			return a
		}
		return b
	}
	return &node{op: "?", c: n, a: a, b: b, t: t, line: line}
}

var levels = [][]string{{"||"}, {"&&"}, {"|"}, {"^"}, {"&"}, {"==", "!="}, {"<", ">", "<=", ">="}, {"<<", ">>"}, {"+", "-"}, {"*", "/", "%"}}

func (c *cc) orExpr(lv int) *node {
	if lv == len(levels) {
		return c.unary()
	}
	n := c.orExpr(lv + 1)
next:
	for t := c.t(); t.k == tkPunct; t = c.t() {
		for _, op := range levels[lv] {
			if t.s != op {
				continue
			}
			c.p++
			r := c.orExpr(lv + 1)
			if lv < 2 {
				n, r = c.test(n), c.test(r)
				if n.op == "num" && r.op == "num" {
					v := n.v != 0 && r.v != 0
					if lv == 0 {
						v = n.v != 0 || r.v != 0
					}
					n = &node{op: "num", t: tyInt, v: b2u(v), line: t.line}
				} else {
					n = &node{op: op, a: n, b: r, t: tyInt, line: t.line}
				}
			} else {
				n = c.binary(op, n, r, t.line)
			}
			continue next
		}
		break
	}
	return n
}

func (c *cc) unary() *node {
	defer c.deeper()()
	t := c.t()
	if t.k == tkIdent && t.s == "sizeof" {
		c.p++
		var ty *ctype
		if c.is("(") && c.typeAt(c.p+1) {
			c.p++
			ty = c.typeName()
			c.want(")")
		} else {
			ty = c.unary().t
		}
		if ty.k == kFunc || ty.k == kStruct && ty.n < 0 {
			c.bad("this has no size")
		}
		return &node{op: "num", t: tyUInt, v: uint32(ty.size), line: t.line}
	}
	if t.k == tkPunct {
		switch t.s {
		case "(":
			if c.typeAt(c.p + 1) {
				c.p++
				ty := c.typeName()
				c.want(")")
				if c.is("{") {
					c.bad("a { } value after a type is not supported. Use a variable")
				}
				n := c.decay(c.unary())
				if n.line == 0 {
					n.line = t.line
				}
				return c.cast(n, ty)
			}
		case "++", "--":
			c.p++
			return c.modify(t.s[:1], c.unary(), numNode(1), t.line)
		case "+", "-", "~":
			c.p++
			n := c.promote(c.decay(c.unary()))
			if n.t.k != kInt && !(n.t.k == kFloat && t.s != "~") {
				c.bad("%s does not work with %s", t.s, n.t)
			}
			switch {
			case t.s == "+":
				return n
			case n.op == "num" && t.s == "-":
				return &node{op: "num", t: n.t, v: -n.v, line: t.line}
			case n.op == "num":
				return &node{op: "num", t: n.t, v: ^n.v, line: t.line}
			case n.op == "fnum":
				return &node{op: "fnum", t: n.t, v: n.v ^ 1<<31, line: t.line}
			}
			op := map[string]string{"-": "neg", "~": "~"}[t.s]
			return &node{op: op, a: n, t: n.t, line: t.line}
		case "!":
			c.p++
			n := c.test(c.unary())
			if n.op == "num" {
				return &node{op: "num", t: tyInt, v: b2u(n.v == 0), line: t.line}
			}
			return &node{op: "!", a: n, t: tyInt, line: t.line}
		case "*":
			c.p++
			n := c.decay(c.unary())
			if n.t.k != kPtr {
				c.bad("* needs a pointer, but this is %s", n.t)
			}
			return c.deref(n)
		case "&":
			c.p++
			n := c.unary()
			if n.t.k == kFunc {
				return c.decay(n)
			}
			if !lvalue(n) && n.op != "str" {
				c.bad("& needs a variable")
			}
			return c.addrOf(n)
		}
	}
	return c.postfix(c.primary())
}

func (c *cc) postfix(n *node) *node {
	for {
		t := c.t()
		if t.k != tkPunct {
			return n
		}
		switch t.s {
		case "[":
			c.p++
			i := c.expr()
			c.want("]")
			a, b := c.decay(n), c.decay(i)
			if a.t.k != kPtr && b.t.k != kPtr {
				c.bad("[ ] needs an array, but this is %s", n.t)
			}
			if n.t.k == kArr && i.op == "num" && (int32(i.v) < 0 || int(i.v) >= n.t.n) && n.t.n > 0 {
				c.warn(t.line, "position %d is outside this array, which goes from 0 to %d", int32(i.v), n.t.n-1)
			}
			p := c.binary("+", a, b, t.line)
			p.line = t.line
			n = c.deref(p)
		case ".", "->":
			c.p++
			name := c.ident()
			var base *node
			st := n.t
			if t.s == "->" {
				base = c.decay(n)
				if base.t.k != kPtr {
					c.bad("-> needs a pointer to a struct. Use . here")
				}
				st = base.t.to
			} else if n.t.k == kPtr && n.t.to.k == kStruct {
				c.bad("this is a pointer. Use -> instead of .")
			}
			if st.k != kStruct {
				c.bad("%s is not a struct", st)
			}
			if base == nil {
				base = c.addrOf(n)
			}
			ok := false
			for _, f := range st.fields {
				if f.name == name {
					p := c.addConst(&node{op: "+", a: base, b: numNode(uint32(f.off)), t: ptrTo(f.t), line: t.line})
					n = c.deref(retype(p, ptrTo(f.t)))
					n.line = t.line
					ok = true
					break
				}
			}
			if !ok {
				if st.n < 0 {
					c.bad("struct %s is not defined yet", st.tag)
				}
				c.bad("struct %s has no member called %s", st.tag, name)
			}
		case "++", "--":
			c.p++
			if !lvalue(n) || !n.t.scalar() {
				c.bad("%s needs a variable", t.s)
			}
			d := uint32(1)
			if n.t.k == kPtr {
				d = uint32(n.t.to.size)
			}
			if n.t.k == kFloat {
				op, back := t.s[:1], map[string]string{"++": "-", "--": "+"}[t.s]
				n = c.binary(back, c.modify(op, n, numNode(1), t.line), numNode(1), t.line)
				break
			}
			if t.s == "--" {
				d = -d
			}
			if n.op == "var" {
				n.sym.weight += c.loop
			}
			n = &node{op: "post", a: n, v: d, t: n.t, line: t.line}
		case "(":
			c.p++
			n = c.call(n, t.line)
		default:
			return n
		}
	}
}

func (c *cc) call(f *node, line int) *node {
	ft := f.t
	if ft.k == kPtr && ft.to.k == kFunc {
		ft = ft.to
	}
	if ft.k != kFunc {
		panic(ccErr{line, "this is not a function"})
	}
	name := "this function"
	if f.op == "fn" {
		name = f.sym.name
	}
	if f.op != "fn" {
		f = retype(f, ptrTo(ft))
	}
	n := &node{op: "call", a: f, t: ft.to, line: line}
	for !c.accept(")") {
		a := c.decay(c.assignExpr())
		if i := len(n.list); i < len(ft.params) {
			a = c.convert(a, ft.params[i], fmt.Sprintf("value %d of %s", i+1, name))
		} else if !ft.variadic {
			panic(ccErr{line, fmt.Sprintf("%s takes %d value(s), but there are more here", name, len(ft.params))})
		} else {
			if !a.t.scalar() {
				panic(ccErr{line, fmt.Sprintf("%s cannot be given to %s", a.t, name)})
			}
			a = c.promote(a)
		}
		n.list = append(n.list, a)
		if !c.accept(",") && !c.is(")") {
			c.want(")")
		}
	}
	if len(n.list) < len(ft.params) {
		panic(ccErr{line, fmt.Sprintf("%s needs %d value(s), but there are only %d here", name, len(ft.params), len(n.list))})
	}
	if f.op == "fn" && f.sym.lib && ft.variadic {
		c.checkFormat(n)
	}
	return n
}

func (c *cc) checkFormat(n *node) { // printf and its family: do the values fit the text?
	at := map[string]int{"printf": 0, "sprintf": 1, "fprintf": 1, "textf": 3}[n.a.sym.name]
	if at >= len(n.list) || n.list[at].op != "str" {
		return
	}
	s := string(n.list[at].sym.data)
	k := at + 1
	for i := 0; i < len(s)-1; i++ {
		if s[i] != '%' {
			continue
		}
		for i++; i < len(s)-1 && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == '-' || s[i] == '+' || s[i] == ' ' || s[i] == '#' || s[i] == 'l' || s[i] == 'h' || s[i] == 'z' || s[i] == '*'); i++ {
			if s[i] == '*' {
				k++
			}
		}
		if i >= len(s)-1 {
			break
		}
		ch := s[i]
		if ch == '%' {
			continue
		}
		if k >= len(n.list) {
			c.warn(n.line, "%%%c has no value to print", ch)
			return
		}
		t := n.list[k].t
		if fl := ch == 'f' || ch == 'g' || ch == 'e'; fl != (t.k == kFloat) || ch == 's' && t.k != kPtr {
			c.warn(n.line, "%%%c does not fit the value, which is %s", ch, t)
		}
		k++
	}
	if k < len(n.list) {
		c.warn(n.line, "there are more values than %% places in the text")
	}
}

func (c *cc) libCall(name string, args ...*node) *node {
	s := c.scopes[0][name]
	if s == nil || !s.lib {
		s = &csym{k: sFunc, name: name, lib: true, t: &ctype{k: kFunc, size: 1, align: 4, to: tyInt}}
	}
	return &node{op: "call", a: &node{op: "fn", sym: s, t: s.t}, list: args, t: tyInt, line: c.line()}
}

func (c *cc) primary() *node {
	t := c.t()
	switch t.k {
	case tkNum:
		c.p++
		ty := tyInt
		if t.uns {
			ty = tyUInt
		}
		return &node{op: "num", t: ty, v: t.v, line: t.line}
	case tkFloat:
		c.p++
		return &node{op: "fnum", t: tyFloat, v: t.v, line: t.line}
	case tkStr:
		c.p++
		s := t.s
		for c.t().k == tkStr {
			s += c.t().s
			c.p++
		}
		y := c.strs[s]
		if y == nil {
			y = &csym{k: sVar, name: "text", global: true, def: true, data: append([]byte(s), 0), t: arrOf(tyChar, len(s)+1)}
			c.strs[s] = y
			c.globals = append(c.globals, y)
		}
		return &node{op: "str", t: y.t, sym: y, line: t.line}
	case tkIdent:
		if keywords[t.s] {
			break
		}
		c.p++
		s := c.find(t.s)
		if s == nil {
			if c.is("(") {
				panic(ccErr{t.line, fmt.Sprintf("there is no function called %s%s", t.s, c.similar(t.s))})
			}
			panic(ccErr{t.line, fmt.Sprintf("%s is not defined%s", t.s, c.similar(t.s))})
		}
		switch s.k {
		case sConst:
			return &node{op: "num", t: tyInt, v: s.val, line: t.line}
		case sType:
			panic(ccErr{t.line, t.s + " is a type, not a value"})
		case sFunc:
			s.used = true
			return &node{op: "fn", t: s.t, sym: s, line: t.line}
		}
		n := c.varNode(s)
		n.line = t.line
		return n
	case tkPunct:
		if t.s == "(" {
			c.p++
			n := c.expr()
			c.want(")")
			if n.op == "=" { // extra parentheses say it is on purpose
				x := *n
				x.op = "="
				return &node{op: ",", a: numNode(0), b: &x, t: x.t, line: x.line}
			}
			return n
		}
	}
	c.bad("expected a value before %s", t.show())
	return nil
}

func (c *cc) similar(n string) string {
	var near []string
	lower := func(s string) string {
		b := []byte(s)
		for i := range b {
			if b[i] >= 'A' && b[i] <= 'Z' {
				b[i] += 32
			}
		}
		return string(b)
	}
	for _, m := range c.scopes {
		for k := range m {
			a, b := lower(k), lower(n)
			if a == b || len(n) > 3 && (len(a) == len(b) && differ(a, b) == 1 || len(a) == len(b)+1 && dropped(a, b) || len(b) == len(a)+1 && dropped(b, a)) {
				near = append(near, k)
			}
		}
	}
	if len(near) == 0 {
		return ""
	}
	sort.Strings(near)
	return ". Did you mean " + near[0] + "?"
}
func differ(a, b string) (n int) {
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return
}
func dropped(long, short string) bool {
	for i := range long {
		if long[:i]+long[i+1:] == short {
			return true
		}
	}
	return false
}
