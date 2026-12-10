//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	pEnumWindows    = user32.NewProc("EnumWindows")
	pGetWindowTextW = user32.NewProc("GetWindowTextW")

	enumMu     sync.Mutex
	enumPid    uint32
	enumNeedle string
	enumFound  bool
	enumCB     = syscall.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		pGetWindowThreadProcessId.Call(h, ptr(&pid))
		if pid == enumPid {
			var buf [256]uint16
			n, _, _ := pGetWindowTextW.Call(h, ptr(&buf[0]), 256)
			if strings.Contains(syscall.UTF16ToString(buf[:n]), enumNeedle) {
				enumFound = true
				return 0
			}
		}
		return 1
	})
)

func windowTitleContains(pid uint32, needle string) bool {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPid, enumNeedle, enumFound = pid, needle, false
	pEnumWindows.Call(enumCB, 0)
	return enumFound
}

// ---------- per-game settings (stored with the backup flags) ----------

func gameAuto(id string) bool { return !bk.flag("game:" + id + ":off") }
func gamePrio(id string) string {
	if p, ok := bk.get("game:" + id + ":prio"); ok {
		return p
	}
	return "haute"
}

// ---------- watcher ----------

type gameState struct {
	mu         sync.Mutex
	g          *game
	pid        uint32
	exe        string
	since      time.Time
	rec        *sessionRec
	changed    []string // tweaks turned on by Game Mode, reverted at exit
	showedOver bool
}

var gw = &gameState{}

func (s *gameState) current() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g == nil {
		return "", time.Time{}
	}
	return s.g.Name, s.since
}

func findRunningGame() (*game, uint32, string) {
	for pid, name := range snapshot() {
		g := matchExe(name)
		if g == nil {
			continue
		}
		if g.NeedTitle != "" && strings.EqualFold(name, "javaw.exe") && !windowTitleContains(pid, g.NeedTitle) {
			continue
		}
		return g, pid, name
	}
	return nil, 0, ""
}

func watchGames() {
	for {
		time.Sleep(time.Second)
		gw.mu.Lock()
		cur, pid := gw.g, gw.pid
		gw.mu.Unlock()
		if cur != nil {
			if _, alive := snapshot()[pid]; alive {
				gw.mu.Lock()
				gw.rec.sample(state().M)
				gw.mu.Unlock()
				continue
			}
			endGame()
			continue
		}
		if g, pid, exe := findRunningGame(); g != nil {
			startGame(g, pid, exe)
		}
	}
}

func startGame(g *game, pid uint32, exe string) {
	conf := state().Config
	gw.mu.Lock()
	gw.g, gw.pid, gw.exe, gw.since, gw.rec, gw.changed, gw.showedOver = g, pid, exe, time.Now(), newSessionRec(g, time.Now()), nil, false
	gw.mu.Unlock()
	if !conf.GameMode || !gameAuto(g.ID) {
		return
	}
	// Performance profile, remembering exactly what we switched so we can undo it.
	before := tweakStates()
	applyProfile("performance")
	after := tweakStates()
	var changed []string
	for id, on := range after {
		if on != before[id] {
			changed = append(changed, id)
		}
	}
	purgeStandby()
	procAction(exe, "prio", gamePrio(g.ID))
	if h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)); h != 0 { // GPU performant for next launches
		if path := procPath(h); path != "" {
			regSet(hkcu, gpuPrefKey, path, regSZ, sz("GpuPreference=2;"))
		}
		pCloseHandle.Call(h)
	}
	showed := false
	if conf.GameOverlay && !conf.OverlayOn {
		pPostMessageW.Call(ctrlWnd, wmHotkey, 1, 0)
		showed = true
	}
	gw.mu.Lock()
	gw.changed, gw.showedOver = changed, showed
	gw.mu.Unlock()
	notify(tr("Mode Jeu activé"), fmt.Sprintf(tr("%v détecté : profil Performance appliqué et RAM libérée."), g.Name), 1)
}

func endGame() {
	gw.mu.Lock()
	g, rec, changed, showed := gw.g, gw.rec, gw.changed, gw.showedOver
	gw.g, gw.rec, gw.changed, gw.showedOver = nil, nil, nil, false
	gw.mu.Unlock()
	if g == nil {
		return
	}
	s := rec.finish(time.Now())
	s.Changed = changed
	hist.add(s)
	for _, id := range changed { // put back what Game Mode changed
		if t := tweakByID(id); t != nil {
			t.set(!t.state())
		}
	}
	if showed && state().Config.OverlayOn {
		pPostMessageW.Call(ctrlWnd, wmHotkey, 1, 0)
	}
	if s.Secs >= 60 && s.FPSAvg > 0 {
		notify(fmt.Sprintf(tr("Session %v terminée"), g.Name), fmt.Sprintf(tr("%v · FPS moyen %v · 1%% low %v"), durStr(s.Secs), fmt.Sprintf("%.0f", s.FPSAvg), fmt.Sprintf("%.0f", s.FPSLow)), 1)
	}
}

// ---------- game cleaning ----------

func cleanGame(id string, idx int) (string, error) {
	g := gameByID(id)
	if g == nil || idx < 0 || idx >= len(g.Clean) {
		return "", fmt.Errorf(tr("nettoyage inconnu"))
	}
	if cur, _ := gw.current(); cur == g.Name {
		return "", fmt.Errorf(tr("Ferme %v avant de nettoyer"), g.Name)
	}
	var dirs []string
	for _, d := range g.Clean[idx].Dirs {
		dirs = append(dirs, expandPath(d))
	}
	freed := cleanDirs(dirs, 0, false)
	return fmt.Sprintf(tr("%v : %v libérés"), tr(g.Clean[idx].Label), gbs(freed)), nil
}

func gameCleanSize(g *game, idx int) int64 {
	var dirs []string
	for _, d := range g.Clean[idx].Dirs {
		dirs = append(dirs, expandPath(d))
	}
	return cleanDirs(dirs, 0, true)
}

// desktopDir resolves the real Desktop (OneDrive-redirected included).
func desktopDir() string {
	var buf [260]uint16
	if r, _, _ := shell32.NewProc("SHGetFolderPathW").Call(0, 0x10, 0, 0, ptr(&buf[0])); r == 0 {
		return syscall.UTF16ToString(buf[:])
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Desktop")
}
