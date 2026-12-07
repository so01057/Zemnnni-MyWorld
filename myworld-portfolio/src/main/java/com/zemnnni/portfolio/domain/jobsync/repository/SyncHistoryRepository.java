package com.zemnnni.portfolio.domain.jobsync.repository;

import com.zemnnni.portfolio.domain.jobsync.entity.SyncHistory;
import org.springframework.data.domain.Limit;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface SyncHistoryRepository extends JpaRepository<SyncHistory, String> {

    List<SyncHistory> findAllByUserIdOrderByCreateDtDesc(String userId, Limit limit);

    List<SyncHistory> findAllByUserIdAndSiteCodeOrderByCreateDtDesc(String userId, String siteCode);

    @Modifying
    @Query("delete from SyncHistory x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
