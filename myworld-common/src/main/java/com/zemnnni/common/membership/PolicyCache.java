package com.zemnnni.common.membership;

import java.util.Collections;
import java.util.List;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

/**
 * 접근 정책 인메모리 캐시.
 *
 * TTL 만료 시 다음 요청에서 DB 재로드한다.
 * 관리자가 정책을 변경한 후 refresh() 를 호출하면 즉시 반영된다.
 */
public class PolicyCache {

    private final AccessPolicyLoader loader;
    private final long ttlMs;

    private final AtomicReference<List<AccessPolicyRecord>> cache =
            new AtomicReference<>(Collections.emptyList());
    private final AtomicLong lastLoadAt = new AtomicLong(0);

    public PolicyCache(AccessPolicyLoader loader, int ttlSeconds) {
        this.loader = loader;
        this.ttlMs = (long) ttlSeconds * 1000;
    }

    public List<AccessPolicyRecord> get() {
        if (System.currentTimeMillis() - lastLoadAt.get() > ttlMs) {
            refresh();
        }
        return cache.get();
    }

    /* 관리자 정책 변경 후 즉시 캐시 갱신 */
    public void refresh() {
        try {
            cache.set(loader.loadAll());
            lastLoadAt.set(System.currentTimeMillis());
        } catch (Exception e) {
            /* DB 오류 시 기존 캐시 유지 — 서비스 중단 방지 */
        }
    }
}
