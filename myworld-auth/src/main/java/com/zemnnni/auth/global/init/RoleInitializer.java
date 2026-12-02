/* ==========================================================================
   [myworld-auth] 전사 공통 Role 초기화 엔진 클래스 (RoleInitializer.java) - 폐지됨
   ==========================================================================
   작성자 : jaemin.shin 스타일 연동 모듈
   작성일 : 2026-06-02
   설명 : 7차 마일스톤 CORS & SQL 마이그레이션 이관 설계 완수에 따라,
          기초 데이터 적재 로직이 'src/main/resources/data.sql'로 전격 격리 이관되었습니다.
          이에 따라 본 자바 기반 초기화 CommandLineRunner 엔진은 무력화 폐지되었습니다.
          (스프링 빈 @Component 어노테이션 전격 제거 완료)
   ========================================================================== */

package com.zemnnni.auth.global.init;

/* 본 클래스는 전사 데이터 마이그레이션 data.sql 통제 정책에 의해 더 이상 가동되지 않습니다. */
public final class RoleInitializer {
    private RoleInitializer() {
        /* 인스턴스화 방지 */
    }
}
