/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRepository
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 조회와 변경(T-159a)
 */
package com.zemnnni.auth.domain.apikey.repository;

import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

@Repository
public interface ApiKeyRepository extends JpaRepository<ApiKey, String> {

    /* 살아 있는 키, 새것부터 */
    List<ApiKey> findAllByUserIdAndRevokedDtIsNullOrderByCreateDtDescIdDesc(String userId);

    long countByUserIdAndRevokedDtIsNull(String userId);

    Optional<ApiKey> findByIdAndUserIdAndRevokedDtIsNull(String id, String userId);

    /* 살아 있는 키가 있고 정지되지 않은 사용자 */
    @Query("SELECT u.id FROM User u WHERE u.useYn = 'Y'"
            + " AND EXISTS (SELECT 1 FROM ApiKey k WHERE k.userId = u.id AND k.revokedDt IS NULL) ORDER BY u.id")
    List<String> findEnabledUserIdsWithLiveKeys();

    /* 더 뒤의 시각일 때만 옮긴다. 사용자가 고친 것이 아니라서 수정자와 수정일시는 그대로 둔다 */
    @Modifying
    @Query("UPDATE ApiKey k SET k.lastUsedDt = :usedDt WHERE k.id = :id AND (k.lastUsedDt IS NULL OR k.lastUsedDt < :usedDt)")
    int updateLastUsedDt(@Param("id") String id, @Param("usedDt") LocalDateTime usedDt);

    @Modifying
    @Query("DELETE FROM ApiKey k WHERE k.userId = :userId")
    int deleteAllByUserId(@Param("userId") String userId);
}
