/**
 * @작성자 : jaemin.shin
 * @파일명 : LocalDiskStorageClient
 * @작성일 : 2026-07-29
 * @설명 : 오브젝트 스토리지(S3/MinIO/R2) 미설정 시 로컬 디스크(PVC)에 저장하는 폴백 구현체.
 *         단일 레플리카 서비스에서 아이콘처럼 작은 정적 파일을 저장하는 용도로만 적합하다 -
 *         레플리카가 여러 개면 파드마다 디스크가 따로 놀아 깨지므로 그 경우엔 실제 오브젝트
 *         스토리지(STORAGE_ENDPOINT 등)로 전환해야 한다.
 */
package com.zemnnni.common.storage;

import lombok.extern.slf4j.Slf4j;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;

@Slf4j
public class LocalDiskStorageClient implements StorageClient {

    private final Path rootDir;
    private final String publicBaseUrl;

    public LocalDiskStorageClient(String rootDir, String publicBaseUrl) {
        this.rootDir = Paths.get(rootDir).toAbsolutePath().normalize();
        this.publicBaseUrl = publicBaseUrl;
    }

    @Override
    public String upload(String key, byte[] content, String contentType) {
        Path target = resolveSafe(key);
        try {
            Files.createDirectories(target.getParent());
            Files.write(target, content);
        } catch (IOException e) {
            throw new IllegalStateException("로컬 디스크에 파일을 저장하는 중 오류가 발생했습니다. key: " + key, e);
        }
        return getPublicUrl(key);
    }

    @Override
    public void delete(String key) {
        try {
            Files.deleteIfExists(resolveSafe(key));
        } catch (IOException e) {
            /* 로그에는 예외 종류만 남긴다. 객체 이름과 경로가 든 메시지·스택은 적지 않는다 */
            log.warn("[LocalDiskStorageClient] 파일 삭제 실패 - 원인: {}", e.getClass().getSimpleName());
        }
    }

    @Override
    public String getPublicUrl(String key) {
        return publicBaseUrl + "/" + key;
    }

    /* key에 ../ 등이 섞여 rootDir 밖으로 벗어나는 걸 방지 - 이 클라이언트를 호출하는 쪽(UserAppIconService)이
       ULID 기반으로 key를 직접 생성하므로 사실상 발생하지 않지만, 로컬 파일시스템에 직접 쓰는 구현이라 방어적으로 검사 */
    private Path resolveSafe(String key) {
        Path target = rootDir.resolve(key).normalize();
        if (!target.startsWith(rootDir)) {
            throw new IllegalArgumentException("허용되지 않은 key입니다: " + key);
        }
        return target;
    }
}
