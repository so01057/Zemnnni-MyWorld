package com.zemnnni.common.exception;

import com.zemnnni.common.trace.TraceIdFilter;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.boot.autoconfigure.web.servlet.WebMvcAutoConfiguration;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.core.Ordered;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.servlet.mvc.method.annotation.ResponseEntityExceptionHandler;

/**
 * @작성자 : zemnnni
 * @파일명 : ExceptionHandlingAutoConfiguration
 * @작성일 : 2026-10-24
 * @설명 : 서블릿 서비스 공통 에러 응답(ProblemDetail)과 추적 ID 필터, 자원 처리 로그 가리기(ResourceLogRedactor) 자동 설정. 게이트웨이(WebFlux)에는 적용되지 않는다. 서비스가 ResponseEntityExceptionHandler 빈(GlobalExceptionHandler 상속 등)을 직접 등록하면 핸들러는 물러난다.
 */
@AutoConfiguration(after = WebMvcAutoConfiguration.class)
@ConditionalOnWebApplication(type = ConditionalOnWebApplication.Type.SERVLET)
@ConditionalOnClass({ ResponseEntityExceptionHandler.class, SecurityContextHolder.class })
public class ExceptionHandlingAutoConfiguration {

    /* 자원 처리 로그의 주소도 공통 오류 로그와 같은 규칙으로 가린다 */
    public ExceptionHandlingAutoConfiguration() {
        ResourceLogRedactor.install();
    }

    @Bean
    @ConditionalOnMissingBean(ResponseEntityExceptionHandler.class)
    public GlobalExceptionHandler globalExceptionHandler() {
        return new GlobalExceptionHandler();
    }

    /* 가장 먼저 실행해 보안 필터·핸들러 로그에도 traceId가 찍히게 한다 */
    @Bean
    @ConditionalOnMissingBean(name = "traceIdFilterRegistration")
    public FilterRegistrationBean<TraceIdFilter> traceIdFilterRegistration() {
        FilterRegistrationBean<TraceIdFilter> registration = new FilterRegistrationBean<>(new TraceIdFilter());
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE);
        registration.addUrlPatterns("/*");
        return registration;
    }
}
