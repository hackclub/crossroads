-- name: FrostUserSeconds :one
-- What one person has shipped from starts_at to ends_at, as it counts for
-- their frost embers: a ship counts as soon as it's submitted, at the hours
-- a reviewer passed once it's been reviewed (so a deflation lowers it), and
-- not at all once it's rejected or a rejection is waiting to be checked.
select coalesce(sum(case when submissions.status in ('rejected', 'reject_check') then 0
        else coalesce(submissions.approved_seconds, submissions.new_seconds) end), 0)::bigint
from submissions
join projects on projects.id = submissions.project_id
where projects.user_id = sqlc.arg(user_id)
    and submissions.submitted_at >= sqlc.arg(starts_at)
    and submissions.submitted_at <= sqlc.arg(ends_at);

-- name: FrostLays :many
-- Every handful of embers laid, oldest first, with how many of them still
-- count. Each person's handfuls count, earliest first, as far as the embers
-- they've earned (FrostUserSeconds' hours, at embers_per_hour) go; past
-- that, a ship that was rejected or deflated has taken them back.
with earned as (
    select projects.user_id,
        coalesce(sum(case when submissions.status in ('rejected', 'reject_check') then 0
            else coalesce(submissions.approved_seconds, submissions.new_seconds) end), 0)::bigint
            * sqlc.arg(embers_per_hour)::bigint / 3600 as embers
    from submissions
    join projects on projects.id = submissions.project_id
    where submissions.submitted_at >= sqlc.arg(starts_at)
        and submissions.submitted_at <= sqlc.arg(ends_at)
    group by projects.user_id
), lays as (
    select id, user_id, grant_id, embers::bigint as embers,
        sum(embers) over (partition by user_id order by id)::bigint as through
    from frost_embers
)
select lays.id, lays.user_id, lays.grant_id, lays.embers,
    greatest(0, least(lays.embers, coalesce(earned.embers, 0) - (lays.through - lays.embers)))::bigint as counted
from lays
left join earned on earned.user_id = lays.user_id
order by lays.id;

-- name: FrostSettled :many
-- What the frost has settled about its grants (frost_grants), with who
-- thawed each one.
select g.grant_id, g.thawed_by, g.final_melted,
    coalesce(u.name, '')::text as thawed_by_name,
    coalesce(u.name_customized, false)::boolean as thawed_by_name_customized,
    (u.profile_public_at is not null)::boolean as thawed_by_public
from frost_grants g
left join users u on u.id = g.thawed_by;

-- name: SettleFrostThaw :exec
-- A grant has thawed, for good.
insert into frost_grants (grant_id, thawed_by, thawed_at) values ($1, $2, now())
on conflict (grant_id) do update set thawed_by = excluded.thawed_by, thawed_at = excluded.thawed_at
where frost_grants.thawed_at is null;

-- name: SettleFrostEnd :exec
-- The frost is over: a grant's ice stays as it was.
insert into frost_grants (grant_id, final_melted) values ($1, $2)
on conflict (grant_id) do update set final_melted = excluded.final_melted
where frost_grants.final_melted is null;

-- name: FrostPeople :many
-- How the frost's leaderboard names people.
select id, name, name_customized, (profile_public_at is not null)::boolean as public
from users where id = any(sqlc.arg(ids)::bigint[]);

-- name: LockFrostEmbers :exec
-- One handful laid at a time, so two at once can't both fit in the last of
-- a grant's ice, or both spend the same embers.
select pg_advisory_xact_lock(3762026);

-- name: LayFrostEmbers :exec
insert into frost_embers (user_id, grant_id, embers) values ($1, $2, $3);

-- name: DevFrostShip :exec
-- Dev mode (api/devfrost.go): a ship of `seconds` for one person, submitted
-- now and waiting for review, on a project of its own.
with p as (
    insert into projects (user_id, name) values (sqlc.arg(user_id), 'Frost test ship') returning id
)
insert into submissions (project_id, hackatime_projects, status, hackatime_seconds, new_seconds, submitted_at)
select id, '{}', 'pending', sqlc.arg(seconds)::integer, sqlc.arg(seconds)::integer, now() from p;

-- name: DevFrostOthers :many
-- Dev mode: other participants, to lay embers as.
select id from users where role = 'participant' and id <> $1 order by id limit 20;

-- name: DevResetFrostEmbers :exec
-- Dev mode: every ember laid, taken back, so all the ice is back.
delete from frost_embers;

-- name: DevResetFrostGrants :exec
-- Dev mode: with DevResetFrostEmbers, every grant frozen again.
delete from frost_grants;
