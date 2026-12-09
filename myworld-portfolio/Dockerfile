# syntax=docker/dockerfile:1
# myworld-portfolio: Go 서비스. 빌드 컨텍스트는 저장소 루트다 (go-common 을 함께 쓴다).
#   docker build -f myworld-portfolio/Dockerfile -t myworld-portfolio .
#   docker buildx build --platform linux/arm64 ...   다른 아키텍처용. Go 가 교차 컴파일하므로 에뮬레이션이 필요 없다.

FROM --platform=$BUILDPLATFORM golang:1.26 AS builder
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src

COPY go-common/go.mod go-common/go.sum go-common/
COPY myworld-portfolio/go.mod myworld-portfolio/go.sum myworld-portfolio/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd myworld-portfolio && go mod download

COPY go-common go-common/
COPY myworld-portfolio myworld-portfolio/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    cd myworld-portfolio && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/server ./server
ENV PORT=8082
EXPOSE 8082
# 숫자 UID여야 k8s runAsNonRoot 가 사용자를 확인할 수 있다 (distroless nonroot = 65532)
USER 65532:65532
ENTRYPOINT ["/app/server"]
