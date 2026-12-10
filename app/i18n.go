package main

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

// UI language: French is the source; English comes from enDict.
// Keys may contain %v placeholders for values formatted into the French text.

var (
	langEN    bool
	i18nOnce  sync.Once
	patterns  []pattern
	exactDict map[string]string
)

type pattern struct {
	re  *regexp.Regexp
	en  string
	lit int // literal characters (specificity)
}

func setLang(code string) { langEN = code == "en" }

func buildDict() {
	exactDict = map[string]string{}
	for fr, en := range enDict {
		if !strings.Contains(fr, "%v") {
			exactDict[fr] = en
			continue
		}
		q := regexp.QuoteMeta(fr)
		q = strings.ReplaceAll(q, "%v", "(.+?)")
		patterns = append(patterns, pattern{regexp.MustCompile("^" + q + "$"), en, len(strings.ReplaceAll(fr, "%v", ""))})
	}
	// most specific first, so "%v (%v)" never wins over a longer sentence
	sort.SliceStable(patterns, func(a, b int) bool { return patterns[a].lit > patterns[b].lit })
}

// tr translates a French UI string when English is selected.
func tr(s string) string {
	if !langEN || s == "" {
		return s
	}
	i18nOnce.Do(buildDict)
	if en, ok := exactDict[s]; ok {
		return en
	}
	for _, p := range patterns {
		if m := p.re.FindStringSubmatch(s); m != nil {
			out := p.en
			for _, v := range m[1:] {
				out = strings.Replace(out, "%v", tr(v), 1)
			}
			return out
		}
	}
	return s
}
