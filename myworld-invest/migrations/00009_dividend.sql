-- +goose Up
/*
 * 받은 배당(inv_dividend_receipt)과 모은 기록(inv_dividend_sync)을 만들고, 직접 입력 종목에 연간 주당 배당금 칸을 더한다.
 *
 * inv_dividend_receipt: 토스 거래내역의 배당(DIVIDEND) 한 줄이 한 줄이다.
 *   - toss_tx_key: 토스는 거래 식별자를 주지 않는다. 계좌와 거래 내용의 sha256에 "-<내용이 같은 줄 가운데 몇 번째>"를 붙여
 *     만든다. 사용자 안에서 유일해 같은 배당이 두 번 들어가지 않는다.
 *   - account_ref: 계좌를 가리키는 sha256(accountSeq와 계좌번호 끝 네 자리). 키를 지우고 다시 등록해도 같다. 계좌번호는 두지 않는다.
 *   - broker_key_id: 처음 모은 키. 키를 지워도 받은 배당은 남으므로 외래 키를 걸지 않는다. 탈퇴하면 줄을 지운다.
 *   - pay_date: 토스가 처리한 날(KST). gross_amount 세전, tax_amount 세금, net_amount 정산(세후) 금액, 통화는 currency.
 *   - cancel_yn: 취소된 배당과 취소 줄은 Y 이고 합계에 넣지 않는다.
 * inv_dividend_sync: 키와 계좌마다 마지막으로 끝까지 모은 때(collected_dt, UTC). 줄이 없으면 처음부터 모은다.
 * inv_manual_holding.dividend_per_share: 사용자가 적는 연간 주당 배당금(종목 통화), 없으면 NULL.
 */
CREATE TABLE inv_dividend_receipt (
    id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL,
    broker_code character varying(20) NOT NULL,
    broker_key_id character varying(26) NOT NULL,
    account_ref character varying(64) NOT NULL,
    toss_tx_key character varying(80) NOT NULL,
    stock_code character varying(50) NOT NULL,
    pay_date date NOT NULL,
    currency character varying(3) NOT NULL,
    gross_amount numeric(24,8),
    tax_amount numeric(24,8),
    net_amount numeric(24,8),
    cancel_yn character varying(1) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    CONSTRAINT inv_dividend_receipt_pkey PRIMARY KEY (id),
    CONSTRAINT uq_inv_dividend_receipt_user_tx UNIQUE (user_id, toss_tx_key),
    CONSTRAINT ck_inv_dividend_receipt_cancel_yn CHECK (cancel_yn IN ('Y', 'N'))
);

CREATE INDEX idx_inv_dividend_receipt_user_pay_date ON inv_dividend_receipt (user_id, pay_date DESC, id DESC);

CREATE TABLE inv_dividend_sync (
    broker_key_id character varying(26) NOT NULL,
    account_ref character varying(64) NOT NULL,
    user_id character varying(26) NOT NULL,
    collected_dt timestamp(6) without time zone NOT NULL,
    CONSTRAINT inv_dividend_sync_pkey PRIMARY KEY (broker_key_id, account_ref)
);

CREATE INDEX idx_inv_dividend_sync_user_id ON inv_dividend_sync (user_id);

ALTER TABLE inv_manual_holding
    ADD COLUMN dividend_per_share numeric(24,8),
    ADD CONSTRAINT ck_inv_manual_holding_dividend_per_share CHECK (dividend_per_share >= 0);

-- +goose Down
/*
 * 받은 배당은 토스에서 다시 모을 수 있지만(지운 키의 것은 못 모은다), 사용자가 적은 주당 배당금은 사라진다. 내리기 전에 덤프를 뜬다.
 */
ALTER TABLE inv_manual_holding
    DROP CONSTRAINT IF EXISTS ck_inv_manual_holding_dividend_per_share,
    DROP COLUMN IF EXISTS dividend_per_share;
DROP TABLE IF EXISTS inv_dividend_sync;
DROP TABLE IF EXISTS inv_dividend_receipt;
