# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-plan] SaaS/Kubernetes 대응 백엔드 Dockerfile
# ==========================================================================

FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace

COPY --chown=gradle:gradle settings.gradle build.gradle gradlew ./
COPY --chown=gradle:gradle gradle gradle/
COPY --chown=gradle:gradle myworld-common/build.gradle myworld-common/
COPY --chown=gradle:gradle myworld-plan/build.gradle myworld-plan/

RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-plan:dependencies --no-daemon

COPY --chown=gradle:gradle . .
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-plan:build -x test --no-daemon --no-build-cache

FROM eclipse-temurin:21-jre-jammy
WORKDIR /app

COPY --from=builder /workspace/myworld-plan/build/libs/myworld-plan-0.0.1-SNAPSHOT.jar app.jar

EXPOSE 8084

ENTRYPOINT ["java", "-XX:+UseSerialGC", "-XX:ActiveProcessorCount=2", "-XX:MaxRAMPercentage=70.0", "-XX:InitialRAMPercentage=40.0", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
