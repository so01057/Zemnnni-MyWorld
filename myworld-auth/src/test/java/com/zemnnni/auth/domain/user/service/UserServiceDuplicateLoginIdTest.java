package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.hibernate.exception.ConstraintViolationException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.sql.SQLException;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : UserServiceDuplicateLoginIdTest
 * @작성일 : 2026-12-26
 * @설명 : 같은 아이디의 가입이 동시에 와 저장할 때 제약에 걸리는 경우(T-114). 아이디 제약만 AUTH010이고 다른 위반은 그대로 올린다.
 */
@ExtendWith(MockitoExtension.class)
class UserServiceDuplicateLoginIdTest {

    @Mock private UserRepository userRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserPreferenceRepository userPreferenceRepository;
    @Mock private PasswordEncoder passwordEncoder;
    @Mock private UserRoleResolver userRoleResolver;

    @Mock private UserRowLock userRowLock;
    @Mock private LastAdminGuard lastAdminGuard;
    @Mock private LogoutTimeRecorder logoutTimeRecorder;
    @Mock private ApiKeyService apiKeyService;

    private UserService service;

    @BeforeEach
    void setUp() {
        service = new UserService(userRepository, roleRepository, userRoleRepository, userPreferenceRepository,
                passwordEncoder, userRoleResolver, userRowLock, lastAdminGuard, logoutTimeRecorder, apiKeyService);
    }

    private static DataIntegrityViolationException violation(final String constraint) {
        return new DataIntegrityViolationException("made-up",
                new ConstraintViolationException("made-up", new SQLException("made-up"), constraint));
    }

    @Test
    @DisplayName("아이디 unique 제약에 걸리면 LOGIN_ID_DUPLICATED이고 역할·설정은 저장하지 않는다")
    void loginIdConstraintIsDuplicate() {
        given(userRepository.saveAndFlush(any(User.class))).willThrow(violation("uq_auth_users_login_id"));

        assertThatThrownBy(() -> service.registerUser("t114-user", "made-up", "t114"))
                .isInstanceOf(ZemnnniException.class)
                .hasNoCause()
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.LOGIN_ID_DUPLICATED);
        verifyNoInteractions(userRoleRepository, userPreferenceRepository);
    }

    @Test
    @DisplayName("다른 제약 위반이나 이름을 모르는 위반은 바꾸지 않는다")
    void otherViolationsAreRethrown() {
        for (DataIntegrityViolationException thrown : new DataIntegrityViolationException[] {
                violation("uq_auth_users_email"), violation(null), new DataIntegrityViolationException("made-up")}) {
            /* 앞에서 정한 예외가 다시 정할 때 던져지지 않게 willThrow를 앞에 둔다 */
            willThrow(thrown).given(userRepository).saveAndFlush(any(User.class));

            assertThatThrownBy(() -> service.registerUser("t114-user", "made-up", "t114")).isSameAs(thrown);
        }
        verifyNoInteractions(userRoleRepository, userPreferenceRepository);
    }
}
