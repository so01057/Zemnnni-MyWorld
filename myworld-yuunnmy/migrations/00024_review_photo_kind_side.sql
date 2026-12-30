-- The owner may set a photo's kind to side (T-40dp): side dishes, sauces and soup that come without
-- being ordered, which a draft writes about before the ordered dishes. Before this kind a side dish
-- was food of no known dish, so down turns it back into food.

-- +goose Up
ALTER TABLE yu_review_photo DROP CONSTRAINT ck_yu_review_photo_kind_override;
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_kind_override CHECK (
    kind_override IS NULL OR kind_override IN ('exterior', 'interior', 'menuboard', 'side', 'food', 'other'));

-- +goose Down
UPDATE yu_review_photo SET kind_override = 'food' WHERE kind_override = 'side';
ALTER TABLE yu_review_photo DROP CONSTRAINT ck_yu_review_photo_kind_override;
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_kind_override CHECK (
    kind_override IS NULL OR kind_override IN ('exterior', 'interior', 'menuboard', 'food', 'other'));
