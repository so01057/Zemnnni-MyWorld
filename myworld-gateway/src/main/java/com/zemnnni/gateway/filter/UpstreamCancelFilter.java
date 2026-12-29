package com.zemnnni.gateway.filter;

import org.springframework.cloud.gateway.config.HttpClientCustomizer;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;
import reactor.core.publisher.SignalType;
import reactor.core.scheduler.Schedulers;
import reactor.netty.http.client.HttpClient;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamCancelFilter
 * @작성일 : 2026-12-25
 * @설명 : 클라이언트가 요청을 끊으면 뒤 서비스로 가는 요청도 끊는다(T-80b). Spring Cloud Gateway는 뒤 서비스의 응답 헤더를 받은 뒤에야
 *        연결을 exchange에 적어 두고 취소 때 그 값을 닫는데, 취소와 응답 헤더 도착이 서로 다른 스레드에서 겹치면 취소 쪽은 아직 적히지 않은
 *        연결을 닫지 못하고 HTTP 클라이언트는 이미 응답을 넘긴 뒤라 닫지 않아 연결이 남는다. 그래서 요청마다 UpstreamRequestHandle을
 *        Reactor 컨텍스트에 두고, 뒤 서비스로 요청을 보내기 직전에 연결을 맡겨 어느 순서로 와도 닫히게 한다.
 *        취소는 맡은 연결의 이벤트 루프에서 안쪽으로 전한다(T-88).
 */
@Component
public class UpstreamCancelFilter implements GlobalFilter, Ordered, HttpClientCustomizer {

    private static final String HANDLE_KEY = UpstreamRequestHandle.class.getName();

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        UpstreamRequestHandle handle = new UpstreamRequestHandle();
        return chain.filter(exchange)
                .contextWrite(context -> context.put(HANDLE_KEY, handle))
                .doFinally(signal -> {
                    if (signal == SignalType.ON_COMPLETE) {
                        handle.release();
                    } else {
                        handle.abort();
                    }
                })
                .cancelOn(Schedulers.fromExecutor(handle::cancel));
    }

    /* 게이트웨이가 뒤 서비스로 요청을 보낼 때마다 그 연결을 요청의 UpstreamRequestHandle에 맡긴다 */
    @Override
    public HttpClient customize(final HttpClient httpClient) {
        return httpClient.doOnRequest((request, connection) -> request.currentContextView()
                .<UpstreamRequestHandle>getOrEmpty(HANDLE_KEY)
                .ifPresent(handle -> handle.attach(connection)));
    }

    @Override
    public int getOrder() {
        /* 위조 헤더 세척(HeaderSanitizerFilter)과 추적 ID(TraceIdFilter), ClientDisconnectFilter 뒤, 인증(JwtAuthorizationFilter) 앞 */
        return Ordered.HIGHEST_PRECEDENCE + 3;
    }
}
