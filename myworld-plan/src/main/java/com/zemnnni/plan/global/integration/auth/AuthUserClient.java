/**
 * @작성자 : jaemin.shin
 * @파일명 : AuthUserClient
 * @작성일 : 2026-07-22
 * @설명 : 캘린더 멤버가 이 캘린더에서 별명을 설정하지 않았을 때, 원본 ULID 대신
 *         가입 시 등록한 계정 닉네임을 기본 표시명으로 쓰기 위한 auth 서비스 내부 조회 클라이언트.
 *         auth 서비스가 내려가 있거나 응답이 늦어도 캘린더/생리 화면이 막히면 안 되므로
 *         실패 시 예외를 던지지 않고 조용히 empty를 반환한다.
 */
package com.zemnnni.plan.global.integration.auth;

import com.fasterxml.jackson.databind.JsonNode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.stereotype.Component;
import org.springframework.web.reactive.function.client.WebClient;

import java.time.Duration;
import java.util.Optional;

@Slf4j
@Component
public class AuthUserClient {

    private static final Duration TIMEOUT = Duration.ofSeconds(2);

    private final WebClient webClient;

    public AuthUserClient(@Qualifier("authServiceWebClient") WebClient webClient) {
        this.webClient = webClient;
    }

    public Optional<String> findNickname(final String userId) {
        try {
            /* ApiResponse<T>는 @AllArgsConstructor뿐이라 Jackson 기본 역직렬화가 안 되므로
               공통 DTO를 건드리는 대신 JsonNode로 필요한 "data" 필드만 뽑아 쓴다 */
            JsonNode root = webClient.get()
                    .uri("/api/v1/users/{id}/nickname", userId)
                    .retrieve()
                    .bodyToMono(JsonNode.class)
                    .block(TIMEOUT);

            String nickname = root != null ? root.path("data").asText(null) : null;
            return (nickname != null && !nickname.isBlank()) ? Optional.of(nickname) : Optional.empty();
        } catch (Exception e) {
            log.warn("[AuthUserClient] 계정 닉네임 조회 실패 - userId: {}, message: {}", userId, e.getMessage());
            return Optional.empty();
        }
    }
}
