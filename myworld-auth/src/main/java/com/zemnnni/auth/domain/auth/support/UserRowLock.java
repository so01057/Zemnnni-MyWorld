/**
 * @작성자 : zemnnni
 * @파일명 : UserRowLock
 * @작성일 : 2026-12-25
 * @설명 : 사용자 행 잠금(T-82a). 리프레시 토큰을 바꾸는 일(갱신, 전체 끊기), 탈퇴, 소셜 로그인과 연동, 사용자 정보를 바꾸는 일이 쓴다. 잠금을 기다리는 시간에 제한을 둔다.
 *        제한을 넘기면 UserRowLockTimeoutException(503, Retry-After)을 던지고 트랜잭션은 되돌려진다.
 *        PostgreSQL에서는 잠그는 동안만 그 트랜잭션의 lock_timeout과 statement_timeout을 둔다. statement_timeout은
 *        기다린 시간의 합을 막는다. 부르는 쪽의 트랜잭션 안에서 부른다.
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import jakarta.persistence.EntityManager;
import lombok.extern.slf4j.Slf4j;
import org.hibernate.Session;
import org.springframework.dao.ConcurrencyFailureException;
import org.springframework.dao.QueryTimeoutException;
import org.springframework.stereotype.Component;

import java.sql.Connection;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.Optional;
import java.util.concurrent.TimeUnit;
import java.util.function.Supplier;

@Slf4j
@Component
public class UserRowLock {

    /* 잠금을 기다리는 시간의 제한 */
    public static final long WAIT_LIMIT_MS = 5000;

    static final String SET_WAIT_LIMIT_SQL = setWaitLimitSql(WAIT_LIMIT_MS);
    static final String RESET_WAIT_LIMIT_SQL = "SET LOCAL lock_timeout TO DEFAULT; SET LOCAL statement_timeout TO DEFAULT";
    private static final String POSTGRESQL = "PostgreSQL";

    private final RefreshTokenRepository refreshTokenRepository;
    private final EntityManager entityManager;

    public UserRowLock(final RefreshTokenRepository refreshTokenRepository, final EntityManager entityManager) {
        this.refreshTokenRepository = refreshTokenRepository;
        this.entityManager = entityManager;
    }

    static String setWaitLimitSql(final long waitLimitMs) {
        return "SET LOCAL lock_timeout = '" + waitLimitMs + "ms'; SET LOCAL statement_timeout = '" + waitLimitMs + "ms'";
    }

    public void lockUser(final String userId) {
        lockUser(userId, WAIT_LIMIT_MS);
    }

    /* 기다리는 시간의 제한을 정해서 잠근다 */
    public void lockUser(final String userId, final long waitLimitMs) {
        withWaitLimit(waitLimitMs, () -> refreshTokenRepository.lockUser(userId));
    }

    /* 사용자 행을 잠그고, 잠근 뒤의 값으로 다시 읽은 사용자를 돌려준다. 없거나 이미 탈퇴한 사용자면 비어 있다 */
    public Optional<User> lockActiveUser(final String userId) {
        final Optional<User> locked = withWaitLimit(() -> refreshTokenRepository.lockUser(userId));
        locked.ifPresent(entityManager::refresh);
        return locked.filter(user -> !UserWithdrawalService.STATUS_DELETED.equals(user.getStatus()));
    }

    /* 토큰 주인의 사용자 행 */
    public void lockUserByTokenHash(final String tokenHash) {
        withWaitLimit(WAIT_LIMIT_MS, () -> refreshTokenRepository.lockUserByTokenHash(tokenHash));
    }

    /* 사용자 행을 잠그는 조회를 같은 대기 제한 안에서 돌리고 그 결과를 돌려준다 */
    public <T> T withWaitLimit(final Supplier<T> lock) {
        return withWaitLimit(WAIT_LIMIT_MS, lock);
    }

    /* 한 요청이 잠금을 하나 더 얻을 때 쓴다. startedAtNanos(System.nanoTime)부터 지난 시간을 뺀 나머지만 기다려, 기다린 시간의 합이 제한을 넘지 않는다 */
    public <T> T withRemainingWaitLimit(final long startedAtNanos, final Supplier<T> lock) {
        final long elapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAtNanos);
        /* 0은 제한이 없다는 뜻이라 1보다 작게 두지 않는다 */
        return withWaitLimit(Math.max(1, WAIT_LIMIT_MS - elapsedMs), lock);
    }

    private <T> T withWaitLimit(final long waitLimitMs, final Supplier<T> lock) {
        try {
            execute(setWaitLimitSql(waitLimitMs));
            final T result = lock.get();
            execute(RESET_WAIT_LIMIT_SQL);
            return result;
        } catch (ConcurrencyFailureException | QueryTimeoutException e) {
            log.warn("[UserRowLock] 잠금을 제한 시간 안에 얻지 못함");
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
