package com.zemnnni.common.audit;

import jakarta.persistence.EntityManagerFactory;
import jakarta.persistence.metamodel.Metamodel;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.data.auditing.DateTimeProvider;
import org.springframework.data.domain.AuditorAware;

import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : JpaAuditingAutoConfigurationTest
 * @작성일 : 2026-10-24
 * @설명 : 감사 자동 구성이 JPA를 쓰는 서비스(EntityManagerFactory 빈 있음)에만 적용되고,
 *        common을 의존하지만 JPA가 없는 게이트웨이에는 적용되지 않는지 검증 (A-4 TC-004)
 */
class JpaAuditingAutoConfigurationTest {

    private final ApplicationContextRunner runner = new ApplicationContextRunner()
            .withConfiguration(AutoConfigurations.of(JpaAuditingAutoConfiguration.class));

    @Test
    @DisplayName("EntityManagerFactory가 없으면 감사 자동 구성이 적용되지 않는다")
    void notAppliedWithoutJpa() {
        runner.run(context -> {
            assertThat(context).hasNotFailed();
            assertThat(context).doesNotHaveBean(AuditorAware.class);
            assertThat(context).doesNotHaveBean(DateTimeProvider.class);
        });
    }

    @Test
    @DisplayName("EntityManagerFactory가 있으면 감사 사용자·시각 빈이 등록된다")
    void appliedWithJpa() {
        runner.withBean(EntityManagerFactory.class, JpaAuditingAutoConfigurationTest::emptyEntityManagerFactory)
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    assertThat(context).getBean("auditorAware").isInstanceOf(AuthUserAuditorAware.class);
                    assertThat(context).hasSingleBean(DateTimeProvider.class);
                });
    }

    private static EntityManagerFactory emptyEntityManagerFactory() {
        Metamodel metamodel = mock(Metamodel.class);
        given(metamodel.getManagedTypes()).willReturn(Set.of());
        given(metamodel.getEntities()).willReturn(Set.of());
        given(metamodel.getEmbeddables()).willReturn(Set.of());
        EntityManagerFactory emf = mock(EntityManagerFactory.class);
        given(emf.getMetamodel()).willReturn(metamodel);
        return emf;
    }
}
