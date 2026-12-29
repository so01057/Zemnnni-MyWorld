package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.util.YnUtils;
import jakarta.persistence.EntityManager;
import org.hibernate.Session;
import org.hibernate.jdbc.Work;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.sql.Connection;
import java.sql.DatabaseMetaData;
import java.sql.Statement;
import java.util.Optional;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.atLeastOnce;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.lenient;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : LastAdminGuardTest
 * @작성일 : 2026-12-29
 * @설명 : 마지막 관리자는 바꿀 수 없다는 규칙의 대기 제한과 꺼진 관리자의 예외를 DB 없이 본다. 값은 모두 지어낸 것이다.
 */
@ExtendWith(MockitoExtension.class)
class LastAdminGuardTest {

    private static final String USER_ID = "made-up-admin";
    private static final String ROLE_ID = "made-up-role";

    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserRoleResolver userRoleResolver;
    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private EntityManager entityManager;

    private LastAdminGuard guard;

    @BeforeEach
    void setUp() {
        guard = new LastAdminGuard(roleRepository, userRoleRepository, userRoleResolver,
                new UserRowLock(refreshTokenRepository, entityManager));
    }

    private static User admin(final String useYn) {
        return User.builder().id(USER_ID).nickname("made-up").status("ACTIVE").useYn(useYn).build();
    }

    @Test
    @DisplayName("앞에서 기다린 시간을 뺀 나머지만 기다린다")
    void waitsOnlyForTheRest(@Mock final Session session, @Mock final Connection connection,
                             @Mock final DatabaseMetaData metaData, @Mock final Statement statement) throws Exception {
        given(entityManager.unwrap(Session.class)).willReturn(session);
        doAnswer(invocation -> {
            invocation.<Work>getArgument(0).execute(connection);
            return null;
        }).when(session).doWork(any());
        given(connection.getMetaData()).willReturn(metaData);
        given(metaData.getDatabaseProductName()).willReturn("PostgreSQL");
        given(connection.createStatement()).willReturn(statement);
        given(userRoleResolver.resolvePrimaryRole(USER_ID)).willReturn("ADMIN");
        given(roleRepository.lockIdByRoleName(anyString())).willReturn(Optional.of(ROLE_ID));
        given(userRoleRepository.countOtherUsersByRoleId(eq(ROLE_ID), eq(USER_ID), anyString(), anyString())).willReturn(1L);

        guard.requireAnotherAdmin(admin(YnUtils.Y), System.nanoTime() - TimeUnit.SECONDS.toNanos(3));

        ArgumentCaptor<String> sent = ArgumentCaptor.forClass(String.class);
        verify(statement, atLeastOnce()).execute(sent.capture());
        Matcher limit = Pattern.compile("lock_timeout = '(\\d+)ms'").matcher(sent.getAllValues().get(0));
        assertThat(limit.find()).isTrue();
        assertThat(Long.parseLong(limit.group(1))).isBetween(1L, UserRowLock.WAIT_LIMIT_MS - 3000);
    }

    @Test
    @DisplayName("켜진 관리자가 없어도 이미 꺼진 관리자는 바꿀 수 있다")
    void disabledAdminCanBeChangedWithoutEnabledAdmin() {
        lenient().when(userRoleResolver.resolvePrimaryRole(USER_ID)).thenReturn("ADMIN");

        assertThatCode(() -> guard.requireAnotherAdmin(admin(YnUtils.N), System.nanoTime())).doesNotThrowAnyException();
    }
}
