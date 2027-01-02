-- +goose Up

-- AI credits: a $10 grant for AI credits and subscriptions, at the price
-- Phantom sells its AI grant for, 2 approved hours (60 tickets at 30 an
-- hour). The shop had it from the start at 45 tickets, but switched off. It
-- has a set price rather than an hourly rate, like the other $10 grants.
update shop_items set
    kind = 'grant', price = 60, grant_cents = 1000, grant_cents_per_hour = null,
    stipend_cents = null, max_per_user = null, active = true, emporium = false,
    description = coalesce(nullif(description, ''), '$10 to spend on AI credits and subscriptions.'),
    image_url = coalesce(image_url, '/shop-items/ai-credits.webp')
where lower(trim(name)) = 'ai credits';

-- If it was deleted since, it's added again. A database with no shop yet (a
-- fresh one, or a test's) is left empty: seed.sql has its own items.
insert into shop_items (kind, name, description, image_url, price, grant_cents)
select 'grant', 'AI credits', '$10 to spend on AI credits and subscriptions.', '/shop-items/ai-credits.webp', 60, 1000
where exists (select 1 from shop_items)
    and not exists (select 1 from shop_items where lower(trim(name)) = 'ai credits');

-- +goose Down

-- Back to switched off at its old price. It isn't deleted, since people may
-- have ordered it.
update shop_items set price = 45, active = false where lower(trim(name)) = 'ai credits';
