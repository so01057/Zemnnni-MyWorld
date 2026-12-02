/* ==========================================================================
   [myworld-plan] 웹 푸시(Web Push) 구독 저장 + 실제 발송 처리 클래스 (PushSenderService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.push.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.plan.domain.push.dto.PushSubscribeRequest;
import com.zemnnni.plan.domain.push.entity.PlanPushSubscription;
import com.zemnnni.plan.domain.push.repository.PlanPushSubscriptionRepository;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import nl.martijndwars.webpush.Notification;
import nl.martijndwars.webpush.PushService;
import nl.martijndwars.webpush.Subscription;
import org.apache.http.HttpResponse;
import org.bouncycastle.jce.provider.BouncyCastleProvider;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.security.Security;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Collectors;

@Slf4j
@Service
public class PushSenderService {

    private final PlanPushSubscriptionRepository subscriptionRepository;
    private final ObjectMapper objectMapper;
    private final String vapidPublicKey;
    private final String vapidPrivateKey;
    private final String vapidSubject;

    /* VAPID 키가 비어있으면(아직 설정 안 됨) null로 남아 발송을 조용히 스킵 - 앱 기동 자체는 막지 않는다 */
    private PushService pushService;

    /* 수동 생성자 주입 강제 표준 준수 */
    public PushSenderService(PlanPushSubscriptionRepository subscriptionRepository, ObjectMapper objectMapper,
                              @Value("${push.vapid.public-key:}") String vapidPublicKey,
                              @Value("${push.vapid.private-key:}") String vapidPrivateKey,
                              @Value("${push.vapid.subject:mailto:admin@zemnnni.com}") String vapidSubject) {
        this.subscriptionRepository = subscriptionRepository;
        this.objectMapper           = objectMapper;
        this.vapidPublicKey         = vapidPublicKey;
        this.vapidPrivateKey        = vapidPrivateKey;
        this.vapidSubject           = vapidSubject;
    }

    @PostConstruct
    public void init() {
        Security.addProvider(new BouncyCastleProvider());
        if (vapidPublicKey == null || vapidPublicKey.isBlank() || vapidPrivateKey == null || vapidPrivateKey.isBlank()) {
            log.warn("[PushSenderService] VAPID 키가 설정되지 않아 웹 푸시 발송이 비활성화됩니다.");
            return;
        }
        try {
            this.pushService = new PushService(vapidPublicKey, vapidPrivateKey, vapidSubject);
            log.info("[PushSenderService] VAPID 기반 웹 푸시 서비스 초기화 완료");
        } catch (Exception e) {
            log.error("[PushSenderService] PushService 초기화 실패", e);
        }
    }

    public String getPublicKey() {
        return vapidPublicKey == null ? "" : vapidPublicKey;
    }

    /* endpoint 기준 upsert - 같은 브라우저가 재구독하면 키만 갱신 */
    @Transactional
    public void subscribe(final PushSubscribeRequest request, final String userId) {
        final PlanPushSubscription subscription = subscriptionRepository.findByEndpoint(request.getEndpoint())
                .orElseGet(() -> PlanPushSubscription.builder().id(UlidUtils.generate()).build());
        final boolean isNew = subscription.getUserId() == null;

        subscription.setUserId(userId);
        subscription.setEndpoint(request.getEndpoint());
        subscription.setP256dhKey(request.getP256dh());
        subscription.setAuthKey(request.getAuth());
        subscriptionRepository.save(subscription);
        log.info("[PushSenderService] 푸시 구독 {} - User: {}", isNew ? "등록" : "갱신", userId);
    }

    /* 디버깅용 - 이 유저 명의로 저장된 구독을 그대로 조회(중복/스테일 구독 확인용) */
    public List<Map<String, Object>> listSubscriptions(final String userId) {
        return subscriptionRepository.findAllByUserId(userId).stream()
                .map(s -> {
                    final Map<String, Object> m = new LinkedHashMap<>();
                    m.put("id", s.getId());
                    m.put("endpoint", s.getEndpoint());
                    m.put("p256dhLen", s.getP256dhKey() == null ? 0 : s.getP256dhKey().length());
                    m.put("authLen", s.getAuthKey() == null ? 0 : s.getAuthKey().length());
                    m.put("createDt", s.getCreateDt());
                    m.put("modifyDt", s.getModifyDt());
                    return m;
                })
                .collect(Collectors.toList());
    }

    @Transactional
    public void unsubscribe(final String endpoint, final String userId) {
        subscriptionRepository.findByEndpoint(endpoint)
                .filter(s -> s.getUserId().equals(userId))
                .ifPresent(subscriptionRepository::delete);
    }

    /* 그 유저의 구독 전부에 발송 - 만료(404/410) 응답을 받은 구독은 자동 삭제 */
    @Transactional
    public void sendToUser(final String userId, final String title, final String body, final String eventId) {
        if (pushService == null) {
            return;
        }
        final List<PlanPushSubscription> subscriptions = subscriptionRepository.findAllByUserId(userId);
        log.info("[PushSenderService] sendToUser 시작 - User: {}, 구독 {}건", userId, subscriptions.size());
        if (subscriptions.isEmpty()) {
            return;
        }

        final String payload = buildPayload(title, body, eventId);
        log.info("[PushSenderService] payload: {}", payload);
        for (PlanPushSubscription sub : subscriptions) {
            try {
                final Subscription subscription = new Subscription(sub.getEndpoint(),
                        new Subscription.Keys(sub.getP256dhKey(), sub.getAuthKey()));
                final Notification notification = new Notification(subscription, payload);
                final HttpResponse response = pushService.send(notification, nl.martijndwars.webpush.Encoding.AES128GCM);
                final int status = response.getStatusLine().getStatusCode();
                log.info("[PushSenderService] 발송 결과 - status: {}, endpoint: {}, p256dhLen: {}, authLen: {}, createDt: {}",
                        status, sub.getEndpoint(), sub.getP256dhKey().length(), sub.getAuthKey().length(), sub.getCreateDt());
                if (status == 404 || status == 410) {
                    subscriptionRepository.delete(sub);
                    log.info("[PushSenderService] 만료된 구독 삭제 - endpoint: {}", sub.getEndpoint());
                } else if (status >= 400) {
                    log.warn("[PushSenderService] 푸시 발송 실패 - status: {}, endpoint: {}", status, sub.getEndpoint());
                }
            } catch (Exception e) {
                log.error("[PushSenderService] 푸시 발송 중 오류 - endpoint: {}", sub.getEndpoint(), e);
            }
        }
    }

    private String buildPayload(final String title, final String body, final String eventId) {
        final Map<String, Object> data = new HashMap<>();
        data.put("title", title);
        data.put("body", body);
        data.put("url", eventId != null ? "/?eventId=" + eventId : "/");
        try {
            return objectMapper.writeValueAsString(data);
        } catch (Exception e) {
            return "{\"title\":\"" + title + "\"}";
        }
    }
}
