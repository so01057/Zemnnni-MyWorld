package com.zemnnni.common.response;

import lombok.Getter;
import org.springframework.data.domain.Page;

import java.util.List;
import java.util.function.Function;

/**
 * @작성자 : zemnnni
 * @파일명 : PageResponse
 * @작성일 : 2026-12-02
 * @설명 : 페이지 단위 목록 응답. ApiResponse의 data로 싣는다({ "data": { "items": [...], "page": 0, ... } }).
 *        page는 0부터 시작한다. 화면은 hasNext·totalPages로 이동 버튼을 그리고 계산은 하지 않는다 (B-9).
 */
@Getter
public class PageResponse<T> {

    private final List<T> items;
    private final int page;
    private final int size;
    private final boolean hasNext;
    private final long totalElements;
    private final int totalPages;

    private PageResponse(final List<T> items, final int page, final int size, final boolean hasNext,
                         final long totalElements, final int totalPages) {
        this.items = items;
        this.page = page;
        this.size = size;
        this.hasNext = hasNext;
        this.totalElements = totalElements;
        this.totalPages = totalPages;
    }

    /* 엔티티 페이지를 응답 DTO 페이지로 바꾼다 */
    public static <E, T> PageResponse<T> of(final Page<E> page, final Function<E, T> mapper) {
        return new PageResponse<>(page.getContent().stream().map(mapper).toList(), page.getNumber(), page.getSize(),
                page.hasNext(), page.getTotalElements(), page.getTotalPages());
    }
}
