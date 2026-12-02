/**
 * @작성자 : jaemin.shin
 * @파일명 : KakaoNotificationService
 * @작성일 : 2026-06-26
 * @설명 : 카카오톡 나에게 보내기 API 연동
 *         토큰 만료 시 자동 갱신 후 재시도. 토큰은 유저당 1개(InvUserKakaoAuth) 공용.
 */
package com.zemnnni.invest.domain.notification.service;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.common.util.EncryptionUtil;
import com.zemnnni.invest.domain.notification.entity.InvUserKakaoAuth;
import com.zemnnni.invest.domain.notification.repository.UserKakaoAuthRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.MediaType;
import org.springframework.util.LinkedMultiValueMap;
import org.springframework.util.MultiValueMap;
import org.springframework.web.reactive.function.BodyInserters;
import org.springframework.web.reactive.function.client.WebClient;

import java.time.LocalDateTime;
import java.util.Map;

@Slf4j
public class KakaoNotificationService {

    private static final String KAKAO_TOKEN_URL   = "https://kauth.kakao.com/oauth/token";
    private static final String KAKAO_MESSAGE_URL = "https://kapi.kakao.com/v2/api/talk/memo/default/send";

    private final UserKakaoAuthRepository userKakaoAuthRepository;
    private final EncryptionUtil   encryptionUtil;
    private final ObjectMapper     objectMapper;
    private final WebClient        webClient;
    private final String           kakaoAppKey;
    private final String           kakaoAppSecret;

    public KakaoNotificationService(UserKakaoAuthRepository userKakaoAuthRepository,
                                    EncryptionUtil encryptionUtil,
                                    ObjectMapper objectMapper,
                                    String kakaoAppKey,
                                    String kakaoAppSecret) {
        this.userKakaoAuthRepository = userKakaoAuthRepository;
        this.encryptionUtil          = encryptionUtil;
        this.objectMapper            = objectMapper;
        this.webClient               = WebClient.create();
        this.kakaoAppKey             = kakaoAppKey;
        this.kakaoAppSecret          = kakaoAppSecret;
    }

    /* 카카오톡 나에게 보내기 */
    public void sendToMe(InvUserKakaoAuth auth, String text) {
        String accessToken = getValidAccessToken(auth);
        if (accessToken == null) {
            log.warn("[KakaoNotificationService] 유효한 카카오 토큰 없음 - userId: {}", auth.getUserId());
            return;
        }
        if (!doSend(auth.getUserId(), accessToken, text)) {
            /* 선제 갱신에서 토큰이 살아있다고 판단했으나 실제 401 등으로 실패한 경우 → 강제 갱신 후 1회 재시도 */
            log.info("[KakaoNotificationService] 발송 실패, 토큰 강제 갱신 후 재시도 - userId: {}", auth.getUserId());
            String refreshed = refreshToken(auth);
            if (refreshed != null) {
                doSend(auth.getUserId(), refreshed, text);
            }
        }
    }

    /* 실제 HTTP 발송 - 성공 시 true, 실패 시 false 반환 */
    private boolean doSend(String userId, String accessToken, String text) {
        try {
            MultiValueMap<String, String> form = new LinkedMultiValueMap<>();
            form.add("template_object", buildTextTemplate(text));

            webClient.post()
                    .uri(KAKAO_MESSAGE_URL)
                    .header("Authorization", "Bearer " + accessToken)
                    .contentType(MediaType.APPLICATION_FORM_URLENCODED)
                    .body(BodyInserters.fromFormData(form))
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            log.info("[KakaoNotificationService] 카카오톡 발송 완료 - userId: {}", userId);
            return true;
        } catch (Exception e) {
            log.warn("[KakaoNotificationService] 카카오톡 발송 실패 - userId: {}: {}", userId, e.getMessage());
            return false;
        }
    }

    /* 토큰 유효성 확인 후 필요 시 갱신 */
    private String getValidAccessToken(InvUserKakaoAuth auth) {
        if (auth.getKakaoAccessToken() == null) return null;

        /* 만료 10분 전이면 갱신 */
        if (auth.getKakaoTokenExpiresAt() != null
                && auth.getKakaoTokenExpiresAt().isAfter(LocalDateTime.now().plusMinutes(10))) {
            return encryptionUtil.decrypt(auth.getKakaoAccessToken());
        }

        /* 갱신 시도 */
        return refreshToken(auth);
    }

    /* 리프레시 토큰으로 액세스 토큰 갱신 */
    private String refreshToken(InvUserKakaoAuth auth) {
        if (auth.getKakaoRefreshToken() == null) return null;
        try {
            String refreshToken = encryptionUtil.decrypt(auth.getKakaoRefreshToken());

            MultiValueMap<String, String> form = new LinkedMultiValueMap<>();
            form.add("grant_type", "refresh_token");
            form.add("client_id", kakaoAppKey);
            if (kakaoAppSecret != null && !kakaoAppSecret.isBlank()) form.add("client_secret", kakaoAppSecret);
            form.add("refresh_token", refreshToken);

            String body = webClient.post()
                    .uri(KAKAO_TOKEN_URL)
                    .contentType(MediaType.APPLICATION_FORM_URLENCODED)
                    .body(BodyInserters.fromFormData(form))
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            JsonNode node = objectMapper.readTree(body);
            String newAccessToken = node.path("access_token").asText();
            int expiresIn = node.path("expires_in").asInt(21600);

            /* 갱신된 토큰 저장 */
            auth.setKakaoAccessToken(encryptionUtil.encrypt(newAccessToken));
            auth.setKakaoTokenExpiresAt(LocalDateTime.now().plusSeconds(expiresIn));

            /* refresh_token도 새로 발급된 경우 갱신 */
            if (node.has("refresh_token")) {
                auth.setKakaoRefreshToken(encryptionUtil.encrypt(node.path("refresh_token").asText()));
            }
            userKakaoAuthRepository.save(auth);

            log.info("[KakaoNotificationService] 카카오 토큰 갱신 완료 - userId: {}", auth.getUserId());
            return newAccessToken;
        } catch (Exception e) {
            log.error("[KakaoNotificationService] 카카오 토큰 갱신 실패 - userId: {}: {}", auth.getUserId(), e.getMessage());
            return null;
        }
    }

    private String buildTextTemplate(String text) {
        try {
            return objectMapper.writeValueAsString(Map.of(
                    "object_type", "text",
                    "text", text,
                    "link", Map.of("web_url", "about:blank", "mobile_web_url", "about:blank")
            ));
        } catch (Exception e) {
            return "{\"object_type\":\"text\",\"text\":\"브리핑\",\"link\":{\"web_url\":\"about:blank\"}}";
        }
    }

    /* 연결 해제 시 Kakao 앱 unlink → 재연결 시 완전 새 동의 플로우 보장 */
    public void unlinkKakao(InvUserKakaoAuth auth) {
        try {
            String accessToken = getValidAccessToken(auth);
            if (accessToken == null) {
                log.warn("[KakaoNotificationService] unlink 스킵: 유효한 토큰 없음 - userId: {}", auth.getUserId());
                return;
            }
            webClient.post()
                    .uri("https://kapi.kakao.com/v1/user/unlink")
                    .header("Authorization", "Bearer " + accessToken)
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();
            log.info("[KakaoNotificationService] 카카오 앱 unlink 완료 - userId: {}", auth.getUserId());
        } catch (Exception e) {
            log.warn("[KakaoNotificationService] 카카오 앱 unlink 실패 (무시): {}", e.getMessage());
        }
    }

    /* OAuth 코드 → 토큰 교환 (콜백에서 사용) */
    public Map<String, Object> exchangeCode(String code, String redirectUri) {
        MultiValueMap<String, String> form = new LinkedMultiValueMap<>();
        form.add("grant_type", "authorization_code");
        form.add("client_id", kakaoAppKey);
        if (kakaoAppSecret != null && !kakaoAppSecret.isBlank()) form.add("client_secret", kakaoAppSecret);
        form.add("redirect_uri", redirectUri);
        form.add("code", code);

        log.info("[KakaoNotificationService] 토큰 교환 요청 - client_id: {}, redirect_uri: {}, secretSet: {}",
                kakaoAppKey, redirectUri, (kakaoAppSecret != null && !kakaoAppSecret.isBlank()));

        try {
            String body = webClient.post()
                    .uri(KAKAO_TOKEN_URL)
                    .contentType(MediaType.APPLICATION_FORM_URLENCODED)
                    .body(BodyInserters.fromFormData(form))
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            JsonNode node = objectMapper.readTree(body);
            return Map.of(
                    "accessToken",  node.path("access_token").asText(),
                    "refreshToken", node.path("refresh_token").asText(""),
                    "expiresIn",    node.path("expires_in").asInt(21600),
                    "scope",        node.path("scope").asText("")
            );
        } catch (Exception e) {
            String kakaoBody = "";
            if (e instanceof org.springframework.web.reactive.function.client.WebClientResponseException wce) {
                kakaoBody = wce.getResponseBodyAsString();
            }
            log.error("[KakaoNotificationService] 코드 교환 실패 - exClass: {}, msg: {}, kakaoBody: {}",
                    e.getClass().getSimpleName(), e.getMessage(), kakaoBody);
            throw new RuntimeException("카카오 토큰 교환 실패: " + (kakaoBody.isEmpty() ? e.getMessage() : kakaoBody));
        }
    }
}
