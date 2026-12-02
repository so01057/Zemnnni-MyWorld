package com.zemnnni.common.mail;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.mail.javamail.JavaMailSender;

/**
 * 전사 공통 이메일 발송 자동 설정.
 *
 * spring-boot-starter-mail 이 클래스패스에 있고 spring.mail.host 가 설정된 서비스에만 활성화된다.
 * JavaMailSender 빈은 Spring Boot 표준 MailSenderAutoConfiguration 이 spring.mail.* 값으로 자동 생성한다.
 *
 * 새 서비스에서 메일 발송이 필요하면 spring-boot-starter-mail 의존성 추가 후
 * application.yml 에 spring.mail.* 와 myworld.mail.from 만 설정하면 EmailNotificationService 를 주입받아 사용할 수 있다.
 */
@AutoConfiguration
@ConditionalOnClass(JavaMailSender.class)
@ConditionalOnProperty(prefix = "spring.mail", name = "host")
@EnableConfigurationProperties(MailProperties.class)
public class MailAutoConfiguration {

    @Bean
    @ConditionalOnMissingBean
    public EmailNotificationService emailNotificationService(JavaMailSender mailSender, MailProperties props) {
        return new EmailNotificationService(mailSender, props.getFrom());
    }
}
