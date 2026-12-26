package com.zemnnni.gateway.filter;

import org.reactivestreams.Publisher;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.core.io.buffer.DataBufferUtils;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.http.server.reactive.ServerHttpResponseDecorator;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;

import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

/**
 * @작성자 : zemnnni
 * @파일명 : UnsentBodyReleasingResponse
 * @작성일 : 2026-12-26
 * @설명 : 스트림 응답 쓰기가 끝나면 아직 보내기 시작하지 않은 본문 조각의 버퍼를 놓아 준다(T-88). 보내기 시작한 조각은 HTTP 서버가
 *        놓아 주므로 건드리지 않는다.
 */
final class UnsentBodyReleasingResponse extends ServerHttpResponseDecorator {

    UnsentBodyReleasingResponse(final ServerHttpResponse delegate) {
        super(delegate);
    }

    @Override
    public Mono<Void> writeAndFlushWith(final Publisher<? extends Publisher<? extends DataBuffer>> body) {
        return Mono.defer(() -> {
            UnsentParts unsent = new UnsentParts();
            return getDelegate().writeAndFlushWith(Flux.from(body).map(unsent::add)).doFinally(signal -> unsent.close());
        });
    }

    /* 아직 보내기 시작하지 않은 조각. 조각마다 보내는 쪽과 놓아 주는 쪽 가운데 먼저 꺼낸 하나만 버퍼를 갖는다 */
    private static final class UnsentParts {

        private final Set<Publisher<? extends DataBuffer>> parts = ConcurrentHashMap.newKeySet();
        private volatile boolean closed;

        private Publisher<DataBuffer> add(final Publisher<? extends DataBuffer> part) {
            parts.add(part);
            if (closed) {
                release(part);
            }
            return Flux.defer(() -> parts.remove(part) ? Flux.<DataBuffer>from(part) : Flux.empty());
        }

        private void close() {
            closed = true;
            parts.forEach(this::release);
        }

        private void release(final Publisher<? extends DataBuffer> part) {
            if (parts.remove(part)) {
                Flux.from(part).subscribe(DataBufferUtils.releaseConsumer());
            }
        }
    }
}
