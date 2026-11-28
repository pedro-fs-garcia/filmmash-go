package freezeframe

import (
	"bytes"
	"encoding/json"
	"filmmash/internal/film"
	"filmmash/internal/i18n"
	"filmmash/internal/view"
	"net/url"
	"strings"
	"testing"
	"time"
)

func rulesGame() Game {
	g := Game{ID: 1, ValidAt: gameDay(time.Now())}
	for i := 0; i < 5; i++ {
		r := Reel{ID: int32(i + 1), Seq: int16(i + 1), Film: film.Film{Id: 100 + i, Title: "Secret film"}}
		for j := 0; j < 5; j++ {
			id := 200 + j
			if j == 4 {
				id = 100 + i
			}
			r.Alternatives = append(r.Alternatives, Alternative{
				ID:   int32(i*10 + j + 1),
				Seq:  int16(j + 1),
				Film: film.Film{Id: id, Title: "Option"},
			})
		}
		for j := 0; j < 4; j++ {
			path := "/frame" + string(rune('a'+j)) + ".jpg"
			r.ReelFrames = append(r.ReelFrames, ReelFrame{Frame: Frame{ImagePath: path}})
		}
		g.Reels = append(g.Reels, r)
	}
	return g
}
func TestTakeScoresAndDisabledChoices(t *testing.T) {
	g := rulesGame()
	for take, want := range []int{200, 150, 100, 50} {
		p := Play{}
		for i := 0; i < take; i++ {
			if err := applyTake(&p, g, 1, int32(i+1), i+1); err != nil {
				t.Fatal(err)
			}
			if p.Progress.Pending {
				t.Fatal("wrong answer ended reel early")
			}
		}
		if err := applyTake(&p, g, 1, 5, take+1); err != nil {
			t.Fatal(err)
		}
		if p.Score != want || !p.Progress.Pending {
			t.Fatalf("take %d: got %d, want %d", take+1, p.Score, want)
		}
	}
	p := Play{}
	if err := applyTake(&p, g, 1, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := applyTake(&p, g, 1, 1, 2); err == nil {
		t.Fatal("repeated wrong option accepted")
	}
	if err := applyTake(&p, g, 1, 2, 1); err == nil {
		t.Fatal("stale take accepted")
	}
	v := roundView(g, p, false, "https://example.com", i18n.English)
	if v.Take != 2 || !v.Options[0].Wrong || v.ImageURL != "https://image.tmdb.org/t/p/w780/frameb.jpg" {
		t.Fatal("wrong answer did not reveal next frame and disable choice")
	}
}
func TestFourWrongTakesAndFinalReel(t *testing.T) {
	g := rulesGame()
	p := Play{}
	for i := 1; i <= 4; i++ {
		if err := applyTake(&p, g, 1, int32(i), i); err != nil {
			t.Fatal(err)
		}
	}
	if p.Score != 0 || !p.Progress.Pending || p.Finished || p.Progress.Outcomes[0].Correct {
		t.Fatal("four failures must end only this reel")
	}
	if err := applyTake(&p, g, 1, 5, 5); err == nil {
		t.Fatal("fifth take accepted")
	}
	p = Play{Progress: PlayProgress{Current: 4}, Score: 800}
	if err := applyTake(&p, g, 5, 45, 1); err != nil {
		t.Fatal(err)
	}
	if !p.Finished || p.Score != 1000 {
		t.Fatal("final take not scored")
	}
	if err := applyTake(&p, g, 5, 45, 1); err == nil {
		t.Fatal("completed game replayed")
	}
}
func TestResumeAndNoAnswerLeak(t *testing.T) {
	g := rulesGame()
	p := Play{}
	_ = applyTake(&p, g, 1, 1, 1)
	data, _ := json.Marshal(p.Progress)
	var resumed Play
	_ = json.Unmarshal(data, &resumed.Progress)
	if roundView(g, resumed, false, "https://example.com", i18n.English).Take != 2 {
		t.Fatal("take not resumed")
	}
	var b bytes.Buffer
	fresh := roundView(g, Play{}, false, "https://example.com", i18n.English)
	if err := view.FreezeFrameDaily[i18n.English].ExecuteTemplate(&b, "base", fresh); err != nil {
		t.Fatal(err)
	}
	html := b.String()
	leaks := strings.Contains(html, "Secret film") || strings.Contains(html, "frameb.jpg")
	if leaks || strings.Contains(html, "Reveal Next Frame") {
		t.Fatal("unrevealed answer/frame leaked")
	}
	if strings.Count(html, `name="alternative_id"`) != 5 {
		t.Fatal("must show five options")
	}
	finished := Play{Finished: true, Score: 1000, Progress: PlayProgress{Outcomes: []Outcome{
		{Reel: 1, Correct: true, Takes: 1, Points: 200},
	}}}
	views := []RoundView{
		roundView(g, p, false, "https://example.com", i18n.English),
		roundView(g, finished, true, "https://example.com", i18n.English),
		{ErrorKey: "ff.error.notReady"},
	}
	for _, v := range views {
		b.Reset()
		if err := view.FreezeFrameDaily[i18n.English].ExecuteTemplate(&b, "base", v); err != nil {
			t.Fatal(err)
		}
	}
}
func TestDayAndSharing(t *testing.T) {
	at := time.Date(2026, 10, 13, 23, 30, 0, 0, time.FixedZone("west", -3*3600))
	if gameDay(at).Format("2006-01-02") != "2026-10-14" {
		t.Fatal("UTC boundary incorrect")
	}
	v := RoundView{Date: "2026-10-13", Score: 150, Outcomes: []OutcomeView{
		{Outcome: Outcome{Reel: 1, Correct: true, Takes: 2, Points: 150}, Film: film.Film{Title: "Never share this"}},
		{Outcome: Outcome{Reel: 2, Correct: false, Takes: 4, Points: 0}, Film: film.Film{Title: "Nor this one"}},
	}}
	link := "https://example.com/ui/freezeframe/"
	wants := map[i18n.Lang]string{
		i18n.English:    "Freeze Frame · October 13\n150🔥 0❌\nFinal score: 150\n" + link,
		i18n.Portuguese: "Freeze Frame · 13 de outubro\n150🔥 0❌\nPontuação final: 150\n" + link,
	}
	for lang, want := range wants {
		u, _ := url.Parse(shareMessage(v, "https://example.com", lang))
		message := u.Query().Get("text")
		if message != want {
			t.Fatalf("%s share message = %q, want %q", lang, message, want)
		}
		if strings.Contains(message, "Never share") || strings.Contains(message, "Nor this one") {
			t.Fatal("share message reveals an answer")
		}
	}
}

func TestRoundRendersInPortugueseWithBrazilianTitles(t *testing.T) {
	g := rulesGame()
	for i := range g.Reels {
		g.Reels[i].Film.TitlePtBR = "Filme secreto"
		for j := range g.Reels[i].Alternatives {
			if j%2 == 0 {
				g.Reels[i].Alternatives[j].Film.TitlePtBR = "Opção"
			}
		}
	}
	render := func(v RoundView) string {
		t.Helper()
		var b bytes.Buffer
		if err := view.FreezeFrameDaily[i18n.Portuguese].ExecuteTemplate(&b, "base", v); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}

	html := render(roundView(g, Play{}, false, "https://example.com", i18n.Portuguese))
	wants := []string{`<html lang="pt-BR">`, "Que filme é este?", "Tomada 1 de 4", "Opção (0)", "Option (0)"}
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("round is missing %q", want)
		}
	}
	if strings.Contains(html, "Which film is this?") || strings.Contains(html, "Filme secreto") {
		t.Error("round shows English text or the answer")
	}

	p := Play{}
	if err := applyTake(&p, g, 1, 5, 1); err != nil {
		t.Fatal(err)
	}
	html = render(roundView(g, p, false, "https://example.com", i18n.Portuguese))
	for _, want := range []string{"Acertou!", "Na mosca, de primeira.", "Filme secreto", "tomada 1 de 4"} {
		if !strings.Contains(html, want) {
			t.Errorf("reel result is missing %q", want)
		}
	}

	html = render(RoundView{ErrorKey: "ff.error.notReady"})
	if !strings.Contains(html, "O jogo de hoje ainda não está pronto") {
		t.Error("unavailable message not translated")
	}
}

func TestQuipKeysAreTranslated(t *testing.T) {
	keys := []string{RoundView{Score: MaxScore}.FinalQuipKey(), RoundView{Score: 700}.FinalQuipKey(),
		RoundView{Score: 400}.FinalQuipKey(), RoundView{}.FinalQuipKey(), Outcome{}.QuipKey()}
	for takes := 1; takes <= FramesPerReel; takes++ {
		keys = append(keys, Outcome{Correct: true, Takes: takes}.QuipKey())
	}
	for _, key := range keys {
		for _, lang := range i18n.Languages {
			if i18n.T(lang, key) == key {
				t.Errorf("%s has no message for %q", lang, key)
			}
		}
	}
}
