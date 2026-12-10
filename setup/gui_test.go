package main

import (
	"ardent/ngui"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeSetup struct{ installed bool }

func (f *fakeSetup) Install(string, bool, bool) error { f.installed = true; return nil }
func (f *fakeSetup) Browse() string                   { return `D:\Jeux\Ardent Opti` }
func (f *fakeSetup) Finish(bool)                      {}

func dump(t *testing.T, s *setupUI, name string) *ngui.Canvas {
	c := ngui.NewCanvas(ngui.Approx{})
	c.Fill(ngui.Rect{W: 860, H: 580}, 0, ngui.Bg)
	s.Paint(c, 860, 580)
	if dir := os.Getenv("GUI_DUMP"); dir != "" {
		b, _ := json.Marshal(map[string]any{"w": 860, "h": 580, "ops": c.Ops})
		os.WriteFile(filepath.Join(dir, name+".json"), b, 0o644)
	}
	return c
}

func TestSetupFlow(t *testing.T) {
	be := &fakeSetup{}
	s := newSetupUI(be, `C:\Users\vanni\AppData\Local\Programs\Ardent Opti`, "1.0.0", "", 6)
	c := dump(t, s, "setup1")
	s.Handle(ngui.Event{Kind: ngui.EvClick, ID: c.HitAt(780, 528)})
	if s.step != 1 {
		t.Fatalf("Continuer did not advance (hit %q)", c.HitAt(780, 528))
	}
	c = dump(t, s, "setup2")
	s.Handle(ngui.Event{Kind: ngui.EvClick, ID: "browse"})
	if s.dir != `D:\Jeux\Ardent Opti` {
		t.Fatal("browse")
	}
	s.Handle(ngui.Event{Kind: ngui.EvClick, ID: "next"})
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 60 && s.step == 2; i++ {
		if i == 3 {
			dump(t, s, "setup3")
		}
		s.Handle(ngui.Event{Kind: ngui.EvTick})
	}
	if s.step != 3 || !be.installed {
		t.Fatalf("install flow ended at step %d", s.step)
	}
	dump(t, s, "setup4")
}
