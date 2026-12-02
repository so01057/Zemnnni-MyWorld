/**
 * @작성자 : jaemin.shin
 * @파일명 : GatewayApplication
 * @작성일 : 2026-06-02
 * @설명 : myworld B2C 분산 MSA 플랫폼의 최전방 API 라우팅 및 보안 게이트웨이 마이크로서비스 기동 클래스
 */
package com.zemnnni.gateway;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;

@SpringBootApplication(exclude = {DataSourceAutoConfiguration.class})
public class GatewayApplication {

    /**
     * JVM 프로세스를 통해 게이트웨이 애플리케이션 가동 진입점을 형성합니다.
     *
     * @param args 실행 파라미터 인자 배열
     */
    public static void main(String[] args) {
        /* 스프링 애플리케이션 전격 부트스트래핑 가동 */
        SpringApplication.run(GatewayApplication.class, args);
    }
}
