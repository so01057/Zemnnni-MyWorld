/* ==========================================================================
   [myworld-plan] 생리 주기 기록/예측 비즈니스 로직 처리 클래스 (PeriodService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.period.service;

import com.zemnnni.plan.global.util.QueryRanges;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.period.constants.PeriodDayType;
import com.zemnnni.plan.domain.period.constants.PeriodMarkerType;
import com.zemnnni.plan.domain.period.dto.PeriodDayResponse;
import com.zemnnni.plan.domain.period.dto.PeriodMarkerCreateRequest;
import com.zemnnni.plan.domain.period.dto.PeriodMarkerResponse;
import com.zemnnni.plan.domain.period.dto.SharedPeriodResponse;
import com.zemnnni.plan.domain.period.entity.PlanPeriodMarker;
import com.zemnnni.plan.domain.period.repository.PlanPeriodMarkerRepository;
import com.zemnnni.plan.domain.periodshare.entity.PlanPeriodShare;
import com.zemnnni.plan.domain.periodshare.repository.PlanPeriodShareRepository;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import com.zemnnni.plan.global.integration.auth.AuthUserClient;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDate;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Optional;
import java.util.stream.Collectors;

/**
 * [PeriodService] 사용자가 남긴 생리 시작/종료 마커(각각 독립된 단일 날짜 기록)를 기반으로
 * 실제 생리 기간·다음 생리·배란일·가임기를 예측한다. 시작/종료 마커는 서로 짝지어지는
 * 별개의 기록일 뿐이고, 그 사이 기간(음영으로 보이는 날짜들)은 저장되지 않고 조회 시점에
 * 계산만 된다 - 배란일/가임기와 마찬가지로 순수 파생값.
 *
 * 주기 평균은 Clue/핑크다이어리와 동일한 "최근 주기 이동평균" 방식 - 최근 최대 6주기의
 * 평균 길이로 다음 주기를 투사하고, 배란일은 다음 생리 시작일에서 황체기(14일)를 역산해 산출한다.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-21
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class PeriodService {

    private static final int DEFAULT_CYCLE_LENGTH = 28;
    private static final int DEFAULT_PERIOD_LENGTH = 5;
    private static final int LUTEAL_PHASE_LENGTH = 14;   /* 배란일 = 다음 생리 시작일 - 14일 (표준값) */
    private static final int MIN_CYCLE_LENGTH = 21;
    private static final int MAX_CYCLE_LENGTH = 45;
    private static final int DEFAULT_HISTORY_CYCLES = 6;  /* historyCycleCount 미설정 시 기본값 - Clue와 동일하게 최근 6주기 평균 */
    private static final int MAX_FUTURE_CYCLES = 24;     /* 무한루프 방지 - 최대 약 2년치 투사 */
    private static final int FERTILE_DAYS_BEFORE_OVULATION = 5;
    private static final int FERTILE_DAYS_AFTER_OVULATION = 1;

    private final PlanPeriodMarkerRepository periodMarkerRepository;
    private final PlanUserSettingRepository userSettingRepository;
    private final PlanPeriodShareRepository periodShareRepository;
    private final AuthUserClient authUserClient;

    /* 수동 생성자 주입 강제 표준 준수 */
    public PeriodService(PlanPeriodMarkerRepository periodMarkerRepository, PlanUserSettingRepository userSettingRepository,
                          PlanPeriodShareRepository periodShareRepository, AuthUserClient authUserClient) {
        this.periodMarkerRepository = periodMarkerRepository;
        this.userSettingRepository = userSettingRepository;
        this.periodShareRepository = periodShareRepository;
        this.authUserClient = authUserClient;
    }

    public List<PeriodMarkerResponse> getMarkers(final String userId) {
        return periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(userId, YnUtils.Y).stream()
                .map(PeriodMarkerResponse::of)
                .collect(Collectors.toList());
    }

    @Transactional
    public PeriodMarkerResponse createMarker(final PeriodMarkerCreateRequest request, final String userId) {
        final PeriodMarkerType type = parseMarkerType(request.getType());
        if (request.getDate() == null) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_DATE_REQUIRED);
        }
        if (periodMarkerRepository.existsByUserIdAndDateAndTypeAndUseYn(userId, request.getDate(), type.name(), YnUtils.Y)) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_MARKER_DUPLICATED, request.getDate(), (type == PeriodMarkerType.START ? "시작" : "종료"));
        }

        final PlanPeriodMarker entity = PlanPeriodMarker.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .date(request.getDate())
                .type(type.name())
                .useYn(YnUtils.Y)
                .build();
        periodMarkerRepository.save(entity);

        log.info("[PeriodService] 생리 마커 생성 완료 - ID: {}, type: {}, User: {}", entity.getId(), type, userId);
        return PeriodMarkerResponse.of(entity);
    }

    @Transactional
    public PeriodMarkerResponse updateMarker(final String markerId, final PeriodMarkerCreateRequest request, final String userId) {
        final PlanPeriodMarker entity = periodMarkerRepository.findById(markerId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.PERIOD_MARKER_NOT_FOUND));
        if (!entity.getUserId().equals(userId)) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_MARKER_UPDATE_OWNER_ONLY);
        }
        if (request.getDate() == null) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_DATE_REQUIRED);
        }
        final PeriodMarkerType type = parseMarkerType(request.getType());
        if (periodMarkerRepository.existsByUserIdAndDateAndTypeAndUseYnAndIdNot(userId, request.getDate(), type.name(), YnUtils.Y, markerId)) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_MARKER_DUPLICATED, request.getDate(), (type == PeriodMarkerType.START ? "시작" : "종료"));
        }

        entity.setDate(request.getDate());
        entity.setType(type.name());
        periodMarkerRepository.save(entity);

        log.info("[PeriodService] 생리 마커 수정 완료 - ID: {}, User: {}", markerId, userId);
        return PeriodMarkerResponse.of(entity);
    }

    @Transactional
    public void deleteMarker(final String markerId, final String userId) {
        final PlanPeriodMarker entity = periodMarkerRepository.findById(markerId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.PERIOD_MARKER_NOT_FOUND));
        if (!entity.getUserId().equals(userId)) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_MARKER_DELETE_OWNER_ONLY);
        }
        periodMarkerRepository.delete(entity);
        log.info("[PeriodService] 생리 마커 삭제 완료 - ID: {}, User: {}", markerId, userId);
    }

    /* 시작 마커와 그 뒤에 이어지는(있다면) 종료 마커 하나의 짝 - 저장되는 개념이 아니라 조회 시점에만 구성됨 */
    private record MarkerSpan(LocalDate start, LocalDate end, String startMarkerId, String endMarkerId) {
    }

    /**
     * [from, to] 구간에 걸치는 생리/배란일/가임기 날짜 목록을 산출한다.
     * START/END 마커를 시간순으로 훑으며 짝을 지어 실제 생리 기간을 구성하고(끝나지 않은 시작·주인 없는
     * 종료는 평균 기간으로 보정), 마지막 시작일 뒤로 평균/수동 주기 길이만큼 미래 주기를 이어 붙인다.
     */
    public List<PeriodDayResponse> getPredictions(final String userId, final LocalDate from, final LocalDate to) {
        QueryRanges.check(from, to);
        final List<PlanPeriodMarker> markers = periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(userId, YnUtils.Y);
        if (markers.isEmpty()) {
            return List.of();
        }

        final List<LocalDate> startDates = markers.stream()
                .filter(m -> PeriodMarkerType.START.name().equals(m.getType()))
                .map(PlanPeriodMarker::getDate)
                .sorted()
                .toList();
        if (startDates.isEmpty()) {
            return List.of(); /* 종료 마커만 있고 시작 마커가 하나도 없으면 주기를 산정할 근거가 없음 */
        }

        final List<MarkerSpan> actualSpans = buildActualSpans(markers);

        final Optional<PlanUserSetting> userSetting = userSettingRepository.findByUserId(userId);
        final Integer manualCycleLength = userSetting.map(PlanUserSetting::getDefaultCycleLength).orElse(null);
        final int historyCount = userSetting.map(PlanUserSetting::getHistoryCycleCount).orElse(DEFAULT_HISTORY_CYCLES);
        /* 수동 설정값이 있으면 항상 우선(FIXED 모드) - 주기가 불규칙해 평균이 부정확한 사용자를 위한 오버라이드 */
        final int avgCycleLength = manualCycleLength != null ? manualCycleLength : computeAverageCycleLength(startDates, historyCount);
        final int avgPeriodLength = computeAveragePeriodLength(actualSpans, historyCount);

        /* 마지막 시작일 뒤로 평균 주기 길이만큼 이어 붙여 향후 시작일 시퀀스 생성 */
        final List<LocalDate> projectedStarts = new ArrayList<>();
        LocalDate cursor = startDates.get(startDates.size() - 1);
        int guard = 0;
        while (cursor.isBefore(to) && guard++ < MAX_FUTURE_CYCLES) {
            cursor = cursor.plusDays(avgCycleLength);
            projectedStarts.add(cursor);
        }

        final List<PeriodDayResponse> result = new ArrayList<>();

        /* 실제 마커 기반 기간 - 시작일(day 0)/종료일 자리에만 markerId를 채워 캘린더에서 바로 수정 진입 가능 */
        for (MarkerSpan span : actualSpans) {
            if (span.start() == null) {
                /* 주인 없는 종료 마커 - 단독 하루짜리 표시로만 남김 */
                addIfInRange(result, span.end(), PeriodDayType.PERIOD, false, span.endMarkerId(), PeriodMarkerType.END.name(), from, to);
                continue;
            }
            final int length = span.end() != null
                    ? (int) ChronoUnit.DAYS.between(span.start(), span.end()) + 1
                    : avgPeriodLength; /* 아직 종료 마커가 없는 진행 중인 주기는 평균 기간으로 잠정 표시 */
            for (int d = 0; d < length; d++) {
                final LocalDate day = span.start().plusDays(d);
                String markerId = null;
                String markerType = null;
                if (d == 0) {
                    markerId = span.startMarkerId();
                    markerType = PeriodMarkerType.START.name();
                } else if (span.end() != null && day.equals(span.end())) {
                    markerId = span.endMarkerId();
                    markerType = PeriodMarkerType.END.name();
                }
                addIfInRange(result, day, PeriodDayType.PERIOD, false, markerId, markerType, from, to);
            }
        }

        /* 향후 예측 기간 - 마커가 없으니 markerId는 항상 null */
        for (LocalDate pStart : projectedStarts) {
            for (int d = 0; d < avgPeriodLength; d++) {
                addIfInRange(result, pStart.plusDays(d), PeriodDayType.PERIOD, true, null, null, from, to);
            }
        }

        /* 배란일/가임기 - 실제 + 예측 시작일을 하나의 시퀀스로 합쳐 인접한 쌍마다 역산 */
        final List<LocalDate> allStartsSeq = new ArrayList<>(startDates);
        allStartsSeq.addAll(projectedStarts);
        for (int i = 0; i + 1 < allStartsSeq.size(); i++) {
            final LocalDate nextStart = allStartsSeq.get(i + 1);
            final boolean ovulationProjected = (i + 1) >= startDates.size();
            final LocalDate ovulation = nextStart.minusDays(LUTEAL_PHASE_LENGTH);
            addIfInRange(result, ovulation, PeriodDayType.OVULATION, ovulationProjected, null, null, from, to);
            for (int d = -FERTILE_DAYS_BEFORE_OVULATION; d <= FERTILE_DAYS_AFTER_OVULATION; d++) {
                addIfInRange(result, ovulation.plusDays(d), PeriodDayType.FERTILE, ovulationProjected, null, null, from, to);
            }
        }
        return result;
    }

    /**
     * 나를 viewer로 등록한(=코드를 입력해 1:1로 연결된) 모든 owner에 대해 "실제로 확정된" 생리 기간과
     * "다음 예정일" 1건을 모아 반환한다. 캘린더와는 완전히 무관하고, 코드로 연결된 상대인지만 본다.
     * markerId는 애초에 내려주지 않으므로 캘린더 화면에서 수정 진입은 불가.
     */
    public List<SharedPeriodResponse> getSharedPeriods(final String viewerId, final LocalDate from, final LocalDate to) {
        QueryRanges.check(from, to);
        final List<PlanPeriodShare> myConnections = periodShareRepository.findAllByViewerIdAndUseYn(viewerId, YnUtils.Y);

        final List<SharedPeriodResponse> result = new ArrayList<>();
        for (PlanPeriodShare share : myConnections) {
            final String ownerId = share.getOwnerId();
            final List<PlanPeriodMarker> markers =
                    periodMarkerRepository.findAllByUserIdAndUseYnOrderByDateAscCreateDtAsc(ownerId, YnUtils.Y);
            if (markers.isEmpty()) {
                continue;
            }
            final String nickname = resolveOwnerDisplayName(share);

            /* 확정된(시작~종료 모두 기록된) 기간만 - 진행 중/짝 없는 기록은 제외 */
            for (MarkerSpan span : buildActualSpans(markers)) {
                if (span.start() == null || span.end() == null) {
                    continue;
                }
                if (span.end().isBefore(from) || span.start().isAfter(to)) {
                    continue;
                }
                result.add(SharedPeriodResponse.builder()
                        .userId(ownerId).startDate(span.start()).endDate(span.end()).predicted(false).nickname(nickname).build());
            }

            /* 다음 예정일 1건 - 상대가 미리 준비할 수 있도록 예측 구간도 공유 대상에 포함 */
            final Optional<PlanUserSetting> ownerSetting = userSettingRepository.findByUserId(ownerId);
            final Integer manualCycleLength = ownerSetting.map(PlanUserSetting::getDefaultCycleLength).orElse(null);
            final int ownerHistoryCount = ownerSetting.map(PlanUserSetting::getHistoryCycleCount).orElse(DEFAULT_HISTORY_CYCLES);
            computeNextProjectedSpan(markers, manualCycleLength, ownerHistoryCount).ifPresent(next -> {
                if (!(next.end().isBefore(from) || next.start().isAfter(to))) {
                    result.add(SharedPeriodResponse.builder()
                            .userId(ownerId).startDate(next.start()).endDate(next.end()).predicted(true).nickname(nickname).build());
                }
            });
        }

        result.sort(Comparator.comparing(SharedPeriodResponse::getStartDate));
        return result;
    }

    /* label을 owner가 지정해뒀으면 그걸, 아니면 owner의 계정 닉네임을 표시명으로 씀 */
    private String resolveOwnerDisplayName(final PlanPeriodShare share) {
        if (share.getLabel() != null && !share.getLabel().isBlank()) {
            return share.getLabel();
        }
        final String ownerId = share.getOwnerId();
        return authUserClient.findNickname(ownerId)
                .orElseGet(() -> "멤버 " + ownerId.substring(Math.max(0, ownerId.length() - 4)).toUpperCase());
    }

    /* 마지막 실제 시작일 뒤로 평균(또는 수동) 주기 길이만큼 이어 붙인 "바로 다음" 예정 기간 1건만 계산 */
    private Optional<MarkerSpan> computeNextProjectedSpan(final List<PlanPeriodMarker> markers, final Integer manualCycleLength, final int historyCount) {
        final List<LocalDate> startDates = markers.stream()
                .filter(m -> PeriodMarkerType.START.name().equals(m.getType()))
                .map(PlanPeriodMarker::getDate)
                .sorted()
                .toList();
        if (startDates.isEmpty()) {
            return Optional.empty();
        }

        final int avgCycleLength = manualCycleLength != null ? manualCycleLength : computeAverageCycleLength(startDates, historyCount);
        final int avgPeriodLength = computeAveragePeriodLength(buildActualSpans(markers), historyCount);

        final LocalDate nextStart = startDates.get(startDates.size() - 1).plusDays(avgCycleLength);
        final LocalDate nextEnd = nextStart.plusDays(avgPeriodLength - 1);
        return Optional.of(new MarkerSpan(nextStart, nextEnd, null, null));
    }


    /* 시간순으로 마커를 훑으며 START→END를 짝짓는다. 짝을 못 찾은 시작/종료는 start 또는 end만 채워진 채로 남긴다 */
    private List<MarkerSpan> buildActualSpans(final List<PlanPeriodMarker> markers) {
        final List<MarkerSpan> spans = new ArrayList<>();
        PlanPeriodMarker openStart = null;
        for (PlanPeriodMarker marker : markers) {
            if (PeriodMarkerType.START.name().equals(marker.getType())) {
                if (openStart != null) {
                    /* 종료 없이 다음 시작이 와버린 경우 - 이전 시작은 미종료 상태로 확정 */
                    spans.add(new MarkerSpan(openStart.getDate(), null, openStart.getId(), null));
                }
                openStart = marker;
            } else {
                if (openStart != null) {
                    spans.add(new MarkerSpan(openStart.getDate(), marker.getDate(), openStart.getId(), marker.getId()));
                    openStart = null;
                } else {
                    /* 짝지을 시작이 없는 종료 마커 - 데이터는 보존하되 단독 표시 */
                    spans.add(new MarkerSpan(null, marker.getDate(), null, marker.getId()));
                }
            }
        }
        if (openStart != null) {
            spans.add(new MarkerSpan(openStart.getDate(), null, openStart.getId(), null));
        }
        return spans;
    }

    private void addIfInRange(final List<PeriodDayResponse> acc, final LocalDate date, final PeriodDayType type,
                               final boolean predicted, final String markerId, final String markerType,
                               final LocalDate from, final LocalDate to) {
        if (date.isBefore(from) || date.isAfter(to)) {
            return;
        }
        acc.add(PeriodDayResponse.builder()
                .date(date).type(type.name()).predicted(predicted)
                .markerId(markerId).markerType(markerType)
                .build());
    }

    /* 최근 N(historyCount)주기 간격의 평균 - 데이터가 1건 이하면 기본 28일 사용, 극단값은 21~45일로 클램프 */
    private int computeAverageCycleLength(final List<LocalDate> starts, final int historyCount) {
        if (starts.size() < 2) {
            return DEFAULT_CYCLE_LENGTH;
        }
        final List<Integer> intervals = new ArrayList<>();
        for (int i = 1; i < starts.size(); i++) {
            intervals.add((int) ChronoUnit.DAYS.between(starts.get(i - 1), starts.get(i)));
        }
        final List<Integer> recent = intervals.subList(Math.max(0, intervals.size() - historyCount), intervals.size());
        final double avg = recent.stream().mapToInt(Integer::intValue).average().orElse(DEFAULT_CYCLE_LENGTH);
        return Math.min(MAX_CYCLE_LENGTH, Math.max(MIN_CYCLE_LENGTH, (int) Math.round(avg)));
    }

    /* 시작/종료가 모두 확정된 기간만 모아 최근 N(historyCount)개 평균 - 하나도 없으면 기본 5일 사용 */
    private int computeAveragePeriodLength(final List<MarkerSpan> spans, final int historyCount) {
        final List<Integer> lengths = spans.stream()
                .filter(s -> s.start() != null && s.end() != null)
                .map(s -> (int) ChronoUnit.DAYS.between(s.start(), s.end()) + 1)
                .toList();
        if (lengths.isEmpty()) {
            return DEFAULT_PERIOD_LENGTH;
        }
        final List<Integer> recent = lengths.subList(Math.max(0, lengths.size() - historyCount), lengths.size());
        final double avg = recent.stream().mapToInt(Integer::intValue).average().orElse(DEFAULT_PERIOD_LENGTH);
        return Math.max(1, (int) Math.round(avg));
    }

    private PeriodMarkerType parseMarkerType(final String value) {
        try {
            return PeriodMarkerType.valueOf(value);
        } catch (Exception e) {
            throw new ZemnnniException(PlanErrorCode.PERIOD_MARKER_TYPE_INVALID);
        }
    }
}
