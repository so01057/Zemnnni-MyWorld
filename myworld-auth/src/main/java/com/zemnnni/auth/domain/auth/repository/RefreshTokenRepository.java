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

    /* 토큰 행을 영속성 컨텍스트에 올리지 않고 끊긴 상태만 읽는다 */
    interface TokenState {
        String getUserId();
        String getRevokedYn();
        LocalDateTime getRotatedDt();
    }

    Optional<RefreshToken> findByTokenHash(String tokenHash);

    Optional<TokenState> findStateByTokenHash(String tokenHash);

    boolean existsByUserIdAndRevokedYn(String userId, String revokedYn);

    /* 토큰 행을 읽어 두지 않고 주인만 알아낸다(잠그기 전에 읽은 상태가 트랜잭션에 남지 않게) */
    @Query("select t.userId from RefreshToken t where t.tokenHash = :tokenHash")
    Optional<String> findUserIdByTokenHash(@Param("tokenHash") String tokenHash);

    List<RefreshToken> findAllByUserIdAndRevokedYn(String userId, String revokedYn);

    List<RefreshToken> findAllByUserIdAndRotatedDtAfter(String userId, LocalDateTime rotatedDt);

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
