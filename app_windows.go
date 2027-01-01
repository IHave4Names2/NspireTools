package main

// The Windows side: one window that shows the picture app.go draws, and the keyboard, mouse, clipboard and file dialogs.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pShowWindow       = user32.NewProc("ShowWindow")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pInvalidateRect   = user32.NewProc("InvalidateRect")
	pBeginPaint       = user32.NewProc("BeginPaint")
	pEndPaint         = user32.NewProc("EndPaint")
	pGetClientRect    = user32.NewProc("GetClientRect")
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pSetWindowLong    = user32.NewProc("SetWindowLongPtrW")
	pMonitorFromWin   = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	pMessageBeep      = user32.NewProc("MessageBeep")
	pMessageBox       = user32.NewProc("MessageBoxW")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pGetKeyState      = user32.NewProc("GetKeyState")
	pSetCapture       = user32.NewProc("SetCapture")
	pReleaseCapture   = user32.NewProc("ReleaseCapture")
	pPostMessage      = user32.NewProc("PostMessageW")
	pSetTimer         = user32.NewProc("SetTimer")
	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pGetClipboardData = user32.NewProc("GetClipboardData")
	pSetClipboardData = user32.NewProc("SetClipboardData")
	pStretchDIBits    = gdi32.NewProc("StretchDIBits")
	pSetStretchMode   = gdi32.NewProc("SetStretchBltMode")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pMoveMemory       = kernel32.NewProc("RtlMoveMemory")
	pDragAcceptFiles  = shell32.NewProc("DragAcceptFiles")
	pDragQueryFile    = shell32.NewProc("DragQueryFileW")
	pDragFinish       = shell32.NewProc("DragFinish")
	pSHBrowse         = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPath        = shell32.NewProc("SHGetPathFromIDListW")
	pShellExecute     = shell32.NewProc("ShellExecuteW")
	pGetOpenFileName  = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileName  = comdlg32.NewProc("GetSaveFileNameW")
	pCoInitialize     = ole32.NewProc("CoInitialize")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

type wndClassEx struct {
	size, style                uint32
	wndProc                    uintptr
	clsExtra, wndExtra         int32
	instance, icon, cursor, bg uintptr
	menuName, className        *uint16
	iconSm                     uintptr
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc                uintptr
	erase              int32
	area               rect
	restore, incUpdate int32
	reserved           [32]byte
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

type bitmapInfo struct {
	size                   uint32
	w, h                   int32
	planes, bits           uint16
	compression, imageSize uint32
	xres, yres             int32
	used, important        uint32
	colors                 [4]uint32
}

type minMax struct{ reserved, maxSize, maxPos, minTrack, maxTrack [2]int32 }

type openFileName struct {
	structSize      uint32
	owner, instance uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustFilter   uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defExt          *uint16
	custData        uintptr
	hook            uintptr
	templateName    *uint16
	reserved1       uintptr
	reserved2       uint32
	flagsEx         uint32
}

type browseInfo struct {
	owner, root uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	lParam      uintptr
	image       int32
}

const osName = "Windows"

// window is the one window, and what app.go knows as its platform.
type window struct {
	h       uintptr
	a       *app
	scale   int
	busy    bool // inside app code: messages that arrive meanwhile only repaint
	high    rune // first half of a character outside the basic range
	normal  rect // place of the window when it is not full screen
	started bool
	skip    bool // the space that pressed a button is not text
}

var win = &window{scale: 2}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func addr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

/* ---- showing the picture ---- */

func (w *window) resize() {
	var r rect
	pGetClientRect.Call(w.h, addr(&r))
	cw, ch := int(r.right), int(r.bottom)
	if cw < 1 || ch < 1 {
		return
	}
	w.scale = w.a.scaleFor(cw, ch)
	nw, nh := (cw+w.scale-1)/w.scale, (ch+w.scale-1)/w.scale
	if w.a.c == nil || w.a.c.w != nw || w.a.c.h != nh {
		w.a.c = newCanvas(nw, nh)
	}
}

func (w *window) paint(hdc uintptr) {
	c := w.a.c
	if c == nil {
		return
	}
	bi := bitmapInfo{size: 40, w: int32(c.w), h: -int32(c.h), planes: 1, bits: 32}
	pSetStretchMode.Call(hdc, 3)
	pStretchDIBits.Call(hdc, 0, 0, uintptr(c.w*w.scale), uintptr(c.h*w.scale), 0, 0, uintptr(c.w), uintptr(c.h),
		addr(&c.pix[0]), addr(&bi), 0, 0x00CC0020)
	runtime.KeepAlive(c)
}

func (w *window) show() {
	pInvalidateRect.Call(w.h, 0, 0)
	pUpdateWindow.Call(w.h)
}

// send hands one input to the app and shows the result.
func (w *window) send(in input) {
	if w.busy || !w.started {
		return
	}
	w.busy = true
	w.resize()
	w.a.handle(in)
	w.resize() // the size of a pixel may have changed
	w.a.handle(input{})
	w.show()
	for w.a.runTask() {
		w.show()
	}
	w.busy = false
}

/* ---- what the app can ask for ---- */

func filterText(s string) *uint16 {
	f := syscall.StringToUTF16(s)
	for i, c := range f {
		if c == '|' {
			f[i] = 0
		}
	}
	return &f[0]
}

func (w *window) openFiles(title, filter string, multi bool) (out []string) {
	buf := make([]uint16, 65536)
	o := openFileName{owner: w.h, filter: filterText(filter), file: &buf[0], maxFile: uint32(len(buf)), title: u16(title), flags: 0x8180C} // explorer, must exist
	if multi {
		o.flags |= 0x200
	}
	o.structSize = uint32(unsafe.Sizeof(o))
	if r, _, _ := pGetOpenFileName.Call(addr(&o)); r == 0 {
		return nil
	}
	var parts []string
	for i := 0; i < len(buf) && buf[i] != 0; { // a folder and names, or one full name
		j := i
		for buf[j] != 0 {
			j++
		}
		parts = append(parts, syscall.UTF16ToString(buf[i:j]))
		i = j + 1
	}
	if len(parts) < 2 {
		return parts
	}
	for _, p := range parts[1:] {
		out = append(out, filepath.Join(parts[0], p))
	}
	return out
}

func (w *window) saveFile(title, name, filter, ext string) string {
	buf := make([]uint16, 32768)
	copy(buf, syscall.StringToUTF16(name))
	o := openFileName{owner: w.h, filter: filterText(filter), file: &buf[0], maxFile: uint32(len(buf)), title: u16(title), flags: 0x8080E, defExt: u16(ext)}
	o.structSize = uint32(unsafe.Sizeof(o))
	if r, _, _ := pGetSaveFileName.Call(addr(&o)); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func (w *window) pickFolder(title string) string {
	name := make([]uint16, 260)
	b := browseInfo{owner: w.h, displayName: &name[0], title: u16(title), flags: 0x41}
	id, _, _ := pSHBrowse.Call(addr(&b))
	if id == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(id)
	path := make([]uint16, 1024)
	if r, _, _ := pSHGetPath.Call(id, addr(&path[0])); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(path)
}

func (w *window) clipboard() string {
	if r, _, _ := pOpenClipboard.Call(w.h); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(13)
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	n, _, _ := pGlobalSize.Call(h)
	if n < 2 || n > 32<<20 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	pMoveMemory.Call(addr(&buf[0]), p, n&^1)
	return syscall.UTF16ToString(buf)
}

func (w *window) setClipboard(s string) {
	d, err := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		return
	}
	if r, _, _ := pOpenClipboard.Call(w.h); r == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	h, _, _ := pGlobalAlloc.Call(2, uintptr(len(d)*2))
	if h == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(h)
	pMoveMemory.Call(p, addr(&d[0]), uintptr(len(d)*2))
	pGlobalUnlock.Call(h)
	pSetClipboardData.Call(13, h)
}

func (w *window) openFolder(path string) {
	verb, p := u16("open"), u16(path)
	pShellExecute.Call(w.h, addr(verb), addr(p), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(p)
}

func (w *window) beep(ok bool) {
	kind := uintptr(0x40)
	if !ok {
		kind = 0x30
	}
	pMessageBeep.Call(kind)
}

func (w *window) wake()     { pPostMessage.Call(w.h, 0x8001, 0, 0) }
func (w *window) minimize() { pShowWindow.Call(w.h, 6) }
func (w *window) quit()     { pDestroyWindow.Call(w.h) }

const (
	styleFull   = 0x800A0000 // no border, but it can be minimized from the taskbar
	styleWindow = 0x00CF0000
)

func (w *window) setFull(on bool) {
	style := uintptr(styleWindow)
	if on {
		var r rect
		pGetWindowRect.Call(w.h, addr(&r))
		if w.started {
			w.normal = r
		}
		style = styleFull
	}
	pSetWindowLong.Call(w.h, ^uintptr(15), style|0x10000000)
	if on {
		m, _, _ := pMonitorFromWin.Call(w.h, 2)
		mi := monitorInfo{}
		mi.size = uint32(unsafe.Sizeof(mi))
		pGetMonitorInfo.Call(m, addr(&mi))
		r := mi.monitor
		pSetWindowPos.Call(w.h, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x64)
	} else {
		r := w.normal
		pSetWindowPos.Call(w.h, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x64)
	}
}

func (w *window) restart(exe string, args, env []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), env...)
	return cmd.Start()
}

/* ---- messages from Windows ---- */

func held(k uintptr) bool { r, _, _ := pGetKeyState.Call(k); return r&0x8000 != 0 }

func withMods(in input) input {
	in.ctrl, in.shift, in.alt = held(0x11), held(0x10), held(0x12)
	if in.ctrl && in.alt { // the AltGr key of many keyboards types characters
		in.ctrl = false
	}
	return in
}

func (w *window) mouse(l uintptr) {
	w.a.mx, w.a.my = int(int16(l))/w.scale, int(int16(l>>16))/w.scale
	if int16(l) < 0 {
		w.a.mx = -1
	}
	if int16(l>>16) < 0 {
		w.a.my = -1
	}
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	w := win
	switch uint32(msg) {
	case 0x0F: // paint
		var ps paintStruct
		dc, _, _ := pBeginPaint.Call(hwnd, addr(&ps))
		w.paint(dc)
		pEndPaint.Call(hwnd, addr(&ps))
		return 0
	case 0x14: // erasing would flicker
		return 1
	case 0x05: // size
		if wp != 1 {
			w.send(input{})
		}
		return 0
	case 0x24: // smallest window
		(*minMax)(unsafe.Pointer(lp)).minTrack = [2]int32{620, 400}
		return 0
	case 0x200:
		w.mouse(lp)
		w.send(withMods(input{moved: true}))
		return 0
	case 0x201:
		w.mouse(lp)
		pSetCapture.Call(hwnd)
		w.send(withMods(input{down: true}))
		return 0
	case 0x202:
		w.mouse(lp)
		w.a.release(func() { pReleaseCapture.Call() })
		w.send(withMods(input{up: true}))
		return 0
	case 0x215: // something else took the mouse
		if w.a != nil && !w.busy {
			w.a.lost()
		}
		return 0
	case 0x20A:
		w.send(withMods(input{wheel: int(int16(wp>>16)) / 120}))
		return 0
	case 0x100:
		w.skip = wp == keySpace && (w.a.modal != nil || w.a.focus != "code" && w.a.focus != "name" && w.a.focus != "stitle" && w.a.focus != "sname") && w.a.focus != "entry"
		w.send(withMods(input{key: int(wp)}))
		return 0
	case 0x101, 0x105: // a key goes up
		if w.a != nil && w.a.test.open {
			w.send(input{keyUp: int(wp)})
		}
		return 0
	case 0x08: // another window has the keyboard now
		if w.a != nil && w.a.test.open && !w.busy {
			w.send(input{blur: true})
		}
		return 0
	case 0x102:
		r := rune(wp)
		if r >= 0xD800 && r < 0xDC00 {
			w.high = r
			return 0
		}
		if r >= 0xDC00 && r < 0xE000 {
			r = (w.high-0xD800)<<10 + (r - 0xDC00) + 0x10000
		}
		if r == ' ' && w.skip {
			return 0
		}
		if in := withMods(input{r: r}); r >= 32 && r != 127 && !in.ctrl {
			w.send(in)
		}
		return 0
	case 0x8001: // news from background work
		if w.a != nil && !w.busy {
			w.send(input{})
		}
		return 0
	case 0x113: // the caret blinks
		if w.a != nil && !w.busy {
			w.a.blink = !w.a.blink
			w.send(input{})
		}
		return 0
	case 0x233: // files dropped
		n, _, _ := pDragQueryFile.Call(wp, 0xFFFFFFFF, 0, 0)
		var list []string
		for i := uintptr(0); i < uintptr(uint32(n)); i++ {
			buf := make([]uint16, 32768)
			pDragQueryFile.Call(wp, i, addr(&buf[0]), uintptr(len(buf)))
			list = append(list, syscall.UTF16ToString(buf))
		}
		pDragFinish.Call(wp)
		if !w.busy && w.a.modal == nil {
			w.a.do(func() {
				for _, f := range list {
					w.a.addFile(f)
				}
			})
			w.send(input{})
		}
		return 0
	case 0x10: // close
		if !w.busy {
			w.a.do(w.a.close)
			w.send(input{})
		}
		return 0
	case 0x11: // Windows wants to shut down: hold on while there is something to save
		if w.a.code.changed() && w.a.prefs.askUnsaved {
			return 0
		}
		return 1
	case 0x02: // destroyed
		w.started = false
		w.a.saveSettings(settingsFile())
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--check" {
		os.Exit(selfCheck())
	}
	runtime.LockOSThread()
	pCoInitialize.Call(0)
	inst, _, _ := pGetModuleHandle.Call(0)
	exe, _ := os.Executable()
	a := newApp(win)
	win.a = a
	a.loadSettings(settingsFile())
	a.setPage(a.page)
	a.begin(exe, os.Args[1:])
	go cleanUp(exe)

	class := u16("NspireToolsWindow")
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	icon, _, _ := pLoadIcon.Call(inst, 1)
	wc := wndClassEx{wndProc: syscall.NewCallback(wndProc), instance: inst, icon: icon, iconSm: icon, cursor: cursor, className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	fail := func(err error) {
		pMessageBox.Call(0, addr(u16("The window could not be created: "+err.Error())), addr(u16("NspireTools")), 0x10)
	}
	if r, _, err := pRegisterClassEx.Call(addr(&wc)); r == 0 {
		fail(err)
		return
	}
	title := u16("NspireTools")
	h, _, err := pCreateWindowEx.Call(0x10, addr(class), addr(title), styleWindow, 80, 60, 1320, 860, 0, 0, inst, 0)
	if h == 0 {
		fail(err)
		return
	}
	win.h = h
	win.normal = rect{80, 60, 1400, 920}
	if a.full {
		win.setFull(true)
	}
	win.resize()
	win.started = true
	win.send(input{})
	pDragAcceptFiles.Call(h, 1)
	pShowWindow.Call(h, 5)
	win.send(input{})
	pSetTimer.Call(h, 1, 530, 0)
	var m msgT
	for {
		r, _, _ := pGetMessage.Call(addr(&m), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(addr(&m))
		pDispatchMessage.Call(addr(&m))
	}
}
