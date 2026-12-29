package com.zemnnni.gateway;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.bind.PropertySourcesPlaceholdersResolver;
import org.springframework.boot.context.properties.source.ConfigurationPropertySources;
import org.springframework.boot.env.YamlPropertySourceLoader;
import org.springframework.cloud.gateway.config.GlobalCorsProperties;
import org.springframework.core.env.MutablePropertySources;
import org.springframework.core.env.PropertySource;
import org.springframework.core.io.ClassPathResource;
import org.springframework.web.cors.CorsConfiguration;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : CorsConfigurationTest
 * @작성일 : 2026-10-24
 * @설명 : 게이트웨이 CORS가 운영에서는 실제 UI Origin만 허용하고(와일드카드·localhost 없음),
 *        local 프로필에서만 localhost 개발 서버를 더하는지 설정 바인딩으로 검증 (D-6)
 */
class CorsConfigurationTest {

    private CorsConfiguration bind(final String... files) throws Exception {
        MutablePropertySources sources = new MutablePropertySources();
        YamlPropertySourceLoader loader = new YamlPropertySourceLoader();
        /* 뒤에 오는 파일(프로필)이 우선 */
        for (String file : files) {
            List<PropertySource<?>> loaded = loader.load(file, new ClassPathResource(file));
            loaded.forEach(sources::addFirst);
        }
        Binder binder = new Binder(ConfigurationPropertySources.from(sources), new PropertySourcesPlaceholdersResolver(sources));
        GlobalCorsProperties props = binder.bind("spring.cloud.gateway.server.webflux.globalcors", GlobalCorsProperties.class).get();
        return props.getCorsConfigurations().get("/**");
    }

    @Test
    @DisplayName("운영(기본 프로필)은 API를 호출하는 UI 9개 Origin만 허용하고 자격증명을 보낸다")
    void productionAllowsExplicitOriginsOnly() throws Exception {
        CorsConfiguration cors = bind("application.yml");

        assertThat(cors.getAllowedOrigins()).containsExactlyInAnyOrder(
                "https://zemnnni.com", "https://auth.zemnnni.com", "https://admin.zemnnni.com",
                "https://portfolio.zemnnni.com", "https://invest.zemnnni.com", "https://plan.zemnnni.com",
                "https://blog.zemnnni.com", "https://yuunnmy.zemnnni.com", "https://notify.zemnnni.com");
        assertThat(cors.getAllowedOriginPatterns()).isNullOrEmpty();
        assertThat(cors.getAllowCredentials()).isTrue();
        assertThat(cors.checkOrigin("http://localhost:5173")).isNull();
        assertThat(cors.checkOrigin("https://evil.zemnnni.com")).isNull();
        assertThat(cors.checkOrigin("https://plan.zemnnni.com")).isEqualTo("https://plan.zemnnni.com");
        assertThat(cors.checkOrigin("https://notify.zemnnni.com")).isEqualTo("https://notify.zemnnni.com");
    }

    @Test
    @DisplayName("화면이 429·503의 Retry-After를 읽을 수 있게 내보인다(local도 같다)")
    void exposesRetryAfter() throws Exception {
        assertThat(bind("application.yml").getExposedHeaders()).containsExactly("Retry-After");
        assertThat(bind("application.yml", "application-local.yml").getExposedHeaders()).containsExactly("Retry-After");
    }

    @Test
    @DisplayName("local 프로필에서는 localhost 개발 서버도 허용한다")
    void localProfileAddsLocalhost() throws Exception {
        CorsConfiguration cors = bind("application.yml", "application-local.yml");

        assertThat(cors.checkOrigin("http://localhost:5173")).isEqualTo("http://localhost:5173");
    }
}
