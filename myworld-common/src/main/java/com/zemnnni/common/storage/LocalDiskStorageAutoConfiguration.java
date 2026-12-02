/**
 * @작성자 : jaemin.shin
 * @파일명 : LocalDiskStorageAutoConfiguration
 * @작성일 : 2026-07-29
 * @설명 : S3 호환 오브젝트 스토리지가 설정 안 됐을 때(myworld.storage.endpoint 공백) 로컬 디스크로
 *         폴백하는 자동 설정. myworld.storage.local-dir 가 설정된 서비스에만 활성화된다.
 *
 * StorageAutoConfiguration과 별도 클래스로 분리한 이유: 그쪽은 클래스 레벨에
 * endpoint hasText 조건이 걸려 있어 endpoint가 비어있으면(로컬 디스크를 써야 하는 바로 그
 * 상황) StorageProperties 빈 등록을 포함한 클래스 전체가 통째로 스킵된다 - 같은 클래스 안에
 * 로컬 디스크 폴백 빈을 두면 정작 필요할 때 절대 평가되지 않는다.
 */
package com.zemnnni.common.storage;

import org.springframework.boot.autoconfigure.AutoConfigureAfter;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnExpression;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;

@AutoConfiguration
@AutoConfigureAfter(StorageAutoConfiguration.class)
@ConditionalOnExpression("T(org.springframework.util.StringUtils).hasText('${myworld.storage.local-dir:}')")
@EnableConfigurationProperties(StorageProperties.class)
public class LocalDiskStorageAutoConfiguration {

    /* S3가 이미 설정되어 StorageAutoConfiguration이 StorageClient 빈을 만들었으면 그쪽을 그대로 쓰고,
       없을 때만(오브젝트 스토리지 미설정) 로컬 디스크로 폴백한다 */
    @Bean
    @ConditionalOnMissingBean(StorageClient.class)
    public StorageClient localDiskStorageClient(StorageProperties properties) {
        return new LocalDiskStorageClient(properties.getLocalDir(), properties.getPublicBaseUrl());
    }
}
