package com.zemnnni.plan.domain.setting.repository;

import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.util.Optional;

@Repository
public interface PlanUserSettingRepository extends JpaRepository<PlanUserSetting, String> {

    Optional<PlanUserSetting> findByUserId(String userId);

    @Modifying
    @Query("delete from PlanUserSetting x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
