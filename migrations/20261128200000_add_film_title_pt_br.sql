-- +goose Up

ALTER TABLE films ADD COLUMN title_pt_br TEXT CHECK (length(title_pt_br) <= 255);

-- +goose Down

ALTER TABLE films DROP COLUMN title_pt_br;
