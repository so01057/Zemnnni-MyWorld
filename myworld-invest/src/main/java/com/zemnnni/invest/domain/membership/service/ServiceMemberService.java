/**
 * @작성자 : jaemin.shin
 * @파일명 : ServiceMemberService
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 정회원 가입/탈퇴 비즈니스 로직
 */
package com.zemnnni.invest.domain.membership.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.invest.domain.membership.entity.ServiceMember;
import com.zemnnni.invest.domain.membership.repository.ServiceMemberRepository;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;

import java.time.LocalDateTime;

@Slf4j
public class ServiceMemberService {

    private final ServiceMemberRepository serviceMemberRepository;

    public ServiceMemberService(ServiceMemberRepository serviceMemberRepository) {
        this.serviceMemberRepository = serviceMemberRepository;
    }

    /* 투자 서비스 정회원 가입 */
    public void join(String userId) {
        if (serviceMemberRepository.findByUserIdAndStatus(userId, YnUtils.Y).isPresent()) {
            throw new ZemnnniException(CommonErrorCode.ALREADY_SERVICE_MEMBER);
        }

        ServiceMember existing = serviceMemberRepository.findById(userId).orElse(null);
        if (existing != null) {
            /* 탈퇴 후 재가입 */
            existing.setStatus(YnUtils.Y);
            existing.setModifier(userId);
            existing.setModifyDt(LocalDateTime.now());
            serviceMemberRepository.save(existing);
        } else {
            LocalDateTime now = LocalDateTime.now();
            serviceMemberRepository.save(ServiceMember.builder()
                    .userId(userId)
                    .status(YnUtils.Y)
                    .creator(userId)
                    .joinDt(now)
                    .modifier(userId)
                    .modifyDt(now)
                    .build());
        }

        log.info("[ServiceMemberService] 정회원 가입 완료 - userId: {}", userId);
    }

    /* 투자 서비스 탈퇴 (소프트 삭제) */
    public void withdraw(String userId) {
        ServiceMember member = serviceMemberRepository.findByUserIdAndStatus(userId, YnUtils.Y)
                .orElseThrow(() -> new ZemnnniException(CommonErrorCode.SERVICE_MEMBER_NOT_FOUND));

        member.setStatus(YnUtils.N);
        member.setModifier(userId);
        member.setModifyDt(LocalDateTime.now());
        serviceMemberRepository.save(member);
        log.info("[ServiceMemberService] 서비스 탈퇴 완료 - userId: {}", userId);
    }

    /* 정회원 여부 조회 */
    public boolean isMember(String userId) {
        return serviceMemberRepository.findByUserIdAndStatus(userId, YnUtils.Y).isPresent();
    }
}
