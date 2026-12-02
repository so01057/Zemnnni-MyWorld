package com.zemnnni.common.audit;

import jakarta.persistence.EntityManagerFactory;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.data.auditing.DateTimeProvider;
import org.springframework.data.domain.AuditorAware;
import org.springframework.data.jpa.repository.config.EnableJpaAuditing;
import org.springframework.security.core.context.SecurityContextHolder;

import java.time.Clock;
import java.time.LocalDateTime;
import java.util.Optional;

/**
 * @작성자 : zemnnni
 * @파일명 : JpaAuditingAutoConfiguration
 * @작성일 : 2026-10-24
 * @설명 : 감사 컬럼 자동 기록(JPA Auditing) 공통 자동 설정.
 *
 *        JPA를 쓰는 서비스(EntityManagerFactory 빈이 있을 때)에만 적용된다. common을 의존하는 게이트웨이(WebFlux)는 제외.
 *        감사 시각은 Clock 빈 기준이며, 서비스가 Clock을 따로 등록하지 않으면 시스템 기본 시간대 시계를 쓴다.
 */
@AutoConfiguration(after = HibernateJpaAutoConfiguration.class)
@ConditionalOnClass({ EnableJpaAuditing.class, SecurityContextHolder.class })
@ConditionalOnBean(EntityManagerFactory.class)
@EnableJpaAuditing(auditorAwareRef = "auditorAware", dateTimeProviderRef = "auditingDateTimeProvider")
public class JpaAuditingAutoConfiguration {

    @Bean
    @ConditionalOnMissingBean
    public Clock clock() {
        return Clock.systemDefaultZone();
    }

    @Bean
    @ConditionalOnMissingBean(name = "auditorAware")
    public AuditorAware<String> auditorAware() {
        return new AuthUserAuditorAware();
    }

    @Bean
    @ConditionalOnMissingBean(name = "auditingDateTimeProvider")
    public DateTimeProvider auditingDateTimeProvider(Clock clock) {
        return () -> Optional.of(LocalDateTime.now(clock));
    }
}
