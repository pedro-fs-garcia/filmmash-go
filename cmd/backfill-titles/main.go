package main

import (
	"context"
	"filmmash/internal/config"
	"filmmash/internal/database"
	"filmmash/internal/database/dbgen"
	"filmmash/internal/tmdb"
	"flag"
	"log"
	"net/url"
	"os"
	"os/signal"
	"time"
)

func main() {
	delay := flag.Duration("delay", 100*time.Millisecond, "minimum interval between TMDB calls")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	cfg := config.Load()
	dsn := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.PostgresUser, cfg.PostgresPassword),
		Host:   cfg.PostgresHost + ":" + cfg.PostgresPort,
		Path:   cfg.PgDbName,
	}
	q := dsn.Query()
	q.Set("sslmode", cfg.PostgresSSLMode)
	dsn.RawQuery = q.Encode()
	pool, err := database.Pool(ctx, dsn.String())
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	queries := dbgen.New(pool)
	ids, err := queries.FilmsMissingTitlePtBR(ctx)
	if err != nil {
		log.Fatal(err)
	}
	client := tmdb.NewClient("https://api.themoviedb.org/3", cfg.TmdbApitoken)
	var batch dbgen.UpdateFilmTitlesPtBRParams
	failures := 0
	for _, id := range ids {
		m, err := client.GetFilm(id)
		if err != nil {
			log.Printf("film %d: %v", id, err)
			failures++
		} else if m.TitlePtBR == "" {
			log.Printf("film %d has no pt-BR title", id)
		} else {
			batch.Ids = append(batch.Ids, id)
			batch.TitlesPtBr = append(batch.TitlesPtBr, m.TitlePtBR)
		}
		select {
		case <-ctx.Done():
			log.Fatal("interrupted; nothing was written")
		case <-time.After(*delay):
		}
	}
	if len(batch.Ids) > 0 {
		updated, err := queries.UpdateFilmTitlesPtBR(ctx, batch)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("stored %d pt-BR titles", updated)
	}
	if failures > 0 {
		log.Fatalf("%d films failed; rerun to retry", failures)
	}
}
