#!/usr/bin/env bash
# 작업을 끝냈다고 말하기 전에 돌리는 단일 검증 명령.
#
#   bash scripts/verify.sh          lint + java + go + web 전부
#   bash scripts/verify.sh lint     컨벤션 검사 + 로컬 운영 DB 가드 자체 검사 (1초 이내)
#   bash scripts/verify.sh java     Gradle 컴파일 + 테스트
#   bash scripts/verify.sh go       go.work 모듈 gofmt + vet + test
#   bash scripts/verify.sh web      vite 앱 빌드 (결과물은 임시 폴더로, 커밋된 dist/ 는 건드리지 않음) + apps/*/src 의 *.test.js
#   bash scripts/verify.sh e2e      로컬 스택 + 게이트웨이 스모크 + 화면 스크린샷 (몇 분)
#   bash scripts/verify.sh full     all + e2e (무인 실행의 완료 조건)
#
# 통과 못 한 단계가 있으면 0 이 아닌 코드로 끝난다.
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-all}"

# 테스트 코드가 운영 코드 변경을 따라가지 못해 현재 컴파일되지 않는 모듈.
# 테스트를 고치면 이 목록에서 지운다. 목록이 비면 모든 모듈 테스트가 verify 에 포함된다.
BROKEN_TEST_MODULES=()

step() { printf '\n▶ %s\n' "$1"; }

run_lint() {
  step "lint: 컨벤션 검사 (scripts/lint-conventions.mjs)"
  node scripts/lint-conventions.mjs || return 1
  step "lint: 로컬 운영 DB 가드 자체 검사 (scripts/k8s-local-guard.mjs --self-test, 네트워크·Docker 안 씀)"
  node scripts/k8s-local-guard.mjs --self-test || return 1
}

run_java() {
  step "java: compileJava + test (제외: ${BROKEN_TEST_MODULES[*]:-없음})"
  local excludes=()
  for m in "${BROKEN_TEST_MODULES[@]}"; do excludes+=(-x ":$m:test"); done
  ./gradlew --no-daemon -q compileJava test "${excludes[@]}" || return 1
  echo "✓ java 통과"
}

# go.work 에 등록된 Go 모듈마다 gofmt, vet, test. DB 가 필요한 통합 테스트는 e2e 에서 돈다.
run_go() {
  step "go: gofmt + vet + test (go.work)"
  # Go 설치 전에 뜬 프로그램은 낡은 PATH 를 물려준다. 기본 설치 경로에 있으면 그것을 쓴다.
  local d
  for d in "$HOME/AppData/Local/Programs/go/bin" "/c/Program Files/Go/bin" "/usr/local/go/bin"; do
    command -v go >/dev/null 2>&1 && break
    if [ -d "$d" ]; then PATH="$d:$PATH"; fi
  done
  if ! command -v go >/dev/null 2>&1; then
    echo "go 가 없습니다. https://go.dev/dl 에서 설치하세요." >&2
    return 1
  fi
  local mods m unformatted
  mods=$(sed -n 's#^[[:space:]]*\./\([A-Za-z0-9_-]*\)[[:space:]]*$#\1#p' go.work)
  unformatted=$(gofmt -l $mods)
  if [ -n "$unformatted" ]; then
    echo "gofmt 가 필요한 파일:" >&2
    echo "$unformatted" >&2
    return 1
  fi
  for m in $mods; do
    printf '  %s ... ' "$m"
    (cd "$m" && go vet ./... && go test ./... >/dev/null) || return 1
    echo ok
  done
  echo "✓ go 통과"
}

run_web() {
  step "web: vite 앱 빌드"
  if [ ! -d node_modules ]; then
    echo "node_modules 가 없습니다. 루트에서 npm ci 를 먼저 실행하세요." >&2
    return 1
  fi
  local out
  out="$(mktemp -d)"
  trap 'rm -rf "$out"' RETURN
  for pkg in apps/*/package.json; do
    local dir="${pkg%/package.json}"
    grep -q '"vite"' "$pkg" || continue
    local name="${dir#apps/}"
    printf '  %s ... ' "$name"
    if (cd "$dir" && npx --no-install vite build --outDir "$out/$name" --emptyOutDir --logLevel error >"$out/$name.log" 2>&1); then
      echo ok
    else
      echo FAIL
      cat "$out/$name.log" >&2
      return 1
    fi
  done
  # 화면 없이 돌 수 있는 순수 모듈의 테스트(apps/*/src/**/*.test.js, node:test)
  local tests
  tests="$(find apps/*/src -name '*.test.js' -not -path '*/node_modules/*' 2>/dev/null | sort)"
  if [ -n "$tests" ]; then
    printf '  node --test (%s개) ... ' "$(echo "$tests" | wc -l | tr -d ' ')"
    # shellcheck disable=SC2086
    if node --test $tests >"$out/node-test.log" 2>&1; then echo ok; else echo FAIL; cat "$out/node-test.log" >&2; return 1; fi
  fi
  echo "✓ web 통과"
}

# 로컬 스택(Postgres, Redis, 백엔드 서비스)을 띄우고 게이트웨이를 거친 실제 흐름과 화면을 확인한다.
# 몇 분 걸리므로 all 에는 넣지 않는다. 무인 실행의 완료 조건은 all 과 e2e 둘 다 통과다.
run_e2e() {
  step "e2e: 로컬 스택 기동 (scripts/dev-stack.sh)"
  bash scripts/dev-stack.sh up || return 1
  step "e2e: myworld-blog 통합 테스트 (로컬 Postgres)"
  (cd myworld-blog && BLOG_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-yuunnmy 통합 테스트 (로컬 Postgres)"
  (cd myworld-yuunnmy && YUUNNMY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-portfolio 통합 테스트 (로컬 Postgres)"
  (cd myworld-portfolio && PORTFOLIO_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-plan 통합 테스트 (로컬 Postgres)"
  (cd myworld-plan && PLAN_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-invest 통합 테스트 (로컬 Postgres)"
  (cd myworld-invest && INVEST_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable"     go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: 게이트웨이 스모크 (scripts/e2e-smoke.mjs)"
  node scripts/e2e-smoke.mjs || return 1
  step "e2e: 운영 도메인 차단 자체 검사 (scripts/e2e-prod-guard.mjs)"
  node scripts/e2e-prod-guard.mjs --self-test || return 1
  step "e2e: 웹앱 화면, 데스크톱·모바일 × 라이트·다크 (scripts/e2e-screens.mjs --all)"
  node scripts/e2e-screens.mjs --all || return 1
  echo "✓ e2e 통과. 증거: .dev/evidence/"
}

case "$TARGET" in
  lint) run_lint ;;
  java) run_java ;;
  go) run_go ;;
  web) run_web ;;
  e2e) run_e2e ;;
  all) run_lint && run_java && run_go && run_web ;;
  full) run_lint && run_java && run_go && run_web && run_e2e ;;
  *) echo "사용법: bash scripts/verify.sh [lint|java|go|web|all|e2e|full]" >&2; exit 2 ;;
esac
