package com.zemnnni.auth.domain.auth.repository;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.user.entity.User;
import jakarta.persistence.LockModeType;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

@Repository
public interface RefreshTokenRepository extends JpaRepository<RefreshToken, String> {

    /* 토큰 행을 영속성 컨텍스트에 올리지 않고 주인과 끊김·만료 상태만 읽는다 */
    interface TokenState {
        String getId();
        String getUserId();
        String getRevokedYn();
        LocalDateTime getRotatedDt();
        LocalDateTime getExpiresDt();
        LocalDateTime getAbsoluteExpiresDt();
        LocalDateTime getCreateDt();
        String getReplacedById();
        LocalDateTime getResumedDt();
        LocalDateTime getDiscardedDt();
    }

    Optional<RefreshToken> findByTokenHash(String tokenHash);

    Optional<TokenState> findStateByTokenHash(String tokenHash);

    boolean existsByUserIdAndRevokedYn(String userId, String revokedYn);

    List<RefreshToken> findAllByUserIdAndRevokedYn(String userId, String revokedYn);

    List<RefreshToken> findAllByUserIdAndRotatedDtAfter(String userId, LocalDateTime rotatedDt);

    List<RefreshToken> findAllByUserIdAndResumedDtAfter(String userId, LocalDateTime resumedDt);

    /* 그 토큰의 갱신에서 나온 토큰 */
    List<RefreshToken> findAllByParentId(String parentId);

    List<TokenState> findStatesByParentId(String parentId);

    /* 한 사용자의 토큰을 바꾸는 일(갱신, 전체 끊기)을 차례로 처리하려고 그 사용자 행을 트랜잭션이 끝날 때까지 잠근다 */
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select u from User u where u.id = :userId")
    Optional<User> lockUser(@Param("userId") String userId);

    /* 위와 같은 잠금을 토큰 해시로 건다(토큰 주인의 사용자 행) */
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select u from User u where u.id = (select t.userId from RefreshToken t where t.tokenHash = :tokenHash)")
    Optional<User> lockUserByTokenHash(@Param("tokenHash") String tokenHash);

    void deleteAllByUserId(String userId);
}
