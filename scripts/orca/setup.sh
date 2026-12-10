#!/usr/bin/env bash
# Orca 가 새 워크트리를 만든 뒤 실행한다 (orca.yaml scripts.setup).
# 에이전트가 바로 npm run verify 를 돌릴 수 있는 상태를 만든다. 몇 번을 돌려도 같은 결과다.
set -euo pipefail
cd "${ORCA_WORKTREE_PATH:-$(pwd)}"

step() { printf '\n▶ %s\n' "$1"; }
warn() { printf '  WARN: %s\n' "$1" >&2; }

step "npm ci (npm 캐시 우선, prepare 가 .githooks 를 연결한다)"
npm ci --prefer-offline --no-audit --no-fund --loglevel=error

step "Gradle 컴파일 워밍업 (빌드 캐시는 ~/.gradle 에서 워크트리끼리 공유)"
./gradlew --no-daemon -q compileJava || warn "Java 컴파일 실패. 에이전트가 이어서 고친다."

step "Go 모듈 내려받기"
for d in "$HOME/AppData/Local/Programs/go/bin" "/c/Program Files/Go/bin" "/usr/local/go/bin"; do
  command -v go >/dev/null 2>&1 && break
  if [ -d "$d" ]; then PATH="$d:$PATH"; fi
done
if command -v go >/dev/null 2>&1; then
  for m in $(sed -n 's#^[[:space:]]*\./\([A-Za-z0-9_-]*\)[[:space:]]*$#\1#p' go.work); do
    (cd "$m" && go mod download) || warn "$m go mod download 실패"
  done
else
  warn "go 가 없어 건너뛴다. verify:go 는 실패한다."
fi

step "로컬 스택"
echo "  포트가 고정이라 스택은 한 번에 한 체크아웃만 띄울 수 있다. 지금 주인:"
bash scripts/dev-stack.sh status | sed -n '1p'
echo "✓ 워크트리 준비됨: ${ORCA_WORKSPACE_NAME:-$(basename "$PWD")}"
