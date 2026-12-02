package com.zemnnni.common.health;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.Map;

/**
 * 모든 내부 서비스에서 공통으로 사용하는 헬스체크 엔드포인트.
 * GET /health → {"status":"UP"} 반환.
 */
@RestController
public class HealthController {

    @GetMapping("/health")
    public Map<String, String> health() {
        return Map.of("status", "UP");
    }
}
