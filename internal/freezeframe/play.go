package freezeframe

import (
	"errors"
	"filmmash/internal/film"
	"filmmash/internal/i18n"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Every player uses the same UTC calendar boundary, including the archive.
func gameDay(now time.Time) time.Time {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

type Outcome struct {
	Reel    int  `json:"reel"`
	Correct bool `json:"correct"`
	Takes   int  `json:"takes"`
	Points  int  `json:"points"`
}

// QuipKey is derived on read, so its wording isn't baked into stored progress.
func (o Outcome) QuipKey() string {
	if !o.Correct {
		return "ff.quip.missed"
	}
	switch o.Takes {
	case 1:
		return "ff.quip.first"
	case 2:
		return "ff.quip.second"
	case 3:
		return "ff.quip.third"
	default:
		return "ff.quip.last"
	}
}

// OutcomeView pairs an outcome with the reel's answer, read from the game.
type OutcomeView struct {
	Outcome
	Film film.Film
}

type PlayProgress struct {
	Current  int       `json:"current"`
	Guesses  []int32   `json:"guesses"`
	Outcomes []Outcome `json:"outcomes"`
	Pending  bool      `json:"pending"`
}
type Play struct {
	ID       uuid.UUID
	Progress PlayProgress
	Score    int
	Finished bool
}

// applyTake never trusts client score, correctness, take number or frame count.
func applyTake(p *Play, g Game, reelID, alternativeID int32, take int) error {
	if p.Finished || p.Progress.Pending || p.Progress.Current < 0 || p.Progress.Current >= len(g.Reels) {
		return errStaleTake
	}
	reel := g.Reels[p.Progress.Current]
	if reel.ID != reelID || take != len(p.Progress.Guesses)+1 {
		return errStaleTake
	}
	for _, id := range p.Progress.Guesses {
		if id == alternativeID {
			return errStaleTake
		}
	}
	var chosen *Alternative
	for i := range reel.Alternatives {
		if reel.Alternatives[i].ID == alternativeID {
			chosen = &reel.Alternatives[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("choose an option from the current reel")
	}
	p.Progress.Guesses = append(p.Progress.Guesses, alternativeID)
	correct := chosen.Film.Id == reel.Film.Id
	if correct || len(p.Progress.Guesses) == FramesPerReel {
		points := 0
		if correct {
			points = MaxReelPoints - TakePenalty*(len(p.Progress.Guesses)-1)
		}
		p.Score += points
		p.Progress.Outcomes = append(p.Progress.Outcomes, Outcome{
			Reel:    p.Progress.Current + 1,
			Correct: correct,
			Takes:   len(p.Progress.Guesses),
			Points:  points,
		})
		p.Progress.Pending = true
		p.Finished = p.Progress.Current == len(g.Reels)-1
	}
	return nil
}

type RoundOption struct {
	ID                    int32
	Key, Title, TitlePtBR string
	Year                  int
	Wrong                 bool
}
type RoundView struct {
	Date     string
	GameID   int32
	ReelID   int32
	Reel     int
	Take     int
	Score    int
	ImageURL string
	Options  []RoundOption
	Outcomes []OutcomeView
	Outcome  *OutcomeView
	Finished bool
	Pending  bool
	SignedIn bool
	NextAt   int64
	ShareURL string
	ErrorKey string
}

func (v RoundView) ReelsPerGame() int  { return ReelsPerGame }
func (v RoundView) FramesPerReel() int { return FramesPerReel }
func (v RoundView) MaxScore() int      { return MaxScore }

// PointsAvailable is what the current take scores if it is correct.
func (v RoundView) PointsAvailable() int {
	return MaxReelPoints - TakePenalty*(v.Take-1)
}

// ScorePercent drives the running-total bar on the reel-complete card.
func (v RoundView) ScorePercent() int {
	return v.Score * 100 / MaxScore
}

// FinalQuipKey reacts to the finished score, same spirit as Outcome.QuipKey.
func (v RoundView) FinalQuipKey() string {
	switch {
	case v.Score == MaxScore:
		return "ff.final.perfect"
	case v.Score >= 700:
		return "ff.final.sharp"
	case v.Score >= 400:
		return "ff.final.more"
	default:
		return "ff.final.tough"
	}
}

func roundView(g Game, p Play, signedIn bool, baseURL string, lang i18n.Lang) RoundView {
	v := RoundView{
		Date:     g.ValidAt.Format("2006-01-02"),
		GameID:   g.ID,
		Reel:     p.Progress.Current + 1,
		Take:     len(p.Progress.Guesses) + 1,
		Score:    p.Score,
		Finished: p.Finished,
		Pending:  p.Progress.Pending,
		SignedIn: signedIn,
		NextAt:   gameDay(time.Now()).AddDate(0, 0, 1).Unix(),
	}
	for _, o := range p.Progress.Outcomes {
		ov := OutcomeView{Outcome: o}
		if o.Reel >= 1 && o.Reel <= len(g.Reels) {
			ov.Film = g.Reels[o.Reel-1].Film
		}
		v.Outcomes = append(v.Outcomes, ov)
	}
	if p.Progress.Pending && len(v.Outcomes) > 0 {
		v.Outcome = &v.Outcomes[len(v.Outcomes)-1]
	}
	if !p.Finished && !p.Progress.Pending {
		reel := g.Reels[p.Progress.Current]
		v.ReelID = reel.ID
		v.ImageURL = "https://image.tmdb.org/t/p/w780" + reel.ReelFrames[len(p.Progress.Guesses)].Frame.ImagePath
		for i, a := range reel.Alternatives {
			o := RoundOption{
				ID: a.ID, Key: string(rune('A' + i)), Year: a.Film.Year,
				Title: a.Film.Title, TitlePtBR: a.Film.TitlePtBR,
			}
			for _, id := range p.Progress.Guesses {
				if id == a.ID {
					o.Wrong = true
				}
			}
			v.Options = append(v.Options, o)
		}
	}
	if v.Finished {
		v.ShareURL = shareMessage(v, baseURL, lang)
	}
	return v
}

func shareEmoji(o OutcomeView) string {
	if !o.Correct {
		return "❌"
	}
	switch o.Takes {
	case 1:
		return "🏆"
	case 2:
		return "🔥"
	case 3:
		return "👍"
	default:
		return "😅"
	}
}

func shareMessage(v RoundView, baseURL string, lang i18n.Lang) string {
	display := v.Date
	if parsed, err := time.Parse(time.DateOnly, v.Date); err == nil {
		display, _ = i18n.FormatDate(lang, "dayMonth", parsed)
	}
	reels := make([]string, len(v.Outcomes))
	for i, o := range v.Outcomes {
		reels[i] = fmt.Sprintf("%d%s", o.Points, shareEmoji(o))
	}
	text := i18n.T(lang, "ff.shareText", display, strings.Join(reels, " "), v.Score, baseURL+"/ui/freezeframe/")
	return "https://wa.me/?text=" + url.QueryEscape(text)
}
