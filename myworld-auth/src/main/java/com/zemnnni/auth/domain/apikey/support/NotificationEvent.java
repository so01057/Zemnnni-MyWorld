/**
 * @작성자 : zemnnni
 * @파일명 : NotificationEvent
 * @작성일 : 2026-12-31
 * @설명 : 알림 이벤트 계약(docs/reference/notification-events.md)의 메시지 하나(T-159g). Go notifyevent.Event와 같은 규칙으로 검사하며,
 *         맞지 않으면 만들어지지 않는다. 예외 문구에는 칸 이름만 있고 값은 없다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.common.util.UlidUtils;

import java.time.Instant;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.function.IntPredicate;
import java.util.regex.Pattern;

public record NotificationEvent(String eventId, String userId, String service, String type, String title, String body,
                                String path, String level, String dedupeKey, Instant occurredAt) {

    public static final String STREAM = "myworld:events:notification";
    public static final String SERVICE_SYSTEM = "system";
    public static final String LEVEL_IMPORTANT = "important";

    private static final String VERSION = "1";
    private static final Set<String> SERVICES = Set.of("plan", "invest", "portfolio", "blog", "yuunnmy", SERVICE_SYSTEM);
    private static final Set<String> LEVELS = Set.of("info", LEVEL_IMPORTANT);
    private static final Pattern ULID = Pattern.compile("[0-7][0-9a-hjkmnp-tv-z]{25}", Pattern.CASE_INSENSITIVE);
    private static final Pattern TYPE = Pattern.compile("[a-z0-9_.-]{1,60}");

    public NotificationEvent {
        require(eventId != null && ULID.matcher(eventId).matches(), "eventId");
        requireLine(userId, 50, "userId");
        require(service != null && SERVICES.contains(service), "service");
        require(type != null && TYPE.matcher(type).matches(), "type");
        requireLine(title, 200, "title");
        require(isText(body, 1000), "body");
        require(isPath(path), "path");
        require(level != null && LEVELS.contains(level), "level");
        requireLine(dedupeKey, 200, "dedupeKey");
        require(occurredAt != null, "occurredAt");
        final int year = occurredAt.atOffset(ZoneOffset.UTC).getYear();
        require(year >= 1 && year <= 9999, "occurredAt");
    }

    /* 보낼 때마다 부른다. eventId는 늘 새로 만든다. 같은 일을 가리키는 것은 dedupeKey다 */
    public static NotificationEvent important(final String userId, final String service, final String type, final String title,
                                              final String body, final String dedupeKey, final Instant occurredAt) {
        return new NotificationEvent(UlidUtils.generate(), userId, service, type, title, body, "", LEVEL_IMPORTANT, dedupeKey, occurredAt);
    }

    /* 스트림에 넣을 칸. 계약의 순서대로다 */
    public Map<String, String> fields() {
        final Map<String, String> fields = new LinkedHashMap<>();
        fields.put("version", VERSION);
        fields.put("eventId", eventId);
        fields.put("userId", userId);
        fields.put("service", service);
        fields.put("type", type);
        fields.put("title", title);
        fields.put("body", body);
        fields.put("path", path);
        fields.put("level", level);
        fields.put("dedupeKey", dedupeKey);
        fields.put("occurredAt", occurredAt.truncatedTo(ChronoUnit.SECONDS).toString());
        return fields;
    }

    private static void requireLine(final String value, final int maxLength, final String field) {
        require(isText(value, maxLength) && !contains(value, Character::isISOControl)
                && contains(value, c -> !Character.isWhitespace(c) && !Character.isSpaceChar(c)), field);
    }

    private static boolean isPath(final String value) {
        return isText(value, 500) && !contains(value, Character::isISOControl)
                && (value.isEmpty() || (value.startsWith("/") && !value.startsWith("//") && !value.contains("\\")));
    }

    /* 여러 줄일 수 있는 값. NUL, 짝 없는 surrogate, 방향 바꿈 문자를 받지 않는다 */
    private static boolean isText(final String value, final int maxLength) {
        return value != null && value.codePointCount(0, value.length()) <= maxLength
                && !contains(value, c -> c == 0 || (c >= 0xD800 && c <= 0xDFFF) || (c >= 0x202A && c <= 0x202E) || (c >= 0x2066 && c <= 0x2069));
    }

    private static boolean contains(final String value, final IntPredicate character) {
        return value.codePoints().anyMatch(character);
    }

    private static void require(final boolean valid, final String field) {
        if (!valid) {
            throw new IllegalArgumentException("[NotificationEvent] 알림 이벤트 계약에 맞지 않음: " + field);
        }
    }
}
