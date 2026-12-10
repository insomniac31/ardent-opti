//go:build windows

// Ardent Opti installer: per-user install (no admin), custom UI shown in an Edge app window.
package main

import (
	"ardent/ngui"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed payload/ArdentOpti.exe
var payload []byte

const (
	appName      = "Ardent Opti"
	appVersion   = "0.6.0"
	exeName      = "ArdentOpti.exe"
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ArdentOpti`
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pFindWindowW     = user32.NewProc("FindWindowW")
	pMessageBoxW     = user32.NewProc("MessageBoxW")
	pShellExecuteW   = shell32.NewProc("ShellExecuteW")
	pRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
)

func u16(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

func run(name string, env []string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.CombinedOutput()
	return string(out), err
}

// ---------- registry (HKCU only: no admin needed) ----------

func regSetAll(path string, strs map[string]string, dwords map[string]uint32) error {
	var k syscall.Handle
	if r, _, _ := pRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), ptr(u16(path)), 0, 0, 0, 0xF003F, 0, ptr(&k), 0); r != 0 {
		return fmt.Errorf("registre inaccessible")
	}
	defer syscall.RegCloseKey(k)
	for n, v := range strs {
		u, _ := syscall.UTF16FromString(v)
		pRegSetValueExW.Call(uintptr(k), ptr(u16(n)), 0, 1, ptr(&u[0]), uintptr(len(u)*2))
	}
	for n, v := range dwords {
		pRegSetValueExW.Call(uintptr(k), ptr(u16(n)), 0, 4, ptr(&v), 4)
	}
	return nil
}

func regGetStr(path, name string) string {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	var buf [1024]uint16
	n := uint32(len(buf) * 2)
	var typ uint32
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// ---------- install ----------

type installReq struct {
	Dir       string `json:"dir"`
	Desktop   bool   `json:"desktop"`
	StartMenu bool   `json:"startMenu"`
}

func defaultDir() string {
	if d := regGetStr(uninstallKey, "InstallLocation"); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName)
}

const shortcutPS = `
$ws = New-Object -ComObject WScript.Shell
function Make($dir) {
  $p = Join-Path $dir 'Ardent Opti.lnk'
  $s = $ws.CreateShortcut($p); $s.TargetPath = $env:ARDENT_EXE; $s.WorkingDirectory = $env:ARDENT_DIR
  $s.IconLocation = $env:ARDENT_EXE + ',0'; $s.Description = 'Optimiseur PC'; $s.Save(); $p
}
if ($env:ARDENT_DESK -eq '1') { 'desk=' + (Make ([Environment]::GetFolderPath('Desktop'))) }
if ($env:ARDENT_START -eq '1') { 'start=' + (Make ([Environment]::GetFolderPath('Programs'))) }
`

func install(req installReq) error {
	dir := filepath.Clean(strings.TrimSpace(req.Dir))
	if !filepath.IsAbs(dir) || len(dir) < 4 {
		return fmt.Errorf("Choisis un dossier complet, par exemple %s", defaultDir())
	}
	if w, _, _ := pFindWindowW.Call(ptr(u16("ArdentOptiCtrl")), 0); w != 0 {
		return fmt.Errorf("Ardent Opti est ouvert. Quitte-le (clic droit sur son icône près de l'horloge, puis Quitter) et réessaie.")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("Impossible de créer ce dossier. Choisis un dossier dans ton profil utilisateur.")
	}
	exe := filepath.Join(dir, exeName)
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, payload, 0o755); err != nil {
		return fmt.Errorf("Écriture refusée dans ce dossier. Choisis un dossier dans ton profil utilisateur.")
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("Impossible de remplacer l'ancienne version. Ferme Ardent Opti et réessaie.")
	}
	b := map[bool]string{true: "1", false: "0"}
	out, _ := run("powershell", []string{"ARDENT_EXE=" + exe, "ARDENT_DIR=" + dir, "ARDENT_DESK=" + b[req.Desktop], "ARDENT_START=" + b[req.StartMenu]},
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", shortcutPS)
	shortcuts := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(ln), "="); ok {
			shortcuts[k] = v
		}
	}
	return regSetAll(uninstallKey, map[string]string{
		"DisplayName": appName, "DisplayVersion": appVersion, "Publisher": "Ardent",
		"DisplayIcon": exe + ",0", "InstallLocation": dir, "UninstallString": `"` + exe + `" --uninstall`,
		"InstallDate": time.Now().Format("20060102"), "ShortcutDesktop": shortcuts["desk"], "ShortcutStart": shortcuts["start"],
	}, map[string]uint32{"NoModify": 1, "NoRepair": 1, "EstimatedSize": uint32(len(payload) / 1024)})
}

// ---------- native UI ----------

var (
	ole32           = syscall.NewLazyDLL("ole32.dll")
	pCoInitializeEx = ole32.NewProc("CoInitializeEx")
	pSHBrowse       = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPath      = shell32.NewProc("SHGetPathFromIDListW")
)

type winSetup struct{}

func (winSetup) Install(dir string, desktop, startMenu bool) error {
	return install(installReq{Dir: dir, Desktop: desktop, StartMenu: startMenu})
}

func (winSetup) Browse() string {
	var name [260]uint16
	bi := struct {
		Owner, Root uintptr
		Display     *uint16
		Title       *uint16
		Flags       uint32
		Fn, Param   uintptr
		Image       int32
	}{Owner: ngui.HWND(), Display: &name[0], Title: u16("Choisis le dossier d'installation"), Flags: 0x1 | 0x40}
	pidl, _, _ := pSHBrowse.Call(ptr(&bi))
	if pidl == 0 {
		return ""
	}
	var path [1024]uint16
	pSHGetPath.Call(pidl, ptr(&path[0]))
	p := syscall.UTF16ToString(path[:])
	if p != "" && !strings.HasSuffix(strings.ToLower(p), strings.ToLower(appName)) {
		p = filepath.Join(p, appName)
	}
	return p
}

func (winSetup) Finish(launch bool) {
	if launch {
		exe := filepath.Join(regGetStr(uninstallKey, "InstallLocation"), exeName)
		pShellExecuteW.Call(0, ptr(u16("open")), ptr(u16(exe)), 0, 0, 1) // the app's manifest asks for admin (UAC)
	}
	ngui.Destroy()
}

// silentUpdate is run by the app itself ("--update"): wait for it to quit,
// replace the exe with the same shortcut choices, relaunch it.
func silentUpdate() {
	for i := 0; i < 40; i++ {
		if w, _, _ := pFindWindowW.Call(ptr(u16("ArdentOptiCtrl")), 0); w == 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	installedBefore := regGetStr(uninstallKey, "InstallLocation") != ""
	desk := !installedBefore || regGetStr(uninstallKey, "ShortcutDesktop") != ""
	start := !installedBefore || regGetStr(uninstallKey, "ShortcutStart") != ""
	var err error
	for i := 0; i < 5; i++ { // the old exe can stay locked a moment after exit
		if err = install(installReq{Dir: defaultDir(), Desktop: desk, StartMenu: start}); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		pMessageBoxW.Call(0, ptr(u16("Mise à jour impossible : "+err.Error())), ptr(u16(appName)), 0x10)
		return
	}
	exe := filepath.Join(regGetStr(uninstallKey, "InstallLocation"), exeName)
	pShellExecuteW.Call(0, ptr(u16("open")), ptr(u16(exe)), 0, 0, 1)
}

func main() {
	runtime.LockOSThread()
	for _, a := range os.Args[1:] {
		if a == "--update" {
			silentUpdate()
			return
		}
	}
	pCoInitializeEx.Call(0, 2)
	if id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call(); id&0x3FF != 0x0C {
		setupEN = true
	}
	title := "Installation d'Ardent Opti"
	if setupEN {
		title = "Ardent Opti Setup"
	}
	ui := newSetupUI(winSetup{}, defaultDir(), appVersion, regGetStr(uninstallKey, "DisplayVersion"), len(payload)>>20)
	ngui.Create(ngui.Options{Class: "ArdentOptiSetup", Title: title, W: 860, H: 580, TickMs: 120, QuitOnDestroy: true}, ui)
	ngui.Show()
	ngui.Loop()
}
