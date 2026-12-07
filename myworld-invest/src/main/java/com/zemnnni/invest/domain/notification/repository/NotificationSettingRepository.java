/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationSettingRepository
 * @작성일 : 2026-06-26
 * @설명 : 알림 설정 레포지토리 — 유저당 여러 건 가능
 */
package com.zemnnni.invest.domain.notification.repository;

import com.zemnnni.invest.domain.notification.entity.InvNotificationSetting;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;

import java.util.List;

public interface NotificationSettingRepository extends JpaRepository<InvNotificationSetting, String> {

    List<InvNotificationSetting> findAllByUserIdOrderByCreateDtAsc(String userId);

    /* 스케줄러: 활성 상태 + 현재 시각(HH:mm) 일치 알림 설정 조회 */
    List<InvNotificationSetting> findAllByActiveYnAndNotifyTime(String activeYn, String notifyTime);

    @Modifying
    @Query("delete from InvNotificationSetting x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
