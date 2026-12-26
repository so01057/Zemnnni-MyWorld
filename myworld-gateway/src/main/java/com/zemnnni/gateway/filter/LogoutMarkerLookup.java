package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import reactor.core.publisher.Mono;
import reactor.core.scheduler.Schedulers;

import java.time.Duration;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.atomic.AtomicReference;

/**
 * @작성자 : zemnnni
 * @파일명 : LogoutMarkerLookup
 * @작성일 : 2026-12-27
 * @설명 : 사용자의 로그아웃 시각을 Redis에서 제한 시간까지만 기다려 읽는다.
 *        Redis가 답하는지 모를 때(첫 조회, 조회가 실패한 뒤)는 확인하는 조회를 한 번에 하나만 보내고, 그동안 온 요청은 그 결과를
 *        제한 시간까지만 기다린다. 그래서 멈춘 Redis에 요청마다 명령이 쌓이지 않는다. 기다리던 요청이 끝나도 확인은 끊지 않는다.
 *        확인은 이벤트 루프 밖에서 시작한다. 첫 연결은 스레드를 막고 맺기 때문이다(LettuceConnectionFactory).
 */
final class LogoutMarkerLookup {

    static final Duration LIMIT = Duration.ofSeconds(2);

    private final ReactiveStringRedisTemplate redis;
    private final AtomicReference<CompletableFuture<Reply>> checking = new AtomicReference<>();
    private volatile boolean answering;

    LogoutMarkerLookup(final ReactiveStringRedisTemplate redis) {
        this.redis = redis;
    }

    /* 로그아웃한 적이 없으면 빈 문자열, 제한 시간 안에 읽지 못하면 오류다 */
    Mono<String> find(final String userId) {
        return Mono.defer(() -> answering ? await(send(read(userId))) : check(userId)
                        .flatMap(checked -> checked.error() == null ? await(send(read(userId))) : Mono.just(checked)))
                .timeout(LIMIT)
                .flatMap(reply -> reply.error() == null ? Mono.just(reply.marker()) : Mono.error(reply.error()))
                .doOnError(e -> answering = false);
    }

    /* 조회 하나가 끝까지 가면 Redis가 답하는 것이다. 실패하면 다음 요청이 다시 확인한다 */
    private Mono<Reply> check(final String userId) {
        CompletableFuture<Reply> attempt = new CompletableFuture<>();
        CompletableFuture<Reply> running = checking.compareAndExchange(null, attempt);
        if (running != null) {
            return await(running);
        }
        send(read(userId).subscribeOn(Schedulers.boundedElastic())).thenAccept(reply -> {
            answering = reply.error() == null;
            checking.set(null);
            attempt.complete(reply);
        });
        return await(attempt);
    }

    private Mono<String> read(final String userId) {
        return Mono.defer(() -> redis.opsForValue().get(AuthConstants.logoutKey(userId)));
    }

    /* 오류도 값으로 받는다. 기다리던 요청이 이미 503으로 끝난 뒤에 온 오류를 reactor가 버리며 스택을 남기지 않게 한다 */
    private static CompletableFuture<Reply> send(final Mono<String> read) {
        return read.map(marker -> new Reply(marker, null))
                .defaultIfEmpty(new Reply("", null))
                .onErrorResume(e -> Mono.just(new Reply("", e)))
                .toFuture();
    }

    /* 기다리기를 그만둬도 보낸 조회는 취소하지 않는다 */
    private static Mono<Reply> await(final CompletableFuture<Reply> reply) {
        return Mono.fromFuture(reply, true);
    }

    private record Reply(String marker, Throwable error) {
    }
}
