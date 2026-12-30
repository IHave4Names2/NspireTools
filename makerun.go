package main

// Following a Makefile's rules, like make does, but without a shell. The commands are not run: those for the compiler, the
// linker, ar and genzehn become a plan that sdk.go carries out, and simple ones that make files (cp, cat, xxd ...) are
// done by the app. Only commands of other programs are left over; those run when the user agrees.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

type planItem struct {
	src   string // full name
	kind  string // c, c++, s
	flags []string
	dir   string // where the command runs
	data  string // a file that is put into the program as it is; src is its name for the program
}

type planLib struct {
	file string
	objs []string
}

type planLink struct {
	out   string
	dir   string
	args  []string
	items []*planItem // source files given to the linking command
}

type madeFrom struct {
	link string
	pack *zehnInfo
	n    int
}

// ruleRun is one use of a rule. Its files are made again when they are missing or older than what they are made from.
type ruleRun struct {
	targets, needs []string
	phony          bool
	known, stale   bool
}

type makeStep struct {
	rule     *ruleRun
	dir      string
	args     []string
	in, out  string // < and >, full names
	add      bool   // >>
	optional bool   // written with a -
}

type planner struct {
	root    string
	objs    map[string]*planItem
	libs    map[string]*planLib
	links   map[string]*planLink
	from    map[string]*madeFrom // which program is in a file
	made    map[string]bool      // files that will be there
	steps   []*makeStep          // done by the app
	others  []*makeStep          // other programs
	all     []*makeStep          // both, in order
	notes   []string
	cross   bool // the project names a compiler for the calculator, so plain gcc means one for the computer
	count   int
	depth   int
	linkNo  int
	goals   []string
	missing []string // what no rule makes
}

func (p *planner) note(s string) {
	if !has(p.notes, s) && len(p.notes) < 30 {
		p.notes = append(p.notes, s)
	}
}

// makeRunner is one Makefile at work.
type makeRunner struct {
	p     *planner
	m     *makefile
	done  map[string]bool
	phony map[string]bool
	byT   map[string][]*makeRule
}

func (p *planner) run(m *makefile, goals []string) {
	if p.depth++; p.depth > 12 {
		p.note("The Makefiles call each other in circles.")
		p.depth--
		return
	}
	defer func() { p.depth-- }()
	r := &makeRunner{p: p, m: m, done: map[string]bool{}, phony: map[string]bool{}, byT: map[string][]*makeRule{}}
	for _, x := range m.rules {
		for _, t := range x.targets {
			if t == ".PHONY" {
				for _, n := range x.needs {
					r.phony[path.Clean(n)] = true
				}
			}
			if !strings.Contains(t, "%") {
				r.byT[path.Clean(t)] = append(r.byT[path.Clean(t)], x)
			}
		}
	}
	if len(goals) == 0 {
		if g := strings.Fields(m.expand(m.vars[".DEFAULT_GOAL"], nil)); len(g) > 0 {
			goals = g[:1]
		} else if m.first != "" {
			goals = []string{m.first}
		}
	}
	for _, g := range goals {
		r.need(g, "")
	}
	for _, n := range m.notes {
		p.note(n)
	}
}

func (r *makeRunner) exists(f string) bool {
	a := r.m.abs(f)
	if r.p.made[a] {
		return true
	}
	_, err := os.Stat(a)
	return err == nil
}

// where looks for a file here and in the vpath folders.
func (r *makeRunner) where(f string) string {
	if r.exists(f) || path.IsAbs(f) {
		return f
	}
	for _, v := range r.m.paths {
		if v[0] == f || strings.Contains(v[0], "%") && patsubst(v[0], "\x00", f) != f {
			if q := path.Join(v[1], f); r.exists(q) {
				return q
			}
		}
	}
	for _, d := range strings.FieldsFunc(r.m.expand(r.m.vars["VPATH"], nil), func(c rune) bool { return c == ':' || c == ' ' || c == ';' }) {
		if q := path.Join(d, f); r.exists(q) {
			return q
		}
	}
	return f
}

func stemOf(pat, t string) (string, bool) {
	a, b, ok := strings.Cut(pat, "%")
	if !ok {
		return "", false
	}
	if len(t) > len(a)+len(b) && strings.HasPrefix(t, a) && strings.HasSuffix(t, b) {
		return t[len(a) : len(t)-len(b)], true
	}
	return "", false
}

func fillStem(l []string, stem string) (out []string) {
	for _, n := range l {
		out = append(out, strings.Replace(n, "%", stem, 1))
	}
	return
}

func (r *makeRunner) canMake(t string, deep int) bool {
	if r.exists(r.where(t)) || r.byT[path.Clean(t)] != nil {
		return true
	}
	if deep > 3 {
		return false
	}
	x, _, _ := r.pattern(path.Clean(t), deep+1)
	return x != nil
}

// pattern finds a rule with % that can make t.
func (r *makeRunner) pattern(t string, deep int) (best *makeRule, stem string, needs []string) {
	for _, x := range r.m.rules {
		if !x.pattern || len(x.lines) == 0 {
			continue
		}
		for _, p := range x.targets {
			s, ok := stemOf(path.Clean(p), t)
			if !ok || best != nil && len(s) >= len(stem) {
				continue
			}
			n := fillStem(x.needs, s)
			good := true
			for _, f := range n {
				if path.Clean(f) == t || !r.canMake(f, deep) {
					good = false
					break
				}
			}
			if good {
				best, stem, needs = x, s, n
			}
		}
	}
	return
}

func (r *makeRunner) need(t, by string) {
	t = path.Clean(t)
	if r.done[t] {
		return
	}
	r.done[t] = true
	if r.p.count++; r.p.count > 40000 {
		r.p.note("The Makefile is too big to follow.")
		return
	}
	// variables that only count for this target and what it needs
	if own := r.m.own[t]; own != nil {
		old, oldNow := map[string]string{}, map[string]bool{}
		had := map[string]bool{}
		for _, o := range own {
			if _, ok := old[o[0]]; !ok {
				_, had[o[0]] = r.m.vars[o[0]]
				old[o[0]], oldNow[o[0]] = r.m.vars[o[0]], r.m.now[o[0]]
			}
			r.m.assign(o[0], o[1], o[2])
		}
		defer func() {
			for k, v := range old {
				if r.m.vars[k], r.m.now[k] = v, oldNow[k]; !had[k] {
					delete(r.m.vars, k)
				}
			}
		}()
	}
	var needs, order []string
	var recipe *makeRule
	var more []*makeRule // of :: rules
	stem := ""
	for _, x := range r.byT[t] {
		n, o := x.needs, x.order
		if x.static != "" {
			s, ok := stemOf(path.Clean(x.static), t)
			if !ok {
				continue
			}
			n, o = fillStem(n, s), fillStem(o, s)
			if len(x.lines) > 0 {
				stem = s
			}
		}
		if len(x.lines) > 0 {
			if recipe != nil && x.again {
				more = append(more, x)
			} else {
				recipe = x
				needs = append(append([]string{}, n...), needs...) // $< is the first one of the rule with commands
				order = append(order, o...)
				continue
			}
		}
		needs, order = append(needs, n...), append(order, o...)
	}
	if recipe == nil && !r.phony[t] {
		if x, s, n := r.pattern(t, 0); x != nil {
			recipe, stem = x, s
			needs = append(n, needs...)
			order = append(order, fillStem(x.order, s)...)
		} else if b := strings.TrimSuffix(t, ".o"); b != t { // what make knows by itself
			for _, e := range []string{".c", ".cpp", ".cc", ".cxx", ".S", ".s"} {
				if r.canMake(b+e, 1) {
					cc, fl := "nspire-gcc", "$(CPPFLAGS) $(CFLAGS)"
					if sourceKind(e) == "c++" {
						fl = "$(CPPFLAGS) $(CXXFLAGS)"
					}
					recipe, stem = &makeRule{lines: []string{cc + " " + fl + " -c $< -o $@"}}, b
					needs = append([]string{b + e}, needs...)
					break
				}
			}
		}
	}
	var full []string
	for _, n := range needs {
		if strings.ContainsAny(n, "*?[") {
			full = append(full, r.m.glob(n)...)
		} else {
			full = append(full, n)
		}
	}
	for _, n := range append(append([]string{}, full...), order...) {
		r.need(n, t)
	}
	for i, n := range full {
		full[i] = strings.TrimPrefix(r.where(n), "./")
	}
	if recipe == nil {
		if r.byT[t] == nil && !r.phony[t] && !r.exists(r.where(t)) {
			e := path.Ext(t)
			if e != ".h" && e != ".d" && e != "" || by == "" {
				r.p.missing = append(r.p.missing, t)
			}
		}
		return
	}
	var uniq []string
	for _, n := range full {
		if !has(uniq, n) {
			uniq = append(uniq, n)
		}
	}
	auto := map[string]string{"@": t, "<": "", "^": strings.Join(uniq, " "), "+": strings.Join(full, " "), "?": strings.Join(uniq, " "), "*": stem, "|": strings.Join(order, " ")}
	if stem == "" {
		auto["*"] = strings.TrimSuffix(t, path.Ext(t))
	}
	if len(full) > 0 {
		auto["<"] = full[0]
	}
	run := &ruleRun{phony: r.phony[t]}
	for _, x := range recipe.targets { // a rule with several files, or just this one
		if strings.Contains(x, "%") && len(recipe.targets) > 1 && stem != "" {
			x = strings.Replace(x, "%", stem, 1)
			run.targets = append(run.targets, r.m.abs(x))
			r.done[path.Clean(x)] = true
		}
	}
	if !has(run.targets, r.m.abs(t)) {
		run.targets = append(run.targets, r.m.abs(t))
	}
	for _, n := range uniq {
		run.needs = append(run.needs, r.m.abs(n))
	}
	for _, x := range append([]*makeRule{recipe}, more...) {
		for _, l := range x.lines {
			for _, one := range strings.Split(r.m.expand(l, auto), "\n") {
				r.command(run, one, r.m.dir)
			}
		}
	}
	if !r.phony[t] {
		for _, f := range run.targets {
			r.p.made[f] = true
		}
	}
}

var forRe = regexp.MustCompile(`^for\s+(\w+)\s+in\s+(.*?)\s*;\s*do\s+(.*?)\s*;?\s*done\s*;?\s*(?:\|\|.*)?$`)
var ifRe = regexp.MustCompile(`^if\s+.*?;\s*then\s+(.*?)\s*;?\s*(?:else\s+.*?)?;?\s*fi\s*;?$`)

// splitCommands cuts at && and ; outside of quotes. What comes after || only runs when something fails, and is left out.
func splitCommands(s string) (out []string) {
	q, at := byte(0), 0
	skip := false
	cut := func(i int) {
		if t := strings.TrimSpace(s[at:i]); t != "" && !skip {
			out = append(out, t)
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'' || c == '`':
			q = c
		case c == '\\':
			i++
		case c == ';' || c == '&' && i+1 < len(s) && s[i+1] == '&' || c == '|' && i+1 < len(s) && s[i+1] == '|':
			cut(i)
			if skip = c == '|'; c != ';' {
				i++
			}
			at = i + 1
		}
	}
	if at < len(s) {
		cut(len(s))
	}
	return
}

func (r *makeRunner) command(run *ruleRun, line, dir string) {
	line = strings.TrimSpace(line)
	soft := false
	for line != "" && strings.ContainsRune("@-+", rune(line[0])) {
		soft = soft || line[0] == '-'
		line = strings.TrimSpace(line[1:])
	}
	if line == "" || line[0] == '#' {
		return
	}
	if g := forRe.FindStringSubmatch(line); g != nil {
		for _, w := range strings.Fields(g[2]) {
			l := []string{w}
			if strings.ContainsAny(w, "*?[") {
				l = r.m.glob(w)
			}
			for _, v := range l {
				body := regexp.MustCompile(`\$\{`+g[1]+`\}|\$`+g[1]+`\b`).ReplaceAllLiteralString(g[3], v)
				r.command(run, body, dir)
			}
		}
		return
	}
	if g := ifRe.FindStringSubmatch(line); g != nil {
		line = g[1]
	}
	if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
		line = line[1 : len(line)-1]
	}
	for _, c := range splitCommands(line) {
		c = strings.Trim(c, " \t{}")
		w := words(c)
		for len(w) > 0 && envRe.MatchString(w[0]) {
			w = w[1:]
		}
		if len(w) == 0 {
			continue
		}
		if w[0] == "cd" && len(w) > 1 {
			if filepath.IsAbs(filepath.FromSlash(w[1])) {
				dir = filepath.Clean(filepath.FromSlash(w[1]))
			} else {
				dir = filepath.Join(dir, filepath.FromSlash(w[1]))
			}
			continue
		}
		r.one(run, c, w, dir, soft)
	}
}

var envRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
var crossRe = regexp.MustCompile(`^(?:nspire|arm-none-eabi|arm-elf|arm-linux-gnueabi|arm-eabi)-(gcc|g\+\+|c\+\+|as|ld|ld\.gold|ar|gcc-ar|ranlib|objcopy|strip|size|objdump|nm|cpp)$`)
var hostRe = regexp.MustCompile(`^(?:gcc|g\+\+|cc|c\+\+|clang|clang\+\+)$`)

// absFlags makes the folders in GCC's options independent of the folder the command runs in.
func absFlags(in []string, dir string) (out []string) {
	full := func(p string) string {
		if filepath.IsAbs(filepath.FromSlash(p)) || p == "" {
			return p
		}
		return filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(p)))
	}
	for i := 0; i < len(in); i++ {
		w := in[i]
		switch {
		case (w == "-I" || w == "-L" || w == "-isystem" || w == "-iquote" || w == "-idirafter") && i+1 < len(in):
			i++
			out = append(out, w, full(in[i]))
		case (w == "-D" || w == "-U" || w == "-u" || w == "-l") && i+1 < len(in):
			i++
			out = append(out, w, in[i])
		case w == "-include" && i+1 < len(in):
			i++
			if f := full(in[i]); isFile(filepath.FromSlash(f)) {
				out = append(out, w, f)
			} else {
				out = append(out, w, in[i])
			}
		case strings.HasPrefix(w, "-I") || strings.HasPrefix(w, "-L"):
			out = append(out, w[:2], full(w[2:]))
		case !strings.HasPrefix(w, "-"):
			out = append(out, full(w))
		default:
			out = append(out, w)
		}
	}
	return
}

func optionValue(w []string, o string) string {
	for i := range w {
		if w[i] == o && i+1 < len(w) {
			return w[i+1]
		}
		if len(o) == 2 && strings.HasPrefix(w[i], o) && len(w[i]) > 2 {
			return w[i][2:]
		}
	}
	return ""
}

func (r *makeRunner) one(run *ruleRun, text string, w []string, dir string, soft bool) {
	p := r.p
	full := func(f string) string {
		f = filepath.FromSlash(f)
		if filepath.IsAbs(f) {
			return filepath.Clean(f)
		}
		return filepath.Join(dir, f)
	}
	// where text comes from and goes to
	st := &makeStep{rule: run, dir: dir, optional: soft}
	var a []string
	for i := 0; i < len(w); i++ {
		x := w[i]
		next := func(s string) string {
			if s == "" && i+1 < len(w) {
				i++
				return w[i]
			}
			return s
		}
		switch {
		case strings.HasPrefix(x, "2>") || strings.HasPrefix(x, "&>"):
			next(strings.TrimPrefix(x[2:], ">"))
		case strings.HasPrefix(x, ">>") || strings.HasPrefix(x, "1>>"):
			st.out, st.add = full(next(x[strings.Index(x, ">>")+2:])), true
		case strings.HasPrefix(x, ">") || strings.HasPrefix(x, "1>"):
			st.out = full(next(x[strings.IndexByte(x, '>')+1:]))
		case x == "<" || strings.HasPrefix(x, "<") && !strings.HasPrefix(x, "<<"):
			st.in = full(next(x[1:]))
		default:
			a = append(a, x)
		}
	}
	if strings.HasSuffix(st.out, "null") && strings.Contains(text, "/dev/null") {
		st.out = ""
	}
	if len(a) > 0 && a[0] == "" { // "$(shell which arm-none-eabi-ar)" that found nothing
		if a = a[1:]; len(a) > 1 && strings.HasSuffix(a[1], ".a") {
			a = append([]string{"ar"}, a...)
		} else if has(a, "binary") {
			a = append([]string{"objcopy"}, a...)
		}
	}
	if len(a) == 0 {
		return
	}
	tool := strings.TrimSuffix(path.Base(filepath.ToSlash(a[0])), ".exe")
	kind := strings.ToLower(tool)
	cross := false
	if g := crossRe.FindStringSubmatch(kind); g != nil {
		kind, cross = g[1], true
	}
	switch kind {
	case "g++", "c++", "clang++", "cc", "clang", "gcc", "as", "cpp":
		if hostRe.MatchString(tool) && p.cross && !cross { // makes a tool for the computer
			p.addOther(st, a, r)
			return
		}
		if kind == "as" && !cross && !has(a, "-c") {
			a = append(a, "-c")
		}
		r.compiler(a, dir, kind == "g++" || kind == "c++" || kind == "clang++", kind == "as")
	case "ld", "ld.gold":
		if has(a, "binary") {
			r.binary(a, dir, "")
			return
		}
		r.compiler(a, dir, false, false)
	case "ar", "gcc-ar":
		var f []string
		for _, x := range a[1:] {
			if !strings.HasPrefix(x, "-") {
				f = append(f, x)
			}
		}
		if len(f) > 0 && path.Ext(f[0]) != ".a" {
			f = f[1:]
		}
		if len(f) > 1 {
			lib := full(f[0])
			l := p.libs[lib]
			if l == nil {
				l = &planLib{file: lib}
				p.libs[lib] = l
			}
			for _, o := range f[1:] {
				if o = full(o); !has(l.objs, o) {
					l.objs = append(l.objs, o)
				}
			}
			p.made[lib] = true
		}
	case "objcopy":
		if optionValue(a, "-I") == "binary" {
			r.binary(a, dir, "-I")
			return
		}
		var f []string
		for i := 1; i < len(a); i++ {
			if (a[i] == "-O" || a[i] == "-j" || a[i] == "-R" || a[i] == "-I" || a[i] == "-B") && i+1 < len(a) {
				i++
			} else if !strings.HasPrefix(a[i], "-") {
				f = append(f, full(a[i]))
			}
		}
		if len(f) == 2 {
			p.same(f[0], f[1])
		}
	case "genzehn":
		in, out := "", ""
		z := &zehnInfo{}
		for i := 1; i < len(a); i++ {
			if k, v, ok := strings.Cut(a[i], "="); k == "--input" || k == "--output" {
				if !ok && i+1 < len(a) {
					i++
					v = a[i]
				}
				if k == "--input" {
					in = full(v)
				} else {
					out = full(v)
				}
			}
		}
		z.read(a[1:])
		if f := p.from[in]; f != nil && out != "" {
			p.linkNo++
			p.from[out] = &madeFrom{f.link, z, p.linkNo}
			p.made[out] = true
		}
	case "make-prg", "maketns":
		if len(a) > 2 {
			p.same(full(a[1]), full(a[2]))
		} else if len(a) == 2 {
			p.same(full(a[1]), strings.TrimSuffix(full(a[1]), path.Ext(a[1]))+".tns")
		}
	case "make", "gmake", "mingw32-make":
		r.sub(a[1:], dir)
	case "cp", "mv", "install", "ln":
		var f []string
		for i := 1; i < len(a); i++ {
			if a[i] == "-m" || a[i] == "-t" {
				i++
			} else if strings.ContainsAny(a[i], "*?[") {
				for _, g := range (&makefile{dir: dir}).glob(a[i]) {
					f = append(f, full(g))
				}
			} else if !strings.HasPrefix(a[i], "-") {
				f = append(f, full(a[i]))
			}
		}
		if len(f) < 2 {
			return
		}
		to := f[len(f)-1]
		isDir := len(f) > 2 || strings.HasSuffix(a[len(a)-1], "/") || p.made[to+"/"]
		if d, err := os.Stat(to); err == nil && d.IsDir() {
			isDir = true
		}
		var real []string
		for _, x := range f[:len(f)-1] {
			t := to
			if isDir {
				t = filepath.Join(to, filepath.Base(x))
			}
			if p.same(x, t) {
				continue
			}
			if o := p.objs[x]; o != nil {
				p.objs[t], p.made[t] = o, true
				continue
			}
			if l := p.libs[x]; l != nil {
				p.libs[t], p.made[t] = l, true
				continue
			}
			real = append(real, x, t)
			p.made[t] = true
		}
		if real != nil {
			p.addStep(st, append([]string{"cp"}, real...))
		}
	case "cat":
		if st.out == "" {
			return
		}
		b := []string{"cat"}
		for _, x := range a[1:] {
			if p.same(full(x), st.out) { // the old loader in front of the program
				return
			}
			b = append(b, full(x))
		}
		p.made[st.out] = true
		p.addStep(st, b)
	case "echo", "printf":
		if st.out != "" {
			p.made[st.out] = true
			p.addStep(st, a)
		}
	case "touch":
		for i := 1; i < len(a); i++ {
			a[i] = full(a[i])
			p.made[a[i]] = true
		}
		p.addStep(st, a)
	case "mkdir":
		b := []string{"mkdir"}
		for i := 1; i < len(a); i++ {
			if a[i] == "-m" {
				i++
			} else if !strings.HasPrefix(a[i], "-") {
				b = append(b, full(a[i]))
				p.made[full(a[i])+"/"], p.made[full(a[i])] = true, true
			}
		}
		p.addStep(st, b)
	case "xxd":
		if !has(a, "-i") {
			p.addOther(st, a, r)
			return
		}
		b := []string{"xxd", optionValue(a, "-n")}
		for i := 1; i < len(a); i++ {
			if a[i] == "-n" {
				i++
			} else if !strings.HasPrefix(a[i], "-") {
				b = append(b, a[i])
			}
		}
		if len(b) > 3 {
			st.out, b = full(b[3]), b[:3]
		}
		if st.out == "" || len(b) < 3 && st.in == "" {
			return
		}
		p.made[st.out] = true
		p.addStep(st, b)
	case "rm", "rmdir", "true", ":", "test", "[", "chmod", "sync", "exit", "set", "export", "ranlib", "strip", "size", "objdump", "nm", "sleep", "clear", "date", "pwd", "ls", "du", "which", "type", "unset", "shopt", "ccache", "time", "else", "then", "fi", "do", "done":
	default:
		if strings.Contains(text, "|") {
			p.note("A command with | cannot be followed: " + text)
		}
		p.addOther(st, a, r)
	}
}

// same remembers that a file has the program of another one, after copying or changing its format.
func (p *planner) same(from, to string) bool {
	f := p.from[from]
	if f == nil {
		return false
	}
	p.linkNo++
	p.from[to] = &madeFrom{f.link, f.pack, p.linkNo}
	p.made[to] = true
	return true
}

func (p *planner) inside(f string) bool {
	r, err := filepath.Rel(p.root, f)
	return err == nil && filepath.IsLocal(r)
}

func (p *planner) addStep(st *makeStep, args []string) {
	st.args = args
	p.steps, p.all = append(p.steps, st), append(p.all, st)
}

func (p *planner) addOther(st *makeStep, args []string, r *makeRunner) {
	st.args = args
	if st.out != "" {
		p.made[st.out] = true
	}
	p.others, p.all = append(p.others, st), append(p.all, st)
}

func (r *makeRunner) sub(a []string, dir string) {
	set := map[string]string{}
	file := ""
	var goals []string
	for i := 0; i < len(a); i++ {
		w := a[i]
		k, v, ok := strings.Cut(w, "=")
		switch {
		case (w == "-C" || w == "--directory" || w == "-f" || w == "-I" || w == "-j" && i+1 < len(a) && regexp.MustCompile(`^\d+$`).MatchString(a[i+1])) && i+1 < len(a):
			i++
			if w == "-C" || w == "--directory" {
				dir = filepath.Join(dir, filepath.FromSlash(a[i]))
				if d := filepath.FromSlash(a[i]); filepath.IsAbs(d) {
					dir = d
				}
			} else if w == "-f" {
				file = a[i]
			}
		case strings.HasPrefix(w, "--directory="):
			dir = filepath.Join(dir, filepath.FromSlash(v))
		case strings.HasPrefix(w, "-C"):
			dir = filepath.Join(dir, filepath.FromSlash(w[2:]))
		case strings.HasPrefix(w, "-f"):
			file = w[2:]
		case strings.HasPrefix(w, "-"):
		case ok && !strings.HasPrefix(k, "-"):
			set[strings.TrimRight(k, ":?+")] = v
		default:
			goals = append(goals, w)
		}
	}
	for _, g := range goals {
		if g == "clean" || g == "distclean" || g == "mrproper" {
			return
		}
	}
	for k := range r.m.cmd {
		if _, ok := set[k]; !ok {
			set[k] = r.m.vars[k]
		}
	}
	m := readMakeWith(dir, file, set, func(sub *makefile) {
		for k := range r.m.vars { // what was exported, which the other file may change
			if (r.m.passAll || r.m.pass[k]) && !sub.cmd[k] {
				sub.vars[k], sub.now[k] = r.m.expand(r.m.vars[k], nil), true
			}
		}
	})
	if !m.found {
		d := dir
		if s, err := filepath.Rel(r.p.root, dir); err == nil {
			d = s
		}
		r.p.note("There is no Makefile in " + d + ".")
		return
	}
	r.p.run(m, goals)
}

// compiler understands a command of GCC.
func (r *makeRunner) compiler(a []string, dir string, cxx, as bool) {
	p := r.p
	full := func(f string) string {
		if f = filepath.FromSlash(f); filepath.IsAbs(f) {
			return filepath.Clean(f)
		}
		return filepath.Join(dir, f)
	}
	for _, w := range a {
		if w == "-E" || w == "-M" || w == "-MM" || w == "-S" || w == "--version" || w == "-v" {
			return
		}
	}
	out := ""
	var src, rest, plain []string
	for i := 1; i < len(a); i++ {
		w := a[i]
		switch {
		case w == "-o" && i+1 < len(a):
			i++
			out = a[i]
		case (w == "-I" || w == "-D" || w == "-U" || w == "-L" || w == "-include" || w == "-isystem" || w == "-iquote" || w == "-idirafter" || w == "-x" || w == "-T" || w == "-MF" || w == "-MT" || w == "-MQ" || w == "-l" || w == "-u" || w == "-Xlinker" || w == "-Xassembler") && i+1 < len(a):
			rest = append(rest, w, a[i+1])
			i++
		case strings.HasPrefix(w, "-o") && len(w) > 2:
			out = w[2:]
		case strings.HasPrefix(w, "-"):
			rest = append(rest, w)
		case sourceKind(w) != "":
			src = append(src, w)
		default:
			plain = append(plain, w)
		}
	}
	flags := absFlags(safeFlags(rest), dir)
	item := func(s string) *planItem {
		k := sourceKind(s)
		if cxx && k == "c" {
			k = "c++"
		}
		f := flags
		if as {
			f = nil
			for i := 0; i < len(flags); i++ {
				if w := flags[i]; w == "-I" || w == "-D" {
					f = append(f, w, flags[i+1])
					i++
				} else if strings.HasPrefix(w, "-D") {
					f = append(f, w)
				}
			}
		}
		return &planItem{src: full(s), kind: k, flags: f, dir: dir}
	}
	if has(a, "-c") {
		for _, s := range src {
			o := strings.TrimSuffix(path.Base(filepath.ToSlash(s)), path.Ext(s)) + ".o"
			if out != "" && len(src) == 1 {
				o = out
			}
			if !p.made[full(s)] && !isFile(full(s)) {
				p.missing = append(p.missing, s)
				continue
			}
			p.objs[full(o)], p.made[full(o)] = item(s), true
		}
		return
	}
	if out == "" {
		out = "a.out"
	}
	if has(a, "-r") || has(a, "-Wl,-r") { // several objects made into one
		l := &planLib{file: full(out) + ".a"}
		for _, o := range plain {
			l.objs = append(l.objs, full(o))
		}
		p.libs[full(out)], p.made[full(out)] = l, true
		return
	}
	l := &planLink{out: full(out), dir: dir}
	for _, s := range src {
		if !isFile(full(s)) && !p.made[full(s)] {
			p.missing = append(p.missing, s)
			continue
		}
		l.items = append(l.items, item(s))
	}
	for _, o := range plain {
		l.args = append(l.args, full(o))
	}
	l.args = append(l.args, flags...)
	p.links[l.out] = l
	p.linkNo++
	p.from[l.out], p.made[l.out] = &madeFrom{l.out, nil, p.linkNo}, true
}

// binary is objcopy -I binary or ld -b binary: a file becomes part of the program.
func (r *makeRunner) binary(a []string, dir, by string) {
	out := optionValue(a, "-o")
	var f []string
	for i := 1; i < len(a); i++ {
		w := a[i]
		if (w == "-o" || w == "-b" || w == "-I" || w == "-O" || w == "-B" || w == "--rename-section" || w == "-m" || w == "--redefine-sym") && i+1 < len(a) {
			i++
		} else if !strings.HasPrefix(w, "-") {
			f = append(f, w)
		}
	}
	if by != "" && len(f) > 1 {
		out, f = f[1], f[:1]
	}
	if len(f) != 1 || out == "" {
		r.p.note("This way to put a file into the program is not known: " + strings.Join(a, " "))
		return
	}
	in, o := filepath.Join(dir, filepath.FromSlash(f[0])), filepath.Join(dir, filepath.FromSlash(out))
	r.p.objs[o], r.p.made[o] = &planItem{src: f[0], kind: "s", dir: dir, data: in}, true
}

/* ---- the plan ---- */

// planProject follows a project's Makefile to the end.
func planProject(dir string) (*planner, []*sdkJob, error) {
	m := readMakefile(dir)
	p := &planner{root: dir, objs: map[string]*planItem{}, libs: map[string]*planLib{}, links: map[string]*planLink{}, from: map[string]*madeFrom{}, made: map[string]bool{}}
	for _, n := range emptyModules(dir) {
		p.note("The folder " + n + " is empty. The project keeps that part somewhere else: get it with git clone --recursive, or download it and put it there.")
	}
	if !m.found { // a folder deeper?
		var at []string
		for _, f := range m.files {
			if b := path.Base(f); b == "Makefile" || b == "makefile" || b == "GNUmakefile" {
				at = append(at, path.Dir(f))
			}
		}
		sort.SliceStable(at, func(i, j int) bool { return strings.Count(at[i], "/") < strings.Count(at[j], "/") })
		if len(at) == 1 || len(at) > 1 && strings.Count(at[0], "/") < strings.Count(at[1], "/") {
			if q, jobs, err := planProject(filepath.Join(dir, filepath.FromSlash(at[0]))); err == nil {
				q.notes = append(p.notes, q.notes...)
				q.note("Using the Makefile in the folder " + at[0] + ".")
				return q, jobs, nil
			}
		} else if len(at) > 1 {
			p.note("There are several Makefiles below this folder: in " + strings.Join(at[:min(4, len(at))], ", ") + ". Open the one of the program.")
		}
		j, err := m.simple()
		if err != nil {
			return p, nil, err
		}
		return p, []*sdkJob{j}, nil
	}
	p.cross = m.names("nspire-") || m.names("arm-none-eabi") || m.names("arm-elf")
	p.run(m, nil)
	jobs := p.jobs()
	if len(jobs) == 0 {
		why := p.lost()
		j, err := m.simple()
		if err != nil {
			if why != "" {
				err = errors.New(why)
			}
			return p, nil, err
		}
		p.note("No rule of the Makefile leads to a program, so all source files are used.")
		p.steps, p.others, p.all = nil, nil, nil
		return p, []*sdkJob{j}, nil
	}
	return p, jobs, nil
}

func (p *planner) lost() string {
	if len(p.missing) > 0 {
		return "the Makefile needs " + p.missing[0] + ", which is not there and which no rule makes"
	}
	return ""
}

func (m *makefile) names(s string) bool {
	for _, v := range m.vars {
		if strings.Contains(v, s) {
			return true
		}
	}
	for _, r := range m.rules {
		for _, l := range r.lines {
			if strings.Contains(l, s) {
				return true
			}
		}
	}
	return false
}

func emptyModules(dir string) (out []string) {
	b, err := os.ReadFile(filepath.Join(dir, ".gitmodules"))
	if err != nil {
		return
	}
	for _, g := range regexp.MustCompile(`(?m)^\s*path\s*=\s*(\S+)`).FindAllStringSubmatch(string(b), -1) {
		if l, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(g[1]))); filepath.IsLocal(filepath.FromSlash(g[1])) && (err != nil || len(l) == 0) {
			out = append(out, g[1])
		}
	}
	return
}

// jobs gives one piece of work for every program, or for every library when there are only those.
func (p *planner) jobs() (out []*sdkJob) {
	type prog struct {
		link string
		file string
		f    *madeFrom
	}
	best := map[string]prog{}
	for f, m := range p.from {
		b, ok := best[m.link]
		tns, had := path.Ext(f) == ".tns", path.Ext(b.file) == ".tns"
		if !ok || tns && !had || tns == had && m.n > b.f.n {
			best[m.link] = prog{m.link, f, m}
		}
	}
	var l []prog
	for _, b := range best {
		l = append(l, b)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].f.n < l[j].f.n })
	for _, b := range l {
		k := p.links[b.link]
		if k == nil {
			continue
		}
		j := &sdkJob{dir: p.root, project: true, planned: true, name: programBase(b.file), folder: filepath.Dir(b.file)}
		if !p.inside(j.folder) {
			j.folder = p.root
		}
		if b.f.pack != nil {
			j.pack = *b.f.pack
		}
		j.plan = append(j.plan, k.items...)
		var libs []*planLib
		for _, a := range k.args {
			switch {
			case strings.HasPrefix(a, "-l"):
				lib := p.libNamed("lib" + a[2:] + ".a")
				if lib == nil {
					j.ld = append(j.ld, a)
				} else {
					libs = append(libs, lib)
				}
			case strings.HasPrefix(a, "-") || !filepath.IsAbs(filepath.FromSlash(a)):
				j.ld = append(j.ld, a)
			case len(j.ld) > 0 && (j.ld[len(j.ld)-1] == "-L" || j.ld[len(j.ld)-1] == "-I" || j.ld[len(j.ld)-1] == "-u" || j.ld[len(j.ld)-1] == "-D"):
				j.ld = append(j.ld, a)
			default:
				f := filepath.Clean(filepath.FromSlash(a))
				if o := p.objs[f]; o != nil {
					j.plan = append(j.plan, o)
				} else if lib := p.libs[f]; lib != nil {
					libs = append(libs, lib)
				} else if isFile(f) && (path.Ext(f) == ".o" || path.Ext(f) == ".a") {
					j.ready = append(j.ready, f)
				} else {
					p.missing = append(p.missing, p.short(f))
				}
			}
		}
		seen := map[*planLib]bool{}
		for _, lib := range libs { // often named twice: as a file and with -l
			if seen[lib] {
				continue
			}
			seen[lib] = true
			j.libs = append(j.libs, p.libJob(lib))
		}
		if len(j.plan)+len(j.ready)+len(j.libs) > 0 {
			out = append(out, j)
		}
	}
	if len(out) == 0 {
		var names []string
		for f := range p.libs {
			names = append(names, f)
		}
		sort.Strings(names)
		for _, f := range names {
			if l := p.libJob(p.libs[f]); len(l.items) > 0 {
				out = append(out, &sdkJob{dir: p.root, project: true, planned: true, onlyLib: true, name: filepath.Base(f), folder: filepath.Dir(f), libs: []sdkArchive{l}})
			}
		}
	}
	return
}

func (p *planner) short(f string) string {
	if r, err := filepath.Rel(p.root, f); err == nil {
		return filepath.ToSlash(r)
	}
	return f
}

func (p *planner) libNamed(n string) *planLib {
	for f, l := range p.libs {
		if filepath.Base(f) == n {
			return l
		}
	}
	return nil
}

func (p *planner) libJob(l *planLib) sdkArchive {
	a := sdkArchive{name: filepath.Base(l.file)}
	for _, o := range l.objs {
		if x := p.objs[o]; x != nil {
			a.items = append(a.items, x)
		} else if isFile(o) {
			a.ready = append(a.ready, o)
		} else {
			p.missing = append(p.missing, p.short(o))
		}
	}
	return a
}

/* ---- doing the other steps ---- */

// old tells whether the rule has something to do.
func (r *ruleRun) old() bool {
	if r.known {
		return r.stale
	}
	r.known, r.stale = true, r.phony
	var first time.Time
	for _, t := range r.targets {
		st, err := os.Stat(t)
		if err != nil {
			r.stale = true
			return true
		}
		if first.IsZero() || st.ModTime().Before(first) {
			first = st.ModTime()
		}
	}
	for _, n := range r.needs {
		if st, err := os.Stat(n); err == nil && !st.IsDir() && st.ModTime().After(first) {
			r.stale = true
		}
	}
	return r.stale
}

func (r *ruleRun) there() bool {
	for _, t := range r.targets {
		if _, err := os.Stat(t); err != nil {
			return false
		}
	}
	return !r.phony
}

// findTool gives the full command for a program that is not part of the app.
func findTool(a []string, dir string) ([]string, error) {
	n := a[0]
	if strings.ContainsAny(n, `/\`) {
		f := filepath.FromSlash(n)
		if !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		switch strings.ToLower(filepath.Ext(f)) {
		case ".py":
			return findTool(append([]string{"python3", f}, a[1:]...), dir)
		case ".sh":
			return findTool(append([]string{"sh", f}, a[1:]...), dir)
		case ".pl":
			return findTool(append([]string{"perl", f}, a[1:]...), dir)
		}
		if runtime.GOOS == "windows" && isFile(f+".exe") {
			f += ".exe"
		}
		return append([]string{f}, a[1:]...), nil
	}
	try := []string{n}
	if n == "python" || n == "python3" || n == "python2" {
		try = []string{n, "python3", "python", "py"}
	}
	for _, t := range try {
		if f, err := exec.LookPath(t); err == nil {
			if strings.Contains(f, "WindowsApps") { // only opens the Microsoft Store
				if st, err := os.Lstat(f); err == nil && st.Size() == 0 {
					continue
				}
			}
			return append([]string{f}, a[1:]...), nil
		}
	}
	return nil, errors.New(n + " is not on this computer")
}

// ask lists the commands of other programs that have to run now, and what is in the way.
func (p *planner) ask() (run []*makeStep, err error) {
	for _, s := range p.others {
		if !s.rule.old() {
			continue
		}
		if t := filepath.FromSlash(s.args[0]); strings.ContainsAny(t, `/\`) { // a tool the project makes itself is not there yet
			run = append(run, s)
			continue
		}
		if _, e := findTool(s.args, s.dir); e != nil {
			if s.optional || s.rule.there() {
				p.note(e.Error() + ", so " + p.short(s.rule.targets[0]) + " stays as it is.")
				continue
			}
			if err == nil {
				err = fmt.Errorf("the project needs the program %s to make %s, and it is not on this computer. Install it, or make that file another way and put it there", s.args[0], p.short(s.rule.targets[0]))
			}
			continue
		}
		run = append(run, s)
	}
	return
}

func (s *makeStep) String() string {
	t := ""
	for _, a := range s.args {
		if a == "" || strings.ContainsAny(a, " \t") {
			a = `"` + a + `"`
		}
		t += a + " "
	}
	if s.out != "" {
		t += "> " + filepath.Base(s.out)
	}
	return strings.TrimSpace(t)
}

// do carries out the steps before compiling. Other programs only run when the user has agreed.
func (p *planner) do(ctx context.Context, others bool, say func(string)) error {
	allowed := map[*makeStep]bool{}
	if others {
		l, err := p.ask()
		if err != nil {
			return err
		}
		for _, s := range l {
			allowed[s] = true
		}
	}
	for _, s := range p.all {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !s.rule.old() {
			continue
		}
		var err error
		switch s.args[0] {
		case "cp", "cat", "echo", "printf", "touch", "mkdir", "xxd":
			if !has2(p.others, s) {
				err = p.builtin(s)
				break
			}
			fallthrough
		default:
			if !allowed[s] {
				continue
			}
			say("Running " + s.String())
			err = p.other(ctx, s)
		}
		if err != nil && !s.optional {
			return fmt.Errorf("%s: %v", s.String(), err)
		}
	}
	return nil
}

func has2(l []*makeStep, s *makeStep) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (p *planner) write(f string, b []byte, add bool) error {
	if !p.inside(f) {
		p.note(f + " is outside of the project and was not written.")
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	if add {
		old, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		b = append(old, b...)
	}
	return os.WriteFile(f, b, 0o644)
}

var escapes = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t", `\"`, `"`, `\r`, "\r", "%%", "%")

func (p *planner) builtin(s *makeStep) error {
	a := s.args
	switch a[0] {
	case "mkdir":
		for _, d := range a[1:] {
			if p.inside(d) {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return err
				}
			}
		}
	case "touch":
		for _, f := range a[1:] {
			if _, err := os.Stat(f); err == nil && p.inside(f) {
				os.Chtimes(f, time.Now(), time.Now())
			} else if err := p.write(f, nil, false); err != nil {
				return err
			}
		}
	case "cp":
		for i := 1; i+1 < len(a); i += 2 {
			b, err := os.ReadFile(a[i])
			if err != nil {
				return err
			}
			if err := p.write(a[i+1], b, false); err != nil {
				return err
			}
		}
	case "cat":
		var out []byte
		if len(a) == 1 && s.in != "" {
			a = append(a, s.in)
		}
		for _, f := range a[1:] {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			out = append(out, b...)
		}
		return p.write(s.out, out, s.add)
	case "echo", "printf":
		t, end := a[1:], "\n"
		plainText := a[0] == "echo"
		for plainText && len(t) > 0 && (t[0] == "-n" || t[0] == "-e" || t[0] == "-ne" || t[0] == "-en" || t[0] == "-E") {
			if strings.Contains(t[0], "n") {
				end = ""
			}
			plainText = !strings.Contains(t[0], "e")
			t = t[1:]
		}
		text := strings.Join(t, " ")
		if a[0] == "printf" {
			end = ""
			if len(t) > 1 {
				text = t[0]
				for _, v := range t[1:] {
					text = strings.Replace(strings.Replace(text, "%d", "%s", 1), "%s", v, 1)
				}
			}
		}
		if !plainText {
			text = escapes.Replace(text)
		}
		return p.write(s.out, []byte(text+end), s.add)
	case "xxd":
		in := s.in
		if len(a) > 2 {
			in = filepath.FromSlash(a[2])
			if !filepath.IsAbs(in) {
				in = filepath.Join(s.dir, in)
			}
		}
		b, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		name := a[1]
		if name == "" && len(a) > 2 {
			name = a[2]
		}
		return p.write(s.out, hexArray(b, name), s.add)
	}
	return nil
}

// hexArray writes a file as a C array, like xxd -i.
func hexArray(b []byte, name string) []byte {
	var o bytes.Buffer
	id := ""
	for i, r := range name {
		if r >= '0' && r <= '9' && i == 0 {
			id = "__"
		}
		if r < 128 && wordRune(r) {
			id += string(r)
		} else {
			id += "_"
		}
	}
	if id != "" {
		fmt.Fprintf(&o, "unsigned char %s[] = {\n", id)
	}
	for i, c := range b {
		switch {
		case i == 0:
			o.WriteString("  ")
		case i%12 == 0:
			o.WriteString(",\n  ")
		default:
			o.WriteString(", ")
		}
		fmt.Fprintf(&o, "0x%02x", c)
	}
	o.WriteString("\n")
	if id != "" {
		fmt.Fprintf(&o, "};\nunsigned int %s_len = %d;\n", id, len(b))
	}
	return o.Bytes()
}

func (p *planner) other(ctx context.Context, s *makeStep) error {
	a, err := findTool(s.args, s.dir)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, a[0], a[1:]...)
	c.Dir = s.dir
	quiet(c)
	c.WaitDelay = 2 * time.Second
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	if s.in != "" {
		f, err := os.Open(s.in)
		if err != nil {
			return err
		}
		defer f.Close()
		c.Stdin = f
	}
	err = c.Run()
	if err != nil {
		t := strings.TrimSpace(bad.String())
		if len(t) > 500 {
			t = "..." + t[len(t)-500:]
		}
		if t != "" {
			err = errors.New(strings.ReplaceAll(t, "\n", " "))
		}
		return err
	}
	if s.out != "" {
		return p.write(s.out, out.Bytes(), s.add)
	}
	return nil
}
