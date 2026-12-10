-- +goose Up

-- Every special stamp is an item of its own, like a skin: who has it, when
-- and how they got it, where it's stuck, and now traits fixed when it's made.
--
-- rotation was picked by the browser when a stamp was stuck on something;
-- now each stamp is made with its own tilt (-15 to 15 degrees) and keeps it
-- wherever it goes: a project, a shop item, its owner's corkboard.
--
-- seed is a random number for working out more traits later (how shiny it
-- is, its wear, a pattern), the way a skin's pattern seed does: the same
-- stamp always comes out the same.
alter table special_stamps
    alter column rotation set default round((random() * 30 - 15)::numeric, 1),
    add column seed integer not null default floor(random() * 2147483647)::integer;

-- Stamps not stuck on anything yet get a tilt of their own; ones already
-- stuck keep the one they were stuck with.
update special_stamps set rotation = round((random() * 30 - 15)::numeric, 1)
where project_id is null and shop_item_id is null;

-- +goose Down
alter table special_stamps
    drop column seed,
    alter column rotation set default 0;
