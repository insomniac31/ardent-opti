// Package ngui is a tiny native UI toolkit: pages draw into a portable display
// list (Canvas); on Windows it is painted with GDI+, elsewhere it can be dumped
// to JSON and previewed as a PNG.
package ngui

import (
	"math"
	"strings"
	"unicode/utf8"
)

type Color uint32 // 0xAARRGGBB

func RGB(r, g, b uint8) Color { return Color(0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)) }

// Alpha returns c with alpha a (0..255).
func (c Color) Alpha(a uint8) Color { return c&0x00FFFFFF | Color(a)<<24 }

type Rect struct{ X, Y, W, H float64 }

func (r Rect) Contains(x, y float64) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }
func (r Rect) Inset(dx, dy float64) Rect  { return Rect{r.X + dx, r.Y + dy, r.W - 2*dx, r.H - 2*dy} }
func (r Rect) Right() float64             { return r.X + r.W }
func (r Rect) Bottom() float64            { return r.Y + r.H }

const (
	AlignLeft = iota
	AlignCenter
	AlignRight
)

// Op is one drawing instruction. K: rect | text | poly | circle | arc | clip | unclip.
type Op struct {
	K      string    `json:"k"`
	X      float64   `json:"x,omitempty"`
	Y      float64   `json:"y,omitempty"`
	W      float64   `json:"w,omitempty"`
	H      float64   `json:"h,omitempty"`
	R      float64   `json:"r,omitempty"`  // corner radius / circle radius
	Fill   Color     `json:"f,omitempty"`  // 0 = none
	Stroke Color     `json:"s,omitempty"`  // 0 = none
	SW     float64   `json:"sw,omitempty"` // stroke width
	Text   string    `json:"t,omitempty"`
	Size   float64   `json:"sz,omitempty"`
	Weight int       `json:"wt,omitempty"` // 400 | 600 | 700
	Mono   bool      `json:"mono,omitempty"`
	Align  int       `json:"al,omitempty"`
	Wrap   bool      `json:"wrap,omitempty"`
	Pts    []float64 `json:"pts,omitempty"`
	A0     float64   `json:"a0,omitempty"`
	A1     float64   `json:"a1,omitempty"` // sweep (degrees)
}

type Hit struct {
	R    Rect
	ID   string
	Hand bool
}

// Measurer gives text widths in logical pixels.
type Measurer interface {
	TextWidth(s string, size float64, weight int, mono bool) float64
}

// Approx is a font-free measurer (tests / previews).
type Approx struct{}

func (Approx) TextWidth(s string, size float64, weight int, mono bool) float64 {
	k := 0.53
	if mono {
		k = 0.6
	} else if weight >= 600 {
		k = 0.56
	}
	return float64(utf8.RuneCountInString(s)) * size * k
}

type Canvas struct {
	Ops   []Op
	Hits  []Hit
	M     Measurer            `json:"-"`
	Hover string              `json:"-"` // hit id under the mouse
	Down  string              `json:"-"` // hit id being pressed
	OffY  float64             `json:"-"` // vertical translation (scrolling)
	Tr    func(string) string `json:"-"` // translation applied to every text (nil = none)
	clip  []Rect
}

func NewCanvas(m Measurer) *Canvas { return &Canvas{M: m} }

func (c *Canvas) tr(s string) string {
	if c.Tr == nil {
		return s
	}
	return c.Tr(s)
}

func (c *Canvas) add(o Op) { o.Y += c.OffY; c.Ops = append(c.Ops, o) }

func (c *Canvas) Fill(r Rect, radius float64, col Color) {
	c.add(Op{K: "rect", X: r.X, Y: r.Y, W: r.W, H: r.H, R: radius, Fill: col})
}

func (c *Canvas) Border(r Rect, radius float64, col Color, w float64) {
	c.add(Op{K: "rect", X: r.X, Y: r.Y, W: r.W, H: r.H, R: radius, Stroke: col, SW: w})
}

func (c *Canvas) Box(r Rect, radius float64, fill, border Color) {
	c.add(Op{K: "rect", X: r.X, Y: r.Y, W: r.W, H: r.H, R: radius, Fill: fill, Stroke: border, SW: 1})
}

// Text draws one line, vertically centered in r, ellipsized if too long.
func (c *Canvas) Text(r Rect, s string, size float64, weight int, col Color, align int) {
	s = c.tr(s)
	c.add(Op{K: "text", X: r.X, Y: r.Y, W: r.W, H: r.H, Text: s, Size: size, Weight: weight, Fill: col, Align: align})
}

func (c *Canvas) Mono(r Rect, s string, size float64, weight int, col Color, align int) {
	s = c.tr(s)
	c.add(Op{K: "text", X: r.X, Y: r.Y, W: r.W, H: r.H, Text: s, Size: size, Weight: weight, Fill: col, Align: align, Mono: true})
}

// Para draws wrapped text from the top of r and returns the height used.
func (c *Canvas) Para(r Rect, s string, size float64, col Color) float64 {
	lines := c.Lines(s, size, 400, r.W)
	h := float64(len(lines)) * size * 1.45
	c.add(Op{K: "text", X: r.X, Y: r.Y, W: r.W, H: h + 2, Text: strings.Join(lines, "\n"), Size: size, Weight: 400, Fill: col, Wrap: true})
	return h
}

// Lines word-wraps s to width w.
func (c *Canvas) Lines(s string, size float64, weight int, w float64) []string {
	s = c.tr(s)
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if line != "" && c.M.TextWidth(try, size, weight, false) > w {
				out = append(out, line)
				line = word
			} else {
				line = try
			}
		}
		out = append(out, line)
	}
	return out
}

func (c *Canvas) TW(s string, size float64, weight int) float64 {
	return c.M.TextWidth(c.tr(s), size, weight, false)
}

func (c *Canvas) Poly(pts []float64, col Color, w float64) {
	p := append([]float64(nil), pts...)
	for i := 1; i < len(p); i += 2 {
		p[i] += c.OffY
	}
	c.Ops = append(c.Ops, Op{K: "poly", Pts: p, Stroke: col, SW: w})
}

func (c *Canvas) PolyFill(pts []float64, col Color) {
	p := append([]float64(nil), pts...)
	for i := 1; i < len(p); i += 2 {
		p[i] += c.OffY
	}
	c.Ops = append(c.Ops, Op{K: "poly", Pts: p, Fill: col})
}

func (c *Canvas) Circle(cx, cy, r float64, fill, stroke Color, w float64) {
	c.add(Op{K: "circle", X: cx, Y: cy, R: r, Fill: fill, Stroke: stroke, SW: w})
}

// Arc strokes an arc; angles in degrees, 0 = 3 o'clock, clockwise.
func (c *Canvas) Arc(cx, cy, r, w float64, start, sweep float64, col Color) {
	c.add(Op{K: "arc", X: cx, Y: cy, R: r, SW: w, A0: start, A1: sweep, Stroke: col})
}

func (c *Canvas) Clip(r Rect) {
	c.clip = append(c.clip, r)
	c.Ops = append(c.Ops, Op{K: "clip", X: r.X, Y: r.Y, W: r.W, H: r.H})
}

func (c *Canvas) Unclip() {
	c.clip = c.clip[:len(c.clip)-1]
	if n := len(c.clip); n > 0 {
		r := c.clip[n-1]
		c.Ops = append(c.Ops, Op{K: "clip", X: r.X, Y: r.Y, W: r.W, H: r.H})
	} else {
		c.Ops = append(c.Ops, Op{K: "unclip"})
	}
}

// HitArea registers a clickable zone (in un-scrolled layout coordinates).
func (c *Canvas) HitArea(r Rect, id string) {
	r.Y += c.OffY
	if n := len(c.clip); n > 0 { // ignore parts scrolled out of view
		cl := c.clip[n-1]
		top, bot := math.Max(r.Y, cl.Y), math.Min(r.Bottom(), cl.Bottom())
		if bot <= top {
			return
		}
		r.Y, r.H = top, bot-top
	}
	c.Hits = append(c.Hits, Hit{r, id, true})
}

// HitAt returns the top-most hit id at (x, y).
func (c *Canvas) HitAt(x, y float64) string {
	for i := len(c.Hits) - 1; i >= 0; i-- {
		if c.Hits[i].R.Contains(x, y) {
			return c.Hits[i].ID
		}
	}
	return ""
}

// IsHover reports whether id is under the mouse.
func (c *Canvas) IsHover(id string) bool { return id != "" && c.Hover == id }

// ---------- events ----------

const (
	EvClick = iota + 1
	EvDown
	EvUp
	EvMove
	EvWheel
	EvKey
	EvChar
	EvTick
	EvResize
	EvPaste // Text holds the clipboard text (Ctrl+V)
	EvFrame // animation frame
)

const (
	ModShift = 1
	ModCtrl  = 2
	ModAlt   = 4
)

type Event struct {
	Kind  int
	X, Y  float64
	ID    string // hit under the pointer
	Delta float64
	Key   int // virtual-key code
	Mods  int
	Char  rune
	Btn   bool // left button held (EvMove)
	Text  string
}

// App is implemented by programs using ngui.
type App interface {
	Paint(c *Canvas, w, h float64)
	Handle(e Event)
}

// Host hooks; replaced by the Windows backend.
var (
	Invalidate = func() {}
	Post       = func(f func()) { f() }
	Menu       = func(items []MenuItem) int { return 0 }
	// Frame asks for one more animation frame (~60 fps) after the current paint.
	Frame = func() {}
)

type MenuItem struct {
	ID       int
	Label    string
	Disabled bool
	Checked  bool
	Sep      bool
}

// ---------- icons (24x24 stroke drawings) ----------

type shape struct {
	pts    []float64 // polyline
	circle []float64 // cx, cy, r
	closed bool
}

var icons = map[string][]shape{
	"home":     {{pts: []float64{3, 11, 12, 4, 21, 11, 21, 20, 15, 20, 15, 14, 9, 14, 9, 20, 3, 20, 3, 11}}},
	"star":     {{circle: []float64{12, 12, 3.5}}, {pts: []float64{12, 2.5, 12, 5.5}}, {pts: []float64{12, 18.5, 12, 21.5}}, {pts: []float64{2.5, 12, 5.5, 12}}, {pts: []float64{18.5, 12, 21.5, 12}}, {pts: []float64{5.3, 5.3, 7.4, 7.4}}, {pts: []float64{16.6, 16.6, 18.7, 18.7}}, {pts: []float64{5.3, 18.7, 7.4, 16.6}}, {pts: []float64{16.6, 7.4, 18.7, 5.3}}},
	"bolt":     {{pts: []float64{13, 2, 4, 14, 11, 14, 10, 22, 19, 10, 12, 10, 13, 2}}},
	"broom":    {{pts: []float64{14, 4, 20, 10, 15, 15, 9, 9, 14, 4}}, {pts: []float64{9, 9, 4, 14, 10, 20, 15, 15}}, {pts: []float64{3, 21, 7, 17}}},
	"list":     {{pts: []float64{8, 6, 21, 6}}, {pts: []float64{8, 12, 21, 12}}, {pts: []float64{8, 18, 21, 18}}, {circle: []float64{4, 6, .6}}, {circle: []float64{4, 12, .6}}, {circle: []float64{4, 18, .6}}},
	"layers":   {{pts: []float64{3, 4, 21, 4, 21, 17, 3, 17, 3, 4}}, {pts: []float64{7, 8, 13, 8}}, {pts: []float64{7, 11, 11, 11}}, {pts: []float64{8, 21, 16, 21}}},
	"gear":     {{circle: []float64{12, 12, 3}}, {circle: []float64{12, 12, 7.5}}, {pts: []float64{12, 1.5, 12, 4.5}}, {pts: []float64{12, 19.5, 12, 22.5}}, {pts: []float64{1.5, 12, 4.5, 12}}, {pts: []float64{19.5, 12, 22.5, 12}}, {pts: []float64{4.6, 4.6, 6.7, 6.7}}, {pts: []float64{17.3, 17.3, 19.4, 19.4}}, {pts: []float64{4.6, 19.4, 6.7, 17.3}}, {pts: []float64{17.3, 6.7, 19.4, 4.6}}},
	"cpu":      {{pts: []float64{5, 5, 19, 5, 19, 19, 5, 19, 5, 5}}, {pts: []float64{9, 9, 15, 9, 15, 15, 9, 15, 9, 9}}, {pts: []float64{9, 2, 9, 5}}, {pts: []float64{15, 2, 15, 5}}, {pts: []float64{9, 19, 9, 22}}, {pts: []float64{15, 19, 15, 22}}, {pts: []float64{2, 9, 5, 9}}, {pts: []float64{2, 15, 5, 15}}, {pts: []float64{19, 9, 22, 9}}, {pts: []float64{19, 15, 22, 15}}},
	"gpu":      {{pts: []float64{2, 6, 22, 6, 22, 18, 2, 18, 2, 6}}, {circle: []float64{9, 12, 3}}, {pts: []float64{15, 10, 19, 10}}, {pts: []float64{15, 14, 19, 14}}},
	"ram":      {{pts: []float64{2, 7, 22, 7, 22, 17, 2, 17, 2, 7}}, {pts: []float64{6, 10, 6, 14}}, {pts: []float64{10, 10, 10, 14}}, {pts: []float64{14, 10, 14, 14}}, {pts: []float64{18, 10, 18, 14}}, {pts: []float64{5, 17, 5, 20}}, {pts: []float64{19, 17, 19, 20}}},
	"net":      {{pts: []float64{2, 9, 7, 5.5, 12, 4.5, 17, 5.5, 22, 9}}, {pts: []float64{5, 12.5, 8.5, 10.3, 12, 9.6, 15.5, 10.3, 19, 12.5}}, {pts: []float64{8.5, 16, 12, 14.5, 15.5, 16}}, {circle: []float64{12, 19.5, .7}}},
	"game":     {{pts: []float64{6.5, 6, 17.5, 6, 20.5, 8, 22, 15.5, 20.5, 18, 18, 18, 15.5, 15, 8.5, 15, 6, 18, 3.5, 18, 2, 15.5, 3.5, 8, 6.5, 6}}, {pts: []float64{6, 11, 10, 11}}, {pts: []float64{8, 9, 8, 13}}, {circle: []float64{15.5, 11.5, .6}}, {circle: []float64{18, 9.8, .6}}},
	"shield":   {{pts: []float64{12, 22, 6, 18.5, 4, 13, 4, 5, 12, 2, 20, 5, 20, 13, 18, 18.5, 12, 22}}},
	"trash":    {{pts: []float64{3, 6, 21, 6}}, {pts: []float64{8, 6, 8, 3.5, 16, 3.5, 16, 6}}, {pts: []float64{5.5, 6, 7, 21, 17, 21, 18.5, 6}}},
	"temp":     {{pts: []float64{10, 14.5, 10, 4, 11, 2.6, 13, 2.6, 14, 4, 14, 14.5}}, {circle: []float64{12, 17.5, 4}}},
	"dots":     {{circle: []float64{5, 12, 1}}, {circle: []float64{12, 12, 1}}, {circle: []float64{19, 12, 1}}},
	"check":    {{pts: []float64{5, 12.5, 10, 17, 19, 7}}},
	"apps":     {{pts: []float64{4, 4, 10, 4, 10, 10, 4, 10, 4, 4}}, {pts: []float64{14, 4, 20, 4, 20, 10, 14, 10, 14, 4}}, {pts: []float64{4, 14, 10, 14, 10, 20, 4, 20, 4, 14}}, {pts: []float64{14, 17, 20, 17}}, {pts: []float64{17, 14, 17, 20}}},
	"disk":     {{pts: []float64{3, 7, 21, 7, 21, 17, 3, 17, 3, 7}}, {pts: []float64{6, 12, 12, 12}}, {circle: []float64{17, 12, 1}}},
	"folder":   {{pts: []float64{3, 6, 9, 6, 11, 8, 21, 8, 21, 19, 3, 19, 3, 6}}},
	"chip":     {{pts: []float64{4, 7, 20, 7}}, {pts: []float64{4, 12, 20, 12}}, {pts: []float64{4, 17, 14, 17}}},
	"gauge":    {{pts: []float64{3.5, 17, 3, 14, 4, 10, 6.5, 6.8, 10, 5, 14, 5, 17.5, 6.8, 20, 10, 21, 14, 20.5, 17}}, {pts: []float64{12, 15, 16, 9}}, {circle: []float64{12, 15, 1.2}}},
	"clock":    {{circle: []float64{12, 12, 9}}, {pts: []float64{12, 7, 12, 12, 15.5, 14}}},
	"download": {{pts: []float64{12, 3, 12, 15}}, {pts: []float64{7, 10, 12, 15, 17, 10}}, {pts: []float64{4, 19, 20, 19}}},
	"globe":    {{circle: []float64{12, 12, 9}}, {pts: []float64{3, 12, 21, 12}}, {pts: []float64{12, 3, 8.5, 7.5, 7.5, 12, 8.5, 16.5, 12, 21, 15.5, 16.5, 16.5, 12, 15.5, 7.5, 12, 3}}},
	"copy":     {{pts: []float64{8, 8, 20, 8, 20, 20, 8, 20, 8, 8}}, {pts: []float64{16, 8, 16, 4, 4, 4, 4, 16, 8, 16}}},
	"power":    {{pts: []float64{12, 3, 12, 11}}, {pts: []float64{7, 6, 4.6, 9, 4, 13, 5.5, 17, 9, 20, 12, 20.5, 15, 20, 18.5, 17, 20, 13, 19.4, 9, 17, 6}}},
}

// Icon draws a named icon in a size x size box at (x, y).
func (c *Canvas) Icon(name string, x, y, size float64, col Color) {
	k := size / 24
	w := math.Max(1.3, 1.7*k)
	for _, s := range icons[name] {
		if s.circle != nil {
			cx, cy, r := x+s.circle[0]*k, y+s.circle[1]*k, s.circle[2]*k
			if s.circle[2] < 1.2 {
				c.Circle(cx, cy, math.Max(r, 1.1), col, 0, 0)
			} else {
				c.Circle(cx, cy, r, 0, col, w)
			}
			continue
		}
		p := make([]float64, len(s.pts))
		for i := 0; i < len(p); i += 2 {
			p[i], p[i+1] = x+s.pts[i]*k, y+s.pts[i+1]*k
		}
		c.Poly(p, col, w)
	}
}

// Add appends a raw op (scroll offset applied).
func (c *Canvas) Add(o Op) { c.add(o) }
