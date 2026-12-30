package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.storage.LocalDiskStorageClient;
import com.zemnnni.common.storage.S3StorageClient;
import com.zemnnni.common.storage.StorageClient;
import com.zemnnni.common.storage.StorageProperties;
import jakarta.persistence.EntityManager;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;
import software.amazon.awssdk.core.exception.SdkClientException;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;
import software.amazon.awssdk.services.s3.model.NoSuchKeyException;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.stream.IntStream;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : UserAppIconCleanupSchedulerTest
 * @작성일 : 2026-12-24
 * @설명 : 아이콘 정리 배치가 유예가 지난 ORPHANED 아이콘의 파일과 줄을 지우는지 실제 테이블(H2)과 실제 파일로 검증 (T-64).
 *        한 회차의 상한과 순서, 저장소가 연달아 실패할 때 멈추는지도 본다 (T-101).
 *        탈퇴 뒤 정리, orphanedDt가 없는 줄, 파일이 이미 없는 경우, 저장소 장애, 로그에 남는 값을 본다.
 *        배치가 줄마다 따로 커밋하는 운영과 같게 테스트 트랜잭션은 쓰지 않는다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop"
})
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ExtendWith(OutputCaptureExtension.class)
class UserAppIconCleanupSchedulerTest {

    private static final String USER_ID = "01hqt64user000000000000001";
    private static final String OTHER_USER_ID = "01hqt64user000000000000002";
    private static final int[] SIZES = {192, 512, 180};

    @Autowired private UserAppIconRepository userAppIconRepository;
    @Autowired private UserRepository userRepository;
    @Autowired private UserRoleRepository userRoleRepository;
    @Autowired private UserOauthRepository userOauthRepository;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private UserPreferenceRepository userPreferenceRepository;
    @Autowired private TossVerificationRepository tossVerificationRepository;
    @Autowired private PlatformTransactionManager transactionManager;
    @Autowired private JdbcTemplate jdbcTemplate;
    @Autowired private EntityManager entityManager;

    @TempDir Path storageDir;

    private final MutableClock clock = new MutableClock();
    private StorageClient diskStorage;

    @BeforeEach
    void setUp() {
        diskStorage = new LocalDiskStorageClient(storageDir.toString(), "http://storage.test.invalid/icons");
    }

    @AfterEach
    void cleanUp() {
        userAppIconRepository.deleteAll();
        userRepository.deleteAll();
    }

    @Test
    @DisplayName("탈퇴한 사용자의 아이콘은 유예 3일이 지난 뒤 파일과 줄이 지워지고, 다른 사용자의 아이콘은 그대로다")
    void withdrawnUsersIconIsRemovedAfterGrace() {
        /* given: 두 사용자가 아이콘을 올려 둔 상태에서 한 사용자가 탈퇴한다 */
        userRepository.save(User.builder().id(USER_ID).loginId("t64-leaver").nickname("떠나는이").status("ACTIVE").useYn("Y").build());
        UserAppIcon leaversIcon = saveIconWithFiles("01hqt64icon000000000000001", USER_ID, IconStatus.ACTIVE, null);
        UserAppIcon othersIcon = saveIconWithFiles("01hqt64icon000000000000002", OTHER_USER_ID, IconStatus.ACTIVE, null);
        UserWithdrawalService withdrawalService = new UserWithdrawalService(userRepository, userRoleRepository, userOauthRepository,
                refreshTokenRepository, userPreferenceRepository, userAppIconRepository, tossVerificationRepository,
                new LogoutTimeRecorder(mock(StringRedisTemplate.class)), mock(PasswordEncoder.class), new LoginAttemptLimiter(),
                new UserRowLock(refreshTokenRepository, entityManager), entityManager, mock(LastAdminGuard.class),
                mock(ApiKeyService.class));
        new TransactionTemplate(transactionManager).executeWithoutResult(status -> withdrawalService.withdraw(USER_ID));

        UserAppIcon orphaned = userAppIconRepository.findById(leaversIcon.getId()).orElseThrow();
        assertThat(orphaned.getStatus()).isEqualTo("ORPHANED");
        assertThat(orphaned.getOrphanedDt()).isNotNull();
        UserAppIconCleanupScheduler scheduler = scheduler(diskStorage);

        /* when: 유예가 끝나기 전 */
        clock.advance(Duration.ofDays(2));
        scheduler.cleanupOrphanedIcons();

        /* then: 아직 그대로 */
        assertThat(userAppIconRepository.existsById(leaversIcon.getId())).isTrue();
        assertThat(filesOf(leaversIcon)).allMatch(Files::exists);

        /* when: 유예가 지난 뒤 */
        clock.advance(Duration.ofDays(2));
        scheduler.cleanupOrphanedIcons();

        /* then: 탈퇴한 사용자의 파일과 줄만 지워진다 */
        assertThat(userAppIconRepository.existsById(leaversIcon.getId())).isFalse();
        assertThat(filesOf(leaversIcon)).noneMatch(Files::exists);
        assertThat(userAppIconRepository.findById(othersIcon.getId()).orElseThrow().getStatus()).isEqualTo("ACTIVE");
        assertThat(filesOf(othersIcon)).allMatch(Files::exists);
    }

    @Test
    @DisplayName("orphanedDt가 없는 ORPHANED 줄은 수정일시·등록일시로 유예를 재고, 날짜가 하나도 없으면 지운다")
    void rowsWithoutOrphanedDtAreStillCleaned() {
        /* given: orphanedDt 없이 ORPHANED가 된 줄 셋. 방금 만든 줄, 오래된 줄, 날짜가 하나도 없는 줄 */
        UserAppIcon recent = saveIconWithFiles("01hqt64icon000000000000011", USER_ID, IconStatus.ORPHANED, null);
        UserAppIcon old = saveIconWithFiles("01hqt64icon000000000000012", USER_ID, IconStatus.ORPHANED, null);
        UserAppIcon undated = saveIconWithFiles("01hqt64icon000000000000013", USER_ID, IconStatus.ORPHANED, null);
        LocalDateTime tenDaysAgo = LocalDateTime.now(clock).minusDays(10);
        jdbcTemplate.update("UPDATE auth_user_app_icons SET modify_dt = NULL, create_dt = ? WHERE id = ?", tenDaysAgo, old.getId());
        jdbcTemplate.update("UPDATE auth_user_app_icons SET modify_dt = NULL, create_dt = NULL WHERE id = ?", undated.getId());

        /* when */
        scheduler(diskStorage).cleanupOrphanedIcons();

        /* then */
        assertThat(userAppIconRepository.existsById(recent.getId())).isTrue();
        assertThat(filesOf(recent)).allMatch(Files::exists);
        assertThat(userAppIconRepository.existsById(old.getId())).isFalse();
        assertThat(filesOf(old)).noneMatch(Files::exists);
        assertThat(userAppIconRepository.existsById(undated.getId())).isFalse();
        assertThat(filesOf(undated)).noneMatch(Files::exists);
    }

    @Test
    @DisplayName("ACTIVE 아이콘은 아무리 오래돼도 지우지 않는다")
    void activeIconIsNeverCleaned() {
        UserAppIcon active = saveIconWithFiles("01hqt64icon000000000000021", USER_ID, IconStatus.ACTIVE, null);
        jdbcTemplate.update("UPDATE auth_user_app_icons SET modify_dt = NULL, create_dt = NULL WHERE id = ?", active.getId());

        scheduler(diskStorage).cleanupOrphanedIcons();

        assertThat(userAppIconRepository.existsById(active.getId())).isTrue();
        assertThat(filesOf(active)).allMatch(Files::exists);
    }

    @Test
    @DisplayName("파일이 이미 없어도 줄은 지운다 (로컬 디스크)")
    void rowIsRemovedWhenFilesAreAlreadyGone() {
        UserAppIcon icon = saveIcon("01hqt64icon000000000000031", USER_ID, IconStatus.ORPHANED, LocalDateTime.now(clock).minusDays(4));

        scheduler(diskStorage).cleanupOrphanedIcons();

        assertThat(userAppIconRepository.existsById(icon.getId())).isFalse();
    }

    @Test
    @DisplayName("S3가 없는 객체(NoSuchKey)라고 답해도 줄은 지운다")
    void rowIsRemovedWhenObjectStorageSaysNoSuchKey() {
        UserAppIcon icon = saveIcon("01hqt64icon000000000000032", USER_ID, IconStatus.ORPHANED, LocalDateTime.now(clock).minusDays(4));
        S3Client s3Client = mock(S3Client.class);
        given(s3Client.deleteObject(any(DeleteObjectRequest.class)))
                .willThrow(NoSuchKeyException.builder().message("The specified key does not exist.").build());

        scheduler(s3Storage(s3Client)).cleanupOrphanedIcons();

        assertThat(userAppIconRepository.existsById(icon.getId())).isFalse();
    }

    @Test
    @DisplayName("저장소에 닿지 못하면 줄을 남기고, 저장소가 돌아온 다음 배치에서 지운다. 로그에는 아이콘 id만 남는다")
    void rowIsKeptWhileStorageIsDownAndRetriedNextRun(CapturedOutput output) {
        /* given: 유예가 지난 아이콘 둘, 저장소는 내려가 있다 */
        UserAppIcon first = saveIcon("01hqt64icon000000000000041", USER_ID, IconStatus.ORPHANED, LocalDateTime.now(clock).minusDays(4));
        UserAppIcon second = saveIcon("01hqt64icon000000000000042", OTHER_USER_ID, IconStatus.ORPHANED, LocalDateTime.now(clock).minusDays(5));
        S3Client s3Client = mock(S3Client.class);
        given(s3Client.deleteObject(any(DeleteObjectRequest.class)))
                .willThrow(SdkClientException.create("Unable to execute HTTP request: " + first.getStoragePrefix()));
        UserAppIconCleanupScheduler scheduler = scheduler(s3Storage(s3Client));

        /* when */
        scheduler.cleanupOrphanedIcons();

        /* then: 줄은 둘 다 남고, 아이콘마다 오류 한 줄과 집계 한 줄이 남는다 */
        assertThat(userAppIconRepository.existsById(first.getId())).isTrue();
        assertThat(userAppIconRepository.existsById(second.getId())).isTrue();
        List<String> lines = schedulerLines(output);
        assertThat(lines).hasSize(3);
        assertThat(lines).filteredOn(line -> line.contains("ERROR")).hasSize(2)
                .anyMatch(line -> line.contains("Id: " + first.getId() + ", 원인: SdkClientException"))
                .anyMatch(line -> line.contains("Id: " + second.getId() + ", 원인: SdkClientException"));
        assertThat(lines.get(2)).contains("아이콘 정리 배치 끝 - 대상: 2건, 지움: 0건, 실패: 2건");
        assertThat(lines).noneMatch(line -> line.contains(USER_ID) || line.contains(OTHER_USER_ID) || line.contains("icons/"));
        assertThat(output.getAll()).doesNotContain("Unable to execute HTTP request");

        /* when: 저장소가 돌아온 다음 날 */
        scheduler(diskStorage).cleanupOrphanedIcons();

        /* then */
        assertThat(userAppIconRepository.count()).isZero();
        assertThat(schedulerLines(output)).last().asString().contains("아이콘 정리 배치 끝 - 대상: 2건, 지움: 2건, 실패: 0건");
    }

    @Test
    @DisplayName("501건이면 오래된 500건만 지우고, 남은 1건은 다음 회차에 지운다")
    void cleansAtMostFiveHundredPerRun(CapturedOutput output) {
        /* given: id가 뒤일수록 오래됐다. 가장 앞 id가 가장 새것이다 */
        LocalDateTime base = LocalDateTime.now(clock).minusDays(10);
        userAppIconRepository.saveAll(IntStream.rangeClosed(1, 501)
                .mapToObj(i -> icon(iconId(i), USER_ID, IconStatus.ORPHANED, base.minusMinutes(i))).toList());
        UserAppIconCleanupScheduler scheduler = scheduler(diskStorage);

        /* when */
        scheduler.cleanupOrphanedIcons();

        /* then: 가장 새것 하나만 남는다 */
        assertThat(userAppIconRepository.findAll()).extracting(UserAppIcon::getId).containsExactly(iconId(1));
        assertThat(schedulerLines(output)).last().asString()
                .contains("대상: 500건, 지움: 500건, 실패: 0건, 상한에 걸려 남음: 예, 연달아 실패해 멈춤: 아니오");

        /* when: 다음 회차 */
        scheduler.cleanupOrphanedIcons();

        /* then */
        assertThat(userAppIconRepository.count()).isZero();
        assertThat(schedulerLines(output)).last().asString()
                .contains("대상: 1건, 지움: 1건, 실패: 0건, 상한에 걸려 남음: 아니오, 연달아 실패해 멈춤: 아니오");
    }

    @Test
    @DisplayName("기준 시각이 오래된 것부터, 같으면 id 순으로, 날짜가 없는 줄은 맨 뒤에 지운다")
    void cleansOldestFirstAndUndatedLast() {
        /* given */
        LocalDateTime tenDaysAgo = LocalDateTime.now(clock).minusDays(10);
        UserAppIcon undated = saveIcon(iconId(1), USER_ID, IconStatus.ORPHANED, null);
        UserAppIcon tiedLater = saveIcon(iconId(3), USER_ID, IconStatus.ORPHANED, tenDaysAgo);
        UserAppIcon tiedEarlier = saveIcon(iconId(2), USER_ID, IconStatus.ORPHANED, tenDaysAgo);
        UserAppIcon byCreateDt = saveIcon(iconId(4), USER_ID, IconStatus.ORPHANED, null);
        UserAppIcon oldest = saveIcon(iconId(5), USER_ID, IconStatus.ORPHANED, tenDaysAgo.minusDays(10));
        jdbcTemplate.update("UPDATE auth_user_app_icons SET modify_dt = NULL, create_dt = NULL WHERE id = ?", undated.getId());
        jdbcTemplate.update("UPDATE auth_user_app_icons SET modify_dt = NULL, create_dt = ? WHERE id = ?",
                tenDaysAgo.minusDays(5), byCreateDt.getId());
        FailingStorage storage = new FailingStorage(Set.of());

        /* when */
        scheduler(storage).cleanupOrphanedIcons();

        /* then */
        assertThat(storage.requestedIconIds()).containsExactly(
                oldest.getId(), byCreateDt.getId(), tiedEarlier.getId(), tiedLater.getId(), undated.getId());
        assertThat(userAppIconRepository.count()).isZero();
    }

    @Test
    @DisplayName("파일 삭제가 연달아 5건 실패하면 그 회차를 끝내고 나머지는 건드리지 않는다")
    void stopsAfterFiveConsecutiveFileFailures(CapturedOutput output) {
        /* given: 8건 가운데 2~6번째가 실패한다. 7, 8번째는 저장소에 묻지도 않아야 한다 */
        saveIconsInOrder(8);
        FailingStorage storage = new FailingStorage(Set.of(iconId(2), iconId(3), iconId(4), iconId(5), iconId(6)));

        /* when */
        scheduler(storage).cleanupOrphanedIcons();

        /* then */
        assertThat(storage.requestedIconIds()).containsExactly(
                iconId(1), iconId(2), iconId(3), iconId(4), iconId(5), iconId(6));
        assertThat(userAppIconRepository.count()).isEqualTo(7);
        assertThat(schedulerLines(output)).last().asString()
                .contains("대상: 8건, 지움: 1건, 실패: 5건, 상한에 걸려 남음: 아니오, 연달아 실패해 멈춤: 예");
    }

    @Test
    @DisplayName("실패 사이에 성공이 있으면 다시 세어 끝까지 간다")
    void successResetsConsecutiveFailures(CapturedOutput output) {
        /* given: 4건 실패, 1건 성공, 4건 실패, 1건 성공 */
        saveIconsInOrder(10);
        FailingStorage storage = new FailingStorage(Set.of(iconId(1), iconId(2), iconId(3), iconId(4),
                iconId(6), iconId(7), iconId(8), iconId(9)));

        /* when */
        scheduler(storage).cleanupOrphanedIcons();

        /* then */
        assertThat(storage.requestedIconIds()).hasSize(10);
        assertThat(userAppIconRepository.existsById(iconId(5))).isFalse();
        assertThat(userAppIconRepository.existsById(iconId(10))).isFalse();
        assertThat(userAppIconRepository.count()).isEqualTo(8);
        assertThat(schedulerLines(output)).last().asString()
                .contains("대상: 10건, 지움: 2건, 실패: 8건, 상한에 걸려 남음: 아니오, 연달아 실패해 멈춤: 아니오");
    }

    private UserAppIconCleanupScheduler scheduler(final StorageClient storageClient) {
        @SuppressWarnings("unchecked")
        ObjectProvider<StorageClient> provider = mock(ObjectProvider.class);
        given(provider.getIfAvailable()).willReturn(storageClient);
        return new UserAppIconCleanupScheduler(userAppIconRepository, provider, clock);
    }

    private StorageClient s3Storage(final S3Client s3Client) {
        StorageProperties properties = new StorageProperties();
        properties.setBucket("test-bucket");
        properties.setPublicBaseUrl("http://storage.test.invalid/test-bucket");
        return new S3StorageClient(s3Client, properties);
    }

    private UserAppIcon saveIcon(final String id, final String userId, final IconStatus status, final LocalDateTime orphanedDt) {
        return userAppIconRepository.save(icon(id, userId, status, orphanedDt));
    }

    private UserAppIcon icon(final String id, final String userId, final IconStatus status, final LocalDateTime orphanedDt) {
        return UserAppIcon.builder().id(id).userId(userId).appKey("invest")
                .storagePrefix("icons/" + userId + "/invest/" + id + "/").status(status.value()).orphanedDt(orphanedDt).build();
    }

    private String iconId(final int number) {
        return String.format("01hqt101icon%014d", number);
    }

    /* 번호가 앞일수록 오래된 아이콘을 count건 만든다. 배치는 번호 순으로 처리한다 */
    private void saveIconsInOrder(final int count) {
        LocalDateTime base = LocalDateTime.now(clock).minusDays(10);
        for (int i = 1; i <= count; i++) {
            saveIcon(iconId(i), USER_ID, IconStatus.ORPHANED, base.plusMinutes(i));
        }
    }

    private UserAppIcon saveIconWithFiles(final String id, final String userId, final IconStatus status, final LocalDateTime orphanedDt) {
        UserAppIcon icon = saveIcon(id, userId, status, orphanedDt);
        for (int size : SIZES) {
            diskStorage.upload(icon.getStoragePrefix() + "icon-" + size + ".png", new byte[] {1, 2, 3}, "image/png");
        }
        assertThat(filesOf(icon)).allMatch(Files::exists);
        return icon;
    }

    private List<Path> filesOf(final UserAppIcon icon) {
        return java.util.Arrays.stream(SIZES)
                .mapToObj(size -> storageDir.resolve(icon.getStoragePrefix() + "icon-" + size + ".png"))
                .toList();
    }

    private List<String> schedulerLines(final CapturedOutput output) {
        return output.getAll().lines().filter(line -> line.contains("[UserAppIconCleanupScheduler]")).toList();
    }

    /* 정한 아이콘의 파일 삭제만 실패하는 저장소. 삭제를 부탁받은 아이콘 id를 순서대로 적어 둔다 */
    private static final class FailingStorage implements StorageClient {
        private final Set<String> failingIconIds;
        private final List<String> requested = new ArrayList<>();

        FailingStorage(final Set<String> failingIconIds) {
            this.failingIconIds = failingIconIds;
        }

        @Override
        public String upload(final String key, final byte[] content, final String contentType) {
            throw new UnsupportedOperationException();
        }

        @Override
        public void delete(final String key) {
            String[] parts = key.split("/");
            String iconId = parts[parts.length - 2];
            requested.add(iconId);
            if (failingIconIds.contains(iconId)) {
                throw new IllegalStateException("storage down");
            }
        }

        @Override
        public String getPublicUrl(final String key) {
            throw new UnsupportedOperationException();
        }

        List<String> requestedIconIds() {
            return requested.stream().distinct().toList();
        }
    }

    /* 테스트가 날짜를 넘길 수 있는 시계. 시작은 지금이다(탈퇴 처리가 실제 지금 시각으로 orphanedDt를 적는다) */
    private static final class MutableClock extends Clock {
        private Instant now = Instant.now();

        void advance(final Duration duration) {
            now = now.plus(duration);
        }

        @Override
        public ZoneId getZone() {
            return ZoneId.systemDefault();
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return now;
        }
    }
}
