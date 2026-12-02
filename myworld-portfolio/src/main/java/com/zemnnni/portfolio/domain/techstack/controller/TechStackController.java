/* ==========================================================================
   [myworld-portfolio] 기술 스택 마스터 데이터 외부 노출용 컨트롤러 클래스 (TechStackController.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.techstack.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.portfolio.domain.techstack.dto.TechStackResponse;
import com.zemnnni.portfolio.domain.techstack.service.TechStackService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;

/**
 * [TechStackController] 기술 스택 마스터 데이터 조회 REST API 컨트롤러.
 *
 * <p>인증 없이 접근 가능한 공개 마스터 데이터 API로,
 * 게이트웨이 화이트리스트에 등록되어 토큰 없이도 조회됩니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-10
 */
@Slf4j
@RestController
@RequestMapping("/api/v1/tech-stacks")
public class TechStackController {

    private final TechStackService techStackService;

    /* 수동 생성자 주입 표준 */
    public TechStackController(TechStackService techStackService) {
        this.techStackService = techStackService;
    }

    /**
     * 기술 스택 마스터 목록 조회 API (인증 불요 공개 API)
     * HTTP GET Method 적용
     *
     * @param keyword 이름 검색 키워드 (선택)
     * @return API 공통 응답 규격으로 감싸진 기술 스택 목록
     */
    @GetMapping
    public ApiResponse<List<TechStackResponse>> getTechStacks(
            @RequestParam(required = false) final String keyword) {
        log.debug("[TechStackController] 기술 스택 목록 조회 요청 - keyword: {}", keyword);
        return ApiResponse.success(techStackService.getTechStacks(keyword));
    }
}
