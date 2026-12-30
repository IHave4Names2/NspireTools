package main

// A pretend TI-Nspire CX II. It is strict: anything a real one was seen to reject counts as a mistake of the app.
// Its checksums and packing are written separately from the ones in calclink.go on purpose.

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type pretend struct {
	mu     sync.Mutex
	files  map[string][]byte
	dirs   map[string]bool
	out    chan []byte
	faults []string
	seq    uint16
	greet  int // 2 when done

	plugged, busyElsewhere, resumed bool
	lateGreet                       bool
	repeat, garble, chatty          bool
	cutAfter                        int // unplug after this many writes
	writes                          int
	gone                            chan bool
	cut                             bool // gone is closed
	put                             *putting
	get                             []byte
	getState                        int
	dir                             []calcFile
	opens                           int
	reads                           int // files read
	free                            uint64
	slowdown                        time.Duration
	pic                             bool
}
type putting struct {
	path string
	size int
	data []byte
}

func newPretend() *pretend {
	return &pretend{files: map[string][]byte{}, dirs: map[string]bool{"/": true}, plugged: true, free: 90 << 20}
}
func (c *pretend) bad(f string, x ...any) { c.faults = append(c.faults, fmt.Sprintf(f, x...)) }
func (c *pretend) find() usbFound {
	c.mu.Lock()
	defer c.mu.Unlock()
	return usbFound{here: c.plugged, about: "pretend"}
}
func (c *pretend) open() (pipe, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.plugged {
		return nil, errors.New("no TI-Nspire CX II is plugged in")
	}
	if c.busyElsewhere {
		return nil, errors.New("another program is using the calculator")
	}
	c.opens++
	c.cut = false
	c.out, c.gone = make(chan []byte, 10000), make(chan bool)
	c.put, c.get, c.dir, c.getState = nil, nil, nil, 0
	if !c.resumed {
		c.greet, c.seq = 0, 0
		if !c.lateGreet {
			c.hello()
		}
	}
	return c, nil
}
func (c *pretend) hello() { c.message(1, 0xFF, 1, append([]byte{0}, make([]byte, 64)...)) }
func (c *pretend) close() {}
func (c *pretend) unplug() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plugged {
		c.plugged = false
		if c.gone != nil && !c.cut {
			c.cut = true
			close(c.gone)
		}
	}
}

func (c *pretend) read(buf []byte, wait time.Duration) (int, error) {
	select {
	case b := <-c.out:
		return copy(buf, b), nil
	case <-c.gone:
		return 0, errors.New("the calculator was unplugged or turned off")
	case <-time.After(wait):
		return 0, errWait
	}
}

func fold(b []byte) int { // checksum of the outer messages
	s := 0
	for i := 0; i < len(b); i++ {
		v := int(b[i])
		if i%2 == 0 {
			v *= 256
		}
		if s += v; s > 65535 {
			s -= 65535
		}
	}
	return s
}

func (c *pretend) raw(service, to, flags byte, seq uint16, data []byte) {
	b := make([]byte, 12+len(data))
	b[1], b[2], b[3], b[5] = service, 1, to, flags
	b[6], b[7], b[8], b[9] = byte(len(b)>>8), byte(len(b)), byte(seq>>8), byte(seq)
	copy(b[12:], data)
	s := 65535 - fold(b)
	b[10], b[11] = byte(s>>8), byte(s)
	if len(b)%64 == 0 {
		b = append(b, 0)
	}
	c.out <- b
}
func (c *pretend) message(service, to, flags byte, data []byte) {
	if c.garble && service == 4 {
		c.out <- append([]byte{0, 4, 1, 0xFE, 0, 1, 0, 20, 9, 9, 1, 2}, make([]byte, 8)...)
	}
	c.raw(service, to, flags, c.seq, data)
	if c.repeat && service == 4 {
		c.raw(service, to, flags|8, c.seq, data)
	}
	c.seq++
}

func (c *pretend) packet(from, to uint16, data []byte) {
	body, n := data, byte(len(data))
	if len(data) >= 255 {
		n = 255
		body = append([]byte{0, 0, byte(len(data) >> 8), byte(len(data))}, data...)
	}
	b := []byte{0x54, 0xFD, 0x64, 1, byte(from >> 8), byte(from), 0x64, 0, byte(to >> 8), byte(to), 0, 0, n, 0, 0, 0}
	s := navSum(body)
	b[10], b[11] = byte(s>>8), byte(s)
	for _, v := range b[:15] {
		b[15] += v
	}
	c.message(4, 0xFE, 1, append(b, body...))
}

func (c *pretend) write(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.plugged {
		return errors.New("the calculator was unplugged or turned off")
	}
	if c.writes++; c.cutAfter > 0 && c.writes >= c.cutAfter {
		c.plugged, c.cut = false, true
		close(c.gone)
		return errors.New("the calculator was unplugged or turned off")
	}
	if c.slowdown > 0 {
		time.Sleep(c.slowdown)
	}
	if len(b) < 12 || int(b[6])<<8|int(b[7]) != len(b) || fold(b) != 65535 || len(b) > 1484 {
		c.bad("bad message % x", b[:min(len(b), 20)])
		return nil
	}
	service, seq, data := b[1], binary.BigEndian.Uint16(b[8:]), b[12:]
	if b[3] != 1 || b[2] != 0xFE && !(service&0x80 != 0 && b[2] == 0xFF) {
		c.bad("from %x to %x", b[2], b[3])
	}
	if service&0x80 != 0 {
		return nil
	}
	if service == 4 && c.lateGreet && c.greet == 0 {
		c.lateGreet = false
		c.hello()
		return nil
	}
	if b[5]&1 != 0 {
		c.raw(service|0x80, 0xFE, 0, seq, nil)
	}
	switch service {
	case 1:
		if !bytes.Equal(data, []byte{0x80}) {
			c.bad("address answer")
		}
		if c.greet == 0 {
			c.greet = 1
			c.message(8, 0xFE, 1, []byte{1})
			c.message(2, 0xFE, 1, []byte{0})
		}
	case 2:
		if len(data) != 17 || data[0] != 0x80 {
			c.bad("time answer")
		}
		c.greet = 2
	case 8:
		if !bytes.Equal(data, []byte{0x81, 3}) {
			c.bad("answer to 8")
		}
	case 4:
		if c.greet != 2 && !c.resumed {
			c.bad("packet before the greeting")
		}
		if len(data) < 16 || data[0] != 0x54 || data[1] != 0xFD || !bytes.Equal(data[2:4], []byte{0x64, 0}) || !bytes.Equal(data[6:8], []byte{0x64, 1}) || data[14] != 0 {
			c.bad("packet head % x", data)
			return nil
		}
		sum := byte(0)
		for _, v := range data[:15] {
			sum += v
		}
		body := data[16:]
		if sum != data[15] || navSum(body) != binary.BigEndian.Uint16(data[10:]) {
			c.bad("packet sums")
		}
		if data[12] == 255 {
			if n := int(binary.BigEndian.Uint32(body)); n != len(body)-4 || n < 255 || n > 1440 {
				c.bad("big packet of %d", n)
			}
			body = body[4:]
		} else if int(data[12]) != len(body) {
			c.bad("packet size")
		}
		from, to := binary.BigEndian.Uint16(data[4:]), binary.BigEndian.Uint16(data[8:])
		if data[13] == 10 {
			return nil // a reply to something the calculator started
		}
		if from == 0x40DE {
			if c.put != nil || c.getState != 0 || c.dir != nil {
				c.bad("goodbye in the middle")
			}
			return nil
		}
		if to == 0x4003 {
			if hex.EncodeToString(body) != "6401ff00" {
				c.bad("address packet")
			}
			return nil
		}
		if from < 0x8000 {
			c.bad("service %x", from)
		}
		c.serve(to, body, func(b ...byte) { c.packet(to, from, b) })
	default:
		c.bad("service %d", service)
	}
	return nil
}

func readPaths(b []byte, n int) (out []string, rest []byte, ok bool) {
	for ; n > 0; n-- {
		i := bytes.IndexByte(b, 0)
		if i < 0 {
			return nil, nil, false
		}
		out = append(out, string(b[:i]))
		if i < 8 {
			i = 8
		}
		if len(b) < i+1 {
			return nil, nil, false
		}
		b = b[i+1:]
	}
	return out, b, true
}

func (c *pretend) kids(d string) (out []calcFile) {
	for p, b := range c.files {
		if path.Dir(p) == d {
			out = append(out, calcFile{path.Base(p), int64(len(b)), 1798000000, false})
		}
	}
	for p := range c.dirs {
		if p != "/" && path.Dir(p) == d {
			out = append(out, calcFile{path.Base(p), 0, 5, true})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return
}

func (c *pretend) serve(to uint16, d []byte, say func(...byte)) {
	if len(d) == 0 {
		c.bad("nothing asked")
		return
	}
	u32 := func(n int) []byte { return binary.BigEndian.AppendUint32(nil, uint32(n)) }
	switch to {
	case 0x4020:
		switch d[0] {
		case 1:
			b := binary.BigEndian.AppendUint64([]byte{1}, c.free)
			b = binary.BigEndian.AppendUint64(b, 110<<20)
			b = append(b, make([]byte, 16)...)
			b = append(b, 0x7F, 0, 1, 156, 5, 40, 0x06, 0x93, 5, 40, 0, 1, 5, 40, 0, 2, 0, 0, 0, 16, 0, 2, 0, 0, 0, 0, 1, 64, 0, 240, 16, 1, 0x1F)
			say(append(b, make([]byte, 45)...)...)
		case 2:
			say([]byte("\x02My Nspire\x00")...)
		case 3:
			say([]byte("\x03.tns\x00.tcc2\x00")...)
		}
		return
	case 0x4024:
		if !c.pic {
			say(0xFF, 1)
			return
		}
		var pack []byte // red rows, then a gradient as it is
		for i := 0; i < 320*120/2; i += 128 {
			pack = append(pack, 127, 0x00, 0xF8, 0x00, 0xF8)
		}
		for y := 120; y < 240; y++ {
			for x := 0; x < 320; x += 160 {
				pack = append(pack, byte(256-79))
				for i := 0; i < 160; i++ {
					pack = append(pack, byte(i/5), byte(y))
				}
			}
		}
		say(append(append([]byte{1}, u32(len(pack))...), 0, 0, 0, 0, 1, 64, 0, 240, 16, 0)...)
		for len(pack) > 0 {
			n := min(1439, len(pack))
			say(append([]byte{2}, pack[:n]...)...)
			pack = pack[n:]
		}
		return
	case 0x4060:
	default:
		c.bad("to %x", to)
		return
	}
	if c.chatty { // the calculator starts talks of its own
		c.packet(0x8000, 0x4060, []byte{2})
		c.packet(0x40DE, 0x4060, []byte{0x80, 0})
	}
	if c.put != nil {
		if d[0] != 5 {
			c.bad("file data %x", d[0])
		}
		if c.put.data = append(c.put.data, d[1:]...); len(c.put.data) >= c.put.size {
			p := c.put
			c.put = nil
			if len(p.data) != p.size {
				c.bad("too much data")
			}
			if !c.dirs[path.Dir(p.path)] {
				say(0xFF, 9)
				return
			}
			c.files[p.path] = p.data
			c.free -= uint64(p.size)
			say(0xFF, 0)
		}
		return
	}
	if c.getState == 1 {
		if len(d) != 1 || d[0] != 4 {
			c.bad("go ahead % x", d)
		}
		c.getState = 2
		for b := c.get; len(b) > 0; {
			n := min(1439, len(b))
			say(append([]byte{5}, b[:n]...)...)
			b = b[n:]
		}
		return
	}
	if c.getState == 2 {
		if !bytes.Equal(d, []byte{0xFF, 0}) {
			c.bad("end of reading")
		}
		c.getState = 0
		return
	}
	if d[0] == 0x0E && c.dir != nil {
		if len(c.dir) == 0 {
			say(0xFF, 0x11)
			return
		}
		f := c.dir[0]
		c.dir = c.dir[1:]
		b := append([]byte{0x10, 0, 0}, f.name...)
		for b = append(b, 0); len(b) < 12; {
			b = append(b, 0)
		}
		b = append(append(b, u32(int(f.size))...), u32(int(f.date))...)
		say(append(b, byte(b2u(f.dir)), 0)...)
		return
	}
	if d[0] == 0x0F {
		c.dir = nil
		say(0xFF, 0)
		return
	}
	head, paths := 2, 1
	if d[0] == 0x0D {
		head = 1
	} else if d[0] == 0x21 {
		paths = 2
	}
	p, rest, ok := readPaths(d[head:], paths)
	if !ok || !strings.HasPrefix(p[0], "/") {
		c.bad("no path in % x", d)
		return
	}
	at := path.Clean(p[0])
	switch d[0] {
	case 0x0D:
		if !c.dirs[at] {
			say(0xFF, 0x0A)
			return
		}
		c.dir = append([]calcFile{}, c.kids(at)...)
		say(0xFF, 0)
	case 3:
		if len(rest) != 4 {
			c.bad("no size")
			return
		}
		if !strings.HasSuffix(strings.ToLower(at), ".tns") {
			say(0xFF, 0x15)
			return
		}
		c.put = &putting{at, int(binary.BigEndian.Uint32(rest)), nil}
		say(4)
		if c.put.size == 0 {
			c.files[at], c.put = nil, nil
			say(0xFF, 0)
		}
	case 7:
		b, ok := c.files[at]
		if !ok {
			say(0xFF, 0x0A)
			return
		}
		c.get, c.getState = b, 1
		c.reads++
		say(append([]byte{3, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}, u32(len(b))...)...)
	case 0x0A:
		if c.dirs[at] {
			say(0xFF, 0x12)
			return
		}
		c.dirs[at] = true
		say(0xFF, 0)
	case 0x0B:
		if !c.dirs[at] {
			say(0xFF, 0x0A)
		} else if len(c.kids(at)) > 0 {
			say(0xFF, 0x18)
		} else {
			delete(c.dirs, at)
			say(0xFF, 0)
		}
	case 9:
		if _, ok := c.files[at]; !ok {
			say(0xFF, 0x0A)
			return
		}
		delete(c.files, at)
		say(0xFF, 0)
	case 0x21:
		to := path.Clean(p[1])
		if b, ok := c.files[at]; ok {
			delete(c.files, at)
			c.files[to] = b
		} else if c.dirs[at] {
			delete(c.dirs, at)
			c.dirs[to] = true
			for f, b := range c.files {
				if strings.HasPrefix(f, at+"/") {
					delete(c.files, f)
					c.files[to+f[len(at):]] = b
				}
			}
		} else {
			say(0xFF, 0x0A)
			return
		}
		say(0xFF, 0)
	default:
		c.bad("command %x", d[0])
	}
}

/* ---- known packets ---- */

// Bytes that TI's own system sent or accepted, as published by Hackspire and nspirelink.
func TestKnownPackets(t *testing.T) {
	if navSum([]byte{0, 0xFF}) != 0xFF00 || navSum([]byte{5, 0, 0}) != 0x57AD || navSum([]byte{0x20, 0, 0, 0, 0, 0, 0, 0, 5, 1, 0}) != 0xA095 {
		t.Fatal("checksum")
	}
	for i, w := range []string{"54fd64004003640140031343040001fb6401ff00", "54fd64008000640140200100010001fd01"} {
		b := [][]byte{navPacket(0x4003, 0x4003, 0, []byte{0x64, 1, 0xFF, 0}), navPacket(0x8000, 0x4020, 0, []byte{1})}[i]
		g, _ := hex.DecodeString(w)
		if b[14] = g[14]; true { // the older models number packets here
			b[15] = headSum(b)
		}
		if hex.EncodeToString(b) != w {
			t.Fatalf("%x\n%s", b, w)
		}
	}
	b, _ := hex.DecodeString("54fd640100ff640080002040020a01064020")
	if f, to, d, ok := openPacket(b); !ok || f != 0xFF || to != 0x8000 || !bytes.Equal(d, []byte{0x40, 0x20}) {
		t.Fatal("open")
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 3000; i++ { // damaged packets are never accepted as whole, and never crash
		c := append([]byte{}, b...)
		c[r.Intn(len(c))] ^= byte(1 + r.Intn(255))
		openPacket(c)
		openPacket(c[:r.Intn(len(c)+1)])
	}
}

func link(t *testing.T, c *pretend) *calcLink {
	t.Helper()
	p, err := c.open()
	if err != nil {
		t.Fatal(err)
	}
	k, err := connectWith(p, 60*time.Millisecond, 400*time.Millisecond)
	if err != nil {
		t.Fatal(err, c.faults)
	}
	return k
}

func TestLink(t *testing.T) {
	quiet := func(int) {}
	for name, set := range map[string]func(*pretend){
		"plain":   func(*pretend) {},
		"resumed": func(c *pretend) { c.resumed = true },
		"late":    func(c *pretend) { c.lateGreet = true },
		"repeat":  func(c *pretend) { c.repeat = true },
		"garble":  func(c *pretend) { c.garble = true },
		"chatty":  func(c *pretend) { c.chatty = true },
	} {
		c := newPretend()
		set(c)
		k := link(t, c)
		in, err := k.info()
		if err != nil || in.name != "My Nspire" || in.os != "5.4.0.1683" || !in.cas || in.free != 90<<20 {
			t.Fatal(name, in, err)
		}
		if err := k.mkdir("/Games"); err != nil {
			t.Fatal(name, err)
		}
		if err := k.mkdir("/Games"); err == nil || isBroken(err) {
			t.Fatal(name, "twice", err)
		}
		r := rand.New(rand.NewSource(7))
		for _, n := range []int{0, 1, 48, 253, 254, 255, 1438, 1439, 1440, 2878, 100001} {
			b := make([]byte, n)
			r.Read(b)
			p := fmt.Sprintf("/Games/f%d.tns", n)
			if err := k.send(p, b, quiet); err != nil {
				t.Fatal(name, n, err, c.faults)
			}
			got, err := k.receive(p, quiet)
			if err != nil || !bytes.Equal(got, b) {
				t.Fatal(name, n, err, len(got))
			}
		}
		l, err := k.list("/Games")
		if err != nil || len(l) != 11 {
			t.Fatal(name, l, err)
		}
		for _, e := range []error{k.send("/no/x.tns", []byte{1}, quiet), k.send("/x.txt", nil, quiet), k.rmdir("/Games"), k.delete("/nothing.tns"), k.rename("/nothing.tns", "/b.tns")} {
			if e == nil || isBroken(e) {
				t.Fatal(name, "should be refused", e)
			}
		}
		if _, e := k.list("/none"); e == nil || isBroken(e) {
			t.Fatal(name, e)
		}
		if _, e := k.receive("/none.tns", quiet); e == nil || isBroken(e) {
			t.Fatal(name, e)
		}
		if err := k.rename("/Games/f1.tns", "/Games/Ünï 日本.tns"); err != nil || c.files["/Games/Ünï 日本.tns"] == nil {
			t.Fatal(name, err)
		}
		if _, err := k.screen(func(int, int) {}); err == nil || isBroken(err) {
			t.Fatal(name, err)
		}
		c.pic = true
		if p, err := k.screen(func(int, int) {}); err != nil || p.w != 320 || p.h != 240 || p.pix[5] != 0xFF0000 || p.pix[200*320+159] == 0 {
			t.Fatal(name, err)
		}
		if len(c.faults) > 0 {
			t.Fatal(name, c.faults[:min(5, len(c.faults))])
		}
	}
	// pulled out at any moment: always an error that ends the connection, never a hang
	for n := 1; n < 60; n++ {
		c := newPretend()
		c.cutAfter = n
		p, _ := c.open()
		k, err := connectWith(p, 50*time.Millisecond, 200*time.Millisecond)
		for i := 0; err == nil && i < 9; i++ {
			err = k.send("/a.tns", make([]byte, 9000), quiet)
		}
		if !isBroken(err) {
			t.Fatal(n, err)
		}
	}
}

/* ---- the page ---- */

// calm lets background work finish.
func (a *app) calm(t *testing.T) {
	t.Helper()
	for i := 0; i < 4000; i++ {
		a.handle(input{})
		a.settle()
		if a.calc.busy == "" && !a.calc.looking && (len(a.calc.queue) == 0 || a.modal != nil) && (len(a.calc.direct) == 0 || a.modal != nil) && (a.calc.on || a.calc.tried || !a.calc.found.here) && !(a.page == 3 && a.calc.on && !a.calc.scanned && a.modal == nil) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("never calm: "+a.calc.busy, a.calc.queue, a.calc.log.String())
}

func calcApp(t *testing.T, w, h int) (*app, *fake, *pretend) {
	c := newPretend()
	c.files["/Notes.tns"] = make([]byte, 3000)
	c.files["/Games/Tetris.tns"] = make([]byte, 40000)
	c.files["/Games/Old/deep.tns"] = []byte("deep")
	c.dirs["/Games"], c.dirs["/Games/Old"], c.dirs["/ndless"] = true, true, true
	c.files["/ndless/ndless_resources.tns"] = make([]byte, 500000)
	a, f := testApp(w, h)
	a.calc.bus = c
	return a, f, c
}
func (a *app) pickName(t *testing.T, names ...string) {
	t.Helper()
	a.calc.picked = map[int]bool{}
	for _, n := range names {
		for i, it := range a.calc.items {
			if it.name == n {
				a.calc.picked[i] = true
				a.calc.pivot = i
			}
		}
	}
	if len(a.calc.picked) != len(names) {
		t.Fatal("not there", names, a.calc.items)
	}
}

func TestCalcPage(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f, c := calcApp(t, 960, 540)
	c.plugged = false
	a.setPage(2)
	a.calm(t)
	a.png(filepath.Join(dir, "calc0.png"), 2)
	if a.calc.on {
		t.Fatal("connected to nothing")
	}
	a.toCalc([]string{"testdata/x.tns"})
	a.calm(t)
	if len(a.calc.queue) != 0 || !strings.Contains(a.calc.log.String(), "Nothing was sent") {
		t.Fatal(a.calc.log.String())
	}
	c.plugged = true
	a.calc.looked = time.Time{}
	a.calm(t)
	a.calm(t)
	if !a.calc.on || len(a.calc.items) != 3 || !a.calc.items[0].dir {
		t.Fatal(a.calc.log.String(), a.calc.items)
	}
	a.png(filepath.Join(dir, "calc1.png"), 2)
	// folders
	a.pickName(t, "Games")
	a.focus = "calc"
	a.press(keyEnter, "")
	a.calm(t)
	if a.calc.path != "/Games" || len(a.calc.items) != 2 {
		t.Fatal(a.calc.path, a.calc.items)
	}
	// sending a file and a folder, by dropping them
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "Pack", "Levels"), 0o755)
	os.WriteFile(filepath.Join(src, "Pack", "a.tns"), []byte("aaa"), 0o644)
	os.WriteFile(filepath.Join(src, "Pack", "readme.txt"), []byte("no"), 0o644)
	os.WriteFile(filepath.Join(src, "Pack", "Levels", "b.tns"), make([]byte, 5000), 0o644)
	os.WriteFile(filepath.Join(src, "one.tns"), []byte("one"), 0o644)
	a.do(func() { a.addFile(filepath.Join(src, "Pack")); a.addFile(filepath.Join(src, "one.tns")) })
	a.handle(input{})
	a.calm(t)
	if string(c.files["/Games/Pack/a.tns"]) != "aaa" || len(c.files["/Games/Pack/Levels/b.tns"]) != 5000 || string(c.files["/Games/one.tns"]) != "one" || c.files["/Games/Pack/readme.txt"] != nil {
		t.Fatal(a.calc.log.String())
	}
	a.png(filepath.Join(dir, "calc2.png"), 2)
	// the same name again asks first
	os.WriteFile(filepath.Join(src, "one.tns"), []byte("two"), 0o644)
	f.open = []string{filepath.Join(src, "one.tns")}
	a.use("calcsend")
	a.calm(t)
	if a.modal == nil {
		t.Fatal("replaced without asking")
	}
	a.png(filepath.Join(dir, "calc3.png"), 2)
	a.press(keyEsc, "")
	a.calm(t)
	if string(c.files["/Games/one.tns"]) != "one" {
		t.Fatal("sent after cancel")
	}
	a.use("calcsend")
	a.calm(t)
	a.use("modal0")
	a.calm(t)
	if string(c.files["/Games/one.tns"]) != "two" {
		t.Fatal(a.calc.log.String())
	}
	// not a .tns
	f.open = []string{filepath.Join(src, "Pack", "readme.txt")}
	a.use("calcsend")
	a.calm(t)
	if a.calc.log.notes[0].kind != 2 {
		t.Fatal(a.calc.log.String())
	}
	// rename and new folder
	a.pickName(t, "one.tns")
	a.use("calcname")
	if a.modal == nil || a.focus != "entry" {
		t.Fatal("rename")
	}
	a.png(filepath.Join(dir, "calc4.png"), 2)
	a.type_("Uno dos\n")
	a.calm(t)
	if string(c.files["/Games/Uno dos.tns"]) != "two" {
		t.Fatal(a.calc.log.String(), a.calc.items)
	}
	a.use("calcnew")
	a.type_("Fresh\n")
	a.calm(t)
	if !c.dirs["/Games/Fresh"] {
		t.Fatal(a.calc.log.String())
	}
	a.use("calcnew")
	a.type_("a/b\n")
	a.calm(t)
	if a.calc.log.notes[0].kind != 2 || c.dirs["/Games/a/b"] {
		t.Fatal("bad name")
	}
	// one file to the computer, then a whole folder
	f.saveAs = filepath.Join(src, "back.tns")
	a.pickName(t, "Uno dos.tns")
	a.use("calcget")
	a.calm(t)
	if b, _ := os.ReadFile(f.saveAs); string(b) != "two" {
		t.Fatal(a.calc.log.String())
	}
	a.use("calcup")
	a.calm(t)
	f.folder = t.TempDir()
	os.WriteFile(filepath.Join(f.folder, "Notes.tns"), []byte("mine"), 0o644)
	a.pickName(t, "Games", "Notes.tns")
	a.use("calcget")
	a.calm(t)
	if b, _ := os.ReadFile(filepath.Join(f.folder, "Games", "Old", "deep.tns")); string(b) != "deep" {
		t.Fatal(a.calc.log.String())
	}
	if b, _ := os.ReadFile(filepath.Join(f.folder, "Notes.tns")); string(b) != "mine" {
		t.Fatal("overwrote a file on the computer")
	}
	if b, _ := os.ReadFile(filepath.Join(f.folder, "Notes (2).tns")); len(b) != 3000 {
		t.Fatal("second name")
	}
	// deleting asks, and takes folders with everything in them
	a.pickName(t, "Games")
	a.use("calcdel")
	a.png(filepath.Join(dir, "calc5.png"), 2)
	a.use("modal1")
	a.calm(t)
	if !c.dirs["/Games"] {
		t.Fatal("deleted after cancel")
	}
	a.pickName(t, "Games")
	a.focus = "calc"
	a.press(keyDelete, "")
	a.use("modal0")
	a.calm(t)
	if c.dirs["/Games"] || c.dirs["/Games/Old"] || len(c.files) != 2 {
		t.Fatal(c.files, a.calc.log.String())
	}
	// the screen
	c.pic = true
	a.use("calcshot")
	a.calm(t)
	if a.modal == nil || a.modal.pic == nil {
		t.Fatal(a.calc.log.String())
	}
	a.png(filepath.Join(dir, "calc6.png"), 2)
	f.saveAs = filepath.Join(src, "pic.png")
	a.use("modal0")
	if st, err := os.Stat(f.saveAs); err != nil || st.Size() < 100 {
		t.Fatal(err)
	}
	// from the converter
	a.setPage(0)
	p, _ := filepath.Abs("testdata/DODGE.8xp")
	a.outDir = t.TempDir()
	a.addFile(p)
	a.use("convert")
	a.use("tocalc")
	a.calm(t)
	if a.page != 2 || !madeByUs(c.files["/DODGE.tns"]) {
		t.Fatal(a.calc.log.String())
	}
	// and the compiler
	a.setPage(1)
	a.press(keyF5, "")
	a.use("tocalc2")
	a.calm(t)
	if !nativeByUs(c.files["/game.tns"]) {
		t.Fatal(a.calc.log.String())
	}
	// no room
	c.free = 10
	a.use("calcfresh")
	a.calm(t)
	f.open = []string{filepath.Join(src, "Pack", "Levels", "b.tns")}
	a.use("calcsend")
	a.calm(t)
	if !strings.Contains(a.calc.log.String(), "Not enough room") {
		t.Fatal(a.calc.log.String())
	}
	if len(c.faults) > 0 {
		t.Fatal(c.faults[:min(5, len(c.faults))])
	}
	// disconnect stays off, connect works again
	a.use("calcoff")
	a.calc.looked = time.Time{}
	a.calm(t)
	if a.calc.on {
		t.Fatal("connected again by itself")
	}
	a.use("calcon")
	a.calm(t)
	if !a.calc.on {
		t.Fatal(a.calc.log.String())
	}
	// the cable comes out, and goes in again
	c.unplug()
	a.calc.looked = time.Time{}
	a.calm(t)
	if a.calc.on || !strings.Contains(a.calc.log.String(), "unplugged") {
		t.Fatal(a.calc.log.String())
	}
	c.plugged = true
	a.calc.looked = time.Time{}
	a.calm(t)
	a.calm(t)
	if !a.calc.on {
		t.Fatal(a.calc.log.String())
	}
}

func TestCalcTrouble(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	a, f, c := calcApp(t, 960, 540)
	c.busyElsewhere = true
	a.setPage(2)
	a.calm(t)
	a.calm(t)
	if a.calc.on || !strings.Contains(a.calc.log.String(), "another program") {
		t.Fatal(a.calc.log.String())
	}
	c.busyElsewhere = false
	a.use("calcon")
	a.calm(t)
	// a picture in the middle of sending, then stop
	src := t.TempDir()
	for i := 0; i < 6; i++ {
		p := filepath.Join(src, fmt.Sprint("big", i, ".tns"))
		os.WriteFile(p, make([]byte, 120000), 0o644)
		f.open = append(f.open, p)
	}
	c.slowdown = 20 * time.Millisecond
	a.use("calcsend")
	for i := 0; i < 5000 && a.calc.done.Load() < 200000; i++ {
		a.handle(input{})
		time.Sleep(time.Millisecond)
	}
	a.handle(input{})
	a.png(filepath.Join(dir, "calc7.png"), 2)
	a.close()
	a.handle(input{})
	if a.modal == nil || f.quits != 0 {
		t.Fatal("closed in the middle")
	}
	a.press(keyEsc, "")
	a.use("calcstop")
	a.calm(t)
	n := 0
	for p, b := range c.files {
		if strings.HasPrefix(p, "/big") {
			if n++; len(b) != 120000 {
				t.Fatal("half a file")
			}
		}
	}
	if n == 0 || n == 6 || !strings.Contains(a.calc.log.String(), "Stopped") {
		t.Fatal(n, a.calc.log.String())
	}
	// unplugged while sending
	c.cutAfter = c.writes + 30
	a.use("calcsend")
	a.calm(t)
	if a.modal != nil {
		a.use("modal0")
	}
	a.calm(t)
	if a.calc.on || !strings.Contains(a.calc.log.String(), "unplugged") {
		t.Fatal(a.calc.log.String())
	}
	for _, s := range [][2]int{{560, 330}, {440, 280}, {683, 384}, {1280, 720}} {
		a, _, _ := calcApp(t, s[0], s[1])
		a.setLook(1)
		a.setPage(2)
		a.calm(t)
		a.calm(t)
		if !a.calc.on || a.modal != nil {
			t.Fatal(s, a.calc.log.String())
		}
		a.png(filepath.Join(dir, fmt.Sprint("calcs", s[0], ".png")), 2)
	}
}

func TestCalcRandom(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for round := 0; round < 6; round++ {
		a, f, c := calcApp(t, 500+r.Intn(500), 300+r.Intn(260))
		tmp := t.TempDir()
		a.outDir = tmp
		one := filepath.Join(tmp, "x.tns")
		os.WriteFile(one, make([]byte, 4000), 0o644)
		f.open, f.folder, f.saveAs = []string{one}, tmp, filepath.Join(tmp, "y.tns")
		c.pic = true
		a.setPage(2)
		a.calm(t)
		for i := 0; i < 1500; i++ {
			switch r.Intn(12) {
			case 0, 1, 2, 3:
				a.click(r.Intn(a.c.w), 24+r.Intn(a.c.h-24))
			case 4:
				a.press([]int{keyUp, keyDown, keyEnter, keyBack, keyDelete, 0x71, keyF5, keyTab, keyEsc, keyPageDown, keyEnd}[r.Intn(11)], []string{"", "s"}[r.Intn(2)])
			case 5:
				a.type_("a")
			case 6:
				a.handle(input{wheel: r.Intn(3) - 1})
			case 7:
				a.addFile(one)
			case 8:
				if r.Intn(20) == 0 {
					c.unplug()
				}
			case 9:
				c.mu.Lock()
				c.plugged = true
				c.mu.Unlock()
				a.calc.looked = time.Time{}
			default:
				a.handle(input{})
				time.Sleep(100 * time.Microsecond)
			}
			if a.modal != nil && a.modal.title == "Something went wrong" {
				t.Fatal(a.modal.text)
			}
		}
		if a.modal != nil {
			a.press(keyEsc, "")
		}
		for i := 0; a.calc.busy != "" && i < 5000; i++ {
			a.handle(input{})
			time.Sleep(time.Millisecond)
		}
		if a.calc.busy != "" || strings.Contains(a.calc.log.String(), "in the app") || len(c.faults) > 0 {
			t.Fatal(a.calc.busy, a.calc.log.String(), c.faults)
		}
	}
}

// TestRetry: a game was open on the calculator when it was plugged in. Later it is closed.
func TestRetry(t *testing.T) {
	old := retryAfter
	defer func() { retryAfter = old }()
	retryAfter = 30 * time.Millisecond
	a, _, c := calcApp(t, 960, 540)
	c.busyElsewhere = true
	a.setPage(3)
	for i := 0; i < 60; i++ {
		a.handle(input{})
		time.Sleep(2 * time.Millisecond)
	}
	if a.calc.on || a.calc.fails < 2 || !strings.Contains(a.calc.log.String(), "Details: opening the cable; pretend") {
		t.Fatal(a.calc.fails, a.calc.log.String())
	}
	c.mu.Lock()
	c.busyElsewhere = false
	c.mu.Unlock()
	for i := 0; i < 500 && !(a.calc.on && a.calc.scanned); i++ {
		a.handle(input{})
		time.Sleep(2 * time.Millisecond)
	}
	if !a.calc.on || a.calc.fails != 0 || len(a.shell.games) == 0 {
		t.Fatal("does not come back", a.calc.log.String())
	}
	// after Disconnect it stays away
	a.dropLink(nil)
	for i := 0; i < 60; i++ {
		a.handle(input{})
		time.Sleep(2 * time.Millisecond)
	}
	if a.calc.on || a.calc.busy != "" {
		t.Fatal("connected although the user did not want it")
	}
}
