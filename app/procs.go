//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	pCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	pProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	pProcess32NextW           = kernel32.NewProc("Process32NextW")
	pGetProcessTimes          = kernel32.NewProc("GetProcessTimes")
	pGetPriorityClass         = kernel32.NewProc("GetPriorityClass")
	pSetPriorityClass         = kernel32.NewProc("SetPriorityClass")
	pTerminateProcess         = kernel32.NewProc("TerminateProcess")
)

const gpuPrefKey = `Software\Microsoft\DirectX\UserGpuPreferences`

// Never offered for closing / priority changes: Windows would crash or log out.
var protectedProcs = map[string]bool{
	"system": true, "[system process]": true, "registry": true, "memory compression": true, "secure system": true,
	"smss.exe": true, "csrss.exe": true, "wininit.exe": true, "winlogon.exe": true, "services.exe": true,
	"lsass.exe": true, "lsaiso.exe": true, "svchost.exe": true, "dwm.exe": true, "fontdrvhost.exe": true,
	"sihost.exe": true, "explorer.exe": true, "audiodg.exe": true, "ctfmon.exe": true,
	"startmenuexperiencehost.exe": true, "shellexperiencehost.exe": true, "runtimebroker.exe": true,
	"taskhostw.exe": true, "conhost.exe": true, "wudfhost.exe": true, "spoolsv.exe": true, "ardentopti.exe": true,
}

var (
	procMu       sync.Mutex
	procPrev     = map[uint32]int64{}
	procPrevWall int64
)

var prioNames = map[uintptr]string{0x40: "basse", 0x4000: "inférieure", 0x20: "normale", 0x8000: "supérieure", 0x80: "haute", 0x100: "temps réel"}
var prioClasses = map[string]uintptr{"basse": 0x40, "inférieure": 0x4000, "normale": 0x20, "supérieure": 0x8000, "haute": 0x80}

func snapshot() map[uint32]string {
	out := map[uint32]string{}
	h, _, _ := pCreateToolhelp32Snapshot.Call(2, 0) // TH32CS_SNAPPROCESS
	if h == ^uintptr(0) {
		return out
	}
	defer pCloseHandle.Call(h)
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for r, _, _ := pProcess32FirstW.Call(h, ptr(&e)); r != 0; r, _, _ = pProcess32NextW.Call(h, ptr(&e)) {
		out[e.PID] = syscall.UTF16ToString(e.ExeFile[:])
	}
	return out
}

func procPath(h uintptr) string {
	var buf [520]uint16
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageName.Call(h, 0, ptr(&buf[0]), ptr(&n)); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func listProcs() []procGroup {
	procMu.Lock()
	defer procMu.Unlock()
	now := nowFT()
	wall := now - procPrevWall
	cur := map[uint32]int64{}
	groups := map[string]*procGroup{}
	gpuPrefs := map[string]bool{}
	for _, v := range regValues(hkcu, gpuPrefKey) {
		if strings.Contains(szDecode(v.Data), "GpuPreference=2") {
			gpuPrefs[strings.ToLower(v.Name)] = true
		}
	}
	self := uint32(os.Getpid())
	for pid, name := range snapshot() {
		if pid == 0 || pid == 4 {
			continue
		}
		key := strings.ToLower(name)
		g := groups[key]
		if g == nil {
			g = &procGroup{Name: name, Protected: protectedProcs[key] || pid == self, Priority: "?"}
			groups[key] = g
		}
		g.Count++
		g.pids = append(g.pids, pid)
		h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
		if h == 0 {
			continue
		}
		var c, x, k, u int64
		if r, _, _ := pGetProcessTimes.Call(h, ptr(&c), ptr(&x), ptr(&k), ptr(&u)); r != 0 {
			cur[pid] = k + u
			if prev, ok := procPrev[pid]; ok && wall > 0 {
				g.CPU += float64(k+u-prev) * 100 / float64(wall) / float64(runtime.NumCPU())
			}
		}
		var pmc [72]byte
		*(*uint32)(unsafe.Pointer(&pmc[0])) = 72
		if r, _, _ := pK32GetProcessMemoryInfo.Call(h, ptr(&pmc[0]), 72); r != 0 {
			g.RAM += *(*uint64)(unsafe.Pointer(&pmc[16]))
		}
		if g.Path == "" {
			g.Path = procPath(h)
			g.GPUPref = gpuPrefs[strings.ToLower(g.Path)]
			if p, _, _ := pGetPriorityClass.Call(h); p != 0 {
				g.Priority = prioNames[p]
			}
		}
		pCloseHandle.Call(h)
	}
	procPrev, procPrevWall = cur, now
	out := make([]procGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if int(out[i].CPU*10) != int(out[j].CPU*10) {
			return out[i].CPU > out[j].CPU
		}
		return out[i].RAM > out[j].RAM
	})
	return out
}

// procAction: op = kill | prio (val = priority name) | gpu (val = "on"/"off").
func procAction(name, op, val string) (string, error) {
	var g *procGroup
	for _, p := range listProcs() {
		if strings.EqualFold(p.Name, name) {
			p := p
			g = &p
			break
		}
	}
	if g == nil {
		return "", errors.New("processus introuvable (déjà fermé ?)")
	}
	if g.Protected && op != "gpu" {
		return "", errors.New("processus système protégé")
	}
	done := 0
	switch op {
	case "kill":
		for _, pid := range g.pids {
			if h, _, _ := pOpenProcess.Call(1, 0, uintptr(pid)); h != 0 {
				if r, _, _ := pTerminateProcess.Call(h, 1); r != 0 {
					done++
				}
				pCloseHandle.Call(h)
			}
		}
		return fmt.Sprintf("%s fermé (%d processus)", g.Name, done), nil
	case "prio":
		class, ok := prioClasses[val]
		if !ok {
			return "", errors.New("priorité inconnue")
		}
		for _, pid := range g.pids {
			if h, _, _ := pOpenProcess.Call(0x200, 0, uintptr(pid)); h != 0 {
				if r, _, _ := pSetPriorityClass.Call(h, class); r != 0 {
					done++
				}
				pCloseHandle.Call(h)
			}
		}
		return fmt.Sprintf("Priorité %s pour %s (jusqu'à sa fermeture)", val, g.Name), nil
	case "gpu":
		if g.Path == "" {
			return "", errors.New("chemin du programme inaccessible")
		}
		if val == "off" {
			regDel(hkcu, gpuPrefKey, g.Path)
			return g.Name + " : choix du GPU laissé à Windows", nil
		}
		if err := regSet(hkcu, gpuPrefKey, g.Path, regSZ, sz("GpuPreference=2;")); err != nil {
			return "", err
		}
		return g.Name + " utilisera le GPU performant au prochain lancement", nil
	}
	return "", errors.New("action inconnue")
}
