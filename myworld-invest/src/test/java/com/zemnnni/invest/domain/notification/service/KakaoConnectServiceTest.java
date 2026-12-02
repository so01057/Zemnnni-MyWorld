package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.EncryptionUtil;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.util.ReflectionTestUtils;

import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : KakaoConnectServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 컨트롤러에서 옮긴 카카오 알림 연결 — 앱 키 미설정, 1회용 state 불일치, 메시지 권한 미동의, 정상 연결 (A-5d)
 */
@ExtendWith(MockitoExtension.class)
class KakaoConnectServiceTest {

    @Mock private NotificationSettingService notificationSettingService;
    @Mock private KakaoNotificationService kakaoNotificationService;
    @Mock private EncryptionUtil encryptionUtil;
    @Mock private JdbcTemplate jdbcTemplate;

    @InjectMocks
    private KakaoConnectService service;

    @Test
    @DisplayName("카카오 앱 키가 없으면 인가 URL을 만들지 않고 KAKAO_NOT_CONFIGURED")
    void missingAppKey() {
        ReflectionTestUtils.setField(service, "kakaoAppKey", "");

        assertThatThrownBy(() -> service.createAuthUrl("u1"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(InvestErrorCode.KAKAO_NOT_CONFIGURED);
    }

    @Test
    @DisplayName("state가 없거나 만료면 토큰 교환 없이 ERROR")
    void unknownState() {
        given(jdbcTemplate.queryForList(anyString(), eq(String.class), eq("bad"))).willReturn(List.of());

        assertThat(service.connect("code", "bad")).isEqualTo(KakaoConnectService.ConnectResult.ERROR);
        verify(kakaoNotificationService, never()).exchangeCode(any(), any());
    }

    @Test
    @DisplayName("메시지 전송 권한(talk_message)을 동의하지 않으면 저장하지 않고 NO_CONSENT")
    void noTalkMessageConsent() {
        given(jdbcTemplate.queryForList(anyString(), eq(String.class), eq("st"))).willReturn(List.of("u1"));
        given(kakaoNotificationService.exchangeCode(eq("code"), any())).willReturn(
                Map.of("accessToken", "a", "refreshToken", "r", "expiresIn", 3600, "scope", "profile_nickname"));

        assertThat(service.connect("code", "st")).isEqualTo(KakaoConnectService.ConnectResult.NO_CONSENT);
        verify(notificationSettingService, never()).saveKakaoTokens(any(), any(), any(), any());
    }

    @Test
    @DisplayName("정상 연결이면 토큰을 암호화해 저장하고 CONNECTED")
    void connects() {
        given(jdbcTemplate.queryForList(anyString(), eq(String.class), eq("st"))).willReturn(List.of("u1"));
        given(kakaoNotificationService.exchangeCode(eq("code"), any())).willReturn(
                Map.of("accessToken", "a", "refreshToken", "r", "expiresIn", 3600, "scope", "talk_message"));
        given(encryptionUtil.encrypt("a")).willReturn("enc-a");
        given(encryptionUtil.encrypt("r")).willReturn("enc-r");

        assertThat(service.connect("code", "st")).isEqualTo(KakaoConnectService.ConnectResult.CONNECTED);
        verify(notificationSettingService).saveKakaoTokens(eq("u1"), eq("enc-a"), eq("enc-r"), any());
    }
}
