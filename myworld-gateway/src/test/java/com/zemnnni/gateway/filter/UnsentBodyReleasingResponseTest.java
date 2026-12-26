package com.zemnnni.gateway.filter;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import io.netty.buffer.UnpooledByteBufAllocator;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.reactivestreams.Publisher;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.core.io.buffer.NettyDataBufferFactory;
import org.springframework.http.server.reactive.ServerHttpResponseDecorator;
import org.springframework.mock.http.server.reactive.MockServerHttpResponse;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.core.publisher.Sinks;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : UnsentBodyReleasingResponseTest
 * @작성일 : 2026-12-26
 * @설명 : 스트림 응답에서 보내지 못한 본문 조각의 버퍼만 놓아 주는지 검증 (T-88)
 */
class UnsentBodyReleasingResponseTest {

    private final NettyDataBufferFactory buffers = new NettyDataBufferFactory(UnpooledByteBufAllocator.DEFAULT);
    private final ByteBuf first = Unpooled.buffer().writeByte(1);
    private final ByteBuf second = Unpooled.buffer().writeByte(2);

    @Test
    @DisplayName("쓰기가 오류로 끝나면 보내지 못한 조각을 놓아 준다")
    void releasesUnsentPartsOnError() {
        UnsentBodyReleasingResponse response = respondingWith(body -> Flux.from(body).then(Mono.error(new IllegalStateException("closed"))));

        response.writeAndFlushWith(Flux.just(part(first), part(second))).onErrorComplete().block();

        assertThat(first.refCnt()).isZero();
        assertThat(second.refCnt()).isZero();
    }

    @Test
    @DisplayName("쓰기가 취소되면 이미 받은 조각과 뒤늦게 온 조각을 놓아 준다")
    void releasesUnsentPartsOnCancel() {
        Sinks.Many<Publisher<DataBuffer>> body = Sinks.many().multicast().directBestEffort();
        List<Publisher<?>> held = new ArrayList<>();
        /* 취소를 위로 전하지 않는 쓰기 */
        UnsentBodyReleasingResponse response = respondingWith(parts -> {
            Flux.from(parts).subscribe(held::add);
            return Mono.never();
        });

        var write = response.writeAndFlushWith(body.asFlux()).subscribe();
        body.tryEmitNext(part(first));
        assertThat(first.refCnt()).isEqualTo(1);
        write.dispose();
        body.tryEmitNext(part(second));

        assertThat(held).hasSize(2);
        assertThat(first.refCnt()).isZero();
        assertThat(second.refCnt()).isZero();
        assertThat(Flux.from(held.get(0)).collectList().block()).isEmpty();
    }

    @Test
    @DisplayName("보내기 시작한 조각은 놓아 주지 않는다")
    void leavesSentPartsToTheServer() {
        List<DataBuffer> sent = new ArrayList<>();
        UnsentBodyReleasingResponse response = respondingWith(body -> Flux.from(body)
                .concatMap(Flux::from).doOnNext(sent::add).then(Mono.error(new IllegalStateException("closed"))));

        response.writeAndFlushWith(Flux.just(part(first), part(second))).onErrorComplete().block();

        assertThat(sent).hasSize(2);
        assertThat(first.refCnt()).isEqualTo(1);
        assertThat(second.refCnt()).isEqualTo(1);
    }

    private Publisher<DataBuffer> part(final ByteBuf content) {
        return Flux.just(buffers.wrap(content));
    }

    /* 스트림 응답 쓰기를 주어진 동작으로 바꾼 응답 */
    private static UnsentBodyReleasingResponse respondingWith(
            final Function<Publisher<? extends Publisher<? extends DataBuffer>>, Mono<Void>> write) {
        return new UnsentBodyReleasingResponse(new ServerHttpResponseDecorator(new MockServerHttpResponse()) {
            @Override
            public Mono<Void> writeAndFlushWith(final Publisher<? extends Publisher<? extends DataBuffer>> body) {
                return write.apply(body);
            }
        });
    }
}
