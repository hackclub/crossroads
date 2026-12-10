-- +goose Up

-- How someone's arranged the special stamps pinned to the corkboard on their
-- profile (api/profilebox.go): [{"stamp_id", "x", "y"}], x and y
-- 0-1 across and down the board, in the order they're drawn (last on top).
-- Stamps they haven't placed go where the profile puts them by default.
alter table users add column corkboard jsonb not null default '[]';

-- +goose Down
alter table users drop column corkboard;
