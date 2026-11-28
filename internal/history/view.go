package history

import (
	"filmmash/internal/freezeframe"
	"filmmash/internal/vote"
	"fmt"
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
	Date    string
	Weekday string
	Label   string
	Today   bool
	Status  string
	Score   int
	Reels   []ReelSlot
}

type ReelSlot struct {
	State string
	Title string
}

func buildView(votes []vote.MatchupResult, days []freezeframe.ArchiveDay, streak int, now time.Time) View {
	v := View{Votes: votes, Streak: streak}
	today := now.UTC().Format(time.DateOnly)
	total := 0
	for _, d := range days {
		card := DayCard{Date: d.Date, Label: d.Date, Today: d.Date == today, Score: d.Score}
		if t, err := time.Parse(time.DateOnly, d.Date); err == nil {
			card.Weekday = t.Format("Mon")
			card.Label = t.Format("2 Jan 2006")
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
			slot := ReelSlot{State: "open", Title: fmt.Sprintf("Reel %d · not played", i+1)}
			if i < len(d.Outcomes) {
				o := d.Outcomes[i]
				if o.Correct {
					title := fmt.Sprintf("Reel %d · %s · %d pts in %d takes", o.Reel, o.Film, o.Points, o.Takes)
					slot = ReelSlot{State: "hit", Title: title}
				} else {
					slot = ReelSlot{State: "miss", Title: fmt.Sprintf("Reel %d · %s · unsolved", o.Reel, o.Film)}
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
