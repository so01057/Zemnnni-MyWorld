package com.zemnnni.auth.domain.apikey.support;

import org.springframework.data.redis.RedisConnectionFailureException;
import org.springframework.data.redis.connection.RedisStreamCommands.XAddOptions;
import org.springframework.data.redis.connection.stream.MapRecord;
import org.springframework.data.redis.connection.stream.RecordId;
import org.springframework.data.redis.core.StreamOperations;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.data.redis.core.script.RedisScript;

import java.time.Duration;
import java.util.Arrays;
import java.util.Collection;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyCollection;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : FakeApiKeyRedis
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키의 Redis 스크립트를 메모리의 표로 흉내 낸다(T-159e). 시각은 흐르지 않는다.
 *        스크립트 자체는 진짜 Redis에 붙는 ApiKeyRedisPostgresTest가 본다.
 */
public final class FakeApiKeyRedis {

    private static final Runnable NOTHING = () -> { };

    public final Map<String, String> values = new ConcurrentHashMap<>();
    public final Map<String, Duration> ttls = new ConcurrentHashMap<>();
    public final Map<String, Integer> creates = new ConcurrentHashMap<>();
    /* 알림 스트림에 들어간 메시지 */
    public final List<Map<Object, Object>> events = new CopyOnWriteArrayList<>();
    public volatile boolean down;
    /* 스트림 쓰기만 실패한다 */
    public volatile boolean streamDown;
    /* 한 번만 돈다 */
    private Runnable afterOpen = NOTHING;
    private Runnable beforeWrite = NOTHING;
    private Runnable afterRemove = NOTHING;

    @SuppressWarnings("unchecked")
    public void install(final StringRedisTemplate template) {
        final ValueOperations<String, String> operations = mock(ValueOperations.class);
        given(template.opsForValue()).willReturn(operations);
        given(operations.multiGet(anyCollection())).willAnswer(call -> {
            failWhenDown();
            return call.<Collection<String>>getArgument(0).stream().map(values::get).toList();
        });
        given(template.delete(anyString())).willAnswer(call -> {
            failWhenDown();
            return creates.remove(call.<String>getArgument(0)) != null;
        });
        final StreamOperations<String, Object, Object> streams = mock(StreamOperations.class);
        given(template.opsForStream()).willReturn(streams);
        given(streams.add(any(MapRecord.class), any(XAddOptions.class))).willAnswer(call -> {
            failWhenDown();
            final MapRecord<String, Object, Object> message = call.getArgument(0);
            final XAddOptions options = call.getArgument(1);
            if (streamDown || !NotificationEvent.STREAM.equals(message.getStream()) || options.getMaxlen() != 10_000L) {
                throw new RedisConnectionFailureException("made-up stream outage");
            }
            events.add(message.getValue());
            return RecordId.of(events.size(), 0);
        });
        given(template.execute(any(RedisScript.class), anyList(), any(Object[].class))).willAnswer(call -> {
            failWhenDown();
            final Object[] all = call.getArguments();
            final List<String> args = Arrays.stream(all, 2, all.length).map(String::valueOf).toList();
            return run(call.getArgument(0), call.getArgument(1), args);
        });
    }

    /* 쓰기표를 내준 바로 뒤 */
    public synchronized void afterNextOpen(final Runnable work) {
        afterOpen = work;
    }

    public synchronized void beforeNextWrite(final Runnable work) {
        beforeWrite = work;
    }

    public synchronized void afterNextRemove(final Runnable work) {
        afterRemove = work;
    }

    /* 게이트웨이가 읽는 키의 이름만 */
    public List<String> mirroredKeys() {
        return values.keySet().stream().filter(key -> key.matches("auth:apikey:[0-9a-f]{64}")).toList();
    }

    private Object run(final RedisScript<?> script, final List<String> keys, final List<String> args) {
        if (script == RedisWindowCounter.TAKE) {
            final int used = creates.merge(keys.get(0), 1, Integer::sum);
            return used > Integer.parseInt(args.get(0)) ? Long.parseLong(args.get(1)) : 0L;
        }
        if (script == ApiKeyRedisStore.OPEN_WRITE) {
            final String ticket = "0:" + values.getOrDefault(keys.get(0), "");
            takeAfterOpen().run();
            return ticket;
        }
        if (script == ApiKeyRedisStore.WRITE) {
            take(true).run();
            if (!args.get(0).equals("0:" + values.getOrDefault(keys.get(0), ""))) {
                return 0L;
            }
            for (int i = 1; i < keys.size(); i++) {
                values.put(keys.get(i), args.get(i + 2));
                ttls.put(keys.get(i), Duration.ofSeconds(Long.parseLong(args.get(2))));
            }
            return 1L;
        }
        if (script == ApiKeyRedisStore.REMOVE) {
            values.put(keys.get(0), args.get(0));
            keys.stream().skip(1).forEach(values::remove);
            take(false).run();
            return 1L;
        }
        throw new IllegalArgumentException("모르는 스크립트");
    }

    private void failWhenDown() {
        if (down) {
            throw new RedisConnectionFailureException("made-up outage");
        }
    }

    private synchronized Runnable takeAfterOpen() {
        final Runnable work = afterOpen;
        afterOpen = NOTHING;
        return work;
    }

    private synchronized Runnable take(final boolean write) {
        final Runnable work = write ? beforeWrite : afterRemove;
        if (write) {
            beforeWrite = NOTHING;
        } else {
            afterRemove = NOTHING;
        }
        return work;
    }
}
