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
import org.springframework.data.jpa.repository.JpaRepository;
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
    Optional<User> findByAuthProviderAndOauth2Id(com.zemnnni.auth.domain.user.entity.AuthProvider authProvider, String oauth2Id);

    /* 탈퇴 이벤트를 아직 보내지 못한 회원(오래된 탈퇴부터) */
    List<User> findTop100ByStatusAndWithdrawalSentYnOrderByWithdrawnDtAsc(String status, String withdrawalSentYn);
}
