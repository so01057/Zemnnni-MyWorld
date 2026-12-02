# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-portfolio] SaaS/Kubernetes 대응 백엔드 Dockerfile
# ==========================================================================

FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace

COPY --chown=gradle:gradle settings.gradle build.gradle gradlew ./
COPY --chown=gradle:gradle gradle gradle/
COPY --chown=gradle:gradle myworld-common/build.gradle myworld-common/
COPY --chown=gradle:gradle myworld-portfolio/build.gradle myworld-portfolio/

RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-portfolio:dependencies --no-daemon

COPY --chown=gradle:gradle . .
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-portfolio:build -x test --no-daemon

# Ubuntu jammy: eclipse-temurin Alpine 대신 사용 (glibc 기반 의존성 호환)
FROM eclipse-temurin:21-jre-jammy
WORKDIR /app

COPY --from=builder /workspace/myworld-portfolio/build/libs/myworld-portfolio-0.0.1-SNAPSHOT.jar app.jar

# CHROME_WS_URL 이 설정된 경우 connectOverCDP로 원격 Chrome에 연결 — 로컬 브라우저 불필요
# PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 : 브라우저 다운로드/설치 시도 차단 (타임아웃 방지)
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

EXPOSE 8082

ENTRYPOINT ["java", "-XX:+UseSerialGC", "-XX:ActiveProcessorCount=2", "-XX:MaxRAMPercentage=70.0", "-XX:InitialRAMPercentage=40.0", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
