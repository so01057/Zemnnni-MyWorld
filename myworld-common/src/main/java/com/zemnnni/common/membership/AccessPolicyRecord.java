package com.zemnnni.common.membership;

/**
 * DB에서 읽어온 접근 정책 단건 데이터.
 *
 * path_pattern   : Ant 경로 패턴 (/api/v1/portfolios/**)
 * http_method    : GET / POST / ANY 등
 * accessLevel    : PUBLIC / AUTHENTICATED / SERVICE_MEMBER / SERVICE_GRADE / ADMIN
 * requiredGrade  : accessLevel=SERVICE_GRADE 일 때 필요한 최소 grade_code (nullable)
 * sortOrder      : 낮을수록 먼저 매칭 시도 (더 구체적인 패턴을 앞에 배치)
 */
public record AccessPolicyRecord(
        String policyId,
        String pathPattern,
        String httpMethod,
        AccessLevel accessLevel,
        String requiredGrade,
        String description,
        int sortOrder
) {}
