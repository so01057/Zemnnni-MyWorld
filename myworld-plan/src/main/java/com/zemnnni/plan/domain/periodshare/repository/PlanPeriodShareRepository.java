package com.zemnnni.plan.domain.periodshare.repository;

import com.zemnnni.plan.domain.periodshare.entity.PlanPeriodShare;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository
public interface PlanPeriodShareRepository extends JpaRepository<PlanPeriodShare, String> {

    List<PlanPeriodShare> findAllByOwnerIdAndUseYnOrderByCreateDtDesc(String ownerId, String useYn);

    List<PlanPeriodShare> findAllByViewerIdAndUseYn(String viewerId, String useYn);

    Optional<PlanPeriodShare> findByInviteCodeAndUseYn(String inviteCode, String useYn);

    boolean existsByInviteCodeAndUseYn(String inviteCode, String useYn);

    boolean existsByOwnerIdAndViewerIdAndUseYn(String ownerId, String viewerId, String useYn);
}
