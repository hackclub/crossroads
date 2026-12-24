-- +goose Up

-- What the frost has settled about each grant (api/frost.go), so it can't
-- come undone. Laid embers stop counting when the ship that earned them is
-- rejected or deflated, which puts ice back, but a grant that has thawed
-- stays thawed, and once the frost ends each grant's ice stays as it was.
create table frost_grants (
    grant_id text primary key check (grant_id ~ '^[a-z]{1,20}$'),
    -- Who laid the last of the embers that thawed it, and when: null while
    -- it's frozen.
    thawed_by bigint references users (id),
    thawed_at timestamptz,
    -- The embers on it when the frost ended: null until then.
    final_melted bigint
);

-- +goose Down
drop table frost_grants;
