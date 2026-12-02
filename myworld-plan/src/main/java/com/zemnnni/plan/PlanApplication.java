/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanApplication
 * @작성일 : 2026-07-03
 * @설명 : myworld B2C 분산 MSA 플랫폼의 공유 캘린더/일정 관리 마이크로서비스 기동 클래스
 */
package com.zemnnni.plan;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
public class PlanApplication {

    public static void main(String[] args) {
        SpringApplication.run(PlanApplication.class, args);
    }
}
