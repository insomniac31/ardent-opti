package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestUpdate(t *testing.T) {
	for _, c := range [][3]string{{"0.5.0", "v0.5.1", "y"}, {"0.5.0", "v0.5.0", ""}, {"0.10.0", "v0.9.9", ""}, {"0.5", "0.5.0.1", "y"}} {
		if newerVersion(c[0], c[1]) != (c[2] == "y") {
			t.Errorf("%v", c)
		}
	}
	payload := []byte("fake setup")
	sum := sha256.Sum256(payload)
	good := hex.EncodeToString(sum[:])
	shaBody := good
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.6.0","body":"notes","assets":[{"name":"ArdentOpti-Setup.exe","browser_download_url":"%s/setup","size":10},{"name":"ArdentOpti-Setup.exe.sha256","browser_download_url":"%s/sha"}]}`, srv.URL, srv.URL)
		case "/setup":
			w.Write(payload)
		case "/sha":
			fmt.Fprint(w, shaBody+"  ArdentOpti-Setup.exe")
		}
	}))
	defer srv.Close()
	updateAPI = srv.URL + "/latest"
	u, err := checkUpdate("0.5.0")
	if err != nil || u == nil || u.Version != "0.6.0" {
		t.Fatalf("%v %v", u, err)
	}
	dir := t.TempDir()
	p, err := downloadUpdate(u, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "fake setup" {
		t.Fatal("content")
	}
	shaBody = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := downloadUpdate(u, dir); err == nil {
		t.Fatal("tampered file must be refused")
	}
	if u, _ := checkUpdate("0.6.0"); u != nil {
		t.Fatal("up to date")
	}
}
