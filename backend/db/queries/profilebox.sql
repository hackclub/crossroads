-- name: SetProfileHTML :exec
update users set profile_html = $2 where id = $1;

-- name: ReportProfile :execrows
-- Does nothing if they already have a report of this profile open.
insert into profile_reports (user_id, reporter_id, reason, profile_html)
select u.id, sqlc.arg(reporter_id), sqlc.arg(reason), u.profile_html from users u where u.id = sqlc.arg(user_id)
on conflict (user_id, reporter_id) where resolved_at is null do nothing;

-- name: ListOpenProfileReports :many
-- Open reports, oldest first, with the profile's name and its box as it is now.
select r.id, r.user_id, r.reason, r.profile_html as reported_html, r.created_at,
    u.name, u.name_customized, u.profile_html as current_html,
    reporter.name as reporter_name
from profile_reports r
join users u on u.id = r.user_id
join users reporter on reporter.id = r.reporter_id
where r.resolved_at is null
order by r.id;

-- name: ResolveProfileReports :many
-- Resolves every open report of a profile, clearing its box or not.
update profile_reports set resolved_at = now(), resolved_by = sqlc.arg(resolved_by), cleared = sqlc.arg(cleared)
where user_id = sqlc.arg(user_id) and resolved_at is null
returning id;

-- name: SetCorkboard :exec
update users set corkboard = $2 where id = $1;
