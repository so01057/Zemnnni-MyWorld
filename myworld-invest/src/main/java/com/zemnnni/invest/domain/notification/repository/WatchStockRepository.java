/**
 * @작성자 : jaemin.shin
 * @파일명 : WatchStockRepository
 * @작성일 : 2026-06-26
 * @설명 : 브리핑 대상 종목 레포지토리
 */
package com.zemnnni.invest.domain.notification.repository;

import com.zemnnni.invest.domain.notification.entity.InvWatchStock;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;
import java.util.Optional;

public interface WatchStockRepository extends JpaRepository<InvWatchStock, String> {

    List<InvWatchStock> findAllBySettingIdOrderBySortOrderAscCreateDtAsc(String settingId);

    Optional<InvWatchStock> findBySettingIdAndStockCode(String settingId, String stockCode);

    void deleteAllBySettingId(String settingId);
}
