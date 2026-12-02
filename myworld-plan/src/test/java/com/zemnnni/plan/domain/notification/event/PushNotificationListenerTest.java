package com.zemnnni.plan.domain.notification.event;

import com.zemnnni.plan.domain.push.service.PushSenderService;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.context.annotation.AnnotationConfigApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.annotation.EnableTransactionManagement;
import org.springframework.transaction.support.AbstractPlatformTransactionManager;
import org.springframework.transaction.support.DefaultTransactionStatus;
import org.springframework.transaction.support.TransactionTemplate;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.reset;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : PushNotificationListenerTest
 * @작성일 : 2026-10-24
 * @설명 : 푸시가 알림을 저장한 트랜잭션이 커밋된 뒤에만 나가고, 롤백되면 나가지 않으며, 발송 실패가 요청을 깨지 않는지 검증 (B-5)
 */
class PushNotificationListenerTest {

    /* DB 없이 트랜잭션 동기화만 동작시키는 가짜 트랜잭션 매니저 */
    static class NoOpTransactionManager extends AbstractPlatformTransactionManager {
        @Override
        protected Object doGetTransaction() {
            return new Object();
        }

        @Override
        protected void doBegin(final Object transaction, final TransactionDefinition definition) {
        }

        @Override
        protected void doCommit(final DefaultTransactionStatus status) {
        }

        @Override
        protected void doRollback(final DefaultTransactionStatus status) {
        }
    }

    @Configuration
    @EnableTransactionManagement
    static class Config {
        static final PushSenderService PUSH = mock(PushSenderService.class);

        @Bean
        PlatformTransactionManager transactionManager() {
            return new NoOpTransactionManager();
        }

        @Bean
        PushNotificationListener pushNotificationListener() {
            return new PushNotificationListener(PUSH);
        }
    }

    private AnnotationConfigApplicationContext context;
    private PushSenderService push;
    private TransactionTemplate tx;

    @BeforeEach
    void setUp() {
        reset(Config.PUSH);
        context = new AnnotationConfigApplicationContext(Config.class);
        push = Config.PUSH;
        tx = new TransactionTemplate(context.getBean(PlatformTransactionManager.class));
    }

    @AfterEach
    void tearDown() {
        context.close();
    }

    private final PushRequestedEvent event = new PushRequestedEvent("u1", "새 일정 등록", "회의 일정이 등록되었습니다.", "e1");

    @Test
    @DisplayName("트랜잭션 안에서 발행하면 커밋 전에는 보내지 않고, 커밋 뒤에 보낸다")
    void sendsAfterCommit() {
        tx.executeWithoutResult(status -> {
            context.publishEvent(event);
            verify(push, never()).sendToUser(any(), any(), any(), any());
        });

        verify(push).sendToUser("u1", "새 일정 등록", "회의 일정이 등록되었습니다.", "e1");
    }

    @Test
    @DisplayName("트랜잭션이 롤백되면 푸시를 보내지 않는다")
    void skipsOnRollback() {
        tx.executeWithoutResult(status -> {
            context.publishEvent(event);
            status.setRollbackOnly();
        });

        verify(push, never()).sendToUser(any(), any(), any(), any());
    }

    @Test
    @DisplayName("발송이 실패해도 예외를 밖으로 던지지 않는다(이미 커밋된 요청을 실패로 돌리지 않음)")
    void swallowsSendFailure() {
        doThrow(new IllegalStateException("push down")).when(push).sendToUser(any(), any(), any(), any());

        tx.executeWithoutResult(status -> context.publishEvent(event));

        verify(push).sendToUser(any(), any(), any(), any());
    }
}
