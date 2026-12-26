package com.zemnnni.common.storage;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.slf4j.LoggerFactory;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;

/**
 * @작성자 : zemnnni
 * @파일명 : LocalDiskStorageClientTest
 * @작성일 : 2026-12-26
 * @설명 : 로컬 디스크 저장소가 파일 삭제에 실패해도 예외 없이 넘어가고, 로그에 객체 이름과 경로를 남기지 않는지 검증 (T-101)
 */
class LocalDiskStorageClientTest {

    /* 지어낸 값. 실제 사용자 ID가 아니다 */
    private static final String KEY = "icons/fake-user/invest/fake-icon/icon-192.png";

    @TempDir Path rootDir;

    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();
    private LocalDiskStorageClient client;

    @BeforeEach
    void setUp() {
        client = new LocalDiskStorageClient(rootDir.toString(), "http://storage.test.invalid/icons");
        logs.start();
        ((Logger) LoggerFactory.getLogger(LocalDiskStorageClient.class)).addAppender(logs);
    }

    @AfterEach
    void tearDown() {
        ((Logger) LoggerFactory.getLogger(LocalDiskStorageClient.class)).detachAppender(logs);
    }

    @Test
    @DisplayName("파일 삭제가 실패하면 예외 없이 넘어가고, 로그에는 예외 종류만 남는다")
    void deleteFailureLogsOnlyExceptionType() throws IOException {
        /* given: 파일 자리에 비어 있지 않은 폴더가 있어 삭제가 입출력 오류로 실패한다 */
        Path blocked = rootDir.resolve(KEY);
        Files.createDirectories(blocked);
        Files.writeString(blocked.resolve("child"), "x");

        /* when & then */
        assertThatCode(() -> client.delete(KEY)).doesNotThrowAnyException();
        assertThat(blocked).exists();
        assertThat(logs.list).hasSize(1);
        ILoggingEvent event = logs.list.get(0);
        assertThat(event.getLevel()).isEqualTo(Level.WARN);
        assertThat(event.getFormattedMessage())
                .isEqualTo("[LocalDiskStorageClient] 파일 삭제 실패 - 원인: DirectoryNotEmptyException");
        assertThat(event.getThrowableProxy()).isNull();
    }

    @Test
    @DisplayName("파일을 지우고, 이미 없는 파일은 로그 없이 지나간다")
    void deletesFileAndIgnoresMissingFile() {
        client.upload(KEY, new byte[] {1, 2, 3}, "image/png");

        client.delete(KEY);
        client.delete(KEY);

        assertThat(rootDir.resolve(KEY)).doesNotExist();
        assertThat(logs.list).isEmpty();
    }
}
