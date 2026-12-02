package com.zemnnni.plan.global.util;

import com.zemnnni.plan.domain.notification.support.NotificationWindow;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.LocalTime;
import java.util.Set;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : InviteCodesTest
 * @작성일 : 2026-10-28
 * @설명 : 초대 코드 형식·중복 회피와 알림 시각 창 판정(공용 유틸, U-1)
 */
class InviteCodesTest {

    @Test
    @DisplayName("초대 코드는 8자이고 혼동되는 0·O·1·I를 쓰지 않는다")
    void format() {
        for (int i = 0; i < 200; i++) {
            assertThat(InviteCodes.random()).hasSize(InviteCodes.LENGTH).matches("[A-HJ-NP-Z2-9]{8}");
        }
    }

    @Test
    @DisplayName("이미 쓰는 코드면 쓰지 않는 코드가 나올 때까지 다시 만든다")
    void retriesWhileInUse() {
        AtomicInteger calls = new AtomicInteger();

        String code = InviteCodes.generateUnique(candidate -> calls.incrementAndGet() < 3);

        assertThat(calls.get()).isEqualTo(3);
        assertThat(code).hasSize(8);
    }

    @Test
    @DisplayName("알림 시각 창: 설정 시각(없으면 09:00)부터 10분 안이면 연다")
    void notificationWindow() {
        PlanUserSetting custom = PlanUserSetting.builder().id("s").userId("u").notificationTime(LocalTime.of(7, 30)).build();

        assertThat(NotificationWindow.isOpen(null, LocalTime.of(9, 0))).isTrue();
        assertThat(NotificationWindow.isOpen(null, LocalTime.of(9, 9))).isTrue();
        assertThat(NotificationWindow.isOpen(null, LocalTime.of(9, 10))).isFalse();
        assertThat(NotificationWindow.isOpen(null, LocalTime.of(8, 59))).isFalse();
        assertThat(Set.of(NotificationWindow.isOpen(custom, LocalTime.of(7, 35)), NotificationWindow.isOpen(custom, LocalTime.of(9, 0))))
                .containsExactlyInAnyOrder(true, false);
    }
}
