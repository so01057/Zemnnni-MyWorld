package com.zemnnni.auth;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.code.repository.AuthCodeRepository;
import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceUpdateRequest;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.service.UserPreferenceService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import jakarta.persistence.EntityManager;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.mockito.ArgumentCaptor;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

@ExtendWith(MockitoExtension.class)
public class UserPreferenceServiceTest {

    private static final String USER_ID = "01hqp15abcde1234567890efgh";

    @Mock
    private UserPreferenceRepository userPreferenceRepository;

    @Mock
    private AuthCodeRepository authCodeRepository;

    @Mock
    private UserRowLock userRowLock;

    @Mock
    private EntityManager entityManager;

    @InjectMocks
    private UserPreferenceService userPreferenceService;

    private static UserPreference pref(final String themeModeCd, final String darkModeYn, final String accentColor) {
        return UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(USER_ID)
                .themeModeCd(themeModeCd)
                .darkModeYn(darkModeYn)
                .language("ko")
                .accentColor(accentColor)
                .build();
    }

    private void givenExisting(final UserPreference existing) {
        given(userPreferenceRepository.findByUserId(USER_ID)).willReturn(Optional.of(existing));
    }

    private void givenActiveUser() {
        given(userRowLock.lockActiveUser(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).build()));
    }

    private void givenSaveReturnsArgument() {
        given(userPreferenceRepository.save(any(UserPreference.class))).willAnswer(invocation -> invocation.getArgument(0));
    }

    private void givenThemeModeCodes() {
        given(authCodeRepository.existsByGroupCodeAndCodeAndUseYn(anyString(), anyString(), anyString()))
                .willAnswer(invocation -> "THEME_MODE".equals(invocation.getArgument(0))
                        && java.util.Set.of("SYSTEM", "LIGHT", "DARK").contains(invocation.getArgument(1))
                        && "Y".equals(invocation.getArgument(2)));
    }

    @Test
    @DisplayName("사용자 ID 기준 개인화 설정 조회 성공 검증")
    void getUserPreference_Success() {
        givenExisting(pref("DARK", "Y", "#3172E0"));

        UserPreferenceResponse response = userPreferenceService.getUserPreference(USER_ID);

        assertThat(response).isNotNull();
        assertThat(response.getThemeModeCd()).isEqualTo("DARK");
        assertThat(response.getDarkModeYn()).isEqualTo("Y");
        assertThat(response.getLanguage()).isEqualTo("ko");
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
        verify(userPreferenceRepository, times(1)).findByUserId(USER_ID);
        verifyNoInteractions(userRowLock);
    }

    @ParameterizedTest(name = "themeModeCd {0} → 응답 darkModeYn {1}")
    @CsvSource({"SYSTEM,N", "LIGHT,N", "DARK,Y"})
    @DisplayName("응답의 darkModeYn은 themeModeCd가 DARK일 때만 Y")
    void getUserPreference_DarkModeYnFollowsThemeMode(final String themeModeCd, final String expectedYn) {
        givenExisting(pref(themeModeCd, "N", "#3172E0"));

        UserPreferenceResponse response = userPreferenceService.getUserPreference(USER_ID);

        assertThat(response.getThemeModeCd()).isEqualTo(themeModeCd);
        assertThat(response.getDarkModeYn()).isEqualTo(expectedYn);
    }

    @Test
    @DisplayName("설정 수정의 길이·문자 검사")
    void updateUserPreference_TextShape() {
        givenActiveUser();
        givenExisting(pref("SYSTEM", "N", "#3172E0"));

        UserPreferenceUpdateRequest[] requests = {
                UserPreferenceUpdateRequest.builder().themeModeCd("DARK\u0000").build(),
                UserPreferenceUpdateRequest.builder().themeModeCd("D".repeat(51)).build(),
                UserPreferenceUpdateRequest.builder().language("k\u0000o").build(),
                UserPreferenceUpdateRequest.builder().language("k".repeat(11)).build()};
        for (UserPreferenceUpdateRequest request : requests) {
            ZemnnniException exception = assertThrows(ZemnnniException.class,
                    () -> userPreferenceService.updateUserPreference(USER_ID, request));
            assertThat(exception.getStatusCode().value()).isEqualTo(400);
            assertThat(exception.getErrorCode()).isIn(AuthErrorCode.FIELD_TOO_LONG, AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        verify(userPreferenceRepository, never()).save(any(UserPreference.class));
        verifyNoInteractions(authCodeRepository);
    }

    @Test
    @DisplayName("개인화 설정이 없으면 테마 SYSTEM, darkModeYn N 기본값으로 생성")
    void getUserPreference_GenerateDefault() {
        given(userPreferenceRepository.findByUserId(USER_ID)).willReturn(Optional.empty());
        given(userRowLock.lockActiveUser(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).build()));
        givenSaveReturnsArgument();

        UserPreferenceResponse response = userPreferenceService.getUserPreference(USER_ID);

        ArgumentCaptor<UserPreference> saved = ArgumentCaptor.forClass(UserPreference.class);
        verify(userPreferenceRepository, times(1)).save(saved.capture());
        assertThat(saved.getValue().getThemeModeCd()).isEqualTo("SYSTEM");
        assertThat(saved.getValue().getDarkModeYn()).isEqualTo("N");
        assertThat(response.getThemeModeCd()).isEqualTo("SYSTEM");
        assertThat(response.getDarkModeYn()).isEqualTo("N");
        assertThat(response.getLanguage()).isEqualTo("ko");
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
    }

    @Test
    @DisplayName("없거나 탈퇴한 회원의 설정은 만들지 않고 AUTH009")
    void getUserPreference_NoActiveUser() {
        given(userPreferenceRepository.findByUserId(USER_ID)).willReturn(Optional.empty());
        given(userRowLock.lockActiveUser(USER_ID)).willReturn(Optional.empty());

        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> userPreferenceService.getUserPreference(USER_ID));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.USER_NOT_FOUND);
        verify(userPreferenceRepository, never()).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("없거나 탈퇴한 회원의 설정은 고치지 않고 AUTH009")
    void updateUserPreference_NoActiveUser() {
        given(userRowLock.lockActiveUser(USER_ID)).willReturn(Optional.empty());

        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> userPreferenceService.updateUserPreference(
                USER_ID, new UserPreferenceUpdateRequest(null, "en", null, null)));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.USER_NOT_FOUND);
        verifyNoInteractions(userPreferenceRepository);
    }

    @Test
    @DisplayName("accent_color 컬럼 추가 이전 기존 레코드(null) 조회 시 기본값 보정 검증")
    void getUserPreference_BackfillsMissingAccentColor() {
        givenExisting(pref("SYSTEM", "N", null));
        givenActiveUser();
        givenSaveReturnsArgument();

        UserPreferenceResponse response = userPreferenceService.getUserPreference(USER_ID);

        assertThat(response).isNotNull();
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
        verify(userPreferenceRepository, times(1)).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("사용자 다크모드/언어/포인트 컬러 설정 변경 성공 검증")
    void updateUserPreference_Success() {
        givenActiveUser();
        givenExisting(pref("SYSTEM", "N", "#3172E0"));
        givenSaveReturnsArgument();

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest("Y", "en", "#f06595", null);

        UserPreferenceResponse response = userPreferenceService.updateUserPreference(USER_ID, request);

        assertThat(response).isNotNull();
        assertThat(response.getThemeModeCd()).isEqualTo("DARK");
        assertThat(response.getDarkModeYn()).isEqualTo("Y");
        assertThat(response.getLanguage()).isEqualTo("en");
        assertThat(response.getAccentColor()).isEqualTo("#F06595");
        verify(userPreferenceRepository, times(1)).findByUserId(USER_ID);
        verify(userPreferenceRepository, times(1)).save(any(UserPreference.class));
    }

    @ParameterizedTest(name = "themeModeCd {0} → 저장 {1}, darkModeYn {2}")
    @CsvSource({"SYSTEM,SYSTEM,N", "light,LIGHT,N", "' DARK ',DARK,Y"})
    @DisplayName("themeModeCd로 테마를 바꾸면 dark_mode_yn도 함께 맞춘다")
    void updateUserPreference_ThemeModeCd(final String requested, final String expectedCd, final String expectedYn) {
        givenActiveUser();
        UserPreference existing = pref("SYSTEM", "N", "#3172E0");
        givenExisting(existing);
        givenSaveReturnsArgument();
        givenThemeModeCodes();

        UserPreferenceResponse response = userPreferenceService.updateUserPreference(USER_ID,
                new UserPreferenceUpdateRequest(null, null, null, requested));

        assertThat(response.getThemeModeCd()).isEqualTo(expectedCd);
        assertThat(response.getDarkModeYn()).isEqualTo(expectedYn);
        assertThat(existing.getThemeModeCd()).isEqualTo(expectedCd);
        assertThat(existing.getDarkModeYn()).isEqualTo(expectedYn);
    }

    @ParameterizedTest(name = "darkModeYn {0}만 오면 → {1}")
    @CsvSource({"Y,DARK,Y", "N,LIGHT,N", "n,LIGHT,N"})
    @DisplayName("darkModeYn만 온 요청은 Y → DARK, N → LIGHT")
    void updateUserPreference_DarkModeYnOnly(final String requestedYn, final String expectedCd, final String expectedYn) {
        givenActiveUser();
        UserPreference existing = pref("SYSTEM", "N", "#3172E0");
        givenExisting(existing);
        givenSaveReturnsArgument();

        UserPreferenceResponse response = userPreferenceService.updateUserPreference(USER_ID,
                new UserPreferenceUpdateRequest(requestedYn, null, null, null));

        assertThat(response.getThemeModeCd()).isEqualTo(expectedCd);
        assertThat(response.getDarkModeYn()).isEqualTo(expectedYn);
        assertThat(existing.getDarkModeYn()).isEqualTo(expectedYn);
        verify(authCodeRepository, never()).existsByGroupCodeAndCodeAndUseYn(anyString(), anyString(), anyString());
    }

    @Test
    @DisplayName("themeModeCd와 darkModeYn이 함께 오면 themeModeCd가 이긴다")
    void updateUserPreference_ThemeModeCdWinsOverDarkModeYn() {
        givenActiveUser();
        givenExisting(pref("DARK", "Y", "#3172E0"));
        givenSaveReturnsArgument();
        givenThemeModeCodes();

        UserPreferenceResponse response = userPreferenceService.updateUserPreference(USER_ID,
                new UserPreferenceUpdateRequest("Y", null, null, "SYSTEM"));

        assertThat(response.getThemeModeCd()).isEqualTo("SYSTEM");
        assertThat(response.getDarkModeYn()).isEqualTo("N");
    }

    @Test
    @DisplayName("코드 테이블에 없는 themeModeCd는 AUTH043")
    void updateUserPreference_InvalidThemeModeCd() {
        givenActiveUser();
        givenExisting(pref("SYSTEM", "N", "#3172E0"));
        givenThemeModeCodes();

        ZemnnniException exception = assertThrows(ZemnnniException.class, () ->
                userPreferenceService.updateUserPreference(USER_ID, new UserPreferenceUpdateRequest(null, null, null, "AUTO")));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.THEME_MODE_VALUE_INVALID);
        verify(userPreferenceRepository, never()).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("다크모드 수정 값 오류 시 예외 발생 검증")
    void updateUserPreference_InvalidValue() {
        givenActiveUser();
        givenExisting(pref("SYSTEM", "N", "#3172E0"));

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest("ABC", "ko", null, null);

        ZemnnniException exception = assertThrows(ZemnnniException.class, () ->
                userPreferenceService.updateUserPreference(USER_ID, request));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.DARK_MODE_VALUE_INVALID);
        verify(userPreferenceRepository, times(1)).findByUserId(USER_ID);
        verify(userPreferenceRepository, never()).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("포인트 컬러 HEX 형식 오류 시 예외 발생 검증")
    void updateUserPreference_InvalidAccentColor() {
        givenActiveUser();
        givenExisting(pref("SYSTEM", "N", "#3172E0"));

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest(null, null, "핑크색", null);

        ZemnnniException exception = assertThrows(ZemnnniException.class, () ->
                userPreferenceService.updateUserPreference(USER_ID, request));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.ACCENT_COLOR_INVALID);
        verify(userPreferenceRepository, times(1)).findByUserId(USER_ID);
        verify(userPreferenceRepository, never()).save(any(UserPreference.class));
    }
}
