package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.dto.UserSummaryResponse;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.response.PageResponse;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.domain.PageImpl;
import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.Sort;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : UserServicePagingTest
 * @작성일 : 2026-12-02
 * @설명 : 관리자 회원 목록의 페이지 크기 보정·검색 분기·최근 가입 순 정렬, 계정 수 집계 검증 (B-9)
 */
@ExtendWith(MockitoExtension.class)
class UserServicePagingTest {

    @Mock
    private UserRepository userRepository;

    @Mock
    private RoleRepository roleRepository;

    @Mock
    private UserRoleRepository userRoleRepository;

    @Mock
    private UserPreferenceRepository userPreferenceRepository;

    @Mock
    private PasswordEncoder passwordEncoder;

    @Mock
    private UserRoleResolver userRoleResolver;

    @Mock private UserRowLock userRowLock;
    @Mock private LastAdminGuard lastAdminGuard;
    @Mock private LogoutTimeRecorder logoutTimeRecorder;
    @Mock private ApiKeyService apiKeyService;

    private UserService service;

    @BeforeEach
    void setUp() {
        service = new UserService(userRepository, roleRepository, userRoleRepository, userPreferenceRepository,
                passwordEncoder, userRoleResolver, userRowLock, lastAdminGuard, logoutTimeRecorder, apiKeyService);
    }

    @Test
    @DisplayName("키워드가 없으면 전체를, 페이지 크기는 100으로, 음수 페이지는 0으로 보정하고 최근 가입 순으로 조회한다")
    void clampsPageAndSortsNewestFirst() {
        /* given */
        User user = User.builder().id("01hqp15user000000000000000").loginId("u1").nickname("하나").useYn("Y").build();
        given(userRepository.findAll(any(Pageable.class))).willReturn(new PageImpl<>(List.of(user)));
        given(userRoleResolver.resolvePrimaryRole(user.getId())).willReturn("ADMIN");

        /* when */
        PageResponse<UserDetailResponse> result = service.findUsers(-3, 1000, "  ");

        /* then */
        ArgumentCaptor<Pageable> captor = ArgumentCaptor.forClass(Pageable.class);
        verify(userRepository).findAll(captor.capture());
        assertThat(captor.getValue().getPageNumber()).isZero();
        assertThat(captor.getValue().getPageSize()).isEqualTo(100);
        assertThat(captor.getValue().getSort().getOrderFor("createDt").getDirection()).isEqualTo(Sort.Direction.DESC);
        assertThat(result.getItems()).extracting(UserDetailResponse::getRole).containsExactly("ADMIN");
    }

    @Test
    @DisplayName("키워드가 있으면 앞뒤 공백을 빼고 로그인 ID·닉네임으로 검색한다")
    void keywordSearchesLoginIdAndNickname() {
        /* given */
        given(userRepository.findByLoginIdContainingIgnoreCaseOrNicknameContainingIgnoreCase(eq("kim"), eq("kim"), any(Pageable.class)))
                .willReturn(new PageImpl<>(List.of()));

        /* when */
        PageResponse<UserDetailResponse> result = service.findUsers(0, 20, " kim ");

        /* then */
        assertThat(result.getItems()).isEmpty();
        assertThat(result.isHasNext()).isFalse();
    }

    @Test
    @DisplayName("집계는 전체·활성(Y)·관리자 역할을 가진 회원 수를 돌려준다")
    void summaryCountsTotalsActiveAndAdmins() {
        /* given */
        given(userRepository.count()).willReturn(10L);
        given(userRepository.countByUseYn(YnUtils.Y)).willReturn(8L);
        given(roleRepository.findByRoleName("ROLE_ADMIN")).willReturn(Optional.of(Role.builder().id("01hqp15roleadmin0000000000").roleName("ROLE_ADMIN").build()));
        given(userRoleRepository.countDistinctUsersByRoleId("01hqp15roleadmin0000000000")).willReturn(2L);

        /* when */
        UserSummaryResponse summary = service.getSummary();

        /* then */
        assertThat(summary.getTotal()).isEqualTo(10);
        assertThat(summary.getActive()).isEqualTo(8);
        assertThat(summary.getAdmin()).isEqualTo(2);
    }
}
