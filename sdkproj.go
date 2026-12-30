package main

// Projects for the Ndless SDK: folders with a Makefile. This file reads Makefiles; makerun.go follows their rules.

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type makeRule struct {
	targets, needs, order []string
	static                string // the pattern of "a.o b.o: %.o: %.c"
	pattern               bool   // the target has a %
	lines                 []string
	again                 bool // written with ::
}

type makefile struct {
	dir      string
	vars     map[string]string
	now      map[string]bool // := variables are already expanded
	cmd      map[string]bool // given on the command line: the file does not change them
	pass     map[string]bool // exported to other Makefiles
	passAll  bool
	own      map[string][][3]string // variables that only count for a target
	rules    []*makeRule
	paths    [][2]string // vpath: pattern, folder
	files    []string    // of the project, relative with /
	found    bool
	first    string
	notes    []string
	included int

	// while reading
	skip, taken []bool
	rule        *makeRule
	define      string
	body        []string
}

const maxProject = 4000

// projectFiles lists a folder and what is below it, without hidden and build folders.
func projectFiles(dir string) (out []string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		r, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") || strings.Count(r, string(filepath.Separator)) > 8 {
				return fs.SkipDir
			}
			return nil
		}
		if len(out) >= maxProject {
			return fs.SkipAll
		}
		if d.Type().IsRegular() {
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	sort.Strings(out)
	return
}

func readMakefile(dir string) *makefile { return readMake(dir, "", nil) }

// readMake reads a folder's Makefile, or the named one. set holds variables from the command line.
func readMake(dir, name string, set map[string]string) *makefile {
	return readMakeWith(dir, name, set, nil)
}

func readMakeWith(dir, name string, set map[string]string, before func(*makefile)) *makefile {
	m := &makefile{dir: dir, vars: map[string]string{"MAKE": "make", "RM": "rm -f", "AR": "ar", "CURDIR": filepath.ToSlash(dir), "SHELL": "/bin/sh"},
		now: map[string]bool{}, cmd: map[string]bool{}, pass: map[string]bool{}, own: map[string][][3]string{}, files: projectFiles(dir)}
	for k, v := range set {
		m.vars[k], m.now[k], m.cmd[k] = v, true, true
	}
	if before != nil {
		before(m)
	}
	names := []string{"GNUmakefile", "makefile", "Makefile"}
	if name != "" {
		names = []string{name}
	}
	for _, n := range names {
		if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n))); err == nil && len(b) <= 1<<20 {
			m.found = true
			m.parse(string(b))
			break
		}
	}
	return m
}

var joinRe = regexp.MustCompile(`[ \t]*\\\n[ \t]*`)

func (m *makefile) off() bool {
	for _, s := range m.skip {
		if s {
			return true
		}
	}
	return false
}

func (m *makefile) note(s string) {
	if !has(m.notes, s) && len(m.notes) < 30 {
		m.notes = append(m.notes, s)
	}
}

func (m *makefile) assign(k, op, v string) {
	if m.cmd[k] {
		return
	}
	switch op {
	case ":=", "::=":
		m.vars[k], m.now[k] = m.expand(v, nil), true
	case "?=":
		if _, ok := m.vars[k]; !ok {
			m.vars[k] = v
		}
	case "+=":
		if m.now[k] {
			v = m.expand(v, nil)
		}
		m.vars[k] = strings.TrimSpace(m.vars[k] + " " + v)
	case "!=":
		m.vars[k], m.now[k] = m.shell(m.expand(v, nil)), true
	default:
		m.vars[k], m.now[k] = v, false
	}
}

func (m *makefile) parse(text string) {
	text = joinRe.ReplaceAllString(strings.ReplaceAll(text, "\r", ""), " ")
	for _, l := range strings.Split(text, "\n") {
		m.line(l)
	}
}

// cutRule finds the : of a rule, outside of $( ).
func cutRule(l string) int {
	depth := 0
	for i := 0; i < len(l); i++ {
		switch l[i] {
		case '(', '{':
			depth++
		case ')', '}':
			depth--
		case ':':
			if depth <= 0 && !(i == 1 && i+1 < len(l) && (l[2] == '\\' || l[2] == '/')) {
				return i
			}
		}
	}
	return -1
}

func (m *makefile) line(l string) {
	if m.define != "" {
		if t := strings.TrimSpace(l); t == "endef" {
			if !m.off() {
				m.assign(m.define, "=", strings.Join(m.body, "\n"))
			}
			m.define, m.body = "", nil
		} else {
			m.body = append(m.body, l)
		}
		return
	}
	if strings.HasPrefix(l, "\t") && m.rule != nil {
		if !m.off() {
			m.rule.lines = append(m.rule.lines, strings.TrimSpace(l))
		}
		return
	}
	for i := 0; i < len(l); i++ {
		if l[i] == '#' && (i == 0 || l[i-1] != '\\') {
			l = l[:i]
		}
	}
	l = strings.TrimSpace(strings.ReplaceAll(l, "\\#", "#"))
	if l == "" {
		return
	}
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case word == "ifeq" || word == "ifneq" || strings.HasPrefix(word, "ifeq(") || strings.HasPrefix(word, "ifneq("):
		m.branch(m.same(l))
		return
	case word == "ifdef" || word == "ifndef":
		m.branch((m.expand(m.vars[m.expand(rest, nil)], nil) != "") == (word == "ifdef"))
		return
	case word == "else" && len(m.skip) > 0:
		n := len(m.skip) - 1
		if m.skip[n] = m.taken[n]; !m.skip[n] && rest != "" { // else ifeq (...)
			yes := true
			if w, v, _ := strings.Cut(rest, " "); w == "ifdef" || w == "ifndef" {
				yes = (m.expand(m.vars[strings.TrimSpace(v)], nil) != "") == (w == "ifdef")
			} else {
				yes = m.same(rest)
			}
			m.skip[n], m.taken[n] = !yes, yes
		}
		return
	case word == "endif" && len(m.skip) > 0:
		m.skip, m.taken = m.skip[:len(m.skip)-1], m.taken[:len(m.taken)-1]
		return
	case word == "define":
		m.define = strings.TrimSpace(strings.TrimRight(rest, "=: "))
		if m.define == "" {
			m.define = "?"
		}
		return
	}
	if m.off() {
		return
	}
	switch word {
	case "include", "-include", "sinclude":
		m.rule = nil
		for _, f := range strings.Fields(m.expand(rest, nil)) {
			for _, g := range m.glob(f) {
				if m.included++; m.included < 200 {
					if b, err := os.ReadFile(m.abs(g)); err == nil && len(b) <= 1<<20 && path.Ext(g) != ".d" {
						m.parse(string(b))
					}
				}
			}
			if word == "include" && len(m.glob(f)) == 0 && path.Ext(f) != ".d" {
				m.note("The Makefile includes " + f + ", which is not there.")
			}
		}
		return
	case "export":
		if rest == "" {
			m.passAll = true
			return
		}
		if !assignRe.MatchString(rest) {
			for _, k := range strings.Fields(rest) {
				m.pass[k] = true
			}
			return
		}
		m.pass[assignRe.FindStringSubmatch(rest)[1]] = true
		l = rest
	case "override", "private":
		l = rest
	case "unexport", "undefine":
		return
	case "vpath":
		if f := strings.Fields(m.expand(rest, nil)); len(f) > 1 {
			for _, d := range strings.FieldsFunc(strings.Join(f[1:], ":"), func(r rune) bool { return r == ':' || r == ';' }) {
				m.paths = append(m.paths, [2]string{f[0], d})
			}
		}
		return
	}
	if g := assignRe.FindStringSubmatch(l); g != nil {
		m.rule = nil
		m.assign(g[1], g[2], strings.TrimSpace(g[3]))
		return
	}
	i := cutRule(l)
	if i <= 0 { // $(eval ...), $(info ...) and so on
		if t := strings.TrimSpace(m.expand(l, nil)); t != "" && t != l && strings.ContainsAny(t, ":=") {
			m.parse(t)
		}
		return
	}
	r := &makeRule{targets: strings.Fields(m.expand(l[:i], nil))}
	needs := l[i+1:]
	if strings.HasPrefix(needs, ":") && !strings.HasPrefix(needs, ":=") {
		needs, r.again = needs[1:], true
	}
	needs = strings.TrimSpace(needs)
	if g := assignRe.FindStringSubmatch(needs); g != nil {
		for _, t := range r.targets {
			m.own[path.Clean(t)] = append(m.own[path.Clean(t)], [3]string{g[1], g[2], strings.TrimSpace(g[3])})
		}
		return
	}
	if a, b, ok := strings.Cut(needs, ";"); ok {
		needs, r.lines = a, []string{strings.TrimSpace(b)}
	}
	needs = m.expand(needs, nil)
	if i := strings.IndexByte(needs, ':'); i > 0 && strings.Contains(needs[:i], "%") {
		r.static, needs = strings.TrimSpace(needs[:i]), needs[i+1:]
	}
	a, b, _ := strings.Cut(needs, "|")
	r.needs, r.order = strings.Fields(a), strings.Fields(b)
	if len(r.targets) == 1 && len(r.needs) == 0 { // .c.o: is an old way to write %.o: %.c
		if g := suffixRe.FindStringSubmatch(r.targets[0]); g != nil {
			r.targets, r.needs = []string{"%" + g[2]}, []string{"%" + g[1]}
		}
	}
	for _, t := range r.targets {
		if r.static == "" && strings.Contains(t, "%") {
			r.pattern = true
		} else if m.first == "" && !strings.HasPrefix(t, ".") {
			m.first = t
		}
	}
	m.rules = append(m.rules, r)
	m.rule = r
}

var suffixRe = regexp.MustCompile(`^(\.[A-Za-z]+)(\.o)$`)

func (m *makefile) branch(yes bool) { m.skip, m.taken = append(m.skip, !yes), append(m.taken, yes) }

// same answers an ifeq or ifneq line.
func (m *makefile) same(l string) bool {
	word, rest, _ := strings.Cut(l, " ")
	if i := strings.IndexByte(l, '('); i >= 0 && strings.HasPrefix(l, "if") && !strings.ContainsAny(l[:i], "\"'") {
		word, rest = strings.TrimSpace(l[:i]), l[i:]
	}
	rest = strings.TrimSpace(rest)
	x, y := "", ""
	if strings.HasPrefix(rest, "(") {
		p := splitArgs(strings.TrimSuffix(rest[1:], ")"), 2)
		if x = m.expand(p[0], nil); len(p) > 1 {
			y = m.expand(p[1], nil)
		}
	} else if g := twoRe.FindStringSubmatch(rest); g != nil {
		x, y = m.expand(g[1]+g[2], nil), m.expand(g[3]+g[4], nil)
	}
	return (strings.TrimSpace(x) == strings.TrimSpace(y)) == (word == "ifeq")
}

var twoRe = regexp.MustCompile(`^(?:"([^"]*)"|'([^']*)')[ \t]*(?:"([^"]*)"|'([^']*)')`)

var assignRe = regexp.MustCompile(`^([A-Za-z0-9_.-]+)[ \t]*(::=|:=|\?=|\+=|!=|=)(.*)$`)

func (m *makefile) abs(f string) string {
	f = filepath.FromSlash(f)
	if filepath.IsAbs(f) {
		return filepath.Clean(f)
	}
	return filepath.Join(m.dir, f)
}

// splitArgs cuts a function's arguments at commas that are not inside of $( ).
func splitArgs(s string, n int) (out []string) {
	depth, at := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '{':
			depth++
		case ')', '}':
			depth--
		case ',':
			if depth == 0 && len(out) < n-1 {
				out = append(out, s[at:i])
				at = i + 1
			}
		}
	}
	return append(out, s[at:])
}

func (m *makefile) expand(s string, auto map[string]string) string { return m.expandDeep(s, auto, 0) }

func (m *makefile) expandDeep(s string, auto map[string]string, deep int) string {
	if deep > 20 {
		return ""
	}
	var o strings.Builder
	for i := 0; i < len(s) && o.Len() < 1<<18; i++ {
		if s[i] != '$' || i+1 >= len(s) {
			o.WriteByte(s[i])
			continue
		}
		i++
		c := s[i]
		if c == '$' {
			o.WriteByte('$')
			continue
		}
		if c != '(' && c != '{' {
			if v, ok := auto[string(c)]; ok {
				o.WriteString(v)
			} else {
				o.WriteString(m.expandDeep(m.vars[string(c)], auto, deep+1))
			}
			continue
		}
		end, depth := i, 0
		for ; end < len(s); end++ {
			if s[end] == c {
				depth++
			} else if s[end] == map[byte]byte{'(': ')', '{': '}'}[c] {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if end >= len(s) {
			return o.String()
		}
		o.WriteString(m.call(s[i+1:end], auto, deep+1))
		i = end
	}
	return o.String()
}

func eachWord(s string, f func(string) string) string {
	var out []string
	for _, w := range strings.Fields(s) {
		if w = f(w); w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

func patsubst(from, to, w string) string {
	a, b, ok := strings.Cut(from, "%")
	if !ok {
		if w == from {
			return to
		}
		return w
	}
	if len(w) >= len(a)+len(b) && strings.HasPrefix(w, a) && strings.HasSuffix(w, b) {
		return strings.Replace(to, "%", w[len(a):len(w)-len(b)], 1)
	}
	return w
}

func (m *makefile) call(s string, auto map[string]string, deep int) string {
	x := func(t string) string { return m.expandDeep(t, auto, deep) }
	name, rest, ok := strings.Cut(strings.Replace(s, "\t", " ", 1), " ")
	if ok {
		arg := func(n int) []string {
			p := splitArgs(strings.TrimLeft(rest, " "), n)
			for len(p) < n {
				p = append(p, "")
			}
			for i := range p {
				p[i] = x(p[i])
			}
			return p
		}
		switch name {
		case "patsubst":
			p := arg(3)
			return eachWord(p[2], func(w string) string { return patsubst(strings.TrimSpace(p[0]), strings.TrimSpace(p[1]), w) })
		case "subst":
			p := arg(3)
			if p[0] == "" {
				return p[2]
			}
			return strings.ReplaceAll(p[2], p[0], p[1])
		case "wildcard":
			return eachWord(arg(1)[0], func(w string) string { return strings.Join(m.glob(w), " ") })
		case "shell":
			return m.shell(arg(1)[0])
		case "addprefix":
			p := arg(2)
			return eachWord(p[1], func(w string) string { return p[0] + w })
		case "addsuffix":
			p := arg(2)
			return eachWord(p[1], func(w string) string { return w + p[0] })
		case "notdir":
			return eachWord(arg(1)[0], func(w string) string { return path.Base(w) })
		case "dir":
			return eachWord(arg(1)[0], func(w string) string { return path.Dir(w) + "/" })
		case "basename":
			return eachWord(arg(1)[0], func(w string) string { return strings.TrimSuffix(w, path.Ext(w)) })
		case "strip", "sort", "abspath", "realpath":
			return eachWord(arg(1)[0], func(w string) string { return w })
		case "filter", "filter-out":
			p := arg(2)
			return eachWord(p[1], func(w string) string {
				hit := false
				for _, q := range strings.Fields(p[0]) {
					hit = hit || w == q || strings.Contains(q, "%") && patsubst(q, "\x00", w) != w
				}
				if hit == (name == "filter") {
					return w
				}
				return ""
			})
		case "if":
			if p := arg(3); strings.TrimSpace(p[0]) != "" {
				return p[1]
			} else {
				return p[2]
			}
		case "foreach":
			p := splitArgs(strings.TrimLeft(rest, " "), 3)
			if len(p) < 3 {
				return ""
			}
			v := strings.TrimSpace(x(p[0]))
			old, had := m.vars[v]
			var out []string
			for _, w := range strings.Fields(x(p[1])) {
				m.vars[v] = w
				out = append(out, x(p[2]))
			}
			if m.vars[v] = old; !had {
				delete(m.vars, v)
			}
			return strings.Join(out, " ")
		case "word", "wordlist":
			p := splitArgs(strings.TrimLeft(rest, " "), map[string]int{"word": 2, "wordlist": 3}[name])
			w := strings.Fields(x(p[len(p)-1]))
			a, _ := strconv.Atoi(strings.TrimSpace(x(p[0])))
			b := a
			if len(p) > 2 {
				b, _ = strconv.Atoi(strings.TrimSpace(x(p[1])))
			}
			if a < 1 || a > len(w) || b < a {
				return ""
			}
			return strings.Join(w[a-1:min(b, len(w))], " ")
		case "words":
			return strconv.Itoa(len(strings.Fields(arg(1)[0])))
		case "firstword", "lastword":
			w := strings.Fields(arg(1)[0])
			if len(w) == 0 {
				return ""
			} else if name == "firstword" {
				return w[0]
			}
			return w[len(w)-1]
		case "suffix":
			return eachWord(arg(1)[0], func(w string) string { return path.Ext(w) })
		case "findstring":
			if p := arg(2); strings.Contains(p[1], p[0]) {
				return p[0]
			}
			return ""
		case "join":
			p := arg(2)
			a, b := strings.Fields(p[0]), strings.Fields(p[1])
			for i := range b {
				if i < len(a) {
					a[i] += b[i]
				} else {
					a = append(a, b[i])
				}
			}
			return strings.Join(a, " ")
		case "or", "and":
			v := ""
			for _, p := range splitArgs(rest, 50) {
				if v = strings.TrimSpace(x(p)); (v != "") == (name == "or") {
					break
				}
			}
			return v
		case "value":
			return m.vars[strings.TrimSpace(x(rest))]
		case "origin", "flavor":
			if _, ok := m.vars[strings.TrimSpace(x(rest))]; ok {
				return map[string]string{"origin": "file", "flavor": "recursive"}[name]
			}
			return "undefined"
		case "call":
			p := splitArgs(strings.TrimLeft(rest, " "), 50)
			sub := map[string]string{}
			for i := range p {
				sub[strconv.Itoa(i)] = x(p[i])
				if i == 0 {
					sub["0"] = strings.TrimSpace(sub["0"])
				}
			}
			return m.expandDeep(m.vars[sub["0"]], sub, deep)
		case "eval":
			if m.included++; m.included < 2000 {
				keep := m.rule
				m.parse(x(rest))
				m.rule = keep
			}
			return ""
		case "error":
			m.note("The Makefile says: " + strings.TrimSpace(x(rest)))
			return ""
		case "info", "warning":
			return ""
		}
	}
	if v, sub, ok := strings.Cut(s, ":"); ok { // $(SRC:.c=.o)
		if a, b, ok := strings.Cut(sub, "="); ok {
			if !strings.Contains(a, "%") {
				a, b = "%"+a, "%"+b
			}
			val, isAuto := auto[strings.TrimSpace(v)]
			if !isAuto {
				val = x(m.vars[strings.TrimSpace(x(v))])
			}
			return eachWord(val, func(w string) string { return patsubst(x(a), x(b), w) })
		}
	}
	if v, ok := auto[s]; ok {
		return v
	}
	if len(s) == 2 && (s[1] == 'D' || s[1] == 'F') { // $(@D) and $(@F)
		if v, ok := auto[s[:1]]; ok {
			return eachWord(v, func(w string) string {
				if s[1] == 'D' {
					return path.Dir(w)
				}
				return path.Base(w)
			})
		}
	}
	return x(m.vars[x(s)])
}

func (m *makefile) glob(p string) (out []string) {
	if !strings.ContainsAny(p, "*?[") {
		if _, err := os.Stat(m.abs(p)); err == nil {
			return []string{p}
		}
		return nil
	}
	l, _ := filepath.Glob(m.abs(p))
	for _, f := range l {
		if filepath.IsAbs(filepath.FromSlash(p)) {
			out = append(out, filepath.ToSlash(f))
		} else if r, err := filepath.Rel(m.dir, f); err == nil {
			r = filepath.ToSlash(r)
			if strings.HasPrefix(p, "./") {
				r = "./" + r
			}
			out = append(out, r)
		}
		if len(out) > maxProject {
			break
		}
	}
	return
}

// shell answers the few commands that Makefiles ask for a list or a name. Nothing is run.
func (m *makefile) shell(s string) string {
	s = strings.NewReplacer("2>/dev/null", "", "2>&1", "", "(", " ", ")", " ").Replace(s)
	parts := strings.Split(s, "|")
	out := m.shellOne(parts[0])
	for _, p := range parts[1:] {
		f := strings.Fields(p)
		if len(f) == 0 {
			continue
		}
		w := strings.Fields(out)
		switch {
		case f[0] == "sort":
			sort.Strings(w)
			out = strings.Join(w, " ")
		case f[0] == "head" && len(w) > 0 && len(f) > 1 && strings.HasSuffix(f[1], "1"):
			out = w[0]
		case f[0] == "grep" && len(f) == 3 && f[1] == "-v":
			pat := strings.Trim(f[2], `'"`)
			out = eachWord(out, func(w string) string {
				if strings.Contains(w, strings.ReplaceAll(pat, `\.`, ".")) {
					return ""
				}
				return w
			})
		}
	}
	return out
}

func (m *makefile) shellOne(s string) string {
	f := words(s)
	if len(f) == 0 {
		return ""
	}
	switch f[0] {
	case "find":
		i := 1
		var dirs []string
		for ; i < len(f) && !strings.HasPrefix(f[i], "-") && f[i] != "!"; i++ {
			dirs = append(dirs, f[i])
		}
		if dirs == nil {
			dirs = []string{"."}
		}
		not, deep := false, 99
		var pats, nots []string
		for ; i < len(f); i++ {
			switch {
			case f[i] == "-not" || f[i] == "!":
				not = true
			case f[i] == "-maxdepth" && i+1 < len(f):
				i++
				deep, _ = strconv.Atoi(f[i])
			case (f[i] == "-name" || f[i] == "-iname" || f[i] == "-path" || f[i] == "-wholename") && i+1 < len(f):
				i++
				if not {
					nots = append(nots, f[i])
				} else {
					pats = append(pats, f[i])
				}
				not = false
			}
		}
		var out []string
		for _, d := range dirs {
			list := m.files
			if c := path.Clean(d); c != "." {
				list = projectFiles(m.abs(d))
			}
			for _, n := range list {
				if strings.Count(n, "/") >= deep {
					continue
				}
				full := strings.TrimSuffix(d, "/") + "/" + n
				hit := len(pats) == 0
				for _, p := range pats {
					ok, _ := path.Match(p, path.Base(n))
					hit = hit || ok || strings.Contains(p, "/") && wild(p, full)
				}
				for _, p := range nots {
					ok, _ := path.Match(p, path.Base(n))
					hit = hit && !ok && !(strings.Contains(p, "/") && wild(p, full))
				}
				if hit {
					out = append(out, full)
				}
			}
		}
		return strings.Join(out, " ")
	case "ls":
		var out []string
		for _, p := range f[1:] {
			if strings.HasPrefix(p, "-") {
				continue
			}
			if st, err := os.Stat(m.abs(p)); err == nil && st.IsDir() {
				l, _ := os.ReadDir(m.abs(p))
				for _, e := range l {
					out = append(out, e.Name())
				}
				continue
			}
			out = append(out, m.glob(p)...)
		}
		return strings.Join(out, " ")
	case "echo", "printf":
		return strings.Join(f[1:], " ")
	case "cat":
		s := ""
		for _, p := range f[1:] {
			if b, err := os.ReadFile(m.abs(p)); err == nil && len(b) < 1<<16 {
				s += string(b)
			}
		}
		return strings.Join(strings.Fields(s), " ")
	case "pwd":
		return filepath.ToSlash(m.dir)
	case "uname":
		return "Linux"
	case "basename", "dirname":
		if len(f) > 1 {
			if f[0] == "dirname" {
				return path.Dir(f[1])
			}
			return path.Base(f[1])
		}
	case "sdl-config":
		if strings.Contains(s, "libs") {
			return "-lSDL"
		}
	case "nspire-tools", "which", "command", "type", "test", "[", "git", "date", "freetype-config", "pkg-config", "whoami", "nproc", "getconf", "hostname", "mkdir", "true", "expr":
	default:
		m.note("The Makefile wants to use the answer of the command " + f[0] + ". That is not run, so something may be missing.")
	}
	return "" // the app adds what these are for by itself
}

// wild compares a name with a pattern in which * also stands for folders.
func wild(p, s string) bool {
	q := strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(p))
	ok, _ := regexp.MatchString("^"+q+"$", s)
	return ok
}

// words cuts a command the way a shell does.
func words(s string) (out []string) {
	var w strings.Builder
	in, q := false, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				i++
				w.WriteByte(s[i])
			} else {
				w.WriteByte(c)
			}
		case c == '"' || c == '\'':
			q, in = c, true
		case c == '\\' && i+1 < len(s):
			i++
			w.WriteByte(s[i])
			in = true
		case c == ' ' || c == '\t':
			if in {
				out = append(out, w.String())
				w.Reset()
				in = false
			}
		default:
			w.WriteByte(c)
			in = true
		}
	}
	if in {
		out = append(out, w.String())
	}
	return
}

// safeFlags keeps the options that are about the program. Options that would run other programs, write other files or
// pick other tools are left out, so that opening somebody's project stays harmless.
func safeFlags(in []string) (out []string) {
	for i := 0; i < len(in); i++ {
		w := in[i]
		switch {
		case !strings.HasPrefix(w, "-"):
			if e := path.Ext(w); e == ".a" { // a library by its file name
				out = append(out, w)
			}
		case w == "-o" || w == "-MF" || w == "-MT" || w == "-MQ" || w == "-wrapper" || w == "-T" || w == "-B" || w == "-specs" || w == "--specs" || w == "-Xlinker" || w == "-Xassembler" || w == "-Xpreprocessor" || w == "-dumpdir" || w == "-dumpbase":
			i++
		case w == "-c" || w == "-S" || w == "-E" || w == "-pipe" || w == "-save-temps" || w == "-static" || w == "-Werror" || w == "-" || w == "-v" || w == "-pthread",
			strings.HasPrefix(w, "-M"), strings.HasPrefix(w, "-B"), strings.HasPrefix(w, "-fuse-ld"), strings.HasPrefix(w, "-specs="), strings.HasPrefix(w, "--specs"), strings.HasPrefix(w, "-fplugin"),
			strings.HasPrefix(w, "-o"), strings.HasPrefix(w, "-T"), strings.HasPrefix(w, "-fdump"), strings.HasPrefix(w, "-save-temps"), strings.HasPrefix(w, "-iplugindir"), strings.HasPrefix(w, "-aux-info"), strings.HasPrefix(w, "-mcpu"), strings.HasPrefix(w, "-Wa,"),
			strings.HasPrefix(w, "-flto"), strings.HasPrefix(w, "-fprofile"), strings.HasPrefix(w, "-ftest-coverage"), strings.HasPrefix(w, "-fcompare-debug"), strings.HasPrefix(w, "--sysroot"), strings.HasPrefix(w, "-fdiagnostics"), strings.HasPrefix(w, "-dump"), strings.HasPrefix(w, "-gsplit"):
		case w == "-I" || w == "-D" || w == "-U" || w == "-L" || w == "-l" || w == "-include" || w == "-isystem" || w == "-iquote" || w == "-idirafter" || w == "-u" || w == "-x":
			if i+1 < len(in) {
				if i++; w == "-l" {
					out = append(out, "-l"+in[i])
				} else if w != "-x" {
					out = append(out, w, in[i])
				}
			}
		case strings.HasPrefix(w, "-Wl,"):
			var keep []string
			for _, o := range strings.Split(w[4:], ",") {
				switch {
				case o == "--nspireio":
					out = append(out, o)
				case o == "--gc-sections", o == "--start-group", o == "--end-group", o == "--whole-archive", o == "--no-whole-archive", o == "-s", o == "--allow-multiple-definition", strings.HasPrefix(o, "--defsym"), strings.HasPrefix(o, "--wrap"), strings.HasPrefix(o, "-z"):
					keep = append(keep, o)
				}
			}
			if keep != nil {
				out = append(out, "-Wl,"+strings.Join(keep, ","))
			}
		default:
			out = append(out, w)
		}
	}
	return
}

func (m *makefile) flagsOf(names ...string) (out []string) {
	for _, n := range names {
		out = append(out, words(m.expand(m.vars[n], nil))...)
	}
	return safeFlags(out)
}

// simple is for folders without a Makefile, and for Makefiles that lead nowhere: all source files are one program.
func (m *makefile) simple() (*sdkJob, error) {
	j := &sdkJob{dir: m.dir, project: true}
	for _, f := range m.files {
		if sourceKind(f) != "" {
			j.sources = append(j.sources, filepath.Join(m.dir, filepath.FromSlash(f)))
		}
	}
	if len(j.sources) == 0 {
		return nil, errors.New("there are no .c, .cpp or .S files in this folder")
	}
	if j.cflags = m.flagsOf("CPPFLAGS", "GCCFLAGS", "CFLAGS"); len(j.cflags) == 0 {
		j.cflags = []string{"-O2", "-marm", "-Wall"}
	}
	if j.cxx = m.flagsOf("CPPFLAGS", "GXXFLAGS", "CXXFLAGS"); len(j.cxx) == 0 {
		for _, f := range j.cflags {
			if !strings.HasPrefix(f, "-std=") {
				j.cxx = append(j.cxx, f)
			}
		}
	}
	j.ld = append(m.flagsOf("LDFLAGS", "LIBS", "LDLIBS"), "-Wl,--gc-sections")
	j.pack.read(words(m.expand(m.vars["ZEHNFLAGS"], nil)))
	for _, k := range []string{"EXE", "TARGET", "PROJECT", "NAME", "OUTPUT", "BIN"} {
		if v := strings.TrimSpace(m.expand(m.vars[k], nil)); v != "" && j.name == "" {
			j.name = programBase(v)
		}
	}
	if j.name == "" {
		j.name = filepath.Base(m.dir)
	}
	return j, nil
}

// programBase is the name of a program without folder and endings.
func programBase(f string) string {
	f = path.Base(filepath.ToSlash(f))
	for {
		e := path.Ext(f)
		if e != ".tns" && e != ".elf" && e != ".prg" && e != ".zehn" && e != ".bin" && e != ".out" || e == f {
			return safeName(f)
		}
		f = strings.TrimSuffix(f, e)
	}
}

// read takes genzehn's options.
func (z *zehnInfo) read(w []string) {
	for i := 0; i < len(w); i++ {
		if !strings.HasPrefix(w[i], "--") {
			continue
		}
		k, v, ok := strings.Cut(w[i][2:], "=")
		if !ok && i+1 < len(w) && !strings.HasPrefix(w[i+1], "--") {
			v = w[i+1]
			i++
		}
		n, _ := strconv.Atoi(v)
		yes := v == "true" || v == "1" || v == "yes" || v == "on"
		switch k {
		case "name":
			z.name = v
		case "author":
			z.author = v
		case "notice":
			z.notice = v
		case "version":
			z.version = uint32(n) & 0xFFFFFF
		case "ndless-min":
			z.min = uint32(n) & 0xFFFFFF
		case "ndless-max":
			z.max = uint32(n) & 0xFFFFFF
		case "ndless-rev-min":
			z.revMin = uint32(n) & 0xFFFFFF
		case "ndless-rev-max":
			z.revMax = uint32(n) & 0xFFFFFF
		case "color-support":
			z.noColor = !yes
		case "clickpad-support":
			z.noClick = !yes
		case "touchpad-support":
			z.noTouch = !yes
		case "32MB-support":
			z.no32 = !yes
		case "240x320-support":
			z.hww = &yes
		case "uses-lcd-blit":
			z.blit = &yes
		}
	}
}

/* ---- new projects ---- */

// The Makefile of nspire-tools new, so that a project also builds with the original SDK.
const projectMakefile = `# Made by NspireTools. The Write page reads this file, and so does make with the Ndless SDK.
# Every .c, .cpp and .S file in this folder belongs to the program.

EXE = @@NAME@@

# options for GCC: -O2 fast, -Os small, -O0 -g for looking for mistakes
GCCFLAGS = -Wall -W -marm -O2 -ffunction-sections -fdata-sections
# options for putting it together: add -Wl,--nspireio for a text screen with printf and cout
LDFLAGS = -Wl,--gc-sections
# options for the finished program
ZEHNFLAGS = --name "@@NAME@@" --version 1

GCC = nspire-gcc
AS  = nspire-as
GXX = nspire-g++
LD  = nspire-ld
GENZEHN = genzehn

OBJS = $(patsubst %.c, %.o, $(shell find . -name \*.c))
OBJS += $(patsubst %.cpp, %.o, $(shell find . -name \*.cpp))
OBJS += $(patsubst %.S, %.o, $(shell find . -name \*.S))

all: $(EXE).tns

%.o: %.c
	$(GCC) $(GCCFLAGS) -c $< -o $@

%.o: %.cpp
	$(GXX) $(GCCFLAGS) -c $< -o $@

%.o: %.S
	$(AS) -c $< -o $@

$(EXE).elf: $(OBJS)
	$(LD) $^ -o $@ $(LDFLAGS)

$(EXE).tns: $(EXE).elf
	$(GENZEHN) --input $^ --output $@.zehn $(ZEHNFLAGS)
	make-prg $@.zehn $@
	rm $@.zehn

clean:
	rm -f $(OBJS) $(EXE).tns $(EXE).elf $(EXE).tns.zehn
`

func makeProject(dir, name string, files map[string]string) error {
	if l, err := os.ReadDir(dir); err == nil && len(l) > 0 {
		return errors.New("there is already something in " + dir)
	}
	if _, ok := files["Makefile"]; !ok {
		files["Makefile"] = strings.ReplaceAll(projectMakefile, "@@NAME@@", name)
	}
	for n, t := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(t), 0o644); err != nil {
			return err
		}
	}
	return nil
}
