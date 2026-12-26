#!/usr/bin/env bash
# 작업·테스트가 끝난 뒤 이 체크아웃이 띄운 myworld 스택과 프로세스를 한 번에 정리한다.
#
#   bash scripts/stack-clean.sh            무엇을 끌지 보여 주고 끈다
#   bash scripts/stack-clean.sh --dry-run  보여 주기만 한다
#
# 소유 규칙은 scripts/dev-stack.sh 와 같다. 스택 소유 표시가 다른 체크아웃이면 그 스택(컨테이너, 백엔드 포트)은 건드리지 않는다.
# 끄는 것:
#   - npm run stack:down 이 끄는 것 (이 체크아웃의 .dev/*.pid, 소유한 스택의 myworld-dev-* 컨테이너)
#   - 라벨 myworld.checkout=<이 체크아웃 경로> 가 붙은 컨테이너 (검증·빌드용으로 이 체크아웃이 만든 것)
#   - 스택·앱 포트를 점유한 프로세스 중 명령줄에 이 체크아웃 경로가 있는 것, 소유한 스택이면 백엔드 포트를 점유한 나머지도
# 끄지 않는 것: myworld 와 무관한 컨테이너, 이름만 myworld 인 남의 컨테이너(보여 주기만 한다), Docker 자체 프로세스, Docker Desktop.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD

DRY=0
case "${1:-}" in
  --dry-run|-n) DRY=1 ;;
  '') ;;
  *) echo "사용법: bash scripts/stack-clean.sh [--dry-run]" >&2; exit 2 ;;
esac

PG_PORT=${MYWORLD_PG_PORT:-55432}
REDIS_PORT=${MYWORLD_REDIS_PORT:-56379}
OWNER_FILE=${MYWORLD_STACK_OWNER_FILE:-${TMPDIR:-/tmp}/myworld-dev-stack.owner}
BACKEND_PORTS=("$PG_PORT" "$REDIS_PORT" 8080 8081 8082 8083 8084 8085 8086 8087)
# 5179 는 yuunnmy, 5181 은 notify, 5190~5193 은 scripts/e2e-screens.mjs 가 큰 앱을 장면 묶음으로 나눌 때 쓰는 vite 포트(SPLIT_PORT_BASE)
APP_PORTS=(5173 5174 5175 5176 5177 5178 5179 5180 5181 5190 5191 5192 5193)
STACK_CONTAINERS=(myworld-dev-pg myworld-dev-redis)

IS_WIN=0
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) IS_WIN=1 ;; esac
ROOT_WIN=$ROOT
[ $IS_WIN = 1 ] && command -v cygpath >/dev/null 2>&1 && ROOT_WIN=$(cygpath -w "$ROOT")
ROOT_FWD=${ROOT_WIN//\\//}

say() { printf '  %s\n' "$*"; }
act() { if [ $DRY = 1 ]; then say "[dry-run] $*"; else say "$*"; fi; }

lower() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]'; }
# 이 체크아웃 경로가 문자열에 있는지 본다. Windows 는 C:\..., C:/..., /c/... 세 모양을 대소문자 없이 비교한다.
mentions_root() {
  local s; s=$(lower "$1")
  case "$s" in
    *"$(lower "$ROOT")"*|*"$(lower "$ROOT_WIN")"*|*"$(lower "$ROOT_FWD")"*) return 0 ;;
  esac
  return 1
}

have_docker() { command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; }

owner=$(cat "$OWNER_FILE" 2>/dev/null || true)
if [ -z "$owner" ]; then OWNERSHIP=none
elif [ "$owner" = "$ROOT" ]; then OWNERSHIP=mine
else OWNERSHIP=other
fi

echo "▶ 스택 소유"
case $OWNERSHIP in
  mine) say "이 체크아웃: $ROOT" ;;
  none) say "소유 표시 없음" ;;
  other) say "다른 체크아웃: $owner (그 스택의 컨테이너와 백엔드 포트는 건드리지 않는다)" ;;
esac

echo "▶ stack:down"
pids=()
for f in "$ROOT"/.dev/*.pid; do [ -f "$f" ] && pids+=("$(basename "$f" .pid)=$(cat "$f")"); done
if [ ${#pids[@]} -eq 0 ] && [ $OWNERSHIP = other ]; then
  say "이 체크아웃이 띄운 서비스가 없다"
elif [ $DRY = 1 ]; then
  say "[dry-run] bash scripts/dev-stack.sh down 실행 예정 (pid 파일: ${pids[*]:-없음})"
else
  bash scripts/dev-stack.sh down
fi

echo "▶ 컨테이너"
if ! have_docker; then
  say "Docker 를 쓸 수 없다. 건너뛴다"
else
  removed=()
  while IFS='|' read -r name label project status; do
    [ -n "$name" ] || continue
    target=0 reason=
    if [ -n "$label" ] && mentions_root "$label"; then
      target=1 reason="이 체크아웃 라벨"
    else
      for c in "${STACK_CONTAINERS[@]}"; do
        if [ "$name" = "$c" ]; then
          if [ $OWNERSHIP = other ]; then reason="다른 체크아웃의 스택"; else target=1 reason="로컬 스택"; fi
        fi
      done
    fi
    case "$name|$project" in
      myworld*|*"|myworld"*) ;;
      *) [ $target = 1 ] || continue ;;
    esac
    if [ $target = 1 ]; then
      act "지운다: $name ($status, $reason)"
      [ $DRY = 1 ] || { docker rm -f "$name" >/dev/null && removed+=("$name"); }
    else
      if [ -n "$reason" ]; then say "남김: $name ($status, $reason)"
      else say "남김: $name ($status, 이 체크아웃이 만든 표시 없음) 내가 만든 것이면 docker rm -f $name"; fi
    fi
  done < <(docker ps -a --format '{{.Names}}|{{.Label "myworld.checkout"}}|{{.Label "com.docker.compose.project"}}|{{.Status}}')
  [ ${#removed[@]} -gt 0 ] || [ $DRY = 1 ] || say "지울 컨테이너 없음"
fi

echo "▶ 포트를 점유한 프로세스"
# Windows netstat -ano 줄(stdin)에서 포트를 LISTENING 하는 pid 를 뽑는다.
# 로컬 주소는 127.0.0.1:5173, 0.0.0.0:5173, [::1]:5173, [::]:5173 모양이고 모두 끝이 :<port> 다.
netstat_listen_pids() {
  tr -d '\r' | awk -v p=":$1" '$1 == "TCP" && $4 == "LISTENING" && substr($2, length($2) - length(p) + 1) == p { print $5 }' | sort -u
}
# 포트를 듣는 pid 를 출력한다. IPv4 와 IPv6 리스너를 모두 본다.
port_pids() {
  local port=$1
  if [ $IS_WIN = 1 ]; then
    # -p tcp 는 IPv4 만 보여 준다. vite 처럼 [::1] 에서 듣는 것은 -p tcpv6 에만 나온다.
    { netstat -ano -p tcp; netstat -ano -p tcpv6; } 2>/dev/null | netstat_listen_pids "$port"
  elif command -v ss >/dev/null 2>&1; then
    # ss 는 -4/-6 을 주지 않으면 두 주소 체계를 다 보여 주고, sport 필터는 주소와 상관없이 포트만 본다.
    ss -ltnpH "sport = :$port" 2>/dev/null | grep -o 'pid=[0-9]*' | cut -d= -f2 | sort -u
  elif command -v lsof >/dev/null 2>&1; then
    lsof -t -iTCP:"$port" -sTCP:LISTEN 2>/dev/null | sort -u
  fi
}
proc_name() {
  if [ $IS_WIN = 1 ]; then
    tasklist //FI "PID eq $1" //FO CSV //NH 2>/dev/null | tr -d '\r' | head -1 | cut -d, -f1 | tr -d '"'
  else
    cat "/proc/$1/comm" 2>/dev/null || ps -o comm= -p "$1" 2>/dev/null || true
  fi
}
proc_cmdline() {
  if [ $IS_WIN = 1 ]; then
    powershell.exe -NoProfile -Command "(Get-CimInstance Win32_Process -Filter 'ProcessId=$1').CommandLine" 2>/dev/null | tr -d '\r'
  else
    tr '\0' ' ' <"/proc/$1/cmdline" 2>/dev/null || ps -o args= -p "$1" 2>/dev/null || true
  fi
}
proc_kill() {
  if [ $IS_WIN = 1 ]; then
    taskkill //PID "$1" //T //F >/dev/null 2>&1 || true
  else
    kill "$1" 2>/dev/null || true
    for _ in $(seq 1 10); do kill -0 "$1" 2>/dev/null || return 0; sleep 0.5; done
    kill -9 "$1" 2>/dev/null || true
  fi
}
# Docker 가 컨테이너 포트를 넘겨주는 프로세스. 끄면 다른 봇의 Docker 가 죽는다.
is_docker_proc() {
  case "$(lower "$1")" in com.docker*|docker*|dockerd*|wslrelay*|vpnkit*|rootlesskit*|containerd*) return 0 ;; esac
  return 1
}
is_backend_port() { local p; for p in "${BACKEND_PORTS[@]}"; do [ "$p" = "$1" ] && return 0; done; return 1; }

found=0
seen=" "
for port in "${BACKEND_PORTS[@]}" "${APP_PORTS[@]}"; do
  for pid in $(port_pids "$port"); do
    [ -n "$pid" ] && [ "$pid" != 0 ] || continue
    found=1
    name=$(proc_name "$pid"); cmd=$(proc_cmdline "$pid")
    short=${cmd:0:160}
    if is_docker_proc "$name"; then
      say "남김: :$port pid $pid $name (Docker 프로세스. 컨테이너를 지워야 풀린다)"
    elif mentions_root "$cmd"; then
      case $seen in *" $pid "*) continue ;; esac
      act "끈다: :$port pid $pid $name ($short)"
      [ $DRY = 1 ] || proc_kill "$pid"
      seen="$seen$pid "
    elif [ $OWNERSHIP = mine ] && is_backend_port "$port"; then
      case $seen in *" $pid "*) continue ;; esac
      act "끈다: :$port pid $pid $name (이 체크아웃 스택의 포트) ($short)"
      [ $DRY = 1 ] || proc_kill "$pid"
      seen="$seen$pid "
    else
      if [ $OWNERSHIP = other ] && is_backend_port "$port"; then say "남김: :$port pid $pid $name (다른 체크아웃의 스택) $short"
      else say "남김: :$port pid $pid $name (이 체크아웃 것이라는 표시 없음) $short"; fi
    fi
  done
done
[ $found = 1 ] || say "스택·앱 포트를 점유한 프로세스 없음"

echo "▶ 직접 확인할 것"
say "go run, gradle 데몬, playwright 브라우저, kubectl port-forward 처럼 포트로 찾을 수 없는 것은 내가 띄웠으면 직접 끈다"
say "검증·빌드용 이미지와 buildx builder 는 내보낸 뒤 지운다 (docker image rm, docker buildx rm)"
say "Docker Desktop 은 끄지 않는다. Docker 차례를 맡은 쪽(Orca 팀 작업에서는 myworld-verifier)에게 스택 반납을 알리고, 그쪽이 끄라고 할 때만 끈다"
if [ $DRY = 1 ]; then echo "✓ dry-run 끝. 아무것도 끄지 않았다"; else echo "✓ 정리 끝"; fi
