/**
 * @작성자 : jaemin.shin
 * @파일명 : S3StorageClient
 * @작성일 : 2026-07-08
 * @설명 : S3 호환(MinIO/R2/S3) 오브젝트 스토리지 구현체. 커스텀 endpoint + path-style access로
 *         자체호스팅 MinIO에도, 향후 R2/S3로 옮겨도 코드 변경 없이 붙는다.
 */
package com.zemnnni.common.storage;

import lombok.extern.slf4j.Slf4j;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;
import software.amazon.awssdk.services.s3.model.NoSuchKeyException;
import software.amazon.awssdk.services.s3.model.PutObjectRequest;

@Slf4j
public class S3StorageClient implements StorageClient {

    private final S3Client s3Client;
    private final StorageProperties properties;

    public S3StorageClient(S3Client s3Client, StorageProperties properties) {
        this.s3Client = s3Client;
        this.properties = properties;
    }

    @Override
    public String upload(String key, byte[] content, String contentType) {
        s3Client.putObject(
                PutObjectRequest.builder()
                        .bucket(properties.getBucket())
                        .key(key)
                        .contentType(contentType)
                        .build(),
                RequestBody.fromBytes(content));
        return getPublicUrl(key);
    }

    @Override
    public void delete(String key) {
        try {
            s3Client.deleteObject(DeleteObjectRequest.builder()
                    .bucket(properties.getBucket())
                    .key(key)
                    .build());
        } catch (NoSuchKeyException e) {
            log.debug("[S3StorageClient] 이미 삭제된 객체 - key: {}", key);
        }
    }

    @Override
    public String getPublicUrl(String key) {
        return properties.getPublicBaseUrl() + "/" + key;
    }
}
