package main

import (
	"ardent/ngui"
	"fmt"
	"math"
	"strings"
	"time"
)

// 0.5 pages: Jeux, Réseau, Benchmark, Historique, first-run assistant, updates.

type more struct {
	anim           map[string]float64
	games          []gameView
	history        []session
	histSel        int
	benchList      []benchResult
	benchStep      string
	benchPct       float64
	dns            []dnsResult
	lat            []regionResult
	driver         *driverView
	update         *updateInfo
	updateErr      string
	showOnboarding bool
	obStep         int
	obProfile      string
}

// ease moves a displayed value toward target and asks for frames until it lands.
func (u *ui) ease(key string, target float64) float64 {
	cur, ok := u.anim[key]
	if !ok {
		cur = target
	}
	d := target - cur
	if math.Abs(d) < .01+math.Abs(target)*.002 {
		cur = target
	} else {
		cur += d * .2
		ngui.Frame()
	}
	u.anim[key] = cur
	return cur
}

func (u *ui) onShow2() {
	switch u.page {
	case "games":
		u.loadGames()
	case "history":
		u.async("load:history", func() func() {
			h := u.be.History()
			return func() { u.history = h }
		})
	case "bench":
		u.async("load:bench", func() func() {
			b := u.be.Benches()
			return func() { u.benchList = b }
		})
	case "apps":
		if u.apps == nil {
			u.loadApps()
		}
	case "opti":
		if u.driver == nil {
			u.async("load:driver", func() func() {
				d := u.be.Driver()
				return func() { u.driver = &d }
			})
		}
	}
}

func (u *ui) loadGames() {
	u.async("load:games", func() func() {
		g := u.be.Games()
		return func() { u.games = g }
	})
}

// saveNow applies one setting immediately (toggles that don't need "Enregistrer").
func (u *ui) saveNow(f func(c *config)) {
	c := u.saved
	f(&c)
	if err := u.be.SaveConfig(c, ""); err != nil {
		u.toast(err.Error(), true)
		return
	}
	f(&u.cfg)
	u.saved = c
	u.st.Config = c
}

func (u *ui) checkUpdate(manual bool) {
	u.async("upd:check", func() func() {
		info, err := u.be.CheckUpdate()
		return func() {
			u.update, u.updateErr = info, ""
			if err != nil {
				u.updateErr = err.Error()
			}
			if manual {
				switch {
				case err != nil:
					u.toast(err.Error(), true)
				case info == nil:
					u.toast("Ardent Opti est à jour", false)
				}
			}
		}
	})
}

var pageOrder = []string{"dash", "recos", "opti", "games", "network", "clean", "apps", "procs", "bench", "history", "overlay", "settings"}

// shortcut handles global keys; true when consumed.
func (u *ui) shortcut(e ngui.Event) bool {
	if e.Kind != ngui.EvKey || u.showOnboarding {
		return false
	}
	switch {
	case e.Mods == ngui.ModCtrl && e.Key >= '1' && e.Key <= '9':
		u.go_(pageOrder[e.Key-'1'])
	case e.Mods == ngui.ModCtrl && e.Key == '0':
		u.go_("settings")
	case e.Mods == ngui.ModCtrl && e.Key == 'F':
		u.go_("procs")
		u.focus = "field:search"
	case e.Key == 0x74: // F5
		u.onShow()
	case e.Key == 27 && u.focus == "":
		return false
	default:
		return false
	}
	return true
}

func (u *ui) click2(kind, arg string) {
	switch kind {
	case "gm":
		switch arg {
		case "mode":
			u.saveNow(func(c *config) { c.GameMode = !c.GameMode })
		case "overlay":
			u.saveNow(func(c *config) { c.GameOverlay = !c.GameOverlay })
		}
	case "game":
		op, rest, _ := strings.Cut(arg, ":")
		id, val, _ := strings.Cut(rest, ":")
		switch op {
		case "auto":
			for i := range u.games {
				if u.games[i].ID == id {
					u.games[i].Auto = !u.games[i].Auto
					u.be.SetGameAuto(id, u.games[i].Auto)
				}
			}
		case "prio":
			u.be.SetGamePrio(id, val)
			for i := range u.games {
				if u.games[i].ID == id {
					u.games[i].Prio = val
				}
			}
		case "clean":
			var idx int
			fmt.Sscan(val, &idx)
			u.async("game:clean:"+id+":"+val, func() func() {
				msg, err := u.be.CleanGame(id, idx)
				return func() { u.result(msg, err); u.loadGames() }
			})
		}
	case "bench":
		u.benchStep, u.benchPct = "Préparation…", 0
		u.async("bench", func() func() {
			r := u.be.RunBench(func(step string, pct float64) {
				ngui.Post(func() { u.benchStep, u.benchPct = step, pct; ngui.Invalidate() })
			})
			return func() {
				u.benchList = append(u.benchList, r)
				u.toast(fmt.Sprintf("Score : %d points", r.Score), false)
			}
		})
	case "hist":
		switch {
		case strings.HasPrefix(arg, "sel:"):
			fmt.Sscan(strings.TrimPrefix(arg, "sel:"), &u.histSel)
		case arg == "copy" && u.histSel < len(u.history):
			if u.be.CopyText(report(u.history[u.histSel], u.st.CPU, u.st.GPU)) {
				u.toast("Rapport copié : colle-le sur Discord avec Ctrl+V", false)
			}
		case arg == "save" && u.histSel < len(u.history):
			s := u.history[u.histSel]
			name := fmt.Sprintf("Rapport Ardent Opti - %s - %s.txt", strings.ReplaceAll(s.Name, "/", "-"), s.Start.Format("2006-01-02 15h04"))
			p, err := u.be.SaveText(name, report(s, u.st.CPU, u.st.GPU))
			u.result("Rapport enregistré sur le Bureau : "+p, err)
		}
	case "dns":
		switch {
		case arg == "test":
			u.async("dns:test", func() func() {
				r := u.be.TestDNS()
				return func() { u.dns = r }
			})
		case arg == "restore":
			u.runAction("dnsrestore")
		case strings.HasPrefix(arg, "apply:"):
			name := strings.TrimPrefix(arg, "apply:")
			u.async("dns:"+arg, func() func() {
				msg, err := u.be.ApplyDNS(name)
				return func() { u.result(msg, err); u.st = u.be.State() }
			})
		}
	case "lat":
		u.async("lat:test", func() func() {
			r := u.be.TestRegions()
			return func() { u.lat = r }
		})
	case "drv":
		u.runAction(arg) // driver | chipset
	case "lang":
		setLang(arg)
		u.saveNow(func(c *config) { c.Lang = arg })
		u.toast("Langue enregistrée", false)
	case "upd":
		switch arg {
		case "auto":
			u.saveNow(func(c *config) { c.AutoUpdate = !c.AutoUpdate })
		case "check":
			u.checkUpdate(true)
		case "install":
			if u.update == nil {
				return
			}
			up := u.update
			u.confirm(fmt.Sprintf("Installer Ardent Opti %s ?", up.Version), "Ardent Opti va se fermer, se mettre à jour puis se relancer tout seul. Tes réglages sont conservés.", "Mettre à jour", func() {
				u.async("upd:install", func() func() {
					err := u.be.InstallUpdate(up)
					return func() { u.result("", err) }
				})
			})
		}
	case "ob":
		u.onboardingClick(arg)
	case "apps":
		u.clickApps(arg)
	case "app":
		u.toggleApp(arg)
	}
}

// ---------- shared bits ----------

func (u *ui) updateBanner(c *ngui.Canvas, x, y, cw float64) float64 {
	if u.update == nil {
		return y
	}
	r := N{x, y, cw, 64}
	c.Box(r, 12, cS1, cW)
	c.Icon("download", r.X+20, r.Y+21, 22, cW)
	c.Text(N{r.X + 56, r.Y + 12, cw - 260, 22}, fmt.Sprintf("Ardent Opti %s est disponible", u.update.Version), 15, 600, cW, ngui.AlignLeft)
	notes := strings.Join(strings.Fields(u.update.Notes), " ")
	if notes == "" {
		notes = "Nouvelle version prête à installer."
	}
	c.Text(N{r.X + 56, r.Y + 33, cw - 260, 20}, notes, 13, 400, cMut, ngui.AlignLeft)
	bw := c.ButtonW("Mettre à jour", false)
	c.Button(N{r.Right() - bw - 16, r.Y + 12, bw, 40}, "upd:install", "Mettre à jour", "", ngui.BtnPrimary, u.busy["upd:install"])
	return y + 64 + 20
}

func (u *ui) seg(c *ngui.Canvas, x, y float64, idPrefix string, opts [][2]string, cur string) float64 {
	total := 6.0
	for _, o := range opts {
		total += c.TW(o[1], 13, 600) + 26
	}
	c.Box(N{x, y, total, 34}, 9, cS2, cLn)
	px := x + 3
	for _, o := range opts {
		sw := c.TW(o[1], 13, 600) + 26
		r := N{px, y + 3, sw, 28}
		id := idPrefix + o[0]
		col := cMut
		if cur == o[0] {
			c.Fill(r, 7, cW)
			col = cBlack
		} else if c.IsHover(id) {
			col = cW
		}
		c.Text(r, o[1], 13, 600, col, ngui.AlignCenter)
		c.HitArea(r, id)
		px += sw
	}
	return total
}

func msColor(ms, good, warn float64) ngui.Color {
	switch {
	case ms < 0:
		return cDimm
	case ms <= good:
		return cOk
	case ms <= warn:
		return cWa
	}
	return cKo
}

func msStr(ms float64) string {
	if ms < 0 {
		return "injoignable"
	}
	return fmt.Sprintf("%.0f ms", ms)
}

// ---------- Jeux ----------

func (u *ui) pageGames(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Jeux", "Mode Jeu automatique et réglages dédiés à chaque jeu.")
	if u.st.Game != "" {
		r := N{x, y, cw, 58}
		c.Box(r, 12, cS1, cW)
		c.Circle(r.X+26, r.Y+29, 5, cOk, 0, 0)
		mins := int(time.Since(u.st.GameSince).Minutes())
		c.Text(N{r.X + 44, r.Y, cw - 60, 58}, fmt.Sprintf("En jeu : %s depuis %d min", u.st.Game, mins), 15, 600, cW, ngui.AlignLeft)
		y += 58 + 20
	}
	var rows []row
	rw := row{title: "Mode Jeu automatique", desc: "Quand un jeu de la liste se lance : profil Performance, RAM libérée, priorité du jeu. Tout revient comme avant à la fermeture."}
	rw.right, rw.rightW = toggleRight("gm:mode", u.cfg.GameMode, false)
	rows = append(rows, rw)
	rw = row{title: "Afficher l'overlay pendant les jeux", desc: "L'overlay apparaît au lancement du jeu et disparaît quand tu le quittes."}
	rw.right, rw.rightW = toggleRight("gm:overlay", u.cfg.GameOverlay, false)
	rows = append(rows, rw)
	y = u.rowsCard(c, x, y, cw, rows) + 30
	y = sectionTitle(c, x, y, "Profils par jeu")
	if u.games == nil {
		c.Text(N{x, y, cw, 30}, "Recherche des jeux installés…", 14, 400, cMut, ngui.AlignLeft)
		return y + 30
	}
	for _, g := range u.games {
		y = u.gameCard(c, x, y, cw, g) + 14
	}
	return y
}

func (u *ui) gameCard(c *ngui.Canvas, x, y, cw float64, g gameView) float64 {
	tipH := 0.0
	for _, t := range g.Tips {
		tipH += float64(len(c.Lines(t, 13, 400, cw-80))) * 13 * 1.45
	}
	h := 76 + 38 + tipH + 16
	if len(g.Cleans) > 0 {
		h += 56
	}
	c.Card(N{x, y, cw, h})
	c.Icon("game", x+22, y+22, 22, cW)
	nw := c.TW(g.Name, 16, 600)
	c.Text(N{x + 58, y + 20, nw + 16, 26}, g.Name, 16, 600, cW, ngui.AlignLeft)
	if g.Installed {
		c.Tag(x+58+nw+14, y+23, "Installé", false)
	}
	c.Text(N{x + cw - 260, y + 22, 180, 22}, "Optimisation auto", 13, 400, cMut, ngui.AlignRight)
	id := "game:auto:" + g.ID
	c.ToggleT(x+cw-22-44, y+21, id, u.ease("tg:"+id, map[bool]float64{true: 1}[g.Auto]), false)
	yy := y + 62
	c.Text(N{x + 22, yy, 140, 34}, "Priorité CPU", 13, 400, cMut, ngui.AlignLeft)
	u.seg(c, x+140, yy, "game:prio:"+g.ID+":", [][2]string{{"haute", "Haute"}, {"supérieure", "Supérieure"}, {"normale", "Normale"}}, g.Prio)
	yy += 50
	for _, t := range g.Tips {
		c.Circle(x+28, yy+9, 2, cMut, 0, 0)
		yy += c.Para(N{x + 40, yy, cw - 80, 0}, t, 13, cMut)
	}
	if len(g.Cleans) > 0 {
		yy += 14
		bx := x + 22
		for i, cl := range g.Cleans {
			label := fmt.Sprintf("%s (%s)", cl.Label, sizeStr(cl.Size))
			bw := c.ButtonW(label, true)
			bid := fmt.Sprintf("game:clean:%s:%d", g.ID, i)
			c.Button(N{bx, yy, bw, 38}, bid, label, "trash", ngui.BtnNormal, u.busy[bid])
			bx += bw + 10
		}
	}
	return y + h
}

// ---------- Réseau ----------

func (u *ui) pageNetwork(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Réseau", "Choisis le DNS le plus rapide et mesure ta latence vers les serveurs de jeu.")
	y = sectionTitle(c, x, y, "DNS")
	sub := "DNS de ta box (automatique)"
	if u.st.DNSName != "" {
		sub = "DNS actuel : " + u.st.DNSName
	}
	r := N{x, y, cw, 70}
	c.Card(r)
	c.Icon("globe", r.X+22, r.Y+24, 22, cW)
	c.Text(N{r.X + 58, r.Y + 14, cw - 400, 22}, sub, 14, 600, cW, ngui.AlignLeft)
	c.Text(N{r.X + 58, r.Y + 36, cw - 400, 20}, "Un DNS rapide accélère la connexion aux serveurs et aux sites.", 13, 400, cMut, ngui.AlignLeft)
	bx := r.Right() - 22
	tw := c.ButtonW("Tester les DNS", false)
	bx -= tw
	c.Button(N{bx, r.Y + 16, tw, 38}, "dns:test", "Tester les DNS", "", ngui.BtnPrimary, u.busy["dns:test"])
	if u.st.DNSName != "" {
		rw := c.ButtonW("DNS d'origine", false)
		bx -= rw + 10
		c.Button(N{bx, r.Y + 16, rw, 38}, "dns:restore", "DNS d'origine", "", ngui.BtnNormal, u.busy["act:dnsrestore"])
	}
	y += 70 + 14
	if len(u.dns) > 0 {
		c.Card(N{x, y, cw, float64(len(u.dns)) * 56})
		best := u.dns[0].Ms
		for i, d := range u.dns {
			ry := y + float64(i)*56
			if i > 0 {
				c.Sep(x, ry, cw)
			}
			nw := c.TW(d.Name, 14, 600)
			c.Text(N{x + 22, ry, nw + 10, 56}, d.Name, 14, 600, cW, ngui.AlignLeft)
			c.Text(N{x + 32 + nw, ry, 200, 56}, d.Primary, 13, 400, cDimm, ngui.AlignLeft)
			if i == 0 && best >= 0 {
				c.Tag(x+cw*.45, ry+18, "Le plus rapide", true)
			}
			c.Text(N{x + cw*.6, ry, 100, 56}, msStr(d.Ms), 14, 600, msColor(d.Ms, 25, 60), ngui.AlignRight)
			if d.Ms >= 0 {
				aw := c.ButtonW("Appliquer", false)
				id := "dns:apply:" + d.Name
				kind := ngui.BtnNormal
				if i == 0 {
					kind = ngui.BtnPrimary
				}
				c.Button(N{x + cw - 22 - aw, ry + 9, aw, 38}, id, "Appliquer", "", kind, u.busy[id])
			}
		}
		y += float64(len(u.dns))*56 + 12
		y += c.Para(N{x, y, cw, 0}, "« DNS d'origine » remet exactement tes réglages d'avant.", 12.5, cDimm) + 18
	}
	y += 16
	y = sectionTitle(c, x, y, "Latence vers les serveurs de jeu")
	r = N{x, y, cw, 70}
	c.Card(r)
	c.Icon("net", r.X+22, r.Y+24, 22, cW)
	c.Text(N{r.X + 58, r.Y + 14, cw - 300, 22}, "Ping vers les grandes régions de serveurs", 14, 600, cW, ngui.AlignLeft)
	c.Text(N{r.X + 58, r.Y + 36, cw - 300, 20}, "Fortnite, Valorant, Riot et Epic hébergent leurs serveurs européens dans ces régions.", 13, 400, cMut, ngui.AlignLeft)
	lw := c.ButtonW("Lancer le test", false)
	c.Button(N{r.Right() - 22 - lw, r.Y + 16, lw, 38}, "lat:test", "Lancer le test", "", ngui.BtnPrimary, u.busy["lat:test"])
	y += 70 + 14
	if len(u.lat) > 0 {
		c.Card(N{x, y, cw, float64(len(u.lat)) * 50})
		for i, l := range u.lat {
			ry := y + float64(i)*50
			if i > 0 {
				c.Sep(x, ry, cw)
			}
			c.Text(N{x + 22, ry, 160, 50}, l.Name, 14, 600, cW, ngui.AlignLeft)
			bar := N{x + 190, ry + 22, cw - 330, 6}
			c.Fill(bar, 3, cS3)
			if l.Ms >= 0 {
				c.Fill(N{bar.X, bar.Y, bar.W * math.Min(1, u.ease("lat:"+l.Name, l.Ms)/200), 6}, 3, msColor(l.Ms, 40, 80))
			}
			c.Text(N{x + cw - 122, ry, 100, 50}, msStr(l.Ms), 14, 600, msColor(l.Ms, 40, 80), ngui.AlignRight)
		}
		y += float64(len(u.lat)) * 50
	}
	return y
}

// ---------- Benchmark ----------

func (u *ui) pageBench(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Benchmark", "Mesure ton processeur, ta mémoire et ton disque, puis compare avant et après optimisation.")
	running := u.busy["bench"]
	hero := N{x, y, cw, 150}
	c.Card(hero)
	c.Icon("gauge", x+26, y+26, 28, cW)
	if running {
		c.Text(N{x + 72, y + 24, cw - 300, 28}, "Benchmark en cours…", 19, 600, cW, ngui.AlignLeft)
		c.Text(N{x + 72, y + 54, cw - 300, 20}, u.benchStep, 14, 400, cMut, ngui.AlignLeft)
		bar := N{x + 72, y + 96, cw - 110, 6}
		c.Fill(bar, 3, cS3)
		c.Fill(N{bar.X, bar.Y, bar.W * u.ease("benchpct", u.benchPct), 6}, 3, cW)
		c.Text(N{x + 72, y + 110, cw - 110, 20}, "Ne lance pas de jeu pendant le test (environ 20 secondes).", 12.5, 400, cDimm, ngui.AlignLeft)
	} else {
		title, sub := "Lance ton premier benchmark", "Fais-le une fois avant d'optimiser, puis après : la différence s'affiche ici."
		if n := len(u.benchList); n > 0 {
			last := u.benchList[n-1]
			title = fmt.Sprintf("%d points", last.Score)
			sub = fmt.Sprintf("Dernier test le %s · profil %s · 1000 = Ryzen 5 5600G de référence", dateStr(last.Date, false), profileLabel(last.Profile))
		}
		c.Text(N{x + 72, y + 30, cw - 330, 34}, title, 26, 600, cW, ngui.AlignLeft)
		c.Para(N{x + 72, y + 72, cw - 330, 0}, sub, 13, cMut)
		bw := c.ButtonW("Lancer le benchmark", true) + 10
		c.Button(N{hero.Right() - bw - 26, y + 52, bw, 46}, "bench:run", "Lancer le benchmark", "bolt", ngui.BtnPrimary, false)
	}
	y += 150 + 30
	if len(u.benchList) == 0 {
		return y
	}
	first, last := u.benchList[0], u.benchList[len(u.benchList)-1]
	if len(u.benchList) > 1 {
		y = sectionTitle(c, x, y, "Avant / après")
		metrics := []struct {
			name, unit string
			a, b       float64
		}{
			{"Score", "pts", float64(first.Score), float64(last.Score)},
			{"Processeur (1 cœur)", "Mo/s", first.CPU1, last.CPU1},
			{"Processeur (tous les cœurs)", "Mo/s", first.CPUN, last.CPUN},
			{"Mémoire", "Go/s", first.RAM, last.RAM},
			{"Disque (écriture)", "Mo/s", first.DiskW, last.DiskW},
		}
		c.Card(N{x, y, cw, float64(len(metrics))*58 + 10})
		for i, m := range metrics {
			ry := y + 5 + float64(i)*58
			c.Text(N{x + 22, ry, 260, 58}, m.name, 14, 600, cW, ngui.AlignLeft)
			mx := math.Max(m.a, m.b)
			if mx <= 0 {
				mx = 1
			}
			bw := cw - 560
			c.Fill(N{x + 290, ry + 17, bw * m.a / mx, 8}, 4, cLn2)
			c.Fill(N{x + 290, ry + 33, bw * u.ease("bb:"+m.name, m.b) / mx, 8}, 4, cW)
			c.Text(N{x + 300 + bw, ry + 8, 150, 20}, fmt.Sprintf("Avant  %s %s", num(m.a), m.unit), 12, 400, cDimm, ngui.AlignLeft)
			c.Text(N{x + 300 + bw, ry + 28, 150, 20}, fmt.Sprintf("Après  %s %s", num(m.b), m.unit), 12, 600, cW, ngui.AlignLeft)
			if m.a > 0 {
				p := (m.b - m.a) / m.a * 100
				col := cMut
				if p > 2 {
					col = cOk
				} else if p < -2 {
					col = cKo
				}
				c.Text(N{x + cw - 110, ry, 88, 58}, fmt.Sprintf("%+.0f %%", p), 15, 700, col, ngui.AlignRight)
			}
		}
		y += float64(len(metrics))*58 + 10 + 30
	}
	y = sectionTitle(c, x, y, "Tous les tests")
	n := len(u.benchList)
	c.Card(N{x, y, cw, float64(n) * 48})
	for i := 0; i < n; i++ {
		b := u.benchList[n-1-i]
		ry := y + float64(i)*48
		if i > 0 {
			c.Sep(x, ry, cw)
		}
		c.Text(N{x + 22, ry, 220, 48}, b.Date.Format("02/01/2006 15:04"), 14, 400, cW, ngui.AlignLeft)
		c.Text(N{x + 240, ry, 200, 48}, "Profil "+profileLabel(b.Profile), 13, 400, cMut, ngui.AlignLeft)
		c.Text(N{x + cw - 222, ry, 200, 48}, fmt.Sprintf("%d pts", b.Score), 14, 600, cW, ngui.AlignRight)
	}
	return y + float64(n)*48
}

func profileLabel(p string) string {
	if n, ok := profileNames[p]; ok {
		return n
	}
	return "personnalisé"
}

// ---------- Historique ----------

func (u *ui) pageHistory(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Historique", "Tes sessions de jeu enregistrées par le Mode Jeu : FPS, 1% low et températures.")
	if len(u.history) == 0 {
		c.Card(N{x, y, cw, 110})
		c.Text(N{x, y + 22, cw, 30}, "Aucune session pour l'instant", 15, 600, cW, ngui.AlignCenter)
		c.Text(N{x, y + 52, cw, 24}, "Lance un jeu de la page Jeux pendant au moins une minute : la session apparaîtra ici.", 13, 400, cMut, ngui.AlignCenter)
		return y + 110
	}
	if u.histSel >= len(u.history) {
		u.histSel = 0
	}
	lw := 330.0
	c.Card(N{x, y, lw, float64(len(u.history)) * 64})
	for i, s := range u.history {
		r := N{x, y + float64(i)*64, lw, 64}
		id := fmt.Sprintf("hist:sel:%d", i)
		if i == u.histSel {
			c.Fill(r.Inset(4, 4), 9, cS3)
		} else if c.IsHover(id) {
			c.Fill(r.Inset(4, 4), 9, cS2)
		}
		if i > 0 {
			c.Sep(x+14, r.Y, lw-28)
		}
		c.Text(N{r.X + 20, r.Y + 11, lw - 120, 22}, s.Name, 14, 600, cW, ngui.AlignLeft)
		c.Text(N{r.X + 20, r.Y + 33, lw - 120, 20}, s.Start.Format("02/01 15h04")+" · "+durStr(s.Secs), 12.5, 400, cMut, ngui.AlignLeft)
		c.Text(N{r.Right() - 110, r.Y, 90, 64}, fmt.Sprintf("%.0f fps", s.FPSAvg), 14, 600, uiLevel(s.FPSAvg, 60, 30, true), ngui.AlignRight)
		c.HitArea(r, id)
	}
	// detail
	s := u.history[u.histSel]
	dx, dw := x+lw+20, cw-lw-20
	dh := 440.0
	c.Card(N{dx, y, dw, dh})
	c.Text(N{dx + 24, y + 20, dw - 48, 28}, s.Name, 20, 600, cW, ngui.AlignLeft)
	c.Text(N{dx + 24, y + 50, dw - 48, 20}, dateStr(s.Start, true)+" · "+durStr(s.Secs), 13, 400, cMut, ngui.AlignLeft)
	stats := [][3]string{
		{"FPS moyen", fmt.Sprintf("%.0f", s.FPSAvg), ""},
		{"1% low", fmt.Sprintf("%.0f", s.FPSLow), ""},
		{"CPU max", tempStr(s.CPUTempMax), fmt.Sprintf("%.0f %% en moyenne", s.CPUAvg)},
		{"GPU max", tempStr(s.GPUTempMax), fmt.Sprintf("%.0f %% en moyenne", s.GPUAvg)},
	}
	sw := (dw - 48 - 30) / 4
	for i, st := range stats {
		sx := dx + 24 + float64(i)*(sw+10)
		c.Box(N{sx, y + 88, sw, 86}, 10, cS2, cLn)
		c.Text(N{sx + 14, y + 98, sw - 28, 18}, st[0], 12, 400, cMut, ngui.AlignLeft)
		c.Text(N{sx + 14, y + 118, sw - 28, 30}, st[1], 24, 600, cW, ngui.AlignLeft)
		c.Text(N{sx + 14, y + 150, sw - 28, 16}, st[2], 11.5, 400, cDimm, ngui.AlignLeft)
	}
	chart := N{dx + 24, y + 196, dw - 48, 160}
	c.Text(N{chart.X, chart.Y - 4, 200, 18}, "FPS pendant la session", 12, 600, cMut, ngui.AlignLeft)
	chart.Y += 20
	chart.H -= 20
	c.Fill(N{chart.X, chart.Bottom(), chart.W, 1}, 0, cLn2)
	if len(s.FPS) > 1 {
		mx := 0.0
		for _, v := range s.FPS {
			mx = math.Max(mx, v)
		}
		pts := make([]float64, 0, 2*len(s.FPS))
		for i, v := range s.FPS {
			pts = append(pts, chart.X+float64(i)*chart.W/float64(len(s.FPS)-1), chart.Bottom()-v/mx*(chart.H-6))
		}
		fill := append(append([]float64{}, pts...), chart.Right(), chart.Bottom(), chart.X, chart.Bottom())
		c.PolyFill(fill, cW.Alpha(20))
		c.Poly(pts, cW, 1.6)
		c.Text(N{chart.Right() - 120, chart.Y - 24, 120, 18}, fmt.Sprintf("max %.0f", mx), 12, 400, cDimm, ngui.AlignRight)
	} else {
		c.Text(chart, "Pas de mesure de FPS sur cette session (jeu non DirectX ?)", 13, 400, cDimm, ngui.AlignCenter)
	}
	by := y + dh - 62
	cw1 := c.ButtonW("Copier le rapport", true)
	c.Button(N{dx + 24, by, cw1, 40}, "hist:copy", "Copier le rapport", "copy", ngui.BtnPrimary, false)
	sw2 := c.ButtonW("Enregistrer sur le Bureau", true)
	c.Button(N{dx + 24 + cw1 + 10, by, sw2, 40}, "hist:save", "Enregistrer sur le Bureau", "download", ngui.BtnNormal, false)
	return math.Max(y+float64(len(u.history))*64, y+dh)
}

// ---------- Optimisations: drivers ----------

func (u *ui) driverCard(c *ngui.Canvas, x, y, cw float64) float64 {
	y = sectionTitle(c, x, y, "Pilotes")
	d := u.driver
	if d == nil {
		c.Text(N{x, y, cw, 30}, "Lecture du pilote graphique…", 14, 400, cMut, ngui.AlignLeft)
		return y + 30
	}
	var rows []row
	status, age := "Version inconnue", ""
	if !d.Date.IsZero() {
		months := int(time.Since(d.Date).Hours() / 24 / 30)
		age = fmt.Sprintf("du %s", d.Date.Format("02/01/2006"))
		status = "À jour"
		if months > 6 {
			status = fmt.Sprintf("Vieux de %d mois", months)
		}
	}
	rw := row{icon: "gpu", title: d.GPU, desc: strings.TrimSpace(fmt.Sprintf("Pilote %s %s", d.Version, age)), tags: []string{status}}
	rw.right, rw.rightW = buttonRight(c, "drv:driver", "Page officielle", ngui.BtnNormal, u.busy["act:driver"])
	rows = append(rows, rw)
	if d.AMD {
		rw = row{icon: "cpu", title: "Pilote chipset AMD", desc: "Installe la dernière version pour les Ryzen : meilleure gestion de l'énergie et du boost."}
		rw.right, rw.rightW = buttonRight(c, "drv:chipset", "Page officielle", ngui.BtnNormal, u.busy["act:chipset"])
		rows = append(rows, rw)
	}
	return u.rowsCard(c, x, y, cw, rows)
}

// ---------- Paramètres: language & updates ----------

func (u *ui) settingsExtra(c *ngui.Canvas, x, y, cw float64) float64 {
	y = sectionTitle(c, x, y, "Langue et mises à jour")
	lang := "fr"
	if langEN {
		lang = "en"
	}
	rows := []row{{title: "Langue", desc: "Language of the interface", rightW: 230, right: func(c *ngui.Canvas, r N) {
		w := c.TW("Français", 13, 600) + c.TW("English", 13, 600) + 58
		u.seg(c, r.Right()-w, r.Y+(r.H-34)/2, "lang:", [][2]string{{"fr", "Français"}, {"en", "English"}}, lang)
	}}}
	rw := row{title: "Mises à jour automatiques", desc: "Vérifie au démarrage puis toutes les 6 heures. Rien ne s'installe sans ton accord."}
	rw.right, rw.rightW = toggleRight("upd:auto", u.cfg.AutoUpdate, false)
	rows = append(rows, rw)
	status := "Version " + u.st.Version + " · à jour"
	switch {
	case u.update != nil:
		status = fmt.Sprintf("Version %s disponible", u.update.Version)
	case u.updateErr != "":
		status = u.updateErr
	}
	rw = row{title: "Vérifier maintenant", desc: status}
	rw.right, rw.rightW = buttonRight(c, "upd:check", "Vérifier", ngui.BtnNormal, u.busy["upd:check"])
	rows = append(rows, rw)
	return u.rowsCard(c, x, y, cw, rows) + 30
}

// ---------- first-run assistant ----------

func (u *ui) onboardingClick(arg string) {
	switch {
	case arg == "next":
		u.obStep++
		if u.obStep == 1 {
			u.loadRecos()
		}
	case arg == "back" && u.obStep > 0:
		u.obStep--
	case strings.HasPrefix(arg, "prof:"):
		u.obProfile = strings.TrimPrefix(arg, "prof:")
	case arg == "finish" || arg == "skip":
		u.showOnboarding = false
		u.saveNow(func(c *config) { c.Onboarded = true })
		if arg == "finish" && u.obProfile != "" {
			name := u.obProfile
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
		}
	}
}

func (u *ui) paintOnboarding(c *ngui.Canvas, w, h float64) {
	c.Fill(N{0, 0, w, h}, 0, cBlack)
	c.HitArea(N{0, 0, w, h}, "ob:bg")
	bw, bh := 720.0, 520.0
	r := N{(w - bw) / 2, (h - bh) / 2, bw, bh}
	logo(c, r.X, r.Y, 44)
	for i := 0; i < 3; i++ {
		col := cLn2
		if i <= u.obStep {
			col = cW
		}
		c.Fill(N{r.Right() - 3*46 + float64(i)*46, r.Y + 19, 38, 5}, 3, col)
	}
	y := r.Y + 90
	switch u.obStep {
	case 0:
		c.Text(N{r.X, y, bw, 40}, "Bienvenue dans Ardent Opti", 32, 600, cW, ngui.AlignLeft)
		y += 52
		c.Para(N{r.X, y, bw - 80, 0}, "En trois étapes, on analyse ton PC, on choisit un profil, et c'est prêt. Tout est réversible : tes réglages Windows d'origine sont sauvegardés avant la moindre modification.", 15, cMut)
		y += 90
		for _, f := range [][3]string{{"star", "Analyse de ta config", "Écran, mémoire, températures, pilotes, double GPU."}, {"bolt", "Un profil adapté", "Performance, Équilibré ou Frais selon ton usage."}, {"game", "Mode Jeu automatique", "Tes jeux sont optimisés dès leur lancement."}} {
			c.Icon(f[0], r.X, y+2, 22, cW)
			c.Text(N{r.X + 38, y, bw - 40, 22}, f[1], 15, 600, cW, ngui.AlignLeft)
			c.Text(N{r.X + 38, y + 23, bw - 40, 20}, f[2], 13, 400, cMut, ngui.AlignLeft)
			y += 62
		}
	case 1:
		c.Text(N{r.X, y, bw, 40}, "Analyse de ton PC", 32, 600, cW, ngui.AlignLeft)
		y += 52
		hwl := strings.Join([]string{u.st.CPU, u.st.GPU, tr(fmt.Sprintf("%.0f Go de RAM", u.st.M.RAMTotal))}, "  ·  ")
		c.Text(N{r.X, y, bw, 22}, hwl, 15, 400, cMut, ngui.AlignLeft)
		y += 44
		if !u.recosLoaded || u.busy["load:recos"] {
			c.Text(N{r.X, y, bw, 30}, "Analyse en cours…", 16, 400, cMut, ngui.AlignLeft)
			break
		}
		cx, cy := r.X+60, y+60
		c.Circle(cx, cy, 52, 0, cS3, 9)
		sc := u.ease("obscore", float64(u.score))
		c.Arc(cx, cy, 52, 9, -90, 360*sc/100, cW)
		c.Text(N{cx - 50, cy - 22, 100, 40}, fmt.Sprintf("%.0f", sc), 34, 700, cW, ngui.AlignCenter)
		tx := r.X + 150
		c.Text(N{tx, y + 20, bw - 150, 26}, fmt.Sprintf("%d points à améliorer", len(u.recos)), 19, 600, cW, ngui.AlignLeft)
		ty := y + 54
		for i, rc := range u.recos {
			if i == 4 {
				break
			}
			dot, ok := map[string]ngui.Color{"haute": cKo, "moyenne": cWa}[rc.Level]
			if !ok {
				dot = cDimm
			}
			c.Circle(tx+4, ty+10, 3, dot, 0, 0)
			c.Text(N{tx + 16, ty, bw - 170, 20}, rc.Title, 13.5, 400, cMut, ngui.AlignLeft)
			ty += 24
		}
	case 2:
		c.Text(N{r.X, y, bw, 40}, "Choisis ton profil", 32, 600, cW, ngui.AlignLeft)
		y += 60
		pw := (bw - 28) / 3
		for i, p := range [][3]string{{"performance", "bolt", "FPS maximum, latence minimale."}, {"equilibre", "chip", "Réglages Windows par défaut + Mode Jeu."}, {"frais", "temp", "Moins de chaleur et de bruit."}} {
			pr := N{r.X + float64(i)*(pw+14), y, pw, 150}
			id := "ob:prof:" + p[0]
			border := cLn
			if u.obProfile == p[0] {
				border = cW
			} else if c.IsHover(id) {
				border = ngui.RGB(70, 70, 70)
			}
			c.Box(pr, 12, cS1, border)
			c.Icon(p[1], pr.X+20, pr.Y+22, 22, cW)
			c.Text(N{pr.X + 20, pr.Y + 58, pw - 40, 24}, profileNames[p[0]], 17, 600, cW, ngui.AlignLeft)
			c.Para(N{pr.X + 20, pr.Y + 88, pw - 40, 0}, p[2], 13, cMut)
			if u.obProfile == p[0] {
				c.Tag(pr.Right()-76, pr.Y+20, "Choisi", true)
			}
			c.HitArea(pr, id)
		}
		y += 172
		c.Para(N{r.X, y, bw, 0}, "Tu peux changer de profil à tout moment, ou ne rien appliquer et tout régler à la main.", 13, cDimm)
	}
	by := r.Bottom() - 48
	switch u.obStep {
	case 2:
		label := "Terminer sans profil"
		if u.obProfile != "" {
			label = "Appliquer et terminer"
		}
		lw := c.ButtonW(label, false) + 10
		c.Button(N{r.Right() - lw, by, lw, 48}, "ob:finish", label, "", ngui.BtnPrimary, false)
	default:
		nw := c.ButtonW("Continuer", false) + 20
		c.Button(N{r.Right() - nw, by, nw, 48}, "ob:next", "Continuer", "", ngui.BtnPrimary, false)
	}
	if u.obStep > 0 {
		c.Button(N{r.X, by, c.ButtonW("Retour", false), 48}, "ob:back", "Retour", "", ngui.BtnNormal, false)
	} else {
		c.Button(N{r.X, by, c.ButtonW("Passer", false), 48}, "ob:skip", "Passer", "", ngui.BtnGhost, false)
	}
}

// dateStr formats a date in the UI language.
func dateStr(t time.Time, year bool) string {
	switch {
	case langEN && year:
		return t.Format("Jan 2, 2006 at 3:04 PM")
	case langEN:
		return t.Format("Jan 2 at 3:04 PM")
	case year:
		return t.Format("02/01/2006 à 15h04")
	}
	return t.Format("02/01 à 15h04")
}

func num(v float64) string {
	if v < 100 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}
