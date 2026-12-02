/* ==========================================================================
   [myworld-auth] 회원 정보 처리 비즈니스 로직 클래스 (UserService.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.service;

import org.springframework.data.domain.Sort;
import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Page;
import com.zemnnni.common.response.PageResponse;
import com.zemnnni.auth.domain.user.dto.UserSummaryResponse;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import java.time.LocalDateTime;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.RoleCode;
import com.zemnnni.common.constants.Language;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;


/**
 * [UserService] 회원 계정 권한 정보 처리 핵심 비즈니스 로직 클래스.
 *
 * <p>이 클래스는 JPA DAO 레이어들과 직접 교신하며, 회원가입, 목록조회, 사용여부 반전, 
 * 등급 변경 및 강제 추방 등 플랫폼 핵심 계정 관리 처리를 수행합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
@Slf4j /* 로깅 사용 어노테이션 탑재 */
@Service
@Transactional(readOnly = true) /* 클래스 레벨 읽기전용 트랜잭션 최적화 */
public class UserService {

    /* 관리자 회원 목록 페이지 크기 상한 (B-9) */
    static final int MAX_PAGE_SIZE = 100;

    private final UserRepository userRepository;
    private final RoleRepository roleRepository;
    private final UserRoleRepository userRoleRepository;
    private final UserPreferenceRepository userPreferenceRepository;
    private final PasswordEncoder passwordEncoder;
    private final UserRoleResolver userRoleResolver;
    private final UserOauthRepository userOauthRepository;
    private final RefreshTokenRepository refreshTokenRepository;
    private final UserAppIconRepository userAppIconRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public UserService(UserRepository userRepository, RoleRepository roleRepository, UserRoleRepository userRoleRepository, UserPreferenceRepository userPreferenceRepository, PasswordEncoder passwordEncoder,
                       UserRoleResolver userRoleResolver, UserOauthRepository userOauthRepository,
                       RefreshTokenRepository refreshTokenRepository, UserAppIconRepository userAppIconRepository) {
        this.userRepository = userRepository;
        this.roleRepository = roleRepository;
        this.userRoleRepository = userRoleRepository;
        this.userPreferenceRepository = userPreferenceRepository;
        this.passwordEncoder = passwordEncoder;
        this.userRoleResolver = userRoleResolver;
        this.userOauthRepository = userOauthRepository;
        this.refreshTokenRepository = refreshTokenRepository;
        this.userAppIconRepository = userAppIconRepository;
    }

    /**
     * 회원 고유 식별 ID로 회원 상세 정보를 조회합니다.
     *
     * @param id 회원 고유 ID (ULID)
     * @return 가공 완료된 회원 상세 DTO 객체
     */
    public UserDetailResponse findUserById(final String id) {
        /* [클래스명] 접두사 기반 한글 로깅 표준 강제 */
        log.debug("[UserService] 회원 상세 정보 조회 프로세스 시작 - ID: {}", id);

        User user = userRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        String roleName = userRoleResolver.resolvePrimaryRole(user.getId());

        log.debug("[UserService] 회원 상세 정보 조회 성공 - ID: {}", id);
        return UserDetailResponse.of(user, roleName);
    }

    /**
     * 다른 마이크로서비스(plan 등)가 캘린더 멤버 별명 미설정 시 기본 표시명으로 쓰기 위해
     * 가입 시 등록된 계정 닉네임만 가볍게 조회한다. 없는 ID면 null.
     */
    public String findNicknameById(final String id) {
        return userRepository.findById(id).map(User::getNickname).orElse(null);
    }

    /**
     * 관리자 회원 목록을 페이지 단위로 조회합니다(최근 가입 순). keyword가 있으면 로그인 ID·닉네임 포함 검색 (B-9).
     *
     * @param page 0부터 시작하는 페이지 번호(음수는 0)
     * @param size 페이지 크기(1~MAX_PAGE_SIZE로 보정)
     * @param keyword 검색어(선택)
     * @return 역할이 채워진 회원 페이지
     */
    public PageResponse<UserDetailResponse> findUsers(final int page, final int size, final String keyword) {
        final Pageable pageable = PageRequest.of(Math.max(page, 0), Math.min(Math.max(size, 1), MAX_PAGE_SIZE),
                Sort.by(Sort.Direction.DESC, "createDt").and(Sort.by("id")));
        final Page<User> users = keyword == null || keyword.isBlank()
                ? userRepository.findAll(pageable)
                : userRepository.findByLoginIdContainingIgnoreCaseOrNicknameContainingIgnoreCase(keyword.trim(), keyword.trim(), pageable);
        log.debug("[UserService] 회원 목록 조회 - page: {}, size: {}, total: {}", pageable.getPageNumber(), pageable.getPageSize(), users.getTotalElements());
        return PageResponse.of(users, user -> UserDetailResponse.of(user, userRoleResolver.resolvePrimaryRole(user.getId())));
    }

    /**
     * 관리자 화면 집계: 전체·활성(use_yn = Y)·관리자 역할 계정 수.
     *
     * @return 계정 수 집계
     */
    public UserSummaryResponse getSummary() {
        final long admin = roleRepository.findByRoleName(RoleCode.ADMIN.dbName())
                .map(role -> userRoleRepository.countDistinctUsersByRoleId(role.getId()))
                .orElse(0L);
        return new UserSummaryResponse(userRepository.count(), userRepository.countByUseYn(YnUtils.Y), admin);
    }

    /**
     * 특정 로그인 ID가 이미 시스템 데이터베이스에 가입되어 있는지 판단합니다.
     *
     * @param loginId 검사 대상 로그인 ID
     * @return 가입되어 있으면 true, 존재하지 않으면 false
     */
    public boolean checkLoginIdExists(final String loginId) {
        log.debug("[UserService] 로그인 ID 중복 여부 확인 - loginId: {}", loginId);
        return userRepository.findByLoginId(loginId).isPresent();
    }


    /**
     * 신규 회원 가입 등록 프로세스를 집행합니다.
     *
     * @param loginId 가입 아이디
     * @param password 가입 비밀번호
     * @param nickname 유저 닉네임
     * @return 가입 완료된 회원 상세 DTO 객체
     */
    @Transactional /* 데이터 변경이 수반되는 개별 메소드에 @Transactional 단독 추가 */
    public UserDetailResponse registerUser(final String loginId, final String password, final String nickname) {
        log.debug("[UserService] 회원 가입 처리 시작 - loginId: {}, nickname: {}", loginId, nickname);

        userRepository.findByLoginId(loginId)
                .ifPresent(u -> { 
                    throw new ZemnnniException(AuthErrorCode.LOGIN_ID_DUPLICATED); 
                });

        /* 26자리 소문자 ULID를 직접 발행하여 엔티티에 기입 */
        User newUser = User.builder()
                .id(UlidUtils.generate())
                .loginId(loginId)
                .password(passwordEncoder.encode(password)) /* DelegatingPasswordEncoder 로 비밀번호 단방향 암호화 적재 */
                .nickname(nickname)
                .status("ACTIVE") /* 기본 활성 상태 */
                .useYn(YnUtils.Y) /* Boolean 배제: VARCHAR(1) Y/N */
                .build();

        User savedUser = userRepository.save(newUser);
        
        /* 회원 가입 시 기본 등급인 'USER' 등급(ROLE_USER)을 강제 바인딩 매핑 처리 */
        Role defaultRole = roleRepository.findByRoleName(RoleCode.USER.dbName())
                .orElseThrow(() -> new IllegalStateException("[UserService] 기본 ROLE_USER 권한이 데이터베이스에 존재하지 않습니다."));
        
        UserRole mapping = UserRole.builder()
                .id(UlidUtils.generate())
                .userId(savedUser.getId())
                .roleId(defaultRole.getId())
                .build();
        
        userRoleRepository.save(mapping);

        /* 회원 가입 시 기본 개인화 설정인 다크모드 미활성('N'), 한국어('ko')를 강제 생성 매핑 처리 */
        UserPreference pref = UserPreference.builder()
                .id(UlidUtils.generate())
                .userId(savedUser.getId())
                .darkModeYn(YnUtils.N)
                .language(Language.KOREAN.value())
                .build();
        
        userPreferenceRepository.save(pref);

        log.debug("[UserService] 회원 가입 및 기본 권한(USER) 매핑, 기본설정 완료 - ID: {}", savedUser.getId());
        return UserDetailResponse.of(savedUser, RoleCode.USER.value());
    }

    /**
     * 특정 회원의 인증서버 역할(Role)을 변경합니다 (USER ↔ ADMIN).
     * 인증서버 역할은 USER / ADMIN 두 가지만 존재하며,
     * 서비스별 등급(프리미엄 등)은 각 서비스 DB에서 별도 관리합니다.
     *
     * @param id 회원 고유 ID (ULID)
     * @param targetRole 변환 대상 권한명 (USER, ADMIN 중 하나)
     * @return 변경 완료된 회원 상세 DTO 객체
     */
    @Transactional
    public UserDetailResponse changeRole(final String id, final String targetRole) {
        log.debug("[UserService] 회원 권한 변환 - ID: {}, targetRole: {}", id, targetRole);

        if (!RoleCode.isValid(targetRole)) {
            throw new ZemnnniException(AuthErrorCode.ROLE_NOT_ALLOWED, targetRole);
        }

        User user = userRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        /* 전사 표준 규격에 맞게 접두사를 복구하여 권한 테이블 조회 */
        final String fullRoleName = "ROLE_" + targetRole.trim().toUpperCase();
        Role role = roleRepository.findByRoleName(fullRoleName)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.ROLE_NOT_FOUND, fullRoleName));

        /* 기존 유저 롤 매핑 데이터 삭제 */
        userRoleRepository.deleteByUserId(user.getId());

        /* 신규 유저 롤 매핑 등록 */
        UserRole newMapping = UserRole.builder()
                .id(UlidUtils.generate())
                .userId(user.getId())
                .roleId(role.getId())
                .build();
        userRoleRepository.save(newMapping);

        log.debug("[UserService] 회원 권한 등급 변환 성공 - ID: {}, 변경권한: {}", user.getId(), targetRole);
        return UserDetailResponse.of(user, targetRole.toUpperCase());
    }

    /**
     * 특정 회원의 사용여부 상태값(useYn)을 'Y' ➔ 'N', 또는 'N' ➔ 'Y'로 안전하게 반전(토글)합니다.
     *
     * @param id 회원 고유 ID (ULID)
     * @return 토글 완료된 회원 상세 DTO 객체
     */
    @Transactional
    public UserDetailResponse toggleStatus(final String id) {
        log.debug("[UserService] 회원 계정 사용여부(useYn) 토글 반전 가동 - ID: {}", id);

        User user = userRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        /* 'Y' 이면 'N'으로, 'N' 또는 null 이면 'Y'로 반전 처리 */
        final String currentYn = user.getUseYn();
        final String nextYn = YnUtils.toggle(currentYn);
        
        user.setUseYn(nextYn);
        
        userRepository.save(user);
        String roleName = userRoleResolver.resolvePrimaryRole(user.getId());

        log.debug("[UserService] 회원 계정 사용여부 반전 성공 - ID: {}, 이전상태: {}, 다음상태: {}", user.getId(), currentYn, nextYn);
        return UserDetailResponse.of(user, roleName);
    }

    /**
     * 유저 정보와 연동된 모든 권한 매핑 정보를 데이터베이스에서 완전 하드 딜리트(Hard Delete) 처리합니다.
     *
     * @param id 회원 고유 ID (ULID)
     */
    @Transactional
    public void deleteUser(final String id) {
        log.debug("[UserService] 회원 정보 물리 강제탈퇴(Hard Delete) 집행 - ID: {}", id);

        User user = userRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        /* 1. 회원에 딸린 행을 먼저 정리한다. 소셜 연동이 남으면 같은 소셜 계정으로 다시 로그인할 때 지워진 회원 ID로 연결된다 */
        userRoleRepository.deleteByUserId(user.getId());
        userOauthRepository.deleteAllByUserId(user.getId());
        refreshTokenRepository.deleteAllByUserId(user.getId());
        userPreferenceRepository.deleteAllByUserId(user.getId());
        userAppIconRepository.orphanAllByUserId(user.getId(), IconStatus.ACTIVE.value(), IconStatus.ORPHANED.value(), LocalDateTime.now());

        /* 2. 유저 테이블 원본 레코드 물리 삭제 집행 */
        userRepository.delete(user);

        log.info("[UserService] 회원 정보 및 권한 정보 DB 일괄 완전 삭제 성공 - ID: {}", id);
    }
}
