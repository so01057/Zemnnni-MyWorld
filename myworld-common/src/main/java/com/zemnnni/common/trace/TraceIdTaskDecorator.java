package com.zemnnni.common.trace;

import org.slf4j.MDC;
import org.springframework.core.task.TaskDecorator;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdTaskDecorator
 * @작성일 : 2026-10-24
 * @설명 : @Scheduled 작업처럼 요청 밖에서 시작되는 작업마다 새 추적 ID를 MDC에 넣고, 끝나면 지운다. 스케줄러 스레드는 재사용되므로 이전 실행의 traceId가 남지 않게 한다.
 */
public class TraceIdTaskDecorator implements TaskDecorator {

    @Override
    public Runnable decorate(final Runnable runnable) {
        return () -> {
            MDC.put(TraceId.MDC_KEY, TraceId.generate());
            try {
                runnable.run();
            } finally {
                MDC.remove(TraceId.MDC_KEY);
            }
        };
    }
}
