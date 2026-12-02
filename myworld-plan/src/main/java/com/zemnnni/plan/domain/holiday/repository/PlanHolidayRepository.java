package com.zemnnni.plan.domain.holiday.repository;

import com.zemnnni.plan.domain.holiday.entity.PlanHoliday;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.util.List;
import java.util.Optional;

@Repository
public interface PlanHolidayRepository extends JpaRepository<PlanHoliday, String> {

    List<PlanHoliday> findAllByLocdateBetweenAndUseYnOrderByLocdateAsc(LocalDate from, LocalDate to, String useYn);

    Optional<PlanHoliday> findByLocdateAndSourceTypeAndDateName(LocalDate locdate, String sourceType, String dateName);

    boolean existsByLocdateAndIsHolidayAndUseYn(LocalDate locdate, String isHoliday, String useYn);

    /* 실제 휴일(isHoliday=Y)로 표시된 날짜만 중복 제거해 조회 - 동기화 전/후 스냅샷 비교용 */
    @Query("SELECT DISTINCT h.locdate FROM PlanHoliday h "
         + "WHERE h.locdate BETWEEN :from AND :to AND h.isHoliday = :isHoliday AND h.useYn = :useYn")
    List<LocalDate> findDistinctHolidayDates(@Param("from") LocalDate from, @Param("to") LocalDate to,
                                              @Param("isHoliday") String isHoliday, @Param("useYn") String useYn);
}
