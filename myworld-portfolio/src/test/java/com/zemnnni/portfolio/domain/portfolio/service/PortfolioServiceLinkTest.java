/* ==========================================================================
   [myworld-portfolio] 포트폴리오 서비스 단위 테스트 클래스 (PortfolioServiceTest.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.portfolio.service;

import com.zemnnni.portfolio.domain.portfolio.dto.LinkRequest;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioCreateRequest;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioDetailResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioUpdateRequest;
import com.zemnnni.portfolio.domain.portfolio.entity.Portfolio;
import com.zemnnni.portfolio.domain.portfolio.entity.PortfolioLink;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioRepository;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioLinkRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import com.zemnnni.common.exception.ZemnnniException;

import java.util.List;
import java.util.Optional;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * [PortfolioServiceTest] 프로젝트 포트폴리오 비즈니스 로직 단위 테스트 클래스.
 *
 * <p>Mockito 모의 객체로 DB 연결 없이 리소스 소유권 인가와 링크 저장, 삭제 동작을 검증합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@ExtendWith(MockitoExtension.class)
class PortfolioServiceLinkTest {

    private static final String PORTFOLIO_ID = "01hqp15portfolio00000000000";
    private static final String OWNER_ID = "01hqp15owner00000000000000";
    private static final String OTHER_ID = "01hqp15hacker0000000000000";

    @Mock
    private PortfolioRepository portfolioRepository;

    @Mock
    private PortfolioLinkRepository portfolioLinkRepository;

    @InjectMocks
    private PortfolioService portfolioService;

    private Portfolio ownedPortfolio() {
        return Portfolio.builder()
                .id(PORTFOLIO_ID)
                .userId(OWNER_ID)
                .portfolioName("반도체 집중 포트")
                .subtitle("부제")
                .description("설명")
                .techStack("C++")
                .startDt("2026-02-01")
                .endDt("2026-03-01")
                .projectRole("개발자")
                .useYn("Y")
                .build();
    }

    private PortfolioLink link(final String portfolioId, final String url, final int sortOrder) {
        return PortfolioLink.builder()
                .id("link" + sortOrder)
                .portfolioId(portfolioId)
                .linkType("GITHUB")
                .linkLabel("GitHub")
                .linkUrl(url)
                .sortOrder(sortOrder)
                .build();
    }

    @Test
    @DisplayName("포트폴리오 생성 시 저장된 값과 빈 URL을 뺀 링크가 응답에 담긴다")
    void createPortfolio_SavesPortfolioAndNonBlankLinks() {
        /* given */
        final PortfolioCreateRequest request = PortfolioCreateRequest.builder()
                .portfolioName("내 기술주 포트폴리오")
                .subtitle("부제")
                .description("설명")
                .techStack("React, Java")
                .startDt("2026-01-01")
                .endDt("2026-05-31")
                .projectRole("백엔드 개발")
                .links(List.of(
                        new LinkRequest("GITHUB", "GitHub", " https://github.com/x ", 0),
                        new LinkRequest("DEPLOY", "배포", "  ", 1)))
                .build();
        given(portfolioRepository.save(any(Portfolio.class))).willAnswer(invocation -> invocation.getArgument(0));

        /* when */
        final PortfolioDetailResponse response = portfolioService.createPortfolio(request, OWNER_ID);

        /* then */
        assertEquals(26, response.getId().length());
        assertEquals(OWNER_ID, response.getUserId());
        assertEquals("내 기술주 포트폴리오", response.getPortfolioName());
        assertEquals("부제", response.getSubtitle());
        assertEquals("React, Java", response.getTechStack());
        assertEquals("Y", response.getUseYn());
        assertEquals(1, response.getLinks().size());
        assertEquals("https://github.com/x", response.getLinks().get(0).getLinkUrl());
        verify(portfolioLinkRepository).save(any(PortfolioLink.class));
    }

    @Test
    @DisplayName("본인 소유 포트폴리오 상세 조회 시 링크와 함께 반환된다")
    void getPortfolio_OwnerSuccess() {
        /* given */
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(ownedPortfolio()));
        given(portfolioLinkRepository.findAllByPortfolioIdOrderBySortOrderAsc(PORTFOLIO_ID))
                .willReturn(List.of(link(PORTFOLIO_ID, "https://github.com/x", 0)));

        /* when */
        final PortfolioDetailResponse response = portfolioService.getPortfolio(PORTFOLIO_ID, OWNER_ID, "USER");

        /* then */
        assertEquals(PORTFOLIO_ID, response.getId());
        assertEquals("반도체 집중 포트", response.getPortfolioName());
        assertEquals("C++", response.getTechStack());
        assertEquals("https://github.com/x", response.getLinks().get(0).getLinkUrl());
    }

    @Test
    @DisplayName("관리자(ADMIN)는 타인 포트폴리오도 상세 조회할 수 있다")
    void getPortfolio_AdminSuccess() {
        /* given */
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(ownedPortfolio()));

        /* when */
        final PortfolioDetailResponse response = portfolioService.getPortfolio(PORTFOLIO_ID, OTHER_ID, "ADMIN");

        /* then */
        assertEquals(OWNER_ID, response.getUserId());
    }

    @Test
    @DisplayName("타인 포트폴리오 상세 조회 요청은 403으로 차단된다")
    void getPortfolio_Forbidden() {
        /* given */
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(ownedPortfolio()));

        /* when & then */
        assertThrows(ZemnnniException.class,
                () -> portfolioService.getPortfolio(PORTFOLIO_ID, OTHER_ID, "USER"));
    }

    @Test
    @DisplayName("본인 포트폴리오 목록은 포트폴리오별 링크를 한 번에 묶어 반환한다")
    void getMyPortfolios_GroupsLinksPerPortfolio() {
        /* given */
        final Portfolio p1 = Portfolio.builder().id("port1").userId(OWNER_ID).portfolioName("포트1").techStack("React").useYn("Y").build();
        final Portfolio p2 = Portfolio.builder().id("port2").userId(OWNER_ID).portfolioName("포트2").techStack("Go").useYn("N").build();
        given(portfolioRepository.findAllByUserId(OWNER_ID)).willReturn(List.of(p1, p2));
        given(portfolioLinkRepository.findAllByPortfolioIdInOrderBySortOrderAsc(List.of("port1", "port2")))
                .willReturn(List.of(link("port1", "https://a", 0), link("port1", "https://b", 1)));

        /* when */
        final List<PortfolioResponse> list = portfolioService.getMyPortfolios(OWNER_ID);

        /* then */
        assertEquals(2, list.size());
        assertEquals("포트1", list.get(0).getPortfolioName());
        assertEquals(2, list.get(0).getLinks().size());
        assertEquals("포트2", list.get(1).getPortfolioName());
        assertEquals(0, list.get(1).getLinks().size());
    }

    @Test
    @DisplayName("포트폴리오가 없으면 링크를 조회하지 않고 빈 목록을 반환한다")
    void getMyPortfolios_Empty() {
        /* given */
        given(portfolioRepository.findAllByUserId(OWNER_ID)).willReturn(List.of());

        /* when */
        final List<PortfolioResponse> list = portfolioService.getMyPortfolios(OWNER_ID);

        /* then */
        assertTrue(list.isEmpty());
        verify(portfolioLinkRepository, never()).findAllByPortfolioIdInOrderBySortOrderAsc(any());
    }

    @Test
    @DisplayName("타인 포트폴리오 수정 요청은 403으로 차단되고 저장되지 않는다")
    void updatePortfolio_Forbidden() {
        /* given */
        final PortfolioUpdateRequest updateReq = PortfolioUpdateRequest.builder()
                .portfolioName("위조 포트폴리오")
                .useYn("Y")
                .build();
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(ownedPortfolio()));

        /* when & then */
        assertThrows(ZemnnniException.class,
                () -> portfolioService.updatePortfolio(PORTFOLIO_ID, updateReq, OTHER_ID, "USER"));
        verify(portfolioRepository, never()).save(any(Portfolio.class));
    }

    @Test
    @DisplayName("수정 요청에 링크가 없으면 기존 링크를 유지하고 전달된 필드만 바꾼다")
    void updatePortfolio_KeepsLinksWhenNotGiven() {
        /* given */
        final PortfolioUpdateRequest updateReq = PortfolioUpdateRequest.builder()
                .portfolioName("새 이름")
                .build();
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(ownedPortfolio()));
        given(portfolioLinkRepository.findAllByPortfolioIdOrderBySortOrderAsc(PORTFOLIO_ID))
                .willReturn(List.of(link(PORTFOLIO_ID, "https://github.com/x", 0)));

        /* when */
        final PortfolioDetailResponse response = portfolioService.updatePortfolio(PORTFOLIO_ID, updateReq, OWNER_ID, "USER");

        /* then */
        assertEquals("새 이름", response.getPortfolioName());
        assertEquals("C++", response.getTechStack());
        assertEquals(1, response.getLinks().size());
        verify(portfolioLinkRepository, never()).deleteAllByPortfolioId(any());
    }

    @Test
    @DisplayName("포트폴리오 삭제 시 링크와 포트폴리오를 모두 지운다")
    void deletePortfolio_RemovesLinksAndPortfolio() {
        /* given */
        final Portfolio portfolio = ownedPortfolio();
        given(portfolioRepository.findById(PORTFOLIO_ID)).willReturn(Optional.of(portfolio));

        /* when */
        portfolioService.deletePortfolio(PORTFOLIO_ID, OWNER_ID, "USER");

        /* then */
        verify(portfolioLinkRepository).deleteAllByPortfolioId(PORTFOLIO_ID);
        verify(portfolioRepository).delete(portfolio);
    }
}
