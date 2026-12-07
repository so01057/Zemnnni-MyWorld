/**
 * @작성자 : jaemin.shin
 * @파일명 : StockSearchResult
 * @작성일 : 2026-06-16
 * @설명 : 종목 검색 결과 DTO
 */
package com.zemnnni.invest.domain.stock.dto;

import com.zemnnni.invest.domain.stock.entity.StockMaster;
import com.zemnnni.invest.global.constants.StockType;
import lombok.Getter;

@Getter
public class StockSearchResult {

    private final String stockCode;
    private final String nameKr;
    private final String nameEn;
    private final String market;
    private final String country;
    private final String stockType;

    private StockSearchResult(String stockCode, String nameKr, String nameEn,
                              String market, String country, String stockType) {
        this.stockCode = stockCode;
        this.nameKr    = nameKr;
        this.nameEn    = nameEn;
        this.market    = market;
        this.country   = country;
        this.stockType = stockType;
    }

    public static StockSearchResult from(StockMaster s) {
        return new StockSearchResult(
                s.getStockCode(), s.getNameKr(), s.getNameEn(),
                s.getMarket(), s.getCountry(),
                s.getStockType() == null ? StockType.STOCK.value() : s.getStockType());
    }
}
