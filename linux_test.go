//go:build linux

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func asLinux(t *testing.T) {
	sys = linux
	t.Cleanup(func() { sys = thisSystem() })
}

type tarFile struct {
	name, text, link string
	kind             byte
}

func makeTar(files ...tarFile) []byte {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, f := range files {
		if f.kind == 0 {
			f.kind = tar.TypeReg
		}
		w.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.text)), Typeflag: f.kind, Linkname: f.link})
		w.Write([]byte(f.text))
	}
	w.Close()
	return b.Bytes()
}

func gz(b []byte) []byte {
	var o bytes.Buffer
	w := gzip.NewWriter(&o)
	w.Write(b)
	w.Close()
	return o.Bytes()
}

func TestLinuxUpdate(t *testing.T) {
	asLinux(t)
	d, home := t.TempDir(), t.TempDir()
	mark := func(v string) []byte {
		return gz(makeTar(tarFile{name: "NspireTools/README.txt", text: "hello"}, tarFile{name: "NspireTools/NspireTools", text: "\x7fELF TI2TNS-" + "VERSION[" + v + "]"}))
	}
	put := func(name string, b []byte) string {
		f := filepath.Join(d, name)
		os.WriteFile(f, b, 0o644)
		return f
	}
	put("NspireTools-v9.9.9.exe", []byte("MZ TI2TNS-"+"VERSION[9.9.9]"))
	old := put("NspireTools-v2.0.0-linux.tar.gz", mark("2.0.0"))
	if u := findUpdate(d); u != nil {
		t.Fatal("offered", u.path)
	}
	next := put("NspireTools-v99.1.0-linux.tar (1).gz", mark("99.1.0"))
	put("NspireTools-v99.2.0-linux.tar.gz", mark("99.2.0")[:60]) // still arriving
	u := findUpdate(d)
	if u == nil || u.version != "99.1.0" || u.path != next || !strings.HasPrefix(string(u.data), "\x7fELF") {
		t.Fatal(u)
	}
	if _, err := readUpdate(filepath.Join(d, "NspireTools-v9.9.9.exe")); err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Error(err)
	}
	exe := filepath.Join(home, "NspireTools")
	if err := u.install(exe); err == nil { // no real program
		t.Error("nonsense was installed")
	}
	if l := leftovers(exe, old, d); !reflect.DeepEqual(l, []string{old}) {
		t.Error(l)
	}
	// the real thing
	real := filepath.Join(home, "new")
	if out, err := exec.Command("go", "build", "-o", real, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	b, _ := os.ReadFile(real)
	os.Remove(real)
	b = markRe.ReplaceAll(b, []byte("TI2TNS-VERSION[9"+version[1:]+"]"))
	u, err := readUpdate(put("x.tar.gz", gz(makeTar(tarFile{name: "NspireTools/NspireTools", text: string(b)}))))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := u.install(exe); err != nil {
		t.Fatal(err)
	}
	cleanUp(exe)
	if l, _ := os.ReadDir(home); len(l) != 1 || l[0].Name() != "NspireTools" {
		t.Error(l)
	}
	if now, _ := os.ReadFile(exe); !bytes.Equal(now, b) {
		t.Error("not replaced")
	}
}

func TestTarXZ(t *testing.T) {
	xz, err := exec.LookPath("xz")
	if err != nil {
		t.Skip("no xz")
	}
	asLinux(t)
	d := t.TempDir()
	top := "arm-gnu-toolchain-15.3.rel1-" + linuxArch() + "-arm-none-eabi/"
	sh := "#!/bin/sh\necho 15.3.1\n"
	pack := func(name string, b []byte) string {
		c := exec.Command(xz, "-c")
		c.Stdin = bytes.NewReader(b)
		out, err := c.Output()
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(d, name)
		os.WriteFile(f, out, 0o644)
		return f
	}
	z := pack(strings.TrimSuffix(top, "/")+".tar.xz", makeTar(tarFile{name: top, kind: tar.TypeDir}, tarFile{name: top + "bin/arm-none-eabi-gcc", text: sh},
		tarFile{name: top + "bin/arm-none-eabi-gcc-15.3.1", kind: tar.TypeLink, link: top + "bin/arm-none-eabi-gcc"}, tarFile{name: top + "bin/arm-none-eabi-gdb", text: sh},
		tarFile{name: top + "lib/a.so", kind: tar.TypeSymlink, link: "a.so.1"}, tarFile{name: top + "lib/evil", kind: tar.TypeSymlink, link: "/etc"}, tarFile{name: top + "lib/a.so.1", text: strings.Repeat("x", 300000)}))
	pack("arm-gnu-toolchain-16.1.rel1-"+map[string]string{"x86_64": "aarch64", "aarch64": "x86_64"}[linuxArch()]+"-arm-none-eabi.tar.xz", nil)
	if g := findGCCZip(d); g != z {
		t.Fatal(g)
	}
	last := 0
	to := filepath.Join(d, "gcc")
	tc, err := installGCC(context.Background(), z, to, func(p int) { last = p })
	if err != nil || tc.version != "15.3.1" || last != 100 {
		t.Fatal(err, tc, last)
	}
	if b, _ := os.ReadFile(filepath.Join(to, top, "bin/arm-none-eabi-gcc-15.3.1")); string(b) != sh {
		t.Error("the second name is missing")
	}
	if b, _ := os.ReadFile(filepath.Join(to, top, "lib/a.so")); len(b) != 300000 {
		t.Error("the link is missing")
	}
	for _, n := range []string{"lib/evil", "bin/arm-none-eabi-gdb"} {
		if _, err := os.Lstat(filepath.Join(to, top, n)); err == nil {
			t.Error(n, "is there")
		}
	}
	b, _ := os.ReadFile(z)
	half := filepath.Join(d, "half.tar.xz")
	os.WriteFile(half, b[:len(b)/2], 0o644)
	if _, err := installGCC(context.Background(), half, to, nil); err == nil || !isFile(tc.tool("gcc")) {
		t.Error("half a file", err)
	}
	if _, err := installGCC(context.Background(), pack("out.tar.xz", makeTar(tarFile{name: "../out", text: "x"})), to, nil); err == nil || isFile(filepath.Join(d, "out")) {
		t.Error("outside", err)
	}
	stop, no := context.WithCancel(context.Background())
	no()
	if _, err := installGCC(stop, z, to, nil); !errors.Is(err, context.Canceled) {
		t.Error("stop", err)
	}
}

func TestDownloadsFolder(t *testing.T) {
	asLinux(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", "")
	if downloads() != filepath.Join(h, "Downloads") {
		t.Error(downloads())
	}
	os.MkdirAll(filepath.Join(h, ".config"), 0o755)
	os.Mkdir(filepath.Join(h, "Téléchargements"), 0o755)
	os.WriteFile(filepath.Join(h, ".config/user-dirs.dirs"), []byte("# x\nXDG_DESKTOP_DIR=\"$HOME/Bureau\"\nXDG_DOWNLOAD_DIR=\"$HOME/Téléchargements\"\n"), 0o644)
	if downloads() != filepath.Join(h, "Téléchargements") {
		t.Error(downloads())
	}
}

func TestLinuxUSB(t *testing.T) {
	d := t.TempDir()
	b := linuxBus{filepath.Join(d, "sys"), filepath.Join(d, "dev")}
	put := func(f, s string) {
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(s+"\n"), 0o644)
	}
	dev := func(n, vendor, product, num string) {
		for k, v := range map[string]string{"idVendor": vendor, "idProduct": product, "busnum": "1", "devnum": num} {
			put(filepath.Join(b.sys, n, k), v)
		}
	}
	dev("usb1", "1d6b", "0002", "1")
	if f := b.find(); f.here || f.old || f.all != "1 USB devices, of TI: none" {
		t.Error(f)
	}
	if _, err := b.open(); err == nil {
		t.Error("opened nothing")
	}
	dev("1-4", "0451", "e012", "9")
	dev("1-2", "0451", "e022", "12")
	os.MkdirAll(filepath.Join(b.sys, "1-2:1.0"), 0o755)
	os.Symlink("../../drivers/cdc_ncm", filepath.Join(b.sys, "1-2:1.0/driver"))
	f, at := b.look()
	if !f.here || !f.old || f.about != "driver cdc_ncm" || len(at) != 1 || at[0].node != filepath.Join(b.dev, "001/012") {
		t.Error(f, at)
	}
	// a device with something else in front of the bulk ends
	desc := []byte{18, 1, 0, 2, 0, 0, 0, 64, 0x51, 4, 0x22, 0xE0, 0, 1, 1, 2, 3, 1,
		9, 2, 0, 0, 2, 1, 0, 0xC0, 50,
		9, 4, 0, 0, 1, 3, 0, 0, 0, 7, 5, 0x83, 3, 8, 0, 9,
		9, 4, 1, 0, 2, 255, 0, 0, 0, 7, 5, 0x81, 2, 0, 2, 0, 7, 5, 1, 2, 0, 2, 0}
	if i, in, out, ok := bulkEnds(desc); !ok || i != 1 || in != 0x81 || out != 1 {
		t.Error(i, in, out, ok)
	}
	if _, _, _, ok := bulkEnds(desc[:40]); ok {
		t.Error("half a description")
	}
	if _, _, _, ok := bulkEnds([]byte{0, 0, 0}); ok {
		t.Error("nonsense")
	}
	// the shell writes the rule as udev wants it
	file := filepath.Join(d, "etc/x.rules")
	s := strings.ReplaceAll(strings.ReplaceAll(usbScript, usbRuleFile, file), "/etc/udev/rules.d", filepath.Dir(file))
	s, _, _ = strings.Cut(s, " && udevadm")
	if out, err := exec.Command("/bin/sh", "-c", s).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	if r, _ := os.ReadFile(file); string(r) != "SUBSYSTEM==\"usb\", ATTR{idVendor}==\"0451\", ATTR{idProduct}==\"e022\", MODE=\"0666\"\n" {
		t.Errorf("%s", r)
	}
	if usbTrouble(syscall.ETIMEDOUT) != errWait || strings.Contains(usbScript, "'") {
		t.Error("trouble")
	}
}

type lockedBus struct {
	fakeErr error
	asked   int
}

func (b *lockedBus) find() usbFound      { return usbFound{here: true, about: "driver none"} }
func (b *lockedBus) open() (pipe, error) { return nil, fmt.Errorf("%w (x)", b.fakeErr) }
func (b *lockedBus) command() string     { return "sudo something" }
func (b *lockedBus) allow() error        { b.asked++; b.fakeErr = errTaken; return nil }

func TestPermission(t *testing.T) {
	a := newApp(&fake{})
	a.c = newCanvas(660, 430)
	b := &lockedBus{fakeErr: errRights}
	a.calc.bus = b
	a.setPage(2)
	run := func(until func() bool) {
		for i := 0; i < 300 && !until(); i++ {
			a.handle(input{})
			time.Sleep(10 * time.Millisecond)
		}
		if !until() {
			t.Fatal(a.calc.log.String())
		}
	}
	run(func() bool { return a.modal != nil })
	if a.modal.title != "Permission" {
		t.Fatal(a.modal.title)
	}
	a.handle(input{key: keyEnter})
	run(func() bool { return b.asked == 1 && strings.Contains(a.calc.log.String(), "another program") })
}

func TestKeys(t *testing.T) {
	// codes: 10 = a A Cyrillic, 11 = 1 ! , 12 = ^ dead on a German keyboard, 13 = number pad 7, 14 = q Q and @ with AltGr, 15 = & 1 of a French one
	k := keymap{10, 6, []uint32{'a', 'A', 0x10004444, 0x10004424, 0, 0, '1', '!', 0, 0, 0, 0, 0xFE52, 0xB0, 0, 0, 0, 0, 0xFF95, 0xFFB7, 0, 0, 0, 0, 'q', 'Q', 'q', 'Q', '@', 0, '&', '1', 0, 0, 0, 0}}
	k.sym[2], k.sym[3] = 0x1000444, 0x1000424
	for _, c := range []struct {
		code  byte
		state uint16
		r     rune
		vk    int
	}{{10, 0, 'a', 'A'}, {10, shiftMask, 'A', 'A'}, {10, lockMask, 'A', 'A'}, {10, lockMask | shiftMask, 'a', 'A'}, {10, ctrlMask, 'a', 'A'}, {10, 1 << 13, 'ф', 'A'}, {10, 1<<13 | shiftMask, 'Ф', 'A'},
		{11, shiftMask, '!', '1'}, {11, lockMask, '1', '1'}, {13, 0, 0, keyHome}, {13, numMask, '7', keyNum0 + 7}, {14, level3Mask, '@', 'Q'}, {15, 0, '&', '1'}, {15, shiftMask, '1', '1'}, {99, 0, 0, 0}} {
		s, plain := k.symbol(c.code, c.state)
		if r, vk := symRune(s), k.virtualKey(c.code, plain); r != c.r || vk != c.vk {
			t.Errorf("code %d state %x: %q %x", c.code, c.state, r, vk)
		}
	}
	if s, _ := k.symbol(12, 0); string(compose(s, 'e')) != "ê" || string(compose(s, ' ')) != "^" || string(compose(s, 'x')) != "^x" {
		t.Error("dead keys")
	}
}

func TestDialogCommands(t *testing.T) {
	k := fileKinds("C programs|*.c;*.8xp|All files|*.*||")
	if len(k) != 2 || !k[0].fits("GAME.8XP") || k[0].fits("x.txt") || !k[1].fits("x") || k[0].globs() != "*.[cC] *.8[xX][pP]" || k[1].globs() != "*" {
		t.Error(k)
	}
	d := dialog{mode: pickSave, title: "Save", name: "a.c", kinds: k, folder: "/tmp"}
	if z := strings.Join(d.zenity(), " "); z != "zenity --file-selection --title=Save --save --confirm-overwrite --filename=/tmp/a.c --file-filter=C programs | *.[cC] *.8[xX][pP] --file-filter=All files | *" {
		t.Error(z)
	}
	if z := strings.Join(d.kdialog(), " "); z != "kdialog --title Save --getsavefilename /tmp/a.c *.[cC] *.8[xX][pP]|C programs\n*|All files" {
		t.Error(z)
	}
	if withExt("/a/b", "zip") != "/a/b.zip" || withExt("/a/b.c", "zip") != "/a/b.c" {
		t.Error("ext")
	}
	if l := droppedFiles("# x\r\nfile:///tmp/a%20b.8xp\r\nfile://host/c\r\nhttp://x/y\r\n"); !reflect.DeepEqual(l, []string{"/tmp/a b.8xp", "/c"}) {
		t.Error(l)
	}
}

func TestMenu(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	exe := "/home/me/My \"games\" 100%/NspireTools"
	if err := setMenu(exe, true); err != nil || !inMenu(exe) || inMenu("/other") {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(menuFile())
	if !strings.Contains(string(b), `Exec="/home/me/My \\"games\\" 100%%/NspireTools" %F`) {
		t.Error(string(b))
	}
	if setMenu(exe, false) != nil || inMenu(exe) {
		t.Error("still there")
	}
}

/* ---- a real window on a display that nobody sees ---- */

func TestWindow(t *testing.T) {
	if _, err := exec.LookPath("Xvfb"); err != nil {
		t.Skip("no Xvfb")
	}
	srv := exec.Command("Xvfb", ":97", "-screen", "0", "1400x900x24", "-nolisten", "tcp")
	if err := srv.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { srv.Process.Kill(); srv.Wait() }()
	t.Setenv("DISPLAY", ":97")
	home := t.TempDir()
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_CURRENT_DESKTOP"} {
		t.Setenv(v, "")
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Dir(mustLook(t, "go"))) // no zenity, so that our own dialog shows
	var me *xconn
	var err error
	for i := 0; i < 100; i++ {
		if me, err = dialX(":97"); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	win = newWindow()
	ended := make(chan error, 1)
	go func() { ended <- startWindow(nil) }()
	// ask runs something where the app runs
	ask := func(f func(a *app)) {
		t.Helper()
		got := make(chan bool)
		win.a.post(func() { f(win.a); close(got) })
		select {
		case <-got:
		case <-time.After(30 * time.Second):
			t.Fatal("the window does not answer")
		}
	}
	until := func(what string, f func(a *app) bool) {
		t.Helper()
		for i := 0; i < 600; i++ {
			ok := false
			ask(func(a *app) { ok = f(a) })
			if ok {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("not seen: " + what)
	}
	select {
	case <-win.ready:
	case err := <-ended:
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	test, ok := me.extension("XTEST")
	if !ok {
		t.Skip("no XTEST")
	}
	fakeIt := func(kind, detail byte, x, y int) {
		me.req(test, 2, kind, detail, uint16(0), uint32(0), me.root, uint32(0), uint32(0), uint16(x), uint16(y), uint32(0), uint32(0))
		me.w.Flush()
	}
	var h, full uint32
	ask(func(a *app) { h, full = win.h, uint32(win.w) })
	if full != 1400 { // it starts full screen, and here it has to take care of that itself
		t.Error("width", full)
	}
	me.req(42, 1, h, uint32(0)) // the keyboard goes to it
	keys := me.keymap()
	code := func(sym uint32) (byte, bool) {
		for i, s := range keys.sym {
			if s == sym && i%keys.per < 2 {
				return keys.min + byte(i/keys.per), i%keys.per == 1
			}
		}
		t.Fatalf("no key %x", sym)
		return 0, false
	}
	press := func(syms ...uint32) { // the last one together with those before it
		var up []byte
		for i, s := range syms {
			c, shifted := code(s)
			if sh, _ := code(0xFFE1); shifted && i == len(syms)-1 {
				fakeIt(2, sh, 0, 0)
				up = append(up, sh)
			}
			fakeIt(2, c, 0, 0)
			up = append(up, c)
		}
		for i := len(up) - 1; i >= 0; i-- {
			fakeIt(3, up[i], 0, 0)
		}
	}
	click := func(x, y int) {
		fakeIt(6, 0, x, y)
		fakeIt(4, 1, 0, 0)
		fakeIt(5, 1, 0, 0)
	}
	shot := func(n string) {
		if d := os.Getenv("SHOTS"); d != "" {
			time.Sleep(200 * time.Millisecond)
			exec.Command("/usr/bin/import", "-display", ":97", "-window", "root", filepath.Join(d, "linux-"+n+".png")).Run()
		}
	}
	const ctrl = 0xFFE3

	// typing
	ask(func(a *app) { a.setPage(1); a.code.set(""); a.focus = "code" })
	for _, r := range "int a[2] = {1, 2}; // Hi_^~" {
		press(uint32(r))
	}
	until("the text", func(a *app) bool { return a.code.String() == "int a[2] = {1, 2}; // Hi_^~" })
	press(0xFF0D)
	press('x')
	press(0xFF08)
	until("Enter and Backspace", func(a *app) bool { return strings.HasSuffix(a.code.String(), "~\n") })

	// the clipboard, both ways
	press(ctrl, 'a')
	press(ctrl, 'c')
	until("copying", func(a *app) bool { return win.ours })
	ask(func(a *app) { win.x.answer(win.x.req(43, 0)) }) // the display knows it, too
	other := &window{x: me, h: me.newID()}
	me.req(1, 0, other.h, me.root, uint16(0), uint16(0), uint16(9), uint16(9), uint16(0), uint16(2), uint32(0), uint32(0))
	me.req(2, 0, other.h, uint32(1<<11), uint32(1<<22))
	if s := other.clipboard(); !strings.HasPrefix(s, "int a[2]") || !strings.HasSuffix(s, "~\n") {
		t.Errorf("another program got %q", s)
	}
	big := strings.Repeat("Hellö 1234\n", 3000)
	other.setClipboard(big)
	me.w.Flush()
	until("the other program's text", func(a *app) bool { return !win.ours })
	press(ctrl, 'a')
	press(ctrl, 'v')
	func() { // gives the text in pieces, as browsers do
		e := me.take(20*time.Second, func(e []byte) bool { return e[0]&0x7F == 30 && le.Uint32(e[20:]) == me.atom("UTF8_STRING") })
		if e == nil {
			return
		}
		who, sel, kind, prop := le.Uint32(e[12:]), le.Uint32(e[16:]), le.Uint32(e[20:]), le.Uint32(e[24:])
		me.req(2, 0, who, uint32(1<<11), uint32(1<<22))
		me.setProp(who, prop, me.atom("INCR"), 32, u32s(uint32(len(big))))
		me.req(25, 0, who, uint32(0), append([]byte{31, 0, 0, 0}, u32s(le.Uint32(e[4:]), who, sel, kind, prop, 0, 0)...))
		gone := func(e []byte) bool {
			return e[0]&0x7F == 28 && le.Uint32(e[4:]) == who && le.Uint32(e[8:]) == prop && e[16] == 1
		}
		for b := []byte(big); ; {
			if me.take(20*time.Second, gone) == nil {
				return
			}
			n := min(len(b), 10000)
			me.setProp(who, prop, kind, 8, b[:n])
			me.w.Flush()
			if n == 0 {
				return
			}
			b = b[n:]
		}
	}()
	until("pasting", func(a *app) bool { return strings.Contains(a.code.String(), "Hell") && len(a.code.String()) > 30000 })

	// the mouse
	var s int
	ask(func(a *app) { a.code.set("x"); s = win.scale })
	click(270*s/2, 27*s/2) // the first tab
	until("a click", func(a *app) bool { return a.page == 0 })

	// our own file dialog
	dir := filepath.Join(home, "Downloads")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "GAME.8XP"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.pdf"), []byte("x"), 0o644)
	var chosen []string
	got := make(chan bool)
	win.a.post(func() {
		win.a.do(func() {
			chosen = win.openFiles("Choose", "Games|*.8xp|All files|*.*||", true)
			close(got)
		})
	})
	time.Sleep(time.Second)
	shot("dialog")
	press(0xFF54) // ../ , sub/ , GAME.8XP
	press(0xFF54)
	press(0xFF0D)
	select {
	case <-got:
	case <-time.After(20 * time.Second):
		t.Fatal("the file dialog does not end")
	}
	if !reflect.DeepEqual(chosen, []string{filepath.Join(dir, "GAME.8XP")}) {
		t.Error(chosen)
	}
	saved := ""
	got = make(chan bool)
	win.a.post(func() {
		win.a.do(func() { saved = win.saveFile("Save", "", "C|*.c||", "c"); close(got) })
	})
	time.Sleep(time.Second)
	for _, r := range "my game" {
		press(uint32(r))
	}
	shot("save")
	press(0xFF0D)
	<-got
	if saved != filepath.Join(dir, "my game.c") {
		t.Error(saved)
	}

	// the dialog of the desktop, and one that fails
	bin := filepath.Join(home, "bin")
	os.Mkdir(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "zenity"), []byte("#!/bin/sh\n/bin/sleep 0.3\necho warning >&2\necho \""+dir+"/GAME.8XP\"\necho /tmp/two\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "kdialog"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin)
	for desktop, want := range map[string]int{"GNOME": 2, "KDE": 0} { // there, kdialog says Cancel
		t.Setenv("XDG_CURRENT_DESKTOP", desktop)
		got = make(chan bool)
		win.a.post(func() {
			win.a.do(func() { chosen = win.openFiles("Choose", "Games|*.8xp||", true); close(got) })
		})
		<-got
		if len(chosen) != want {
			t.Error(desktop, chosen)
		}
	}

	// dropping a file
	src := filepath.Join(dir, "a b.c")
	os.WriteFile(src, []byte("// dropped\n"), 0o644)
	me.req(22, 0, other.h, me.atom("XdndSelection"), uint32(0))
	me.message(h, h, me.atom("XdndEnter"), 0, other.h, 5<<24, me.atom("text/uri-list"))
	me.message(h, h, me.atom("XdndPosition"), 0, other.h, 0, 100<<16|100, 0, me.atom("XdndActionCopy"))
	answer := func(name string) []byte {
		return me.take(20*time.Second, func(e []byte) bool { return e[0]&0x7F == 33 && le.Uint32(e[8:]) == me.atom(name) })
	}
	if e := answer("XdndStatus"); e == nil || e[16]&1 == 0 {
		t.Fatal("the drop was refused")
	}
	me.message(h, h, me.atom("XdndDrop"), 0, other.h, 0, 0)
	if e := me.take(20*time.Second, func(e []byte) bool { return e[0]&0x7F == 30 }); e != nil {
		who, prop := le.Uint32(e[12:]), le.Uint32(e[24:])
		me.setProp(who, prop, le.Uint32(e[20:]), 8, []byte("file://"+strings.ReplaceAll(src, " ", "%20")+"\r\n"))
		me.req(25, 0, who, uint32(0), append([]byte{31, 0, 0, 0}, u32s(0, who, le.Uint32(e[16:]), le.Uint32(e[20:]), prop, 0, 0)...))
	}
	if answer("XdndFinished") == nil {
		t.Error("the drop did not end")
	}
	until("the dropped file", func(a *app) bool { return a.srcFile == src && a.code.String() == "// dropped\n" })

	// what the screen shows is what was drawn
	time.Sleep(200 * time.Millisecond)
	ask(func(a *app) {
		c := win.a.c
		for y := 0; y < c.h-1; y += 7 {
			b, err := win.x.answer(win.x.req(73, 2, win.h, uint16(0), uint16(y*win.scale), uint16(win.w), uint16(1), uint32(0xFFFFFFFF)))
			if err != nil {
				t.Error(err)
				return
			}
			for x := 0; x < c.w-1; x++ {
				if got := le.Uint32(b[32+4*x*win.scale:]) & 0xFFFFFF; got != win.shown[y*c.w+x]&0xFFFFFF {
					t.Errorf("at %d,%d the screen has %06x, not %06x", x, y, got, win.shown[y*c.w+x])
					return
				}
			}
		}
	})

	// a smaller window, and the end
	press(0xFFC8) // F11
	until("the window", func(a *app) bool { return !a.full && win.w == 1320 })
	shot("window")
	ask(func(a *app) { a.settingsAt = 4; a.openSettings() })
	shot("about")
	ask(func(a *app) { a.modal = nil; a.calc.bus = &lockedBus{}; a.setPage(2); a.askRights() })
	shot("rights")
	ask(func(a *app) { a.modal = nil; a.setPage(1); a.showSDK(); a.sdk.looked, a.sdk.tc = true, nil })
	shot("sdk")
	me.message(h, h, me.atom("WM_PROTOCOLS"), 0, me.atom("WM_DELETE_WINDOW"))
	me.w.Flush()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it does not close")
	}
	if !isFile(filepath.Join(home, ".config/NspireTools/settings.txt")) {
		t.Error("no settings were saved")
	}
}

func mustLook(t *testing.T, n string) string {
	p, err := exec.LookPath(n)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
