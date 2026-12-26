package com.zemnnni.gateway.filter;

import io.lettuce.core.ClientOptions;
import io.lettuce.core.SocketOptions;
import io.lettuce.core.TimeoutOptions;
import io.lettuce.core.resource.Delay;
import org.springframework.boot.autoconfigure.data.redis.ClientResourcesBuilderCustomizer;
import org.springframework.boot.autoconfigure.data.redis.LettuceClientConfigurationBuilderCustomizer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.time.Duration;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayRedisConfig
 * @작성일 : 2026-12-27
 * @설명 : Redis가 꺼지거나 멈췄을 때 명령이 클라이언트 안에 쌓이지 않고, 돌아오면 몇 초 안에 다시 이어지게 Lettuce를 맞춘다.
 *        기본값은 연결이 끊긴 동안 명령을 한없이 모으고, 연결을 맺은 뒤 첫 응답을 60초까지 기다리고, 다시 잇는 간격이 30초까지 늘어난다.
 */
@Configuration
class GatewayRedisConfig {

    /* 연결 하나를 맺는 시간과, 맺은 뒤 첫 응답(HELLO)이나 명령 하나를 기다리는 시간 */
    private static final Duration CONNECT_LIMIT = Duration.ofSeconds(2);
    private static final Duration COMMAND_LIMIT = Duration.ofSeconds(2);

    /* 답을 기다리는 명령의 상한(넘치면 바로 거절). 멈춘 Redis에는 LogoutMarkerLookup이 확인하는 명령 하나씩만 보내므로 마지막 안전장치다 */
    private static final int MAX_PENDING_COMMANDS = 10_000;

    private static final Duration RECONNECT_INTERVAL = Duration.ofMillis(500);

    @Bean
    LettuceClientConfigurationBuilderCustomizer redisFailFast() {
        return builder -> builder
                .commandTimeout(COMMAND_LIMIT)
                .clientOptions(ClientOptions.builder()
                        .socketOptions(SocketOptions.builder().connectTimeout(CONNECT_LIMIT).build())
                        .timeoutOptions(TimeoutOptions.enabled())
                        .disconnectedBehavior(ClientOptions.DisconnectedBehavior.REJECT_COMMANDS)
                        .requestQueueSize(MAX_PENDING_COMMANDS)
                        .build());
    }

    @Bean
    ClientResourcesBuilderCustomizer redisReconnectInterval() {
        return builder -> builder.reconnectDelay(Delay.constant(RECONNECT_INTERVAL));
    }
}
