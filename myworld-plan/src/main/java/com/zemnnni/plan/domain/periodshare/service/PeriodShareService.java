/* ==========================================================================
   [myworld-plan] 생리 주기 1:1 공유 연결 관리 (PeriodShareService.java)
   - 캘린더와 완전히 무관하게, 코드 하나로 딱 한 명(보호자 등)과만 연결한다.
   ========================================================================== */

package com.zemnnni.plan.domain.periodshare.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.periodshare.dto.PeriodShareResponse;
import com.zemnnni.plan.domain.periodshare.entity.PlanPeriodShare;
import com.zemnnni.plan.domain.periodshare.repository.PlanPeriodShareRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import com.zemnnni.plan.global.integration.auth.AuthUserClient;
import com.zemnnni.plan.global.util.InviteCodes;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

@Slf4j
@Service
@Transactional(readOnly = true)
public class PeriodShareService {

    private static final int MAX_LABEL_LENGTH = 50;

    private final PlanPeriodShareRepository periodShareRepository;
    private final AuthUserClient authUserClient;

    /* 수동 생성자 주입 강제 표준 준수 */
    public PeriodShareService(PlanPeriodShareRepository periodShareRepository, AuthUserClient authUserClient) {
        this.periodShareRepository = periodShareRepository;
        this.authUserClient = authUserClient;
    }

    /* 새 공유 코드 발급 - 이 코드를 상대에게 전달(카카오톡 등 외부 채널)하면 상대가 redeem해서 연결된다 */
    @Transactional
    public PeriodShareResponse createShare(final String ownerId) {
        final PlanPeriodShare share = PlanPeriodShare.builder()
                .id(UlidUtils.generate())
                .ownerId(ownerId)
                .inviteCode(InviteCodes.generateUnique(code -> periodShareRepository.existsByInviteCodeAndUseYn(code, YnUtils.Y)))
                .useYn(YnUtils.Y)
                .build();
        periodShareRepository.save(share);

        log.info("[PeriodShareService] 생리 공유 코드 발급 완료 - Owner: {}, ShareId: {}", ownerId, share.getId());
        return toResponse(share);
    }

    /* 내가 발급한 공유 연결 전체(대기중 코드 + 연결된 상대) 목록 */
    public List<PeriodShareResponse> getMyShares(final String ownerId) {
        return periodShareRepository.findAllByOwnerIdAndUseYnOrderByCreateDtDesc(ownerId, YnUtils.Y).stream()
                .map(this::toResponse)
                .toList();
    }

    /* 상대가 코드를 입력해 연결을 확정 - 본인 코드/이미 연결된 상대와는 중복 연결 불가 */
    @Transactional
    public PeriodShareResponse redeem(final String inviteCode, final String viewerId) {
        if (inviteCode == null || inviteCode.isBlank()) {
            throw new ZemnnniException(PlanErrorCode.SHARE_CODE_REQUIRED);
        }
        final PlanPeriodShare share = periodShareRepository.findByInviteCodeAndUseYn(inviteCode.trim().toUpperCase(), YnUtils.Y)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.SHARE_CODE_INVALID));

        if (share.getOwnerId().equals(viewerId)) {
            throw new ZemnnniException(PlanErrorCode.SHARE_CODE_OWN);
        }
        if (share.getViewerId() != null) {
            throw new ZemnnniException(PlanErrorCode.SHARE_CODE_USED);
        }
        if (periodShareRepository.existsByOwnerIdAndViewerIdAndUseYn(share.getOwnerId(), viewerId, YnUtils.Y)) {
            throw new ZemnnniException(PlanErrorCode.SHARE_ALREADY_CONNECTED);
        }

        share.setViewerId(viewerId);
        share.setInviteCode(null); /* 재사용 방지 */
        periodShareRepository.save(share);

        log.info("[PeriodShareService] 생리 공유 연결 완료 - Owner: {}, Viewer: {}, ShareId: {}", share.getOwnerId(), viewerId, share.getId());
        return toResponse(share);
    }

    /* 연결 해지/코드 취소 - owner든 viewer든 자기 쪽에서 끊을 수 있음 */
    @Transactional
    public void revoke(final String shareId, final String requesterId) {
        final PlanPeriodShare share = periodShareRepository.findById(shareId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.SHARE_NOT_FOUND));
        if (!share.getOwnerId().equals(requesterId) && !requesterId.equals(share.getViewerId())) {
            throw new ZemnnniException(PlanErrorCode.SHARE_REVOKE_FORBIDDEN);
        }
        share.setUseYn(YnUtils.N);
        periodShareRepository.save(share);
        log.info("[PeriodShareService] 생리 공유 연결 해지 - ShareId: {}, Requester: {}", shareId, requesterId);
    }

    /* owner가 이 연결에서 상대에게 어떤 이름으로 보일지 지정(선택) - 실명/계정 닉네임을 쓰기 꺼려질 때 대비 */
    @Transactional
    public PeriodShareResponse updateLabel(final String shareId, final String label, final String ownerId) {
        final PlanPeriodShare share = periodShareRepository.findById(shareId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.SHARE_NOT_FOUND));
        if (!share.getOwnerId().equals(ownerId)) {
            throw new ZemnnniException(PlanErrorCode.SHARE_UPDATE_OWNER_ONLY);
        }
        final String trimmed = label == null ? null : label.trim();
        if (trimmed != null && trimmed.length() > MAX_LABEL_LENGTH) {
            throw new ZemnnniException(PlanErrorCode.SHARE_LABEL_TOO_LONG, MAX_LABEL_LENGTH);
        }
        share.setLabel(trimmed == null || trimmed.isBlank() ? null : trimmed);
        periodShareRepository.save(share);
        return toResponse(share);
    }

    private PeriodShareResponse toResponse(final PlanPeriodShare share) {
        final boolean active = share.getViewerId() != null;
        return PeriodShareResponse.builder()
                .id(share.getId())
                .status(active ? "ACTIVE" : "PENDING")
                .inviteCode(active ? null : share.getInviteCode())
                .viewerId(share.getViewerId())
                .viewerDisplayName(active ? resolveViewerDisplayName(share) : null)
                .label(share.getLabel())
                .build();
    }

    private String resolveViewerDisplayName(final PlanPeriodShare share) {
        return authUserClient.findNickname(share.getViewerId())
                .orElseGet(() -> "멤버 " + share.getViewerId().substring(Math.max(0, share.getViewerId().length() - 4)).toUpperCase());
    }
}
