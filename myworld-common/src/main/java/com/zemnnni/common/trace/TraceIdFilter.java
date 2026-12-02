package com.zemnnni.common.trace;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.slf4j.MDC;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdFilter
 * @작성일 : 2026-10-24
 * @설명 : 요청마다 추적 ID를 MDC(traceId)에 넣고 응답 헤더 X-Trace-Id로 돌려준다. 게이트웨이가 보낸 X-Trace-Id가 있으면 그대로 쓰고, 없거나 형식이 이상하면 새로 만든다. 톰캣 스레드는 재사용되므로 finally에서 반드시 MDC를 비운다.
 */
public class TraceIdFilter extends OncePerRequestFilter {

    @Override
    protected void doFilterInternal(final HttpServletRequest request, final HttpServletResponse response,
                                    final FilterChain chain) throws ServletException, IOException {
        String incoming = request.getHeader(TraceId.HEADER);
        String traceId = TraceId.acceptOrGenerate(incoming);
        MDC.put(TraceId.MDC_KEY, traceId);
        response.setHeader(TraceId.HEADER, traceId);
        try {
            chain.doFilter(request, response);
        } finally {
            MDC.remove(TraceId.MDC_KEY);
        }
    }
}
