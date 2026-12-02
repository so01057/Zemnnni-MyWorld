package com.zemnnni.plan.global.util;

import java.security.SecureRandom;
import java.util.function.Predicate;

/**
 * @작성자 : zemnnni
 * @파일명 : InviteCodes
 * @작성일 : 2026-10-28
 * @설명 : 사람이 읽고 입력하는 초대 코드(캘린더 참여, 생리 주기 공유 연결) 생성. 8자, 혼동되는 0/O·1/I를 뺀 대문자·숫자 32종.
 *        이미 쓰는 코드인지는 도메인마다 기준이 달라(활성 여부 등) 호출하는 쪽이 판정 함수로 넘긴다.
 */
public final class InviteCodes {

    public static final int LENGTH = 8;
    static final String CHARS = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
    private static final SecureRandom RANDOM = new SecureRandom();

    private InviteCodes() {
    }

    /* inUse가 false인 코드가 나올 때까지 다시 만든다(32^8 공간이라 충돌은 드물다) */
    public static String generateUnique(final Predicate<String> inUse) {
        String code;
        do {
            code = random();
        } while (inUse.test(code));
        return code;
    }

    static String random() {
        final StringBuilder sb = new StringBuilder(LENGTH);
        for (int i = 0; i < LENGTH; i++) {
            sb.append(CHARS.charAt(RANDOM.nextInt(CHARS.length())));
        }
        return sb.toString();
    }
}
