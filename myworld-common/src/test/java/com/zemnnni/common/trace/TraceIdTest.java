package com.zemnnni.common.trace;

import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.slf4j.MDC;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.scheduling.TaskScheduler;
import org.springframework.scheduling.Trigger;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdTest
 * @작성일 : 2026-10-24
 * @설명 : 요청 필터와 스케줄 작업이 traceId를 MDC에 넣고 끝나면 지우는지, 전달받은 값은 형식이 맞을 때만 이어 쓰는지 검증 (B-6)
 */
class TraceIdTest {

    @AfterEach
    void clear() {
        MDC.clear();
    }

    @Test
    @DisplayName("요청 필터는 전달받은 X-Trace-Id를 MDC·응답 헤더에 쓰고, 요청이 끝나면 MDC에서 지운다")
    void filterPropagatesIncomingTraceId() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest("GET", "/api/v1/plan/events");
        request.addHeader(TraceId.HEADER, "gateway-trace-1");
        MockHttpServletResponse response = new MockHttpServletResponse();
        AtomicReference<String> seen = new AtomicReference<>();
        MockFilterChain chain = new MockFilterChain() {
            @Override
            public void doFilter(jakarta.servlet.ServletRequest req, jakarta.servlet.ServletResponse res) {
                seen.set(MDC.get(TraceId.MDC_KEY));
            }
        };

        /* when */
        new TraceIdFilter().doFilter(request, response, chain);

        /* then */
        assertThat(seen.get()).isEqualTo("gateway-trace-1");
        assertThat(response.getHeader(TraceId.HEADER)).isEqualTo("gateway-trace-1");
        assertThat(MDC.get(TraceId.MDC_KEY)).isNull();
    }

    @Test
    @DisplayName("형식이 이상한 X-Trace-Id(로그 주입 시도)는 버리고 새로 만든다")
    void filterReplacesInvalidTraceId() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest("GET", "/");
        request.addHeader(TraceId.HEADER, "abc\nERROR fake log");
        MockHttpServletResponse response = new MockHttpServletResponse();

        /* when */
        new TraceIdFilter().doFilter(request, response, new MockFilterChain());

        /* then */
        assertThat(response.getHeader(TraceId.HEADER)).matches("[0-9a-f]{32}");
    }

    @Test
    @DisplayName("스케줄 작업은 실행마다 새 traceId를 갖고, 끝나면 MDC에서 지운다")
    void scheduledTaskGetsFreshTraceId() {
        /* given */
        List<String> seen = new ArrayList<>();
        Runnable task = () -> seen.add(MDC.get(TraceId.MDC_KEY));
        Runnable decorated = new TraceIdTaskDecorator().decorate(task);

        /* when */
        decorated.run();
        decorated.run();

        /* then */
        assertThat(seen).hasSize(2).doesNotContainNull();
        assertThat(seen.get(0)).isNotEqualTo(seen.get(1));
        assertThat(MDC.get(TraceId.MDC_KEY)).isNull();
    }

    @Test
    @DisplayName("감싼 스케줄러는 예약 작업에 traceId 데코레이터를 붙여 원래 스케줄러에 넘긴다")
    void wrappedSchedulerDecoratesTasks() {
        /* given */
        TaskScheduler delegate = mock(TaskScheduler.class);
        AtomicReference<String> seen = new AtomicReference<>();
        TraceIdTaskScheduler scheduler = new TraceIdTaskScheduler(delegate);

        /* when */
        scheduler.schedule(() -> seen.set(MDC.get(TraceId.MDC_KEY)), mock(Trigger.class));

        /* then */
        ArgumentCaptor<Runnable> captor = ArgumentCaptor.forClass(Runnable.class);
        verify(delegate).schedule(captor.capture(), any(Trigger.class));
        captor.getValue().run();
        assertThat(seen.get()).isNotBlank();
    }
}
