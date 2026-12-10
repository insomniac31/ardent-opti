package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// backupStore keeps the ORIGINAL value of everything Ardent Opti changes,
// so "Restaurer" puts Windows back exactly as it was before the first change.
type bkEntry struct {
	Exists bool   `json:"exists"`
	Kind   uint32 `json:"kind"`
	Data   []byte `json:"data"`
}

type backupStore struct {
	mu   sync.Mutex
	path string
	M    map[string]bkEntry `json:"m"`
	F    map[string]string  `json:"f"` // misc flags/strings (applied tweaks, previous power plan…)
}

var bk = &backupStore{M: map[string]bkEntry{}, F: map[string]string{}}

func (b *backupStore) load(path string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.path = path
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, b)
	}
	if b.M == nil {
		b.M = map[string]bkEntry{}
	}
	if b.F == nil {
		b.F = map[string]string{}
	}
}

// saveLocked writes atomically so a crash never leaves a half-written backup.
func (b *backupStore) saveLocked() {
	if b.path == "" {
		return
	}
	data, _ := json.Marshal(b)
	os.MkdirAll(filepath.Dir(b.path), 0o755)
	tmp := b.path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, b.path)
	}
}

// keep records the original only the first time a key is touched.
func (b *backupStore) keep(key string, e bkEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.M[key]; !ok {
		b.M[key] = e
		b.saveLocked()
	}
}

func (b *backupStore) take(key string) (bkEntry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.M[key]
	if ok {
		delete(b.M, key)
		b.saveLocked()
	}
	return e, ok
}

func (b *backupStore) get(key string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.F[key]
	return v, ok
}

func (b *backupStore) set(key, v string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if v == "" {
		delete(b.F, key)
	} else {
		b.F[key] = v
	}
	b.saveLocked()
}

func (b *backupStore) flag(key string) bool { v, _ := b.get(key); return v != "" }
