#!/usr/bin/env bash
# 작업을 끝냈다고 말하기 전에 돌리는 단일 검증 명령.
#
#   bash scripts/verify.sh          lint + java + go + web + python 전부
#   bash scripts/verify.sh lint     컨벤션 검사 + 로컬 운영 DB 가드 자체 검사 (몇 초)
#   bash scripts/verify.sh java     Gradle 컴파일 + 테스트
#   bash scripts/verify.sh go       go.work 모듈 gofmt + vet + test
#   bash scripts/verify.sh web      vite 앱 빌드 (결과물은 임시 폴더로, 커밋된 dist/ 는 건드리지 않음) + apps/*/src 의 *.test.js
#   bash scripts/verify.sh python   오토 포스팅 앱 pytest (임시 venv, Python 3 이 없으면 건너뜀)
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

# 블로그 주인 PC에서 도는 오토 포스팅 앱(apps/myworld-yuunnmy-autopost)의 pytest.
# 임시 폴더에 venv 를 만들어 requirements-dev.txt 를 깔고 돌린 뒤 지운다. 저장소에는 아무것도 남기지 않는다.
# Python 3 이 없으면 한 줄 안내만 찍고 건너뛴다. 설치된 Chrome 이 없으면 브라우저 테스트는 pytest 가 skip 한다.
# CI 의 verify job 은 앱 폴더를 바꾼 PR 에서만 도는 autopost job 에 맡기고 MYWORLD_VERIFY_SKIP_PYTHON=1 로 건너뛴다.
run_python() {
  local app=apps/myworld-yuunnmy-autopost
  step "python: 오토 포스팅 pytest ($app)"
  if [ "${MYWORLD_VERIFY_SKIP_PYTHON:-}" = 1 ]; then
    echo "- python 건너뜀: MYWORLD_VERIFY_SKIP_PYTHON=1"
    return 0
  fi
  # Windows 의 python3 은 Store 로 보내는 빈 껍데기일 수 있어 실제로 실행해 본다.
  local py=() c
  for c in python3 python "py -3"; do
    # shellcheck disable=SC2086
    if command -v ${c%% *} >/dev/null 2>&1 && $c -c 'import sys, venv; sys.exit(sys.version_info < (3, 10))' >/dev/null 2>&1; then
      read -r -a py <<<"$c"
      break
    fi
  done
  if [ ${#py[@]} -eq 0 ]; then
    echo "- python 건너뜀: Python 3.10 이상이 PATH 에 없음 (python3, python, py -3)"
    return 0
  fi
  local tmp
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"; trap - RETURN' RETURN
  printf '  venv (%s) ... ' "$("${py[@]}" --version 2>&1)"
  if ! "${py[@]}" -m venv "$tmp/venv" >"$tmp/venv.log" 2>&1; then echo FAIL; cat "$tmp/venv.log" >&2; return 1; fi
  local vpy="$tmp/venv/bin/python"
  [ -x "$vpy" ] || vpy="$tmp/venv/Scripts/python.exe"
  if ! PIP_DISABLE_PIP_VERSION_CHECK=1 "$vpy" -m pip install -q -r "$app/requirements-dev.txt" >"$tmp/pip.log" 2>&1; then
    echo FAIL; cat "$tmp/pip.log" >&2; return 1
  fi
  echo ok
  # 캐시·바이트코드는 임시 폴더로 보낸다. Playwright 는 브라우저를 내려받지 않고 설치된 Chrome 만 쓴다.
  if ! (cd "$app" && PYTHONDONTWRITEBYTECODE=1 PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 \
        "$vpy" -m pytest -p no:cacheprovider -rs >"$tmp/pytest.log" 2>&1); then
    cat "$tmp/pytest.log" >&2
    return 1
  fi
  printf '  pytest ... %s\n' "$(grep -E '(passed|skipped|failed)' "$tmp/pytest.log" | tail -n 1)"
  grep '^SKIPPED' "$tmp/pytest.log" | sed 's/^/    /' || true
  echo "✓ python 통과"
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
    go test -count=1 -run Integration ./internal/app/) || return 1
  step "e2e: myworld-portfolio 통합 테스트 (로컬 Postgres)"
  (cd myworld-portfolio && PORTFOLIO_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-plan 통합 테스트 (로컬 Postgres)"
  (cd myworld-plan && PLAN_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: myworld-invest 통합 테스트 (로컬 Postgres)"
  (cd myworld-invest && INVEST_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable"     go test -count=1 -run TestIntegration ./internal/app/) || return 1
  # notify 와 notifyevent 는 Redis 도 쓴다. 떠 있는 스택과 섞이지 않게 테스트가 DB 14번·15번을 고른다.
  step "e2e: myworld-notify 통합 테스트 (로컬 Postgres, Redis)"
  (cd myworld-notify && NOTIFY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    NOTIFY_IT_REDIS_ADDR="127.0.0.1:${MYWORLD_REDIS_PORT:-56379}" \
    go test -count=1 -run TestIntegration ./internal/app/) || return 1
  step "e2e: go-common/notifyevent 통합 테스트 (로컬 Postgres, Redis)"
  (cd go-common && NOTIFYEVENT_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
    NOTIFYEVENT_IT_REDIS_ADDR="127.0.0.1:${MYWORLD_REDIS_PORT:-56379}" \
    go test -count=1 -run Integration ./notifyevent/) || return 1
  step "e2e: 게이트웨이 스모크 (scripts/e2e-smoke.mjs)"
  node scripts/e2e-smoke.mjs || return 1
  step "e2e: 운영 도메인 차단 자체 검사 (scripts/e2e-prod-guard.mjs)"
  node scripts/e2e-prod-guard.mjs --self-test || return 1
  step "e2e: 화면 e2e 자체 검사 (바뀐 앱 고르기, 장면 묶음)"
  node scripts/e2e-screens.mjs --self-test || return 1
  # 화면은 main과 갈라진 뒤 바뀐 앱만 돈다. 공통 UI·루트 npm 파일·실행기가 바뀌면 전체, 화면이 안 바뀌면 건너뛴다.
  # 강제 전체: E2E_SCREENS_ALL=1. CI의 main push 는 스크립트가 GITHUB_EVENT_NAME 을 보고 전체를 돈다.
  step "e2e: 웹앱 화면, 데스크톱·모바일 × 라이트·다크 (scripts/e2e-screens.mjs --changed)"
  node scripts/e2e-screens.mjs --changed || return 1
  echo "✓ e2e 통과. 증거: .dev/evidence/"
}

case "$TARGET" in
  lint) run_lint ;;
  java) run_java ;;
  go) run_go ;;
  web) run_web ;;
  python) run_python ;;
  e2e) run_e2e ;;
  all) run_lint && run_java && run_go && run_web && run_python ;;
  full) run_lint && run_java && run_go && run_web && run_python && run_e2e ;;
  *) echo "사용법: bash scripts/verify.sh [lint|java|go|web|python|all|e2e|full]" >&2; exit 2 ;;
esac
