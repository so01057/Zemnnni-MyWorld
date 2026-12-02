/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerApiConfigCache
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 경로를 DB에서 읽어 메모리에 캐싱 (애플리케이션 시작 시 1회 로드)
 *         Key: "BROKER_CODE:API_TYPE" → path
 */
package com.zemnnni.invest.global.cache;

import com.zemnnni.invest.domain.broker.entity.BrokerApiConfig;
import lombok.extern.slf4j.Slf4j;

import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Slf4j
public class BrokerApiConfigCache {

    private final Map<String, String> store = new ConcurrentHashMap<>();

    public void load(List<BrokerApiConfig> configs) {
        store.clear();
        configs.forEach(c -> store.put(key(c.getBrokerCode(), c.getApiType()), c.getPath()));
        log.info("[BrokerApiConfigCache] {} 개 API 경로 캐시 로드 완료", store.size());
        store.forEach((k, v) -> log.debug("[BrokerApiConfigCache]   {} -> {}", k, v));
    }

    /* 경로 조회 — 미설정 시 IllegalStateException */
    public String getPath(String brokerCode, String apiType) {
        String val = store.get(key(brokerCode, apiType));
        if (val == null) {
            throw new IllegalStateException(
                    "[BrokerApiConfigCache] 미등록 API 경로: " + brokerCode + ":" + apiType);
        }
        return val;
    }

    public boolean has(String brokerCode, String apiType) {
        return store.containsKey(key(brokerCode, apiType));
    }

    private String key(String brokerCode, String apiType) {
        return brokerCode + ":" + apiType;
    }
}
