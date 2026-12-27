-- +goose Up

-- Whether reviewers see Poirot's categories and suggested cuts in review.
-- Admins can turn it off globally from the Poirot tab.
alter table review_settings add column poirot_enabled boolean not null default true;

-- +goose Down
alter table review_settings drop column poirot_enabled;
