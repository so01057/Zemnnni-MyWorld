package com.zemnnni.plan.domain.membership.repository;

import com.zemnnni.plan.domain.membership.entity.GradeMaster;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface GradeMasterRepository extends JpaRepository<GradeMaster, String> {

    List<GradeMaster> findAllByUseYnOrderByPriorityAsc(String useYn);
}
