package com.zemnnni.plan.domain.period.repository;

import com.zemnnni.plan.domain.period.entity.PlanPeriodMarker;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.util.List;

@Repository
public interface PlanPeriodMarkerRepository extends JpaRepository<PlanPeriodMarker, String> {

    /* 같은 날짜에 START/END가 함께 찍힌 경우를 대비해 생성순(createDt)을 2차 정렬 기준으로 사용 */
    List<PlanPeriodMarker> findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(String userId, String useYn);

    /* 같은 날짜·같은 종류(START/END) 중복 등록 방지 확인용 */
    boolean existsByUserIdAndDateAndTypeAndUseYn(String userId, LocalDate date, String type, String useYn);

    /* 수정 시 자기 자신은 제외하고 중복 검사하기 위함 */
    boolean existsByUserIdAndDateAndTypeAndUseYnAndIdNot(String userId, LocalDate date, String type, String useYn, String id);

    @Modifying
    @Query("delete from PlanPeriodMarker x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
