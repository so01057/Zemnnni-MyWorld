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
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.Clock;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.mock;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.atLeastOnce;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 리프레시 토큰 로테이션(이전 토큰 폐기·새 토큰 발급), 만료·절대 수명(90일, D-4), 폐기 토큰 재사용 감지(유예 30초)와
 *        전체 무효화를 고정 Clock으로 검증 (B-1 ③, B-3)
 */
@ExtendWith(MockitoExtension.class)
class RefreshTokenServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final LocalDateTime NOW = LocalDateTime.of(2026, 10, 24, 12, 0);

    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private SystemSettingService settingService;

    private RefreshTokenService service;

    @BeforeEach
    void setUp() {
        Clock clock = Clock.fixed(NOW.toInstant(ZoneOffset.UTC), ZoneOffset.UTC);
        service = new RefreshTokenService(refreshTokenRepository, settingService, clock, mock(PlatformTransactionManager.class));
    }

    private RefreshToken stored(final LocalDateTime expiresDt, final String revokedYn, final LocalDateTime rotatedDt) {
        return RefreshToken.builder().id("old").userId(USER_ID).tokenHash("hash")
                .expiresDt(expiresDt).revokedYn(revokedYn).rotatedDt(rotatedDt).build();
    }

    private void storedTokenIs(final RefreshToken token) {
        given(refreshTokenRepository.findByTokenHash(anyString())).willReturn(Optional.of(token));
    }

    @Test
    @DisplayName("쿠키가 없으면 REFRESH_COOKIE_MISSING, 저장되지 않은 토큰이면 SESSION_INVALID")
    void missingOrUnknownToken() {
        assertThatThrownBy(() -> service.rotate(" "))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.REFRESH_COOKIE_MISSING);

        given(refreshTokenRepository.findByTokenHash(anyString())).willReturn(Optional.empty());
        assertThatThrownBy(() -> service.rotate("unknown"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("만료 시각이 지난 토큰은 SESSION_EXPIRED")
    void expiredToken() {
        storedTokenIs(stored(NOW.minusSeconds(1), "N", null));

        assertThatThrownBy(() -> service.rotate("raw"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.SESSION_EXPIRED);
    }

    @Test
    @DisplayName("정상 토큰은 이전 토큰을 폐기(대체 ID 기록)하고 만료 30일짜리 새 토큰을 발급한다")
    void rotatesValidToken() {
        /* given */
        RefreshToken old = stored(NOW.plusDays(10), "N", null);
        storedTokenIs(old);
        given(settingService.getInt(eq(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS), eq(30))).willReturn(30);

        /* when */
        RefreshTokenService.RotationResult result = service.rotate("raw");

        /* then */
        assertThat(result.userId()).isEqualTo(USER_ID);
        assertThat(result.rawToken()).isNotBlank().isNotEqualTo("raw");
        assertThat(old.getRevokedYn()).isEqualTo("Y");
        ArgumentCaptor<RefreshToken> saved = ArgumentCaptor.forClass(RefreshToken.class);
        verify(refreshTokenRepository, atLeastOnce()).save(saved.capture());
        RefreshToken issued = saved.getAllValues().stream().filter(t -> !t.getId().equals("old")).findFirst().orElseThrow();
        assertThat(old.getReplacedById()).isEqualTo(issued.getId());
        assertThat(old.getRotatedDt()).isEqualTo(NOW);
        assertThat(issued.getExpiresDt()).isEqualTo(NOW.plusDays(30));
        assertThat(issued.getRevokedYn()).isEqualTo("N");
        assertThat(issued.getTokenHash()).hasSize(64).isNotEqualTo(result.rawToken());
    }

    @Test
    @DisplayName("갱신으로 바뀐 토큰을 유예(30초)가 지나 다시 쓰면 그 사용자의 토큰을 전부 폐기한다")
    void reuseAfterGraceRevokesAll() {
        /* given */
        storedTokenIs(stored(NOW.plusDays(10), "Y", NOW.minusSeconds(31)));
        RefreshToken other = stored(NOW.plusDays(5), "N", null);
        given(refreshTokenRepository.findAllByUserIdAndRevokedYn(USER_ID, "N")).willReturn(List.of(other));

        /* when & then */
        assertThatThrownBy(() -> service.rotate("raw"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.REFRESH_TOKEN_REUSED);
        assertThat(other.getRevokedYn()).isEqualTo("Y");
        verify(refreshTokenRepository).saveAll(List.of(other));
    }

    @Test
    @DisplayName("갱신으로 바뀐 토큰은 유예 30초 안이면(여러 앱 동시 갱신) 새 토큰을 발급하고 전체 폐기하지 않는다")
    void reuseWithinGraceIsAllowed() {
        /* given */
        storedTokenIs(stored(NOW.plusDays(10), "Y", NOW.minusSeconds(10)));
        given(settingService.getInt(eq(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS), eq(30))).willReturn(30);

        /* when */
        RefreshTokenService.RotationResult result = service.rotate("raw");

        /* then */
        assertThat(result.userId()).isEqualTo(USER_ID);
        verify(refreshTokenRepository, never()).findAllByUserIdAndRevokedYn(any(), any());
    }

    @Test
    @DisplayName("로그인 후 절대 수명(90일)이 지나면 슬라이딩 만료가 남아 있어도 SESSION_EXPIRED")
    void absoluteLifetimeExceeded() {
        RefreshToken old = RefreshToken.builder().id("old").userId(USER_ID).tokenHash("hash")
                .expiresDt(NOW.plusDays(10)).absoluteExpiresDt(NOW.minusSeconds(1)).revokedYn("N").build();
        storedTokenIs(old);

        assertThatThrownBy(() -> service.rotate("raw"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.SESSION_EXPIRED);
    }

    @Test
    @DisplayName("로테이션한 토큰은 절대 만료를 이어받고, 만료일은 절대 만료를 넘지 않는다")
    void rotationInheritsAbsoluteExpiry() {
        /* given: 절대 만료까지 5일 남음, 설정 만료 30일 */
        RefreshToken old = RefreshToken.builder().id("old").userId(USER_ID).tokenHash("hash")
                .expiresDt(NOW.plusDays(10)).absoluteExpiresDt(NOW.plusDays(5)).revokedYn("N").build();
        storedTokenIs(old);
        given(settingService.getInt(eq(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS), eq(30))).willReturn(30);

        /* when */
        service.rotate("raw");

        /* then */
        ArgumentCaptor<RefreshToken> saved = ArgumentCaptor.forClass(RefreshToken.class);
        verify(refreshTokenRepository, atLeastOnce()).save(saved.capture());
        RefreshToken issued = saved.getAllValues().stream().filter(t -> !t.getId().equals("old")).findFirst().orElseThrow();
        assertThat(issued.getAbsoluteExpiresDt()).isEqualTo(NOW.plusDays(5));
        assertThat(issued.getExpiresDt()).isEqualTo(NOW.plusDays(5));
    }

    @Test
    @DisplayName("로그인 발급 토큰의 절대 만료는 발급 시각 + 90일")
    void issueSetsAbsoluteExpiry() {
        given(settingService.getInt(eq(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS), eq(30))).willReturn(30);

        service.issue(USER_ID);

        ArgumentCaptor<RefreshToken> saved = ArgumentCaptor.forClass(RefreshToken.class);
        verify(refreshTokenRepository).save(saved.capture());
        assertThat(saved.getValue().getAbsoluteExpiresDt()).isEqualTo(NOW.plusDays(RefreshTokenService.ABSOLUTE_MAX_DAYS));
        assertThat(saved.getValue().getExpiresDt()).isEqualTo(NOW.plusDays(30));
    }

    @Test
    @DisplayName("설정 만료일이 절대 수명(90일)보다 커도 토큰과 쿠키는 90일을 넘지 않는다")
    void expiryDaysCappedAtAbsoluteMax() {
        given(settingService.getInt(eq(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS), eq(30))).willReturn(365);

        assertThat(service.getExpiryDays()).isEqualTo(RefreshTokenService.ABSOLUTE_MAX_DAYS);

        service.issue(USER_ID);
        ArgumentCaptor<RefreshToken> saved = ArgumentCaptor.forClass(RefreshToken.class);
        verify(refreshTokenRepository).save(saved.capture());
        assertThat(saved.getValue().getExpiresDt()).isEqualTo(NOW.plusDays(RefreshTokenService.ABSOLUTE_MAX_DAYS));
    }
}
