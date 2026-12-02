/**
 * @작성자 : jaemin.shin
 * @파일명 : StockMasterRepository
 * @작성일 : 2026-06-16
 * @설명 : 종목 마스터 DAO — PostgreSQL ILIKE 기반 종목명/코드 통합 검색
 */
package com.zemnnni.invest.domain.stock.repository;

import com.zemnnni.invest.domain.stock.entity.StockMaster;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.util.List;

public interface StockMasterRepository extends JpaRepository<StockMaster, String> {

    /**
     * 종목명(한글/영문) 또는 종목코드 부분 일치 검색 (대소문자 무시)
     * ILIKE: PostgreSQL 전용 — case-insensitive LIKE
     * 결과: 국내(KR) 우선, 이름 오름차순, 최대 15건
     */
    @Query(value = """
            SELECT * FROM inv_stock_master
            WHERE use_yn = 'Y'
              AND (name_kr ILIKE '%' || :q || '%'
                OR name_en ILIKE '%' || :q || '%'
                OR stock_code ILIKE '%' || :q || '%')
            ORDER BY
              CASE WHEN country = 'KR' THEN 0 ELSE 1 END,
              name_kr
            LIMIT 15
            """, nativeQuery = true)
    List<StockMaster> search(@Param("q") String q);

    long countByUseYn(String useYn);

    long countByCountry(String country);
}
