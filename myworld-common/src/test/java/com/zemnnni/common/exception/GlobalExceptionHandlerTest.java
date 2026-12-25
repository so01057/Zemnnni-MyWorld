package com.zemnnni.common.exception;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.slf4j.LoggerFactory;
import org.slf4j.MDC;
import org.springframework.core.MethodParameter;
import org.springframework.context.support.ResourceBundleMessageSource;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.authentication.AuthenticationCredentialsNotFoundException;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.validation.BeanPropertyBindingResult;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

import java.util.Locale;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.content;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : GlobalExceptionHandlerTest
 * @작성일 : 2026-10-24
 * @설명 : 공통 예외 핸들러가 예외를 ProblemDetail(status·code·detail·traceId·errors[])로 바꾸고,
 *        상태별로 정한 레벨로 한 번 로깅하는지 검증 (A-3 TC-001~006)
 */
class GlobalExceptionHandlerTest {

    private static final String TRACE_ID = "trace0123456789abcdef";
    /* 지어낸 값. 실제 토큰이 아니다 */
    private static final String FAKE_TOKEN = "FAKE-token_0123456789abcdefXYZ";

    private MockMvc mockMvc;
    private ListAppender<ILoggingEvent> logs;

    @RestController
    static class SampleController {
        @GetMapping("/not-found")
        String notFound() {
            throw new ZemnnniException(CommonErrorCode.GRADE_NOT_FOUND);
        }

        @GetMapping("/conflict")
        String conflict() {
            throw new ZemnnniException(CommonErrorCode.GRADE_CODE_DUPLICATED, "VIP");
        }

        @GetMapping("/boom")
        String boom() {
            throw new IllegalStateException("내부 상태 오류: jdbc://secret");
        }

        @GetMapping("/denied")
        String denied() {
            throw new AccessDeniedException("거부");
        }

        @GetMapping("/anonymous")
        String anonymous() {
            throw new AuthenticationCredentialsNotFoundException("인증 없음");
        }

        @GetMapping("/pending/{token}")
        String pendingGone(@PathVariable("token") final String token) {
            throw new ResponseStatusException(HttpStatus.GONE);
        }

        @PostMapping("/pending/{token}/confirm")
        String pendingConflict(@PathVariable("token") final String token) {
            throw new ZemnnniException(CommonErrorCode.GRADE_CODE_DUPLICATED, "VIP");
        }

        @GetMapping("/pending/{token}/missing")
        String pendingMissing(@PathVariable("token") final String token) {
            throw new ZemnnniException(CommonErrorCode.GRADE_NOT_FOUND);
        }

        @GetMapping("/pending/{token}/boom")
        String pendingBoom(@PathVariable("token") final String token) {
            throw new IllegalStateException("내부 상태 오류");
        }

        @GetMapping("/items/{id}")
        String itemConflict(@PathVariable("id") final String id) {
            throw new ZemnnniException(CommonErrorCode.GRADE_CODE_DUPLICATED, "VIP");
        }

        /* 검증 라이브러리 없이 검증 실패 예외를 직접 만든다(서비스에 bean validation을 도입하면 같은 예외가 난다) */
        @PostMapping("/validate")
        String validate(@RequestBody final SampleRequest request) throws Exception {
            BeanPropertyBindingResult result = new BeanPropertyBindingResult(request, "request");
            result.rejectValue("title", "NotBlank", "필수 입력입니다.");
            MethodParameter parameter = new MethodParameter(
                    SampleController.class.getDeclaredMethod("validate", SampleRequest.class), 0);
            throw new MethodArgumentNotValidException(parameter, result);
        }
    }

    static class SampleRequest {
        private String title;

        public String getTitle() {
            return title;
        }

        public void setTitle(final String title) {
            this.title = title;
        }
    }

    @BeforeEach
    void setUp() {
        ResourceBundleMessageSource messageSource = new ResourceBundleMessageSource();
        messageSource.setBasenames("common-messages");
        messageSource.setDefaultEncoding("UTF-8");
        messageSource.setDefaultLocale(Locale.KOREAN);
        GlobalExceptionHandler handler = new GlobalExceptionHandler();
        handler.setMessageSource(messageSource);
        mockMvc = MockMvcBuilders.standaloneSetup(new SampleController()).setControllerAdvice(handler).build();

        logs = new ListAppender<>();
        logs.start();
        ((Logger) LoggerFactory.getLogger(GlobalExceptionHandler.class)).addAppender(logs);
        MDC.put("traceId", TRACE_ID);
    }

    @AfterEach
    void tearDown() {
        ((Logger) LoggerFactory.getLogger(GlobalExceptionHandler.class)).detachAppender(logs);
        MDC.clear();
    }

    @Test
    @DisplayName("ZemnnniException은 ErrorCode의 상태·코드·문구와 traceId를 담은 ProblemDetail로 바뀐다")
    void zemnnniExceptionBecomesProblemDetail() throws Exception {
        mockMvc.perform(get("/not-found"))
                .andExpect(status().isNotFound())
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_PROBLEM_JSON))
                .andExpect(jsonPath("$.status").value(404))
                .andExpect(jsonPath("$.code").value("COMMON102"))
                .andExpect(jsonPath("$.detail").value("등급을 찾을 수 없습니다."))
                .andExpect(jsonPath("$.traceId").value(TRACE_ID))
                .andExpect(jsonPath("$.instance").value("/not-found"));
        assertThat(lastLog().getLevel()).isEqualTo(Level.INFO);
    }

    @Test
    @DisplayName("문구의 {0} 자리에 예외 인자가 들어가고, 404·401이 아닌 4xx는 WARN으로 남는다")
    void argumentsAreFormattedAndConflictIsWarn() throws Exception {
        mockMvc.perform(get("/conflict"))
                .andExpect(status().isConflict())
                .andExpect(jsonPath("$.code").value("COMMON103"))
                .andExpect(jsonPath("$.detail").value("이미 존재하는 등급 코드입니다: VIP"));
        assertThat(lastLog().getLevel()).isEqualTo(Level.WARN);
        assertThat(lastLog().getThrowableProxy()).isNull();
    }

    @Test
    @DisplayName("처리되지 않은 예외는 500 COMMON500 고정 문구로 내리고 원인은 ERROR 로그(스택 포함)에만 남긴다")
    void unexpectedExceptionIsHidden() throws Exception {
        mockMvc.perform(get("/boom"))
                .andExpect(status().isInternalServerError())
                .andExpect(jsonPath("$.code").value("COMMON500"))
                .andExpect(jsonPath("$.detail").value("일시적인 오류가 발생했습니다. 잠시 후 다시 시도해 주세요."));
        ILoggingEvent event = lastLog();
        assertThat(event.getLevel()).isEqualTo(Level.ERROR);
        assertThat(event.getThrowableProxy().getMessage()).contains("내부 상태 오류");
    }

    @Test
    @DisplayName("@PreAuthorize 거부는 500이 아니라 인증 없음 401, 권한 없음 403으로 내린다")
    void securityExceptionsKeepTheirStatus() throws Exception {
        mockMvc.perform(get("/anonymous"))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("COMMON401"));
        mockMvc.perform(get("/denied"))
                .andExpect(status().isForbidden())
                .andExpect(jsonPath("$.code").value("COMMON403"))
                .andExpect(jsonPath("$.detail").value("접근 권한이 없습니다."));
    }

    @Test
    @DisplayName("검증 실패는 400 COMMON400과 필드별 errors[]로 내린다")
    void validationErrorsAreListed() throws Exception {
        mockMvc.perform(post("/validate").contentType(MediaType.APPLICATION_JSON).content("{\"title\":\"\"}"))
                .andExpect(status().isBadRequest())
                .andExpect(jsonPath("$.code").value("COMMON400"))
                .andExpect(jsonPath("$.errors[0].field").value("title"))
                .andExpect(jsonPath("$.errors[0].message").value("필수 입력입니다."));
    }

    @Test
    @DisplayName("Spring 내부 예외(지원하지 않는 메서드)에도 상태별 공통 코드와 한국어 문구가 붙는다")
    void springExceptionsGetCommonCode() throws Exception {
        mockMvc.perform(post("/not-found"))
                .andExpect(status().isMethodNotAllowed())
                .andExpect(jsonPath("$.code").value("COMMON405"))
                .andExpect(jsonPath("$.detail").value("지원하지 않는 요청 방식입니다."));
    }

    @Test
    @DisplayName("거절된 요청(410·409·404)의 로그에는 경로의 긴 토큰이 없고 {redacted}가 있다. 응답의 instance는 그대로다")
    void tokenLikeSegmentIsRedactedInRejectionLogs() throws Exception {
        mockMvc.perform(get("/pending/" + FAKE_TOKEN))
                .andExpect(status().isGone())
                .andExpect(jsonPath("$.instance").value("/pending/" + FAKE_TOKEN));
        assertThat(lastLog().getLevel()).isEqualTo(Level.WARN);
        assertThat(lastLog().getFormattedMessage())
                .doesNotContain(FAKE_TOKEN)
                .contains("status=410 path=/pending/{redacted} ");

        mockMvc.perform(post("/pending/" + FAKE_TOKEN + "/confirm"))
                .andExpect(status().isConflict());
        assertThat(lastLog().getLevel()).isEqualTo(Level.WARN);
        assertThat(lastLog().getFormattedMessage())
                .doesNotContain(FAKE_TOKEN)
                .contains("status=409 path=/pending/{redacted}/confirm ");

        mockMvc.perform(get("/pending/" + FAKE_TOKEN + "/missing"))
                .andExpect(status().isNotFound());
        assertThat(lastLog().getLevel()).isEqualTo(Level.INFO);
        assertThat(lastLog().getFormattedMessage())
                .doesNotContain(FAKE_TOKEN)
                .contains("status=404 path=/pending/{redacted}/missing ");
    }

    @Test
    @DisplayName("서버 오류(5xx) 로그의 path도 같은 함수로 가려진다")
    void tokenLikeSegmentIsRedactedInServerErrorLogs() throws Exception {
        mockMvc.perform(get("/pending/" + FAKE_TOKEN + "/boom"))
                .andExpect(status().isInternalServerError());
        assertThat(lastLog().getLevel()).isEqualTo(Level.ERROR);
        assertThat(lastLog().getFormattedMessage())
                .doesNotContain(FAKE_TOKEN)
                .contains("path=/pending/{redacted}/boom ");
    }

    @Test
    @DisplayName("짧은 id와 보통 낱말 경로는 로그에 그대로 남고, 쿼리 문자열은 남지 않는다")
    void shortIdStaysAndQueryIsDropped() throws Exception {
        mockMvc.perform(get("/items/42?code=" + FAKE_TOKEN + "&page=3"))
                .andExpect(status().isConflict());
        assertThat(lastLog().getFormattedMessage())
                .contains("path=/items/42 ")
                .doesNotContain(FAKE_TOKEN)
                .doesNotContain("page=3")
                .doesNotContain("?");
    }

    @Test
    @DisplayName("redactPath: 토큰처럼 보이는 조각만 가리고, 쿼리·경로 매개변수·조각 표시는 버린다")
    void redactPathRules() {
        assertThat(GlobalExceptionHandler.redactPath(null)).isEmpty();
        assertThat(GlobalExceptionHandler.redactPath("")).isEmpty();
        assertThat(GlobalExceptionHandler.redactPath("/")).isEqualTo("/");
        assertThat(GlobalExceptionHandler.redactPath("/api/v1/users/42/grades/VIP")).isEqualTo("/api/v1/users/42/grades/VIP");
        assertThat(GlobalExceptionHandler.redactPath("/api/v1/items/abcdefghij123456789")).isEqualTo("/api/v1/items/abcdefghij123456789");
        assertThat(GlobalExceptionHandler.redactPath("/api/v1/items/abcdefghij1234567890")).isEqualTo("/api/v1/items/{redacted}");
        assertThat(GlobalExceptionHandler.redactPath("/a/" + FAKE_TOKEN + "/b/" + FAKE_TOKEN + "/")).isEqualTo("/a/{redacted}/b/{redacted}/");
        assertThat(GlobalExceptionHandler.redactPath("/a/b?token=" + FAKE_TOKEN)).isEqualTo("/a/b");
        assertThat(GlobalExceptionHandler.redactPath("/a/b#" + FAKE_TOKEN)).isEqualTo("/a/b");
        assertThat(GlobalExceptionHandler.redactPath("/a/b;v=" + FAKE_TOKEN + "/c")).isEqualTo("/a/b/c");
        assertThat(GlobalExceptionHandler.redactPath("/a/" + FAKE_TOKEN + ";v=1")).isEqualTo("/a/{redacted}");
        assertThat(GlobalExceptionHandler.redactPath("/a/" + FAKE_TOKEN + ".json")).isEqualTo("/a/{redacted}");
        assertThat(GlobalExceptionHandler.redactPath("/a/%46AKE-token_0123456789abcdefXYZ")).isEqualTo("/a/{redacted}");
        assertThat(GlobalExceptionHandler.redactPath("/a/%ED%95%9C%EA%B8%80")).isEqualTo("/a/%ED%95%9C%EA%B8%80");
    }

    private ILoggingEvent lastLog() {
        assertThat(logs.list).isNotEmpty();
        return logs.list.get(logs.list.size() - 1);
    }
}
