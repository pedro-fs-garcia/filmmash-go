package history

import (
	"bytes"
	"filmmash/internal/film"
	"filmmash/internal/freezeframe"
	"filmmash/internal/i18n"
	"filmmash/internal/view"
	"filmmash/internal/vote"
	"strings"
	"testing"
	"time"
)

func TestHistoryRendersInEachLanguage(t *testing.T) {
	now := time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC)
	answers := []film.Film{
		{Title: "Back to the Future", TitlePtBR: "De Volta para o Futuro"},
		{Title: "Untranslated Film"},
	}
	days := []freezeframe.ArchiveDay{
		{Date: "2026-11-28", Score: 200, Started: true, Answers: answers, Outcomes: []freezeframe.Outcome{
			{Reel: 1, Correct: true, Takes: 1, Points: 200},
			{Reel: 2, Correct: false, Takes: 4},
		}},
		{Date: "2026-11-27", Score: 1000, Started: true, Finished: true},
		{Date: "2026-11-26"},
	}
	votes := []vote.MatchupResult{{
		Winner:    vote.VotedFilm{Id: 1, Title: "Back to the Future", TitlePtBR: "De Volta para o Futuro", Year: 1985},
		Loser:     vote.VotedFilm{Id: 2, Title: "Untranslated Film", Year: 1990},
		CreatedAt: now,
	}}
	v := buildView(votes, days, 1, now)

	wants := map[i18n.Lang][]string{
		i18n.English: {
			`<html lang="en">`, "Current streak", "<span>Sat · <strong>Today</strong></span>28 Nov 2026",
			"In progress", "Complete", "Missed",
			"Reel 1 · Back to the Future · 200 pts in 1 takes", "Reel 2 · Untranslated Film · unsolved",
			"Reel 3 · not played", "Back to the Future <span>1985</span>", "over",
		},
		i18n.Portuguese: {
			`<html lang="pt-BR">`, "Sequência atual", "<span>sáb · <strong>Hoje</strong></span>28 nov 2026",
			"Em andamento", "Concluído", "Perdido",
			"Rolo 1 · De Volta para o Futuro · 200 pts em 1 tomadas", "Rolo 2 · Untranslated Film · não resolvido",
			"Rolo 3 · não jogado", "De Volta para o Futuro <span>1985</span>", "venceu",
		},
	}
	for lang, want := range wants {
		var b bytes.Buffer
		if err := view.History[lang].ExecuteTemplate(&b, "base", v); err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(b.String(), w) {
				t.Errorf("%s history is missing %q", lang, w)
			}
		}
	}
}
