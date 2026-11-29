-- +goose Up

CREATE INDEX idx_duels_film_a_id_id ON duels (film_a_id, id DESC);
CREATE INDEX idx_duels_film_b_id_id ON duels (film_b_id, id DESC);

-- +goose Down

DROP INDEX idx_duels_film_a_id_id;
DROP INDEX idx_duels_film_b_id_id;
