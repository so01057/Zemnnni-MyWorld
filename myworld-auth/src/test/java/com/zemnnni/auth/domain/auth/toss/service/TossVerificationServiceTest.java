package com.zemnnni.auth.domain.auth.toss.service;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.entity.TossVerification;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.springframework.transaction.PlatformTransactionManager;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : TossVerificationServiceTest
 * @작성일 : 2026-12-25
 * @설명 : 본인 확인 요청의 사용자 검사와 값 검사(T-82a). 바깥 호출은 하지 않는다. 값은 모두 지어낸 것이다.
 */
@ExtendWith(MockitoExtension.class)
class TossVerificationServiceTest {

    private static final String VERIFICATION_ID = "iv-t82";

    @Mock private TossVerificationRepository verificationRepository;
    @Mock private UserRepository userRepository;
    @Mock private UserRowLock userRowLock;
    @Mock private PlatformTransactionManager transactionManager;

    private TossVerificationService service;
    private String ownerId;
    private String otherId;

    @BeforeEach
    void setUp() {
        service = new TossVerificationService(verificationRepository, userRepository, userRowLock, transactionManager, "");
        ownerId = UlidUtils.generate();
        otherId = UlidUtils.generate();
    }

    private void givenRow(final String userId, final String status) {
        given(verificationRepository.findByVerificationId(VERIFICATION_ID)).willReturn(Optional.of(TossVerification.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .verificationId(VERIFICATION_ID)
                .status(status)
                .build()));
    }

    private void assertCode(final String userId, final AuthErrorCode expected) {
        assertThatThrownBy(() -> service.confirmVerification(VERIFICATION_ID, userId))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    @Test
    @DisplayName("본인 확인 요청의 사용자 검사")
    void confirmChecksUser() {
        for (String status : new String[] {"REQUESTED", "DONE", "FAILED"}) {
            givenRow(ownerId, status);
            assertCode(otherId, AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND);
            assertCode(null, AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND);

            givenRow(null, status);
            assertCode(otherId, AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND);
        }
        verify(verificationRepository, never()).save(any());
        verifyNoInteractions(userRepository);
    }

    @Test
    @DisplayName("요청한 사용자의 인증 행은 그대로 처리한다")
    void confirmByOwnerProceeds() {
        givenRow(ownerId, "DONE");
        assertCode(ownerId, AuthErrorCode.TOSS_ALREADY_COMPLETED);

        givenRow(null, "DONE");
        assertCode(null, AuthErrorCode.TOSS_ALREADY_COMPLETED);
    }

    @Test
    @DisplayName("본인 확인 요청의 길이·문자 검사")
    void valueShape() {
        assertThatThrownBy(() -> service.confirmVerification("i".repeat(101), ownerId))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_TOO_LONG);
        assertThatThrownBy(() -> service.confirmVerification("iv\u0000", ownerId))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertThatThrownBy(() -> service.requestVerification(ownerId, "https://example.com/" + "c".repeat(500)))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_TOO_LONG);
        assertThatThrownBy(() -> service.requestVerification(ownerId, "https://example.com/\u0000"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        verifyNoInteractions(verificationRepository, userRepository);
    }
}
