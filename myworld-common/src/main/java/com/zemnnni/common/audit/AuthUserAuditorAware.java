package com.zemnnni.common.audit;

import com.zemnnni.common.auth.AuthUser;
import org.springframework.data.domain.AuditorAware;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.Optional;

/**
 * @작성자 : zemnnni
 * @파일명 : AuthUserAuditorAware
 * @작성일 : 2026-10-24
 * @설명 : JPA Auditing의 감사 사용자(creator·modifier) 결정. 인증 principal이 AuthUser면 그 사용자 ID, 아니면(비로그인 요청, 스케줄러, 기동 시 시드) "system".
 */
public class AuthUserAuditorAware implements AuditorAware<String> {

    public static final String SYSTEM_AUDITOR = "system";

    @Override
    public Optional<String> getCurrentAuditor() {
        Authentication auth = SecurityContextHolder.getContext().getAuthentication();
        if (auth != null && auth.getPrincipal() instanceof AuthUser user) {
            return Optional.of(user.getId());
        }
        return Optional.of(SYSTEM_AUDITOR);
    }
}
