# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-invest] SaaS/Kubernetes 대응 백엔드 Dockerfile
# ==========================================================================

FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace

COPY --chown=gradle:gradle settings.gradle build.gradle gradlew ./
COPY --chown=gradle:gradle gradle gradle/
COPY --chown=gradle:gradle myworld-common/build.gradle myworld-common/
COPY --chown=gradle:gradle myworld-invest/build.gradle myworld-invest/

RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-invest:dependencies --no-daemon

COPY --chown=gradle:gradle . .
RUN --mount=type=cache,target=/home/gradle/.gradle,uid=1000,gid=1000 \
    chmod +x gradlew && ./gradlew :myworld-invest:build -x test --no-daemon --no-build-cache

FROM eclipse-temurin:21-jre-jammy
WORKDIR /app

COPY --from=builder /workspace/myworld-invest/build/libs/myworld-invest-0.0.1-SNAPSHOT.jar app.jar

EXPOSE 8083

ENTRYPOINT ["java", "-XX:+UseSerialGC", "-XX:ActiveProcessorCount=2", "-XX:MaxRAMPercentage=70.0", "-XX:InitialRAMPercentage=40.0", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
