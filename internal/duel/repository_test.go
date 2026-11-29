package duel_test

import (
	"context"
	"errors"
	"filmmash/internal/database"
	"filmmash/internal/duel"
	"filmmash/internal/film"
	"filmmash/internal/testdb"
	"log"
	"os"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testRatingWindow int32 = 200

const testPopularityWeight float64 = 1.0

const testRecentOpponentWindow int32 = 20

func seedFilms(t *testing.T, ctx context.Context) (film.Film, film.Film) {
	t.Helper()
	filmRepo := film.NewRepository(testPool)
	var testDirector = film.Director{Id: 543, Name: "Testing director"}
	a := film.Film{Id: 2001, Title: "Alpha", Year: 2000, Director: testDirector, ImagePath: "a.jpg"}
	b := film.Film{Id: 2002, Title: "Beta", Year: 2001, Director: testDirector, ImagePath: "b.jpg"}
	for _, f := range []*film.Film{&a, &b} {
		if err := filmRepo.InsertFilm(ctx, f); err != nil {
			t.Fatalf("seeding film %d: %v", f.Id, err)
		}
	}
	return a, b
}

func IsValidUUID(t *testing.T, u string) bool {
	t.Helper()
	parsed, err := uuid.Parse(u)
	if err != nil {
		return false
	}
	if parsed.Version() != 7 || parsed.Variant() != uuid.RFC4122 {
		return false
	}
	return true
}

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, cleanup, err := testdb.New(ctx)
	if err != nil {
		log.Fatalf("test db setup: %v", err)
	}
	testPool = pool
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func TestRepository(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := duel.NewRepository(testPool)

	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	txCtx := database.InjectTx(ctx, tx)
	a, b := seedFilms(t, txCtx)

	testDuel := duel.Duel{FilmA: &a, FilmB: &b}

	t.Run("Insert", func(t *testing.T) {
		d := testDuel
		err := repo.Insert(txCtx, &d)
		if err != nil {
			t.Fatalf("inserting duel: %v", err)
		}

		if !IsValidUUID(t, d.Id.String()) {
			t.Fatalf("got %v, want VERSION_7", d.Id.Version())
		}

		got, err := repo.GetById(txCtx, d.Id)
		if err != nil {
			t.Fatalf("GetById: %v", err)
		}
		want := d
		if !reflect.DeepEqual(got, want) {
			t.Errorf("insert duel got %+v (films %+v / %+v), want %+v (films %+v / %+v)",
				got, got.FilmA, got.FilmB, want, want.FilmA, want.FilmB)
		}
	})

	t.Run("Insert duel with equal films should fail", func(t *testing.T) {
		ntx, err := tx.Begin(ctx)
		if err != nil {
			t.Fatalf("begin savepoint: %v", err)
		}
		defer func() {
			_ = ntx.Rollback(ctx)
		}()

		nctx := database.InjectTx(ctx, ntx)

		d := duel.Duel{
			FilmA: testDuel.FilmA,
			FilmB: testDuel.FilmA,
		}

		err = repo.Insert(nctx, &d)
		if err == nil {
			t.Fatalf("got no errors, wanted ErrInvalidDuel")
		}
		if !errors.Is(err, duel.ErrInvalidDuel) {
			t.Fatalf("got %v, want ErrInvalidDuel", err)
		}
	})

	t.Run("Insert with invalid film should fail", func(t *testing.T) {
		ntx, err := tx.Begin(ctx)
		if err != nil {
			t.Fatalf("begin savepoint: '%v'", err)
		}
		defer func() {
			_ = ntx.Rollback(ctx)
		}()
		nctx := database.InjectTx(ctx, ntx)

		d := testDuel
		d.FilmA = &film.Film{}
		err = repo.Insert(nctx, &d)
		if err == nil {
			t.Fatalf("got no errors, want ErrInvalidDuel")
		}
		if !errors.Is(err, duel.ErrInvalidDuel) {
			t.Fatalf("got '%v', want ErrInvalidDuel", err)
		}
	})

	t.Run("GetById unknown id should fail", func(t *testing.T) {
		_, err := repo.GetById(txCtx, uuid.New())
		if err == nil {
			t.Fatal("got no error, want ErrNotEnoughFilms")
		}
		if !errors.Is(err, duel.ErrNotEnoughFilms) {
			t.Fatalf("got %v, want ErrNotEnoughFilms", err)
		}
	})

	t.Run("GetDuelRatingsForUpdate", func(t *testing.T) {
		ntx, err := tx.Begin(ctx)
		if err != nil {
			t.Fatalf("begin savepoint: %v", err)
		}
		defer func() {
			_ = ntx.Rollback(ctx)
		}()
		nctx := database.InjectTx(ctx, ntx)

		d := duel.Duel{FilmA: &a, FilmB: &b}
		if err := repo.Insert(nctx, &d); err != nil {
			t.Fatalf("inserting duel: %v", err)
		}

		ratings, err := repo.GetDuelRatingsForUpdate(nctx, d.Id)
		if err != nil {
			t.Fatalf("GetDuelRatingsForUpdate: %v", err)
		}

		want := [2]film.FilmRating{
			{Id: a.Id, Rating: a.Rating},
			{Id: b.Id, Rating: b.Rating},
		}
		if ratings != want {
			t.Errorf("GetDuelRatingsForUpdate = %+v, want %+v", ratings, want)
		}
	})

	t.Run("GetDuelRatingsForUpdate unknown id should fail", func(t *testing.T) {
		_, err := repo.GetDuelRatingsForUpdate(txCtx, uuid.New())
		if err == nil {
			t.Fatal("got no error, want ErrNotEnoughFilms")
		}
		if !errors.Is(err, duel.ErrNotEnoughFilms) {
			t.Fatalf("got %v, want ErrNotEnoughFilms", err)
		}
	})

	t.Run("SelectRandomFilms", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()
		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 610, Name: "Random director"}
		x := film.Film{Id: 3301, Title: "X", Year: 2000, Director: dir, ImagePath: "x.jpg"}
		y := film.Film{Id: 3302, Title: "Y", Year: 2001, Director: dir, ImagePath: "y.jpg"}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&x, &y} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		films, err := repo.SelectRandomFilms(ictx, testRecentOpponentWindow)
		if err != nil {
			t.Fatalf("SelectRandomFilms: %v", err)
		}
		valid := map[int]bool{x.Id: true, y.Id: true}
		if !valid[films[0].Id] || !valid[films[1].Id] {
			t.Errorf("SelectRandomFilms = %d/%d, want a subset of %d/%d",
				films[0].Id, films[1].Id, x.Id, y.Id)
		}
		if films[0].Id == films[1].Id {
			t.Errorf("SelectRandomFilms returned the same film twice: %d", films[0].Id)
		}
	})

	t.Run("SelectRandomFilms excludes a pair faced within the recent window", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()
		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 612, Name: "Random-exclude director"}
		x := film.Film{Id: 3501, Title: "X", Year: 2000, Director: dir, ImagePath: "x.jpg"}
		y := film.Film{Id: 3502, Title: "Y", Year: 2001, Director: dir, ImagePath: "y.jpg"}
		z := film.Film{Id: 3503, Title: "Z", Year: 2002, Director: dir, ImagePath: "z.jpg"}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&x, &y, &z} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		d := duel.Duel{FilmA: &x, FilmB: &y}
		if err := repo.Insert(ictx, &d); err != nil {
			t.Fatalf("seeding duel: %v", err)
		}

		for range 15 {
			films, err := repo.SelectRandomFilms(ictx, 20)
			if err != nil {
				t.Fatalf("SelectRandomFilms: %v", err)
			}
			pair := map[int]bool{films[0].Id: true, films[1].Id: true}
			if pair[x.Id] && pair[y.Id] {
				t.Fatalf("SelectRandomFilms repeated the recently faced pair %d/%d", x.Id, y.Id)
			}
		}
	})

	t.Run("ComposeDuel", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()
		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 611, Name: "Compose director"}
		x := film.Film{Id: 3401, Title: "X", Year: 2000, Director: dir, ImagePath: "x.jpg"}
		y := film.Film{Id: 3402, Title: "Y", Year: 2001, Director: dir, ImagePath: "y.jpg"}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&x, &y} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		d, err := repo.ComposeDuel(ictx, x.Id, testPopularityWeight, testRatingWindow, testRecentOpponentWindow)
		if err != nil {
			t.Fatalf("ComposeDuel: %v", err)
		}
		if !IsValidUUID(t, d.Id.String()) {
			t.Fatalf("got %v, want VERSION_7", d.Id.Version())
		}
		if d.FilmA.Id != x.Id {
			t.Errorf("ComposeDuel FilmA = %d, want %d", d.FilmA.Id, x.Id)
		}
		if d.FilmB.Id != y.Id {
			t.Errorf("ComposeDuel FilmB = %d, want %d", d.FilmB.Id, y.Id)
		}
	})

	t.Run("ComposeDuel excludes an opponent faced within the recent window", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()
		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 613, Name: "Compose-exclude director"}
		winner := film.Film{Id: 3601, Title: "Winner", Year: 2010, Director: dir, ImagePath: "w.jpg", Rating: 1400}
		faced := film.Film{Id: 3602, Title: "Faced", Year: 2011, Director: dir, ImagePath: "f.jpg", Rating: 1400}
		fresh := film.Film{Id: 3603, Title: "Fresh", Year: 2012, Director: dir, ImagePath: "r.jpg", Rating: 1400}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&winner, &faced, &fresh} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		d := duel.Duel{FilmA: &winner, FilmB: &faced}
		if err := repo.Insert(ictx, &d); err != nil {
			t.Fatalf("seeding duel: %v", err)
		}

		got, err := repo.ComposeDuel(ictx, winner.Id, testPopularityWeight, testRatingWindow, 20)
		if err != nil {
			t.Fatalf("ComposeDuel: %v", err)
		}
		if got.FilmB.Id != fresh.Id {
			t.Fatalf("ComposeDuel picked opponent %d, want the not-yet-faced film %d", got.FilmB.Id, fresh.Id)
		}
	})

	t.Run("ComposeDuel picks opponents within the rating window", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()

		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 601, Name: "Window director"}
		winner := film.Film{Id: 3101, Title: "Winner", Year: 2010, Director: dir, ImagePath: "w.jpg", Rating: 1400}
		near := film.Film{
			Id: 3102, Title: "Near", Year: 2011, Director: dir, ImagePath: "n.jpg",
			Rating: 1400 + float64(testRatingWindow) - 50,
		}
		far := film.Film{Id: 3103, Title: "Far", Year: 2012, Director: dir, ImagePath: "f.jpg",
			Rating: 1400 + float64(testRatingWindow) + 5000,
		}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&winner, &near, &far} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		for range 15 {
			// recentOpponentWindow is 0 here so repeat picks of the only in-window
			// film don't get excluded; that exclusion is covered by its own test.
			d, err := repo.ComposeDuel(ictx, winner.Id, testPopularityWeight, testRatingWindow, 0)
			if err != nil {
				t.Fatalf("ComposeDuel: %v", err)
			}
			if d.FilmB.Id != near.Id {
				t.Fatalf("ComposeDuel picked film %d (rating %v), want only %d within window %d",
					d.FilmB.Id, d.FilmB.Rating, near.Id, testRatingWindow)
			}
		}
	})

	t.Run("ComposeDuel falls back to closest films when none is within the window", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()

		ictx := database.InjectTx(ctx, itx)

		dir := film.Director{Id: 602, Name: "Outlier director"}
		outlier := film.Film{Id: 3201, Title: "Outlier", Year: 2010, Director: dir, ImagePath: "o.jpg", Rating: 9000}
		other := film.Film{Id: 3202, Title: "Other", Year: 2011, Director: dir, ImagePath: "t.jpg", Rating: 1400}
		filmRepo := film.NewRepository(testPool)
		for _, f := range []*film.Film{&outlier, &other} {
			if err := filmRepo.InsertFilm(ictx, f); err != nil {
				t.Fatalf("seeding film %d: %v", f.Id, err)
			}
		}

		d, err := repo.ComposeDuel(ictx, outlier.Id, testPopularityWeight, testRatingWindow, testRecentOpponentWindow)
		if err != nil {
			t.Fatalf("ComposeDuel must still find an opponent for an outlier film: %v", err)
		}
		if d.FilmB.Id != other.Id {
			t.Fatalf("ComposeDuel FilmB = %d, want fallback opponent %d", d.FilmB.Id, other.Id)
		}
	})

	t.Run("ComposeDuel with no opponent should fail", func(t *testing.T) {
		itx, err := testPool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() {
			_ = itx.Rollback(ctx)
		}()

		ictx := database.InjectTx(ctx, itx)

		lone := film.Film{
			Id:        3001,
			Title:     "Lonely",
			Year:      2010,
			Director:  film.Director{Id: 600, Name: "Solo director"},
			ImagePath: "lone.jpg",
		}
		if err := film.NewRepository(testPool).InsertFilm(ictx, &lone); err != nil {
			t.Fatalf("seeding lone film: %v", err)
		}

		_, err = repo.ComposeDuel(ictx, lone.Id, testPopularityWeight, testRatingWindow, testRecentOpponentWindow)
		if err == nil {
			t.Fatal("got no error, want ErrNotEnoughFilms")
		}
		if !errors.Is(err, duel.ErrNotEnoughFilms) {
			t.Fatalf("got %v, want ErrNotEnoughFilms", err)
		}
	})

	t.Run("CountPending", func(t *testing.T) {
		ntx, err := tx.Begin(ctx)
		if err != nil {
			t.Fatalf("begin savepoint: %v", err)
		}
		defer func() {
			_ = ntx.Rollback(ctx)
		}()
		nctx := database.InjectTx(ctx, ntx)

		before, err := repo.CountPending(nctx)
		if err != nil {
			t.Fatalf("CountPending: %v", err)
		}

		d1 := duel.Duel{FilmA: &a, FilmB: &b}
		d2 := duel.Duel{FilmA: &a, FilmB: &b}
		for _, d := range []*duel.Duel{&d1, &d2} {
			if err := repo.Insert(nctx, d); err != nil {
				t.Fatalf("inserting duel: %v", err)
			}
		}

		after, err := repo.CountPending(nctx)
		if err != nil {
			t.Fatalf("CountPending: %v", err)
		}
		if after != before+2 {
			t.Fatalf("CountPending after inserts = %d, want %d", after, before+2)
		}

		seedVote(t, ntx, d1.Id, a.Id, b.Id)
		voted, err := repo.CountPending(nctx)
		if err != nil {
			t.Fatalf("CountPending: %v", err)
		}
		if voted != before+1 {
			t.Fatalf("CountPending after vote = %d, want %d", voted, before+1)
		}
	})
}

func seedVote(t *testing.T, q pgx.Tx, duelId uuid.UUID, winnerId, loserId int) {
	t.Helper()
	_, err := q.Exec(context.Background(),
		`INSERT INTO votes (duel_id, winner_id, loser_id, winner_rating_after, loser_rating_after)
		 VALUES ($1, $2, $3, $4, $5)`,
		duelId, winnerId, loserId, 1410.0, 1390.0,
	)
	if err != nil {
		t.Fatalf("seeding vote: %v", err)
	}
}
