# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-gateway] SaaS/Kubernetes 대응 Spring Cloud Gateway Dockerfile
# ==========================================================================

FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace

COPY --chown=gradle:gradle settings.gradle build.gradle gradlew ./
COPY --chown=gradle:gradle gradle gradle/
COPY --chown=gradle:gradle myworld-common/build.gradle myworld-common/
COPY --chown=gradle:gradle myworld-gateway/build.gradle myworld-gateway/

RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-gateway:dependencies --no-daemon

COPY --chown=gradle:gradle . .
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-gateway:build -x test --no-daemon --no-build-cache

FROM eclipse-temurin:21-jre-alpine
WORKDIR /app

COPY --from=builder /workspace/myworld-gateway/build/libs/myworld-gateway-0.0.1-SNAPSHOT.jar app.jar

EXPOSE 8080

ENTRYPOINT ["java", "-XX:+UseSerialGC", "-XX:ActiveProcessorCount=1", "-XX:MaxRAMPercentage=75.0", "-XX:InitialRAMPercentage=50.0", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
