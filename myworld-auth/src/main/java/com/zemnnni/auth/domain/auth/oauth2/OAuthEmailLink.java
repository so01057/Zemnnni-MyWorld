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

    /* auth_users.email 칸의 길이 */
    public static final int EMAIL_MAX_LENGTH = 100;

    /* 잇기·로그인 확인을 거절한 까닭. 로그에 이 이름만 남긴다(응답은 까닭을 가리지 않는다) */
    public enum Reject {
        PROVIDER_EMAIL_UNVERIFIED,
        EMAIL_NOT_COMPARABLE,
        EMAIL_NOT_UNIQUE,
        ACCOUNT_NOT_FOUND,
        ACCOUNT_DISABLED,
        ACCOUNT_EMAIL_UNVERIFIED,
        EMAIL_MISMATCH,
        PROVIDER_ALREADY_LINKED,
        SOCIAL_ACCOUNT_ALREADY_LINKED,
        LINK_NOT_FOUND,
        EMAIL_IN_USE
    }

    private OAuthEmailLink() {
    }

    /* 이메일을 저장하고 견줄 때 쓰는 값: 앞뒤 공백을 떼고 소문자(Locale.ROOT)로 맞춘다. 점·더하기 주소 같은 변형은 다른 이메일이다.
       새로 저장하는 이메일은 이 값이고, 조회는 DB의 lower(btrim(email))가 이 값과 같은지로 본다(V9 전에 저장된 행은 바꾸지 않는다) */
    public static String normalize(final String email) {
        return email == null ? "" : email.trim().toLowerCase(Locale.ROOT);
    }

    /* 견줄 수 있는 이메일인지(제어 문자가 없는 ASCII). 맞추기(normalize) 전의 값으로 본다. 아니면 잇지도, 새로 저장하지도, 확인 표식을 올리지도 않는다.
       빈 값은 여기서 거르지 않는다(이메일이 없는 소셜 계정은 따로 다룬다) */
    public static boolean comparable(final String email) {
        return email == null || email.chars().allMatch(c -> c < 0x80 && !Character.isISOControl(c));
    }

    /* 맞춘 값이 이메일 칸에 들어가지 않는 길이인지 */
    public static boolean tooLong(final String email) {
        return normalize(email).length() > EMAIL_MAX_LENGTH;
    }

    /* 양쪽 다 견줄 수 있는 이메일이고 맞춘 값이 같을 때만 참이다 */
    public static boolean sameEmail(final String left, final String right) {
        if (!comparable(left) || !comparable(right)) {
            return false;
        }
        String normalized = normalize(left);
        return !normalized.isEmpty() && normalized.equals(normalize(right));
    }

    /* 계정 쪽 조건: 쓰는 계정이고(탈퇴·정지 아님), 저장된 이메일이 "소셜 쪽이 확인한 이메일"로 저장된 것이고, 견줄 수 있는 이메일이다.
       이메일 칸이 채워져 있어도 표식이 없으면(옛 계정, 아이디·비밀번호 계정) 대상이 아니다.
       조건이 맞지 않는 까닭을 돌려주고, 맞으면 null */
    public static Reject accountRejection(final User user) {
        if (!isUsable(user)) {
            return Reject.ACCOUNT_DISABLED;
        }
        if (!YnUtils.Y.equals(user.getEmailVerifiedYn()) || normalize(user.getEmail()).isEmpty()) {
            return Reject.ACCOUNT_EMAIL_UNVERIFIED;
        }
        if (!comparable(user.getEmail())) {
            return Reject.EMAIL_NOT_COMPARABLE;
        }
        return null;
    }

    public static boolean isUsable(final User user) {
        return YnUtils.Y.equals(user.getUseYn()) && !UserWithdrawalService.STATUS_DELETED.equals(user.getStatus());
    }
}
