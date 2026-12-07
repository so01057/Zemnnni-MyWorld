/**
 * @작성자 : jaemin.shin
 * @파일명 : ServiceMemberRepository
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 정회원 데이터 접근 객체
 */
package com.zemnnni.invest.domain.membership.repository;

import com.zemnnni.invest.domain.membership.entity.ServiceMember;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.Optional;

public interface ServiceMemberRepository extends JpaRepository<ServiceMember, String> {

    Optional<ServiceMember> findByUserIdAndStatus(String userId, String status);

    long countByGrade(String grade);
}
