package com.zemnnni.plan.domain.period.service;

import com.zemnnni.plan.domain.period.dto.PeriodDayResponse;
import com.zemnnni.plan.domain.period.entity.PlanPeriodMarker;
import com.zemnnni.plan.domain.period.repository.PlanPeriodMarkerRepository;
import com.zemnnni.plan.domain.periodshare.repository.PlanPeriodShareRepository;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.global.integration.auth.AuthUserClient;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : PeriodServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 생리 주기 예측 — 최근 주기 평균으로 다음 시작일을 이어 붙이고, 배란일(다음 시작 - 14일)·가임기를 역산하며,
 *        수동 주기 설정(FIXED)과 평균 범위 제한(21~45일)을 지키는지 검증 (B-1 ②)
 */
@ExtendWith(MockitoExtension.class)
class PeriodServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private PlanPeriodMarkerRepository periodMarkerRepository;
    @Mock private PlanUserSettingRepository userSettingRepository;
    @Mock private PlanPeriodShareRepository periodShareRepository;
    @Mock private AuthUserClient authUserClient;

    @InjectMocks
    private PeriodService periodService;

    private static LocalDate d(final String iso) {
        return LocalDate.parse(iso);
    }

    private static PlanPeriodMarker marker(final String id, final String date, final String type) {
        return PlanPeriodMarker.builder().id(id).userId(USER_ID).date(d(date)).type(type).useYn("Y").build();
    }

    /* 28일 간격 3주기(각 5일): 8/1~8/5, 8/29~9/2, 9/26~9/30 */
    private void regularHistory() {
        given(periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(USER_ID, "Y")).willReturn(List.of(
                marker("s1", "2026-08-01", "START"), marker("e1", "2026-08-05", "END"),
                marker("s2", "2026-08-29", "START"), marker("e2", "2026-09-02", "END"),
                marker("s3", "2026-09-26", "START"), marker("e3", "2026-09-30", "END")));
    }

    private static List<LocalDate> datesOf(final List<PeriodDayResponse> days, final String type, final boolean predicted) {
        return days.stream().filter(p -> p.getType().equals(type) && p.isPredicted() == predicted).map(PeriodDayResponse::getDate).sorted().toList();
    }

    private static List<LocalDate> range(final String from, final String to) {
        List<LocalDate> result = new ArrayList<>();
        for (LocalDate day = d(from); !day.isAfter(d(to)); day = day.plusDays(1)) {
            result.add(day);
        }
        return result;
    }

    @Test
    @DisplayName("평균 28일 주기로 다음 시작일(10/24, 11/21)을 잇고 평균 5일만큼 예정 기간으로 표시한다")
    void projectsNextPeriodsFromAverage() {
        regularHistory();
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        List<PeriodDayResponse> days = periodService.getPredictions(USER_ID, d("2026-10-01"), d("2026-11-30"));

        List<LocalDate> expected = new ArrayList<>(range("2026-10-24", "2026-10-28"));
        expected.addAll(range("2026-11-21", "2026-11-25"));
        assertThat(datesOf(days, "PERIOD", true)).containsExactlyElementsOf(expected);
    }

    @Test
    @DisplayName("배란일은 다음 시작일 14일 전이고, 실제 기록 뒤 첫 예측 주기부터 예측(predicted)으로 표시한다")
    void ovulationIsFourteenDaysBeforeNextStart() {
        regularHistory();
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        List<PeriodDayResponse> days = periodService.getPredictions(USER_ID, d("2026-10-01"), d("2026-11-30"));

        assertThat(datesOf(days, "OVULATION", true)).containsExactly(d("2026-10-10"), d("2026-11-07"));
        assertThat(datesOf(days, "FERTILE", true)).containsAll(range("2026-10-05", "2026-10-11"));
    }

    @Test
    @DisplayName("실제 기록 기간은 예측이 아니며, 시작·종료일에 마커 ID가 붙는다")
    void actualSpansCarryMarkerIds() {
        regularHistory();
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        List<PeriodDayResponse> days = periodService.getPredictions(USER_ID, d("2026-09-26"), d("2026-09-30"));

        assertThat(datesOf(days, "PERIOD", false)).containsExactlyElementsOf(range("2026-09-26", "2026-09-30"));
        assertThat(days).anySatisfy(p -> {
            assertThat(p.getDate()).isEqualTo(d("2026-09-26"));
            assertThat(p.getMarkerId()).isEqualTo("s3");
            assertThat(p.getMarkerType()).isEqualTo("START");
        });
        assertThat(days).anySatisfy(p -> {
            assertThat(p.getDate()).isEqualTo(d("2026-09-30"));
            assertThat(p.getMarkerId()).isEqualTo("e3");
        });
    }

    @Test
    @DisplayName("수동 주기(30일)를 설정하면 평균 대신 그 값으로 다음 시작일을 잇는다")
    void manualCycleLengthOverridesAverage() {
        regularHistory();
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.of(
                PlanUserSetting.builder().id("set").userId(USER_ID).defaultCycleLength(30).build()));

        List<PeriodDayResponse> days = periodService.getPredictions(USER_ID, d("2026-10-01"), d("2026-11-30"));

        assertThat(datesOf(days, "PERIOD", true)).startsWith(d("2026-10-26")).contains(d("2026-11-25"));
    }

    @Test
    @DisplayName("평균 주기가 비정상적으로 길면(60일) 45일로 제한한다")
    void averageIsClamped() {
        given(periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(USER_ID, "Y")).willReturn(List.of(
                marker("s1", "2026-07-01", "START"), marker("s2", "2026-08-30", "START")));
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        List<PeriodDayResponse> days = periodService.getPredictions(USER_ID, d("2026-10-01"), d("2026-10-31"));

        /* 8/30 + 45일 = 10/14 */
        assertThat(datesOf(days, "PERIOD", true)).startsWith(d("2026-10-14"));
    }

    @Test
    @DisplayName("시작 기록이 하나도 없으면 예측하지 않는다")
    void noStartMarkersMeansNoPrediction() {
        given(periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(USER_ID, "Y"))
                .willReturn(List.of(marker("e1", "2026-09-30", "END")));

        assertThat(periodService.getPredictions(USER_ID, d("2026-10-01"), d("2026-10-31"))).isEmpty();
    }
}
