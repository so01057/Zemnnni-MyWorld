-- A photo's menu tag (T-40bd): the owner picks, per photo, the ordered dish it shows, so the writer
-- uses that name instead of guessing from the image (similar dishes get mixed up). The value is one
-- of the review's menus names, or the reserved "__none__" for a photo that is not a dish (the
-- store, the menu board). NULL is no tag, and the writer judges the photo as before. Changing the
-- review's menus clears the tags whose name is gone, in the same transaction.

-- +goose Up
ALTER TABLE yu_review_photo ADD COLUMN menu_tag VARCHAR(100);
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_menu_tag CHECK (
    menu_tag IS NULL OR char_length(menu_tag) BETWEEN 1 AND 100);

-- +goose Down
ALTER TABLE yu_review_photo DROP CONSTRAINT ck_yu_review_photo_menu_tag;
ALTER TABLE yu_review_photo DROP COLUMN menu_tag;
