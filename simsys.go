package main

// What a program can ask the calculator for when it is tried out: files, memory, messages and the functions of Ndless.
// Files live in a folder of the app, so a game can save, and nothing else on the computer can be reached.

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	simMisc  = simTop - 0xF00 // small answers: names, error numbers, FILEs
	simErrno = simMisc
	simKeys  = simMisc + 8
	simDocs  = simMisc + 16
	simEnt   = simMisc + 0x40 // a directory entry
	simFiles = simMisc + 0x200
	simArgs  = simMisc + 0x700
	simRoom  = 0x30000 // kept for the stack
	simFileN = 24
)

type simFile struct {
	path       string // on this computer; empty for the console
	name       string
	data       []byte
	pos        int
	r, w, app  bool
	dirty, out bool
	unget      int
}

type simSystem struct {
	root    string // stands for the calculator's file system
	cwd     string
	startup bool
	files   map[uint32]*simFile
	dirs    map[uint32][]string
	spans   []simSpan         // free memory, sorted
	blocks  map[uint32]uint32 // in use: address to size
	warned  int
	empty   [32][]uint32
	depth   int
	lastPic time.Time
	names   map[uint32]string
}

// simLoad puts a program in memory the way Ndless does.
func simLoad(b []byte) (*simMachine, error) {
	at := 0
	if len(b) > 4 && string(b[:4]) == "bFLT" {
		return nil, errors.New("this program is in the old bFLT format, which the tester can not run")
	}
	for ; ; at += 4 { // some programs have a small loader in front for old versions of Ndless
		if at+32 > min(len(b), 40<<10) {
			return nil, errors.New("there is no program for Ndless in this file")
		}
		if string(b[at:at+4]) == "Zehn" && le.Uint32(b[at+4:]) == 1 {
			break
		}
	}
	b = b[at:]
	var h [8]int
	for i := range h {
		h[i] = int(le.Uint32(b[4*i:]))
	}
	size, rel, flags, extra, all, entry := h[2], h[3], h[4], h[5], h[6], h[7]
	pos := 32 + 4*rel + 4*flags + extra
	if size > len(b) || rel > 1<<20 || flags > 1<<10 || extra > 1<<20 || pos > size || all < size || all-pos > simSize-simRoom-0x20000 || entry >= all-pos {
		return nil, errors.New("the program is damaged or too big for the calculator")
	}
	m := &simMachine{ram: make([]byte, simSize), vram: make([]byte, simVsize), lcd: simVram, lcdc: 0x182D}
	for i := range m.ram { // not zero, as on the calculator
		m.ram[i] = 0xEE
	}
	for i := range m.vram {
		m.vram[i] = 0xFF
	}
	mem := m.ram[simBase-simLow:][:all-pos]
	clear(mem)
	rels := b[32 : 32+4*rel]
	if rel > 0 && rels[0] == 3 {
		z, err := zlib.NewReader(bytes.NewReader(b[pos:size]))
		if err == nil {
			_, err = io.ReadFull(z, mem)
			if err == io.ErrUnexpectedEOF { // the rest is .bss
				err = nil
			}
		}
		if err != nil {
			return nil, fmt.Errorf("the program is damaged (%v)", err)
		}
	} else {
		copy(mem, b[pos:size])
	}
	for i := 0; i < rel; i++ {
		k, o := rels[4*i], int(le.Uint32(rels[4*i:])>>8)
		if k > 4 {
			return nil, errors.New("the program is damaged (relocations)")
		}
		if k > 2 {
			continue
		}
		for ; ; o += 4 {
			if o+4 > len(mem) {
				return nil, errors.New("the program is damaged (relocations)")
			}
			v := le.Uint32(mem[o:])
			if k == 1 && v == 0xFFFFFFFF {
				break
			}
			if k == 2 {
				v = 0
			} else {
				v += simBase
			}
			if le.PutUint32(mem[o:], v); k != 1 {
				break
			}
		}
	}
	heap := (simBase + uint32(len(mem)) + 15) &^ 7
	m.spans = []simSpan{{heap, simStack - simRoom - heap}}
	m.r[15] = simBase + uint32(entry)
	m.blocks, m.files, m.dirs = map[uint32]uint32{}, map[uint32]*simFile{}, map[uint32][]string{}
	m.cwd = "/documents"
	return m, nil
}

// simRun runs a program to its end. A simStop is given back as an error; its text is empty when the user stopped it.
func simRun(io *simIO, b []byte, root, file string, args []string, startup bool, depth int) (result int32, err error) {
	m, err := simLoad(b)
	if err != nil {
		return 0, err
	}
	m.places = placesOf(b)
	m.io, m.root, m.startup, m.depth = io, root, startup, depth
	at := uint32(simArgs)
	args = append([]string{file}, args...)
	str := at + 4*uint32(len(args)+1)
	for i, a := range args {
		if str+uint32(len(a))+1 > simTop {
			return 0, errors.New("the names given to the program are too long")
		}
		m.store32(at+4*uint32(i), str)
		str += uint32(m.setStr(str, a, len(a)+1))
	}
	m.store32(at+4*uint32(len(args)), 0)
	copy(m.mem(simDocs, 16), "/documents/\x00")
	m.store32(simErrno, 0)
	m.store32(simKeys, 3) // a touchpad
	for i := uint32(1); i < 13; i++ {
		m.r[i] = 0xBAD00000 + i
	}
	m.r[0], m.r[1], m.r[13], m.r[14] = uint32(len(args)), at, simStack, simExit
	defer func() {
		if x := recover(); x != nil {
			s, ok := x.(simStop)
			if !ok {
				if os.Getenv("SIMDEBUG") != "" {
					debug.PrintStack()
				}
				s.why = fmt.Sprintf("the tester itself has a problem: %v", x)
			}
			err = s
		}
		m.closeAll()
	}()
	return m.run(), nil
}

func (s simStop) Error() string { return s.why }

func (m *simMachine) closeAll() {
	var open []string
	for _, f := range m.files {
		if f.path != "" {
			if f.w {
				open = append(open, f.name)
			}
			m.flush(f)
		}
	}
	if sort.Strings(open); len(open) > 0 {
		m.io.print([]byte("[tester] never closed with fclose: " + strings.Join(open, ", ") + "\n"))
	}
}

/* ---- small helpers ---- */

func (m *simMachine) str(a uint32) string {
	if a == 0 {
		m.bad(0, "read")
	}
	b := m.mem(a, 1)
	if o := a - simLow; o < simSize {
		b = m.ram[o:]
	}
	n := bytes.IndexByte(b, 0)
	if n < 0 || n > 1<<20 {
		m.die("a text at 0x%08X has no end", a)
	}
	return string(b[:n])
}

func (m *simMachine) setStr(a uint32, s string, room int) int {
	if room <= 0 {
		return 0
	}
	if len(s) >= room {
		s = s[:room-1]
	}
	b := m.mem(a, len(s)+1)
	copy(b, s)
	b[len(s)] = 0
	return len(s) + 1
}

func (m *simMachine) str16(a uint32) string {
	var u []uint16
	for ; len(u) < 4000; a += 2 {
		v := uint16(m.load16(a))
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}

func (m *simMachine) arg(n int) uint32 { // counted from 0
	if n < 4 {
		return m.r[n]
	}
	return m.load32(m.r[13] + uint32(n-4)*4)
}

/* ---- files ---- */

// real turns a name on the calculator into one in the folder of the tester.
func (m *simMachine) real(name string) (string, string) {
	p := strings.ReplaceAll(name, "\\", "/")
	if len(p) > 1 && p[1] == ':' {
		p = p[2:]
	}
	if !strings.HasPrefix(p, "/") {
		p = m.cwd + "/" + p
	}
	p = path.Clean(p) // can not lead out of "/"
	if p != "/" && !filepath.IsLocal(filepath.FromSlash(p[1:])) {
		p = "/documents/_"
	}
	return filepath.Join(m.root, filepath.FromSlash(p)), p
}

func (m *simMachine) fail(errno uint32) uint32 {
	m.store32(simErrno, errno)
	return 0xFFFFFFFF
}

func (m *simMachine) isFile(a uint32) bool { return m.files[a] != nil }

func (m *simMachine) file(a uint32) *simFile {
	f := m.files[a]
	if f == nil {
		if a == 0 {
			m.die("it used a file that could not be opened. Check the result of fopen for NULL")
		}
		m.die("it used a file that is not open, maybe after fclose")
	}
	return f
}

func (m *simMachine) slot(f *simFile) uint32 {
	for i := uint32(0); i < simFileN; i++ {
		if a := simFiles + i*32; m.files[a] == nil {
			clear(m.mem(a, 32))
			m.files[a], f.unget = f, -1
			return a
		}
	}
	m.die("it has %d files open. The calculator has no room for so many, maybe an fclose is missing", simFileN)
	return 0
}

func (m *simMachine) fopen(name, mode string) uint32 {
	p, n := m.real(name)
	f := &simFile{path: p, name: path.Base(n)}
	st, err := os.Stat(p)
	exists := err == nil
	plus := strings.Contains(mode, "+")
	switch {
	case exists && st.IsDir(), !exists && strings.HasPrefix(mode, "r"):
		m.fail(2)
		return 0
	case strings.HasPrefix(mode, "r"):
		f.r, f.w = true, plus
	case strings.HasPrefix(mode, "w"):
		f.r, f.w, f.dirty = plus, true, true
	case strings.HasPrefix(mode, "a"):
		f.r, f.w, f.app, f.dirty = plus, true, true, !exists
	default:
		m.fail(22)
		return 0
	}
	if exists && mode[0] != 'w' {
		if f.data, err = os.ReadFile(p); err != nil {
			m.fail(13)
			return 0
		}
	}
	if f.dirty && !m.flush(f) {
		m.fail(2)
		return 0
	}
	return m.slot(f)
}

func (m *simMachine) flush(f *simFile) bool {
	if !f.dirty || f.path == "" {
		return true
	}
	f.dirty = false
	return os.WriteFile(f.path, f.data, 0o644) == nil
}

func (m *simMachine) fread(h uint32, b []byte) int {
	f := m.file(h)
	n := 0
	if f.unget >= 0 && len(b) > 0 {
		b[0], n, f.unget = byte(f.unget), 1, -1
	}
	if f.r && f.pos < len(f.data) {
		k := copy(b[n:], f.data[f.pos:])
		n += k
		f.pos += k
	}
	if n < len(b) {
		m.store32(h+12, m.load32(h+12)|0x10)
	}
	return n
}

func (m *simMachine) fwrite(h uint32, b []byte) int {
	f := m.file(h)
	if f.out {
		m.io.print(b)
		return len(b)
	}
	if !f.w {
		return 0
	}
	if f.app {
		f.pos = len(f.data)
	}
	if grow := f.pos + len(b) - len(f.data); grow > 0 {
		if f.pos+len(b) > 64<<20 {
			m.die("it writes more than 64 MB to %s", f.name)
		}
		f.data = append(f.data, make([]byte, grow)...)
	}
	copy(f.data[f.pos:], b)
	f.pos += len(b)
	f.dirty = f.dirty || len(b) > 0
	return len(b)
}

/* ---- memory ---- */

type simSpan struct{ at, size uint32 }

// malloc: small sizes come in powers of two, the others are cut from the free pieces, the first that fits.
func (m *simMachine) malloc(n uint32) uint32 {
	if n > simSize {
		return 0
	}
	size := max(16, (n+15)&^7)
	if size <= 2048 {
		k := bits.Len32(size - 1)
		size = 1 << k
		if e := m.empty[k]; len(e) > 0 {
			a := e[len(e)-1]
			m.empty[k] = e[:len(e)-1]
			m.blocks[a] = size
			return a
		}
	}
	for i := range m.spans {
		if s := &m.spans[i]; s.size >= size {
			a := s.at
			if s.at, s.size = s.at+size, s.size-size; s.size == 0 {
				m.spans = append(m.spans[:i], m.spans[i+1:]...)
			}
			m.blocks[a] = size
			return a
		}
	}
	return 0
}

func (m *simMachine) free(a uint32) {
	if a == 0 {
		return
	}
	size, ok := m.blocks[a]
	if !ok {
		if m.warned++; m.warned <= 20 {
			m.io.print([]byte(fmt.Sprintf("[tester] free() of 0x%08X, which is not in use. The calculator can crash here\n", a)))
		}
		return
	}
	delete(m.blocks, a)
	if size <= 2048 {
		k := bits.Len32(size - 1)
		m.empty[k] = append(m.empty[k], a)
		return
	}
	i := sort.Search(len(m.spans), func(i int) bool { return m.spans[i].at > a })
	m.spans = append(m.spans, simSpan{})
	copy(m.spans[i+1:], m.spans[i:])
	m.spans[i] = simSpan{a, size}
	if i+1 < len(m.spans) && a+size == m.spans[i+1].at {
		m.spans[i].size += m.spans[i+1].size
		m.spans = append(m.spans[:i+1], m.spans[i+2:]...)
	}
	if i > 0 && m.spans[i-1].at+m.spans[i-1].size == a {
		m.spans[i-1].size += m.spans[i].size
		m.spans = append(m.spans[:i], m.spans[i+1:]...)
	}
}

/* ---- messages ---- */

func (m *simMachine) message(title, text string, buttons []string) uint32 {
	b := &simBox{title: title, text: text, buttons: buttons}
	io := m.io
	io.mu.Lock()
	io.box = b
	io.mu.Unlock()
	io.shown()
	for {
		io.mu.Lock()
		n := b.answer
		if n != 0 {
			io.box = nil
		}
		io.mu.Unlock()
		if n != 0 {
			io.shown()
			return uint32(n)
		}
		time.Sleep(10 * time.Millisecond)
		if io.quit.Load() {
			io.mu.Lock()
			io.box = nil
			io.mu.Unlock()
			io.check()
		}
	}
}

/* ---- the calls ---- */

var callNames = sync.OnceValue(func() map[uint32]string {
	out := map[uint32]string{}
	z, err := zip.NewReader(bytes.NewReader(sdkZip), int64(len(sdkZip)))
	if err != nil {
		return out
	}
	f, err := z.Open("include/syscall-list.h")
	if err != nil {
		return out
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	for _, s := range regexp.MustCompile(`(?m)^#define e_(\w+) (\d+)`).FindAllStringSubmatch(string(b), -1) {
		n, _ := strconv.Atoi(s[2])
		out[uint32(n)] = s[1]
	}
	return out
})

func (m *simMachine) call(n uint32) {
	r := &m.r
	wide := false
	res := m.answer(n, &wide)
	r[0] = res
	if !wide {
		r[1] = 0xDEAD0001
	}
	r[2], r[3], r[12] = 0xDEAD0002, 0xDEAD0003, 0xDEAD000C
	r[14] = r[15] | b2u(m.thumb)
}

func (m *simMachine) answer(n uint32, wide *bool) uint32 {
	r := &m.r
	a, b, c, d := r[0], r[1], r[2], r[3]
	switch n {
	/* files */
	case 0:
		return m.fopen(m.str(a), m.str(b))
	case 1:
		if b == 0 || c == 0 {
			return 0
		}
		return uint32(m.fread(d, m.mem(a, int(b)*int(c)))) / b
	case 2:
		if b == 0 || c == 0 {
			return 0
		}
		return uint32(m.fwrite(d, m.mem(a, int(b)*int(c)))) / b
	case 3:
		f := m.file(a)
		if f.path == "" {
			return 0
		}
		delete(m.files, a)
		return b2u(!m.flush(f)) * 0xFFFFFFFF
	case 4: // fgets
		buf := m.mem(a, int(b))
		i := 0
		for i < int(b)-1 {
			if m.fread(c, buf[i:i+1]) == 0 {
				break
			}
			if i++; buf[i-1] == '\n' {
				break
			}
		}
		if i == 0 {
			return 0
		}
		buf[i] = 0
		return a
	case 33:
		f := m.file(a)
		p := int(int32(b))
		switch c {
		case 1:
			p += f.pos
			if f.unget >= 0 {
				p--
			}
		case 2:
			p += len(f.data)
		}
		if p < 0 {
			return m.fail(22)
		}
		f.pos, f.unget = p, -1
		m.store32(a+12, 0)
		return 0
	case 52:
		var x [1]byte
		if m.fread(a, x[:]) == 0 {
			return 0xFFFFFFFF
		}
		return uint32(x[0])
	case 54:
		m.fwrite(b, []byte{byte(a)})
		return a & 255
	case 65:
		if a == 0xFFFFFFFF {
			return a
		}
		m.file(b).unget = int(a & 255)
		m.store32(b+12, m.load32(b+12)&^0x10)
		return a & 255
	case 69:
		if a != 0 {
			m.flush(m.file(a))
		}
		return 0
	case 74:
		return 0
	case 89:
		f := m.file(a)
		if f.unget >= 0 {
			return uint32(f.pos - 1)
		}
		return uint32(f.pos)
	case 15:
		p, _ := m.real(m.str(a))
		if os.Mkdir(p, 0o755) != nil {
			return m.fail(17)
		}
		return 0
	case 16, 19, 70:
		p, name := m.real(m.str(a))
		if st, err := os.Stat(p); err != nil || name == "/" || name == "/documents" || st.IsDir() != (n == 16) || os.Remove(p) != nil {
			return m.fail(2)
		}
		return 0
	case 17, 53:
		p, n := m.real(m.str(a))
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return m.fail(2)
		}
		m.cwd = n
		return 0
	case 18:
		p, _ := m.real(m.str(a))
		st, err := os.Stat(p)
		if err != nil {
			return m.fail(2)
		}
		clear(m.mem(b, 36))
		mode := uint32(0o100644)
		if st.IsDir() {
			mode = 0o40755
		} else {
			m.store32(b+20, uint32(st.Size()))
		}
		m.store32(b+8, mode)
		m.store16(b+12, 1)
		for i := uint32(24); i < 36; i += 4 {
			m.store32(b+i, uint32(st.ModTime().Unix()))
		}
		return 0
	case 20:
		p, _ := m.real(m.str(a))
		q, _ := m.real(m.str(b))
		if _, err := os.Stat(q); err == nil && p != q {
			return m.fail(17)
		}
		if os.Rename(p, q) != nil {
			return m.fail(2)
		}
		return 0
	case 34:
		m.setStr(b, strings.TrimPrefix(m.cwd, "/"), 256)
		return 0
	case 265:
		m.setStr(a, m.cwd, int(b))
		return a
	case 95:
		p, _ := m.real(m.str(a))
		l, err := os.ReadDir(p)
		if err != nil {
			m.fail(2)
			return 0
		}
		names := []string{".", ".."}
		for _, e := range l {
			names = append(names, e.Name())
		}
		h := uint32(simFiles + 4)
		for m.dirs[h] != nil {
			h += 4
		}
		if len(m.dirs) > 30 {
			m.die("it has too many folders open, maybe a closedir is missing")
		}
		m.dirs[h] = names
		return h
	case 96:
		l := m.dirs[a]
		if l == nil {
			m.die("readdir was used on a folder that is not open. Check the result of opendir for NULL")
		}
		if len(l) == 1 && l[0] == "" {
			return 0
		}
		name := l[0]
		if m.dirs[a] = l[1:]; len(l) == 1 {
			m.dirs[a] = []string{""}
		}
		m.setStr(simEnt, name, 0x180)
		return simEnt
	case 97:
		delete(m.dirs, a)
		return 0
	case 297:
		return simDocs
	case 0x800000 | 71, 0x800000 | 72, 0x800000 | 73, 71, 72, 73:
		for h, f := range m.files {
			if f.path == "" && f.out == (n&255 != 71) {
				return h
			}
		}
		return m.slot(&simFile{out: n&255 != 71})

	/* memory and text */
	case 5:
		return m.malloc(a)
	case 6:
		m.free(a)
		return 0
	case 49:
		p := uint32(0)
		if t := uint64(a) * uint64(b); t < simSize {
			if p = m.malloc(uint32(t)); p != 0 {
				clear(m.mem(p, int(t)))
			}
		}
		return p
	case 50:
		if a == 0 {
			return m.malloc(b)
		}
		k, ok := m.blocks[a]
		if !ok {
			m.die("realloc was used on memory that is not in use")
		}
		if k >= b {
			return a
		}
		p := m.malloc(b)
		if p != 0 {
			copy(m.mem(p, int(b)), m.mem(a, int(k)))
			m.free(a)
		}
		return p
	case 7:
		if c > 0 {
			t := m.mem(a, int(c))
			for i := range t {
				t[i] = byte(b)
			}
		}
		return a
	case 8, 55:
		if c > 0 {
			copy(m.mem(a, int(c)), m.mem(b, int(c)))
		}
		return a
	case 9:
		if c == 0 {
			return 0
		}
		return uint32(int32(bytes.Compare(m.mem(a, int(c)), m.mem(b, int(c)))))
	case 13:
		u := utf16.Encode([]rune(m.str(b)))
		for i := 0; i < int(c)/2; i++ {
			if i >= len(u) || i == int(c)/2-1 {
				m.store16(a+uint32(2*i), 0)
				break
			}
			m.store16(a+uint32(2*i), uint32(u[i]))
		}
		return a
	case 26:
		return uint32(int32(strings.Compare(m.str(a), m.str(b))))
	case 58:
		x, y := m.str(a), m.str(b)
		return uint32(int32(strings.Compare(x[:min(len(x), int(c))], y[:min(len(y), int(c))])))
	case 27:
		s := m.str(b)
		m.setStr(a, s, len(s)+1)
		return a
	case 37:
		if t := m.str(b); c > 0 {
			x := m.mem(a, int(c))
			clear(x[copy(x, t):])
		}
		return a
	case 28, 67:
		s, t := m.str(a), m.str(b)
		if n == 28 {
			t = t[:min(len(t), int(c))]
		}
		m.setStr(a+uint32(len(s)), t, len(t)+1)
		return a
	case 29:
		return uint32(len(m.str(a)))
	case 31, 57:
		s := m.str(a) + "\x00"
		i := strings.IndexByte(s, byte(b))
		if n == 31 {
			i = strings.LastIndexByte(s, byte(b))
		}
		if i < 0 {
			return 0
		}
		return a + uint32(i)
	case 68:
		if i := strings.Index(m.str(a), m.str(b)); i >= 0 {
			return a + uint32(i)
		}
		return 0
	case 35:
		v := uint32(0)
		for i, x := range m.mem(a, 4) {
			v |= uint32(x) << (8 * i)
		}
		return v
	case 36:
		return uint32(le.Uint16(m.mem(a, 2)))
	case 38:
		return b2u(a|32 >= 'a' && a|32 <= 'z')
	case 39:
		return b2u(a < 128)
	case 40:
		return b2u(a >= '0' && a <= '9')
	case 41:
		return b2u(a >= 'a' && a <= 'z')
	case 42:
		return b2u(a >= 32 && a < 127)
	case 43:
		return b2u(a == 32 || a >= 9 && a <= 13)
	case 44:
		return b2u(a >= 'A' && a <= 'Z')
	case 45:
		return b2u(a >= '0' && a <= '9' || a|32 >= 'a' && a|32 <= 'f')
	case 46:
		if a >= 'A' && a <= 'Z' {
			a += 32
		}
		return a
	case 62:
		if a >= 'a' && a <= 'z' {
			a -= 32
		}
		return a
	case 47:
		v, _ := strconv.Atoi(numberAt(m.str(a), false))
		return uint32(int32(v))
	case 48:
		v, _ := strconv.ParseFloat(numberAt(m.str(a), true), 64)
		u := math.Float64bits(v)
		r[1], *wide = uint32(u>>32), true
		return uint32(u)
	case 61:
		return simErrno

	/* printing */
	case 22:
		m.io.print([]byte(m.str(a) + "\n"))
		return 0
	case 10:
		return m.printed(m.format(m.str(a), 1, 0))
	case 333:
		return m.printed(m.format(m.str(a), 0, b))
	case 12:
		return uint32(m.fwrite(a, []byte(m.format(m.str(b), 2, 0))))
	case 334:
		return uint32(m.fwrite(a, []byte(m.format(m.str(b), 0, c))))
	case 11, 32, 332, 335:
		var s string
		room := 1 << 20
		switch n {
		case 11:
			s = m.format(m.str(b), 2, 0)
		case 32:
			s = m.format(m.str(b), 0, c)
		case 332:
			s, room = m.format(m.str(c), 3, 0), int(b)
		default:
			s, room = m.format(m.str(c), 0, d), int(b)
		}
		m.setStr(a, s, room)
		return uint32(len(s))

	/* messages */
	case 30:
		m.message(m.str16(b), m.str16(c), []string{"OK"})
		return 1
	case 93, 94:
		l := []string{m.str16(d), m.str16(m.arg(5))}
		v := []uint32{m.arg(4), m.arg(6)}
		if n == 94 {
			l, v = append(l, m.str16(m.arg(7))), append(v, m.arg(8))
		}
		return v[m.message(m.str16(b), m.str16(c), l)-1]

	/* keys */
	case 75:
		return m.touchpad(a, b, c)
	case 76:
		return 1
	case 0x800000 | 59:
		return simKeys

	/* the rest */
	case 14:
		return 0xC0
	case 21:
		panic(simStop{why: "it ended itself with TCC_Terminate_Task"})
	case 0x200001, 0x200005, 0x200007:
		return 0
	case 0x200000: // an address inside TI's system
		return 0
	case 0x200002:
		return 1
	case 0x200003:
		return b2u(m.startup)
	case 0x200006:
		return 2030
	case 0x200008:
		return 0
	case 0x200009:
		return 2
	case 0x20000A:
		return m.exec(a, b, c)
	case 0x20000B:
		return 45
	case 0x20000C:
		return b2u(simKnows(a))
	case 0x20000D:
		if a > 6 {
			return 0
		}
		return simBlit + 4*a
	case 0x20000E:
		return 0
	case 0x20000F:
		if a != 0xFFFFFFFF && a > 6 {
			return 0
		}
		mode := uint32(6)
		switch a {
		case 1:
			mode = 2
		case 4:
			mode = 3
		case 5, 6:
			mode = 4
		}
		m.lcdc = m.lcdc&^14 | mode<<1
		return 1
	}
	name := callNames()[n&0x1FFFFF]
	switch {
	case n&0x200000 != 0:
		m.die("it uses function %d of Ndless, which the tester does not have", n&0x1FFFFF)
	case name != "":
		m.die("it uses %s, a function of TI's own system. The tester has only what Ndless and the C library need, so this program needs the real calculator", name)
	}
	m.die("it uses system function %d, which the tester does not have", n)
	return 0
}

func simKnows(n uint32) bool {
	return n < 98 && !(n >= 77 && n <= 88) && !(n >= 90 && n <= 92) && !(n >= 23 && n <= 25) || n == 265 || n == 297 || n >= 332 && n <= 335
}

func (m *simMachine) printed(s string) uint32 {
	m.io.print([]byte(s))
	return uint32(len(s))
}

func numberAt(s string, dot bool) string {
	s = strings.TrimLeft(s, " \t\r\n")
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || i == 0 && (s[i] == '-' || s[i] == '+') || dot && strings.IndexByte(".eE", s[i]) >= 0) {
		i++
	}
	return s[:i]
}

// format is printf. The values are arguments from number n on, or a va_list.
func (m *simMachine) format(f string, n int, list uint32) string {
	next := func() uint32 {
		if list != 0 {
			list += 4
			return m.load32(list - 4)
		}
		n++
		return m.arg(n - 1)
	}
	pair := func() uint64 { // 8-byte values start at even places
		if list != 0 {
			list = (list + 7) &^ 7
		} else {
			n = (n + 1) &^ 1
		}
		lo := next()
		return uint64(next())<<32 | uint64(lo)
	}
	var o strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			o.WriteByte(f[i])
			continue
		}
		j := i + 1
		spec := "%"
		for ; j < len(f) && strings.IndexByte("-+ #0123456789.*", f[j]) >= 0; j++ {
			if f[j] == '*' {
				spec += strconv.Itoa(int(int32(next())))
			} else {
				spec += string(f[j])
			}
		}
		long := 0
		for ; j < len(f) && strings.IndexByte("lhzjtL", f[j]) >= 0; j++ {
			if f[j] == 'l' {
				long++
			}
		}
		if j >= len(f) {
			break
		}
		switch c := f[j]; c {
		case '%':
			o.WriteByte('%')
		case 'd', 'i', 'u', 'x', 'X', 'o':
			v := "d"
			if c != 'i' && c != 'u' {
				v = string(c)
			}
			switch {
			case long > 1 && (c == 'd' || c == 'i'):
				fmt.Fprintf(&o, spec+v, int64(pair()))
			case long > 1:
				fmt.Fprintf(&o, spec+v, pair())
			case c == 'd' || c == 'i':
				fmt.Fprintf(&o, spec+v, int32(next()))
			default:
				fmt.Fprintf(&o, spec+v, next())
			}
		case 'c':
			fmt.Fprintf(&o, spec+"s", string([]byte{byte(next())}))
		case 'p':
			fmt.Fprintf(&o, "0x%x", next())
		case 's':
			s := "(null)"
			if p := next(); p != 0 {
				s = m.str(p)
			}
			fmt.Fprintf(&o, spec+"s", s)
		case 'f', 'F', 'g', 'G', 'e', 'E':
			fmt.Fprintf(&o, spec+string(c), math.Float64frombits(pair()))
		default:
			o.WriteString(f[i : j+1])
		}
		i = j
	}
	return o.String()
}

func (m *simMachine) touchpad(from, to, at uint32) uint32 {
	if to < from || to-from > 64 {
		return 0
	}
	b := m.mem(at, int(to-from)+1)
	clear(b)
	if from == 4 {
		copy(b, []byte{0x0B, 0x66, 0x07, 0xB2}) // its size
		return 1
	}
	v := m.io.pad.Load()
	x, y := v>>16&0xFFFF, v&0xFFFF
	all := [11]byte{byte(v >> 33 & 1), 0, byte(x >> 8), byte(x), byte(y >> 8), byte(y), 0, 0, 0, 0, byte(v >> 32 & 1)}
	if from < 11 {
		copy(b, all[from:])
	}
	return 1
}

// exec runs another program from this one, like the shell does.
func (m *simMachine) exec(p, argc, argv uint32) uint32 {
	file, name := m.real(m.str(p))
	b, err := os.ReadFile(file)
	if err != nil || m.depth > 3 {
		return 0xDEAD
	}
	if !isNative(b) {
		m.io.print([]byte("[tester] " + path.Base(name) + " is no program for Ndless; the calculator would open it as a document\n"))
		return 0xDEAD
	}
	var args []string
	for i := uint32(0); i < argc && i < 16; i++ {
		args = append(args, m.str(m.load32(argv+4*i)))
	}
	code, err := simRun(m.io, b, m.root, name, args, false, m.depth+1)
	if err != nil {
		var s simStop
		if !errors.As(err, &s) {
			m.io.print([]byte("[tester] " + path.Base(name) + ": " + err.Error() + "\n"))
			return 0xDEAD
		}
		if s.why != "" {
			s.why = path.Base(name) + ": " + s.why
		}
		panic(s)
	}
	return uint32(code)
}
