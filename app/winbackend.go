//go:build windows

package main

import (
	"ardent/ngui"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// winBackend connects the native UI to the Windows core.
type winBackend struct{}

func (winBackend) State() uiState { return state() }

func (winBackend) Tweaks() ([]tweakView, string, string) {
	out := make([]tweakView, 0, len(tweaks))
	st := map[string]bool{}
	for _, t := range tweaks {
		on := t.state()
		st[t.ID] = on
		out = append(out, tweakView{t.ID, t.Cat, t.Title, t.Desc, t.Gain, t.Warn, t.Reboot, on})
	}
	rp, _ := bk.get("restorepoint")
	return out, currentProfile(st), rp
}

func (winBackend) Recos() (int, []reco) {
	rs := buildRecos(gatherFacts())
	return recoScore(rs), rs
}

func (winBackend) CleanSizes() map[string]int64 { return cleanScan() }
func (winBackend) StartupApps() []startItem     { return startupItems() }
func (winBackend) Procs() []procGroup           { return listProcs() }

func (winBackend) SetTweak(id string, on bool) (bool, error) {
	t := tweakByID(id)
	if t == nil {
		return false, errors.New("réglage inconnu")
	}
	err := t.set(on)
	return err == nil && t.Reboot, err
}

func (winBackend) ApplyProfile(name string) (bool, error) {
	errs, reboot := applyProfile(name)
	if len(errs) > 0 {
		return reboot, errors.New(strings.Join(errs, " · "))
	}
	return reboot, nil
}

func (winBackend) Action(name string) (string, error)            { return runAction(name) }
func (winBackend) SetStartupApp(src, name string, on bool) error { return setStartup(src, name, on) }
func (winBackend) ProcAction(name, op, val string) (string, error) {
	return procAction(name, op, val)
}
func (winBackend) SetAutoStart(on bool) error { return setStartupTask(on) }
func (winBackend) HideWindow()                { ngui.Hide() }

func (winBackend) SaveConfig(c config, corner string) error {
	c.PingHost = strings.TrimSpace(c.PingHost)
	c.Hidden &= 31
	if msg := validate(c); msg != "" {
		return errors.New(msg)
	}
	pendingMu.Lock()
	pending, pendingCorner, pendingErr = c, corner, ""
	pendingMu.Unlock()
	r, _, _ := pSendMessageW.Call(ctrlWnd, wmApplyCfg, 0, 0)
	pendingMu.Lock()
	e := pendingErr
	pendingMu.Unlock()
	if r != 1 {
		return errors.New(e)
	}
	return nil
}

func (winBackend) Overlay(a string) {
	ids := map[string]uintptr{"toggle": 1, "lock": 2, "quit": 3}
	if id, ok := ids[a]; ok {
		pPostMessageW.Call(ctrlWnd, wmHotkey, id, 0) // same path as the keyboard shortcuts
	}
}

var mainUI *ui

func createMainWindow() {
	mainUI = newUI(winBackend{})
	ngui.Create(ngui.Options{
		Class: "ArdentOptiMain", Title: "Ardent Opti",
		W: 1280, H: 820, MinW: 1060, MinH: 700, Resizable: true, TickMs: 1000,
		OnClose: func() bool { // keeps running in the tray, like Discord
			ngui.Hide()
			if !bk.flag("trayhint") {
				bk.set("trayhint", "1")
				notify(tr("Ardent Opti tourne toujours"), tr("Il reste dans la zone de notification. Clic droit sur son icône pour le quitter."), 1)
			}
			return false
		},
	}, mainUI)
}

func openUI() {
	ngui.Show()
	mainUI.onShow()
}

// ---------- 0.5 features ----------

func (winBackend) Games() []gameView {
	out := make([]gameView, 0, len(games))
	for i := range games {
		g := &games[i]
		v := gameView{ID: g.ID, Name: g.Name, Installed: g.installed(), Auto: gameAuto(g.ID), Prio: gamePrio(g.ID), Tips: g.Tips}
		for j, c := range g.Clean {
			v.Cleans = append(v.Cleans, cleanView{c.Label, gameCleanSize(g, j)})
		}
		out = append(out, v)
	}
	return out
}

func (winBackend) SetGameAuto(id string, on bool) {
	bk.set("game:"+id+":off", map[bool]string{false: "1"}[on])
}

func (winBackend) SetGamePrio(id, prio string) {
	if _, ok := prioClasses[prio]; ok {
		bk.set("game:"+id+":prio", prio)
	}
}

func (winBackend) CleanGame(id string, idx int) (string, error) { return cleanGame(id, idx) }
func (winBackend) History() []session                           { return hist.list() }
func (winBackend) CopyText(s string) bool                       { return ngui.SetClipboard(s) }

func (winBackend) SaveText(name, content string) (string, error) {
	p := filepath.Join(desktopDir(), name)
	if err := os.WriteFile(p, []byte(strings.ReplaceAll(content, "\n", "\r\n")), 0o644); err != nil {
		return "", errors.New(tr("impossible d'écrire sur le Bureau"))
	}
	return p, nil
}

func (winBackend) RunBench(progress func(string, float64)) benchResult {
	r := runBench(3*time.Second, os.TempDir(), 512<<20, progress)
	r.Profile = currentProfile(tweakStates())
	benches.add(r)
	return r
}

func (winBackend) Benches() []benchResult               { return benches.list() }
func (winBackend) TestDNS() []dnsResult                 { return testAllDNS() }
func (winBackend) ApplyDNS(name string) (string, error) { return applyDNS(name) }
func (winBackend) TestRegions() []regionResult          { return testRegions() }
func (winBackend) CheckUpdate() (*updateInfo, error)    { return checkUpdate(appVersion) }

func (winBackend) InstalledApps() []appEntry    { return listInstalledApps() }
func (winBackend) UninstallApp(id string) error { return uninstallApp(id) }
func (winBackend) Drives() []driveInfo          { return listDrives() }

func (winBackend) Driver() driverView {
	d := gpuDriver()
	return driverView{d.GPU, d.Version, d.Date, strings.Contains(strings.ToLower(hw.cpuName), "ryzen")}
}

func (winBackend) InstallUpdate(u *updateInfo) error {
	p, err := downloadUpdate(u, filepath.Join(os.TempDir(), "ArdentOpti"))
	if err != nil {
		return err
	}
	if r, _, _ := pShellExecuteW.Call(0, ptr(u16("open")), ptr(u16(p)), ptr(u16("--update")), 0, 1); r <= 32 {
		return errors.New(tr("impossible de lancer l'installateur"))
	}
	pPostMessageW.Call(ctrlWnd, wmHotkey, 3, 0) // quit so the installer can replace the exe
	return nil
}
