//go:build windows

package main

import (
	"ardent/ngui"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const appVersion = "0.6.0"

var (
	hotkeyErr string // UI thread only; published via shareState

	shareMu sync.Mutex
	shared  uiState

	startupOn atomic.Bool // cached: schtasks is slow to query

	pendingMu     sync.Mutex
	pending       config
	pendingCorner string
	pendingErr    string
)

func toColor(c uintptr) ngui.Color { return ngui.RGB(uint8(c), uint8(c>>8), uint8(c>>16)) }

func dataDir() string { return filepath.Dir(cfgPath) }

func loadBackup() { bk.load(filepath.Join(dataDir(), "backup.json")) }

// shareState publishes a snapshot of overlay/metrics state for the UI and workers.
func shareState(L []line, m metrics) {
	out := make([]uiLine, len(L))
	for i, l := range L {
		out[i] = uiLine{l.kind, l.label, l.value, toColor(l.col)}
	}
	temps.mu.Lock()
	lhm, gd := temps.lhm, temps.gpuDirect
	temps.mu.Unlock()
	shareMu.Lock()
	game, since := gw.current()
	dnsName, _ := bk.get("dns_name")
	shared = uiState{cfg, out, m, locked, isAdmin, etwErr, lhm, gd, hotkeyErr, hw.cpuName, hw.gpuName, hw.gpuNames, startupOn.Load(), appVersion, game, since, dnsName}
	shareMu.Unlock()
}

func state() uiState {
	shareMu.Lock()
	defer shareMu.Unlock()
	return shared
}

func applyOpacity() {
	pSetLayeredWindowAttribs.Call(ovWnd, 0, uintptr(cfg.Opacity*255/100), 2)
}

func place(corner string) {
	var wa [4]int32
	pSystemParametersInfoW.Call(0x30, 0, ptr(&wa), 0) // SPI_GETWORKAREA
	const mg = 20
	x, y := wa[0]+mg, wa[1]+mg
	if strings.HasSuffix(corner, "r") {
		x = wa[2] - winW - mg
	}
	if strings.HasPrefix(corner, "b") {
		y = wa[3] - winH - mg
	}
	cfg.X, cfg.Y = x, y
	pSetWindowPos.Call(ovWnd, hwndTopmost, uintptr(x), uintptr(y), 0, 0, 0x1|swpNoActivate)
}

// applyPending runs on the UI thread (wmApplyCfg). Returns 1 on success.
func applyPending() uintptr {
	pendingMu.Lock()
	n, corner := pending, pendingCorner
	pendingMu.Unlock()
	prev := cfg
	n.X, n.Y = cfg.X, cfg.Y
	cfg = n
	if bad := applyHotkeys(); len(bad) > 0 {
		cfg = prev
		applyHotkeys()
		pendingMu.Lock()
		pendingErr = "Raccourci déjà utilisé par une autre appli : " + strings.Join(bad, ", ")
		pendingMu.Unlock()
		return 0
	}
	hotkeyErr = ""
	if cfg.PingHost != prev.PingHost {
		ping.setHost(cfg.PingHost)
	}
	applyOpacity()
	showOverlay()
	update()
	if corner != "" {
		place(corner)
	}
	saveConfig()
	update()
	return 1
}

// validate checks settings coming from the page (trust boundary).
func validate(c config) string {
	hks := []uint32{c.HkToggle, c.HkMove, c.HkQuit}
	for i, h := range hks {
		if h&0xFF == 0 || h > 0x7FF {
			return "Chaque action doit avoir un raccourci."
		}
		for _, o := range hks[i+1:] {
			if h == o {
				return "Deux actions ont le même raccourci."
			}
		}
	}
	if c.Opacity < 30 || c.Opacity > 100 {
		return "Opacité entre 30 et 100 %."
	}
	if c.AlertCPU < 60 || c.AlertCPU > 105 || c.AlertGPU < 60 || c.AlertGPU > 105 {
		return "Seuils d'alerte entre 60 et 105 °C."
	}
	if h := strings.TrimSpace(c.PingHost); h == "" || len(h) > 253 || strings.ContainsAny(h, " \t\r\n=") {
		return "Cible du ping invalide."
	}
	return ""
}

// ---------- temperature alerts ----------

var lastAlert time.Time

func checkAlerts() {
	if !cfg.TempAlert || time.Since(lastAlert) < 5*time.Minute {
		return
	}
	c, g := temps.get()
	var msg string
	switch {
	case c >= float64(cfg.AlertCPU):
		msg = fmt.Sprintf("Processeur à %.0f °C. Active le profil frais ou vérifie la ventilation.", c)
	case g >= float64(cfg.AlertGPU):
		msg = fmt.Sprintf("Carte graphique à %.0f °C. Limite tes FPS ou vérifie la ventilation.", g)
	default:
		return
	}
	lastAlert = time.Now()
	notify(tr("Surchauffe détectée"), tr(msg), 2) // NIIF_WARNING
}

func notify(title, msg string, icon uint32) {
	nid := notifyIconData{HWnd: ctrlWnd, UID: 1, UFlags: 0x10, DwInfoFlags: icon} // NIF_INFO
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	copy(nid.SzInfoTitle[:], utf16(title))
	copy(nid.SzInfo[:], utf16(msg))
	pShellNotifyIconW.Call(1, ptr(&nid))
}

func utf16(s string) []uint16 {
	u := []uint16{}
	for _, r := range s {
		if r > 0xFFFF {
			r = '?'
		}
		u = append(u, uint16(r))
	}
	return u
}

// ---------- start with Windows (scheduled task, so no UAC prompt at logon) ----------

const taskName = "Ardent Opti"

func refreshStartup() {
	_, err := run("schtasks", "/query", "/tn", taskName)
	startupOn.Store(err == nil)
}

func setStartupTask(on bool) error {
	var err error
	if on {
		exe, _ := os.Executable()
		_, err = run("schtasks", "/create", "/tn", taskName, "/tr", `"`+exe+`" --tray`, "/sc", "onlogon", "/rl", "highest", "/delay", "0000:15", "/f")
	} else {
		_, err = run("schtasks", "/delete", "/tn", taskName, "/f")
	}
	refreshStartup()
	if err != nil {
		return fmt.Errorf("Windows a refusé la tâche planifiée")
	}
	return nil
}

// ---------- facts for recommendations ----------

var (
	pGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	pGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
)

func tweakStates() map[string]bool {
	st := map[string]bool{}
	for _, t := range tweaks {
		st[t.ID] = t.state()
	}
	return st
}

func gatherFacts() sysFacts {
	s := state()
	f := sysFacts{States: tweakStates(), RAMGB: s.M.RAMTotal, RAMUsedPct: float64(s.M.RAMPct),
		CPUTemp: s.M.CPUTemp, GPUTemp: s.M.GPUTemp, CPUName: hw.cpuName, GPUName: hw.gpuName, GPUs: hw.gpuNames,
		VRAMGB: float64(hw.vramTotal) / (1 << 30), StandbyGB: float64(standbyBytes()) / (1 << 30)}
	if cur, best, ok := displayModes(); ok {
		f.CurHz, f.MaxHz = cur.u32(184), best
	}
	var free, total, tfree uint64
	if r, _, _ := pGetDiskFreeSpaceExW.Call(ptr(u16(os.Getenv("SystemDrive")+`\`)), ptr(&free), ptr(&total), ptr(&tfree)); r != 0 {
		f.DiskFreeGB, f.DiskGB = float64(free)/(1<<30), float64(total)/(1<<30)
	}
	var ps [12]byte
	if r, _, _ := pGetSystemPowerStatus.Call(ptr(&ps[0])); r != 0 {
		f.OnBattery = ps[0] == 0 && ps[1] != 128 // AC offline and a battery exists
	}
	if d := gpuDriver(); !d.Date.IsZero() {
		f.DriverDays = int(time.Since(d.Date).Hours() / 24)
	}
	for _, it := range startupItems() {
		if it.Enabled {
			f.StartupOn++
		}
	}
	return f
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
