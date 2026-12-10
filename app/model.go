package main

import (
	"ardent/ngui"
	"time"
)

// Types shared by the Windows core and the portable UI.

type procGroup struct {
	Name      string
	Count     int
	CPU       float64
	RAM       uint64
	Priority  string
	Protected bool
	GPUPref   bool
	Path      string
	pids      []uint32
}

type startItem struct {
	Src     string
	Name    string
	Cmd     string
	Enabled bool
}

type metrics struct {
	Proc                          string
	FPS, FPSLow, FrameMs          float64
	FPSOk                         bool
	CPU, CPUCore, CPUGHz, CPUTemp float64
	GPU, GPUTemp, VRAM, VRAMTotal float64
	RAMUsed, RAMTotal             float64
	RAMPct                        uint32
	Ping, Jitter, Loss            float64
	PingOk                        bool
	PingHost                      string
	NetDown, NetUp, DiskR, DiskW  float64
	W, H, Hz                      uint32
	Uptime                        string
}

type uiLine struct {
	Kind         int
	Label, Value string
	Color        ngui.Color
}

type uiState struct {
	Config    config
	Lines     []uiLine
	M         metrics
	Locked    bool
	Admin     bool
	ETWErr    string
	LHM       bool
	GPUDirect bool
	HotkeyErr string
	CPU       string
	GPU       string
	GPUs      []string
	Startup   bool
	Version   string
	Game      string // game running now ("" = none)
	GameSince time.Time
	DNSName   string // DNS applied by Ardent Opti ("" = untouched)
}

type cleanView struct {
	Label string
	Size  int64
}

type gameView struct {
	ID, Name        string
	Installed, Auto bool
	Prio            string
	Tips            []string
	Cleans          []cleanView
}

type driverView struct {
	GPU, Version string
	Date         time.Time
	AMD          bool
}

type tweakView struct {
	ID, Cat, Title, Desc, Gain, Warn string
	Reboot, On                       bool
}

// backend is everything the UI needs from the system (real on Windows, fake in tests).
type backend interface {
	State() uiState
	Tweaks() (list []tweakView, profile, restorePoint string)
	Recos() (score int, list []reco)
	CleanSizes() map[string]int64
	StartupApps() []startItem
	Procs() []procGroup
	SetTweak(id string, on bool) (reboot bool, err error)
	ApplyProfile(name string) (reboot bool, err error)
	Action(name string) (string, error)
	SetStartupApp(src, name string, on bool) error
	ProcAction(name, op, val string) (string, error)
	SaveConfig(c config, corner string) error
	SetAutoStart(on bool) error
	Overlay(action string) // toggle | lock | quit
	HideWindow()

	Games() []gameView
	SetGameAuto(id string, on bool)
	SetGamePrio(id, prio string)
	CleanGame(id string, idx int) (string, error)
	History() []session
	CopyText(s string) bool
	SaveText(name, content string) (string, error)
	RunBench(progress func(step string, pct float64)) benchResult
	Benches() []benchResult
	TestDNS() []dnsResult
	ApplyDNS(name string) (string, error)
	TestRegions() []regionResult
	Driver() driverView
	CheckUpdate() (*updateInfo, error)
	InstallUpdate(u *updateInfo) error

	InstalledApps() []appEntry
	Drives() []driveInfo
	UninstallApp(id string) error
}
