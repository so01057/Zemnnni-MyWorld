package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.EncryptionUtil;
import com.zemnnni.invest.domain.notification.entity.InvUserKakaoAuth;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * @작성자 : zemnnni
 * @파일명 : KakaoConnectService
 * @작성일 : 2026-10-24
 * @설명 : 카카오 알림 연결: OAuth 인가 URL 발급(1회용 state 저장), 콜백 처리(state 확인 → 토큰 교환·암호화 저장), 연결 해제.
 */
@Slf4j
@Service
public class KakaoConnectService {

    /** 콜백 처리 결과. 컨트롤러가 프론트로 돌려보낼 때 kakao= 파라미터 값으로 쓴다. */
    public enum ConnectResult {
        CONNECTED("connected"),
        NO_CONSENT("no_consent"),
        ERROR("error");

        private final String redirectValue;

        ConnectResult(final String redirectValue) {
            this.redirectValue = redirectValue;
        }

        public String redirectValue() {
            return redirectValue;
        }
    }

    private static final int STATE_TTL_MINUTES = 5;

    private final NotificationSettingService notificationSettingService;
    private final KakaoNotificationService kakaoNotificationService;
    private final EncryptionUtil encryptionUtil;
    private final JdbcTemplate jdbcTemplate;

    @Value("${invest.kakao.app-key:}")
    private String kakaoAppKey;

    @Value("${invest.kakao.redirect-uri:}")
    private String kakaoRedirectUri;

    public KakaoConnectService(final NotificationSettingService notificationSettingService,
                               final KakaoNotificationService kakaoNotificationService,
                               final EncryptionUtil encryptionUtil,
                               final JdbcTemplate jdbcTemplate) {
        this.notificationSettingService = notificationSettingService;
        this.kakaoNotificationService = kakaoNotificationService;
        this.encryptionUtil = encryptionUtil;
        this.jdbcTemplate = jdbcTemplate;
    }

    /* 카카오 인가 URL. 만료된 state를 정리하고 새 state를 5분 유효로 저장한다 */
    public String createAuthUrl(final String userId) {
        if (kakaoAppKey == null || kakaoAppKey.isBlank()) {
            throw new ZemnnniException(InvestErrorCode.KAKAO_NOT_CONFIGURED);
        }
        String state = UUID.randomUUID().toString().replace("-", "");
        jdbcTemplate.update("DELETE FROM inv_kakao_oauth_state WHERE expires_at < NOW()");
        jdbcTemplate.update(
                "INSERT INTO inv_kakao_oauth_state (state, user_id, expires_at, create_dt) VALUES (?, ?, ?, NOW())",
                state, userId, LocalDateTime.now().plusMinutes(STATE_TTL_MINUTES));

        String url = "https://kauth.kakao.com/oauth/authorize"
                + "?client_id=" + kakaoAppKey
                + "&redirect_uri=" + URLEncoder.encode(kakaoRedirectUri, StandardCharsets.UTF_8)
                + "&response_type=code"
                + "&scope=talk_message"
                + "&prompt=consent"
                + "&state=" + state;
        log.info("[KakaoConnectService] 카카오 OAuth URL 생성 - userId: {}, redirectUri: {}", userId, kakaoRedirectUri);
        return url;
    }

    /* 콜백: state를 1회용으로 꺼내 사용자를 찾고, 인가 코드를 토큰으로 바꿔 암호화 저장한다 */
    public ConnectResult connect(final String code, final String state) {
        List<String> rows = jdbcTemplate.queryForList(
                "DELETE FROM inv_kakao_oauth_state WHERE state = ? AND expires_at >= NOW() RETURNING user_id",
                String.class, state);
        String userId = rows.isEmpty() ? null : rows.get(0);
        if (userId == null) {
            log.warn("[KakaoConnectService] 카카오 콜백: state 불일치 또는 만료 - state: {}", state);
            return ConnectResult.ERROR;
        }

        Map<String, Object> tokens = kakaoNotificationService.exchangeCode(code, kakaoRedirectUri);
        String accessToken = (String) tokens.get("accessToken");
        String refreshToken = (String) tokens.get("refreshToken");
        int expiresIn = (int) tokens.get("expiresIn");
        String grantedScope = (String) tokens.getOrDefault("scope", "");

        if (!grantedScope.contains("talk_message")) {
            log.warn("[KakaoConnectService] 카카오 콜백: talk_message 미동의 - userId: {}, scope: {}", userId, grantedScope);
            return ConnectResult.NO_CONSENT;
        }

        notificationSettingService.saveKakaoTokens(
                userId,
                encryptionUtil.encrypt(accessToken),
                refreshToken.isBlank() ? null : encryptionUtil.encrypt(refreshToken),
                LocalDateTime.now().plusSeconds(expiresIn));
        log.info("[KakaoConnectService] 카카오 연결 완료 - userId: {}", userId);
        return ConnectResult.CONNECTED;
    }

    /* 연결 해제 전 카카오 앱 unlink → 재연결 시 완전히 새 동의 흐름을 보장 */
    public void disconnect(final String userId) {
        InvUserKakaoAuth kakaoAuth = notificationSettingService.getKakaoAuth(userId);
        if (kakaoAuth != null && kakaoAuth.getKakaoAccessToken() != null) {
            kakaoNotificationService.unlinkKakao(kakaoAuth);
        }
        notificationSettingService.disconnectKakao(userId);
    }
}
