/*
 * auth V5. 계정 설정의 테마를 Y/N(dark_mode_yn)에서 세 값(SYSTEM, LIGHT, DARK)으로 넓힌다.
 *  1. auth 첫 코드 테이블: auth_code_group, auth_code (principle-codes-in-tables)
 *  2. THEME_MODE 그룹과 코드 세 개 시드
 *  3. auth_user_preferences.theme_mode_cd 추가. 기존 행은 dark_mode_yn Y → DARK, N → SYSTEM
 *  4. 코드 테이블에 외래 키로 묶는다. auth_code의 유니크 키가 (group_code, code)라서
 *     그룹 값이 늘 'THEME_MODE'인 생성 컬럼 theme_mode_grp_cd를 두고 두 컬럼으로 참조한다
 *  dark_mode_yn은 옮기는 동안 남겨 두고 서비스가 theme_mode_cd에 맞춰 함께 쓴다. 삭제는 다음 버전에서 한다
 */

/* 1. 코드 테이블 */
CREATE TABLE auth_code_group (
    id character varying(26) NOT NULL,
    group_code character varying(50) NOT NULL,
    group_name character varying(100) NOT NULL,
    use_yn character varying(1) NOT NULL DEFAULT 'Y',
    creator character varying(50),
    create_dt timestamp(6) without time zone,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_auth_code_group PRIMARY KEY (id),
    CONSTRAINT uq_auth_code_group_group_code UNIQUE (group_code)
);

CREATE TABLE auth_code (
    id character varying(26) NOT NULL,
    group_code character varying(50) NOT NULL,
    code character varying(50) NOT NULL,
    code_name character varying(100) NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    etc_yn character varying(1) NOT NULL DEFAULT 'N',
    use_yn character varying(1) NOT NULL DEFAULT 'Y',
    ext_json text,
    creator character varying(50),
    create_dt timestamp(6) without time zone,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_auth_code PRIMARY KEY (id),
    CONSTRAINT uq_auth_code_group_code_code UNIQUE (group_code, code),
    CONSTRAINT fk_auth_code_auth_code_group_group_code FOREIGN KEY (group_code) REFERENCES auth_code_group (group_code)
);

/* 2. THEME_MODE 시드 */
INSERT INTO auth_code_group (id, group_code, group_name, use_yn, creator, create_dt, modifier, modify_dt)
VALUES ('01kcthememodegroup00000000', 'THEME_MODE', '화면 테마', 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP)
ON CONFLICT (group_code) DO NOTHING;

INSERT INTO auth_code (id, group_code, code, code_name, sort_order, etc_yn, use_yn, creator, create_dt, modifier, modify_dt)
VALUES
    ('01kcthememodesystem0000000', 'THEME_MODE', 'SYSTEM', '기기 설정 따름', 1, 'N', 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01kcthememodelight00000000', 'THEME_MODE', 'LIGHT', '밝게', 2, 'N', 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01kcthememodedark000000000', 'THEME_MODE', 'DARK', '어둡게', 3, 'N', 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP)
ON CONFLICT (group_code, code) DO NOTHING;

/* 3. 새 컬럼과 기존 데이터 이전 */
ALTER TABLE auth_user_preferences ADD COLUMN theme_mode_cd character varying(50) NOT NULL DEFAULT 'SYSTEM';
UPDATE auth_user_preferences SET theme_mode_cd = CASE WHEN dark_mode_yn = 'Y' THEN 'DARK' ELSE 'SYSTEM' END;

/* 4. 코드 테이블 참조 */
ALTER TABLE auth_user_preferences
    ADD COLUMN theme_mode_grp_cd character varying(50) GENERATED ALWAYS AS ('THEME_MODE') STORED;
ALTER TABLE auth_user_preferences
    ADD CONSTRAINT fk_auth_user_preferences_auth_code_theme_mode_cd
    FOREIGN KEY (theme_mode_grp_cd, theme_mode_cd) REFERENCES auth_code (group_code, code);
