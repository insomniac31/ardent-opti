//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ArdentOpti`

var pMessageBoxW = user32.NewProc("MessageBoxW")

func ask(text string, flags uintptr) uintptr {
	r, _, _ := pMessageBoxW.Call(0, ptr(u16(tr(text))), ptr(u16("Ardent Opti")), flags|0x40000) // MB_TOPMOST
	return r
}

func regStrHKCU(name string) string {
	_, d, ok := regGet(hkcu, uninstallKey, name)
	if !ok {
		return ""
	}
	return szDecode(d)
}

func uninstall() {
	const yesNo, iconQ, iconI, idYes = 0x4, 0x20, 0x40, 6
	if ask("Désinstaller Ardent Opti de ce PC ?", yesNo|iconQ) != idYes {
		return
	}
	if w, _, _ := pFindWindowW.Call(ptr(u16("ArdentOptiCtrl")), 0); w != 0 {
		pPostMessageW.Call(w, wmHotkey, 3, 0) // ask the running instance to quit
		time.Sleep(1500 * time.Millisecond)
	}
	loadBackup()
	if len(bk.F) > 0 || len(bk.M) > 0 {
		if ask("Remettre les réglages Windows modifiés par Ardent Opti comme ils étaient avant ?", yesNo|iconQ) == idYes {
			restoreAll()
		}
	}
	setTimerRes(false)
	run("schtasks", "/delete", "/tn", taskName, "/f")
	for _, n := range []string{"ShortcutDesktop", "ShortcutStart"} {
		if p := regStrHKCU(n); strings.HasSuffix(strings.ToLower(p), ".lnk") {
			os.Remove(p)
		}
	}
	installDir := regStrHKCU("InstallLocation")
	pRegDeleteTreeW.Call(uintptr(hkcu), ptr(u16(uninstallKey)))
	os.RemoveAll(dataDir())

	// Only delete the folder the installer created (never wherever a loose exe happens to sit).
	exe, _ := os.Executable()
	if installDir != "" && strings.EqualFold(filepath.Clean(installDir), filepath.Dir(exe)) {
		c := `cmd /c ping -n 3 127.0.0.1 >nul & rmdir /s /q "` + filepath.Clean(installDir) + `"`
		var si syscall.StartupInfo
		var pi syscall.ProcessInformation
		si.Cb = uint32(unsafe.Sizeof(si))
		si.Flags, si.ShowWindow = 1, 0 // STARTF_USESHOWWINDOW, SW_HIDE
		if syscall.CreateProcess(nil, u16(c), nil, nil, false, 0x08000000, nil, nil, &si, &pi) == nil {
			syscall.CloseHandle(pi.Thread)
			syscall.CloseHandle(pi.Process)
		}
	}
	ask("Ardent Opti a été désinstallé.", iconI)
}
