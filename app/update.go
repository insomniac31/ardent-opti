package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GitHub repository that publishes releases (tag "v0.5.1", assets
// "ArdentOpti-Setup.exe" + "ArdentOpti-Setup.exe.sha256"). See RELEASE.md.
const updateRepo = "insomniac31/ardent-opti"

var updateAPI = "https://api.github.com/repos/" + updateRepo + "/releases/latest"

type updateInfo struct {
	Version, Notes   string
	SetupURL, ShaURL string
	Size             int64
}

// versionParts parses "v1.2.3" / "1.2" into numbers.
func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, _, _ = strings.Cut(v, "-")
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func newerVersion(current, candidate string) bool {
	a, b := versionParts(current), versionParts(candidate)
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return y > x
		}
	}
	return false
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// checkUpdate returns nil (no error) when already up to date.
func checkUpdate(current string) (*updateInfo, error) {
	req, _ := http.NewRequest("GET", updateAPI, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ArdentOpti/"+current)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New(tr("pas de connexion au serveur de mises à jour"))
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, nil // no release published yet
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf(tr("serveur de mises à jour indisponible (%v)"), resp.StatusCode)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Draft  bool   `json:"draft"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil || rel.Draft {
		return nil, errors.New(tr("réponse de mise à jour invalide"))
	}
	if !newerVersion(current, rel.Tag) {
		return nil, nil
	}
	u := &updateInfo{Version: strings.TrimPrefix(rel.Tag, "v"), Notes: rel.Body}
	for _, a := range rel.Assets {
		switch a.Name {
		case "ArdentOpti-Setup.exe":
			u.SetupURL, u.Size = a.URL, a.Size
		case "ArdentOpti-Setup.exe.sha256":
			u.ShaURL = a.URL
		}
	}
	if u.SetupURL == "" || u.ShaURL == "" {
		return nil, errors.New(tr("la nouvelle version n'a pas de fichier vérifiable"))
	}
	return u, nil
}

func fetch(url string, limit int64, w io.Writer) error {
	resp, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	_, err = io.Copy(w, io.LimitReader(resp.Body, limit))
	return err
}

// downloadUpdate saves the installer in dir and refuses it unless its SHA-256
// matches the published checksum.
func downloadUpdate(u *updateInfo, dir string) (string, error) {
	var sum strings.Builder
	if err := fetch(u.ShaURL, 4096, &sum); err != nil {
		return "", errors.New(tr("somme de contrôle introuvable"))
	}
	want := strings.ToLower(strings.Fields(sum.String() + " x")[0])
	if len(want) != 64 {
		return "", errors.New(tr("somme de contrôle invalide"))
	}
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "ArdentOpti-Setup-"+u.Version+".exe")
	f, err := os.Create(p)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = fetch(u.SetupURL, 200<<20, io.MultiWriter(f, h))
	f.Close()
	if err != nil {
		os.Remove(p)
		return "", errors.New(tr("téléchargement interrompu"))
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		os.Remove(p)
		return "", errors.New(tr("fichier corrompu ou modifié : mise à jour annulée"))
	}
	return p, nil
}
