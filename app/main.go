//go:build windows

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------- Win32 imports ----------

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	pdhDLL   = syscall.NewLazyDLL("pdh.dll")
	iphlp    = syscall.NewLazyDLL("iphlpapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	pRegisterClassExW          = user32.NewProc("RegisterClassExW")
	pCreateWindowExW           = user32.NewProc("CreateWindowExW")
	pDefWindowProcW            = user32.NewProc("DefWindowProcW")
	pGetMessageW               = user32.NewProc("GetMessageW")
	pTranslateMessage          = user32.NewProc("TranslateMessage")
	pDispatchMessageW          = user32.NewProc("DispatchMessageW")
	pPostQuitMessage           = user32.NewProc("PostQuitMessage")
	pShowWindow                = user32.NewProc("ShowWindow")
	pSetWindowPos              = user32.NewProc("SetWindowPos")
	pSetLayeredWindowAttribs   = user32.NewProc("SetLayeredWindowAttributes")
	pGetWindowLongPtrW         = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW         = user32.NewProc("SetWindowLongPtrW")
	pRegisterHotKey            = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey          = user32.NewProc("UnregisterHotKey")
	pSetTimer                  = user32.NewProc("SetTimer")
	pInvalidateRect            = user32.NewProc("InvalidateRect")
	pBeginPaint                = user32.NewProc("BeginPaint")
	pEndPaint                  = user32.NewProc("EndPaint")
	pGetDC                     = user32.NewProc("GetDC")
	pReleaseDC                 = user32.NewProc("ReleaseDC")
	pFillRect                  = user32.NewProc("FillRect")
	pLoadCursorW               = user32.NewProc("LoadCursorW")
	pDestroyWindow             = user32.NewProc("DestroyWindow")
	pGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	pEnumDisplaySettingsW      = user32.NewProc("EnumDisplaySettingsW")
	pSetProcessDPIAware        = user32.NewProc("SetProcessDPIAware")
	pCreatePopupMenu           = user32.NewProc("CreatePopupMenu")
	pAppendMenuW               = user32.NewProc("AppendMenuW")
	pTrackPopupMenu            = user32.NewProc("TrackPopupMenu")
	pDestroyMenu               = user32.NewProc("DestroyMenu")
	pSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	pGetCursorPos              = user32.NewProc("GetCursorPos")
	pSendMessageW              = user32.NewProc("SendMessageW")
	pGetKeyNameTextW           = user32.NewProc("GetKeyNameTextW")
	pMapVirtualKeyW            = user32.NewProc("MapVirtualKeyW")
	pGetWindowRect             = user32.NewProc("GetWindowRect")
	pLoadImageW                = user32.NewProc("LoadImageW")
	pFindWindowW               = user32.NewProc("FindWindowW")
	pPostMessageW              = user32.NewProc("PostMessageW")
	pSystemParametersInfoW     = user32.NewProc("SystemParametersInfoW")
	pCreateCompatibleDC        = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap    = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject              = gdi32.NewProc("SelectObject")
	pDeleteObject              = gdi32.NewProc("DeleteObject")
	pDeleteDC                  = gdi32.NewProc("DeleteDC")
	pCreateSolidBrush          = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode                 = gdi32.NewProc("SetBkMode")
	pSetTextColor              = gdi32.NewProc("SetTextColor")
	pTextOutW                  = gdi32.NewProc("TextOutW")
	pBitBlt                    = gdi32.NewProc("BitBlt")
	pCreateFontW               = gdi32.NewProc("CreateFontW")
	pGetTextExtentPoint32W     = gdi32.NewProc("GetTextExtentPoint32W")
	pGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW              = kernel32.NewProc("CreateMutexW")
	pGetTickCount64            = kernel32.NewProc("GetTickCount64")
	pGlobalMemoryStatusEx      = kernel32.NewProc("GlobalMemoryStatusEx")
	pOpenProcess               = kernel32.NewProc("OpenProcess")
	pCloseHandle               = kernel32.NewProc("CloseHandle")
	pQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	pK32GetProcessMemoryInfo   = kernel32.NewProc("K32GetProcessMemoryInfo")
	pGetSystemTimePreciseAsFT  = kernel32.NewProc("GetSystemTimePreciseAsFileTime")
	pLocalAlloc                = kernel32.NewProc("LocalAlloc")
	pStartTraceW               = advapi32.NewProc("StartTraceW")
	pControlTraceW             = advapi32.NewProc("ControlTraceW")
	pEnableTraceEx2            = advapi32.NewProc("EnableTraceEx2")
	pOpenTraceW                = advapi32.NewProc("OpenTraceW")
	pProcessTrace              = advapi32.NewProc("ProcessTrace")
	pCloseTrace                = advapi32.NewProc("CloseTrace")
	pPdhOpenQueryW             = pdhDLL.NewProc("PdhOpenQueryW")
	pPdhAddEnglishCounterW     = pdhDLL.NewProc("PdhAddEnglishCounterW")
	pPdhCollectQueryData       = pdhDLL.NewProc("PdhCollectQueryData")
	pPdhGetFormattedValue      = pdhDLL.NewProc("PdhGetFormattedCounterValue")
	pPdhGetFormattedArrayW     = pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
	pIcmpCreateFile            = iphlp.NewProc("IcmpCreateFile")
	pIcmpSendEcho              = iphlp.NewProc("IcmpSendEcho")
	pIsUserAnAdmin             = shell32.NewProc("IsUserAnAdmin")
	pShellExecuteW             = shell32.NewProc("ShellExecuteW")
	pShellNotifyIconW          = shell32.NewProc("Shell_NotifyIconW")
	pNtQuerySystemInformation  = ntdll.NewProc("NtQuerySystemInformation")
)

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsExTopmost    = 0x8
	wsExTransp     = 0x20
	wsExToolwindow = 0x80
	wsExLayered    = 0x80000
	wsExNoActivate = 0x08000000

	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmNcHitTest     = 0x0084
	wmTimer         = 0x0113
	wmExitSizeMove  = 0x0232
	wmHotkey        = 0x0312
	wmApp           = 0x8000
	wmTray          = wmApp + 1
	wmApplyCfg      = wmApp + 2
	wmOpenUI        = wmApp + 3
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	htCaption       = 2
	swHide          = 0
	swShowNoAct     = 4
	swShow          = 5
	swpNoMove       = 0x2
	swpNoActivate   = 0x10
	hwndTopmost     = ^uintptr(0)
)

// ---------- palette : sombre minimal, accent magenta ----------

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

var (
	cBg     = rgb(6, 6, 7)
	cLine   = rgb(42, 42, 46)
	cLabel  = rgb(135, 135, 150)
	cDim    = rgb(90, 90, 105)
	cText   = rgb(235, 235, 240)
	cAccent = rgb(245, 245, 245)
	cGood   = rgb(80, 220, 120)
	cWarn   = rgb(255, 200, 60)
	cBad    = rgb(255, 80, 80)
)

// ---------- helpers ----------

func u16(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func neg(n int) uintptr       { return uintptr(int64(-n)) }

func u16str(p unsafe.Pointer) string {
	var s []uint16
	for ; ; p = unsafe.Add(p, 2) {
		c := *(*uint16)(p)
		if c == 0 {
			break
		}
		s = append(s, c)
	}
	return syscall.UTF16ToString(s)
}

func nowFT() int64 {
	var ft int64
	pGetSystemTimePreciseAsFT.Call(ptr(&ft))
	return ft
}

func gb(b uint64) string { return fmt.Sprintf("%.1f Go", float64(b)/(1<<30)) }

func level(v, good, warn float64, higherBetter bool) uintptr {
	if !higherBetter {
		v, good, warn = -v, -good, -warn
	}
	switch {
	case v >= good:
		return cGood
	case v >= warn:
		return cWarn
	}
	return cBad
}

// ---------- config ----------

var (
	cfg     config
	cfgPath string
)

func loadConfig() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	cfgPath = filepath.Join(dir, "ArdentOpti", "config.ini")
	b, _ := os.ReadFile(cfgPath)
	cfg = parseConfig(string(b))
}

func saveConfig() {
	os.MkdirAll(filepath.Dir(cfgPath), 0o755)
	os.WriteFile(cfgPath, []byte(cfg.String()), 0o644)
}

// ---------- FPS via ETW (DXGI + D3D9 Present events) ----------

var (
	dxgiGUID = guid{0xCA11C036, 0x0102, 0x4A2D, [8]byte{0xA6, 0xAD, 0xF0, 0x3C, 0xFE, 0xD5, 0xD3, 0xC9}}
	d3d9GUID = guid{0x783ACA0A, 0x790E, 0x4D7F, [8]byte{0x84, 0x51, 0xAA, 0x85, 0x05, 0x11, 0xC6, 0xB9}}
)

type frameStore struct {
	mu sync.Mutex
	m  map[uint32][]int64
}

func (f *frameStore) add(pid uint32, ts int64) {
	f.mu.Lock()
	s := append(f.m[pid], ts)
	if len(s) > 6000 {
		s = append([]int64(nil), s[3000:]...)
	}
	f.m[pid] = s
	f.mu.Unlock()
}

func (f *frameStore) get(pid uint32) []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.m[pid]...)
}

func (f *frameStore) prune(now int64) {
	f.mu.Lock()
	for pid, s := range f.m {
		if len(s) == 0 || now-s[len(s)-1] > 30*tick {
			delete(f.m, pid)
		}
	}
	f.mu.Unlock()
}

var (
	frames    = &frameStore{m: map[uint32][]int64{}}
	etwProps  *propsBuf
	etwHandle uint64
	etwTrace  uintptr
	etwLog    *eventTraceLogfile
	etwErr    string
)

const etwSession = "ArdentOpti"

func newProps() *propsBuf {
	b := &propsBuf{}
	b.p.Wnode.BufferSize = uint32(unsafe.Sizeof(*b))
	b.p.Wnode.Flags = 0x00020000 // WNODE_FLAG_TRACED_GUID
	b.p.Wnode.ClientContext = 1  // QPC timestamps
	b.p.LogFileMode = 0x100      // EVENT_TRACE_REAL_TIME_MODE
	b.p.FlushTimer = 1
	b.p.BufferSize = 64
	b.p.LoggerNameOffset = uint32(unsafe.Offsetof(b.name))
	return b
}

func onEvent(rec uintptr) uintptr {
	p := unsafe.Pointer(rec)
	pid := *(*uint32)(unsafe.Add(p, 12))
	ts := *(*int64)(unsafe.Add(p, 16))
	prov := *(*uint32)(unsafe.Add(p, 24))
	id := *(*uint16)(unsafe.Add(p, 40))
	if (prov == dxgiGUID.D1 && (id == 42 || id == 55)) || (prov == d3d9GUID.D1 && id == 1) {
		frames.add(pid, ts)
	}
	return 0
}

func startETW() error {
	name := u16(etwSession)
	pControlTraceW.Call(0, ptr(name), ptr(newProps()), 1) // stop a leftover session
	etwProps = newProps()
	if r, _, _ := pStartTraceW.Call(ptr(&etwHandle), ptr(name), ptr(etwProps)); r != 0 {
		return fmt.Errorf("StartTrace %d", r)
	}
	for _, g := range []guid{dxgiGUID, d3d9GUID} {
		g := g
		pEnableTraceEx2.Call(uintptr(etwHandle), ptr(&g), 1, 4, ^uintptr(0), 0, 0, 0)
	}
	etwLog = &eventTraceLogfile{LoggerName: name, ProcessTraceMode: 0x100 | 0x10000000}
	etwLog.EventRecordCallback = syscall.NewCallback(onEvent)
	etwTrace, _, _ = pOpenTraceW.Call(ptr(etwLog))
	if etwTrace == ^uintptr(0) {
		return fmt.Errorf("OpenTrace")
	}
	go func() {
		runtime.LockOSThread()
		h := etwTrace
		pProcessTrace.Call(ptr(&h), 1, 0, 0)
	}()
	return nil
}

func stopETW() {
	if etwProps != nil {
		pControlTraceW.Call(uintptr(etwHandle), 0, ptr(etwProps), 1)
		pCloseTrace.Call(etwTrace)
	}
}

// ---------- PDH counters ----------

const (
	cGPU   = `\GPU Engine(*engtype_3D)\Utilization Percentage`
	cVRAM  = `\GPU Adapter Memory(*)\Dedicated Usage`
	cPerf  = `\Processor Information(_Total)\% Processor Performance`
	cDiskR = `\PhysicalDisk(_Total)\Disk Read Bytes/sec`
	cDiskW = `\PhysicalDisk(_Total)\Disk Write Bytes/sec`
	cNetRx = `\Network Interface(*)\Bytes Received/sec`
	cNetTx = `\Network Interface(*)\Bytes Sent/sec`

	pdhFmt = 0x200 | 0x8000 // PDH_FMT_DOUBLE | PDH_FMT_NOCAP100
)

type pdhQuery struct {
	q uintptr
	c map[string]uintptr
}

func newPDH(paths ...string) *pdhQuery {
	p := &pdhQuery{c: map[string]uintptr{}}
	pPdhOpenQueryW.Call(0, 0, ptr(&p.q))
	for _, path := range paths {
		var h uintptr
		if r, _, _ := pPdhAddEnglishCounterW.Call(p.q, ptr(u16(path)), 0, ptr(&h)); r == 0 {
			p.c[path] = h
		}
	}
	p.collect()
	return p
}

func (p *pdhQuery) collect() { pPdhCollectQueryData.Call(p.q) }

func (p *pdhQuery) value(path string) (float64, bool) {
	h, ok := p.c[path]
	if !ok {
		return 0, false
	}
	var v struct {
		Status uint32
		_      uint32
		V      float64
	}
	r, _, _ := pPdhGetFormattedValue.Call(h, pdhFmt, 0, ptr(&v))
	return v.V, r == 0 && v.Status <= 1
}

func (p *pdhQuery) items(path string) map[string]float64 {
	h, ok := p.c[path]
	if !ok {
		return nil
	}
	var size, count uint32
	pPdhGetFormattedArrayW.Call(h, pdhFmt, ptr(&size), ptr(&count), 0)
	if size == 0 {
		return nil
	}
	buf := make([]uint64, (size+7)/8)
	if r, _, _ := pPdhGetFormattedArrayW.Call(h, pdhFmt, ptr(&size), ptr(&count), ptr(&buf[0])); r != 0 {
		return nil
	}
	out := map[string]float64{}
	base := unsafe.Pointer(&buf[0])
	for i := uint32(0); i < count; i++ {
		it := unsafe.Add(base, i*24)
		if *(*uint32)(unsafe.Add(it, 8)) > 1 {
			continue
		}
		out[u16str(*(*unsafe.Pointer)(it))] += *(*float64)(unsafe.Add(it, 16))
	}
	runtime.KeepAlive(buf)
	return out
}

func (p *pdhQuery) sum(path string) float64 {
	var s float64
	for _, v := range p.items(path) {
		s += v
	}
	return s
}

// GPU load = busiest 3D engine across adapters (same as Task Manager).
func gpuLoad() (float64, bool) {
	items := pdhq.items(cGPU)
	if items == nil {
		return 0, false
	}
	per := map[string]float64{}
	for name, v := range items {
		if i := strings.Index(name, "luid_"); i >= 0 {
			per[name[i:]] += v
		}
	}
	var m float64
	for _, v := range per {
		m = max(m, v)
	}
	return min(m, 100), true
}

// ---------- CPU per core ----------

type sppi struct {
	Idle, Kernel, User, Dpc, Interrupt int64
	Count, _                           uint32
}

var cpuPrev []sppi

func cpuUsage() (total, maxCore float64) {
	buf := make([]sppi, 256)
	var ret uint32
	pNtQuerySystemInformation.Call(8, ptr(&buf[0]), uintptr(len(buf))*48, ptr(&ret))
	cur := buf[:ret/48]
	if len(cpuPrev) == len(cur) {
		var tAll, tIdle int64
		for i := range cur {
			all := (cur[i].Kernel + cur[i].User) - (cpuPrev[i].Kernel + cpuPrev[i].User)
			idle := cur[i].Idle - cpuPrev[i].Idle
			if all > 0 {
				maxCore = max(maxCore, float64(all-idle)*100/float64(all))
			}
			tAll += all
			tIdle += idle
		}
		if tAll > 0 {
			total = float64(tAll-tIdle) * 100 / float64(tAll)
		}
	}
	cpuPrev = cur
	return
}

// ---------- hardware info (registry) ----------

type hwInfo struct {
	gpuNames         []string
	cpuName, gpuName string
	cpuMHz           float64
	vramTotal        uint64
}

func regRead(path, name string) []byte {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var typ, n uint32
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, nil, &n) != nil || n == 0 {
		return nil
	}
	b := make([]byte, n)
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, &b[0], &n) != nil {
		return nil
	}
	return b[:n]
}

func regStr(path, name string) string {
	b := regRead(path, name)
	if len(b) < 2 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
}

func regUint(path, name string) uint64 {
	b := regRead(path, name)
	var v uint64
	for i := len(b) - 1; i >= 0 && i < 8; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}

func shortName(s string) string {
	for _, cut := range []string{"(R)", "(TM)", "AMD ", "Intel ", " with Radeon Graphics", " Processor", " CPU", "NVIDIA "} {
		s = strings.ReplaceAll(s, cut, " ")
	}
	return strings.Join(strings.Fields(s), " ")
}

func readHW() hwInfo {
	var h hwInfo
	cpuKey := `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
	h.cpuName = shortName(regStr(cpuKey, "ProcessorNameString"))
	h.cpuMHz = float64(regUint(cpuKey, "~MHz"))
	for i := 0; i < 20; i++ {
		k := fmt.Sprintf(`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\%04d`, i)
		name := regStr(k, "DriverDesc")
		if name == "" {
			continue
		}
		mem := regUint(k, "HardwareInformation.qwMemorySize")
		if mem == 0 {
			mem = regUint(k, "HardwareInformation.MemorySize")
		}
		h.gpuNames = append(h.gpuNames, shortName(name))
		if h.gpuName == "" || mem > h.vramTotal {
			h.gpuName, h.vramTotal = shortName(name), mem
		}
	}
	return h
}

// ---------- foreground process ----------

func foreground() (pid uint32, name string, ws uint64) {
	w, _, _ := pGetForegroundWindow.Call()
	pGetWindowThreadProcessId.Call(w, ptr(&pid))
	if pid == 0 {
		return 0, "-", 0
	}
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return pid, fmt.Sprintf("pid %d", pid), 0
	}
	defer pCloseHandle.Call(h)
	var buf [260]uint16
	n := uint32(len(buf))
	pQueryFullProcessImageName.Call(h, 0, ptr(&buf[0]), ptr(&n))
	name = filepath.Base(syscall.UTF16ToString(buf[:n]))
	var pmc [72]byte
	*(*uint32)(unsafe.Pointer(&pmc[0])) = 72
	pK32GetProcessMemoryInfo.Call(h, ptr(&pmc[0]), 72)
	ws = *(*uint64)(unsafe.Pointer(&pmc[16]))
	if r := []rune(name); len(r) > 26 {
		name = string(r[:25]) + "…"
	}
	return
}

// ---------- ping ----------

type pinger struct {
	mu      sync.Mutex
	samples []float64
	host    string
	addr    uint32
	err     string
}

func (p *pinger) setHost(h string) {
	p.mu.Lock()
	p.host, p.addr, p.samples, p.err = h, 0, nil, ""
	p.mu.Unlock()
}

func (p *pinger) snapshot() ([]float64, string, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]float64(nil), p.samples...), p.host, p.err
}

func (p *pinger) run() {
	h, _, _ := pIcmpCreateFile.Call()
	var data [32]byte
	var reply [128]byte
	for {
		start := time.Now()
		p.mu.Lock()
		addr, host := p.addr, p.host
		p.mu.Unlock()
		if addr == 0 {
			ip, err := net.ResolveIPAddr("ip4", host)
			p.mu.Lock()
			if err != nil || ip.IP.To4() == nil {
				p.err = "hôte introuvable"
			} else if p.host == host {
				v := ip.IP.To4()
				p.addr = uint32(v[0]) | uint32(v[1])<<8 | uint32(v[2])<<16 | uint32(v[3])<<24
			}
			p.mu.Unlock()
			if err != nil {
				time.Sleep(5 * time.Second)
			}
			continue
		}
		rtt := -1.0
		if r, _, _ := pIcmpSendEcho.Call(h, uintptr(addr), ptr(&data[0]), 32, 0, ptr(&reply[0]), 128, 1000); r > 0 &&
			*(*uint32)(unsafe.Pointer(&reply[4])) == 0 {
			rtt = float64(*(*uint32)(unsafe.Pointer(&reply[8])))
		}
		p.mu.Lock()
		if p.addr == addr {
			p.samples = append(p.samples, rtt)
			if len(p.samples) > 30 {
				p.samples = p.samples[1:]
			}
		}
		p.mu.Unlock()
		time.Sleep(time.Second - time.Since(start))
	}
}

// ---------- temperatures ----------

type tempReader struct {
	mu             sync.Mutex
	cpu, gpu       float64
	lhm, gpuDirect bool
}

func (t *tempReader) get() (float64, float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cpu, t.gpu
}

// gpuTempDirect: NVIDIA via NVML, AMD via ADL (driver DLLs, no extra driver needed).
func gpuTempDirect() func() float64 {
	if nv := syscall.NewLazyDLL("nvml.dll"); nv.Load() == nil {
		if r, _, _ := nv.NewProc("nvmlInit_v2").Call(); r == 0 {
			var dev uintptr
			if r, _, _ := nv.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, ptr(&dev)); r == 0 {
				get := nv.NewProc("nvmlDeviceGetTemperature")
				return func() float64 {
					var t uint32
					if r, _, _ := get.Call(dev, 0, ptr(&t)); r == 0 {
						return float64(t)
					}
					return 0
				}
			}
		}
	}
	adl := syscall.NewLazyDLL("atiadlxx.dll")
	if adl.Load() != nil {
		return nil
	}
	malloc := syscall.NewCallback(func(size uintptr) uintptr {
		r, _, _ := pLocalAlloc.Call(0x40, size&0xFFFFFFFF)
		return r
	})
	var ctx uintptr
	if r, _, _ := adl.NewProc("ADL2_Main_Control_Create").Call(malloc, 1, ptr(&ctx)); r != 0 {
		return nil
	}
	var n int32
	adl.NewProc("ADL2_Adapter_NumberOfAdapters_Get").Call(ctx, ptr(&n))
	query := adl.NewProc("ADL2_New_QueryPMLogData_Get")
	type pmlog struct {
		Size    int32
		Sensors [256][2]int32 // {supported, value}
	}
	const tempEdge, fanRPM = 8, 14 // ADL_PMLOG_TEMPERATURE_EDGE, ADL_PMLOG_FAN_RPM
	best := -1
	for i := int32(0); i < n; i++ {
		var active int32
		adl.NewProc("ADL2_Adapter_Active_Get").Call(ctx, uintptr(i), ptr(&active))
		var d pmlog
		if active == 0 {
			continue
		}
		if r, _, _ := query.Call(ctx, uintptr(i), ptr(&d)); r != 0 || d.Sensors[tempEdge][0] == 0 {
			continue
		}
		if best < 0 || d.Sensors[fanRPM][0] != 0 { // prefer the discrete card (has a fan)
			best = int(i)
			if d.Sensors[fanRPM][0] != 0 {
				break
			}
		}
	}
	if best < 0 {
		return nil
	}
	return func() float64 {
		var d pmlog
		if r, _, _ := query.Call(ctx, uintptr(best), ptr(&d)); r == 0 && d.Sensors[tempEdge][0] != 0 {
			if v := d.Sensors[tempEdge][1]; v > 0 && v < 150 {
				return float64(v)
			}
		}
		return 0
	}
}

func (t *tempReader) run() {
	runtime.LockOSThread()
	direct := gpuTempDirect()
	client := &http.Client{Timeout: 700 * time.Millisecond}
	for {
		var g, c, lg float64
		lhm := false
		if direct != nil {
			g = direct()
		}
		if resp, err := client.Get("http://127.0.0.1:8085/data.json"); err == nil {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			resp.Body.Close()
			var perr error
			c, lg, perr = lhmTemps(b)
			lhm = perr == nil
		}
		gd := g > 0
		if g == 0 {
			g = lg
		}
		t.mu.Lock()
		t.cpu, t.gpu, t.lhm, t.gpuDirect = c, g, lhm, gd
		t.mu.Unlock()
		time.Sleep(2 * time.Second)
	}
}

// ---------- overlay content ----------

const (
	lNormal = iota
	lTitle
	lSection
	lHint
)

type line struct {
	kind         int
	label, value string
	col          uintptr
	sec          uint32
}

var (
	ctrlWnd, ovWnd                uintptr
	fontMain, fontBold, fontSmall uintptr
	locked                        = true
	isAdmin                       bool
	lines                         []line
	winW, winH, labelW            int32
	pdhq                          *pdhQuery
	hw                            hwInfo
	ping                          = &pinger{}
	temps                         = &tempReader{}
	lastPrune                     time.Time
)

const (
	pad   = 12
	lineH = 19
	secH  = 26
	titH  = 26
	hintH = 18
	accW  = 3
)

func tempLine(v float64, missing string) (string, uintptr) {
	if v <= 0 {
		return missing, cDim
	}
	return fmt.Sprintf("%.0f °C", v), level(v, 70, 85, false)
}

func update() {
	pdhq.collect()
	if time.Since(lastPrune) > 30*time.Second {
		frames.prune(nowFT())
		lastPrune = time.Now()
	}
	var L []line
	var cur uint32
	add := func(label, value string, col uintptr) { L = append(L, line{lNormal, tr(label), tr(value), col, cur}) }
	sec := func(bit uint32, name, sub string) {
		cur = bit
		L = append(L, line{kind: lSection, label: tr(name), value: sub, sec: bit})
	}
	L = append(L, line{kind: lTitle, label: "ARDENT OPTI", value: time.Now().Format("15:04:05")})
	var m metrics

	pid, pname, pmem := foreground()
	m.Proc = pname
	sec(secGame, "JEU", "")
	add("Process", fmt.Sprintf("%s  %s", pname, gb(pmem)), cText)
	switch fps, avg, low, ok := frameStats(frames.get(pid), nowFT()); {
	case !isAdmin:
		add("FPS", "relance en admin", cDim)
		add("1% low", "--", cDim)
	case etwErr != "":
		add("FPS", etwErr, cBad)
		add("1% low", "--", cDim)
	case ok:
		m.FPS, m.FPSLow, m.FrameMs, m.FPSOk = fps, low, avg, true
		add("FPS", fmt.Sprintf("%.0f  ·  %.1f ms", fps, avg), level(fps, 60, 30, true))
		add("1% low", fmt.Sprintf("%.0f fps", low), level(low, 60, 30, true))
	default:
		add("FPS", "--  (pas de rendu DirectX)", cDim)
		add("1% low", "--", cDim)
	}

	sec(secNet, "RÉSEAU", "")
	samples, host, perr := ping.snapshot()
	m.PingHost = host
	if last, avg, jit, loss, ok := pingStats(samples); ok {
		m.Ping, m.Jitter, m.Loss, m.PingOk = last, jit, loss, last >= 0
		if last < 0 {
			add("Ping", "perdu  ("+host+")", cBad)
		} else {
			add("Ping", fmt.Sprintf("%.0f ms  (%s)", last, host), level(last, 50, 100, false))
		}
		add("Jitter", fmt.Sprintf("%.1f ms  ·  moy %.0f ms  ·  perte %.0f%%", jit, avg, loss), level(loss, 0, 2, false))
	} else {
		msg := "en attente…"
		if perr != "" {
			msg = perr
		}
		add("Ping", msg+"  ("+host+")", cDim)
		add("Jitter", "--", cDim)
	}
	m.NetDown, m.NetUp = pdhq.sum(cNetRx)*8/1e6, pdhq.sum(cNetTx)*8/1e6
	add("Débit", fmt.Sprintf("↓ %.1f  ↑ %.1f Mb/s", m.NetDown, m.NetUp), cText)

	cpuT, gpuT := temps.get()
	sec(secCPU, "CPU", hw.cpuName)
	tot, core := cpuUsage()
	m.CPU, m.CPUCore, m.CPUTemp, m.GPUTemp = tot, core, cpuT, gpuT
	add("Usage", fmt.Sprintf("%.0f%%  ·  cœur max %.0f%%", tot, core), level(tot, 70, 90, false))
	if perf, ok := pdhq.value(cPerf); ok && hw.cpuMHz > 0 {
		m.CPUGHz = hw.cpuMHz * perf / 100 / 1000
		add("Fréquence", fmt.Sprintf("%.2f GHz", m.CPUGHz), cText)
	}
	s, c := tempLine(cpuT, "lance LibreHardwareMonitor")
	add("Temp", s, c)

	sec(secGPU, "GPU", hw.gpuName)
	if g, ok := gpuLoad(); ok {
		m.GPU = g
		add("Usage", fmt.Sprintf("%.0f%%", g), level(g, 70, 90, false))
	} else {
		add("Usage", "n/d", cDim)
	}
	var vram float64
	for _, v := range pdhq.items(cVRAM) {
		vram = max(vram, v)
	}
	m.VRAM, m.VRAMTotal = vram/(1<<30), float64(hw.vramTotal)/(1<<30)
	if hw.vramTotal > 0 {
		add("VRAM", fmt.Sprintf("%.1f / %.1f Go", vram/(1<<30), float64(hw.vramTotal)/(1<<30)), level(vram/float64(hw.vramTotal)*100, 80, 92, false))
	} else {
		add("VRAM", fmt.Sprintf("%.1f Go", vram/(1<<30)), cText)
	}
	s, c = tempLine(gpuT, "n/d")
	add("Temp", s, c)

	sec(secSys, "SYSTÈME", "")
	var ms struct {
		Len, Load                                    uint32
		Total, Avail, TPage, APage, TVirt, AVirt, AX uint64
	}
	ms.Len = uint32(unsafe.Sizeof(ms))
	pGlobalMemoryStatusEx.Call(ptr(&ms))
	m.RAMUsed, m.RAMTotal, m.RAMPct = float64(ms.Total-ms.Avail)/(1<<30), float64(ms.Total)/(1<<30), ms.Load
	add("RAM", fmt.Sprintf("%.1f / %.1f Go  (%d%%)", float64(ms.Total-ms.Avail)/(1<<30), float64(ms.Total)/(1<<30), ms.Load), level(float64(ms.Load), 75, 90, false))
	dr, _ := pdhq.value(cDiskR)
	dw, _ := pdhq.value(cDiskW)
	m.DiskR, m.DiskW = dr/1e6, dw/1e6
	add("Disque", fmt.Sprintf("L %.1f  ·  É %.1f Mo/s", dr/1e6, dw/1e6), cText)
	var dm [220]byte
	*(*uint16)(unsafe.Pointer(&dm[68])) = 220
	if r, _, _ := pEnumDisplaySettingsW.Call(0, 0xFFFFFFFF, ptr(&dm[0])); r != 0 {
		m.W, m.H, m.Hz = *(*uint32)(unsafe.Pointer(&dm[172])), *(*uint32)(unsafe.Pointer(&dm[176])), *(*uint32)(unsafe.Pointer(&dm[184]))
		add("Écran", fmt.Sprintf("%dx%d @ %d Hz", m.W, m.H, m.Hz), cText)
	}
	up, _, _ := pGetTickCount64.Call()
	mins := up / 60000
	m.Uptime = fmt.Sprintf("%d h %02d min", mins/60, mins%60)
	add("Uptime", m.Uptime, cText)

	cur = 0
	if locked {
		L = append(L, line{kind: lHint, label: tr(fmt.Sprintf("%s masquer  ·  %s déplacer", hkName(cfg.HkToggle), hkName(cfg.HkMove)))})
	} else {
		L = append(L, line{kind: lHint, label: tr(fmt.Sprintf("Glisse le panneau, puis %s pour valider", hkName(cfg.HkMove))), col: cAccent})
	}
	lines = L[:0:0]
	for _, l := range L {
		if l.sec&cfg.Hidden == 0 {
			lines = append(lines, l)
		}
	}
	shareState(lines, m)
	layout()
	if cfg.OverlayOn {
		pSetWindowPos.Call(ovWnd, hwndTopmost, 0, 0, uintptr(winW), uintptr(winH), swpNoMove|swpNoActivate)
		pInvalidateRect.Call(ovWnd, 0, 0)
	}
}

func textW(hdc uintptr, s string) int32 {
	u, _ := syscall.UTF16FromString(s)
	var sz [2]int32
	pGetTextExtentPoint32W.Call(hdc, ptr(&u[0]), uintptr(len(u)-1), ptr(&sz))
	return sz[0]
}

func layout() {
	hdc, _, _ := pGetDC.Call(ovWnd)
	defer pReleaseDC.Call(ovWnd, hdc)
	var lw, vw, full int32
	h := int32(pad * 2)
	for _, l := range lines {
		switch l.kind {
		case lNormal:
			pSelectObject.Call(hdc, fontMain)
			lw = max(lw, textW(hdc, l.label))
			vw = max(vw, textW(hdc, l.value))
			h += lineH
		case lTitle:
			pSelectObject.Call(hdc, fontBold)
			full = max(full, textW(hdc, l.label)+40+textW(hdc, l.value))
			h += titH
		case lSection:
			pSelectObject.Call(hdc, fontBold)
			full = max(full, textW(hdc, l.label+"  "+l.value)+30)
			h += secH
		case lHint:
			pSelectObject.Call(hdc, fontSmall)
			full = max(full, textW(hdc, l.label))
			h += hintH + 4
		}
	}
	labelW = lw
	winW = pad*2 + accW + max(lw+16+vw, full, 240)
	winH = h
}

func text(hdc uintptr, x, y int32, s string, col uintptr) {
	u, _ := syscall.UTF16FromString(s)
	pSetTextColor.Call(hdc, col)
	pTextOutW.Call(hdc, uintptr(x), uintptr(y), ptr(&u[0]), uintptr(len(u)-1))
}

func fill(hdc uintptr, x, y, w, h int32, col uintptr) {
	r := [4]int32{x, y, x + w, y + h}
	b, _, _ := pCreateSolidBrush.Call(col)
	pFillRect.Call(hdc, ptr(&r), b)
	pDeleteObject.Call(b)
}

func paint(hwnd uintptr) {
	var ps [72]byte
	hdc, _, _ := pBeginPaint.Call(hwnd, ptr(&ps[0]))
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(winW), uintptr(winH))
	old, _, _ := pSelectObject.Call(mem, bmp)

	fill(mem, 0, 0, winW, winH, cBg)
	fill(mem, 0, 0, accW, winH, cAccent)
	if !locked {
		fill(mem, 0, 0, winW, 1, cAccent)
		fill(mem, 0, winH-1, winW, 1, cAccent)
		fill(mem, winW-1, 0, 1, winH, cAccent)
	}
	pSetBkMode.Call(mem, 1)
	x := int32(pad + accW)
	y := int32(pad)
	for _, l := range lines {
		switch l.kind {
		case lTitle:
			pSelectObject.Call(mem, fontBold)
			text(mem, x, y, l.label, cAccent)
			pSelectObject.Call(mem, fontMain)
			text(mem, winW-pad-textW(mem, l.value), y, l.value, cDim)
			y += titH
		case lSection:
			y += 7
			pSelectObject.Call(mem, fontBold)
			text(mem, x, y, l.label, cAccent)
			end := x + textW(mem, l.label)
			if l.value != "" {
				pSelectObject.Call(mem, fontMain)
				text(mem, end+10, y, l.value, cLabel)
				end += 10 + textW(mem, l.value)
			}
			if end+10 < winW-pad {
				fill(mem, end+10, y+lineH/2, winW-pad-end-10, 1, cLine)
			}
			y += secH - 7
		case lNormal:
			pSelectObject.Call(mem, fontMain)
			text(mem, x, y, l.label, cLabel)
			text(mem, x+labelW+16, y, l.value, l.col)
			y += lineH
		case lHint:
			y += 4
			pSelectObject.Call(mem, fontSmall)
			col := l.col
			if col == 0 {
				col = cDim
			}
			text(mem, x, y, l.label, col)
			y += hintH
		}
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(winW), uintptr(winH), mem, 0, 0, 0x00CC0020)
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
	pEndPaint.Call(hwnd, ptr(&ps[0]))
}

// ---------- hotkeys ----------

func vkName(vk uint32) string {
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		return string(rune(vk))
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x6F)
	}
	sc, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0)
	var b [32]uint16
	if n, _, _ := pGetKeyNameTextW.Call(sc<<16, ptr(&b[0]), 32); n > 0 {
		return syscall.UTF16ToString(b[:n])
	}
	return fmt.Sprintf("VK%d", vk)
}

func hkName(hk uint32) string {
	var p []string
	f := hk >> 8
	if f&hkfCtrl != 0 {
		p = append(p, "Ctrl")
	}
	if f&hkfAlt != 0 {
		p = append(p, "Alt")
	}
	if f&hkfShift != 0 {
		p = append(p, "Maj")
	}
	return strings.Join(append(p, vkName(hk&0xFF)), "+")
}

// applyHotkeys returns the names of shortcuts Windows refused (already taken).
func applyHotkeys() []string {
	var bad []string
	for i, hk := range []uint32{cfg.HkToggle, cfg.HkMove, cfg.HkQuit} {
		id := uintptr(i + 1)
		pUnregisterHotKey.Call(ctrlWnd, id)
		mods, vk := hkMods(hk)
		if r, _, _ := pRegisterHotKey.Call(ctrlWnd, id, uintptr(mods|0x4000), uintptr(vk)); r == 0 {
			bad = append(bad, hkName(hk))
		}
	}
	return bad
}

func toggleLock() {
	locked = !locked
	idx := -20 // GWL_EXSTYLE
	ex, _, _ := pGetWindowLongPtrW.Call(ovWnd, uintptr(idx))
	if locked {
		ex |= wsExTransp
		var r [4]int32
		pGetWindowRect.Call(ovWnd, ptr(&r))
		cfg.X, cfg.Y = r[0], r[1]
		saveConfig()
	} else {
		ex &^= wsExTransp
	}
	pSetWindowLongPtrW.Call(ovWnd, uintptr(idx), ex)
	update()
}

func toggleVisible() {
	cfg.OverlayOn = !cfg.OverlayOn
	saveConfig()
	showOverlay()
}

func showOverlay() {
	if cfg.OverlayOn {
		pShowWindow.Call(ovWnd, swShowNoAct)
		update()
	} else {
		pShowWindow.Call(ovWnd, swHide)
	}
}

// ---------- tray ----------

var trayIcon uintptr

func loadIcon(size int) uintptr {
	hinst, _, _ := pGetModuleHandleW.Call(0)
	ic, _, _ := pLoadImageW.Call(hinst, 1, 1, uintptr(size), uintptr(size), 0) // group icon #1 from rsrc
	return ic
}

func tray(op uintptr) {
	nid := notifyIconData{HWnd: ctrlWnd, UID: 1, UFlags: 1 | 2 | 4, UCallbackMessage: wmTray, HIcon: trayIcon}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	copy(nid.SzTip[:], syscall.StringToUTF16("Ardent Opti"))
	pShellNotifyIconW.Call(op, ptr(&nid))
}

func trayMenu() {
	m, _, _ := pCreatePopupMenu.Call()
	item := func(id int, s string) { pAppendMenuW.Call(m, 0, uintptr(id), ptr(u16(tr(s)))) }
	vis := "Masquer l'overlay en jeu"
	if !cfg.OverlayOn {
		vis = "Afficher l'overlay en jeu"
	}
	mv := "Déplacer l'overlay"
	if !locked {
		mv = "Verrouiller la position"
	}
	item(1, "Ouvrir Ardent Opti")
	item(2, vis)
	item(3, mv)
	pAppendMenuW.Call(m, 0x800, 0, 0) // separator
	item(4, "Quitter")
	var pt [2]int32
	pGetCursorPos.Call(ptr(&pt))
	pSetForegroundWindow.Call(ctrlWnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, 0x100|0x2, uintptr(pt[0]), uintptr(pt[1]), 0, ctrlWnd, 0)
	pPostMessageW.Call(ctrlWnd, 0, 0, 0)
	pDestroyMenu.Call(m)
	switch cmd {
	case 1:
		openUI()
	case 2:
		toggleVisible()
	case 3:
		toggleLock()
	case 4:
		pDestroyWindow.Call(ctrlWnd)
	}
}

// ---------- window procs ----------

func overlayProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmPaint:
		paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmNcHitTest:
		if !locked {
			return htCaption
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func ctrlProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmTimer:
		update()
		checkAlerts()
		return 0
	case wmOpenUI:
		openUI()
		return 0
	case wmHotkey:
		switch wp {
		case 1:
			toggleVisible()
		case 2:
			toggleLock()
		case 3:
			pDestroyWindow.Call(ctrlWnd)
		}
		return 0
	case wmTray:
		switch lp & 0xFFFF {
		case wmRButtonUp:
			trayMenu()
		case wmLButtonUp:
			openUI()
		}
		return 0
	case wmApplyCfg:
		return applyPending()
	case wmDestroy:
		stopETW()
		tray(2)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func registerClass(name string, proc func(hwnd, msg, wp, lp uintptr) uintptr, bg uintptr) {
	hinst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	wc := struct {
		Size, Style            uint32
		Proc                   uintptr
		ClsExtra, WndExtra     int32
		Inst, Icon, Cursor, Bg uintptr
		Menu, Class            *uint16
		IconSm                 uintptr
	}{Proc: syscall.NewCallback(proc), Inst: hinst, Icon: trayIcon, Cursor: cur, Bg: bg, Class: u16(name), IconSm: trayIcon}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(ptr(&wc))
}

func font(h int, weight int, face string) uintptr {
	f, _, _ := pCreateFontW.Call(neg(h), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(u16(face)))
	return f
}

func hasArg(a string) bool {
	for _, x := range os.Args[1:] {
		if x == a {
			return true
		}
	}
	return false
}

// systemLang returns "fr" when Windows is in French, else "en".
func systemLang() string {
	id, _, _ := kernel32.NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3FF == 0x0C {
		return "fr"
	}
	return "en"
}

func main() {
	runtime.LockOSThread()
	pSetProcessDPIAware.Call()
	r, _, _ := pIsUserAnAdmin.Call()
	isAdmin = r != 0 // manifest requires admin; false only if UAC is off for a standard user
	loadConfig()
	if cfg.Lang == "" {
		cfg.Lang = systemLang()
	}
	setLang(cfg.Lang)

	if hasArg("--uninstall") {
		uninstall()
		return
	}
	if _, _, err := pCreateMutexW.Call(0, 0, ptr(u16(`Local\ArdentOpti`))); err == syscall.ERROR_ALREADY_EXISTS {
		if w, _, _ := pFindWindowW.Call(ptr(u16("ArdentOptiCtrl")), 0); w != 0 {
			pPostMessageW.Call(w, wmOpenUI, 0, 0) // already running: just show the window
		}
		return
	}

	hw = readHW()
	pdhq = newPDH(cGPU, cVRAM, cPerf, cDiskR, cDiskW, cNetRx, cNetTx)
	cpuUsage()
	if isAdmin {
		if err := startETW(); err != nil {
			etwErr = "ETW indispo (" + err.Error() + ")"
		}
	}
	ping.setHost(cfg.PingHost)
	go ping.run()
	go temps.run()
	loadBackup()
	hist.load(filepath.Join(dataDir(), "history.json"))
	benches.load(filepath.Join(dataDir(), "bench.json"))
	if bk.flag("timerres") {
		setTimerRes(true)
	}

	fontMain = font(15, 400, "Consolas")
	fontBold = font(15, 700, "Consolas")
	fontSmall = font(12, 400, "Consolas")
	trayIcon = loadIcon(16)

	registerClass("ArdentOptiOverlay", overlayProc, 0)
	registerClass("ArdentOptiCtrl", ctrlProc, 0)

	ctrlWnd, _, _ = pCreateWindowExW.Call(wsExToolwindow, ptr(u16("ArdentOptiCtrl")), ptr(u16("Ardent Opti")), wsPopup, 0, 0, 0, 0, 0, 0, 0, 0)
	ovWnd, _, _ = pCreateWindowExW.Call(wsExTopmost|wsExLayered|wsExToolwindow|wsExNoActivate|wsExTransp,
		ptr(u16("ArdentOptiOverlay")), ptr(u16("Ardent Opti overlay")), wsPopup,
		uintptr(cfg.X), uintptr(cfg.Y), 300, 200, 0, 0, 0, 0)
	applyOpacity()
	tray(0)
	go refreshStartup()
	go watchGames()
	createMainWindow()
	if bad := applyHotkeys(); len(bad) > 0 {
		hotkeyErr = "Raccourci déjà utilisé par une autre appli : " + strings.Join(bad, ", ")
	}
	update()
	showOverlay()
	pSetTimer.Call(ctrlWnd, 1, 500, 0)
	if !hasArg("--tray") {
		openUI()
	}

	var msg [48]byte
	for {
		if r, _, _ := pGetMessageW.Call(ptr(&msg[0]), 0, 0, 0); r == 0 || r == ^uintptr(0) {
			break
		}
		pTranslateMessage.Call(ptr(&msg[0]))
		pDispatchMessageW.Call(ptr(&msg[0]))
	}
	setTimerRes(false)
}
