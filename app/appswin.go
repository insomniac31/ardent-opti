//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// appSrc is where an app came from; uninstalls only ever use what the last scan found.
type appSrc struct {
	root             syscall.Handle
	key              string
	uninstall, quiet string
	appx             string
	verdict          int
	name             string
}

var (
	appsMu   sync.Mutex
	appsSeen = map[string]appSrc{}
)

const appsUninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

func regText(root syscall.Handle, path, name string) string {
	if _, d, ok := regGet(root, path, name); ok {
		return strings.TrimSpace(szDecode(d))
	}
	return ""
}

func regNum(root syscall.Handle, path, name string) uint32 {
	if _, d, ok := regGet(root, path, name); ok && len(d) >= 4 {
		return binary.LittleEndian.Uint32(d)
	}
	return 0
}

func listInstalledApps() []appEntry {
	var out []appEntry
	src := map[string]appSrc{}
	locs := map[string]string{} // ID -> install folder, for apps with no size in the registry
	seen := map[string]bool{}
	hives := []struct {
		root syscall.Handle
		tag  string
		path string
	}{
		{hklm, "HKLM", appsUninstallKey},
		{hklm, "HKLM", `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{hkcu, "HKCU", appsUninstallKey},
	}
	for _, h := range hives {
		for _, sub := range regSubkeys(h.root, h.path) {
			k := h.path + `\` + sub
			name := regText(h.root, k, "DisplayName")
			un := regText(h.root, k, "UninstallString")
			if name == "" || un == "" || regNum(h.root, k, "SystemComponent") == 1 || regText(h.root, k, "ParentKeyName") != "" {
				continue
			}
			if rt := strings.ToLower(regText(h.root, k, "ReleaseType")); rt == "update" || rt == "hotfix" || rt == "security update" {
				continue
			}
			if seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			pub := regText(h.root, k, "Publisher")
			v, why := classifyApp(name, sub, pub)
			id := "reg:" + h.tag + "|" + k
			drive := driveOf(regText(h.root, k, "InstallLocation"), regText(h.root, k, "DisplayIcon"), un)
			out = append(out, appEntry{ID: id, Name: name, Publisher: pub, Size: int64(regNum(h.root, k, "EstimatedSize")) * 1024, Verdict: v, Why: why, Drive: drive})
			src[id] = appSrc{root: h.root, key: k, uninstall: un, quiet: regText(h.root, k, "QuietUninstallString"), verdict: v, name: name}
			if loc := regText(h.root, k, "InstallLocation"); loc != "" {
				locs[id] = strings.Trim(loc, `"`)
			}
		}
	}

	ps := `[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-AppxPackage | ? { -not $_.IsFramework -and -not $_.NonRemovable -and $_.SignatureKind -ne 'System' } | % { $_.Name + '|' + $_.PackageFullName + '|' + $_.InstallLocation + '|' + $_.Publisher }`
	if b, err := psCmd(ps).Output(); err == nil {
		for _, ln := range strings.Split(string(b), "\n") {
			f := strings.SplitN(strings.TrimSpace(ln), "|", 4)
			if len(f) < 4 || !appxFullRe.MatchString(f[1]) {
				continue
			}
			pub := f[3]
			if i := strings.Index(pub, "CN="); i >= 0 {
				pub, _, _ = strings.Cut(pub[i+3:], ",")
			}
			name := appxName(f[0])
			v, why := classifyApp(name, f[0], pub)
			id := "appx:" + f[1]
			out = append(out, appEntry{ID: id, Name: name, Publisher: pub, Verdict: v, Why: why, Store: true, Drive: driveOf(f[2])})
			src[id] = appSrc{appx: f[1], verdict: v, name: name}
			locs[id] = f[2]
		}
	}

	// Measure folders for apps without a registry size (a few workers: big game folders take a while).
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range out {
		loc := filepath.Clean(locs[out[i].ID])
		if out[i].Size > 0 || locs[out[i].ID] == "" || len(strings.Split(strings.TrimRight(loc, `\`), `\`)) < 3 {
			continue // unknown, or too broad a folder (drive root, Program Files itself)
		}
		wg.Add(1)
		go func(e *appEntry, dir string) {
			defer wg.Done()
			sem <- struct{}{}
			e.Size = dirSize(dir)
			<-sem
		}(&out[i], loc)
	}
	wg.Wait()

	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	appsMu.Lock()
	appsSeen = src
	appsMu.Unlock()
	return out
}

func uninstallApp(id string) error {
	appsMu.Lock()
	s, ok := appsSeen[id]
	appsMu.Unlock()
	if !ok {
		return errors.New(tr("Appli introuvable, relance l'analyse"))
	}
	if s.verdict == verdictKeep {
		return fmt.Errorf(tr("%v est indispensable : désinstallation bloquée"), s.name)
	}
	if s.appx != "" {
		if !appxFullRe.MatchString(s.appx) {
			return errors.New("nom de paquet invalide")
		}
		if out, err := psCmd("Remove-AppxPackage -Package '" + s.appx + "' -ErrorAction Stop").CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 160 {
				msg = msg[:160] + "…"
			}
			return fmt.Errorf(tr("%v : échec de la désinstallation (%v)"), s.name, msg)
		}
		return nil
	}

	exe, cmdline, _ := uninstallCmd(s.uninstall, s.quiet)
	if exe == "" {
		return fmt.Errorf(tr("%v : pas de désinstalleur trouvé"), s.name)
	}
	if !filepath.IsAbs(exe) {
		p, err := exec.LookPath(exe)
		if err != nil {
			return fmt.Errorf(tr("%v : pas de désinstalleur trouvé"), s.name)
		}
		exe = p
	}
	// The uninstaller may show its own window: the user follows it like in Windows' settings.
	cmd := &exec.Cmd{Path: exe, SysProcAttr: &syscall.SysProcAttr{CmdLine: cmdline}}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf(tr("%v : impossible de lancer le désinstalleur"), s.name)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Minute):
	}
	// Many uninstallers relaunch themselves from %TEMP% and return at once: wait for the entry to go.
	for i := 0; i < 90; i++ {
		if regText(s.root, s.key, "DisplayName") == "" {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf(tr("%v n'est pas désinstallée : termine ou relance sa fenêtre de désinstallation"), s.name)
}

var (
	pGetLogicalDrives      = kernel32.NewProc("GetLogicalDrives")
	pGetDriveTypeW         = kernel32.NewProc("GetDriveTypeW")
	pGetVolumeInformationW = kernel32.NewProc("GetVolumeInformationW")
)

// listDrives returns the fixed (internal) drives with their free space.
func listDrives() []driveInfo {
	sys := strings.ToUpper(strings.TrimSpace(os.Getenv("SystemDrive")))
	mask, _, _ := pGetLogicalDrives.Call()
	var out []driveInfo
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		l := string(rune('A'+i)) + ":"
		root := u16(l + `\`)
		if t, _, _ := pGetDriveTypeW.Call(ptr(root)); t != 3 { // DRIVE_FIXED only
			continue
		}
		var free, total, tfree uint64
		if r, _, _ := pGetDiskFreeSpaceExW.Call(ptr(root), ptr(&free), ptr(&total), ptr(&tfree)); r == 0 || total == 0 {
			continue
		}
		var label [261]uint16
		pGetVolumeInformationW.Call(ptr(root), ptr(&label[0]), uintptr(len(label)), 0, 0, 0, 0, 0)
		out = append(out, driveInfo{Letter: l, Label: syscall.UTF16ToString(label[:]), Free: int64(free), Total: int64(total), System: l == sys})
	}
	return out
}
