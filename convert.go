package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

//go:embed runtime.lua
var runtimeLua string

const (
	screenAuto = iota
	screenMono
	screenColor
)

type options struct {
	combine bool
	screen  int
	outDir  string // empty: next to the input
}

type result struct {
	path     string
	warnings []string
}

// looksColor reports whether a program was written for the colour calculators (84 Plus C, 84 Plus CE).
func looksColor(d []byte) bool {
	ts := tokenize(d)
	lit := func(i int) (int, int) { // plain integer literal at i
		n, k := 0, i
		for k < len(ts) && isDigit(ts[k]) {
			n = n*10 + int(ts[k]-0x30)
			k++
		}
		if k == i {
			return -1, i
		}
		return n, k
	}
	inStr := false
	for i, t := range ts {
		if t == tQuote {
			inStr = !inStr
		}
		if t == tNL || t == tSto {
			inStr = false
		}
		if inStr {
			continue
		}
		if t >= 0xEF41 && t <= 0xEF4F || t == 0xEF65 || t == 0xEF67 || t == 0xEF5B || t >= 0xEF50 && t <= 0xEF59 {
			return true
		}
		if t == 0xE0 || t == 0x93 || t >= 0xA1 && t <= 0xA3 || t == 0x13 {
			a, k := lit(i + 1)
			maxR, maxC := 62, 94
			if t == 0xE0 {
				maxR, maxC = 8, 16
			}
			if a > maxR {
				return true
			}
			if a >= 0 && k < len(ts) && ts[k] == tComma {
				if b, _ := lit(k + 1); b > maxC {
					return true
				}
			}
		}
	}
	return false
}

func tokenTable() string {
	var ks []int
	for t := range tokName {
		ks = append(ks, int(t))
	}
	sort.Ints(ks)
	var b strings.Builder
	b.WriteString("do local function a(i,...) for k,v in ipairs({...}) do if v~=\"\" then DT[i+k-1]=v end end end\n")
	for i := 0; i < len(ks); {
		fmt.Fprintf(&b, "a(%d", ks[i])
		j := i
		for ; j < len(ks) && ks[j]-ks[i] == j-i && j-i < 60; j++ {
			b.WriteString("," + luaBytes(toFont(tokName[Tok(ks[j])])))
		}
		b.WriteString(")\n")
		i = j
	}
	b.WriteString("end")
	return b.String()
}

// dataLua turns lists, strings, pictures and so on into Lua that preloads them.
func dataLua(v TIVar) (string, error) {
	d := v.Data
	key := luaBytes(toFont(v.Name))
	switch v.Type {
	case 0:
		f, ok := tiReal(d)
		if !ok {
			return "", fmt.Errorf("could not read the number")
		}
		k := v.Name
		if k == "θ" {
			k = "TH"
		}
		return fmt.Sprintf("V[%q]=%s", k, luaNum(f)), nil
	case 1:
		if len(d) < 2 || len(d) < 2+9*le16(d) {
			return "", fmt.Errorf("could not read the list")
		}
		var s []string
		for i := 0; i < le16(d); i++ {
			f, ok := tiReal(d[2+9*i:])
			if !ok {
				return "", fmt.Errorf("could not read the list")
			}
			s = append(s, luaNum(f))
		}
		return fmt.Sprintf("L[%s]={k=\"L\",%s}", key, strings.Join(s, ",")), nil
	case 2:
		if len(d) < 2 || len(d) < 2+9*int(d[0])*int(d[1]) {
			return "", fmt.Errorf("could not read the matrix")
		}
		var b strings.Builder
		fmt.Fprintf(&b, "M[%s]={k=\"M\"", key)
		p := 2
		for r := 0; r < int(d[1]); r++ {
			b.WriteString(",{")
			for c := 0; c < int(d[0]); c++ {
				f, ok := tiReal(d[p:])
				if !ok {
					return "", fmt.Errorf("could not read the matrix")
				}
				b.WriteString(luaNum(f) + ",")
				p += 9
			}
			b.WriteString("}")
		}
		return b.String() + "}", nil
	case 3, 4:
		if len(d) < 2 || len(d) < 2+le16(d) || v.Name == "" {
			return "", fmt.Errorf("could not read the text")
		}
		t := "S"
		if v.Type == 3 {
			t = "Y"
			if le16(d) == 0 {
				return "", nil
			}
		}
		return fmt.Sprintf("%s[%s]=%s", t, v.Name, luaBytes(tokBytes(tokenize(d[2:2+le16(d)])))), nil
	case 7:
		if len(d) < 2 || le16(d) != 756 || len(d) < 758 {
			return "", fmt.Errorf("colour pictures are not supported yet")
		}
		var b strings.Builder
		fmt.Fprintf(&b, "PICS[%s]={", v.Name)
		for y := 0; y < 63; y++ {
			fmt.Fprintf(&b, "[%d]={", y)
			for x := 0; x < 96; x++ {
				if d[2+y*12+x/8]&(0x80>>(x%8)) != 0 {
					fmt.Fprintf(&b, "[%d]=12,", x)
				}
			}
			b.WriteString("},")
		}
		return b.String() + "}", nil
	}
	return "", fmt.Errorf("this kind of variable is not used by BASIC programs and was left out")
}

// asmReason explains why a program cannot be converted, or returns "".
func asmReason(v TIVar) string {
	if len(v.Data) < 2 {
		return "the program is damaged"
	}
	body := v.Data[2:]
	if isAsm(body) {
		return "this is an assembly program, which a TI-BASIC program cannot start here. Start its own .tns instead"
	}
	if len(body) > 2 && body[0] == 0x3A && body[1] >= 0x41 && body[1] <= 0x5B {
		return "this is source code for the Axe or Grammer language, not a TI-BASIC program"
	}
	return ""
}

func progBody(v TIVar) []byte {
	n := le16(v.Data)
	b := v.Data[2:]
	if n < len(b) {
		b = b[:n]
	}
	return b
}

// buildLua makes the complete script for a set of programs. roots are the ones a user can start.
func buildLua(title string, roots []string, progs map[string]TIVar, data []TIVar, screen int) (string, []string) {
	color := screen == screenColor
	need := []string{}
	seen := map[string]bool{}
	queue := append([]string{}, roots...)
	var warns []string
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if seen[n] {
			continue
		}
		seen[n] = true
		v, ok := progs[n]
		if !ok {
			warns = append(warns, fmt.Sprintf("calls prgm%s, which was not added. Add its file and convert again", n))
			continue
		}
		if r := asmReason(v); r != "" {
			warns = append(warns, fmt.Sprintf("prgm%s: %s", n, r))
			continue
		}
		need = append(need, n)
		_, calls, _ := compileProgram(n, progBody(v), false)
		queue = append(queue, calls...)
	}
	if screen == screenAuto {
		for _, n := range need {
			if looksColor(progBody(progs[n])) {
				color = true
			}
		}
	}
	var code, init strings.Builder
	for _, n := range need {
		c, _, w := compileProgram(n, progBody(progs[n]), color)
		code.WriteString(c)
		for _, x := range w {
			warns = append(warns, fmt.Sprintf("prgm%s %s", n, x))
		}
	}
	for _, v := range data {
		s, err := dataLua(v)
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: %v", filepath.Base(v.File), err))
		} else if s != "" {
			init.WriteString(s + "\n")
		}
	}
	var names []string
	for _, r := range roots {
		names = append(names, luaBytes(toFont(r)))
	}
	cfg := fmt.Sprintf("local COLOR=%v local TITLE=%s local MAIN={%s}", color, luaBytes([]byte(asciiOnly(title))), strings.Join(names, ","))
	lua := strings.NewReplacer("-- @CONFIG@", cfg, "-- @TOKENS@", tokenTable(), "-- @DATA@", init.String(), "-- @PROGRAMS@", code.String()).Replace(runtimeLua)
	return lua, warns
}

func asciiOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '_'
		}
		return r
	}, s)
}

func safeName(s string) string {
	s = strings.ReplaceAll(s, "θ", "0")
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 || r == utf8.RuneError {
			return '_'
		}
		return r
	}, s)
}

type asmGame struct {
	v    TIVar
	code []byte
}

func isLevelFor(code, body []byte) bool {
	for n := 3; n <= 12 && n <= len(body); n++ {
		if body[n-1] == 0 {
			return false
		}
		if bytes.Contains(code, append(append([]byte{}, body[:n]...), 0)) {
			return true
		}
	}
	return false
}

// looksBasic is false for files that hold data: hardly any of their lines make sense as TI-BASIC.
func looksBasic(body []byte) bool {
	c := &compiler{}
	c.split(tokenize(body))
	_, _, warns := compileProgram("X", body, false)
	bad := 0
	for _, w := range warns {
		if !strings.Contains(w, "not supported") && !strings.Contains(w, "label") {
			bad++
		}
	}
	return bad < 3 || bad*2 < len(c.stmts)
}

// convert reads the files and writes one .tns per startable program, or a single one with a menu.
func convert(files []string, opt options, log func(string)) (made []result) {
	progs := map[string]TIVar{}
	var order []string
	var data []TIVar
	var games []asmGame
	taken := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log(fmt.Sprintf("X  %s: cannot open the file", filepath.Base(f)))
			continue
		}
		if isLuaFile(f) {
			if isTns(f) && isNative(b) {
				log(fmt.Sprintf("!  %s is a program for Ndless already. The shell can start it as it is.", filepath.Base(f)))
				continue
			}
			prog, title, warns, err := luaToNative(f, b)
			if err != nil {
				log(fmt.Sprintf("X  %s: %v.", filepath.Base(f), err))
				continue
			}
			dir := filepath.Dir(f)
			if opt.outDir != "" {
				dir = opt.outDir
			}
			path := filepath.Join(dir, safeName(title)+ndlessMark+".tns")
			for i := 2; taken[strings.ToLower(path)]; i++ {
				path = filepath.Join(dir, fmt.Sprintf("%s %d%s.tns", safeName(title), i, ndlessMark))
			}
			taken[strings.ToLower(path)] = true
			if err := os.WriteFile(path, keepLabel(path, prog), 0o644); err != nil {
				log(fmt.Sprintf("X  Could not save %s. Pick another output folder.%s", path, blocked(err)))
				continue
			}
			log(fmt.Sprintf("OK  %s  (Lua game; needs Ndless)", path))
			for _, w := range warns {
				log("     ! " + w)
			}
			made = append(made, result{path, warns})
			continue
		}
		vars, err := parseTIFile(b, f)
		if err != nil {
			log(fmt.Sprintf("X  %s: %v.", filepath.Base(f), err))
			continue
		}
		for _, v := range vars {
			if v.Type != 5 && v.Type != 6 {
				data = append(data, v)
				continue
			}
			if v.Name == "" || v.Name == "!" || v.Name == "#" {
				continue
			}
			if len(v.Data) >= 2 && isAsm(progBody(v)) {
				code, why := asmCode(progBody(v))
				if why != "" {
					log(fmt.Sprintf("X  %s (prgm%s): %s.", filepath.Base(f), v.Name, why))
				} else {
					games = append(games, asmGame{v, code})
				}
				if _, dup := progs[v.Name]; !dup {
					progs[v.Name] = v
				}
				continue
			}
			if r := asmReason(v); r != "" {
				log(fmt.Sprintf("X  %s (prgm%s): %s.", filepath.Base(f), v.Name, r))
				continue
			}
			if old, dup := progs[v.Name]; dup {
				log(fmt.Sprintf("!  prgm%s is in both %s and %s. Using the last one.", v.Name, filepath.Base(old.File), filepath.Base(f)))
			} else {
				order = append(order, v.Name)
			}
			progs[v.Name] = v
		}
	}
	save := func(dir, name string, b []byte) (string, bool) {
		if opt.outDir != "" {
			dir = opt.outDir
		}
		path := filepath.Join(dir, safeName(name)+".tns")
		if old, err := os.ReadFile(path); err == nil && !madeByUs(old) && !nativeByUs(old) {
			path = filepath.Join(dir, safeName(name)+" (TI-84).tns") // leave someone else's file alone
		}
		for i := 2; taken[strings.ToLower(path)]; i++ { // two games with the same name in one batch
			path = filepath.Join(dir, fmt.Sprintf("%s %d.tns", safeName(name), i))
		}
		taken[strings.ToLower(path)] = true
		if err := os.WriteFile(path, keepLabel(path, b), 0o644); err != nil {
			log(fmt.Sprintf("X  Could not save %s. Pick another output folder.%s", path, blocked(err)))
			return "", false
		}
		return path, true
	}
	// level files are stored as programs; the game that uses them contains the text they begin with
	levels := map[string]bool{}
	for _, g := range games {
		ce := isCE(progBody(g.v))
		extra := filesFor(g, games, data)
		note := ""
		for _, n := range order {
			if isLevelFor(g.code, progBody(progs[n])) {
				levels[n] = true
				extra = append(extra, progs[n])
				note += ", with " + n
			}
		}
		player, kind := playerBin, "assembly game"
		var pack []byte
		var r string
		if ce {
			for i, v := range extra {
				if i < 6 {
					note += map[bool]string{true: ", with ", false: ", "}[i == 0] + v.Name
				} else if i == 6 {
					note += " and more"
				}
			}
			extra = ceFiles(extra)
			player, kind = cePlayerBin, "TI-84 Plus CE game"
			r = ceTooBig(g.code, extra)
			pack = ceData(g.v, g.code, extra)
		} else if r = asmTooBig(g.code, extra); r == "" {
			pack = gameData(g.v.Name, g.code, extra)
		}
		if r != "" {
			log(fmt.Sprintf("X  prgm%s: %s.", g.v.Name, r))
			continue
		}
		if path, ok := save(filepath.Dir(g.v.File), g.v.Name, buildZehn(player, g.v.Name, pack)); ok {
			log(fmt.Sprintf("OK  %s  (%s%s; needs Ndless)", path, kind, note))
			made = append(made, result{path, nil})
		}
	}
	var basic []string
	for _, n := range order {
		if levels[n] {
			continue
		}
		if b := progBody(progs[n]); !looksBasic(b) {
			log(fmt.Sprintf("X  %s (prgm%s): this is a data or level file, not a program. Add it together with the game that uses it.", filepath.Base(progs[n].File), n))
			continue
		}
		basic = append(basic, n)
	}
	order = basic
	if len(order) == 0 {
		if len(games) == 0 && len(data) > 0 {
			log("!  These are only data files. Add the game (.8xp) that uses them too.")
		}
		return
	}
	if len(games) > 0 { // appvars belong to the assembly games
		var rest []TIVar
		for _, v := range data {
			if v.Type != 0x15 {
				rest = append(rest, v)
			}
		}
		data = rest
	}
	// programs that another program calls are helpers, not things to start
	called := map[string]bool{}
	for _, n := range order {
		_, calls, _ := compileProgram(n, progBody(progs[n]), false)
		for _, c := range calls {
			if c != n {
				called[c] = true
			}
		}
	}
	var roots []string
	for _, n := range order {
		if !called[n] {
			roots = append(roots, n)
		}
	}
	if len(roots) == 0 {
		roots = order
	}
	write := func(name string, roots []string) {
		lua, warns := buildLua(name, roots, progs, data, opt.screen)
		path, ok := save(filepath.Dir(progs[roots[0]].File), name, buildTNS(lua))
		if !ok {
			return
		}
		log(fmt.Sprintf("OK  %s", path))
		for i, w := range warns {
			if i == 12 {
				log(fmt.Sprintf("     ...and %d more", len(warns)-12))
				break
			}
			log("     ! " + w)
		}
		made = append(made, result{path, warns})
	}
	if opt.combine && len(roots) > 1 {
		// one document has one screen layout, so colour and black-and-white programs go in separate files
		var mono, color []string
		for _, r := range roots {
			if opt.screen == screenColor || opt.screen == screenAuto && looksColor(progBody(progs[r])) {
				color = append(color, r)
			} else {
				mono = append(mono, r)
			}
		}
		if len(mono) > 0 {
			write("TI84 Programs", mono)
		}
		if len(color) > 0 {
			write("TI84 Color Programs", color)
		}
	} else {
		for _, r := range roots {
			write(r, []string{r})
		}
	}
	return made
}
