-- name: ListAwardedProjects :many
-- Projects with a Stamp of Excellence, the most recently awarded first, for
-- the featured train on Home (api/featured.go). Hard-rejected projects, and
-- those of people whose profile isn't public yet, are left out, as on profiles.
select sqlc.embed(projects), users.name as owner_name, users.name_customized as owner_name_customized,
    users.slack_id as owner_slack_id,
    coalesce((select sum(s.approved_seconds) from submissions s
        where s.project_id = projects.id and s.status = 'approved'), 0)::bigint as approved_seconds
from special_stamps
join projects on projects.id = special_stamps.awarded_project_id
join users on users.id = projects.user_id
where projects.resubmit_blocked_at is null and users.profile_public_at is not null
order by special_stamps.acquired_at desc, special_stamps.id desc
limit sqlc.arg(max_rows)::integer;

-- name: ListRecentlyApprovedProjects :many
-- Projects whose ships were approved most recently (signed off at HQ),
-- leaving out the ones in exclude: what fills the featured train when too
-- few projects have a Stamp of Excellence.
select sqlc.embed(projects), users.name as owner_name, users.name_customized as owner_name_customized,
    users.slack_id as owner_slack_id,
    coalesce(sum(s.approved_seconds), 0)::bigint as approved_seconds
from projects
join users on users.id = projects.user_id
join submissions s on s.project_id = projects.id and s.status = 'approved'
where projects.resubmit_blocked_at is null and users.profile_public_at is not null
    and not (projects.id = any(sqlc.arg(exclude)::bigint[]))
group by projects.id, users.id
order by max(coalesce(s.hq_reviewed_at, s.reviewed_at, s.submitted_at)) desc, projects.id desc
limit sqlc.arg(max_rows)::integer;
