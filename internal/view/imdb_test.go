package view_test

import (
	"bytes"
	"filmmash/internal/duel"
	"filmmash/internal/film"
	"filmmash/internal/freezeframe"
	"filmmash/internal/i18n"
	"filmmash/internal/view"
	"filmmash/internal/vote"
	"io"
	"strings"
	"testing"
	"time"
)

func TestIMDBLinkOnlyWhenStored(t *testing.T) {
	for _, test := range []struct{ cache, name string }{{"filmPage", "base"}, {"filmModal", "filmModal"}} {
		for _, lang := range i18n.Languages {
			for _, id := range []string{"tt1234567", ""} {
				var out bytes.Buffer
				fixture := film.Film{Title: "Fixture", ImdbId: id}
				if err := view.TemplateCache[test.cache][lang].ExecuteTemplate(&out, test.name, fixture); err != nil {
					t.Fatal(err)
				}
				present := strings.Contains(out.String(), "https://www.imdb.com/title/")
				if present != (id != "") {
					t.Fatalf("%s: empty IMDB link condition failed", test.cache)
				}
				safeLink := strings.Contains(out.String(), `target="_blank"`) &&
					strings.Contains(out.String(), `rel="noopener noreferrer"`)
				if present && !safeLink {
					t.Fatal("external link protections missing")
				}
			}
		}
	}
}

func TestFilmTitlesFollowTheLanguage(t *testing.T) {
	translated := film.Film{Id: 105, Title: "Back to the Future", TitlePtBR: "De Volta para o Futuro"}
	untranslated := film.Film{Id: 106, Title: "Untranslated Film"}
	pages := []struct {
		cache, name string
		data        any
	}{
		{"filmPage", "base", translated},
		{"filmModal", "filmModal", translated},
		{"filmListItems", "filmListItems", film.PaginatedResponse{Films: []film.Film{translated}}},
		{"duelCard", "duelCard", duel.Duel{FilmA: &translated, FilmB: &untranslated}},
	}
	for _, p := range pages {
		for lang, want := range map[i18n.Lang]string{
			i18n.English:    "Back to the Future",
			i18n.Portuguese: "De Volta para o Futuro",
		} {
			var out bytes.Buffer
			if err := view.TemplateCache[p.cache][lang].ExecuteTemplate(&out, p.name, p.data); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if !strings.Contains(html, want) {
				t.Errorf("%s in %s does not show %q", p.cache, lang, want)
			}
			if lang == i18n.Portuguese && strings.Contains(html, "Back to the Future") {
				t.Errorf("%s in %s still shows the English title", p.cache, lang)
			}
			if p.cache == "duelCard" && !strings.Contains(html, "Untranslated Film") {
				t.Errorf("%s in %s drops the film without a pt-BR title", p.cache, lang)
			}
		}
	}
}

func TestPlayerPagesRenderInEachLanguage(t *testing.T) {
	type matchups struct {
		FilmId   int
		Matchups []vote.MatchupResult
	}
	votes := matchups{FilmId: 1, Matchups: []vote.MatchupResult{{
		Winner:    vote.VotedFilm{Id: 1, Title: "Back to the Future", TitlePtBR: "De Volta para o Futuro", Year: 1985},
		Loser:     vote.VotedFilm{Id: 2, Title: "Untranslated Film", Year: 1990},
		CreatedAt: time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC),
	}}}
	leaderboard := freezeframe.AccountView{
		TitleKey: "ff.leaderboard.overall", Date: "2026-03-01",
		Leaders: []freezeframe.Leader{{Rank: 1, Alias: "ab12cd34", Score: 900, Games: 1}},
	}
	render := func(page interface {
		ExecuteTemplate(w io.Writer, name string, data any) error
	}, name string, data any) string {
		t.Helper()
		var out bytes.Buffer
		if err := page.ExecuteTemplate(&out, name, data); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	cases := map[i18n.Lang]struct{ present, absent []string }{
		i18n.English: {
			present: []string{"Winner", "Back to the Future", "Mar 1, 2026", "No films found.", "Overall leaderboard",
				"Film fan ab12cd34", `aria-pressed="true">EN<`, `aria-pressed="false">PT-BR<`},
			absent: []string{"De Volta para o Futuro"},
		},
		i18n.Portuguese: {
			present: []string{"Vencedor", "De Volta para o Futuro", "1 mar 2026", "Nenhum filme encontrado.",
				"Classificação geral", "Cinéfilo ab12cd34", `aria-pressed="false">EN<`, `aria-pressed="true">PT-BR<`},
			absent: []string{"Back to the Future"},
		},
	}
	for lang, c := range cases {
		html := render(view.TemplateCache["filmVotes"][lang], "filmVotes", votes) +
			render(view.TemplateCache["filmSearchResults"][lang], "filmSearchResults", []film.Film{}) +
			render(view.FreezeFrameAccount[lang], "base", leaderboard)
		for _, w := range c.present {
			if !strings.Contains(html, w) {
				t.Errorf("%s pages are missing %q", lang, w)
			}
		}
		for _, w := range c.absent {
			if strings.Contains(html, w) {
				t.Errorf("%s pages show %q", lang, w)
			}
		}
	}
}
