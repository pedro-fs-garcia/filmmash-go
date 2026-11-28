-- name: InsertFilm :one
WITH new_director AS (
    INSERT INTO directors (id, name)
    VALUES (sqlc.arg(director_id), sqlc.arg(director_name))
    ON CONFLICT DO NOTHING
    RETURNING id AS director_id
),
director AS (
    SELECT director_id FROM new_director
    UNION ALL
    SELECT id AS director_id FROM directors WHERE id = sqlc.arg(director_id)
)
INSERT INTO films (id, title, title_pt_br, release_year, director_id, image_path, rating, imdb_id)
SELECT sqlc.arg(id), sqlc.arg(title), sqlc.narg(title_pt_br), sqlc.arg(release_year), director_id, sqlc.arg(image_path),
    sqlc.arg(rating), sqlc.narg(imdb_id) FROM director
RETURNING id;

-- name: InsertFilmBatch :batchone
WITH new_director AS (
    INSERT INTO directors (id, name)
    VALUES (sqlc.arg(director_id), sqlc.arg(director_name))
    ON CONFLICT DO NOTHING
    RETURNING id AS director_id
),
director AS (
    SELECT director_id FROM new_director
    UNION ALL
    SELECT id AS director_id FROM directors WHERE id = sqlc.arg(director_id)
)
INSERT INTO films (id, title, title_pt_br, release_year, director_id, image_path, rating, popularity, vote_average, imdb_id)
SELECT sqlc.arg(id), sqlc.arg(title), sqlc.narg(title_pt_br), sqlc.arg(release_year), director_id, sqlc.arg(image_path),
    sqlc.arg(rating), sqlc.arg(popularity), sqlc.arg(vote_average), sqlc.narg(imdb_id) FROM director
ON CONFLICT DO NOTHING
RETURNING id;

-- name: InsertDirector :one
INSERT INTO directors (id, name)
VALUES ($1, $2)
RETURNING id;

-- name: GetDirector :one
SELECT id, name FROM directors WHERE id = $1;

-- name: GetFilm :one
SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating, films.imdb_id,
    directors.id AS director_id, directors.name AS director_name
FROM films
JOIN directors ON films.director_id = directors.id
WHERE films.id = $1;

-- name: GetRandomFilm :one
SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating, films.imdb_id,
    directors.id AS director_id, directors.name AS director_name
FROM films
JOIN directors ON films.director_id = directors.id
ORDER BY RANDOM() LIMIT 1;

-- name: ListFilmsByRating :many
SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating, films.imdb_id,
    directors.id AS director_id, directors.name AS director_name
FROM films
JOIN directors ON films.director_id = directors.id
WHERE (
    sqlc.narg(last_seen_id)::int IS NULL
    OR (films.rating, films.id) < (sqlc.narg(last_seen_rating)::float, sqlc.narg(last_seen_id)::int)
)
ORDER BY films.rating DESC, films.id DESC
LIMIT $1;

-- name: SearchFilmsByTitle :many
SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating, films.imdb_id,
    directors.id AS director_id, directors.name AS director_name
FROM films
JOIN directors ON films.director_id = directors.id
WHERE films.title ILIKE '%' || sqlc.arg(search)::text || '%'
    OR films.title_pt_br ILIKE '%' || sqlc.arg(search)::text || '%';

-- name: UpdateFilmRating :execrows
UPDATE films SET rating = $1 WHERE id = $2;

-- name: UpdateFilmRatings :batchone
UPDATE films SET rating = $1 WHERE id = $2 RETURNING id;

-- name: CountFilms :one
SELECT COUNT(*) FROM films;

-- name: IdsInFilms :many
SELECT id FROM films WHERE id = ANY($1::INTEGER[]);

-- name: FilmsMissingImdb :many
SELECT id FROM films WHERE imdb_id IS NULL ORDER BY id;

-- name: UpdateFilmImdb :exec
UPDATE films SET imdb_id = sqlc.narg(imdb_id) WHERE id = sqlc.arg(id);

-- name: FilmsMissingTitlePtBR :many
SELECT id FROM films WHERE title_pt_br IS NULL ORDER BY id;

-- name: UpdateFilmTitlesPtBR :execrows
UPDATE films f SET title_pt_br = t.title_pt_br
FROM (
    SELECT unnest(sqlc.arg(ids)::int[]) AS id,
           unnest(sqlc.arg(titles_pt_br)::text[]) AS title_pt_br
) t
WHERE f.id = t.id;

-- name: SelectRandomContemporaryFilms :many
WITH source AS (
    SELECT src.id, src.title, src.release_year, src.imdb_id FROM films src WHERE src.id = sqlc.arg(film_id)
)
SELECT id, title, release_year
FROM (
    SELECT f.id, f.title, f.release_year
    FROM films f, source s
    WHERE f.id <> s.id
      AND lower(f.title) <> lower(s.title)
      AND (f.imdb_id IS NULL OR f.imdb_id IS DISTINCT FROM s.imdb_id)
    ORDER BY ABS(f.release_year - s.release_year), random()
    LIMIT sqlc.arg(results)::int * 3
) nearest
ORDER BY random()
LIMIT sqlc.arg(results)::int;

-- name: LockForUpdate :one
SELECT id FROM films WHERE id = sqlc.arg(id) FOR UPDATE;
