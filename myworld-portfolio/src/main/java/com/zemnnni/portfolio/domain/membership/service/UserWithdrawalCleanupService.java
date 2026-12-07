/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalCleanupService
 * @작성일 : 2026-12-07
 * @설명 : 탈퇴한 회원의 portfolio 데이터를 지운다. 포트폴리오 링크, 포트폴리오, 이력서 동기화 이력, 프로필, 정회원 순. 여러 번 불려도 결과가 같다 (DM-1)
 */
package com.zemnnni.portfolio.domain.membership.service;

import com.zemnnni.common.withdrawal.UserWithdrawalHandler;
import com.zemnnni.portfolio.domain.jobsync.repository.SyncHistoryRepository;
import com.zemnnni.portfolio.domain.membership.repository.ServiceMemberRepository;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioLinkRepository;
import com.zemnnni.portfolio.domain.portfolio.repository.PortfolioRepository;
import com.zemnnni.portfolio.domain.jobsync.repository.UserProfileRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Slf4j
@Service
public class UserWithdrawalCleanupService implements UserWithdrawalHandler {

    private final PortfolioLinkRepository portfolioLinkRepository;
    private final PortfolioRepository portfolioRepository;
    private final SyncHistoryRepository syncHistoryRepository;
    private final UserProfileRepository userProfileRepository;
    private final ServiceMemberRepository serviceMemberRepository;

    public UserWithdrawalCleanupService(PortfolioLinkRepository portfolioLinkRepository, PortfolioRepository portfolioRepository,
                                        SyncHistoryRepository syncHistoryRepository, UserProfileRepository userProfileRepository,
                                        ServiceMemberRepository serviceMemberRepository) {
        this.portfolioLinkRepository = portfolioLinkRepository;
        this.portfolioRepository = portfolioRepository;
        this.syncHistoryRepository = syncHistoryRepository;
        this.userProfileRepository = userProfileRepository;
        this.serviceMemberRepository = serviceMemberRepository;
    }

    @Override
    @Transactional
    public void onUserWithdrawn(final String userId) {
        int links = portfolioLinkRepository.deleteAllByOwnerUserId(userId);
        int portfolios = portfolioRepository.deleteAllByUserIdInBulk(userId);
        int histories = syncHistoryRepository.deleteAllByUserIdInBulk(userId);
        int profiles = userProfileRepository.deleteAllByUserIdInBulk(userId);
        int members = serviceMemberRepository.deleteAllByUserIdInBulk(userId);
        log.info("[UserWithdrawalCleanupService] 탈퇴 회원 데이터 삭제 - userId: {}, 링크: {}, 포트폴리오: {}, 동기화 이력: {}, 프로필: {}, 정회원: {}",
                userId, links, portfolios, histories, profiles, members);
    }
}
