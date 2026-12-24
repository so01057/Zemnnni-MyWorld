/**
 * @작성자 : jaemin.shin
 * @파일명 : OAuthPendingStore
 * @작성일 : 2026-06-26
 * @설명 : OAuth 인증 완료 후 사용자 확인/가입 전까지 임시 상태 저장 (인메모리, 10분 TTL)
 *         "existing"     — 이 소셜 계정이 이미 통합계정에 이어져 있음 → 로그인 확인 대기
 *         "new"          — 이어진 계정 없음 → 신규 가입 안내 대기
 *         "link"         — 이어진 계정은 없는데 같은 이메일의 통합계정이 있고, 양쪽 다 확인된 이메일임 → 잇기 확인 대기
 *         "email_in_use" — 이어진 계정은 없는데 같은 이메일의 통합계정이 있고, 이을 조건이 안 됨 → 로그인도 가입도 안 됨
 *         대기 정보는 소셜 로그인을 한 브라우저에 묶인다: 콜백이 내려 준 쿠키 값(browserKey)이 맞아야 읽고 쓸 수 있다.
 *         만료는 읽을 때 검사하고, 주기 청소와 상한으로 메모리에 쌓이지 않게 한다. 토큰마다 스레드를 만들지 않는다.
 *         메모리 저장소라 auth 인스턴스가 하나일 때만 맞다.
 */
package com.zemnnni.auth.domain.auth.oauth2;

import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.Comparator;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

@Slf4j
@Component
public class OAuthPendingStore {

    public static final String STATUS_EXISTING = "existing";
    public static final String STATUS_NEW = "new";
    public static final String STATUS_LINK = "link";
    public static final String STATUS_EMAIL_IN_USE = "email_in_use";

    public static final Duration TTL = Duration.ofMinutes(10);
    static final int MAX_ENTRIES = 10_000;
    private static final int BROWSER_KEY_BYTES = 32;
    private static final String MASK = "***";

    private final ConcurrentHashMap<String, Stored> store = new ConcurrentHashMap<>();
    private final SecureRandom random = new SecureRandom();
    private final Clock clock;
    private final int maxEntries;

    public OAuthPendingStore() {
        this(Clock.systemUTC(), MAX_ENTRIES);
    }

    OAuthPendingStore(final Clock clock, final int maxEntries) {
        this.clock = clock;
        this.maxEntries = maxEntries;
    }

    public record PendingEntry(
        String status,
        String userId,          /* existing: 이어진 통합계정 ID, link: 이을 통합계정 ID. 그 밖은 null */
        String provider,        /* KAKAO | GOOGLE */
        String providerUid,
        String email,           /* 소셜 쪽이 준 이메일 */
        boolean emailVerified,  /* 소셜 쪽이 그 이메일을 확인했다고 알려 줬는지 */
        String nickname,
        Instant expiresAt
    ) {
        /* 어떤 입력에도 원문을 돌려주지 않는다. @ 앞이 두 글자 이상일 때만 첫 글자를 보인다 */
        public String maskedEmail() {
            if (email == null || email.isBlank()) return "";
            int at = email.lastIndexOf('@');
            if (at < 0) return MASK;
            String local = at >= 2 ? email.charAt(0) + MASK : MASK;
            return local + email.substring(at);
        }
    }

    private record Stored(PendingEntry entry, byte[] browserKey) {
    }

    /* 대기 정보를 넣고 토큰을 돌려준다. 브라우저에 묶기(bindBrowser) 전에는 아무도 읽지 못한다 */
    public String save(final PendingEntry entry) {
        makeRoom();
        String token = UUID.randomUUID().toString().replace("-", "");
        store.put(token, new Stored(entry, null));
        return token;
    }

    /* 콜백 성공 때 한 번: 추측할 수 없는 값을 만들어 대기 정보에 묶고 돌려준다(쿠키로 내려갈 값). 이미 묶였거나 없으면 null */
    public String bindBrowser(final String token) {
        if (token == null) return null;
        byte[] raw = new byte[BROWSER_KEY_BYTES];
        random.nextBytes(raw);
        String key = Base64.getUrlEncoder().withoutPadding().encodeToString(raw);
        byte[] keyBytes = key.getBytes(StandardCharsets.UTF_8);
        Stored result = store.computeIfPresent(token, (t, current) ->
                current.browserKey() == null && !isExpired(current) ? new Stored(current.entry(), keyBytes) : current);
        return result != null && result.browserKey() == keyBytes ? key : null;
    }

    /* 토큰과 브라우저 값이 모두 맞고 만료 전일 때만 돌려준다. 지우지 않는다 */
    public PendingEntry get(final String token, final String browserKey) {
        Stored stored = find(token, browserKey);
        return stored != null ? stored.entry() : null;
    }

    /* 찾고 지우기를 한 번에 한다. 같은 토큰으로 동시에 불러도 한 번만 값을 돌려준다 */
    public PendingEntry consume(final String token, final String browserKey) {
        Stored stored = find(token, browserKey);
        if (stored == null) return null;
        return store.remove(token, stored) ? stored.entry() : null;
    }

    public PendingEntry buildExisting(String userId, String provider, String providerUid, String email, boolean emailVerified, String nickname) {
        return new PendingEntry(STATUS_EXISTING, userId, provider, providerUid, email, emailVerified, nickname, clock.instant().plus(TTL));
    }

    public PendingEntry buildNew(String provider, String providerUid, String email, boolean emailVerified, String nickname) {
        return new PendingEntry(STATUS_NEW, null, provider, providerUid, email, emailVerified, nickname, clock.instant().plus(TTL));
    }

    public PendingEntry buildLink(String userId, String provider, String providerUid, String email, String nickname) {
        return new PendingEntry(STATUS_LINK, userId, provider, providerUid, email, true, nickname, clock.instant().plus(TTL));
    }

    public PendingEntry buildEmailInUse(String provider, String providerUid, String email, boolean emailVerified, String nickname) {
        return new PendingEntry(STATUS_EMAIL_IN_USE, null, provider, providerUid, email, emailVerified, nickname, clock.instant().plus(TTL));
    }

    /* 쓰이지 않고 만료된 항목을 치운다. Spring의 공유 스케줄러에서 돈다 */
    @Scheduled(fixedDelay = 60_000)
    public void purgeExpired() {
        store.values().removeIf(this::isExpired);
    }

    int size() {
        return store.size();
    }

    private Stored find(final String token, final String browserKey) {
        if (token == null || browserKey == null) return null;
        Stored stored = store.get(token);
        if (stored == null) return null;
        if (isExpired(stored)) {
            store.remove(token, stored);
            return null;
        }
        if (stored.browserKey() == null
                || !MessageDigest.isEqual(stored.browserKey(), browserKey.getBytes(StandardCharsets.UTF_8))) {
            return null;
        }
        return stored;
    }

    private boolean isExpired(final Stored stored) {
        return clock.instant().isAfter(stored.entry().expiresAt());
    }

    /* 상한에 닿으면 만료된 것을 먼저 치우고, 그래도 차 있으면 가장 먼저 만료될 것부터 지운다 */
    private void makeRoom() {
        if (store.size() < maxEntries) return;
        purgeExpired();
        while (store.size() >= maxEntries) {
            String oldest = store.entrySet().stream()
                    .min(Comparator.comparing((Map.Entry<String, Stored> e) -> e.getValue().entry().expiresAt()))
                    .map(Map.Entry::getKey)
                    .orElse(null);
            if (oldest == null) return;
            store.remove(oldest);
            log.warn("[OAuthPendingStore] 대기 정보가 상한({})에 닿아 가장 오래된 것을 지움", maxEntries);
        }
    }
}
