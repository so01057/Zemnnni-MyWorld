-- +goose Up

/*
 * plan 날짜 사진을 바꿀 때 파일을 요청마다 다른 폴더에 둔다.
 *  image_folder: 바꾼 그림이 있는 폴더 이름(사진 폴더 아래). 한 번도 바꾸지 않은 사진과 이 마이그레이션 전의 줄은 NULL 이다
 *  image_folder_version: image_folder 가 어느 image_version 의 것인지. 둘이 같을 때만 image_folder 를 읽고, 아니면 v<image_version> 폴더를 읽는다
 */

ALTER TABLE pl_day_photos
    ADD COLUMN image_folder character varying(64),
    ADD COLUMN image_folder_version integer;

-- +goose Down

/* 칸만 없앤다. 이 마이그레이션이 올라가 있는 동안 바꾼 사진은 줄이 남아도 파일을 찾지 못한다. */
ALTER TABLE pl_day_photos
    DROP COLUMN image_folder_version,
    DROP COLUMN image_folder;
