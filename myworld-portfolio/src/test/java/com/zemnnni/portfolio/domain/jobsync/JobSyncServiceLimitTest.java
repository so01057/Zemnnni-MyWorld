package com.zemnnni.portfolio.domain.jobsync;

import com.zemnnni.portfolio.domain.jobsync.repository.SyncHistoryRepository;
import com.zemnnni.portfolio.domain.jobsync.service.JobSyncService;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.domain.Limit;

import java.util.List;

import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : JobSyncServiceLimitTest
 * @작성일 : 2026-12-02
 * @설명 : 이력서 동기화 이력은 최근 50건만 조회하는지 검증 (B-9)
 */
@ExtendWith(MockitoExtension.class)
class JobSyncServiceLimitTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock
    private SyncHistoryRepository syncHistoryRepository;

    @Test
    @DisplayName("동기화 이력은 Limit 50으로 최신순 조회한다")
    void historyIsLimited() {
        /* given */
        JobSyncService service = new JobSyncService(syncHistoryRepository);
        given(syncHistoryRepository.findAllByUserIdOrderByCreateDtDesc(USER_ID, Limit.of(50))).willReturn(List.of());

        /* when */
        service.getHistory(USER_ID);

        /* then */
        verify(syncHistoryRepository).findAllByUserIdOrderByCreateDtDesc(USER_ID, Limit.of(50));
    }
}
