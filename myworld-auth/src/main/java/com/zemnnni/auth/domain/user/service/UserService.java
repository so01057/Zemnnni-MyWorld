/* ==========================================================================
   [myworld-auth] 회원 정보 처리 비즈니스 로직 클래스 (UserService.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.service;

import org.springframework.data.domain.Sort;
import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Page;
import com.zemnnni.common.response.PageResponse;
import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.dto.UserSummaryResponse;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.code.ThemeModeCode;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.exception.ViolatedConstraint;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.auth.RoleCode;
import com.zemnnni.common.constants.Language;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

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

    /* 글자 값의 길이. 아이디는 새로 만들 때의 길이(칸은 50자이고 전에 만든 아이디는 그대로 쓴다), 닉네임은 칸 길이와 같다 */
    static final int LOGIN_ID_MIN_LENGTH = 4;
    static final int LOGIN_ID_MAX_LENGTH = 30;
    static final int NICKNAME_MAX_LENGTH = 50;
    static final int PASSWORD_MAX_LENGTH = 200;
    static final int KEYWORD_MAX_LENGTH = 50;

    /* auth_users.login_id의 unique 제약 이름 (V3 마이그레이션) */
    static final String LOGIN_ID_UNIQUE_CONSTRAINT = "uq_auth_users_login_id";

    private final UserRepository userRepository;
    private final RoleRepository roleRepository;
    private final UserRoleRepository userRoleRepository;
    private final UserPreferenceRepository userPreferenceRepository;
    private final PasswordEncoder passwordEncoder;
    private final UserRoleResolver userRoleResolver;
    private final UserRowLock userRowLock;
    private final LastAdminGuard lastAdminGuard;
    private final LogoutTimeRecorder logoutTimeRecorder;
    private final ApiKeyService apiKeyService;

    /* 수동 생성자 주입 강제 표준 준수 */
    public UserService(UserRepository userRepository, RoleRepository roleRepository, UserRoleRepository userRoleRepository, UserPreferenceRepository userPreferenceRepository, PasswordEncoder passwordEncoder,
                       UserRoleResolver userRoleResolver, UserRowLock userRowLock, LastAdminGuard lastAdminGuard,
                       LogoutTimeRecorder logoutTimeRecorder, ApiKeyService apiKeyService) {
        this.userRepository = userRepository;
        this.roleRepository = roleRepository;
        this.userRoleRepository = userRoleRepository;
        this.userPreferenceRepository = userPreferenceRepository;
        this.passwordEncoder = passwordEncoder;
        this.userRoleResolver = userRoleResolver;
        this.userRowLock = userRowLock;
        this.lastAdminGuard = lastAdminGuard;
        this.logoutTimeRecorder = logoutTimeRecorder;
        this.apiKeyService = apiKeyService;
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
        InputText.check(keyword, "검색어", KEYWORD_MAX_LENGTH);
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
     * 특정 로그인 ID가 이미 시스템 데이터베이스에 가입되어 있는지 판단합니다. 대소문자만 다른 것도 같은 아이디로 보고,
     * 새 아이디로 쓸 수 없는 값은 가입과 같은 오류로 거절합니다.
     *
     * @param loginId 검사 대상 로그인 ID
     * @return 가입되어 있으면 true, 존재하지 않으면 false
     */
    public boolean checkLoginIdExists(final String loginId) {
        requireText(loginId, "아이디");
        final String newLoginId = InputText.newLoginId(loginId, LOGIN_ID_MIN_LENGTH, LOGIN_ID_MAX_LENGTH);
        log.debug("[UserService] 로그인 ID 중복 여부 확인 - loginId: {}", newLoginId);
        return userRepository.countByLowerLoginId(newLoginId) > 0;
    }


    /**
     * 신규 회원 가입 등록 프로세스를 집행합니다.
     *
     * @param loginId 가입 아이디 (소문자로 바꿔 저장)
     * @param password 가입 비밀번호
     * @param nickname 유저 닉네임
     * @return 가입 완료된 회원 상세 DTO 객체
     */
    @Transactional /* 데이터 변경이 수반되는 개별 메소드에 @Transactional 단독 추가 */
    public UserDetailResponse registerUser(final String loginId, final String password, final String nickname) {
        requireText(loginId, "아이디");
        requireText(password, "비밀번호");
        final String savedNickname = InputText.nickname(nickname, NICKNAME_MAX_LENGTH);
        final String savedLoginId = InputText.newLoginId(loginId, LOGIN_ID_MIN_LENGTH, LOGIN_ID_MAX_LENGTH);
        InputText.check(password, "비밀번호", PASSWORD_MAX_LENGTH);
        log.debug("[UserService] 회원 가입 처리 시작 - loginId: {}, nickname: {}", savedLoginId, savedNickname);

        if (userRepository.countByLowerLoginId(savedLoginId) > 0) {
            throw new ZemnnniException(AuthErrorCode.LOGIN_ID_DUPLICATED);
        }

        /* 26자리 소문자 ULID를 직접 발행하여 엔티티에 기입 */
        User newUser = User.builder()
                .id(UlidUtils.generate())
                .loginId(savedLoginId)
                .password(passwordEncoder.encode(password)) /* DelegatingPasswordEncoder 로 비밀번호 단방향 암호화 적재 */
                .nickname(savedNickname)
                .status("ACTIVE") /* 기본 활성 상태 */
                .useYn(YnUtils.Y) /* Boolean 배제: VARCHAR(1) Y/N */
                .build();

        User savedUser = insertUser(newUser);

        /* 회원 가입 시 기본 등급인 'USER' 등급(ROLE_USER)을 강제 바인딩 매핑 처리 */
        Role defaultRole = roleRepository.findByRoleName(RoleCode.USER.dbName())
                .orElseThrow(() -> new IllegalStateException("[UserService] 기본 ROLE_USER 권한이 데이터베이스에 존재하지 않습니다."));
        
        UserRole mapping = UserRole.builder()
                .id(UlidUtils.generate())
                .userId(savedUser.getId())
                .roleId(defaultRole.getId())
                .build();
        
        userRoleRepository.save(mapping);

        /* 회원 가입 시 기본 개인화 설정: 테마는 기기 설정 따름(SYSTEM, 호환 컬럼 dark_mode_yn은 'N'), 한국어('ko') */
        UserPreference pref = UserPreference.builder()
                .id(UlidUtils.generate())
                .userId(savedUser.getId())
                .themeModeCd(ThemeModeCode.SYSTEM)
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
     * 사용자 행을 먼저 잠근다. 이미 탈퇴한 회원은 없는 회원과 같게 답한다.
     * 고른 역할의 행이 이미 있으면 그 행은 두고 나머지만 지운다.
     * 자기 계정의 역할과 마지막 남은 관리자의 역할은 바꿀 수 없다. 이미 가진 역할을 다시 고르는 것은 된다.
     * ADMIN에서 USER로 낮추면 커밋 전에 로그아웃 시각을 적어 바로 적용한다. 적지 못하면 바꾼 것도 되돌려진다.
     * refresh 토큰은 끊지 않아, 그 회원의 화면은 갱신으로 새 역할의 토큰을 받아 이어서 쓴다.
     *
     * @param id 회원 고유 ID (ULID)
     * @param targetRole 변환 대상 권한명 (USER, ADMIN 중 하나)
     * @param requesterId 요청한 관리자의 고유 ID
     * @return 변경 완료된 회원 상세 DTO 객체
     */
    @Transactional
    public UserDetailResponse changeRole(final String id, final String targetRole, final String requesterId) {
        log.debug("[UserService] 회원 권한 변환 - ID: {}, targetRole: {}", id, targetRole);

        if (!RoleCode.isValid(targetRole)) {
            throw new ZemnnniException(AuthErrorCode.ROLE_NOT_ALLOWED, targetRole);
        }

        final long lockStartedAt = System.nanoTime();
        User user = userRowLock.lockActiveUser(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        /* 전사 표준 규격에 맞게 접두사를 복구하여 권한 테이블 조회 */
        final String fullRoleName = "ROLE_" + targetRole.trim().toUpperCase();
        Role role = roleRepository.findByRoleName(fullRoleName)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.ROLE_NOT_FOUND, fullRoleName));

        final boolean wasAdmin = RoleCode.ADMIN.value().equals(userRoleResolver.resolvePrimaryRole(user.getId()));
        final boolean becomesAdmin = RoleCode.ADMIN.dbName().equals(fullRoleName);
        if (wasAdmin != becomesAdmin && user.getId().equals(requesterId)) {
            throw new ZemnnniException(AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);
        }
        final boolean demoted = wasAdmin && !becomesAdmin;
        if (demoted) {
            lastAdminGuard.requireAnotherAdmin(user, lockStartedAt);
        }

        replaceRoles(user.getId(), role.getId());
        if (demoted) {
            endIssuedAccessTokens(user.getId());
        }

        log.debug("[UserService] 회원 권한 등급 변환 성공 - ID: {}, 변경권한: {}", user.getId(), targetRole);
        return UserDetailResponse.of(user, targetRole.toUpperCase());
    }

    /**
     * 특정 회원의 사용여부 상태값(useYn)을 'Y' ➔ 'N', 또는 'N' ➔ 'Y'로 안전하게 반전(토글)합니다.
     * 사용자 행을 먼저 잠그고 잠근 뒤의 값을 뒤집는다. 이미 탈퇴한 회원은 없는 회원과 같게 답한다.
     * 자기 계정은 바꿀 수 없고, 마지막 남은 관리자는 끌 수 없다.
     * 끄면 커밋 전에 개인 API 키를 막고 로그아웃 시각을 적어 바로 적용한다. 하나라도 하지 못하면 바꾼 것도 되돌려진다.
     * 다시 켜면 개인 API 키는 다음 주기(ApiKeySyncScheduler)에 돌아온다.
     *
     * @param id 회원 고유 ID (ULID)
     * @param requesterId 요청한 관리자의 고유 ID
     * @return 토글 완료된 회원 상세 DTO 객체
     */
    @Transactional
    public UserDetailResponse toggleStatus(final String id, final String requesterId) {
        log.debug("[UserService] 회원 계정 사용여부(useYn) 토글 반전 가동 - ID: {}", id);

        if (id.equals(requesterId)) {
            throw new ZemnnniException(AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);
        }

        final long lockStartedAt = System.nanoTime();
        User user = userRowLock.lockActiveUser(id)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));

        /* 'Y' 이면 'N'으로, 'N' 또는 null 이면 'Y'로 반전 처리 */
        final String currentYn = user.getUseYn();
        final String nextYn = YnUtils.toggle(currentYn);
        final boolean disabled = YnUtils.N.equals(nextYn);
        if (disabled) {
            lastAdminGuard.requireAnotherAdmin(user, lockStartedAt);
        }

        user.setUseYn(nextYn);

        userRepository.save(user);
        if (disabled) {
            apiKeyService.blockKeysOfUser(user.getId());
            endIssuedAccessTokens(user.getId());
        }
        String roleName = userRoleResolver.resolvePrimaryRole(user.getId());

        log.debug("[UserService] 회원 계정 사용여부 반전 성공 - ID: {}, 이전상태: {}, 다음상태: {}", user.getId(), currentYn, nextYn);
        return UserDetailResponse.of(user, roleName);
    }

    /* 이미 나간 액세스 토큰을 끝낸다. 바꾼 것을 DB에 보낸 뒤 적으므로, 적지 못하면 예외로 끝나 트랜잭션이 되돌려진다 */
    private void endIssuedAccessTokens(final String userId) {
        userRepository.flush();
        logoutTimeRecorder.recordAndWaitForNextSecond(userId);
    }

    /* 고른 역할의 행 하나만 남긴다. 지우고 같은 역할을 다시 넣으면 넣기가 DB에 먼저 가서 unique 제약에 걸린다 */
    private void replaceRoles(final String userId, final String roleId) {
        final List<UserRole> current = userRoleRepository.findAllByUserId(userId);
        final List<UserRole> others = current.stream().filter(row -> !row.getRoleId().equals(roleId)).toList();
        userRoleRepository.deleteAll(others);
        if (others.size() == current.size()) {
            userRoleRepository.save(UserRole.builder()
                    .id(UlidUtils.generate())
                    .userId(userId)
                    .roleId(roleId)
                    .build());
        }
    }

    /* 위에서 같은 아이디가 없는 것을 보았어도, 같은 아이디의 가입이 동시에 오면 unique 제약에서 하나만 남는다.
       바로 flush해서 여기서 잡고, 이미 쓰는 아이디일 때와 같은 응답으로 바꾼다(트랜잭션은 되돌려진다).
       예외 문구에는 아이디가 들어 있어 로그에 남기지 않는다 */
    private User insertUser(final User user) {
        try {
            return userRepository.saveAndFlush(user);
        } catch (DataIntegrityViolationException e) {
            if (LOGIN_ID_UNIQUE_CONSTRAINT.equalsIgnoreCase(ViolatedConstraint.nameOf(e))) {
                log.info("[UserService] 같은 아이디의 가입이 먼저 끝나 가입을 거절");
                throw new ZemnnniException(AuthErrorCode.LOGIN_ID_DUPLICATED);
            }
            throw e;
        }
    }

    /* 없거나 비었거나 공백뿐인 값은 조회 전에 거절 */
    private static void requireText(final String value, final String field) {
        if (value == null || value.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.REQUIRED_FIELD_MISSING, field);
        }
    }
}
