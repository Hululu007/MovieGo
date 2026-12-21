package app

import (
	"os"
	"strings"

	"moviego/internal/store"
)

// uiLang is the language currently used by the interface: "zh" or "en".
var uiLang = store.LanguageChinese

func resolveUILanguage(pref, systemLocale string) string {
	switch pref {
	case store.LanguageChinese:
		return store.LanguageChinese
	case store.LanguageEnglish:
		return store.LanguageEnglish
	}
	loc := strings.ToLower(strings.TrimSpace(systemLocale))
	envLoc := ""
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.ToLower(strings.TrimSpace(os.Getenv(key))); v != "" {
			envLoc = v
			break
		}
	}
	if strings.HasPrefix(envLoc, "zh") || strings.HasPrefix(loc, "zh") {
		return store.LanguageChinese
	}
	if strings.HasPrefix(envLoc, "en") || strings.HasPrefix(loc, "en") {
		return store.LanguageEnglish
	}
	return store.LanguageChinese
}

func setUILanguage(lang string) {
	if lang == "" {
		lang = store.LanguageChinese
	}
	uiLang = lang
}

// T translates a Chinese interface string into the current language.
func T(zh string) string {
	if uiLang != store.LanguageEnglish {
		return zh
	}
	if en, ok := enStrings[zh]; ok && en != "" {
		return en
	}
	return zh
}
