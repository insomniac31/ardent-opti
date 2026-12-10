package main

import (
	"ardent/ngui"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fakeBE struct{ saved config }

func (f *fakeBE) State() uiState {
	c := defaultConfig()
	c.OverlayOn = true
	return uiState{Config: c, Admin: true, LHM: false, GPUDirect: true, CPU: "Ryzen 5 5600G", GPU: "Radeon RX 6600", Version: appVersionForTests, Locked: true,
		M: metrics{Proc: "FiveM_GTAProcess.exe", FPS: 144, FPSLow: 98, FrameMs: 6.9, FPSOk: true, CPU: 34, CPUCore: 71, CPUGHz: 4.42, CPUTemp: 68, GPU: 92, GPUTemp: 71,
			VRAM: 5.8, VRAMTotal: 8, RAMUsed: 9.7, RAMTotal: 15.9, RAMPct: 61, Ping: 14, Jitter: 1.2, PingOk: true, PingHost: "1.1.1.1", NetDown: 12.4, NetUp: 1.1, W: 1920, H: 1080, Hz: 60},
		Lines: []uiLine{{1, "ARDENT OPTI", "22:31:05", 0}, {2, "JEU", "", 0}, {0, "FPS", "144  ·  6.9 ms", ngui.Good}, {0, "1% low", "98 fps", ngui.Good}, {2, "CPU", "Ryzen 5 5600G", 0}, {0, "Usage", "34%  ·  cœur max 71%", ngui.Good}, {3, "Ctrl+Alt+O masquer  ·  Ctrl+Alt+L déplacer", "", 0}}}
}
func (f *fakeBE) Tweaks() ([]tweakView, string, string) {
	return []tweakView{
		{"power", "fps", "Plan d'alimentation Performances élevées", "Le processeur reste à sa fréquence maximale au lieu de ralentir pour économiser.", "FPS plus stables", "Consomme et chauffe un peu plus.", false, false},
		{"gamemode", "fps", "Mode Jeu Windows", "Windows donne la priorité au jeu et suspend certaines tâches de fond pendant que tu joues.", "FPS", "", false, true},
		{"hags", "fps", "Planification GPU accélérée (HAGS)", "La carte graphique gère elle-même sa mémoire vidéo, ce qui réduit la latence d'affichage.", "FPS + latence", "Nécessite une carte récente.", true, false},
		{"timer", "lag", "Timer haute précision (0,5 ms)", "Windows réveille les jeux plus souvent, ce qui réduit l'input lag et les micro-saccades. Actif tant qu'Ardent Opti tourne.", "Input lag", "", false, true},
		{"cool", "temp", "Profil frais : désactiver le boost CPU", "Limite le processeur à sa fréquence de base. Les températures baissent fortement.", "-10 à -20 °C CPU", "Perte de performances CPU (environ 10 à 25 %).", false, false},
	}, "perso", ""
}
func (f *fakeBE) Recos() (int, []reco) {
	r := buildRecos(sysFacts{CurHz: 60, MaxHz: 165, States: map[string]bool{"gamemode": true}, RAMGB: 16, RAMUsedPct: 61, DiskFreeGB: 200, DiskGB: 500,
		CPUTemp: 68, GPUTemp: 71, StartupOn: 4, GPUName: "Radeon RX 6600", GPUs: []string{"Radeon RX 6600", "Radeon Graphics"}, VRAMGB: 8})
	return recoScore(r), r
}
func (f *fakeBE) CleanSizes() map[string]int64 {
	return map[string]int64{"temp": 1 << 30, "shaders": 420 << 20, "recycle": 80 << 20}
}
func (f *fakeBE) StartupApps() []startItem {
	return []startItem{{"hkcu", "Discord", `C:\Users\x\AppData\Local\Discord\Update.exe --processStart Discord.exe`, true}, {"hkcu", "Steam", `"C:\Program Files (x86)\Steam\steam.exe" -silent`, false}}
}
func (f *fakeBE) Procs() []procGroup {
	return []procGroup{{Name: "FiveM_GTAProcess.exe", Count: 1, CPU: 28.4, RAM: 3 << 30, Priority: "normale", GPUPref: true, Path: "x"},
		{Name: "chrome.exe", Count: 24, CPU: 6.2, RAM: 2 << 30, Priority: "normale", Path: "x"},
		{Name: "svchost.exe", Count: 71, CPU: 0.8, RAM: 900 << 20, Priority: "normale", Protected: true}}
}
func (f *fakeBE) SetTweak(string, bool) (bool, error)               { return false, nil }
func (f *fakeBE) ApplyProfile(string) (bool, error)                 { return false, nil }
func (f *fakeBE) Action(string) (string, error)                     { return "ok", nil }
func (f *fakeBE) SetStartupApp(string, string, bool) error          { return nil }
func (f *fakeBE) ProcAction(string, string, string) (string, error) { return "", errors.New("x") }
func (f *fakeBE) SaveConfig(c config, _ string) error               { f.saved = c; return nil }
func (f *fakeBE) SetAutoStart(bool) error                           { return nil }
func (f *fakeBE) Overlay(string)                                    {}
func (f *fakeBE) HideWindow()                                       {}

func (f *fakeBE) Games() []gameView {
	var out []gameView
	for _, g := range games {
		v := gameView{ID: g.ID, Name: g.Name, Installed: g.ID == "fivem" || g.ID == "fortnite", Auto: g.ID != "minecraft", Prio: "haute", Tips: g.Tips}
		for _, c := range g.Clean {
			v.Cleans = append(v.Cleans, cleanView{c.Label, 730 << 20})
		}
		out = append(out, v)
	}
	return out
}
func (f *fakeBE) SetGameAuto(string, bool)              {}
func (f *fakeBE) SetGamePrio(string, string)            {}
func (f *fakeBE) CleanGame(string, int) (string, error) { return "ok", nil }
func (f *fakeBE) CopyText(string) bool                  { return true }
func (f *fakeBE) SaveText(n, _ string) (string, error)  { return n, nil }
func (f *fakeBE) ApplyDNS(string) (string, error)       { return "ok", nil }
func (f *fakeBE) CheckUpdate() (*updateInfo, error) {
	return &updateInfo{Version: "0.5.1", Notes: "Corrections du Mode Jeu et overlay plus léger."}, nil
}
func (f *fakeBE) InstallUpdate(*updateInfo) error { return nil }
func (f *fakeBE) Driver() driverView {
	return driverView{"Radeon RX 6600", "31.0.24033.1003", time.Date(2025, 11, 4, 0, 0, 0, 0, time.UTC), true}
}
func (f *fakeBE) History() []session {
	start := time.Date(2026, 12, 9, 21, 12, 0, 0, time.Local)
	var fps []float64
	for i := 0; i < 240; i++ {
		fps = append(fps, 140+25*math.Sin(float64(i)/9)-float64(i%37))
	}
	return []session{
		{Game: "fortnite", Name: "Fortnite", Start: start, Secs: 5340, FPSAvg: 141, FPSLow: 92, CPUAvg: 46, GPUAvg: 94, CPUTempMax: 74, GPUTempMax: 77, FPS: fps},
		{Game: "fivem", Name: "FiveM / GTA V", Start: start.Add(-26 * time.Hour), Secs: 8100, FPSAvg: 87, FPSLow: 51, CPUAvg: 61, GPUAvg: 88, CPUTempMax: 81, GPUTempMax: 74, FPS: fps[:120]},
	}
}
func (f *fakeBE) RunBench(func(string, float64)) benchResult { return benchResult{Score: 1000} }
func (f *fakeBE) Benches() []benchResult {
	d := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	before := benchResult{Date: d.Add(-time.Hour), Profile: "perso", CPU1: 1620, CPUN: 8400, RAM: 13.1, DiskW: 1400, DiskR: 2300}
	after := benchResult{Date: d, Profile: "performance", CPU1: 1810, CPUN: 9650, RAM: 14.2, DiskW: 1480, DiskR: 2450}
	before.Score, after.Score = benchScore(before), benchScore(after)
	return []benchResult{before, after}
}
func (f *fakeBE) TestDNS() []dnsResult {
	r := []dnsResult{{"Google", "8.8.8.8", "8.8.4.4", 21}, {"Cloudflare", "1.1.1.1", "1.0.0.1", 9}, {"Quad9", "9.9.9.9", "", 34}, {"OpenDNS", "208.67.222.222", "", -1}}
	sortDNS(r)
	return r
}
func (f *fakeBE) TestRegions() []regionResult {
	return []regionResult{{"Paris", 11}, {"Francfort", 19}, {"Londres", 17}, {"Irlande", 28}, {"Stockholm", 41}, {"USA Est", 92}}
}

func (f *fakeBE) InstalledApps() []appEntry {
	mk := func(name, pkg, pub string, gb float64, store bool) appEntry {
		v, why := classifyApp(name, pkg, pub)
		return appEntry{ID: "t:" + name, Name: name, Publisher: pub, Size: int64(gb * (1 << 30)), Verdict: v, Why: why, Store: store}
	}
	l := []appEntry{
		mk("Call of Duty", "", "Activision", 148.2, false),
		mk("Steam", "", "Valve Corporation", 1.9, false),
		mk("AMD Software", "", "Advanced Micro Devices, Inc.", 1.6, false),
		mk("Microsoft Edge", "", "Microsoft Corporation", .78, false),
		mk("McAfee LiveSafe", "", "McAfee, LLC", .62, false),
		mk("Clipchamp", "Clipchamp.Clipchamp", "Microsoft Corp.", .41, true),
		mk("Discord", "", "Discord Inc.", .39, false),
		mk("Microsoft Visual C++ 2015-2022 Redistributable (x64)", "", "Microsoft Corporation", .025, false),
		mk("Microsoft Solitaire Collection", "Microsoft.MicrosoftSolitaireCollection", "Microsoft Corporation", .21, true),
		mk("Candy Crush Saga", "king.com.CandyCrushSaga", "king.com", .18, true),
		mk("Easy Anti-Cheat", "", "Epic Games, Inc.", .05, false),
		mk("Bing Weather", "Microsoft.BingWeather", "Microsoft Corporation", .03, true),
		mk("7-Zip 24.08 (x64)", "", "Igor Pavlov", 0, false),
		mk("WildTangent Games", "", "WildTangent", 1.2, false),
	}
	for i := range l {
		l[i].Drive = "C:"
		switch l[i].Name {
		case "Call of Duty", "Steam", "Discord", "WildTangent Games":
			l[i].Drive = "D:"
		}
	}
	return l
}
func (f *fakeBE) Drives() []driveInfo {
	return []driveInfo{{"C:", "", 52 << 30, 476 << 30, true}, {"D:", "Jeux", 610 << 30, 931 << 30, false}}
}
func (f *fakeBE) UninstallApp(string) error { return nil }

const appVersionForTests = "1.0.0"

// Like on Windows, async results run on the "UI thread": here, at the next paint.
var (
	postMu sync.Mutex
	posted []func()
)

func init() {
	ngui.Post = func(f func()) { postMu.Lock(); posted = append(posted, f); postMu.Unlock() }
}

func drain() {
	postMu.Lock()
	q := posted
	posted = nil
	postMu.Unlock()
	for _, f := range q {
		f()
	}
}

func paintPage(u *ui, page string, w, h float64) *ngui.Canvas {
	drain()
	u.page = page
	c := ngui.NewCanvas(ngui.Approx{})
	c.Fill(ngui.Rect{W: w, H: h}, 0, ngui.Bg)
	u.Paint(c, w, h)
	return c
}

func TestPagesPaint(t *testing.T) {
	u := newUI(&fakeBE{})
	u.onTick()
	u.onTick()
	u.loadClean()
	u.loadProcs()
	time.Sleep(150 * time.Millisecond) // let the async loaders land
	for i := 0; i < 30; i++ {
		u.onTick() // fill sparklines
	}
	dir := os.Getenv("GUI_DUMP")
	u.showOnboarding = false
	for _, p := range []string{"games", "history", "bench", "opti", "apps"} {
		u.page = p
		u.onShow2()
	}
	u.dns, u.lat = u.be.TestDNS(), u.be.TestRegions()
	time.Sleep(150 * time.Millisecond)
	for i := 0; i < 60; i++ { // settle animations
		paintPage(u, "dash", 1280, 820)
	}
	u.update = nil // screenshots must not show a fake update banner
	for _, p := range pageOrder {
		c := paintPage(u, p, 1280, 820)
		if len(c.Hits) < 8 {
			t.Errorf("%s: only %d clickable zones", p, len(c.Hits))
		}
		if dir != "" {
			b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
			os.WriteFile(filepath.Join(dir, p+".json"), b, 0o644)
		}
	}
	// apps: "tick recommended" selects only bloat, required apps can't be ticked, bar offers uninstall
	u.page = "apps"
	u.click("apps:reco")
	for _, e := range u.apps {
		if u.appSel[e.ID] != (e.Verdict == verdictBloat) {
			t.Errorf("apps: %s selected=%v", e.Name, u.appSel[e.ID])
		}
	}
	u.click("app:t:AMD Software")
	if u.appSel["t:AMD Software"] {
		t.Error("required app got selected")
	}
	c := paintPage(u, "apps", 1280, 820)
	if got := c.HitAt(1200, 820-36); got != "apps:run" {
		t.Errorf("uninstall button not found, got %q", got)
	}
	if dir != "" {
		b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
		os.WriteFile(filepath.Join(dir, "apps_sel.json"), b, 0o644)
	}
	u.click("apps:run")
	if u.modal == nil {
		t.Fatal("no confirmation before uninstall")
	}
	u.click("modal:yes")
	for i := 0; i < 50 && u.busy["apps:run"]; i++ {
		time.Sleep(10 * time.Millisecond)
		drain()
	}
	if len(u.appSel) != 0 || u.appRun != "" {
		t.Error("selection not cleared after uninstall")
	}
	u.appSel = nil

	// drive picker: on D:, "tick recommended" only ticks D: apps, and switching drive drops other ticks
	u.click("apps:reco")
	u.click("apps:drive:D:")
	for id := range u.appSel {
		if id != "t:WildTangent Games" {
			t.Errorf("drive D: kept %s ticked", id)
		}
	}
	u.click("apps:reco")
	if len(u.appSel) != 1 || !u.appSel["t:WildTangent Games"] {
		t.Errorf("drive D: reco selected %v", u.appSel)
	}
	u.click("app:t:Clipchamp") // on C:, hidden while D: is chosen
	if u.appSel["t:Clipchamp"] {
		t.Error("ticked an app from another drive")
	}
	c = paintPage(u, "apps", 1280, 820)
	if dir != "" {
		b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
		os.WriteFile(filepath.Join(dir, "apps_drive.json"), b, 0o644)
	}
	u.click("apps:drive:")
	u.appSel = nil

	// interactions: toggle a section, then the save bar appears with a save button
	u.page = "overlay"
	u.click("sec:4")
	c = paintPage(u, "overlay", 1280, 820)
	if c.HitAt(1200, 820-36) != "save" {
		t.Errorf("save button not found, got %q", c.HitAt(1200, 820-36))
	}
	u.click("save")
	if u.dirty() {
		t.Error("still dirty after save")
	}
	u.confirm("t", "x", "OK", func() {})
	c = paintPage(u, "dash", 1280, 820)
	if dir != "" {
		b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
		os.WriteFile(filepath.Join(dir, "modal.json"), b, 0o644)
	}
	u.modal = nil
	// onboarding (3 steps) and English
	u.showOnboarding = true
	for step := 0; step < 3; step++ {
		u.obStep = step
		if step == 2 {
			u.obProfile = "performance"
		}
		for i := 0; i < 40; i++ {
			c = paintPage(u, "dash", 1280, 820)
		}
		if dir != "" {
			b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("onboarding%d.json", step)), b, 0o644)
		}
	}
	u.showOnboarding = false
	setLang("en")
	for _, p := range []string{"dash", "games", "settings"} {
		for i := 0; i < 30; i++ {
			c = paintPage(u, p, 1280, 820)
		}
		if dir != "" {
			b, _ := json.Marshal(map[string]any{"w": 1280, "h": 820, "ops": c.Ops})
			os.WriteFile(filepath.Join(dir, "en_"+p+".json"), b, 0o644)
		}
	}
	setLang("fr")
	if got := hotkeyLabel(cfgDefaults().HkToggle); got != "Ctrl + Alt + O" {
		t.Errorf("hotkey label %q", got)
	}
}

func cfgDefaults() config { return defaultConfig() }
