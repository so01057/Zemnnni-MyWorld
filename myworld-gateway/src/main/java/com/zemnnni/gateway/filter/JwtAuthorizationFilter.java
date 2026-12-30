/**
 * @작성자 : jaemin.shin
 * @파일명 : JwtAuthorizationFilter
 * @작성일 : 2026-06-02
 * @설명 : API Gateway 내부로 유입되는 JWT 토큰을 리액티브하게 검증하고 다운스트림용 연동 헤더를 바인딩하는 핵심 인가 글로벌 필터.
 *        X-Api-Key로 온 요청은 ApiKeyAuthenticator가 키의 주인으로 바꾸고, 사용자 검사는 토큰으로 온 요청과 같은 길을 지난다
 */
package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.util.JwtUtils;
import io.jsonwebtoken.Claims;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.http.HttpHeaders;
import org.springframework.http.server.PathContainer;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.util.Arrays;
import java.util.Date;
import java.util.Optional;
import java.util.Set;
import java.util.function.Consumer;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/**
 * Custom Global Filter responsible for verifying JWT signatures using JwtUtils,
 * enforcing authorization rules on non-whitelisted paths, and propagating
 * secure 'X-User-Id', 'X-User-Role', 'X-User-Token-Iat' and 'X-User-Token-Exp' headers to downstream microservices.
 */
@Slf4j
@Component
public class JwtAuthorizationFilter implements GlobalFilter, Ordered {

    /* 게이트웨이 자신의 /health와 서비스별 /<서비스>/health(라우트에서 각 서비스의 /health로 RewritePath).
       서비스를 추가할 때 목록을 손으로 맞추지 않아도 되도록 모양으로 허용한다. */
    private static final Pattern HEALTH_PATH = Pattern.compile("^(/[a-z][a-z-]*)?/health$");

    /* 소셜 로그인 뒤 확인 단계(로그인 전이라 토큰이 없다). 디코드한 경로가 이 모양과 정확히 같을 때만 연다:
       대기 토큰 자리는 영문·숫자·-·_ 한 마디뿐이라 ;매개변수, 점, 덧붙은 마디, 끝 슬래시는 맞지 않는다.
       /api/v1/auth/oauth/ 아래의 다른 경로(connections 등)는 열지 않는다 */
    private static final Pattern OAUTH_PENDING_PATH = Pattern.compile("^/api/v1/auth/oauth/pending/[A-Za-z0-9_-]{1,128}$");
    private static final Pattern OAUTH_CONFIRM_PATH = Pattern.compile("^/api/v1/auth/oauth/confirm/[A-Za-z0-9_-]{1,128}$");
    private static final String OAUTH_REGISTER_PATH = "/api/v1/auth/oauth/register";

    /* 로그아웃. 실려 온 토큰을 쓸 수 없어도 auth까지 보낸다(auth가 refresh 쿠키로 끝낸다) */
    private static final String LOGOUT_PATH = "/api/v1/auth/logout";

    /* invest API 경로. 라우트 Path=/api/v1/invest/** 는 /api/v1/invest 자체도 맞으므로 둘 다 본다 */
    private static final String INVEST_API_PATH = "/api/v1/invest";

    /* yuunnmy API 경로. 주인이 정한 허용 사용자만 쓴다(2026-12-17 주인 결정, Claude 하루 호출 한도 보호) */
    private static final String YUUNNMY_API_PATH = "/api/v1/yuunnmy";

    /* 토큰의 발급 시각(iat)과 만료 시각(exp). 초 단위 유닉스 시각을 숫자 문자열로 넣는다.
       오래 열려 있는 연결(SSE)을 받는 서비스가 만료 시각에 맞춰 끊고 로그아웃 기록과 비교하는 데 쓴다.
       밖에서 이 이름으로 온 헤더는 HeaderSanitizerFilter가 지운다 */
    public static final String HEADER_USER_TOKEN_IAT = "X-User-Token-Iat";
    public static final String HEADER_USER_TOKEN_EXP = "X-User-Token-Exp";

    /* 개인 API 키로 온 요청에만 붙인다. 토큰으로 온 요청에는 없다. 밖에서 이 이름으로 온 헤더는 HeaderSanitizerFilter가 지운다 */
    public static final String HEADER_AUTH_METHOD = "X-Auth-Method";
    public static final String HEADER_API_KEY_ID = "X-Api-Key-Id";
    static final String AUTH_METHOD_BY_KEY = "api-key";

    static final long LOOKUP_FAILED_RETRY_AFTER_SECONDS = 2;

    private final RedisValueLookup redisValues;
    private final ApiKeyAuthenticator apiKeys;
    private final GatewayProblemWriter problemWriter;
    private final boolean investOwnerCheckEnabled;
    private final String investOwnerUserId;
    private final boolean yuunnmyAllowedCheckEnabled;
    private final Set<String> yuunnmyAllowedUserIds;

    /* 수동 생성자 주입 표준 */
    public JwtAuthorizationFilter(RedisValueLookup redisValueLookup, ApiKeyAuthenticator apiKeyAuthenticator, GatewayProblemWriter problemWriter,
                                  @Value("${myworld.gateway.invest-owner-check-enabled:true}") boolean investOwnerCheckEnabled,
                                  @Value("${myworld.gateway.invest-owner-user-id:}") String investOwnerUserId,
                                  @Value("${myworld.gateway.yuunnmy-allowed-check-enabled:true}") boolean yuunnmyAllowedCheckEnabled,
                                  @Value("${myworld.gateway.yuunnmy-allowed-user-ids:}") String yuunnmyAllowedUserIds) {
        this.redisValues = redisValueLookup;
        this.apiKeys = apiKeyAuthenticator;
        this.problemWriter = problemWriter;
        this.investOwnerCheckEnabled = investOwnerCheckEnabled;
        this.investOwnerUserId = investOwnerUserId == null ? "" : investOwnerUserId.trim();
        this.yuunnmyAllowedCheckEnabled = yuunnmyAllowedCheckEnabled;
        this.yuunnmyAllowedUserIds = parseUserIds(yuunnmyAllowedUserIds);
        JwtUtils.requireSecret();
        if (!investOwnerCheckEnabled) {
            log.warn("[JwtAuthorizationFilter] invest 주인 검사가 꺼져 있어 모든 로그인 사용자가 invest API를 쓴다(로컬 전용 설정)");
        } else if (this.investOwnerUserId.isEmpty()) {
            log.warn("[JwtAuthorizationFilter] invest 주인 ID(INVEST_OWNER_USER_ID)가 비어 있어 invest API를 모든 로그인 사용자에게 403으로 막는다");
        }
        if (!yuunnmyAllowedCheckEnabled) {
            log.warn("[JwtAuthorizationFilter] yuunnmy 허용 사용자 검사가 꺼져 있어 모든 로그인 사용자가 yuunnmy API를 쓴다(로컬 전용 설정)");
        } else if (this.yuunnmyAllowedUserIds.isEmpty()) {
            log.warn("[JwtAuthorizationFilter] yuunnmy 허용 사용자 목록(YUUNNMY_ALLOWED_USER_IDS)이 비어 있어 yuunnmy API를 모든 로그인 사용자에게 404로 막는다");
        } else {
            log.info("[JwtAuthorizationFilter] yuunnmy 허용 사용자 {}명", this.yuunnmyAllowedUserIds.size());
        }
    }

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();
        String path = request.getURI().getPath();
        String rawPath = request.getURI().getRawPath();
        /* 로그에는 가린 주소만 남긴다(쿼리 없음, 일회용 값으로 보이는 조각은 {redacted}) */
        String logPath = GatewayLogPaths.redact(rawPath);
        String method = request.getMethod() != null ? request.getMethod().name() : "";

        /* 0. 받지 않는 경로 모양(점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL, 세미콜론, 디코드 뒤에도 남는 퍼센트)은 400으로 거절한다.
           아래의 공개 여부는 이 검사를 지난 경로를 디코드한 값(path)으로만 판정한다 */
        if (GatewayRequestPaths.isRejected(rawPath)) {
            log.info("[JwtAuthorizationFilter] 받지 않는 경로 모양 거절 path={}", logPath);
            return problemWriter.write(exchange, CommonErrorCode.INVALID_REQUEST);
        }
        String routeMatchPath = toRouteMatchPath(request);

        /* 0-1. 개인 API 키가 실린 요청은 공개 경로라도 키로만 판정한다. 여기를 지나지 않고 키가 서비스에 닿는 길은 없다 */
        if (request.getHeaders().containsKey(AuthConstants.API_KEY_HEADER)) {
            Target target = new Target(path, routeMatchPath, logPath, false);
            return apiKeys.authenticate(request, method, path, logPath)
                    .flatMap(decision -> switch (decision) {
                        case ApiKeyAuthenticator.Rejected rejected -> reject(exchange, rejected);
                        case ApiKeyAuthenticator.Accepted accepted -> passAsUser(exchange, chain, target, accepted.userId(),
                                builder -> builder.headers(headers -> {
                                    headers.remove(AuthConstants.API_KEY_HEADER);
                                    headers.set(HEADER_AUTH_METHOD, AUTH_METHOD_BY_KEY);
                                    headers.set(HEADER_API_KEY_ID, accepted.keyId());
                                }));
                    });
        }

        /* 1. CORS Preflight 및 화이트리스트 경로 여부 판별 */
        boolean isCorsPreflight = "OPTIONS".equalsIgnoreCase(method);
        boolean isWhitelisted = isCorsPreflight ||
                ("POST".equalsIgnoreCase(method) && ("/api/v1/users".equals(path) || "/api/v1/auth/login".equals(path) ||
                        "/api/v1/auth/silent".equals(path) || isLogout(method, path) ||
                        isOAuthConfirmOrRegister(path))) ||
                ("GET".equalsIgnoreCase(method) && ("/api/v1/users/check-exists".equals(path) ||
                        HEALTH_PATH.matcher(path).matches() ||
                        isOAuthPending(path) ||
                        path.startsWith("/api/v1/tech-stacks") ||
                        path.startsWith("/api/v1/codes") ||
                        "/api/v1/portal/services".equals(path) ||
                        /* 브라우저가 홈 화면 설치/WebAPK 갱신 시 인증 헤더 없이 직접 fetch하는 사용자별 manifest.json */
                        (path.startsWith("/api/v1/users/") && path.endsWith("/icon/manifest")) ||
                        /* manifest.json이 참조하는 아이콘 이미지 자체 - 오브젝트 스토리지 미설정 시
                           LocalDiskStorageClient가 이 경로로 서빙하며, 실제 파일은 인증 없이도 공개 접근 가능해야 함 */
                        path.startsWith("/api/v1/users/icon-files/"))) ||
                /* OAuth2 소셜 로그인 플로우 — 세션 기반으로 auth-service가 직접 처리 */
                path.startsWith("/oauth2/") ||
                path.startsWith("/login/oauth2/") ||
                /* 카카오 OAuth 콜백 — 브라우저 리다이렉트라 JWT 없음 */
                "/api/v1/invest/notification/kakao/callback".equals(path) ||
                /* 개발 블로그는 공개 서비스다. 읽기와 비회원 댓글이 로그인 없이 동작해야 한다(모든 메서드).
                   유효한 토큰이 있으면 아래에서 X-User-* 헤더를 넣어 개인화하고, 관리 API 권한은 블로그 서비스가 확인한다 */
                path.startsWith("/api/v1/blog/");

        String authHeader = request.getHeaders().getFirst(HttpHeaders.AUTHORIZATION);

        /* 토큰은 Authorization 헤더로만 받는다. 주소의 access_token 쿼리는 읽지 않는다
           (주소는 접근 로그, 브라우저 기록, Referer에 남는다). 모든 경로가 같다 */

        /* 2. Authorization Bearer JWT 헤더 존재 여부 식별 */
        if (authHeader == null || !authHeader.startsWith("Bearer ")) {
            if (isWhitelisted) {
                /* 화이트리스트 API는 토큰 없이 통과 허용 */
                return chain.filter(exchange);
            }
            /* 비인가 요청 즉시 차단 (401 Unauthorized) */
            log.info("[JwtAuthorizationFilter] 토큰 없는 보호 자원 요청 차단 path={}", logPath);
            return problemWriter.write(exchange, CommonErrorCode.UNAUTHORIZED);
        }

        String token = authHeader.substring(7).trim();

        try {
            /* 3. 공통 JwtUtils를 활용하여 서명(Signature) 및 만료(Expiration) 일치 정밀 검증 */
            Claims claims = JwtUtils.parseAndValidateToken(token);
            String userId = claims.getSubject();
            String userRole = claims.get("role", String.class);
            Date issuedAt = claims.getIssuedAt();
            Date expiresAt = claims.getExpiration();

            if (userId != null && !userId.isEmpty()) {
                /* 3-1. 통합 로그아웃 여부 확인 - 이 토큰이 마지막 로그아웃 이전에 발급된 것이면
                   만료 전이라도 즉시 거부한다(다른 서비스 탭에 남아있던 토큰까지 함께 무효화) */
                return findLogoutMarker(userId, logPath)
                        .flatMap(foundMarker -> {
                            /* 로그아웃됐는지 모르는 토큰은 공개 경로에서도 통과시키지 않는다. 401이면 화면이 로그인이 끝난 줄 알므로 503이다 */
                            if (foundMarker.isEmpty()) {
                                exchange.getResponse().getHeaders().set(HttpHeaders.RETRY_AFTER, String.valueOf(LOOKUP_FAILED_RETRY_AFTER_SECONDS));
                                return problemWriter.write(exchange, CommonErrorCode.SERVICE_UNAVAILABLE);
                            }
                            String logoutMarker = foundMarker.get();
                            if (!logoutMarker.isEmpty() && issuedAt != null
                                    && issuedAt.getTime() <= Long.parseLong(logoutMarker)) {
                                if (isLogout(method, path)) {
                                    /* 만료되거나 서명이 틀린 토큰과 같게, 사용자 헤더 없이 넘긴다 */
                                    log.info("[JwtAuthorizationFilter] 쓸 수 없는 토큰의 로그아웃 요청을 사용자 헤더 없이 넘김 userId={}", userId);
                                    return chain.filter(exchange);
                                }
                                log.info("[JwtAuthorizationFilter] 마지막 로그아웃 이전에 발급된 토큰 차단 userId={}", userId);
                                return problemWriter.write(exchange, CommonErrorCode.UNAUTHORIZED);
                            }

                            return passAsUser(exchange, chain, new Target(path, routeMatchPath, logPath, isWhitelisted), userId, builder -> builder
                                    .header(AuthConstants.HEADER_USER_ROLE, userRole)
                                    .headers(headers -> {
                                        setEpochSeconds(headers, HEADER_USER_TOKEN_IAT, issuedAt);
                                        setEpochSeconds(headers, HEADER_USER_TOKEN_EXP, expiresAt);
                                    }));
                        });
            }

        } catch (Exception e) {
            /* 토큰 서명 불일치, 만료 등으로 파싱 실패 시 예외 캐치 */
            log.info("[JwtAuthorizationFilter] 토큰 검증 실패 path={} reason={}", logPath, e.getClass().getSimpleName());
            if (!isWhitelisted) {
                /* 보호 자원에 대해 유효하지 않은 토큰 전달 시 즉시 401 차단(만료·위조 등 사유는 응답에 노출하지 않음) */
                return problemWriter.write(exchange, CommonErrorCode.UNAUTHORIZED);
            }
        }

        /* 서명은 맞지만 sub가 없는 토큰은 주인일 수도, 허용 사용자일 수도 없다. yuunnmy는 passAsUser처럼 404 */
        if (isInvestOwnerOnly(path, routeMatchPath, isWhitelisted)) {
            return problemWriter.write(exchange, CommonErrorCode.FORBIDDEN);
        }
        if (isYuunnmyAllowedOnly(path, routeMatchPath, isWhitelisted)) {
            return problemWriter.write(exchange, CommonErrorCode.NOT_FOUND);
        }
        return chain.filter(exchange);
    }

    /* 누구인지 확인된 요청이 토큰이든 개인 API 키든 똑같이 지나는 길: 사용자 검사를 하고 식별 헤더를 붙여 넘긴다 */
    private Mono<Void> passAsUser(final ServerWebExchange exchange, final GatewayFilterChain chain, final Target target,
                                  final String userId, final Consumer<ServerHttpRequest.Builder> identityHeaders) {
        /* invest API는 주인 한 명만 쓴다(2026-12-15 주인 결정). ADMIN도 예외 없고, 공개 경로(카카오 콜백)는 보지 않는다 */
        if (isInvestOwnerOnly(target.path(), target.routeMatchPath(), target.isWhitelisted()) && !investOwnerUserId.equals(userId)) {
            log.info("[JwtAuthorizationFilter] invest 주인이 아닌 사용자 차단 userId={} path={}", userId, target.logPath());
            return problemWriter.write(exchange, CommonErrorCode.FORBIDDEN);
        }

        /* yuunnmy API는 허용 목록의 사용자만 쓴다(2026-12-17 주인 결정). ADMIN도 목록에 있어야 지나간다.
           목록 밖이면 서비스가 있는지도 드러나지 않게 404로 답한다(2026-12-19 주인 요청) */
        if (isYuunnmyAllowedOnly(target.path(), target.routeMatchPath(), target.isWhitelisted()) && !yuunnmyAllowedUserIds.contains(userId)) {
            log.info("[JwtAuthorizationFilter] yuunnmy 허용 목록에 없는 사용자 차단 userId={} path={}", userId, target.logPath());
            return problemWriter.write(exchange, CommonErrorCode.NOT_FOUND);
        }

        /* 게이트웨이가 확인한 식별 정보를 헤더로 넣는다 */
        ServerHttpRequest.Builder builder = exchange.getRequest().mutate().header(AuthConstants.HEADER_USER_ID, userId);
        identityHeaders.accept(builder);
        log.debug("[JwtAuthorizationFilter] 인증 성공 userId={}", userId);
        return chain.filter(exchange.mutate().request(builder.build()).build());
    }

    private Mono<Void> reject(final ServerWebExchange exchange, final ApiKeyAuthenticator.Rejected rejected) {
        if (rejected.retryAfterSeconds() > 0) {
            exchange.getResponse().getHeaders().set(HttpHeaders.RETRY_AFTER, String.valueOf(rejected.retryAfterSeconds()));
        }
        return problemWriter.write(exchange, rejected.errorCode());
    }

    /* 로그아웃 시각을 읽는다. 로그아웃한 적이 없으면 빈 문자열, 제한 시간 안에 확인하지 못했으면 빈 Optional이다.
       제한과 오류 처리는 이 조회에서 끝낸다. 뒤에 이어지는 chain.filter까지 감싸면 SSE와 큰 업로드가 끊기고 뒤 서비스의 오류가 503으로 바뀐다 */
    private Mono<Optional<String>> findLogoutMarker(final String userId, final String logPath) {
        return redisValues.find(AuthConstants.logoutKey(userId))
                .map(Optional::of)
                .onErrorResume(e -> {
                    log.warn("[JwtAuthorizationFilter] 로그아웃 시각을 확인하지 못해 503으로 거절 path={} reason={}", logPath, e.getClass().getSimpleName());
                    return Mono.just(Optional.empty());
                });
    }

    /* invest 주인 검사는 디코드 경로와 라우트 기준 경로 중 하나라도 invest면 대상으로 본다(fail-closed) */
    private boolean isInvestOwnerOnly(final String path, final String routeMatchPath, final boolean isWhitelisted) {
        return investOwnerCheckEnabled && !isWhitelisted
                && (isUnder(INVEST_API_PATH, path) || isUnder(INVEST_API_PATH, routeMatchPath));
    }

    /* yuunnmy 허용 사용자 검사도 같은 방식으로 두 경로 중 하나라도 yuunnmy면 대상으로 본다(fail-closed) */
    private boolean isYuunnmyAllowedOnly(final String path, final String routeMatchPath, final boolean isWhitelisted) {
        return yuunnmyAllowedCheckEnabled && !isWhitelisted
                && (isUnder(YUUNNMY_API_PATH, path) || isUnder(YUUNNMY_API_PATH, routeMatchPath));
    }

    private static boolean isLogout(final String method, final String path) {
        return "POST".equalsIgnoreCase(method) && LOGOUT_PATH.equals(path);
    }

    private static boolean isOAuthPending(final String path) {
        return path != null && OAUTH_PENDING_PATH.matcher(path).matches();
    }

    private static boolean isOAuthConfirmOrRegister(final String path) {
        return path != null && (OAUTH_REGISTER_PATH.equals(path) || OAUTH_CONFIRM_PATH.matcher(path).matches());
    }

    /* 시각이 있으면 그 값 하나로 바꾸고, 토큰에 없으면 헤더를 지운다(서비스는 없는 값을 "모름"으로 읽는다) */
    private static void setEpochSeconds(final HttpHeaders headers, final String name, final Date instant) {
        if (instant == null) {
            headers.remove(name);
            return;
        }
        headers.set(name, String.valueOf(instant.getTime() / 1000L));
    }

    private static boolean isUnder(final String apiPath, final String candidate) {
        return apiPath.equals(candidate) || candidate.startsWith(apiPath + "/");
    }

    /* 쉼표로 구분한 사용자 ID 목록. 앞뒤 공백과 빈 칸은 버린다 */
    private static Set<String> parseUserIds(final String raw) {
        if (raw == null || raw.isBlank()) {
            return Set.of();
        }
        return Arrays.stream(raw.split(","))
                .map(String::trim)
                .filter(id -> !id.isEmpty())
                .collect(Collectors.toUnmodifiableSet());
    }

    /* 라우트 술어(PathPattern)가 맞추는 것과 같은 경로를 만든다. 각 조각은 valueToMatch(;매개변수를 떼고 디코드한 값)를 쓰고,
       빈 조각도 그대로 둬서 //가 사라지지 않게 한다. /api/v1/invest;x=1/dashboard 는 /api/v1/invest/dashboard 가 된다 */
    private static String toRouteMatchPath(final ServerHttpRequest request) {
        StringBuilder builder = new StringBuilder();
        for (PathContainer.Element element : request.getPath().pathWithinApplication().elements()) {
            if (element instanceof PathContainer.PathSegment segment) {
                builder.append(segment.valueToMatch());
            } else {
                builder.append(element.value());
            }
        }
        return builder.toString();
    }

    /* 사용자 검사가 보는 경로(디코드한 값, 라우트가 맞추는 값)와 로그에 남길 값 */
    private record Target(String path, String routeMatchPath, String logPath, boolean isWhitelisted) {
    }

    @Override
    public int getOrder() {
        /* 헤더 세척 필터(HeaderSanitizerFilter)가 위조 요청을 차단한 직후에 돌도록 순서 조정 */
        return Ordered.HIGHEST_PRECEDENCE + 10;
    }
}
