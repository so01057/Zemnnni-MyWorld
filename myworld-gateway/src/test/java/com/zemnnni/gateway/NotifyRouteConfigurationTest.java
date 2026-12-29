package com.zemnnni.gateway;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.bind.PropertySourcesPlaceholdersResolver;
import org.springframework.boot.context.properties.source.ConfigurationPropertySources;
import org.springframework.boot.env.YamlPropertySourceLoader;
import org.springframework.cloud.gateway.config.GatewayProperties;
import org.springframework.cloud.gateway.route.RouteDefinition;
import org.springframework.core.env.MutablePropertySources;
import org.springframework.core.env.PropertySource;
import org.springframework.core.io.ClassPathResource;

import java.net.URI;
import java.time.Duration;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : NotifyRouteConfigurationTest
 * @작성일 : 2026-12-23
 * @설명 : notify 라우트가 기본값 8087로 가고, 응답을 읽는 필터와 응답 시간 제한이 없는지 설정 바인딩으로 검증 (T-57d)
 */
class NotifyRouteConfigurationTest {

    private Binder binder(final String... files) throws Exception {
        MutablePropertySources sources = new MutablePropertySources();
        YamlPropertySourceLoader loader = new YamlPropertySourceLoader();
        /* 뒤에 오는 파일(프로필)이 우선 */
        for (String file : files) {
            List<PropertySource<?>> loaded = loader.load(file, new ClassPathResource(file));
            loaded.forEach(sources::addFirst);
        }
        return new Binder(ConfigurationPropertySources.from(sources), new PropertySourcesPlaceholdersResolver(sources));
    }

    private RouteDefinition route(final String id) throws Exception {
        GatewayProperties props = binder("application.yml").bind("spring.cloud.gateway.server.webflux", GatewayProperties.class).get();
        return props.getRoutes().stream().filter(r -> id.equals(r.getId())).findFirst().orElseThrow();
    }

    @Test
    @DisplayName("/api/v1/notify/** 는 기본값 localhost:8087로 가고 필터와 라우트별 시간 제한이 없다")
    void apiRouteGoesTo8087() throws Exception {
        RouteDefinition route = route("myworld-notify-route");

        assertThat(route.getUri()).isEqualTo(URI.create("http://localhost:8087"));
        assertThat(route.getPredicates()).hasSize(1);
        assertThat(route.getPredicates().get(0).getName()).isEqualTo("Path");
        assertThat(route.getPredicates().get(0).getArgs().values()).containsExactly("/api/v1/notify/**");
        assertThat(route.getFilters()).isEmpty();
        assertThat(route.getMetadata()).isEmpty();
    }

    @Test
    @DisplayName("/notify/health 는 8087의 /health로 다시 쓴다")
    void healthRouteRewritesTo8087Health() throws Exception {
        RouteDefinition route = route("myworld-notify-health");

        assertThat(route.getUri()).isEqualTo(URI.create("http://localhost:8087"));
        assertThat(route.getPredicates().get(0).getArgs().values()).containsExactly("/notify/health");
        assertThat(route.getFilters()).hasSize(1);
        assertThat(route.getFilters().get(0).getName()).isEqualTo("RewritePath");
        assertThat(route.getFilters().get(0).getArgs().values()).containsExactly("/notify/health", "/health");
    }

    @Test
    @DisplayName("게이트웨이에 응답 시간 제한이 없다(오래 열린 SSE 연결을 게이트웨이가 끊지 않는다)")
    void noResponseTimeoutIsConfigured() throws Exception {
        for (Binder binder : List.of(binder("application.yml"), binder("application.yml", "application-local.yml"))) {
            assertThat(binder.bind("spring.cloud.gateway.server.webflux.httpclient.response-timeout", Duration.class).isBound()).isFalse();
            assertThat(binder.bind("spring.cloud.gateway.server.webflux.httpclient.pool.max-life-time", Duration.class).isBound()).isFalse();
        }
    }
}
