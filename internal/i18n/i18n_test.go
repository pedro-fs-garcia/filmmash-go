package i18n

import (
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMiddlewarePicksTheLanguage(t *testing.T) {
	cases := []struct {
		name, cookie, acceptLanguage string
		want                         Lang
	}{
		{"no preference", "", "", English},
		{"brazilian browser", "", "pt-BR,pt;q=0.9,en;q=0.8", Portuguese},
		{"portuguese browser", "", "pt", Portuguese},
		{"portugal browser", "", "pt-PT", Portuguese},
		{"english browser", "", "en-US,en;q=0.9", English},
		{"unsupported browser", "", "fr-FR,de;q=0.8", English},
		{"portuguese preferred over english", "", "en;q=0.5,pt-BR;q=0.9", Portuguese},
		{"malformed header", "", ";;q=x", English},
		{"cookie overrides the browser", "en", "pt-BR", English},
		{"cookie picks portuguese", "pt-BR", "en-US", Portuguese},
		{"unknown cookie falls back to the browser", "xx", "pt-BR", Portuguese},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if c.acceptLanguage != "" {
				req.Header.Set("Accept-Language", c.acceptLanguage)
			}
			if c.cookie != "" {
				req.AddCookie(&http.Cookie{Name: CookieName, Value: c.cookie})
			}
			var got Lang
			Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = FromContext(r.Context())
			})).ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

var verbs = regexp.MustCompile(`%[a-z]`)

func TestCatalogsHaveTheSameMessages(t *testing.T) {
	english := catalogs[English]
	for _, l := range Languages {
		got, want := slices.Sorted(maps.Keys(catalogs[l])), slices.Sorted(maps.Keys(english))
		if !slices.Equal(got, want) {
			t.Fatalf("%s keys differ from English:\n%v\n%v", l, got, want)
		}
		for key, msg := range catalogs[l] {
			got, want := verbs.FindAllString(msg, -1), verbs.FindAllString(english[key], -1)
			if !slices.Equal(got, want) {
				t.Errorf("%s %q takes %v, English takes %v", l, key, got, want)
			}
		}
	}
}

var templateKey = regexp.MustCompile(`\bt "([^"]+)"`)

func TestTemplatesUseKnownMessages(t *testing.T) {
	files, err := filepath.Glob("../view/template/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("no templates found: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range templateKey.FindAllStringSubmatch(string(data), -1) {
			for _, l := range Languages {
				if _, ok := catalogs[l][m[1]]; !ok {
					t.Errorf("%s uses %q, missing from %s", filepath.Base(f), m[1], l)
				}
			}
		}
	}
}

func TestEveryMessageIsUsed(t *testing.T) {
	var sources strings.Builder
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".html") {
			data, err := os.ReadFile(path)
			sources.Write(data)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range catalogs[English] {
		if !strings.Contains(sources.String(), `"`+key+`"`) {
			t.Errorf("message %q is never used", key)
		}
	}
}

func TestTFallsBackToEnglishThenTheKey(t *testing.T) {
	if got := T(Portuguese, "ff.points", 300); got != "300 pontos" {
		t.Fatalf("got %q", got)
	}
	if got := T(English, "ff.points", 300); got != "300 points" {
		t.Fatalf("got %q", got)
	}
	if got := T(Portuguese, "no.such.key"); got != "no.such.key" {
		t.Fatalf("got %q", got)
	}
}

func TestTitlePrefersTheBrazilianTitle(t *testing.T) {
	if got := Title(Portuguese, "Back to the Future", "De Volta para o Futuro"); got != "De Volta para o Futuro" {
		t.Fatalf("got %q", got)
	}
	if got := Title(Portuguese, "Back to the Future", ""); got != "Back to the Future" {
		t.Fatalf("missing pt-BR title should fall back, got %q", got)
	}
	if got := Title(English, "Back to the Future", "De Volta para o Futuro"); got != "Back to the Future" {
		t.Fatalf("got %q", got)
	}
}

func TestFormatDate(t *testing.T) {
	day := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		lang        Lang
		style, want string
	}{
		{English, "short", "1 Mar 2026"},
		{English, "medium", "Mar 1, 2026"},
		{English, "weekday", "Sun"},
		{English, "dayMonth", "March 1"},
		{Portuguese, "short", "1 mar 2026"},
		{Portuguese, "medium", "1 mar 2026"},
		{Portuguese, "weekday", "dom"},
		{Portuguese, "dayMonth", "1 de março"},
	}
	for _, c := range cases {
		got, err := FormatDate(c.lang, c.style, day)
		if err != nil || got != c.want {
			t.Errorf("%s %s = %q, %v; want %q", c.lang, c.style, got, err, c.want)
		}
	}
	if _, err := FormatDate(English, "long", day); err == nil {
		t.Fatal("unknown style should fail")
	}
}
