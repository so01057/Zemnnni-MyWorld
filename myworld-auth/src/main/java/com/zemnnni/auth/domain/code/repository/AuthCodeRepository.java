package com.zemnnni.auth.domain.code.repository;

import com.zemnnni.auth.domain.code.entity.AuthCode;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

/**
 * [AuthCodeRepository] auth 코드 테이블(auth_code) 조회 DAO.
 */
@Repository
public interface AuthCodeRepository extends JpaRepository<AuthCode, String> {

    /**
     * 그룹 안에 사용 중인 코드인지 확인합니다.
     *
     * @param groupCode 코드 그룹 (예: THEME_MODE)
     * @param code 코드 값
     * @param useYn 사용 여부 (Y)
     * @return 있으면 true
     */
    boolean existsByGroupCodeAndCodeAndUseYn(String groupCode, String code, String useYn);
}
