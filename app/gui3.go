package main

import (
	"ardent/ngui"
	"fmt"
	"sort"
	"strings"
)

// 0.6 page: Applications — installed apps with size and verdict, bulk uninstall.

type appsState struct {
	apps      []appEntry
	appSel    map[string]bool
	appFilter string // "", "0" bloat, "1" safe, "2" keep
	appQuery  string
	appSort   string // "size" | "name"
	appRun    string // progress while uninstalling
	appDrive  string // "" = all drives, else "C:", "D:"…
	drives    []driveInfo
}

// onDrive tells if an app is shown for the selected drive.
func (u *ui) onDrive(e appEntry) bool { return u.appDrive == "" || e.Drive == u.appDrive }

var verdictLabel = [3]string{"À supprimer", "Sans risque", "Indispensable"}
var verdictTitle = [3]string{"Recommandées à supprimer", "Supprimables sans risque", "Indispensables à Windows"}
var verdictColor = [3]ngui.Color{cWa, cOk, cMut}

func (u *ui) loadApps() {
	u.async("load:apps", func() func() {
		a, d := u.be.InstalledApps(), u.be.Drives()
		return func() {
			u.apps, u.drives = a, d
			keep := map[string]bool{}
			for _, e := range a {
				if u.appSel[e.ID] && e.Verdict != verdictKeep && u.onDrive(e) {
					keep[e.ID] = true
				}
			}
			u.appSel = keep
		}
	})
}

func (u *ui) selectedApps() (list []appEntry, size int64) {
	for _, e := range u.apps {
		if u.appSel[e.ID] {
			list = append(list, e)
			size += e.Size
		}
	}
	return
}

func (u *ui) appsBarShown() bool {
	return u.page == "apps" && (len(u.appSel) > 0 || u.appRun != "")
}

func (u *ui) toggleApp(id string) {
	if u.busy["apps:run"] {
		return
	}
	for _, e := range u.apps {
		if e.ID == id && e.Verdict != verdictKeep && u.onDrive(e) {
			if u.appSel == nil {
				u.appSel = map[string]bool{}
			}
			if u.appSel[id] {
				delete(u.appSel, id)
			} else {
				u.appSel[id] = true
			}
		}
	}
}

func (u *ui) clickApps(arg string) {
	switch {
	case arg == "scan":
		u.loadApps()
	case strings.HasPrefix(arg, "f:"):
		f := strings.TrimPrefix(arg, "f:")
		if f == "all" || f == u.appFilter {
			f = ""
		}
		u.appFilter = f
	case strings.HasPrefix(arg, "drive:") && !u.busy["apps:run"]:
		u.appDrive = strings.TrimPrefix(arg, "drive:")
		for _, e := range u.apps { // only apps of the chosen drive stay ticked
			if !u.onDrive(e) {
				delete(u.appSel, e.ID)
			}
		}
	case strings.HasPrefix(arg, "sort:"):
		u.appSort = strings.TrimPrefix(arg, "sort:")
	case arg == "reco" && !u.busy["apps:run"]:
		if u.appSel == nil {
			u.appSel = map[string]bool{}
		}
		for _, e := range u.apps {
			if e.Verdict == verdictBloat && u.onDrive(e) {
				u.appSel[e.ID] = true
			}
		}
	case arg == "none" && !u.busy["apps:run"]:
		u.appSel = nil
	case arg == "run":
		u.askUninstall()
	}
}

func (u *ui) askUninstall() {
	list, size := u.selectedApps()
	if len(list) == 0 || u.busy["apps:run"] {
		return
	}
	title := fmt.Sprintf("Désinstaller %d applis ?", len(list))
	if len(list) == 1 {
		title = fmt.Sprintf("Désinstaller %s ?", list[0].Name)
	}
	text := "Un point de restauration Windows est créé d'abord. Certaines applis ouvrent leur propre fenêtre de désinstallation : suis-la jusqu'au bout."
	if size > 0 {
		text = fmt.Sprintf("Environ %s seront libérés. ", sizeStr(size)) + text
	}
	u.confirm(title, text, "Désinstaller", func() { u.runUninstall(list) })
}

func (u *ui) runUninstall(list []appEntry) {
	progress := func(s string) { ngui.Post(func() { u.appRun = s; ngui.Invalidate() }) }
	u.appRun = "Création du point de restauration…"
	u.async("apps:run", func() func() {
		rpErr := ""
		if _, err := u.be.Action("restorepoint"); err != nil {
			rpErr = err.Error()
		}
		var fails []string
		var freed int64
		done := 0
		for i, e := range list {
			progress(fmt.Sprintf("Désinstallation %d/%d : %s", i+1, len(list), e.Name))
			if err := u.be.UninstallApp(e.ID); err != nil {
				fails = append(fails, err.Error())
				continue
			}
			done++
			freed += e.Size
		}
		return func() {
			u.appRun, u.appSel = "", nil
			switch {
			case len(fails) == 0:
				u.toast(fmt.Sprintf("%d applis désinstallées · %s libérés", done, sizeStr(freed)), false)
			default:
				u.toast(fmt.Sprintf("%d désinstallées, %d en échec : %s", done, len(fails), fails[0]), true)
			}
			if rpErr != "" {
				u.toast(rpErr, true)
			}
			u.loadApps()
		}
	})
}

// ---------- painting ----------

func pill(c *ngui.Canvas, x, y float64, label string, col ngui.Color) float64 {
	w := c.TW(label, 11.5, 600) + 18
	r := N{x, y, w, 22}
	c.Box(r, 11, col.Alpha(28), col.Alpha(110))
	c.Text(r, label, 11.5, 600, col, ngui.AlignCenter)
	return w
}

func (u *ui) pageApps(c *ngui.Canvas, x, cw float64) float64 {
	y := header(c, x, cw, "Applications", "Tout ce qui est installé, avec sa taille et notre avis. Coche, puis désinstalle en un clic.")
	bw := c.ButtonW("Réanalyser", false)
	c.Button(N{x + cw - bw, 36, bw, 40}, "apps:scan", "Réanalyser", "", ngui.BtnNormal, u.busy["load:apps"])
	if u.apps == nil {
		c.Card(N{x, y, cw, 90})
		c.Text(N{x, y, cw, 90}, "Analyse des applis installées… (jusqu'à une minute)", 14, 400, cMut, ngui.AlignCenter)
		return y + 90
	}

	y = u.driveCards(c, x, y, cw)

	// summary cards double as filters
	var count [3]int
	var total [3]int64
	for _, e := range u.apps {
		if !u.onDrive(e) {
			continue
		}
		count[e.Verdict]++
		total[e.Verdict] += e.Size
	}
	gap := 16.0
	w3 := (cw - 2*gap) / 3
	for v := 0; v < 3; v++ {
		r := N{x + float64(v)*(w3+gap), y, w3, 100}
		id := fmt.Sprintf("apps:f:%d", v)
		c.Card(r)
		if u.appFilter == fmt.Sprint(v) {
			c.Border(r, ngui.Radius, cW, 1.4)
		} else if c.IsHover(id) {
			c.Border(r, ngui.Radius, cLn2, 1.4)
		}
		c.Text(N{r.X + 20, r.Y + 14, 120, 34}, fmt.Sprint(count[v]), 28, 700, verdictColor[v], ngui.AlignLeft)
		c.Text(N{r.X + 20, r.Y + 50, r.W - 40, 20}, verdictTitle[v], 14, 600, cW, ngui.AlignLeft)
		sz := "—"
		if total[v] > 0 {
			sz = sizeStr(total[v])
		}
		c.Text(N{r.X + 20, r.Y + 71, r.W - 40, 18}, sz, 13, 400, cMut, ngui.AlignLeft)
		c.HitArea(r, id)
	}
	y += 100 + 24

	// toolbar
	c.Field(N{x, y, 280, 40}, "field:appsearch", u.appQuery, "Rechercher une appli", u.focus == "field:appsearch", false)
	cur := u.appFilter
	if cur == "" {
		cur = "all"
	}
	u.seg(c, x+296, y+3, "apps:f:", [][2]string{{"all", "Toutes"}, {"0", verdictLabel[0]}, {"1", verdictLabel[1]}, {"2", verdictLabel[2]}}, cur)
	if count[0] > 0 {
		rw := c.ButtonW("Cocher les recommandées", false)
		c.Button(N{x + cw - rw, y, rw, 40}, "apps:reco", "Cocher les recommandées", "", ngui.BtnNormal, u.busy["apps:run"])
	}
	y += 56

	// list
	q := strings.ToLower(strings.TrimSpace(u.appQuery))
	var list []appEntry
	for _, e := range u.apps {
		if !u.onDrive(e) || u.appFilter != "" && fmt.Sprint(e.Verdict) != u.appFilter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.Publisher), q) {
			continue
		}
		list = append(list, e)
	}
	if u.appSort == "name" {
		sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	} else {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Size > list[j].Size })
	}

	const rh = 62.0
	h := 44 + float64(max(len(list), 1))*rh
	c.Card(N{x, y, cw, h})
	sizeX, tagX := x+cw*.62, x+cw*.78
	for _, col := range []struct {
		id, label string
		r         N
		al        int
	}{
		{"name", "Application", N{x + 56, y, 200, 44}, ngui.AlignLeft},
		{"size", "Taille", N{sizeX, y, cw * .12, 44}, ngui.AlignRight},
		{"", "Avis", N{tagX, y, 120, 44}, ngui.AlignLeft},
	} {
		color := cDimm
		cur := u.appSort
		if cur == "" {
			cur = "size"
		}
		if col.id != "" && (cur == col.id || c.IsHover("apps:sort:"+col.id)) {
			color = cW
		}
		c.Text(col.r, col.label, 12, 600, color, col.al)
		if col.id != "" {
			c.HitArea(col.r, "apps:sort:"+col.id)
		}
	}
	if len(list) == 0 {
		c.Text(N{x, y + 44, cw, rh}, "Aucune appli", 14, 400, cMut, ngui.AlignCenter)
	}
	for i, e := range list {
		ry := y + 44 + float64(i)*rh
		c.Sep(x, ry, cw)
		r := N{x, ry, cw, rh}
		id := "app:" + e.ID
		sel := u.appSel[e.ID]
		if e.Verdict == verdictKeep {
			c.Icon("shield", x+20, ry+20, 20, cDimm)
		} else {
			if sel {
				c.Fill(N{x + 1, ry + 1, cw - 2, rh - 1}, 0, cS2)
			} else if c.IsHover(id) {
				c.Fill(N{x + 1, ry + 1, cw - 2, rh - 1}, 0, cS2.Alpha(150))
			}
			c.Checkbox(x+20, ry+21, sel)
			c.HitArea(r, id)
		}
		nameMax := sizeX - (x + 56) - 24
		name := ngui.Ellipsize(c, e.Name, 14, 600, nameMax)
		c.Text(N{x + 56, ry + 11, nameMax, 20}, name, 14, 600, cW, ngui.AlignLeft)
		if sub := strings.Trim(e.Drive+" · "+e.Publisher, " ·"); sub != "" {
			nx := x + 56 + c.TW(name, 14, 600) + 10
			if pw := sizeX - 24 - nx; pw > 60 {
				c.Text(N{nx, ry + 12, pw, 18}, ngui.Ellipsize(c, sub, 12.5, 400, pw), 12.5, 400, cDimm, ngui.AlignLeft)
			}
		}
		c.Text(N{x + 56, ry + 33, nameMax, 18}, e.Why, 12.5, 400, cMut, ngui.AlignLeft)
		sz := "—"
		if e.Size > 0 {
			sz = sizeStr(e.Size)
		}
		c.Text(N{sizeX, ry, cw * .12, rh}, sz, 14, 600, cW, ngui.AlignRight)
		pill(c, tagX, ry+20, verdictLabel[e.Verdict], verdictColor[e.Verdict])
	}
	return y + h
}

func (u *ui) appsBar(c *ngui.Canvas, w, h float64) {
	r := N{sideW, h - 72, w - sideW, 72}
	c.Fill(r, 0, cBlack)
	c.Fill(N{r.X, r.Y, r.W, 1}, 0, cLn)
	running := u.busy["apps:run"]
	if running {
		c.Text(N{r.X + 40, r.Y, r.W - 80, r.H}, u.appRun, 14, 600, cW, ngui.AlignLeft)
		return
	}
	list, size := u.selectedApps()
	label := fmt.Sprintf("%d applis sélectionnées", len(list))
	if len(list) == 1 {
		label = "1 appli sélectionnée"
	}
	if size > 0 {
		label += " · " + fmt.Sprintf("%s à libérer", sizeStr(size))
	}
	c.Text(N{r.X + 40, r.Y, 520, r.H}, label, 14, 600, cW, ngui.AlignLeft)
	ub := c.ButtonW("Désinstaller", true)
	nb := c.ButtonW("Tout décocher", false)
	c.Button(N{w - 40 - ub, r.Y + 16, ub, 40}, "apps:run", "Désinstaller", "trash", ngui.BtnPrimary, false)
	c.Button(N{w - 40 - ub - 12 - nb, r.Y + 16, nb, 40}, "apps:none", "Tout décocher", "", ngui.BtnNormal, false)
}

// driveCards draws the drive picker ("Tous les disques", C:, D:…) when the PC has more than one drive.
func (u *ui) driveCards(c *ngui.Canvas, x, y, cw float64) float64 {
	if len(u.drives) < 2 {
		return y
	}
	n := float64(len(u.drives) + 1)
	gap := 12.0
	w := (cw - (n-1)*gap) / n
	for i := 0; i <= len(u.drives); i++ {
		r := N{x + float64(i)*(w+gap), y, w, 78}
		letter, title, sub, pct := "", "Tous les disques", fmt.Sprintf("%d applis", len(u.apps)), -1.0
		if i > 0 {
			d := u.drives[i-1]
			letter = d.Letter
			title = d.Letter + " " + d.Label
			if d.System {
				title = d.Letter + " Windows"
			} else if d.Label == "" {
				title = d.Letter + " Disque local"
			}
			sub = fmt.Sprintf("%s libres sur %s", sizeStr(d.Free), sizeStr(d.Total))
			pct = 1 - float64(d.Free)/float64(d.Total)
		}
		id := "apps:drive:" + letter
		c.Card(r)
		if u.appDrive == letter {
			c.Border(r, ngui.Radius, cW, 1.4)
		} else if c.IsHover(id) {
			c.Border(r, ngui.Radius, cLn2, 1.4)
		}
		c.Icon("disk", r.X+16, r.Y+14, 18, cMut)
		c.Text(N{r.X + 42, r.Y + 12, r.W - 58, 22}, ngui.Ellipsize(c, title, 14, 600, r.W-58), 14, 600, cW, ngui.AlignLeft)
		c.Text(N{r.X + 16, r.Y + 38, r.W - 32, 18}, sub, 12.5, 400, cMut, ngui.AlignLeft)
		if pct >= 0 {
			bar := N{r.X + 16, r.Y + 62, r.W - 32, 4}
			c.Fill(bar, 2, cS3)
			col := cW
			if pct > .9 {
				col = cWa
			}
			c.Fill(N{bar.X, bar.Y, bar.W * pct, 4}, 2, col)
		}
		c.HitArea(r, id)
	}
	return y + 78 + 20
}
