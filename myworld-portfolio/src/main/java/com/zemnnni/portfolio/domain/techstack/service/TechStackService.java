/* ==========================================================================
   [myworld-portfolio] 기술 스택 마스터 데이터 조회 서비스 클래스 (TechStackService.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.techstack.service;

import com.zemnnni.portfolio.domain.techstack.dto.TechStackResponse;
import com.zemnnni.portfolio.domain.techstack.repository.TechStackRepository;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.domain.Limit;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

/**
 * [TechStackService] 기술 스택 마스터 데이터 조회 서비스 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-10
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class TechStackService {

    /* 이름 검색 결과 상한 (B-9). 키워드 없는 전체 목록은 관리 데이터라 상한 없음 */
    static final int MAX_SEARCH_RESULTS = 50;

    private final TechStackRepository techStackRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public TechStackService(TechStackRepository techStackRepository) {
        this.techStackRepository = techStackRepository;
    }

    /**
     * 기술 스택 목록을 조회합니다. 키워드가 주어지면 이름 포함 검색을 수행합니다.
     *
     * @param keyword 이름 검색 키워드 (선택)
     * @return 기술 스택 응답 DTO 목록
     */
    public List<TechStackResponse> getTechStacks(final String keyword) {
        log.debug("[TechStackService] 기술 스택 목록 조회 - keyword: {}", keyword);

        if (keyword == null || keyword.isBlank()) {
            return techStackRepository.findAllByUseYnOrderByCategoryAscNameAsc(YnUtils.Y).stream()
                    .map(TechStackResponse::of)
                    .collect(Collectors.toList());
        }

        return techStackRepository.findAllByUseYnAndNameContainingIgnoreCaseOrderByCategoryAscNameAsc(YnUtils.Y, keyword.trim(), Limit.of(MAX_SEARCH_RESULTS)).stream()
                .map(TechStackResponse::of)
                .collect(Collectors.toList());
    }
}
