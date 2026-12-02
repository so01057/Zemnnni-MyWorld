/**
 * @작성자 : jaemin.shin
 * @파일명 : QuerydslConfig
 * @작성일 : 2026-06-02
 * @설명 : Querydsl의 타입 세이프 조회를 지원하는 JPAQueryFactory 빈 설정 구성 클래스
 */
package com.zemnnni.auth.global.config;

import com.querydsl.jpa.impl.JPAQueryFactory;
import jakarta.persistence.EntityManager;
import jakarta.persistence.PersistenceContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class QuerydslConfig {

    @PersistenceContext
    private EntityManager entityManager;

    /**
     * JPAQueryFactory를 글로벌 빈으로 등록하여, 각 Custom DAO 구현체에서 생성자 주입 방식으로 
     * 깔끔하게 자동 주입받아 사용할 수 있도록 처리합니다.
     */
    @Bean
    public JPAQueryFactory jpaQueryFactory() {
        return new JPAQueryFactory(entityManager);
    }
}
