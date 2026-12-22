package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestBundledLanguages(t *testing.T) {
	base := catalog("en")
	placeholders := regexp.MustCompile(`\{[0-9]+\}|%[dsw]`)
	for _, tag := range languages {
		if _, err := os.Stat(filepath.Join("locales", tag+".lproj", "InfoPlist.strings")); err != nil {
			t.Error(err)
		}
		if tag == "zh-Hans" {
			continue
		}
		messages := catalog(tag)
		if len(messages) != len(base) {
			t.Errorf("%s: %d keys, want %d", tag, len(messages), len(base))
		}
		for key := range base {
			v := messages[key]
			if strings.TrimSpace(v) == "" || !slices.Equal(placeholders.FindAllString(key, -1), placeholders.FindAllString(v, -1)) {
				t.Errorf("%s: invalid translation for %q: %q", tag, key, v)
			}
		}
	}
	control := &Control{}
	if _, err := control.SetLanguage("../unknown"); err == nil {
		t.Error("invalid language accepted")
	}
	// Check literal calls in both renderers, including multi-line JSX.
	for _, pattern := range []string{"frontend/src/*.tsx", "*.go"} {
		paths, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range regexp.MustCompile(`\btr\(\s*"([^"]+)"`).FindAllSubmatch(data, -1) {
				if base[string(match[1])] == "" {
					t.Errorf("%s: missing translation %s", path, match[1])
				}
			}
		}
	}
}
