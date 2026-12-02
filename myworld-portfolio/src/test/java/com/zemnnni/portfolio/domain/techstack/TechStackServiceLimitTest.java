package com.zemnnni.portfolio.domain.techstack;

import com.zemnnni.common.util.YnUtils;
import com.zemnnni.portfolio.domain.techstack.repository.TechStackRepository;
import com.zemnnni.portfolio.domain.techstack.service.TechStackService;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.domain.Limit;

import java.util.List;

import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : TechStackServiceLimitTest
 * @작성일 : 2026-12-02
 * @설명 : 기술 스택 이름 검색은 최대 50건, 키워드 없는 전체 목록은 상한 없이 조회하는지 검증 (B-9)
 */
@ExtendWith(MockitoExtension.class)
class TechStackServiceLimitTest {

    @Mock
    private TechStackRepository techStackRepository;

    @Test
    @DisplayName("키워드 검색은 앞뒤 공백을 빼고 Limit 50으로 조회한다")
    void keywordSearchIsLimited() {
        /* given */
        TechStackService service = new TechStackService(techStackRepository);
        given(techStackRepository.findAllByUseYnAndNameContainingIgnoreCaseOrderByCategoryAscNameAsc(YnUtils.Y, "java", Limit.of(50)))
                .willReturn(List.of());

        /* when */
        service.getTechStacks("  java ");

        /* then */
        verify(techStackRepository).findAllByUseYnAndNameContainingIgnoreCaseOrderByCategoryAscNameAsc(YnUtils.Y, "java", Limit.of(50));
    }

    @Test
    @DisplayName("키워드가 없으면 전체 목록을 조회한다")
    void noKeywordReturnsAll() {
        /* given */
        TechStackService service = new TechStackService(techStackRepository);
        given(techStackRepository.findAllByUseYnOrderByCategoryAscNameAsc(YnUtils.Y)).willReturn(List.of());

        /* when */
        service.getTechStacks(null);

        /* then */
        verify(techStackRepository).findAllByUseYnOrderByCategoryAscNameAsc(YnUtils.Y);
    }
}
