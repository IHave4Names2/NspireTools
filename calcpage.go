package main

// The Calculator page: what is on a connected TI-Nspire CX II, and moving files to and from it.
// Everything that waits for the calculator runs in the background; see job.

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var theBus usbBus // set by usb_windows.go or usb_linux.go

type outgoing struct {
	local, remote string // remote is below the open folder
	update        bool   // only when it is there already
	done          func() // after it arrived
}

type calcView struct {
	bus    usbBus
	link   *calcLink // the background job has it while busy is set
	on     bool
	in     calcInfo
	path   string
	items  []calcFile
	picked map[int]bool
	pivot  int
	top    int
	log    textView

	busy        string
	stop        atomic.Bool
	done, total atomic.Int64
	woken       time.Time

	found   usbFound
	looking bool
	looked  time.Time
	tried   bool      // do not connect again by itself until the cable was out
	again   time.Time // but try once more at this time, when it may only be a program that is open there
	fails   int
	queue   []string
	direct  []outgoing // files with their full place on the calculator
	tell    []note     // shown after they arrived
	asked   bool       // about the permission on Linux

	scanned, scanning bool // the list of games on the Shell page
}

// inbox holds what background work wants done on the interface's own thread.
type inbox struct {
	mu   sync.Mutex
	list []func()
}

func (a *app) post(f func()) {
	a.box.mu.Lock()
	a.box.list = append(a.box.list, f)
	a.box.mu.Unlock()
	a.p.wake()
}

// job runs work in the background. What it returns runs in the interface afterwards. One at a time.
func (a *app) job(label string, work func() func()) {
	v := &a.calc
	if v.busy != "" {
		return
	}
	v.busy = label
	v.stop.Store(false)
	v.done.Store(0)
	v.total.Store(0)
	go func() {
		var after func()
		func() {
			defer func() {
				if r := recover(); r != nil {
					after = func() { a.dropLink(fmt.Errorf("something went wrong in the app: %v", r)) }
				}
			}()
			after = work()
		}()
		a.post(func() { v.busy = ""; after() })
	}()
}

// step shows progress from the background, but not more often than anyone can see.
func (a *app) step(done, total int64) {
	v := &a.calc
	v.done.Store(done)
	v.total.Store(total)
	if now := time.Now(); now.Sub(v.woken) > 40*time.Millisecond {
		v.woken = now
		a.p.wake()
	}
}

// pump runs before every picture: results of background work, and things that start by themselves.
func (a *app) pump() {
	a.box.mu.Lock()
	list := a.box.list
	a.box.list = nil
	a.box.mu.Unlock()
	a.todo = append(a.todo, list...)

	v := &a.calc
	if v.bus == nil || v.busy != "" || a.modal != nil || len(list) > 0 {
		return
	}
	if v.on && len(v.queue) > 0 {
		q := v.queue
		v.queue = nil
		a.do(func() { a.sendFiles(q) })
		return
	}
	if v.on && len(v.direct) > 0 {
		q, tell := v.direct, v.tell
		v.direct, v.tell = nil, nil
		a.do(func() { a.sendNow("/", q, -1, tell) })
		return
	}
	if a.page != 2 && a.page != 3 {
		return
	}
	if v.on && a.page == 3 && !v.scanned && a.active == "" {
		a.do(a.scanCalc)
		return
	}
	if !v.on && v.found.here && (!v.tried || !v.again.IsZero() && time.Now().After(v.again)) && (a.prefs.autoConnect || len(v.queue)+len(v.direct) > 0) {
		a.do(a.connectCalc)
		return
	}
	if !v.looking && time.Since(v.looked) > 1500*time.Millisecond {
		v.looking = true
		go func() {
			var f usbFound
			func() {
				defer func() {
					if r := recover(); r != nil {
						f.all = fmt.Sprint("looking failed: ", r)
					}
				}()
				f = v.bus.find()
			}()
			a.post(func() {
				v.looking, v.looked = false, time.Now()
				v.found = f
				if !f.here {
					v.tried, v.fails, v.again = false, 0, time.Time{}
					if v.on && v.busy == "" {
						a.dropLink(errors.New("the calculator was unplugged"))
						v.tried = false
					}
				}
				if len(v.queue)+len(v.direct) > 0 && !v.on && !f.here {
					v.queue, v.direct = nil, nil
					v.log.set(note{text: "Nothing was sent. Plug the calculator in with its USB cable, turn it on, and send again.", kind: 2})
				}
			})
		}()
	}
}

// notThere explains what to do when Windows does not list the calculator at all.
func (v *calcView) notThere() {
	n := []note{{text: osName + " does not see the calculator.", kind: 2},
		{text: "1. On the calculator, leave the shell (esc) or the game and wait for the home screen. 2. Pull the cable out of both ends. 3. Plug it in again, straight into the computer. 4. Try another cable: many only charge."}}
	if v.found.sick {
		n = []note{{text: "Something is plugged in, but " + osName + " gets no answer from it. This happens when the shell or a game was open while the cable went in.", kind: 2},
			{text: "Leave the shell (esc) or the game, go to the home screen, pull the cable out and plug it in again. If that does not help, press the reset button on the back of the calculator, then install Ndless again if it is gone."}}
	}
	all := v.found.all
	if all == "" {
		all = "still looking"
	}
	v.log.set(append(n, note{text: "Details: " + all + "; version " + version})...)
}

var retryAfter = 4 * time.Second

func (a *app) connectCalc() {
	v := &a.calc
	if v.bus == nil {
		v.log.set(note{text: "Connecting to a calculator only works on Windows and Linux.", kind: 2})
		return
	}
	if v.on || v.busy != "" {
		return
	}
	if !v.found.here {
		v.notThere()
		a.shell.msg = v.log.notes[0]
		v.looked = time.Time{}
		return
	}
	v.tried, v.again = true, time.Time{}
	if v.fails == 0 {
		v.log.set(note{text: "Connecting. This can take some seconds.", kind: 4})
	}
	a.job("Connecting", func() func() {
		step := "opening the cable"
		p, err := v.bus.open()
		var k *calcLink
		var in calcInfo
		var items []calcFile
		if err == nil {
			step = "greeting"
			if k, err = connect(p); err == nil {
				step = "asking for its name"
				if in, err = k.info(); err == nil {
					step = "listing its files"
					items, err = k.list("/")
				}
			}
			if err != nil {
				p.close()
			}
		}
		return func() {
			if err != nil {
				n := []note{{text: "Not connected: " + err.Error() + ".", kind: 2}}
				if isBroken(err) {
					n[0].text = osName + " sees the calculator, but it does not answer. Is a game or the shell open on it? Leave it (esc leaves the shell) and go to the home screen."
					n = append(n, note{text: "The calculator cannot use the cable while a program for Ndless runs. The app keeps trying by itself."},
						note{text: "If it is on the home screen already: pull the cable out, wait a moment, and plug it back in. Close TI's software and browser tabs that use the calculator."})
				} else if errors.Is(err, errTaken) {
					n = append(n, note{text: "A second NspireTools window counts too. The app keeps trying by itself."})
				} else if errors.Is(err, errRights) {
					n = append(n, note{text: "It needs a permission, once. Press Connect to give it."})
					if !v.asked && a.modal == nil {
						v.asked = true
						a.do(a.askRights)
					}
				} else if errors.Is(err, errOtherDriver) {
					n = append(n, note{text: "Press F1 to see what to do about it."})
				}
				if len(v.queue)+len(v.direct) > 0 {
					v.queue, v.direct = nil, nil
					n = append(n, note{text: "Nothing was sent."})
				}
				about := v.found.about
				if about == "" {
					about = "unknown"
				}
				n = append(n, note{text: fmt.Sprintf("Details: %s; %s; %v; version %s", step, about, err, version)})
				v.log.set(n...)
				a.shell.msg = n[0]
				if v.fails++; v.fails == 1 { // the later tries are quiet
					a.finished(false, "")
				}
				if !errors.Is(err, errOtherDriver) && !errors.Is(err, errRights) {
					v.again = time.Now().Add(retryAfter)
				}
				return
			}
			v.link, v.on, v.in, v.scanned, v.fails = k, true, in, false, 0
			if a.page == 3 {
				a.shell.msg = note{text: "Connected to " + in.model() + ".", kind: 1}
			}
			a.showFolder("/", items)
			v.log.set(note{text: "Connected to " + in.model() + ".", kind: 1}, note{text: "Drag .tns files into this screen to send them."})
		}
	})
}

var errOtherDriver = errors.New(osName + " does not let this app use the calculator, because it has another driver")

// errRights: Linux only lets the administrator use the calculator until a rule allows it.
var errRights = errors.New("Linux does not let this app use the calculator yet")

// askRights offers to add the rule that lets everyone at this computer use the calculator.
func (a *app) askRights() {
	v := &a.calc
	b, ok := v.bus.(interface {
		command() string
		allow() error
	})
	if !ok {
		return
	}
	a.ask("Permission", "Linux keeps the USB cable of the calculator to the administrator until a rule allows it for you.\n\nNspireTools can add that rule now, once and for always. Your computer asks for your password; NspireTools does not see it.", []string{"Allow", "Copy command", "Not now"}, func(n int) {
		switch n {
		case 0:
			v.log.set(note{text: "Waiting for your password...", kind: 4})
			go func() {
				err := b.allow()
				a.post(func() {
					if err != nil {
						v.log.set(note{text: "No permission yet: " + err.Error() + ".", kind: 2}, note{text: "You can also do it in a terminal: press Connect, then Copy command, and paste it there."})
						return
					}
					v.log.set(note{text: "Allowed. Connecting...", kind: 1})
					v.fails, v.asked = 0, false
					a.do(a.connectCalc)
				})
			}()
		case 1:
			a.p.setClipboard(b.command())
			v.log.set(note{text: "Copied. Paste it in a terminal, then press Connect."})
		}
	})
}

func (in calcInfo) model() string {
	s := "TI-Nspire CX II"
	if in.cas {
		s += " CAS"
	}
	return s
}

// dropLink forgets the connection after something went wrong, or because it is no longer wanted.
func (a *app) dropLink(err error) {
	v := &a.calc
	if v.link != nil {
		v.link.p.close()
	}
	v.scanned, v.scanning = false, false
	v.link, v.on, v.items, v.picked, v.path, v.queue, v.direct, v.tried = nil, false, nil, map[int]bool{}, "/", nil, nil, true
	v.again = time.Time{}
	if err != nil {
		v.again = time.Now().Add(retryAfter)
		a.shell.msg = note{text: "Disconnected from the calculator: " + err.Error() + ".", kind: 2}
		v.log.set(note{text: "Disconnected: " + err.Error() + ".", kind: 2}, note{text: "The app tries again by itself. If that does not help, leave the shell or game that is open on the calculator, or pull the cable out and plug it back in."})
	}
}

func (a *app) showFolder(path string, items []calcFile) {
	v := &a.calc
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].dir != items[j].dir {
			return items[i].dir
		}
		return strings.ToLower(items[i].name) < strings.ToLower(items[j].name)
	})
	if path != v.path {
		v.top = 0
	}
	v.path, v.items, v.picked, v.pivot = path, items, map[int]bool{}, -1
}

// with runs work on the calculator and then shows the open folder again. work reports in notes.
func (a *app) with(label string, work func(k *calcLink) ([]note, error)) {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	k, path := v.link, v.path
	a.job(label, func() func() {
		n, err := work(k)
		var items []calcFile
		in := v.in
		if !isBroken(err) {
			var e error
			if in, e = k.info(); e == nil {
				items, e = k.list(path)
			}
			if err == nil {
				err = e
			} else if isBroken(e) {
				err = e
			}
		}
		return func() {
			if isBroken(err) {
				a.dropLink(err)
				v.log.set(append(v.log.notes, n...)...)
				a.finished(false, "")
				return
			}
			if err != nil {
				n = append([]note{{text: "X  " + err.Error() + ".", kind: 2}}, n...)
			}
			v.in = in
			a.showFolder(path, items)
			if len(n) > 0 {
				v.log.set(n...)
			}
		}
	})
}

func (a *app) openCalcFolder(path string) {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	k := v.link
	a.job("Opening "+shownPath(path), func() func() {
		items, err := k.list(path)
		return func() {
			if isBroken(err) {
				a.dropLink(err)
			} else if err != nil {
				v.log.set(note{text: "X  " + err.Error() + ".", kind: 2})
			} else {
				a.showFolder(path, items)
			}
		}
	})
}

func joinCalc(dir, name string) string { return strings.TrimSuffix(dir, "/") + "/" + name }
func upCalc(p string) string {
	if i := strings.LastIndexByte(p, '/'); i > 0 {
		return p[:i]
	}
	return "/"
}
func shownPath(p string) string {
	if p == "/" || p == "" {
		return "My Documents"
	}
	return "My Documents" + p
}

func size(n uint64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

/* ---- sending ---- */

func isLuaFile(f string) bool { return isTns(f) || strings.EqualFold(filepath.Ext(f), ".lua") }
func isTns(f string) bool     { return strings.EqualFold(filepath.Ext(f), ".tns") }

// toCalc goes to the Calculator page and sends as soon as there is a connection.
func (a *app) toCalc(files []string) {
	a.calc.queue = append(a.calc.queue, files...)
	a.getReady()
}

// toCalcAt sends files to fixed places, replacing what is there.
func (a *app) toCalcAt(files []outgoing, tell []note) {
	a.calc.direct, a.calc.tell = append(a.calc.direct, files...), tell
	a.getReady()
}

func (a *app) getReady() {
	v := &a.calc
	if a.page != 2 && !(a.page == 3 && v.on) { // the Shell page shows its own progress
		a.setPage(2)
	}
	if v.scanning {
		v.stop.Store(true)
	}
	if v.bus == nil {
		v.queue, v.direct = nil, nil
		v.log.set(note{text: "Sending to a calculator only works on Windows and Linux.", kind: 2})
		return
	}
	if !v.on {
		v.tried, v.looked = false, time.Time{}
		if v.busy == "" {
			v.log.set(note{text: "Looking for the calculator...", kind: 4})
		}
	}
}

// gather lists the .tns files to send; folders keep their shape.
func gather(paths []string) (out []outgoing, skipped int) {
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			skipped++
			continue
		}
		if !st.IsDir() {
			if isTns(p) {
				out = append(out, outgoing{local: p, remote: filepath.Base(p)})
			} else {
				skipped++
			}
			continue
		}
		root := filepath.Dir(p)
		filepath.WalkDir(p, func(f string, d os.DirEntry, err error) error {
			if err != nil || len(out) >= 5000 {
				return nil
			}
			if d.Type().IsRegular() && isTns(f) {
				if rel, err := filepath.Rel(root, f); err == nil {
					out = append(out, outgoing{local: f, remote: filepath.ToSlash(rel)})
				}
			}
			return nil
		})
	}
	return
}

func (a *app) sendFiles(paths []string) {
	v := &a.calc
	list, skipped := gather(paths)
	if len(list) == 0 {
		v.log.set(note{text: "The calculator only takes .tns files. Convert or compile the others first.", kind: 2})
		return
	}
	need, there := uint64(0), map[string]bool{}
	for _, o := range list {
		if st, err := os.Stat(o.local); err == nil {
			need += uint64(st.Size())
		}
		first, _, _ := strings.Cut(o.remote, "/")
		for _, it := range v.items {
			if strings.EqualFold(it.name, first) {
				there[it.name] = true
			}
		}
	}
	if v.in.total > 0 && need > v.in.free {
		v.log.set(note{text: fmt.Sprintf("Not enough room: this needs %s and the calculator has %s free.", size(need), size(v.in.free)), kind: 2})
		return
	}
	start := func() { a.sendNow(v.path, list, skipped, nil) }
	if len(there) == 0 {
		start()
		return
	}
	var names []string
	for n := range there {
		names = append(names, n)
	}
	sort.Strings(names)
	what := names[0] + " is"
	if len(names) > 1 {
		what = fmt.Sprintf("%s and %d more are", names[0], len(names)-1)
	}
	a.ask("Replace?", what+" already on the calculator, in "+shownPath(v.path)+".\n\nReplace with the files from this computer?", []string{"Replace", "Cancel"}, func(n int) {
		if n == 0 {
			start()
		} else {
			v.log.set(note{text: "Nothing was sent.", kind: 4})
		}
	})
}

func (a *app) sendNow(base string, list []outgoing, skipped int, tell []note) {
	v := &a.calc
	total := int64(0)
	for _, o := range list {
		if st, err := os.Stat(o.local); err == nil {
			total += st.Size()
		}
	}
	a.with("Sending "+plural(len(list), "file"), func(k *calcLink) (n []note, err error) {
		made := map[string]bool{}
		sent, before := 0, int64(0)
		for _, o := range list {
			if v.stop.Load() {
				n = append(n, note{text: "Stopped.", kind: 3})
				break
			}
			data, e := os.ReadFile(o.local)
			if e != nil {
				n = append(n, note{text: "X  " + filepath.Base(o.local) + " cannot be read.", kind: 2})
				continue
			}
			if o.update {
				at, there := joinCalc(base, o.remote), false
				items, e := k.list(upCalc(at))
				if isBroken(e) {
					return n, e
				}
				for _, it := range items {
					there = there || strings.EqualFold(joinCalc(upCalc(at), it.name), at)
				}
				if !there {
					before += int64(len(data))
					continue
				}
			}
			for i, c := range o.remote { // folders on the way; one that is there already is fine
				if d := o.remote[:i]; c == '/' && !made[d] {
					made[d] = true
					if e := k.mkdir(joinCalc(base, d)); isBroken(e) {
						return n, e
					}
				}
			}
			e = k.send(joinCalc(base, o.remote), data, func(at int) { a.step(before+int64(at), total) })
			before += int64(len(data))
			if isBroken(e) {
				return append(n, note{text: "X  " + o.remote + " was not sent completely.", kind: 2}), e
			} else if e != nil {
				n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
				continue
			}
			sent++
			if o.done != nil {
				a.post(o.done)
			}
			n = append(n, note{text: "OK " + o.remote})
		}
		head := note{text: "Sent " + plural(sent, "file") + " to " + shownPath(base) + ".", kind: 1}
		if skipped < 0 {
			head.text = "Sent " + plural(sent, "file") + " to the calculator."
		}
		if sent == 0 {
			head.kind = 2
		}
		word := head
		if sent > 0 && len(tell) > 0 {
			word.text += " " + tell[0].text
		}
		for _, x := range n {
			if x.kind == 2 {
				word = x
			}
		}
		a.post(func() { a.shell.msg = word })
		if skipped > 0 {
			n = append(n, note{text: plural(skipped, "file") + " left out: the calculator only takes .tns files.", kind: 3})
		}
		a.post(func() { a.finished(sent > 0, "") })
		if sent > 0 {
			n = append(append([]note{}, tell...), n...)
		}
		return append([]note{head}, n...), nil
	})
}

/* ---- fetching, deleting, renaming ---- */

func (a *app) pickedItems() (out []calcFile) {
	for i, it := range a.calc.items {
		if a.calc.picked[i] {
			out = append(out, it)
		}
	}
	return
}

// freeName gives a file name in dir that is not used yet.
func freeName(dir, name string) string {
	name = strings.TrimRight(safeName(name), ". ")
	if name == "" {
		name = "file"
	}
	ext := filepath.Ext(name)
	p := filepath.Join(dir, name)
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	return p
}

func (a *app) fetchPicked() {
	v := &a.calc
	list := a.pickedItems()
	if len(list) == 0 || v.busy != "" {
		return
	}
	dir, one := "", ""
	if len(list) == 1 && !list[0].dir {
		one = a.p.saveFile("Save the file from the calculator", safeName(list[0].name), "TI-Nspire files|*.tns|All files|*.*||", "tns")
		if one == "" {
			return
		}
		dir = filepath.Dir(one)
	} else if dir = a.p.pickFolder("Choose where to save the files from the calculator"); dir == "" {
		return
	}
	base := v.path
	a.with("Saving to the computer", func(k *calcLink) (n []note, err error) {
		saved, before, total := 0, int64(0), int64(0)
		for _, it := range list {
			total += it.size
		}
		var get func(path string, it calcFile, to string, depth int) error
		get = func(path string, it calcFile, to string, depth int) error {
			if v.stop.Load() {
				return nil
			}
			if it.dir {
				items, e := k.list(path)
				if e != nil {
					return e
				}
				if e = os.MkdirAll(to, 0o755); e != nil {
					return fmt.Errorf("%s cannot be made", to)
				}
				for _, x := range items {
					total += x.size
				}
				for _, x := range items {
					if depth > 20 {
						break
					}
					if e = get(joinCalc(path, x.name), x, freeName(to, x.name), depth+1); isBroken(e) {
						return e
					} else if e != nil {
						n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
					}
				}
				return nil
			}
			b, e := k.receive(path, func(at int) { a.step(before+int64(at), total) })
			before += it.size
			if e != nil {
				return e
			}
			if e = os.WriteFile(to, b, 0o644); e != nil {
				return fmt.Errorf("%s cannot be saved in %s", filepath.Base(to), filepath.Dir(to))
			}
			saved++
			n = append(n, note{text: "OK " + to})
			return nil
		}
		for _, it := range list {
			to := one
			if to == "" {
				to = freeName(dir, it.name)
			}
			if e := get(joinCalc(base, it.name), it, to, 0); isBroken(e) {
				return n, e
			} else if e != nil {
				n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
			}
		}
		head := note{text: "Saved " + plural(saved, "file") + " in " + dir + ".", kind: 1}
		if saved == 0 {
			head.kind = 2
		}
		if v.stop.Load() {
			n = append(n, note{text: "Stopped.", kind: 3})
		}
		a.post(func() { a.finished(saved > 0, dir) })
		return append([]note{head}, n...), nil
	})
}

// labelPicked takes a game off the calculator to the Shell page. Send there puts it back in its place.
func (a *app) labelPicked() {
	v := &a.calc
	list := a.pickedItems()
	if len(list) != 1 || v.busy != "" {
		return
	}
	it, from := list[0], joinCalc(v.path, list[0].name)
	for i, g := range a.shell.games { // the shell's list knows it: nothing has to be read
		if g.remote == from && (g.sure || g.fresh) {
			a.setPage(3)
			a.chooseGame(i)
			a.shell.msg = note{text: "Change the label, then press Send labels. The game itself is not copied or changed.", kind: 4}
			return
		}
	}
	k := v.link
	a.job("Reading "+it.name, func() func() {
		b, err := k.receive(from, func(at int) { a.step(int64(at), it.size) })
		return func() {
			if isBroken(err) {
				a.dropLink(err)
				return
			}
			from, name := from, it.name
			if err == nil && isShell(b) {
				err = fmt.Errorf("%s is the shell itself", it.name)
			} else if err == nil && !isNative(b) { // a Lua game gets a version of its own for the shell
				if b, _, _, err = luaToNative(it.name, b); err != nil {
					err = fmt.Errorf("%s cannot start from the shell: %v", it.name, err)
				}
				from, name = ndlessName(from), ndlessName(name)
			}
			if err == nil && name == it.name { // a game: only its label matters
				a.shell.goal, v.scanned = from, false
				a.setPage(3)
				return
			}
			var dir string
			if err == nil {
				dir, err = os.MkdirTemp("", "NspireTools")
			}
			f := filepath.Join(dir, strings.TrimRight(safeName(name), ". "))
			if err == nil {
				err = os.WriteFile(f, b, 0o644)
			}
			if err != nil {
				v.log.set(note{text: "X  " + err.Error() + ".", kind: 2})
				return
			}
			for i, g := range a.shell.games { // the same one again
				if g.remote == from && !g.dirty {
					a.shell.games = append(a.shell.games[:i:i], a.shell.games[i+1:]...)
					break
				}
			}
			if a.addGame(f, from, true) {
				a.setPage(3)
				g := a.shell.current()
				g.unsent, g.fresh = true, true
				a.shell.msg = note{text: "This is the Lua game made ready for the shell. Paint its label, then press Send. The original stays.", kind: 4}
			}
		}
	})
}

func (a *app) deletePicked() {
	v := &a.calc
	list := a.pickedItems()
	if len(list) == 0 || v.busy != "" {
		return
	}
	what, folders := "", 0
	for i, it := range list {
		if i < 5 {
			what += it.name + "\n"
		} else if i == 5 {
			what += fmt.Sprintf("and %d more\n", len(list)-5)
		}
		if it.dir {
			folders++
		}
	}
	if folders > 0 {
		what += "\nEverything inside the " + map[bool]string{true: "folder", false: "folders"}[folders == 1] + " goes too."
	}
	base := v.path
	a.ask("Delete from the calculator?", strings.TrimRight(what, "\n")+"\n\nThis cannot be undone.", []string{"Delete", "Cancel"}, func(n int) {
		if n != 0 {
			return
		}
		a.with("Deleting", func(k *calcLink) (n []note, err error) {
			gone := 0
			var kill func(path string, dir bool, depth int) error
			kill = func(path string, dir bool, depth int) error {
				if !dir {
					e := k.delete(path)
					if e == nil {
						gone++
					}
					return e
				}
				items, e := k.list(path)
				if e != nil {
					return e
				}
				for _, x := range items {
					if depth > 20 {
						break
					}
					if e = kill(joinCalc(path, x.name), x.dir, depth+1); e != nil {
						return e
					}
				}
				if e = k.rmdir(path); e == nil {
					gone++
				}
				return e
			}
			for i, it := range list {
				a.step(int64(i), int64(len(list)))
				if e := kill(joinCalc(base, it.name), it.dir, 0); isBroken(e) {
					return n, e
				} else if e != nil {
					n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
				}
			}
			return append([]note{{text: "Deleted " + plural(gone, "item") + ".", kind: 1}}, n...), nil
		})
	})
}

// askName opens a small window with one line to fill in.
func (a *app) askName(title, text, start, button string, then func(string)) {
	e := newEdit(true)
	e.maxSize = 80
	e.set(start)
	a.ask(title, text, []string{button, "Cancel"}, func(n int) {
		s := strings.TrimSpace(e.String())
		if n != 0 || s == "" || s == start {
			return
		}
		if strings.ContainsAny(s, `/\:*?"<>|`) || strings.Trim(s, ".") == "" {
			a.sdk.msg = note{text: `A name cannot contain / \ : * ? " < > |`, kind: 2}
			a.calc.log.set(note{text: `X  A name cannot contain / \ : * ? " < > |`, kind: 2})
			return
		}
		then(s)
	})
	a.modal.entry = e
	a.focus = "entry"
	e.anchor, e.cur = tpos{}, e.end()
}

func (a *app) newCalcFolder() {
	base := a.calc.path
	a.askName("New folder", "Name of the new folder in "+shownPath(base)+":", "", "Create", func(s string) {
		a.with("Making a folder", func(k *calcLink) ([]note, error) {
			if err := k.mkdir(joinCalc(base, s)); err != nil {
				return nil, err
			}
			return []note{{text: "Made the folder " + s + ".", kind: 1}}, nil
		})
	})
}

func (a *app) renamePicked() {
	list := a.pickedItems()
	if len(list) != 1 {
		return
	}
	it, base, ext := list[0], a.calc.path, ""
	old := it.name
	if !it.dir && isTns(old) {
		ext = old[len(old)-4:]
		old = old[:len(old)-4]
	}
	a.askName("Rename", "New name for "+it.name+":", old, "Rename", func(s string) {
		if ext != "" && !isTns(s) {
			s += ext
		}
		for _, x := range a.calc.items {
			if strings.EqualFold(x.name, s) && x.name != it.name {
				a.calc.log.set(note{text: "X  " + x.name + " is already there.", kind: 2})
				return
			}
		}
		a.with("Renaming", func(k *calcLink) ([]note, error) {
			if err := k.rename(joinCalc(base, it.name), joinCalc(base, s)); err != nil {
				return nil, err
			}
			return []note{{text: "Renamed to " + s + ".", kind: 1}}, nil
		})
	})
}

func (a *app) takeScreen() {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	k := v.link
	a.job("Reading the screen", func() func() {
		pic, err := k.screen(func(d, t int) { a.step(int64(d), int64(t)) })
		return func() {
			if isBroken(err) {
				a.dropLink(err)
				return
			} else if err != nil {
				v.log.set(note{text: "X  " + err.Error() + ".", kind: 2})
				return
			}
			if a.modal != nil {
				return
			}
			a.ask("Screen of the calculator", "", []string{"Save", "Close"}, func(n int) {
				if n == 0 {
					a.savePicture(pic)
				}
			})
			a.modal.pic = pic
		}
	})
}

func (a *app) savePicture(p *screenPic) {
	f := a.p.saveFile("Save the picture", "calculator.png", "Pictures|*.png||", "png")
	if f == "" {
		return
	}
	m := image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	for i, c := range p.pix {
		m.Set(i%p.w, i/p.w, color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
	}
	w, err := os.Create(f)
	if err == nil {
		err = png.Encode(w, m)
		if e := w.Close(); err == nil {
			err = e
		}
	}
	if err != nil {
		a.calc.log.set(note{text: "X  The picture could not be saved there.", kind: 2})
		return
	}
	a.calc.log.set(note{text: "Saved " + f, kind: 1})
}

/* ---- Calculator ---- */

func (a *app) calcPage(r rect4) {
	c, l, v := a.c, a.l, &a.calc
	side := max(170, min(230, r.w*32/100))
	logH := max(56, min(r.h*24/100, r.h-214))
	list := rect4{r.x, r.y, r.w - side - 9, r.h - logH - 9}
	opt := rect4{list.x + list.w + 7, r.y, side, list.h}
	free := v.on && v.busy == ""

	title := "Calculator"
	if v.on {
		title = shownPath(v.path)
	}
	in := a.panel(list, fit(title, (list.w-116)/cellW, true))
	if v.on && a.button("calcup", rect4{in.x + in.w - 34, in.y - 12, 32, 12}, "Up", "", free && v.path != "/", false) {
		a.do(func() { a.openCalcFolder(upCalc(v.path)) })
	}
	if v.on && a.button("calcfresh", rect4{in.x + in.w - 88, in.y - 12, 52, 12}, "Refresh", "", free, false) {
		a.do(a.refreshCalc)
	}
	btns := rect4{in.x, in.y + in.h - 25, in.w, 25}
	rows := rect4{in.x, in.y, in.w - 7, in.h - 26}
	c.fill(btns.x, btns.y, btns.w, 1, l.btnLo)
	a.calcRows(rows, free)
	c.within(btns, func() {
		n := len(v.picked)
		bw := (btns.w - 25) / 4
		at := func(i int) rect4 { return rect4{btns.x + 5 + i*(bw+5), btns.y + 4, bw, 18} }
		if a.button("calcget", at(0), "Save to PC", "save", free && n > 0, false) {
			a.do(a.fetchPicked)
		}
		if a.button("calcnew", at(1), "New folder", "folder", free, false) {
			a.do(a.newCalcFolder)
		}
		if a.button("calcname", at(2), "Rename", "new", free && n == 1, false) {
			a.do(a.renamePicked)
		}
		if a.button("calcdel", at(3), "Delete", "clear", free && n > 0, false) {
			a.do(a.deletePicked)
		}
	})

	in = a.panel(opt, "TI-Nspire CX II")
	x, y, w := in.x+7, in.y+6, in.w-14
	bottom := in.y + in.h
	line := func(s string, col uint32) {
		c.text(x, y, fit(s, w/cellW, false), col)
		y += 11
	}
	if v.on {
		c.calculator(x, y, l.front, l.line, l.key)
		c.text(x+17, y, fit(v.in.name, (w-17)/cellW, false), l.text)
		c.text(x+17, y+10, fit(strings.TrimPrefix(v.in.model(), "TI-Nspire "), (w-17)/cellW, false), l.dim)
		y += 23
		line("OS "+v.in.os, l.dim)
		if t := batteryText(v.in); t != "" {
			line(t, l.dim)
		}
		if v.in.total > 0 {
			used := v.in.total - min(v.in.free, v.in.total)
			bar := rect4{x, y, w, 9}
			c.fill(bar.x, bar.y, bar.w, bar.h, l.curLine)
			c.fill(bar.x, bar.y, int(uint64(bar.w)*used/v.in.total), bar.h, l.accent)
			c.frame(bar, l.line)
			y += 13
			line(size(v.in.free)+" free of "+size(v.in.total), l.dim)
		}
	} else {
		t := "Plug the calculator in with its USB cable and turn it on."
		switch {
		case v.bus == nil:
			t = "Connecting to a calculator only works on Windows and Linux."
		case v.busy != "":
			t = "Connecting..."
		case v.found.here:
			t = "The calculator is plugged in. Close TI's software first if it is open."
			if v.fails > 0 {
				t = "The calculator is plugged in but does not answer. Leave the shell (esc) or the game that is open on it. The app keeps trying."
			}
		case v.found.sick:
			t = "Something is plugged in, but " + osName + " gets no answer from it. Leave the shell (esc) or the game on the calculator, then plug the cable in again."
		case v.found.old:
			t = "This is an older TI-Nspire. The app can only connect to a CX II."
		}
		for _, s := range wrap(t, w/cellW) {
			line(s, l.text)
		}
	}
	half := (w - 4) / 2
	if v.on {
		row := bottom - 23
		if a.button("calcshot", rect4{x, row, half, 18}, "Screen", "window", free, false) {
			a.do(a.takeScreen)
		}
		if a.over(rect4{x, row, half, 18}) {
			a.hint = "Take a picture of the calculator's screen"
		}
		if a.button("calcoff", rect4{x + half + 4, row, w - half - 4, 18}, "Disconnect", "", free, false) {
			a.do(func() { a.dropLink(nil); v.log.set(note{text: "Disconnected. You can pull the cable out.", kind: 4}) })
		}
		bottom -= 22
		one := a.pickedItems()
		e := rect4{x, bottom - 23, half, 18}
		if a.button("calcedit", e, "Edit", "new", free && len(one) == 1 && !one[0].dir, false) {
			a.do(a.editPicked)
		}
		if a.over(e) {
			a.hint = "Open this file here. Save puts it back in its place"
		}
		b := rect4{x + half + 4, bottom - 23, w - half - 4, 18}
		if a.button("calclabel", b, "Label", "pen", free && len(one) == 1 && !one[0].dir && isTns(one[0].name), false) {
			a.do(a.labelPicked)
		}
		if a.over(b) {
			a.hint = "Give this game a picture for the shell"
		}
	}
	if v.on {
		bottom -= 22
		b, back := rect4{x, bottom - 23, half, 18}, rect4{x + half + 4, bottom - 23, w - half - 4, 18}
		if a.button("calcbackup", b, "Back up", "save", free, false) {
			a.do(a.backUp)
		}
		if a.over(b) {
			a.hint = "Save every file of the calculator in one .zip on this computer"
		}
		if a.button("calcrestore", back, "Restore", "", free, false) {
			a.do(a.restore)
		}
		if a.over(back) {
			a.hint = "Put the files of a backup back on the calculator"
		}
	}
	top := max(y+4, bottom-28-40)
	big := rect4{x, top, w, max(18, bottom-28-top)}
	switch {
	case v.busy != "" && v.on && v.total.Load() > 0:
		if a.button("calcstop", big, "Stop", "", !v.stop.Load(), true) {
			v.stop.Store(true)
		}
		if a.over(big) {
			a.hint = "Stops after the file that is on its way"
		}
	case v.on:
		if a.button("calcsend", big, "Send files", "play", free, true) {
			a.do(a.sendDialog)
		}
	default:
		if a.button("calcon", big, "Connect", "play", v.bus != nil && v.busy == "", true) {
			v.asked = false
			a.do(a.connectCalc)
		}
	}

	in = a.panel(rect4{r.x, r.y + r.h - logH, r.w - 2, logH - 2}, "Messages")
	if v.busy == "" {
		a.view("calclog", in, &v.log)
		a.copyButton("copycalc", in, &v.log)
		return
	}
	c.text(in.x+8, in.y+8, fit(v.busy+"...", (in.w-16)/cellW, false), l.text)
	if total := v.total.Load(); total > 0 {
		done := min(v.done.Load(), total)
		bar := rect4{in.x + 8, in.y + 20, in.w - 16, 11}
		c.fill(bar.x, bar.y, bar.w, bar.h, l.curLine)
		c.fill(bar.x, bar.y, int(int64(bar.w)*done/total), bar.h, l.accent)
		c.frame(bar, l.line)
		p := fmt.Sprintf("%d%%", 100*done/total)
		c.text(bar.x+bar.w-cells(p)*cellW, in.y+8, p, l.dim)
	}
}

func batteryText(in calcInfo) string {
	s := map[byte]string{0x7F: "Battery OK", 0xF1: "Battery low"}[in.battery]
	if in.charging {
		if s == "" {
			return "Charging"
		}
		s += ", charging"
	}
	return s
}

func (a *app) refreshCalc() {
	a.with("Refreshing", func(k *calcLink) ([]note, error) { return nil, nil })
}

func (a *app) sendDialog() {
	if f := a.p.openFiles("Send files to the calculator", "TI-Nspire files|*.tns|All files|*.*||", true); len(f) > 0 {
		a.toCalc(f)
	}
}

func (a *app) openPicked() {
	list := a.pickedItems()
	if len(list) != 1 {
		return
	}
	if list[0].dir {
		a.openCalcFolder(joinCalc(a.calc.path, list[0].name))
	} else {
		a.editPicked()
	}
}

func (a *app) calcRows(rows rect4, free bool) {
	c, l, v := a.c, a.l, &a.calc
	const rowH = 12
	seen := max(1, (rows.h-2)/rowH)
	if a.live() {
		a.order = append(a.order, "calc")
	}
	a.wheel(rows, &v.top)
	if a.focus == "calc" && a.live() && free {
		k, n := a.in.key, len(v.items)
		a.in.key = 0
		at := max(v.pivot, 0)
		switch k {
		case keyUp, keyDown, keyHome, keyEnd, keyPageUp, keyPageDown:
			if n > 0 {
				at = max(0, min(n-1, v.pivot+map[int]int{keyUp: -1, keyDown: 1, keyHome: -n, keyEnd: 2 * n, keyPageUp: -seen, keyPageDown: seen}[k]))
				if a.in.shift && v.pivot >= 0 {
					v.picked[at] = true
				} else {
					v.picked = map[int]bool{at: true}
				}
				v.pivot = at
				v.top = min(max(v.top, at-seen+1), at)
			}
		case keyEnter:
			a.do(a.openPicked)
		case keyBack:
			if v.path != "/" {
				a.do(func() { a.openCalcFolder(upCalc(v.path)) })
			}
		case keyDelete:
			a.do(a.deletePicked)
		case 0x71: // F2
			a.do(a.renamePicked)
		default:
			if k == 'A' && a.in.ctrl {
				for i := range v.items {
					v.picked[i] = true
				}
				break
			}
			a.in.key = k
		}
	}
	v.top = a.scroll("calcbar", rect4{rows.x + rows.w, rows.y, 7, rows.h}, v.top, len(v.items), seen)
	c.within(rows, func() {
		if len(v.items) == 0 {
			cx, cy := rows.x+rows.w/2, rows.y+rows.h/2
			t := []string{"This folder is empty", "Drag .tns files here to send them"}
			if !v.on {
				t = []string{"The files on your calculator", "show up here when it is connected"}
			}
			c.calculator(cx-6, cy-26, l.front, l.side, l.key)
			for i, s := range t {
				c.text(cx-cells(s)*cellW/2, cy+i*12, s, l.dim)
			}
		}
		wide := (rows.w - 26) / cellW
		date := wide > 58
		tail := 10
		if date {
			tail = 28
		}
		for i := 0; i <= seen && v.top+i < len(v.items); i++ {
			n := v.top + i
			it := v.items[n]
			line := rect4{rows.x, rows.y + 1 + i*rowH, rows.w, rowH}
			col, dim := l.text, l.dim
			if v.picked[n] {
				c.fill(line.x, line.y, line.w, line.h, l.sel)
				col, dim = l.selText, l.selText
			} else if a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
			}
			icon, sz := "new", size(uint64(it.size))
			if it.dir {
				icon, sz = "folder", ""
			}
			c.icon(line.x+5, line.y+2, icon, dim, 1)
			c.text(line.x+18, line.y+3, fit(it.name, wide-tail, false), col)
			right := line.x + line.w - 6
			if date {
				if t := time.Unix(it.date, 0); it.date > 1167609600 { // before 2007 the calculator's clock was not set
					s := t.Format("2006-01-02 15:04")
					c.text(right-cells(s)*cellW, line.y+3, s, dim)
				}
				right -= 18 * cellW
			}
			c.text(right-cells(sz)*cellW, line.y+3, sz, dim)
			if a.over(line) && a.in.down && free {
				a.focus = "calc"
				if a.in.double {
					v.picked, v.pivot = map[int]bool{n: true}, n
					a.do(a.openPicked)
				} else {
					v.click(n, a.in.ctrl, a.in.shift)
				}
			}
		}
	})
	if a.focus == "calc" && a.live() {
		c.frame(rect4{rows.x + 1, rows.y + 1, rows.w - 1, rows.h - 1}, l.dim)
	}
}

func (v *calcView) click(n int, ctrl, shift bool) {
	switch {
	case shift && v.pivot >= 0:
		v.picked = map[int]bool{}
		for i := min(n, v.pivot); i <= max(n, v.pivot); i++ {
			v.picked[i] = true
		}
		return
	case ctrl && v.picked[n]:
		delete(v.picked, n)
	case ctrl:
		v.picked[n] = true
	default:
		v.picked = map[int]bool{n: true}
	}
	v.pivot = n
}
