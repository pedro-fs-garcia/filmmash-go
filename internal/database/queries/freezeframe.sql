-- name: InsertGame :one
INSERT INTO games (valid_at)
VALUES (sqlc.arg(valid_at))
RETURNING id;

-- name: InsertReels :batchone
INSERT INTO reels (game_id, film_id, seq)
VALUES (sqlc.arg(game_id), sqlc.arg(film_id), sqlc.arg(seq))
RETURNING id;

-- name: InsertFrames :batchone
INSERT INTO frames (film_id, image_path)
VALUES (sqlc.arg(film_id), sqlc.arg(image_path))
ON CONFLICT (image_path) DO UPDATE SET image_path = EXCLUDED.image_path
RETURNING id;

-- name: InsertReelFrames :batchone
INSERT INTO reel_frames (reel_id, frame_id, difficulty, seq)
VALUES (sqlc.arg(reel_id), sqlc.arg(frame_id), sqlc.arg(difficulty), sqlc.arg(seq))
RETURNING id;

-- name: InsertReelAlternatives :batchone
INSERT INTO reel_alternatives (reel_id, film_id, seq)
VALUES (sqlc.arg(reel_id), sqlc.arg(film_id), sqlc.arg(seq))
RETURNING id;

-- name: GetGame :one
SELECT id, valid_at FROM games WHERE id = sqlc.arg(game_id);

-- name: GetGamesIdByDate :many
SELECT id FROM games WHERE valid_at = sqlc.arg(valid_at) AND active ORDER BY id LIMIT 1;

-- name: GetGameReels :many
SELECT r.id, r.seq, f.id AS film_id, f.title AS film_title, f.title_pt_br AS film_title_pt_br, f.release_year AS film_year
FROM reels r
JOIN films f ON f.id = r.film_id
WHERE r.game_id = sqlc.arg(game_id)
ORDER BY r.seq;

-- name: GetReelAlternatives :many
SELECT a.id, a.reel_id, a.seq, f.id AS film_id, f.title AS film_title, f.title_pt_br AS film_title_pt_br,
       f.release_year AS film_year
FROM reel_alternatives a
JOIN reels r ON r.id = a.reel_id
JOIN films f ON f.id = a.film_id
WHERE r.game_id = sqlc.arg(game_id)
ORDER BY a.reel_id, a.seq;

-- name: GetReelFrames :many
SELECT rf.reel_id AS reel_id, rf.id, rf.difficulty, rf.seq, f.id AS frame_id, f.image_path AS image_path
FROM reel_frames rf
JOIN frames f ON f.id = rf.frame_id
JOIN reels r ON r.id = rf.reel_id
WHERE r.game_id = sqlc.arg(game_id)
ORDER BY rf.reel_id, rf.seq;

-- name: GetFramesForGame :many
SELECT DISTINCT ON (curated_order) id, image_path, curated_order
FROM frames
WHERE film_id = $1 AND approved
ORDER BY curated_order, random();

-- name: ResetFilmFrames :exec
UPDATE frames SET approved = false, curated_order = NULL WHERE film_id = sqlc.arg(film_id);

-- name: ApproveFrames :execrows
UPDATE frames f SET approved = true, curated_order = o.curated_order
FROM (
    SELECT unnest(sqlc.arg(frame_ids)::int[]) AS frame_id,
           unnest(sqlc.arg(curated_orders)::smallint[]) AS curated_order
) o
WHERE f.id = o.frame_id
  AND f.film_id = sqlc.arg(film_id);

-- name: InsertFilmFrames :exec
INSERT INTO frames (film_id, image_path)
SELECT sqlc.arg(film_id)::int, unnest(sqlc.arg(image_paths)::text[])
ON CONFLICT (image_path) DO NOTHING;

-- name: ListFilmFrames :many
SELECT id, image_path, COALESCE(curated_order, 0)::smallint AS curated_order, approved
FROM frames
WHERE film_id = sqlc.arg(film_id)
ORDER BY approved DESC, curated_order NULLS LAST, id;

-- name: AdoptGuestPlays :exec
INSERT INTO freeze_frame_plays (game_id, player_key, user_id, progress, score, finished, started_at, finished_at)
SELECT src.game_id, sqlc.arg(user_key)::text, sqlc.arg(user_id)::uuid, src.progress, src.score, src.finished, src.started_at, src.finished_at
FROM freeze_frame_plays src
WHERE src.player_key = sqlc.arg(guest_key)
ON CONFLICT (game_id, player_key) DO UPDATE SET
    progress = EXCLUDED.progress,
    score = EXCLUDED.score,
    finished = EXCLUDED.finished,
    started_at = EXCLUDED.started_at,
    finished_at = EXCLUDED.finished_at
WHERE NOT freeze_frame_plays.finished AND (
    EXCLUDED.finished OR
    COALESCE(jsonb_array_length(EXCLUDED.progress -> 'outcomes'), 0) * 10 + COALESCE(jsonb_array_length(EXCLUDED.progress -> 'guesses'), 0) >
    COALESCE(jsonb_array_length(freeze_frame_plays.progress -> 'outcomes'), 0) * 10 + COALESCE(jsonb_array_length(freeze_frame_plays.progress -> 'guesses'), 0)
);

-- name: EnsurePlay :exec
INSERT INTO freeze_frame_plays (game_id, player_key, user_id)
VALUES (sqlc.arg(game_id), sqlc.arg(player_key), sqlc.narg(user_id))
ON CONFLICT (game_id, player_key) DO NOTHING;

-- name: GetPlayForUpdate :one
SELECT id, progress, score, finished
FROM freeze_frame_plays
WHERE game_id = sqlc.arg(game_id) AND player_key = sqlc.arg(player_key)
FOR UPDATE;

-- name: UpdatePlay :exec
UPDATE freeze_frame_plays
SET progress = sqlc.arg(progress),
    score = sqlc.arg(score),
    finished = sqlc.arg(finished)::bool,
    finished_at = CASE WHEN sqlc.arg(finished)::bool THEN COALESCE(finished_at, NOW()) ELSE NULL END
WHERE id = sqlc.arg(id);

-- name: LockGameDay :exec
SELECT pg_advisory_xact_lock(sqlc.arg(day_key)::bigint);

-- name: CountCuratedFrames :one
SELECT COUNT(*)::int
FROM frames f
JOIN (
    SELECT unnest(sqlc.arg(film_ids)::int[]) AS film_id,
           unnest(sqlc.arg(image_paths)::text[]) AS image_path,
           unnest(sqlc.arg(ranks)::smallint[]) AS rank
) c ON c.film_id = f.film_id AND c.image_path = f.image_path AND c.rank = f.curated_order
WHERE f.approved;

-- name: ListUserHistory :many
SELECT g.valid_at,
       COALESCE(p.score, 0)::int AS score,
       COALESCE(p.finished, false)::bool AS finished,
       (p.id IS NOT NULL)::bool AS started,
       COALESCE(p.progress, '{}'::jsonb)::jsonb AS progress,
       p.finished_at,
       ARRAY(SELECT f.title FROM reels r JOIN films f ON f.id = r.film_id
             WHERE r.game_id = g.id ORDER BY r.seq)::text[] AS titles,
       ARRAY(SELECT COALESCE(f.title_pt_br, '') FROM reels r JOIN films f ON f.id = r.film_id
             WHERE r.game_id = g.id ORDER BY r.seq)::text[] AS titles_pt_br
FROM games g
LEFT JOIN freeze_frame_plays p ON p.game_id = g.id AND p.user_id = sqlc.arg(user_id)::uuid
WHERE g.active AND g.valid_at <= sqlc.arg(until_day)
ORDER BY g.valid_at DESC;

-- name: ListLeaderboard :many
SELECT p.user_id::text AS user_id, SUM(p.score)::int AS score, COUNT(*)::int AS games
FROM freeze_frame_plays p
JOIN games g ON g.id = p.game_id
WHERE g.active
  AND p.user_id IS NOT NULL
  AND p.finished
  AND (sqlc.arg(overall)::bool OR g.valid_at = sqlc.arg(day))
GROUP BY p.user_id
ORDER BY SUM(p.score) DESC, MIN(p.finished_at), p.user_id
LIMIT 100;

-- name: ListFilmsWithFrames :many
SELECT f.id, f.title, f.release_year,
       COUNT(fr.id)::int AS imported,
       COUNT(fr.id) FILTER (WHERE fr.approved)::int AS approved,
       COUNT(DISTINCT fr.curated_order) FILTER (WHERE fr.approved)::int AS ranks
FROM films f
JOIN frames fr ON fr.film_id = f.id
GROUP BY f.id
ORDER BY f.title;

-- name: SearchFilmsForCuration :many
SELECT f.id, f.title, f.release_year,
       COUNT(fr.id)::int AS imported,
       COUNT(fr.id) FILTER (WHERE fr.approved)::int AS approved,
       COUNT(DISTINCT fr.curated_order) FILTER (WHERE fr.approved)::int AS ranks
FROM films f
LEFT JOIN frames fr ON fr.film_id = f.id
WHERE f.title ILIKE '%' || sqlc.arg(search)::text || '%'
GROUP BY f.id
ORDER BY f.title
LIMIT sqlc.arg(max_results)::int;

-- name: ListScheduledGames :many
SELECT g.valid_at, array_agg(f.title ORDER BY r.seq)::text[] AS titles
FROM games g
JOIN reels r ON r.game_id = g.id
JOIN films f ON f.id = r.film_id
WHERE g.active AND g.valid_at BETWEEN sqlc.arg(from_day) AND sqlc.arg(to_day)
GROUP BY g.id, g.valid_at
ORDER BY g.valid_at;

-- name: DeleteGuestPlays :exec
DELETE FROM freeze_frame_plays WHERE player_key = sqlc.arg(guest_key);
