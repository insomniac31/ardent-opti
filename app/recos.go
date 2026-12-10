package main

import (
	"fmt"
	"strings"
)

// sysFacts is everything the recommendations look at, gathered on Windows by gatherFacts.
type sysFacts struct {
	CurHz, MaxHz       uint32
	States             map[string]bool
	RAMGB, RAMUsedPct  float64
	DiskFreeGB, DiskGB float64
	CPUTemp, GPUTemp   float64
	StartupOn          int
	OnBattery          bool
	CPUName, GPUName   string
	GPUs               []string
	VRAMGB, StandbyGB  float64
	DriverDays         int // age of the GPU driver, 0 = unknown
}

type reco struct {
	ID     string `json:"id"`
	Level  string `json:"level"` // haute | moyenne | info
	Title  string `json:"title"`
	Desc   string `json:"desc"`
	Action string `json:"action"` // tweak:<id> | action:<name> | page:<id> | ""
	Label  string `json:"label"`
}

func buildRecos(f sysFacts) []reco {
	var r []reco
	add := func(id, lvl, title, desc, action, label string) {
		r = append(r, reco{id, lvl, title, desc, action, label})
	}
	gpu := strings.ToLower(f.GPUName)

	if f.MaxHz > f.CurHz && f.CurHz > 0 {
		add("hz", "haute", fmt.Sprintf("Ton écran tourne à %d Hz au lieu de %d Hz", f.CurHz, f.MaxHz),
			"Tu ne vois pas toutes les images que ton PC calcule. Gain de fluidité immédiat et gratuit.",
			"action:refresh", fmt.Sprintf("Passer à %d Hz", f.MaxHz))
	}
	if f.OnBattery {
		add("battery", "haute", "PC portable sur batterie",
			"Branche le chargeur : sur batterie, Windows et la carte graphique réduisent fortement les performances.", "", "")
	}
	if f.DiskGB > 0 && (f.DiskFreeGB < 20 || f.DiskFreeGB/f.DiskGB < 0.15) {
		add("disk", "haute", fmt.Sprintf("Disque C: presque plein (%.0f Go libres)", f.DiskFreeGB),
			"Un disque système plein ralentit Windows et les chargements. Nettoie les fichiers temporaires et la corbeille.",
			"page:clean", "Nettoyer")
	}
	if f.CPUTemp > 85 {
		add("cpuhot", "haute", fmt.Sprintf("Processeur trop chaud (%.0f °C)", f.CPUTemp),
			"Active le profil frais, vérifie que le ventirad tourne bien et dépoussière le PC.", "tweak:cool", "Activer le profil frais")
	}
	if f.GPUTemp > 83 {
		add("gpuhot", "haute", fmt.Sprintf("Carte graphique trop chaude (%.0f °C)", f.GPUTemp),
			"Dépoussière, améliore la circulation d'air du boîtier et limite les FPS dans tes jeux à la fréquence de ton écran.", "", "")
	}
	if f.DriverDays > 180 {
		add("driver", "moyenne", fmt.Sprintf("Pilote graphique vieux de %d mois", f.DriverDays/30),
			"Les nouveaux pilotes corrigent des bugs et ajoutent souvent des FPS dans les jeux récents.", "action:driver", "Page officielle")
	}
	if !f.States["power"] && !f.OnBattery {
		add("power", "moyenne", "Plan d'alimentation non optimisé",
			"Le processeur baisse sa fréquence pour économiser, ce qui crée des chutes de FPS.", "tweak:power", "Activer")
	}
	if !f.States["hags"] {
		add("hags", "moyenne", "Planification GPU accélérée désactivée",
			"Réduit la latence d'affichage sur les cartes récentes. Redémarrage nécessaire.", "tweak:hags", "Activer")
	}
	if !f.States["gamedvr"] {
		add("gamedvr", "moyenne", "Enregistrement Xbox actif en arrière-plan",
			"La Game Bar capture la vidéo en continu et utilise ton GPU.", "tweak:gamedvr", "Désactiver")
	}
	if f.RAMGB > 0 && f.RAMGB <= 8.5 {
		add("ram8", "moyenne", fmt.Sprintf("Seulement %.0f Go de RAM", f.RAMGB),
			"Ferme Chrome, Discord et les launchers avant de jouer. Passer à 16 Go est l'amélioration la plus rentable.", "page:procs", "Voir les processus")
	} else if f.RAMUsedPct > 80 {
		add("ramfull", "moyenne", fmt.Sprintf("RAM utilisée à %.0f %%", f.RAMUsedPct),
			"Des programmes en arrière-plan prennent la mémoire dont tes jeux ont besoin.", "page:procs", "Voir les processus")
	}
	if f.StartupOn > 8 {
		add("startup", "moyenne", fmt.Sprintf("%d applis se lancent au démarrage", f.StartupOn),
			"Elles ralentissent le démarrage et restent en fond pendant tes parties.", "page:clean", "Gérer")
	}
	if !f.States["gamemode"] {
		add("gamemode", "info", "Mode Jeu Windows désactivé", "Windows ne donne pas la priorité à tes jeux.", "tweak:gamemode", "Activer")
	}
	if !f.States["timer"] {
		add("timer", "info", "Timer haute précision inactif", "Réduit l'input lag et les micro-saccades.", "tweak:timer", "Activer")
	}
	if !f.States["mouseaccel"] {
		add("mouse", "info", "Accélération de la souris active", "Ta visée varie selon la vitesse de ton geste. Les joueurs FPS la désactivent.", "tweak:mouseaccel", "Désactiver")
	}
	if f.CPUTemp == 0 {
		add("lhm", "info", "Température CPU non mesurée",
			"Lance LibreHardwareMonitor avec le serveur web activé pour surveiller la chauffe du processeur.", "page:settings", "Voir comment")
	}
	if len(f.GPUs) > 1 {
		add("dualgpu", "info", fmt.Sprintf("Deux GPU détectés (%s)", strings.Join(f.GPUs, " + ")),
			"Force le GPU dédié pour tes jeux depuis la page Processus, menu de la ligne puis « GPU performant ».", "page:procs", "Ouvrir")
	} else if strings.Contains(gpu, "graphics") && !strings.Contains(gpu, "rx") || strings.Contains(gpu, "uhd") || strings.Contains(gpu, "iris") {
		add("igpu", "moyenne", "Tu joues sur une puce graphique intégrée",
			"Vise une résolution de 720p à 900p, les réglages bas et active le FSR dans les jeux qui le proposent.", "", "")
	}
	switch {
	case strings.Contains(gpu, "radeon") || strings.Contains(gpu, "rx "):
		add("amd", "info", "Carte AMD : active Anti-Lag et Radeon Chill",
			"Dans AMD Software, Anti-Lag réduit l'input lag et Chill limite les FPS dans les menus pour baisser la chaleur.", "", "")
	case strings.Contains(gpu, "geforce") || strings.Contains(gpu, "rtx") || strings.Contains(gpu, "gtx"):
		add("nvidia", "info", "Carte NVIDIA : active Reflex et le mode faible latence",
			"Reflex dans les jeux compatibles, et « Mode faible latence : Activé » dans le panneau de configuration NVIDIA.", "", "")
	}
	if f.VRAMGB > 0 && f.VRAMGB <= 4.5 {
		add("vram", "info", fmt.Sprintf("%.0f Go de mémoire vidéo", f.VRAMGB),
			"Baisse d'abord la qualité des textures : c'est le réglage qui consomme le plus de VRAM.", "", "")
	}
	if f.RAMGB > 0 && f.StandbyGB > f.RAMGB*0.4 {
		add("standby", "info", fmt.Sprintf("%.1f Go de mémoire en attente", f.StandbyGB),
			"Vider la mémoire en attente peut réduire les saccades dans certains jeux.", "action:purge", "Vider")
	}
	return r
}

func recoScore(r []reco) int {
	s := 100
	for _, x := range r {
		switch x.Level {
		case "haute":
			s -= 15
		case "moyenne":
			s -= 7
		case "info":
			s -= 2
		}
	}
	return max(s, 5)
}
