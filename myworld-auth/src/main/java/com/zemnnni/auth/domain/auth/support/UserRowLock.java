/**
 * @작성자 : zemnnni
 * @파일명 : UserRowLock
 * @작성일 : 2026-12-25
 * @설명 : 리프레시 토큰을 바꾸는 일(갱신, 전체 끊기)이 쓰는 사용자 행 잠금(T-82a). 잠금을 기다리는 시간에 제한을 둔다.
 *        제한을 넘기면 UserRowLockTimeoutException(503, Retry-After)을 던지고 트랜잭션은 되돌려진다.
 *        PostgreSQL에서는 잠그는 동안만 그 트랜잭션의 lock_timeout을 둔다. 부르는 쪽의 트랜잭션 안에서 부른다.
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import jakarta.persistence.EntityManager;
import lombok.extern.slf4j.Slf4j;
import org.hibernate.Session;
import org.springframework.dao.ConcurrencyFailureException;
import org.springframework.dao.QueryTimeoutException;
import org.springframework.stereotype.Component;

import java.sql.Connection;
import java.sql.SQLException;
import java.sql.Statement;

@Slf4j
@Component
public class UserRowLock {

    /* 잠금을 기다리는 시간의 제한 */
    public static final long WAIT_LIMIT_MS = 5000;

    static final String SET_WAIT_LIMIT_SQL = "SET LOCAL lock_timeout = '" + WAIT_LIMIT_MS + "ms'";
    static final String RESET_WAIT_LIMIT_SQL = "SET LOCAL lock_timeout TO DEFAULT";
    private static final String POSTGRESQL = "PostgreSQL";

    private final RefreshTokenRepository refreshTokenRepository;
    private final EntityManager entityManager;

    public UserRowLock(final RefreshTokenRepository refreshTokenRepository, final EntityManager entityManager) {
        this.refreshTokenRepository = refreshTokenRepository;
        this.entityManager = entityManager;
    }

    public void lockUser(final String userId) {
        withWaitLimit(() -> refreshTokenRepository.lockUser(userId));
    }

    /* 토큰 주인의 사용자 행 */
    public void lockUserByTokenHash(final String tokenHash) {
        withWaitLimit(() -> refreshTokenRepository.lockUserByTokenHash(tokenHash));
    }

    private void withWaitLimit(final Runnable lock) {
        try {
            execute(SET_WAIT_LIMIT_SQL);
            lock.run();
            execute(RESET_WAIT_LIMIT_SQL);
        } catch (ConcurrencyFailureException | QueryTimeoutException e) {
            log.warn("[UserRowLock] 사용자 행 잠금을 제한 시간 안에 얻지 못함");
            throw new UserRowLockTimeoutException(e);
        }
    }

    private void execute(final String sql) {
        entityManager.unwrap(Session.class).doWork(connection -> {
            if (isPostgreSql(connection)) {
                try (Statement statement = connection.createStatement()) {
                    statement.execute(sql);
                }
            }
        });
    }

    private static boolean isPostgreSql(final Connection connection) throws SQLException {
        return POSTGRESQL.equals(connection.getMetaData().getDatabaseProductName());
    }
}
