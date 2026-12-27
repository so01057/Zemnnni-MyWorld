package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserOauth;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import org.assertj.core.api.ThrowableAssert.ThrowingCallable;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.dao.DataIntegrityViolationException;

import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.Callable;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Supplier;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.lenient;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인 확인·가입 로직 — 브라우저에 묶인 대기 정보만 통함, 이미 이어진 계정만 로그인, 같은 이메일은 잇지 않음,
 *         확인된 이메일만 저장, 같은 토큰은 한 번만 쓰임 (A-5d, T-66a),
 *         양쪽 다 확인된 이메일이면 확인 뒤에만 이음, 같은 소셜 계정의 동시 가입은 409,
 *         이어진 소셜 계정 로그인 때 확인된 같은 이메일이면 표식을 올림 (T-66b)
 */
@ExtendWith({MockitoExtension.class, OutputCaptureExtension.class})
class OAuthPendingServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final String EMAIL = "hong@example.com";
    private static final String NOT_COMPARABLE_EMAIL = "홍길동@example.com";

    @Mock private UserRepository userRepository;
    @Mock private UserOauthRepository userOauthRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private RefreshTokenService refreshTokenService;
    @Mock private UserRoleResolver userRoleResolver;
    @Mock private UserRowLock userRowLock;

    private OAuthPendingStore store;
    private OAuthPendingService service;

    /* 콜백이 끝난 상태: 대기 정보가 저장되고 브라우저에 묶였다 */
    private record Pending(String token, String browserKey) {
    }

    @BeforeEach
    void setUp() {
        store = new OAuthPendingStore();
        service = new OAuthPendingService(store, userRepository, userOauthRepository, roleRepository,
                userRoleRepository, refreshTokenService, userRoleResolver, userRowLock);
        lenient().when(userRowLock.withWaitLimit(any()))
                .thenAnswer(invocation -> invocation.<Supplier<?>>getArgument(0).get());
    }

    private Pending pending(final PendingEntry entry) {
        String token = store.save(entry);
        return new Pending(token, store.bindBrowser(token));
    }

    private Pending existing() {
        return pending(store.buildExisting(USER_ID, "KAKAO", "kakao-1", EMAIL, true, "홍길동"));
    }

    private Pending fresh(final String email, final boolean emailVerified) {
        return pending(store.buildNew("KAKAO", "kakao-1", email, emailVerified, "홍길동"));
    }

    private Pending emailInUse(final boolean emailVerified) {
        return pending(store.buildEmailInUse("KAKAO", "kakao-1", EMAIL, emailVerified, "홍길동"));
    }

    private static OAuthRegisterRequest registerRequest(final String token, final String nickname) {
        OAuthRegisterRequest request = new OAuthRegisterRequest();
        request.setToken(token);
        request.setNickname(nickname);
        return request;
    }

    private static void assertCode(final ThrowingCallable call, final AuthErrorCode code) {
        assertThatThrownBy(call)
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(code);
    }

    @Test
    @DisplayName("가입 닉네임의 길이·문자 검사")
    void registerNicknameShape() {
        Pending p = fresh(null, false);

        assertCode(() -> service.register(registerRequest(p.token(), "가".repeat(51)), p.browserKey()), AuthErrorCode.FIELD_TOO_LONG);
        assertCode(() -> service.register(registerRequest(p.token(), "닉\u0000네임"), p.browserKey()), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertCode(() -> service.register(registerRequest(p.token(), "닉\n네임"), p.browserKey()), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertCode(() -> service.register(registerRequest(p.token(), "닉" + (char) 0x200B + "네임"), p.browserKey()), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertCode(() -> service.register(registerRequest(p.token(), "닉" + (char) 0x202E + "네임"), p.browserKey()), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        verifyNoInteractions(userRepository, userOauthRepository, refreshTokenService);
        assertThat(store.get(p.token(), p.browserKey())).isNotNull();
    }

    @Test
    @DisplayName("가입 닉네임은 U+200D로 이은 이모지를 받는다")
    void registerNicknameAcceptsJoinedEmoji() {
        String family = new String(Character.toChars(0x1F468)) + (char) 0x200D + new String(Character.toChars(0x1F469))
                + (char) 0x200D + new String(Character.toChars(0x1F467));
        Pending p = fresh(EMAIL, true);
        givenRegisterable();
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());

        OAuthPendingService.OAuthLoginResult result = service.register(registerRequest(p.token(), "닉네임 " + family), p.browserKey());

        assertThat(result.body().getUser().getNickname()).isEqualTo("닉네임 " + family);
    }

    @Test
    @DisplayName("계정 id가 빈 대기 정보는 조회 전에 거절한다")
    void confirmRejectsEntryWithoutUserId() {
        Pending existing = pending(store.buildExisting(null, "KAKAO", "kakao-1", EMAIL, true, "홍길동"));
        Pending link = pending(store.buildLink(" ", "KAKAO", "kakao-1", EMAIL, "홍길동"));
        Pending noUid = pending(store.buildExisting(USER_ID, "KAKAO", "", EMAIL, true, "홍길동"));

        assertCode(() -> service.confirm(existing.token(), existing.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(link.token(), link.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(noUid.token(), noUid.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        org.mockito.Mockito.verifyNoInteractions(userRepository, userOauthRepository);
    }

    private void givenLinkedActiveUser() {
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).nickname("홍길동").useYn("Y").build()));
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1"))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("KAKAO").providerUid("kakao-1").build()));
        lenient().when(userRoleResolver.resolvePrimaryRole(USER_ID)).thenReturn("USER");
        lenient().when(refreshTokenService.issue(USER_ID)).thenReturn("refresh-raw");
    }

    private void givenRegisterable() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());
        given(roleRepository.findByRoleName(any())).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");
    }

    @Test
    @DisplayName("대기 정보는 이메일을 가려서 보여 준다")
    void pendingShowsMaskedEmail() {
        Pending p = fresh(EMAIL, true);

        OAuthPendingResponse response = service.getPending(p.token(), p.browserKey());

        assertThat(response.status()).isEqualTo("new");
        assertThat(response.email()).isEqualTo("h***@example.com");
        assertThat(response.nickname()).isEqualTo("홍길동");
    }

    @Test
    @DisplayName("없는 토큰, 쿠키가 없는 요청, 틀린 쿠키는 조회·확인·가입 모두 같은 OAUTH_SESSION_EXPIRED다")
    void tokenAloneIsNotEnough() {
        Pending mine = existing();
        Pending other = fresh(EMAIL, true);

        for (String key : new String[] {null, "", "wrong", other.browserKey()}) {
            assertCode(() -> service.getPending(mine.token(), key), AuthErrorCode.OAUTH_SESSION_EXPIRED);
            assertCode(() -> service.confirm(mine.token(), key), AuthErrorCode.OAUTH_SESSION_EXPIRED);
            assertCode(() -> service.register(registerRequest(mine.token(), "닉네임"), key), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        assertCode(() -> service.getPending("no-such-token", mine.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm("no-such-token", mine.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.register(registerRequest("no-such-token", "닉네임"), mine.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);

        verifyNoInteractions(userRepository, userOauthRepository, refreshTokenService);
        assertThat(store.get(mine.token(), mine.browserKey())).isNotNull();
    }

    @Test
    @DisplayName("이미 이어진 소셜 계정은 로그인된다: 연동을 새로 만들지 않고, 대기 정보를 지우고, 토큰을 발급한다")
    void confirmLinkedAccount() {
        /* given */
        Pending p = existing();
        givenLinkedActiveUser();

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

        /* then */
        verify(userOauthRepository, never()).saveAndFlush(any());
        assertThat(store.get(p.token(), p.browserKey())).isNull();
        assertThat(result.refreshToken()).isEqualTo("refresh-raw");
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        assertThat(result.body().getUser().getId()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("이미 쓴 토큰으로 다시 확인하면 OAUTH_SESSION_EXPIRED")
    void confirmTwice() {
        Pending p = existing();
        givenLinkedActiveUser();
        service.confirm(p.token(), p.browserKey());

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        verify(refreshTokenService, times(1)).issue(USER_ID);
    }

    @Test
    @DisplayName("같은 토큰으로 동시에 확인해도 하나만 로그인된다")
    void concurrentConfirmLogsInOnce() throws Exception {
        givenLinkedActiveUser();
        int threads = 8;
        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            int rounds = 50;
            for (int round = 0; round < rounds; round++) {
                Pending p = existing();
                CountDownLatch start = new CountDownLatch(1);
                List<Future<Boolean>> results = new ArrayList<>();
                for (int i = 0; i < threads; i++) {
                    Callable<Boolean> task = () -> {
                        start.await();
                        try {
                            service.confirm(p.token(), p.browserKey());
                            return true;
                        } catch (ZemnnniException e) {
                            assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_SESSION_EXPIRED);
                            return false;
                        }
                    };
                    results.add(pool.submit(task));
                }
                start.countDown();

                int succeeded = 0;
                for (Future<Boolean> result : results) {
                    if (result.get()) succeeded++;
                }
                assertThat(succeeded).isEqualTo(1);
            }
            verify(refreshTokenService, times(rounds)).issue(USER_ID);
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("같은 토큰으로 동시에 가입해도 계정은 하나만 만들어진다")
    void concurrentRegisterCreatesOneAccount() throws Exception {
        givenRegisterable();
        Pending p = fresh("", false);
        int threads = 8;
        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Boolean>> results = new ArrayList<>();
            for (int i = 0; i < threads; i++) {
                Callable<Boolean> task = () -> {
                    start.await();
                    try {
                        service.register(registerRequest(p.token(), "닉네임"), p.browserKey());
                        return true;
                    } catch (ZemnnniException e) {
                        assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_SESSION_EXPIRED);
                        return false;
                    }
                };
                results.add(pool.submit(task));
            }
            start.countDown();

            int succeeded = 0;
            for (Future<Boolean> result : results) {
                if (result.get()) succeeded++;
            }
            assertThat(succeeded).isEqualTo(1);
            verify(userRepository, times(1)).saveAndFlush(any(User.class));
        } finally {
            pool.shutdownNow();
        }
    }

    /* DB의 unique 제약을 흉내 낸다: 같은 이메일의 첫 insert만 되고 나머지는 제약 위반이다 */
    private static DataIntegrityViolationException uniqueViolation(final String constraintName) {
        return new DataIntegrityViolationException("could not execute statement",
                new org.hibernate.exception.ConstraintViolationException("duplicate key",
                        new java.sql.SQLException("duplicate key value violates unique constraint", "23505"), constraintName));
    }

    @Test
    @DisplayName("같은 확인된 이메일의 가입이 동시에 와서 unique 제약에 걸리면 하나만 가입되고 나머지는 OAUTH_EMAIL_IN_USE다")
    void concurrentRegisterWithSameEmailRejectsLoser() throws Exception {
        int threads = 8;
        given(userOauthRepository.findByProviderAndProviderUid(anyString(), anyString())).willReturn(Optional.empty());
        given(roleRepository.findByRoleName(any())).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");
        /* 모두가 "같은 이메일 없음"을 본 뒤 insert로 간다 */
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());
        AtomicInteger inserts = new AtomicInteger();
        given(userRepository.saveAndFlush(any(User.class))).willAnswer(invocation -> {
            if (inserts.getAndIncrement() > 0) {
                throw uniqueViolation("uq_auth_users_email");
            }
            return invocation.getArgument(0);
        });
        List<Pending> pendings = new ArrayList<>();
        for (int i = 0; i < threads; i++) {
            pendings.add(pending(store.buildNew("KAKAO", "kakao-" + i, EMAIL, true, "홍길동")));
        }

        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Boolean>> results = new ArrayList<>();
            for (Pending p : pendings) {
                Callable<Boolean> task = () -> {
                    start.await();
                    try {
                        service.register(registerRequest(p.token(), "닉네임"), p.browserKey());
                        return true;
                    } catch (ZemnnniException e) {
                        assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_EMAIL_IN_USE);
                        assertThat(e).hasNoCause();
                        assertThat(String.valueOf(e.getMessage())).doesNotContain(EMAIL);
                        return false;
                    }
                };
                results.add(pool.submit(task));
            }
            start.countDown();

            int succeeded = 0;
            for (Future<Boolean> result : results) {
                if (result.get()) succeeded++;
            }
            assertThat(succeeded).isEqualTo(1);
            verify(userOauthRepository, times(1)).saveAndFlush(any(UserOauth.class));
            verify(refreshTokenService, times(1)).issue(any());
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("이메일 제약이 아닌 제약 위반은 OAUTH_EMAIL_IN_USE로 바꾸지 않는다")
    void otherConstraintViolationIsNotEmailInUse() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());
        given(userRepository.saveAndFlush(any(User.class))).willThrow(uniqueViolation("uq_auth_users_login_id"));
        Pending p = fresh(EMAIL, true);

        assertThatThrownBy(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()))
                .isInstanceOf(DataIntegrityViolationException.class);
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("같은 이메일의 기존 계정이 있으면(확인된 이메일이든 아니든) 조회·확인·가입 모두 OAUTH_EMAIL_IN_USE이고 로그인도 연동도 없다")
    void emailInUseNeverLogsInOrLinks() {
        for (boolean verified : new boolean[] {true, false}) {
            Pending p = emailInUse(verified);

            assertCode(() -> service.getPending(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
            assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
            assertCode(() -> service.register(registerRequest(p.token(), "닉네임"), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        verifyNoInteractions(userRepository, userOauthRepository, userRoleRepository, refreshTokenService);
    }

    @Test
    @DisplayName("저장된 연동이 다른 계정의 것이거나 없으면 확인 로그인을 거부하고 연동을 만들지 않는다")
    void confirmRequiresStoredLink() {
        Pending p = existing();
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).useYn("Y").build()));
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1"))
                .willReturn(Optional.of(UserOauth.builder().userId("01hqp15other0000000000000").provider("KAKAO").providerUid("kakao-1").build()))
                .willReturn(Optional.empty());

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);

        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("비활성 계정은 확인 로그인을 거부한다(ACCOUNT_DISABLED)")
    void confirmRejectsDisabledAccount() {
        Pending p = existing();
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).useYn("N").build()));

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.ACCOUNT_DISABLED);
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("신규 가입: 토큰이 비면 OAUTH_TOKEN_REQUIRED, 닉네임이 비면 NICKNAME_REQUIRED, 이미 이어진 계정이면 OAUTH_ALREADY_LINKED, 신규 대기를 확인하면 OAUTH_USE_REGISTER")
    void registerValidation() {
        Pending linked = existing();
        Pending unlinked = fresh(EMAIL, true);

        assertCode(() -> service.register(registerRequest(" ", "홍길동"), linked.browserKey()), AuthErrorCode.OAUTH_TOKEN_REQUIRED);
        assertCode(() -> service.register(registerRequest(linked.token(), "  "), linked.browserKey()), AuthErrorCode.NICKNAME_REQUIRED);
        assertCode(() -> service.register(registerRequest(linked.token(), "홍길동"), linked.browserKey()), AuthErrorCode.OAUTH_ALREADY_LINKED);
        assertCode(() -> service.confirm(unlinked.token(), unlinked.browserKey()), AuthErrorCode.OAUTH_USE_REGISTER);
        verify(userRepository, never()).saveAndFlush(any());
    }

    @Test
    @DisplayName("신규 가입: 계정·연동·기본 역할을 만들고 USER 역할 토큰을 발급한다. 확인된 이메일은 계정과 연동에 저장한다")
    void registerCreatesAccountWithVerifiedEmail() {
        /* given */
        Pending p = fresh(EMAIL, true);
        givenRegisterable();
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.register(registerRequest(p.token(), " 새사용자 "), p.browserKey());

        /* then */
        ArgumentCaptor<User> user = ArgumentCaptor.forClass(User.class);
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userRepository).saveAndFlush(user.capture());
        verify(userOauthRepository).saveAndFlush(link.capture());
        verify(userRoleRepository).save(any());
        assertThat(user.getValue().getEmail()).isEqualTo(EMAIL);
        assertThat(user.getValue().getEmailVerifiedYn()).isEqualTo("Y");
        assertThat(link.getValue().getEmail()).isEqualTo(EMAIL);
        assertThat(link.getValue().getUserId()).isEqualTo(user.getValue().getId());
        assertThat(store.get(p.token(), p.browserKey())).isNull();
        assertThat(result.body().getUser().getNickname()).isEqualTo("새사용자");
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).get("role", String.class)).isEqualTo("USER");
    }

    @Test
    @DisplayName("신규 가입: 소셜 쪽이 확인하지 않은 이메일은 계정에도 연동에도 저장하지 않는다")
    void registerDropsUnverifiedEmail() {
        /* given */
        Pending p = fresh(EMAIL, false);
        givenRegisterable();

        /* when */
        service.register(registerRequest(p.token(), "새사용자"), p.browserKey());

        /* then */
        ArgumentCaptor<User> user = ArgumentCaptor.forClass(User.class);
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userRepository).saveAndFlush(user.capture());
        verify(userOauthRepository).saveAndFlush(link.capture());
        verify(userRepository, never()).findAllByNormalizedEmail(any());
        assertThat(user.getValue().getEmail()).isNull();
        assertThat(user.getValue().getEmailVerifiedYn()).isEqualTo("N");
        assertThat(link.getValue().getEmail()).isNull();
        assertThat(user.getValue().getOauth2Id()).isEqualTo("kakao-1");
    }

    @Test
    @DisplayName("신규 가입: 대기 중에 같은 이메일의 계정이 생겼으면 OAUTH_EMAIL_IN_USE, 같은 소셜 계정이 이미 이어졌으면 OAUTH_ALREADY_LINKED")
    void registerRechecksBeforeCreating() {
        Pending p = fresh(EMAIL, true);
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1"))
                .willReturn(Optional.empty())
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(User.builder().id(USER_ID).email(EMAIL).build()));

        assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_ALREADY_LINKED);

        verify(userRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("신규 가입: 이미 가입된 이메일인지는 앞뒤 공백을 떼고 소문자로 맞춘 값으로 본다(대소문자만 다른 이메일은 같은 이메일)")
    void registerComparesEmailCaseInsensitively() {
        Pending p = fresh(" Hong@Example.COM ", true);
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(User.builder().id(USER_ID).email(EMAIL).build()));

        assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        verify(userRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("같은 소셜 계정의 가입이 동시에 와서 (provider, provider_uid) unique 제약에 걸리면 하나만 가입되고 나머지는 409 OAUTH_ACCOUNT_IN_USE다. 로그에 소셜 사용자 id가 없다")
    void concurrentRegisterWithSameSocialAccountRejectsLoser(final CapturedOutput output) throws Exception {
        int threads = 8;
        String providerUid = "kakao-uid-9081726354";
        /* 모두가 "이 소셜 계정은 이어져 있지 않음"을 본 뒤 insert로 간다 */
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", providerUid)).willReturn(Optional.empty());
        given(roleRepository.findByRoleName(any())).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");
        AtomicInteger inserts = new AtomicInteger();
        given(userOauthRepository.saveAndFlush(any(UserOauth.class))).willAnswer(invocation -> {
            if (inserts.getAndIncrement() > 0) {
                throw new DataIntegrityViolationException("could not execute statement",
                        new org.hibernate.exception.ConstraintViolationException("duplicate key",
                                new java.sql.SQLException("ERROR: duplicate key value violates unique constraint \"uq_user_oauth_provider_uid\"\n"
                                        + "  Detail: Key (provider, provider_uid)=(KAKAO, " + providerUid + ") already exists.", "23505"),
                                "uq_user_oauth_provider_uid"));
            }
            return invocation.getArgument(0);
        });
        List<Pending> pendings = new ArrayList<>();
        for (int i = 0; i < threads; i++) {
            pendings.add(pending(store.buildNew("KAKAO", providerUid, "", false, "홍길동")));
        }

        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Boolean>> results = new ArrayList<>();
            for (Pending p : pendings) {
                Callable<Boolean> task = () -> {
                    start.await();
                    try {
                        service.register(registerRequest(p.token(), "닉네임"), p.browserKey());
                        return true;
                    } catch (ZemnnniException e) {
                        assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_ACCOUNT_IN_USE);
                        assertThat(e.getErrorCode().getStatus().value()).isEqualTo(409);
                        assertThat(e).hasNoCause();
                        assertThat(String.valueOf(e.getMessage())).doesNotContain(providerUid);
                        /* 진 쪽의 대기 토큰은 쓰인 것으로 처리된다 */
                        assertThat(store.get(p.token(), p.browserKey())).isNull();
                        return false;
                    }
                };
                results.add(pool.submit(task));
            }
            start.countDown();

            int succeeded = 0;
            for (Future<Boolean> result : results) {
                if (result.get()) succeeded++;
            }
            assertThat(succeeded).isEqualTo(1);
            verify(refreshTokenService, times(1)).issue(any());
            assertThat(output.getAll()).contains("같은 소셜 계정의 가입·연동이 먼저 끝나 거절").doesNotContain(providerUid);
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("소셜 계정 제약이 아닌 제약 위반은 OAUTH_ACCOUNT_IN_USE로 바꾸지 않는다")
    void otherLinkConstraintViolationIsNotAccountInUse() {
        givenLinkable();
        given(userOauthRepository.saveAndFlush(any(UserOauth.class))).willThrow(uniqueViolation("fk_auth_user_oauth_user_id"));
        Pending p = link();

        assertThatThrownBy(() -> service.confirm(p.token(), p.browserKey()))
                .isInstanceOf(DataIntegrityViolationException.class);
        verifyNoInteractions(refreshTokenService);
    }

    /* ── 같은 이메일의 통합계정에 잇기 (T-66b) ── */

    private static final String LINK_UID = "google-uid-5544332211";

    private Pending link() {
        return pending(store.buildLink(USER_ID, "GOOGLE", LINK_UID, "Hong@Example.com", "홍길동"));
    }

    /* 확인된 소셜 이메일로 저장된, 쓰는 계정 */
    private static User.UserBuilder<?, ?> verifiedAccount() {
        return User.builder().id(USER_ID).nickname("홍길동").email(EMAIL).emailVerifiedYn("Y").useYn("Y").status("ACTIVE");
    }

    private void givenLinkable() {
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(verifiedAccount().build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", LINK_UID)).willReturn(Optional.empty());
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "GOOGLE")).willReturn(false);
        lenient().when(userRoleResolver.resolvePrimaryRole(USER_ID)).thenReturn("USER");
        lenient().when(refreshTokenService.issue(USER_ID)).thenReturn("refresh-raw");
    }

    @Test
    @DisplayName("잇기 대기 조회: 상태 link, 가린 이메일, provider만 준다(닉네임은 비운다). 조회만으로는 이어지지 않는다")
    void linkPendingShowsMaskedEmailAndProviderOnly() {
        Pending p = link();

        OAuthPendingResponse response = service.getPending(p.token(), p.browserKey());

        assertThat(response.status()).isEqualTo("link");
        assertThat(response.provider()).isEqualTo("GOOGLE");
        assertThat(response.email()).isEqualTo("H***@Example.com");
        assertThat(response.nickname()).isEmpty();
        verifyNoInteractions(userRepository, userOauthRepository, refreshTokenService);
        assertThat(store.get(p.token(), p.browserKey())).isNotNull();
    }

    @Test
    @DisplayName("잇기 확인: 연동을 만들고 로그인시킨다. 감사 로그에 내부 계정 id·provider·시각이 남고 이메일·소셜 사용자 id는 없다")
    void confirmLinksAndLogsIn(final CapturedOutput output) {
        /* given */
        Pending p = link();
        givenLinkable();

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

        /* then */
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userOauthRepository).saveAndFlush(link.capture());
        assertThat(link.getValue().getUserId()).isEqualTo(USER_ID);
        assertThat(link.getValue().getProvider()).isEqualTo("GOOGLE");
        assertThat(link.getValue().getProviderUid()).isEqualTo(LINK_UID);
        verify(userRepository, never()).saveAndFlush(any());
        verifyNoInteractions(userRoleRepository);
        assertThat(store.get(p.token(), p.browserKey())).isNull();
        assertThat(result.refreshToken()).isEqualTo("refresh-raw");
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        assertThat(output.getAll())
                .containsPattern("감사: 소셜 계정 연동 - userId: " + USER_ID + ", provider: GOOGLE, at: \\d{4}-\\d{2}-\\d{2}T")
                .doesNotContainIgnoringCase(EMAIL)
                .doesNotContain(LINK_UID);
    }

    @Test
    @DisplayName("잇기 대기는 쿠키가 맞지 않으면 조회·확인 모두 OAUTH_SESSION_EXPIRED이고, 가입 경로로는 계정도 연동도 만들지 않는다")
    void linkNeedsBrowserAndConfirm() {
        Pending p = link();

        for (String key : new String[] {null, "", "wrong"}) {
            assertCode(() -> service.getPending(p.token(), key), AuthErrorCode.OAUTH_SESSION_EXPIRED);
            assertCode(() -> service.confirm(p.token(), key), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        assertCode(() -> service.register(registerRequest(p.token(), "닉네임"), p.browserKey()), AuthErrorCode.OAUTH_ALREADY_LINKED);

        verifyNoInteractions(userRepository, userOauthRepository, refreshTokenService);
        assertThat(store.get(p.token(), p.browserKey())).isNotNull();
    }

    @Test
    @DisplayName("잇기 확인은 조건을 다시 본다: 정지·탈퇴 계정은 ACCOUNT_DISABLED, 표식이 없거나 이메일이 달라졌거나 같은 provider가 이미 이어졌으면 OAUTH_EMAIL_IN_USE")
    void confirmLinkRechecksAccount() {
        Pending p = link();
        given(userRepository.findByIdForUpdate(USER_ID))
                .willReturn(Optional.of(verifiedAccount().useYn("N").build()))
                .willReturn(Optional.of(verifiedAccount().status("DELETED").build()))
                .willReturn(Optional.of(verifiedAccount().emailVerifiedYn("N").build()))
                .willReturn(Optional.of(verifiedAccount().email("other@example.com").build()))
                .willReturn(Optional.of(verifiedAccount().email(null).build()))
                .willReturn(Optional.of(verifiedAccount().build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", LINK_UID)).willReturn(Optional.empty());
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "GOOGLE")).willReturn(true);

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.ACCOUNT_DISABLED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.ACCOUNT_DISABLED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("잇기 확인: 계정 행 잠금은 대기 제한 안에서 얻고, 얻지 못하면 503으로 끝나며 대기 정보는 남는다")
    void confirmLinkLocksAccountWithinWaitLimit() {
        Pending p = link();
        doThrow(new UserRowLockTimeoutException(new IllegalStateException("made-up")))
                .when(userRowLock).withWaitLimit(any());

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.SESSION_BUSY);

        verifyNoInteractions(userRepository, userOauthRepository, refreshTokenService);
        assertThat(store.get(p.token(), p.browserKey())).isNotNull();
    }

    @Test
    @DisplayName("잇기 확인: 대기 중에 이 소셜 계정이 먼저 이어졌으면 OAUTH_SESSION_EXPIRED, 지어낸 대기 정보라도 소셜 쪽 확인이 없으면 잇지 않는다")
    void confirmLinkRechecksSocialSide() {
        Pending p = link();
        Pending unverified = pending(new PendingEntry(OAuthPendingStore.STATUS_LINK, USER_ID, "GOOGLE", LINK_UID, EMAIL, false, "홍길동",
                java.time.Instant.now().plusSeconds(60)));
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(verifiedAccount().build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", LINK_UID))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("GOOGLE").providerUid(LINK_UID).build()));

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(unverified.token(), unverified.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    /* ── 이메일 다루기 (T-82b) ── */

    private static final String OTHER_USER_ID = "01hqp15other00000000000000";

    @Test
    @DisplayName("잇기 확인: 계정 행을 잠근 뒤 같은 이메일의 계정이 하나뿐인지 다시 본다. 대기 중에 둘이 됐거나 다른 계정이면 OAUTH_EMAIL_IN_USE이고 잇지 않는다")
    void confirmLinkRechecksThatEmailIsStillUnique(final CapturedOutput output) {
        Pending p = link();
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(verifiedAccount().build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL))
                .willReturn(List.of(verifiedAccount().build(), verifiedAccount().id(OTHER_USER_ID).build()))
                .willReturn(List.of(verifiedAccount().id(OTHER_USER_ID).build()))
                .willReturn(List.of());

        for (int i = 0; i < 3; i++) {
            assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        org.mockito.InOrder order = org.mockito.Mockito.inOrder(userRepository);
        order.verify(userRepository).findByIdForUpdate(USER_ID);
        order.verify(userRepository).findAllByNormalizedEmail(EMAIL);
        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
        assertThat(store.get(p.token(), p.browserKey())).isNotNull();
        assertThat(output.getAll())
                .contains("소셜 계정 잇기 확인 거절 - userId: " + USER_ID + ", provider: GOOGLE, reason: EMAIL_NOT_UNIQUE")
                .doesNotContainIgnoringCase(EMAIL)
                .doesNotContain(LINK_UID, OTHER_USER_ID, p.token(), p.browserKey());
    }

    @Test
    @DisplayName("잇기 확인이 거절되면 로그에 대상 계정의 내부 id와 까닭 코드가 남고 이메일·소셜 사용자 id·토큰은 없다")
    void linkRejectionLogsAccountIdAndReason(final CapturedOutput output) {
        Pending p = link();
        Pending unverified = pending(new PendingEntry(OAuthPendingStore.STATUS_LINK, USER_ID, "GOOGLE", LINK_UID, EMAIL, false, "홍길동",
                java.time.Instant.now().plusSeconds(60)));
        given(userRepository.findByIdForUpdate(USER_ID))
                .willReturn(Optional.empty())
                .willReturn(Optional.of(verifiedAccount().useYn("N").build()))
                .willReturn(Optional.of(verifiedAccount().emailVerifiedYn("N").build()))
                .willReturn(Optional.of(verifiedAccount().email("other@example.com").build()))
                .willReturn(Optional.of(verifiedAccount().build()));
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", LINK_UID))
                .willReturn(Optional.of(UserOauth.builder().userId(OTHER_USER_ID).build()))
                .willReturn(Optional.empty());
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "GOOGLE")).willReturn(true);

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.USER_NOT_FOUND);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.ACCOUNT_DISABLED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(unverified.token(), unverified.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        String prefix = "소셜 계정 잇기 확인 거절 - userId: " + USER_ID + ", provider: GOOGLE, reason: ";
        assertThat(output.getAll())
                .contains(prefix + "ACCOUNT_NOT_FOUND", prefix + "ACCOUNT_DISABLED", prefix + "ACCOUNT_EMAIL_UNVERIFIED",
                        prefix + "EMAIL_MISMATCH", prefix + "SOCIAL_ACCOUNT_ALREADY_LINKED", prefix + "PROVIDER_ALREADY_LINKED",
                        prefix + "PROVIDER_EMAIL_UNVERIFIED")
                .doesNotContainIgnoringCase(EMAIL)
                .doesNotContain("other@example.com", LINK_UID, p.token(), p.browserKey(), unverified.token());
    }

    @Test
    @DisplayName("로그인 확인이 거절되면 로그에 대상 계정의 내부 id와 까닭 코드가 남고 이메일·소셜 사용자 id·토큰은 없다")
    void loginRejectionLogsAccountIdAndReason(final CapturedOutput output) {
        Pending p = existing();
        Pending inUse = emailInUse(true);
        given(userRepository.findByIdForUpdate(USER_ID))
                .willReturn(Optional.empty())
                .willReturn(Optional.of(User.builder().id(USER_ID).nickname("홍길동").useYn("N").build()))
                .willReturn(Optional.of(User.builder().id(USER_ID).nickname("홍길동").useYn("Y").build()));
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.USER_NOT_FOUND);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.ACCOUNT_DISABLED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(inUse.token(), inUse.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        String prefix = "소셜 로그인 확인 거절 - userId: " + USER_ID + ", provider: KAKAO, reason: ";
        assertThat(output.getAll())
                .contains(prefix + "ACCOUNT_NOT_FOUND", prefix + "ACCOUNT_DISABLED", prefix + "LINK_NOT_FOUND",
                        "소셜 로그인 대기 요청 거절 - userId: -, provider: KAKAO, reason: EMAIL_IN_USE")
                .doesNotContainIgnoringCase(EMAIL)
                .doesNotContain("kakao-1", p.token(), p.browserKey(), inUse.token());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("신규 가입: 이메일은 앞뒤 공백을 떼고 소문자로 맞춘 값으로 계정과 연동에 저장한다")
    void registerStoresNormalizedEmail() {
        Pending p = fresh(" Hong@Example.COM ", true);
        givenRegisterable();
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());

        service.register(registerRequest(p.token(), "새사용자"), p.browserKey());

        ArgumentCaptor<User> user = ArgumentCaptor.forClass(User.class);
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userRepository).saveAndFlush(user.capture());
        verify(userOauthRepository).saveAndFlush(link.capture());
        assertThat(user.getValue().getEmail()).isEqualTo(EMAIL);
        assertThat(user.getValue().getEmailVerifiedYn()).isEqualTo("Y");
        assertThat(link.getValue().getEmail()).isEqualTo(EMAIL);
    }

    @Test
    @DisplayName("신규 가입: 이메일 칸(100자)보다 긴 이메일은 확인된 이메일이어도 저장하지 않고 이메일 없는 가입으로 받는다. 100자는 저장한다")
    void registerDropsEmailLongerThanColumn() {
        String domain = "@example.com";
        String fits = "a".repeat(100 - domain.length()) + domain;
        String tooLong = "a".repeat(101 - domain.length()) + domain;
        assertThat(fits).hasSize(100);
        assertThat(tooLong).hasSize(101);
        Pending longOne = pending(store.buildNew("KAKAO", "kakao-1", tooLong, true, "홍길동"));
        Pending fitting = pending(store.buildNew("KAKAO", "kakao-2", fits, true, "홍길동"));
        given(userOauthRepository.findByProviderAndProviderUid(anyString(), anyString())).willReturn(Optional.empty());
        given(roleRepository.findByRoleName("ROLE_USER")).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");
        given(userRepository.findAllByNormalizedEmail(fits)).willReturn(List.of());

        service.register(registerRequest(longOne.token(), "새사용자"), longOne.browserKey());
        service.register(registerRequest(fitting.token(), "새사용자"), fitting.browserKey());

        ArgumentCaptor<User> user = ArgumentCaptor.forClass(User.class);
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userRepository, times(2)).saveAndFlush(user.capture());
        verify(userOauthRepository, times(2)).saveAndFlush(link.capture());
        verify(userRepository, never()).findAllByNormalizedEmail(tooLong);
        assertThat(user.getAllValues().get(0).getEmail()).isNull();
        assertThat(user.getAllValues().get(0).getEmailVerifiedYn()).isEqualTo("N");
        assertThat(link.getAllValues().get(0).getEmail()).isNull();
        assertThat(user.getAllValues().get(1).getEmail()).isEqualTo(fits);
        assertThat(user.getAllValues().get(1).getEmailVerifiedYn()).isEqualTo("Y");
    }

    @Test
    @DisplayName("대소문자만 다른 이메일의 가입이 동시에 오면 계정은 하나만 생기고, lower(email) unique 인덱스에 걸린 쪽은 OAUTH_EMAIL_IN_USE다")
    void concurrentRegisterWithCaseDifferentEmailsCreatesOneAccount() throws Exception {
        String[] variants = {EMAIL, "Hong@Example.com", "HONG@EXAMPLE.COM", " hOnG@eXaMpLe.CoM "};
        int threads = 8;
        given(userOauthRepository.findByProviderAndProviderUid(anyString(), anyString())).willReturn(Optional.empty());
        given(roleRepository.findByRoleName(any())).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");
        /* 모두가 "같은 이메일 없음"을 본 뒤 insert로 간다 */
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());
        /* DB의 lower(email) unique 인덱스를 흉내 낸다: 소문자로 바꾼 값이 같은 첫 insert만 된다. 저장하려던 글자는 그대로 모은다 */
        List<String> attempted = java.util.Collections.synchronizedList(new ArrayList<>());
        java.util.Set<String> index = java.util.concurrent.ConcurrentHashMap.newKeySet();
        given(userRepository.saveAndFlush(any(User.class))).willAnswer(invocation -> {
            User user = invocation.getArgument(0);
            attempted.add(user.getEmail());
            if (!index.add(user.getEmail().toLowerCase(java.util.Locale.ROOT))) {
                throw uniqueViolation("uq_auth_users_email_lower");
            }
            return user;
        });
        List<Pending> pendings = new ArrayList<>();
        for (int i = 0; i < threads; i++) {
            pendings.add(pending(store.buildNew("KAKAO", "kakao-" + i, variants[i % variants.length], true, "홍길동")));
        }

        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Boolean>> results = new ArrayList<>();
            for (Pending p : pendings) {
                Callable<Boolean> task = () -> {
                    start.await();
                    try {
                        service.register(registerRequest(p.token(), "닉네임"), p.browserKey());
                        return true;
                    } catch (ZemnnniException e) {
                        assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_EMAIL_IN_USE);
                        assertThat(e).hasNoCause();
                        return false;
                    }
                };
                results.add(pool.submit(task));
            }
            start.countDown();

            int succeeded = 0;
            for (Future<Boolean> result : results) {
                if (result.get()) succeeded++;
            }
            assertThat(succeeded).isEqualTo(1);
            assertThat(attempted).hasSize(threads).containsOnly(EMAIL);
            verify(userOauthRepository, times(1)).saveAndFlush(any(UserOauth.class));
            verify(refreshTokenService, times(1)).issue(any());
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("같은 토큰으로 동시에 잇기 확인을 해도 연동은 하나만 만들어지고 나머지는 OAUTH_SESSION_EXPIRED다")
    void concurrentLinkConfirmLinksOnce() throws Exception {
        givenLinkable();
        Pending p = link();
        int threads = 8;
        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Boolean>> results = new ArrayList<>();
            for (int i = 0; i < threads; i++) {
                Callable<Boolean> task = () -> {
                    start.await();
                    try {
                        service.confirm(p.token(), p.browserKey());
                        return true;
                    } catch (ZemnnniException e) {
                        assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_SESSION_EXPIRED);
                        return false;
                    }
                };
                results.add(pool.submit(task));
            }
            start.countDown();

            int succeeded = 0;
            for (Future<Boolean> result : results) {
                if (result.get()) succeeded++;
            }
            assertThat(succeeded).isEqualTo(1);
            verify(userOauthRepository, times(1)).saveAndFlush(any(UserOauth.class));
            verify(refreshTokenService, times(1)).issue(USER_ID);
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("이은 뒤에는 소셜 쪽 이메일이 달라져도 이어진 소셜 계정(provider + 사용자 id)으로 로그인된다")
    void linkedAccountLogsInAfterEmailChange() {
        Pending p = pending(store.buildExisting(USER_ID, "GOOGLE", LINK_UID, "changed@example.org", false, "홍길동"));
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(verifiedAccount().build()));
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", LINK_UID))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("GOOGLE").providerUid(LINK_UID).email(EMAIL).build()));
        given(userRoleResolver.resolvePrimaryRole(USER_ID)).willReturn("USER");
        given(refreshTokenService.issue(USER_ID)).willReturn("refresh-raw");

        OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        verify(userOauthRepository, never()).saveAndFlush(any());
    }

    /* ── 견줄 수 없는 이메일 (T-103) ── */

    @Test
    @DisplayName("잇기 확인: 소셜 쪽이든 계정 쪽이든 견줄 수 없는 이메일이면 OAUTH_EMAIL_IN_USE이고 잇지 않는다. 로그에 까닭 코드만 남는다")
    void confirmDoesNotLinkNotComparableEmail(final CapturedOutput output) {
        Pending social = pending(store.buildLink(USER_ID, "GOOGLE", LINK_UID, NOT_COMPARABLE_EMAIL, "홍길동"));
        Pending account = link();
        given(userRepository.findByIdForUpdate(USER_ID))
                .willReturn(Optional.of(verifiedAccount().build()))
                .willReturn(Optional.of(verifiedAccount().email(NOT_COMPARABLE_EMAIL).build()))
                .willReturn(Optional.of(verifiedAccount().email(NOT_COMPARABLE_EMAIL).build()));

        assertCode(() -> service.confirm(social.token(), social.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(social.token(), social.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.confirm(account.token(), account.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);

        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
        assertThat(count(output.getAll(), "소셜 계정 잇기 확인 거절 - userId: " + USER_ID + ", provider: GOOGLE, reason: EMAIL_NOT_COMPARABLE"))
                .isEqualTo(3);
        assertThat(output.getAll()).doesNotContain(NOT_COMPARABLE_EMAIL);
    }

    @Test
    @DisplayName("신규 가입: 견줄 수 없는 이메일이면 OAUTH_EMAIL_IN_USE이고 계정도 연동도 만들지 않는다")
    void registerRejectsNotComparableEmail() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());

        for (boolean verified : new boolean[] {true, false}) {
            Pending p = fresh(NOT_COMPARABLE_EMAIL, verified);
            assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        verify(userRepository, never()).saveAndFlush(any());
        verify(userOauthRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("이어진 소셜 계정 로그인: 어느 쪽이든 견줄 수 없는 이메일이면 로그인은 되고 표식은 그대로다")
    void existingLoginKeepsMarkWhenEmailIsNotComparable() {
        String[][] socialAndStored = {
                {NOT_COMPARABLE_EMAIL, EMAIL}, {EMAIL, NOT_COMPARABLE_EMAIL}, {NOT_COMPARABLE_EMAIL, NOT_COMPARABLE_EMAIL}};
        for (String[] pair : socialAndStored) {
            Pending p = existingWith(oldSocialAccount().email(pair[1]).build(), pair[0], true);

            OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

            assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        }
        verify(userRepository, never()).markEmailVerified(any(), any(), any());
    }

    private static int count(final String text, final String part) {
        return text.split(java.util.regex.Pattern.quote(part), -1).length - 1;
    }

    /* ── 이미 이어진 소셜 계정으로 로그인할 때 이메일 확인 표식 올리기 (T-66b) ── */

    /* V7 전에 소셜로 가입해 표식이 N으로 남은 계정 */
    private static User.UserBuilder<?, ?> oldSocialAccount() {
        return verifiedAccount().emailVerifiedYn("N").authProvider(AuthProvider.KAKAO);
    }

    private Pending existingWith(final User user, final String socialEmail, final boolean emailVerified) {
        given(userRepository.findByIdForUpdate(USER_ID)).willReturn(Optional.of(user));
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1"))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("KAKAO").providerUid("kakao-1").build()));
        lenient().when(userRoleResolver.resolvePrimaryRole(USER_ID)).thenReturn("USER");
        lenient().when(refreshTokenService.issue(USER_ID)).thenReturn("refresh-raw");
        return pending(store.buildExisting(USER_ID, "KAKAO", "kakao-1", socialEmail, emailVerified, "홍길동"));
    }

    @Test
    @DisplayName("이어진 소셜 계정 로그인: 소셜 쪽이 확인한 이메일이 저장된 이메일과 같으면(공백·대소문자만 달라도) 표식을 올린다. 로그에 이메일이 없다")
    void existingLoginMarksEmailVerified(final CapturedOutput output) {
        Pending p = existingWith(oldSocialAccount().build(), " Hong@Example.COM ", true);
        given(userRepository.markEmailVerified(USER_ID, EMAIL, AuthProvider.LOCAL)).willReturn(1);

        OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

        verify(userRepository).markEmailVerified(USER_ID, EMAIL, AuthProvider.LOCAL);
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        assertThat(output.getAll()).contains("확인 표식을 올림 - userId: " + USER_ID).doesNotContainIgnoringCase(EMAIL);
    }

    @Test
    @DisplayName("이어진 소셜 계정 로그인: 소셜 쪽이 확인됨을 주지 않으면 표식은 그대로이고 로그인은 된다")
    void existingLoginKeepsMarkWhenProviderDidNotVerify() {
        Pending p = existingWith(oldSocialAccount().build(), EMAIL, false);

        OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

        verify(userRepository, never()).markEmailVerified(any(), any(), any());
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("이어진 소셜 계정 로그인: 이메일이 다르거나, 저장된 이메일이 없거나, 아이디·비밀번호 계정이거나, 이미 Y이면 표식을 건드리지 않는다")
    void existingLoginKeepsMarkOtherwise() {
        User[] accounts = {
                oldSocialAccount().email("other@example.com").build(),
                oldSocialAccount().email("ho.ng@example.com").build(),
                oldSocialAccount().email(null).build(),
                oldSocialAccount().authProvider(AuthProvider.LOCAL).loginId("hong").build(),
                oldSocialAccount().emailVerifiedYn("Y").build(),
        };
        for (User account : accounts) {
            Pending p = existingWith(account, EMAIL, true);

            OAuthPendingService.OAuthLoginResult result = service.confirm(p.token(), p.browserKey());

            assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        }
        assertThat(accounts[2].getEmail()).isNull();
        assertThat(accounts[4].getEmailVerifiedYn()).isEqualTo("Y");
        verify(userRepository, never()).markEmailVerified(any(), any(), any());
        verify(userRepository, never()).saveAndFlush(any());
    }

    @Test
    @DisplayName("소셜 가입의 닉네임은 NFC로 맞춰 저장하고, 보이는 글자가 없으면 빈 값으로 거절한다")
    void registerNormalizesNickname() {
        Pending p = fresh(EMAIL, true);
        String filler = String.valueOf((char) 0x3164);
        assertCode(() -> service.register(registerRequest(p.token(), filler), p.browserKey()), AuthErrorCode.NICKNAME_REQUIRED);
        assertCode(() -> service.register(registerRequest(p.token(), "닉" + filler), p.browserKey()), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);

        givenRegisterable();
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());
        String decomposed = java.text.Normalizer.normalize("새사용자", java.text.Normalizer.Form.NFD);
        assertThat(service.register(registerRequest(p.token(), decomposed), p.browserKey()).body().getUser().getNickname()).isEqualTo("새사용자");
    }
}
