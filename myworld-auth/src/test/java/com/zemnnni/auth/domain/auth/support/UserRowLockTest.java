package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import jakarta.persistence.EntityManager;
import org.hibernate.Session;
import org.hibernate.jdbc.Work;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.dao.CannotAcquireLockException;
import org.springframework.http.HttpHeaders;

import java.sql.Connection;
import java.sql.DatabaseMetaData;
import java.sql.Statement;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : UserRowLockTest
 * @작성일 : 2026-12-25
 * @설명 : 사용자 행 잠금의 대기 제한(T-82a). DB 없이, 잠그는 앞뒤로 보내는 문장과 제한을 넘겼을 때의 예외를 본다.
 */
@ExtendWith(MockitoExtension.class)
class UserRowLockTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private EntityManager entityManager;
    @Mock private Session session;
    @Mock private Connection connection;
    @Mock private DatabaseMetaData metaData;
    @Mock private Statement statement;

    private UserRowLock userRowLock;

    @BeforeEach
    void setUp() throws Exception {
        given(entityManager.unwrap(Session.class)).willReturn(session);
        doAnswer(invocation -> {
            invocation.<Work>getArgument(0).execute(connection);
            return null;
        }).when(session).doWork(any());
        given(connection.getMetaData()).willReturn(metaData);
        userRowLock = new UserRowLock(refreshTokenRepository, entityManager);
    }

    @Test
    @DisplayName("PostgreSQL에서는 잠그는 동안만 대기 제한을 둔다")
    void waitLimitAroundLock() throws Exception {
        given(metaData.getDatabaseProductName()).willReturn("PostgreSQL");
        given(connection.createStatement()).willReturn(statement);

        userRowLock.lockUser(USER_ID);
        userRowLock.lockUserByTokenHash("hash");

        InOrder order = inOrder(statement, refreshTokenRepository);
        order.verify(statement).execute(UserRowLock.SET_WAIT_LIMIT_SQL);
        order.verify(refreshTokenRepository).lockUser(USER_ID);
        order.verify(statement).execute(UserRowLock.RESET_WAIT_LIMIT_SQL);
        order.verify(statement).execute(UserRowLock.SET_WAIT_LIMIT_SQL);
        order.verify(refreshTokenRepository).lockUserByTokenHash("hash");
        order.verify(statement).execute(UserRowLock.RESET_WAIT_LIMIT_SQL);
        assertThat(UserRowLock.SET_WAIT_LIMIT_SQL)
                .contains("lock_timeout = '" + UserRowLock.WAIT_LIMIT_MS + "ms'")
                .contains("statement_timeout = '" + UserRowLock.WAIT_LIMIT_MS + "ms'");
    }

    @Test
    @DisplayName("대기 제한을 정해서 잠그면 그 값을 보내고, 잠그는 조회의 결과는 그대로 돌려준다")
    void givenWaitLimitAndLockResult() throws Exception {
        given(metaData.getDatabaseProductName()).willReturn("PostgreSQL");
        given(connection.createStatement()).willReturn(statement);

        userRowLock.lockUser(USER_ID, 1234);
        String result = userRowLock.withWaitLimit(() -> "locked-row");

        InOrder order = inOrder(statement, refreshTokenRepository);
        order.verify(statement).execute(UserRowLock.setWaitLimitSql(1234));
        order.verify(refreshTokenRepository).lockUser(USER_ID);
        order.verify(statement).execute(UserRowLock.RESET_WAIT_LIMIT_SQL);
        order.verify(statement).execute(UserRowLock.SET_WAIT_LIMIT_SQL);
        order.verify(statement).execute(UserRowLock.RESET_WAIT_LIMIT_SQL);
        assertThat(result).isEqualTo("locked-row");
        assertThat(UserRowLock.setWaitLimitSql(1234)).contains("1234ms");
    }

    @Test
    @DisplayName("앞서 기다린 시간을 빼고 남은 만큼만 기다리고, 다 썼으면 가장 짧게 기다린다")
    void remainingWaitLimit() throws Exception {
        given(metaData.getDatabaseProductName()).willReturn("PostgreSQL");
        given(connection.createStatement()).willReturn(statement);

        userRowLock.withRemainingWaitLimit(System.nanoTime() - TimeUnit.SECONDS.toNanos(60), () -> "locked-row");
        userRowLock.withRemainingWaitLimit(System.nanoTime() - TimeUnit.SECONDS.toNanos(3), () -> "locked-row");

        ArgumentCaptor<String> sent = ArgumentCaptor.forClass(String.class);
        verify(statement, times(4)).execute(sent.capture());
        assertThat(sent.getAllValues().get(0)).isEqualTo(UserRowLock.setWaitLimitSql(1));
        Matcher limit = Pattern.compile("lock_timeout = '(\\d+)ms'").matcher(sent.getAllValues().get(2));
        assertThat(limit.find()).isTrue();
        assertThat(Long.parseLong(limit.group(1))).isBetween(1L, UserRowLock.WAIT_LIMIT_MS - 3000);
    }

    @Test
    @DisplayName("다른 DB에는 대기 제한 문장을 보내지 않는다")
    void noStatementOnOtherDatabase() throws Exception {
        given(metaData.getDatabaseProductName()).willReturn("H2");

        userRowLock.lockUser(USER_ID);

        verify(connection, never()).createStatement();
        verify(refreshTokenRepository).lockUser(USER_ID);
    }

    @Test
    @DisplayName("잠금을 얻지 못하면 503과 Retry-After로 답할 예외를 던진다")
    void lockFailureBecomesBusy() throws Exception {
        given(metaData.getDatabaseProductName()).willReturn("PostgreSQL");
        given(connection.createStatement()).willReturn(statement);
        given(refreshTokenRepository.lockUser(USER_ID)).willThrow(new CannotAcquireLockException("made-up"));

        assertThatThrownBy(() -> userRowLock.lockUser(USER_ID))
                .isInstanceOf(UserRowLockTimeoutException.class)
                .satisfies(e -> {
                    ZemnnniException ze = (ZemnnniException) e;
                    assertThat(ze.getErrorCode()).isEqualTo(AuthErrorCode.SESSION_BUSY);
                    assertThat(ze.getStatusCode().value()).isEqualTo(503);
                    assertThat(ze.getHeaders().getFirst(HttpHeaders.RETRY_AFTER))
                            .isEqualTo(String.valueOf(UserRowLockTimeoutException.RETRY_AFTER_SECONDS));
                });
        verify(statement, never()).execute(UserRowLock.RESET_WAIT_LIMIT_SQL);
        verify(statement).execute(anyString());
    }
}
