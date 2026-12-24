-- +goose Up

-- Embers laid on the frost's grants (api/frost.go). Every hour a participant
-- ships during the frost earns them embers; each row is one handful laid on
-- a grant to melt its ice. A grant thaws once its rows add up to the ice it
-- holds, and none can be laid on it after, so its last row is the one that
-- thawed it. Embers laid are spent for good.
create table frost_embers (
    id bigint generated always as identity primary key,
    user_id bigint not null references users (id),
    grant_id text not null check (grant_id ~ '^[a-z]{1,20}$'),
    embers integer not null check (embers > 0),
    created_at timestamptz not null default now()
);
create index frost_embers_user_id on frost_embers (user_id);
create index frost_embers_grant_id on frost_embers (grant_id, id);

-- +goose Down
drop table frost_embers;
