package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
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

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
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
 *         확인된 이메일만 저장, 같은 토큰은 한 번만 쓰임 (A-5d, T-66a)
 */
@ExtendWith(MockitoExtension.class)
class OAuthPendingServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final String EMAIL = "hong@example.com";

    @Mock private UserRepository userRepository;
    @Mock private UserOauthRepository userOauthRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private RefreshTokenService refreshTokenService;
    @Mock private UserRoleResolver userRoleResolver;

    private OAuthPendingStore store;
    private OAuthPendingService service;

    /* 콜백이 끝난 상태: 대기 정보가 저장되고 브라우저에 묶였다 */
    private record Pending(String token, String browserKey) {
    }

    @BeforeEach
    void setUp() {
        store = new OAuthPendingStore();
        service = new OAuthPendingService(store, userRepository, userOauthRepository, roleRepository,
                userRoleRepository, refreshTokenService, userRoleResolver);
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

    private void givenLinkedActiveUser() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).nickname("홍길동").useYn("Y").build()));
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
        verify(userOauthRepository, never()).save(any());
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
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.empty());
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
            verify(userOauthRepository, times(1)).save(any(UserOauth.class));
            verify(refreshTokenService, times(1)).issue(any());
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("이메일 제약이 아닌 제약 위반은 OAUTH_EMAIL_IN_USE로 바꾸지 않는다")
    void otherConstraintViolationIsNotEmailInUse() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1")).willReturn(Optional.empty());
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.empty());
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
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).useYn("Y").build()));
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "kakao-1"))
                .willReturn(Optional.of(UserOauth.builder().userId("01hqp15other0000000000000").provider("KAKAO").providerUid("kakao-1").build()))
                .willReturn(Optional.empty());

        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);
        assertCode(() -> service.confirm(p.token(), p.browserKey()), AuthErrorCode.OAUTH_SESSION_EXPIRED);

        verify(userOauthRepository, never()).save(any());
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("비활성 계정은 확인 로그인을 거부한다(ACCOUNT_DISABLED)")
    void confirmRejectsDisabledAccount() {
        Pending p = existing();
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).useYn("N").build()));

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
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.empty());

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.register(registerRequest(p.token(), " 새사용자 "), p.browserKey());

        /* then */
        ArgumentCaptor<User> user = ArgumentCaptor.forClass(User.class);
        ArgumentCaptor<UserOauth> link = ArgumentCaptor.forClass(UserOauth.class);
        verify(userRepository).saveAndFlush(user.capture());
        verify(userOauthRepository).save(link.capture());
        verify(userRoleRepository).save(any());
        assertThat(user.getValue().getEmail()).isEqualTo(EMAIL);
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
        verify(userOauthRepository).save(link.capture());
        verify(userRepository, never()).findByEmail(any());
        assertThat(user.getValue().getEmail()).isNull();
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
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.of(User.builder().id(USER_ID).email(EMAIL).build()));

        assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_EMAIL_IN_USE);
        assertCode(() -> service.register(registerRequest(p.token(), "새사용자"), p.browserKey()), AuthErrorCode.OAUTH_ALREADY_LINKED);

        verify(userRepository, never()).saveAndFlush(any());
        verifyNoInteractions(refreshTokenService);
    }
}
