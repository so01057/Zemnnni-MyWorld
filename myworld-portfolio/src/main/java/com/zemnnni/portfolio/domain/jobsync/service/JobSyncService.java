package com.zemnnni.portfolio.domain.jobsync.service;

import com.zemnnni.portfolio.domain.jobsync.dto.SyncHistoryResponse;
import com.zemnnni.portfolio.domain.jobsync.repository.SyncHistoryRepository;
import org.springframework.data.domain.Limit;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

@Service
public class JobSyncService {

    /* 동기화 이력은 최근 MAX_HISTORY건만 (B-9) */
    static final int MAX_HISTORY = 50;

    private final SyncHistoryRepository syncHistoryRepository;

    public JobSyncService(SyncHistoryRepository syncHistoryRepository) {
        this.syncHistoryRepository = syncHistoryRepository;
    }

    @Transactional(readOnly = true)
    public List<SyncHistoryResponse> getHistory(String userId) {
        return syncHistoryRepository.findAllByUserIdOrderByCreateDtDesc(userId, Limit.of(MAX_HISTORY)).stream()
                .map(SyncHistoryResponse::of)
                .collect(Collectors.toList());
    }
}
