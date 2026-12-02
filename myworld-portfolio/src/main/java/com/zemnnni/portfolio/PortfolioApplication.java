/**
 * @작성자 : jaemin.shin
 * @파일명 : PortfolioApplication
 * @작성일 : 2026-06-02
 * @설명 : myworld B2C 분산 MSA 플랫폼의 주식 포트폴리오 및 자산 분석 마이크로서비스 기동 클래스
 */
package com.zemnnni.portfolio;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.scheduling.annotation.EnableAsync;

@EnableAsync
@SpringBootApplication
public class PortfolioApplication {

    /**
     * JVM 프로세스를 통해 포트폴리오 애플리케이션 가동 진입점을 형성합니다.
     *
     * @param args 실행 파라미터 인자 배열
     */
    public static void main(String[] args) {
        /* 스프링 애플리케이션 전격 부트스트래핑 가동 */
        SpringApplication.run(PortfolioApplication.class, args);
    }
}
