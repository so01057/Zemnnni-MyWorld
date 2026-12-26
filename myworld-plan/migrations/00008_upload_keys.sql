-- +goose Up

/*
 * plan 올리기를 한 번만 저장한다. 화면이 올리기마다 정한 값(uploadKey)을 사진과 기프티콘 줄에 남겨,
 * 답을 못 받아 다시 보낸 같은 올리기가 줄을 하나 더 만들지 못하게 한다.
 *  upload_key: 값을 보내지 않은 올리기와 이 마이그레이션 전의 줄은 NULL 이고, NULL 끼리는 겹치지 않는다
 *  같은 값은 같은 캘린더에 같은 사람이 올린 것끼리만 겹친다
 */

ALTER TABLE pl_day_photos ADD COLUMN upload_key character varying(64);
ALTER TABLE pl_gifticons ADD COLUMN upload_key character varying(64);

CREATE UNIQUE INDEX uq_pl_day_photos_calendar_id_uploader_id_upload_key ON pl_day_photos (calendar_id, uploader_id, upload_key) WHERE upload_key IS NOT NULL;
CREATE UNIQUE INDEX uq_pl_gifticons_calendar_id_uploader_id_upload_key ON pl_gifticons (calendar_id, uploader_id, upload_key) WHERE upload_key IS NOT NULL;

-- +goose Down

/* 칸과 인덱스만 없앤다. 사진과 기프티콘 줄은 그대로 남고, 올릴 때 받은 값만 사라진다. */
DROP INDEX uq_pl_gifticons_calendar_id_uploader_id_upload_key;
DROP INDEX uq_pl_day_photos_calendar_id_uploader_id_upload_key;
ALTER TABLE pl_gifticons DROP COLUMN upload_key;
ALTER TABLE pl_day_photos DROP COLUMN upload_key;
