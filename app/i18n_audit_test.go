package main

import (
	"ardent/ngui"
	"regexp"
	"sort"
	"testing"
	"time"
)

var frenchish = regexp.MustCompile(`[éèàçôêùûœÉÈÀ]|\b(de|le|la|les|ton|tes|du|des|une|est|pour|sur|avec|dans)\b`)

func TestI18nAudit(t *testing.T) {
	u := newUI(&fakeBE{})
	u.showOnboarding = false
	for _, p := range []string{"games", "history", "bench", "opti", "apps"} {
		u.page = p
		u.onShow2()
	}
	u.loadClean()
	u.loadProcs()
	u.dns, u.lat = u.be.TestDNS(), u.be.TestRegions()
	time.Sleep(150 * time.Millisecond)
	setLang("en")
	defer setLang("fr")
	miss := map[string]bool{}
	check := func(c *ngui.Canvas) {
		for _, o := range c.Ops {
			if o.K == "text" && frenchish.MatchString(o.Text) && !knownData[o.Text] {
				miss[o.Text] = true
			}
		}
	}
	for _, p := range pageOrder {
		check(paintPage(u, p, 1280, 820))
	}
	u.showOnboarding = true
	for s := 0; s < 3; s++ {
		u.obStep = s
		check(paintPage(u, "dash", 1280, 820))
	}
	var l []string
	for k := range miss {
		l = append(l, k)
	}
	sort.Strings(l)
	for _, k := range l {
		t.Log("FR left:", k)
	}
	if len(l) > 0 {
		t.Errorf("%d untranslated strings", len(l))
	}
}

// texts that come from fake test data or are proper names, not UI strings
var knownData = map[string]bool{
	"Français": true, "Corrections du Mode Jeu et overlay plus léger.": true,
	"Limite le processeur à sa fréquence de base. Les températures baissent fortement.": true, "Nécessite une carte récente.": true,
}
