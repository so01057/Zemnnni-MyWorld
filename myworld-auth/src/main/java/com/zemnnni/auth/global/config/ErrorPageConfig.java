package com.zemnnni.auth.global.config;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.web.servlet.error.ErrorViewResolver;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.MediaType;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.View;
import org.springframework.web.util.HtmlUtils;

import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : ErrorPageConfig
 * @작성일 : 2026-12-25
 * @설명 : 컨트롤러 밖(필터, 서블릿 컨테이너)에서 난 오류를 브라우저로 열었을 때 Spring Boot의 기본 오류 화면(Whitelabel) 대신
 *         짧은 안내와 로그인 화면 링크만 보인다. 상태 코드는 그대로 두고, 요청에서 온 값이나 오류 내용은 화면에 싣지 않는다.
 *         JSON을 받는 요청의 응답은 바꾸지 않는다(T-84a)
 */
@Configuration
public class ErrorPageConfig {

    @Bean
    public ErrorViewResolver errorViewResolver(
            @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") final String authUiUrl) {
        View page = new GuidePage(authUiUrl);
        return (request, status, model) -> new ModelAndView(page);
    }

    private static final class GuidePage implements View {

        private final String html;

        private GuidePage(final String authUiUrl) {
            this.html = "<!doctype html><html lang=\"ko\"><head><meta charset=\"utf-8\">"
                    + "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
                    + "<title>myworld</title></head><body>"
                    + "<p>요청을 처리할 수 없어요.</p>"
                    + "<p><a href=\"" + HtmlUtils.htmlEscape(authUiUrl) + "\">로그인 화면으로 가기</a></p>"
                    + "</body></html>";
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
}
