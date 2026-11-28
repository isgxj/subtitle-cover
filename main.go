package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsPopup   = 0x80000000
	wsVisible = 0x10000000

	wsExTopmost    = 0x00000008
	wsExToolwindow = 0x00000080
	wsExNoActivate = 0x08000000
	wsExLayered    = 0x00080000

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmSetCursor   = 0x0020
	wmKeyDown     = 0x0100
	wmTimer       = 0x0113
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmSysKeyDown  = 0x0104

	vkEscape     = 0x1B
	whKeyboardLL = 13

	idcArrow   = 32512
	idcSizeAll = 32646
	idcSizeNS  = 32645

	monitorDefaultToNearest = 2

	swpNoMove     = 0x0002
	swpNoSize     = 0x0001
	swpNoActivate = 0x0010

	lwaAlpha = 0x00000002

	edgePx        = 8
	minSizePx     = 24
	timerID       = 1
	timerMs       = 400
	heightFrac    = 0.10
	bottomGapFrac = 0.08
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSetCursor                     = user32.NewProc("SetCursor")
	procMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procSetLayeredWindowAttributes    = user32.NewProc("SetLayeredWindowAttributes")
	procWindowFromPoint               = user32.NewProc("WindowFromPoint")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx           = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx                = user32.NewProc("CallNextHookEx")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")

	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

var (
	wndProcCallback  = syscall.NewCallback(wndProc)
	keyboardCallback = syscall.NewCallback(lowLevelKeyboardProc)
	keyboardHook     uintptr
)

type kbdllhookstruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type point struct {
	X int32
	Y int32
}

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func (r rect) width() int32  { return r.Right - r.Left }
func (r rect) height() int32 { return r.Bottom - r.Top }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type hitZone int

const (
	hitNone hitZone = iota
	hitMove
	hitTop
	hitBottom
)

type dragState struct {
	active    bool
	hit       hitZone
	startPt   point
	startRect rect
}

type app struct {
	hwnd    uintptr
	cursors map[hitZone]uintptr
	drag    dragState
}

var a app

func main() {
	runtime.LockOSThread()
	setDPIAware()

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString("SubtitleCoverClass")
	title, _ := windows.UTF16PtrFromString("Subtitle Cover")

	blackBrush, _, _ := procCreateSolidBrush.Call(0x000000)
	arrow, _, _ := procLoadCursorW.Call(0, uintptr(idcArrow))

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   wndProcCallback,
		HInstance:     hInstance,
		HCursor:       arrow,
		HbrBackground: blackBrush,
		LpszClassName: className,
	}
	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		panic("RegisterClassExW: " + err.Error())
	}

	a.cursors = map[hitZone]uintptr{
		hitMove:   loadCursor(idcSizeAll),
		hitTop:    loadCursor(idcSizeNS),
		hitBottom: loadCursor(idcSizeNS),
		hitNone:   arrow,
	}

	x, y, w, h := defaultGeometry()
	exStyle := uintptr(wsExTopmost | wsExToolwindow | wsExNoActivate | wsExLayered)
	style := uintptr(wsPopup | wsVisible)

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		style,
		uintptr(int32(x)),
		uintptr(int32(y)),
		uintptr(int32(w)),
		uintptr(int32(h)),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		panic("CreateWindowExW: " + err.Error())
	}
	a.hwnd = hwnd

	procSetLayeredWindowAttributes.Call(hwnd, 0, 255, lwaAlpha)
	procSetTimer.Call(hwnd, timerID, timerMs, 0)
	keyboardHook, _, _ = procSetWindowsHookExW.Call(whKeyboardLL, keyboardCallback, hInstance, 0)
	procShowWindow.Call(hwnd, 5) // SW_SHOW
	procUpdateWindow.Call(hwnd)
	raiseTopmost(hwnd)

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		r := int32(ret)
		if r == 0 || r == -1 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func loadCursor(id int) uintptr {
	h, _, _ := procLoadCursorW.Call(0, uintptr(id))
	return h
}

func setDPIAware() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == -4
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		return
	}
	procSetProcessDPIAware.Call()
}

func defaultGeometry() (x, y, w, h int32) {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	rc := monitorRectAt(pt)

	w = rc.width()
	h = int32(float64(rc.height()) * heightFrac)
	if h < minSizePx {
		h = minSizePx
	}
	gap := int32(float64(rc.height()) * bottomGapFrac)
	x = rc.Left
	y = rc.Bottom - gap - h
	if y < rc.Top {
		y = rc.Top
	}
	return
}

func monitorRectAt(pt point) rect {
	mon, _, _ := procMonitorFromPoint.Call(packPoint(pt), monitorDefaultToNearest)
	info := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.RcMonitor.width() <= 0 || info.RcMonitor.height() <= 0 {
		return rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	}
	return info.RcMonitor
}

func snapFullWidth(rc rect) rect {
	mid := point{X: (rc.Left + rc.Right) / 2, Y: (rc.Top + rc.Bottom) / 2}
	mon := monitorRectAt(mid)
	rc.Left = mon.Left
	rc.Right = mon.Right
	return rc
}

func packPoint(pt point) uintptr {
	return uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
}

func raiseTopmost(hwnd uintptr) {
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSetCursor:
		a.applyCursor()
		return 1
	case wmLButtonDown:
		a.beginDrag()
		return 0
	case wmMouseMove:
		if a.drag.active {
			a.updateDrag()
		} else {
			a.applyCursor()
		}
		return 0
	case wmLButtonUp:
		a.endDrag()
		return 0
	case wmRButtonUp:
		requestClose(hwnd)
		return 0
	case wmKeyDown, wmSysKeyDown:
		if wParam == vkEscape {
			requestClose(hwnd)
			return 0
		}
	case wmTimer:
		if wParam == timerID {
			raiseTopmost(hwnd)
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if keyboardHook != 0 {
			procUnhookWindowsHookEx.Call(keyboardHook)
			keyboardHook = 0
		}
		procKillTimer.Call(hwnd, timerID)
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func requestClose(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
}

func lowLevelKeyboardProc(nCode, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == wmKeyDown || wParam == wmSysKeyDown) {
		kbd := (*kbdllhookstruct)(unsafe.Pointer(lParam))
		if kbd.VkCode == vkEscape && a.shouldCloseOnEsc() {
			requestClose(a.hwnd)
			return 1
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
	return ret
}

func (s *app) windowRect() rect {
	var rc rect
	procGetWindowRect.Call(s.hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc
}

func (s *app) cursorPos() point {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt
}

func (s *app) currentHit() hitZone {
	if s.drag.active {
		return s.drag.hit
	}
	return hitTest(s.windowRect(), s.cursorPos())
}

func (s *app) applyCursor() {
	hit := s.currentHit()
	cur, ok := s.cursors[hit]
	if !ok || cur == 0 {
		cur = s.cursors[hitNone]
	}
	procSetCursor.Call(cur)
}

func (s *app) beginDrag() {
	pt := s.cursorPos()
	rc := s.windowRect()
	hit := hitTest(rc, pt)
	if hit == hitNone {
		return
	}
	procSetCapture.Call(s.hwnd)
	s.drag = dragState{
		active:    true,
		hit:       hit,
		startPt:   pt,
		startRect: rc,
	}
	s.applyCursor()
}

func (s *app) updateDrag() {
	if !s.drag.active {
		return
	}
	pt := s.cursorPos()
	dy := pt.Y - s.drag.startPt.Y
	rc := applyDrag(s.drag.startRect, s.drag.hit, dy)
	procSetWindowPos.Call(
		s.hwnd,
		^uintptr(0),
		uintptr(int32(rc.Left)),
		uintptr(int32(rc.Top)),
		uintptr(int32(rc.width())),
		uintptr(int32(rc.height())),
		swpNoActivate,
	)
}

func (s *app) endDrag() {
	if !s.drag.active {
		return
	}
	s.drag.active = false
	procReleaseCapture.Call()
	s.applyCursor()
}

func (s *app) shouldCloseOnEsc() bool {
	if s.hwnd == 0 {
		return false
	}
	if s.drag.active {
		return true
	}
	over, _, _ := procWindowFromPoint.Call(packPoint(s.cursorPos()))
	return over == s.hwnd
}

func hitTest(rc rect, pt point) hitZone {
	if pt.X < rc.Left || pt.X >= rc.Right || pt.Y < rc.Top || pt.Y >= rc.Bottom {
		return hitNone
	}
	h := rc.height()
	ey := int32(edgePx)
	if h < ey*2 {
		ey = h / 3
	}
	if ey < 1 {
		ey = 1
	}

	top := pt.Y-rc.Top <= ey
	bottom := rc.Bottom-pt.Y <= ey
	if top && bottom {
		if pt.Y-rc.Top < rc.Bottom-pt.Y {
			bottom = false
		} else {
			top = false
		}
	}
	switch {
	case top:
		return hitTop
	case bottom:
		return hitBottom
	default:
		return hitMove
	}
}

func applyDrag(start rect, hit hitZone, dy int32) rect {
	rc := start
	switch hit {
	case hitMove:
		rc.Top += dy
		rc.Bottom += dy
	case hitTop:
		rc.Top += dy
	case hitBottom:
		rc.Bottom += dy
	}
	if rc.height() < minSizePx {
		if hit == hitTop {
			rc.Top = rc.Bottom - minSizePx
		} else if hit == hitBottom {
			rc.Bottom = rc.Top + minSizePx
		}
	}
	return snapFullWidth(rc)
}
