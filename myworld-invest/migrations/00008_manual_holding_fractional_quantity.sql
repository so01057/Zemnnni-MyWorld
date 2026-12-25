-- +goose Up
/*
 * 직접 입력한 보유 종목의 수량이 소수점 주식(0.25주)을 담게 한다.
 *   - quantity: bigint → numeric(24,8). 평균단가(avg_price)와 같은 꼴이다. 있던 정수 값은 그대로 옮겨진다(3 → 3.00000000).
 *   - ck_inv_manual_holding_quantity(quantity > 0)는 그대로 남아 0과 음수를 막는다.
 * 다른 칸과 다른 테이블은 건드리지 않는다.
 */
ALTER TABLE inv_manual_holding ALTER COLUMN quantity TYPE numeric(24,8);

-- +goose Down
/*
 * 정수 칸으로 되돌린다. 소수 수량이 든 줄이 하나라도 있으면 값을 바꾸지 않고 멈춘다: 0.25주를 0주나 1주로 바꿔 적는 것은
 * 사용자가 적은 값을 잃는 일이라, 그 줄을 먼저 고치거나 지운 뒤 다시 내린다.
 */
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM inv_manual_holding WHERE quantity <> trunc(quantity)) THEN
        RAISE EXCEPTION 'inv_manual_holding has fractional quantities: make those rows whole numbers before this down';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE inv_manual_holding ALTER COLUMN quantity TYPE bigint;
