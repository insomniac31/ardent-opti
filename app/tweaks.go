//go:build windows

package main

import (
	"bytes"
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

var (
	powrprof = syscall.NewLazyDLL("powrprof.dll")
	dnsapi   = syscall.NewLazyDLL("dnsapi.dll")

	pRegCreateKeyExW         = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW          = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW         = advapi32.NewProc("RegDeleteValueW")
	pRegEnumValueW           = advapi32.NewProc("RegEnumValueW")
	pRegDeleteTreeW          = advapi32.NewProc("RegDeleteTreeW")
	pOpenProcessToken        = advapi32.NewProc("OpenProcessToken")
	pLookupPrivilegeValueW   = advapi32.NewProc("LookupPrivilegeValueW")
	pAdjustTokenPrivileges   = advapi32.NewProc("AdjustTokenPrivileges")
	pGetCurrentProcess       = kernel32.NewProc("GetCurrentProcess")
	pLocalFree               = kernel32.NewProc("LocalFree")
	pPowerGetActiveScheme    = powrprof.NewProc("PowerGetActiveScheme")
	pPowerSetActiveScheme    = powrprof.NewProc("PowerSetActiveScheme")
	pPowerReadACValueIndex   = powrprof.NewProc("PowerReadACValueIndex")
	pPowerWriteACValueIndex  = powrprof.NewProc("PowerWriteACValueIndex")
	pPowerWriteDCValueIndex  = powrprof.NewProc("PowerWriteDCValueIndex")
	pSystemParametersInfoW2  = user32.NewProc("SystemParametersInfoW")
	pNtSetSystemInformation  = ntdll.NewProc("NtSetSystemInformation")
	pNtSetTimerResolution    = ntdll.NewProc("NtSetTimerResolution")
	pDnsFlushResolverCache   = dnsapi.NewProc("DnsFlushResolverCache")
	pSHEmptyRecycleBinW      = shell32.NewProc("SHEmptyRecycleBinW")
	pSHQueryRecycleBinW      = shell32.NewProc("SHQueryRecycleBinW")
	pChangeDisplaySettingsEx = user32.NewProc("ChangeDisplaySettingsExW")
)

const (
	hkcu      = syscall.HKEY_CURRENT_USER
	hklm      = syscall.HKEY_LOCAL_MACHINE
	regSZ     = 1
	regBinary = 3
	regDWORD  = 4
)

// ---------- registry ----------

func regGet(root syscall.Handle, path, name string) (kind uint32, data []byte, ok bool) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return
	}
	defer syscall.RegCloseKey(k)
	var n uint32
	if syscall.RegQueryValueEx(k, u16(name), nil, &kind, nil, &n) != nil {
		return
	}
	data = make([]byte, n+2)
	if n > 0 && syscall.RegQueryValueEx(k, u16(name), nil, &kind, &data[0], &n) != nil {
		return
	}
	return kind, data[:n], true
}

func regSet(root syscall.Handle, path, name string, kind uint32, data []byte) error {
	var k syscall.Handle
	if r, _, _ := pRegCreateKeyExW.Call(uintptr(root), ptr(u16(path)), 0, 0, 0, 0xF003F, 0, ptr(&k), 0); r != 0 {
		return fmt.Errorf("accès refusé à %s", path)
	}
	defer syscall.RegCloseKey(k)
	var p uintptr
	if len(data) > 0 {
		p = ptr(&data[0])
	}
	if r, _, _ := pRegSetValueExW.Call(uintptr(k), ptr(u16(name)), 0, uintptr(kind), p, uintptr(len(data))); r != 0 {
		return fmt.Errorf("écriture refusée %s\\%s", path, name)
	}
	return nil
}

func regDel(root syscall.Handle, path, name string) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, 0xF003F, &k) != nil {
		return
	}
	defer syscall.RegCloseKey(k)
	pRegDeleteValueW.Call(uintptr(k), ptr(u16(name)))
}

func regSubkeys(root syscall.Handle, path string) []string {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []string
	for i := uint32(0); ; i++ {
		var buf [256]uint16
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(k, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
}

type regValue struct {
	Name string
	Kind uint32
	Data []byte
}

func regValues(root syscall.Handle, path string) []regValue {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []regValue
	name := make([]uint16, 16384)
	data := make([]byte, 64<<10)
	for i := uint32(0); ; i++ {
		nn, dn, kind := uint32(len(name)), uint32(len(data)), uint32(0)
		if r, _, _ := pRegEnumValueW.Call(uintptr(k), uintptr(i), ptr(&name[0]), ptr(&nn), 0, ptr(&kind), ptr(&data[0]), ptr(&dn)); r != 0 {
			return out
		}
		out = append(out, regValue{syscall.UTF16ToString(name[:nn]), kind, append([]byte(nil), data[:dn]...)})
	}
}

func dw(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }

func sz(s string) []byte {
	u, _ := syscall.UTF16FromString(s)
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)
}

func szDecode(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
}

func sameValue(kind uint32, a, b []byte) bool {
	if kind == regSZ {
		return szDecode(a) == szDecode(b)
	}
	return bytes.Equal(a, b)
}

// ---------- tweak model ----------

type rv struct {
	root       syscall.Handle
	path, name string
	kind       uint32
	on, def    []byte // def nil = Windows default is "value absent"
}

type tweak struct {
	ID, Cat, Title, Desc, Gain, Warn string
	Reboot                           bool
	vals                             func() []rv
	isOn                             func() bool
	on, off                          func() error
}

func rvKey(v rv) string { return fmt.Sprintf("%d|%s|%s", v.root, v.path, v.name) }

func (t *tweak) state() bool {
	if t.isOn != nil {
		return t.isOn()
	}
	vs := t.vals()
	if len(vs) == 0 {
		return false
	}
	for _, v := range vs {
		k, d, ok := regGet(v.root, v.path, v.name)
		if !ok || k != v.kind || !sameValue(k, d, v.on) {
			return false
		}
	}
	return true
}

func (t *tweak) set(on bool) error {
	var err error
	switch {
	case on && t.on != nil:
		err = t.on()
	case !on && t.off != nil:
		err = t.off()
	case on:
		for _, v := range t.vals() {
			k, d, ok := regGet(v.root, v.path, v.name)
			bk.keep(rvKey(v), bkEntry{ok, k, d})
			if e := regSet(v.root, v.path, v.name, v.kind, v.on); e != nil {
				err = e
			}
		}
	default:
		for _, v := range t.vals() {
			if e, ok := bk.take(rvKey(v)); ok {
				if e.Exists {
					regSet(v.root, v.path, v.name, e.Kind, e.Data)
				} else {
					regDel(v.root, v.path, v.name)
				}
			} else if v.def == nil {
				regDel(v.root, v.path, v.name)
			} else {
				regSet(v.root, v.path, v.name, v.kind, v.def)
			}
		}
	}
	if err == nil {
		bk.set("applied|"+t.ID, map[bool]string{true: "1"}[on])
	}
	return err
}

func fixed(vs ...rv) func() []rv { return func() []rv { return vs } }

// ---------- power ----------

var (
	guidHighPerf = guid{0x8c5e7fda, 0xe8bf, 0x4a96, [8]byte{0x9a, 0x85, 0xa6, 0xe2, 0x3a, 0x8c, 0x63, 0x5c}}
	guidBalanced = guid{0x381b4222, 0xf694, 0x41f0, [8]byte{0x96, 0x85, 0xff, 0x5b, 0xb2, 0x60, 0xdf, 0x2e}}
	guidSubProc  = guid{0x54533251, 0x82be, 0x4824, [8]byte{0x96, 0xc1, 0x47, 0xb6, 0x0b, 0x74, 0x0d, 0x00}}
	guidMaxState = guid{0xbc5038f7, 0x23e0, 0x4960, [8]byte{0x96, 0xda, 0x33, 0xab, 0xaf, 0x59, 0x35, 0xec}}
)

func activeScheme() (guid, bool) {
	var p *guid
	if r, _, _ := pPowerGetActiveScheme.Call(0, ptr(&p)); r != 0 || p == nil {
		return guid{}, false
	}
	g := *p
	pLocalFree.Call(uintptr(unsafe.Pointer(p)))
	return g, true
}

func setScheme(g guid) error {
	if r, _, _ := pPowerSetActiveScheme.Call(0, ptr(&g)); r != 0 {
		return fmt.Errorf("plan d'alimentation indisponible")
	}
	return nil
}

func maxCPUState() uint32 {
	g, ok := activeScheme()
	if !ok {
		return 100
	}
	var v uint32 = 100
	pPowerReadACValueIndex.Call(0, ptr(&g), ptr(&guidSubProc), ptr(&guidMaxState), ptr(&v))
	return v
}

func setMaxCPUState(v uint32) error {
	g, ok := activeScheme()
	if !ok {
		return fmt.Errorf("plan d'alimentation introuvable")
	}
	pPowerWriteACValueIndex.Call(0, ptr(&g), ptr(&guidSubProc), ptr(&guidMaxState), uintptr(v))
	pPowerWriteDCValueIndex.Call(0, ptr(&g), ptr(&guidSubProc), ptr(&guidMaxState), uintptr(v))
	return setScheme(g) // re-apply so the change takes effect now
}

// ---------- helpers ----------

func run(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.CombinedOutput()
	return string(out), err
}

func psCmd(script string) *exec.Cmd {
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func svc(name string, def uint32) rv {
	return rv{hklm, `SYSTEM\CurrentControlSet\Services\` + name, "Start", regDWORD, dw(4), dw(def)}
}

func setTimerRes(on bool) {
	var cur uint32
	pNtSetTimerResolution.Call(5000, map[bool]uintptr{true: 1, false: 0}[on], ptr(&cur))
}

func spiGet(action uintptr, p unsafe.Pointer) { pSystemParametersInfoW2.Call(action, 0, uintptr(p), 0) }

const spifSave = 3 // SPIF_UPDATEINIFILE | SPIF_SENDCHANGE

const (
	cdm     = `Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager`
	mmcss   = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile`
	tcpIfs  = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces`
	gameCfg = `System\GameConfigStore`
)

// ---------- the catalogue ----------

var tweaks = []*tweak{
	{
		ID: "power", Cat: "fps", Title: "Plan d'alimentation Performances élevées",
		Desc: "Le processeur reste à sa fréquence maximale au lieu de ralentir pour économiser.",
		Gain: "FPS plus stables", Warn: "Consomme et chauffe un peu plus.",
		isOn: func() bool { g, _ := activeScheme(); return g == guidHighPerf },
		on: func() error {
			if g, ok := activeScheme(); ok && g != guidHighPerf {
				if _, had := bk.get("power_prev"); !had {
					bk.set("power_prev", g.String())
				}
			}
			if setScheme(guidHighPerf) != nil {
				run("powercfg", "-duplicatescheme", guidHighPerf.String(), guidHighPerf.String())
				return setScheme(guidHighPerf)
			}
			return nil
		},
		off: func() error {
			prev := guidBalanced
			if s, ok := bk.get("power_prev"); ok {
				if g, ok := parseGUID(s); ok && g != guidHighPerf {
					prev = g
				}
			}
			bk.set("power_prev", "")
			return setScheme(prev)
		},
	},
	{
		ID: "gamemode", Cat: "fps", Title: "Mode Jeu Windows",
		Desc: "Windows donne la priorité au jeu et suspend certaines tâches de fond pendant que tu joues.",
		Gain: "FPS",
		vals: fixed(
			rv{hkcu, `Software\Microsoft\GameBar`, "AutoGameModeEnabled", regDWORD, dw(1), nil},
			rv{hkcu, `Software\Microsoft\GameBar`, "AllowAutoGameMode", regDWORD, dw(1), nil},
		),
	},
	{
		ID: "hags", Cat: "fps", Title: "Planification GPU accélérée (HAGS)",
		Desc: "La carte graphique gère elle-même sa mémoire vidéo, ce qui réduit la latence d'affichage.",
		Gain: "FPS + latence", Reboot: true, Warn: "Nécessite une carte récente (GTX 1000 / RX 5000 ou plus).",
		vals: fixed(rv{hklm, `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode", regDWORD, dw(2), dw(1)}),
	},
	{
		ID: "gamedvr", Cat: "fps", Title: "Désactiver l'enregistrement Xbox en arrière-plan",
		Desc: "Coupe la capture vidéo permanente de la Xbox Game Bar, qui utilise le GPU même quand tu n'enregistres pas.",
		Gain: "FPS",
		vals: fixed(
			rv{hkcu, gameCfg, "GameDVR_Enabled", regDWORD, dw(0), dw(1)},
			rv{hkcu, `Software\Microsoft\Windows\CurrentVersion\GameDVR`, "AppCaptureEnabled", regDWORD, dw(0), nil},
		),
	},
	{
		ID: "mmcss", Cat: "fps", Title: "Priorité CPU et GPU aux jeux",
		Desc: "Le planificateur multimédia de Windows réserve plus de temps processeur et GPU aux jeux.",
		Gain: "FPS + fluidité",
		vals: fixed(
			rv{hklm, mmcss + `\Tasks\Games`, "GPU Priority", regDWORD, dw(8), dw(8)},
			rv{hklm, mmcss + `\Tasks\Games`, "Priority", regDWORD, dw(6), dw(2)},
			rv{hklm, mmcss + `\Tasks\Games`, "Scheduling Category", regSZ, sz("High"), sz("Medium")},
			rv{hklm, mmcss + `\Tasks\Games`, "SFIO Priority", regSZ, sz("High"), sz("Normal")},
			rv{hklm, mmcss, "SystemResponsiveness", regDWORD, dw(10), dw(20)},
		),
	},
	{
		ID: "throttle", Cat: "fps", Title: "Désactiver le bridage des applis (Power Throttling)",
		Desc: "Empêche Windows de ralentir les programmes qu'il juge en arrière-plan. Utile surtout sur PC portable.",
		Gain: "FPS sur portable",
		vals: fixed(rv{hklm, `SYSTEM\CurrentControlSet\Control\Power\PowerThrottling`, "PowerThrottlingOff", regDWORD, dw(1), nil}),
	},
	{
		ID: "transparency", Cat: "fps", Title: "Désactiver la transparence Windows",
		Desc: "Supprime les effets de flou et de transparence de la barre des tâches et des menus.",
		Gain: "Léger gain GPU",
		vals: fixed(rv{hkcu, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "EnableTransparency", regDWORD, dw(0), dw(1)}),
	},
	{
		ID: "animations", Cat: "fps", Title: "Désactiver les animations Windows",
		Desc: "Les fenêtres s'ouvrent et se réduisent instantanément.",
		Gain: "Réactivité",
		isOn: func() bool {
			var v int32 = 1
			spiGet(0x1042, unsafe.Pointer(&v)) // SPI_GETCLIENTAREAANIMATION
			return v == 0
		},
		on:  func() error { return setAnimations(false) },
		off: func() error { return setAnimations(true) },
	},
	{
		ID: "mouseaccel", Cat: "lag", Title: "Désactiver l'accélération de la souris",
		Desc: "La visée suit exactement ton mouvement de main, sans accélération (« Améliorer la précision du pointeur »).",
		Gain: "Visée précise",
		isOn: func() bool {
			var m [3]int32
			spiGet(0x3, unsafe.Pointer(&m)) // SPI_GETMOUSE
			return m[2] == 0
		},
		on:  func() error { return setMouse([3]int32{0, 0, 0}) },
		off: func() error { return setMouse([3]int32{6, 10, 1}) },
	},
	{
		ID: "timer", Cat: "lag", Title: "Timer haute précision (0,5 ms)",
		Desc: "Windows réveille les jeux plus souvent, ce qui réduit l'input lag et les micro-saccades. Actif tant qu'Ardent Opti tourne.",
		Gain: "Input lag",
		Warn: "Consomme un peu plus de batterie sur portable.",
		isOn: func() bool { return bk.flag("timerres") },
		on: func() error {
			regSet(hklm, `SYSTEM\CurrentControlSet\Control\Session Manager\kernel`, "GlobalTimerResolutionRequests", regDWORD, dw(1))
			bk.set("timerres", "1")
			setTimerRes(true)
			return nil
		},
		off: func() error {
			regDel(hklm, `SYSTEM\CurrentControlSet\Control\Session Manager\kernel`, "GlobalTimerResolutionRequests")
			bk.set("timerres", "")
			setTimerRes(false)
			return nil
		},
	},
	{
		ID: "netthrottle", Cat: "lag", Title: "Désactiver la limitation réseau multimédia",
		Desc: "Windows bride le réseau quand un son ou une vidéo joue. Ce réglage retire cette limite.",
		Gain: "Ping plus stable",
		vals: fixed(rv{hklm, mmcss, "NetworkThrottlingIndex", regDWORD, dw(0xFFFFFFFF), dw(10)}),
	},
	{
		ID: "nagle", Cat: "lag", Title: "Désactiver l'algorithme de Nagle",
		Desc: "Les petits paquets réseau partent immédiatement au lieu d'être regroupés. Aide surtout les jeux en TCP.",
		Gain: "Latence réseau",
		vals: func() []rv {
			var out []rv
			for _, k := range regSubkeys(hklm, tcpIfs) {
				p := tcpIfs + `\` + k
				out = append(out, rv{hklm, p, "TcpAckFrequency", regDWORD, dw(1), nil}, rv{hklm, p, "TCPNoDelay", regDWORD, dw(1), nil})
			}
			return out
		},
	},
	{
		ID: "p2p", Cat: "lag", Title: "Bloquer le partage des mises à jour (P2P)",
		Desc: "Windows n'envoie plus de mises à jour à d'autres PC via ta connexion. Libère ton upload.",
		Gain: "Moins de lag réseau",
		vals: fixed(rv{hklm, `SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization`, "DODownloadMode", regDWORD, dw(0), nil}),
	},
	{
		ID: "bgapps", Cat: "lag", Title: "Bloquer les applis Windows en arrière-plan",
		Desc: "Les applis du Microsoft Store ne tournent plus en fond quand elles sont fermées.",
		Gain: "RAM + CPU libérés",
		vals: fixed(
			rv{hkcu, `Software\Microsoft\Windows\CurrentVersion\BackgroundAccessApplications`, "GlobalUserDisabled", regDWORD, dw(1), nil},
			rv{hkcu, `Software\Microsoft\Windows\CurrentVersion\Search`, "BackgroundAppGlobalToggle", regDWORD, dw(0), nil},
		),
	},
	{
		ID: "telemetry", Cat: "svc", Title: "Couper la télémétrie Windows",
		Desc: "Arrête l'envoi de données d'utilisation à Microsoft et l'identifiant publicitaire. Libère un peu de CPU et de réseau.",
		Gain: "Confidentialité", Reboot: true,
		vals: fixed(
			svc("DiagTrack", 2), svc("dmwappushservice", 3),
			rv{hklm, `SOFTWARE\Policies\Microsoft\Windows\DataCollection`, "AllowTelemetry", regDWORD, dw(0), nil},
			rv{hkcu, `Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo`, "Enabled", regDWORD, dw(0), nil},
		),
	},
	{
		ID: "services", Cat: "svc", Title: "Désactiver les services inutiles",
		Desc: "Cartes hors ligne, fax, mode démo des magasins, rapports d'erreurs et registre à distance : inutiles pour jouer.",
		Gain: "RAM + démarrage", Reboot: true, Warn: "Les rapports d'erreurs Windows ne seront plus envoyés.",
		vals: fixed(svc("MapsBroker", 2), svc("Fax", 3), svc("RetailDemo", 3), svc("WerSvc", 3), svc("RemoteRegistry", 4)),
	},
	{
		ID: "ads", Cat: "svc", Title: "Bloquer les suggestions et pubs Windows",
		Desc: "Plus d'applis installées en douce, de suggestions dans le menu Démarrer ni de « conseils » publicitaires.",
		Gain: "Moins d'applis cachées",
		vals: fixed(
			rv{hkcu, cdm, "SilentInstalledAppsEnabled", regDWORD, dw(0), dw(1)},
			rv{hkcu, cdm, "SystemPaneSuggestionsEnabled", regDWORD, dw(0), dw(1)},
			rv{hkcu, cdm, "SubscribedContent-338388Enabled", regDWORD, dw(0), dw(1)},
			rv{hkcu, cdm, "SubscribedContent-338389Enabled", regDWORD, dw(0), dw(1)},
			rv{hkcu, cdm, "SoftLandingEnabled", regDWORD, dw(0), dw(1)},
		),
	},
	{
		ID: "cool", Cat: "temp", Title: "Profil frais : désactiver le boost CPU",
		Desc: "Limite le processeur à sa fréquence de base. Les températures baissent fortement (souvent 10 à 20 °C).",
		Gain: "-10 à -20 °C CPU", Warn: "Perte de performances CPU (environ 10 à 25 %).",
		isOn: func() bool { return maxCPUState() < 100 },
		on:   func() error { return setMaxCPUState(99) },
		off:  func() error { return setMaxCPUState(100) },
	},
}

func tweakByID(id string) *tweak {
	for _, t := range tweaks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func setAnimations(on bool) error {
	v := map[bool]uintptr{true: 1, false: 0}[on]
	pSystemParametersInfoW2.Call(0x1043, 0, v, spifSave) // SPI_SETCLIENTAREAANIMATION
	ai := [2]int32{8, int32(v)}                          // ANIMATIONINFO
	pSystemParametersInfoW2.Call(0x49, 8, ptr(&ai), spifSave)
	return nil
}

func setMouse(m [3]int32) error {
	if r, _, _ := pSystemParametersInfoW2.Call(0x4, 0, ptr(&m), spifSave); r == 0 {
		return errors.New("réglage souris refusé")
	}
	return nil
}

// ---------- profiles ----------

var profiles = map[string]struct{ on, off []string }{
	"performance": {
		on:  []string{"power", "gamemode", "hags", "gamedvr", "mmcss", "throttle", "timer", "netthrottle", "nagle", "p2p", "bgapps"},
		off: []string{"cool"},
	},
	"equilibre": {
		on:  []string{"gamemode", "gamedvr"},
		off: []string{"power", "cool", "timer", "throttle"},
	},
	"frais": {
		on:  []string{"cool", "gamemode", "gamedvr", "bgapps"},
		off: []string{"power", "timer", "throttle"},
	},
}

func currentProfile(states map[string]bool) string {
	for _, name := range []string{"performance", "frais", "equilibre"} {
		p := profiles[name]
		ok := true
		for _, id := range p.on {
			ok = ok && states[id]
		}
		for _, id := range p.off {
			ok = ok && !states[id]
		}
		if ok {
			return name
		}
	}
	return "perso"
}

// applyProfile returns human-readable errors (empty = all good) and whether a reboot is needed.
func applyProfile(name string) (errs []string, reboot bool) {
	p, ok := profiles[name]
	if !ok {
		return []string{"profil inconnu"}, false
	}
	ensureRestorePoint()
	apply := func(ids []string, on bool) {
		for _, id := range ids {
			t := tweakByID(id)
			if t.state() == on {
				continue
			}
			if err := t.set(on); err != nil {
				errs = append(errs, t.Title+" : "+err.Error())
			} else if t.Reboot {
				reboot = true
			}
		}
	}
	apply(p.on, true)
	apply(p.off, false)
	return
}

func restoreAll() []string {
	var errs []string
	for _, t := range tweaks {
		if bk.flag("applied|" + t.ID) {
			if err := t.set(false); err != nil {
				errs = append(errs, t.Title+" : "+err.Error())
			}
		}
	}
	return errs
}

// ---------- restore point ----------

func ensureRestorePoint() string {
	if bk.flag("restorepoint") {
		return ""
	}
	msg := createRestorePoint()
	if msg == "" {
		bk.set("restorepoint", time.Now().Format(time.RFC3339))
	}
	return msg
}

func createRestorePoint() string {
	const k = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore`
	regSet(hklm, k, "SystemRestorePointCreationFrequency", regDWORD, dw(0)) // lift Windows' 1-per-24h limit
	defer regDel(hklm, k, "SystemRestorePointCreationFrequency")
	out, err := run("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Checkpoint-Computer -Description 'Ardent Opti' -RestorePointType MODIFY_SETTINGS -ErrorAction Stop`)
	if err != nil {
		if strings.Contains(strings.ToLower(out), "disabled") || strings.Contains(out, "désactiv") {
			return "La protection du système est désactivée sur C:. Les réglages restent annulables depuis Ardent Opti."
		}
		return "Point de restauration impossible. Les réglages restent annulables depuis Ardent Opti."
	}
	return ""
}

// ---------- one-shot actions ----------

func standbyBytes() uint64 {
	var info [22]uintptr // SYSTEM_MEMORY_LIST_INFORMATION
	if r, _, _ := pNtQuerySystemInformation.Call(80, ptr(&info), unsafe.Sizeof(info), 0); r != 0 {
		return 0
	}
	var pages uint64
	for _, v := range info[5:13] { // PageCountByPriority[8] = standby list
		pages += uint64(v)
	}
	return pages * 4096
}

func enablePrivilege(name string) {
	var tok syscall.Handle
	proc, _, _ := pGetCurrentProcess.Call()
	if r, _, _ := pOpenProcessToken.Call(proc, 0x28, ptr(&tok)); r == 0 {
		return
	}
	defer syscall.CloseHandle(tok)
	tp := struct {
		Count      uint32
		Low        uint32
		High       int32
		Attributes uint32
	}{Count: 1, Attributes: 2}
	pLookupPrivilegeValueW.Call(0, ptr(u16(name)), ptr(&tp.Low))
	pAdjustTokenPrivileges.Call(uintptr(tok), 0, ptr(&tp), 0, 0, 0)
}

func purgeStandby() (string, error) {
	before := standbyBytes()
	enablePrivilege("SeProfileSingleProcessPrivilege")
	cmd := int32(4) // MemoryPurgeStandbyList
	if r, _, _ := pNtSetSystemInformation.Call(80, ptr(&cmd), 4); r != 0 {
		return "", fmt.Errorf("Windows a refusé (code %#x)", r)
	}
	freed := int64(before) - int64(standbyBytes())
	return fmt.Sprintf("%.1f Go de mémoire en attente libérés", float64(max(freed, 0))/(1<<30)), nil
}

func flushDNS() (string, error) {
	if r, _, _ := pDnsFlushResolverCache.Call(); r == 0 {
		return "", errors.New("échec du vidage DNS")
	}
	return "Cache DNS vidé", nil
}

func dirSize(p string) (n int64) {
	filepath.Walk(p, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			n += fi.Size()
		}
		return nil
	})
	return
}

// cleanDirs deletes the contents of dirs (entries older than minAge). dry=true only measures.
func cleanDirs(dirs []string, minAge time.Duration, dry bool) int64 {
	var total int64
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(d, e.Name())
			fi, err := e.Info()
			if err != nil || time.Since(fi.ModTime()) < minAge {
				continue
			}
			size := dirSize(p)
			if dry {
				total += size
				continue
			}
			os.RemoveAll(p) // locked files are skipped by Windows
			if _, err := os.Lstat(p); err != nil {
				total += size
			} else {
				total += size - dirSize(p)
			}
		}
	}
	return total
}

func tempDirs() []string {
	return []string{os.Getenv("TEMP"), filepath.Join(os.Getenv("SystemRoot"), "Temp")}
}

func shaderDirs() []string {
	l := os.Getenv("LOCALAPPDATA")
	var out []string
	for _, d := range []string{`D3DSCache`, `AMD\DxCache`, `AMD\DxcCache`, `AMD\VkCache`, `NVIDIA\DXCache`, `NVIDIA\GLCache`, `NVIDIA Corporation\NV_Cache`} {
		out = append(out, filepath.Join(l, d))
	}
	return out
}

func recycleSize() int64 {
	info := struct {
		Size       uint32
		_          uint32
		Bytes, Num int64
	}{Size: 24}
	pSHQueryRecycleBinW.Call(0, ptr(&info))
	return info.Bytes
}

func gbs(n int64) string {
	if n < 1<<30 {
		return fmt.Sprintf("%.0f Mo", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f Go", float64(n)/(1<<30))
}

func runAction(name string) (string, error) {
	switch name {
	case "purge":
		return purgeStandby()
	case "dns":
		return flushDNS()
	case "temp":
		return gbs(cleanDirs(tempDirs(), 24*time.Hour, false)) + " de fichiers temporaires supprimés", nil
	case "shaders":
		return gbs(cleanDirs(shaderDirs(), 0, false)) + " de cache shaders supprimés (ils se recréent au prochain lancement des jeux)", nil
	case "recycle":
		n := recycleSize()
		pSHEmptyRecycleBinW.Call(0, 0, 7)
		return gbs(n) + " libérés dans la corbeille", nil
	case "restorepoint":
		if msg := createRestorePoint(); msg != "" {
			return "", errors.New(msg)
		}
		bk.set("restorepoint", time.Now().Format(time.RFC3339))
		return "Point de restauration créé", nil
	case "refresh":
		hz, err := setMaxRefresh()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Écran réglé sur %d Hz", hz), nil
	case "driver":
		openURL(driverURL(gpuDriver()))
		return tr("Page de téléchargement du pilote ouverte"), nil
	case "chipset":
		openURL(amdChipsetURL)
		return tr("Page des pilotes AMD ouverte"), nil
	case "dnsrestore":
		return restoreDNS()
	case "restoreall":
		restoreDNS()
		if errs := restoreAll(); len(errs) > 0 {
			return "", errors.New(strings.Join(errs, " · "))
		}
		return "Tous les réglages Windows d'origine sont rétablis", nil
	}
	return "", errors.New("action inconnue")
}

func cleanScan() map[string]int64 {
	return map[string]int64{
		"temp":    cleanDirs(tempDirs(), 24*time.Hour, true),
		"shaders": cleanDirs(shaderDirs(), 0, true),
		"recycle": recycleSize(),
	}
}

// ---------- display refresh rate ----------

type devmode [220]byte

func (d *devmode) u32(off int) uint32 { return *(*uint32)(unsafe.Pointer(&d[off])) }

func displayModes() (cur devmode, best uint32, ok bool) {
	*(*uint16)(unsafe.Pointer(&cur[68])) = 220
	if r, _, _ := pEnumDisplaySettingsW.Call(0, 0xFFFFFFFF, ptr(&cur[0])); r == 0 {
		return cur, 0, false
	}
	w, h := cur.u32(172), cur.u32(176)
	for i := uintptr(0); ; i++ {
		var m devmode
		*(*uint16)(unsafe.Pointer(&m[68])) = 220
		if r, _, _ := pEnumDisplaySettingsW.Call(0, i, ptr(&m[0])); r == 0 {
			break
		}
		if m.u32(172) == w && m.u32(176) == h && m.u32(168) == 32 {
			best = max(best, m.u32(184))
		}
	}
	return cur, best, true
}

func setMaxRefresh() (uint32, error) {
	cur, best, ok := displayModes()
	if !ok || best <= cur.u32(184) {
		return 0, errors.New("l'écran est déjà à sa fréquence maximale")
	}
	*(*uint32)(unsafe.Pointer(&cur[184])) = best
	*(*uint32)(unsafe.Pointer(&cur[72])) = 0x400000 // DM_DISPLAYFREQUENCY
	if r, _, _ := pChangeDisplaySettingsEx.Call(0, ptr(&cur[0]), 0, 1, 0); r != 0 {
		return 0, fmt.Errorf("Windows a refusé %d Hz", best)
	}
	return best, nil
}

// ---------- startup apps ----------

const approved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

type startSource struct {
	id       string
	root     syscall.Handle
	path     string
	approval string
}

var startSources = []startSource{
	{"hkcu", hkcu, `Software\Microsoft\Windows\CurrentVersion\Run`, approved + "Run"},
	{"hklm", hklm, `Software\Microsoft\Windows\CurrentVersion\Run`, approved + "Run"},
	{"hklm32", hklm, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, approved + "Run32"},
	{"folder", hkcu, "", approved + "StartupFolder"},
}

func startupFolder() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`)
}

func startupItems() []startItem {
	var out []startItem
	for _, s := range startSources {
		var names, cmds []string
		if s.id == "folder" {
			entries, _ := os.ReadDir(startupFolder())
			for _, e := range entries {
				if !e.IsDir() && !strings.EqualFold(e.Name(), "desktop.ini") {
					names, cmds = append(names, e.Name()), append(cmds, filepath.Join(startupFolder(), e.Name()))
				}
			}
		} else {
			for _, v := range regValues(s.root, s.path) {
				if v.Name != "" && (v.Kind == regSZ || v.Kind == 2) {
					names, cmds = append(names, v.Name), append(cmds, szDecode(v.Data))
				}
			}
		}
		for i, n := range names {
			_, d, ok := regGet(s.root, s.approval, n)
			out = append(out, startItem{s.id, n, cmds[i], !ok || len(d) == 0 || d[0]&1 == 0})
		}
	}
	return out
}

func setStartup(src, name string, enabled bool) error {
	for _, s := range startSources {
		if s.id != src {
			continue
		}
		data := make([]byte, 12)
		data[0] = 2
		if !enabled {
			data[0] = 3
			ft := nowFT()
			*(*int64)(unsafe.Pointer(&data[4])) = ft
		}
		return regSet(s.root, s.approval, name, regBinary, data)
	}
	return errors.New("source inconnue")
}
