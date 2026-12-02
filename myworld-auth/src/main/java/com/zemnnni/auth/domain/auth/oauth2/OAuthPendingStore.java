/**
 * @작성자 : jaemin.shin
 * @파일명 : OAuthPendingStore
 * @작성일 : 2026-06-26
 * @설명 : OAuth 인증 완료 후 사용자 확인/가입 전까지 임시 상태 저장 (인메모리, 10분 TTL)
 *         "existing" — 이미 연동된 통합계정 있음 → 로그인 확인 대기
 *         "new"      — 연동된 계정 없음 → 신규 가입 안내 대기
 */
package com.zemnnni.auth.domain.auth.oauth2;

import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

@Slf4j
@Component
public class OAuthPendingStore {

    private static final int TTL_MINUTES = 10;

    private final ConcurrentHashMap<String, PendingEntry> store = new ConcurrentHashMap<>();

    public record PendingEntry(
        String status,      /* "existing" | "new" */
        String userId,      /* 기존 유저 ID (existing 일 때), null if new */
        String provider,    /* KAKAO | GOOGLE */
        String providerUid,
        String email,       /* OAuth에서 받은 이메일 */
        String nickname,    /* OAuth에서 받은 닉네임 */
        LocalDateTime expiresAt
    ) {
        public boolean isExpired() {
            return LocalDateTime.now().isAfter(expiresAt);
        }
        public String maskedEmail() {
            if (email == null || email.isBlank()) return "";
            int at = email.indexOf('@');
            if (at <= 1) return email;
            return email.charAt(0) + "***" + email.substring(at);
        }
    }

    public String save(PendingEntry entry) {
        String token = UUID.randomUUID().toString().replace("-", "");
        store.put(token, entry);
        Executors.newSingleThreadScheduledExecutor()
                 .schedule(() -> store.remove(token), TTL_MINUTES, TimeUnit.MINUTES);
        return token;
    }

    public PendingEntry get(String token) {
        PendingEntry entry = store.get(token);
        if (entry == null) return null;
        if (entry.isExpired()) { store.remove(token); return null; }
        return entry;
    }

    public void remove(String token) {
        store.remove(token);
    }

    public PendingEntry buildExisting(String userId, String provider, String providerUid, String email, String nickname) {
        return new PendingEntry("existing", userId, provider, providerUid, email, nickname,
                LocalDateTime.now().plusMinutes(TTL_MINUTES));
    }

    public PendingEntry buildNew(String provider, String providerUid, String email, String nickname) {
        return new PendingEntry("new", null, provider, providerUid, email, nickname,
                LocalDateTime.now().plusMinutes(TTL_MINUTES));
    }
}
