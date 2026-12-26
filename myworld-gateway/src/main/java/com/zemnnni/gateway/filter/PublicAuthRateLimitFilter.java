package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import lombok.extern.slf4j.Slf4j;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.http.HttpHeaders;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.util.Optional;
import java.util.function.LongSupplier;

/**
 * @작성자 : zemnnni
 * @파일명 : PublicAuthRateLimitFilter
 * @작성일 : 2026-12-26
 * @설명 : 로그인 없이 부를 수 있는 인증 경로의 요청 수를 클라이언트 주소와 경로 묶음마다 제한한다. 넘으면 429와 Retry-After로 답한다.
 *        JwtAuthorizationFilter 바로 뒤에 돌아, 사용자 헤더가 붙은(로그인한) 요청은 세지 않는다. 다만 로그인·가입·갱신·조회 묶음은
 *        토큰이 실려 있어도 센다. 이 경로들은 토큰을 쓰지 않으므로, 빼 주면 아무 계정의 토큰 하나로 제한을 벗어난다.
 *        버킷은 이 프로세스의 메모리에 있다. 게이트웨이를 여러 개 띄우면 한도가 그 수만큼 늘어난다.
 */
@Slf4j
public class PublicAuthRateLimitFilter implements GlobalFilter, Ordered {

    private static final int LOG_LINES_PER_MINUTE = 1;

    private final AuthRateLimitProperties limits;
    private final GatewayProblemWriter problemWriter;
    private final TokenBuckets requests;
    private final TokenBuckets logLines;

    PublicAuthRateLimitFilter(final AuthRateLimitProperties limits, final GatewayProblemWriter problemWriter, final LongSupplier nanoTime) {
        this.limits = limits;
        this.problemWriter = problemWriter;
        this.requests = new TokenBuckets(limits.maxEntries(), nanoTime);
        this.logLines = new TokenBuckets(limits.maxEntries(), nanoTime);
    }

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();
        Optional<PublicAuthPathGroup> group = PublicAuthPathGroup.of(request.getMethod().name(), request.getURI().getPath());
        if (group.isEmpty() || (group.get() == PublicAuthPathGroup.OTHER && isAuthenticated(request))) {
            return chain.filter(exchange);
        }
        ClientAddress client = ClientAddress.of(request);
        long retryAfterSeconds = requests.take(group.get() + " " + client.key(), group.get().perMinute(limits));
        if (retryAfterSeconds == 0) {
            return chain.filter(exchange);
        }
        if (logLines.take(group.get() + " " + client.masked(), LOG_LINES_PER_MINUTE) == 0) {
            log.warn("[PublicAuthRateLimitFilter] 요청 수 제한 client={} group={}", client.masked(), group.get());
        }
        exchange.getResponse().getHeaders().set(HttpHeaders.RETRY_AFTER, String.valueOf(retryAfterSeconds));
        return problemWriter.write(exchange, GatewayErrorCode.TOO_MANY_REQUESTS);
    }

    /* 밖에서 온 X-User-Id는 HeaderSanitizerFilter가 지웠으므로, 있으면 JwtAuthorizationFilter가 토큰을 확인하고 넣은 값이다 */
    private static boolean isAuthenticated(final ServerHttpRequest request) {
        return request.getHeaders().containsKey(AuthConstants.HEADER_USER_ID);
    }

    @Override
    public int getOrder() {
        return Ordered.HIGHEST_PRECEDENCE + 11;
    }
}
