-- +goose Up
/*
 * 직접 입력한 보유 종목. 증권사 키 없이 사용자가 종목·수량·평균단가를 적어 두면 대시보드가 증권사 계좌와 함께 합친다.
 *   - id: ULID. user_id: 주인. account_label: 사용자가 적는 묶음 이름(1~20자), 대시보드에서 계좌 하나처럼 보인다.
 *   - stock_code: 종목 마스터에 있는 코드만. 마스터는 행을 지우지 않고 use_yn 만 바꾸므로 외래 키를 건다.
 *   - quantity: 양의 정수. avg_price: 종목 통화 기준 평균단가, 0 초과.
 *   - use_yn: 지우면 N. 같은 사용자·묶음·종목은 쓰는 줄(Y) 가운데 하나뿐이라, 지운 뒤 다시 적을 수 있다.
 *   - create_dt, modify_dt: 다른 inv_ 테이블처럼 timestamp(6) without time zone, UTC 벽시계. creator, modifier: 적은 사용자 id.
 * 기존 테이블은 건드리지 않는다.
 */
CREATE TABLE inv_manual_holding (
    id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL,
    account_label character varying(20) NOT NULL,
    stock_code character varying(20) NOT NULL,
    quantity bigint NOT NULL,
    avg_price numeric(24,8) NOT NULL,
    memo character varying(100),
    use_yn character varying(1) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    creator character varying(50),
    modify_dt timestamp(6) without time zone,
    modifier character varying(50),
    CONSTRAINT inv_manual_holding_pkey PRIMARY KEY (id),
    CONSTRAINT ck_inv_manual_holding_quantity CHECK (quantity > 0),
    CONSTRAINT ck_inv_manual_holding_avg_price CHECK (avg_price > 0),
    CONSTRAINT ck_inv_manual_holding_use_yn CHECK (use_yn IN ('Y', 'N')),
    CONSTRAINT fk_inv_manual_holding_stock_code FOREIGN KEY (stock_code) REFERENCES inv_stock_master (stock_code)
);

CREATE UNIQUE INDEX uq_inv_manual_holding_user_label_stock
    ON inv_manual_holding (user_id, account_label, stock_code) WHERE use_yn = 'Y';

-- +goose Down
DROP TABLE IF EXISTS inv_manual_holding;
