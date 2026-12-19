-- A review lists the dishes the owner ordered (name and an optional price, at least one for a new
-- review) and may hold the store picked from the Naver local search (address and map
-- coordinates), which the server puts at the end of a draft as a place block. Reviews made before
-- get an empty dish list; few exist in production. The store search is for members, like the
-- reviews; it is outside reviews/**, so it gets its own policy row.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN menus JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE yu_review ADD COLUMN place JSONB;

INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicyplaces0000', '/api/v1/yuunnmy/review/places/**', 'ANY', 'SERVICE_MEMBER', '리뷰 가게 검색', 'Y', 22,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicyplaces0000';
ALTER TABLE yu_review DROP COLUMN place;
ALTER TABLE yu_review DROP COLUMN menus;
