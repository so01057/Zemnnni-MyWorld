package com.zemnnni.auth;

import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceUpdateRequest;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.service.UserPreferenceService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

@ExtendWith(MockitoExtension.class)
public class UserPreferenceServiceTest {

    @Mock
    private UserPreferenceRepository userPreferenceRepository;

    @InjectMocks
    private UserPreferenceService userPreferenceService;

    @Test
    @DisplayName("사용자 ID 기준 개인화 설정 조회 성공 검증")
    void getUserPreference_Success() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockPref = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("Y")
                .language("ko")
                .accentColor("#3172E0")
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.of(mockPref));

        /* when */
        UserPreferenceResponse response = userPreferenceService.getUserPreference(userId);

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getDarkModeYn()).isEqualTo("Y");
        assertThat(response.getLanguage()).isEqualTo("ko");
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
        verify(userPreferenceRepository, times(1)).findByUserId(userId);
    }

    @Test
    @DisplayName("개인화 설정이 존재하지 않을 시 기본값으로 생성 자동 기입 검증")
    void getUserPreference_GenerateDefault() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockSaved = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("N")
                .language("ko")
                .accentColor("#3172E0")
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.empty());
        given(userPreferenceRepository.save(any(UserPreference.class))).willReturn(mockSaved);

        /* when */
        UserPreferenceResponse response = userPreferenceService.getUserPreference(userId);

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getDarkModeYn()).isEqualTo("N");
        assertThat(response.getLanguage()).isEqualTo("ko");
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
        verify(userPreferenceRepository, times(1)).findByUserId(userId);
        verify(userPreferenceRepository, times(1)).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("accent_color 컬럼 추가 이전 기존 레코드(null) 조회 시 기본값 보정 검증")
    void getUserPreference_BackfillsMissingAccentColor() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockPref = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("N")
                .language("ko")
                .accentColor(null)
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.of(mockPref));
        given(userPreferenceRepository.save(any(UserPreference.class))).willAnswer(invocation -> invocation.getArgument(0));

        /* when */
        UserPreferenceResponse response = userPreferenceService.getUserPreference(userId);

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getAccentColor()).isEqualTo("#3172E0");
        verify(userPreferenceRepository, times(1)).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("사용자 다크모드/언어/포인트 컬러 설정 변경 성공 검증")
    void updateUserPreference_Success() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockPref = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("N")
                .language("ko")
                .accentColor("#3172E0")
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.of(mockPref));
        given(userPreferenceRepository.save(any(UserPreference.class))).willAnswer(invocation -> invocation.getArgument(0));

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest("Y", "en", "#f06595");

        /* when */
        UserPreferenceResponse response = userPreferenceService.updateUserPreference(userId, request);

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getDarkModeYn()).isEqualTo("Y");
        assertThat(response.getLanguage()).isEqualTo("en");
        assertThat(response.getAccentColor()).isEqualTo("#F06595");
        verify(userPreferenceRepository, times(1)).findByUserId(userId);
        verify(userPreferenceRepository, times(1)).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("다크모드 수정 값 오류 시 예외 발생 검증")
    void updateUserPreference_InvalidValue() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockPref = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("N")
                .language("ko")
                .accentColor("#3172E0")
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.of(mockPref));

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest("ABC", "ko", null);

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            userPreferenceService.updateUserPreference(userId, request);
        });

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.DARK_MODE_VALUE_INVALID);
        verify(userPreferenceRepository, times(1)).findByUserId(userId);
        verify(userPreferenceRepository, times(0)).save(any(UserPreference.class));
    }

    @Test
    @DisplayName("포인트 컬러 HEX 형식 오류 시 예외 발생 검증")
    void updateUserPreference_InvalidAccentColor() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        UserPreference mockPref = UserPreference.builder()
                .id("01pref15abcde1234567890efgh")
                .userId(userId)
                .darkModeYn("N")
                .language("ko")
                .accentColor("#3172E0")
                .build();

        given(userPreferenceRepository.findByUserId(userId)).willReturn(Optional.of(mockPref));

        UserPreferenceUpdateRequest request = new UserPreferenceUpdateRequest(null, null, "핑크색");

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            userPreferenceService.updateUserPreference(userId, request);
        });

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.ACCENT_COLOR_INVALID);
        verify(userPreferenceRepository, times(1)).findByUserId(userId);
        verify(userPreferenceRepository, times(0)).save(any(UserPreference.class));
    }
}
