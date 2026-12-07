/* ==========================================================================
   [myworld-portfolio] 포트폴리오 데이터 접근용 DAO 인터페이스 (PortfolioRepository.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.portfolio.repository;

import com.zemnnni.portfolio.domain.portfolio.entity.Portfolio;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.util.List;

/**
 * [PortfolioRepository] 주식 포트폴리오 테이블 데이터 접근용 DAO 인터페이스.
 *
 * <p>JPA 기술을 사용하여 portfolios 테이블에 대한 CRUD 기능을 수행하며,
 * 특정 회원의 소유 데이터를 필터링하기 위한 쿼리 메서드를 정의합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Repository /* 팀 코딩 표준 가이드: DAO 인터페이스에 @Repository 명시 필수 */
public interface PortfolioRepository extends JpaRepository<Portfolio, String> {

    /**
     * 특정 회원 소유이면서 사용 여부(useYn) 조건에 부합하는 포트폴리오 목록을 안전하게 조회합니다.
     *
     * @param userId 회원 고유 식별 ID (ULID)
     * @param useYn 사용 여부 상태값 ('Y' 또는 'N')
     * @return 조회 완료된 포트폴리오 엔티티 목록 리스트
     */
    List<Portfolio> findAllByUserIdAndUseYn(String userId, String useYn);

    /**
     * 특정 회원 소유의 포트폴리오 전체 목록을 조회합니다 (활성/비활성 포함).
     *
     * @param userId 회원 고유 식별 ID (ULID)
     * @return 조회 완료된 포트폴리오 엔티티 목록 리스트
     */
    List<Portfolio> findAllByUserId(String userId);

    @Modifying
    @Query("delete from Portfolio x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
