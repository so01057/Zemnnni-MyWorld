package com.zemnnni.auth.global.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Configuration;
import org.springframework.util.StringUtils;
import org.springframework.web.servlet.config.annotation.ResourceHandlerRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;

@Configuration
public class WebMvcConfig implements WebMvcConfigurer {

    /* 오브젝트 스토리지 미설정 시 LocalDiskStorageClient가 이 경로 밑에 아이콘 파일을 쓴다
       (StorageProperties.localDir과 동일한 값) - 비어있으면(=S3 사용 중) 리소스 핸들러 자체를 등록하지 않는다 */
    @Value("${myworld.storage.local-dir:}")
    private String storageLocalDir;

    @Override
    public void addResourceHandlers(ResourceHandlerRegistry registry) {
        if (!StringUtils.hasText(storageLocalDir)) {
            return;
        }
        String location = storageLocalDir.endsWith("/") ? "file:" + storageLocalDir : "file:" + storageLocalDir + "/";
        registry.addResourceHandler("/api/v1/users/icon-files/**")
                .addResourceLocations(location)
                .setCachePeriod(3600);
    }
}
