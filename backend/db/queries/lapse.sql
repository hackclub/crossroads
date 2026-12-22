-- Lapse timelapses linked to projects (api/lapse.go).

-- name: ListProjectTimelapses :many
select * from project_timelapses where project_id = $1 order by created_at, lapse_id;

-- name: AddProjectTimelapse :execrows
-- Nothing happens if it's already linked, to this project or another.
insert into project_timelapses (lapse_id, project_id, user_id) values ($1, $2, $3)
on conflict (lapse_id) do nothing;

-- name: GetProjectTimelapse :one
select * from project_timelapses where lapse_id = $1;

-- name: RemoveProjectTimelapse :execrows
delete from project_timelapses where project_id = $1 and lapse_id = $2;

-- name: AddSyncedTimelapse :execrows
-- A timelapse the Lapse sync found on the project's Hackatime projects.
-- Nothing happens if it's already linked, to this project or another.
insert into project_timelapses (lapse_id, project_id, user_id, source) values ($1, $2, $3, 'lapse_sync')
on conflict (lapse_id) do nothing;

-- name: GetLapseConnection :one
select * from lapse_connections where user_id = $1;

-- name: UpsertLapseConnection :one
insert into lapse_connections (user_id, lapse_user_id, lapse_handle, access_token, expires_at, connected_at, synced_at)
values ($1, $2, $3, $4, $5, now(), null)
on conflict (user_id) do update set lapse_user_id = excluded.lapse_user_id, lapse_handle = excluded.lapse_handle,
    access_token = excluded.access_token, expires_at = excluded.expires_at, connected_at = now()
returning *;

-- name: SetLapseSynced :exec
update lapse_connections set synced_at = now() where user_id = $1;

-- name: ExpireLapseConnection :exec
-- Lapse stopped taking the token: the links it made stay.
update lapse_connections set access_token = null where user_id = $1;

-- name: DeleteLapseConnection :execrows
delete from lapse_connections where user_id = $1;

-- name: ListLapseSyncProjects :many
-- The person's projects with their Hackatime projects, to match timelapses to.
select projects.id, project_hackatime_projects.hackatime_project
from projects join project_hackatime_projects on project_hackatime_projects.project_id = projects.id
where projects.user_id = $1;

-- name: CountProjectTimelapses :one
select count(*) from project_timelapses where project_id = $1;

-- name: HasShipInReview :one
-- Whether any of the person's projects has a ship waiting in the review queue.
select exists (
    select 1 from submissions join projects on projects.id = submissions.project_id
    where projects.user_id = $1 and submissions.status in ('pending', 'fraud_check', 'awaiting_hq', 'reject_check')
);

-- name: CountShipsForUser :one
-- How many times the person has shipped, across their projects.
select count(*) from submissions join projects on projects.id = submissions.project_id where projects.user_id = $1;

-- name: HasHardwareShipInReview :one
-- Whether a hardware project of theirs has a ship waiting in the review queue.
select exists (
    select 1 from submissions join projects on projects.id = submissions.project_id
    where projects.user_id = $1 and projects.hardware
      and submissions.status in ('pending', 'fraud_check', 'awaiting_hq', 'reject_check')
);
