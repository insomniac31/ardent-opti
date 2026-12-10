package ngui

import "strings"

// Theme: full black, white text.
var (
	Bg     = RGB(0, 0, 0)
	S1     = RGB(10, 10, 10)
	S2     = RGB(18, 18, 18)
	S3     = RGB(26, 26, 26)
	Line   = RGB(31, 31, 31)
	Line2  = RGB(44, 44, 44)
	White  = RGB(255, 255, 255)
	Muted  = RGB(160, 160, 160)
	Dim    = RGB(99, 99, 99)
	Good   = RGB(94, 224, 138)
	Warn   = RGB(245, 196, 81)
	Bad    = RGB(255, 92, 92)
	Radius = 12.0
)

const (
	BtnNormal = iota
	BtnPrimary
	BtnDanger
	BtnGhost
)

// ButtonW returns the natural width of a button.
func (c *Canvas) ButtonW(label string, icon bool) float64 {
	w := c.TW(label, 14, 600) + 32
	if icon {
		w += 26
	}
	return w
}

// Button draws a button; busy shows a spinner-ish "…" state.
func (c *Canvas) Button(r Rect, id, label, icon string, kind int, busy bool) {
	hover := c.IsHover(id) && !busy
	fill, border, fg := S2, Line2, White
	switch kind {
	case BtnPrimary:
		fill, border, fg = White, White, Bg
		if hover {
			fill, border = RGB(225, 225, 225), RGB(225, 225, 225)
		}
	case BtnDanger:
		if hover {
			border, fg = Bad, Bad
		}
	case BtnGhost:
		fill, border = 0, 0
		if hover {
			fill = S3
		}
	default:
		if hover {
			fill, border = S3, RGB(70, 70, 70)
		}
	}
	if busy {
		fill = fill.Alpha(150)
	}
	c.Box(r, 9, fill, border)
	if busy {
		label = "Patiente…"
		icon = ""
	}
	if icon == "" {
		c.Text(r, label, 14, 600, fg, AlignCenter)
	} else {
		x := r.X + (r.W-c.TW(label, 14, 600))/2 - 13
		c.Icon(icon, x, r.Y+(r.H-18)/2, 18, fg)
		c.Text(Rect{x + 26, r.Y, r.Right() - x - 30, r.H}, label, 14, 600, fg, AlignLeft)
	}
	if !busy {
		c.HitArea(r, id)
	}
}

// Toggle draws a switch (44x24) at (x, y).
func (c *Canvas) Toggle(x, y float64, id string, on, busy bool) {
	t := 0.0
	if on {
		t = 1
	}
	c.ToggleT(x, y, id, t, busy)
}

func mix(a, b Color, t float64) Color {
	ch := func(s uint) Color {
		x, y := float64(a>>s&255), float64(b>>s&255)
		return Color(x+(y-x)*t+.5) << s
	}
	return ch(24) | ch(16) | ch(8) | ch(0)
}

// ToggleT draws a switch at animation position t (0 = off, 1 = on).
func (c *Canvas) ToggleT(x, y float64, id string, t float64, busy bool) {
	r := Rect{x, y, 44, 24}
	on := t > .5
	track, knob, kx := mix(RGB(38, 38, 38), White, t), mix(RGB(138, 138, 138), Bg, t), x+12+20*t
	if c.IsHover(id) && !on {
		track = RGB(52, 52, 52)
	}
	if busy {
		track = track.Alpha(120)
	}
	c.Fill(r, 12, track)
	c.Circle(kx, y+12, 9, knob, 0, 0)
	if !busy {
		c.HitArea(r.Inset(-4, -4), id)
	}
}

// Checkbox draws a 20x20 check box.
func (c *Canvas) Checkbox(x, y float64, on bool) {
	r := Rect{x, y, 20, 20}
	if on {
		c.Fill(r, 6, White)
		c.Poly([]float64{x + 5, y + 10.5, x + 8.5, y + 14, x + 15, y + 6.5}, Bg, 2.2)
	} else {
		c.Border(r, 6, RGB(85, 85, 85), 1.5)
	}
}

// Tag draws a small pill and returns its width.
func (c *Canvas) Tag(x, y float64, label string, filled bool) float64 {
	w := c.TW(label, 11, 600) + 16
	r := Rect{x, y, w, 20}
	if filled {
		c.Fill(r, 10, White)
		c.Text(r, label, 11, 600, Bg, AlignCenter)
	} else {
		c.Box(r, 10, 0, Line2)
		c.Text(r, label, 11, 600, Muted, AlignCenter)
	}
	return w
}

// Slider draws a horizontal slider; value in [min,max].
func (c *Canvas) Slider(r Rect, id string, v, min, max float64) {
	t := (v - min) / (max - min)
	cy := r.Y + r.H/2
	c.Fill(Rect{r.X, cy - 2, r.W, 4}, 2, RGB(40, 40, 40))
	c.Fill(Rect{r.X, cy - 2, r.W * t, 4}, 2, White)
	c.Circle(r.X+r.W*t, cy, 8, White, 0, 0)
	c.HitArea(r.Inset(-8, -6), id)
}

// SliderValue converts a pointer x to a slider value (snapped to step).
func SliderValue(r Rect, x, min, max, step float64) float64 {
	t := (x - r.X) / r.W
	t = clamp(t, 0, 1)
	v := min + t*(max-min)
	return clamp(float64(int((v-min)/step+0.5))*step+min, min, max)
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

// Field draws a one-line text input; focused shows a caret.
func (c *Canvas) Field(r Rect, id, value, placeholder string, focused, mono bool) {
	border := Line2
	if focused {
		border = White
	} else if c.IsHover(id) {
		border = RGB(70, 70, 70)
	}
	c.Box(r, 9, S2, border)
	in := Rect{r.X + 13, r.Y, r.W - 26, r.H}
	show, col := value, White
	if value == "" && !focused {
		show, col = placeholder, Dim
	}
	if mono {
		c.Mono(in, show, 13, 400, col, AlignLeft)
	} else {
		c.Text(in, show, 14, 400, col, AlignLeft)
	}
	if focused {
		w := c.M.TextWidth(value, map[bool]float64{true: 13, false: 14}[mono], 400, mono)
		if w > in.W {
			w = in.W
		}
		c.Fill(Rect{in.X + w + 1, r.Y + 10, 1.5, r.H - 20}, 0, White)
	}
	c.HitArea(r, id)
}

// EditKey applies a key/char event to a text value. done=true on Enter/Escape.
func EditKey(value string, e Event, maxLen int) (string, bool) {
	switch {
	case e.Kind == EvChar && e.Char >= 32 && len(value) < maxLen:
		return value + string(e.Char), false
	case e.Kind == EvKey && e.Key == 8 && value != "": // backspace
		r := []rune(value)
		return string(r[:len(r)-1]), false
	case e.Kind == EvKey && (e.Key == 13 || e.Key == 27):
		return value, true
	case e.Kind == EvPaste:
		for _, r := range e.Text {
			if r >= 32 && len(value) < maxLen {
				value += string(r)
			}
		}
	}
	return value, false
}

// Card draws the standard surface.
func (c *Canvas) Card(r Rect) { c.Box(r, Radius, S1, Line) }

// Sep draws a 1px horizontal separator.
func (c *Canvas) Sep(x, y, w float64) { c.Fill(Rect{x, y, w, 1}, 0, Line) }

// Ellipsize shortens s to fit w (approximate, for measuring-free places).
func Ellipsize(c *Canvas, s string, size float64, weight int, w float64) string {
	if c.TW(s, size, weight) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && c.TW(string(r)+"…", size, weight) > w {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}
