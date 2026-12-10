package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Hotkeys use the msctls_hotkey32 encoding: (HOTKEYF flags << 8) | VK.
const (
	hkfShift = 1
	hkfCtrl  = 2
	hkfAlt   = 4
)

type config struct {
	HkToggle, HkMove, HkQuit uint32
	PingHost                 string
	X, Y                     int32
	Opacity                  uint32 // 30..100 %
	Hidden                   uint32 // bitmask of hidden sections (secGame...)
	OverlayOn                bool
	TempAlert                bool
	AlertCPU, AlertGPU       uint32 // °C
	Lang                     string // "" = Windows language, "fr", "en"
	GameMode                 bool   // auto-optimise when a known game starts
	GameOverlay              bool   // show the overlay during games
	AutoUpdate               bool
	Onboarded                bool
}

const (
	secGame = 1 << iota
	secNet
	secCPU
	secGPU
	secSys
)

func defaultConfig() config {
	return config{
		HkToggle: (hkfCtrl|hkfAlt)<<8 | 'O',
		HkMove:   (hkfCtrl|hkfAlt)<<8 | 'L',
		HkQuit:   (hkfCtrl|hkfAlt)<<8 | 'Q',
		PingHost: "1.1.1.1",
		X:        20, Y: 20,
		Opacity:   90,
		TempAlert: true, AlertCPU: 90, AlertGPU: 85,
		GameMode: true, GameOverlay: true, AutoUpdate: true,
	}
}

func parseConfig(s string) config {
	c := defaultConfig()
	for _, ln := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(ln), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		switch strings.TrimSpace(k) {
		case "hk_toggle":
			if err == nil && n > 0 {
				c.HkToggle = uint32(n)
			}
		case "hk_move":
			if err == nil && n > 0 {
				c.HkMove = uint32(n)
			}
		case "hk_quit":
			if err == nil && n > 0 {
				c.HkQuit = uint32(n)
			}
		case "ping_host":
			if h := strings.TrimSpace(v); h != "" {
				c.PingHost = h
			}
		case "x":
			if err == nil {
				c.X = int32(n)
			}
		case "y":
			if err == nil {
				c.Y = int32(n)
			}
		case "opacity":
			if err == nil && n >= 30 && n <= 100 {
				c.Opacity = uint32(n)
			}
		case "overlay":
			c.OverlayOn = n == 1
		case "lang":
			if v := strings.TrimSpace(v); v == "fr" || v == "en" {
				c.Lang = v
			}
		case "game_mode":
			c.GameMode = n == 1
		case "game_overlay":
			c.GameOverlay = n == 1
		case "auto_update":
			c.AutoUpdate = n == 1
		case "onboarded":
			c.Onboarded = n == 1
		case "temp_alert":
			c.TempAlert = n == 1
		case "alert_cpu":
			if err == nil && n >= 60 && n <= 105 {
				c.AlertCPU = uint32(n)
			}
		case "alert_gpu":
			if err == nil && n >= 60 && n <= 105 {
				c.AlertGPU = uint32(n)
			}
		case "hidden":
			if err == nil && n >= 0 {
				c.Hidden = uint32(n) & 31
			}
		}
	}
	return c
}

func (c config) String() string {
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	return fmt.Sprintf("hk_toggle=%d\nhk_move=%d\nhk_quit=%d\nping_host=%s\nx=%d\ny=%d\nopacity=%d\nhidden=%d\noverlay=%d\ntemp_alert=%d\nalert_cpu=%d\nalert_gpu=%d\nlang=%s\ngame_mode=%d\ngame_overlay=%d\nauto_update=%d\nonboarded=%d\n",
		c.HkToggle, c.HkMove, c.HkQuit, c.PingHost, c.X, c.Y, c.Opacity, c.Hidden, b(c.OverlayOn), b(c.TempAlert), c.AlertCPU, c.AlertGPU, c.Lang, b(c.GameMode), b(c.GameOverlay), b(c.AutoUpdate), b(c.Onboarded))
}

// hkMods converts hotkey-control flags to RegisterHotKey MOD_* flags.
func hkMods(hk uint32) (mods, vk uint32) {
	f := hk >> 8
	if f&hkfAlt != 0 {
		mods |= 1
	}
	if f&hkfCtrl != 0 {
		mods |= 2
	}
	if f&hkfShift != 0 {
		mods |= 4
	}
	return mods, hk & 0xFF
}

// --- LibreHardwareMonitor web server (/data.json) ---

type lhmNode struct {
	Text, Value, Type, SensorId, ImageURL string
	Children                              []lhmNode
}

func parseTemp(v string) (float64, bool) {
	f := strings.Fields(strings.ReplaceAll(v, ",", "."))
	if len(f) == 0 {
		return 0, false
	}
	t, err := strconv.ParseFloat(f[0], 64)
	return t, err == nil && t > 0 && t < 150
}

// lhmTemps returns CPU and GPU temperatures (0 = not found).
func lhmTemps(data []byte) (cpu, gpu float64, err error) {
	var root lhmNode
	if err = json.Unmarshal(data, &root); err != nil {
		return
	}
	cpuPrio, gpuPrio := -1, -1
	var walk func(n lhmNode, hw string)
	walk = func(n lhmNode, hw string) {
		id, img := strings.ToLower(n.SensorId), strings.ToLower(n.ImageURL)
		switch {
		case strings.Contains(id, "cpu/") || strings.Contains(img, "cpu"):
			hw = "cpu"
		case strings.HasPrefix(id, "/gpu") || strings.Contains(img, "ati") || strings.Contains(img, "nvidia") || strings.Contains(img, "gpu"):
			hw = "gpu"
		}
		isTemp := n.Type == "Temperature" || strings.HasSuffix(n.Value, "°C")
		if t, ok := parseTemp(n.Value); ok && isTemp && len(n.Children) == 0 {
			txt := strings.ToLower(n.Text)
			switch hw {
			case "cpu":
				p := 0
				if strings.Contains(txt, "tctl") || strings.Contains(txt, "package") {
					p = 2
				} else if strings.Contains(txt, "core") {
					p = 1
				}
				if p > cpuPrio || (p == cpuPrio && t > cpu) {
					cpu, cpuPrio = t, p
				}
			case "gpu":
				p := 0
				if txt == "gpu core" {
					p = 1
				}
				if p > gpuPrio || (p == gpuPrio && t > gpu) {
					gpu, gpuPrio = t, p
				}
			}
		}
		for _, c := range n.Children {
			walk(c, hw)
		}
	}
	walk(root, "")
	return
}
