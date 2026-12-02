/* ==========================================================================
   [myworld-portfolio] 포트폴리오 비즈니스 로직 처리 클래스 (PortfolioService.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.portfolio.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.portfolio.domain.portfolio.dto.*;
import com.zemnnni.portfolio.domain.portfolio.entity.Portfolio;
import com.zemnnni.portfolio.domain.portfolio.entity.PortfolioLink;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioRepository;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioLinkRepository;
import com.zemnnni.common.auth.RoleCode;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.portfolio.global.exception.PortfolioErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class PortfolioService {

    private final PortfolioRepository portfolioRepository;
    private final PortfolioLinkRepository portfolioLinkRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public PortfolioService(PortfolioRepository portfolioRepository, PortfolioLinkRepository portfolioLinkRepository) {
        this.portfolioRepository = portfolioRepository;
        this.portfolioLinkRepository = portfolioLinkRepository;
    }

    @Transactional
    public PortfolioDetailResponse createPortfolio(final PortfolioCreateRequest request, final String userId) {
        log.debug("[PortfolioService] 포트폴리오 신규 등록 시작 - User: {}", userId);

        final Portfolio portfolio = Portfolio.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .portfolioName(request.getPortfolioName())
                .subtitle(request.getSubtitle())
                .description(request.getDescription())
                .techStack(request.getTechStack())
                .startDt(request.getStartDt())
                .endDt(request.getEndDt())
                .projectRole(request.getProjectRole())
                .useYn(YnUtils.Y)
                .build();

        final Portfolio saved = portfolioRepository.save(portfolio);
        final List<LinkResponse> links = saveLinks(saved.getId(), request.getLinks());

        log.info("[PortfolioService] 포트폴리오 등록 성공 - ID: {}, User: {}", saved.getId(), userId);
        return PortfolioDetailResponse.of(saved, links);
    }

    public PortfolioDetailResponse getPortfolio(final String id, final String requesterId, final String requesterRole) {
        log.debug("[PortfolioService] 포트폴리오 단건 상세 조회 - ID: {}, Requester: {}", id, requesterId);

        final Portfolio portfolio = portfolioRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(PortfolioErrorCode.PORTFOLIO_NOT_FOUND));

        validateOwnership(portfolio, requesterId, requesterRole);

        final List<LinkResponse> links = portfolioLinkRepository
                .findAllByPortfolioIdOrderBySortOrderAsc(id).stream()
                .map(LinkResponse::of)
                .collect(Collectors.toList());

        return PortfolioDetailResponse.of(portfolio, links);
    }

    public List<PortfolioResponse> getMyPortfolios(final String userId) {
        log.debug("[PortfolioService] 본인 포트폴리오 목록 조회 시작 - User: {}", userId);

        final List<Portfolio> portfolios = portfolioRepository.findAllByUserId(userId);
        if (portfolios.isEmpty()) {
            return new ArrayList<>();
        }

        final List<String> portfolioIds = portfolios.stream().map(Portfolio::getId).collect(Collectors.toList());

        /* N+1 방지: 전체 링크 한 번에 조회 후 portfolioId 기준으로 그룹핑 */
        final Map<String, List<LinkResponse>> linkMap = portfolioLinkRepository
                .findAllByPortfolioIdInOrderBySortOrderAsc(portfolioIds).stream()
                .collect(Collectors.groupingBy(
                        link -> link.getPortfolioId(),
                        Collectors.mapping(LinkResponse::of, Collectors.toList())
                ));

        return portfolios.stream()
                .map(p -> PortfolioResponse.of(p, linkMap.getOrDefault(p.getId(), new ArrayList<>())))
                .collect(Collectors.toList());
    }

    @Transactional
    public PortfolioDetailResponse updatePortfolio(
            final String id,
            final PortfolioUpdateRequest request,
            final String requesterId,
            final String requesterRole) {

        log.debug("[PortfolioService] 포트폴리오 수정 프로세스 시작 - ID: {}, Requester: {}", id, requesterId);

        final Portfolio portfolio = portfolioRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(PortfolioErrorCode.PORTFOLIO_NOT_FOUND));

        validateOwnership(portfolio, requesterId, requesterRole);

        if (request.getPortfolioName() != null) {
            portfolio.setPortfolioName(request.getPortfolioName());
        }
        if (request.getSubtitle() != null) {
            portfolio.setSubtitle(request.getSubtitle());
        }
        if (request.getDescription() != null) {
            portfolio.setDescription(request.getDescription());
        }
        if (request.getTechStack() != null) {
            portfolio.setTechStack(request.getTechStack());
        }
        if (request.getStartDt() != null) {
            portfolio.setStartDt(request.getStartDt());
        }
        if (request.getEndDt() != null) {
            portfolio.setEndDt(request.getEndDt());
        }
        if (request.getProjectRole() != null) {
            portfolio.setProjectRole(request.getProjectRole());
        }
        if (request.getUseYn() != null && (YnUtils.Y.equals(request.getUseYn()) || YnUtils.N.equals(request.getUseYn()))) {
            portfolio.setUseYn(request.getUseYn());
        }

        portfolioRepository.save(portfolio);

        /* 링크 목록이 전달된 경우 전체 교체 (전달 안 되면 기존 유지) */
        List<LinkResponse> links;
        if (request.getLinks() != null) {
            portfolioLinkRepository.deleteAllByPortfolioId(id);
            links = saveLinks(id, request.getLinks());
        } else {
            links = portfolioLinkRepository.findAllByPortfolioIdOrderBySortOrderAsc(id).stream()
                    .map(LinkResponse::of)
                    .collect(Collectors.toList());
        }

        log.info("[PortfolioService] 포트폴리오 수정 완료 - ID: {}, Modifier: {}", id, requesterId);
        return PortfolioDetailResponse.of(portfolio, links);
    }

    @Transactional
    public void togglePortfolioStatus(final String id, final String requesterId, final String requesterRole) {
        log.debug("[PortfolioService] 포트폴리오 상태 토글 시작 - ID: {}, Requester: {}", id, requesterId);

        final Portfolio portfolio = portfolioRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(PortfolioErrorCode.PORTFOLIO_NOT_FOUND));

        validateOwnership(portfolio, requesterId, requesterRole);

        final String nextStatus = YnUtils.toggle(portfolio.getUseYn());
        portfolio.setUseYn(nextStatus);
        portfolioRepository.save(portfolio);

        log.info("[PortfolioService] 포트폴리오 상태 토글 완료 - ID: {}, 변경 후 상태: {}", id, nextStatus);
    }

    @Transactional
    public void deletePortfolio(final String id, final String requesterId, final String requesterRole) {
        log.debug("[PortfolioService] 포트폴리오 삭제 시작 - ID: {}, Requester: {}", id, requesterId);

        final Portfolio portfolio = portfolioRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(PortfolioErrorCode.PORTFOLIO_NOT_FOUND));

        validateOwnership(portfolio, requesterId, requesterRole);

        portfolioLinkRepository.deleteAllByPortfolioId(id);
        portfolioRepository.delete(portfolio);

        log.info("[PortfolioService] 포트폴리오 삭제 완료 - ID: {}, Operator: {}", id, requesterId);
    }

    /* 링크 목록을 저장하고 LinkResponse 리스트 반환 */
    private List<LinkResponse> saveLinks(final String portfolioId, final List<LinkRequest> linkRequests) {
        if (linkRequests == null || linkRequests.isEmpty()) {
            return new ArrayList<>();
        }

        final List<LinkResponse> result = new ArrayList<>();
        for (int i = 0; i < linkRequests.size(); i++) {
            final LinkRequest req = linkRequests.get(i);
            if (req.getLinkUrl() == null || req.getLinkUrl().isBlank()) {
                continue;
            }
            final PortfolioLink link = PortfolioLink.builder()
                    .id(UlidUtils.generate())
                    .portfolioId(portfolioId)
                    .linkType(req.getLinkType() != null ? req.getLinkType() : "ETC")
                    .linkLabel(req.getLinkLabel() != null ? req.getLinkLabel() : req.getLinkType())
                    .linkUrl(req.getLinkUrl().trim())
                    .sortOrder(i)
                    .build();
            portfolioLinkRepository.save(link);
            result.add(LinkResponse.of(link));
        }
        return result;
    }

    private void validateOwnership(final Portfolio portfolio, final String requesterId, final String requesterRole) {
        if (!isAdmin(requesterRole) && (requesterId == null || !portfolio.getUserId().equals(requesterId))) {
            log.warn("[PortfolioService] 소유권 차단 발생 - Resource Owner: {}, Requester: {}", portfolio.getUserId(), requesterId);
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
    }

    private boolean isAdmin(final String role) {
        return RoleCode.isAdmin(role);
    }
}
