package com.zemnnni.auth.migration;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceSeedMigrationTest
 * @작성일 : 2026-12-24
 * @설명 : 포털 서비스 시드(V2, V6)의 SQL 글을 읽어 줄과 값을 확인한다 (T-57p).
 *        DB에 실제로 올리는 확인은 로컬 스택(verify:e2e)이 한다.
 */
class PortalServiceSeedMigrationTest {

    private static final String V2 = "db/migration/V2__roles_portal_services_seed.sql";
    private static final String V6 = "db/migration/V6__portal_services_plan_blog_notify_seed.sql";
    private static final String COLUMNS = "(id, service_key, name, description, url, icon, category, sort_order, "
            + "visible_yn, status, creator, create_dt, modifier, modify_dt)";
    private static final Pattern ROW = Pattern.compile(
            "^\\('([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*(\\d+),"
                    + "\\s*'([^']*)',\\s*'([^']*)',\\s*'([^']*)',\\s*CURRENT_TIMESTAMP,\\s*'([^']*)',\\s*CURRENT_TIMESTAMP\\),?$",
            Pattern.MULTILINE);
    /* 홈 화면(apps/myworld-home-web의 CATEGORY_LABEL)이 이름표를 가진 값. 다른 값은 글자 그대로 묶음 제목이 된다 */
    private static final Set<String> HOME_CATEGORIES = Set.of("finance", "career", "dev", "system", "life");

    @Test
    @DisplayName("V6은 일정·블로그·알림 세 줄을 정한 값으로 넣는다")
    void v6InsertsThreeServices() throws Exception {
        List<String[]> rows = rows(read(V6));

        assertThat(rows).hasSize(3);
        assertRow(rows.get(0), "plan", "myworld Plan", "일정과 할 일을 달력으로 함께 관리",
                "https://plan.zemnnni.com", "📅", "life", "5");
        assertRow(rows.get(1), "blog", "myworld Blog", "만들면서 배운 것을 기록하는 개발 블로그",
                "https://blog.zemnnni.com", "✍️", "career", "6");
        assertRow(rows.get(2), "notify", "myworld 알림", "서비스에서 온 알림을 한곳에서 확인",
                "https://notify.zemnnni.com", "🔔", "system", "7");
    }

    @Test
    @DisplayName("V6은 이미 있는 줄을 고치지 않고, 같은 키가 있으면 건너뛴다")
    void v6KeepsExistingRows() throws Exception {
        String statements = withoutComments(read(V6));

        assertThat(statements).contains("INSERT INTO portal_services " + COLUMNS + " VALUES");
        assertThat(statements.trim()).endsWith("ON CONFLICT (service_key) DO NOTHING;");
        assertThat(statements.chars().filter(c -> c == ';').count()).isEqualTo(1);
        assertThat(statements.toUpperCase()).doesNotContain("UPDATE", "DELETE", "ALTER", "DROP", "TRUNCATE");
    }

    @Test
    @DisplayName("V2와 V6을 합치면 일곱 줄이고 id·키·순서가 겹치지 않는다")
    void v2AndV6DoNotCollide() throws Exception {
        List<String[]> all = new ArrayList<>(rows(read(V2)));
        all.addAll(rows(read(V6)));

        Set<String> ids = new HashSet<>();
        List<String> keys = new ArrayList<>();
        List<Integer> orders = new ArrayList<>();
        for (String[] row : all) {
            assertThat(row[0]).as(row[1]).matches("[0-9a-z]{26}");
            assertThat(ids.add(row[0])).as(row[0]).isTrue();
            assertThat(row[6]).as(row[1]).isIn(HOME_CATEGORIES);
            keys.add(row[1]);
            orders.add(Integer.parseInt(row[7]));
        }
        assertThat(keys).containsExactly("invest", "portfolio", "auth", "admin", "plan", "blog", "notify");
        assertThat(orders).containsExactly(1, 2, 3, 4, 5, 6, 7);
    }

    private static void assertRow(String[] row, String key, String name, String description, String url,
                                  String icon, String category, String sortOrder) {
        assertThat(row[0]).as(key).matches("[0-9a-z]{26}");
        assertThat(row).as(key).containsExactly(
                row[0], key, name, description, url, icon, category, sortOrder, "Y", "ACTIVE", "system", "system");
    }

    private static List<String[]> rows(String sql) {
        List<String[]> rows = new ArrayList<>();
        Matcher m = ROW.matcher(withoutComments(sql));
        while (m.find()) {
            String[] row = new String[m.groupCount()];
            for (int i = 0; i < row.length; i++) {
                row[i] = m.group(i + 1);
            }
            rows.add(row);
        }
        return rows;
    }

    private static String withoutComments(String sql) {
        return sql.replace("\r\n", "\n").replaceAll("(?s)/\\*.*?\\*/", "");
    }

    private static String read(String path) throws Exception {
        try (InputStream in = PortalServiceSeedMigrationTest.class.getClassLoader().getResourceAsStream(path)) {
            assertThat(in).as(path).isNotNull();
            return new String(in.readAllBytes(), StandardCharsets.UTF_8);
        }
    }
}
