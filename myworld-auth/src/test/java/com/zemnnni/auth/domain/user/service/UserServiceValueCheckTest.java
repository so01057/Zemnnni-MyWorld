package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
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
    private static final String[] WITH_CONTROL = {"t82\u0000", "\u0000t82", "t82\nuser", "t82\tuser", "t82\u007f", "t82\u009f"};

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

    @Test
    @DisplayName("아이디 중복 확인의 길이·문자 검사")
    void loginIdCheckShape() {
        assertRejected(() -> service.checkLoginIdExists("u".repeat(UserService.LOGIN_ID_MAX_LENGTH + 1)), AuthErrorCode.FIELD_TOO_LONG);
        for (String value : WITH_CONTROL) {
            assertRejected(() -> service.checkLoginIdExists(value), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        verifyNoInteractions(userRepository);
    }

    @Test
    @DisplayName("새 아이디로 쓸 수 없는 값은 가입과 아이디 중복 확인이 같은 오류로 조회 전에 거절한다")
    void newLoginIdRule() {
        java.util.Map<String, AuthErrorCode> rejected = java.util.Map.of(
                "abc", AuthErrorCode.FIELD_TOO_SHORT,
                "a".repeat(31), AuthErrorCode.FIELD_TOO_LONG,
                " t95user", AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED,
                "t95user ", AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED,
                "지어낸아이디", AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        rejected.forEach((value, expected) -> {
            assertRejected(() -> service.checkLoginIdExists(value), expected);
            assertRejected(() -> service.registerUser(value, "made-up", "t95"), expected);
        });
        verifyNoInteractions(userRepository, passwordEncoder);
    }

    @Test
    @DisplayName("가입의 길이·문자 검사")
    void registrationShape() {
        assertRejected(() -> service.registerUser("u".repeat(UserService.LOGIN_ID_MAX_LENGTH + 1), "made-up", "t82"),
                AuthErrorCode.FIELD_TOO_LONG);
        assertRejected(() -> service.registerUser("t82-user", "p".repeat(UserService.PASSWORD_MAX_LENGTH + 1), "t82"),
                AuthErrorCode.FIELD_TOO_LONG);
        assertRejected(() -> service.registerUser("t82-user", "made-up", "n".repeat(UserService.NICKNAME_MAX_LENGTH + 1)),
                AuthErrorCode.FIELD_TOO_LONG);
        for (String value : WITH_CONTROL) {
            assertRejected(() -> service.registerUser(value, "made-up", "t82"), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> service.registerUser("t82-user", value, "t82"), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> service.registerUser("t82-user", "made-up", value), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        verifyNoInteractions(userRepository, passwordEncoder);
    }

    @Test
    @DisplayName("아이디와 닉네임은 보이지 않는 문자를 받지 않고 비밀번호에는 이 검사를 두지 않는다")
    void invisibleCharactersInVisibleValues() {
        for (int code : new int[] {0x200B, 0x2060, 0xFEFF, 0x200E, 0x202E, 0x2066, 0x2028, 0x2029, 0xD83D}) {
            String value = "t82" + (char) code + "user";
            assertRejected(() -> service.checkLoginIdExists(value), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> service.registerUser(value, "made-up", "t82"), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> service.registerUser("t82-user", "made-up", value), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        verifyNoInteractions(userRepository, passwordEncoder);

        org.mockito.BDDMockito.given(userRepository.countByLowerLoginId("t82-user")).willReturn(1L);
        assertThatThrownBy(() -> service.registerUser("t82-user", "made" + (char) 0x200B + "up", "t82"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isNotEqualTo(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
    }

    @Test
    @DisplayName("U+200C와 U+200D는 아이디에서는 받지 않고 닉네임에서는 받는다")
    void joinersInLoginIdAndNickname() {
        String family = new String(Character.toChars(0x1F468)) + (char) 0x200D + new String(Character.toChars(0x1F469))
                + (char) 0x200D + new String(Character.toChars(0x1F467));
        for (int code : new int[] {0x200C, 0x200D}) {
            String value = "t82" + (char) code + "user";
            assertRejected(() -> service.checkLoginIdExists(value), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> service.registerUser(value, "made-up", "t82"), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        verifyNoInteractions(userRepository, passwordEncoder);

        org.mockito.BDDMockito.given(userRepository.countByLowerLoginId("t82-user")).willReturn(1L);
        for (String nickname : new String[] {family, "닉네임 " + family, "t82" + (char) 0x200C + "user"}) {
            assertRejected(() -> service.registerUser("t82-user", "made-up", nickname), AuthErrorCode.LOGIN_ID_DUPLICATED);
        }
    }

    @Test
    @DisplayName("회원 검색어의 길이·문자 검사")
    void keywordShape() {
        assertRejected(() -> service.findUsers(0, 20, "k".repeat(UserService.KEYWORD_MAX_LENGTH + 1)), AuthErrorCode.FIELD_TOO_LONG);
        assertRejected(() -> service.findUsers(0, 20, "t82\u0000"), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        verifyNoInteractions(userRepository);
    }

    @Test
    @DisplayName("가입의 닉네임은 NFC로 맞춰 저장하고, 보이는 글자가 없으면 빈 값으로 거절한다")
    void nicknameIsNormalizedBeforeSaving() {
        String filler = String.valueOf((char) 0x3164);
        assertRejected(() -> service.registerUser("t89-user", "made-up", filler), AuthErrorCode.NICKNAME_REQUIRED);
        assertRejected(() -> service.registerUser("t89-user", "made-up", "t89" + filler), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        verifyNoInteractions(userRepository, passwordEncoder);

        org.mockito.BDDMockito.given(userRepository.saveAndFlush(org.mockito.ArgumentMatchers.any())).willAnswer(call -> call.getArgument(0));
        org.mockito.BDDMockito.given(roleRepository.findByRoleName("ROLE_USER")).willReturn(java.util.Optional.of(
                com.zemnnni.auth.domain.user.entity.Role.builder().id("01hqp15role000000000000000").build()));
        String decomposed = java.text.Normalizer.normalize("홍길동", java.text.Normalizer.Form.NFD);
        org.assertj.core.api.Assertions.assertThat(service.registerUser("t89-user", "made-up", decomposed).getNickname()).isEqualTo("홍길동");
    }
}
