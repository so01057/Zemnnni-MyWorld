#!/usr/bin/env bash
# 작업을 끝냈다고 말하기 전에 돌리는 단일 검증 명령.
#
#   bash scripts/verify.sh          lint + 바뀐 단위의 java · go · web · desktop · python
#   bash scripts/verify.sh lint     컨벤션 검사 + 웹앱 훅 순서 검사 + 로컬 운영 DB 가드 자체 검사 (몇 초)
#   bash scripts/verify.sh java     Gradle 컴파일 + 테스트
#   bash scripts/verify.sh go       go.work 모듈 gofmt + vet + test
#   bash scripts/verify.sh web      vite 앱 빌드 (결과물은 임시 폴더로, 커밋된 dist/ 는 건드리지 않음) + apps/*/src 의 *.test.js
#   bash scripts/verify.sh desktop  알림 Windows 앱의 npm ci(앱 폴더의 lockfile) + 시험
#   bash scripts/verify.sh python   오토 포스팅 앱 pytest (임시 venv, Python 3 이 없으면 건너뜀)
#   bash scripts/verify.sh e2e      로컬 스택 + 게이트웨이 스모크 + 화면 스크린샷 (몇 분)
#   bash scripts/verify.sh screens  e2e 가운데 로컬 스택 + 화면 스크린샷만 (CI 의 나뉜 화면 job)
#   bash scripts/verify.sh full     all + e2e (무인 실행의 완료 조건)
#
# 기본은 이 브랜치를 origin/main 에 머지하면 main 에서 바뀌는 단위만 돈다. main 끝과 "main 에 HEAD 를 머지한 결과"의 차이에
# 커밋 안 한 변경과 추적 안 된 새 파일을 더해 본다(scripts/verify-scope.mjs 가 고르고, 무엇을 왜 골랐는지 첫머리에 찍는다).
# main 과 충돌하면 전부 돈다.
# lint 는 늘 저장소 전체를 본다. 단계를 직접 불러도(verify.sh go) 같은 규칙이다.
# 전부 돌리려면 VERIFY_ALL=1. CI 의 push · schedule · workflow_dispatch 실행도 전부 돈다.
#   VERIFY_ALL=1 bash scripts/verify.sh
#
# CI(.github/workflows/verify.yml)는 full 을 두 가지 job 으로 나눠 동시에 돈다. 합치면 full 과 같다:
#   verify-units    MYWORLD_VERIFY_SKIP_SCREENS=1 bash scripts/verify.sh full   (화면 빼고 전부)
#   verify-screens  E2E_SCREENS_SHARD=i/n bash scripts/verify.sh screens        (화면만, n 개로 나눈 것 가운데 i 번째)
#
# 통과 못 한 단계가 있으면 0 이 아닌 코드로 끝난다.
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-all}"

# 테스트 코드가 운영 코드 변경을 따라가지 못해 현재 컴파일되지 않는 모듈.
# 테스트를 고치면 이 목록에서 지운다. 목록이 비면 모든 모듈 테스트가 verify 에 포함된다.
BROKEN_TEST_MODULES=()

step() { printf '\n▶ %s\n' "$1"; }
skip() { printf '\n- %s 건너뜀: %s (전부 돌리려면 VERIFY_ALL=1)\n' "$1" "$2"; }

# 검증 범위. SCOPE_JAVA · SCOPE_GO · SCOPE_WEB 은 all, 빈 값(건너뜀), 또는 공백으로 나눈 이름 목록이다.
SCOPE_ALL=1 SCOPE_JAVA=all SCOPE_GO=all SCOPE_WEB=all SCOPE_DESKTOP=1 SCOPE_PYTHON=1 SCOPE_E2E=1
load_scope() {
  local out
  out="$(node scripts/verify-scope.mjs --shell)" || { echo "검증 범위를 정하지 못했다 (scripts/verify-scope.mjs)" >&2; return 1; }
  eval "$out"
}
# in_scope "$SCOPE_GO" myworld-blog: 그 단위를 돌아야 하면 0
in_scope() {
  [ "$1" = all ] && return 0
  local n
  for n in $1; do [ "$n" = "$2" ] && return 0; done
  return 1
}

# 모든 웹앱과 공통 UI 의 훅 순서(react-hooks/rules-of-hooks, 설정은 루트 eslint.config.mjs). 바뀐 앱만이 아니라 늘 전부 본다.
# scripts/lint-hooks.mjs 가 앱마다 틀린 코드를 넣어 검사가 살아 있는지 보고, 검사가 보지 않는 화면 소스가 있으면 떨어진다.
# CI 의 라벨 재실행은 의존성을 설치하지 않고 lint 만 부른다. 같은 head 가 이 검사를 이미 통과했고 그 뒤 main 이 이 PR 의 웹 단위를
# 바꾸지 않았을 때뿐이라(scripts/verify-reuse.mjs) 그때만 건너뛴다. 그 밖에 eslint 가 없으면 실패한다.
lint_hooks() {
  step "lint: 웹앱 훅 순서 검사 (scripts/lint-hooks.mjs, apps/ 전부)"
  if [ ! -f node_modules/eslint/package.json ]; then
    if [ "${GITHUB_ACTIONS:-}" = true ] && [ "$TARGET" = lint ]; then
      echo "- 훅 순서 검사 건너뜀: 앞선 검증을 다시 쓰는 라벨 재실행이라 의존성이 없다"
      return 0
    fi
    echo "eslint 가 없습니다. 루트에서 npm ci 를 먼저 실행하세요." >&2
    return 1
  fi
  node scripts/lint-hooks.mjs || return 1
  node --test scripts/lint-hooks.test.mjs >/dev/null || node --test scripts/lint-hooks.test.mjs || return 1
}

run_lint() {
  step "lint: 컨벤션 검사 (scripts/lint-conventions.mjs)"
  node scripts/lint-conventions.mjs || return 1
  lint_hooks || return 1
  step "lint: 로컬 운영 DB 가드 자체 검사 (scripts/k8s-local-guard.mjs --self-test, 네트워크·Docker 안 씀)"
  node scripts/k8s-local-guard.mjs --self-test || return 1
  step "lint: 검증 범위 고르기, 라벨 재실행 판정, 증거 가리기 시험 (scripts/verify-scope.test.mjs, verify-reuse.test.mjs, evidence-scrub.test.mjs)"
  node --test scripts/verify-scope.test.mjs scripts/verify-reuse.test.mjs scripts/evidence-scrub.test.mjs >/dev/null || node --test scripts/verify-scope.test.mjs scripts/verify-reuse.test.mjs scripts/evidence-scrub.test.mjs || return 1
  # 로컬 스택, 배포, 검증 스크립트의 시험. 스택을 띄우지 않고 Docker, 네트워크를 쓰지 않는다
  local tests=(scripts/dev-stack.test.mjs scripts/deploy.test.mjs scripts/new-service.test.mjs scripts/check-built-css.test.mjs scripts/verify-node-tests.test.mjs)
  step "lint: 스크립트 시험 (${tests[*]})"
  node --test "${tests[@]}" >/dev/null || node --test "${tests[@]}" || return 1
  echo "✓ 통과"
}

run_java() {
  if [ -z "$SCOPE_JAVA" ]; then skip java "바뀐 Gradle 모듈이 없다"; return 0; fi
  step "java: compileJava + test ($SCOPE_JAVA, 제외: ${BROKEN_TEST_MODULES[*]:-없음})"
  local tasks=() m b broken
  if [ "$SCOPE_JAVA" = all ]; then
    tasks=(compileJava test)
    for m in "${BROKEN_TEST_MODULES[@]}"; do tasks+=(-x ":$m:test"); done
  else
    for m in $SCOPE_JAVA; do
      tasks+=(":$m:compileJava")
      broken=0
      for b in "${BROKEN_TEST_MODULES[@]}"; do [ "$b" = "$m" ] && broken=1; done
      [ "$broken" = 1 ] || tasks+=(":$m:test")
    done
  fi
  ./gradlew --no-daemon -q "${tasks[@]}" || return 1
  echo "✓ java 통과"
}

# go.work 에 등록된 Go 모듈 가운데 고른 것마다 gofmt, vet, test. DB 가 필요한 통합 테스트는 e2e 에서 돈다.
run_go() {
  if [ -z "$SCOPE_GO" ]; then skip go "바뀐 Go 모듈이 없다"; return 0; fi
  step "go: gofmt + vet + test ($([ "$SCOPE_GO" = all ] && echo 'go.work 전부' || echo "$SCOPE_GO"))"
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
  [ "$SCOPE_GO" = all ] || mods="$SCOPE_GO"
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
  if [ -z "$SCOPE_WEB" ]; then skip web "바뀐 웹앱이 없다"; return 0; fi
  step "web: vite 앱 빌드 ($([ "$SCOPE_WEB" = all ] && echo 전부 || echo "$SCOPE_WEB"))"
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
    in_scope "$SCOPE_WEB" "$name" || continue
    printf '  %s ... ' "$name"
    if (cd "$dir" && npx --no-install vite build --outDir "$out/$name" --emptyOutDir --logLevel error >"$out/$name.log" 2>&1); then
      echo ok
    else
      echo FAIL
      cat "$out/$name.log" >&2
      return 1
    fi
  done
  node scripts/check-built-css.mjs "$out" || return 1
  # 화면 없이 돌 수 있는 순수 모듈의 테스트(apps/*/src/**/*.test.js, node:test). 고른 앱의 것만, 전부일 때는 공통 UI 것까지.
  # 알림 Windows 앱의 것은 run_desktop 이 돈다
  local tests srcs=() a
  if [ "$SCOPE_WEB" = all ]; then srcs=(apps/*/src); else for a in $SCOPE_WEB; do srcs+=("apps/$a/src"); done; fi
  tests="$(find "${srcs[@]}" -name '*.test.js' -not -path '*/node_modules/*' -not -path 'apps/myworld-notify-desktop/*' 2>/dev/null | sort)"
  if [ -n "$tests" ]; then
    printf '  node --test (%s개) ... ' "$(echo "$tests" | wc -l | tr -d ' ')"
    # shellcheck disable=SC2086
    if node --test $tests >"$out/node-test.log" 2>&1; then echo ok; else echo FAIL; cat "$out/node-test.log" >&2; return 1; fi
  fi
  echo "✓ web 통과"
}

# package.json 의 의존성이 lockfile 의 버전으로 node_modules 에 있는지. npm 은 아무것도 설치하지 못하고도 0 으로 끝날 때가 있다.
INSTALLED_JS='
const { existsSync, readFileSync } = require("node:fs");
const app = process.argv[1];
const read = (p) => JSON.parse(readFileSync(`${app}/${p}`, "utf8"));
const { dependencies, devDependencies } = read("package.json");
const locked = read("package-lock.json").packages;
const names = Object.keys({ ...dependencies, ...devDependencies });
const missing = names.filter((n) => {
  const p = `node_modules/${n}`;
  return !existsSync(`${app}/${p}/package.json`) || read(`${p}/package.json`).version !== locked[p]?.version;
});
if (missing.length) { console.error(`npm ci 뒤에 없거나 버전이 다른 패키지: ${missing.join(", ")}`); process.exit(1); }
console.log(`ok (${names.length}개)`);
'

# dir 의 *.test.js 를 node --test 로 돌리고 통과한 시험을 센다. 시험 수의 하한은 시험 파일들이 선언한 수다:
# 주석을 뺀 소스에서 줄 첫머리의 test( 와 it( (.skip · .todo · .only 포함)을 센다.
# 통과하거나 건너뛴(skip, todo) 시험이 그보다 적으면 실패한다: 파일 하나가 시험 전에 끝나도(process.exit) node 는 0 으로 끝난다.
run_node_tests() {
  local dir=$1 out tests files passed skipped declared
  tests="$(cd "$dir" && find . -name '*.test.js' -not -path '*/node_modules/*' -not -path './dist/*' -not -path './build/*' | sort)"
  if [ -z "$tests" ]; then echo "$dir 에 시험 파일(*.test.js)이 없다" >&2; return 1; fi
  printf '  node --test ... '
  # shellcheck disable=SC2086
  if ! out="$(cd "$dir" && node --test --test-reporter=tap $tests 2>&1)"; then echo FAIL; echo "$out" >&2; return 1; fi
  # 시험이 하나도 없는 파일은 node 가 파일 자체를 통과한 시험 하나로 센다. 그것은 뺀다
  files="$(grep -cE '^# Subtest: .*\.test\.js$' <<<"$out" || true)"
  passed="$(sed -n 's/^# pass \([0-9][0-9]*\)$/\1/p' <<<"$out" | tail -n 1)"
  passed=$((${passed:-0} - files))
  if [ "$passed" -le 0 ]; then echo FAIL; echo "$out" >&2; echo "$dir 에서 통과한 시험이 없다" >&2; return 1; fi
  skipped="$( (grep -E '^# (skipped|todo) [0-9]+$' <<<"$out" || true) | sed 's/.* //' | paste -sd+ -)"
  skipped=$((${skipped:-0}))
  # shellcheck disable=SC2086
  declared="$(cd "$dir" && node -e '
    const { readFileSync } = require("node:fs");
    const count = (file) => {
      const code = readFileSync(file, "utf8").replace(/\/\*[\s\S]*?\*\//g, "").replace(/^\s*\/\/.*$/gm, "");
      return (code.match(/^\s*(?:test|it)(?:\.(?:skip|todo|only))?\(/gm) || []).length;
    };
    console.log(process.argv.slice(1).reduce((n, file) => n + count(file), 0));
  ' $tests)" || { echo FAIL; echo "$dir 의 시험 파일이 선언한 시험을 세지 못했다" >&2; return 1; }
  if [ $((passed + skipped)) -lt "$declared" ]; then
    echo FAIL; echo "$out" >&2
    echo "$dir 의 시험 파일이 선언한 시험은 ${declared}개인데 ${passed}개만 통과했다(건너뜀 ${skipped}개). 시험 전에 끝난 파일이 있다" >&2
    return 1
  fi
  echo "ok (시험 ${passed}개$([ "$skipped" -gt 0 ] && echo ", 건너뜀 ${skipped}개"))"
}

# 알림 Windows 앱(apps/myworld-notify-desktop). 루트 workspaces 밖이라 앱 폴더의 package-lock.json 으로 설치하고 시험을 돌린다.
# lockfile 이 package.json 과 어긋나면 npm ci 가 실패한다. 시험은 Electron 을 띄우지 않으므로 설치 스크립트는 돌리지 않는다.
# 설치 파일 빌드(npm run dist)는 태그를 올릴 때 notify-desktop-release.yml 이 Windows 에서 한다. lint 는 run_lint 가 저장소 전체로 본다.
run_desktop() {
  local app=apps/myworld-notify-desktop out
  if [ "$SCOPE_DESKTOP" != 1 ]; then skip desktop "$app 과 그 시험이 읽는 알림 화면이 바뀌지 않았다"; return 0; fi
  step "desktop: 알림 Windows 앱 npm ci + 시험 ($app)"
  printf '  npm ci ... '
  if out="$(cd "$app" && npm ci --ignore-scripts --no-audit --no-fund 2>&1)"; then echo ok; else echo FAIL; echo "$out" >&2; return 1; fi
  printf '  설치한 패키지 ... '
  if out="$(node -e "$INSTALLED_JS" "$app" 2>&1)"; then echo "$out"; else echo FAIL; echo "$out" >&2; return 1; fi
  run_node_tests "$app" || return 1
  echo "✓ desktop 통과"
}

# 블로그 주인 PC에서 도는 오토 포스팅 앱(apps/myworld-yuunnmy-autopost)의 pytest.
# 임시 폴더에 venv 를 만들어 requirements-dev.txt 를 깔고 돌린 뒤 지운다. 저장소에는 아무것도 남기지 않는다.
# Python 3 이 없으면 한 줄 안내만 찍고 건너뛴다. 설치된 Chrome 이 없으면 브라우저 테스트는 pytest 가 skip 한다.
# CI 의 verify-units job 은 앱 폴더를 바꾼 PR 에서만 도는 autopost job 에 맡기고 MYWORLD_VERIFY_SKIP_PYTHON=1 로 건너뛴다.
run_python() {
  local app=apps/myworld-yuunnmy-autopost
  if [ "$SCOPE_PYTHON" != 1 ]; then skip python "$app 이 바뀌지 않았다"; return 0; fi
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
  # CI 는 AUTOPOST_PYTEST_WORKERS 로 여러 프로세스에 나눠 돌린다(pytest-xdist). 시험마다 임시 폴더, 가짜 서버 포트, Chrome 프로필이 따로다.
  # 로컬은 한 프로세스로 돈다: Windows 에서만 도는 클립보드·화면 시험은 PC 에 하나뿐인 것을 쓴다.
  local workers=()
  if [ -n "${AUTOPOST_PYTEST_WORKERS:-}" ]; then workers=(-n "$AUTOPOST_PYTEST_WORKERS" --dist worksteal); fi
  # 캐시·바이트코드는 임시 폴더로 보낸다. Playwright 는 브라우저를 내려받지 않고 설치된 Chrome 만 쓴다.
  if ! (cd "$app" && PYTHONDONTWRITEBYTECODE=1 PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 \
        "$vpy" -m pytest -p no:cacheprovider -rs --durations=15 ${workers[@]+"${workers[@]}"} >"$tmp/pytest.log" 2>&1); then
    cat "$tmp/pytest.log" >&2
    return 1
  fi
  printf '  pytest ... %s\n' "$(grep -E '(passed|skipped|failed)' "$tmp/pytest.log" | tail -n 1)"
  grep '^SKIPPED' "$tmp/pytest.log" | sed 's/^/    /' || true
  echo '  가장 느린 시험:'
  grep -E '^[0-9.]+s (call|setup|teardown) ' "$tmp/pytest.log" | sed 's/^/    /' || true
  echo "✓ python 통과"
}

# 로컬 스택(Postgres, Redis, 백엔드 서비스)을 띄우고 게이트웨이를 거친 실제 흐름과 화면을 확인한다.
# 몇 분 걸리므로 all 에는 넣지 않는다. 무인 실행의 완료 조건은 all 과 e2e 둘 다 통과다.
# 서비스·화면·스모크 가운데 하나라도 바뀌면 스택과 스모크는 전체 서비스로 돈다(탈퇴처럼 서비스를 넘는 흐름을 본다).
# Go 통합 테스트는 바뀐 모듈 것만 돈다. 문서·k8s·오토 포스팅만 바뀌었으면 스택을 띄우지 않는다.
run_e2e() {
  if [ "$SCOPE_E2E" != 1 ]; then skip e2e "서비스·화면·스모크가 바뀌지 않았다"; return 0; fi
  step "e2e: 로컬 스택 기동 (scripts/dev-stack.sh)"
  bash scripts/dev-stack.sh up || return 1
  if in_scope "$SCOPE_GO" myworld-blog; then
    step "e2e: myworld-blog 통합 테스트 (로컬 Postgres)"
    (cd myworld-blog && BLOG_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      go test -count=1 -run TestIntegration ./internal/app/) || return 1
  fi
  if in_scope "$SCOPE_GO" myworld-yuunnmy; then
    # 탈퇴 스트림 시험은 Redis 도 쓴다(DB 13번). 주소가 없으면 조용히 건너뛰므로 -v 로 돌았는지 로그에 남긴다.
    step "e2e: myworld-yuunnmy 통합 테스트 (로컬 Postgres, Redis)"
    (cd myworld-yuunnmy && YUUNNMY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      YUUNNMY_IT_REDIS_ADDR="127.0.0.1:${MYWORLD_REDIS_PORT:-56379}" \
      go test -count=1 -v -run Integration ./internal/app/) || return 1
  fi
  if in_scope "$SCOPE_GO" myworld-portfolio; then
    step "e2e: myworld-portfolio 통합 테스트 (로컬 Postgres)"
    (cd myworld-portfolio && PORTFOLIO_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      go test -count=1 -run TestIntegration ./internal/app/) || return 1
  fi
  if in_scope "$SCOPE_GO" myworld-plan; then
    step "e2e: myworld-plan 통합 테스트 (로컬 Postgres)"
    (cd myworld-plan && PLAN_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      go test -count=1 -run TestIntegration ./internal/app/) || return 1
  fi
  if in_scope "$SCOPE_GO" myworld-invest; then
    step "e2e: myworld-invest 통합 테스트 (로컬 Postgres)"
    (cd myworld-invest && INVEST_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable"     go test -count=1 -run TestIntegration ./internal/app/) || return 1
  fi
  # notify 와 notifyevent 는 Redis 도 쓴다. 떠 있는 스택과 섞이지 않게 테스트가 DB 14번·15번을 고른다.
  if in_scope "$SCOPE_GO" myworld-notify; then
    step "e2e: myworld-notify 통합 테스트 (로컬 Postgres, Redis)"
    (cd myworld-notify && NOTIFY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      NOTIFY_IT_REDIS_ADDR="127.0.0.1:${MYWORLD_REDIS_PORT:-56379}" \
      go test -count=1 -run TestIntegration ./internal/app/) || return 1
  fi
  if in_scope "$SCOPE_GO" go-common; then
    step "e2e: go-common/notifyevent 통합 테스트 (로컬 Postgres, Redis)"
    (cd go-common && NOTIFYEVENT_IT_ADMIN_URL="postgres://postgres@127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres?sslmode=disable" \
      NOTIFYEVENT_IT_REDIS_ADDR="127.0.0.1:${MYWORLD_REDIS_PORT:-56379}" \
      go test -count=1 -run Integration ./notifyevent/) || return 1
  fi
  # auth 의 PostgreSQL 시험은 시험용 DB 를 따로 만들고 지운다(스택의 auth DB 는 건드리지 않는다). 돈 것이 로그에 남게 -q 를 주지 않는다.
  if in_scope "$SCOPE_JAVA" myworld-auth; then
    step "e2e: myworld-auth 통합 테스트 (로컬 Postgres)"
    local started=$SECONDS
    AUTH_IT_ADMIN_URL="jdbc:postgresql://127.0.0.1:${MYWORLD_PG_PORT:-55432}/postgres" \
      ./gradlew --no-daemon :myworld-auth:postgresTest || return 1
    echo "  myworld-auth 통합 테스트 $((SECONDS - started))초"
  fi
  step "e2e: 게이트웨이 스모크 (scripts/e2e-smoke.mjs)"
  node scripts/e2e-smoke.mjs || return 1
  step "e2e: 운영 도메인 차단 자체 검사 (scripts/e2e-prod-guard.mjs)"
  node scripts/e2e-prod-guard.mjs --self-test || return 1
  step "e2e: 화면 e2e 자체 검사 (바뀐 앱 고르기, 장면 묶음)"
  node scripts/e2e-screens.mjs --self-test || return 1
  if [ "${MYWORLD_VERIFY_SKIP_SCREENS:-}" = 1 ]; then
    printf '\n- 화면 건너뜀: MYWORLD_VERIFY_SKIP_SCREENS=1 (CI 는 verify-screens job 이 찍는다)\n'
  else
    shoot_screens || return 1
  fi
  echo "✓ e2e 통과. 증거: .dev/evidence/"
}

# 화면은 main 에 머지하면 바뀌는 앱만 돈다. 공통 UI·루트 npm 파일·실행기가 바뀌면 전체, 화면이 안 바뀌면 건너뛴다.
# 강제 전체: E2E_SCREENS_ALL=1. CI의 main push 는 스크립트가 GITHUB_EVENT_NAME 을 보고 전체를 돈다.
# E2E_SCREENS_SHARD=i/n 이면 고른 장면을 n 개로 나눈 것 가운데 i 번째만 찍는다.
shoot_screens() {
  local shard=()
  if [ -n "${E2E_SCREENS_SHARD:-}" ]; then shard=(--shard "$E2E_SCREENS_SHARD"); fi
  step "e2e: 웹앱 화면, 데스크톱·모바일 × 라이트·다크 (scripts/e2e-screens.mjs --changed ${shard[*]-})"
  node scripts/e2e-screens.mjs --changed ${shard[@]+"${shard[@]}"} || return 1
}

# 스택을 띄우고 화면만 찍는다. 통합 테스트와 스모크, 자체 검사는 e2e 가 돈다.
run_screens() {
  step "screens: 로컬 스택 기동 (scripts/dev-stack.sh)"
  bash scripts/dev-stack.sh up || return 1
  shoot_screens || return 1
  echo "✓ screens 통과. 증거: .dev/evidence/"
}

case "$TARGET" in
  lint|java|go|web|desktop|python|e2e|screens|all|full) ;;
  *) echo "사용법: bash scripts/verify.sh [lint|java|go|web|desktop|python|all|e2e|screens|full]" >&2; exit 2 ;;
esac
# lint 는 늘 저장소 전체라 범위를 읽지 않는다.
if [ "$TARGET" != lint ]; then load_scope; fi

case "$TARGET" in
  lint) run_lint ;;
  java) run_java ;;
  go) run_go ;;
  web) run_web ;;
  desktop) run_desktop ;;
  python) run_python ;;
  e2e) run_e2e ;;
  screens) run_screens ;;
  all) run_lint && run_java && run_go && run_web && run_desktop && run_python ;;
  full) run_lint && run_java && run_go && run_web && run_desktop && run_python && run_e2e ;;
  *) echo "사용법: bash scripts/verify.sh [lint|java|go|web|desktop|python|all|e2e|screens|full]" >&2; exit 2 ;;
esac
