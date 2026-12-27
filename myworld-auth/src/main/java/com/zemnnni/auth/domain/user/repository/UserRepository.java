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
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository /* 팀 코딩 표준 가이드: DAO 인터페이스에 @Repository 명시 필수 */
public interface UserRepository extends JpaRepository<User, String> {
    Optional<User> findByLoginId(String loginId);

    /* 대소문자만 다른 것까지 같은 아이디로 보고 센다. 가입과 아이디 중복 확인에서만 쓰고, 넘기는 값은 소문자로 맞춘 것이다.
       전에 만든 아이디에는 대문자가 있을 수 있고 대소문자만 다른 계정이 둘 이상일 수 있어 하나를 찾지 않고 센다 */
    @Query("select count(u) from User u where lower(u.loginId) = :lowerLoginId")
    long countByLowerLoginId(@Param("lowerLoginId") String lowerLoginId);

    /* 관리자 회원 목록 검색: 로그인 ID 또는 닉네임 포함 (B-9) */
    Page<User> findByLoginIdContainingIgnoreCaseOrNicknameContainingIgnoreCase(String loginId, String nickname, Pageable pageable);

    long countByUseYn(String useYn);
    Optional<User> findByEmail(String email);

    /* 같은 이메일의 계정. 새 이메일은 앞뒤 공백 없이 소문자로 맞춘 값(OAuthEmailLink.normalize)으로 저장하지만 V9 전에 저장된 행은
       그대로이므로, DB에서 lower(btrim(email))를 자바가 맞춘 값과 견준다. 조건은 V9의 식 인덱스(uq_auth_users_email_lower)와
       같은 꼴이다(값이 있는 행만). 하나뿐인지는 부르는 쪽이 본다 */
    @Query("select u from User u where lower(function('btrim', u.email)) = :normalizedEmail "
            + "and function('btrim', u.email) <> ''")
    List<User> findAllByNormalizedEmail(@Param("normalizedEmail") String normalizedEmail);

    /* 소셜 로그인을 마치거나 연동을 더하는 동안 그 계정 행을 잠근다. 같은 계정에 동시에 오는 요청이 차례로 지나가게 한다 */
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select u from User u where u.id = :id")
    Optional<User> findByIdForUpdate(@Param("id") String id);

    /* 이미 이어진 소셜 계정으로 로그인할 때, 소셜 쪽이 확인했다고 알려 준 이메일이 저장된 이메일과 같으면 표식을 Y로 올린다.
       조건을 DB에서 한 번 더 본다: 아직 N이고, 쓰는 계정이고, 아이디·비밀번호 계정이 아니고, 저장된 이메일이 지금도 그 이메일이다
       (lower(btrim(email))를 자바가 맞춘 값과 견주고, 견줄 수 있는 이메일(OAuthEmailLink.comparable)인지도 본다). 이메일은 건드리지 않는다. 바뀐 행 수를 돌려준다 */
    @Modifying
    @Query("update User u set u.emailVerifiedYn = 'Y' "
            + "where u.id = :id and u.emailVerifiedYn = 'N' and u.useYn = 'Y' and u.status <> 'DELETED' "
            + "and u.authProvider <> :localProvider and lower(function('btrim', u.email)) = :normalizedEmail "
            + "and function('octet_length', u.email) = length(u.email)")
    int markEmailVerified(@Param("id") String id, @Param("normalizedEmail") String normalizedEmail,
                          @Param("localProvider") com.zemnnni.auth.domain.user.entity.AuthProvider localProvider);

    Optional<User> findByAuthProviderAndOauth2Id(com.zemnnni.auth.domain.user.entity.AuthProvider authProvider, String oauth2Id);

    /* 탈퇴 이벤트를 아직 보내지 못한 회원(오래된 탈퇴부터) */
    List<User> findTop100ByStatusAndWithdrawalSentYnOrderByWithdrawnDtAsc(String status, String withdrawalSentYn);
}
