package history

import (
	"filmmash/internal/film"
	"filmmash/internal/freezeframe"
	"filmmash/internal/vote"
	"time"
)

const reelsPerGame = 5

type View struct {
	Votes        []vote.MatchupResult
	Days         []DayCard
	Streak       int
	Completed    int
	BestScore    int
	AverageScore int
}

type DayCard struct {
	Date   string
	Day    time.Time
	Today  bool
	Status string
	Score  int
	Reels  []ReelSlot
}

type ReelSlot struct {
	State  string
	Reel   int
	Film   film.Film
	Points int
	Takes  int
}

func buildView(votes []vote.MatchupResult, days []freezeframe.ArchiveDay, streak int, now time.Time) View {
	v := View{Votes: votes, Streak: streak}
	today := now.UTC().Format(time.DateOnly)
	total := 0
	for _, d := range days {
		card := DayCard{Date: d.Date, Today: d.Date == today, Score: d.Score}
		if t, err := time.Parse(time.DateOnly, d.Date); err == nil {
			card.Day = t
		}
		switch {
		case d.Finished:
			card.Status = "complete"
			v.Completed++
			total += d.Score
			v.BestScore = max(v.BestScore, d.Score)
		case d.Started:
			card.Status = "paused"
		default:
			card.Status = "missed"
		}
		for i := range reelsPerGame {
			slot := ReelSlot{State: "open", Reel: i + 1}
			if i < len(d.Outcomes) {
				o := d.Outcomes[i]
				slot = ReelSlot{State: "miss", Reel: o.Reel, Points: o.Points, Takes: o.Takes}
				if o.Correct {
					slot.State = "hit"
				}
				if o.Reel >= 1 && o.Reel <= len(d.Answers) {
					slot.Film = d.Answers[o.Reel-1]
				}
			}
			card.Reels = append(card.Reels, slot)
		}
		v.Days = append(v.Days, card)
	}
	if v.Completed > 0 {
		v.AverageScore = total / v.Completed
	}
	return v
}
