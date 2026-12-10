-- +goose Up

-- The box on someone's profile they fill with their own HTML and CSS
-- (api/profilebox.go). Other people's browsers draw it in a sandboxed frame
-- with no scripts and nothing loaded from elsewhere, so it's only ever
-- looks; what's kept here is exactly what they wrote.
alter table users add column profile_html text not null default '';

-- Anyone can report a profile; admins see the open reports (with the box as
-- it was when reported) and either clear the box or dismiss them.
create table profile_reports (
    id bigserial primary key,
    user_id bigint not null references users(id) on delete cascade, -- whose profile
    reporter_id bigint not null references users(id) on delete cascade,
    reason text not null check (length(reason) between 1 and 1000),
    profile_html text not null, -- the box when it was reported
    created_at timestamptz not null default now(),
    resolved_at timestamptz,
    resolved_by bigint references users(id),
    cleared boolean not null default false, -- resolved by clearing the box
    check (reporter_id <> user_id),
    check ((resolved_at is null) = (resolved_by is null))
);
-- One open report per person per profile.
create unique index profile_reports_open on profile_reports (user_id, reporter_id) where resolved_at is null;

-- +goose Down
drop table profile_reports;
alter table users drop column profile_html;
