package com.zemnnni.auth.domain.apikey.support;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : NotificationEventTest
 * @작성일 : 2026-12-31
 * @설명 : 알림 이벤트 계약의 칸 검사(T-159g). 값은 Go의 go-common/notifyevent/event_test.go(TestValidate)와 같다
 */
class NotificationEventTest {

    private static final Instant AT = Instant.parse("2026-12-23T01:02:03.456Z");

    private static NotificationEvent with(final String field, final String value) {
        Map<String, String> v = new HashMap<>(Map.of("eventId", "01jfz3t4c5d6e7f8g9h0j1k2m3", "userId", "u", "service", "system",
                "type", "apikey.created", "title", "제목", "body", "본문", "path", "", "level", "important", "dedupeKey", "k"));
        v.put(field, value);
        return new NotificationEvent(v.get("eventId"), v.get("userId"), v.get("service"), v.get("type"), v.get("title"), v.get("body"),
                v.get("path"), v.get("level"), v.get("dedupeKey"), AT);
    }

    private static void accepts(final String field, final String... values) {
        for (String value : values) {
            assertThatCode(() -> with(field, value)).as(field).doesNotThrowAnyException();
        }
    }

    /* 예외 문구는 칸 이름까지만 말한다 */
    private static void refuses(final String field, final String... values) {
        for (String value : values) {
            assertThatThrownBy(() -> with(field, value)).as(field).isInstanceOf(IllegalArgumentException.class)
                    .hasMessage("[NotificationEvent] 알림 이벤트 계약에 맞지 않음: " + field);
        }
    }

    @Test
    @DisplayName("Go의 계약 검사와 같은 값을 받고 같은 값을 거절한다")
    void followsContract() {
        refuses("eventId", null, "", "not-a-ulid", "81jfz3t4c5d6e7f8g9h0j1k2m3", "01jfz3t4c5d6e7f8g9h0j1k2mu");
        accepts("eventId", "01JFZ3T4C5D6E7F8G9H0J1K2M3");
        accepts("userId", "u".repeat(50));
        refuses("userId", null, " ", "u".repeat(51));
        accepts("service", "plan", "invest", "portfolio", "blog", "yuunnmy");
        refuses("service", null, "auth", "Plan");
        accepts("type", "a".repeat(60), "a_b.c-9");
        refuses("type", null, "", "a".repeat(61), "Calendar", "a b", "abc\n");
        accepts("title", "가".repeat(200), "\uD83D\uDE00".repeat(200), "a\u2029\u202Fb", "a\u2065\u206Ab");
        refuses("title", null, "", "   ", "\u00A0", "가".repeat(201), "a\nb", "a\u202Ab", "a\u202Eb", "a\u2066b", "a\u2069b");
        accepts("body", "", "가".repeat(1000), "a\nb");
        refuses("body", null, "가".repeat(1001), "a\u0000b", "a\uD800b", "a\u202Eb", "a\u2067b");
        accepts("path", "/", "/events/1?tab=comments#c2", "/" + "a".repeat(499));
        refuses("path", null, "/" + "a".repeat(500), "events/1", "//evil.example/x", "https://evil.example/x", "javascript:alert(1)",
                "/\\evil.example", "/a\\b", "/\t/evil.example", "/a\nb", "/a\u007F", "/a\u202Eb");
        accepts("level", "info");
        refuses("level", null, "", "urgent");
        accepts("dedupeKey", "k".repeat(200));
        refuses("dedupeKey", null, "", "k".repeat(201));
    }

    @Test
    @DisplayName("시각은 1년부터 9999년 사이(UTC)만 받고 초까지의 RFC3339 UTC로 적는다")
    void occurredAt() {
        assertThat(with("title", "제목").fields()).containsEntry("occurredAt", "2026-12-23T01:02:03Z").containsEntry("version", "1");
        for (String accepted : List.of("0001-01-01T00:00:00Z", "9999-12-31T23:59:59Z")) {
            assertThat(at(Instant.parse(accepted)).fields()).containsEntry("occurredAt", accepted);
        }
        for (Instant refused : List.of(Instant.parse("0000-12-31T23:59:59Z"), Instant.parse("+10000-01-01T00:00:00Z"))) {
            assertThatThrownBy(() -> at(refused)).isInstanceOf(IllegalArgumentException.class);
        }
        assertThatThrownBy(() -> at(null)).isInstanceOf(IllegalArgumentException.class);
    }

    private static NotificationEvent at(final Instant occurredAt) {
        return NotificationEvent.important("u", "system", "apikey.created", "제목", "본문", "k", occurredAt);
    }
}
