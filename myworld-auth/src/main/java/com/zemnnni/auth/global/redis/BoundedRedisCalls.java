/**
 * @작성자 : zemnnni
 * @파일명 : BoundedRedisCalls
 * @작성일 : 2026-12-30
 * @설명 : 트랜잭션(커넥션, 행 잠금)을 쥔 채 부르는 Redis 작업을 따로 둔 스레드에 맡기고 제한 시간까지만 기다린다.
 *         넘기거나 실패하면 예외로 끝나고 다시 시도하지 않는다. LogoutTimeRecorder(T-82a)와 ApiKeyRedisStore(T-159a)가 쓴다
 */
package com.zemnnni.auth.global.redis;

import org.springframework.dao.QueryTimeoutException;

import java.util.concurrent.Callable;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

public final class BoundedRedisCalls {

    private static final int THREADS = 10;

    private final ThreadPoolExecutor executor;
    private final String taskName;

    /* taskName은 예외 문구의 앞부분이다 */
    public BoundedRedisCalls(final String threadName, final String taskName) {
        this.taskName = taskName;
        this.executor = new ThreadPoolExecutor(THREADS, THREADS, 30, TimeUnit.SECONDS, new LinkedBlockingQueue<>(), runnable -> {
            final Thread thread = new Thread(runnable, threadName);
            thread.setDaemon(true);
            return thread;
        });
        executor.allowCoreThreadTimeOut(true);
    }

    public void run(final long limitMs, final Runnable task) {
        call(limitMs, () -> {
            task.run();
            return null;
        });
    }

    public <T> T call(final long limitMs, final Callable<T> task) {
        final Future<T> running = executor.submit(task);
        try {
            return running.get(limitMs, TimeUnit.MILLISECONDS);
        } catch (TimeoutException e) {
            running.cancel(true);
            throw new QueryTimeoutException(taskName + " 제한 시간 초과", e);
        } catch (InterruptedException e) {
            running.cancel(true);
            Thread.currentThread().interrupt();
            throw new IllegalStateException(taskName + " 중단", e);
        } catch (ExecutionException e) {
            if (e.getCause() instanceof RuntimeException cause) {
                throw cause;
            }
            throw new IllegalStateException(taskName + " 실패", e.getCause());
        }
    }

    public void stop() {
        executor.shutdownNow();
    }
}
