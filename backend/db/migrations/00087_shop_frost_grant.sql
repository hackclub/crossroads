-- +goose Up

-- An item locked behind one of the frost's grants (api/frost.go): it isn't
-- in the shop, and can't be bought, until enough embers are laid on that
-- grant to thaw it. Then it is, for good. Null for an ordinary item.
alter table shop_items add column frost_grant text check (frost_grant ~ '^[a-z]{1,20}$');

-- +goose Down
alter table shop_items drop column frost_grant;
