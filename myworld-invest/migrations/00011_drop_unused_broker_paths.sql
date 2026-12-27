-- +goose Up
/*
 * 부르지 않는 증권사(KIS, 키움)의 API 경로 줄을 지운다. 코드에서 두 증권사의 클라이언트를 없앴다.
 * 이 표에는 증권사 API의 공개 경로만 있고 사용자 데이터는 없다. 사용자가 등록한 옛 키 줄(inv_user_broker_key)은 건드리지 않는다.
 */
DELETE FROM inv_broker_api_config WHERE broker_code IN ('KIS', 'KIWOOM');

-- +goose Down
/*
 * 예전 코드가 시작할 때 넣던 KIS의 기본 줄 셋을 되돌린다. 키움의 줄은 코드가 넣은 적이 없다.
 */
INSERT INTO inv_broker_api_config (config_id, broker_code, api_type, http_method, path, description, use_yn, create_dt) VALUES
    ('01KISAPICONFIG00000000001', 'KIS', 'TOKEN', 'POST', '/oauth2/tokenP', 'KIS OAuth2 토큰 발급', 'Y', now() AT TIME ZONE 'UTC'),
    ('01KISAPICONFIG00000000002', 'KIS', 'BALANCE', 'GET', '/uapi/domestic-stock/v1/trading/inquire-balance', 'KIS 잔고 조회', 'Y', now() AT TIME ZONE 'UTC'),
    ('01KISAPICONFIG00000000003', 'KIS', 'TRANSACTIONS', 'GET', '/uapi/domestic-stock/v1/trading/inquire-daily-ccld', 'KIS 거래내역 조회', 'Y', now() AT TIME ZONE 'UTC')
ON CONFLICT DO NOTHING;
