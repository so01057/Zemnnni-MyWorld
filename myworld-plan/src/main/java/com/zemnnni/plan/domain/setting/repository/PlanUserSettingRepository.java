package com.zemnnni.plan.domain.setting.repository;

import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

@Repository
public interface PlanUserSettingRepository extends JpaRepository<PlanUserSetting, String> {

    Optional<PlanUserSetting> findByUserId(String userId);
}
