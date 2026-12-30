package main

// The Test tab of the Write page: a calculator in the window, to play a program without the real one. The calculator
// itself is in simcpu.go and simsys.go.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type testView struct {
	open, big bool
	name      string
	path      string // of the .tns that was started
	from      string // "code", "mine", "sdk" or empty: where it came from
	prog      []byte // for starting it again
	run       *simIO // nil when nothing runs
	last      *simIO // its picture stays
	paused    bool
	lines     []note // about the program
	log       textView
	outN      int
	next      bool // the program that is being compiled is wanted here

	pc      map[int]time.Time // keys held on the PC's keyboard
	stuck   map[string]bool   // keys clicked to stay down
	mouse   string            // the key under the mouse button
	clicked time.Time
	touch   uint64 // the finger on the drawn touchpad
	rate    int
	count   int64
	ticked  time.Time
}

// calcKey is a key of the calculator: where it is in the key matrix, and which key of the PC stands for it.
type calcKey struct {
	id       string
	row, col uint32
	pc       []int
}

const onKey = 99

var calcKeys = []calcKey{
	{"esc", 0x1C, 0x80, []int{keyEsc}}, {"tab", 0x1C, 0x200, []int{keyTab}}, {"on", onKey, 0, []int{keyHome}}, {"doc", 0x1C, 0x08, []int{0x72}}, {"menu", 0x1C, 0x20, []int{0x71, 0x5D}},
	{"ctrl", 0x1E, 0x200, []int{0x11}}, {"shift", 0x1E, 0x100, []int{0x10}}, {"var", 0x1A, 0x02, nil}, {"del", 0x1A, 0x200, []int{keyBack, keyDelete}}, {"enter", 0x10, 0x02, []int{keyEnter}},
	{"7", 0x16, 0x80, []int{'7', 0x67}}, {"8", 0x1C, 0x40, []int{'8', 0x68}}, {"9", 0x16, 0x08, []int{'9', 0x69}}, {"(", 0x1A, 0x20, []int{0xDB}}, {")", 0x1A, 0x08, []int{0xDD}},
	{"4", 0x14, 0x80, []int{'4', 0x64}}, {"5", 0x1A, 0x40, []int{'5', 0x65}}, {"6", 0x14, 0x08, []int{'6', 0x66}}, {"*", 0x18, 0x100, []int{0x6A}}, {"/", 0x16, 0x100, []int{0x6F, 0xBF}},
	{"1", 0x12, 0x80, []int{'1', 0x61}}, {"2", 0x1C, 0x10, []int{'2', 0x62}}, {"3", 0x12, 0x08, []int{'3', 0x63}}, {"+", 0x1C, 0x04, []int{0x6B, 0xBB}}, {"-", 0x1A, 0x04, []int{0x6D, 0xBD}},
	{"0", 0x10, 0x80, []int{'0', 0x60}}, {".", 0x1A, 0x10, []int{0xBE, 0x6E}}, {"(-)", 0x10, 0x08, nil}, {"^", 0x18, 0x200, nil}, {"space", 0x10, 0x10, []int{keySpace}},
	// the letters are only on the keyboard
	{"a", 0x18, 0x40, []int{'A'}}, {"b", 0x18, 0x20, []int{'B'}}, {"c", 0x18, 0x10, []int{'C'}}, {"d", 0x18, 0x04, []int{'D'}}, {"e", 0x18, 0x02, []int{'E'}},
	{"f", 0x18, 0x01, []int{'F'}}, {"g", 0x16, 0x40, []int{'G'}}, {"h", 0x16, 0x20, []int{'H'}}, {"i", 0x16, 0x10, []int{'I'}}, {"j", 0x16, 0x04, []int{'J'}},
	{"k", 0x16, 0x02, []int{'K'}}, {"l", 0x16, 0x01, []int{'L'}}, {"m", 0x14, 0x40, []int{'M'}}, {"n", 0x14, 0x20, []int{'N'}}, {"o", 0x14, 0x10, []int{'O'}},
	{"p", 0x14, 0x04, []int{'P'}}, {"q", 0x14, 0x02, []int{'Q'}}, {"r", 0x14, 0x01, []int{'R'}}, {"s", 0x12, 0x40, []int{'S'}}, {"t", 0x12, 0x20, []int{'T'}},
	{"u", 0x12, 0x10, []int{'U'}}, {"v", 0x12, 0x04, []int{'V'}}, {"w", 0x12, 0x02, []int{'W'}}, {"x", 0x12, 0x01, []int{'X'}}, {"y", 0x10, 0x40, []int{'Y'}},
	{"z", 0x10, 0x20, []int{'Z'}}, {",", 0x1E, 0x400, []int{0xBC}},
}

// testDir stands for the calculator's memory.
func (a *app) testDir() string { return filepath.Join(a.bigDir(), "test") }
func (a *app) testDocs() string {
	d := filepath.Join(a.testDir(), "documents")
	os.MkdirAll(d, 0o755)
	return d
}

func (a *app) showTest() {
	a.setPage(1)
	a.mine.open, a.sdk.open, a.test.open = false, false, true
	a.focus = "test"
}

// startable gives a program the tester can run: Lua documents get the app's own Lua engine.
func startable(title string, b []byte) ([]byte, []note, error) {
	if isNative(b) {
		return b, nil, nil
	}
	g, err := luaFrom(b)
	if err != nil {
		return nil, nil, errors.New("only programs for Ndless and documents with a Lua program can be tested")
	}
	l := []note{{text: "This is a document for TI's own Lua. Here the Lua engine of NspireTools plays it, so small things can look different.", kind: 4}}
	if g.basic {
		l = nil
	}
	for _, w := range luaWarnings(g) {
		l = append(l, note{text: "Note: " + w + ".", kind: 3})
	}
	return buildLuaGame(title, g), l, nil
}

// testFile starts a finished .tns.
func (a *app) testFile(f, from string) {
	v := &a.test
	a.stopTest()
	a.showTest()
	v.name, v.path, v.from, v.prog, v.last, v.lines, v.outN = titleOf(f), f, from, nil, nil, nil, 0
	b, err := os.ReadFile(f)
	if err == nil {
		v.prog, v.lines, err = startable(v.name, b)
	}
	if err != nil {
		v.lines = []note{{text: filepath.Base(f) + ": " + err.Error() + ".", kind: 2}}
		v.log.set(v.lines...)
		return
	}
	a.startTest()
}

func (a *app) startTest() {
	v := &a.test
	a.stopTest()
	if v.prog == nil {
		return
	}
	file := asciiOnly(v.name) + ".tns"
	if err := os.WriteFile(filepath.Join(a.testDocs(), file), v.prog, 0o644); err != nil {
		v.lines = []note{{text: "The program cannot be put into the test folder." + blocked(err), kind: 2}}
		v.log.set(v.lines...)
		return
	}
	run := &simIO{began: time.Now(), wake: a.p.wake}
	v.run, v.last, v.paused, v.outN, v.count, v.rate, v.ticked = run, run, false, 0, 0, 0, time.Now()
	for i := range run.screen {
		run.screen[i] = 0xFFFF
	}
	v.pc, v.stuck, v.mouse, v.touch = map[int]time.Time{}, map[string]bool{}, "", 0
	v.log.set(append([]note{{text: "Running " + v.name + ". Play with the keyboard.", kind: 1}}, v.lines...)...)
	prog, root := v.prog, a.testDir()
	go func() {
		code, err := simRun(run, prog, root, "/documents/"+file, nil, false, 0)
		a.post(func() {
			if v.run == run {
				v.run, v.paused = nil, false
				a.testOver(code, err)
			}
		})
	}()
}

var inLine = regexp.MustCompile(`near line (\d+) of ([^\s]+\.\w+)$`)

func (a *app) testOver(code int32, err error) {
	v := &a.test
	n := note{text: v.name + " has ended.", kind: 1}
	if code != 0 {
		n = note{text: fmt.Sprintf("%s has ended and returned %d.", v.name, code), kind: 3}
	}
	var s simStop
	if errors.As(err, &s) {
		n = note{text: v.name + " stopped: " + s.why + ".", kind: 2}
		if v.from == "code" {
			n.line = s.line
		}
		if m := inLine.FindStringSubmatch(s.why); m != nil { // GCC knows the file
			f := ""
			if v.from == "code" && a.srcFile != "" {
				f = filepath.Join(filepath.Dir(a.srcFile), m[2])
			}
			if v.from == "sdk" || a.sdk.proj != "" && a.inProject(a.srcFile) {
				for _, x := range a.sdk.files {
					if strings.EqualFold(filepath.Base(x), m[2]) {
						f = filepath.Join(a.sdk.proj, filepath.FromSlash(x))
					}
				}
			}
			if isFile(f) {
				n.file = f
				fmt.Sscan(m[1], &n.line)
			} else if v.from == "code" && a.srcFile == "" {
				fmt.Sscan(m[1], &n.line)
			}
		}
	} else if err != nil {
		n = note{text: v.name + ": " + err.Error() + ".", kind: 2}
	}
	a.testOutput(true, n)
	if n.kind == 2 {
		a.p.beep(false)
	}
}

// testOutput shows what the program printed.
func (a *app) testOutput(all bool, end ...note) {
	v := &a.test
	if v.last == nil {
		return
	}
	v.last.mu.Lock()
	out := string(v.last.out)
	v.last.mu.Unlock()
	if len(out) == v.outN && !all {
		return
	}
	v.outN = len(out)
	top := []note{}
	if len(end) == 0 {
		top = append(top, note{text: "Running " + v.name + ".", kind: 1})
	}
	top = append(append(top, end...), v.lines...)
	l := strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r", ""), "\n"), "\n")
	if len(l) > 400 {
		l = l[len(l)-400:]
	}
	for _, s := range l {
		if t, ok := strings.CutPrefix(s, "[tester] "); ok {
			top = append(top, note{text: t, kind: 3})
		} else if s != "" {
			top = append(top, note{text: s})
		}
	}
	at := v.log.top
	v.log.set(top...)
	if v.log.top = at; len(end) > 0 {
		v.log.top = 0
	} else if len(l) > 1 {
		v.log.top = 1 << 20
	}
}

func (a *app) stopTest() {
	v := &a.test
	if v.run != nil {
		v.run.quit.Store(true)
		v.run = nil
	}
	v.paused = false
}

// testCode compiles what is in the editor and starts it.
func (a *app) testCode() {
	if a.far != nil || a.sdk.busy != "" {
		return
	}
	a.test.next = true
	a.compile()
}

// tested is called when a program was built. It tells whether the program was wanted for a test.
func (a *app) tested(path, from string) bool {
	if !a.test.next {
		return false
	}
	a.test.next = false
	a.do(func() { a.testFile(path, from) })
	return true
}

func (a *app) testMine() {
	g := a.mine.sel
	switch {
	case g == nil:
	case g.has && (!g.stale || !g.hasSrc):
		a.testFile(g.tns, "mine")
	case g.lang == langProject:
		a.openMine(g)
		a.test.next = true
		a.do(a.buildProject)
	default:
		a.openMine(g)
		a.do(a.testCode)
	}
}

func (a *app) testProject() {
	if a.sdk.busy == "" && a.sdk.proj != "" && a.sdk.tc != nil {
		a.test.next = true
		a.buildProject()
	}
}

// testMade starts what the Convert page made; with several files it asks which.
func (a *app) testMade() {
	l := a.madeAll
	if len(l) == 1 {
		a.testFile(l[0], "convert")
		return
	}
	var names []string
	for i, f := range l {
		if i < 5 {
			names = append(names, fit(titleOf(f), 14, false))
		}
	}
	if len(names) > 0 {
		a.ask("Test", "Which one? Any other .tns can be tested with Open on the Test tab.", append(names, "Cancel"), func(n int) {
			if n >= 0 && n < len(names) {
				a.testFile(l[n], "convert")
			}
		})
	}
}

func (a *app) openTest() {
	if f := a.p.openFiles("Test a program", "Programs|*.tns;*.lua|All files|*.*||", false); len(f) > 0 {
		if langOf(f[0]) == langLua && strings.HasSuffix(strings.ToLower(f[0]), ".lua") {
			a.openThen(f[0], a.testCode)
			return
		}
		a.testFile(f[0], "")
	}
}

func (a *app) testPicture() {
	v := &a.test
	if v.last == nil {
		return
	}
	v.last.mu.Lock()
	s := v.last.screen
	v.last.mu.Unlock()
	m := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for i, p := range s {
		c := rgbOf(p)
		m.Set(i%320, i/320, color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
	}
	f := a.p.saveFile("Save the picture", asciiOnly(v.name)+".png", "Pictures|*.png||", "png")
	if f == "" {
		return
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	n := note{text: "Saved " + f, kind: 1}
	if err := os.WriteFile(f, b.Bytes(), 0o644); err != nil {
		n = note{text: "The picture could not be saved." + blocked(err), kind: 2}
	}
	v.log.set(append([]note{n}, v.log.notes...)...)
}

// testBack goes to where the program came from.
func (a *app) testBack() {
	v := &a.test
	a.stopTest()
	v.big = false
	switch v.from {
	case "mine":
		a.showMine(true)
	case "sdk":
		a.showSDK()
	case "convert":
		a.setPage(0)
	default:
		a.showMine(false)
	}
}

func rgbOf(v uint16) uint32 {
	r, g, b := uint32(v>>11), uint32(v>>5&63), uint32(v&31)
	return (r<<3|r>>2)<<16 | (g<<2|g>>4)<<8 | (b<<3 | b>>2)
}

/* ---- keys ---- */

// testInput takes the keyboard for the program that runs. The function keys stay with the app.
func (a *app) testInput() {
	v, in := &a.test, &a.in
	if in.blur {
		v.pc, v.mouse, v.touch = map[int]time.Time{}, "", 0
	}
	if in.keyUp != 0 {
		if t, ok := v.pc[in.keyUp]; ok {
			k := in.keyUp
			if left := 80*time.Millisecond - time.Since(t); left > 0 { // a game looks at the keys only now and then
				time.AfterFunc(left, func() {
					a.post(func() {
						if v.pc[k] == t {
							delete(v.pc, k)
						}
						a.sendKeys()
					})
				})
			} else {
				delete(v.pc, k)
			}
		}
	}
	if k := in.key; k != 0 && a.live() && a.modal == nil {
		in.key = 0
		switch {
		case k == 0x74: // F5
			a.do(a.startTest)
		case k == 0x75:
			a.do(a.pauseTest)
		case k == 0x73:
			v.big = !v.big
		case k == 0x76:
			a.do(a.testBack)
		case k == 0x77:
			a.do(a.testPicture)
		case k == keyF1 || k == keyF11:
			in.key = k
		case v.run == nil:
			in.key = k
		default:
			if b := v.run.message(); b != nil {
				switch {
				case k == keyEnter || k == keySpace:
					b.pick(v.run, 1)
				case k == keyEsc:
					b.pick(v.run, len(b.buttons))
				case k > '0' && k <= '0'+len(b.buttons):
					b.pick(v.run, k-'0')
				}
				break
			}
			if _, ok := v.pc[k]; !ok {
				v.pc[k] = time.Now()
			}
		}
	}
	in.r = 0
	if in.up && v.mouse != "" {
		if left := 80*time.Millisecond - time.Since(v.clicked); left > 0 && v.mouse != "pad" {
			at := v.clicked
			time.AfterFunc(left, func() {
				a.post(func() {
					if v.clicked == at {
						v.mouse = ""
					}
					a.sendKeys()
				})
			})
		} else {
			v.mouse, v.touch = "", 0
		}
	}
}

func (io *simIO) message() *simBox {
	io.mu.Lock()
	defer io.mu.Unlock()
	if io.box != nil && io.box.answer == 0 {
		return io.box
	}
	return nil
}

func (b *simBox) pick(io *simIO, n int) {
	io.mu.Lock()
	b.answer = n
	io.mu.Unlock()
}

func (k *calcKey) held(v *testView) bool {
	for _, p := range k.pc {
		if _, ok := v.pc[p]; ok {
			return true
		}
	}
	return v.mouse == k.id || v.stuck[k.id]
}

// sendKeys tells the program which keys are down.
func (a *app) sendKeys() {
	v := &a.test
	if v.run == nil {
		return
	}
	var rows [16]uint32
	on := false
	for i := range calcKeys {
		if k := &calcKeys[i]; k.held(v) {
			if k.row == onKey {
				on = true
			} else {
				rows[k.row>>1&15] |= k.col
			}
		}
	}
	for i := range rows {
		v.run.rows[i].Store(rows[i])
	}
	v.run.on.Store(on)
	pad := v.touch
	down := func(k int) int { _, ok := v.pc[k]; return int(b2u(ok)) }
	if dx, dy := down(keyRight)-down(keyLeft), down(keyUp)-down(keyDown); dx != 0 || dy != 0 {
		pad = touchAt(1459+dx*1200, 985+dy*800)
	}
	v.run.pad.Store(pad)
}

func touchAt(x, y int) uint64 {
	return 3<<32 | uint64(max(1, min(2917, x)))<<16 | uint64(max(1, min(1969, y)))
}

func (a *app) pauseTest() {
	v := &a.test
	if v.run != nil {
		v.paused = !v.paused
		v.run.pause.Store(v.paused)
	}
}

/* ---- how it looks ---- */

func (a *app) testScreen(x, y, k int) {
	c, v := a.c, &a.test
	if v.last == nil {
		c.fill(x, y, 320*k, 240*k, 0x15181E)
		for i, t := range []string{"Nothing to test yet", "", "Press Test on Code, My games or Ndless SDK,", "or Open to try a .tns or .lua file."} {
			c.text(x+(320*k-cells(t)*cellW)/2, y+120*k-20+i*11, t, 0x8B96A6)
		}
		return
	}
	v.last.fresh.Store(false)
	v.last.drawn.Store(int64(time.Since(v.last.began)))
	v.last.mu.Lock()
	defer v.last.mu.Unlock()
	for j := range 240 {
		if y+j*k < 0 || y+j*k+k > c.h || x < 0 || x+320*k > c.w {
			break
		}
		row := c.pix[(y+j*k)*c.w+x:][:320*k]
		for i, p := range v.last.screen[j*320 : j*320+320] {
			q := rgbOf(p)
			for n := range k {
				row[i*k+n] = q
			}
		}
		for n := 1; n < k; n++ {
			copy(c.pix[(y+j*k+n)*c.w+x:][:320*k], row)
		}
	}
	if b := v.last.box; b != nil && v.run != nil {
		s := max(1, k-k/3)
		cw := cellW * s
		w := 260 * k
		text := wrap(b.text, (w-16*k)/cw)
		text = text[:min(len(text), 14)]
		h := 18*k + (len(text)*cellH+8)*s + 26*k
		bx, by := x+(320*k-w)/2, y+(240*k-h)/2
		c.fill(bx+2*k, by+2*k, w, h, 0x202020)
		c.fill(bx, by, w, h, 0xF4F4F4)
		c.fill(bx, by, w, 16*k, 0x3A6EA5)
		c.textSize(bx+6*k, by+5*k, fit(b.title, (w-12*k)/cw, false), 0xFFFFFF, s)
		for i, t := range text {
			c.textSize(bx+8*k, by+22*k+i*cellH*s, t, 0x101010, s)
		}
		n := len(b.buttons)
		bw := (w - 8*k - 6*k*n) / n
		for i, t := range b.buttons {
			r := rect4{bx + 7*k + i*(bw+6*k), by + h - 21*k, bw, 16 * k}
			col := uint32(0xD8DDE4)
			if a.over(r) {
				col = 0xB9D7F5
				if a.in.down && b.answer == 0 {
					b.answer = i + 1
				}
			}
			c.fill(r.x, r.y, r.w, r.h, col)
			c.frame(r, 0x505050)
			t = fit(t, (bw-4)/cw, false)
			c.textSize(r.x+(bw-cells(t)*cw)/2, r.y+5*k, t, 0x101010, s)
		}
	}
	if v.paused {
		t := "Paused"
		c.fill(x+140*k-30, y+110*k-8, 40*k+60, 24, 0x101318)
		c.textSize(x+160*k-cells(t)*cellW, y+110*k-3, t, 0xFFFFFF, 2)
	}
}

// testBig fills the window with the calculator's screen.
func (a *app) testBig() {
	c := a.c
	a.testInput()
	c.fill(0, 0, c.w, c.h, 0)
	k := max(1, min(c.w/320, c.h/240))
	a.testScreen((c.w-320*k)/2, (c.h-240*k)/2, k)
	if a.modal == nil && a.in.down && a.in.double {
		a.test.big = false
	}
	if a.test.run == nil && a.test.last != nil && len(a.test.log.notes) > 0 {
		c.fill(0, c.h-24, c.w, 24, 0x101318)
		c.textSize(8, c.h-19, fit(a.test.log.notes[0].text+"   F5 again   F4 normal size", (c.w-16)/cellW/2, false), 0xF0B45A, 2)
	}
	a.sendKeys()
	a.testRate()
}

func (a *app) testRate() {
	v := &a.test
	if v.run != nil {
		if d := time.Since(v.ticked); d >= time.Second {
			n := v.run.frames.Load()
			v.rate, v.count, v.ticked = int(float64(n-v.count)/d.Seconds()+.5), n, time.Now()
		}
	}
	a.testOutput(false)
}

func (a *app) testPage(all rect4) {
	c, l, v := a.c, a.l, &a.test
	r := a.writeTabs(all)
	a.testInput()
	k := max(1, min((r.w-178)/320, (r.h+1)/240))
	if (r.h+1)/240 > k && (r.w-150)/320 > k {
		k++
	}
	lcd := rect4{r.x + r.w - 320*k - 2, r.y - 1, 320*k + 2, 240*k + 2}
	if lcd.y+lcd.h > all.y+all.h+1 {
		lcd.y = all.y + all.h + 1 - lcd.h
	}
	c.fill(lcd.x, lcd.y, lcd.w, lcd.h, l.line)
	a.testScreen(lcd.x+1, lcd.y+1, k)
	if a.over(lcd) && a.in.down {
		a.focus = "test"
	}
	if a.over(lcd) && a.in.double && a.modal == nil {
		v.big = true
	}

	side := rect4{r.x, r.y, r.w - lcd.w - 8, r.h}
	title := "Test"
	if v.name != "" {
		title = "Test: " + v.name
	}
	opt := a.panel(side, title)
	x, y, w := opt.x+6, opt.y+5, opt.w-12
	state, col := "Not running", l.dim
	if v.run != nil {
		state, col = "Running", l.good
		if v.rate > 0 {
			state = fmt.Sprintf("Running  %d pictures/s", v.rate)
		}
		if v.paused {
			state, col = "Paused", l.warn
		}
	}
	c.text(x, y, fit(state, w/cellW, false), col)
	y += 11
	third := (w - 6) / 3
	b := func(i int) rect4 { return rect4{x + i%3*(third+3), y + i/3*20, third, 17} }
	put := func(i int, id, label, hint string, on, main bool, f func()) {
		if a.button(id, b(i), label, "", on, main) {
			a.focus = "test"
			a.do(f)
		}
		if a.over(b(i)) {
			a.hint = hint
		}
	}
	again := "Restart"
	if v.run == nil && v.prog != nil {
		again = "Again"
	}
	put(0, "tagain", again, "Start it from the beginning (F5)", v.prog != nil, true, a.startTest)
	put(1, "tpause", map[bool]string{true: "Go on", false: "Pause"}[v.paused], "Hold the program (F6)", v.run != nil, false, a.pauseTest)
	put(2, "tbig", "Big", "Fill the window with the screen (F4, or double-click it). F4 again brings this back", true, false, func() { v.big = true })
	put(3, "topen", "Open", "Test any .tns with a program for Ndless or a Lua game", true, false, a.openTest)
	put(4, "tpic", "Picture", "Save the screen as a picture (F8)", v.last != nil, false, a.testPicture)
	put(5, "tfiles", "Files", "The test calculator's documents: put level files here, or delete a save. Nothing else can be reached", true, false, func() { a.p.openFolder(a.testDocs()) })
	y += 42

	// the keypad
	rowH := 13
	padH := 34
	if free := opt.y + opt.h - y; free > 330 {
		rowH, padH = 17, 54
	}
	pad := rect4{x + w/4, y, w / 2, padH}
	c.fill(pad.x, pad.y, pad.w, pad.h, l.btnLo)
	c.frame(pad, l.line)
	c.fill(pad.x+pad.w/2-6, pad.y+pad.h/2-4, 12, 8, l.btnHi)
	if a.over(pad) {
		a.hint = "The touchpad. The arrow keys press its edges"
		if a.in.down {
			v.mouse = "pad"
			a.focus = "test"
		}
	}
	if v.mouse == "pad" {
		px, py := max(0, min(pad.w-1, a.mx-pad.x)), max(0, min(pad.h-1, a.my-pad.y))
		v.touch = touchAt(px*2918/pad.w, 1970-py*1970/pad.h)
	}
	a.sendKeys()
	if t := v.run; t != nil {
		if p := t.pad.Load(); p>>32 != 0 {
			c.fill(pad.x+int(p>>16&0xFFFF)*pad.w/2918-2, pad.y+pad.h-1-int(p&0xFFFF)*pad.h/1970-2, 5, 5, l.accentHi)
		}
	}
	y += padH + 4
	for i := range 30 {
		q := &calcKeys[i]
		kw := (w - 8) / 5
		s := rect4{x + i%5*(kw+2), y + i/5*(rowH+2), kw, rowH}
		face, txt := l.btn, l.btnText
		if q.held(v) {
			face, txt = l.accent, l.accText
		} else if a.over(s) {
			face = l.btnHi
		}
		c.fill(s.x+1, s.y+1, s.w-2, s.h-2, face)
		c.frame(s, l.line)
		t := q.id
		if cells(t)*cellW > kw-1 {
			t = map[string]string{"shift": "shf", "enter": "ent", "space": "spc", "menu": "mnu", "ctrl": "ctl"}[t]
		}
		c.text(s.x+(kw-cells(t)*cellW+1)/2, s.y+(rowH-7)/2, t, txt)
		if a.over(s) {
			a.hint = keyHint(q)
			if a.in.down && a.live() {
				a.focus = "test"
				if q.id == "ctrl" || q.id == "shift" {
					if v.stuck == nil {
						v.stuck = map[string]bool{}
					}
					v.stuck[q.id] = !v.stuck[q.id]
				} else {
					v.mouse, v.clicked = q.id, time.Now()
				}
				a.sendKeys()
			}
		}
	}
	y += 6*(rowH+2) + 2
	c.fill(opt.x, y, opt.w, 1, l.btnLo)
	in := rect4{opt.x, y + 1, opt.w, opt.y + opt.h - y - 1}
	if len(v.log.notes) == 0 {
		v.log.set(note{text: "Play a program here before it goes on the calculator. This is an imitation: speed can differ, and what needs TI's own system only works on the real one. F1 tells more.", kind: 4})
	}
	a.view("tlog", in, &v.log)
	a.testRate()
}

func keyHint(k *calcKey) string {
	names := map[int]string{keyEsc: "Esc", keyTab: "Tab", keyHome: "Home", 0x71: "F2", 0x72: "F3", 0x5D: "", 0x11: "Ctrl", 0x10: "Shift", keyBack: "Backspace", keyDelete: "Delete", keyEnter: "Enter", keySpace: "the space bar", 0xDB: "[", 0xDD: "]", 0xBF: "/", 0x6A: "* of the number pad"}
	for _, p := range k.pc {
		if n := names[p]; n != "" {
			t := "The " + k.id + " key. On your keyboard: " + n
			if k.id == "ctrl" || k.id == "shift" {
				t += ". Clicked here, it stays down until you click again"
			}
			return t
		}
	}
	if len(k.pc) == 0 {
		return "The " + k.id + " key. It is only here, not on your keyboard"
	}
	return "The " + k.id + " key"
}

const testHelp = `TESTING PROGRAMS WITHOUT THE CALCULATOR

Press Test on Code (F6), My games or Ndless SDK. The program is compiled and starts here. Test on the Convert page
plays a converted game. Open runs any .tns with a program for Ndless or a Lua game.

KEYS
  Arrow keys      the edges of the touchpad       Letters, numbers   the same
  Enter Esc Tab   the same                        Backspace          del
  Ctrl Shift      the same                        F2 menu   F3 doc   Home on
  The drawn keys work with the mouse. So does the touchpad: hold the mouse button on it and move.
  F5 again   F6 pause   F4 big screen   F7 back to the program   F8 save a picture

WHEN A PROGRAM STOPS
  A mistake that would crash the calculator only stops the program here. The message says what happened and, for C and
  C++, near which line. Click it to go there. What GCC programs print on stdout shows up there, too.

FILES AND SAVES
  The test calculator has documents of its own. Saves stay there. Files opens the folder: put level files or other
  programs into it, or delete a save. A program that is tested cannot reach anything else on this computer.
  To try the shell, test it like any other program. It lists what is in that folder.

WHAT IS DIFFERENT FROM THE REAL ONE
  This is an imitation of the hardware and of Ndless, not of TI's system. Programs that draw with the calculator's own
  functions (ngc.h), open its dialogs with text boxes, or use its math need the real calculator. The tester says so.
  A fast game runs at about the same speed, but a slow one can be faster or slower than on the calculator.
  Always try a finished program on the real calculator before you share it.
`
