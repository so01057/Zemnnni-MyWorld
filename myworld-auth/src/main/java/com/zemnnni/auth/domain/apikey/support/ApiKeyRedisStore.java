/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRedisStore
 * @작성일 : 2026-12-30
 * @설명 : 살아 있는 개인 API 키를 게이트웨이가 읽을 수 있게 Redis에 둔다(T-159a). 키 이름에는 원문이 아니라 해시가 들어간다.
 *         행 잠금을 쥔 채 부르므로 제한 시간까지만 기다리고, 넘기거나 실패하면 예외로 끝난다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.global.redis.BoundedRedisCalls;
import com.zemnnni.common.constants.AuthConstants;
import jakarta.annotation.PreDestroy;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.List;
import java.util.stream.Stream;

@Component
public class ApiKeyRedisStore {

    /* 다시 쓰는 주기(5분)의 세 배. auth가 이보다 오래 멈추면 키는 통하지 않는다 */
    public static final Duration TTL = Duration.ofMinutes(15);
    private static final long LIMIT_MS = 2000;

    /* 게이트웨이가 읽는 값 */
    record Entry(String userId, String keyId, List<String> scopes) {
    }

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;
    private final BoundedRedisCalls calls = new BoundedRedisCalls("auth-api-key", "[ApiKeyRedisStore] API 키 Redis 작업");

    public ApiKeyRedisStore(final StringRedisTemplate stringRedisTemplate, final ObjectMapper objectMapper) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.objectMapper = objectMapper;
    }

    /* 쓰고 TTL을 새로 건다 */
    public void put(final List<ApiKey> apiKeys) {
        calls.run(LIMIT_MS, () -> apiKeys.forEach(apiKey -> stringRedisTemplate.opsForValue()
                .set(AuthConstants.apiKeyKey(apiKey.getKeyHash()), toJson(apiKey), TTL)));
    }

    /* 지운다. 마지막으로 쓴 시각도 함께 지운다 */
    public void remove(final List<ApiKey> apiKeys) {
        if (apiKeys.isEmpty()) {
            return;
        }
        final List<String> redisKeys = apiKeys.stream()
                .flatMap(apiKey -> Stream.of(AuthConstants.apiKeyKey(apiKey.getKeyHash()), AuthConstants.apiKeyUsedKey(apiKey.getId())))
                .toList();
        calls.run(LIMIT_MS, () -> stringRedisTemplate.delete(redisKeys));
    }

    /* 마지막으로 쓴 시각(epoch 밀리초의 글자)을 받은 순서대로 돌려준다. 없으면 null이 들어 있다 */
    public List<String> findUsedTimes(final List<ApiKey> apiKeys) {
        final List<String> redisKeys = apiKeys.stream().map(apiKey -> AuthConstants.apiKeyUsedKey(apiKey.getId())).toList();
        return calls.call(LIMIT_MS, () -> stringRedisTemplate.opsForValue().multiGet(redisKeys));
    }

    private String toJson(final ApiKey apiKey) {
        try {
            return objectMapper.writeValueAsString(new Entry(apiKey.getUserId(), apiKey.getId(), apiKey.scopeList()));
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("[ApiKeyRedisStore] API 키 값을 JSON으로 바꾸지 못함", e);
        }
    }

    @PreDestroy
    void stopCalls() {
        calls.stop();
    }
}
