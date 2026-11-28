package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/text/language"
)

type Lang string

const (
	English    Lang = "en"
	Portuguese Lang = "pt-BR"
)

// Languages lists the supported languages; the first one is the fallback.
var Languages = []Lang{English, Portuguese}

// CookieName holds the language picked in the side nav, which overrides the browser's.
const CookieName = "lang"

var matcher = newMatcher()

func newMatcher() language.Matcher {
	tags := make([]language.Tag, len(Languages))
	for i, l := range Languages {
		tags[i] = language.MustParse(string(l))
	}
	return language.NewMatcher(tags)
}

//go:embed locales/*.json
var localesFS embed.FS

var catalogs = loadCatalogs()

func loadCatalogs() map[Lang]map[string]string {
	catalogs := make(map[Lang]map[string]string, len(Languages))
	for _, l := range Languages {
		data, err := localesFS.ReadFile("locales/" + string(l) + ".json")
		if err != nil {
			panic(err)
		}
		messages := map[string]string{}
		if err = json.Unmarshal(data, &messages); err != nil {
			panic(fmt.Sprintf("parsing locale %s: %v", l, err))
		}
		catalogs[l] = messages
	}
	return catalogs
}

type ctxKey struct{}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), ctxKey{}, FromRequest(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// FromRequest prefers the language cookie, then the browser's Accept-Language.
func FromRequest(r *http.Request) Lang {
	if c, err := r.Cookie(CookieName); err == nil {
		for _, l := range Languages {
			if c.Value == string(l) {
				return l
			}
		}
	}
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil {
		return Languages[0]
	}
	_, i, _ := matcher.Match(tags...)
	return Languages[i]
}

func FromContext(ctx context.Context) Lang {
	if l, ok := ctx.Value(ctxKey{}).(Lang); ok {
		return l
	}
	return Languages[0]
}

// T formats the message for key, falling back to English and then to the key itself.
func T(lang Lang, key string, args ...any) string {
	msg, ok := catalogs[lang][key]
	if !ok {
		msg, ok = catalogs[Languages[0]][key]
	}
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

// Title picks the Brazilian title when there is one.
func Title(lang Lang, title, titlePtBR string) string {
	if lang == Portuguese && titlePtBR != "" {
		return titlePtBR
	}
	return title
}

func Funcs(lang Lang) map[string]any {
	return map[string]any{
		"t":     func(key string, args ...any) string { return T(lang, key, args...) },
		"title": func(title, titlePtBR string) string { return Title(lang, title, titlePtBR) },
		"date":  func(style string, t time.Time) (string, error) { return FormatDate(lang, style, t) },
		"lang":  func() string { return string(lang) },
	}
}
