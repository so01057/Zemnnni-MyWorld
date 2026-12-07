/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalConsumer
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴 스트림을 서비스별 소비자 그룹으로 주기적으로 읽어 처리기에 넘긴다.
 *         처리에 성공한 메시지만 ACK한다. 실패하거나 서비스가 내려가 ACK되지 않은 메시지는 다음 주기에 대기 목록(PEL)에서 다시 읽는다.
 *         Redis가 없거나 끊겨도 서비스 기동과 요청 처리는 막지 않고, 경고만 남기고 다음 주기에 다시 시도한다.
 */
package com.zemnnni.common.withdrawal;

import lombok.extern.slf4j.Slf4j;
import org.springframework.context.SmartLifecycle;
import org.springframework.data.redis.connection.stream.Consumer;
import org.springframework.data.redis.connection.stream.MapRecord;
import org.springframework.data.redis.connection.stream.ReadOffset;
import org.springframework.data.redis.connection.stream.StreamOffset;
import org.springframework.data.redis.connection.stream.StreamReadOptions;
import org.springframework.data.redis.core.RedisCallback;
import org.springframework.data.redis.core.StringRedisTemplate;

import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

@Slf4j
public class UserWithdrawalConsumer implements SmartLifecycle {

    private static final String CONSUMER_NAME = "main";
    private static final int BATCH = 50;

    private final StringRedisTemplate redis;
    private final UserWithdrawalHandler handler;
    private final String group;
    private final Duration interval;
    private ScheduledExecutorService executor;
    private volatile boolean groupReady;

    public UserWithdrawalConsumer(final StringRedisTemplate redis, final UserWithdrawalHandler handler,
                                  final String group, final Duration interval) {
        this.redis = redis;
        this.handler = handler;
        this.group = group;
        this.interval = interval;
    }

    @Override
    public void start() {
        executor = Executors.newSingleThreadScheduledExecutor(r -> {
            Thread t = new Thread(r, "user-withdrawal-" + group);
            t.setDaemon(true);
            return t;
        });
        executor.scheduleWithFixedDelay(this::pollSafely, interval.toMillis(), interval.toMillis(), TimeUnit.MILLISECONDS);
        log.info("[UserWithdrawalConsumer] 탈퇴 이벤트 소비 시작 - group: {}, 주기: {}", group, interval);
    }

    @Override
    public void stop() {
        if (executor != null) {
            executor.shutdownNow();
        }
    }

    @Override
    public boolean isRunning() {
        return executor != null && !executor.isShutdown();
    }

    private void pollSafely() {
        try {
            poll();
        } catch (Exception e) {
            log.warn("[UserWithdrawalConsumer] 탈퇴 이벤트 읽기 실패, 다음 주기에 다시 시도 - group: {}, message: {}", group, e.getMessage());
        }
    }

    /* 대기 목록(이전에 실패했거나 처리 중 내려간 것)을 먼저, 그다음 새 메시지를 처리한다 */
    void poll() {
        ensureGroup();
        handle(read(ReadOffset.from("0")));
        handle(read(ReadOffset.lastConsumed()));
    }

    private List<MapRecord<String, Object, Object>> read(final ReadOffset offset) {
        List<MapRecord<String, Object, Object>> records = redis.opsForStream().read(
                Consumer.from(group, CONSUMER_NAME),
                StreamReadOptions.empty().count(BATCH),
                StreamOffset.create(UserWithdrawal.STREAM_KEY, offset));
        return records == null ? List.of() : records;
    }

    private void handle(final List<MapRecord<String, Object, Object>> records) {
        for (MapRecord<String, Object, Object> record : records) {
            Object userId = record.getValue().get(UserWithdrawal.FIELD_USER_ID);
            if (userId == null || userId.toString().isBlank()) {
                log.warn("[UserWithdrawalConsumer] userId 없는 메시지는 건너뜀 - group: {}, id: {}", group, record.getId());
                redis.opsForStream().acknowledge(UserWithdrawal.STREAM_KEY, group, record.getId());
                continue;
            }
            try {
                handler.onUserWithdrawn(userId.toString());
                redis.opsForStream().acknowledge(UserWithdrawal.STREAM_KEY, group, record.getId());
                log.info("[UserWithdrawalConsumer] 탈퇴 회원 데이터 정리 완료 - group: {}, userId: {}", group, userId);
            } catch (Exception e) {
                log.error("[UserWithdrawalConsumer] 탈퇴 회원 데이터 정리 실패, 다음 주기에 다시 시도 - group: {}, userId: {}", group, userId, e);
            }
        }
    }

    /* 그룹이 없으면 스트림 처음(0)부터 읽는 그룹을 만든다(MKSTREAM). 서비스가 처음 뜨기 전에 쌓인 탈퇴도 처리하기 위해서다.
       다른 인스턴스가 먼저 만들었으면 BUSYGROUP이 오는데, 그건 이미 준비된 것이다 */
    private void ensureGroup() {
        if (groupReady) {
            return;
        }
        try {
            redis.execute((RedisCallback<Object>) connection -> {
                connection.streamCommands().xGroupCreate(
                        UserWithdrawal.STREAM_KEY.getBytes(StandardCharsets.UTF_8), group, ReadOffset.from("0"), true);
                return null;
            });
            log.info("[UserWithdrawalConsumer] 소비자 그룹 생성 - group: {}", group);
        } catch (Exception e) {
            if (!String.valueOf(rootMessage(e)).contains("BUSYGROUP")) {
                throw e;
            }
        }
        groupReady = true;
    }

    private static String rootMessage(final Throwable e) {
        Throwable t = e;
        while (t.getCause() != null) {
            t = t.getCause();
        }
        return t.getMessage();
    }
}
