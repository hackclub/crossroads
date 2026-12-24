-- +goose Up

-- A hard reject nobody has checked after two days is agreed with (upheld)
-- by itself (api/hardrejects.go). Admins can turn that off.
alter table review_settings add column auto_uphold_hard_rejects boolean not null default true;

-- +goose Down
alter table review_settings drop column auto_uphold_hard_rejects;
