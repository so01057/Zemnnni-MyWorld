package com.zemnnni.auth.domain.apikey.service;

import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyServiceTest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키의 시험(ApiKeyScenarios)을 메모리 DB에서 돌린다(T-159a)
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t159aapikey;DB_CLOSE_DELAY=-1;LOCK_TIMEOUT=10000",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
class ApiKeyServiceTest extends ApiKeyScenarios {
}
