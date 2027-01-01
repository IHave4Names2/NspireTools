package main

// File dialogs on Linux: those of the desktop (zenity or kdialog), and one of our own when neither is there.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type fileKind struct {
	name     string
	patterns []string // in lower case, none for all files
}

// fileKinds reads what the app gives: "Name|*.a;*.b|All files|*.*||"
func fileKinds(filter string) (out []fileKind) {
	p := strings.Split(strings.TrimRight(filter, "|"), "|")
	for i := 0; i+1 < len(p); i += 2 {
		k := fileKind{name: p[i]}
		for _, s := range strings.Split(p[i+1], ";") {
			if s != "*.*" && s != "*" && s != "" {
				k.patterns = append(k.patterns, strings.ToLower(s))
			}
		}
		out = append(out, k)
	}
	return
}

func (k fileKind) fits(name string) bool {
	if len(k.patterns) == 0 {
		return true
	}
	for _, p := range k.patterns {
		if ok, _ := filepath.Match(p, strings.ToLower(name)); ok {
			return true
		}
	}
	return false
}

// globs writes the patterns for dialogs that care about big and small letters: *.8xp becomes *.8[xX][pP]
func (k fileKind) globs() string {
	if len(k.patterns) == 0 {
		return "*"
	}
	var out []string
	for _, p := range k.patterns {
		b := ""
		for _, r := range p {
			if u := strings.ToUpper(string(r)); u != string(r) {
				b += "[" + string(r) + u + "]"
			} else {
				b += string(r)
			}
		}
		out = append(out, b)
	}
	return strings.Join(out, " ")
}

const (
	pickOpen = iota
	pickMany
	pickSave
	pickDir
)

type dialog struct {
	mode        int
	title, name string
	kinds       []fileKind
	folder      string
}

// zenity and kdialog give the command for a dialog.
func (d dialog) zenity() []string {
	c := []string{"zenity", "--file-selection", "--title=" + d.title}
	start := strings.TrimSuffix(d.folder, "/") + "/"
	switch d.mode {
	case pickMany:
		c = append(c, "--multiple", "--separator=\n")
	case pickSave:
		c = append(c, "--save", "--confirm-overwrite")
		start += d.name
	case pickDir:
		c = append(c, "--directory")
	}
	c = append(c, "--filename="+start)
	for _, k := range d.kinds {
		c = append(c, "--file-filter="+k.name+" | "+k.globs())
	}
	return c
}

func (d dialog) kdialog() []string {
	var f []string
	for _, k := range d.kinds {
		f = append(f, k.globs()+"|"+strings.ReplaceAll(k.name, "/", "-"))
	}
	c := []string{"kdialog", "--title", d.title}
	switch d.mode {
	case pickDir:
		return append(c, "--getexistingdirectory", d.folder)
	case pickSave:
		return append(c, "--getsavefilename", filepath.Join(d.folder, d.name), strings.Join(f, "\n"))
	case pickMany:
		c = append(c, "--multiple", "--separate-output")
	}
	return append(c, "--getopenfilename", d.folder, strings.Join(f, "\n"))
}

// ask shows the dialog and gives the chosen files.
func (w *window) ask(d dialog) []string {
	if d.folder = w.folder; d.folder == "" || !isDir(d.folder) {
		if d.folder = downloads(); !isDir(d.folder) {
			d.folder, _ = os.UserHomeDir()
		}
	}
	tools := [][]string{d.zenity(), d.kdialog()}
	if strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") {
		tools[0], tools[1] = tools[1], tools[0]
	}
	var out []string
	shown := false
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		text, err := w.during(exec.Command(t[0], t[1:]...))
		var end *exec.ExitError
		if err != nil && (!errors.As(err, &end) || end.ExitCode() != 1) { // 1 is Cancel, all others are trouble
			continue
		}
		shown = true
		for _, l := range strings.Split(text, "\n") {
			if filepath.IsAbs(l) {
				out = append(out, l)
			}
		}
		break
	}
	if !shown {
		out = w.pickHere(d)
	}
	if len(out) > 0 {
		if w.folder = filepath.Dir(out[0]); d.mode == pickDir {
			w.folder = out[0]
		}
	}
	return out
}

// during runs a program and keeps the window alive meanwhile.
func (w *window) during(c *exec.Cmd) (string, error) {
	was := w.busy
	w.busy = true
	defer func() { w.busy = was }()
	var out []byte
	var err error
	ended := make(chan struct{})
	go func() {
		out, err = c.Output()
		close(ended)
	}()
	for {
		select {
		case <-ended:
			return string(out), err
		default:
		}
		if !w.turn(nil, ended) || w.done {
			if c.Process != nil {
				c.Process.Kill()
			}
			return "", nil
		}
	}
}

func (w *window) openFiles(title, filter string, multi bool) []string {
	d := dialog{mode: pickOpen, title: title, kinds: fileKinds(filter)}
	if multi {
		d.mode = pickMany
	}
	return w.ask(d)
}

func (w *window) saveFile(title, name, filter, ext string) string {
	l := w.ask(dialog{mode: pickSave, title: title, name: name, kinds: fileKinds(filter)})
	if len(l) == 0 {
		return ""
	}
	return withExt(l[0], ext)
}

func withExt(f, ext string) string {
	if ext != "" && filepath.Ext(f) == "" {
		f += "." + strings.TrimPrefix(ext, ".")
	}
	return f
}

func (w *window) pickFolder(title string) string {
	if l := w.ask(dialog{mode: pickDir, title: title}); len(l) > 0 {
		return l[0]
	}
	return ""
}

/* ---- our own ---- */

type picker struct {
	dialog
	kind   int
	names  []string // folders end with /
	picked map[int]bool
	at     int
	top    int
	rows   int
	last   time.Time
	over   bool
	sure   string // the file that may be replaced
	note   string
	out    []string
	spots  map[string]rect4
	list   rect4
}

func (w *window) pickHere(d dialog) []string {
	p := &picker{dialog: d}
	p.read()
	was := w.busy
	w.busy, w.picking = true, p
	defer func() { w.busy, w.picking = was, nil }()
	for !p.over && !w.done {
		p.draw(w)
		if !w.turn(nil, nil) {
			break
		}
	}
	return p.out
}

func (p *picker) read() {
	p.names, p.picked, p.at, p.top, p.note = nil, map[int]bool{}, 0, 0, ""
	if p.folder != "/" {
		p.names = append(p.names, "../")
	}
	l, err := os.ReadDir(p.folder)
	if err != nil {
		p.note = "This folder cannot be opened."
	}
	var files []string
	for _, e := range l {
		n := e.Name()
		if strings.HasPrefix(n, ".") {
			continue
		}
		dir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			dir = isDir(filepath.Join(p.folder, n))
		}
		if dir {
			p.names = append(p.names, n+"/")
		} else if p.mode != pickDir && (len(p.kinds) == 0 || p.kinds[p.kind].fits(n)) {
			files = append(files, n)
		}
	}
	low := func(l []string) func(i, j int) bool {
		return func(i, j int) bool { return strings.ToLower(l[i]) < strings.ToLower(l[j]) }
	}
	sort.SliceStable(p.names, low(p.names))
	sort.SliceStable(files, low(files))
	p.names = append(p.names, files...)
}

func (p *picker) enter(dir string) {
	from := filepath.Base(p.folder) + "/"
	p.folder = filepath.Join(p.folder, dir)
	p.read()
	for i, n := range p.names {
		if dir == "../" && n == from {
			p.at = i
		}
	}
}

// choose is the main button or Enter.
func (p *picker) choose() {
	switch p.mode {
	case pickDir:
		p.out, p.over = []string{p.folder}, true
		return
	case pickSave:
		if p.name == "" || strings.Contains(p.name, "/") {
			p.note = "Type a name for the file."
			return
		}
		f := filepath.Join(p.folder, p.name)
		if _, err := os.Stat(f); err == nil && p.sure != f {
			p.sure, p.note = f, "This file is there already. Press Save again to replace it."
			return
		}
		p.out, p.over = []string{f}, true
		return
	}
	var l []string
	for i, n := range p.names {
		if (p.picked[i] || len(p.picked) == 0 && i == p.at) && !strings.HasSuffix(n, "/") {
			l = append(l, filepath.Join(p.folder, n))
		}
	}
	if len(l) == 0 {
		p.open()
		return
	}
	p.out, p.over = l, true
}

// open goes into the marked folder, or takes the marked file.
func (p *picker) open() {
	if p.at >= len(p.names) {
		return
	}
	n := p.names[p.at]
	if strings.HasSuffix(n, "/") {
		p.enter(n)
		return
	}
	if p.mode == pickSave {
		p.name = n
	}
	p.choose()
}

func (p *picker) move(to int) {
	p.at = max(0, min(len(p.names)-1, to))
	p.picked = map[int]bool{}
	if p.at < p.top {
		p.top = p.at
	}
	if p.at >= p.top+p.rows {
		p.top = p.at - p.rows + 1
	}
	if p.mode == pickSave && p.at < len(p.names) && !strings.HasSuffix(p.names[p.at], "/") {
		p.name = p.names[p.at]
	}
}

func (p *picker) event(w *window, e []byte) {
	switch e[0] & 0x7F {
	case 2:
		sym, plain := w.keys.symbol(e[1], le.Uint16(e[28:]))
		switch w.keys.virtualKey(e[1], plain) {
		case keyEsc:
			p.over = true
		case keyEnter:
			if p.mode != pickSave && p.at < len(p.names) && len(p.picked) == 0 && strings.HasSuffix(p.names[p.at], "/") {
				p.open()
			} else {
				p.choose()
			}
		case keyUp:
			p.move(p.at - 1)
		case keyDown:
			p.move(p.at + 1)
		case keyPageUp:
			p.move(p.at - p.rows)
		case keyPageDown:
			p.move(p.at + p.rows)
		case keyBack:
			if r := []rune(p.name); p.mode == pickSave && len(r) > 0 {
				p.name = string(r[:len(r)-1])
			} else if p.mode != pickSave {
				p.enter("../")
			}
		default:
			if r := symRune(sym); p.mode == pickSave && r >= 32 && r != '/' && le.Uint16(e[28:])&(ctrlMask|altMask) == 0 {
				p.name += string(r)
			}
		}
	case 4:
		x, y := int(int16(le.Uint16(e[24:])))/w.scale, int(int16(le.Uint16(e[26:])))/w.scale
		switch e[1] {
		case 4:
			p.top -= 3
		case 5:
			p.top += 3
		case 1:
			if p.list.has(x, y) {
				i := p.top + (y-p.list.y)/12
				if i >= len(p.names) {
					return
				}
				if le.Uint16(e[28:])&ctrlMask != 0 && p.mode == pickMany {
					if len(p.picked) == 0 {
						p.picked[p.at] = true
					}
					p.at, p.picked[i] = i, !p.picked[i]
					if !p.picked[i] {
						delete(p.picked, i)
					}
					return
				}
				twice := i == p.at && time.Since(p.last) < 500*time.Millisecond
				p.last = time.Now()
				p.move(i)
				if twice {
					p.open()
				}
				return
			}
			for n, r := range p.spots {
				if r.has(x, y) {
					switch n {
					case "ok":
						p.choose()
					case "cancel":
						p.over = true
					case "home":
						if h, err := os.UserHomeDir(); err == nil {
							p.folder = h
							p.read()
						}
					case "kind":
						p.kind = (p.kind + 1) % len(p.kinds)
						p.read()
					}
					return
				}
			}
		}
	}
}

func (p *picker) draw(w *window) {
	w.resize()
	c, l := w.a.c, w.a.l
	c.clip = rect4{0, 0, c.w, c.h}
	c.fill(0, 0, c.w, c.h, l.bg)
	r := rect4{8, 8, c.w - 16, c.h - 16}
	c.fill(r.x, r.y, r.w, r.h, l.panel)
	c.frame(r, l.line)
	c.fill(r.x, r.y, r.w, 18, l.bar)
	c.text(r.x+6, r.y+5, fit(p.title, r.w/cellW-2, false), l.barText)
	c.text(r.x+6, r.y+24, fit(p.folder, r.w/cellW-2, true), l.dim)
	p.list = rect4{r.x + 4, r.y + 36, r.w - 8, r.h - 36 - 44}
	p.rows = max(1, p.list.h/12)
	p.top = max(0, min(p.top, len(p.names)-p.rows))
	for i := p.top; i < len(p.names) && i < p.top+p.rows; i++ {
		y, col := p.list.y+(i-p.top)*12, l.text
		if p.picked[i] || len(p.picked) == 0 && i == p.at {
			c.fill(p.list.x, y, p.list.w, 12, l.sel)
			col = l.selText
		}
		icon := "new"
		if strings.HasSuffix(p.names[i], "/") {
			icon = "folder"
		}
		c.icon(p.list.x+3, y+1, icon, col, 1)
		c.text(p.list.x+17, y+2, fit(p.names[i], p.list.w/cellW-4, false), col)
	}
	y := r.y + r.h - 38
	switch {
	case p.note != "":
		c.text(r.x+6, y, fit(p.note, r.w/cellW-2, false), l.warn)
	case p.mode == pickMany:
		c.text(r.x+6, y, "Hold Ctrl to choose more than one.", l.dim)
	}
	if p.mode == pickSave {
		c.text(r.x+6, y+18, fit("Name: "+p.name+"_", (r.w-260)/cellW, true), l.text)
	}
	p.spots = map[string]rect4{}
	x := r.x + r.w - 4
	put := func(id, text string, main bool) {
		n := len([]rune(text))*cellW + 16
		x -= n + 4
		b := rect4{x, y + 13, n, 18}
		bg, fg := l.btn, l.btnText
		if main {
			bg, fg = l.accent, l.accText
		}
		c.fill(b.x, b.y, b.w, b.h, bg)
		c.frame(b, l.line)
		c.text(b.x+8, b.y+5, text, fg)
		p.spots[id] = b
	}
	put("cancel", "Cancel", false)
	put("ok", [4]string{"Open", "Open", "Save", "Choose this folder"}[p.mode], true)
	put("home", "Home", false)
	if len(p.kinds) > 1 && p.mode != pickSave {
		put("kind", "Show: "+p.kinds[p.kind].name, false)
	}
	w.show()
}
