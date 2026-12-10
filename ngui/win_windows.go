//go:build windows

package ngui

import (
	"math"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	kernel  = syscall.NewLazyDLL("kernel32.dll")
	gdip    = syscall.NewLazyDLL("gdiplus.dll")
	dwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	uxtheme = syscall.NewLazyDLL("uxtheme.dll")

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetForeground      = user32.NewProc("SetForegroundWindow")
	pIsIconic           = user32.NewProc("IsIconic")
	pIsWindowVisible    = user32.NewProc("IsWindowVisible")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pSetCapture         = user32.NewProc("SetCapture")
	pReleaseCapture     = user32.NewProc("ReleaseCapture")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pSetCursor          = user32.NewProc("SetCursor")
	pGetKeyState        = user32.NewProc("GetKeyState")
	pSetTimer           = user32.NewProc("SetTimer")
	pPostMessageW       = user32.NewProc("PostMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pAdjustWindowRectEx = user32.NewProc("AdjustWindowRectExForDpi")
	pLoadImageW         = user32.NewProc("LoadImageW")
	pCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	pAppendMenuW        = user32.NewProc("AppendMenuW")
	pTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu        = user32.NewProc("DestroyMenu")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatBmp    = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pGetModuleHandleW   = kernel.NewProc("GetModuleHandleW")
	pGetProcAddress     = kernel.NewProc("GetProcAddress")
	pDwmSet             = dwmapi.NewProc("DwmSetWindowAttribute")

	gStartup         = gdip.NewProc("GdiplusStartup")
	gFromHDC         = gdip.NewProc("GdipCreateFromHDC")
	gDeleteGraphics  = gdip.NewProc("GdipDeleteGraphics")
	gSmoothing       = gdip.NewProc("GdipSetSmoothingMode")
	gTextHint        = gdip.NewProc("GdipSetTextRenderingHint")
	gPixelOffset     = gdip.NewProc("GdipSetPixelOffsetMode")
	gScale           = gdip.NewProc("GdipScaleWorldTransform")
	gSolidFill       = gdip.NewProc("GdipCreateSolidFill")
	gDeleteBrush     = gdip.NewProc("GdipDeleteBrush")
	gCreatePen       = gdip.NewProc("GdipCreatePen1")
	gDeletePen       = gdip.NewProc("GdipDeletePen")
	gPenCaps         = gdip.NewProc("GdipSetPenLineCap197819")
	gPenJoin         = gdip.NewProc("GdipSetPenLineJoin")
	gFillRect        = gdip.NewProc("GdipFillRectangle")
	gDrawRect        = gdip.NewProc("GdipDrawRectangle")
	gCreatePath      = gdip.NewProc("GdipCreatePath")
	gDeletePath      = gdip.NewProc("GdipDeletePath")
	gAddArc          = gdip.NewProc("GdipAddPathArc")
	gClosePath       = gdip.NewProc("GdipClosePathFigure")
	gFillPath        = gdip.NewProc("GdipFillPath")
	gDrawPath        = gdip.NewProc("GdipDrawPath")
	gFillEllipse     = gdip.NewProc("GdipFillEllipse")
	gDrawEllipse     = gdip.NewProc("GdipDrawEllipse")
	gDrawArc         = gdip.NewProc("GdipDrawArc")
	gDrawLines       = gdip.NewProc("GdipDrawLines")
	gFillPolygon     = gdip.NewProc("GdipFillPolygon")
	gSetClipRect     = gdip.NewProc("GdipSetClipRect")
	gResetClip       = gdip.NewProc("GdipResetClip")
	gFamily          = gdip.NewProc("GdipCreateFontFamilyFromName")
	gCreateFont      = gdip.NewProc("GdipCreateFont")
	gTypographic     = gdip.NewProc("GdipStringFormatGetGenericTypographic")
	gCloneFormat     = gdip.NewProc("GdipCloneStringFormat")
	gFormatFlags     = gdip.NewProc("GdipSetStringFormatFlags")
	gFormatAlign     = gdip.NewProc("GdipSetStringFormatAlign")
	gFormatLineAlign = gdip.NewProc("GdipSetStringFormatLineAlign")
	gFormatTrim      = gdip.NewProc("GdipSetStringFormatTrimming")
	gDrawString      = gdip.NewProc("GdipDrawString")
	gMeasureString   = gdip.NewProc("GdipMeasureString")
)

func u16(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

// f32 passes a float to GDI+: Go's stdcall copies the first 4 args to XMM0-3
// and float stack slots only read the low 4 bytes.
func f32(v float64) uintptr { return uintptr(math.Float32bits(float32(v))) }

func argb(c Color) uintptr { return uintptr(uint32(c)) }

// ---------- fonts & measuring ----------

type fontKey struct {
	size   float64
	weight int
	mono   bool
}

var (
	fonts      = map[fontKey]uintptr{}
	formats    = map[[2]int]uintptr{}
	measureG   uintptr
	measureMu  sync.Mutex
	typoFormat uintptr
)

func font(k fontKey) uintptr {
	if f, ok := fonts[k]; ok {
		return f
	}
	name, style := "Segoe UI", 0
	switch {
	case k.mono:
		name = "Consolas"
		if k.weight >= 600 {
			style = 1
		}
	case k.weight >= 700:
		style = 1
	case k.weight >= 600:
		name = "Segoe UI Semibold"
	}
	var fam, f uintptr
	if r, _, _ := gFamily.Call(ptr(u16(name)), 0, ptr(&fam)); r != 0 {
		gFamily.Call(ptr(u16("Segoe UI")), 0, ptr(&fam))
		if k.weight >= 600 {
			style = 1
		}
	}
	gCreateFont.Call(fam, f32(k.size), uintptr(style), 2, ptr(&f)) // UnitPixel
	fonts[k] = f
	return f
}

// format: align (0..2), wrap (0/1).
func format(align, wrap int) uintptr {
	key := [2]int{align, wrap}
	if f, ok := formats[key]; ok {
		return f
	}
	var f uintptr
	gCloneFormat.Call(typoFormat, ptr(&f))
	flags := uintptr(0x2000 | 0x0800) // LineLimit | MeasureTrailingSpaces
	if wrap == 0 {
		flags |= 0x1000 // NoWrap
		gFormatLineAlign.Call(f, 1)
		gFormatTrim.Call(f, 3) // EllipsisCharacter
	}
	gFormatFlags.Call(f, flags)
	gFormatAlign.Call(f, uintptr(align))
	formats[key] = f
	return f
}

type gdiMeasurer struct{}

func (gdiMeasurer) TextWidth(s string, size float64, weight int, mono bool) float64 {
	if s == "" {
		return 0
	}
	measureMu.Lock()
	defer measureMu.Unlock()
	layout := [4]float32{0, 0, 100000, 1000}
	var box [4]float32
	var fit, lines int32
	gMeasureString.Call(measureG, ptr(u16(s)), ^uintptr(0), font(fontKey{size, weight, mono}), ptr(&layout), format(0, 0), ptr(&box), ptr(&fit), ptr(&lines))
	return float64(box[2])
}

// ---------- rendering ----------

func roundedPath(o Op) uintptr {
	var p uintptr
	gCreatePath.Call(0, ptr(&p))
	r := math.Min(o.R, math.Min(o.W, o.H)/2)
	d := 2 * r
	x, y, w, h := o.X, o.Y, o.W, o.H
	gAddArc.Call(p, f32(x), f32(y), f32(d), f32(d), f32(180), f32(90))
	gAddArc.Call(p, f32(x+w-d), f32(y), f32(d), f32(d), f32(270), f32(90))
	gAddArc.Call(p, f32(x+w-d), f32(y+h-d), f32(d), f32(d), f32(0), f32(90))
	gAddArc.Call(p, f32(x), f32(y+h-d), f32(d), f32(d), f32(90), f32(90))
	gClosePath.Call(p)
	return p
}

func pen(c Color, w float64) uintptr {
	var p uintptr
	gCreatePen.Call(argb(c), f32(w), 2, ptr(&p))
	gPenCaps.Call(p, 2, 2, 2) // round caps
	gPenJoin.Call(p, 2)       // round join
	return p
}

func brush(c Color) uintptr {
	var b uintptr
	gSolidFill.Call(argb(c), ptr(&b))
	return b
}

func render(g uintptr, ops []Op) {
	for _, o := range ops {
		switch o.K {
		case "rect":
			if o.Fill != 0 {
				b := brush(o.Fill)
				if o.R > 0 {
					p := roundedPath(o)
					gFillPath.Call(g, b, p)
					gDeletePath.Call(p)
				} else {
					gFillRect.Call(g, b, f32(o.X), f32(o.Y), f32(o.W), f32(o.H))
				}
				gDeleteBrush.Call(b)
			}
			if o.Stroke != 0 {
				pn := pen(o.Stroke, math.Max(o.SW, 1))
				in := o
				in.X, in.Y, in.W, in.H = o.X+.5, o.Y+.5, o.W-1, o.H-1
				if o.R > 0 {
					p := roundedPath(in)
					gDrawPath.Call(g, pn, p)
					gDeletePath.Call(p)
				} else {
					gDrawRect.Call(g, pn, f32(in.X), f32(in.Y), f32(in.W), f32(in.H))
				}
				gDeletePen.Call(pn)
			}
		case "text":
			if o.Text == "" {
				continue
			}
			b := brush(o.Fill)
			rect := [4]float32{float32(o.X), float32(o.Y), float32(o.W), float32(o.H)}
			wrap := 0
			if o.Wrap {
				wrap = 1
			}
			gDrawString.Call(g, ptr(u16(o.Text)), ^uintptr(0), font(fontKey{o.Size, max(o.Weight, 400), o.Mono}), ptr(&rect), format(o.Align, wrap), b)
			gDeleteBrush.Call(b)
		case "poly":
			n := len(o.Pts) / 2
			if n < 2 {
				continue
			}
			pts := make([]float32, len(o.Pts))
			for i, v := range o.Pts {
				pts[i] = float32(v)
			}
			if o.Fill != 0 {
				b := brush(o.Fill)
				gFillPolygon.Call(g, b, ptr(&pts[0]), uintptr(n), 0)
				gDeleteBrush.Call(b)
			}
			if o.Stroke != 0 {
				pn := pen(o.Stroke, o.SW)
				gDrawLines.Call(g, pn, ptr(&pts[0]), uintptr(n))
				gDeletePen.Call(pn)
			}
		case "circle":
			x, y, d := o.X-o.R, o.Y-o.R, 2*o.R
			if o.Fill != 0 {
				b := brush(o.Fill)
				gFillEllipse.Call(g, b, f32(x), f32(y), f32(d), f32(d))
				gDeleteBrush.Call(b)
			}
			if o.Stroke != 0 {
				pn := pen(o.Stroke, o.SW)
				gDrawEllipse.Call(g, pn, f32(x), f32(y), f32(d), f32(d))
				gDeletePen.Call(pn)
			}
		case "arc":
			if o.A1 == 0 {
				continue
			}
			pn := pen(o.Stroke, o.SW)
			gDrawArc.Call(g, pn, f32(o.X-o.R), f32(o.Y-o.R), f32(2*o.R), f32(2*o.R), f32(o.A0), f32(o.A1))
			gDeletePen.Call(pn)
		case "clip":
			gSetClipRect.Call(g, f32(o.X), f32(o.Y), f32(o.W), f32(o.H), 0)
		case "unclip":
			gResetClip.Call(g)
		}
	}
}

// ---------- window ----------

type Options struct {
	Class, Title  string
	W, H          int // client size at 100 %
	MinW, MinH    int
	Resizable     bool
	TickMs        int
	OnClose       func() bool // return false to keep the window (e.g. hide to tray)
	QuitOnDestroy bool
}

var (
	hwnd     uintptr
	app      App
	opts     Options
	last     *Canvas
	scale    = 1.0
	hover    string
	down     string
	tracking bool
	queueMu  sync.Mutex
	queue    []func()
	handCur  uintptr
	arrowCur uintptr
)

const wmPost = 0x8000 + 40

func HWND() uintptr { return hwnd }

func loadIcon(size int) uintptr {
	inst, _, _ := pGetModuleHandleW.Call(0)
	ic, _, _ := pLoadImageW.Call(inst, 1, 1, uintptr(size), uintptr(size), 0)
	return ic
}

func init() {
	Invalidate = func() {
		if hwnd != 0 {
			pInvalidateRect.Call(hwnd, 0, 0)
		}
	}
	Post = func(f func()) {
		queueMu.Lock()
		queue = append(queue, f)
		queueMu.Unlock()
		pPostMessageW.Call(hwnd, wmPost, 0, 0)
	}
	Menu = popupMenu
	Frame = func() { wantFrame = true }
}

var wantFrame, animating bool

var (
	pOpenClipboard  = user32.NewProc("OpenClipboard")
	pCloseClipboard = user32.NewProc("CloseClipboard")
	pGetClipboard   = user32.NewProc("GetClipboardData")
	pSetClipboard   = user32.NewProc("SetClipboardData")
	pEmptyClipboard = user32.NewProc("EmptyClipboard")
	pKillTimer      = user32.NewProc("KillTimer")
	pGlobalLock     = kernel.NewProc("GlobalLock")
	pGlobalUnlock   = kernel.NewProc("GlobalUnlock")
	pGlobalAlloc    = kernel.NewProc("GlobalAlloc")
)

func clipboardText() string {
	if r, _, _ := pOpenClipboard.Call(hwnd); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	hm, _, _ := pGetClipboard.Call(13) // CF_UNICODETEXT
	if hm == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(hm)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(hm)
	var u []uint16
	for i := uintptr(0); i < 1<<20; i += 2 {
		ch := *(*uint16)(unsafe.Pointer(p + i))
		if ch == 0 {
			break
		}
		u = append(u, ch)
	}
	return syscall.UTF16ToString(u)
}

// SetClipboard copies text (used for reports).
func SetClipboard(s string) bool {
	u, _ := syscall.UTF16FromString(s)
	if r, _, _ := pOpenClipboard.Call(hwnd); r == 0 {
		return false
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	hm, _, _ := pGlobalAlloc.Call(0x2, uintptr(len(u)*2)) // GMEM_MOVEABLE
	if hm == 0 {
		return false
	}
	p, _, _ := pGlobalLock.Call(hm)
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	pGlobalUnlock.Call(hm)
	r, _, _ := pSetClipboard.Call(13, hm)
	return r != 0
}

func popupMenu(items []MenuItem) int {
	m, _, _ := pCreatePopupMenu.Call()
	defer pDestroyMenu.Call(m)
	for _, it := range items {
		if it.Sep {
			pAppendMenuW.Call(m, 0x800, 0, 0)
			continue
		}
		var f uintptr
		if it.Disabled {
			f |= 1
		}
		if it.Checked {
			f |= 8
		}
		pAppendMenuW.Call(m, f, uintptr(it.ID), ptr(u16(it.Label)))
	}
	var pt [2]int32
	pGetCursorPos.Call(ptr(&pt))
	r, _, _ := pTrackPopupMenu.Call(m, 0x100|0x2|0x80, uintptr(pt[0]), uintptr(pt[1]), 0, hwnd, 0)
	return int(r)
}

func client() (float64, float64) {
	var rc [4]int32
	pGetClientRect.Call(hwnd, ptr(&rc))
	return float64(rc[2]), float64(rc[3])
}

func paint() {
	var ps [72]byte
	hdc, _, _ := pBeginPaint.Call(hwnd, ptr(&ps[0]))
	defer pEndPaint.Call(hwnd, ptr(&ps[0]))
	w, h := client()
	if w < 1 || h < 1 {
		return
	}
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatBmp.Call(hdc, uintptr(w), uintptr(h))
	old, _, _ := pSelectObject.Call(mem, bmp)
	var g uintptr
	gFromHDC.Call(mem, ptr(&g))
	gSmoothing.Call(g, 4)   // AntiAlias
	gTextHint.Call(g, 5)    // ClearTypeGridFit
	gPixelOffset.Call(g, 4) // Half
	gScale.Call(g, f32(scale), f32(scale), 0)
	c := NewCanvas(gdiMeasurer{})
	c.Hover, c.Down = hover, down
	c.Fill(Rect{0, 0, w / scale, h / scale}, 0, Bg)
	wantFrame = false
	app.Paint(c, w/scale, h/scale)
	render(g, c.Ops)
	if wantFrame != animating { // ~60 fps while something animates
		animating = wantFrame
		if animating {
			pSetTimer.Call(hwnd, 2, 15, 0)
		} else {
			pKillTimer.Call(hwnd, 2)
		}
	}
	last = c
	gDeleteGraphics.Call(g)
	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020)
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
}

func hitAt(x, y float64) string {
	if last == nil {
		return ""
	}
	return last.HitAt(x, y)
}

func mods() int {
	m := 0
	if r, _, _ := pGetKeyState.Call(0x10); r&0x8000 != 0 {
		m |= ModShift
	}
	if r, _, _ := pGetKeyState.Call(0x11); r&0x8000 != 0 {
		m |= ModCtrl
	}
	if r, _, _ := pGetKeyState.Call(0x12); r&0x8000 != 0 {
		m |= ModAlt
	}
	return m
}

func pos(lp uintptr) (float64, float64) {
	return float64(int16(lp&0xFFFF)) / scale, float64(int16(lp>>16&0xFFFF)) / scale
}

func wndProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x000F: // WM_PAINT
		paint()
		return 0
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x0005: // WM_SIZE
		Invalidate()
		app.Handle(Event{Kind: EvResize})
	case 0x0200: // WM_MOUSEMOVE
		if !tracking {
			tme := struct {
				Size, Flags uint32
				Hwnd        uintptr
				Hover       uint32
			}{24, 2, h, 0} // TME_LEAVE
			pTrackMouseEvent.Call(ptr(&tme))
			tracking = true
		}
		x, y := pos(lp)
		if id := hitAt(x, y); id != hover {
			hover = id
			Invalidate()
		}
		if wp&1 != 0 {
			app.Handle(Event{Kind: EvMove, X: x, Y: y, ID: hover, Btn: true})
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		tracking = false
		if hover != "" {
			hover = ""
			Invalidate()
		}
		return 0
	case 0x0020: // WM_SETCURSOR
		if lp&0xFFFF == 1 { // HTCLIENT
			if hover != "" {
				pSetCursor.Call(handCur)
			} else {
				pSetCursor.Call(arrowCur)
			}
			return 1
		}
	case 0x0201: // WM_LBUTTONDOWN
		pSetCapture.Call(h)
		x, y := pos(lp)
		down = hitAt(x, y)
		app.Handle(Event{Kind: EvDown, X: x, Y: y, ID: down})
		Invalidate()
		return 0
	case 0x0202: // WM_LBUTTONUP
		pReleaseCapture.Call()
		x, y := pos(lp)
		id := hitAt(x, y)
		was := down
		down = ""
		app.Handle(Event{Kind: EvUp, X: x, Y: y, ID: id})
		if id != "" && id == was {
			app.Handle(Event{Kind: EvClick, X: x, Y: y, ID: id})
		} else if id == "" && was == "" {
			app.Handle(Event{Kind: EvClick, X: x, Y: y})
		}
		Invalidate()
		return 0
	case 0x020A: // WM_MOUSEWHEEL
		d := float64(int16(wp>>16&0xFFFF)) / 120
		app.Handle(Event{Kind: EvWheel, Delta: d})
		return 0
	case 0x0100, 0x0104: // WM_KEYDOWN, WM_SYSKEYDOWN
		m := mods()
		if wp == 'V' && m == ModCtrl {
			app.Handle(Event{Kind: EvPaste, Text: clipboardText()})
			return 0
		}
		app.Handle(Event{Kind: EvKey, Key: int(wp), Mods: m})
		if msg == 0x0104 && wp == 0x73 { // Alt+F4
			break
		}
		if msg == 0x0104 {
			return 0
		}
	case 0x0102: // WM_CHAR
		app.Handle(Event{Kind: EvChar, Char: rune(wp)})
		return 0
	case 0x0106: // WM_SYSCHAR: no menu beep
		return 0
	case 0x0113: // WM_TIMER
		if wp == 2 {
			app.Handle(Event{Kind: EvFrame})
			Invalidate()
		} else {
			app.Handle(Event{Kind: EvTick})
		}
		return 0
	case wmPost:
		queueMu.Lock()
		q := queue
		queue = nil
		queueMu.Unlock()
		for _, f := range q {
			f()
		}
		return 0
	case 0x0024: // WM_GETMINMAXINFO
		mm := (*[10]int32)(unsafe.Pointer(lp))
		mm[6], mm[7] = int32(float64(opts.MinW)*scale), int32(float64(opts.MinH)*scale)
		return 0
	case 0x02E0: // WM_DPICHANGED
		scale = float64(wp&0xFFFF) / 96
		r := (*[4]int32)(unsafe.Pointer(lp))
		pSetWindowPos.Call(h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
		return 0
	case 0x0010: // WM_CLOSE
		if opts.OnClose != nil && !opts.OnClose() {
			return 0
		}
	case 0x0002: // WM_DESTROY
		if opts.QuitOnDestroy {
			pPostQuitMessage.Call(0)
		}
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}

// Create makes the window (hidden). Call on the UI thread.
func Create(o Options, a App) uintptr {
	opts, app = o, a
	var token uintptr
	in := struct {
		Version       uint32
		_             uint32
		Callback      uintptr
		NoThread, NoC int32
	}{Version: 1}
	gStartup.Call(ptr(&token), ptr(&in), 0)
	gTypographic.Call(ptr(&typoFormat))
	scr, _, _ := pGetDC.Call(0)
	gFromHDC.Call(scr, ptr(&measureG))

	// Dark native menus (Windows 10 1903+): uxtheme #135 SetPreferredAppMode(ForceDark).
	if uxtheme.Load() == nil {
		if fn, _, _ := pGetProcAddress.Call(uxtheme.Handle(), 135); fn != 0 {
			syscall.SyscallN(fn, 2)
		}
	}
	handCur, _, _ = pLoadCursorW.Call(0, 32649)
	arrowCur, _, _ = pLoadCursorW.Call(0, 32512)
	inst, _, _ := pGetModuleHandleW.Call(0)
	big, _, _ := pGetSystemMetrics.Call(11)
	small, _, _ := pGetSystemMetrics.Call(49)
	bg, _, _ := pCreateSolidBrush.Call(0)
	wc := struct {
		Size, Style            uint32
		Proc                   uintptr
		ClsExtra, WndExtra     int32
		Inst, Icon, Cursor, Bg uintptr
		Menu, Class            *uint16
		IconSm                 uintptr
	}{Style: 3, Proc: syscall.NewCallback(wndProc), Inst: inst, Icon: loadIcon(int(big)), Cursor: 0, Bg: bg, Class: u16(o.Class), IconSm: loadIcon(int(small))}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(ptr(&wc))

	style := uintptr(0x00C00000 | 0x00080000 | 0x00020000) // caption | sysmenu | minimize
	if o.Resizable {
		style = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	}
	dpi, _, _ := pGetDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	scale = float64(dpi) / 96
	rc := [4]int32{0, 0, int32(float64(o.W) * scale), int32(float64(o.H) * scale)}
	pAdjustWindowRectEx.Call(ptr(&rc), style, 0, 0, dpi)
	ww, wh := rc[2]-rc[0], rc[3]-rc[1]
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int32(sw)-ww)/2, (int32(sh)-wh)/2
	hwnd, _, _ = pCreateWindowExW.Call(0, ptr(u16(o.Class)), ptr(u16(o.Title)), style,
		uintptr(max(x, 0)), uintptr(max(y, 0)), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
		scale = float64(d) / 96
	}
	on := int32(1)
	pDwmSet.Call(hwnd, 20, ptr(&on), 4) // dark title bar
	black, white, border := uint32(0x000000), uint32(0xFFFFFF), uint32(0x262626)
	pDwmSet.Call(hwnd, 35, ptr(&black), 4)
	pDwmSet.Call(hwnd, 36, ptr(&white), 4)
	pDwmSet.Call(hwnd, 34, ptr(&border), 4)
	if o.TickMs > 0 {
		pSetTimer.Call(hwnd, 1, uintptr(o.TickMs), 0)
	}
	return hwnd
}

// Show restores and focuses the window.
func Show() {
	if r, _, _ := pIsIconic.Call(hwnd); r != 0 {
		pShowWindow.Call(hwnd, 9)
	} else {
		pShowWindow.Call(hwnd, 5)
	}
	pSetForeground.Call(hwnd)
	Invalidate()
}

func Hide()          { pShowWindow.Call(hwnd, 0) }
func Visible() bool  { r, _, _ := pIsWindowVisible.Call(hwnd); return r != 0 }
func Destroy()       { pDestroyWindow.Call(hwnd) }
func Scale() float64 { return scale }

// Loop runs the message loop until WM_QUIT.
func Loop() {
	var msg [48]byte
	for {
		if r, _, _ := pGetMessageW.Call(ptr(&msg[0]), 0, 0, 0); r == 0 || r == ^uintptr(0) {
			return
		}
		pTranslateMessage.Call(ptr(&msg[0]))
		pDispatchMessageW.Call(ptr(&msg[0]))
	}
}
