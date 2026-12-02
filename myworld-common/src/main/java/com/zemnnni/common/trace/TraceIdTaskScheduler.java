package com.zemnnni.common.trace;

import org.springframework.scheduling.TaskScheduler;
import org.springframework.scheduling.Trigger;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.concurrent.ScheduledFuture;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdTaskScheduler
 * @작성일 : 2026-10-24
 * @설명 : 기존 TaskScheduler를 감싸 예약되는 작업마다 TraceIdTaskDecorator를 적용한다(실행마다 새 traceId). Spring 6.1의 ThreadPoolTaskScheduler에는 TaskDecorator 설정이 없어 위임 방식으로 붙인다.
 */
public class TraceIdTaskScheduler implements TaskScheduler {

    private final TaskScheduler delegate;
    private final TraceIdTaskDecorator decorator = new TraceIdTaskDecorator();

    public TraceIdTaskScheduler(final TaskScheduler delegate) {
        this.delegate = delegate;
    }

    @Override
    public Clock getClock() {
        return delegate.getClock();
    }

    @Override
    public ScheduledFuture<?> schedule(final Runnable task, final Trigger trigger) {
        return delegate.schedule(decorator.decorate(task), trigger);
    }

    @Override
    public ScheduledFuture<?> schedule(final Runnable task, final Instant startTime) {
        return delegate.schedule(decorator.decorate(task), startTime);
    }

    @Override
    public ScheduledFuture<?> scheduleAtFixedRate(final Runnable task, final Instant startTime, final Duration period) {
        return delegate.scheduleAtFixedRate(decorator.decorate(task), startTime, period);
    }

    @Override
    public ScheduledFuture<?> scheduleAtFixedRate(final Runnable task, final Duration period) {
        return delegate.scheduleAtFixedRate(decorator.decorate(task), period);
    }

    @Override
    public ScheduledFuture<?> scheduleWithFixedDelay(final Runnable task, final Instant startTime, final Duration delay) {
        return delegate.scheduleWithFixedDelay(decorator.decorate(task), startTime, delay);
    }

    @Override
    public ScheduledFuture<?> scheduleWithFixedDelay(final Runnable task, final Duration delay) {
        return delegate.scheduleWithFixedDelay(decorator.decorate(task), delay);
    }
}
