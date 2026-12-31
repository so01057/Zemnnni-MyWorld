#!/usr/bin/env bash
# myworld 로컬 스택: Postgres, Redis, 백엔드 서비스를 이 컴퓨터 안에서만 띄운다.
# 원격 DB나 운영 Redis에 닿지 않으므로 클라우드 세션과 무인 실행에서도 그대로 돈다.
#
#   bash scripts/dev-stack.sh up [서비스...]   기본: gateway auth portfolio invest plan blog yuunnmy notify
#   bash scripts/dev-stack.sh status
#   bash scripts/dev-stack.sh down
#   bash scripts/dev-stack.sh env <서비스>     그 서비스를 직접 띄울 때 쓸 환경 변수 출력
#
# 몇 번을 다시 돌려도 같은 상태가 된다. 이미 떠 있는 것은 건너뛴다.
# Postgres 55432, Redis 56379를 쓴다. 운영 기본 포트(5432, 6379)와 겹치지 않는다.
# DB 비밀번호는 이 스택 전용 로컬 값이다. 운영 값이 아니다.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD

STATE=${MYWORLD_DEV_DIR:-$ROOT/.dev}
PG_PORT=${MYWORLD_PG_PORT:-55432}
REDIS_PORT=${MYWORLD_REDIS_PORT:-56379}
LOCAL_DB_PASSWORD=local-dev-only
JWT_SECRET_LOCAL=myworld-local-dev-stack-jwt-secret-not-for-production-0123456789
ENCRYPTION_KEY_LOCAL=local-dev-only-encryption-key-0123456789
ALL_SERVICES=(gateway auth portfolio invest plan blog yuunnmy notify)
# 포트가 고정이라 한 컴퓨터에서 스택은 하나만 뜬다. 어느 체크아웃(워크트리)이 띄웠는지 여기 적는다.
# 다른 체크아웃이 띄운 스택을 "이미 실행 중"으로 재사용하면 엉뚱한 코드로 검증이 통과하므로 막는다.
OWNER_FILE=${MYWORLD_STACK_OWNER_FILE:-${TMPDIR:-/tmp}/myworld-dev-stack.owner}

port_of() {
  case $1 in
    gateway) echo 8080 ;; auth) echo 8081 ;; portfolio) echo 8082 ;; invest) echo 8083 ;; plan) echo 8084 ;; blog) echo 8085 ;; yuunnmy) echo 8086 ;; notify) echo 8087 ;;
    *) echo "알 수 없는 서비스: $1" >&2; return 1 ;;
  esac
}
needs_db() { [ "$1" != gateway ]; }
# Go 서비스: Gradle 대신 go build 로 만들고, 바이너리를 바로 띄운다
is_go() { [ "$1" = blog ] || [ "$1" = yuunnmy ] || [ "$1" = portfolio ] || [ "$1" = plan ] || [ "$1" = invest ] || [ "$1" = notify ]; }

log() { printf '  %s\n' "$*"; }
listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

pg_bin() {
  command -v pg_ctl >/dev/null 2>&1 && { dirname "$(command -v pg_ctl)"; return; }
  ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1 || true
}
have_docker() { command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; }

# Postgres는 root로 실행되기를 거부한다. root면 postgres 사용자로 돌린다.
as_pg() {
  if [ "$(id -u)" = 0 ]; then runuser -u postgres -- "$@"; else "$@"; fi
}

psql_admin() {
  local bin; bin=$(pg_bin)
  if [ -n "$bin" ] && [ -d "$STATE/pg" ]; then
    as_pg "$bin/psql" -h 127.0.0.1 -p "$PG_PORT" -U postgres -d postgres -v ON_ERROR_STOP=1 -qAt "$@"
  else
    docker exec -i myworld-dev-pg psql -U postgres -d postgres -v ON_ERROR_STOP=1 -qAt "$@"
  fi
}

start_postgres() {
  if listening "$PG_PORT"; then log "postgres :$PG_PORT 이미 실행 중"; return; fi
  local bin; bin=$(pg_bin)
  if [ -n "$bin" ]; then
    mkdir -p "$STATE"
    if [ ! -f "$STATE/pg/PG_VERSION" ]; then
      mkdir -p "$STATE/pg"
      [ "$(id -u)" = 0 ] && chown postgres "$STATE/pg" && chmod o+x "$STATE"
      as_pg "$bin/initdb" -D "$STATE/pg" -U postgres --auth=trust -E UTF8 --locale=C.UTF-8 >/dev/null
    fi
    as_pg "$bin/pg_ctl" -D "$STATE/pg" -l "$STATE/pg/server.log" -w \
      -o "-p $PG_PORT -k $STATE/pg -c listen_addresses=127.0.0.1" start >/dev/null
    log "postgres :$PG_PORT 시작 (로컬 바이너리)"
  elif have_docker; then
    docker run -d --rm --name myworld-dev-pg -p "127.0.0.1:$PG_PORT:5432" \
      -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 >/dev/null
    for _ in $(seq 1 30); do docker exec myworld-dev-pg pg_isready -q && break; sleep 1; done
    log "postgres :$PG_PORT 시작 (docker)"
  else
    echo "Postgres를 띄울 수 없다. postgresql 패키지나 Docker가 필요하다." >&2; return 1
  fi
}

start_redis() {
  if listening "$REDIS_PORT"; then log "redis :$REDIS_PORT 이미 실행 중"; return; fi
  mkdir -p "$STATE"
  if command -v redis-server >/dev/null 2>&1; then
    redis-server --port "$REDIS_PORT" --bind 127.0.0.1 --daemonize yes \
      --dir "$STATE" --save '' --appendonly no --logfile "$STATE/redis.log" --pidfile "$STATE/redis.pid"
    log "redis :$REDIS_PORT 시작 (로컬 바이너리)"
  elif have_docker; then
    docker run -d --rm --name myworld-dev-redis -p "127.0.0.1:$REDIS_PORT:6379" redis:7-alpine >/dev/null
    log "redis :$REDIS_PORT 시작 (docker)"
  else
    echo "Redis를 띄울 수 없다. redis-server나 Docker가 필요하다." >&2; return 1
  fi
}

ensure_db() {
  local name="myworld_$1"
  psql_admin <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$name') THEN
    CREATE ROLE $name LOGIN PASSWORD '$LOCAL_DB_PASSWORD';
  END IF;
END \$\$;
SQL
  if [ -z "$(psql_admin -c "SELECT 1 FROM pg_database WHERE datname = '$name'")" ]; then
    psql_admin -c "CREATE DATABASE $name OWNER $name" >/dev/null
    log "DB $name 생성"
  fi
}

# 주소의 호스트가 127.0.0.1·host.docker.internal·[::1]이거나 컨테이너 이름(localhost 포함)이면 로컬로 본다.
# 호스트는 `/`·`?`·`#` 가운데 먼저 나오는 것 앞까지다. 컨테이너 이름은 점이 없고 영문자로 시작하며 영문자·숫자·`-`·`_`만 있다.
# 포트는 숫자만 받는다. 비었거나(서비스가 운영 주소를 쓴다) 그 밖의 모든 주소는 로컬이 아니다
naver_api_is_local() {
  local LC_ALL=C host=${1#*://} port=
  [ "$host" = "$1" ] && return 1
  host=${host%%[/?#]*}
  case "$host" in *\\*) return 1 ;; esac
  host=${host##*@}
  case "$host" in
    \[*) port=${host#*\]}; host=${host%"$port"} ;;
    *:*) port=:${host#*:}; host=${host%%:*} ;;
  esac
  case "$port" in
    ''|:) ;;
    :*[!0-9]*) return 1 ;;
    :*) ;;
    *) return 1 ;;
  esac
  case "$host" in
    '[::1]'|127.0.0.1) return 0 ;;
    *.*) [ "$(printf '%s' "$host" | tr '[:upper:]' '[:lower:]')" = host.docker.internal ] ;;
    *[!A-Za-z0-9_-]*) return 1 ;;
    [A-Za-z]*) return 0 ;;
    *) return 1 ;;
  esac
}

service_env() {
  local svc=$1
  if is_go "$svc"; then
    echo "PORT=$(port_of "$svc")"
    echo "DB_URL=postgres://127.0.0.1:$PG_PORT/myworld_$svc?sslmode=disable"
    echo "DB_USERNAME=myworld_$svc"
    echo "DB_PASSWORD=$LOCAL_DB_PASSWORD"
    echo "REDIS_HOST=127.0.0.1"
    echo "REDIS_PORT=$REDIS_PORT"
    echo "WITHDRAWAL_CONSUME_INTERVAL_MS=1000"
    # plan 은 계정 닉네임을 auth 서비스에 직접 묻는다. 공휴일 키와 VAPID 키가 없으면 동기화와 푸시만 건너뛴다
    if [ "$svc" = plan ]; then
      echo "AUTH_SERVICE_URL=http://localhost:8081"
    fi
    # invest 는 브로커 키와 카카오 토큰을 암호화한다. 키가 없으면 기동하지 않는다(Java 때와 같다)
    if [ "$svc" = invest ]; then
      echo "INVEST_ENCRYPTION_KEY=$ENCRYPTION_KEY_LOCAL"
    fi
    # 작업 보고는 정한 계정만 저장한다. 로컬에서만 쓰는 지어낸 ID이고 scripts/e2e-smoke.mjs 의 reporter 와 같다
    if [ "$svc" = blog ]; then
      echo "REPORT_USER_IDS=01smokereporter00000000000"
    fi
    # notify 는 새 알림을 1초 안에 받는다(운영 기본은 2초). 게이트웨이가 /api/v1/notify/** 와 /notify/health 를 8087 로 넘긴다(기본값 localhost:8087)
    if [ "$svc" = notify ]; then
      echo "NOTIFY_CONSUME_INTERVAL_MS=1000"
    fi
    # yuunnmy 는 로컬에서 실제 네이버를 부르지 않는다. 셸에 블로그 아이디가 있어도 비워서 넘긴다(수집 API는 400 REVIEW001)
    if [ "$svc" = yuunnmy ]; then
      # 초안 완료·실패 알림을 로컬 Redis 스트림으로 보내 notify 까지 가게 한다(운영은 k8s/32-yuunnmy-redis.yaml 로 따로 켠다)
      echo "YUUNNMY_NOTIFY_ENABLED=Y"
      echo "YUUNNMY_NAVER_BLOG_ID="
      # 네이버 검색 API 키도 운영 주소로 가면 비운다(검색은 503). 가짜 서버(로컬 호스트·컨테이너 이름)를 가리킬 때만 셸 값을 넘긴다
      if ! naver_api_is_local "${YUUNNMY_NAVER_SEARCH_BASE_URL:-}"; then
        echo "YUUNNMY_NAVER_SEARCH_CLIENT_ID="
        echo "YUUNNMY_NAVER_SEARCH_CLIENT_SECRET="
      fi
      # 지도 키도 같다. 검색 주소와 따로 봐서 한쪽이 로컬이어도 다른 쪽 키는 살리지 않는다(주소 검색은 503)
      if ! naver_api_is_local "${YUUNNMY_NAVER_MAP_BASE_URL:-}"; then
        echo "YUUNNMY_NAVER_MAP_CLIENT_ID="
        echo "YUUNNMY_NAVER_MAP_CLIENT_SECRET="
      fi
      # 로컬에서 실제 Claude도 부르지 않는다(과금·구독 한도). 키·토큰을 비우고 api 모드로 두면 생성 요청은 503 LLM002로 거절된다.
      # 가짜 서버는 셸의 YUUNNMY_ANTHROPIC_BASE_URL로 가리킨다. 실제 Claude가 꼭 필요하면 MYWORLD_ALLOW_REAL_LLM=1로 셸 값을 그대로 넘긴다
      if [ "${MYWORLD_ALLOW_REAL_LLM:-}" != 1 ]; then
        echo "YUUNNMY_LLM_MODE=api"
        echo "YUUNNMY_ANTHROPIC_API_KEY="
        echo "CLAUDE_CODE_OAUTH_TOKEN="
        echo "ANTHROPIC_API_KEY="
      fi
    fi
    return
  fi
  echo "JWT_SECRET=$JWT_SECRET_LOCAL"
  echo "REDIS_HOST=127.0.0.1"
  echo "REDIS_PORT=$REDIS_PORT"
  echo "AUTH_SERVICE_URL=http://localhost:8081"
  echo "PORTFOLIO_SERVICE_URL=http://localhost:8082"
  echo "INVEST_SERVICE_URL=http://localhost:8083"
  echo "PLAN_SERVICE_URL=http://localhost:8084"
  echo "BLOG_SERVICE_URL=http://localhost:8085"
  echo "STORAGE_LOCAL_DIR=$STATE/storage"
  echo "SPRING_PROFILES_ACTIVE=local"
  echo "WITHDRAWAL_PUBLISH_INTERVAL_MS=1000"
  echo "WITHDRAWAL_CONSUME_INTERVAL_MS=1000"
  if needs_db "$svc"; then
    echo "SPRING_DATASOURCE_URL=jdbc:postgresql://127.0.0.1:$PG_PORT/myworld_$svc"
    echo "SPRING_DATASOURCE_USERNAME=myworld_$svc"
    echo "SPRING_DATASOURCE_PASSWORD=$LOCAL_DB_PASSWORD"
  fi
}

# 서비스가 기동 때 스스로 넣지 않는 시드. 모두 몇 번을 돌려도 같은 결과다.
# 테이블을 JPA가 만드는 경우가 있어 서비스가 한 번 뜬 뒤 실행한다. portfolio·invest·plan·blog·yuunnmy·notify는 goose가 스키마와 시드를 직접 넣어 여기 없다(지금은 비어 있다).
seed_files() {
  case $1 in
  esac
}

apply_seeds() {
  local svc=$1 f
  for f in $(seed_files "$svc"); do
    if [ -n "$(pg_bin)" ] && [ -d "$STATE/pg" ]; then
      as_pg "$(pg_bin)/psql" -h 127.0.0.1 -p "$PG_PORT" -U postgres -d "myworld_$svc" -v ON_ERROR_STOP=1 -q -f "$ROOT/$f" >/dev/null
    else
      docker exec -i myworld-dev-pg psql -U postgres -d "myworld_$svc" -v ON_ERROR_STOP=1 -q <"$ROOT/$f" >/dev/null
    fi
    log "$svc 시드 적용: $f"
  done
}

wait_started() {
  local svc=$1 pattern='Started .*Application'
  is_go "$svc" && pattern='\[main\] listening'
  for _ in $(seq 1 180); do
    grep -q "$pattern" "$STATE/logs/$svc.log" 2>/dev/null && return 0
    local pid; pid=$(cat "$STATE/$svc.pid" 2>/dev/null || true)
    if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then
      echo "$svc 가 시작 중에 종료됐다. 로그 끝:" >&2; tail -30 "$STATE/logs/$svc.log" >&2; return 1
    fi
    sleep 1
  done
  echo "$svc 가 180초 안에 시작되지 않았다. 로그: $STATE/logs/$svc.log" >&2; return 1
}

jar_of() { ls "$ROOT/myworld-$1/build/libs/"*.jar 2>/dev/null | grep -v -- '-plain.jar' | head -1; }

start_service() {
  local svc=$1 port; port=$(port_of "$svc")
  if listening "$port"; then log "$svc :$port 이미 실행 중"; return; fi
  mkdir -p "$STATE/logs" "$STATE/storage"
  if is_go "$svc"; then
    # shellcheck disable=SC2046
    env $(service_env "$svc" | xargs) nohup "$STATE/bin/myworld-$svc" >"$STATE/logs/$svc.log" 2>&1 &
  else
    local jar; jar=$(jar_of "$svc")
    # shellcheck disable=SC2046
    env $(service_env "$svc" | xargs) nohup java -jar "$jar" >"$STATE/logs/$svc.log" 2>&1 &
  fi
  echo $! >"$STATE/$svc.pid"
  log "$svc :$port 시작 중 (pid $!, 로그 .dev/logs/$svc.log)"
}

wait_healthy() {
  local svc=$1 port; port=$(port_of "$svc")
  for _ in $(seq 1 120); do
    if curl -fsS -m 3 -o /dev/null "http://127.0.0.1:$port/health" 2>/dev/null; then log "$svc :$port 준비됨"; return 0; fi
    local pid; pid=$(cat "$STATE/$svc.pid" 2>/dev/null || true)
    if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then
      echo "$svc 가 시작 중에 종료됐다. 로그 끝:" >&2; tail -30 "$STATE/logs/$svc.log" >&2; return 1
    fi
    sleep 1
  done
  echo "$svc 가 120초 안에 /health 에 응답하지 않았다. 로그: $STATE/logs/$svc.log" >&2; return 1
}

stack_owner() { cat "$OWNER_FILE" 2>/dev/null || true; }

# 다른 체크아웃이 띄운 스택이 아직 살아 있으면 멈춘다. 주인이 없거나 이미 내려갔으면 통과.
guard_owner() {
  local owner; owner=$(stack_owner)
  [ -z "$owner" ] || [ "$owner" = "$ROOT" ] && return 0
  if listening "$PG_PORT" || listening "$(port_of gateway)"; then
    echo "로컬 스택을 다른 체크아웃이 쓰고 있다: $owner" >&2
    echo "그 체크아웃에서 npm run stack:down 을 한 뒤 다시 실행한다." >&2
    return 1
  fi
}

cmd_up() {
  local services=("$@"); [ ${#services[@]} -eq 0 ] && services=("${ALL_SERVICES[@]}")
  guard_owner
  printf '%s\n' "$ROOT" >"$OWNER_FILE"
  echo "▶ 인프라"
  start_postgres
  start_redis
  for svc in "${services[@]}"; do needs_db "$svc" && ensure_db "$svc"; done
  # 실행 중인 서비스의 jar를 다시 빌드하면 그 JVM이 클래스를 못 찾고 멈춘다. 꺼져 있는 것만 빌드하고 띄운다.
  local pending=() svc
  for svc in "${services[@]}"; do
    if listening "$(port_of "$svc")"; then log "$svc :$(port_of "$svc") 이미 실행 중 (바꾼 코드를 반영하려면 down 후 up)"; else pending+=("$svc"); fi
  done
  if [ ${#pending[@]} -gt 0 ]; then
    echo "▶ 빌드"
    local tasks=(); for svc in "${pending[@]}"; do
      if is_go "$svc"; then
        mkdir -p "$STATE/bin"
        (cd "myworld-$svc" && go build -o "$STATE/bin/myworld-$svc" ./cmd/server)
      else
        tasks+=(":myworld-$svc:bootJar")
      fi
    done
    [ ${#tasks[@]} -gt 0 ] && ./gradlew --no-daemon -q "${tasks[@]}"
    echo "▶ 서비스"
    for svc in "${pending[@]}"; do start_service "$svc"; done
    for svc in "${pending[@]}"; do wait_started "$svc"; apply_seeds "$svc"; done
  fi
  for svc in "${services[@]}"; do wait_healthy "$svc"; done
  echo "✓ 로컬 스택 준비됨. 게이트웨이 http://localhost:8080"
}

cmd_status() {
  printf '  %-10s %s\n' owner "$(stack_owner | grep . || echo 없음)"
  printf '  %-10s %s\n' postgres "$(listening "$PG_PORT" && echo ":$PG_PORT up" || echo down)"
  printf '  %-10s %s\n' redis "$(listening "$REDIS_PORT" && echo ":$REDIS_PORT up" || echo down)"
  for svc in "${ALL_SERVICES[@]}"; do
    local port; port=$(port_of "$svc")
    printf '  %-10s %s\n' "$svc" "$(curl -fsS -m 3 -o /dev/null "http://127.0.0.1:$port/health" 2>/dev/null && echo ":$port healthy" || echo down)"
  done
}

# 이 스크립트가 띄운 것만 끈다. 프로세스 이름으로 일괄 종료하지 않는다.
cmd_down() {
  for svc in "${ALL_SERVICES[@]}"; do
    local f="$STATE/$svc.pid"
    if [ -f "$f" ]; then
      local pid; pid=$(cat "$f")
      if kill -0 "$pid" 2>/dev/null; then
        kill "$pid"
        for _ in $(seq 1 20); do kill -0 "$pid" 2>/dev/null || break; sleep 0.5; done
        log "$svc 종료"
      fi
      rm -f "$f"
    fi
  done
  if [ -f "$STATE/redis.pid" ]; then kill "$(cat "$STATE/redis.pid")" 2>/dev/null || true; rm -f "$STATE/redis.pid"; log "redis 종료"; fi
  # docker 컨테이너는 이름이 하나라 다른 체크아웃이 띄운 것일 수 있다. 내 스택일 때만 지운다.
  local owner; owner=$(stack_owner)
  if [ -z "$owner" ] || [ "$owner" = "$ROOT" ]; then
    have_docker && docker rm -fv myworld-dev-redis myworld-dev-pg >/dev/null 2>&1 || true
  fi
  local bin; bin=$(pg_bin)
  if [ -n "$bin" ] && [ -f "$STATE/pg/postmaster.pid" ]; then
    as_pg "$bin/pg_ctl" -D "$STATE/pg" -m fast stop >/dev/null && log "postgres 종료"
  fi
  [ "$(stack_owner)" = "$ROOT" ] && rm -f "$OWNER_FILE"
  return 0
}

case "${1:-}" in
  up) shift; cmd_up "$@" ;;
  status) cmd_status ;;
  down) cmd_down ;;
  env) service_env "${2:?서비스 이름}" ;;
  *) echo "사용법: bash scripts/dev-stack.sh up [서비스...] | status | down | env <서비스>" >&2; exit 2 ;;
esac
