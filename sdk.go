package main

// Building programs with GCC and the Ndless SDK. GCC itself is not part of NspireTools: the Arm GNU Toolchain has to be
// on the computer. Everything else (headers, libraries, start code) is in sdk.zip, see sdk/pack.py. This file does the
// work of nspire-gcc, nspire-ld, genzehn and make-prg, so no shell, make or Python is needed.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed sdk.zip
var sdkZip []byte

// The .zip for Windows, as Arm's install guide (learn.arm.com/install-guides/gcc/arm-gnu) links it, and the list of all versions.
const (
	gccZip  = "https://gitlab.arm.com/api/v4/projects/10698/packages/generic/gnu-toolchain/15.3.rel1/arm-gnu-toolchain-15.3.rel1-mingw-w64-x86_64-arm-none-eabi.zip"
	gccPage = "https://gitlab.arm.com/tooling/gnu-toolchains-for-arm"
)

func sdkID() string {
	s := sha256.Sum256(sdkZip)
	return hex.EncodeToString(s[:6])
}

/* ---- finding GCC ---- */

type toolchain struct {
	bin     string // folder with arm-none-eabi-gcc
	version string
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

func (t *toolchain) tool(n string) string { return filepath.Join(t.bin, exeName("arm-none-eabi-"+n)) }

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// gccIn looks for the compiler in a folder and up to deep folders below it.
func gccIn(dir string, deep int) string {
	if dir == "" {
		return ""
	}
	want := exeName("arm-none-eabi-gcc")
	for _, d := range []string{dir, filepath.Join(dir, "bin")} {
		if isFile(filepath.Join(d, want)) {
			return d
		}
	}
	if deep > 0 {
		l, _ := os.ReadDir(dir)
		sort.Slice(l, func(i, j int) bool { return newer(digitsOf(l[i].Name()), digitsOf(l[j].Name())) }) // the newest first
		for _, e := range l {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				if d := gccIn(filepath.Join(dir, e.Name()), deep-1); d != "" {
					return d
				}
			}
		}
	}
	return ""
}

var digitsRe = regexp.MustCompile(`\d+(\.\d+)*`)

func digitsOf(s string) string { return digitsRe.FindString(s) }

// findGCC looks where the Arm GNU Toolchain usually is. chosen is a folder the user pointed at, own the one the app unpacks into.
func findGCC(chosen, own string) *toolchain {
	try := []string{gccIn(chosen, 3), gccIn(own, 2)}
	if p, err := exec.LookPath("arm-none-eabi-gcc"); err == nil {
		if q, err := filepath.EvalSymlinks(p); err == nil && isFile(filepath.Join(filepath.Dir(q), exeName("arm-none-eabi-gcc"))) {
			p = q
		}
		try = append(try, filepath.Dir(p))
	}
	var roots []string
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "LOCALAPPDATA"} {
		if d := os.Getenv(v); d != "" {
			roots = append(roots, d, filepath.Join(d, "Programs"))
		}
	}
	if d := downloads(); d != "" {
		roots = append(roots, d)
	}
	for _, r := range roots {
		l, _ := os.ReadDir(r)
		for _, e := range l {
			if n := strings.ToLower(e.Name()); e.IsDir() && (strings.HasPrefix(n, "arm") || strings.Contains(n, "gnu") && strings.Contains(n, "arm")) {
				try = append(try, gccIn(filepath.Join(r, e.Name()), 3))
			}
		}
	}
	if runtime.GOOS == "windows" {
		for _, d := range []string{`C:\msys64\mingw64`, `C:\msys64\ucrt64`, `C:\arm-gnu-toolchain`, `C:\ndless-sdk\toolchain\install`} {
			try = append(try, gccIn(d, 1))
		}
	}
	for _, d := range try {
		if d != "" {
			t := &toolchain{bin: d}
			if t.check() == nil {
				return t
			}
		}
	}
	return nil
}

func (t *toolchain) check() error {
	ctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, t.tool("gcc"), "-dumpfullversion", "-dumpversion")
	quiet(c)
	out, err := c.Output()
	if err != nil {
		return err
	}
	if t.version = digitsOf(string(out)); t.version == "" {
		return errors.New("this is not GCC")
	}
	return nil
}

// findGCCZip gives the toolchain's .zip in Downloads.
func findGCCZip(dir string) string {
	l, _ := os.ReadDir(dir)
	best := ""
	for _, e := range l {
		n := strings.ToLower(e.Name())
		if strings.HasPrefix(n, "arm-gnu-toolchain") && strings.Contains(n, "arm-none-eabi") && strings.HasSuffix(n, ".zip") && (runtime.GOOS != "windows" || strings.Contains(n, "mingw")) {
			if st, err := e.Info(); err != nil || st.Size() < 100 { // Firefox makes an empty file while it is downloading
				continue
			}
			if best == "" || newer(digitsOf(e.Name()), digitsOf(best)) {
				best = e.Name()
			}
		}
	}
	if best == "" {
		return ""
	}
	return filepath.Join(dir, best)
}

// gccPart says whether a file of the toolchain is worth unpacking: the parts for other processors, the debugger and
// the manuals are three quarters of it.
func gccPart(n string) bool {
	n = strings.ToLower(n)
	for _, s := range []string{"/share/doc/", "/share/info/", "/share/man/", "/share/gdb/", "/share/locale/", "/bin/arm-none-eabi-gdb", "/f951", "/finclude/", "gfortran", "/lib/python", "/plugin/", "/bin/arm-none-eabi-lto-dump"} {
		if strings.Contains(n, s) {
			return false
		}
	}
	for _, s := range []string{"/lib/", "/lib/gcc/arm-none-eabi/", "/include/c++/"} {
		if i := strings.Index(n, s); i >= 0 {
			for _, p := range strings.Split(n[i+len(s):], "/") {
				if p == "thumb" || p == "arm" { // libraries for other processors, except plain Thumb
					return strings.Contains(n, "/thumb/nofp/") || strings.HasSuffix(n, "/") // folders do no harm
				}
			}
		}
	}
	return true
}

// unpackZip unpacks the wanted files. done gets the part that is finished, from 0 to 100.
func unpackZip(ctx context.Context, r *zip.Reader, dir string, want func(string) bool, done func(int)) error {
	var total, now uint64
	for _, f := range r.File {
		if want == nil || want("/"+f.Name) {
			total += f.UncompressedSize64
		}
	}
	if total > 6<<30 {
		return errors.New("the .zip is too big")
	}
	last := -1
	for _, f := range r.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if want != nil && !want("/"+f.Name) {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(strings.TrimSuffix(f.Name, "/"))) {
			return errors.New("the .zip has a file name that points outside")
		}
		to := filepath.Join(dir, filepath.FromSlash(f.Name))
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if !f.Mode().IsRegular() {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if f.Mode()&0o111 != 0 {
			mode = 0o755
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err == nil {
			_, err = io.Copy(out, io.LimitReader(in, int64(f.UncompressedSize64)))
			if e := out.Close(); err == nil {
				err = e
			}
		}
		in.Close()
		if err != nil {
			return err
		}
		now += f.UncompressedSize64
		if p := int(now * 100 / max(1, total)); p != last && done != nil {
			last = p
			done(p)
		}
	}
	return nil
}

// installGCC unpacks the toolchain's .zip into dir.
func installGCC(ctx context.Context, file, dir string, done func(int)) (*toolchain, error) {
	r, err := zip.OpenReader(file)
	if err != nil {
		return nil, errors.New("this .zip cannot be read. If it is still downloading, wait until it is finished")
	}
	defer r.Close()
	part := dir + ".part"
	os.RemoveAll(part)
	if err = unpackZip(ctx, &r.Reader, part, gccPart, done); err == nil && gccIn(part, 2) == "" {
		err = errors.New("there is no " + exeName("arm-none-eabi-gcc") + " in it. Get the .zip for Windows hosts, bare-metal target (arm-none-eabi)")
	}
	if err != nil {
		os.RemoveAll(part)
		return nil, err
	}
	os.RemoveAll(dir)
	if err = os.Rename(part, dir); err != nil {
		time.Sleep(2 * time.Second) // a virus scanner may still be looking at the new files
		if err = os.Rename(part, dir); err != nil {
			return nil, err
		}
	}
	t := &toolchain{bin: gccIn(dir, 2)}
	if err = t.check(); err != nil {
		return nil, fmt.Errorf("the compiler does not start: %v", err)
	}
	return t, nil
}

/* ---- running GCC ---- */

type gccNote struct {
	file string // full name, or empty
	srcNote
}

func (n gccNote) line(root string) string {
	k := "Note"
	if n.fatal {
		k = "Error"
	}
	where := ""
	if n.file != "" {
		f := n.file
		if r, err := filepath.Rel(root, f); err == nil && filepath.IsLocal(r) {
			f = r
		} else {
			f = filepath.Base(f)
		}
		where = " in " + f
		if n.srcNote.line > 0 {
			where += fmt.Sprintf(" line %d", n.srcNote.line)
		}
	} else if n.srcNote.line > 0 {
		where = fmt.Sprintf(" in line %d", n.srcNote.line)
	}
	return k + where + ": " + n.text
}

var gccLineRe = regexp.MustCompile(`^((?:[A-Za-z]:)?[^:\n]+):(\d+):(?:\d+:)? (fatal error|error|warning): (.*)$`)
var undefinedRe = regexp.MustCompile("undefined reference to [`'\"]([^'\"]+)['\"]")

// gccNotes turns what the compiler or the linker says into messages for the panel.
func gccNotes(text, dir string) (out []gccNote) {
	seen := map[string]bool{}
	add := func(n gccNote) {
		if k := fmt.Sprint(n); !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if m := gccLineRe.FindStringSubmatch(l); m != nil {
			f := filepath.FromSlash(m[1])
			if !filepath.IsAbs(f) {
				f = filepath.Join(dir, f)
			}
			n, _ := strconv.Atoi(m[2])
			add(gccNote{f, srcNote{n, m[4], m[3] != "warning"}})
			continue
		}
		if m := undefinedRe.FindStringSubmatch(l); m != nil {
			t := "nothing defines " + m[1]
			if h := whereFrom(m[1]); h != "" {
				t += ". " + h
			}
			add(gccNote{"", srcNote{0, t, true}})
			continue
		}
		switch {
		case strings.Contains(l, "cannot find -l"):
			add(gccNote{"", srcNote{0, "the library " + l[strings.Index(l, "cannot find -l")+12:] + " is not here. Its .a file belongs in the project's folder", true}})
		case strings.Contains(l, "multiple definition of"):
			add(gccNote{"", srcNote{0, l[strings.Index(l, "multiple definition of"):], true}})
		case strings.Contains(l, "Error: ") || strings.Contains(l, "error: "):
			if i := strings.Index(l, "rror: "); !strings.Contains(l, "ld returned") {
				add(gccNote{"", srcNote{0, l[i+6:], true}})
			}
		}
	}
	return
}

func whereFrom(sym string) string {
	switch {
	case sym == "main":
		return "A program starts with int main(void) { ... }"
	case strings.HasPrefix(sym, "NDLESS_") || strings.HasPrefix(sym, "nspire_"):
		return "It is from a very old Ndless SDK"
	case strings.Contains(sym, "pthread"):
		return "The calculator has no threads"
	}
	return ""
}

func quiet(c *exec.Cmd) {
	hideWindow(c)
	c.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
}

func slash(p string) string { return filepath.ToSlash(p) }

// call runs one of the tools with its arguments in a file, so that they may be long and have spaces.
func (t *toolchain) call(ctx context.Context, tool, dir, work string, args []string) (string, error) {
	var s strings.Builder
	for _, a := range args {
		s.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a) + "\"\n")
	}
	h := sha256.Sum256([]byte(tool + s.String()))
	f := filepath.Join(work, hex.EncodeToString(h[:8])+".args")
	if err := os.WriteFile(f, []byte(s.String()), 0o644); err != nil {
		return "", err
	}
	defer os.Remove(f)
	c := exec.CommandContext(ctx, t.tool(tool), "@"+slash(f))
	c.Dir = dir
	quiet(c)
	c.Env = append(c.Env, "PATH="+t.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c.WaitDelay = 2 * time.Second
	b, err := c.CombinedOutput()
	if len(b) > 1<<20 {
		b = b[:1<<20]
	}
	return string(b), err
}

/* ---- the SDK on disk ---- */

type sdk struct {
	tc   *toolchain
	root string // the unpacked sdk.zip
	libs string // what was built from it with this GCC
}

// openSDK unpacks the SDK the first time.
func openSDK(tc *toolchain, base string) (*sdk, error) {
	s := &sdk{tc: tc, root: filepath.Join(base, "ndless-"+sdkID())}
	s.libs = filepath.Join(s.root, "built-gcc-"+tc.version)
	if !isFile(filepath.Join(s.root, "complete")) {
		old, _ := filepath.Glob(filepath.Join(base, "ndless-*"))
		for _, o := range old { // of an earlier version of the app
			os.RemoveAll(o)
		}
		if err := unpackSDK(s.root); err != nil {
			return nil, err
		}
	}
	return s, os.MkdirAll(s.libs, 0o755)
}

// sampleFiles gives one of the SDK's samples.
func sampleFiles(name string) (map[string]string, error) {
	r, err := zip.NewReader(bytes.NewReader(sdkZip), int64(len(sdkZip)))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range r.File {
		if n, ok := strings.CutPrefix(f.Name, "samples/"+name+"/"); ok {
			in, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(in)
			in.Close()
			if err != nil {
				return nil, err
			}
			out[n] = string(b)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no such sample")
	}
	return out, nil
}

func unpackSDK(dir string) error {
	r, err := zip.NewReader(bytes.NewReader(sdkZip), int64(len(sdkZip)))
	if err != nil {
		return err
	}
	if err = unpackZip(context.Background(), r, dir, nil, nil); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "complete"), []byte("ok"), 0o644)
}

var cpuFlags = []string{"-mcpu=arm926ej-s", "-D", "_TINSPIRE"}

func (s *sdk) include() (out []string) {
	for _, d := range []string{"include", "include/freetype2", "include/SDL"} {
		out = append(out, "-I", slash(filepath.Join(s.root, d)))
	}
	return
}

// The libraries that are made from source. Those with a hint are only built for programs that include such a file.
type sdkLib struct {
	name    string
	src     []string // patterns
	flags   []string
	hint    []string
	comment string
}

var sdkLibs = []sdkLib{
	{name: "syscalls", src: []string{"libsyscalls/*"}, comment: "Ndless calls"},
	{name: "syscalls_nspireio", src: []string{"libsyscalls/*"}, flags: []string{"-DUSE_NSPIREIO"}, hint: []string{"--nspireio"}, comment: "text screen"},
	{name: "ndls", src: []string{"libndls/*"}, flags: []string{"-funroll-loops"}, comment: "Ndless functions"},
	{name: "nt", src: []string{"nt/nt.c"}, flags: []string{"-ffast-math"}, hint: []string{"/nspiretools.h"}, comment: "easy functions"},
	{name: "nspireio", src: []string{"nspire-io/common/*.c", "nspire-io/arch-nspire/*.c", "nspire-io/common/cpp/*.cpp"}, flags: []string{"-DNSPIREIO_BUILD"}, hint: []string{"--nspireio", "-lnspireio", "/nspireio"}, comment: "text screen"},
	{name: "z", src: []string{"zlib/*.c"}, flags: []string{"-DHAVE_UNISTD_H", "-DHAVE_STDARG_H", "-D__STDC_NO_ATOMICS__", "-Izlib"}, hint: []string{"-lz", "/zlib.h", "-lpng"}, comment: "zlib"},
	{name: "freetype", src: []string{"freetype/src/base/ftbase.c", "freetype/src/base/ftinit.c", "freetype/src/base/ftsystem.c", "freetype/src/base/ftdebug.c", "freetype/src/base/ftbitmap.c", "freetype/src/base/ftglyph.c",
		"freetype/src/base/ftbbox.c", "freetype/src/base/ftsynth.c", "freetype/src/base/ftstroke.c", "freetype/src/base/ftmm.c", "freetype/src/base/ftfstype.c", "freetype/src/base/ftlcdfil.c", "freetype/src/truetype/truetype.c",
		"freetype/src/type1/type1.c", "freetype/src/cff/cff.c", "freetype/src/psaux/psaux.c", "freetype/src/pshinter/pshinter.c", "freetype/src/psnames/psnames.c", "freetype/src/sfnt/sfnt.c", "freetype/src/smooth/smooth.c", "freetype/src/raster/raster.c"},
		flags: []string{"-DFT2_BUILD_LIBRARY", "-Ifreetype/src/base"}, hint: []string{"-lfreetype", "/freetype2/"}, comment: "FreeType"},
}

type compileItem struct {
	src, obj string
	args     []string
	dir      string // where the command runs, if not in the project's folder
}

// sourceKind: c, c++, s, or nothing.
func sourceKind(f string) string {
	switch e := filepath.Ext(f); e {
	case ".c":
		return "c"
	case ".cpp", ".cc", ".cxx", ".C", ".c++", ".CPP":
		return "c++"
	case ".s", ".S", ".asm":
		return "s"
	default:
		if strings.EqualFold(e, ".c") {
			return "c"
		}
	}
	return ""
}

// compileAll runs GCC for every file, several at once. With keep, files that did not change are not compiled again.
func (s *sdk) compileAll(ctx context.Context, items []compileItem, dir, work string, keep bool, step func(int)) (notes []gccNote, err error) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan bool, max(1, runtime.NumCPU()))
	done, failed := 0, 0
	per := make([][]gccNote, len(items))
	for i, it := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- true
			defer func() { <-sem }()
			mu.Lock()
			stop := failed >= 8 || ctx.Err() != nil // enough to read
			mu.Unlock()
			if stop {
				return
			}
			key := []byte(strings.Join(it.args, "\n") + s.tc.version)
			dir := dir
			if it.dir != "" {
				dir = it.dir
			}
			if !keep || !fresh(it.obj, dir, key) {
				os.Remove(it.obj)
				text, e := s.tc.call(ctx, "gcc", dir, work, append(append([]string{}, it.args...), "-MMD", "-MF", slash(it.obj+".d"), "-c", slash(it.src), "-o", slash(it.obj)))
				n := gccNotes(text, dir)
				if e == nil && !isFile(it.obj) {
					e = errors.New("GCC made nothing")
				}
				if e == nil && len(n) == 0 { // warnings are shown again until they are gone
					os.WriteFile(it.obj+".key", key, 0o644)
				} else {
					os.Remove(it.obj + ".key")
				}
				if e != nil {
					bad := false
					for _, m := range n {
						bad = bad || m.fatal
					}
					if !bad {
						t := strings.TrimSpace(text)
						if len(t) > 600 {
							t = t[:600] + "..."
						}
						if t == "" {
							t = e.Error()
						}
						n = append(n, gccNote{it.src, srcNote{0, "GCC stopped: " + strings.ReplaceAll(t, "\n", " "), true}})
					}
				}
				mu.Lock()
				if per[i] = n; e != nil {
					failed++
					err = errors.New("the program has mistakes")
				}
				mu.Unlock()
			}
			mu.Lock()
			done++
			if step != nil {
				step(done)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	for _, n := range per {
		notes = append(notes, n...)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return
}

// fresh: the object file is newer than everything it was made from.
func fresh(obj, dir string, key []byte) bool {
	st, err := os.Stat(obj)
	if err != nil {
		return false
	}
	if b, err := os.ReadFile(obj + ".key"); err != nil || !bytes.Equal(b, key) {
		return false
	}
	dep, err := os.ReadFile(obj + ".d")
	if err != nil {
		return false
	}
	for _, f := range depFiles(string(dep)) {
		if f = filepath.FromSlash(f); !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		if d, err := os.Stat(f); err != nil || !d.ModTime().Before(st.ModTime()) {
			return false
		}
	}
	return true
}

// depFiles reads the list of files GCC writes with -MMD.
func depFiles(s string) (out []string) {
	i := strings.Index(s, ": ")
	if i < 0 {
		return
	}
	s = strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(s[i+2:])
	var w strings.Builder
	flush := func() {
		if w.Len() > 0 {
			out = append(out, w.String())
			w.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '#'):
			i++
			w.WriteByte(s[i])
		case c == '$' && i+1 < len(s) && s[i+1] == '$':
			i++
			w.WriteByte('$')
		case c == ' ' || c == '\n' || c == '\r' || c == '\t':
			flush()
		default:
			w.WriteByte(c)
		}
	}
	flush()
	return
}

func objName(src string) string {
	h := sha256.Sum256([]byte(strings.ToLower(src)))
	return asciiOnly(strings.ReplaceAll(filepath.Base(src), " ", "_")) + "-" + hex.EncodeToString(h[:5]) + ".o"
}

// lib builds one library if it is not there yet.
func (s *sdk) lib(ctx context.Context, l sdkLib, say func(string)) error {
	out := filepath.Join(s.libs, "lib"+l.name+".a")
	if isFile(out) {
		return nil
	}
	work := filepath.Join(s.libs, l.name)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	var items []compileItem
	for _, p := range l.src {
		m, _ := filepath.Glob(filepath.Join(s.root, filepath.FromSlash(p)))
		sort.Strings(m)
		for _, f := range m {
			k := sourceKind(f)
			if k == "" {
				continue
			}
			a := append([]string{}, cpuFlags...)
			a = append(a, "-O2", "-marm", "-w", "-ffunction-sections", "-fdata-sections")
			if k == "c" { // newer GCCs are strict about old code
				a = append(a, "-std=gnu11", "-Wno-int-conversion", "-Wno-implicit-function-declaration", "-Wno-incompatible-pointer-types")
			} else if strings.HasPrefix(l.name, "nspireio") {
				a = append(a, "-std=gnu++11")
			} else {
				a = append(a, "-std=gnu++11", "-fno-exceptions", "-fno-rtti")
			}
			a = append(a, l.flags...)
			items = append(items, compileItem{src: f, obj: filepath.Join(work, objName(f)), args: append(a, s.include()...)})
		}
	}
	notes, err := s.compileAll(ctx, items, s.root, work, false, func(n int) {
		say(fmt.Sprintf("Building the libraries, only this time. %s: %d of %d", l.comment, n, len(items)))
	})
	if err != nil {
		if ctx.Err() == nil && len(notes) > 0 {
			return fmt.Errorf("the library for %s could not be built: %s", l.comment, notes[0].line(s.root))
		}
		return err
	}
	args := []string{"rcs", slash(out + ".part")}
	for _, it := range items {
		args = append(args, slash(it.obj))
	}
	os.Remove(out + ".part")
	if text, err := s.tc.call(ctx, "ar", s.root, work, args); err != nil {
		return fmt.Errorf("the library for %s could not be built: %v %s", l.comment, err, strings.TrimSpace(text))
	}
	os.RemoveAll(work)
	return os.Rename(out+".part", out)
}

// start assembles the start code.
func (s *sdk) start(ctx context.Context) error {
	var items []compileItem
	for _, n := range []string{"crt0", "crtn"} {
		if o := filepath.Join(s.libs, n+".o"); !isFile(o) {
			items = append(items, compileItem{src: filepath.Join(s.root, "system", n+".S"), obj: o, args: cpuFlags})
		}
	}
	notes, err := s.compileAll(ctx, items, s.root, s.libs, false, nil)
	if err != nil && ctx.Err() == nil && len(notes) > 0 {
		return fmt.Errorf("the start code could not be built: %s", notes[0].line(s.root))
	}
	return err
}

/* ---- building a program ---- */

type sdkJob struct {
	dir     string   // the project, or where the source is
	work    string   // for object files
	sources []string // full names
	flags   []string // for every file
	cflags  []string
	cxx     []string
	asm     []string
	ld      []string
	easy    bool // a C program without any #include gets the easy functions
	project bool
	name    string
	pack    zehnInfo

	// from a Makefile, see makerun.go
	planned bool
	plan    []*planItem
	libs    []sdkArchive
	ready   []string // .o and .a files that are there already
	folder  string   // for the .tns
	onlyLib bool     // makes the .a files in libs and no program
}

// sdkArchive is a library that is part of the project.
type sdkArchive struct {
	name  string
	items []*planItem
	ready []string
}

type sdkResult struct {
	tns   []byte
	notes []gccNote
	elf   string
	used  []string // libraries that ask to be mentioned
}

func has(l []string, w string) bool {
	for _, s := range l {
		if s == w {
			return true
		}
	}
	return false
}

func hasPrefix(l []string, w string) bool {
	for _, s := range l {
		if strings.HasPrefix(s, w) {
			return true
		}
	}
	return false
}

func (s *sdk) build(ctx context.Context, j *sdkJob, say func(string)) (*sdkResult, error) {
	r := &sdkResult{}
	if len(j.sources) == 0 && !j.planned {
		return r, errors.New("there are no .c, .cpp or .S files")
	}
	if err := os.MkdirAll(j.work, 0o755); err != nil {
		return r, err
	}
	var items []compileItem
	cpp, asm := false, false
	seen := map[string]bool{}
	// unit gives the object file of one source file
	unit := func(f, k, dir string, flags []string) string {
		a := append([]string{}, cpuFlags...)
		a = append(a, "-fdiagnostics-color=never", "-fno-diagnostics-show-caret", "-fmessage-length=0")
		switch k {
		case "s":
			asm = true
			a = append(a, "-x", "assembler-with-cpp", "-D", "GNU_AS")
			a = append(a, flags...)
		case "c++":
			cpp = true
			a = append(append(a, "-ffunction-sections", "-fdata-sections"), flags...)
			if sourceKind(f) == "c" {
				a = append(a, "-x", "c++")
			}
		default:
			a = append(append(a, "-std=gnu17", "-ffunction-sections", "-fdata-sections"), flags...)
			if j.project { // older programs, newer GCC
				a = append(a, "-Wno-error=implicit-function-declaration", "-Wno-error=int-conversion", "-Wno-error=incompatible-pointer-types", "-Wno-error=implicit-int")
			}
		}
		if !j.planned {
			a = append(a, "-I", slash(j.dir))
		}
		if !asm || k != "s" {
			a = append(a, "-g1") // the tester shows lines; nothing of it gets into the .tns
		}
		a = append(a, s.include()...)
		if j.easy && k == "c" {
			a = append(a, "-include", "nspiretools.h")
		}
		n := objName(f)
		if j.planned { // the same file can be part of two programs, with other options
			n = objName(f + "\n" + strings.Join(flags, "\n"))
			n = asciiOnly(strings.ReplaceAll(filepath.Base(f), " ", "_")) + n[strings.LastIndexByte(n, '-'):]
		}
		o := filepath.Join(j.work, n)
		if !seen[o] {
			seen[o] = true
			items = append(items, compileItem{src: f, obj: o, args: a, dir: dir})
		}
		return o
	}
	planned := func(p *planItem) (string, error) {
		if p.data == "" {
			return unit(p.src, p.kind, p.dir, p.flags), nil
		}
		sym := "_binary_"
		for _, c := range p.src {
			if c < 128 && wordRune(c) {
				sym += string(c)
			} else {
				sym += "_"
			}
		}
		text := fmt.Sprintf("\t.data\n\t.global %[1]s_start\n\t.global %[1]s_end\n\t.global %[1]s_size\n%[1]s_start:\n\t.incbin \"%[2]s\"\n%[1]s_end:\n\t.set %[1]s_size, %[1]s_end - %[1]s_start\n", sym, slash(p.data))
		if st, err := os.Stat(p.data); err != nil {
			return "", fmt.Errorf("%s is missing", p.data)
		} else {
			text += fmt.Sprintf("@ %d %d\n", st.Size(), st.ModTime().UnixNano()) // built again when the file changes
		}
		f := filepath.Join(j.work, objName(p.data)+".S")
		if old, err := os.ReadFile(f); err != nil || string(old) != text {
			if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
				return "", err
			}
		}
		return unit(f, "s", p.dir, nil), nil
	}
	var objs []string
	for _, f := range j.sources {
		k := sourceKind(f)
		fl := j.flags
		switch k {
		case "s":
			fl = j.asm
		case "c++":
			fl = append(append([]string{}, fl...), j.cxx...)
		default:
			fl = append(append([]string{}, fl...), j.cflags...)
		}
		objs = append(objs, unit(f, k, "", fl))
	}
	for _, p := range j.plan {
		o, err := planned(p)
		if err != nil {
			return r, err
		}
		if !has(objs, o) {
			objs = append(objs, o)
		}
	}
	archives := make([][]string, len(j.libs))
	for i, l := range j.libs {
		for _, p := range l.items {
			o, err := planned(p)
			if err != nil {
				return r, err
			}
			archives[i] = append(archives[i], o)
		}
		archives[i] = append(archives[i], l.ready...)
	}
	label := func(n int) {
		if len(items) > 1 {
			say(fmt.Sprintf("Compiling: %d of %d files", n, len(items)))
		}
	}
	say("Compiling...")
	notes, err := s.compileAll(ctx, items, j.dir, j.work, true, label)
	r.notes = notes
	if err != nil {
		return r, err
	}
	var own []string
	for i, l := range j.libs {
		f := filepath.Join(j.work, l.name)
		if j.onlyLib {
			f = filepath.Join(j.folder, l.name)
			if err := os.MkdirAll(j.folder, 0o755); err != nil {
				return r, err
			}
		}
		os.Remove(f)
		args := []string{"rcs", slash(f)}
		for _, o := range archives[i] {
			args = append(args, slash(o))
		}
		if text, err := s.tc.call(ctx, "ar", j.dir, j.work, args); err != nil {
			return r, fmt.Errorf("%s could not be made: %s", l.name, strings.TrimSpace(text))
		}
		own = append(own, f)
	}
	if j.onlyLib {
		return r, nil
	}
	// which libraries
	uses := strings.Join(j.ld, "\n") + "\n"
	for _, it := range items {
		b, _ := os.ReadFile(it.obj + ".d")
		uses += strings.ReplaceAll(string(b), "\\", "/") + "\n"
	}
	nio := strings.Contains(uses, "--nspireio")
	noStd := has(j.ld, "-nostdlib")
	var libs []string
	if !noStd {
		for _, l := range sdkLibs {
			need := l.hint == nil && !(l.name == "syscalls" && nio)
			for _, h := range l.hint {
				need = need || strings.Contains(uses, h)
			}
			need = need || l.name == "nt" && asm // assembly has no #include that would tell
			if !need {
				continue
			}
			if err := s.lib(ctx, l, say); err != nil {
				return r, err
			}
			libs = append(libs, "-l"+l.name)
		}
		for _, l := range []string{"SDL_gfx", "SDL_image", "SDL"} {
			if strings.Contains(uses, "/include/SDL/") || hasPrefix(j.ld, "-lSDL") {
				libs = append(libs, "-l"+l)
			}
		}
	}
	if err := s.start(ctx); err != nil {
		return r, err
	}
	if strings.Contains(uses, "/include/SDL/") || hasPrefix(j.ld, "-lSDL") {
		r.used = append(r.used, "SDL")
	}
	if has(libs, "-lnspireio") {
		r.used = append(r.used, "nspire-io")
	}
	say("Linking...")
	elf := filepath.Join(j.work, "program.elf")
	os.Remove(elf)
	a := append([]string{}, cpuFlags...)
	a = append(a, "-nostdlib", "-nostartfiles", "-static", "-Wl,--pic-veneer,--emit-relocs", "-T", slash(filepath.Join(s.root, "system", "ldscript")), slash(filepath.Join(s.libs, "crt0.o")))
	for _, o := range append(objs, j.ready...) {
		a = append(a, slash(o))
	}
	for _, f := range j.ld {
		if f != "-nostdlib" && f != "--nspireio" && f != "-lnspireio" && f != "-lstdc++" && !strings.HasPrefix(f, "-lSDL") {
			a = append(a, f)
		}
	}
	if !j.project {
		a = append(a, "-Wl,--gc-sections")
	}
	if !noStd { // the system's malloc and so on, before the C library offers its own: they do not go together
		a = append(a, "-Wl,-u,_malloc_r")
	}
	a = append(a, "-L", slash(j.dir), "-L", slash(s.libs), "-L", slash(filepath.Join(s.root, "lib")), "-Wl,--start-group")
	for _, f := range own {
		a = append(a, slash(f))
	}
	// the same order as in the Ndless SDK: libsyscalls after everything that needs it, and right before the C library
	var last []string
	for _, l := range libs {
		if l == "-lndls" || strings.HasPrefix(l, "-lsyscalls") {
			last = append([]string{l}, last...) // ndls, syscalls
		} else {
			a = append(a, l)
		}
	}
	if !noStd {
		if cpp || nio || has(libs, "-lnspireio") {
			a = append(a, "-lstdc++")
		}
		a = append(append(a, last...), "-lm", "-lc")
	}
	a = append(a, "-lgcc", "-Wl,--end-group", slash(filepath.Join(s.libs, "crtn.o")), "-o", slash(elf))
	text, err := s.tc.call(ctx, "gcc", j.dir, j.work, a)
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if err != nil || !isFile(elf) {
		n := gccNotes(text, j.dir)
		bad := false
		for _, m := range n {
			bad = bad || m.fatal
		}
		if !bad {
			t := strings.TrimSpace(text)
			if len(t) > 900 {
				t = t[:900] + "..."
			}
			n = append(n, gccNote{"", srcNote{0, "the program could not be put together: " + strings.ReplaceAll(t, "\n", " "), true}})
		}
		r.notes = append(n, r.notes...)
		return r, errors.New("the parts do not fit together")
	}
	b, err := os.ReadFile(elf)
	if err != nil {
		return r, err
	}
	r.elf = elf
	if j.pack.name == "" {
		j.pack.name = j.name
	}
	if r.tns, err = elfToZehn(b, j.pack); err == nil {
		keepPlaces(r.tns, elfPlaces(b))
	}
	return r, err
}
