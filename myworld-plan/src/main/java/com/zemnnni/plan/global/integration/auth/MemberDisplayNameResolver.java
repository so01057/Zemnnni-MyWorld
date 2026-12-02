/**
 * @작성자 : jaemin.shin
 * @파일명 : MemberDisplayNameResolver
 * @작성일 : 2026-07-22
 * @설명 : 캘린더 멤버 표시명 결정 규칙을 한 곳에 모은다 - 이 캘린더에서 별명을 설정했으면 그걸,
 *         아니면 가입 시 등록한 계정 닉네임을, 그마저 조회 실패하면 ULID 꼬리 4자 기반 대체 표시명을 쓴다.
 *         멤버 목록/담당자 선택/생리 주기 공유 화면이 전부 이 규칙 하나를 공유한다.
 */
package com.zemnnni.plan.global.integration.auth;

import org.springframework.stereotype.Component;

@Component
public class MemberDisplayNameResolver {

    private final AuthUserClient authUserClient;

    public MemberDisplayNameResolver(AuthUserClient authUserClient) {
        this.authUserClient = authUserClient;
    }

    public String resolve(final String userId, final String calendarNickname) {
        if (calendarNickname != null && !calendarNickname.isBlank()) {
            return calendarNickname;
        }
        return authUserClient.findNickname(userId).orElseGet(() -> {
            final String tail = userId.length() > 4 ? userId.substring(userId.length() - 4) : userId;
            return "멤버 " + tail.toUpperCase();
        });
    }
}
