/**
 * @작성자 : jaemin.shin
 * @파일명 : SchemaUpgradeRunner
 * @작성일 : 2026-06-16
 * @설명 : 애플리케이션 기동 시 호환성 스키마 업그레이드 수행 (idempotent)
 *         ddl-auto: update 는 컬럼 추가는 처리하지만 제약 조건 제거는 처리하지 않으므로 직접 수행.
 */
package com.zemnnni.invest.global.config;

import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.CommandLineRunner;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;

@Slf4j
@Component
public class SchemaUpgradeRunner implements CommandLineRunner {

    private final JdbcTemplate jdbcTemplate;

    public SchemaUpgradeRunner(JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
    }

    @Override
    public void run(String... args) {
        /* (userId, brokerCode) 복합 유니크 제약 제거 — 다중 계좌 허용을 위해 */
        try {
            jdbcTemplate.execute(
                "ALTER TABLE inv_user_broker_key DROP CONSTRAINT IF EXISTS uq_inv_user_broker_key_user_broker"
            );
            log.info("[SchemaUpgradeRunner] 브로커 키 다중 계좌 스키마 업그레이드 완료");
        } catch (Exception e) {
            log.warn("[SchemaUpgradeRunner] 제약 조건 제거 스킵 (이미 없거나 DB 미지원): {}", e.getMessage());
        }
    }
}
