# syntax=docker/dockerfile:1
# myworld-yuunnmy: 블로그 주인을 위한 기능을 모은 Go 서비스. 배포 연결(k8s·게이트웨이)은 뒤 PR에서 한다. 빌드 컨텍스트는 저장소 루트다 (go-common 을 함께 쓴다).
#   docker build -f myworld-yuunnmy/Dockerfile -t myworld-yuunnmy .
#   docker buildx build --platform linux/arm64 ...   다른 아키텍처용. Go 는 교차 컴파일하고 claude CLI 는 대상 아키텍처 패키지를 받으므로 에뮬레이션이 필요 없다.
#
# 런타임 이미지에는 claude CLI 가 들어 있다. Claude API 가 한도·잔액 부족일 때 서버가 claude -p 로 같은 요청을 다시 보낸다(internal/llm).
# CLI 는 플랫폼별 네이티브 실행 파일이라 런타임에 Node 가 필요 없다. npm 레지스트리에서 버전을 고정해 받고(npm pack 이 무결성을 확인한다),
# 설치 스크립트는 돌리지 않고 실행 파일만 꺼낸다.

FROM --platform=$BUILDPLATFORM golang:1.26 AS builder
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src

COPY go-common/go.mod go-common/go.sum go-common/
COPY myworld-yuunnmy/go.mod myworld-yuunnmy/go.sum myworld-yuunnmy/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd myworld-yuunnmy && go mod download

COPY go-common go-common/
COPY myworld-yuunnmy myworld-yuunnmy/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    cd myworld-yuunnmy && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS claude
ARG TARGETARCH
# @anthropic-ai/claude-code 버전. 올릴 때는 internal/llm/cli.go 의 플래그가 그 버전의 claude --help 에 그대로 있는지 확인한다.
ARG CLAUDE_CODE_VERSION=2.1.347
WORKDIR /tmp/claude
RUN case "$TARGETARCH" in amd64) arch=x64 ;; arm64) arch=arm64 ;; *) echo "unsupported arch $TARGETARCH" >&2; exit 1 ;; esac \
    && npm pack --silent "@anthropic-ai/claude-code-linux-${arch}@${CLAUDE_CODE_VERSION}" \
    && tar -xzf anthropic-ai-claude-code-linux-${arch}-${CLAUDE_CODE_VERSION}.tgz \
    && install -D -m 0755 package/claude /out/claude

FROM debian:bookworm-slim
# ca-certificates: Claude API·네이버 HTTPS. CLI 는 glibc 실행 파일이라 distroless static 대신 slim 을 쓴다.
# libheif-examples: HEIC 사진의 썸네일을 만들 때 heif-convert 를 별도 프로세스로 부른다(internal/review/thumb/heif.go).
#   서버는 cgo 없이 빌드하고, 변환이 터져도 그 프로세스만 죽는다. 같은 패키지의 heif-enc 가 있으면 TestRealHeifConvert 가 실제 변환을 돈다.
# util-linux: heif-convert 를 prlimit --as 로 감싸 메모리를 1GiB 로 묶는다. 크기를 속인 HEIC 가 컨테이너 전체를 OOM 으로 죽이지 못하게 한다.
#   bookworm-slim 에 이미 있는 필수 패키지지만, 서버가 기대므로 적어 둔다.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates libheif-examples util-linux \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /out/server ./server
COPY --from=claude /out/claude /usr/local/bin/claude
ENV PORT=8086 \
    YUUNNMY_CLAUDE_CLI_PATH=/usr/local/bin/claude \
    DISABLE_AUTOUPDATER=1
EXPOSE 8086
# 숫자 UID여야 k8s runAsNonRoot 가 사용자를 확인할 수 있다. HOME 은 쓰지 않는다: CLI 는 호출마다 빈 임시 폴더를 HOME 으로 받는다.
USER 65532:65532
ENTRYPOINT ["/app/server"]
