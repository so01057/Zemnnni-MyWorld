/**
 * @작성자 : zemnnni
 * @파일명 : OAuthEmailLink
 * @작성일 : 2026-12-25
 * @설명 : 같은 이메일의 다른 소셜 계정을 통합계정에 이을 때 쓰는 공통 규칙 (T-66b).
 *         대기 정보를 만들 때(CustomOAuth2UserService)와 실제로 이을 때(OAuthPendingService) 같은 규칙을 본다.
 */
package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.common.util.YnUtils;

import java.util.Locale;

public final class OAuthEmailLink {

    private OAuthEmailLink() {
    }

    /* 이메일 비교용 값: 앞뒤 공백을 떼고 소문자로 맞춘다. 점·더하기 주소 같은 변형은 다른 이메일이다. 저장에는 쓰지 않는다 */
    public static String normalize(final String email) {
        return email == null ? "" : email.trim().toLowerCase(Locale.ROOT);
    }

    public static boolean sameEmail(final String left, final String right) {
        String normalized = normalize(left);
        return !normalized.isEmpty() && normalized.equals(normalize(right));
    }

    /* 계정 쪽 조건: 쓰는 계정이고(탈퇴·정지 아님), 저장된 이메일이 "소셜 쪽이 확인한 이메일"로 저장된 것이다.
       이메일 칸이 채워져 있어도 표식이 없으면(옛 계정, 아이디·비밀번호 계정) 대상이 아니다 */
    public static boolean accountAllowsLink(final User user) {
        return isUsable(user)
                && YnUtils.Y.equals(user.getEmailVerifiedYn())
                && !normalize(user.getEmail()).isEmpty();
    }

    public static boolean isUsable(final User user) {
        return YnUtils.Y.equals(user.getUseYn()) && !UserWithdrawalService.STATUS_DELETED.equals(user.getStatus());
    }
}
