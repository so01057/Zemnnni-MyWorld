package com.zemnnni.common.membership;

import org.springframework.jdbc.core.JdbcTemplate;

/**
 * 사용자가 해당 서비스의 정회원인지 DB 에서 확인한다.
 * 서비스별 멤버 테이블명은 ServiceProperties 로 설정한다.
 */
public class ServiceMemberChecker {

    private final JdbcTemplate jdbc;
    private final ServiceProperties props;

    public ServiceMemberChecker(JdbcTemplate jdbc, ServiceProperties props) {
        this.jdbc = jdbc;
        this.props = props;
    }

    public boolean isMember(String userId) {
        if (userId == null || userId.isBlank()) return false;
        String sql = "SELECT COUNT(*) FROM " + props.getMemberTable()
                + " WHERE user_id = ? AND status = 'Y'";
        Integer count = jdbc.queryForObject(sql, Integer.class, userId);
        return count != null && count > 0;
    }

    /* 서비스 등급 충족 여부 — 사용자 grade 우선순위 >= 요구 grade 우선순위 (grade_master JOIN) */
    public boolean hasGrade(String userId, String requiredGradeCode) {
        if (userId == null || userId.isBlank() || requiredGradeCode == null) return false;
        String gradeTable = props.getGradeTable();
        if (gradeTable == null || gradeTable.isBlank()) return false;
        String sql = "SELECT COUNT(*) FROM " + props.getMemberTable() + " m"
                + " JOIN " + gradeTable + " ug ON m.grade = ug.grade_code AND ug.use_yn = 'Y'"
                + " WHERE m.user_id = ? AND m.status = 'Y'"
                + " AND ug.priority >= ("
                + "   SELECT rg.priority FROM " + gradeTable + " rg"
                + "   WHERE rg.grade_code = ? AND rg.use_yn = 'Y' LIMIT 1"
                + " )";
        Integer count = jdbc.queryForObject(sql, Integer.class, userId, requiredGradeCode);
        return count != null && count > 0;
    }
}
