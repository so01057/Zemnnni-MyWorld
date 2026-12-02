package com.zemnnni.common.membership;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.MessageSource;
import org.springframework.context.annotation.Bean;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.web.SecurityFilterChain;

/**
 * 서비스 멤버십 동적 접근 제어 자동 설정.
 *
 * myworld.service.code 가 설정된 서비스에만 활성화된다.
 * DynamicAccessPolicyFilter 를 서블릿 필터로 등록(order -50)하여
 * Spring Security(-100) 가 SecurityContext 를 세팅한 직후에 실행된다.
 *
 * 새 서비스 추가 시 application.yml 에 myworld.service.* 만 설정하면 된다.
 */
@AutoConfiguration
@ConditionalOnClass(SecurityFilterChain.class)
@ConditionalOnWebApplication(type = ConditionalOnWebApplication.Type.SERVLET)
@ConditionalOnProperty(prefix = "myworld.service", name = "code")
@EnableConfigurationProperties(ServiceProperties.class)
public class ServiceMembershipAutoConfiguration {

    @Bean
    public AccessPolicyLoader accessPolicyLoader(JdbcTemplate jdbc, ServiceProperties props) {
        return new AccessPolicyLoader(jdbc, props);
    }

    @Bean
    public PolicyCache policyCache(AccessPolicyLoader loader, ServiceProperties props) {
        return new PolicyCache(loader, props.getCacheTtlSeconds());
    }

    @Bean
    public ServiceMemberChecker serviceMemberChecker(JdbcTemplate jdbc, ServiceProperties props) {
        return new ServiceMemberChecker(jdbc, props);
    }

    @Bean
    public FilterRegistrationBean<DynamicAccessPolicyFilter> dynamicAccessPolicyFilterRegistration(
            PolicyCache policyCache,
            ServiceMemberChecker memberChecker,
            ServiceProperties props,
            ObjectProvider<MessageSource> messageSource) {

        DynamicAccessPolicyFilter filter = new DynamicAccessPolicyFilter(policyCache, memberChecker, props, messageSource.getIfAvailable());
        FilterRegistrationBean<DynamicAccessPolicyFilter> registration = new FilterRegistrationBean<>(filter);
        registration.setOrder(-50); /* Spring Security(-100) 이후, DispatcherServlet 이전 */
        registration.addUrlPatterns("/*");
        return registration;
    }
}
