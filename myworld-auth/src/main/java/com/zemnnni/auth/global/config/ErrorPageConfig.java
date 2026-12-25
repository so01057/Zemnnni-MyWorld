package com.zemnnni.auth.global.config;

import jakarta.servlet.RequestDispatcher;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.apache.catalina.Valve;
import org.apache.catalina.connector.Request;
import org.apache.catalina.connector.Response;
import org.apache.catalina.core.StandardHost;
import org.apache.catalina.valves.ErrorReportValve;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.web.ServerProperties;
import org.springframework.boot.autoconfigure.web.servlet.error.BasicErrorController;
import org.springframework.boot.autoconfigure.web.servlet.error.ErrorViewResolver;
import org.springframework.boot.web.embedded.tomcat.TomcatServletWebServerFactory;
import org.springframework.boot.web.error.ErrorAttributeOptions;
import org.springframework.boot.web.server.WebServerFactoryCustomizer;
import org.springframework.boot.web.servlet.error.ErrorAttributes;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.Ordered;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.View;
import org.springframework.web.util.HtmlUtils;

import java.io.IOException;
import java.io.Writer;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : ErrorPageConfig
 * @작성일 : 2026-12-25
 * @설명 : 컨트롤러 밖(필터, 서블릿 컨테이너)에서 난 오류를 브라우저로 열었을 때 Spring Boot의 기본 오류 화면(Whitelabel)이나
 *         Tomcat의 기본 오류 화면 대신 짧은 안내와 로그인 화면 링크만 보인다. 상태 코드는 그대로 두고, 요청에서 온 값이나 오류 내용,
 *         서버 종류·버전은 화면에 싣지 않는다. JSON을 받는 요청에는 지금의 JSON 오류 꼴로 답한다(T-84a).
 *         오류 응답에는 Cache-Control: no-store와 X-Content-Type-Options: nosniff를 싣고, /error를 직접 열면 404로 답하고,
 *         Tomcat이 서블릿에 넘기기 전에 스스로 거절한 요청(예: 인코딩된 빗금이 든 주소의 400)도 같은 안내로 답한다(T-82b)
 */
@Slf4j
@Configuration
public class ErrorPageConfig {

    private static final String NO_STORE = "no-store";
    private static final String NOSNIFF_HEADER = "X-Content-Type-Options";
    private static final String NOSNIFF = "nosniff";

    @Bean
    public ErrorViewResolver errorViewResolver(
            @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") final String authUiUrl) {
        View page = new GuidePage(guideHtml(authUiUrl));
        return (request, status, model) -> new ModelAndView(page);
    }

    /* Spring Boot의 기본 오류 컨트롤러(BasicErrorController) 자리에 선다 */
    @Bean
    public BasicErrorController authErrorController(final ErrorAttributes errorAttributes,
                                                    final ServerProperties serverProperties,
                                                    final ObjectProvider<ErrorViewResolver> errorViewResolvers) {
        return new AuthErrorController(errorAttributes, serverProperties, errorViewResolvers.orderedStream().toList());
    }

    @Bean
    public WebServerFactoryCustomizer<TomcatServletWebServerFactory> containerErrorPageCustomizer(
            @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") final String authUiUrl) {
        return new ContainerErrorPageCustomizer(guideHtml(authUiUrl));
    }

    private static String guideHtml(final String authUiUrl) {
        return "<!doctype html><html lang=\"ko\"><head><meta charset=\"utf-8\">"
                + "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
                + "<title>myworld</title></head><body>"
                + "<p>요청을 처리할 수 없어요.</p>"
                + "<p><a href=\"" + HtmlUtils.htmlEscape(authUiUrl) + "\">로그인 화면으로 가기</a></p>"
                + "</body></html>";
    }

    private static final class GuidePage implements View {

        private final String html;

        private GuidePage(final String html) {
            this.html = html;
        }

        @Override
        public String getContentType() {
            return MediaType.TEXT_HTML_VALUE;
        }

        @Override
        public void render(final Map<String, ?> model, final HttpServletRequest request,
                           final HttpServletResponse response) throws Exception {
            response.setContentType("text/html;charset=UTF-8");
            response.getWriter().write(html);
        }
    }

    /* 오류 응답(안내 화면과 JSON 모두)에 두 머리를 싣는다. Spring Security가 요청을 필터에 들이기 전에 거절하면(방화벽의 400)
       보안 머리를 쓰는 필터를 거치지 않아 이 머리들이 빠진다.
       오류 처리 중이 아닌데 /error를 직접 연 요청은 서버 오류(500)가 아니라 없는 경로(404)로 답한다 */
    static final class AuthErrorController extends BasicErrorController {

        AuthErrorController(final ErrorAttributes errorAttributes, final ServerProperties serverProperties,
                            final List<ErrorViewResolver> errorViewResolvers) {
            super(errorAttributes, serverProperties.getError(), errorViewResolvers);
        }

        @Override
        public ModelAndView errorHtml(final HttpServletRequest request, final HttpServletResponse response) {
            response.setHeader(HttpHeaders.CACHE_CONTROL, NO_STORE);
            response.setHeader(NOSNIFF_HEADER, NOSNIFF);
            return super.errorHtml(request, response);
        }

        @Override
        public ResponseEntity<Map<String, Object>> error(final HttpServletRequest request) {
            ResponseEntity<Map<String, Object>> response = super.error(request);
            return ResponseEntity.status(response.getStatusCode())
                    .header(HttpHeaders.CACHE_CONTROL, NO_STORE)
                    .header(NOSNIFF_HEADER, NOSNIFF)
                    .body(response.getBody());
        }

        @Override
        protected HttpStatus getStatus(final HttpServletRequest request) {
            return openedDirectly(request) ? HttpStatus.NOT_FOUND : super.getStatus(request);
        }

        @Override
        protected Map<String, Object> getErrorAttributes(final HttpServletRequest request, final ErrorAttributeOptions options) {
            Map<String, Object> attributes = super.getErrorAttributes(request, options);
            if (!openedDirectly(request)) {
                return attributes;
            }
            Map<String, Object> notFound = new LinkedHashMap<>(attributes);
            notFound.put("status", HttpStatus.NOT_FOUND.value());
            notFound.put("error", HttpStatus.NOT_FOUND.getReasonPhrase());
            return notFound;
        }

        private static boolean openedDirectly(final HttpServletRequest request) {
            return request.getAttribute(RequestDispatcher.ERROR_STATUS_CODE) == null;
        }
    }

    /* Tomcat의 오류 화면을 내는 밸브를 안내용으로 바꾼다. Spring Boot가 먼저 넣어 둔 밸브를 빼야 하므로 맨 나중에 돈다 */
    static final class ContainerErrorPageCustomizer
            implements WebServerFactoryCustomizer<TomcatServletWebServerFactory>, Ordered {

        private final String html;

        ContainerErrorPageCustomizer(final String html) {
            this.html = html;
        }

        @Override
        public void customize(final TomcatServletWebServerFactory factory) {
            factory.addContextCustomizers(context -> {
                if (!(context.getParent() instanceof StandardHost host)) {
                    return;
                }
                for (Valve valve : host.getPipeline().getValves()) {
                    if (valve instanceof ErrorReportValve) {
                        host.getPipeline().removeValve(valve);
                    }
                }
                host.getPipeline().addValve(new GuideErrorReportValve(html));
                /* 호스트가 시작할 때 이 이름의 밸브가 없으면 기본 밸브를 더한다. 위에서 넣은 밸브를 가리키게 한다 */
                host.setErrorReportValveClass(GuideErrorReportValve.class.getName());
            });
        }

        @Override
        public int getOrder() {
            return Ordered.LOWEST_PRECEDENCE;
        }
    }

    /* 서블릿(Spring)까지 가지 못하고 Tomcat이 스스로 답하는 오류의 본문. Tomcat의 기본 화면(상태 문구, 서버 이름·버전) 대신
       브라우저에는 같은 안내 화면을, 그 밖의 요청에는 짧은 JSON을 낸다. 요청에서 온 값은 싣지 않는다 */
    static final class GuideErrorReportValve extends ErrorReportValve {

        private final String html;

        GuideErrorReportValve(final String html) {
            this.html = html;
            setShowReport(false);
            setShowServerInfo(false);
        }

        @Override
        protected void report(final Request request, final Response response, final Throwable throwable) {
            int status = response.getStatus();
            if (status < HttpStatus.BAD_REQUEST.value() || response.getContentWritten() > 0 || !response.setErrorReported()) {
                return;
            }
            String accept = request.getHeader(HttpHeaders.ACCEPT);
            boolean browser = accept != null && accept.contains(MediaType.TEXT_HTML_VALUE);
            try {
                response.setHeader(HttpHeaders.CACHE_CONTROL, NO_STORE);
                response.setHeader(NOSNIFF_HEADER, NOSNIFF);
                response.setContentType(browser ? MediaType.TEXT_HTML_VALUE : MediaType.APPLICATION_JSON_VALUE);
                response.setCharacterEncoding("utf-8");
                Writer writer = response.getReporter();
                if (writer != null) {
                    writer.write(browser ? html : json(status));
                    response.finishResponse();
                }
            } catch (IOException | IllegalStateException e) {
                log.debug("[ErrorPageConfig] Tomcat 오류 응답을 쓰지 못함 - status: {}, type: {}", status, e.getClass().getSimpleName());
            }
        }

        private static String json(final int status) {
            HttpStatus resolved = HttpStatus.resolve(status);
            return "{\"timestamp\":\"" + Instant.now() + "\",\"status\":" + status
                    + ",\"error\":\"" + (resolved == null ? "Error" : resolved.getReasonPhrase()) + "\"}";
        }
    }
}
