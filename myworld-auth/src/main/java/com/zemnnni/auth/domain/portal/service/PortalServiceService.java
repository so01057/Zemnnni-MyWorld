package com.zemnnni.auth.domain.portal.service;

import com.zemnnni.auth.domain.portal.dto.PortalServiceRequest;
import com.zemnnni.auth.domain.portal.dto.PortalServiceResponse;
import com.zemnnni.auth.domain.portal.entity.PortalService;
import com.zemnnni.auth.domain.portal.repository.PortalServiceRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceService
 * @작성일 : 2026-10-24
 * @설명 : 포털 서비스 디렉터리(홈 화면의 서비스 목록) 조회·관리.
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class PortalServiceService {

    private final PortalServiceRepository portalServiceRepository;

    public PortalServiceService(final PortalServiceRepository portalServiceRepository) {
        this.portalServiceRepository = portalServiceRepository;
    }

    /* 노출 대상만(홈). 로그인 없이 부르는 공개 경로가 쓴다 */
    public List<PortalServiceResponse> getVisibleServices() {
        return portalServiceRepository.findAllByVisibleYnOrderBySortOrderAscNameAsc(YnUtils.Y)
                .stream().map(PortalServiceResponse::from).toList();
    }

    /* 숨김 포함 전체(관리 화면). 부르는 쪽이 관리자인지 먼저 확인한다 */
    public List<PortalServiceResponse> getAllServices() {
        return portalServiceRepository.findAllByOrderBySortOrderAscNameAsc()
                .stream().map(PortalServiceResponse::from).toList();
    }

    @Transactional
    public PortalServiceResponse create(final PortalServiceRequest request) {
        checkText(request);
        PortalService service = PortalService.builder()
                .id(UlidUtils.generate())
                .serviceKey(require(request.getServiceKey(), "serviceKey"))
                .name(require(request.getName(), "name"))
                .description(request.getDescription())
                .url(require(request.getUrl(), "url"))
                .icon(request.getIcon())
                .category(request.getCategory())
                .sortOrder(request.getSortOrder() != null ? request.getSortOrder() : 0)
                .visibleYn(request.getVisibleYn() != null ? request.getVisibleYn() : YnUtils.Y)
                .status(request.getStatus() != null ? request.getStatus() : "ACTIVE")
                .build();
        portalServiceRepository.save(service);
        log.info("[PortalServiceService] 서비스 등록 serviceKey={}", service.getServiceKey());
        return PortalServiceResponse.from(service);
    }

    @Transactional
    public PortalServiceResponse update(final String id, final PortalServiceRequest request) {
        checkText(request);
        PortalService service = portalServiceRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.PORTAL_SERVICE_NOT_FOUND));
        if (request.getServiceKey() != null)  service.setServiceKey(request.getServiceKey());
        if (request.getName() != null)        service.setName(request.getName());
        if (request.getDescription() != null) service.setDescription(request.getDescription());
        if (request.getUrl() != null)         service.setUrl(request.getUrl());
        if (request.getIcon() != null)        service.setIcon(request.getIcon());
        if (request.getCategory() != null)    service.setCategory(request.getCategory());
        if (request.getSortOrder() != null)   service.setSortOrder(request.getSortOrder());
        if (request.getVisibleYn() != null)   service.setVisibleYn(request.getVisibleYn());
        if (request.getStatus() != null)      service.setStatus(request.getStatus());
        portalServiceRepository.save(service);
        log.info("[PortalServiceService] 서비스 수정 serviceKey={}", service.getServiceKey());
        return PortalServiceResponse.from(service);
    }

    @Transactional
    public void delete(final String id) {
        if (!portalServiceRepository.existsById(id)) {
            throw new ZemnnniException(AuthErrorCode.PORTAL_SERVICE_NOT_FOUND);
        }
        portalServiceRepository.deleteById(id);
        log.info("[PortalServiceService] 서비스 삭제 id={}", id);
    }

    /* 글자 값은 칸 길이 안이어야 한다. 설명만 여러 줄을 받는다 */
    private static void checkText(final PortalServiceRequest request) {
        InputText.checkIdentifier(request.getServiceKey(), "serviceKey", 50);
        InputText.checkVisible(request.getName(), "name", 100);
        InputText.checkVisibleMultiline(request.getDescription(), "description", 500);
        InputText.check(request.getUrl(), "url", 500);
        InputText.check(request.getIcon(), "icon", 100);
        InputText.checkVisible(request.getCategory(), "category", 50);
        InputText.check(request.getVisibleYn(), "visibleYn", 1);
        InputText.check(request.getStatus(), "status", 20);
    }

    private static String require(final String value, final String field) {
        if (value == null || value.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.REQUIRED_FIELD_MISSING, field);
        }
        return value;
    }
}
