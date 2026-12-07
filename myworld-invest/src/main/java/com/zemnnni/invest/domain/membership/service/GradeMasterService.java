package com.zemnnni.invest.domain.membership.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.invest.domain.membership.dto.GradeMasterRequest;
import com.zemnnni.invest.domain.membership.dto.GradeMasterResponse;
import com.zemnnni.invest.domain.membership.entity.GradeMaster;
import com.zemnnni.invest.domain.membership.repository.AccessPolicyRepository;
import com.zemnnni.invest.domain.membership.repository.GradeMasterRepository;
import com.zemnnni.invest.domain.membership.repository.ServiceMemberRepository;
import lombok.extern.slf4j.Slf4j;

import java.util.List;

@Slf4j
public class GradeMasterService {

    private final GradeMasterRepository gradeMasterRepository;
    private final ServiceMemberRepository serviceMemberRepository;
    private final AccessPolicyRepository accessPolicyRepository;

    public GradeMasterService(GradeMasterRepository gradeMasterRepository,
                              ServiceMemberRepository serviceMemberRepository,
                              AccessPolicyRepository accessPolicyRepository) {
        this.gradeMasterRepository = gradeMasterRepository;
        this.serviceMemberRepository = serviceMemberRepository;
        this.accessPolicyRepository = accessPolicyRepository;
    }

    public List<GradeMasterResponse> getAll() {
        return gradeMasterRepository.findAll().stream()
                .sorted((a, b) -> Integer.compare(a.getPriority(), b.getPriority()))
                .map(GradeMasterResponse::from)
                .toList();
    }

    public GradeMasterResponse create(GradeMasterRequest request) {
        if (gradeMasterRepository.existsById(request.getGradeCode())) {
            throw new ZemnnniException(CommonErrorCode.GRADE_CODE_DUPLICATED, request.getGradeCode());
        }
        GradeMaster saved = gradeMasterRepository.save(request.toEntity());
        log.info("[GradeMasterService] 등급 생성 - gradeCode: {}, gradeName: {}", saved.getGradeCode(), saved.getGradeName());
        return GradeMasterResponse.from(saved);
    }

    public GradeMasterResponse update(String gradeCode, GradeMasterRequest request) {
        GradeMaster grade = gradeMasterRepository.findById(gradeCode)
                .orElseThrow(() -> new ZemnnniException(CommonErrorCode.GRADE_NOT_FOUND));
        if (request.getGradeName() != null)  grade.setGradeName(request.getGradeName());
        if (request.getUseYn()     != null)  grade.setUseYn(request.getUseYn());
        if (request.getPriority()  > 0)      grade.setPriority(request.getPriority());
        /* 응답에 수정일시가 나가므로 flush로 감사 값을 채운다 */
        GradeMaster saved = gradeMasterRepository.saveAndFlush(grade);
        log.info("[GradeMasterService] 등급 수정 - gradeCode: {}", gradeCode);
        return GradeMasterResponse.from(saved);
    }

    public void delete(String gradeCode) {
        if (!gradeMasterRepository.existsById(gradeCode)) {
            throw new ZemnnniException(CommonErrorCode.GRADE_NOT_FOUND);
        }
        /* 정회원이나 접근 정책이 쓰는 등급은 지우지 않는다. DB 외래 키(V5)보다 먼저 막아 409로 알린다 */
        long members = serviceMemberRepository.countByGrade(gradeCode);
        long policies = accessPolicyRepository.countByRequiredGrade(gradeCode);
        if (members > 0 || policies > 0) {
            throw new ZemnnniException(CommonErrorCode.GRADE_IN_USE, gradeCode, members, policies);
        }
        gradeMasterRepository.deleteById(gradeCode);
        log.info("[GradeMasterService] 등급 삭제 - gradeCode: {}", gradeCode);
    }

    /* 회원 등급 일괄 변경 (ServiceMember.grade 업데이트는 각 서비스 ServiceMemberService에서) */
    public GradeMasterResponse getOne(String gradeCode) {
        return GradeMasterResponse.from(
                gradeMasterRepository.findById(gradeCode)
                        .orElseThrow(() -> new ZemnnniException(CommonErrorCode.GRADE_NOT_FOUND))
        );
    }
}
