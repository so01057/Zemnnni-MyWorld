/**
 * @작성자 : jaemin.shin
 * @파일명 : AccessPolicyRepository
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 접근 정책 데이터 접근 객체
 */
package com.zemnnni.invest.domain.membership.repository;

import com.zemnnni.invest.domain.membership.entity.AccessPolicy;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;

public interface AccessPolicyRepository extends JpaRepository<AccessPolicy, String> {

    List<AccessPolicy> findAllByOrderBySortOrderAsc();

    long countByRequiredGrade(String requiredGrade);
}
