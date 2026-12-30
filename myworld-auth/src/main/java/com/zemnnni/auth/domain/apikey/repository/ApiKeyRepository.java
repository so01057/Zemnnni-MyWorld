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
import org.springframework.transaction.annotation.Transactional;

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

    /* 만들어졌다는 알림을 아직 보내지 못한 키, 오래된 것부터 */
    List<ApiKey> findTop100ByNotifiedDtIsNullOrderByCreateDtAscIdAsc();

    /* 알림을 보낸 시각을 적는다. 사용자가 고친 것이 아니라서 수정자와 수정일시는 그대로 둔다 */
    @Transactional
    @Modifying
    @Query("UPDATE ApiKey k SET k.notifiedDt = :notifiedDt WHERE k.id = :id")
    int updateNotifiedDt(@Param("id") String id, @Param("notifiedDt") LocalDateTime notifiedDt);

    /* 정리 배치가 지울 끊은 키의 id를 limit개까지 고르고 그 행을 잠근다. 다른 트랜잭션이 잠근 행은 기다리지 않고 건너뛴다 */
    @Query(value = "SELECT k.id FROM auth_api_key k WHERE k.revoked_dt < :revokedBefore"
            + " LIMIT :limit FOR UPDATE SKIP LOCKED", nativeQuery = true)
    List<String> lockIdsRevokedBefore(@Param("revokedBefore") LocalDateTime revokedBefore, @Param("limit") int limit);

    @Modifying
    @Query("DELETE FROM ApiKey k WHERE k.id IN :ids")
    int deleteByIds(@Param("ids") List<String> ids);

    @Modifying
    @Query("DELETE FROM ApiKey k WHERE k.userId = :userId")
    int deleteAllByUserId(@Param("userId") String userId);
}
