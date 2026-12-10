package main

import (
	"math"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestStructSizes(t *testing.T) {
	if s := unsafe.Sizeof(traceProps{}); s != 120 {
		t.Fatalf("EVENT_TRACE_PROPERTIES = %d, want 120", s)
	}
	if s := unsafe.Sizeof(eventTrace{}); s != 88 {
		t.Fatalf("EVENT_TRACE = %d, want 88", s)
	}
	if s := unsafe.Sizeof(traceLogfileHeader{}); s != 280 {
		t.Fatalf("TRACE_LOGFILE_HEADER = %d, want 280", s)
	}
	if s := unsafe.Sizeof(eventTraceLogfile{}); s != 448 {
		t.Fatalf("EVENT_TRACE_LOGFILEW = %d, want 448", s)
	}
	if s := unsafe.Sizeof(processEntry32{}); s != 568 {
		t.Fatalf("PROCESSENTRY32W = %d, want 568", s)
	}
	if s := unsafe.Sizeof(notifyIconData{}); s != 976 {
		t.Fatalf("NOTIFYICONDATAW = %d, want 976", s)
	}
}

func TestFrameStats(t *testing.T) {
	var ts []int64
	step := int64(tick / 60)
	for i := 0; i < 600; i++ {
		ts = append(ts, int64(i)*step)
	}
	now := ts[len(ts)-1]
	fps, avg, low, ok := frameStats(ts, now)
	if !ok || math.Abs(fps-60) > 0.5 || math.Abs(avg-16.67) > 0.1 || math.Abs(low-60) > 0.5 {
		t.Fatalf("steady: fps=%v avg=%v low=%v ok=%v", fps, avg, low, ok)
	}
	// one 100 ms hitch drags 1% low down
	for i := 300; i < len(ts); i++ {
		ts[i] += tick / 10
	}
	_, _, low, _ = frameStats(ts, ts[len(ts)-1])
	if low > 40 {
		t.Fatalf("hitch not seen in 1%% low: %v", low)
	}
	if _, _, _, ok := frameStats(ts, ts[len(ts)-1]+3*tick); ok {
		t.Fatal("stale data should be !ok")
	}
}

func TestPingStats(t *testing.T) {
	last, avg, jit, loss, ok := pingStats([]float64{10, 12, -1, 14})
	if !ok || last != 14 || avg != 12 || jit != 2 || loss != 25 {
		t.Fatalf("got %v %v %v %v", last, avg, jit, loss)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	c := defaultConfig()
	c.PingHost, c.X, c.Opacity, c.Hidden = "8.8.8.8", 300, 55, secCPU|secSys
	c.OverlayOn, c.TempAlert, c.AlertCPU = true, false, 80
	c.Lang, c.GameMode, c.Onboarded = "en", false, true
	if got := parseConfig(c.String()); got != c {
		t.Fatalf("round trip: %+v != %+v", got, c)
	}
	mods, vk := hkMods(c.HkToggle)
	if mods != 3 || vk != 'O' {
		t.Fatalf("hkMods: %d %d", mods, vk)
	}
}

func TestLHM(t *testing.T) {
	j := `{"Text":"Sensor","Children":[{"Text":"PC","Children":[
	 {"Text":"AMD Ryzen 5 5600G","ImageURL":"images_icon/cpu.png","Children":[
	   {"Text":"Temperatures","Children":[
	     {"Text":"Core (Tctl/Tdie)","Value":"62,5 °C","Type":"Temperature","SensorId":"/amdcpu/0/temperature/2","Children":[]},
	     {"Text":"CCD1","Value":"70,0 °C","Type":"Temperature","SensorId":"/amdcpu/0/temperature/3","Children":[]}]}]},
	 {"Text":"AMD Radeon RX 6600","ImageURL":"images_icon/ati.png","Children":[
	   {"Text":"Temperatures","Children":[
	     {"Text":"GPU Hot Spot","Value":"80.0 °C","Type":"Temperature","SensorId":"/gpu-amd/0/temperature/2","Children":[]},
	     {"Text":"GPU Core","Value":"66.0 °C","Type":"Temperature","SensorId":"/gpu-amd/0/temperature/0","Children":[]}]}]}]}]}`
	cpu, gpu, err := lhmTemps([]byte(j))
	if err != nil || cpu != 62.5 || gpu != 66 {
		t.Fatalf("cpu=%v gpu=%v err=%v", cpu, gpu, err)
	}
}

func TestBackupKeepsFirstOriginal(t *testing.T) {
	p := t.TempDir() + "/b.json"
	b := &backupStore{}
	b.load(p)
	b.keep("k", bkEntry{Exists: true, Kind: 4, Data: []byte{1}})
	b.keep("k", bkEntry{Exists: true, Kind: 4, Data: []byte{9}}) // second change must not overwrite original
	b.set("applied|x", "1")
	b2 := &backupStore{}
	b2.load(p)
	e, ok := b2.take("k")
	if !ok || e.Data[0] != 1 || !b2.flag("applied|x") {
		t.Fatalf("got %+v ok=%v", e, ok)
	}
	if _, ok := b2.take("k"); ok {
		t.Fatal("take should remove")
	}
}

func TestGUIDRoundTrip(t *testing.T) {
	g := guid{0x8c5e7fda, 0xe8bf, 0x4a96, [8]byte{0x9a, 0x85, 0xa6, 0xe2, 0x3a, 0x8c, 0x63, 0x5c}}
	if g.String() != "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c" {
		t.Fatal(g.String())
	}
	if p, ok := parseGUID(g.String()); !ok || p != g {
		t.Fatalf("%v %v", p, ok)
	}
}

func TestRecos(t *testing.T) {
	all := map[string]bool{"power": true, "hags": true, "gamedvr": true, "gamemode": true, "timer": true, "mouseaccel": true}
	ok := sysFacts{CurHz: 165, MaxHz: 165, States: all, RAMGB: 16, RAMUsedPct: 40, DiskFreeGB: 200, DiskGB: 500,
		CPUTemp: 60, GPUTemp: 65, StartupOn: 3, GPUName: "Radeon RX 6600", GPUs: []string{"Radeon RX 6600"}, VRAMGB: 8}
	r := buildRecos(ok)
	if len(r) != 1 || r[0].ID != "amd" || recoScore(r) != 98 {
		t.Fatalf("healthy PC: %+v score %d", r, recoScore(r))
	}
	bad := ok
	bad.CurHz, bad.States, bad.DiskFreeGB, bad.CPUTemp = 60, map[string]bool{}, 10, 92
	bad.GPUs = []string{"Radeon RX 6600", "Radeon Graphics"}
	r = buildRecos(bad)
	ids := map[string]bool{}
	for _, x := range r {
		ids[x.ID] = true
	}
	for _, want := range []string{"hz", "disk", "cpuhot", "power", "hags", "gamedvr", "dualgpu"} {
		if !ids[want] {
			t.Errorf("missing reco %s in %v", want, ids)
		}
	}
	if r[0].ID != "hz" || recoScore(r) >= 50 {
		t.Errorf("order/score: first=%s score=%d", r[0].ID, recoScore(r))
	}
}

func TestI18n(t *testing.T) {
	setLang("en")
	defer setLang("fr")
	if tr("Tableau de bord") != "Dashboard" {
		t.Fatal("exact")
	}
	if got := tr("Ton écran tourne à 60 Hz au lieu de 165 Hz"); got != "Your display runs at 60 Hz instead of 165 Hz" {
		t.Fatal("pattern:", got)
	}
	if tr("pas traduit") != "pas traduit" {
		t.Fatal("fallback")
	}
	setLang("fr")
	if tr("Tableau de bord") != "Tableau de bord" {
		t.Fatal("fr")
	}
}

func TestGames(t *testing.T) {
	for exe, want := range map[string]string{"FiveM_b2944_GTAProcess.exe": "fivem", "FortniteClient-Win64-Shipping.exe": "fortnite", "cs2.exe": "cs2", "notepad.exe": ""} {
		g := matchExe(exe)
		if (g == nil && want != "") || (g != nil && g.ID != want) {
			t.Errorf("%s -> %v", exe, g)
		}
	}
	t.Setenv("LOCALAPPDATA", `C:\L`)
	if got := expandPath(`%LOCALAPPDATA%\FiveM`); got != `C:\L\FiveM` {
		t.Error(got)
	}
	start := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)
	r := newSessionRec(gameByID("fortnite"), start)
	for i := 0; i < 700; i++ {
		r.sample(metrics{FPSOk: true, FPS: 140, FPSLow: 90, CPU: 40, GPU: 95, GPUTemp: float64(60 + i%20)})
	}
	s := r.finish(start.Add(12 * time.Minute))
	if s.Secs != 720 || s.FPSAvg != 140 || s.GPUTempMax != 79 || len(s.FPS) > 300 || len(s.FPS) < 200 {
		t.Fatalf("%+v (points %d)", s, len(s.FPS))
	}
	h := &historyStore{}
	h.load(t.TempDir() + "/h.json")
	h.add(s)
	h.add(session{Secs: 10}) // too short, ignored
	h2 := &historyStore{}
	h2.load(h.path)
	if len(h2.list()) != 1 || h2.list()[0].Name != "Fortnite" {
		t.Fatal("history persistence")
	}
	if !strings.Contains(report(s, "Ryzen", "RX"), "140") {
		t.Fatal(report(s, "Ryzen", "RX"))
	}
}

func TestBench(t *testing.T) {
	if benchScore(benchRef) != 1000 {
		t.Fatal("reference must score 1000")
	}
	r := runBench(150*time.Millisecond, t.TempDir(), 16<<20, func(string, float64) {})
	if r.CPU1 <= 0 || r.CPUN < r.CPU1 || r.RAM <= 0 || r.DiskW <= 0 || r.Score <= 0 {
		t.Fatalf("%+v", r)
	}
	s := &benchStore{}
	s.load(t.TempDir() + "/b.json")
	for i := 0; i < 40; i++ {
		s.add(benchResult{Score: i})
	}
	if l := s.list(); len(l) != 30 || l[0].Score != 0 || l[29].Score != 39 {
		t.Fatalf("keeps first + latest: %d %d %d", len(l), l[0].Score, l[len(l)-1].Score)
	}
	d := []dnsResult{{Name: "a", Ms: -1}, {Name: "b", Ms: 30}, {Name: "c", Ms: 12}}
	sortDNS(d)
	if d[0].Name != "c" || d[2].Name != "a" {
		t.Fatal(d)
	}
	if median([]float64{5, 1, 9}) != 5 {
		t.Fatal("median")
	}
}

func TestI18nCoverage(t *testing.T) {
	setLang("en")
	defer setLang("fr")
	for fr, want := range map[string]string{
		"Disque C: presque plein (12 Go libres)":                          "Drive C: almost full (12 GB free)",
		"Profil Performance appliqué. Redémarre le PC pour tout activer.": "Performance profile applied. Restart the PC to enable everything.",
		"Ctrl+Alt+O masquer  ·  Ctrl+Alt+L déplacer":                      "Ctrl+Alt+O hide  ·  Ctrl+Alt+L move",
		"VRAM 5.8/8 Go": "VRAM 5.8/8 GB",
		"1.3 Go de fichiers temporaires supprimés": "1.3 GB of temporary files deleted",
	} {
		if got := tr(fr); got != want {
			t.Errorf("%q -> %q, want %q", fr, got, want)
		}
	}
}
