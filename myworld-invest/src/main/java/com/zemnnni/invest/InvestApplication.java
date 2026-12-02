/**
 * @작성자 : jaemin.shin
 * @파일명 : InvestApplication
 * @작성일 : 2026-06-15
 * @설명 : myworld B2C 분산 MSA 플랫폼의 투자 관리 마이크로서비스 기동 클래스
 */
package com.zemnnni.invest;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.ComponentScan;

@SpringBootApplication
@ComponentScan(basePackages = {"com.zemnnni.invest", "com.zemnnni.common"})
public class InvestApplication {

    public static void main(String[] args) {
        /* 스프링 애플리케이션 전격 부트스트래핑 가동 */
        SpringApplication.run(InvestApplication.class, args);
    }
}
