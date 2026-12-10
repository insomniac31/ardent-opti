package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- game catalogue ----------

type cleanTarget struct {
	Label string
	Dirs  []string // may contain %LOCALAPPDATA%, %APPDATA%, %TEMP%, %PROGRAMFILES(X86)%
}

type game struct {
	ID, Name  string
	Exes      []string // lower-case; trailing * = prefix match
	NeedTitle string   // also require a window title containing this (javaw.exe = many apps)
	Installed []string // any existing path = installed
	Clean     []cleanTarget
	Tips      []string
}

var games = []game{
	{
		ID: "fivem", Name: "FiveM / GTA V",
		Exes:      []string{"fivem.exe", "fivem_*", "gta5.exe", "gta5_enhanced.exe", "playgtav.exe"},
		Installed: []string{`%LOCALAPPDATA%\FiveM`, `%PROGRAMFILES(X86)%\Steam\steamapps\common\Grand Theft Auto V`},
		Clean: []cleanTarget{
			{"Cache FiveM", []string{`%LOCALAPPDATA%\FiveM\FiveM.app\data\cache`, `%LOCALAPPDATA%\FiveM\FiveM.app\data\server-cache`, `%LOCALAPPDATA%\FiveM\FiveM.app\data\server-cache-priv`}},
			{"Crashs et logs FiveM", []string{`%LOCALAPPDATA%\FiveM\FiveM.app\crashes`, `%LOCALAPPDATA%\FiveM\FiveM.app\logs`}},
		},
		Tips: []string{
			"Désactive le MSAA et garde le FXAA : c'est le plus gros gain de FPS dans GTA V.",
			"Réduis « Densité de population » et « Distance de mise à l'échelle » sur les grosses villes RP.",
			"Vide le cache FiveM si un serveur charge mal ou crashe au chargement.",
		},
	},
	{
		ID: "fortnite", Name: "Fortnite",
		Exes:      []string{"fortniteclient-win64-shipping.exe"},
		Installed: []string{`%LOCALAPPDATA%\FortniteGame`},
		Clean:     []cleanTarget{{"Logs et crashs Fortnite", []string{`%LOCALAPPDATA%\FortniteGame\Saved\Logs`, `%LOCALAPPDATA%\FortniteGame\Saved\Crashes`}}},
		Tips: []string{
			"Mode de rendu « Performance » : jusqu'à deux fois plus de FPS sur un PC modeste.",
			"Limite les FPS à la fréquence de ton écran pour des images plus régulières.",
			"Active NVIDIA Reflex ou AMD Anti-Lag dans les options vidéo.",
		},
	},
	{
		ID: "valorant", Name: "Valorant",
		Exes:      []string{"valorant-win64-shipping.exe"},
		Installed: []string{`%LOCALAPPDATA%\VALORANT`, `C:\Riot Games\VALORANT`},
		Clean:     []cleanTarget{{"Logs et crashs Valorant", []string{`%LOCALAPPDATA%\VALORANT\Saved\Logs`, `%LOCALAPPDATA%\VALORANT\Saved\Crashes`}}},
		Tips: []string{
			"Qualité des matériaux, textures et détails sur Basse : le jeu reste lisible et gagne des FPS.",
			"Désactive « Vignette » et limite les FPS dans les menus.",
			"Active NVIDIA Reflex « Activé + Boost » si ta carte le propose.",
		},
	},
	{
		ID: "cs2", Name: "Counter-Strike 2",
		Exes:      []string{"cs2.exe"},
		Installed: []string{`%PROGRAMFILES(X86)%\Steam\steamapps\common\Counter-Strike Global Offensive`},
		Tips: []string{
			"Active « Boost Player Contrast » et NVIDIA Reflex.",
			"Garde « Qualité des ombres » sur Moyenne pour voir les joueurs, le reste sur Bas.",
			"Le plein écran donne la latence la plus basse.",
		},
	},
	{
		ID: "roblox", Name: "Roblox",
		Exes:      []string{"robloxplayerbeta.exe"},
		Installed: []string{`%LOCALAPPDATA%\Roblox`},
		Clean:     []cleanTarget{{"Logs et cache Roblox", []string{`%LOCALAPPDATA%\Roblox\logs`, `%TEMP%\Roblox`}}},
		Tips: []string{
			"Passe la qualité graphique en manuel, entre 3 et 6 selon ton PC.",
			"Règle la fréquence d'images maximale sur celle de ton écran.",
		},
	},
	{
		ID: "minecraft", Name: "Minecraft",
		Exes:      []string{"minecraft.windows.exe", "javaw.exe"},
		NeedTitle: "Minecraft",
		Installed: []string{`%APPDATA%\.minecraft`},
		Clean:     []cleanTarget{{"Logs et rapports de crash", []string{`%APPDATA%\.minecraft\logs`, `%APPDATA%\.minecraft\crash-reports`}}},
		Tips: []string{
			"Installe le mod Sodium (Fabric) : souvent deux à trois fois plus de FPS.",
			"Alloue 4 à 6 Go de RAM dans le launcher, pas plus.",
			"Une distance d'affichage de 12 chunks suffit en multijoueur.",
		},
	},
}

func gameByID(id string) *game {
	for i := range games {
		if games[i].ID == id {
			return &games[i]
		}
	}
	return nil
}

// matchExe returns the game whose executable list matches exe (any case).
func matchExe(exe string) *game {
	e := strings.ToLower(exe)
	for i := range games {
		for _, x := range games[i].Exes {
			if x == e || (strings.HasSuffix(x, "*") && strings.HasPrefix(e, strings.TrimSuffix(x, "*"))) {
				return &games[i]
			}
		}
	}
	return nil
}

// expandPath replaces %VAR% with environment values.
func expandPath(p string) string {
	for {
		a := strings.Index(p, "%")
		if a < 0 {
			return p
		}
		b := strings.Index(p[a+1:], "%")
		if b < 0 {
			return p
		}
		name := p[a+1 : a+1+b]
		p = p[:a] + os.Getenv(name) + p[a+2+b:]
	}
}

func (g *game) installed() bool {
	for _, p := range g.Installed {
		if _, err := os.Stat(expandPath(p)); err == nil {
			return true
		}
	}
	return false
}

// ---------- sessions & history ----------

type session struct {
	Game, Name             string
	Start                  time.Time
	Secs                   int
	FPSAvg, FPSLow         float64
	CPUAvg, GPUAvg         float64
	CPUTempMax, GPUTempMax float64
	FPS                    []float64 // downsampled, <= 300 points
	Changed                []string  `json:",omitempty"` // tweaks switched on by Game Mode
}

type sessionRec struct {
	s                  session
	fps, low, cpu, gpu []float64
}

func newSessionRec(g *game, start time.Time) *sessionRec {
	return &sessionRec{s: session{Game: g.ID, Name: g.Name, Start: start}}
}

func (r *sessionRec) sample(m metrics) {
	if m.FPSOk {
		r.fps = append(r.fps, m.FPS)
		r.low = append(r.low, m.FPSLow)
	}
	r.cpu = append(r.cpu, m.CPU)
	r.gpu = append(r.gpu, m.GPU)
	r.s.CPUTempMax = math.Max(r.s.CPUTempMax, m.CPUTemp)
	r.s.GPUTempMax = math.Max(r.s.GPUTempMax, m.GPUTemp)
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func (r *sessionRec) finish(end time.Time) session {
	s := r.s
	s.Secs = int(end.Sub(s.Start).Seconds())
	s.FPSAvg, s.FPSLow = mean(r.fps), mean(r.low)
	s.CPUAvg, s.GPUAvg = mean(r.cpu), mean(r.gpu)
	step := max(1, (len(r.fps)+299)/300)
	for i := 0; i < len(r.fps); i += step {
		s.FPS = append(s.FPS, mean(r.fps[i:min(i+step, len(r.fps))]))
	}
	return s
}

type historyStore struct {
	mu   sync.Mutex
	path string
	S    []session
}

var hist = &historyStore{}

func (h *historyStore) load(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.path = path
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &h.S)
	}
}

func (h *historyStore) add(s session) {
	if s.Secs < 60 { // ignore launches that closed straight away
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.S = append(h.S, s)
	if len(h.S) > 100 {
		h.S = h.S[len(h.S)-100:]
	}
	if h.path != "" {
		b, _ := json.Marshal(h.S)
		os.MkdirAll(filepath.Dir(h.path), 0o755)
		if os.WriteFile(h.path+".tmp", b, 0o644) == nil {
			os.Rename(h.path+".tmp", h.path)
		}
	}
}

// list returns sessions newest first.
func (h *historyStore) list() []session {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := append([]session(nil), h.S...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}

func durStr(secs int) string {
	if secs < 3600 {
		return fmt.Sprintf("%d min", secs/60)
	}
	return fmt.Sprintf("%d h %02d", secs/3600, secs%3600/60)
}

// report is a text summary ready to paste on Discord.
func report(s session, cpu, gpu string) string {
	t := func(v float64) string {
		if v <= 0 {
			return "n/d"
		}
		return fmt.Sprintf("%.0f °C", v)
	}
	lines := []string{
		tr("Rapport Ardent Opti"),
		fmt.Sprintf("%s · %s · %s", s.Name, s.Start.Format("02/01/2006 15:04"), durStr(s.Secs)),
		fmt.Sprintf("%s : %s · %s", tr("PC"), cpu, gpu),
		fmt.Sprintf(tr("FPS moyen : %v · 1%% low : %v"), fmt.Sprintf("%.0f", s.FPSAvg), fmt.Sprintf("%.0f", s.FPSLow)),
		fmt.Sprintf(tr("CPU : %v %% en moyenne, %v max"), fmt.Sprintf("%.0f", s.CPUAvg), t(s.CPUTempMax)),
		fmt.Sprintf(tr("GPU : %v %% en moyenne, %v max"), fmt.Sprintf("%.0f", s.GPUAvg), t(s.GPUTempMax)),
	}
	return strings.Join(lines, "\n")
}
