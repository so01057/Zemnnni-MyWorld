package com.myworld.yuunnmy.desktop;

import org.junit.jupiter.api.Test;

import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertThrows;

/**
 * @작성자 : zemnnni
 * @파일명 : PublishGuardTest
 * @작성일 : 2026-12-19
 * @설명 : 발행 안전장치 단위 테스트.
 */
class PublishGuardTest {

    @Test
    void 글자에_발행이_있으면_멈춘다() {
        assertThrows(PublishClickRefusedException.class, () -> PublishGuard.check("시험", "발행", Map.of()));
        assertThrows(PublishClickRefusedException.class, () -> PublishGuard.check("시험", " 지금 발행하기 ", null));
    }

    @Test
    void 속성_이름이나_값에_발행이_있으면_멈춘다() {
        assertThrows(PublishClickRefusedException.class,
                () -> PublishGuard.check("시험", "올리기", Map.of("aria-label", "발행")));
        assertThrows(PublishClickRefusedException.class,
                () -> PublishGuard.check("시험", "", Map.of("class", "publish_btn__m9KHH")));
        assertThrows(PublishClickRefusedException.class,
                () -> PublishGuard.check("시험", "", Map.of("owner.data-click-area", "tpb.PUBLISH")));
        assertThrows(PublishClickRefusedException.class,
                () -> PublishGuard.check("시험", "", Map.of("data-publish", "y")));
    }

    @Test
    void 임시저장과_빈_대상은_통과한다() {
        assertDoesNotThrow(() -> PublishGuard.check("시험", "저장", Map.of("class", "save_btn__bzc5B")));
        assertDoesNotThrow(() -> PublishGuard.check("시험", null, null));
        assertDoesNotThrow(() -> PublishGuard.check("시험", "", Map.of()));
    }
}
