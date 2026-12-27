/**
 * @작성자 : zemnnni
 * @파일명 : LogoutTimeRecorder
 * @작성일 : 2026-12-26
 * @설명 : 로그아웃 시각을 Redis에 적는다. 게이트웨이는 이 시각 전에 발급된 토큰을 거부한다.
 *         역할을 낮추거나 계정을 끌 때도 같은 시각을 적는다.
 *         로그아웃과 탈퇴는 트랜잭션(커넥션, 행 잠금)을 쥔 채 이 쓰기를 하므로, 따로 둔 스레드에 맡기고 제한 시간까지만 기다린다(T-82a, T-89)
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.JwtUtils;
import jakarta.annotation.PreDestroy;
import org.springframework.dao.QueryTimeoutException;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

@Component
public class LogoutTimeRecorder {

    public static final long WRITE_LIMIT_MS = 2000;
    private static final int WRITERS = 10;
    private static final long SECOND_MS = 1000;
    /* 다음 초로 넘어간 것을 확실히 하려고 더 기다리는 시간 */
    private static final long NEXT_SECOND_MARGIN_MS = 10;

    private final StringRedisTemplate stringRedisTemplate;
    private long writeLimitMs = WRITE_LIMIT_MS;
    private final ExecutorService writer = newWriter();

    public LogoutTimeRecorder(final StringRedisTemplate stringRedisTemplate) {
        this.stringRedisTemplate = stringRedisTemplate;
    }

    /* 제한 시간을 달리한 것(테스트용) */
    public static LogoutTimeRecorder withWriteLimit(final StringRedisTemplate stringRedisTemplate, final long writeLimitMs) {
        final LogoutTimeRecorder recorder = new LogoutTimeRecorder(stringRedisTemplate);
        recorder.writeLimitMs = writeLimitMs;
        return recorder;
    }

    /* 지금을 로그아웃 시각으로 적는다. 제한 시간 안에 적지 못하거나 쓰기가 실패하면 예외로 끝난다. 다시 시도하지 않는다 */
    public void record(final String userId) {
        final Future<?> write = writer.submit(() -> stringRedisTemplate.opsForValue().set(
                AuthConstants.logoutKey(userId),
                String.valueOf(System.currentTimeMillis()),
                Duration.ofMillis(JwtUtils.getExpirationTimeMs())));
        try {
            write.get(writeLimitMs, TimeUnit.MILLISECONDS);
        } catch (TimeoutException e) {
            write.cancel(true);
            throw new QueryTimeoutException("[LogoutTimeRecorder] 로그아웃 시각 기록 제한 시간 초과", e);
        } catch (InterruptedException e) {
            write.cancel(true);
            Thread.currentThread().interrupt();
            throw new IllegalStateException("[LogoutTimeRecorder] 로그아웃 시각 기록 중단", e);
        } catch (ExecutionException e) {
            if (e.getCause() instanceof RuntimeException cause) {
                throw cause;
            }
            throw new IllegalStateException("[LogoutTimeRecorder] 로그아웃 시각 기록 실패", e.getCause());
        }
    }

    /**
     * 위와 같이 적고, 다음 초가 될 때까지(1초 남짓) 기다린 뒤 돌아온다. 끝난 뒤에도 그 사용자가 토큰을 이어서 받을 수 있는 일에 쓴다.
     * 토큰의 발급 시각은 초 단위라, 적은 시각과 같은 초에 받은 새 토큰은 그 시각 전에 받은 것으로 보인다.
     * 사용자 행을 잠근 트랜잭션 안에서 커밋 전에 부르면, 그 뒤에 받는 토큰은 모두 적은 시각보다 뒤의 것이 된다.
     */
    public void recordAndWaitForNextSecond(final String userId) {
        record(userId);
        try {
            Thread.sleep(SECOND_MS - System.currentTimeMillis() % SECOND_MS + NEXT_SECOND_MARGIN_MS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("[LogoutTimeRecorder] 로그아웃 시각을 적은 뒤의 기다림 중단", e);
        }
    }

    private static ExecutorService newWriter() {
        final ThreadPoolExecutor executor = new ThreadPoolExecutor(WRITERS, WRITERS,
                30, TimeUnit.SECONDS, new LinkedBlockingQueue<>(), runnable -> {
                    final Thread thread = new Thread(runnable, "auth-logout-time");
                    thread.setDaemon(true);
                    return thread;
                });
        executor.allowCoreThreadTimeOut(true);
        return executor;
    }

    @PreDestroy
    void stopWriter() {
        writer.shutdownNow();
    }
}
