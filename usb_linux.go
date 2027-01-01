package main

// The USB cable on Linux, through the kernel's own files: /sys/bus/usb says what is plugged in, /dev/bus/usb talks to it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type linuxBus struct{ sys, dev string }

func init() { theBus = linuxBus{"/sys/bus/usb/devices", "/dev/bus/usb"} }

type usbPlace struct {
	dir, node, driver string
}

func (b linuxBus) look() (f usbFound, at []usbPlace) {
	l, err := os.ReadDir(b.sys)
	if err != nil {
		f.all = "no list of USB devices"
		return
	}
	get := func(d, n string) string {
		t, _ := os.ReadFile(filepath.Join(b.sys, d, n))
		return strings.TrimSpace(string(t))
	}
	count, ti := 0, ""
	for _, e := range l {
		d := e.Name()
		v := get(d, "idVendor")
		if v == "" {
			continue // an interface
		}
		count++
		if v != "0451" {
			continue
		}
		id := get(d, "idProduct")
		ti += " " + v + ":" + id
		switch id {
		case "e012":
			f.old = true
		case "e022":
			f.here = true
			var bus, dev int
			fmt.Sscan(get(d, "busnum"), &bus)
			fmt.Sscan(get(d, "devnum"), &dev)
			p := usbPlace{dir: d, node: filepath.Join(b.dev, fmt.Sprintf("%03d", bus), fmt.Sprintf("%03d", dev))}
			for _, i := range l {
				if strings.HasPrefix(i.Name(), d+":") {
					if t, err := os.Readlink(filepath.Join(b.sys, i.Name(), "driver")); err == nil {
						p.driver = filepath.Base(t)
					}
				}
			}
			at = append(at, p)
			if f.about != "" {
				f.about += ", "
			}
			if f.about += "driver none"; p.driver != "" {
				f.about = strings.TrimSuffix(f.about, "none") + p.driver
			}
		}
	}
	if ti == "" {
		ti = " none"
	}
	f.all = fmt.Sprintf("%d USB devices, of TI:%s", count, ti)
	return
}

func (b linuxBus) find() usbFound { f, _ := b.look(); return f }

func (b linuxBus) open() (pipe, error) {
	f, at := b.look()
	if len(at) == 0 {
		return nil, errors.New("no TI-Nspire CX II is plugged in")
	}
	var last error
	for _, p := range at {
		k, err := openUSB(p.node)
		if err == nil {
			return k, nil
		}
		last = err
	}
	return nil, fmt.Errorf("%w (%s)", last, f.about)
}

// the kernel's numbers, from linux/usbdevice_fs.h, for computers with 64 bits
const (
	usbBulk      = 0xC0185502
	usbClaim     = 0x8004550F
	usbRelease   = 0x80045510
	usbIoctl     = 0xC0105512
	usbClearHalt = 0x80045515
	usbUnbind    = 0x5516
)

type usbBulkT struct {
	end, size, ms uint32
	_             uint32
	data          unsafe.Pointer
}
type usbIoctlT struct {
	iface, code int32
	data        unsafe.Pointer
}

func usbCall(fd int, code uintptr, arg unsafe.Pointer) (int, error) {
	n, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), code, uintptr(arg))
	if e != 0 {
		return 0, e
	}
	return int(n), nil
}

type linuxPipe struct {
	fd      int
	iface   uint32
	in, out uint32
}

// bulkEnds looks in the descriptors for an interface with a way in and a way out.
func bulkEnds(b []byte) (iface, in, out uint32, ok bool) {
	skip, configs := true, 0
	for len(b) >= 2 && int(b[0]) >= 2 && int(b[0]) <= len(b) {
		switch {
		case b[1] == 2: // a configuration. Linux uses the first
			if configs++; configs > 1 {
				return 0, 0, 0, false
			}
		case b[1] == 4 && b[0] >= 9:
			iface, in, out, skip = uint32(b[2]), 0, 0, b[3] != 0
		case b[1] == 5 && b[0] >= 7 && !skip && b[3]&3 == 2:
			if b[2]&0x80 != 0 && in == 0 {
				in = uint32(b[2])
			} else if b[2]&0x80 == 0 && out == 0 {
				out = uint32(b[2])
			}
			if in != 0 && out != 0 {
				return iface, in, out, true
			}
		}
		b = b[b[0]:]
	}
	return 0, 0, 0, false
}

func openUSB(node string) (pipe, error) {
	fd, err := syscall.Open(node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	switch {
	case err == syscall.EACCES || err == syscall.EPERM:
		return nil, errRights
	case err == syscall.ENOENT || err == syscall.ENODEV:
		return nil, errors.New("the calculator was unplugged or turned off")
	case err != nil:
		return nil, fmt.Errorf("Linux could not open the calculator: %w", err)
	}
	about := make([]byte, 4096)
	n, _ := syscall.Read(fd, about)
	iface, in, out, ok := bulkEnds(about[:max(0, n)])
	if !ok {
		syscall.Close(fd)
		return nil, errors.New("the calculator is plugged in but not ready. Turn it on and try again")
	}
	p := &linuxPipe{fd, iface, in, out}
	if _, err = usbCall(fd, usbClaim, unsafe.Pointer(&p.iface)); err == syscall.EBUSY {
		if driverOf(fd, iface) != "usbfs" { // a driver of the kernel has it
			usbCall(fd, usbIoctl, unsafe.Pointer(&usbIoctlT{iface: int32(iface), code: usbUnbind}))
			_, err = usbCall(fd, usbClaim, unsafe.Pointer(&p.iface))
		}
	}
	if err != nil {
		syscall.Close(fd)
		if err == syscall.EBUSY {
			return nil, errTaken
		}
		return nil, usbTrouble(err)
	}
	for _, e := range []uint32{in, out} {
		usbCall(fd, usbClearHalt, unsafe.Pointer(&e))
	}
	return p, nil
}

func driverOf(fd int, iface uint32) string {
	var d struct {
		iface uint32
		name  [256]byte
	}
	d.iface = iface
	if _, err := usbCall(fd, 0x41045508, unsafe.Pointer(&d)); err != nil {
		return ""
	}
	s, _, _ := strings.Cut(string(d.name[:]), "\x00")
	return s
}

func usbTrouble(err error) error {
	switch err {
	case syscall.ETIMEDOUT:
		return errWait
	case syscall.ENODEV, syscall.ESHUTDOWN, syscall.EPROTO, syscall.EILSEQ, syscall.ENOENT, syscall.EBADF:
		return errors.New("the calculator was unplugged or turned off")
	}
	return fmt.Errorf("USB trouble: %w", err)
}

func (p *linuxPipe) bulk(end uint32, b []byte, wait time.Duration) (int, error) {
	t := usbBulkT{end: end, size: uint32(len(b)), ms: uint32(max(1, wait/time.Millisecond)), data: unsafe.Pointer(&b[0])}
	n, err := usbCall(p.fd, usbBulk, unsafe.Pointer(&t))
	if err != nil {
		if err == syscall.EPIPE { // the other side refused: it can go on after this
			usbCall(p.fd, usbClearHalt, unsafe.Pointer(&end))
		}
		return 0, usbTrouble(err)
	}
	return n, nil
}

func (p *linuxPipe) read(buf []byte, wait time.Duration) (int, error) {
	return p.bulk(p.in, buf[:min(len(buf), 1536)], wait) // whole USB packets
}

func (p *linuxPipe) write(b []byte) error {
	for len(b) > 0 {
		n, err := p.bulk(p.out, b[:min(len(b), 16384)], 10*time.Second)
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("USB trouble: only a part was sent")
		}
		b = b[n:]
	}
	return nil
}

func (p *linuxPipe) close() {
	if p.fd >= 0 {
		usbCall(p.fd, usbRelease, unsafe.Pointer(&p.iface))
		syscall.Close(p.fd)
		p.fd = -1
	}
}

/* ---- the permission ---- */

const usbRuleFile = "/etc/udev/rules.d/70-nspiretools.rules"

// Everyone at this computer may use a TI-Nspire. The script has no quotes that a shell would trip over.
const usbRule = `SUBSYSTEM==\"usb\", ATTR{idVendor}==\"0451\", ATTR{idProduct}==\"e022\", MODE=\"0666\"`
const usbScript = `mkdir -p /etc/udev/rules.d && echo "` + usbRule + `" > ` + usbRuleFile + ` && chmod 644 ` + usbRuleFile + ` && udevadm control --reload-rules && udevadm trigger --subsystem-match=usb --attr-match=idVendor=0451 && udevadm settle --timeout=5`

func (linuxBus) command() string { return "sudo sh -c '" + usbScript + "'" }

// allow asks for the administrator's password in a window of the desktop, and adds the rule.
func (linuxBus) allow() error {
	if _, err := exec.LookPath("pkexec"); err != nil {
		return errors.New("this computer has no pkexec, which asks for the password")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	out, err := exec.CommandContext(ctx, "pkexec", "/bin/sh", "-c", usbScript).CombinedOutput()
	var e *exec.ExitError
	if errors.As(err, &e) && (e.ExitCode() == 126 || e.ExitCode() == 127) {
		return errors.New("the password was not given")
	}
	if err != nil {
		if l := strings.Split(strings.TrimSpace(string(out)), "\n"); l[0] != "" {
			return errors.New(l[len(l)-1])
		}
	}
	return err
}
