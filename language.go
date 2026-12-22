package main

import (
	"embed"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

// Simplified Chinese source strings are the catalog keys. Only the selected
// language crosses the bridge. Never translate user text or file names.
var languages = []string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "fr", "de", "es"}

//go:embed locales/*.json
var translations embed.FS
var catalogs sync.Map

func catalog(tag string) map[string]string {
	if tag == "zh-Hans" {
		return nil
	}
	if !slices.Contains(languages, tag) {
		tag = "en"
	}
	if v, ok := catalogs.Load(tag); ok {
		return v.(map[string]string)
	}
	b, err := translations.ReadFile("locales/" + tag + ".json")
	var entries map[string]string
	if err != nil || json.Unmarshal(b, &entries) != nil {
		panic("invalid bundled catalog: " + tag)
	}
	catalogs.Store(tag, entries)
	return entries
}
func tr(key string) string {
	if v := catalog(mygo.App.Locale())[key]; v != "" {
		return v
	}
	return key
}

type LanguageState struct {
	Locale, Choice string
	Messages       map[string]string
}

func (c *Control) Language() LanguageState {
	choice := mygo.App.ChosenLocale()
	tag := mygo.App.Locale()
	return LanguageState{tag, choice, catalog(tag)}
}
func (c *Control) SetLanguage(tag string) (LanguageState, error) {
	if tag != "" && !slices.Contains(languages, tag) {
		return LanguageState{}, errors.New("unsupported language")
	}
	mygo.App.SetLocale(tag)
	return c.Language(), nil
}
