package com.zemnnni.portfolio.domain.membership.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.portfolio.domain.membership.repository.AccessPolicyRepository;
import com.zemnnni.portfolio.domain.membership.repository.GradeMasterRepository;
import com.zemnnni.portfolio.domain.membership.repository.ServiceMemberRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : GradeMasterServiceDeleteTest
 * @작성일 : 2026-12-07
 * @설명 : 정회원이나 접근 정책이 쓰는 등급은 지우지 않고 COMMON110으로 거절하는지 검증 (DM-1, pf_grade_master 외래 키)
 */
@ExtendWith(MockitoExtension.class)
class GradeMasterServiceDeleteTest {

    @Mock private GradeMasterRepository gradeMasterRepository;
    @Mock private ServiceMemberRepository serviceMemberRepository;
    @Mock private AccessPolicyRepository accessPolicyRepository;

    private GradeMasterService service;

    @BeforeEach
    void setUp() {
        service = new GradeMasterService(gradeMasterRepository, serviceMemberRepository, accessPolicyRepository);
    }

    @Test
    @DisplayName("정회원이 쓰는 등급은 삭제하지 않는다")
    void rejectsGradeUsedByMembers() {
        given(gradeMasterRepository.existsById("VIP")).willReturn(true);
        given(serviceMemberRepository.countByGrade("VIP")).willReturn(2L);
        given(accessPolicyRepository.countByRequiredGrade("VIP")).willReturn(0L);

        assertThatThrownBy(() -> service.delete("VIP"))
                .isInstanceOf(ZemnnniException.class)
                .extracting("errorCode").isEqualTo(CommonErrorCode.GRADE_IN_USE);
        verify(gradeMasterRepository, never()).deleteById(anyString());
    }

    @Test
    @DisplayName("접근 정책이 요구하는 등급은 삭제하지 않는다")
    void rejectsGradeUsedByPolicies() {
        given(gradeMasterRepository.existsById("VIP")).willReturn(true);
        given(serviceMemberRepository.countByGrade("VIP")).willReturn(0L);
        given(accessPolicyRepository.countByRequiredGrade("VIP")).willReturn(1L);

        assertThatThrownBy(() -> service.delete("VIP"))
                .isInstanceOf(ZemnnniException.class)
                .extracting("errorCode").isEqualTo(CommonErrorCode.GRADE_IN_USE);
        verify(gradeMasterRepository, never()).deleteById(anyString());
    }

    @Test
    @DisplayName("아무도 쓰지 않는 등급은 삭제한다")
    void deletesUnusedGrade() {
        given(gradeMasterRepository.existsById("VIP")).willReturn(true);
        given(serviceMemberRepository.countByGrade("VIP")).willReturn(0L);
        given(accessPolicyRepository.countByRequiredGrade("VIP")).willReturn(0L);

        service.delete("VIP");

        verify(gradeMasterRepository).deleteById("VIP");
    }
}
