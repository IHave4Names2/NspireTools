package main

// What differs between Windows and Linux outside the window and the cable: the files that updates and GCC come in.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"debug/elf"
	"debug/pe"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type system struct {
	id         string
	updateExt  string // of the file a new version comes in
	updateName string // how to call it
	ourName    *regexp.Regexp
	gccExt     string
	gccURL     string
	gccKind    string // which download is the right one
}

const gccFolder = "https://gitlab.arm.com/api/v4/projects/10698/packages/generic/gnu-toolchain/15.3.rel1/arm-gnu-toolchain-15.3.rel1-"

// The download for Windows, as Arm's install guide (learn.arm.com/install-guides/gcc/arm-gnu) links it, and the same for Linux.
var windows = system{"windows", ".exe", "NspireTools.exe", regexp.MustCompile(`(?i)^(nspiretools|ti2tns)( ?-? ?(copy|\(\d+\)|v?\d+(\.\d+)*))*\.exe$`),
	".zip", gccFolder + "mingw-w64-x86_64-arm-none-eabi.zip", ".zip for Windows hosts"}
var linux = system{"linux", ".tar.gz", "NspireTools-linux.tar.gz", regexp.MustCompile(`(?i)^nspiretools( ?-? ?v?\d+(\.\d+)*)?-linux( ?-? ?\(\d+\))?\.tar( ?\(\d+\))?\.gz$`),
	".tar.xz", gccFolder + linuxArch() + "-arm-none-eabi.tar.xz", ".tar.xz for " + linuxArch() + " Linux hosts"}

var sys = thisSystem()

func thisSystem() system {
	if runtime.GOOS == "windows" {
		return windows
	}
	return linux
}

func linuxArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// maybeUpdate says whether a file can be a new version, going by its name.
func (s system) maybeUpdate(name string) bool {
	n := strings.ToLower(name)
	if s.updateExt == ".exe" {
		return (strings.HasPrefix(n, "ti2tns") || strings.HasPrefix(n, "nspiretools")) && strings.HasSuffix(n, ".exe")
	}
	return s.ourName.MatchString(n)
}

// program takes the new version out of the file it came in.
func (s system) program(b []byte) ([]byte, error) {
	no := errors.New("this is not a NspireTools update")
	if s.updateExt == ".exe" {
		if len(b) > 4 && (b[0] == 0x1F && b[1] == 0x8B || string(b[:4]) == "\x7fELF") && s.id == runtime.GOOS {
			return nil, errors.New("this is the version for Linux. Windows needs the .exe")
		}
		return b, nil
	}
	if len(b) > 2 && string(b[:2]) == "MZ" {
		return nil, errors.New("this is the version for Windows. Linux needs the .tar.gz")
	}
	if len(b) > 2 && b[0] == 0x1F && b[1] == 0x8B {
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, no
		}
		b = nil
		for t := tar.NewReader(z); ; {
			h, err := t.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, errors.New("the update file is damaged. Download it again")
			}
			if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == "NspireTools" && h.Size < 200<<20 {
				if b, err = io.ReadAll(t); err != nil {
					return nil, errors.New("the update file is damaged. Download it again")
				}
			}
		}
	}
	if len(b) == 0 {
		return nil, no
	}
	return b, nil
}

// runs says whether a program is made for this computer.
func (s system) runs(file string) error {
	if s.id != runtime.GOOS {
		return nil
	}
	if s.id == "windows" {
		f, err := pe.Open(file)
		if err != nil {
			return errors.New("the update file is damaged. Download it again")
		}
		return f.Close()
	}
	f, err := elf.Open(file)
	if err != nil {
		return errors.New("the update file is damaged. Download it again")
	}
	defer f.Close()
	if m := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[runtime.GOARCH]; m != 0 && f.Machine != m {
		return errors.New("the update is for computers with another processor")
	}
	return nil
}

/* ---- .tar.xz ---- */

type counted struct {
	r    io.Reader
	n    int64
	tell func(int64)
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	c.tell(c.n)
	return n, err
}

// unpackTarXZ unpacks the wanted files of a .tar.xz with the help of the xz program, which every desktop Linux has.
func unpackTarXZ(ctx context.Context, file, dir string, want func(string) bool, done func(int)) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	xz, err := exec.LookPath("xz")
	if err != nil {
		return errors.New("the program xz is missing. Install it (the package is called xz-utils or xz) and try again")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	last := -1
	c := exec.CommandContext(ctx, xz, "-dc")
	c.Stdin = &counted{r: f, tell: func(n int64) {
		if p := int(n * 100 / max(1, st.Size())); p != last && done != nil {
			last = p
			done(p)
		}
	}}
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err = c.Start(); err != nil {
		return err
	}
	err = unpackTar(tar.NewReader(bufio.NewReaderSize(out, 1<<20)), dir, want)
	if err == nil {
		io.Copy(io.Discard, out)
	} else {
		stop()
	}
	end := c.Wait()
	if ctx.Err() != nil && err == nil || errors.Is(err, context.Canceled) {
		return ctx.Err()
	}
	if err == nil && end != nil {
		err = errors.New("this .tar.xz cannot be read. If it is still downloading, wait until it is finished")
	}
	return err
}

func unpackTar(t *tar.Reader, dir string, want func(string) bool) error {
	bad := errors.New("this .tar.xz cannot be read. If it is still downloading, wait until it is finished")
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	in, err := os.OpenRoot(root) // nothing in the file can write outside
	if err != nil {
		return err
	}
	defer in.Close()
	made := map[string]bool{}
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return bad
		}
		n := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(h.Name)), "./")
		if want != nil && !want("/"+n) || h.Typeflag == tar.TypeDir || n == "." {
			continue
		}
		if !filepath.IsLocal(n) {
			return errors.New("the download has a file name that points outside")
		}
		if d := filepath.Dir(n); !made[d] {
			for i := range d + "/" {
				if i == len(d) || d[i] == '/' {
					if err := in.Mkdir(d[:i], 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
						return err
					}
				}
			}
			made[d] = true
		}
		switch h.Typeflag {
		case tar.TypeReg:
			mode := fs.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			f, err := in.OpenFile(n, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			if _, err = io.Copy(f, t); err != nil {
				f.Close()
				var p *fs.PathError
				if errors.As(err, &p) { // the disk
					return err
				}
				return bad
			}
			if err = f.Close(); err != nil {
				return err
			}
		case tar.TypeLink: // another name for a file that came before
			from := filepath.Clean(h.Linkname)
			if !filepath.IsLocal(from) {
				return errors.New("the download has a file name that points outside")
			}
			os.Remove(filepath.Join(root, n))
			if err := os.Link(filepath.Join(root, from), filepath.Join(root, n)); err != nil && isFile(filepath.Join(root, from)) {
				return err
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) || !filepath.IsLocal(filepath.Join(filepath.Dir(n), h.Linkname)) {
				continue
			}
			os.Remove(filepath.Join(root, n))
			if err := os.Symlink(h.Linkname, filepath.Join(root, n)); err != nil {
				return err
			}
		}
	}
}

/* ---- help ---- */

// forSystem puts the parts into a help text that are different on Windows and Linux.
func forSystem(s string) string {
	which := `Click a version there and take the .zip for
     Windows (mingw-w64) with arm-none-eabi in its name. The installer works, too: then press Look again.`
	driver := `  If it says the calculator has another driver: open Device Manager in Windows, right-click the
  calculator, choose Uninstall device, and plug it in again. Windows then picks its own driver.
`
	if runtime.GOOS != "windows" {
		which = `Click a version there and take the
     .tar.xz for ` + linuxArch() + ` Linux with arm-none-eabi in its name. An arm-none-eabi-gcc from your Linux works, too, if it
     comes with newlib and libstdc++: then press Look again. The one from Arm is the one this app was made with.`
		driver = `  Linux keeps the cable to the administrator at first. Press Connect, then Allow, and give your
  password: this adds the file /etc/udev/rules.d/70-nspiretools.rules, which allows the CX II for
  everyone at this computer. Delete that file to take it back.
`
	}
	ext := ".zip"
	if runtime.GOOS != "windows" {
		ext = ".tar.xz"
	}
	return strings.NewReplacer("{WHICH}", which, "{DRIVER}", driver, "{EXT}", ext).Replace(s)
}
