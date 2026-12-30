package main

// The USB cable on Windows. Windows gives the CX II its own general driver, WinUSB, which any program may use.

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	setupapi = syscall.NewLazyDLL("setupapi.dll")
	winusb   = syscall.NewLazyDLL("winusb.dll")

	pDiGetClassDevs   = setupapi.NewProc("SetupDiGetClassDevsW")
	pDiEnumDevice     = setupapi.NewProc("SetupDiEnumDeviceInfo")
	pDiInstanceId     = setupapi.NewProc("SetupDiGetDeviceInstanceIdW")
	pDiProperty       = setupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	pDiOpenKey        = setupapi.NewProc("SetupDiOpenDevRegKey")
	pDiEnumInterfaces = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	pDiDetail         = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	pDiDestroy        = setupapi.NewProc("SetupDiDestroyDeviceInfoList")

	pUsbInitialize = winusb.NewProc("WinUsb_Initialize")
	pUsbFree       = winusb.NewProc("WinUsb_Free")
	pUsbSettings   = winusb.NewProc("WinUsb_QueryInterfaceSettings")
	pUsbPipe       = winusb.NewProc("WinUsb_QueryPipe")
	pUsbPolicy     = winusb.NewProc("WinUsb_SetPipePolicy")
	pUsbRead       = winusb.NewProc("WinUsb_ReadPipe")
	pUsbWrite      = winusb.NewProc("WinUsb_WritePipe")
	pUsbAbort      = winusb.NewProc("WinUsb_AbortPipe")
	pUsbFlush      = winusb.NewProc("WinUsb_FlushPipe")
	pUsbReset      = winusb.NewProc("WinUsb_ResetPipe")
)

type devInfoData struct {
	size     uint32
	class    syscall.GUID
	inst     uint32
	reserved uintptr
}
type devInterfaceData struct {
	size     uint32
	class    syscall.GUID
	flags    uint32
	reserved uintptr
}

const cx2ID, nspireID = "vid_0451&pid_e022", "vid_0451&pid_e012"

// every USB device has an interface of this class
var usbDeviceClass = syscall.GUID{Data1: 0xA5DCBF10, Data2: 0x6530, Data3: 0x11D2, Data4: [8]byte{0x90, 0x1F, 0x00, 0xC0, 0x4F, 0xB9, 0x51, 0xED}}

func parseGUID(s string) (g syscall.GUID, ok bool) {
	var d [8]uint16
	n, _ := fmt.Sscanf(strings.Trim(s, "{} \x00"), "%8x-%4x-%4x-%2x%2x-%2x%2x%2x%2x%2x%2x", &g.Data1, &g.Data2, &g.Data3, &d[0], &d[1], &d[2], &d[3], &d[4], &d[5], &d[6], &d[7])
	for i, v := range d {
		g.Data4[i] = byte(v)
	}
	return g, n == 11
}

type winBus struct{}

func init() { theBus = winBus{} }

// look goes through the USB devices that are plugged in and collects the interface classes of the CX II.
func (winBus) look() (f usbFound, classes []syscall.GUID) {
	enum, _ := syscall.UTF16PtrFromString("USB")
	set, _, _ := pDiGetClassDevs.Call(0, uintptr(unsafe.Pointer(enum)), 0, 6) // present, all classes
	if set == uintptr(syscall.InvalidHandle) {
		f.all = "Windows gave no list of USB devices"
		return
	}
	defer pDiDestroy.Call(set)
	count, ti := 0, ""
	defer func() {
		if ti == "" {
			ti = " none"
		}
		f.all = fmt.Sprintf("%d USB devices, of TI:%s, not recognized: %v", count, ti, f.sick)
	}()
	for i := uintptr(0); i < 1000; i++ {
		d := &devInfoData{}
		d.size = uint32(unsafe.Sizeof(*d))
		if r, _, _ := pDiEnumDevice.Call(set, i, uintptr(unsafe.Pointer(d))); r == 0 {
			break
		}
		id := make([]uint16, 512)
		pDiInstanceId.Call(set, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&id[0])), uintptr(len(id)), 0)
		name := strings.ToLower(syscall.UTF16ToString(id))
		count++
		if strings.Contains(name, "vid_0451") {
			ti += " " + name
		}
		if strings.Contains(name, "vid_0000") { // what Windows calls it when a device does not say who it is
			f.sick = true
		}
		if strings.Contains(name, nspireID) {
			f.old = true
		}
		if !strings.Contains(name, cx2ID) {
			continue
		}
		f.here = true
		driver := make([]uint16, 256)
		pDiProperty.Call(set, uintptr(unsafe.Pointer(d)), 4, 0, uintptr(unsafe.Pointer(&driver[0])), uintptr(2*len(driver)-2), 0)
		s := syscall.UTF16ToString(driver)
		if s == "" {
			s = "none"
		}
		if f.about != "" {
			f.about += ", "
		}
		f.about += "driver " + s
		k, _, _ := pDiOpenKey.Call(set, uintptr(unsafe.Pointer(d)), 1, 0, 1, 0x20019)
		if k == 0 || k == uintptr(syscall.InvalidHandle) {
			continue
		}
		for _, v := range []string{"DeviceInterfaceGUIDs", "DeviceInterfaceGUID"} {
			val, _ := syscall.UTF16PtrFromString(v)
			buf := make([]uint16, 1024)
			n, kind := uint32(2*len(buf)-4), uint32(0)
			if syscall.RegQueryValueEx(syscall.Handle(k), val, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
				continue
			}
			for _, t := range strings.Split(string(utf16Text(buf[:n/2])), "\x00") {
				if g, ok := parseGUID(t); ok {
					classes = append(classes, g)
				}
			}
		}
		syscall.RegCloseKey(syscall.Handle(k))
	}
	return
}

func utf16Text(b []uint16) []rune {
	out := make([]rune, len(b))
	for i, c := range b {
		out[i] = rune(c)
	}
	return out
}

func (b winBus) find() usbFound {
	f, _ := b.look()
	if !f.here && len(cx2Paths(usbDeviceClass)) > 0 { // a second way to ask
		f.here, f.about = true, "found by its interface"
	}
	return f
}

func cx2Paths(class syscall.GUID) (out []string) {
	g := &class
	set, _, _ := pDiGetClassDevs.Call(uintptr(unsafe.Pointer(g)), 0, 0, 0x12) // present, by interface
	if set == uintptr(syscall.InvalidHandle) {
		return
	}
	defer pDiDestroy.Call(set)
	for i := uintptr(0); i < 1000; i++ {
		d := &devInterfaceData{}
		d.size = uint32(unsafe.Sizeof(*d))
		if r, _, _ := pDiEnumInterfaces.Call(set, 0, uintptr(unsafe.Pointer(g)), i, uintptr(unsafe.Pointer(d))); r == 0 {
			break
		}
		buf := make([]uint16, 1024) // a size, then the text
		*(*uint32)(unsafe.Pointer(&buf[0])) = 8
		if r, _, _ := pDiDetail.Call(set, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&buf[0])), uintptr(2*len(buf)-2), 0, 0); r == 0 {
			continue
		}
		if p := syscall.UTF16ToString(buf[2:]); strings.Contains(strings.ToLower(p), cx2ID) {
			out = append(out, p)
		}
	}
	return
}

type winPipe struct {
	file    syscall.Handle
	h       uintptr
	in, out byte
	wait    time.Duration
}

func (b winBus) open() (pipe, error) {
	f, classes := b.look()
	if !f.here && len(cx2Paths(usbDeviceClass)) == 0 {
		return nil, errors.New("no TI-Nspire CX II is plugged in")
	}
	if err := winusb.Load(); err != nil {
		return nil, errors.New("this Windows has no WinUSB")
	}
	var last error
	seen := map[string]bool{}
	for _, c := range append(classes, usbDeviceClass) {
		for _, path := range cx2Paths(c) {
			if seen[strings.ToLower(path)] {
				continue
			}
			seen[strings.ToLower(path)] = true
			p, err := openPipe(path)
			if err == nil {
				return p, nil
			}
			if last == nil || !errors.Is(err, errOtherDriver) {
				last = err
			}
		}
	}
	if last == nil {
		last = errOtherDriver
	}
	return nil, fmt.Errorf("%w (%s)", last, f.about)
}

func openPipe(path string) (pipe, error) {
	n, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	f, err := syscall.CreateFile(n, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 3, nil, 3, 0x40000080, 0)
	if err != nil {
		if e, ok := err.(syscall.Errno); ok && (e == 5 || e == 32 || e == 170) {
			return nil, errTaken
		}
		return nil, fmt.Errorf("Windows could not open the calculator: %w", err)
	}
	p := &winPipe{file: f}
	h := new(uintptr)
	if r, _, err := pUsbInitialize.Call(uintptr(f), uintptr(unsafe.Pointer(h))); r == 0 {
		syscall.CloseHandle(f)
		if e, ok := err.(syscall.Errno); ok && (e == 5 || e == 32 || e == 170) {
			return nil, errTaken
		}
		return nil, errOtherDriver
	}
	p.h = *h
	set := new([16]byte) // an interface descriptor
	pUsbSettings.Call(p.h, 0, uintptr(unsafe.Pointer(set)))
	for i := 0; i < int(set[4]); i++ {
		q := new(struct {
			kind     int32
			id       byte
			size     uint16
			interval byte
		})
		if r, _, _ := pUsbPipe.Call(p.h, 0, uintptr(i), uintptr(unsafe.Pointer(q))); r == 0 || q.kind != 2 {
			continue
		}
		if q.id&0x80 != 0 && p.in == 0 {
			p.in = q.id
		} else if q.id&0x80 == 0 && p.out == 0 {
			p.out = q.id
		}
	}
	if p.in == 0 || p.out == 0 {
		p.close()
		return nil, errors.New("the calculator is plugged in but not ready. Turn it on and try again")
	}
	for _, e := range []byte{p.in, p.out} {
		pUsbAbort.Call(p.h, uintptr(e))
		pUsbFlush.Call(p.h, uintptr(e))
		pUsbReset.Call(p.h, uintptr(e))
	}
	p.limit(p.out, 10*time.Second)
	return p, nil
}

func (p *winPipe) limit(end byte, d time.Duration) {
	ms := new(uint32)
	*ms = uint32(d / time.Millisecond)
	pUsbPolicy.Call(p.h, uintptr(end), 3, 4, uintptr(unsafe.Pointer(ms)))
}

func usbTrouble(err error) error {
	if e, ok := err.(syscall.Errno); ok {
		switch e {
		case 121: // semaphore timeout
			return errWait
		case 2, 6, 22, 31, 433, 995, 1167:
			return errors.New("the calculator was unplugged or turned off")
		}
	}
	return fmt.Errorf("USB trouble: %v", err)
}

func (p *winPipe) read(buf []byte, wait time.Duration) (int, error) {
	if p.wait != wait {
		p.wait = wait
		p.limit(p.in, wait)
	}
	n := new(uint32)
	size := min(len(buf), 1536) // whole USB packets
	if r, _, err := pUsbRead.Call(p.h, uintptr(p.in), uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(n)), 0); r == 0 {
		return 0, usbTrouble(err)
	}
	return int(*n), nil
}

func (p *winPipe) write(b []byte) error {
	n := new(uint32)
	if r, _, err := pUsbWrite.Call(p.h, uintptr(p.out), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(n)), 0); r == 0 {
		return usbTrouble(err)
	}
	if int(*n) != len(b) {
		return errors.New("USB trouble: only a part was sent")
	}
	return nil
}

func (p *winPipe) close() {
	if p.h != 0 {
		pUsbFree.Call(p.h)
		p.h = 0
	}
	syscall.CloseHandle(p.file)
}
