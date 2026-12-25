package com.zemnnni.auth.domain.auth.oauth2;

import org.springframework.security.oauth2.client.registration.ClientRegistration;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthProviderRegistry
 * @작성일 : 2026-12-25
 * @설명 : 켜진 소셜 로그인 제공자. 설정값(client id와 secret)이 둘 다 있는 제공자만 들어 있고, 하나도 없으면 비어 있다.
 *         밖에는 이름만 알려 준다(T-84a)
 */
public class OAuthProviderRegistry implements ClientRegistrationRepository {

    private final Map<String, ClientRegistration> registrations = new LinkedHashMap<>();

    public OAuthProviderRegistry(final List<ClientRegistration> enabled) {
        enabled.forEach(registration -> registrations.put(registration.getRegistrationId(), registration));
    }

    @Override
    public ClientRegistration findByRegistrationId(final String registrationId) {
        return registrationId == null ? null : registrations.get(registrationId);
    }

    public boolean isEnabled(final String registrationId) {
        return findByRegistrationId(registrationId) != null;
    }

    /* 켜진 제공자의 이름, 등록한 순서대로 */
    public List<String> names() {
        return List.copyOf(registrations.keySet());
    }
}
