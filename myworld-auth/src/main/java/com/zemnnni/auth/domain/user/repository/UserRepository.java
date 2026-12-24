/**
 * @작성자 : jaemin.shin
 * @파일명 : UserRepository
 * @작성일 : 2026-06-02
 * @설명 : 회원 데이터 접근용 DAO 인터페이스 (JPA 및 하이브리드 바인딩 대응)
 */
package com.zemnnni.auth.domain.user.repository;

import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.Page;
import com.zemnnni.auth.domain.user.entity.User;
import jakarta.persistence.LockModeType;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository /* 팀 코딩 표준 가이드: DAO 인터페이스에 @Repository 명시 필수 */
public interface UserRepository extends JpaRepository<User, String> {
    Optional<User> findByLoginId(String loginId);

    /* 관리자 회원 목록 검색: 로그인 ID 또는 닉네임 포함 (B-9) */
    Page<User> findByLoginIdContainingIgnoreCaseOrNicknameContainingIgnoreCase(String loginId, String nickname, Pageable pageable);

    long countByUseYn(String useYn);
    Optional<User> findByEmail(String email);

    /* 이메일 비교용: 앞뒤 공백을 떼고 소문자로 맞춘 값이 같은 계정. 저장된 값은 그대로 둔다.
       unique 제약은 저장된 글자 그대로 보므로 대소문자만 다른 행이 둘 이상일 수 있어 목록으로 받는다 */
    @Query("select u from User u where lower(trim(u.email)) = :normalizedEmail")
    List<User> findAllByNormalizedEmail(@Param("normalizedEmail") String normalizedEmail);

    /* 연동을 더하는 동안 그 계정 행을 잠근다. 같은 계정에 동시에 오는 연동 요청이 차례로 지나가게 한다 */
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select u from User u where u.id = :id")
    Optional<User> findByIdForUpdate(@Param("id") String id);
    Optional<User> findByAuthProviderAndOauth2Id(com.zemnnni.auth.domain.user.entity.AuthProvider authProvider, String oauth2Id);

    /* 탈퇴 이벤트를 아직 보내지 못한 회원(오래된 탈퇴부터) */
    List<User> findTop100ByStatusAndWithdrawalSentYnOrderByWithdrawnDtAsc(String status, String withdrawalSentYn);
}
