/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyService
 * @작성일 : 2026-12-30
 * @설명 : 계정의 개인 API 키(T-159a). 만들고, 보고, 끊고, 살아 있는 키를 Redis에 둔다.
 *         키를 바꾸는 일과 Redis에 다시 쓰는 일은 모두 사용자 행을 먼저 잠근다. 그래서 끊는 일과 다시 쓰는 일이 겹쳐도
 *         끊은 키가 Redis에 되살아나지 않는다. 잠금이 풀린 뒤에 늦게 닿는 쓰기는 쓰기표가 막는다(ApiKeyRedisStore).
 *         Redis는 DB에 보낸 뒤 커밋 전에 고친다. 고치지 못하면 바꾼 것도 되돌려진다(탈퇴는 예외).
 *         로그에는 키 id와 결과만 남긴다.
 */
package com.zemnnni.auth.domain.apikey.service;

import com.zemnnni.auth.domain.apikey.ApiKeyScope;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateRequest;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyScopeResponse;
import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import com.zemnnni.auth.domain.apikey.support.ApiKeyCreateLimiter;
import com.zemnnni.auth.domain.apikey.support.ApiKeyGenerator;
import com.zemnnni.auth.domain.apikey.support.ApiKeyRedisStore;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.dao.DataAccessException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Clock;
import java.time.Instant;
import java.time.LocalDateTime;
import java.util.Arrays;
import java.util.List;
import java.util.function.Supplier;

@Slf4j
@Service
public class ApiKeyService {

    static final int MAX_LIVE_KEYS = 10;
    private static final int NAME_MAX_LENGTH = 40;

    private final ApiKeyRepository apiKeyRepository;
    private final ApiKeyRedisStore apiKeyRedisStore;
    private final ApiKeyCreateLimiter apiKeyCreateLimiter;
    private final UserRowLock userRowLock;
    private final Clock clock;

    public ApiKeyService(final ApiKeyRepository apiKeyRepository, final ApiKeyRedisStore apiKeyRedisStore,
                         final ApiKeyCreateLimiter apiKeyCreateLimiter, final UserRowLock userRowLock, final Clock clock) {
        this.apiKeyRepository = apiKeyRepository;
        this.apiKeyRedisStore = apiKeyRedisStore;
        this.apiKeyCreateLimiter = apiKeyCreateLimiter;
        this.userRowLock = userRowLock;
        this.clock = clock;
    }

    public List<ApiKeyScopeResponse> getScopes() {
        return Arrays.stream(ApiKeyScope.values()).map(ApiKeyScopeResponse::of).toList();
    }

    @Transactional(readOnly = true)
    public List<ApiKeyResponse> getLiveKeys(final String userId) {
        return liveKeys(userId).stream().map(ApiKeyResponse::of).toList();
    }

    /* 키 원문은 이 답에만 있다. 다른 검사를 모두 지난 만들기만 횟수에 센다. Redis가 답하지 않으면 503이고 만든 것은 되돌려진다 */
    @Transactional
    public ApiKeyCreateResponse create(final String userId, final ApiKeyCreateRequest request) {
        final String name = checkedName(request.getName());
        final List<String> scopes = checkedScopes(request.getScopes());
        final User user = userRowLock.lockActiveUser(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw new ZemnnniException(AuthErrorCode.ACCOUNT_DISABLED);
        }
        if (apiKeyRepository.countByUserIdAndRevokedDtIsNull(userId) >= MAX_LIVE_KEYS) {
            throw new ZemnnniException(AuthErrorCode.API_KEY_LIMIT_EXCEEDED, MAX_LIVE_KEYS);
        }
        final String ticket = redisOrUnavailable(() -> {
            apiKeyCreateLimiter.take(userId);
            return apiKeyRedisStore.openWrite(userId);
        });

        final String rawKey = ApiKeyGenerator.newRawKey();
        final ApiKey apiKey = apiKeyRepository.saveAndFlush(ApiKey.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .name(name)
                .keyHash(ApiKeyGenerator.hash(rawKey))
                .keyPrefix(ApiKeyGenerator.visiblePrefix(rawKey))
                .scopes(ApiKey.joinScopes(scopes))
                .build());
        redisOrUnavailable(() -> {
            apiKeyRedisStore.put(userId, ticket, List.of(apiKey));
            return null;
        });
        log.info("[ApiKeyService] API 키 만듦 - keyId: {}", apiKey.getId());
        return ApiKeyCreateResponse.of(apiKey, rawKey);
    }

    /* 원인은 예외의 이름만 남긴다. 예외를 붙여 던지면 공통 핸들러가 스택과 문구를 함께 적는다 */
    private static <T> T redisOrUnavailable(final Supplier<T> work) {
        try {
            return work.get();
        } catch (DataAccessException | IllegalStateException e) {
            log.warn("[ApiKeyService] Redis를 쓰지 못해 API 키를 만들지 않음 - 원인: {}", e.getClass().getSimpleName());
            throw new ZemnnniException(AuthErrorCode.API_KEY_CREATE_UNAVAILABLE);
        }
    }

    /* 남의 키, 없는 키, 이미 끊은 키, 키 id 꼴이 아닌 값은 똑같이 404 */
    @Transactional
    public void revoke(final String userId, final String keyId) {
        if (!UlidUtils.isValidUlid(keyId)) {
            throw new ZemnnniException(AuthErrorCode.API_KEY_NOT_FOUND);
        }
        userRowLock.lockActiveUser(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        final ApiKey apiKey = apiKeyRepository.findByIdAndUserIdAndRevokedDtIsNull(keyId, userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.API_KEY_NOT_FOUND));
        apiKey.setRevokedDt(LocalDateTime.now(clock));
        apiKeyRepository.flush();
        apiKeyRedisStore.remove(userId, List.of(apiKey));
        log.info("[ApiKeyService] API 키 끊음 - keyId: {}", apiKey.getId());
    }

    /* 정지한 사용자의 키를 Redis에서 뺀다. 행은 그대로라 다시 살리면 다음 주기에 돌아온다. 사용자 행을 잠근 트랜잭션 안에서 부른다 */
    @Transactional
    public void blockKeysOfUser(final String userId) {
        apiKeyRedisStore.remove(userId, liveKeys(userId));
    }

    /* 탈퇴한 사용자의 키를 지운다. Redis에서 지우지 못해도 탈퇴는 진행하고, 남은 값은 TTL로 끝난다. 사용자 행을 잠근 트랜잭션 안에서 부른다 */
    @Transactional
    public void deleteKeysOfWithdrawnUser(final String userId) {
        final List<ApiKey> liveKeys = liveKeys(userId);
        apiKeyRepository.deleteAllByUserId(userId);
        try {
            apiKeyRedisStore.remove(userId, liveKeys);
        } catch (RuntimeException e) {
            log.warn("[ApiKeyService] 탈퇴 회원의 API 키를 Redis에서 지우지 못함, TTL로 끝남 - userId: {}, 원인: {}",
                    userId, e.getClass().getSimpleName());
        }
    }

    /* 한 사용자의 살아 있는 키를 Redis에 다시 쓰고, 마지막으로 쓴 시각을 DB로 옮긴다. 다시 쓴 키의 수를 돌려준다 */
    @Transactional
    public int syncUser(final String userId) {
        final boolean enabled = userRowLock.lockActiveUser(userId).map(User::getUseYn).filter(YnUtils.Y::equals).isPresent();
        if (!enabled) {
            return 0;
        }
        final String ticket = apiKeyRedisStore.openWrite(userId);
        final List<ApiKey> liveKeys = liveKeys(userId);
        if (liveKeys.isEmpty()) {
            return 0;
        }
        apiKeyRedisStore.put(userId, ticket, liveKeys);
        final List<String> usedTimes = apiKeyRedisStore.findUsedTimes(liveKeys);
        for (int i = 0; i < liveKeys.size(); i++) {
            saveLastUsed(liveKeys.get(i).getId(), usedTimes.get(i));
        }
        return liveKeys.size();
    }

    private void saveLastUsed(final String keyId, final String usedMillis) {
        if (usedMillis == null) {
            return;
        }
        try {
            /* 게이트웨이 시계가 앞서 있어도 지금보다 뒤의 시각은 적지 않는다 */
            final Instant usedAt = Instant.ofEpochMilli(Math.min(Long.parseLong(usedMillis), clock.millis()));
            apiKeyRepository.updateLastUsedDt(keyId, LocalDateTime.ofInstant(usedAt, clock.getZone()));
        } catch (NumberFormatException e) {
            log.warn("[ApiKeyService] 마지막으로 쓴 시각을 읽지 못해 건너뜀 - keyId: {}", keyId);
        }
    }

    private List<ApiKey> liveKeys(final String userId) {
        return apiKeyRepository.findAllByUserIdAndRevokedDtIsNullOrderByCreateDtDescIdDesc(userId);
    }

    private static String checkedName(final String value) {
        final String name = value == null ? "" : value.strip();
        if (name.isEmpty()) {
            throw new ZemnnniException(AuthErrorCode.REQUIRED_FIELD_MISSING, "이름");
        }
        InputText.checkVisible(name, "이름", NAME_MAX_LENGTH);
        return name;
    }

    private static List<String> checkedScopes(final List<String> values) {
        if (values == null || values.isEmpty()) {
            throw new ZemnnniException(AuthErrorCode.REQUIRED_FIELD_MISSING, "권한");
        }
        return values.stream()
                .map(value -> ApiKeyScope.find(value).orElseThrow(() -> new ZemnnniException(AuthErrorCode.API_KEY_SCOPE_UNKNOWN)))
                .distinct()
                .map(ApiKeyScope::value)
                .toList();
    }
}
