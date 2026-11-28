package freezeframe

import (
	"context"
	"encoding/json"
	"filmmash/internal/database"
	"filmmash/internal/database/dbgen"
	"filmmash/internal/film"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *repository {
	return &repository{
		pool: pool,
	}
}

func (r *repository) queries(ctx context.Context) *dbgen.Queries {
	return dbgen.New(database.ExtractTx(ctx, r.pool))
}

func (r *repository) InsertGame(ctx context.Context, g Game) (int32, error) {
	id, err := r.queries(ctx).InsertGame(ctx, pgtype.Date{Time: g.ValidAt, Valid: true})
	if err != nil {
		return 0, database.ParseDBError("inserting game", err)
	}
	return id, nil
}

func (r *repository) GetGameIDsByDate(ctx context.Context, validAt time.Time) ([]int32, error) {
	IDs, err := r.queries(ctx).GetGamesIdByDate(ctx, pgtype.Date{Time: validAt, Valid: true})
	if err != nil {
		return nil, database.ParseDBError(
			fmt.Sprintf("getting games by date (valid_at: %v)", validAt),
			err,
		)
	}
	return IDs, nil
}

func (r *repository) GetGame(ctx context.Context, gameID int32) (Game, error) {
	gameRow, err := r.queries(ctx).GetGame(ctx, gameID)
	if err != nil {
		return Game{}, database.ParseDBError(fmt.Sprintf("getting game (game_id: %d)", gameID), err)
	}

	gameReelsRows, err := r.queries(ctx).GetGameReels(ctx, gameRow.ID)
	if err != nil {
		return Game{}, database.ParseDBError(fmt.Sprintf("getting game reels (game_id: %d)", gameRow.ID), err)
	}

	gameReelsFrames, err := r.queries(ctx).GetReelFrames(ctx, gameRow.ID)
	if err != nil {
		return Game{}, database.ParseDBError(
			fmt.Sprintf("getting reels frames for game (game_id: %d)", gameRow.ID),
			err,
		)
	}

	gameReelsAlternatives, err := r.queries(ctx).GetReelAlternatives(ctx, gameRow.ID)
	if err != nil {
		return Game{}, database.ParseDBError(
			fmt.Sprintf("getting reels alternatives for game (game_id: %d)", gameRow.ID),
			err,
		)
	}

	reels := make([]Reel, len(gameReelsRows))
	for i, r := range gameReelsRows {
		var reelFrames []ReelFrame
		for _, rf := range gameReelsFrames {
			if rf.ReelID == r.ID {
				reelFrames = append(reelFrames, ReelFrame{
					ID:         rf.ID,
					Seq:        rf.Seq,
					Difficulty: rf.Difficulty,
					Frame:      Frame{ID: rf.FrameID, FilmID: r.FilmID, ImagePath: rf.ImagePath},
				},
				)
			}
		}

		var alts []Alternative
		for _, a := range gameReelsAlternatives {
			if a.ReelID == r.ID {
				alts = append(alts, Alternative{
					ID:  a.ID,
					Seq: a.Seq,
					Film: film.Film{
						Id:        int(a.FilmID),
						Title:     a.FilmTitle,
						TitlePtBR: database.StringValue(a.FilmTitlePtBr),
						Year:      int(a.FilmYear),
					},
				})
			}
		}

		reels[i] = Reel{
			ID:  r.ID,
			Seq: r.Seq,
			Film: film.Film{
				Id:        int(r.FilmID),
				Title:     r.FilmTitle,
				TitlePtBR: database.StringValue(r.FilmTitlePtBr),
				Year:      int(r.FilmYear),
			},
			ReelFrames:   reelFrames,
			Alternatives: alts,
		}
	}
	g := Game{ID: gameRow.ID, ValidAt: gameRow.ValidAt.Time, Reels: reels}
	return g, nil
}

func (r *repository) InsertReels(ctx context.Context, gameId int32, reels []Reel) ([]int32, error) {
	if len(reels) == 0 {
		return nil, nil
	}

	params := make([]dbgen.InsertReelsParams, len(reels))
	for i, reel := range reels {
		params[i] = dbgen.InsertReelsParams{
			GameID: gameId,
			FilmID: int32(reel.Film.Id),
			Seq:    reel.Seq,
		}
	}

	res := r.queries(ctx).InsertReels(ctx, params)
	defer func() { _ = res.Close() }()

	ids := make([]int32, len(reels))
	var batchErr error
	res.QueryRow(func(i int, id int32, err error) {
		if err != nil {
			if batchErr == nil {
				batchErr = database.ParseDBError(
					fmt.Sprintf(
						"inserting reel (game_id: %d, film_id: %d, seq: %d)",
						gameId, params[i].FilmID, params[i].Seq,
					),
					err,
				)
			}
			return
		}
		ids[i] = id
	})
	if batchErr != nil {
		return nil, batchErr
	}
	return ids, nil
}

func (r *repository) InsertReelAlternatives(ctx context.Context, reelId int32, alts []Alternative) ([]int32, error) {
	if len(alts) == 0 {
		return nil, nil
	}

	params := make([]dbgen.InsertReelAlternativesParams, len(alts))
	for i, a := range alts {
		params[i] = dbgen.InsertReelAlternativesParams{
			ReelID: reelId,
			FilmID: int32(a.Film.Id),
			Seq:    a.Seq,
		}
	}

	res := r.queries(ctx).InsertReelAlternatives(ctx, params)
	defer func() { _ = res.Close() }()

	ids := make([]int32, len(alts))
	var batchErr error
	res.QueryRow(func(i int, id int32, err error) {
		if err != nil {
			if batchErr == nil {
				batchErr = database.ParseDBError(
					fmt.Sprintf(
						"inserting reel alternative (reel_id: %d, film_id: %d, seq: %d)",
						reelId, params[i].FilmID, params[i].Seq,
					),
					err,
				)
			}
			return
		}
		ids[i] = id
	})
	if batchErr != nil {
		return nil, batchErr
	}
	return ids, nil
}

func (r *repository) InsertFrames(ctx context.Context, frames []Frame) ([]int32, error) {
	if len(frames) == 0 {
		return nil, nil
	}

	params := make([]dbgen.InsertFramesParams, len(frames))
	for i, f := range frames {
		params[i] = dbgen.InsertFramesParams{
			FilmID:    f.FilmID,
			ImagePath: f.ImagePath,
		}
	}

	res := r.queries(ctx).InsertFrames(ctx, params)
	defer func() { _ = res.Close() }()

	ids := make([]int32, len(frames))
	var batchErr error
	res.QueryRow(func(i int, id int32, err error) {
		if err != nil {
			if batchErr == nil {
				batchErr = database.ParseDBError(
					fmt.Sprintf(
						"inserting frame (film_id: %d, image_path: %s)",
						frames[i].FilmID, frames[i].ImagePath,
					),
					err,
				)
			}
			return
		}
		ids[i] = id
	})
	if batchErr != nil {
		return nil, batchErr
	}
	return ids, nil
}

func (r *repository) InsertReelFrames(ctx context.Context, reelId int32, reelFrames []ReelFrame) ([]int32, error) {
	if len(reelFrames) == 0 {
		return nil, nil
	}

	params := make([]dbgen.InsertReelFramesParams, len(reelFrames))
	for i, rf := range reelFrames {
		params[i] = dbgen.InsertReelFramesParams{
			ReelID:     reelId,
			FrameID:    rf.Frame.ID,
			Difficulty: rf.Difficulty,
			Seq:        rf.Seq,
		}
	}

	res := r.queries(ctx).InsertReelFrames(ctx, params)
	defer func() { _ = res.Close() }()

	ids := make([]int32, len(reelFrames))
	var batchErr error

	res.QueryRow(func(i int, id int32, err error) {
		if err != nil {
			if batchErr == nil {
				rf := reelFrames[i]
				batchErr = database.ParseDBError(
					fmt.Sprintf(
						"inserting reel frame (reel_id: %d, frame_id: %d, difficulty: %d, seq: %d)",
						reelId, rf.Frame.ID, rf.Difficulty, rf.Seq,
					),
					err,
				)
			}
			return
		}
		ids[i] = id
	})
	if batchErr != nil {
		return nil, batchErr
	}
	return ids, nil
}

func (r *repository) GetFramesForGame(ctx context.Context, filmID int32) ([]Frame, error) {
	rows, err := r.queries(ctx).GetFramesForGame(ctx, filmID)
	if err != nil {
		return nil, database.ParseDBError(fmt.Sprintf("getting frames for film (id: %d)", filmID), err)
	}
	frames := make([]Frame, len(rows))
	for i, row := range rows {
		var co int16
		if row.CuratedOrder != nil {
			co = *row.CuratedOrder
		}
		frames[i] = Frame{
			ID:           row.ID,
			FilmID:       filmID,
			ImagePath:    row.ImagePath,
			CuratedOrder: co,
			Approved:     true,
		}
	}
	return frames, nil
}

func (r *repository) ResetFilmFrames(ctx context.Context, filmID int32) error {
	if err := r.queries(ctx).ResetFilmFrames(ctx, filmID); err != nil {
		return database.ParseDBError(fmt.Sprintf("resetting frames for film (id: %d)", filmID), err)
	}
	return nil
}

func (r *repository) ApproveFrames(ctx context.Context, filmID int32, orders map[int32]int16) (int64, error) {
	frameIDs := make([]int32, 0, len(orders))
	curatedOrders := make([]int16, 0, len(orders))
	for frameID, order := range orders {
		frameIDs = append(frameIDs, frameID)
		curatedOrders = append(curatedOrders, order)
	}
	rows, err := r.queries(ctx).ApproveFrames(ctx, dbgen.ApproveFramesParams{
		FilmID:        filmID,
		FrameIds:      frameIDs,
		CuratedOrders: curatedOrders,
	})
	if err != nil {
		return 0, database.ParseDBError(fmt.Sprintf("approving frames (film_id: %d)", filmID), err)
	}
	return rows, nil
}

func (r *repository) InsertFilmFrames(ctx context.Context, filmID int32, imagePaths []string) error {
	err := r.queries(ctx).InsertFilmFrames(ctx, dbgen.InsertFilmFramesParams{FilmID: filmID, ImagePaths: imagePaths})
	if err != nil {
		return database.ParseDBError(fmt.Sprintf("inserting frames for film (id: %d)", filmID), err)
	}
	return nil
}

func (r *repository) ListFilmFrames(ctx context.Context, filmID int32) ([]CuratedFrame, error) {
	rows, err := r.queries(ctx).ListFilmFrames(ctx, filmID)
	if err != nil {
		return nil, database.ParseDBError(fmt.Sprintf("listing frames for film (id: %d)", filmID), err)
	}
	frames := make([]CuratedFrame, len(rows))
	for i, row := range rows {
		frames[i] = CuratedFrame{ID: row.ID, Path: row.ImagePath, Order: int(row.CuratedOrder), Approved: row.Approved}
	}
	return frames, nil
}

func (r *repository) AdoptGuestPlays(ctx context.Context, userKey string, userID uuid.UUID, guestKey string) error {
	err := r.queries(ctx).AdoptGuestPlays(ctx, dbgen.AdoptGuestPlaysParams{
		UserKey:  userKey,
		UserID:   userID,
		GuestKey: guestKey,
	})
	if err != nil {
		return database.ParseDBError("adopting guest plays", err)
	}
	return nil
}

func (r *repository) DeleteGuestPlays(ctx context.Context, guestKey string) error {
	if err := r.queries(ctx).DeleteGuestPlays(ctx, guestKey); err != nil {
		return database.ParseDBError("deleting guest plays", err)
	}
	return nil
}

func (r *repository) EnsurePlay(ctx context.Context, gameID int32, playerKey string, userID *uuid.UUID) error {
	err := r.queries(ctx).EnsurePlay(ctx, dbgen.EnsurePlayParams{GameID: gameID, PlayerKey: playerKey, UserID: userID})
	if err != nil {
		return database.ParseDBError(fmt.Sprintf("creating play (game_id: %d)", gameID), err)
	}
	return nil
}

func (r *repository) GetPlayForUpdate(ctx context.Context, gameID int32, playerKey string) (Play, error) {
	row, err := r.queries(ctx).GetPlayForUpdate(ctx, dbgen.GetPlayForUpdateParams{GameID: gameID, PlayerKey: playerKey})
	if err != nil {
		return Play{}, database.ParseDBError(fmt.Sprintf("locking play (game_id: %d)", gameID), err)
	}
	p := Play{ID: row.ID, Score: int(row.Score), Finished: row.Finished}
	if err = json.Unmarshal(row.Progress, &p.Progress); err != nil {
		return Play{}, fmt.Errorf("decoding play progress (id: %s): %w", row.ID, err)
	}
	return p, nil
}

func (r *repository) UpdatePlay(ctx context.Context, p Play) error {
	progress, err := json.Marshal(p.Progress)
	if err != nil {
		return fmt.Errorf("encoding play progress (id: %s): %w", p.ID, err)
	}
	err = r.queries(ctx).UpdatePlay(ctx, dbgen.UpdatePlayParams{
		ID:       p.ID,
		Progress: progress,
		Score:    int32(p.Score),
		Finished: p.Finished,
	})
	if err != nil {
		return database.ParseDBError(fmt.Sprintf("updating play (id: %s)", p.ID), err)
	}
	return nil
}

func (r *repository) LockGameDay(ctx context.Context, day time.Time) error {
	if err := r.queries(ctx).LockGameDay(ctx, gameDay(day).Unix()/86400); err != nil {
		return database.ParseDBError(fmt.Sprintf("locking game day (%s)", day.Format(time.DateOnly)), err)
	}
	return nil
}

func (r *repository) CountCuratedFrames(ctx context.Context, g Game) (int, error) {
	var params dbgen.CountCuratedFramesParams
	for _, reel := range g.Reels {
		for _, rf := range reel.ReelFrames {
			params.FilmIds = append(params.FilmIds, int32(reel.Film.Id))
			params.ImagePaths = append(params.ImagePaths, rf.Frame.ImagePath)
			params.Ranks = append(params.Ranks, rf.Seq)
		}
	}
	count, err := r.queries(ctx).CountCuratedFrames(ctx, params)
	if err != nil {
		return 0, database.ParseDBError("counting curated frames", err)
	}
	return int(count), nil
}

type historyEntry struct {
	Day        time.Time
	Score      int
	Finished   bool
	Started    bool
	Outcomes   []Outcome
	FinishedAt *time.Time
	Answers    []film.Film
}

func (r *repository) ListUserHistory(ctx context.Context, userID uuid.UUID, until time.Time) ([]historyEntry, error) {
	rows, err := r.queries(ctx).ListUserHistory(ctx, dbgen.ListUserHistoryParams{
		UserID:   userID,
		UntilDay: pgtype.Date{Time: until, Valid: true},
	})
	if err != nil {
		return nil, database.ParseDBError(fmt.Sprintf("listing history (user_id: %s)", userID), err)
	}
	entries := make([]historyEntry, len(rows))
	for i, row := range rows {
		var progress PlayProgress
		if err = json.Unmarshal(row.Progress, &progress); err != nil {
			return nil, fmt.Errorf("decoding play progress (%s): %w", row.ValidAt.Time.Format(time.DateOnly), err)
		}
		entries[i] = historyEntry{
			Day:        row.ValidAt.Time,
			Score:      int(row.Score),
			Finished:   row.Finished,
			Started:    row.Started,
			Outcomes:   progress.Outcomes,
			FinishedAt: row.FinishedAt,
		}
		for j, title := range row.Titles {
			answer := film.Film{Title: title}
			if j < len(row.TitlesPtBr) {
				answer.TitlePtBR = row.TitlesPtBr[j]
			}
			entries[i].Answers = append(entries[i].Answers, answer)
		}
	}
	return entries, nil
}

type leaderboardEntry struct {
	UserID string
	Score  int
	Games  int
}

func (r *repository) ListLeaderboard(ctx context.Context, day time.Time, overall bool) ([]leaderboardEntry, error) {
	rows, err := r.queries(ctx).ListLeaderboard(ctx, dbgen.ListLeaderboardParams{
		Overall: overall,
		Day:     pgtype.Date{Time: day, Valid: true},
	})
	if err != nil {
		return nil, database.ParseDBError("listing leaderboard", err)
	}
	entries := make([]leaderboardEntry, len(rows))
	for i, row := range rows {
		entries[i] = leaderboardEntry{UserID: row.UserID, Score: int(row.Score), Games: int(row.Games)}
	}
	return entries, nil
}

func (r *repository) ListFilmsWithFrames(ctx context.Context) ([]CuratedFilm, error) {
	rows, err := r.queries(ctx).ListFilmsWithFrames(ctx)
	if err != nil {
		return nil, database.ParseDBError("listing films with frames", err)
	}
	films := make([]CuratedFilm, len(rows))
	for i, row := range rows {
		films[i] = CuratedFilm{
			ID:       row.ID,
			Title:    row.Title,
			Year:     int(row.ReleaseYear),
			Imported: int(row.Imported),
			Approved: int(row.Approved),
			Ranks:    int(row.Ranks),
		}
	}
	return films, nil
}

func (r *repository) SearchFilmsForCuration(ctx context.Context, search string, maxResults int) ([]CuratedFilm, error) {
	rows, err := r.queries(ctx).SearchFilmsForCuration(ctx, dbgen.SearchFilmsForCurationParams{
		Search:     search,
		MaxResults: int32(maxResults),
	})
	if err != nil {
		return nil, database.ParseDBError("searching films for curation", err)
	}
	films := make([]CuratedFilm, len(rows))
	for i, row := range rows {
		films[i] = CuratedFilm{
			ID:       row.ID,
			Title:    row.Title,
			Year:     int(row.ReleaseYear),
			Imported: int(row.Imported),
			Approved: int(row.Approved),
			Ranks:    int(row.Ranks),
		}
	}
	return films, nil
}

type scheduledGame struct {
	Day    time.Time
	Titles []string
}

func (r *repository) ListScheduledGames(ctx context.Context, from, to time.Time) ([]scheduledGame, error) {
	rows, err := r.queries(ctx).ListScheduledGames(ctx, dbgen.ListScheduledGamesParams{
		FromDay: pgtype.Date{Time: from, Valid: true},
		ToDay:   pgtype.Date{Time: to, Valid: true},
	})
	if err != nil {
		return nil, database.ParseDBError("listing scheduled games", err)
	}
	games := make([]scheduledGame, len(rows))
	for i, row := range rows {
		games[i] = scheduledGame{Day: row.ValidAt.Time, Titles: row.Titles}
	}
	return games, nil
}
