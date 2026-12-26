package com.zemnnni.gateway.filter;

import io.lettuce.core.ClientOptions;
import io.lettuce.core.SocketOptions;
import io.lettuce.core.TimeoutOptions;
import io.lettuce.core.resource.Delay;
import io.lettuce.core.resource.EpollProvider;
import io.lettuce.core.resource.Transports;
import io.netty.channel.socket.SocketChannel;
import io.netty.resolver.dns.DnsAddressResolverGroup;
import io.netty.resolver.dns.DnsNameResolverBuilder;
import io.netty.resolver.dns.NoopDnsCache;
import io.netty.resolver.dns.NoopDnsCnameCache;
import lombok.extern.slf4j.Slf4j;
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
 *        Redis 연결이 끊긴 것을 더 빨리 알아챈다.
 */
@Slf4j
@Configuration
class GatewayRedisConfig {

    /* 연결 하나를 맺는 시간과, 맺은 뒤 첫 응답(HELLO)이나 명령 하나를 기다리는 시간 */
    private static final Duration CONNECT_LIMIT = Duration.ofSeconds(2);
    private static final Duration COMMAND_LIMIT = Duration.ofSeconds(2);

    /* 답을 기다리는 명령의 상한(넘치면 바로 거절). 멈춘 Redis에는 LogoutMarkerLookup이 확인하는 명령 하나씩만 보내므로 마지막 안전장치다 */
    private static final int MAX_PENDING_COMMANDS = 10_000;

    private static final Duration RECONNECT_INTERVAL = Duration.ofMillis(500);

    /* 보낸 것의 확인을 이만큼 받지 못하면 끊긴 연결로 본다. Netty의 epoll이 떠야 듣는다 */
    private static final Duration UNACKED_LIMIT = Duration.ofSeconds(5);

    /* 오가는 것이 없는 연결은 이만큼 쉰 뒤부터 살아 있는지 확인한다 */
    private static final Duration KEEPALIVE_IDLE = Duration.ofSeconds(5);
    private static final Duration KEEPALIVE_INTERVAL = Duration.ofSeconds(2);
    private static final int KEEPALIVE_COUNT = 3;

    @Bean
    LettuceClientConfigurationBuilderCustomizer redisFailFast() {
        return builder -> builder
                .commandTimeout(COMMAND_LIMIT)
                .clientOptions(ClientOptions.builder()
                        .socketOptions(socketOptions(EpollProvider.isAvailable()))
                        .timeoutOptions(TimeoutOptions.enabled())
                        .disconnectedBehavior(ClientOptions.DisconnectedBehavior.REJECT_COMMANDS)
                        .requestQueueSize(MAX_PENDING_COMMANDS)
                        .build());
    }

    @Bean
    ClientResourcesBuilderCustomizer redisReconnectInterval() {
        return builder -> builder.reconnectDelay(Delay.constant(RECONNECT_INTERVAL));
    }

    @Bean
    ClientResourcesBuilderCustomizer redisFreshAddress() {
        return builder -> builder.addressResolverGroup(new DnsAddressResolverGroup(uncachedDns()));
    }

    /* epoll이 없는 환경(Windows, arm64)에서는 UNACKED_LIMIT만 빼고 그대로 뜬다 */
    static SocketOptions socketOptions(final boolean epoll) {
        SocketOptions.Builder options = SocketOptions.builder()
                .connectTimeout(CONNECT_LIMIT)
                .keepAlive(SocketOptions.KeepAliveOptions.builder()
                        .enable()
                        .idle(KEEPALIVE_IDLE)
                        .interval(KEEPALIVE_INTERVAL)
                        .count(KEEPALIVE_COUNT)
                        .build());
        if (epoll) {
            options.tcpUserTimeout(SocketOptions.TcpUserTimeoutOptions.builder()
                    .enable()
                    .tcpUserTimeout(UNACKED_LIMIT)
                    .build());
        }
        log.info("[GatewayRedisConfig] Redis 소켓 설정 - epoll: {}, tcpUserTimeout: {}", epoll, epoll ? "적용" : "건너뜀");
        return options.build();
    }

    /* 찾은 주소를 기억하지 않는 것 말고는 Lettuce의 기본 DNS와 같다 */
    static DnsNameResolverBuilder uncachedDns() {
        return new DnsNameResolverBuilder()
                .datagramChannelType(Transports.datagramChannelClass())
                .socketChannelType(Transports.socketChannelClass().asSubclass(SocketChannel.class))
                .resolveCache(NoopDnsCache.INSTANCE)
                .cnameCache(NoopDnsCnameCache.INSTANCE);
    }
}
