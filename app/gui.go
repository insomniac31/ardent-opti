package main

import (
	"ardent/ngui"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Native UI of Ardent Opti: every page draws into an ngui.Canvas.

type N = ngui.Rect

var (
	cBlack = ngui.Bg
	cS1    = ngui.S1
	cS2    = ngui.S2
	cS3    = ngui.S3
	cLn    = ngui.Line
	cLn2   = ngui.Line2
	cW     = ngui.White
	cMut   = ngui.Muted
	cDimm  = ngui.Dim
	cOk    = ngui.Good
	cWa    = ngui.Warn
	cKo    = ngui.Bad
)

const sideW = 236.0

type toast struct {
	msg   string
	err   bool
	until time.Time
}

type modal struct {
	title, text, yes string
	onYes            func()
}

type ui struct {
	be                    backend
	page                  string
	scroll                map[string]float64
	maxScroll             float64
	st                    uiState
	hist                  [5][]float64
	tweaks                []tweakView
	profile, restorePoint string
	recos                 []reco
	score                 int
	recosLoaded           bool
	clean                 map[string]int64
	starts                []startItem
	procs                 []procGroup
	query, sortBy         string
	cfg, saved            config
	cfgInit               bool
	corner                string
	focus, listening      string
	drag                  string
	sliders               map[string]N
	busy                  map[string]bool
	toasts                []toast
	modal                 *modal
	tick                  int
	w, h                  float64
	more                  // 0.5 state (gui2.go)
	appsState             // 0.6 state (gui3.go)
}

func newUI(be backend) *ui {
	u := &ui{be: be, page: "dash", scroll: map[string]float64{}, busy: map[string]bool{}, sliders: map[string]N{}, sortBy: "cpu"}
	u.anim = map[string]float64{}
	easeFn = u.ease
	u.st = be.State()
	u.adoptConfig()
	setLang(u.st.Config.Lang)
	u.showOnboarding = !u.st.Config.Onboarded
	if u.st.Config.AutoUpdate {
		u.checkUpdate(false)
	}
	u.onShow()
	return u
}

// ---------- data loading (work runs off the UI thread) ----------

func (u *ui) async(key string, work func() func()) {
	if u.busy[key] {
		return
	}
	u.busy[key] = true
	ngui.Invalidate()
	go func() {
		done := work()
		ngui.Post(func() {
			delete(u.busy, key)
			if done != nil {
				done()
			}
			ngui.Invalidate()
		})
	}()
}

func (u *ui) toast(msg string, err bool) {
	d := 3500 * time.Millisecond
	if err {
		d = 7 * time.Second
	}
	u.toasts = append(u.toasts, toast{msg, err, time.Now().Add(d)})
	if len(u.toasts) > 3 {
		u.toasts = u.toasts[1:]
	}
	ngui.Invalidate()
}

func (u *ui) result(okMsg string, err error) {
	if err != nil {
		u.toast(err.Error(), true)
	} else if okMsg != "" {
		u.toast(okMsg, false)
	}
}

func (u *ui) loadTweaks() {
	u.async("load:tweaks", func() func() {
		t, p, rp := u.be.Tweaks()
		return func() { u.tweaks, u.profile, u.restorePoint = t, p, rp }
	})
}

func (u *ui) loadRecos() {
	u.async("load:recos", func() func() {
		s, r := u.be.Recos()
		return func() { u.score, u.recos, u.recosLoaded = s, r, true }
	})
}

func (u *ui) loadClean() {
	u.async("load:clean", func() func() {
		sz, st := u.be.CleanSizes(), u.be.StartupApps()
		sort.Slice(st, func(i, j int) bool { return strings.ToLower(st[i].Name) < strings.ToLower(st[j].Name) })
		return func() { u.clean, u.starts = sz, st }
	})
}

func (u *ui) loadProcs() {
	u.async("load:procs", func() func() {
		p := u.be.Procs()
		return func() { u.procs = p }
	})
}

func (u *ui) onShow() {
	u.loadTweaks()
	u.loadRecos()
	switch u.page {
	case "clean":
		u.loadClean()
	case "procs":
		u.loadProcs()
	}
	u.onShow2()
}

func (u *ui) adoptConfig() {
	if !u.cfgInit {
		u.cfg, u.saved, u.cfgInit = u.st.Config, u.st.Config, true
		return
	}
	if u.st.Config != u.saved { // changed elsewhere (hotkey, overlay moved)
		if u.cfg == u.saved {
			u.cfg = u.st.Config
		}
		u.saved = u.st.Config
	}
}

func (u *ui) dirty() bool { return u.cfg != u.saved || u.corner != "" }

func (u *ui) confirm(title, text, yes string, f func()) {
	u.modal = &modal{title, text, yes, f}
	ngui.Invalidate()
}

func (u *ui) go_(page string) {
	if page != u.page {
		u.anim["slide"] = 22 // content slides up into place
	}
	u.page, u.focus, u.listening = page, "", ""
	u.onShow()
	ngui.Invalidate()
}

// ---------- events ----------

func (u *ui) Handle(e ngui.Event) {
	switch e.Kind {
	case ngui.EvTick:
		u.onTick()
	case ngui.EvWheel:
		if u.modal == nil {
			u.scroll[u.page] = math.Max(0, math.Min(u.maxScroll, u.scroll[u.page]-e.Delta*70))
			ngui.Invalidate()
		}
	case ngui.EvDown:
		if strings.HasPrefix(e.ID, "sl:") {
			u.drag = e.ID
			u.slide(e.X)
		}
	case ngui.EvMove:
		if u.drag != "" {
			u.slide(e.X)
		}
	case ngui.EvUp:
		u.drag = ""
	case ngui.EvKey, ngui.EvChar, ngui.EvPaste:
		u.key(e)
	case ngui.EvClick:
		u.click(e.ID)
	}
}

func (u *ui) onTick() {
	u.tick++
	u.st = u.be.State()
	u.adoptConfig()
	m := u.st.M
	fps := 0.0
	if m.FPSOk {
		fps = m.FPS
	}
	ping := 0.0
	if m.PingOk {
		ping = m.Ping
	}
	for i, v := range []float64{fps, m.CPU, m.GPU, float64(m.RAMPct), ping} {
		u.hist[i] = append(u.hist[i], v)
		if len(u.hist[i]) > 60 {
			u.hist[i] = u.hist[i][1:]
		}
	}
	now := time.Now()
	for len(u.toasts) > 0 && now.After(u.toasts[0].until) {
		u.toasts = u.toasts[1:]
	}
	if u.page == "procs" && u.tick%2 == 0 {
		u.loadProcs()
	}
	if u.page == "dash" && u.tick%20 == 0 {
		u.loadRecos()
	}
	if u.st.Config.AutoUpdate && u.tick%(6*3600) == 0 {
		u.checkUpdate(false)
	}
	ngui.Invalidate()
}

func (u *ui) slide(x float64) {
	r, ok := u.sliders[u.drag]
	if !ok {
		return
	}
	switch u.drag {
	case "sl:opacity":
		u.cfg.Opacity = uint32(ngui.SliderValue(r, x, 30, 100, 5))
	case "sl:alertCpu":
		u.cfg.AlertCPU = uint32(ngui.SliderValue(r, x, 60, 105, 1))
	case "sl:alertGpu":
		u.cfg.AlertGPU = uint32(ngui.SliderValue(r, x, 60, 105, 1))
	}
	ngui.Invalidate()
}

func (u *ui) key(e ngui.Event) {
	if u.modal != nil {
		if e.Kind == ngui.EvKey && e.Key == 27 {
			u.modal = nil
		} else if e.Kind == ngui.EvKey && e.Key == 13 {
			u.click("modal:yes")
		}
		ngui.Invalidate()
		return
	}
	if u.listening != "" && e.Kind == ngui.EvKey {
		switch k := e.Key; {
		case k == 16 || k == 17 || k == 18 || k == 91 || k == 92:
			return
		case k == 27:
			u.listening = ""
		case e.Mods == 0 && !(k >= 0x70 && k <= 0x87):
			u.toast("Ajoute Ctrl ou Alt à la touche (ou utilise une touche F)", true)
		default:
			f := 0
			if e.Mods&ngui.ModShift != 0 {
				f |= hkfShift
			}
			if e.Mods&ngui.ModCtrl != 0 {
				f |= hkfCtrl
			}
			if e.Mods&ngui.ModAlt != 0 {
				f |= hkfAlt
			}
			v := uint32(f<<8 | k)
			switch u.listening {
			case "key:HkToggle":
				u.cfg.HkToggle = v
			case "key:HkMove":
				u.cfg.HkMove = v
			case "key:HkQuit":
				u.cfg.HkQuit = v
			}
			u.listening = ""
		}
		ngui.Invalidate()
		return
	}
	if u.shortcut(e) {
		ngui.Invalidate()
		return
	}
	switch u.focus {
	case "field:host":
		v, done := ngui.EditKey(u.cfg.PingHost, e, 120)
		u.cfg.PingHost = v
		if done {
			u.focus = ""
		}
	case "field:search":
		v, done := ngui.EditKey(u.query, e, 60)
		u.query = v
		if done {
			u.focus = ""
		}
	case "field:appsearch":
		v, done := ngui.EditKey(u.appQuery, e, 60)
		u.appQuery = v
		if done {
			u.focus = ""
		}
	}
	ngui.Invalidate()
}

func (u *ui) click(id string) {
	if u.modal != nil {
		switch id {
		case "modal:yes":
			f := u.modal.onYes
			u.modal = nil
			f()
		case "modal:no", "":
			u.modal = nil
		}
		ngui.Invalidate()
		return
	}
	if u.showOnboarding && !strings.HasPrefix(id, "ob:") {
		return
	}
	if !strings.HasPrefix(id, "field:") {
		u.focus = ""
	}
	if !strings.HasPrefix(id, "key:") {
		u.listening = ""
	}
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "nav", "goto":
		u.go_(arg)
	case "prof":
		u.askProfile(arg)
	case "optimize":
		u.askProfile("performance")
	case "tw":
		u.toggleTweak(arg)
	case "act":
		u.action(arg)
	case "reco":
		u.doReco(arg)
	case "start":
		u.toggleStartup(arg)
	case "proc":
		u.procMenu(arg)
	case "sort":
		u.sortBy = arg
	case "field":
		u.focus = id
	case "key":
		u.listening = id
	case "sec":
		var bit uint32
		fmt.Sscan(arg, &bit)
		u.cfg.Hidden ^= bit
	case "corner":
		if u.corner == arg {
			u.corner = ""
		} else {
			u.corner = arg
		}
	case "chip":
		u.cfg.PingHost = arg
	case "ovOn":
		c := u.saved
		c.OverlayOn = !c.OverlayOn
		u.cfg.OverlayOn = c.OverlayOn
		u.result("", u.be.SaveConfig(c, ""))
	case "ovMove":
		u.be.Overlay("lock")
	case "alertSw":
		u.cfg.TempAlert = !u.cfg.TempAlert
	case "autostart":
		on := !u.st.Startup
		u.async("autostart", func() func() {
			err := u.be.SetAutoStart(on)
			return func() {
				u.result(map[bool]string{true: "Ardent Opti se lancera avec Windows", false: "Lancement automatique désactivé"}[on], err)
				u.st = u.be.State()
			}
		})
	case "save":
		if err := u.be.SaveConfig(u.cfg, u.corner); err != nil {
			u.toast(err.Error(), true)
		} else {
			u.corner = ""
			u.st = u.be.State()
			u.cfg, u.saved = u.st.Config, u.st.Config
			u.toast("Enregistré", false)
		}
	case "reset":
		u.cfg, u.corner = u.saved, ""
	case "restoreall":
		u.confirm("Tout restaurer ?", "Toutes les optimisations sont annulées et Windows revient à ses réglages d'avant Ardent Opti.", "Restaurer", func() {
			u.runAction("restoreall")
		})
	case "quit":
		u.confirm("Quitter Ardent Opti ?", "L'overlay et le timer haute précision s'arrêtent. Tes optimisations Windows restent actives.", "Quitter", func() {
			u.be.Overlay("quit")
		})
	case "rescan":
		u.loadRecos()
	case "cleanscan":
		u.loadClean()
	default:
		u.click2(kind, arg)
	}
	ngui.Invalidate()
}

var profileNames = map[string]string{"performance": "Performance", "equilibre": "Équilibré", "frais": "Frais"}

func (u *ui) askProfile(name string) {
	if name == u.profile && name != "performance" {
		return
	}
	u.confirm("Appliquer le profil "+profileNames[name]+" ?",
		"Tes réglages Windows d'origine sont sauvegardés et tu peux tout restaurer à tout moment. La première fois, un point de restauration Windows est créé (jusqu'à 30 secondes).",
		"Appliquer", func() {
			u.async("prof:"+name, func() func() {
				reboot, err := u.be.ApplyProfile(name)
				return func() {
					msg := "Profil " + profileNames[name] + " appliqué"
					if reboot {
						msg += ". Redémarre le PC pour tout activer."
					}
					u.result(msg, err)
					u.loadTweaks()
					u.loadRecos()
				}
			})
		})
}

func (u *ui) toggleTweak(id string) {
	for i, t := range u.tweaks {
		if t.ID != id {
			continue
		}
		on := !t.On
		u.tweaks[i].On = on
		u.async("tw:"+id, func() func() {
			reboot, err := u.be.SetTweak(id, on)
			return func() {
				msg := ""
				if reboot {
					msg = "Redémarre le PC pour appliquer « " + t.Title + " »"
				}
				u.result(msg, err)
				u.loadTweaks()
			}
		})
	}
}

var actionConfirm = map[string][3]string{
	"recycle": {"Vider la corbeille ?", "Les fichiers seront supprimés définitivement.", "Vider"},
	"refresh": {"Changer la fréquence de l'écran ?", "L'écran va clignoter une seconde. Si l'image ne revient pas, attends 15 secondes : Windows annule tout seul.", "Changer"},
}

func (u *ui) action(name string) {
	if c, ok := actionConfirm[name]; ok {
		u.confirm(c[0], c[1], c[2], func() { u.runAction(name) })
		return
	}
	u.runAction(name)
}

func (u *ui) runAction(name string) {
	if name == "restorepoint" {
		u.toast("Création du point de restauration, patiente quelques secondes…", false)
	}
	u.async("act:"+name, func() func() {
		msg, err := u.be.Action(name)
		return func() {
			u.result(msg, err)
			if u.page == "clean" {
				u.loadClean()
			}
			if name == "restoreall" || name == "refresh" {
				u.loadTweaks()
				u.loadRecos()
			}
		}
	})
}

func (u *ui) doReco(idx string) {
	var i int
	fmt.Sscan(idx, &i)
	if i < 0 || i >= len(u.recos) {
		return
	}
	r := u.recos[i]
	kind, arg, _ := strings.Cut(r.Action, ":")
	switch kind {
	case "page":
		u.go_(arg)
	case "action":
		u.action(arg)
	case "tweak":
		u.async("reco:"+idx, func() func() {
			reboot, err := u.be.SetTweak(arg, true)
			return func() {
				msg := "Réglage appliqué"
				if reboot {
					msg += ". Redémarre le PC pour l'activer."
				}
				u.result(msg, err)
				u.loadRecos()
				u.loadTweaks()
			}
		})
	}
}

func (u *ui) toggleStartup(idx string) {
	var i int
	fmt.Sscan(idx, &i)
	if i < 0 || i >= len(u.starts) {
		return
	}
	it := u.starts[i]
	on := !it.Enabled
	u.starts[i].Enabled = on
	u.async("start:"+idx, func() func() {
		err := u.be.SetStartupApp(it.Src, it.Name, on)
		return func() {
			if err != nil {
				u.starts[i].Enabled = !on
			}
			u.result(it.Name+map[bool]string{true: " se lancera au démarrage", false: " ne se lancera plus au démarrage"}[on], err)
		}
	})
}

func (u *ui) procMenu(name string) {
	var p *procGroup
	for i := range u.procs {
		if u.procs[i].Name == name {
			p = &u.procs[i]
		}
	}
	if p == nil {
		return
	}
	prios := []string{"haute", "supérieure", "normale", "inférieure", "basse"}
	items := []ngui.MenuItem{}
	for i, pr := range prios {
		items = append(items, ngui.MenuItem{ID: i + 1, Label: "Priorité " + pr, Checked: p.Priority == pr, Disabled: p.Protected})
	}
	gpu := "Utiliser le GPU performant"
	if p.GPUPref {
		gpu = "Laisser Windows choisir le GPU"
	}
	items = append(items, ngui.MenuItem{Sep: true}, ngui.MenuItem{ID: 10, Label: gpu, Disabled: p.Path == ""},
		ngui.MenuItem{Sep: true}, ngui.MenuItem{ID: 20, Label: "Fermer " + p.Name, Disabled: p.Protected})
	sel := ngui.Menu(items)
	run := func(op, val string) {
		u.async("proc:"+name, func() func() {
			msg, err := u.be.ProcAction(name, op, val)
			return func() { u.result(msg, err); u.loadProcs() }
		})
	}
	switch {
	case sel >= 1 && sel <= 5:
		run("prio", prios[sel-1])
	case sel == 10:
		run("gpu", map[bool]string{true: "off", false: "on"}[p.GPUPref])
	case sel == 20:
		u.confirm("Fermer "+name+" ?", "Le travail non enregistré dans ce programme sera perdu.", "Fermer", func() { run("kill", "") })
	}
}

// ---------- painting ----------

func (u *ui) Paint(c *ngui.Canvas, w, h float64) {
	u.w, u.h = w, h
	c.Tr = tr
	u.sliders = map[string]N{}
	u.sidebar(c, h)
	area := N{sideW, 0, w - sideW, h}
	c.Clip(area)
	c.OffY = -u.scroll[u.page] + u.ease("slide", 0)
	x, cw := sideW+40, w-sideW-80
	var bottom float64
	switch u.page {
	case "dash":
		bottom = u.pageDash(c, x, cw)
	case "recos":
		bottom = u.pageRecos(c, x, cw)
	case "opti":
		bottom = u.pageOpti(c, x, cw)
	case "clean":
		bottom = u.pageClean(c, x, cw)
	case "procs":
		bottom = u.pageProcs(c, x, cw)
	case "overlay":
		bottom = u.pageOverlay(c, x, cw)
	case "settings":
		bottom = u.pageSettings(c, x, cw)
	case "games":
		bottom = u.pageGames(c, x, cw)
	case "network":
		bottom = u.pageNetwork(c, x, cw)
	case "bench":
		bottom = u.pageBench(c, x, cw)
	case "history":
		bottom = u.pageHistory(c, x, cw)
	case "apps":
		bottom = u.pageApps(c, x, cw)
	}
	c.OffY = 0
	c.Unclip()
	u.maxScroll = math.Max(0, bottom+90-h)
	if u.scroll[u.page] > u.maxScroll {
		u.scroll[u.page] = u.maxScroll
	}
	if u.maxScroll > 0 { // thin scrollbar
		th := h * h / (h + u.maxScroll)
		ty := (h - th) * u.scroll[u.page] / u.maxScroll
		c.Fill(N{w - 6, ty + 4, 3, th - 8}, 2, cLn2)
	}
	if u.dirty() && (u.page == "overlay" || u.page == "settings") {
		u.saveBar(c, w, h)
	}
	if u.appsBarShown() {
		u.appsBar(c, w, h)
	}
	if u.showOnboarding {
		u.paintOnboarding(c, w, h)
	}
	u.paintToasts(c, w, h)
	if u.modal != nil {
		u.paintModal(c, w, h)
	}
}

func logo(c *ngui.Canvas, x, y, s float64) {
	k := s / 64
	c.Box(N{x, y, s, s}, 14*k, cBlack, ngui.RGB(51, 51, 51))
	c.PolyFill([]float64{x + 32*k, y + 10*k, x + 52*k, y + 52*k, x + 43*k, y + 52*k, x + 32*k, y + 28*k, x + 21*k, y + 52*k, x + 12*k, y + 52*k}, cW)
	c.Fill(N{x + 24*k, y + 38*k, 17 * k, 5 * k}, 0, cW)
	c.Fill(N{x + 45*k, y + 38*k, 9 * k, 3 * k}, 0, cW)
}

var navItems = [][3]string{
	{"dash", "home", "Tableau de bord"}, {"recos", "star", "Recommandations"}, {"opti", "bolt", "Optimisations"},
	{"games", "game", "Jeux"}, {"network", "globe", "Réseau"}, {"clean", "broom", "Nettoyage"}, {"apps", "apps", "Applications"}, {"procs", "list", "Processus"},
	{"bench", "gauge", "Benchmark"}, {"history", "clock", "Historique"}, {"overlay", "layers", "Overlay en jeu"}, {"settings", "gear", "Paramètres"},
}

func (u *ui) sidebar(c *ngui.Canvas, h float64) {
	c.Fill(N{sideW - 1, 0, 1, h}, 0, cLn)
	logo(c, 24, 24, 34)
	c.Text(N{68, 24, 160, 20}, "Ardent Opti", 16, 700, cW, ngui.AlignLeft)
	c.Text(N{68, 43, 160, 16}, "Optimiseur PC", 12, 400, cDimm, ngui.AlignLeft)
	y := 88.0
	for _, it := range navItems {
		r := N{14, y, sideW - 28, 38}
		id := "nav:" + it[0]
		active := u.page == it[0]
		col := cMut
		if active {
			c.Fill(r, 9, cS3)
			col = cW
		} else if c.IsHover(id) {
			c.Fill(r, 9, cS2)
			col = cW
		}
		c.Icon(it[1], r.X+12, r.Y+10, 18, col)
		c.Text(N{r.X + 42, r.Y, r.W - 80, r.H}, it[2], 14, 400, col, ngui.AlignLeft)
		if it[0] == "recos" && len(u.recos) > 0 {
			label := fmt.Sprint(len(u.recos))
			bw := c.TW(label, 11, 700) + 14
			c.Fill(N{r.Right() - bw - 10, r.Y + 10, bw, 18}, 9, cW)
			c.Text(N{r.Right() - bw - 10, r.Y + 10, bw, 18}, label, 11, 700, cBlack, ngui.AlignCenter)
		}
		c.HitArea(r, id)
		y += 40
	}
	c.Sep(24, h-74, sideW-48)
	dot := cOk
	status := "Mesures actives"
	if !u.st.Admin {
		dot, status = cWa, "Mode limité (pas admin)"
	}
	if u.st.Game != "" {
		status = fmt.Sprintf("En jeu : %s", u.st.Game)
	}
	c.Circle(30, h-50, 3.5, dot, 0, 0)
	c.Text(N{42, h - 60, sideW - 60, 20}, status, 12.5, 400, cMut, ngui.AlignLeft)
	c.Text(N{24, h - 38, sideW - 48, 18}, u.st.GPU, 12, 400, cDimm, ngui.AlignLeft)
}

func header(c *ngui.Canvas, x, cw float64, title, sub string) float64 {
	c.Text(N{x, 30, cw * .7, 34}, title, 26, 600, cW, ngui.AlignLeft)
	if sub != "" {
		c.Text(N{x, 66, cw * .75, 20}, sub, 14, 400, cMut, ngui.AlignLeft)
	}
	return 112
}

func sectionTitle(c *ngui.Canvas, x, y float64, t string) float64 {
	c.Text(N{x, y, 400, 20}, t, 13, 600, cMut, ngui.AlignLeft)
	return y + 30
}

// ----- dashboard -----

func spark(c *ngui.Canvas, r N, vals []float64, maxV float64) {
	n := len(vals)
	if n < 2 {
		return
	}
	m := maxV
	for _, v := range vals {
		m = math.Max(m, v)
	}
	if m <= 0 {
		m = 1
	}
	pts := make([]float64, 0, 2*n+4)
	for i, v := range vals {
		x := r.X + r.W - float64(n-1-i)*r.W/59
		pts = append(pts, x, r.Bottom()-2-v/m*(r.H-4))
	}
	fill := append(append([]float64{}, pts...), r.Right(), r.Bottom(), pts[0], r.Bottom())
	c.PolyFill(fill, cW.Alpha(18))
	c.Poly(pts, cW, 1.6)
}

func uiLevel(v, good, warn float64, higher bool) ngui.Color {
	if !higher {
		v, good, warn = -v, -good, -warn
	}
	switch {
	case v >= good:
		return cOk
	case v >= warn:
		return cWa
	}
	return cKo
}

func (u *ui) pageDash(c *ngui.Canvas, x, cw float64) float64 {
	m := u.st.M
	hwl := []string{}
	for _, s := range []string{u.st.CPU, u.st.GPU} {
		if s != "" {
			hwl = append(hwl, s)
		}
	}
	if m.RAMTotal > 0 {
		hwl = append(hwl, tr(fmt.Sprintf("%.0f Go de RAM", m.RAMTotal)))
	}
	if m.W > 0 {
		hwl = append(hwl, fmt.Sprintf("%d×%d @ %d Hz", m.W, m.H, m.Hz))
	}
	y := header(c, x, cw, "Tableau de bord", strings.Join(hwl, "  ·  "))
	y = u.updateBanner(c, x, y, cw)

	// hero
	hero := N{x, y, cw, 172}
	c.Card(hero)
	cx, cy := x+30+64, y+86
	c.Circle(cx, cy, 52, 0, cS3, 9)
	if u.recosLoaded {
		score := u.ease("score", float64(u.score))
		c.Arc(cx, cy, 52, 9, -90, 360*score/100, cW)
		c.Text(N{cx - 50, cy - 26, 100, 40}, fmt.Sprintf("%.0f", score), 36, 700, cW, ngui.AlignCenter)
	} else {
		c.Text(N{cx - 50, cy - 26, 100, 40}, "…", 36, 700, cDimm, ngui.AlignCenter)
	}
	c.Text(N{cx - 50, cy + 12, 100, 18}, "sur 100", 12, 400, cDimm, ngui.AlignCenter)
	tx := x + 30 + 128 + 34
	bw := c.ButtonW("Tout optimiser", true) + 12
	tw := cw - (tx - x) - bw - 50
	title, desc := "Analyse de ton PC…", "Ardent Opti vérifie tes réglages Windows, ton écran, ta mémoire et tes températures."
	if u.recosLoaded {
		switch {
		case u.score >= 90:
			title = "Ton PC est bien optimisé"
		case u.score >= 65:
			title = "Quelques améliorations possibles"
		default:
			title = "Ton PC peut aller plus vite"
		}
		desc = "Aucune recommandation pour le moment."
		if n := len(u.recos); n > 0 {
			desc = fmt.Sprintf("%d recommandation%s pour ta configuration. « Tout optimiser » applique le profil Performance.", n, map[bool]string{true: "s"}[n > 1])
		}
	}
	c.Text(N{tx, y + 30, tw, 26}, title, 19, 600, cW, ngui.AlignLeft)
	c.Para(N{tx, y + 60, tw, 40}, desc, 14, cMut)
	// segmented profile control
	sx, sy := tx, y+112
	segs := []string{"performance", "equilibre", "frais"}
	total := 6.0
	for _, s := range segs {
		total += c.TW(profileNames[s], 14, 600) + 32
	}
	c.Box(N{sx, sy, total, 38}, 10, cS2, cLn)
	px := sx + 3
	for _, s := range segs {
		sw := c.TW(profileNames[s], 14, 600) + 32
		r := N{px, sy + 3, sw, 32}
		id := "prof:" + s
		col := cMut
		if u.profile == s {
			c.Fill(r, 8, cW)
			col = cBlack
		} else if c.IsHover(id) {
			col = cW
		}
		if u.busy[id] {
			col = col.Alpha(110)
		}
		c.Text(r, profileNames[s], 14, 600, col, ngui.AlignCenter)
		if !u.busy[id] {
			c.HitArea(r, id)
		}
		px += sw
	}
	c.Button(N{hero.Right() - bw - 30, y + 62, bw, 48}, "optimize", "Tout optimiser", "bolt", ngui.BtnPrimary, u.busy["prof:performance"])
	y += 172 + 30

	// live tiles
	y = sectionTitle(c, x, y, "En direct")
	tw2 := (cw - 4*12) / 5
	type tile struct {
		icon, label, val, unit string
		meta                   []string
		col                    ngui.Color
		hist                   []float64
		max                    float64
	}
	proc := "Jeu au premier plan"
	if m.Proc != "" && m.Proc != "-" {
		proc = m.Proc
	}
	tiles := []tile{
		{"game", proc, "–", "", []string{map[bool]string{true: "Lance un jeu DirectX", false: "Relance en administrateur"}[u.st.Admin]}, cW, u.hist[0], 0},
		{"cpu", "Processeur", fmt.Sprintf("%.0f", m.CPU), "%", []string{fmt.Sprintf("%.2f GHz", m.CPUGHz), tempStr(m.CPUTemp), fmt.Sprintf("cœur max %.0f %%", m.CPUCore)}, uiLevel(m.CPU, 70, 90, false), u.hist[1], 100},
		{"gpu", "Carte graphique", fmt.Sprintf("%.0f", m.GPU), "%", []string{fmt.Sprintf("VRAM %.1f/%.0f Go", m.VRAM, m.VRAMTotal), tempStr(m.GPUTemp)}, uiLevel(m.GPU, 70, 90, false), u.hist[2], 100},
		{"ram", "Mémoire", fmt.Sprintf("%.1f", m.RAMUsed), fmt.Sprintf("/ %.0f Go", m.RAMTotal), []string{fmt.Sprintf("%d %% utilisés", m.RAMPct)}, uiLevel(float64(m.RAMPct), 75, 90, false), u.hist[3], 100},
		{"net", "Réseau", "–", "", []string{"Ping vers " + m.PingHost + "…", fmt.Sprintf("↓ %.1f  ↑ %.1f Mb/s", m.NetDown, m.NetUp)}, cW, u.hist[4], 60},
	}
	if m.FPSOk {
		tiles[0].val, tiles[0].unit, tiles[0].col = fmt.Sprintf("%.0f", m.FPS), "fps", uiLevel(m.FPS, 60, 30, true)
		tiles[0].meta = []string{fmt.Sprintf("1%% low %.0f", m.FPSLow), fmt.Sprintf("%.1f ms", m.FrameMs)}
	}
	if m.PingOk {
		tiles[4].val, tiles[4].unit, tiles[4].col = fmt.Sprintf("%.0f", m.Ping), "ms", uiLevel(m.Ping, 50, 100, false)
		tiles[4].meta[0] = fmt.Sprintf("jitter %.1f ms", m.Jitter)
	}
	for i, t := range tiles {
		r := N{x + float64(i)*(tw2+12), y, tw2, 168}
		c.Card(r)
		c.Icon(t.icon, r.X+18, r.Y+17, 18, cMut)
		c.Text(N{r.X + 44, r.Y + 15, r.W - 58, 22}, t.label, 13, 400, cMut, ngui.AlignLeft)
		vw := c.TW(t.val, 30, 600)
		c.Text(N{r.X + 18, r.Y + 44, vw + 6, 40}, t.val, 30, 600, t.col, ngui.AlignLeft)
		if t.unit != "" {
			c.Text(N{r.X + 22 + vw, r.Y + 56, r.W - vw - 30, 24}, t.unit, 14, 400, cMut, ngui.AlignLeft)
		}
		for j, s := range t.meta {
			c.Text(N{r.X + 18, r.Y + 88 + float64(j)*17, r.W - 30, 17}, s, 12, 400, cMut, ngui.AlignLeft)
		}
		spark(c, N{r.X + 18, r.Y + 128, r.W - 36, 30}, t.hist, t.max)
	}
	y += 168 + 30

	y = sectionTitle(c, x, y, "Actions rapides")
	qa := [][4]string{
		{"act:purge", "ram", "Vider la RAM", "Libère la mémoire en attente"},
		{"goto:clean", "broom", "Nettoyer le PC", "Temporaires, shaders, corbeille"},
		{"act:dns", "net", "Vider le cache DNS", "Si un serveur ne répond plus"},
		{"act:restorepoint", "shield", "Point de restauration", "Sauvegarde Windows"},
	}
	qw := (cw - 3*14) / 4
	for i, q := range qa {
		r := N{x + float64(i)*(qw+14), y, qw, 108}
		fill, border := cS1, cLn
		if c.IsHover(q[0]) {
			fill, border = cS2, ngui.RGB(58, 58, 58)
		}
		c.Box(r, 12, fill, border)
		col := cW
		if u.busy[q[0]] {
			col = cDimm
		}
		c.Icon(q[1], r.X+20, r.Y+20, 20, col)
		c.Text(N{r.X + 20, r.Y + 50, r.W - 40, 22}, q[2], 14, 600, col, ngui.AlignLeft)
		sub := q[3]
		if u.busy[q[0]] {
			sub = "En cours…"
		}
		c.Text(N{r.X + 20, r.Y + 72, r.W - 40, 20}, sub, 12.5, 400, cMut, ngui.AlignLeft)
		if !u.busy[q[0]] {
			c.HitArea(r, q[0])
		}
	}
	return y + 108
}

func tempStr(t float64) string {
	if t <= 0 {
		return "Temp. n/d"
	}
	return fmt.Sprintf("%.0f °C", t)
}

// ----- generic list rows -----

type row struct {
	icon, title, desc, warn string
	tags                    []string
	right                   func(c *ngui.Canvas, r N) // draws controls in the right area
	rightW                  float64
	bar                     ngui.Color // left level bar (recos)
	minH                    float64
}

func (u *ui) rowsCard(c *ngui.Canvas, x, y, w float64, rows []row) float64 {
	if len(rows) == 0 {
		return y
	}
	heights := make([]float64, len(rows))
	total := 0.0
	for i, r := range rows {
		tx := 22.0
		if r.icon != "" {
			tx += 34
		}
		if r.bar != 0 {
			tx += 14
		}
		dw := w - tx - r.rightW - 40
		h := 18.0 + 22
		if r.desc != "" {
			h += float64(len(c.Lines(r.desc, 13, 400, dw))) * 13 * 1.45
		}
		if r.warn != "" {
			h += 19
		}
		heights[i] = math.Max(h+8, math.Max(66, r.minH))
		total += heights[i]
	}
	c.Card(N{x, y, w, total})
	cy := y
	for i, r := range rows {
		h := heights[i]
		if i > 0 {
			c.Sep(x, cy, w)
		}
		tx := x + 22
		if r.bar != 0 {
			c.Fill(N{tx, cy + 16, 4, h - 32}, 2, r.bar)
			tx += 18
		}
		if r.icon != "" {
			c.Icon(r.icon, tx, cy+(h-20)/2, 20, cMut)
			tx += 34
		}
		dw := w - (tx - x) - r.rightW - 40
		ty := cy + 17
		if r.desc == "" && r.warn == "" {
			ty = cy + (h-20)/2
		}
		titleW := c.TW(r.title, 14, 600)
		c.Text(N{tx, ty, math.Min(titleW+16, dw), 20}, r.title, 14, 600, cW, ngui.AlignLeft)
		gx := tx + titleW + 12
		for _, t := range r.tags {
			if gx > tx+dw-40 {
				break
			}
			gx += c.Tag(gx, ty, t, false) + 6
		}
		ty += 24
		if r.desc != "" {
			ty += c.Para(N{tx, ty, dw, 0}, r.desc, 13, cMut)
		}
		if r.warn != "" {
			c.Text(N{tx, ty + 1, dw, 18}, r.warn, 12.5, 400, cDimm, ngui.AlignLeft)
		}
		if r.right != nil {
			r.right(c, N{x + w - 22 - r.rightW, cy, r.rightW, h})
		}
		cy += h
	}
	return cy
}

var easeFn = func(key string, target float64) float64 { return target }

func toggleRight(id string, on, busy bool) (func(c *ngui.Canvas, r N), float64) {
	return func(c *ngui.Canvas, r N) {
		c.ToggleT(r.Right()-44, r.Y+(r.H-24)/2, id, easeFn("tg:"+id, map[bool]float64{true: 1}[on]), busy)
	}, 44
}

func buttonRight(c *ngui.Canvas, id, label string, kind int, busy bool) (func(c *ngui.Canvas, r N), float64) {
	bw := c.ButtonW(label, false)
	return func(c *ngui.Canvas, r N) {
		c.Button(N{r.Right() - bw, r.Y + (r.H-38)/2, bw, 38}, id, label, "", kind, busy)
	}, bw
}

// ----- recommendations -----

func (u *ui) pageRecos(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Recommandations", "Conseils calculés selon ta configuration et ton état actuel.")
	bw := c.ButtonW("Réanalyser", false)
	c.Button(N{x + cw - bw, 36, bw, 40}, "rescan", "Réanalyser", "", ngui.BtnNormal, u.busy["load:recos"])
	if !u.recosLoaded {
		c.Card(N{x, y, cw, 90})
		c.Text(N{x, y, cw, 90}, "Analyse en cours…", 14, 400, cMut, ngui.AlignCenter)
		return y + 90
	}
	if len(u.recos) == 0 {
		c.Card(N{x, y, cw, 90})
		c.Text(N{x, y, cw, 90}, "Rien à signaler, ton PC est optimisé.", 14, 400, cMut, ngui.AlignCenter)
		return y + 90
	}
	lv := map[string]string{"haute": "Priorité haute", "moyenne": "Recommandé", "info": "Conseil"}
	bars := map[string]ngui.Color{"haute": cKo, "moyenne": cWa, "info": ngui.RGB(85, 85, 85)}
	var rows []row
	for i, r := range u.recos {
		rw := row{title: r.Title, desc: r.Desc, tags: []string{lv[r.Level]}, bar: bars[r.Level]}
		if r.Action != "" {
			kind := ngui.BtnNormal
			if r.Level == "haute" {
				kind = ngui.BtnPrimary
			}
			label := r.Label
			if label == "" {
				label = "Ouvrir"
			}
			rw.right, rw.rightW = buttonRight(c, fmt.Sprintf("reco:%d", i), label, kind, u.busy[fmt.Sprintf("reco:%d", i)] || u.busy["act:"+strings.TrimPrefix(r.Action, "action:")])
		}
		rows = append(rows, rw)
	}
	return u.rowsCard(c, x, y, cw, rows)
}

// ----- optimisations -----

func (u *ui) pageOpti(c *ngui.Canvas, x, cw float64) float64 {
	sub := "Chaque réglage est réversible. Un point de restauration sera créé avant le premier profil."
	if u.restorePoint != "" {
		if t, err := time.Parse(time.RFC3339, u.restorePoint); err == nil {
			sub = "Chaque réglage est réversible. Point de restauration créé le " + t.Format("02/01/2006") + "."
		}
	}
	y := header(c, x, cw, "Optimisations", sub)
	bw := c.ButtonW("Tout restaurer", false)
	c.Button(N{x + cw - bw, 36, bw, 40}, "restoreall", "Tout restaurer", "", ngui.BtnDanger, u.busy["act:restoreall"])

	profs := [][3]string{
		{"performance", "bolt", "FPS maximum et latence minimale. Le PC chauffe un peu plus."},
		{"equilibre", "chip", "Réglages Windows par défaut avec le Mode Jeu. Idéal au quotidien."},
		{"frais", "temp", "Températures et bruit réduits. Moins de performances CPU."},
	}
	pw := (cw - 28) / 3
	for i, p := range profs {
		r := N{x + float64(i)*(pw+14), y, pw, 132}
		id := "prof:" + p[0]
		border := cLn
		if u.profile == p[0] {
			border = cW
		} else if c.IsHover(id) {
			border = ngui.RGB(58, 58, 58)
		}
		c.Box(r, 12, cS1, border)
		col := cW
		if u.busy[id] {
			col = cDimm
		}
		c.Icon(p[1], r.X+20, r.Y+20, 20, col)
		c.Text(N{r.X + 20, r.Y + 50, r.W - 40, 24}, profileNames[p[0]], 16, 600, col, ngui.AlignLeft)
		c.Para(N{r.X + 20, r.Y + 78, r.W - 40, 0}, p[2], 13, cMut)
		if u.profile == p[0] {
			c.Tag(r.Right()-64, r.Y+18, "Actif", true)
		}
		if u.busy[id] {
			c.Text(N{r.Right() - 110, r.Y + 18, 90, 20}, "Application…", 12, 400, cMut, ngui.AlignRight)
		} else {
			c.HitArea(r, id)
		}
	}
	y += 132 + 30
	if len(u.tweaks) == 0 {
		c.Text(N{x, y, cw, 30}, "Lecture des réglages…", 14, 400, cMut, ngui.AlignLeft)
		return y + 30
	}
	for _, cat := range [][2]string{{"fps", "Boost FPS"}, {"lag", "Latence et lags"}, {"svc", "Services et confidentialité"}, {"temp", "Températures"}} {
		y = sectionTitle(c, x, y, cat[1])
		var rows []row
		for _, t := range u.tweaks {
			if t.Cat != cat[0] {
				continue
			}
			tags := []string{}
			if t.Gain != "" {
				tags = append(tags, t.Gain)
			}
			if t.Reboot {
				tags = append(tags, "Redémarrage")
			}
			rw := row{title: t.Title, desc: t.Desc, warn: t.Warn, tags: tags}
			rw.right, rw.rightW = toggleRight("tw:"+t.ID, t.On, u.busy["tw:"+t.ID])
			rows = append(rows, rw)
		}
		y = u.rowsCard(c, x, y, cw, rows) + 30
	}
	return u.driverCard(c, x, y, cw)
}

// ----- nettoyage -----

func sizeStr(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f Go", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%.0f Mo", float64(n)/(1<<20))
}

func (u *ui) pageClean(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Nettoyage", "Libère de l'espace et de la mémoire. Rien d'important n'est supprimé.")
	bw := c.ButtonW("Réanalyser", false)
	c.Button(N{x + cw - bw, 36, bw, 40}, "cleanscan", "Réanalyser", "", ngui.BtnNormal, u.busy["load:clean"])
	items := [][6]string{
		{"temp", "trash", "Fichiers temporaires", "Fichiers laissés par Windows et les installations (plus vieux que 24 h).", "", "Nettoyer"},
		{"shaders", "gpu", "Cache des shaders", "À vider après une mise à jour du pilote graphique ou si un jeu saccade anormalement.", "Le premier lancement des jeux sera un peu plus long.", "Vider"},
		{"recycle", "trash", "Corbeille", "Supprime définitivement les fichiers de la corbeille.", "", "Vider"},
		{"purge", "ram", "Mémoire en attente", "Libère la RAM gardée en cache par Windows. Peut réduire les saccades.", "", "Vider"},
		{"dns", "net", "Cache DNS", "Corrige les sites ou serveurs qui ne répondent plus après un changement d'IP.", "", "Vider"},
	}
	var rows []row
	for _, it := range items {
		it := it
		size := ""
		if u.clean != nil {
			if n, ok := u.clean[it[0]]; ok {
				size = sizeStr(n)
			}
		} else if it[0] == "temp" || it[0] == "shaders" || it[0] == "recycle" {
			size = "…"
		}
		bw := c.ButtonW(it[5], false)
		id := "act:" + it[0]
		rows = append(rows, row{icon: it[1], title: it[2], desc: it[3], warn: it[4], rightW: bw + 100,
			right: func(c *ngui.Canvas, r N) {
				c.Text(N{r.X, r.Y, 86, r.H}, size, 14, 400, cMut, ngui.AlignRight)
				c.Button(N{r.Right() - bw, r.Y + (r.H-38)/2, bw, 38}, id, it[5], "", ngui.BtnNormal, u.busy[id])
			}})
	}
	y = u.rowsCard(c, x, y, cw, rows) + 30
	y = sectionTitle(c, x, y, "Applis au démarrage")
	if u.starts == nil {
		c.Card(N{x, y, cw, 70})
		c.Text(N{x, y, cw, 70}, "Chargement…", 14, 400, cMut, ngui.AlignCenter)
		return y + 70
	}
	if len(u.starts) == 0 {
		c.Card(N{x, y, cw, 70})
		c.Text(N{x, y, cw, 70}, "Aucune appli au démarrage.", 14, 400, cMut, ngui.AlignCenter)
		return y + 70
	}
	c.Card(N{x, y, cw, float64(len(u.starts)) * 62})
	for i, it := range u.starts {
		ry := y + float64(i)*62
		if i > 0 {
			c.Sep(x, ry, cw)
		}
		c.Text(N{x + 22, ry + 11, cw - 120, 20}, it.Name, 14, 600, cW, ngui.AlignLeft)
		c.Text(N{x + 22, ry + 32, cw - 120, 18}, it.Cmd, 12.5, 400, cDimm, ngui.AlignLeft)
		id := fmt.Sprintf("start:%d", i)
		c.Toggle(x+cw-22-44, ry+19, id, it.Enabled, u.busy[id])
	}
	return y + float64(len(u.starts))*62
}

// ----- processus -----

func (u *ui) pageProcs(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Processus", "Ce qui tourne sur ton PC, regroupé par programme. Les trois points ouvrent les actions.")
	c.Field(N{x, y, 300, 40}, "field:search", u.query, "Rechercher un programme", u.focus == "field:search", false)
	y += 56
	list := []procGroup{}
	q := strings.ToLower(u.query)
	for _, p := range u.procs {
		if strings.Contains(strings.ToLower(p.Name), q) {
			list = append(list, p)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		switch u.sortBy {
		case "name":
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		case "ram":
			return list[i].RAM > list[j].RAM
		}
		return list[i].CPU > list[j].CPU
	})
	if len(list) > 70 {
		list = list[:70]
	}
	cols := []struct {
		id, label string
		x, w      float64
		al        int
	}{
		{"name", "Programme", 20, cw * .42, ngui.AlignLeft},
		{"cpu", "CPU", cw * .44, cw * .1, ngui.AlignRight},
		{"ram", "Mémoire", cw * .56, cw * .12, ngui.AlignRight},
		{"", "Priorité", cw * .72, cw * .12, ngui.AlignLeft},
		{"", "GPU", cw * .84, cw * .1, ngui.AlignLeft},
	}
	h := 46 + float64(max(len(list), 1))*46
	c.Card(N{x, y, cw, h})
	for _, col := range cols {
		r := N{x + col.x, y, col.w, 46}
		color := cDimm
		if col.id != "" && (u.sortBy == col.id || c.IsHover("sort:"+col.id)) {
			color = cW
		}
		c.Text(r, col.label, 12, 600, color, col.al)
		if col.id != "" {
			c.HitArea(r, "sort:"+col.id)
		}
	}
	if len(list) == 0 {
		c.Text(N{x, y + 46, cw, 46}, map[bool]string{true: "Chargement…", false: "Aucun résultat"}[u.procs == nil], 14, 400, cMut, ngui.AlignCenter)
	}
	for i, p := range list {
		ry := y + 46 + float64(i)*46
		c.Sep(x, ry, cw)
		id := "proc:" + p.Name
		if c.IsHover(id) {
			c.Fill(N{x + cw - 60, ry + 8, 36, 30}, 7, cS3)
		}
		nameW := c.TW(p.Name, 14, 400)
		c.Text(N{x + 20, ry, cw*.42 - 40, 46}, p.Name, 14, 400, cW, ngui.AlignLeft)
		nx := x + 20 + nameW + 8
		if p.Count > 1 {
			s := fmt.Sprintf("×%d", p.Count)
			c.Text(N{nx, ry, 40, 46}, s, 12, 400, cDimm, ngui.AlignLeft)
			nx += c.TW(s, 12, 400) + 8
		}
		if p.Protected {
			c.Tag(nx, ry+13, "Système", false)
		}
		cpuCol := cW
		if p.CPU > 25 {
			cpuCol = cWa
		}
		c.Text(N{x + cw*.44, ry, cw * .1, 46}, fmt.Sprintf("%.1f %%", p.CPU), 14, 400, cpuCol, ngui.AlignRight)
		c.Text(N{x + cw*.56, ry, cw * .12, 46}, sizeStr(int64(p.RAM)), 14, 400, cW, ngui.AlignRight)
		c.Text(N{x + cw*.72, ry, cw * .12, 46}, p.Priority, 14, 400, cMut, ngui.AlignLeft)
		if p.GPUPref {
			c.Text(N{x + cw*.84, ry, cw * .1, 46}, "Performant", 14, 400, cW, ngui.AlignLeft)
		}
		c.Icon("dots", x+cw-54, ry+11, 24, cMut)
		c.HitArea(N{x + cw - 62, ry + 6, 40, 34}, id)
	}
	return y + h
}

// ----- overlay -----

var vkNames = map[int]string{32: "Espace", 33: "PgPréc", 34: "PgSuiv", 35: "Fin", 36: "Début", 45: "Inser", 46: "Suppr", 37: "←", 38: "↑", 39: "→", 40: "↓", 19: "Pause", 192: "²"}

func hotkeyLabel(hk uint32) string {
	var p []string
	f := hk >> 8
	if f&hkfCtrl != 0 {
		p = append(p, "Ctrl")
	}
	if f&hkfAlt != 0 {
		p = append(p, "Alt")
	}
	if f&hkfShift != 0 {
		p = append(p, "Maj")
	}
	vk := int(hk & 0xFF)
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		p = append(p, string(rune(vk)))
	case vk >= 0x70 && vk <= 0x87:
		p = append(p, fmt.Sprintf("F%d", vk-0x6F))
	case vk >= 96 && vk <= 105:
		p = append(p, fmt.Sprintf("Num %d", vk-96))
	case vkNames[vk] != "":
		p = append(p, vkNames[vk])
	default:
		p = append(p, fmt.Sprintf("Touche %d", vk))
	}
	return strings.Join(p, " + ")
}

func (u *ui) keyButton(c *ngui.Canvas, id string, hk uint32) (func(c *ngui.Canvas, r N), float64) {
	return func(c *ngui.Canvas, r N) {
		b := N{r.Right() - 200, r.Y + (r.H-38)/2, 200, 38}
		border := cLn2
		label := hotkeyLabel(hk)
		if u.listening == id {
			border, label = cW, "Appuie sur une touche…"
		} else if c.IsHover(id) {
			border = ngui.RGB(70, 70, 70)
		}
		c.Box(b, 9, cS2, border)
		c.Mono(b, label, 13, 700, cW, ngui.AlignCenter)
		c.HitArea(b, id)
	}, 200
}

func (u *ui) pageOverlay(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Overlay en jeu", "Panneau de stats par-dessus tes jeux (mode fenêtré sans bordure).")
	c.Text(N{x + cw - 230, 40, 170, 24}, map[bool]string{true: "Overlay affiché", false: "Overlay masqué"}[u.saved.OverlayOn], 14, 600, cMut, ngui.AlignRight)
	c.Toggle(x+cw-44, 40, "ovOn", u.saved.OverlayOn, false)
	lw := cw - 360 - 24
	ly := y
	var rows []row
	for _, k := range [][3]string{{"HkToggle", "Afficher / masquer", "Raccourci global, fonctionne en jeu"}, {"HkMove", "Mode déplacement", "Rend l'overlay déplaçable à la souris"}, {"HkQuit", "Quitter Ardent Opti", "Ferme l'appli et l'overlay"}} {
		hk := map[string]uint32{"HkToggle": u.cfg.HkToggle, "HkMove": u.cfg.HkMove, "HkQuit": u.cfg.HkQuit}[k[0]]
		rw := row{title: k[1], desc: k[2]}
		rw.right, rw.rightW = u.keyButton(c, "key:"+k[0], hk)
		rows = append(rows, rw)
	}
	ly = u.rowsCard(c, x, ly, lw, rows) + 30

	ly = sectionTitle(c, x, ly, "Apparence")
	op := u.cfg.Opacity
	rows = []row{
		{title: "Opacité", desc: "Transparence du panneau en jeu", rightW: 270, right: func(c *ngui.Canvas, r N) {
			sr := N{r.X, r.Y + (r.H-20)/2, 200, 20}
			u.sliders["sl:opacity"] = N{sr.X, sr.Y + c.OffY, sr.W, sr.H}
			c.Slider(sr, "sl:opacity", float64(op), 30, 100)
			c.Text(N{r.Right() - 54, r.Y, 54, r.H}, fmt.Sprintf("%d %%", op), 14, 600, cW, ngui.AlignRight)
		}},
		{title: "Position", desc: "Coin de l'écran (appliqué à l'enregistrement)", rightW: 190, minH: 124, right: func(c *ngui.Canvas, r N) {
			s := N{r.Right() - 190, r.Y + (r.H-96)/2, 190, 96}
			c.Box(s, 8, cS2, cLn2)
			for _, cn := range [][3]float64{{0, 0, 0}, {1, 0, 1}, {0, 1, 2}, {1, 1, 3}} {
				name := []string{"tl", "tr", "bl", "br"}[int(cn[2])]
				b := N{s.X + 8 + cn[0]*(s.W-60), s.Y + 8 + cn[1]*(s.H-44), 44, 28}
				id := "corner:" + name
				if u.corner == name {
					c.Fill(b, 5, cW)
				} else {
					col := ngui.RGB(68, 68, 68)
					if c.IsHover(id) {
						col = cW
					}
					c.Border(b, 5, col, 1)
				}
				c.HitArea(b, id)
			}
		}},
	}
	ly = u.rowsCard(c, x, ly, lw, rows) + 30

	ly = sectionTitle(c, x, ly, "Sections affichées")
	rows = nil
	for _, s := range []struct {
		bit         uint32
		title, desc string
	}{{secGame, "Jeu", "Process, FPS, frametime, 1% low"}, {secNet, "Réseau", "Ping, jitter, perte, débit"}, {secCPU, "CPU", "Usage, cœur max, fréquence, température"}, {secGPU, "GPU", "Usage, VRAM, température"}, {secSys, "Système", "RAM, disque, écran, uptime"}} {
		rw := row{title: s.title, desc: s.desc}
		rw.right, rw.rightW = toggleRight(fmt.Sprintf("sec:%d", s.bit), u.cfg.Hidden&s.bit == 0, false)
		rows = append(rows, rw)
	}
	ly = u.rowsCard(c, x, ly, lw, rows) + 30

	ly = sectionTitle(c, x, ly, "Cible du ping")
	host := u.cfg.PingHost
	rows = []row{
		{title: "Adresse IP ou nom d'hôte", desc: "Par exemple l'IP de ton serveur de jeu", rightW: 250, right: func(c *ngui.Canvas, r N) {
			c.Field(N{r.Right() - 250, r.Y + (r.H-40)/2, 250, 40}, "field:host", host, "1.1.1.1", u.focus == "field:host", true)
		}},
		{title: "Raccourcis", rightW: 300, right: func(c *ngui.Canvas, r N) {
			cx := r.Right()
			for _, ch := range [][2]string{{"9.9.9.9", "Quad9"}, {"8.8.8.8", "Google"}, {"1.1.1.1", "Cloudflare"}} {
				w := c.TW(ch[1], 13, 400) + 26
				cx -= w
				b := N{cx, r.Y + (r.H-32)/2, w, 32}
				id := "chip:" + ch[0]
				border := cLn2
				if host == ch[0] || c.IsHover(id) {
					border = cW
				}
				c.Box(b, 16, cS2, border)
				c.Text(b, ch[1], 13, 400, cW, ngui.AlignCenter)
				c.HitArea(b, id)
				cx -= 8
			}
		}},
	}
	ly = u.rowsCard(c, x, ly, lw, rows)

	// live preview
	px := x + lw + 24
	py := sectionTitle(c, px, y, "Aperçu en direct")
	lines := u.st.Lines
	ph := 24.0
	for _, l := range lines {
		ph += map[int]float64{1: 25, 2: 25, 3: 22}[l.Kind]
		if l.Kind == 0 {
			ph += 18
		}
	}
	pr := N{px, py, 360, ph}
	alpha := uint8(float64(max(u.cfg.Opacity, 30)) / 100 * 255)
	c.Fill(pr, 3, ngui.RGB(6, 6, 7).Alpha(alpha))
	c.Fill(N{px, py, 3, ph}, 0, cW.Alpha(alpha))
	yy := py + 12
	for _, l := range lines {
		switch l.Kind {
		case 1:
			c.Mono(N{px + 16, yy, 200, 18}, l.Label, 12, 700, cW.Alpha(alpha), ngui.AlignLeft)
			c.Mono(N{px + 150, yy, 196, 18}, l.Value, 12, 400, cDimm.Alpha(alpha), ngui.AlignRight)
			yy += 25
		case 2:
			yy += 7
			c.Mono(N{px + 16, yy, 80, 18}, l.Label, 12, 700, cW.Alpha(alpha), ngui.AlignLeft)
			c.Mono(N{px + 16 + float64(len([]rune(l.Label)))*7.4 + 8, yy, 200, 18}, l.Value, 12, 400, cMut.Alpha(alpha), ngui.AlignLeft)
			yy += 18
		case 3:
			c.Mono(N{px + 16, yy + 4, 330, 16}, l.Label, 11, 400, cDimm.Alpha(alpha), ngui.AlignLeft)
			yy += 22
		default:
			c.Mono(N{px + 16, yy, 80, 18}, l.Label, 12, 400, cMut.Alpha(alpha), ngui.AlignLeft)
			c.Mono(N{px + 96, yy, 250, 18}, l.Value, 12, 400, l.Color.Alpha(alpha), ngui.AlignLeft)
			yy += 18
		}
	}
	py += ph + 12
	py += c.Para(N{px, py, 360, 0}, "Les jeux en plein écran exclusif masquent l'overlay : passe-les en « fenêtré sans bordure ».", 12.5, cDimm) + 14
	label := "Déplacer à la souris"
	if !u.st.Locked {
		label = "Verrouiller la position"
	}
	c.Button(N{px, py, c.ButtonW(label, false), 40}, "ovMove", label, "", ngui.BtnNormal, false)
	return math.Max(ly, py+40)
}

// ----- settings -----

func (u *ui) pageSettings(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Paramètres", "Version "+u.st.Version)
	sliderRow := func(id string, v uint32) func(c *ngui.Canvas, r N) {
		return func(c *ngui.Canvas, r N) {
			sr := N{r.X, r.Y + (r.H-20)/2, 200, 20}
			u.sliders[id] = N{sr.X, sr.Y + c.OffY, sr.W, sr.H}
			c.Slider(sr, id, float64(v), 60, 105)
			c.Text(N{r.Right() - 60, r.Y, 60, r.H}, fmt.Sprintf("%d °C", v), 14, 600, cW, ngui.AlignRight)
		}
	}
	var rows []row
	rw := row{title: "Lancer avec Windows", desc: "Ardent Opti démarre réduit dans la zone de notification, sans demande d'autorisation."}
	rw.right, rw.rightW = toggleRight("autostart", u.st.Startup, u.busy["autostart"])
	rows = append(rows, rw)
	rw = row{title: "Alertes de surchauffe", desc: "Notification Windows quand une température dépasse le seuil."}
	rw.right, rw.rightW = toggleRight("alertSw", u.cfg.TempAlert, false)
	rows = append(rows, rw,
		row{title: "Seuil processeur", rightW: 280, right: sliderRow("sl:alertCpu", u.cfg.AlertCPU)},
		row{title: "Seuil carte graphique", rightW: 280, right: sliderRow("sl:alertGpu", u.cfg.AlertGPU)})
	y = u.rowsCard(c, x, y, cw, rows) + 30
	y = u.settingsExtra(c, x, y, cw)

	y = sectionTitle(c, x, y, "Statut des mesures")
	type st struct {
		col  ngui.Color
		text string
	}
	fps := st{cOk, "Compteur FPS actif (DirectX 9, 11, 12)"}
	if !u.st.Admin {
		fps = st{cKo, "FPS indisponibles : lance Ardent Opti en administrateur"}
	} else if u.st.ETWErr != "" {
		fps = st{cKo, u.st.ETWErr}
	}
	cpu := st{cOk, "Température CPU via LibreHardwareMonitor"}
	if !u.st.LHM {
		cpu = st{cWa, "Température CPU : LibreHardwareMonitor non détecté (voir ci-dessous)"}
	}
	gpu := st{cOk, "Température GPU via le pilote graphique"}
	if !u.st.GPUDirect {
		gpu = map[bool]st{true: {cOk, "Température GPU via LibreHardwareMonitor"}, false: {cWa, "Température GPU non disponible"}}[u.st.LHM]
	}
	hk := st{cOk, "Raccourcis clavier actifs"}
	if u.st.HotkeyErr != "" {
		hk = st{cKo, u.st.HotkeyErr}
	}
	list := []st{fps, cpu, gpu, hk}
	c.Card(N{x, y, cw, float64(len(list)) * 52})
	for i, s := range list {
		ry := y + float64(i)*52
		if i > 0 {
			c.Sep(x, ry, cw)
		}
		c.Circle(x+28, ry+26, 4, s.col, 0, 0)
		c.Text(N{x + 44, ry, cw - 60, 52}, s.text, 14, 400, cW, ngui.AlignLeft)
	}
	y += float64(len(list))*52 + 30

	y = sectionTitle(c, x, y, "Activer la température CPU")
	help := []string{"1.  Télécharge et lance LibreHardwareMonitor.", "2.  Menu Options, coche « Remote Web Server » (port 8085).", "3.  Optionnel : coche « Start Minimized » et « Run On Windows Startup »."}
	c.Card(N{x, y, cw, float64(len(help))*26 + 30})
	for i, l := range help {
		c.Text(N{x + 22, y + 15 + float64(i)*26, cw - 44, 26}, l, 14, 400, cMut, ngui.AlignLeft)
	}
	y += float64(len(help))*26 + 30 + 30

	y = sectionTitle(c, x, y, "Zone sensible")
	rows = []row{{title: "Restaurer tous les réglages Windows", desc: "Annule toutes les optimisations appliquées par Ardent Opti."},
		{title: "Quitter Ardent Opti", desc: "Ferme l'appli, l'overlay et le timer haute précision."}}
	rows[0].right, rows[0].rightW = buttonRight(c, "restoreall", "Restaurer", ngui.BtnDanger, u.busy["act:restoreall"])
	rows[1].right, rows[1].rightW = buttonRight(c, "quit", "Quitter", ngui.BtnDanger, false)
	return u.rowsCard(c, x, y, cw, rows)
}

// ----- overlays: save bar, toasts, modal -----

func (u *ui) saveBar(c *ngui.Canvas, w, h float64) {
	r := N{sideW, h - 72, w - sideW, 72}
	c.Fill(r, 0, cBlack)
	c.Fill(N{r.X, r.Y, r.W, 1}, 0, cLn)
	c.Text(N{r.X + 40, r.Y, 300, r.H}, "Modifications non enregistrées", 14, 400, cMut, ngui.AlignLeft)
	sw := c.ButtonW("Enregistrer", false)
	aw := c.ButtonW("Annuler", false)
	c.Button(N{w - 40 - sw, r.Y + 16, sw, 40}, "save", "Enregistrer", "", ngui.BtnPrimary, false)
	c.Button(N{w - 40 - sw - 12 - aw, r.Y + 16, aw, 40}, "reset", "Annuler", "", ngui.BtnNormal, false)
}

func (u *ui) paintToasts(c *ngui.Canvas, w, h float64) {
	y := h - 24
	if u.dirty() && (u.page == "overlay" || u.page == "settings") || u.appsBarShown() {
		y -= 72
	}
	for i := len(u.toasts) - 1; i >= 0; i-- {
		t := u.toasts[i]
		lines := c.Lines(t.msg, 14, 600, 380)
		th := float64(len(lines))*20 + 24
		r := N{w - 24 - 420, y - th, 420, th}
		fill, fg := cW, cBlack
		if t.err {
			fill, fg = cKo, cW
		}
		c.Fill(r, 10, fill)
		c.Add(ngui.Op{K: "text", X: r.X + 18, Y: r.Y + 12, W: 384, H: th - 20, Text: strings.Join(lines, "\n"), Size: 14, Weight: 600, Fill: fg, Wrap: true})
		y -= th + 10
	}
}

func (u *ui) paintModal(c *ngui.Canvas, w, h float64) {
	c.Fill(N{0, 0, w, h}, 0, cBlack.Alpha(185))
	c.HitArea(N{0, 0, w, h}, "modal:bg")
	mw := 460.0
	lines := c.Lines(u.modal.text, 14, 400, mw-56)
	mh := 150 + float64(len(lines))*20
	r := N{(w - mw) / 2, (h - mh) / 2, mw, mh}
	c.Box(r, 14, cS1, cLn2)
	c.Text(N{r.X + 28, r.Y + 26, mw - 56, 26}, u.modal.title, 18, 600, cW, ngui.AlignLeft)
	c.Para(N{r.X + 28, r.Y + 62, mw - 56, 0}, u.modal.text, 14, cMut)
	yw := c.ButtonW(u.modal.yes, false)
	nw := c.ButtonW("Annuler", false)
	c.Button(N{r.Right() - 28 - yw, r.Bottom() - 64, yw, 40}, "modal:yes", u.modal.yes, "", ngui.BtnPrimary, false)
	c.Button(N{r.Right() - 28 - yw - 10 - nw, r.Bottom() - 64, nw, 40}, "modal:no", "Annuler", "", ngui.BtnNormal, false)
}
