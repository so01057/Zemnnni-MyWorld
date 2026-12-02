/**
 * @작성자 : jaemin.shin
 * @파일명 : StorageAutoConfiguration
 * @작성일 : 2026-07-08
 * @설명 : 전사 공통 오브젝트 스토리지 자동 설정.
 *
 * software.amazon.awssdk:s3 가 클래스패스에 있고 myworld.storage.endpoint 가 설정된 서비스에만 활성화된다.
 * 새 서비스에서 파일 업로드가 필요하면 software.amazon.awssdk:s3 의존성 추가 후
 * application.yml 에 myworld.storage.* 값만 설정하면 StorageClient 를 주입받아 사용할 수 있다.
 */
package com.zemnnni.common.storage;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnExpression;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.S3Configuration;

import java.net.URI;

/* myworld.storage.endpoint 는 ${STORAGE_ENDPOINT:} 처럼 항상 빈 문자열 기본값으로 선언돼 있어
   @ConditionalOnProperty(name=...) 는 "설정 안 됨"과 "빈 문자열"을 구분하지 못하고 항상 통과시킨다.
   실제로 값이 비어있지 않은 경우에만 활성화되도록 @ConditionalOnExpression 으로 명시적 검사한다. */
@AutoConfiguration
@ConditionalOnClass(S3Client.class)
@ConditionalOnExpression("T(org.springframework.util.StringUtils).hasText('${myworld.storage.endpoint:}')")
@EnableConfigurationProperties(StorageProperties.class)
public class StorageAutoConfiguration {

    @Bean
    @ConditionalOnMissingBean
    public S3Client s3Client(StorageProperties properties) {
        return S3Client.builder()
                .endpointOverride(URI.create(properties.getEndpoint()))
                .region(Region.of(properties.getRegion()))
                .credentialsProvider(StaticCredentialsProvider.create(
                        AwsBasicCredentials.create(properties.getAccessKey(), properties.getSecretKey())))
                /* MinIO 등 자체호스팅 S3 호환 서버는 virtual-hosted-style을 지원하지 않으므로 path-style 강제 */
                .serviceConfiguration(S3Configuration.builder()
                        .pathStyleAccessEnabled(true)
                        .build())
                .build();
    }

    @Bean
    @ConditionalOnMissingBean
    public StorageClient storageClient(S3Client s3Client, StorageProperties properties) {
        return new S3StorageClient(s3Client, properties);
    }
}
