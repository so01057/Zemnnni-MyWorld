/**
 * @작성자 : jaemin.shin
 * @파일명 : MailProperties
 * @작성일 : 2026-07-01
 * @설명 : 전사 공통 이메일 발신 설정
 */
package com.zemnnni.common.mail;

import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * application.yml 에서 myworld.mail.* 를 통해 각 서비스가 발신자 주소를 설정한다.
 *
 * 예시:
 *   myworld:
 *     mail:
 *       from: noreply@zemnnni.com
 */
@ConfigurationProperties(prefix = "myworld.mail")
public class MailProperties {

    /* 발신자 이메일 주소 */
    private String from = "noreply@zemnnni.com";

    public String getFrom() { return from; }
    public void setFrom(String from) { this.from = from; }
}
