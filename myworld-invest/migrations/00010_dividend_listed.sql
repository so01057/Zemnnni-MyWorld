-- +goose Up
/*
 * 받은 배당을 토스가 지금 주는 목록과 맞추는 데 쓸 칸을 더한다. 있던 줄은 그대로 두고, 줄을 지우지 않고 표시만 한다.
 *
 * inv_dividend_receipt
 *   - seen_dt: 토스 목록에서 마지막으로 본 때(UTC). NULL이면 이 칸이 생긴 뒤로 본 적이 없는 줄이고 create_dt를 대신 쓴다.
 *   - missed_dt: 끝까지 읽은 목록에 처음으로 없던 때(UTC). 다시 오면 NULL이 된다.
 *   - gone_yn: Y면 토스 목록에서 없어진 줄이다. 합계와 목록에서 빠지고, 다시 오면 N이 된다.
 * inv_dividend_sync.whole_dt: 처음부터 끝까지 읽은 마지막 때(UTC). NULL이면 다음 모으기가 처음부터 읽는다.
 */
ALTER TABLE inv_dividend_receipt
    ADD COLUMN seen_dt timestamp(6) without time zone,
    ADD COLUMN missed_dt timestamp(6) without time zone,
    ADD COLUMN gone_yn character varying(1) DEFAULT 'N' NOT NULL,
    ADD CONSTRAINT ck_inv_dividend_receipt_gone_yn CHECK (gone_yn IN ('Y', 'N'));

ALTER TABLE inv_dividend_sync
    ADD COLUMN whole_dt timestamp(6) without time zone;

-- +goose Down
/*
 * 배당 줄은 남고 표시만 사라진다. 없어진 줄로 표시했던 배당이 다시 합계에 들어가므로, 내린 뒤에는 옛 값과 고친 값이 함께 더해질 수 있다.
 */
ALTER TABLE inv_dividend_sync
    DROP COLUMN IF EXISTS whole_dt;
ALTER TABLE inv_dividend_receipt
    DROP CONSTRAINT IF EXISTS ck_inv_dividend_receipt_gone_yn,
    DROP COLUMN IF EXISTS gone_yn,
    DROP COLUMN IF EXISTS missed_dt,
    DROP COLUMN IF EXISTS seen_dt;
