package freezeframe

import (
	"filmmash/internal/film"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	ReelsPerGame     = 5
	FramesPerReel    = 4
	OptionsPerReel   = 5
	MaxReelPoints    = 200
	TakePenalty      = 50
	MaxScore         = ReelsPerGame * MaxReelPoints
	MaxDifficulty    = 10
	MinBackdropWidth = 780

	ScheduleHorizonDays = 14
	MaxSearchResults    = 20
)

// reelFrameDifficulty maps a curated rank (1 hardest) to the frame's difficulty score.
func reelFrameDifficulty(rank int16) int16 {
	return MaxDifficulty - 2*rank
}

type GameCache struct {
	mu         sync.RWMutex
	logger     *slog.Logger
	CachedGame *Game
	UpdatedAt  time.Time
}

func (gc *GameCache) Set(g *Game) {
	gc.mu.Lock()
	defer gc.mu.Unlock()
	gc.CachedGame = g
	gc.UpdatedAt = time.Now()
	gc.logger.Info(fmt.Sprintf("new cached game: (game_id: %d)", g.ID))
}

func (gc *GameCache) Read() *Game {
	gc.mu.RLock()
	defer gc.mu.RUnlock()
	return gc.CachedGame
}

func (gc *GameCache) ValidAt() time.Time {
	if game := gc.Read(); game != nil {
		return game.ValidAt
	}
	return time.Time{}
}

type Game struct {
	ID      int32     `json:"id"`
	ValidAt time.Time `json:"valid_at"`
	Reels   []Reel    `json:"reels"`
}

type Reel struct {
	ID  int32 `json:"id"`
	Seq int16 `json:"seq"`

	Film         film.Film     `json:"film"`
	ReelFrames   []ReelFrame   `json:"reel_frames"`
	Alternatives []Alternative `json:"alternatives"`
}

type Frame struct {
	ID           int32  `json:"id"`
	FilmID       int32  `json:"film_id"`
	ImagePath    string `json:"image_path"`
	CuratedOrder int16  `json:"curated_order"`
	Approved     bool   `json:"approved"`
}

type ReelFrame struct {
	ID         int32 `json:"id"`
	Seq        int16 `json:"seq"`
	Difficulty int16 `json:"difficulty"`
	Frame      Frame `json:"frame"`
}

type Alternative struct {
	ID   int32     `json:"id"`
	Seq  int16     `json:"seq"`
	Film film.Film `json:"film"`
}
