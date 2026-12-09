-- +goose Up
-- Flyway V4__indexes_foreign_keys_constraint_names.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * portfolio V4 (DM-1 2단계). API는 바뀌지 않는다.
 *  1. 화면 조회가 거르는 컬럼에 인덱스
 *  2. 외래 키: 포트폴리오 링크 → 포트폴리오, 코드 → 코드 그룹.
 *     포트폴리오 삭제는 링크를 먼저 지우므로 ON DELETE는 기본값. 그 전에 지워진 포트폴리오에 남은 링크를 정리한다
 *     그룹이 없는 코드는 운영 데이터라 지우지 않고, 있으면 어떤 값인지 알리고 멈춘다
 *     등급(grade, required_grade)은 관리자가 등급을 지울 수 있어 외래 키를 걸지 않는다
 *  3. Hibernate가 자동으로 이름 붙인 유니크 제약을 규칙대로 이름 변경
 */

/* 1. 인덱스 */
CREATE INDEX idx_pf_portfolios_user_id ON pf_portfolios (user_id);
CREATE INDEX idx_pf_portfolio_link_portfolio_id ON pf_portfolio_link (portfolio_id);
CREATE INDEX idx_pf_sync_history_user_id ON pf_sync_history (user_id);

/* 2. 외래 키 */
DELETE FROM pf_portfolio_link l WHERE NOT EXISTS (SELECT 1 FROM pf_portfolios p WHERE p.id = l.portfolio_id);

-- +goose StatementBegin
DO $$
DECLARE
    orphan text;
BEGIN
    SELECT string_agg(DISTINCT c.group_code, ', ') INTO orphan
    FROM pf_code c WHERE NOT EXISTS (SELECT 1 FROM pf_code_group g WHERE g.group_code = c.group_code);
    IF orphan IS NOT NULL THEN
        RAISE EXCEPTION 'V4: pf_code 에 그룹이 없는 group_code 가 있다(%). 그룹을 만들거나 코드를 정리한 뒤 다시 배포한다', orphan;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE pf_portfolio_link
    ADD CONSTRAINT fk_pf_portfolio_link_portfolio_id FOREIGN KEY (portfolio_id) REFERENCES pf_portfolios (id);

/* 3. 제약 이름. 외래 키가 참조하기 전에 이름을 바꾼다 */
-- +goose StatementBegin
DO $$
DECLARE
    target record;
    c text;
BEGIN
    FOR target IN
        SELECT * FROM (VALUES
            ('pf_code_group', 'group_code', 'uq_pf_code_group_group_code'),
            ('pf_tech_stacks', 'code', 'uq_pf_tech_stacks_code')
        ) AS t(tbl, col, new_name)
    LOOP
        SELECT con.conname INTO c
        FROM pg_constraint con
        JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = con.conkey[1]
        WHERE con.conrelid = target.tbl::regclass AND con.contype = 'u'
          AND array_length(con.conkey, 1) = 1 AND att.attname = target.col;
        IF c IS NOT NULL AND c <> target.new_name THEN
            EXECUTE format('ALTER TABLE %I RENAME CONSTRAINT %I TO %I', target.tbl, c, target.new_name);
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE pf_code
    ADD CONSTRAINT fk_pf_code_group_code FOREIGN KEY (group_code) REFERENCES pf_code_group (group_code);
