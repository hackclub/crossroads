-- +goose Up

-- Profiles start private: nobody else sees someone's profile, their projects
-- on the people and project lists, or their projects on the featured train,
-- until they've been told profiles are public (and had the chance to change
-- their name first) and said to go ahead. Everyone already here starts
-- private too.
alter table users add column profile_public_at timestamptz;

-- +goose Down
alter table users drop column profile_public_at;
