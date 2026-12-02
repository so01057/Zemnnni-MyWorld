/**
 * @작성자 : jaemin.shin
 * @파일명 : StorageProperties
 * @작성일 : 2026-07-08
 * @설명 : 전사 공통 오브젝트 스토리지 접속 설정
 */
package com.zemnnni.common.storage;

import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * application.yml 에서 myworld.storage.* 로 설정한다.
 *
 * 예시:
 *   myworld:
 *     storage:
 *       endpoint: http://localhost:9000
 *       region: us-east-1
 *       access-key: xxx
 *       secret-key: xxx
 *       bucket: myworld-icons
 *       public-base-url: https://storage.zemnnni.com/myworld-icons
 */
@ConfigurationProperties(prefix = "myworld.storage")
public class StorageProperties {

    /* S3 호환 엔드포인트 (MinIO/R2/S3 등) */
    private String endpoint;

    /* 리전 - MinIO 등 자체호스팅은 임의값이어도 무방 */
    private String region = "us-east-1";

    private String accessKey;

    private String secretKey;

    private String bucket;

    /* 업로드된 객체를 브라우저가 직접 접근할 공개 base URL */
    private String publicBaseUrl;

    /* S3 호환 스토리지가 설정 안 됐을 때 폴백으로 쓰는 로컬 디스크(PVC) 경로.
       값이 있으면(endpoint 미설정 전제) LocalDiskStorageClient가 활성화된다 */
    private String localDir;

    public String getEndpoint() { return endpoint; }
    public void setEndpoint(String endpoint) { this.endpoint = endpoint; }

    public String getRegion() { return region; }
    public void setRegion(String region) { this.region = region; }

    public String getAccessKey() { return accessKey; }
    public void setAccessKey(String accessKey) { this.accessKey = accessKey; }

    public String getSecretKey() { return secretKey; }
    public void setSecretKey(String secretKey) { this.secretKey = secretKey; }

    public String getBucket() { return bucket; }
    public void setBucket(String bucket) { this.bucket = bucket; }

    public String getPublicBaseUrl() { return publicBaseUrl; }
    public void setPublicBaseUrl(String publicBaseUrl) { this.publicBaseUrl = publicBaseUrl; }

    public String getLocalDir() { return localDir; }
    public void setLocalDir(String localDir) { this.localDir = localDir; }
}
