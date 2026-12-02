package com.zemnnni.portfolio.domain.jobsync.service;

import com.zemnnni.portfolio.domain.jobsync.dto.SyncHistoryResponse;
import com.zemnnni.portfolio.domain.jobsync.repository.SyncHistoryRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

@Service
public class JobSyncService {

    private final SyncHistoryRepository syncHistoryRepository;

    public JobSyncService(SyncHistoryRepository syncHistoryRepository) {
        this.syncHistoryRepository = syncHistoryRepository;
    }

    @Transactional(readOnly = true)
    public List<SyncHistoryResponse> getHistory(String userId) {
        return syncHistoryRepository.findAllByUserIdOrderByCreateDtDesc(userId).stream()
                .map(SyncHistoryResponse::of)
                .collect(Collectors.toList());
    }
}
