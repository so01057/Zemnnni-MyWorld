package com.zemnnni.gateway.filter;

import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayRequestPaths
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이가 받지 않는 경로 모양을 가려낸다. 점 조각(. 과 ..), 겹친 빗금, 인코딩된 빗금·점·역빗금(%2f, %2e, %5c),
 *        NUL(%00), 세미콜론(; 과 %3b), 디코드한 뒤에도 남는 퍼센트(%25)가 든 경로다. 디코드하지 않은 경로(raw path)를 넣는다.
 *        JwtAuthorizationFilter가 이런 경로를 400으로 거절한 뒤, 디코드한 경로로 공개 여부를 판정한다.
 */
public final class GatewayRequestPaths {

    private static final Pattern ENCODED_REJECTED = Pattern.compile("%(?:2[fFeE5]|3[bB]|5[cC]|00)");

    private GatewayRequestPaths() {
    }

    public static boolean isRejected(final String rawPath) {
        if (rawPath == null || rawPath.isEmpty()) {
            return false;
        }
        if (rawPath.indexOf('\\') >= 0 || rawPath.indexOf('\0') >= 0 || rawPath.indexOf(';') >= 0 || rawPath.contains("//")
                || ENCODED_REJECTED.matcher(rawPath).find()) {
            return true;
        }
        for (String segment : rawPath.split("/", -1)) {
            if (".".equals(segment) || "..".equals(segment)) {
                return true;
            }
        }
        return false;
    }
}
