package main

import (
	"context"
	"filmmash/internal/config"
	"filmmash/internal/database"
	"filmmash/internal/tmdb"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	cfg := config.Load()

	dsn := fmt.Sprintf(
		"postgresql://%s:%s@%s:%s/%s?sslmode=%s",
		cfg.PostgresUser,
		cfg.PostgresPassword,
		cfg.PostgresHost,
		cfg.PostgresPort,
		cfg.PgDbName,
		cfg.PostgresSSLMode,
	)

	pool, err := database.Pool(ctx, dsn)
	if err != nil {
		panic(err)
	}

	client := tmdb.NewClient("https://api.themoviedb.org/3", cfg.TmdbApitoken)
	totalTop := 0
	for page := 1; page <= 1; page++ {
		fmt.Printf("Downloading top rated movies from TMDB, page %d\n", page)
		movies, err := client.GetTopRated(int16(page))
		if err != nil {
			fmt.Println(err)
		}
		r := SaveMovies(ctx, pool, movies)
		fmt.Printf("%d new registers\n", r)
		totalTop += r
	}
	fmt.Printf("%d new top rated registers\n", totalTop)

	totalPopular := 0
	for page := 1; page <= 3; page++ {
		fmt.Printf("Downloading Popular movies from TMDB, page %d\n", page)
		movies, err := client.GetPopulars(int16(page))
		if err != nil {
			fmt.Println(err)
		}
		r := SaveMovies(ctx, pool, movies)
		fmt.Printf("%d new registers\n", r)
		totalPopular += r
	}
	fmt.Printf("%d new popular registers\n", totalPopular)

	fmt.Printf("%d Total new registers", totalTop+totalPopular)
}

func SaveMovies(ctx context.Context, pool *pgxpool.Pool, movies []tmdb.Movie) int {
	fmt.Printf("Saving movies to database\n")

	batch := &pgx.Batch{}

	for i := range movies {
		movie := movies[i]
		batch.Queue(
			"INSERT INTO directors (id, name) VALUES ($1, $2) ON CONFLICT DO NOTHING",
			movie.Director.Id, movie.Director.Name,
		)

		year, _, _ := strings.Cut(movie.ReleaseDate, "-")
		release_year, _ := strconv.Atoi(year)
		query := `
			INSERT INTO films (id, title, release_year, director_id, image_path, popularity, vote_average, imdb_id,
				title_pt_br)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, '')) ON CONFLICT DO NOTHING
			`
		batch.Queue(query,
			movie.Id, movie.Title, release_year, movie.Director.Id,
			movie.PosterPath, movie.Popularity, movie.VoteAverage, movie.ImdbId, movie.TitlePtBR,
		)
	}

	result := pool.SendBatch(ctx, batch)

	defer func() {
		_ = result.Close()
	}()

	total := 0
	for range movies {
		tag, err := result.Exec()
		if err != nil {
			fmt.Printf("Error reading results: %v\n", err)
		}
		total += int(tag.RowsAffected())
	}
	return total

}
