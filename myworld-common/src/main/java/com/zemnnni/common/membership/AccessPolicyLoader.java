package com.zemnnni.common.membership;

import org.springframework.jdbc.core.JdbcTemplate;

import java.util.List;

/**
 * 접근 정책을 DB 에서 로드한다.
 * 테이블명은 ServiceProperties 를 통해 서비스마다 다르게 설정된다.
 */
public class AccessPolicyLoader {

    private final JdbcTemplate jdbc;
    private final ServiceProperties props;

    public AccessPolicyLoader(JdbcTemplate jdbc, ServiceProperties props) {
        this.jdbc = jdbc;
        this.props = props;
    }

    public List<AccessPolicyRecord> loadAll() {
        String sql = "SELECT policy_id, path_pattern, http_method, access_level, required_grade, description, sort_order"
                + " FROM " + props.getPolicyTable()
                + " WHERE use_yn = 'Y'"
                + " ORDER BY sort_order ASC";

        return jdbc.query(sql, (rs, rowNum) -> new AccessPolicyRecord(
                rs.getString("policy_id"),
                rs.getString("path_pattern"),
                rs.getString("http_method"),
                AccessLevel.valueOf(rs.getString("access_level")),
                rs.getString("required_grade"),
                rs.getString("description"),
                rs.getInt("sort_order")
        ));
    }
}
