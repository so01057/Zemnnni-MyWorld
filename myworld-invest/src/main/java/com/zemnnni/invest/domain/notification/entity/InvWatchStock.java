/**
 * @작성자 : jaemin.shin
 * @파일명 : InvWatchStock
 * @작성일 : 2026-06-26
 * @설명 : 모닝 브리핑 대상 종목 (보유 종목 + 관심 종목) 엔티티
 *         알림 설정(InvNotificationSetting) 1건에 종속 — 알림마다 독립적으로 종목을 선택한다.
 */
package com.zemnnni.invest.domain.notification.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_watch_stock")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class InvWatchStock {

    @Id
    @Column(length = 26, nullable = false)
    private String id;

    @Column(name = "setting_id", length = 26, nullable = false)
    private String settingId;

    @Column(name = "stock_code", length = 20, nullable = false)
    private String stockCode;

    @Column(name = "stock_name", length = 100)
    private String stockName;

    /* KR / US */
    @Column(name = "country", length = 2)
    private String country;

    /* Y: 브리핑에 포함, N: 제외 */
    @Column(name = "include_yn", length = 1, nullable = false)
    private String includeYn;

    /* 정렬 순서 */
    @Column(name = "sort_order")
    private Integer sortOrder;

    @Column(name = "create_dt", nullable = false)
    private LocalDateTime createDt;
}
