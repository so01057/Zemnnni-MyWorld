package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.security.crypto.password.PasswordEncoder;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : UserServiceValueCheckTest
 * @작성일 : 2026-12-25
 * @설명 : 아이디 중복 확인과 가입의 값 검사(T-87). 값이 빈 요청은 저장소를 부르기 전에 거절된다.
 */
@ExtendWith(MockitoExtension.class)
class UserServiceValueCheckTest {

    private static final String[] BLANKS = {null, "", "   "};

    @Mock private UserRepository userRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserPreferenceRepository userPreferenceRepository;
    @Mock private PasswordEncoder passwordEncoder;
    @Mock private UserRoleResolver userRoleResolver;

    private UserService service;

    @BeforeEach
    void setUp() {
        service = new UserService(userRepository, roleRepository, userRoleRepository, userPreferenceRepository,
                passwordEncoder, userRoleResolver);
    }

    private static void assertRejected(final Runnable call, final AuthErrorCode expected) {
        assertThatThrownBy(call::run)
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    @Test
    @DisplayName("아이디가 빈 중복 확인은 조회 전에 거절한다")
    void blankLoginIdCheckIsRejected() {
        for (String blank : BLANKS) {
            assertRejected(() -> service.checkLoginIdExists(blank), AuthErrorCode.REQUIRED_FIELD_MISSING);
        }
        verifyNoInteractions(userRepository);
    }

    @Test
    @DisplayName("아이디·비밀번호·닉네임이 빈 가입은 조회 전에 거절한다")
    void blankRegistrationIsRejected() {
        for (String blank : BLANKS) {
            assertRejected(() -> service.registerUser(blank, "made-up", "t87"), AuthErrorCode.REQUIRED_FIELD_MISSING);
            assertRejected(() -> service.registerUser("t87-user", blank, "t87"), AuthErrorCode.REQUIRED_FIELD_MISSING);
            assertRejected(() -> service.registerUser("t87-user", "made-up", blank), AuthErrorCode.NICKNAME_REQUIRED);
        }
        verifyNoInteractions(userRepository, passwordEncoder);
    }
}
