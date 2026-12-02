/**
 * @작성자 : jaemin.shin
 * @파일명 : SpecialDayApiClient
 * @작성일 : 2026-07-20
 * @설명 : 공공데이터포탈 "한국천문연구원_특일 정보" API 클라이언트
 *
 *         제공 엔드포인트(HolidaySourceType 참고): getRestDeInfo(공휴일) / getHoliDeInfo(국경일) / getAnniversaryInfo(기념일)
 *         응답: XML 기본, _type=json 파라미터로 JSON 수신. items.item 이 결과 0/1건일 때 배열이 아닌
 *         단일 객체로 내려오는 공공데이터포탈 공통 특성이 있어 JsonNode 로 직접 파싱해 흡수한다.
 *
 *         serviceKey 주의: 공공데이터포탈에서 발급하는 "인코딩(Encoding)" 키를 그대로 넣으면
 *         WebClient 가 다시 URL 인코딩을 수행해 '%' 가 '%25' 로 이중 인코딩되어 인증에 실패한다.
 *         반드시 "디코딩(Decoding)" 일반 인증키를 DATA_GO_KR_API_KEY 값으로 사용해야 한다.
 */
package com.zemnnni.plan.global.integration.datagokr;

import com.fasterxml.jackson.databind.JsonNode;
import com.zemnnni.plan.domain.holiday.constants.HolidaySourceType;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.springframework.web.reactive.function.client.WebClient;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

@Slf4j
@Component
public class SpecialDayApiClient {

    private final WebClient webClient;
    private final String serviceKey;

    public SpecialDayApiClient(@Qualifier("dataGoKrWebClient") WebClient webClient,
                                @Value("${datagokr.special-day.service-key}") String serviceKey) {
        this.webClient = webClient;
        this.serviceKey = serviceKey;
    }

    public List<SpecialDayItem> fetch(HolidaySourceType sourceType, int year) {
        if (serviceKey == null || serviceKey.isBlank()) {
            log.warn("[SpecialDayApiClient] DATA_GO_KR_API_KEY 미설정 - 동기화 생략");
            return Collections.emptyList();
        }

        try {
            JsonNode root = webClient.get()
                    .uri(uriBuilder -> uriBuilder
                            .path("/" + sourceType.operation())
                            /* 파라미터명은 대소문자 구분 - 반드시 ServiceKey (공식 활용가이드 v1.4 기준) */
                            .queryParam("ServiceKey", serviceKey)
                            .queryParam("pageNo", 1)
                            .queryParam("numOfRows", 200)
                            .queryParam("solYear", year)
                            .queryParam("_type", "json")
                            .build())
                    .retrieve()
                    .bodyToMono(JsonNode.class)
                    .block();

            return parseItems(root, sourceType);
        } catch (Exception e) {
            log.error("[SpecialDayApiClient] 특일 정보 조회 실패 - operation: {}, year: {}, message: {}",
                    sourceType.operation(), year, e.getMessage());
            return Collections.emptyList();
        }
    }

    private List<SpecialDayItem> parseItems(JsonNode root, HolidaySourceType sourceType) {
        if (root == null) {
            return Collections.emptyList();
        }

        JsonNode header = root.path("response").path("header");
        String resultCode = header.path("resultCode").asText("");
        if (!"00".equals(resultCode)) {
            log.warn("[SpecialDayApiClient] 특일 정보 응답 오류 - operation: {}, resultCode: {}, resultMsg: {}",
                    sourceType.operation(), resultCode, header.path("resultMsg").asText(""));
            return Collections.emptyList();
        }

        JsonNode itemNode = root.path("response").path("body").path("items").path("item");
        if (itemNode.isMissingNode() || itemNode.isNull()) {
            return Collections.emptyList();
        }

        /* 결과 0건이면 items가 빈 문자열("")로 내려오는 경우도 있어 방어 */
        if (!itemNode.isArray() && !itemNode.isObject()) {
            return Collections.emptyList();
        }

        List<SpecialDayItem> result = new ArrayList<>();
        if (itemNode.isArray()) {
            for (JsonNode n : itemNode) {
                result.add(toSpecialDayItem(n));
            }
        } else {
            result.add(toSpecialDayItem(itemNode));
        }
        return result;
    }

    private SpecialDayItem toSpecialDayItem(JsonNode n) {
        return new SpecialDayItem(
                n.path("locdate").asText(""),
                n.path("dateName").asText(""),
                n.path("isHoliday").asText("N"));
    }
}
