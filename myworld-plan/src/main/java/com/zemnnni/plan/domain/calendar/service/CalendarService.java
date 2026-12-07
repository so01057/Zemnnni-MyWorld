/* ==========================================================================
   [myworld-plan] 공유 캘린더 비즈니스 로직 처리 클래스 (CalendarService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.calendar.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.calendar.dto.CalendarCreateRequest;
import com.zemnnni.plan.domain.calendar.dto.CalendarMemberResponse;
import com.zemnnni.plan.domain.calendar.dto.CalendarResponse;
import com.zemnnni.plan.domain.calendar.dto.CalendarUpdateRequest;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendar;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarRepository;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceExclusionRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleRepository;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import com.zemnnni.plan.global.integration.auth.MemberDisplayNameResolver;
import com.zemnnni.plan.global.util.InviteCodes;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.Comparator;
import java.util.List;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class CalendarService {

    private static final String ROLE_OWNER  = "OWNER";
    private static final String ROLE_MEMBER = "MEMBER";
    /* 멤버 가입 순서대로 자동 배정되는 색 팔레트 - 서로 구분되게 채도/명도를 고르게 분산 */
    private static final String[] MEMBER_COLOR_PALETTE = {
            "#3172E0", "#E0527A", "#2FAE66", "#F5A623", "#8B5CF6", "#00B8D9", "#E8590C", "#5E6AD2",
    };

    private final PlanCalendarRepository calendarRepository;
    private final PlanCalendarMemberRepository memberRepository;
    private final PlanEventRepository eventRepository;
    private final PlanEventCommentRepository eventCommentRepository;
    private final PlanEventAssigneeRepository eventAssigneeRepository;
    private final PlanEventTodoRepository eventTodoRepository;
    private final PlanRecurrenceRuleRepository recurrenceRuleRepository;
    private final PlanRecurrenceExclusionRepository recurrenceExclusionRepository;
    private final PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository;
    private final MemberDisplayNameResolver displayNameResolver;

    /* 수동 생성자 주입 강제 표준 준수 */
    public CalendarService(PlanCalendarRepository calendarRepository, PlanCalendarMemberRepository memberRepository, PlanEventRepository eventRepository,
                            PlanEventCommentRepository eventCommentRepository, PlanEventAssigneeRepository eventAssigneeRepository,
                            PlanEventTodoRepository eventTodoRepository,
                            PlanRecurrenceRuleRepository recurrenceRuleRepository, PlanRecurrenceExclusionRepository recurrenceExclusionRepository,
                            PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository,
                            MemberDisplayNameResolver displayNameResolver) {
        this.calendarRepository               = calendarRepository;
        this.memberRepository                 = memberRepository;
        this.eventRepository                  = eventRepository;
        this.recurrenceRuleRepository         = recurrenceRuleRepository;
        this.recurrenceExclusionRepository    = recurrenceExclusionRepository;
        this.recurrenceRuleAssigneeRepository = recurrenceRuleAssigneeRepository;
        this.eventCommentRepository           = eventCommentRepository;
        this.eventAssigneeRepository          = eventAssigneeRepository;
        this.eventTodoRepository              = eventTodoRepository;
        this.displayNameResolver              = displayNameResolver;
    }

    @Transactional
    public CalendarResponse createCalendar(final CalendarCreateRequest request, final String userId) {
        log.debug("[CalendarService] 캘린더 신규 생성 시작 - User: {}", userId);

        final PlanCalendar calendar = PlanCalendar.builder()
                .id(UlidUtils.generate())
                .calendarName(request.getCalendarName())
                .color(request.getColor() != null ? request.getColor() : "#3172E0")
                .ownerId(userId)
                .inviteCode(InviteCodes.generateUnique(calendarRepository::existsByInviteCode))
                .useYn(YnUtils.Y)
                .build();
        calendarRepository.save(calendar);

        memberRepository.save(PlanCalendarMember.builder()
                .id(UlidUtils.generate())
                .calendarId(calendar.getId())
                .userId(userId)
                .memberRole(ROLE_OWNER)
                .color(MEMBER_COLOR_PALETTE[0])
                .build());

        log.info("[CalendarService] 캘린더 생성 완료 - ID: {}, Owner: {}", calendar.getId(), userId);
        return CalendarResponse.of(calendar, ROLE_OWNER);
    }

    public List<CalendarResponse> getMyCalendars(final String userId) {
        final List<PlanCalendarMember> myMemberships = memberRepository.findAllByUserId(userId);
        if (myMemberships.isEmpty()) {
            return List.of();
        }

        return myMemberships.stream()
                .map(m -> calendarRepository.findById(m.getCalendarId())
                        .filter(c -> YnUtils.isY(c.getUseYn()))
                        .map(c -> CalendarResponse.of(c, m.getMemberRole())))
                .filter(java.util.Optional::isPresent)
                .map(java.util.Optional::get)
                .collect(Collectors.toList());
    }

    @Transactional
    public CalendarResponse getCalendar(final String calendarId, final String userId) {
        final PlanCalendar calendar = findActiveCalendar(calendarId);
        final PlanCalendarMember myMembership = requireMembership(calendarId, userId);

        final List<CalendarMemberResponse> members = ensureMemberColors(calendarId).stream()
                .map(m -> CalendarMemberResponse.of(m, displayNameResolver.resolve(m.getUserId(), m.getNickname())))
                .collect(Collectors.toList());

        return CalendarResponse.ofDetail(calendar, myMembership.getMemberRole(), members);
    }

    @Transactional
    public CalendarResponse updateCalendar(final String calendarId, final CalendarUpdateRequest request, final String userId) {
        final PlanCalendar calendar = findActiveCalendar(calendarId);
        requireOwner(calendarId, userId);

        if (request.getCalendarName() != null && !request.getCalendarName().isBlank()) {
            calendar.setCalendarName(request.getCalendarName());
        }
        if (request.getColor() != null && !request.getColor().isBlank()) {
            calendar.setColor(request.getColor());
        }
        calendarRepository.save(calendar);

        log.info("[CalendarService] 캘린더 수정 완료 - ID: {}", calendarId);
        return CalendarResponse.of(calendar, ROLE_OWNER);
    }

    @Transactional
    public void deleteCalendar(final String calendarId, final String userId) {
        findActiveCalendar(calendarId);
        requireOwner(calendarId, userId);

        purgeCalendar(calendarId);
        log.info("[CalendarService] 캘린더 삭제 완료 - ID: {}, Operator: {}", calendarId, userId);
    }

    @Transactional
    public CalendarResponse joinByInviteCode(final String inviteCode, final String userId) {
        final PlanCalendar calendar = calendarRepository.findByInviteCode(inviteCode)
                .filter(c -> YnUtils.isY(c.getUseYn()))
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.INVITE_CODE_INVALID));

        if (memberRepository.existsByCalendarIdAndUserId(calendar.getId(), userId)) {
            throw new ZemnnniException(PlanErrorCode.CALENDAR_ALREADY_JOINED);
        }

        final int memberCount = (int) memberRepository.countByCalendarId(calendar.getId());
        memberRepository.save(PlanCalendarMember.builder()
                .id(UlidUtils.generate())
                .calendarId(calendar.getId())
                .userId(userId)
                .memberRole(ROLE_MEMBER)
                .color(MEMBER_COLOR_PALETTE[memberCount % MEMBER_COLOR_PALETTE.length])
                .build());

        log.info("[CalendarService] 초대 코드로 캘린더 참여 완료 - CalendarId: {}, User: {}", calendar.getId(), userId);
        return CalendarResponse.of(calendar, ROLE_MEMBER);
    }

    @Transactional
    public void removeMember(final String calendarId, final String targetUserId, final String requesterId) {
        findActiveCalendar(calendarId);
        final PlanCalendarMember target = memberRepository.findByCalendarIdAndUserId(calendarId, targetUserId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.CALENDAR_MEMBER_NOT_FOUND));

        final boolean isSelfLeave = requesterId.equals(targetUserId);
        if (!isSelfLeave) {
            requireOwner(calendarId, requesterId);
        }
        if (ROLE_OWNER.equals(target.getMemberRole())) {
            throw new ZemnnniException(PlanErrorCode.CALENDAR_OWNER_CANNOT_LEAVE);
        }

        memberRepository.deleteByCalendarIdAndUserId(calendarId, targetUserId);
        final int eventAssignees = eventAssigneeRepository.deleteAllByCalendarIdAndUserId(calendarId, targetUserId);
        final int ruleAssignees = recurrenceRuleAssigneeRepository.deleteAllByCalendarIdAndUserId(calendarId, targetUserId);
        log.info("[CalendarService] 캘린더 멤버 제거 완료 - CalendarId: {}, Target: {}, Requester: {}, 담당 해제 일정: {}, 규칙: {}",
                calendarId, targetUserId, requesterId, eventAssignees, ruleAssignees);
    }

    /* 캘린더 안에서만 통용되는 내 별명 설정 - 다른 멤버의 별명은 바꿀 수 없음(본인만 수정 가능) */
    @Transactional
    public CalendarMemberResponse updateMyNickname(final String calendarId, final String nickname, final String userId) {
        findActiveCalendar(calendarId);
        final PlanCalendarMember membership = requireMembership(calendarId, userId);

        final String trimmed = nickname == null ? null : nickname.trim();
        if (trimmed != null && trimmed.length() > 50) {
            throw new ZemnnniException(PlanErrorCode.MEMBER_NICKNAME_TOO_LONG);
        }
        membership.setNickname(trimmed == null || trimmed.isBlank() ? null : trimmed);
        memberRepository.save(membership);

        log.info("[CalendarService] 멤버 별명 수정 완료 - CalendarId: {}, User: {}", calendarId, userId);
        return CalendarMemberResponse.of(membership, displayNameResolver.resolve(membership.getUserId(), membership.getNickname()));
    }

    @Transactional
    public CalendarResponse regenerateInviteCode(final String calendarId, final String userId) {
        final PlanCalendar calendar = findActiveCalendar(calendarId);
        requireOwner(calendarId, userId);

        calendar.setInviteCode(InviteCodes.generateUnique(calendarRepository::existsByInviteCode));
        calendarRepository.save(calendar);

        log.info("[CalendarService] 초대 코드 재발급 완료 - CalendarId: {}", calendarId);
        return CalendarResponse.of(calendar, ROLE_OWNER);
    }

    /**
     * 탈퇴한 회원을 모든 캘린더에서 뺀다 (DM-1). 여러 번 불려도 결과가 같다.
     * 주인인 캘린더는 다른 멤버가 있으면 가장 먼저 들어온 멤버에게 주인을 넘기고, 혼자였으면 일정·규칙까지 모두 지운다.
     * 멤버였던 캘린더는 나가기와 같이 멤버 행과 그 캘린더의 담당자 지정을 지운다. 탈퇴한 회원이 쓴 일정·댓글은 공유 기록이라 남긴다.
     *
     * @return 주인을 넘긴 캘린더 수, 지운 캘린더 수, 멤버로 있다 빠진 캘린더 수
     */
    @Transactional
    public CalendarRelease releaseCalendarsOf(final String userId) {
        int transferred = 0;
        int purged = 0;
        int left = 0;
        for (PlanCalendarMember membership : memberRepository.findAllByUserId(userId)) {
            final String calendarId = membership.getCalendarId();
            if (ROLE_OWNER.equals(membership.getMemberRole())) {
                final PlanCalendarMember successor = memberRepository.findAllByCalendarId(calendarId).stream()
                        .filter(m -> !userId.equals(m.getUserId()))
                        .min(Comparator.comparing(PlanCalendarMember::getCreateDt, Comparator.nullsLast(Comparator.naturalOrder()))
                                .thenComparing(PlanCalendarMember::getId))
                        .orElse(null);
                if (successor == null) {
                    purgeCalendar(calendarId);
                    purged++;
                    continue;
                }
                successor.setMemberRole(ROLE_OWNER);
                memberRepository.save(successor);
                calendarRepository.findById(calendarId).ifPresent(calendar -> {
                    calendar.setOwnerId(successor.getUserId());
                    calendarRepository.save(calendar);
                });
                log.info("[CalendarService] 탈퇴 회원의 캘린더 주인 이전 - CalendarId: {}, From: {}, To: {}", calendarId, userId, successor.getUserId());
                transferred++;
            } else {
                left++;
            }
            memberRepository.deleteByCalendarIdAndUserId(calendarId, userId);
            eventAssigneeRepository.deleteAllByCalendarIdAndUserId(calendarId, userId);
            recurrenceRuleAssigneeRepository.deleteAllByCalendarIdAndUserId(calendarId, userId);
        }
        return new CalendarRelease(transferred, purged, left);
    }

    public record CalendarRelease(int transferred, int purged, int left) {
    }

    /* 캘린더와 그 안의 일정·댓글·담당자·할 일·반복 규칙·멤버를 모두 지운다 */
    private void purgeCalendar(final String calendarId) {
        final List<String> eventIds = eventRepository.findAllByCalendarId(calendarId).stream()
                .map(PlanEvent::getId)
                .collect(Collectors.toList());
        if (!eventIds.isEmpty()) {
            eventCommentRepository.deleteAllByEventIdIn(eventIds);
            eventAssigneeRepository.deleteAllByEventIdIn(eventIds);
            eventTodoRepository.deleteAllByEventIdIn(eventIds);
        }
        eventRepository.deleteAllByCalendarId(calendarId);

        final List<String> ruleIds = recurrenceRuleRepository.findAllByCalendarId(calendarId).stream()
                .map(PlanRecurrenceRule::getId)
                .collect(Collectors.toList());
        if (!ruleIds.isEmpty()) {
            recurrenceExclusionRepository.deleteAllByRuleIdIn(ruleIds);
            recurrenceRuleAssigneeRepository.deleteAllByRuleIdIn(ruleIds);
        }
        recurrenceRuleRepository.deleteAllByCalendarId(calendarId);

        memberRepository.deleteAllByCalendarId(calendarId);
        calendarRepository.deleteById(calendarId);
    }

    /* ── 내부 유틸 ── */

    private PlanCalendar findActiveCalendar(final String calendarId) {
        return calendarRepository.findById(calendarId)
                .filter(c -> YnUtils.isY(c.getUseYn()))
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.CALENDAR_NOT_FOUND));
    }

    /* 캘린더 멤버 여부 검증 후 멤버십 반환 (권한 상관없이 멤버이기만 하면 통과) — event/comment 서비스에서도 재사용 */
    public PlanCalendarMember requireMembership(final String calendarId, final String userId) {
        return memberRepository.findByCalendarIdAndUserId(calendarId, userId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.CALENDAR_ACCESS_DENIED));
    }

    private void requireOwner(final String calendarId, final String userId) {
        final PlanCalendarMember membership = requireMembership(calendarId, userId);
        if (!ROLE_OWNER.equals(membership.getMemberRole())) {
            throw new ZemnnniException(PlanErrorCode.CALENDAR_OWNER_ONLY);
        }
    }

    /* color 컬럼 추가 이전에 가입한 멤버는 null일 수 있어, 조회 시점에 가입 순서 기준으로 팔레트 색을 배정해 채워 넣는다 */
    private List<PlanCalendarMember> ensureMemberColors(final String calendarId) {
        final List<PlanCalendarMember> members = memberRepository.findAllByCalendarId(calendarId);
        int index = 0;
        for (PlanCalendarMember member : members) {
            if (member.getColor() == null) {
                member.setColor(MEMBER_COLOR_PALETTE[index % MEMBER_COLOR_PALETTE.length]);
                memberRepository.save(member);
            }
            index++;
        }
        return members;
    }
}
