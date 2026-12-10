-- +goose Up
-- Flyway V5__grade_foreign_keys.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * invest V5 (DM-1 2단계). 정회원 등급과 접근 정책의 요구 등급이 등급 마스터에 있는 값만 쓰게 외래 키를 건다.
 * 등급 삭제 API가 사용 중인 등급을 먼저 막으므로(COMMON110) 이 외래 키는 그 뒤의 안전장치다.
 * 정회원 기본 등급 MEMBER(가장 낮은 등급, priority 1)가 마스터에 없으면 먼저 넣는다. 없으면 빈 DB에서 정회원 가입이 외래 키에 걸린다.
 * 마스터에 없는 등급을 쓰는 행이 있으면 회원·정책 데이터라 지우지 않고, 어떤 값인지 알리고 멈춘다.
 */
INSERT INTO inv_grade_master (grade_code, grade_name, priority, use_yn, creator, create_dt, modifier, modify_dt)
SELECT 'MEMBER', '정회원', 1, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP
WHERE NOT EXISTS (SELECT 1 FROM inv_grade_master WHERE grade_code = 'MEMBER');

-- +goose StatementBegin
DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(DISTINCT g, ', ') INTO missing
    FROM (
        SELECT grade AS g FROM inv_service_member
        UNION ALL
        SELECT required_grade FROM inv_access_policy WHERE required_grade IS NOT NULL
    ) used
    WHERE NOT EXISTS (SELECT 1 FROM inv_grade_master m WHERE m.grade_code = used.g);
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'V5: 등급 마스터에 없는 등급을 쓰는 정회원·접근 정책이 있다(%). 등급을 만들거나 값을 고친 뒤 다시 배포한다', missing;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE inv_service_member
    ADD CONSTRAINT fk_inv_service_member_grade FOREIGN KEY (grade) REFERENCES inv_grade_master (grade_code);
ALTER TABLE inv_access_policy
    ADD CONSTRAINT fk_inv_access_policy_required_grade FOREIGN KEY (required_grade) REFERENCES inv_grade_master (grade_code);
