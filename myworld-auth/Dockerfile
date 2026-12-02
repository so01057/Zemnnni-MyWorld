# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-auth] SaaS/Kubernetes 대응 백엔드 초경량 Dockerfile 명세
# ==========================================================================

FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace

# build 파일만 먼저 복사 → build.gradle 변경 없으면 의존성 레이어 재사용
COPY --chown=gradle:gradle settings.gradle build.gradle gradlew ./
COPY --chown=gradle:gradle gradle gradle/
COPY --chown=gradle:gradle myworld-common/build.gradle myworld-common/
COPY --chown=gradle:gradle myworld-auth/build.gradle myworld-auth/

# 의존성 미리 다운로드 (Gradle 캐시 유지 + Docker 레이어 캐시 동시 활용)
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-auth:dependencies --no-daemon

# 소스 전체 복사 후 빌드
COPY --chown=gradle:gradle . .
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-auth:clean :myworld-auth:build -x test --no-daemon --no-build-cache

# 2. 실행용 초경량 JRE 런타임 스테이지 선언
FROM eclipse-temurin:21-jre-alpine
WORKDIR /app

# 빌더 스테이지에서 컴파일 완성된 최종 프로덕션 fat JAR만 쏙 복사
COPY --from=builder /workspace/myworld-auth/build/libs/myworld-auth-0.0.1-SNAPSHOT.jar app.jar

# SaaS 컨테이너 가동 기본 포트 노출
EXPOSE 8081

# 가비지 컬렉터 최적화 및 힙덤프 셋업이 포함된 기본 가동 실행 스크립트 바인딩
ENTRYPOINT ["java", "-XX:+UseSerialGC", "-XX:ActiveProcessorCount=1", "-XX:MaxRAMPercentage=75.0", "-XX:InitialRAMPercentage=50.0", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
