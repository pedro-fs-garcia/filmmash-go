package freezeframe_test

import (
	"context"
	"crypto/sha256"
	"filmmash/internal/database"
	"filmmash/internal/film"
	"filmmash/internal/freezeframe"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newIsolationService() *freezeframe.Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := freezeframe.NewRepository(testPool)
	return freezeframe.NewService(logger, repo, database.NewTxManager(testPool), nil, nil)
}

// seedIsolationGame uses its own film IDs and date so it never collides with other fixtures.
func seedIsolationGame(
	t *testing.T, ctx context.Context, service *freezeframe.Service, firstFilm int, day time.Time,
) freezeframe.Game {
	t.Helper()
	g := freezeframe.Game{ValidAt: day}
	var films []film.Film
	for r := range freezeframe.ReelsPerGame {
		answer := film.Film{Id: firstFilm + r*10, Title: fmt.Sprintf("Isolation film %d", firstFilm+r*10)}
		reel := freezeframe.Reel{Seq: int16(r + 1), Film: answer}
		for f := 1; f <= freezeframe.FramesPerReel; f++ {
			reel.ReelFrames = append(reel.ReelFrames, freezeframe.ReelFrame{
				Seq:        int16(f),
				Difficulty: int16(2 * f),
				Frame: freezeframe.Frame{
					FilmID:    int32(answer.Id),
					ImagePath: fmt.Sprintf("/isolation%d_%d.jpg", answer.Id, f),
				},
			})
		}
		for o := range freezeframe.OptionsPerReel {
			option := film.Film{Id: answer.Id + o, Title: fmt.Sprintf("Isolation film %d", answer.Id+o)}
			if o%2 == 0 {
				option.TitlePtBR = fmt.Sprintf("Filme de isolamento %d", option.Id)
			}
			reel.Alternatives = append(reel.Alternatives, freezeframe.Alternative{Seq: int16(o + 1), Film: option})
			films = append(films, option)
		}
		g.Reels = append(g.Reels, reel)
	}
	seedFilms(t, ctx, films)
	if err := service.SeedGame(ctx, &g); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), `DELETE FROM freeze_frame_plays WHERE game_id = $1`, g.ID)
		cleanupSeededGame(t, context.Background(), g.ID, films)
	})
	return g
}

func newUser(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	sub := "isolation-" + uuid.NewString()
	err := testPool.QueryRow(ctx, `INSERT INTO users (idp_sub) VALUES ($1) RETURNING id`, sub).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), `DELETE FROM freeze_frame_plays WHERE user_id = $1`, id)
		_, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func option(reel freezeframe.Reel, correct bool) int32 {
	for _, a := range reel.Alternatives {
		if (a.Film.Id == reel.Film.Id) == correct {
			return a.ID
		}
	}
	return 0
}

func playerKey(
	t *testing.T, ctx context.Context, service *freezeframe.Service, device uuid.UUID, user *uuid.UUID,
) string {
	t.Helper()
	key, err := service.ResolvePlayer(ctx, device, user)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func historyDay(
	t *testing.T, ctx context.Context, service *freezeframe.Service, user uuid.UUID, day time.Time,
) freezeframe.ArchiveDay {
	t.Helper()
	days, _, err := service.GetUserHistory(ctx, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range days {
		if d.Date == day.Format(time.DateOnly) {
			return d
		}
	}
	t.Fatalf("history has no entry for %s", day.Format(time.DateOnly))
	return freezeframe.ArchiveDay{}
}

func TestPlaysAreIsolatedPerPlayer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	g := seedIsolationGame(t, ctx, service, 970000, time.Date(1999, 12, 1, 0, 0, 0, 0, time.UTC))
	reel := g.Reels[0]

	alice := playerKey(t, ctx, service, uuid.New(), nil)
	bob := playerKey(t, ctx, service, uuid.New(), nil)

	if _, err := service.SubmitTake(ctx, g, alice, nil, reel.ID, option(reel, false), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SubmitTake(ctx, g, bob, nil, reel.ID, option(reel, true), 1); err != nil {
		t.Fatal(err)
	}

	a, err := service.GetPlay(ctx, g, alice, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Progress.Guesses) != 1 || a.Score != 0 || a.Progress.Pending {
		t.Fatalf("alice's play changed by bob's take: %+v", a)
	}
	b, err := service.GetPlay(ctx, g, bob, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Score != freezeframe.MaxReelPoints || !b.Progress.Pending {
		t.Fatalf("bob's play changed by alice's take: %+v", b)
	}
}

func TestUserHistoryShowsOnlyTheirOwnPlays(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	day := time.Date(1999, 12, 2, 0, 0, 0, 0, time.UTC)
	g := seedIsolationGame(t, ctx, service, 970100, day)
	reel := g.Reels[0]

	alice, bob, carol := newUser(t, ctx), newUser(t, ctx), newUser(t, ctx)
	aliceKey := playerKey(t, ctx, service, uuid.New(), &alice)
	bobKey := playerKey(t, ctx, service, uuid.New(), &bob)
	if _, err := service.SubmitTake(ctx, g, aliceKey, &alice, reel.ID, option(reel, true), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetPlay(ctx, g, bobKey, &bob); err != nil {
		t.Fatal(err)
	}

	if d := historyDay(t, ctx, service, alice, day); !d.Started || d.Score != freezeframe.MaxReelPoints {
		t.Fatalf("alice's history = %+v, want her own %d points", d, freezeframe.MaxReelPoints)
	}
	if d := historyDay(t, ctx, service, bob, day); !d.Started || d.Score != 0 || len(d.Outcomes) != 0 {
		t.Fatalf("bob's history shows someone else's play: %+v", d)
	}
	if d := historyDay(t, ctx, service, carol, day); d.Started || d.Score != 0 {
		t.Fatalf("carol's history shows someone else's play: %+v", d)
	}
}

func TestGuestPlaysAreAdoptedOnlyFromTheSameDevice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	day := time.Date(1999, 12, 3, 0, 0, 0, 0, time.UTC)
	g := seedIsolationGame(t, ctx, service, 970200, day)
	reel := g.Reels[0]

	aliceDevice, bobDevice := uuid.New(), uuid.New()
	guest := playerKey(t, ctx, service, aliceDevice, nil)
	if _, err := service.SubmitTake(ctx, g, guest, nil, reel.ID, option(reel, true), 1); err != nil {
		t.Fatal(err)
	}

	alice, bob := newUser(t, ctx), newUser(t, ctx)
	playerKey(t, ctx, service, aliceDevice, &alice)
	playerKey(t, ctx, service, bobDevice, &bob)

	if d := historyDay(t, ctx, service, alice, day); d.Score != freezeframe.MaxReelPoints {
		t.Fatalf("alice did not adopt her device's guest play: %+v", d)
	}
	if d := historyDay(t, ctx, service, bob, day); d.Started {
		t.Fatalf("bob adopted a guest play from another device: %+v", d)
	}
}

func TestGuestPlaysOnASharedDeviceGoToOnlyOneAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	day := time.Date(1999, 12, 5, 0, 0, 0, 0, time.UTC)
	g := seedIsolationGame(t, ctx, service, 970400, day)
	reel := g.Reels[0]

	sharedDevice := uuid.New()
	guest := playerKey(t, ctx, service, sharedDevice, nil)
	if _, err := service.SubmitTake(ctx, g, guest, nil, reel.ID, option(reel, true), 1); err != nil {
		t.Fatal(err)
	}

	alice, bob := newUser(t, ctx), newUser(t, ctx)
	playerKey(t, ctx, service, sharedDevice, &alice)
	playerKey(t, ctx, service, sharedDevice, &bob)

	if d := historyDay(t, ctx, service, alice, day); d.Score != freezeframe.MaxReelPoints {
		t.Fatalf("alice did not adopt the guest play made before she signed in: %+v", d)
	}
	if d := historyDay(t, ctx, service, bob, day); d.Started {
		t.Fatalf("bob was credited with the guest play alice already adopted on the shared device: %+v", d)
	}
}

func TestLeaderboardShowsAliasesNotAccountIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	g := seedIsolationGame(t, ctx, service, 970300, time.Date(1999, 12, 4, 0, 0, 0, 0, time.UTC))

	alice := newUser(t, ctx)
	key := playerKey(t, ctx, service, uuid.New(), &alice)
	for i, reel := range g.Reels {
		if _, err := service.SubmitTake(ctx, g, key, &alice, reel.ID, option(reel, true), 1); err != nil {
			t.Fatal(err)
		}
		if i < len(g.Reels)-1 {
			if _, err := service.AdvanceReel(ctx, g, key, &alice); err != nil {
				t.Fatal(err)
			}
		}
	}

	board, err := service.GetLeaderboard(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(alice.String()))
	alias := fmt.Sprintf("%x", digest[:4])
	found := false
	for _, l := range board.Leaders {
		if strings.Contains(l.Alias, alice.String()) {
			t.Fatalf("leaderboard exposes an account id: %q", l.Alias)
		}
		found = found || l.Alias == alias
	}
	if !found {
		t.Fatalf("leaderboard has no entry %q for the finished play", alias)
	}
}

func TestGamesAndHistoryCarryBrazilianTitles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := newIsolationService()
	day := time.Date(1999, 12, 6, 0, 0, 0, 0, time.UTC)
	seeded := seedIsolationGame(t, ctx, service, 970500, day)

	g, err := service.GetGameForDay(ctx, day, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, reel := range g.Reels {
		if want := fmt.Sprintf("Filme de isolamento %d", reel.Film.Id); reel.Film.TitlePtBR != want {
			t.Fatalf("reel %d answer pt-BR title = %q, want %q", reel.Seq, reel.Film.TitlePtBR, want)
		}
		for _, a := range reel.Alternatives {
			want := ""
			if (a.Film.Id-reel.Film.Id)%2 == 0 {
				want = fmt.Sprintf("Filme de isolamento %d", a.Film.Id)
			}
			if a.Film.TitlePtBR != want {
				t.Fatalf("alternative %d pt-BR title = %q, want %q", a.Film.Id, a.Film.TitlePtBR, want)
			}
		}
	}

	alice := newUser(t, ctx)
	key := playerKey(t, ctx, service, uuid.New(), &alice)
	reel := seeded.Reels[0]
	if _, err = service.SubmitTake(ctx, seeded, key, &alice, reel.ID, option(reel, true), 1); err != nil {
		t.Fatal(err)
	}
	d := historyDay(t, ctx, service, alice, day)
	if len(d.Answers) != freezeframe.ReelsPerGame {
		t.Fatalf("history has %d answers, want %d", len(d.Answers), freezeframe.ReelsPerGame)
	}
	first := d.Answers[0]
	if first.Title != "Isolation film 970500" || first.TitlePtBR != "Filme de isolamento 970500" {
		t.Fatalf("history answer for reel 1 = %q / %q", first.Title, first.TitlePtBR)
	}
}
