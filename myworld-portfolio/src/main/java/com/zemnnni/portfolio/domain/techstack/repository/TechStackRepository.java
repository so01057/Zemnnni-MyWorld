/* ==========================================================================
   [myworld-portfolio] 기술 스택 마스터 데이터 접근용 DAO 인터페이스 (TechStackRepository.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.techstack.repository;

import com.zemnnni.portfolio.domain.techstack.entity.TechStack;
import org.springframework.data.domain.Limit;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

/**
 * [TechStackRepository] 기술 스택 마스터 테이블 데이터 접근용 DAO 인터페이스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-10
 */
@Repository
public interface TechStackRepository extends JpaRepository<TechStack, String> {

    /**
     * 사용 중인 모든 기술 스택을 카테고리 및 이름 오름차순으로 조회합니다.
     *
     * @param useYn 사용 여부 ('Y' 또는 'N')
     * @return 기술 스택 목록
     */
    List<TechStack> findAllByUseYnOrderByCategoryAscNameAsc(String useYn);

    /**
     * 이름 키워드를 포함하는 사용 중인 기술 스택을 조회합니다.
     *
     * @param useYn 사용 여부
     * @param name 이름 검색 키워드
     * @return 검색 조건에 부합하는 기술 스택 목록
     */
    List<TechStack> findAllByUseYnAndNameContainingIgnoreCaseOrderByCategoryAscNameAsc(String useYn, String name, Limit limit);
}
