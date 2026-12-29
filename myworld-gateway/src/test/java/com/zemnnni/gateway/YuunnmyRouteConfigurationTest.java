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
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : YuunnmyRouteConfigurationTest
 * @작성일 : 2026-12-17
 * @설명 : yuunnmy 라우트가 기본값 8086으로 가고, 허용 사용자 검사가 운영은 켜짐·빈 목록, local 프로필은 꺼짐인지 설정 바인딩으로 검증 (T-40f)
 */
class YuunnmyRouteConfigurationTest {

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
    @DisplayName("/api/v1/yuunnmy/** 는 기본값 localhost:8086으로 가고 본문을 읽는 필터가 없다")
    void apiRouteGoesTo8086() throws Exception {
        RouteDefinition route = route("myworld-yuunnmy-route");

        assertThat(route.getUri()).isEqualTo(URI.create("http://localhost:8086"));
        assertThat(route.getPredicates()).hasSize(1);
        assertThat(route.getPredicates().get(0).getName()).isEqualTo("Path");
        assertThat(route.getPredicates().get(0).getArgs().values()).containsExactly("/api/v1/yuunnmy/**");
        assertThat(route.getFilters()).isEmpty();
    }

    @Test
    @DisplayName("/yuunnmy/health 는 8086의 /health로 다시 쓴다")
    void healthRouteRewritesTo8086Health() throws Exception {
        RouteDefinition route = route("myworld-yuunnmy-health");

        assertThat(route.getUri()).isEqualTo(URI.create("http://localhost:8086"));
        assertThat(route.getPredicates().get(0).getArgs().values()).containsExactly("/yuunnmy/health");
        assertThat(route.getFilters()).hasSize(1);
        assertThat(route.getFilters().get(0).getName()).isEqualTo("RewritePath");
        assertThat(route.getFilters().get(0).getArgs().values()).containsExactly("/yuunnmy/health", "/health");
    }

    @Test
    @DisplayName("운영(기본 프로필)은 허용 사용자 검사가 켜져 있고 목록 기본값은 비어 있다(모두 403)")
    void productionEnablesAllowedCheckWithEmptyList() throws Exception {
        Binder binder = binder("application.yml");

        assertThat(binder.bind("myworld.gateway.yuunnmy-allowed-check-enabled", Boolean.class).get()).isTrue();
        assertThat(binder.bind("myworld.gateway.yuunnmy-allowed-user-ids", String.class).orElse("")).isEmpty();
    }

    @Test
    @DisplayName("local 프로필은 e2e가 새 사용자를 만들므로 허용 사용자 검사를 끈다")
    void localProfileDisablesAllowedCheck() throws Exception {
        Binder binder = binder("application.yml", "application-local.yml");

        assertThat(binder.bind("myworld.gateway.yuunnmy-allowed-check-enabled", Boolean.class).get()).isFalse();
    }
}
