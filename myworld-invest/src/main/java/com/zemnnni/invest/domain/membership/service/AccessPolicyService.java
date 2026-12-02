/**
 * @작성자 : jaemin.shin
 * @파일명 : AccessPolicyService
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 접근 정책 비즈니스 로직
 */
package com.zemnnni.invest.domain.membership.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.membership.PolicyCache;
import com.zemnnni.invest.domain.membership.dto.AccessPolicyRequest;
import com.zemnnni.invest.domain.membership.dto.AccessPolicyResponse;
import com.zemnnni.invest.domain.membership.entity.AccessPolicy;
import com.zemnnni.invest.domain.membership.repository.AccessPolicyRepository;
import lombok.extern.slf4j.Slf4j;

import java.util.List;

@Slf4j
public class AccessPolicyService {

    private final AccessPolicyRepository accessPolicyRepository;
    private final PolicyCache policyCache;

    public AccessPolicyService(AccessPolicyRepository accessPolicyRepository, PolicyCache policyCache) {
        this.accessPolicyRepository = accessPolicyRepository;
        this.policyCache            = policyCache;
    }

    public List<AccessPolicyResponse> getAll() {
        return accessPolicyRepository.findAllByOrderBySortOrderAsc().stream()
                .map(AccessPolicyResponse::from)
                .toList();
    }

    public AccessPolicyResponse create(AccessPolicyRequest request) {
        AccessPolicy saved = accessPolicyRepository.save(request.toEntity());
        policyCache.refresh();
        log.info("[AccessPolicyService] 접근 정책 생성 - policyId: {}, pattern: {}", saved.getPolicyId(), saved.getPathPattern());
        return AccessPolicyResponse.from(saved);
    }

    public AccessPolicyResponse update(String policyId, AccessPolicyRequest request) {
        AccessPolicy policy = accessPolicyRepository.findById(policyId)
                .orElseThrow(() -> new ZemnnniException(CommonErrorCode.ACCESS_POLICY_NOT_FOUND));

        if (request.getPathPattern()  != null)  policy.setPathPattern(request.getPathPattern());
        if (request.getHttpMethod()   != null)  policy.setHttpMethod(request.getHttpMethod());
        if (request.getAccessLevel()  != null)  policy.setAccessLevel(request.getAccessLevel());
        if (request.getDescription()  != null)  policy.setDescription(request.getDescription());
        if (request.getUseYn()        != null)  policy.setUseYn(request.getUseYn());
        policy.setRequiredGrade(request.getRequiredGrade());
        policy.setSortOrder(request.getSortOrder() > 0 ? request.getSortOrder() : policy.getSortOrder());

        /* 응답에 수정일시가 나가므로 flush로 감사 값을 채운다 */
        AccessPolicy saved = accessPolicyRepository.saveAndFlush(policy);
        policyCache.refresh();
        log.info("[AccessPolicyService] 접근 정책 수정 - policyId: {}", policyId);
        return AccessPolicyResponse.from(saved);
    }

    public void delete(String policyId) {
        if (!accessPolicyRepository.existsById(policyId)) {
            throw new ZemnnniException(CommonErrorCode.ACCESS_POLICY_NOT_FOUND);
        }
        accessPolicyRepository.deleteById(policyId);
        policyCache.refresh();
        log.info("[AccessPolicyService] 접근 정책 삭제 - policyId: {}", policyId);
    }

    /* 관리자가 수동으로 캐시 강제 갱신 */
    public void refreshCache() {
        policyCache.refresh();
        log.info("[AccessPolicyService] 접근 정책 캐시 강제 갱신 완료");
    }
}
