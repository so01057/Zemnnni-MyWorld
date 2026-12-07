/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalCleanupService
 * @작성일 : 2026-12-07
 * @설명 : 탈퇴한 회원의 invest 데이터를 지운다. 관심 종목, 알림 설정, 증권사 키, 카카오 인증, 정회원 순. 여러 번 불려도 결과가 같다 (DM-1)
 */
package com.zemnnni.invest.domain.membership.service;

import com.zemnnni.common.withdrawal.UserWithdrawalHandler;
import com.zemnnni.invest.domain.broker.repository.UserBrokerKeyRepository;
import com.zemnnni.invest.domain.membership.repository.ServiceMemberRepository;
import com.zemnnni.invest.domain.notification.repository.NotificationSettingRepository;
import com.zemnnni.invest.domain.notification.repository.UserKakaoAuthRepository;
import com.zemnnni.invest.domain.notification.repository.WatchStockRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Slf4j
@Service
public class UserWithdrawalCleanupService implements UserWithdrawalHandler {

    private final WatchStockRepository watchStockRepository;
    private final NotificationSettingRepository notificationSettingRepository;
    private final UserBrokerKeyRepository userBrokerKeyRepository;
    private final UserKakaoAuthRepository userKakaoAuthRepository;
    private final ServiceMemberRepository serviceMemberRepository;

    public UserWithdrawalCleanupService(WatchStockRepository watchStockRepository, NotificationSettingRepository notificationSettingRepository,
                                        UserBrokerKeyRepository userBrokerKeyRepository, UserKakaoAuthRepository userKakaoAuthRepository,
                                        ServiceMemberRepository serviceMemberRepository) {
        this.watchStockRepository = watchStockRepository;
        this.notificationSettingRepository = notificationSettingRepository;
        this.userBrokerKeyRepository = userBrokerKeyRepository;
        this.userKakaoAuthRepository = userKakaoAuthRepository;
        this.serviceMemberRepository = serviceMemberRepository;
    }

    @Override
    @Transactional
    public void onUserWithdrawn(final String userId) {
        int stocks = watchStockRepository.deleteAllByOwnerUserId(userId);
        int settings = notificationSettingRepository.deleteAllByUserIdInBulk(userId);
        int keys = userBrokerKeyRepository.deleteAllByUserIdInBulk(userId);
        int kakao = userKakaoAuthRepository.deleteAllByUserIdInBulk(userId);
        int members = serviceMemberRepository.deleteAllByUserIdInBulk(userId);
        log.info("[UserWithdrawalCleanupService] 탈퇴 회원 데이터 삭제 - userId: {}, 관심 종목: {}, 알림 설정: {}, 증권사 키: {}, 카카오 인증: {}, 정회원: {}",
                userId, stocks, settings, keys, kakao, members);
    }
}
