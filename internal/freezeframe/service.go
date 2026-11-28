package freezeframe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"filmmash/internal/database"
	"filmmash/internal/film"
	"filmmash/internal/tmdb"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	logger      *slog.Logger
	repo        *repository
	filmService *film.Service
	txManager   *database.TxManager
	gameCache   *GameCache
	tmdbClient  *tmdb.Client
}

var tmdbImagePath = regexp.MustCompile(`^/[A-Za-z0-9]+\.(jpg|png|webp)$`)

func NewService(
	logger *slog.Logger,
	repo *repository,
	txManager *database.TxManager,
	tmdbClient *tmdb.Client,
	filmService *film.Service,
) *Service {
	return &Service{
		logger:      logger,
		repo:        repo,
		filmService: filmService,
		txManager:   txManager,
		gameCache:   &GameCache{logger: logger},
		tmdbClient:  tmdbClient,
	}
}

func (s *Service) SeedGame(ctx context.Context, g *Game) error {
	if err := g.Validate(); err != nil {
		return err
	}
	return s.insertGame(ctx, g)
}

// CreateGame stores a fully specified game whose frames must already be curated.
func (s *Service) CreateGame(ctx context.Context, g *Game) error {
	if err := g.Validate(); err != nil {
		return err
	}
	curated, err := s.repo.CountCuratedFrames(ctx, *g)
	if err != nil {
		return err
	}
	if curated != ReelsPerGame*FramesPerReel {
		return ErrFramesNotCurated
	}
	for i := range g.Reels {
		options := g.Reels[i].Alternatives
		rand.Shuffle(len(options), func(a, b int) { options[a], options[b] = options[b], options[a] })
		for j := range options {
			options[j].Seq = int16(j + 1)
		}
	}
	return s.insertGame(ctx, g)
}

func (s *Service) insertGame(ctx context.Context, g *Game) error {
	var seedErr error
	var gameId int32
	var reelIds []int32
	var alternativeIds = make([][]int32, len(g.Reels))
	var frameIds = make([][]int32, len(g.Reels))
	var reelFrameIds = make([][]int32, len(g.Reels))

	seedErr = s.txManager.ExecTx(ctx, func(txCtx context.Context) error {
		var err error
		if err = s.repo.LockGameDay(txCtx, g.ValidAt); err != nil {
			return err
		}
		ids, err := s.repo.GetGameIDsByDate(txCtx, g.ValidAt)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			return database.ErrDuplicateEntry
		}
		gameId, err = s.repo.InsertGame(txCtx, *g)
		if err != nil {
			return err
		}

		reelIds, err = s.repo.InsertReels(txCtx, gameId, g.Reels)
		if err != nil {
			return err
		}

		for i := range g.Reels {
			reel := &g.Reels[i]

			alternativeIds[i], err = s.repo.InsertReelAlternatives(txCtx, reelIds[i], reel.Alternatives)
			if err != nil {
				return err
			}

			frames := make([]Frame, len(reel.ReelFrames))
			for j, fr := range reel.ReelFrames {
				frames[j] = Frame{
					FilmID:    fr.Frame.FilmID,
					ImagePath: fr.Frame.ImagePath,
				}
			}
			frameIds[i], err = s.repo.InsertFrames(txCtx, frames)
			if err != nil {
				return err
			}

			dbReelFrames := make([]ReelFrame, len(g.Reels[i].ReelFrames))
			for k, rf := range g.Reels[i].ReelFrames {
				dbReelFrames[k] = ReelFrame{
					Difficulty: rf.Difficulty,
					Seq:        rf.Seq,
					Frame:      Frame{ID: frameIds[i][k]},
				}
			}
			reelFrameIds[i], err = s.repo.InsertReelFrames(txCtx, reelIds[i], dbReelFrames)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if seedErr != nil {
		return seedErr
	}

	g.ID = gameId
	for i := range g.Reels {
		g.Reels[i].ID = reelIds[i]
		for j := range g.Reels[i].ReelFrames {
			g.Reels[i].ReelFrames[j].ID = reelFrameIds[i][j]
			g.Reels[i].ReelFrames[j].Frame.ID = frameIds[i][j]
		}
		for k := range g.Reels[i].Alternatives {
			g.Reels[i].Alternatives[k].ID = alternativeIds[i][k]
		}
	}

	return nil
}

func (s *Service) GetTodaysGame(ctx context.Context) (Game, error) {
	today := gameDay(time.Now())
	if cached := s.gameCache.Read(); cached != nil && gameDay(cached.ValidAt).Equal(today) {
		return *cached, nil
	}
	g, err := s.gameForDay(ctx, today)
	if err != nil {
		return Game{}, err
	}
	s.gameCache.Set(&g)
	return g, nil
}

func (s *Service) gameForDay(ctx context.Context, day time.Time) (Game, error) {
	ids, err := s.repo.GetGameIDsByDate(ctx, day)
	if err != nil {
		return Game{}, err
	}
	if len(ids) == 0 {
		return Game{}, ErrNoGameForDate
	}
	g, err := s.repo.GetGame(ctx, ids[0])
	if err != nil {
		return Game{}, err
	}
	if err = g.Validate(); err != nil {
		return Game{}, fmt.Errorf("%w: %w", ErrGameNotReady, err)
	}
	return g, nil
}

func (s *Service) GetFramesForGame(ctx context.Context, filmID int32) ([]Frame, error) {
	return s.repo.GetFramesForGame(ctx, filmID)
}

func (s *Service) ScheduleGame(ctx context.Context, date time.Time, filmIDs []int32) (Game, error) {
	if date.Before(gameDay(time.Now())) {
		return Game{}, fmt.Errorf("%w: %s", ErrPastDate, date.Format(time.DateOnly))
	}
	g := Game{ValidAt: date}
	seen := map[int32]bool{}
	for i, id := range filmIDs {
		if id <= 0 {
			return Game{}, fmt.Errorf("%w: %d", ErrInvalidFilmID, id)
		}
		if seen[id] {
			return Game{}, fmt.Errorf("%w: %d", ErrRepeatedFilm, id)
		}
		seen[id] = true

		answer, err := s.filmService.GetFilm(ctx, int(id))
		if err != nil {
			if errors.Is(err, film.ErrNotFound) {
				return Game{}, fmt.Errorf("%w: %d", ErrUnknownFilm, id)
			}
			return Game{}, fmt.Errorf("getting film %d: %w", id, err)
		}
		reel := Reel{Seq: int16(i + 1), Film: answer}

		frames, err := s.GetFramesForGame(ctx, id)
		if err != nil {
			return Game{}, fmt.Errorf("getting frames for film %d: %w", id, err)
		}
		for _, f := range frames {
			reel.ReelFrames = append(reel.ReelFrames, ReelFrame{
				Seq:        f.CuratedOrder,
				Difficulty: reelFrameDifficulty(f.CuratedOrder),
				Frame:      f,
			})
		}

		contemporaries, err := s.filmService.SelectRandomContemporaryFilms(ctx, OptionsPerReel-1, id)
		if err != nil {
			return Game{}, fmt.Errorf("selecting alternatives for film %d: %w", id, err)
		}
		options := []film.Film{answer}
		for _, c := range contemporaries {
			options = append(options, film.Film{Id: int(c.Id), Title: c.Title, Year: int(c.Year)})
		}
		rand.Shuffle(len(options), func(a, b int) { options[a], options[b] = options[b], options[a] })
		for j, f := range options {
			reel.Alternatives = append(reel.Alternatives, Alternative{Seq: int16(j + 1), Film: f})
		}
		g.Reels = append(g.Reels, reel)
	}

	if err := s.SeedGame(ctx, &g); err != nil {
		return Game{}, err
	}
	return g, nil
}

func (s *Service) SaveCuration(ctx context.Context, filmID int32, reviewed bool, orders map[int32]int16) error {
	if !reviewed {
		return ErrFramesNotReviewed
	}
	for frameID, order := range orders {
		if order < 1 || order > FramesPerReel {
			return fmt.Errorf("%w: frame %d has %d", ErrInvalidDifficulty, frameID, order)
		}
	}
	return s.txManager.ExecTx(ctx, func(txCtx context.Context) error {
		if err := s.filmService.LockForUpdate(txCtx, filmID); err != nil {
			if errors.Is(err, film.ErrNotFound) {
				return fmt.Errorf("%w: %d", ErrUnknownFilm, filmID)
			}
			return err
		}
		if err := s.repo.ResetFilmFrames(txCtx, filmID); err != nil {
			return err
		}
		approved, err := s.repo.ApproveFrames(txCtx, filmID, orders)
		if err != nil {
			return err
		}
		if approved != int64(len(orders)) {
			return fmt.Errorf("%w: film %d", ErrFrameNotInFilm, filmID)
		}
		return nil
	})
}

func (s *Service) ImportBackdrops(ctx context.Context, filmID int32) error {
	if filmID <= 0 {
		return fmt.Errorf("%w: %d", ErrInvalidFilmID, filmID)
	}
	existing, err := s.filmService.IdsInCatalogue(ctx, []int32{filmID})
	if err != nil {
		return fmt.Errorf("checking film %d: %w", filmID, err)
	}
	if !existing[filmID] {
		return fmt.Errorf("%w: %d", ErrUnknownFilm, filmID)
	}
	backdrops, err := s.tmdbClient.GetBackdrops(filmID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTMDBUnavailable, err)
	}
	var imagePaths []string
	for _, b := range backdrops {
		if tmdbImagePath.MatchString(b.FilePath) && b.Width >= MinBackdropWidth {
			imagePaths = append(imagePaths, b.FilePath)
		}
	}
	return s.repo.InsertFilmFrames(ctx, filmID, imagePaths)
}

func markSchedulable(films []CuratedFilm) []CuratedFilm {
	for i := range films {
		films[i].Schedulable = films[i].Ranks == FramesPerReel
	}
	return films
}

// ListCurationFilms returns every film that has imported stills.
func (s *Service) ListCurationFilms(ctx context.Context) ([]CuratedFilm, error) {
	films, err := s.repo.ListFilmsWithFrames(ctx)
	if err != nil {
		return nil, err
	}
	return markSchedulable(films), nil
}

func (s *Service) SearchCurationFilms(ctx context.Context, search string) ([]CuratedFilm, error) {
	search = strings.TrimSpace(search)
	if len([]rune(search)) < 2 {
		return nil, nil
	}
	films, err := s.repo.SearchFilmsForCuration(ctx, search, MaxSearchResults)
	if err != nil {
		return nil, err
	}
	return markSchedulable(films), nil
}

type FilmCuration struct {
	Film        film.Film
	Frames      []CuratedFrame
	Covered     [FramesPerReel]bool
	Schedulable bool
}

func (s *Service) GetFilmCuration(ctx context.Context, filmID int32) (FilmCuration, error) {
	f, err := s.filmService.GetFilm(ctx, int(filmID))
	if err != nil {
		if errors.Is(err, film.ErrNotFound) {
			return FilmCuration{}, fmt.Errorf("%w: %d", ErrUnknownFilm, filmID)
		}
		return FilmCuration{}, err
	}
	frames, err := s.repo.ListFilmFrames(ctx, filmID)
	if err != nil {
		return FilmCuration{}, err
	}
	c := FilmCuration{Film: f, Frames: frames, Schedulable: true}
	for _, fr := range frames {
		if fr.Approved && fr.Order >= 1 && fr.Order <= FramesPerReel {
			c.Covered[fr.Order-1] = true
		}
	}
	for _, covered := range c.Covered {
		c.Schedulable = c.Schedulable && covered
	}
	return c, nil
}

type ScheduleDay struct {
	Date      time.Time
	Scheduled bool
	Titles    []string
}

type Schedule struct {
	Days       []ScheduleDay
	ReadyFilms []CuratedFilm
}

// GetSchedule returns the next ScheduleHorizonDays days and the films ready to be scheduled.
func (s *Service) GetSchedule(ctx context.Context) (Schedule, error) {
	today := gameDay(time.Now())
	games, err := s.repo.ListScheduledGames(ctx, today, today.AddDate(0, 0, ScheduleHorizonDays-1))
	if err != nil {
		return Schedule{}, err
	}
	titles := map[string][]string{}
	for _, g := range games {
		titles[g.Day.Format(time.DateOnly)] = g.Titles
	}
	var schedule Schedule
	for i := range ScheduleHorizonDays {
		day := today.AddDate(0, 0, i)
		t, scheduled := titles[day.Format(time.DateOnly)]
		schedule.Days = append(schedule.Days, ScheduleDay{Date: day, Scheduled: scheduled, Titles: t})
	}
	films, err := s.ListCurationFilms(ctx)
	if err != nil {
		return Schedule{}, err
	}
	for _, f := range films {
		if f.Schedulable {
			schedule.ReadyFilms = append(schedule.ReadyFilms, f)
		}
	}
	return schedule, nil
}

// GetGameForDay returns today's game when requested is zero.
func (s *Service) GetGameForDay(ctx context.Context, requested time.Time, signedIn bool) (Game, error) {
	today := gameDay(time.Now())
	if requested.IsZero() || requested.Equal(today) {
		return s.GetTodaysGame(ctx)
	}
	if requested.After(today) {
		return Game{}, ErrGameNotAvailableYet
	}
	if !signedIn {
		return Game{}, ErrArchiveRequiresAccount
	}
	return s.gameForDay(ctx, requested)
}

func (s *Service) ResolvePlayer(ctx context.Context, deviceToken uuid.UUID, userID *uuid.UUID) (string, error) {
	digest := sha256.Sum256([]byte(deviceToken.String()))
	guestKey := "guest:" + hex.EncodeToString(digest[:])
	if userID == nil {
		return guestKey, nil
	}
	userKey := "user:" + userID.String()
	err := s.txManager.ExecTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.AdoptGuestPlays(txCtx, userKey, *userID, guestKey); err != nil {
			return err
		}
		return s.repo.DeleteGuestPlays(txCtx, guestKey)
	})
	if err != nil {
		return "", err
	}
	return userKey, nil
}

func (s *Service) GetPlay(ctx context.Context, g Game, playerKey string, userID *uuid.UUID) (Play, error) {
	return s.withPlay(ctx, g, playerKey, userID, nil)
}

func (s *Service) SubmitTake(
	ctx context.Context, g Game, playerKey string, userID *uuid.UUID, reelID, alternativeID int32, take int,
) (Play, error) {
	return s.changePlay(ctx, g, playerKey, userID, func(p *Play) error {
		return applyTake(p, g, reelID, alternativeID, take)
	})
}

func (s *Service) AdvanceReel(ctx context.Context, g Game, playerKey string, userID *uuid.UUID) (Play, error) {
	return s.changePlay(ctx, g, playerKey, userID, func(p *Play) error {
		if p.Finished || !p.Progress.Pending {
			return errStaleTake
		}
		p.Progress.Current++
		p.Progress.Guesses = nil
		p.Progress.Pending = false
		return nil
	})
}

// A stale change returns the play as it currently is.
func (s *Service) changePlay(
	ctx context.Context, g Game, playerKey string, userID *uuid.UUID, change func(*Play) error,
) (Play, error) {
	p, err := s.withPlay(ctx, g, playerKey, userID, change)
	if errors.Is(err, errStaleTake) {
		return s.withPlay(ctx, g, playerKey, userID, nil)
	}
	return p, err
}

func (s *Service) withPlay(
	ctx context.Context, g Game, playerKey string, userID *uuid.UUID, change func(*Play) error,
) (Play, error) {
	var p Play
	err := s.txManager.ExecTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.EnsurePlay(txCtx, g.ID, playerKey, userID); err != nil {
			return err
		}
		var err error
		if p, err = s.repo.GetPlayForUpdate(txCtx, g.ID, playerKey); err != nil {
			return err
		}
		if change == nil {
			return nil
		}
		if err = change(&p); err != nil {
			return err
		}
		return s.repo.UpdatePlay(txCtx, p)
	})
	return p, err
}

// GetUserHistory returns the account's days (newest first) and current streak.
// With a device token, the device's guest plays are adopted into the account first.
func (s *Service) GetUserHistory(
	ctx context.Context, userID uuid.UUID, deviceToken *uuid.UUID,
) ([]ArchiveDay, int, error) {
	if deviceToken != nil {
		if _, err := s.ResolvePlayer(ctx, *deviceToken, &userID); err != nil {
			return nil, 0, err
		}
	}
	today := gameDay(time.Now())
	entries, err := s.repo.ListUserHistory(ctx, userID, today)
	if err != nil {
		return nil, 0, err
	}
	days := make([]ArchiveDay, len(entries))
	playedOnTheDay := map[string]bool{}
	for i, e := range entries {
		date := e.Day.Format(time.DateOnly)
		days[i] = ArchiveDay{
			Date: date, Score: e.Score, Finished: e.Finished, Started: e.Started,
			Outcomes: e.Outcomes, Answers: e.Answers,
		}
		if e.Finished && e.FinishedAt != nil && gameDay(*e.FinishedAt).Equal(e.Day) {
			playedOnTheDay[date] = true
		}
	}
	streak := 0
	day := today
	if !playedOnTheDay[day.Format(time.DateOnly)] {
		day = day.AddDate(0, 0, -1)
	}
	for playedOnTheDay[day.Format(time.DateOnly)] {
		streak++
		day = day.AddDate(0, 0, -1)
	}
	return days, streak, nil
}

type Leaderboard struct {
	Day     time.Time
	Leaders []Leader
}

func (s *Service) GetLeaderboard(ctx context.Context, overall bool) (Leaderboard, error) {
	today := gameDay(time.Now())
	entries, err := s.repo.ListLeaderboard(ctx, today, overall)
	if err != nil {
		return Leaderboard{}, err
	}
	board := Leaderboard{Day: today}
	for i, e := range entries {
		digest := sha256.Sum256([]byte(e.UserID))
		board.Leaders = append(board.Leaders, Leader{
			Rank:  i + 1,
			Alias: hex.EncodeToString(digest[:4]),
			Score: e.Score,
			Games: e.Games,
		})
	}
	return board, nil
}
