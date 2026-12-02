/* ==========================================================================
   [myworld-portfolio] 포트폴리오 서비스 단위 테스트 클래스 (PortfolioServiceTest.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.portfolio.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioCreateRequest;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioDetailResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioUpdateRequest;
import com.zemnnni.portfolio.domain.portfolio.entity.Portfolio;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioRepository;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioLinkRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;

/**
 * [PortfolioServiceTest] 주식 포트폴리오 비즈니스 로직 단위 테스트 클래스.
 *
 * <p>이 테스트는 Mockito 모의 객체를 활용하여 DB 연결 없이 순수 스펙 상에서의 
 * 리소스 소유권 세부 인가(Zanzibar 아키텍처 모델) 및 가역 비즈니스 연산을 검증합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@ExtendWith(MockitoExtension.class)
class PortfolioServiceTest {

    @Mock
    private PortfolioRepository portfolioRepository;

    @Mock
    private PortfolioLinkRepository portfolioLinkRepository;

    @InjectMocks
    private PortfolioService portfolioService;

    @Test
    @DisplayName("포트폴리오 생성 요청 시 정상 적재 및 DTO 응답 검증")
    void createPortfolio_Success() {
        /* given */
        final PortfolioCreateRequest request = PortfolioCreateRequest.builder()
                .portfolioName("내 기술주 포트폴리오")
                .description("설명")
                .techStack("React, Java")
                .startDt("2026-01-01")
                .endDt("2026-05-31")
                .projectRole("백엔드 개발")
                .build();
        final String userId = "01hqp15user000000000000000";

        final Portfolio mockSaved = Portfolio.builder()
                .id("01hqp15portfolio00000000000")
                .userId(userId)
                .portfolioName(request.getPortfolioName())
                .description(request.getDescription())
                .techStack(request.getTechStack())
                .startDt(request.getStartDt())
                .endDt(request.getEndDt())
                .projectRole(request.getProjectRole())
                .useYn("Y")
                .build();

        given(portfolioRepository.save(any(Portfolio.class))).willReturn(mockSaved);

        /* when */
        final PortfolioDetailResponse response = portfolioService.createPortfolio(request, userId);

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getId()).isEqualTo("01hqp15portfolio00000000000");
        assertThat(response.getUserId()).isEqualTo(userId);
        assertThat(response.getPortfolioName()).isEqualTo("내 기술주 포트폴리오");
        assertThat(response.getDescription()).isEqualTo("설명");
        assertThat(response.getTechStack()).isEqualTo("React, Java");
    }

    @Test
    @DisplayName("본인 소유 포트폴리오 단건 상세 조회 시 성공")
    void getPortfolio_OwnerSuccess() {
        /* given */
        final String portfolioId = "01hqp15portfolio00000000000";
        final String userId = "01hqp15user000000000000000";

        final Portfolio mockPortfolio = Portfolio.builder()
                .id(portfolioId)
                .userId(userId)
                .portfolioName("반도체 집중 포트")
                .description("설명")
                .techStack("C++")
                .startDt("2026-02-01")
                .endDt("2026-03-01")
                .projectRole("개발자")
                .useYn("Y")
                .build();

        given(portfolioRepository.findById(portfolioId)).willReturn(Optional.of(mockPortfolio));

        /* when */
        final PortfolioDetailResponse response = portfolioService.getPortfolio(portfolioId, userId, "USER");

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getId()).isEqualTo(portfolioId);
        assertThat(response.getPortfolioName()).isEqualTo("반도체 집중 포트");
        assertThat(response.getTechStack()).isEqualTo("C++");
    }

    @Test
    @DisplayName("관리자(ADMIN) 권한으로 타인 포트폴리오 상세 조회 시 성공")
    void getPortfolio_AdminSuccess() {
        /* given */
        final String portfolioId = "01hqp15portfolio00000000000";
        final String ownerId = "01hqp15owner00000000000000";
        final String adminId = "01hqp15admin00000000000000";

        final Portfolio mockPortfolio = Portfolio.builder()
                .id(portfolioId)
                .userId(ownerId)
                .portfolioName("반도체 집중 포트")
                .description("설명")
                .techStack("C++")
                .useYn("Y")
                .build();

        given(portfolioRepository.findById(portfolioId)).willReturn(Optional.of(mockPortfolio));

        /* when */
        final PortfolioDetailResponse response = portfolioService.getPortfolio(portfolioId, adminId, "ADMIN");

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getUserId()).isEqualTo(ownerId);
    }

    @Test
    @DisplayName("타인 포트폴리오 상세 조회 요청 시 권한 에러(403 Forbidden) 차단 검증")
    void getPortfolio_Forbidden() {
        /* given */
        final String portfolioId = "01hqp15portfolio00000000000";
        final String ownerId = "01hqp15owner00000000000000";
        final String hackerId = "01hqp15hacker0000000000000";

        final Portfolio mockPortfolio = Portfolio.builder()
                .id(portfolioId)
                .userId(ownerId)
                .portfolioName("반도체 집중 포트")
                .useYn("Y")
                .build();

        given(portfolioRepository.findById(portfolioId)).willReturn(Optional.of(mockPortfolio));

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            portfolioService.getPortfolio(portfolioId, hackerId, "USER");
        });
        assertThat(exception.getErrorCode()).isEqualTo(CommonErrorCode.FORBIDDEN);
    }

    @Test
    @DisplayName("본인 소유 포트폴리오 리스트 조회 성공 검증")
    void getMyPortfolios_Success() {
        /* given */
        final String userId = "01hqp15user000000000000000";
        final Portfolio p1 = Portfolio.builder()
                .id("port1")
                .userId(userId)
                .portfolioName("포트1")
                .description("소개")
                .techStack("React")
                .useYn("Y")
                .build();

        given(portfolioRepository.findAllByUserId(userId)).willReturn(List.of(p1));

        /* when */
        final List<PortfolioResponse> list = portfolioService.getMyPortfolios(userId);

        /* then */
        assertThat(list.size()).isEqualTo(1);
        assertThat(list.get(0).getPortfolioName()).isEqualTo("포트1");
        assertThat(list.get(0).getTechStack()).isEqualTo("React");
    }

    @Test
    @DisplayName("포트폴리오 수정 시 권한 에러(403 Forbidden) 차단 검증")
    void updatePortfolio_Forbidden() {
        /* given */
        final String portfolioId = "01hqp15portfolio00000000000";
        final String ownerId = "01hqp15owner00000000000000";
        final String hackerId = "01hqp15hacker0000000000000";
        final PortfolioUpdateRequest updateReq = PortfolioUpdateRequest.builder()
                .portfolioName("위조 포트폴리오")
                .description("설명")
                .techStack("Go")
                .startDt("2026-03-01")
                .endDt("2026-04-01")
                .projectRole("기획")
                .useYn("Y")
                .build();

        final Portfolio mockPortfolio = Portfolio.builder()
                .id(portfolioId)
                .userId(ownerId)
                .portfolioName("반도체 집중 포트")
                .useYn("Y")
                .build();

        given(portfolioRepository.findById(portfolioId)).willReturn(Optional.of(mockPortfolio));

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            portfolioService.updatePortfolio(portfolioId, updateReq, hackerId, "USER");
        });
        assertThat(exception.getErrorCode()).isEqualTo(CommonErrorCode.FORBIDDEN);
    }

    @Test
    @DisplayName("포트폴리오 삭제(Hard Delete) 시 링크와 포트폴리오가 함께 물리 삭제된다")
    void deletePortfolio_Success() {
        /* given */
        final String portfolioId = "01hqp15portfolio00000000000";
        final String userId = "01hqp15user000000000000000";

        final Portfolio mockPortfolio = Portfolio.builder()
                .id(portfolioId)
                .userId(userId)
                .portfolioName("반도체 집중 포트")
                .useYn("Y")
                .build();

        given(portfolioRepository.findById(portfolioId)).willReturn(Optional.of(mockPortfolio));

        /* when */
        portfolioService.deletePortfolio(portfolioId, userId, "USER");

        /* then */
        verify(portfolioLinkRepository).deleteAllByPortfolioId(portfolioId);
        verify(portfolioRepository).delete(mockPortfolio);
    }
}
