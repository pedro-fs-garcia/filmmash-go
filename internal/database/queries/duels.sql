-- name: InsertDuel :one
INSERT INTO duels (film_a_id, film_b_id)
VALUES ($1, $2)
RETURNING id;

-- name: GetDuelFilms :many
SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating,
    directors.id AS director_id, directors.name AS director_name
FROM films
JOIN directors ON films.director_id = directors.id
JOIN duels ON duels.id = $1
WHERE films.id IN (duels.film_a_id, duels.film_b_id)
ORDER BY films.id <> duels.film_a_id;

-- name: GetDuelRatingsForUpdate :many
SELECT id, rating, duel_count
FROM films
WHERE films.id IN (
    SELECT film_a_id FROM duels WHERE duels.id = $1
    UNION
    SELECT film_b_id FROM duels WHERE duels.id = $1
)
ORDER BY films.id
FOR UPDATE;

-- name: SelectRandomFilms :many
WITH film_a AS (
    SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating,
        directors.id AS director_id, directors.name AS director_name
    FROM films
    JOIN directors ON films.director_id = directors.id
    ORDER BY RANDOM() LIMIT 1
),
recent_opponents AS (
    -- Last N opponents film_a has already faced, so film_b avoids repeating them.
    SELECT CASE WHEN duels.film_a_id = film_a.id THEN duels.film_b_id ELSE duels.film_a_id END AS opponent_id
    FROM duels, film_a
    WHERE duels.film_a_id = film_a.id OR duels.film_b_id = film_a.id
    ORDER BY duels.id DESC
    LIMIT sqlc.arg(recent_opponent_window)::int
),
film_b AS (
    SELECT films.id, films.title, films.title_pt_br, films.release_year, films.image_path, films.rating,
        directors.id AS director_id, directors.name AS director_name
    FROM films
    JOIN directors ON films.director_id = directors.id, film_a
    WHERE films.id <> film_a.id
        AND films.id NOT IN (SELECT opponent_id FROM recent_opponents)
    ORDER BY RANDOM() LIMIT 1
)
SELECT * FROM film_a
UNION ALL
SELECT * FROM film_b;

-- name: ComposeDuel :one
WITH winner AS (
    SELECT rating FROM films WHERE films.id = sqlc.arg(winner_id)
),
recent_opponents AS (
    -- Last N opponents the winner has already faced, excluded below so they are not repeated.
    SELECT CASE WHEN duels.film_a_id = sqlc.arg(winner_id) THEN duels.film_b_id ELSE duels.film_a_id END AS opponent_id
    FROM duels
    WHERE duels.film_a_id = sqlc.arg(winner_id) OR duels.film_b_id = sqlc.arg(winner_id)
    ORDER BY duels.id DESC
    LIMIT sqlc.arg(recent_opponent_window)::int
),
in_window AS (
    SELECT films.id, films.popularity FROM films, winner
    WHERE films.id <> sqlc.arg(winner_id)
        AND films.id NOT IN (SELECT opponent_id FROM recent_opponents)
        AND films.rating BETWEEN winner.rating - sqlc.arg(rating_window)::float
            AND winner.rating + sqlc.arg(rating_window)::float
),
closest AS (
    SELECT films.id, films.popularity FROM films, winner
    WHERE films.id <> sqlc.arg(winner_id)
        AND films.id NOT IN (SELECT opponent_id FROM recent_opponents)
    ORDER BY ABS(films.rating - winner.rating) LIMIT 40
),
random_id AS (
    -- Popularity-weighted random opponent within the rating window; if none,
    -- among the 40 closest. Exponential-clock sampling: P(i) ∝ weight, with a
    -- +1 baseline so popularity=0 films stay selectable (and avoid div by zero).
    -- popularity_weight scales the effect; 0 = uniform random selection.
    SELECT id FROM (
        SELECT id, popularity FROM in_window
        UNION ALL
        SELECT id, popularity FROM closest
        WHERE NOT EXISTS (SELECT 1 FROM in_window)
    ) AS candidates
    ORDER BY -LN(1.0 - RANDOM())
        / (1.0 + candidates.popularity * sqlc.arg(popularity_weight)::float)
    LIMIT 1
),
inserted_duel AS (
    INSERT INTO duels (film_a_id, film_b_id)
    SELECT sqlc.arg(winner_id), random_id.id FROM random_id
    RETURNING duels.id AS duel_id, film_a_id, film_b_id
)
SELECT i.duel_id,
    fa.id AS film_a_id, fa.title AS film_a_title, fa.title_pt_br AS film_a_title_pt_br,
    fa.release_year AS film_a_release_year,
    fa.image_path AS film_a_image_path, fa.rating AS film_a_rating,
    da.id AS director_a_id, da.name AS director_a_name,
    fb.id AS film_b_id, fb.title AS film_b_title, fb.title_pt_br AS film_b_title_pt_br,
    fb.release_year AS film_b_release_year,
    fb.image_path AS film_b_image_path, fb.rating AS film_b_rating,
    db.id AS director_b_id, db.name AS director_b_name
FROM inserted_duel i
JOIN films fa ON fa.id = i.film_a_id JOIN directors da ON da.id = fa.director_id
JOIN films fb ON fb.id = i.film_b_id JOIN directors db ON db.id = fb.director_id;

-- name: FindCandidates :many
WITH winner AS (
    SELECT rating FROM films WHERE films.id = sqlc.arg(winner_id)
),
recent_opponents AS (
    -- Last N opponents the winner has already faced, excluded below so they are not repeated.
    SELECT CASE WHEN duels.film_a_id = sqlc.arg(winner_id) THEN duels.film_b_id ELSE duels.film_a_id END AS opponent_id
    FROM duels
    WHERE duels.film_a_id = sqlc.arg(winner_id) OR duels.film_b_id = sqlc.arg(winner_id)
    ORDER BY duels.id DESC
    LIMIT sqlc.arg(recent_opponent_window)::int
),
closest AS (
    SELECT films.id, films.popularity, films.duel_count, films.created_at,
        ABS(films.rating - winner.rating) <= sqlc.arg(rating_window)::float AS in_window,
        ABS(films.rating - winner.rating) AS rating_distance
    FROM films, winner
    WHERE films.id <> sqlc.arg(winner_id)
        AND films.id NOT IN (SELECT opponent_id FROM recent_opponents)
    ORDER BY ABS(films.rating - winner.rating)
    LIMIT sqlc.arg(max_candidates)::int
)
SELECT id, popularity, duel_count, created_at FROM closest
ORDER BY rating_distance
LIMIT GREATEST(
    (SELECT COUNT(*) FROM closest WHERE in_window),
    sqlc.arg(min_candidates)::int
);

-- name: CreateDuel :one
WITH inserted_duel AS (
    INSERT INTO duels (film_a_id, film_b_id)
    VALUES ($1, $2)
    RETURNING id AS duel_id, film_a_id, film_b_id
)
SELECT i.duel_id,
    fa.id AS film_a_id, fa.title AS film_a_title, fa.title_pt_br AS film_a_title_pt_br,
    fa.release_year AS film_a_release_year,
    fa.image_path AS film_a_image_path, fa.rating AS film_a_rating,
    da.id AS director_a_id, da.name AS director_a_name,
    fb.id AS film_b_id, fb.title AS film_b_title, fb.title_pt_br AS film_b_title_pt_br,
    fb.release_year AS film_b_release_year,
    fb.image_path AS film_b_image_path, fb.rating AS film_b_rating,
    db.id AS director_b_id, db.name AS director_b_name
FROM inserted_duel i
JOIN films fa ON fa.id = i.film_a_id JOIN directors da ON da.id = fa.director_id
JOIN films fb ON fb.id = i.film_b_id JOIN directors db ON db.id = fb.director_id;

-- name: CountPendingDuels :one
SELECT COUNT(*) FROM duels d
WHERE NOT EXISTS (SELECT 1 FROM votes v WHERE v.duel_id = d.id);
