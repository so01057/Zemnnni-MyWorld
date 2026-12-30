/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRedisStore
 * @작성일 : 2026-12-30
 * @설명 : 살아 있는 개인 API 키를 게이트웨이가 읽을 수 있게 Redis에 둔다(T-159a). 키 이름에는 원문이 아니라 해시가 들어간다.
 *         행 잠금을 쥔 채 부르므로 제한 시간까지만 기다리고, 넘기거나 실패하면 예외로 끝난다.
 *         기다리기를 그만둔 쓰기도 뒤늦게 Redis에 닿을 수 있다. 그래서 쓰기 전에 쓰기표를 받고(openWrite), 그 뒤에 그 사용자의 키를
 *         지운 일이 있거나 쓰기표가 오래됐으면 Redis 안의 스크립트가 쓰지 않는다(T-159e)
 */
package com.zemnnni.auth.domain.apikey.support;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.global.redis.BoundedRedisCalls;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.UlidUtils;
import jakarta.annotation.PreDestroy;
import org.springframework.dao.ConcurrencyFailureException;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.stream.Stream;

@Component
public class ApiKeyRedisStore {

    /* 다시 쓰는 주기(5분)의 세 배. auth가 이보다 오래 멈추면 키는 통하지 않는다 */
    public static final Duration TTL = Duration.ofMinutes(15);
    /* 쓰기표로 쓸 수 있는 시간. 지운 표시는 이보다 훨씬 오래 남으므로, 표시가 사라진 뒤에 닿은 쓰기는 이 시간에 걸린다 */
    static final Duration TICKET_MAX_AGE = Duration.ofSeconds(30);
    static final Duration REMOVED_MARK_TTL = Duration.ofHours(1);
    /* 그 사용자의 키를 마지막으로 지운 표시. 뒤에 사용자 id가 붙고, 값은 지울 때마다 다르다 */
    static final String REMOVED_MARK_PREFIX = "auth:apikey:removed:";
    private static final long LIMIT_MS = 2000;

    /* 쓰기표: 지금(Redis의 시각, 초)과 지금의 표시 */
    static final RedisScript<String> OPEN_WRITE = new DefaultRedisScript<>("""
            return redis.call('TIME')[1] .. ':' .. (redis.call('GET', KEYS[1]) or '')
            """, String.class);

    /* 쓰기표를 받은 뒤로 표시가 그대로이고 쓰기표가 오래되지 않았을 때만 쓴다. 썼으면 1 */
    static final RedisScript<Long> WRITE = new DefaultRedisScript<>("""
            local issued, mark = string.match(ARGV[1], '^(%d+):(.*)$')
            if (redis.call('GET', KEYS[1]) or '') ~= mark then return 0 end
            if redis.call('TIME')[1] - issued > tonumber(ARGV[2]) then return 0 end
            for i = 2, #KEYS do
              redis.call('SET', KEYS[i], ARGV[i + 2], 'EX', ARGV[3])
            end
            return 1
            """, Long.class);

    /* 표시를 새로 남기고 지운다 */
    static final RedisScript<Long> REMOVE = new DefaultRedisScript<>("""
            redis.call('SET', KEYS[1], ARGV[1], 'EX', ARGV[2])
            for i = 2, #KEYS do
              redis.call('DEL', KEYS[i])
            end
            return 1
            """, Long.class);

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

    /* 쓰기표를 받는다. 사용자 행을 잠근 뒤, 쓸 키를 DB에서 읽거나 DB에 넣기 전에 부른다 */
    public String openWrite(final String userId) {
        return calls.call(LIMIT_MS, () -> stringRedisTemplate.execute(OPEN_WRITE, List.of(removedMarkKey(userId))));
    }

    /* 한 사용자의 키를 쓰고 TTL을 새로 건다. 쓰기표가 더는 맞지 않으면 아무것도 쓰지 않고 예외로 끝난다 */
    public void put(final String userId, final String ticket, final List<ApiKey> apiKeys) {
        final List<String> redisKeys = new ArrayList<>(List.of(removedMarkKey(userId)));
        final List<String> args = new ArrayList<>(List.of(ticket, String.valueOf(TICKET_MAX_AGE.toSeconds()), String.valueOf(TTL.toSeconds())));
        apiKeys.forEach(apiKey -> {
            redisKeys.add(AuthConstants.apiKeyKey(apiKey.getKeyHash()));
            args.add(toJson(apiKey));
        });
        final Long written = calls.call(LIMIT_MS, () -> stringRedisTemplate.execute(WRITE, redisKeys, args.toArray()));
        if (!Long.valueOf(1).equals(written)) {
            throw new ConcurrencyFailureException("[ApiKeyRedisStore] 쓰기표가 맞지 않아 API 키를 쓰지 않음");
        }
    }

    /* 한 사용자의 키를 지운다. 마지막으로 쓴 시각도 함께 지운다. 이보다 먼저 받은 쓰기표로는 더 쓰지 못한다 */
    public void remove(final String userId, final List<ApiKey> apiKeys) {
        if (apiKeys.isEmpty()) {
            return;
        }
        final List<String> redisKeys = Stream.concat(Stream.of(removedMarkKey(userId)), apiKeys.stream()
                .flatMap(apiKey -> Stream.of(AuthConstants.apiKeyKey(apiKey.getKeyHash()), AuthConstants.apiKeyUsedKey(apiKey.getId()))))
                .toList();
        calls.run(LIMIT_MS, () -> stringRedisTemplate.execute(REMOVE, redisKeys, UlidUtils.generate(),
                String.valueOf(REMOVED_MARK_TTL.toSeconds())));
    }

    /* 마지막으로 쓴 시각(epoch 밀리초의 글자)을 받은 순서대로 돌려준다. 없으면 null이 들어 있다 */
    public List<String> findUsedTimes(final List<ApiKey> apiKeys) {
        final List<String> redisKeys = apiKeys.stream().map(apiKey -> AuthConstants.apiKeyUsedKey(apiKey.getId())).toList();
        return calls.call(LIMIT_MS, () -> stringRedisTemplate.opsForValue().multiGet(redisKeys));
    }

    private static String removedMarkKey(final String userId) {
        return REMOVED_MARK_PREFIX + userId;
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
