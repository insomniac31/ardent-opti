package main

import (
	"ardent/ngui"
	"fmt"
)

type N = ngui.Rect

// setupBackend is what the installer UI needs from the system.
type setupBackend interface {
	Install(dir string, desktop, startMenu bool) error
	Browse() string
	Finish(launch bool)
}

type setupUI struct {
	be                      setupBackend
	step                    int
	dir                     string
	desktop, startMenu, run bool
	focus                   bool
	err                     string
	version, installed      string
	sizeMB                  int
	progress                float64 // 0..4 shown rows
	installing, installDone bool
	installErr              error
}

func newSetupUI(be setupBackend, dir, version, installed string, sizeMB int) *setupUI {
	return &setupUI{be: be, dir: dir, version: version, installed: installed, sizeMB: sizeMB, desktop: true, startMenu: true, run: true}
}

var steps = []string{"Bienvenue", "Options", "Installation", "Terminé"}

func (s *setupUI) Handle(e ngui.Event) {
	switch e.Kind {
	case ngui.EvTick:
		if s.step == 2 {
			switch {
			case s.installing && s.progress < 2.6:
				s.progress += 0.12
			case !s.installing && s.installErr != nil:
				s.step, s.err, s.progress = 1, s.installErr.Error(), 0
			case !s.installing && s.installDone:
				s.progress += 0.2
				if s.progress >= 4.6 {
					s.step = 3
				}
			}
			ngui.Invalidate()
		}
	case ngui.EvKey, ngui.EvChar:
		if s.focus {
			v, done := ngui.EditKey(s.dir, e, 240)
			s.dir = v
			if done {
				s.focus = false
			}
		} else if e.Kind == ngui.EvKey && e.Key == 13 {
			s.Handle(ngui.Event{Kind: ngui.EvClick, ID: "next"})
		}
		ngui.Invalidate()
	case ngui.EvClick:
		s.focus = e.ID == "dir"
		switch e.ID {
		case "next":
			switch s.step {
			case 0:
				s.step = 1
			case 1:
				s.startInstall()
			case 3:
				s.be.Finish(s.run)
			}
		case "back":
			s.step, s.err = 0, ""
		case "browse":
			if d := s.be.Browse(); d != "" {
				s.dir = d
			}
		case "desk":
			s.desktop = !s.desktop
		case "start":
			s.startMenu = !s.startMenu
		case "run":
			s.run = !s.run
		}
		ngui.Invalidate()
	}
}

func (s *setupUI) startInstall() {
	s.step, s.err, s.progress, s.installing, s.installDone, s.installErr = 2, "", 0, true, false, nil
	dir, desk, start := s.dir, s.desktop, s.startMenu
	go func() {
		err := s.be.Install(dir, desk, start)
		ngui.Post(func() {
			s.installing, s.installErr, s.installDone = false, err, err == nil
			if s.progress < 2 {
				s.progress = 2
			}
		})
	}()
}

func logo(c *ngui.Canvas, x, y, sz float64) {
	k := sz / 64
	c.Box(N{x, y, sz, sz}, 14*k, ngui.Bg, ngui.RGB(51, 51, 51))
	c.PolyFill([]float64{x + 32*k, y + 10*k, x + 52*k, y + 52*k, x + 43*k, y + 52*k, x + 32*k, y + 28*k, x + 21*k, y + 52*k, x + 12*k, y + 52*k}, ngui.White)
	c.Fill(N{x + 24*k, y + 38*k, 17 * k, 5 * k}, 0, ngui.White)
	c.Fill(N{x + 45*k, y + 38*k, 9 * k, 3 * k}, 0, ngui.White)
}

func (s *setupUI) Paint(c *ngui.Canvas, w, h float64) {
	c.Tr = str
	const side = 290.0
	c.Fill(N{0, 0, side, h}, 0, ngui.RGB(9, 9, 9))
	c.Fill(N{side - 1, 0, 1, h}, 0, ngui.Line)
	logo(c, 30, 34, 40)
	c.Text(N{82, 34, 190, 22}, "Ardent Opti", 18, 700, ngui.White, ngui.AlignLeft)
	c.Text(N{82, 56, 190, 18}, "Installation", 12, 400, ngui.Dim, ngui.AlignLeft)
	for i, st := range steps {
		y := 122 + float64(i)*48
		cx, cy := 43.0, y+13
		col := ngui.Dim
		switch {
		case i == s.step:
			c.Circle(cx, cy, 13, ngui.White, 0, 0)
			c.Text(N{cx - 13, cy - 13, 26, 26}, fmt.Sprint(i+1), 12, 600, ngui.Bg, ngui.AlignCenter)
			col = ngui.White
		case i < s.step:
			c.Circle(cx, cy, 13, 0, ngui.White, 1)
			c.Poly([]float64{cx - 5, cy, cx - 1.5, cy + 3.5, cx + 5, cy - 4}, ngui.White, 1.8)
			col = ngui.Muted
		default:
			c.Circle(cx, cy, 13, 0, ngui.RGB(51, 51, 51), 1)
			c.Text(N{cx - 13, cy - 13, 26, 26}, fmt.Sprint(i+1), 12, 600, ngui.Dim, ngui.AlignCenter)
		}
		c.Text(N{68, y, 200, 26}, st, 14, 400, col, ngui.AlignLeft)
	}
	c.Text(N{30, h - 46, 200, 18}, "Version "+s.version, 12, 400, ngui.Dim, ngui.AlignLeft)

	x, cw := side+44, w-side-88
	y := 42.0
	title := func(t string) {
		c.Text(N{x, y, cw, 36}, t, 28, 600, ngui.White, ngui.AlignLeft)
		y += 44
	}
	lead := func(t string) {
		y += c.Para(N{x, y, cw - 40, 0}, t, 14, ngui.Muted) + 6
	}
	btnY := h - 30 - 44
	primary := func(label string) {
		bw := c.ButtonW(label, false) + 8
		c.Button(N{x + cw - bw, btnY, bw, 44}, "next", label, "", ngui.BtnPrimary, false)
	}
	switch s.step {
	case 0:
		if s.installed != "" {
			title("Mettre à jour Ardent Opti")
		} else {
			title("Bienvenue dans Ardent Opti")
		}
		lead("L'optimiseur gratuit qui booste tes FPS, réduit les lags et garde ton PC au frais.")
		y += 22
		feats := [][3]string{
			{"bolt", "Plus de FPS en un clic", "Profils Performance, Équilibré et Frais, ou chaque réglage un par un."},
			{"star", "Conseils adaptés à ta config", "Écran, mémoire, températures, double GPU : tout est analysé."},
			{"layers", "Overlay en jeu", "FPS, 1% low, ping et températures par-dessus tes parties."},
			{"shield", "100 % réversible", "Tes réglages d'origine sont sauvegardés, restauration en un clic."},
		}
		for _, f := range feats {
			c.Icon(f[0], x, y+1, 20, ngui.White)
			c.Text(N{x + 34, y, cw - 34, 20}, f[1], 14, 600, ngui.White, ngui.AlignLeft)
			c.Text(N{x + 34, y + 21, cw - 34, 18}, f[2], 13, 400, ngui.Muted, ngui.AlignLeft)
			y += 56
		}
		c.Text(N{x, btnY, 200, 44}, fmt.Sprintf("Gratuit · %d Mo", s.sizeMB), 12.5, 400, ngui.Dim, ngui.AlignLeft)
		primary("Continuer")
	case 1:
		title("Options d'installation")
		lead("Ardent Opti s'installe pour ton compte Windows, sans droits administrateur.")
		y += 18
		c.Text(N{x, y, cw, 18}, "Dossier d'installation", 13, 400, ngui.Muted, ngui.AlignLeft)
		y += 26
		bw := c.ButtonW("Parcourir", false)
		c.Field(N{x, y, cw - bw - 10, 42}, "dir", s.dir, "", s.focus, true)
		c.Button(N{x + cw - bw, y, bw, 42}, "browse", "Parcourir", "", ngui.BtnNormal, false)
		y += 66
		opts := [][3]string{{"desk", "Raccourci sur le Bureau", "Pour lancer Ardent Opti rapidement."}, {"start", "Raccourci dans le menu Démarrer", "Retrouve l'appli en tapant « Ardent »."}}
		c.Card(N{x, y, cw, 136})
		for i, o := range opts {
			r := N{x, y + float64(i)*68, cw, 68}
			if i > 0 {
				c.Sep(x, r.Y, cw)
			}
			on := map[string]bool{"desk": s.desktop, "start": s.startMenu}[o[0]]
			c.Checkbox(r.X+20, r.Y+24, on)
			c.Text(N{r.X + 56, r.Y + 14, cw - 80, 20}, o[1], 14, 600, ngui.White, ngui.AlignLeft)
			c.Text(N{r.X + 56, r.Y + 35, cw - 80, 18}, o[2], 13, 400, ngui.Muted, ngui.AlignLeft)
			c.HitArea(r, o[0])
		}
		y += 136 + 16
		if s.err != "" {
			c.Para(N{x, y, cw, 0}, s.err, 14, ngui.Bad)
		}
		label := "Installer"
		if s.installed != "" {
			label = "Mettre à jour"
		}
		primary(label)
		bk := c.ButtonW("Retour", false)
		c.Button(N{x + cw - c.ButtonW(label, false) - 8 - 10 - bk, btnY, bk, 44}, "back", "Retour", "", ngui.BtnNormal, false)
	case 2:
		title("Installation en cours")
		lead("Quelques secondes, ne ferme pas cette fenêtre.")
		y += 30
		c.Fill(N{x, y, cw, 4}, 2, ngui.RGB(28, 28, 28))
		c.Fill(N{x, y, cw * clamp(s.progress/4, 0, 1), 4}, 2, ngui.White)
		y += 26
		for i, l := range []string{"Préparation du dossier", "Copie d'Ardent Opti", "Création des raccourcis", "Enregistrement dans Windows"} {
			col := ngui.Dim
			fi := float64(i)
			switch {
			case s.progress >= fi+1:
				col = ngui.Muted
				c.Circle(x+5, y+11, 4.5, col, 0, 0)
			case s.progress >= fi:
				col = ngui.White
				c.Circle(x+5, y+11, 4.5, 0, col, 1.5)
			default:
				c.Circle(x+5, y+11, 4.5, 0, col, 1.5)
			}
			c.Text(N{x + 22, y, cw, 22}, l, 14, 400, col, ngui.AlignLeft)
			y += 32
		}
	case 3:
		c.Circle(x+32, y+32, 32, ngui.White, 0, 0)
		c.Poly([]float64{x + 19, y + 33, x + 28, y + 42, x + 45, y + 23}, ngui.Bg, 3.2)
		y += 92
		title("Ardent Opti est installé")
		lead("Lance l'appli et clique sur « Tout optimiser » pour commencer.")
		y += 18
		tip := "Au lancement, Windows demande l'autorisation administrateur : c'est normal, elle sert à appliquer les optimisations et à mesurer les FPS."
		tipH := float64(len(c.Lines(tip, 13, 400, cw-36)))*13*1.45 + 28
		c.Card(N{x, y, cw, tipH})
		c.Para(N{x + 18, y + 14, cw - 36, 0}, tip, 13, ngui.Muted)
		y += tipH + 22
		r := N{x, y, cw, 60}
		c.Card(r)
		c.Checkbox(r.X+20, r.Y+20, s.run)
		c.Text(N{r.X + 56, r.Y, cw - 80, 60}, "Lancer Ardent Opti maintenant", 14, 600, ngui.White, ngui.AlignLeft)
		c.HitArea(r, "run")
		primary("Terminer")
	}
}

func clamp(v, a, b float64) float64 {
	if v < a {
		return a
	}
	if v > b {
		return b
	}
	return v
}
