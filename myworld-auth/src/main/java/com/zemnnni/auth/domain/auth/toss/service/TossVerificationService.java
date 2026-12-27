package com.zemnnni.auth.domain.auth.toss.service;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.entity.TossVerification;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.http.*;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.springframework.stereotype.Service;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;
import org.springframework.web.client.RestTemplate;

import java.util.Base64;
import java.util.Map;
import java.util.Objects;

@Slf4j
@Service
@ConditionalOnProperty(name = "auth.identity-verification.enabled", havingValue = "true")
public class TossVerificationService {

    private static final String TOSS_API_BASE = "https://api.tosspayments.com/v1/identity-verifications";
    private static final int VERIFICATION_ID_MAX_LENGTH = 100;
    private static final int CALLBACK_URL_MAX_LENGTH = 500;

    private final TossVerificationRepository verificationRepository;
    private final UserRepository userRepository;
    private final UserRowLock userRowLock;
    private final TransactionTemplate transactionTemplate;
    private final RestTemplate restTemplate;
    private final String tossSecretKey;

    public TossVerificationService(TossVerificationRepository verificationRepository,
                                   UserRepository userRepository, UserRowLock userRowLock,
                                   PlatformTransactionManager transactionManager,
                                   @Value("${toss.secret-key:}") String tossSecretKey) {
        this.verificationRepository = verificationRepository;
        this.userRepository = userRepository;
        this.userRowLock = userRowLock;
        this.transactionTemplate = new TransactionTemplate(transactionManager);
        this.restTemplate = new RestTemplate();
        this.tossSecretKey = tossSecretKey;
    }

    /**
     * Toss 본인인증 요청 — verificationId 를 받아 프론트엔드에 전달
     * 프론트엔드는 이 ID로 Toss 위젯을 초기화.
     * Toss를 부르는 동안에는 트랜잭션도 잠금도 없다. 저장할 때 사용자 행을 먼저 잠그고, 이미 탈퇴한 회원이면 저장하지 않는다
     */
    public Map<String, String> requestVerification(String userId, String callbackUrl) {
        InputText.check(callbackUrl, "callbackUrl", CALLBACK_URL_MAX_LENGTH);

        /* Toss API: POST /v1/identity-verifications → { identityVerificationId } */
        HttpHeaders headers = buildAuthHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);

        ResponseEntity<Map> response = restTemplate.exchange(
            TOSS_API_BASE,
            HttpMethod.POST,
            new HttpEntity<>(Map.of(), headers),
            Map.class
        );

        if (!response.getStatusCode().is2xxSuccessful() || response.getBody() == null) {
            throw new ZemnnniException(AuthErrorCode.TOSS_REQUEST_FAILED);
        }

        String verificationId = String.valueOf(response.getBody().get("identityVerificationId"));

        TossVerification entity = TossVerification.builder()
            .id(UlidUtils.generate())
            .userId(userId)
            .verificationId(verificationId)
            .status("REQUESTED")
            .callbackUrl(callbackUrl)
            .build();

        transactionTemplate.executeWithoutResult(tx -> {
            lockUserIfPresent(userId);
            verificationRepository.save(entity);
        });
        log.info("[TossVerificationService] 본인인증 요청 완료 - verificationId: {}", verificationId);
        return Map.of("identityVerificationId", verificationId);
    }

    /**
     * 프론트엔드 인증 완료 후 서버에서 결과 확인 및 저장.
     * Toss를 부르는 동안에는 트랜잭션도 잠금도 없다. 저장할 때 사용자 행을 먼저 잠그고 인증 행을 다시 본다
     */
    public Map<String, Object> confirmVerification(String verificationId, String userId) {
        /* 값이 빈 요청은 조회 전에 거절 */
        if (verificationId == null || verificationId.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND);
        }
        InputText.check(verificationId, "identityVerificationId", VERIFICATION_ID_MAX_LENGTH);
        findUnfinished(verificationId, userId);

        /* Toss API: GET /v1/identity-verifications/{verificationId} */
        HttpHeaders headers = buildAuthHeaders();
        ResponseEntity<Map> response = restTemplate.exchange(
            TOSS_API_BASE + "/" + verificationId,
            HttpMethod.GET,
            new HttpEntity<>(headers),
            Map.class
        );

        if (!response.getStatusCode().is2xxSuccessful() || response.getBody() == null) {
            throw new ZemnnniException(AuthErrorCode.TOSS_RESULT_FAILED);
        }

        Map<String, Object> result = response.getBody();
        return transactionTemplate.execute(tx -> saveResult(verificationId, userId, result));
    }

    /* 요청한 사용자의 인증 행만 처리한다. 그 밖의 행은 없는 것과 같게 답한다 */
    private TossVerification findUnfinished(final String verificationId, final String userId) {
        TossVerification entity = verificationRepository.findByVerificationId(verificationId)
            .filter(found -> Objects.equals(found.getUserId(), userId))
            .orElseThrow(() -> new ZemnnniException(AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND));
        if ("DONE".equals(entity.getStatus())) {
            throw new ZemnnniException(AuthErrorCode.TOSS_ALREADY_COMPLETED);
        }
        return entity;
    }

    /* 로그인 없이 한 요청이면 잠글 사용자가 없어 null이다. 없거나 이미 탈퇴한 사용자면 거절한다 */
    private User lockUserIfPresent(final String userId) {
        return userId == null ? null : userRowLock.lockActiveUser(userId)
            .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
    }

    private Map<String, Object> saveResult(final String verificationId, final String userId, final Map<String, Object> result) {
        User user = lockUserIfPresent(userId);
        TossVerification entity = findUnfinished(verificationId, userId);
        String status = String.valueOf(result.getOrDefault("status", "FAILED"));

        entity.setStatus("DONE".equalsIgnoreCase(status) ? "DONE" : "FAILED");
        entity.setVerifiedName(String.valueOf(result.getOrDefault("name", "")));
        entity.setVerifiedPhone(String.valueOf(result.getOrDefault("mobilePhone", "")));
        entity.setVerifiedBirthday(String.valueOf(result.getOrDefault("birthday", "")));
        verificationRepository.save(entity);

        /* 본인인증 완료 시 사용자 identity_verified 플래그 업데이트 */
        if ("DONE".equals(entity.getStatus()) && user != null) {
            user.setIdentityVerified(YnUtils.Y);
            userRepository.save(user);
        }

        log.info("[TossVerificationService] 본인인증 확인 완료 - verificationId: {}, status: {}", verificationId, entity.getStatus());
        return Map.of(
            "status",   entity.getStatus(),
            "name",     entity.getVerifiedName() != null ? entity.getVerifiedName() : "",
            "phone",    entity.getVerifiedPhone() != null ? entity.getVerifiedPhone() : "",
            "birthday", entity.getVerifiedBirthday() != null ? entity.getVerifiedBirthday() : ""
        );
    }

    private HttpHeaders buildAuthHeaders() {
        /* Toss Payments: Authorization: Basic Base64(secretKey:) */
        String encoded = Base64.getEncoder().encodeToString((tossSecretKey + ":").getBytes());
        HttpHeaders headers = new HttpHeaders();
        headers.set("Authorization", "Basic " + encoded);
        return headers;
    }
}
