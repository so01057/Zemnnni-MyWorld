package com.zemnnni.portfolio.domain.code.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.portfolio.domain.code.dto.CodeResponse;
import com.zemnnni.portfolio.domain.code.service.CodeService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;

/**
 * [CodeController] 서비스 공통 코드 조회 REST API 컨트롤러.
 *
 * <p>인증 없이 접근 가능한 공개 마스터 데이터 API.</p>
 */
@Slf4j
@RestController
@RequestMapping("/api/v1/codes")
public class CodeController {

    private final CodeService codeService;

    public CodeController(CodeService codeService) {
        this.codeService = codeService;
    }

    /**
     * 그룹 코드에 속한 코드 목록 조회 (인증 불요)
     *
     * @param groupCode 코드 그룹 코드 (예: LINK_TYPE)
     * @return 코드 목록
     */
    @GetMapping("/{groupCode}")
    public ApiResponse<List<CodeResponse>> getCodes(@PathVariable final String groupCode) {
        log.debug("[CodeController] 코드 목록 조회 요청 - groupCode: {}", groupCode);
        return ApiResponse.success(codeService.getCodes(groupCode));
    }
}
