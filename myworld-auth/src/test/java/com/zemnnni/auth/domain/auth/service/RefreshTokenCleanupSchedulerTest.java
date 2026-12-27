package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.dao.QueryTimeoutException;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.scheduling.support.CronExpression;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenCleanupSchedulerTest
 * @작성일 : 2026-12-27
 * @설명 : 리프레시 토큰 정리 배치(T-135)를 메모리 DB(H2)의 실제 저장소, 실제 트랜잭션과 움직이는 시계로 본다.
 *        PostgreSQL에서 함께 도는 경우와 걸리는 시간은 RefreshTokenCleanupPostgresTest가 본다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t135cleanup;DB_CLOSE_DELAY=-1;LOCK_TIMEOUT=10000",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
class RefreshTokenCleanupSchedulerTest extends RefreshTokenCleanupOverlapTest {


    private void saveExpired(final int count) {
        final List<RefreshToken> tokens = new ArrayList<>();
        for (int i = 0; i < count; i++) {
            tokens.add(token(userId, now().minusDays(8), YnUtils.N));
        }
        refreshTokenRepository.saveAll(tokens);
    }

    @Test
    @DisplayName("매일 한국 시각 04:20에 돈다")
    void runsAtTwentyPastFourInKorea() throws Exception {
        Scheduled scheduled = RefreshTokenCleanupScheduler.class.getMethod("deleteOldTokens").getAnnotation(Scheduled.class);
        ZonedDateTime midnight = ZonedDateTime.of(2026, 12, 27, 0, 0, 0, 0, ZoneId.of(scheduled.zone()));

        assertThat(CronExpression.parse(scheduled.cron()).next(midnight))
                .isEqualTo(ZonedDateTime.of(2026, 12, 27, 4, 20, 0, 0, ZoneId.of("Asia/Seoul")));
    }

    @Test
    @DisplayName("만료된 지 7일이 넘은 토큰만 지운다")
    void deletesOnlyLongExpired() {
        String sixDays = saved(token(userId, now().minusDays(6), YnUtils.N));
        String exactlySevenDays = saved(token(userId, now().minusDays(7), YnUtils.N));
        saved(token(userId, now().minusDays(8), YnUtils.N));
        saved(token(userId, now().minusDays(8), YnUtils.Y));

        scheduler.deleteOldTokens();

        assertThat(refreshTokenRepository.findAll()).extracting(RefreshToken::getId)
                .containsExactlyInAnyOrder(sixDays, exactlySevenDays);
    }

    @Test
    @DisplayName("만료 전이면 끊긴 토큰, 바뀐 토큰, 버린 토큰도 남고, 절대 만료만 지난 토큰도 남는다")
    void keepsUnexpiredWhateverTheState() {
        LocalDateTime longAgo = now().minusDays(20);
        RefreshToken revoked = token(userId, now().plusDays(1), YnUtils.Y);
        RefreshToken rotated = token(userId, now().plusDays(1), YnUtils.Y);
        rotated.setRotatedDt(longAgo);
        RefreshToken discarded = token(userId, now().plusDays(1), YnUtils.Y);
        discarded.setDiscardedDt(longAgo);
        RefreshToken absoluteExpired = token(userId, now().plusDays(1), YnUtils.N);
        absoluteExpired.setAbsoluteExpiresDt(longAgo);
        refreshTokenRepository.saveAll(List.of(revoked, rotated, discarded, absoluteExpired));

        scheduler.deleteOldTokens();

        assertThat(refreshTokenRepository.count()).isEqualTo(4);
    }

    @Test
    @DisplayName("탈퇴한 사용자의 토큰은 만료 전이라도 지우고, 정지된 사용자의 토큰은 남긴다")
    void deletesTokensOfWithdrawnUsers() {
        String withdrawn = newUser("DELETED", YnUtils.N);
        String suspended = newUser("INACTIVE", YnUtils.N);
        saved(token(withdrawn, now().plusDays(10), YnUtils.N));
        saved(token(withdrawn, now().plusDays(10), YnUtils.Y));
        String kept = saved(token(suspended, now().plusDays(10), YnUtils.N));

        scheduler.deleteOldTokens();

        assertThat(refreshTokenRepository.findAll()).extracting(RefreshToken::getId).containsExactly(kept);
    }

    @Test
    @DisplayName("부모 토큰이 먼저 지워져도 살아 있는 토큰의 갱신, 이어 가기, 버린 토큰의 판정, 로그아웃이 그대로다")
    void livingTokensWorkAfterParentIsDeleted() {
        String parent = refreshTokenService.issue(userId);
        plusDays(EXPIRY_DAYS - 1);
        String child = refresh(parent);
        plusDays(9);

        scheduler.deleteOldTokens();

        assertThat(refreshTokenRepository.count()).isEqualTo(1);
        assertRejected(parent, AuthErrorCode.SESSION_INVALID);
        String lost = refresh(child);
        clock.plusSeconds(60);
        String resumed = refresh(child);
        String current = refresh(resumed);
        assertRejected(lost, AuthErrorCode.REFRESH_TOKEN_REUSED);
        assertRejected(current, AuthErrorCode.SESSION_INVALID);

        String loggedIn = refreshTokenService.issue(userId);
        authService.logout(null, loggedIn);
        assertRejected(loggedIn, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("1,000건이 넘으면 나눠 지우고, 지운 건수와 걸린 시간을 한 줄 남긴다")
    void deletesInBatches(final CapturedOutput output) {
        saveExpired(2_500);
        List<Integer> batches = new ArrayList<>();
        AFTER_REPOSITORY_CALL.set((method, result) -> {
            if (method.equals("deleteByIds")) {
                batches.add((Integer) result);
            }
        });

        scheduler.deleteOldTokens();

        assertThat(batches).containsExactly(1_000, 1_000, 500);
        assertThat(refreshTokenRepository.count()).isZero();
        assertThat(output.getAll()).containsPattern(
                "\\[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 끝 - 지움: 2500건, 걸린 시간: \\d+ms");
    }

    @Test
    @DisplayName("한 번에 10만 건까지만 지운다")
    void stopsAtTheLimit(final CapturedOutput output) {
        RefreshTokenRepository endless = mock(RefreshTokenRepository.class);
        given(endless.lockIdsExpiredBefore(any(), anyInt())).willReturn(List.of("made-up-id"));
        given(endless.deleteByIds(any())).willReturn(RefreshTokenCleanupScheduler.BATCH_SIZE);

        new RefreshTokenCleanupScheduler(endless, transactionManager, clock).deleteOldTokens();

        verify(endless, times(100)).deleteByIds(any());
        assertThat(output.getAll()).contains("지움: 100000건");
    }

    @Test
    @DisplayName("지울 것이 없어도 한 줄 남긴다")
    void logsWhenNothingToDelete(final CapturedOutput output) {
        scheduler.deleteOldTokens();

        assertThat(output.getAll()).contains("[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 끝 - 지움: 0건");
    }

    @Test
    @DisplayName("중간에 실패하면 앞 묶음은 지워진 채로 끝나고, 다음 회차에 나머지를 지운다")
    void keepsEarlierBatchesOnFailure(final CapturedOutput output) {
        saveExpired(2_500);
        AtomicInteger calls = new AtomicInteger();
        AFTER_REPOSITORY_CALL.set((method, result) -> {
            if (method.equals("deleteByIds") && calls.incrementAndGet() == 2) {
                throw new QueryTimeoutException("made-up-detail");
            }
        });

        scheduler.deleteOldTokens();

        assertThat(refreshTokenRepository.count()).isEqualTo(1_500);
        assertThat(output.getAll())
                .containsPattern("리프레시 토큰 정리 실패, 다음 날 다시 함 - 지움: 1000건, 걸린 시간: \\d+ms, 원인: QueryTimeoutException")
                .doesNotContain("made-up-detail");

        scheduler.deleteOldTokens();
        assertThat(refreshTokenRepository.count()).isZero();
    }

    @Test
    @DisplayName("탈퇴한 사용자의 토큰과 만료된 토큰을 합쳐 10만 건을 넘지 않는다")
    void limitCoversBothKinds() {
        RefreshTokenRepository repository = mock(RefreshTokenRepository.class);
        given(repository.lockUserIdsWithTokensByStatus(anyString(), anyInt())).willReturn(List.of("made-up-user"));
        given(repository.lockIdsByUserIds(any(), anyInt())).willReturn(List.of("made-up-id"));
        given(repository.lockIdsExpiredBefore(any(), anyInt())).willReturn(List.of("made-up-id"));
        given(repository.deleteByIds(any())).willReturn(300).willReturn(RefreshTokenCleanupScheduler.BATCH_SIZE);

        new RefreshTokenCleanupScheduler(repository, transactionManager, clock).deleteOldTokens();

        verify(repository, times(100)).lockIdsExpiredBefore(any(), anyInt());
        verify(repository).lockIdsExpiredBefore(any(), eq(700));
    }

    @Test
    @DisplayName("전체 끊기는 만료된 지 하루가 넘은 토큰만 건너뛴다")
    void revokeAllSkipsOnlyLongExpired() {
        String live = saved(token(userId, now().plusDays(1), YnUtils.N));
        String exactlyOneDay = saved(token(userId, now().minusDays(1), YnUtils.N));
        String overOneDay = saved(token(userId, now().minusDays(1).minusSeconds(1), YnUtils.N));

        refreshTokenService.revokeAllForUser(userId);

        assertThat(refreshTokenRepository.findAllById(List.of(live, exactlyOneDay)))
                .extracting(RefreshToken::getRevokedYn).containsExactly(YnUtils.Y, YnUtils.Y);
        assertThat(refreshTokenRepository.findById(overOneDay).orElseThrow().getRevokedYn()).isEqualTo(YnUtils.N);
    }

    @Test
    @DisplayName("전체 끊기가 건너뛰는 기준은 배치가 지우는 기준보다 짧다")
    void revokeCutoffIsShorterThanCleanup() {
        assertThat(RefreshTokenService.REVOKE_DAYS_AFTER_EXPIRY)
                .isPositive().isLessThan(RefreshTokenCleanupScheduler.KEEP_DAYS_AFTER_EXPIRY);
    }
}
