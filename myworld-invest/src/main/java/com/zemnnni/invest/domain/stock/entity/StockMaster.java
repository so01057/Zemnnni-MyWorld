/**
 * @작성자 : jaemin.shin
 * @파일명 : StockMaster
 * @작성일 : 2026-06-16
 * @설명 : 종목 마스터 — KRX/시드 데이터로 주기 동기화, 이름 변경/신규상장/상장폐지 자동 반영
 */
package com.zemnnni.invest.domain.stock.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_stock_master")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class StockMaster {

    @Id
    @Column(name = "stock_code", length = 20, nullable = false)
    private String stockCode;

    @Column(name = "name_kr", length = 100)
    private String nameKr;

    @Column(name = "name_en", length = 150)
    private String nameEn;

    /* KOSPI | KOSDAQ | NYSE | NASDAQ | AMEX */
    @Column(name = "market", length = 20)
    private String market;

    /* KR | US */
    @Column(name = "country", length = 5)
    private String country;

    /* STOCK | ETF */
    @Column(name = "stock_type", length = 10)
    private String stockType;

    /* Y: 상장 중 / N: 상장폐지 */
    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    @Column(name = "sync_dt")
    private LocalDateTime syncDt;
}
