package com.zemnnni.common.trace;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.task.TaskSchedulingAutoConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.scheduling.TaskScheduler;
import org.springframework.scheduling.annotation.SchedulingConfigurer;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdSchedulingAutoConfiguration
 * @작성일 : 2026-10-24
 * @설명 : @Scheduled 작업마다 새 traceId를 MDC에 넣는다. @EnableScheduling이 있는 서비스에서 Boot가 만든 스케줄러를 TraceIdTaskScheduler로 감싸 등록한다. 스케줄러 빈이 없으면(스케줄링을 쓰지 않는 서비스) 아무것도 하지 않는다.
 */
@AutoConfiguration(after = TaskSchedulingAutoConfiguration.class)
@ConditionalOnClass(SchedulingConfigurer.class)
public class TraceIdSchedulingAutoConfiguration {

    @Bean
    public SchedulingConfigurer traceIdSchedulingConfigurer(final ObjectProvider<TaskScheduler> taskScheduler) {
        return registrar -> {
            TaskScheduler scheduler = taskScheduler.getIfUnique();
            if (scheduler != null && !(scheduler instanceof TraceIdTaskScheduler)) {
                registrar.setTaskScheduler(new TraceIdTaskScheduler(scheduler));
            }
        };
    }
}
