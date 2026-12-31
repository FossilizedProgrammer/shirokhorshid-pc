package main

import (
	"os"
	"strings"
	"testing"

	"gioui.org/font/opentype"
)

// v26: every UI language must cover every English key, with no extras.
func TestLanguageCompleteness(t *testing.T) {
	en := stringsTable["en"]
	for _, lang := range []string{"fa", "ru", "zh", "es"} {
		tab, ok := stringsTable[lang]
		if !ok {
			t.Fatalf("language %s missing", lang)
		}
		for k := range en {
			if v, ok := tab[k]; !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s missing key %s", lang, k)
			}
		}
		for k := range tab {
			if _, ok := en[k]; !ok {
				t.Errorf("%s has extra key %s", lang, k)
			}
		}
	}
}

// v26: Chinese UI strings need the embedded CJK subset font to parse.
func TestCJKSubsetFontParses(t *testing.T) {
	if _, err := opentype.Parse(notoSCSubset); err != nil {
		t.Fatal(err)
	}
	if len(notoSCSubset) > 512*1024 {
		t.Fatalf("CJK subset too large: %d bytes", len(notoSCSubset))
	}
}

// v26: localized READMEs exist beside the English one.
func TestLocalizedReadmes(t *testing.T) {
	for _, f := range []string{"README.md", "README.fa.md", "README.ru.md", "README.zh.md", "README.es.md"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), appVersion) {
			t.Errorf("%s does not mention current version", f)
		}
	}
}
