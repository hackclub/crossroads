-- +goose Up

-- The Stamp of Excellence: a reviewer awards it to a project worth showing
-- off, and it's stuck on that project straight away. Its owner can move it
-- around the project, take it off (back into their stamp box) and stick it
-- on again, but only ever on the project it was awarded to. Awarded projects
-- ride the featured train on Home (api/featured.go).
--
-- Which stamp type is the award is marked on the type, so its name, picture
-- and supply stay editable in the admin page like any other's. Only one type
-- can be it.
alter table special_stamp_types add column reviewer_award boolean not null default false;
create unique index special_stamp_types_one_reviewer_award on special_stamp_types (reviewer_award) where reviewer_award;

-- The project an award stamp belongs to; null for every other stamp. One
-- award per project. If the project goes, so does its award.
alter table special_stamps
    add column awarded_project_id bigint references projects (id) on delete cascade,
    add constraint special_stamps_award_stays_home
        check (awarded_project_id is null or project_id is null or project_id = awarded_project_id);
create unique index special_stamps_one_award_per_project on special_stamps (awarded_project_id);

-- The picture is served by the platform (platform/static/stamps).
insert into special_stamp_types (name, description, image_url, rarity, effect, reviewer_award)
values ('Stamp of Excellence', 'A reviewer gave this to a project that stood out. It rides the featured train on Home.',
    '/stamps/excellence.webp', 'legendary', 'none', true);

-- +goose Down

delete from special_stamps where awarded_project_id is not null;
alter table special_stamps
    drop constraint special_stamps_award_stays_home,
    drop column awarded_project_id;
delete from special_stamp_types where reviewer_award
    and not exists (select 1 from special_stamps where special_stamps.special_stamp_type_id = special_stamp_types.id)
    and not exists (select 1 from box_drops where box_drops.special_stamp_type_id = special_stamp_types.id);
alter table special_stamp_types drop column reviewer_award;
