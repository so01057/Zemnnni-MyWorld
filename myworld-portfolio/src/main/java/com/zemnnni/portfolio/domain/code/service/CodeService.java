package com.zemnnni.portfolio.domain.code.service;

import com.zemnnni.portfolio.domain.code.dto.CodeResponse;
import com.zemnnni.portfolio.domain.code.repository.CodeRepository;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class CodeService {

    private final CodeRepository codeRepository;

    public CodeService(CodeRepository codeRepository) {
        this.codeRepository = codeRepository;
    }

    public List<CodeResponse> getCodes(final String groupCode) {
        log.debug("[CodeService] 코드 목록 조회 - groupCode: {}", groupCode);
        return codeRepository.findAllByGroupCodeAndUseYnOrderBySortOrderAsc(groupCode, YnUtils.Y).stream()
                .map(CodeResponse::of)
                .collect(Collectors.toList());
    }
}
