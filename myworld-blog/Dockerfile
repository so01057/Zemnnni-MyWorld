# syntax=docker/dockerfile:1
# myworld-blog: Go 서비스. 빌드 컨텍스트는 저장소 루트다 (go-common, blog/posts 를 함께 쓴다).
#   docker build -f myworld-blog/Dockerfile -t myworld-blog .
#   docker buildx build --platform linux/arm64 ...   운영 서버(ARM)용. Go 가 교차 컴파일하므로 에뮬레이션이 필요 없다.

FROM --platform=$BUILDPLATFORM golang:1.25 AS builder
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src

COPY go-common/go.mod go-common/go.sum go-common/
COPY myworld-blog/go.mod myworld-blog/go.sum myworld-blog/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd myworld-blog && go mod download

COPY go-common go-common/
COPY myworld-blog myworld-blog/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    cd myworld-blog && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/server ./server
COPY blog/posts ./posts/
COPY blog/blog.config.json ./blog.config.json
ENV PORT=8085 POSTS_DIR=/app/posts BLOG_CONFIG=/app/blog.config.json
EXPOSE 8085
# 숫자 UID여야 k8s runAsNonRoot 가 사용자를 확인할 수 있다 (distroless nonroot = 65532)
USER 65532:65532
ENTRYPOINT ["/app/server"]
