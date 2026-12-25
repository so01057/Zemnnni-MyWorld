package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.transaction.PlatformTransactionManager;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.time.Clock;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.mock;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenRevocationTest
 * @작성일 : 2026-12-25
 * @설명 : 끊긴 리프레시 토큰의 처리(T-75). 갱신으로 바뀐 토큰만 유예 30초를 받고, 로그아웃·전체 끊기로 끊긴 토큰은
 *        유예 없이 거절되며 다른 로그인은 그대로인지를, 메모리 저장소와 움직이는 Clock으로 발급부터 이어서 본다.
 */
@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class RefreshTokenRevocationTest {

    private static final String USER_ID = "01hqt75user000000000000000";
    private static final LocalDateTime START = LocalDateTime.of(2026, 12, 25, 12, 0);

    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private SystemSettingService settingService;

    private final Map<String, RefreshToken> rows = new LinkedHashMap<>();
    private final MovingClock clock = new MovingClock(START);
    private RefreshTokenService service;

    private static final class MovingClock extends Clock {
        private LocalDateTime now;

        private MovingClock(final LocalDateTime now) {
            this.now = now;
        }

        private void plusSeconds(final long seconds) {
            now = now.plusSeconds(seconds);
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return now.toInstant(ZoneOffset.UTC);
        }
    }

    @BeforeEach
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(refreshTokenRepository.save(any(RefreshToken.class))).willAnswer(inv -> {
            RefreshToken token = inv.getArgument(0);
            rows.put(token.getId(), token);
            return token;
        });
        given(refreshTokenRepository.findByTokenHash(anyString())).willAnswer(inv ->
                rows.values().stream().filter(t -> t.getTokenHash().equals(inv.getArgument(0))).findFirst());
        given(refreshTokenRepository.findAllByUserIdAndRevokedYn(anyString(), anyString())).willAnswer(inv ->
                rows.values().stream()
                        .filter(t -> t.getUserId().equals(inv.getArgument(0)) && t.getRevokedYn().equals(inv.getArgument(1)))
                        .toList());
        given(refreshTokenRepository.findAllByUserIdAndRotatedDtAfter(anyString(), any(LocalDateTime.class))).willAnswer(inv ->
                rows.values().stream()
                        .filter(t -> t.getUserId().equals(inv.getArgument(0)) && t.getRotatedDt() != null
                                && t.getRotatedDt().isAfter(inv.<LocalDateTime>getArgument(1)))
                        .toList());
        service = new RefreshTokenService(refreshTokenRepository, settingService, clock, mock(PlatformTransactionManager.class));
    }

    private void assertRejected(final String rawToken, final AuthErrorCode expected) {
        assertThatThrownBy(() -> service.rotate(rawToken))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
        assertThat(expected.getStatus().value()).isEqualTo(401);
    }

    private List<RefreshToken> liveTokens() {
        return rows.values().stream().filter(t -> "N".equals(t.getRevokedYn())).toList();
    }

    @Test
    @DisplayName("로그아웃(전체 끊기) 직후 그 토큰으로 갱신하면 유예 없이 401")
    void revokedTokenIsRejectedRightAway() {
        String token = service.issue(USER_ID);

        service.revokeAllForUser(USER_ID);

        assertRejected(token, AuthErrorCode.SESSION_INVALID);
        assertThat(liveTokens()).isEmpty();
    }

    @Test
    @DisplayName("갱신 직후 옛 토큰을 30초 안에 다시 쓰면 새 토큰을 받고 다른 토큰은 그대로다")
    void rotatedTokenWithinGraceIsAccepted() {
        String first = service.issue(USER_ID);
        String second = service.rotate(first).rawToken();

        clock.plusSeconds(29);
        RefreshTokenService.RotationResult again = service.rotate(first);

        assertThat(again.userId()).isEqualTo(USER_ID);
        assertThat(again.rawToken()).isNotBlank().isNotEqualTo(second);
        assertThat(liveTokens()).hasSize(2);
        assertThat(service.rotate(second).userId()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("갱신으로 바뀐 옛 토큰을 31초 뒤에 다시 쓰면 그 사용자의 토큰이 전부 끊긴다")
    void rotatedTokenAfterGraceRevokesAll() {
        String first = service.issue(USER_ID);
        String second = service.rotate(first).rawToken();
        String otherLogin = service.issue(USER_ID);

        clock.plusSeconds(31);

        assertRejected(first, AuthErrorCode.REFRESH_TOKEN_REUSED);
        assertThat(liveTokens()).isEmpty();
        assertRejected(second, AuthErrorCode.SESSION_INVALID);
        assertRejected(otherLogin, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("전체 끊기 직후에는 방금 갱신으로 바뀐 옛 토큰도 유예 없이 401")
    void revokeAllEndsGraceOfJustRotatedToken() {
        String first = service.issue(USER_ID);
        String second = service.rotate(first).rawToken();

        clock.plusSeconds(5);
        service.revokeAllForUser(USER_ID);

        assertRejected(first, AuthErrorCode.SESSION_INVALID);
        assertRejected(second, AuthErrorCode.SESSION_INVALID);
        assertThat(liveTokens()).isEmpty();
    }

    @Test
    @DisplayName("끊긴 토큰을 거절해도 그 뒤에 한 다른 로그인은 그대로 갱신된다")
    void rejectingRevokedTokenKeepsOtherLogin() {
        String loggedOut = service.issue(USER_ID);
        String rotatedBeforeLogout = service.rotate(loggedOut).rawToken();
        service.revokeAllForUser(USER_ID);
        String otherLogin = service.issue(USER_ID);

        clock.plusSeconds(60);
        assertRejected(loggedOut, AuthErrorCode.SESSION_INVALID);
        assertRejected(rotatedBeforeLogout, AuthErrorCode.SESSION_INVALID);

        assertThat(liveTokens()).hasSize(1);
        assertThat(service.rotate(otherLogin).userId()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("전체 끊기는 다른 사용자의 토큰과 유예를 건드리지 않는다")
    void revokeAllLeavesOtherUsersAlone() {
        String otherUser = "01hqt75other00000000000000";
        String othersFirst = service.issue(otherUser);
        String othersSecond = service.rotate(othersFirst).rawToken();
        service.issue(USER_ID);

        service.revokeAllForUser(USER_ID);

        assertThat(service.rotate(othersFirst).userId()).isEqualTo(otherUser);
        assertThat(service.rotate(othersSecond).userId()).isEqualTo(otherUser);
    }
}
