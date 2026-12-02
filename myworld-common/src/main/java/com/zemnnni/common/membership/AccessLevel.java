package com.zemnnni.common.membership;

/**
 * 엔드포인트 접근 레벨 열거형.
 * 낮은 순서(PUBLIC)일수록 제한이 없고, 높을수록 더 많은 자격이 필요하다.
 */
public enum AccessLevel {

    /* 누구나 접근 가능 (비로그인 포함) */
    PUBLIC(0),

    /* 통합회원(로그인)이면 접근 가능 */
    AUTHENTICATED(1),

    /* 해당 서비스에 정회원 가입 완료한 통합회원만 접근 가능 */
    SERVICE_MEMBER(2),

    /* 서비스 정의 등급 — 서비스 grade_master 우선순위로 판단, 정책의 required_grade 참조 (JWT role 무관) */
    SERVICE_GRADE(3),

    /* ADMIN 등급만 접근 가능 */
    ADMIN(4);

    private final int order;

    AccessLevel(int order) {
        this.order = order;
    }

    public int getOrder() {
        return order;
    }

    public boolean isAtLeast(AccessLevel required) {
        return this.order >= required.order;
    }
}
