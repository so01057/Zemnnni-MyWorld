/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalPublisher
 * @작성일 : 2026-12-07
 * @설명 : 아직 보내지 않은 탈퇴를 주기적으로 Redis Stream에 보낸다. 회원 테이블이 보낼 목록(outbox)이라 Redis가 잠시 죽어도 탈퇴 이벤트를 잃지 않는다.
 *         보낸 뒤 표시하기 전에 내려가면 같은 탈퇴를 다시 보낼 수 있는데, 받는 쪽 처리는 여러 번 해도 결과가 같다
 */
package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.common.withdrawal.UserWithdrawal;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.Map;

@Slf4j
@Component
public class UserWithdrawalPublisher {

    private final UserRepository userRepository;
    private final StringRedisTemplate stringRedisTemplate;

    public UserWithdrawalPublisher(UserRepository userRepository, StringRedisTemplate stringRedisTemplate) {
        this.userRepository = userRepository;
        this.stringRedisTemplate = stringRedisTemplate;
    }

    @Scheduled(fixedDelayString = "${myworld.withdrawal.publish-interval-ms:10000}")
    public void publishPending() {
        for (User user : userRepository.findTop100ByStatusAndWithdrawalSentYnOrderByWithdrawnDtAsc(UserWithdrawalService.STATUS_DELETED, YnUtils.N)) {
            try {
                stringRedisTemplate.opsForStream().add(UserWithdrawal.STREAM_KEY, Map.of(
                        UserWithdrawal.FIELD_USER_ID, user.getId(),
                        UserWithdrawal.FIELD_WITHDRAWN_AT, String.valueOf(user.getWithdrawnDt())));
            } catch (Exception e) {
                log.warn("[UserWithdrawalPublisher] 탈퇴 이벤트 전송 실패, 다음 주기에 다시 시도 - userId: {}, message: {}", user.getId(), e.getMessage());
                return;
            }
            user.setWithdrawalSentYn(YnUtils.Y);
            userRepository.save(user);
            log.info("[UserWithdrawalPublisher] 탈퇴 이벤트 전송 - userId: {}", user.getId());
        }
    }
}
