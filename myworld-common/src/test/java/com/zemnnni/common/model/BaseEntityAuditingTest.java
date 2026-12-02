package com.zemnnni.common.model;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.data.auditing.AuditingHandler;
import org.springframework.data.mapping.context.PersistentEntities;

import java.time.Clock;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.util.Optional;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : BaseEntityAuditingTest
 * @작성일 : 2026-10-24
 * @설명 : BaseEntity의 감사 어노테이션이 Spring Data 감사 처리기와 맞물려 생성 시 4개 컬럼, 수정 시 수정자·수정일시만
 *        바뀌는지, 시각이 Clock 기준인지 검증 (A-4 TC-003). DB 없이 AuditingEntityListener가 쓰는 처리기를 직접 호출한다.
 */
class BaseEntityAuditingTest {

    private static final ZoneId SEOUL = ZoneId.of("Asia/Seoul");

    static class SampleEntity extends BaseEntity {
        @Override
        public String getId() {
            return "sample";
        }
    }

    private final AtomicReference<String> auditor = new AtomicReference<>();
    private final AtomicReference<Clock> clock = new AtomicReference<>();

    private AuditingHandler handler() {
        AuditingHandler handler = new AuditingHandler(PersistentEntities.of());
        handler.setAuditorAware(() -> Optional.of(auditor.get()));
        handler.setDateTimeProvider(() -> Optional.of(LocalDateTime.now(clock.get())));
        return handler;
    }

    @Test
    @DisplayName("생성 시 등록자·등록일시와 수정자·수정일시가 같은 값으로 채워진다")
    void createFillsAllColumns() {
        /* given */
        auditor.set("01hqp15creator000000000000");
        clock.set(Clock.fixed(Instant.parse("2026-10-24T01:00:00Z"), SEOUL));
        SampleEntity entity = new SampleEntity();

        /* when */
        handler().markCreated(entity);

        /* then */
        LocalDateTime expected = LocalDateTime.of(2026, 10, 24, 10, 0);
        assertThat(entity.getCreator()).isEqualTo("01hqp15creator000000000000");
        assertThat(entity.getCreateDt()).isEqualTo(expected);
        assertThat(entity.getModifier()).isEqualTo("01hqp15creator000000000000");
        assertThat(entity.getModifyDt()).isEqualTo(expected);
    }

    @Test
    @DisplayName("수정 시 수정자·수정일시만 바뀌고 등록자·등록일시는 유지된다")
    void modifyKeepsCreationColumns() {
        /* given */
        AuditingHandler handler = handler();
        auditor.set("01hqp15creator000000000000");
        clock.set(Clock.fixed(Instant.parse("2026-10-24T01:00:00Z"), SEOUL));
        SampleEntity entity = new SampleEntity();
        handler.markCreated(entity);

        /* when */
        auditor.set("01hqp15editor0000000000000");
        clock.set(Clock.fixed(Instant.parse("2026-10-25T02:30:00Z"), SEOUL));
        handler.markModified(entity);

        /* then */
        assertThat(entity.getCreator()).isEqualTo("01hqp15creator000000000000");
        assertThat(entity.getCreateDt()).isEqualTo(LocalDateTime.of(2026, 10, 24, 10, 0));
        assertThat(entity.getModifier()).isEqualTo("01hqp15editor0000000000000");
        assertThat(entity.getModifyDt()).isEqualTo(LocalDateTime.of(2026, 10, 25, 11, 30));
    }

    @Test
    @DisplayName("만든 직후에는 새 엔티티(persist 대상)이고, 읽혔거나 저장된 뒤에는 기존 엔티티(merge 대상)다")
    void newUntilLoadedOrPersisted() {
        SampleEntity entity = new SampleEntity();
        assertThat(entity.isNew()).isTrue();

        entity.markPersisted();

        assertThat(entity.isNew()).isFalse();
    }
}
