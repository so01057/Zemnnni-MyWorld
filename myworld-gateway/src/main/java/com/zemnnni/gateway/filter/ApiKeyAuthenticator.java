package com.zemnnni.gateway.filter;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.http.HttpHeaders;
import org.springframework.http.server.reactive.ServerHttpRequest;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.util.HexFormat;
import java.util.List;
import java.util.function.LongSupplier;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyAuthenticator
 * @작성일 : 2026-12-31
 * @설명 : X-Api-Key로 온 요청을 키의 주인으로 바꾼다. 살아 있는 키는 auth가 Redis에 해시로 둔다(AuthConstants.apiKeyKey).
 *        모양이 틀린 키, 모르는 키, 끊긴 키는 모두 같은 401이고, Redis를 읽지 못하면 통과시키지 않고 503이다.
 *        로그에는 키 id, 가린 경로, 결과만 남긴다. 키 원문도 해시도(Redis의 키 이름에 들어 있다) 남기지 않는다.
 *        요청 수는 이 프로세스의 메모리에서 센다. 게이트웨이를 여러 개 띄우면 한도가 그 수만큼 늘어난다.
 */
@Slf4j
class ApiKeyAuthenticator {

    private static final Pattern KEY_FORMAT = Pattern.compile("mwk_[0-9A-Za-z]{43}");
    /* auth가 5분마다 읽어 DB에 옮긴다. 그보다 넉넉히 길게 둔다 */
    private static final Duration USED_TTL = Duration.ofDays(1);
    private static final int ONCE_PER_MINUTE = 1;
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final RedisValueLookup lookup;
    private final ReactiveStringRedisTemplate redis;
    private final ApiKeyRateLimitProperties limits;
    private final TokenBuckets keyRequests;
    private final TokenBuckets rejectedRequests;
    private final TokenBuckets usedWrites;
    private final TokenBuckets logLines;

    ApiKeyAuthenticator(final RedisValueLookup lookup, final ReactiveStringRedisTemplate redis,
                        final ApiKeyRateLimitProperties limits, final LongSupplier nanoTime) {
        this.lookup = lookup;
        this.redis = redis;
        this.limits = limits;
        this.keyRequests = new TokenBuckets(limits.maxEntries(), nanoTime);
        this.rejectedRequests = new TokenBuckets(limits.maxEntries(), nanoTime);
        this.usedWrites = new TokenBuckets(limits.maxEntries(), nanoTime);
        this.logLines = new TokenBuckets(limits.maxEntries(), nanoTime);
    }

    sealed interface Decision {
    }

    record Accepted(String userId, String keyId) implements Decision {
    }

    /* retryAfterSeconds가 0이면 Retry-After를 싣지 않는다 */
    record Rejected(ErrorCode errorCode, long retryAfterSeconds) implements Decision {
    }

    /* auth가 쓰는 값. auth가 칸을 더해도 읽히게 모르는 칸은 넘어간다 */
    @JsonIgnoreProperties(ignoreUnknown = true)
    private record Entry(String userId, String keyId, List<String> scopes) {
    }

    /* path는 받지 않는 경로 모양을 거른 뒤의 디코드한 경로, logPath는 가린 경로다 */
    Mono<Decision> authenticate(final ServerHttpRequest request, final String method, final String path, final String logPath) {
        List<String> values = request.getHeaders().getOrEmpty(AuthConstants.API_KEY_HEADER);
        if (values.size() != 1 || request.getHeaders().containsKey(HttpHeaders.AUTHORIZATION)) {
            log.info("[ApiKeyAuthenticator] API 키가 여럿이거나 Authorization과 함께 온 요청 거절 path={}", logPath);
            return Mono.just(new Rejected(CommonErrorCode.INVALID_REQUEST, 0));
        }
        String key = values.get(0);
        if (key == null || !KEY_FORMAT.matcher(key).matches()) {
            return Mono.just(rejectKey(request, logPath));
        }
        /* 오류 처리는 이 조회에서 끝낸다. 읽은 값이 이상한 것도 읽지 못한 것으로 본다 */
        return lookup.find(AuthConstants.apiKeyKey(hash(key)))
                .map(value -> value.isEmpty() ? rejectKey(request, logPath) : decide(parse(value), method, path, logPath))
                .onErrorResume(e -> {
                    log.warn("[ApiKeyAuthenticator] API 키를 확인하지 못해 503으로 거절 path={} reason={}", logPath, e.getClass().getSimpleName());
                    return Mono.just(new Rejected(CommonErrorCode.SERVICE_UNAVAILABLE, JwtAuthorizationFilter.LOOKUP_FAILED_RETRY_AFTER_SECONDS));
                });
    }

    private Decision decide(final Entry entry, final String method, final String path, final String logPath) {
        String keyId = entry.keyId();
        long retryAfterSeconds = keyRequests.take(keyId, limits.perKeyPerMinute());
        if (retryAfterSeconds > 0) {
            if (logLines.take("key " + keyId, ONCE_PER_MINUTE) == 0) {
                log.warn("[ApiKeyAuthenticator] API 키의 요청 수 제한 keyId={} path={}", keyId, logPath);
            }
            return new Rejected(GatewayErrorCode.TOO_MANY_REQUESTS, retryAfterSeconds);
        }
        if (!ApiKeyPermission.allows(entry.scopes(), method, path)) {
            log.info("[ApiKeyAuthenticator] API 키로 부를 수 없는 경로 차단 keyId={} path={}", keyId, logPath);
            return new Rejected(CommonErrorCode.FORBIDDEN, 0);
        }
        log.info("[ApiKeyAuthenticator] API 키 확인 keyId={} path={}", keyId, logPath);
        writeUsedTime(keyId);
        return new Accepted(entry.userId(), keyId);
    }

    private Rejected rejectKey(final ServerHttpRequest request, final String logPath) {
        ClientAddress client = ClientAddress.of(request);
        long retryAfterSeconds = rejectedRequests.take(client.key(), limits.rejectedPerMinute());
        if (retryAfterSeconds == 0) {
            log.info("[ApiKeyAuthenticator] 쓸 수 없는 API 키 차단 path={}", logPath);
            return new Rejected(CommonErrorCode.UNAUTHORIZED, 0);
        }
        if (logLines.take("client " + client.key(), ONCE_PER_MINUTE) == 0) {
            log.warn("[ApiKeyAuthenticator] 쓸 수 없는 API 키의 요청 수 제한 path={}", logPath);
        }
        return new Rejected(GatewayErrorCode.TOO_MANY_REQUESTS, retryAfterSeconds);
    }

    /* 요청은 이 쓰기를 기다리지 않고, 실패해도 그대로 지나간다 */
    private void writeUsedTime(final String keyId) {
        if (usedWrites.take(keyId, ONCE_PER_MINUTE) > 0) {
            return;
        }
        Mono.defer(() -> redis.opsForValue().set(AuthConstants.apiKeyUsedKey(keyId), String.valueOf(System.currentTimeMillis()), USED_TTL))
                .subscribeOn(Schedulers.boundedElastic())
                .subscribe(written -> { }, e -> log.warn("[ApiKeyAuthenticator] API 키를 쓴 시각을 적지 못함 keyId={} reason={}",
                        keyId, e.getClass().getSimpleName()));
    }

    private static Entry parse(final String value) {
        try {
            Entry entry = MAPPER.readValue(value, Entry.class);
            if (entry == null || isBlank(entry.userId()) || isBlank(entry.keyId()) || entry.scopes() == null) {
                throw new IllegalStateException("[ApiKeyAuthenticator] API 키 값에 빠진 칸이 있음");
            }
            return entry;
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("[ApiKeyAuthenticator] API 키 값을 읽지 못함", e);
        }
    }

    private static boolean isBlank(final String value) {
        return value == null || value.isBlank();
    }

    private static String hash(final String key) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(key.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 알고리즘을 사용할 수 없습니다.", e);
        }
    }
}
