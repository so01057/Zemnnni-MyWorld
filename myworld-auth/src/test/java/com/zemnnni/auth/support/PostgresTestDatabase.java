package com.zemnnni.auth.support;

import com.zemnnni.common.util.UlidUtils;
import org.springframework.test.context.DynamicPropertyRegistry;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import java.sql.Statement;

/**
 * @작성자 : zemnnni
 * @파일명 : PostgresTestDatabase
 * @작성일 : 2026-12-27
 * @설명 : 태그 postgres 시험이 쓰는 시험용 DB. AUTH_IT_ADMIN_URL의 서버에 새로 만들고 끝나면 지운다. 표는 Flyway가 세운다.
 */
public final class PostgresTestDatabase {

    private static final String LOCAL_URL = "jdbc:postgresql://127\\.0\\.0\\.1:\\d{1,5}/[a-z0-9_]+";

    private final String name = "myworld_auth_it_" + UlidUtils.generate().toLowerCase();

    public void create(final DynamicPropertyRegistry registry) throws SQLException {
        String adminUrl = adminUrl();
        execute("CREATE DATABASE " + name);
        String url = adminUrl.substring(0, adminUrl.lastIndexOf('/') + 1) + name;
        registry.add("spring.datasource.url", () -> url);
        registry.add("spring.datasource.username", () -> "postgres");
        registry.add("spring.datasource.password", () -> "");
    }

    public void drop() throws SQLException {
        execute("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)");
    }

    /* 실수로 다른 DB에 붙지 않게 이 PC의 주소만 받는다. 주소는 오류 문구에 싣지 않는다 */
    private static String adminUrl() {
        String url = System.getenv("AUTH_IT_ADMIN_URL");
        if (url == null || !url.matches(LOCAL_URL)) {
            throw new IllegalStateException("AUTH_IT_ADMIN_URL은 jdbc:postgresql://127.0.0.1:<port>/<database> 꼴만 받는다");
        }
        return url;
    }

    private static void execute(final String sql) throws SQLException {
        try (Connection connection = DriverManager.getConnection(adminUrl(), "postgres", "");
             Statement statement = connection.createStatement()) {
            statement.execute(sql);
        }
    }
}
