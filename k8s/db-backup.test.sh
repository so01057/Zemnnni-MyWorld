#!/bin/bash
# ==========================================================================
# [myworld] k8s/db-backup.sh 와 k8s/db-backup-apply.sh 시험. 가짜 pg_dump·ssh 와 임시 폴더로만 돈다(네트워크·Docker·운영 접속 없음).
#
#   bash k8s/db-backup.test.sh            모두. 시험을 여덟씩 함께 돌린다. 통과하면 0, 하나라도 틀리면 1
#   bash k8s/db-backup.test.sh <이름>     그 시험 하나
#
# gpg 는 진짜를 쓴다(Git Bash 와 GitHub 러너에 있다). 키는 돌 때마다 새로 만들고 임시 폴더와 함께 지운다.
# 진짜 PostgreSQL 로 뜨고 되살리는 시험은 k8s/db-backup-restore.test.sh 다(CI).
# ==========================================================================
set -u
export LC_ALL=C
HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$HERE/db-backup.sh"
T0=1800000000
DAY=86400

if [ -z "${DB_BACKUP_TEST_BASE:-}" ]; then
  BASE=$(mktemp -d "${TMPDIR:-/tmp}/dbbk.XXXXXX") || exit 1
  export DB_BACKUP_TEST_BASE="$BASE"
  trap 'GNUPGHOME="$BASE/home" gpgconf --kill gpg-agent 2>/dev/null; rm -rf "$BASE"' EXIT
  mkdir "$BASE/bin" "$BASE/out"
  (umask 077 && mkdir "$BASE/home")
  # 가짜 pg_dump: FAKE_<DB 이름> 이 하는 일을 정한다. 접속 값이 환경 변수로만 왔는지도 본다.
  cat > "$BASE/bin/pg_dump" <<'FAKE'
#!/bin/bash
db=${!#}; db=${db#dbname=}; db=${db%% *}
printf '%s\n' "$*" >> "$FAKE_LOG"
[ "${PGPASSWORD:-}" = "pw-$db" ] || { echo 'connection to server at "10.0.0.9" failed: authentication failed' >&2; exit 1; }
mode="FAKE_$db"
case "${!mode:-ok}" in
  denied) printf 'PARTIAL'; echo 'pg_dump: error: permission denied for table secret_table' >&2; exit 1 ;;
  garbage) printf 'not a dump' ;;
  empty) printf 'DUMP\n' ;;
  # 저를 띄운 셸을 죽인다. 끝났다는 표시가 영영 오지 않는다.
  orphan) kill -9 $PPID ;;
  # 풀어 줄 때까지(늦어도 2분) 멈춰 있다가 온전한 덤프를 낸다.
  hang)
    echo $$ > "$FAKE_LOG.pid-$db"
    printf 'DUMP\n1; 0 1 TABLE DATA public t owner\n'
    for ((i = 0; i < 240; i++)); do [ -e "$FAKE_LOG.release" ] && break; sleep 0.5; done
    printf 'rows of %s\n' "$db"
    : > "$FAKE_LOG.late-$db" ;;
  *) printf 'DUMP\n1; 0 1 TABLE DATA public t owner\nrows of %s\n' "$db" ;;
esac
FAKE
  # 가짜 pg_restore: 첫 줄이 DUMP 가 아니면 실패한다. --list 는 목차 줄만 낸다.
  cat > "$BASE/bin/pg_restore" <<'FAKE'
#!/bin/bash
IFS= read -r head; [ "$head" = DUMP ] || exit 1
if [ "$1" = --list ]; then grep 'TABLE DATA'; exit 0; fi
cat > /dev/null
FAKE
  printf '#!/bin/bash\nexit "${FAKE_READY:-0}"\n' > "$BASE/bin/pg_isready"
  # 신호가 듣지 않는 곳을 흉내 낸다: 시간이 지나도 끊지 못하는 timeout. bash 의 kill 은 시험이 함수로 덮는다(no_signals).
  mkdir "$BASE/nosignal"
  printf '#!/bin/bash\nwhile [[ $1 == -* ]]; do shift; done\nshift\n"$@"\n' > "$BASE/nosignal/timeout"
  chmod +x "$BASE/nosignal/timeout"
  # 가짜 ssh: configmap 을 물으면 $FAKE_CONFIG 를, 공개키 이름을 물으면 $FAKE_KEY_FOUND 를 답하고, apply 는 받은 글을 적는다.
  cat > "$BASE/bin/ssh" <<'FAKE'
#!/bin/bash
case "$*" in
  *"get configmap myworld-db-backup-public-key"*) printf '%s' "${FAKE_KEY_FOUND:-}" ;;
  *"get configmap"*) cat "$FAKE_CONFIG" ;;
  *"apply -f -"*) cat >> "$FAKE_APPLIED"; echo '---' >> "$FAKE_APPLIED" ;;
  *) exit 9 ;;
esac
FAKE
  # Git Bash 의 sync 는 파일 하나를 내려 쓰지 못한다. 진짜 sync 는 CI 의 되살리기 시험이 쓴다.
  printf '#!/bin/bash\n[ -f "$1" ]\n' > "$BASE/bin/sync"
  # Git Bash 에는 flock 이 없다. 늘 잡히는 가짜로 나머지 시험을 돌리고, 잠금 시험은 건너뛴다고 찍는다. CI 에서는 진짜여야 한다.
  mkdir "$BASE/noflock"
  printf '#!/bin/bash\nexit 0\n' > "$BASE/noflock/flock"
  chmod +x "$BASE/noflock/flock"
  if ! command -v flock >/dev/null 2>&1; then
    [ "${GITHUB_ACTIONS:-}" != true ] || { echo "flock 이 없다" >&2; exit 1; }
    cp "$BASE/noflock/flock" "$BASE/bin/flock"
    export NO_FLOCK=y
  fi
  chmod +x "$BASE"/bin/*
  GNUPGHOME="$BASE/home" gpg --batch --quiet --passphrase '' --quick-generate-key 'db backup test' default default never 2>/dev/null \
    && GNUPGHOME="$BASE/home" gpg --armor --export > "$BASE/pub.asc" \
    && GNUPGHOME="$BASE/home" gpg --batch --armor --export-secret-keys > "$BASE/sec.asc" 2>/dev/null \
    || { echo "시험용 키를 만들지 못했다" >&2; exit 1; }
  names=${1:-$(sed -n 's/^t_\([a-z_]*\)() {.*/\1/p' "$0")}
  printf '%s\n' $names | xargs -P 8 -I{} bash -c 'bash "$1" --one "$2" > "$3/$2" 2>&1 || echo "$2" >> "$3/.failed"' _ "$0" {} "$BASE/out"
  cat "$BASE"/out/*
  if [ -s "$BASE/out/.failed" ]; then echo "실패한 시험: $(tr '\n' ' ' < "$BASE/out/.failed")"; exit 1; fi
  echo "모두 통과: $(printf '%s\n' $names | wc -l) 개 시험"
  exit 0
fi

# ---- 시험 하나 -----------------------------------------------------------
NAME="$2"
BASE="$DB_BACKUP_TEST_BASE"
D="$BASE/$NAME"
mkdir -p "$D/disk" "$D/stage" "$D/tmp"
: > "$D/disk/.myworld-backup-disk"
export PATH="$BASE/bin:$PATH" TMPDIR="$D/tmp" FAKE_LOG="$D/calls" FAKE_APPLIED="$D/applied" FAKE_CONFIG="$D/config"
export BACKUP_ROOT="$D/disk" BACKUP_STAGE_DIR="$D/stage" BACKUP_PUBLIC_KEY="$BASE/pub.asc" DB_WAIT_SECONDS=0
export BACKUP_SERVICES="auth plan" BACKUP_NOW=$T0
export AUTH_DB_URL='jdbc:postgresql://10.0.0.9:15432/db_auth' AUTH_DB_USERNAME=u1 AUTH_DB_PASSWORD=pw-db_auth
export PLAN_DB_URL='postgres://10.0.0.9:15432/db_plan?sslmode=disable' PLAN_DB_USERNAME=u2 PLAN_DB_PASSWORD=pw-db_plan
# 멈춤 시험의 상한. 멈추지 않은 서비스는 이 안에 끝나야 한다. Git Bash 는 프로세스를 띄우는 데 오래 걸린다.
LIMIT=6
[ -z "${MSYSTEM:-}" ] || LIMIT=40
BAD=0
ok() { if eval "$2"; then echo "  ✓ $NAME: $1"; else echo "  ✗ $NAME: $1"; BAD=1; fi; }
run() { bash "$SCRIPT" "$@" > "$D/log" 2>&1; RC=$?; }
kst() { date -u -d "@$(($1 + 32400))" +%Y%m%d-%H%M%S; }
count() { ls "$D/disk/db-daily/$1" 2>/dev/null | grep -c '\.dump\.gpg$'; }
echo "$(printf 'AB%.0s' {1..20})" > "$D/stage/key.fpr"
# 덤프 단계를 건너뛰고 잠긴 파일이 있는 것처럼 만든다.
staged() {
  local s
  for s in "$@"; do
    printf 'locked %s %s' "$s" "$BACKUP_NOW" > "$D/stage/$s.dump.gpg"
    echo "ok $(stat -c %s "$D/stage/$s.dump.gpg") $(sha256sum < "$D/stage/$s.dump.gpg" | cut -d' ' -f1)" > "$D/stage/$s.result"
  done
}
# auth 의 새 덤프가 $1 바이트인 것처럼 만든다.
staged_size() {
  head -c "$1" /dev/zero > "$D/stage/auth.dump.gpg"
  echo "ok $1 $(sha256sum < "$D/stage/auth.dump.gpg" | cut -d' ' -f1)" > "$D/stage/auth.result"
}
# auth 의 $1 일 전 백업을 $2 바이트로 만든다.
old_size() {
  mkdir -p "$D/disk/db-daily/auth"
  head -c "$2" /dev/zero > "$D/disk/db-daily/auth/auth-$(kst $((T0 - $1 * DAY))).dump.gpg"
}
# auth 의 백업 파일을 지금부터 $1..$2 일 전까지 하루 하나씩 만든다.
seed() {
  local i
  mkdir -p "$D/disk/db-daily/auth"
  for ((i = $1; i <= $2; i++)); do
    printf old > "$D/disk/db-daily/auth/auth-$(kst $((T0 - i * DAY))).dump.gpg"
  done
}

t_dump_and_store() {
  run dump
  ok "dump 가 0 으로 끝난다" '[ $RC = 0 ]'
  ok "잠긴 파일에 내용이 보이지 않는다" '! grep -qa "rows of" "$D"/stage/*'
  ok "비밀번호가 인자에 없다" '[ -s "$D/calls" ] && ! grep -q "pw-" "$D/calls"'
  ok "끊긴 접속을 알아채는 값을 함께 건다" '[ "$(grep -c "keepalives=1 .*tcp_user_timeout=[1-9]" "$D/calls")" = 2 ]'
  ok "임시 이름이 남지 않는다" '[ -z "$(ls "$D"/stage/*.partial 2>/dev/null)" ]'
  ok "로그에 주소·계정·DB 이름이 없다" '! grep -qE "10\.0|u1|db_auth|pw-" "$D/log"'
  ok "임시 폴더를 비웠다" '[ -z "$(ls -A "$D/tmp")" ]'
  run store
  ok "store 가 성공한다" '[ $RC = 0 ] && grep -q "DB 백업 성공" "$D/log"'
  f="$D/disk/db-daily/auth/auth-$(kst $T0).dump.gpg"
  ok "한국 시각의 이름으로 둔다" '[ -s "$f" ] && [ "$(count auth)" = 1 ]'
  ok "해시 파일이 맞는다" '(cd "${f%/*}" && sha256sum -c --quiet "${f##*/}.sha256")'
  ok "푸는 키로 풀면 뜬 것과 같다" 'GNUPGHOME="$BASE/home" gpg --batch --quiet --decrypt "$f" 2>/dev/null | grep -q "rows of db_auth"'
  ok "받던 파일이 남지 않는다" '[ ! -e "${f%/*}/.incoming" ]'
  fpr=$(GNUPGHOME="$BASE/home" gpg --with-colons --fingerprint 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')
  ok "만든 키의 지문을 로그와 기록에 남긴다" '[ ${#fpr} = 40 ] && grep -q "키지문=$fpr " "$D/log" && grep -q "키지문=$fpr " "$D/disk/db-daily/state/last-success" && grep -q "키지문=$fpr " "$D/disk/db-daily/state/history.log"'
  rm "$D/stage/key.fpr"
  BACKUP_NOW=$((T0 + 1)) run store
  ok "지문이 없으면 두지 않는다" '[ $RC = 1 ] && [ "$(count auth)" = 1 ]'
}

t_one_service_fails() {
  seed 1 20
  before=$(count auth)
  FAKE_db_auth=denied run dump
  ok "dump 는 0 으로 끝나고 까닭의 갈래만 말한다" '[ $RC = 0 ] && grep -q "auth 실패.*권한" "$D/log" && ! grep -q secret_table "$D/log"'
  ok "실패한 서비스의 조각을 남기지 않는다" '[ ! -e "$D/stage/auth.dump.gpg" ]'
  run store
  ok "끝에 실패로 끝난다" '[ $RC = 1 ]'
  ok "나머지 서비스는 백업된다" '[ "$(count plan)" = 1 ]'
  ok "실패한 서비스의 옛것을 지우지 않는다" '[ "$(count auth)" = "$before" ]'
  ok "성공 기록이 없다" '[ ! -e "$D/disk/db-daily/state/last-success" ] && [ -s "$D/disk/db-daily/state/last-failure" ]'
}

# 신호를 보내는 도구가 모두 아무 일도 하지 않게 한다. kill 이 불렸는지는 $D/kills 에 남는다.
no_signals() {
  export PATH="$BASE/nosignal:$PATH" FAKE_KILLS="$D/kills"
  kill() { echo "$*" >> "$FAKE_KILLS"; return 1; }
  # 남은 것이 쓰고 있어 임시 폴더를 다 지우지 못한 것처럼 답한다.
  rm() { command rm "$@"; [ "$1" != -rf ]; }
  export -f kill rm
}
# $1 초까지 조건 $2 를 기다린다.
until_true() { local end=$((SECONDS + $1)); until eval "$2"; do [ $SECONDS -lt $end ] || return 1; sleep 0.2; done; }

t_hang_one() {
  export BACKUP_SERVICES="auth blog plan" DUMP_TIMEOUT=$LIMIT
  export BLOG_DB_URL='postgres://10.0.0.9:15432/db_blog' BLOG_DB_USERNAME=u3 BLOG_DB_PASSWORD=pw-db_blog
  no_signals
  SECONDS=0
  # 파이프로 받는다: 남은 프로세스가 출력을 붙잡고 있으면 여기서 멈춘다.
  FAKE_db_blog=hang bash "$SCRIPT" dump 2>&1 | cat > "$D/log"; RC=${PIPESTATUS[0]}
  took=$SECONDS
  ok "멈춘 것이 남아 있어도 dump 가 한도 안에 0 으로 끝난다" '[ $RC = 0 ] && [ $took -lt $((LIMIT * 3)) ] && [ -d "/proc/$(cat "$D/calls.pid-db_blog")" ] && [ ! -e "$D/calls.late-db_blog" ]'
  ok "끊어 보기는 했다" '[ -s "$D/kills" ]'
  ok "그 서비스만 시간 초과다" '[ "$(cat "$D/stage/blog.result")" = "failed 뜨기: 시간 초과" ] && [ "$(grep -c "✗" "$D/log")" = 1 ] && grep -q "✗ blog 실패 (뜨기: 시간 초과)" "$D/log" && grep -q "^ok" "$D/stage/auth.result" && grep -q "^ok" "$D/stage/plan.result"'
  : > "$D/calls.release"
  ok "멈췄던 덤프가 뒤늦게 끝난다(견줄 값)" 'until_true 30 "[ -e \"$D/calls.late-db_blog\" ]"'
  sleep 2
  ok "늦게 끝난 덤프는 store 가 보는 이름을 갖지 않는다" '[ ! -e "$D/stage/blog.dump.gpg" ] && [ "$(cat "$D/stage/blog.result")" = "failed 뜨기: 시간 초과" ]'
  run store
  ok "나머지는 두고 실패로 끝난다" '[ $RC = 1 ] && [ "$(count auth)" = 1 ] && [ "$(count plan)" = 1 ] && [ "$(count blog)" = 0 ] && grep -q "blog: 뜨기: 시간 초과" "$D/log" && [ ! -e "$D/disk/db-daily/state/last-success" ]'
}

t_hang_all() {
  export DUMP_TIMEOUT=3 FAKE_db_auth=hang FAKE_db_plan=hang
  no_signals
  SECONDS=0
  run dump
  took=$SECONDS
  : > "$D/calls.release"
  ok "모두 멈춰도 한도의 합 안에 끝난다" '[ $RC = 0 ] && [ $took -lt 60 ] && [ "$(grep -c "시간 초과" "$D/log")" = 2 ]'
  run store
  ok "아무것도 두지 않고 실패로 끝난다" '[ $RC = 1 ] && [ "$(count auth)" = 0 ] && [ "$(count plan)" = 0 ]'
}

t_hang_killed() {
  export BACKUP_SERVICES=auth DUMP_TIMEOUT=$LIMIT
  FAKE_db_auth=hang run dump
  ok "신호가 들으면 멈춘 덤프를 끊는다" '[ $RC = 0 ] && grep -q "시간 초과" "$D/log" && [ -s "$D/calls.pid-db_auth" ] && until_true 10 "[ ! -d /proc/$(cat "$D/calls.pid-db_auth") ]"'
}

t_dies_midway() {
  export BACKUP_SERVICES=auth
  SECONDS=0
  DUMP_TIMEOUT=60 FAKE_db_auth=orphan run dump
  took=$SECONDS
  ok "표시 없이 죽으면 상한까지 기다리지 않고 실패로 적는다" '[ $RC = 0 ] && [ $took -lt 55 ] && grep -q "도중에 죽었다" "$D/stage/auth.result" && [ ! -e "$D/stage/auth.dump.gpg" ]'
}

t_time_budget() {
  num() { sed -n "s/^$1=\"\${$1:-\([0-9]*\)}\"\$/\1/p" "$SCRIPT"; }
  services=$(sed -n 's/^SERVICES="${BACKUP_SERVICES:-\(.*\)}"$/\1/p' "$SCRIPT" | wc -w)
  deadline=$(tr -d '\r' < "$HERE/36-db-backup.yaml" | sed -n 's/^ *activeDeadlineSeconds: *//p')
  total=$((services * $(num DUMP_TIMEOUT) + $(num DB_WAIT_SECONDS)))
  ok "모두 멈춰도($total 초) Job 의 한도($deadline 초)까지 10분이 남는다" '[ "$services" -gt 0 ] && [ "$total" -gt 0 ] && [ $((total + 600)) -le "$deadline" ]'
}

t_bad_dumps() {
  FAKE_db_auth=garbage FAKE_db_plan=empty run dump
  ok "읽히지 않는 덤프는 실패다" 'grep -q "^failed" "$D/stage/auth.result"'
  ok "표가 없는 덤프는 실패다" 'grep -q "표가 하나도 없다" "$D/stage/plan.result"'
  AUTH_DB_PASSWORD='' PLAN_DB_PASSWORD=wrong run dump
  ok "접속 정보가 없으면 실패다" 'grep -q "접속 정보가 없다" "$D/stage/auth.result"'
  ok "비밀번호가 틀리면 접속 실패다" 'grep -q "접속 실패" "$D/stage/plan.result"'
  FAKE_READY=2 run dump
  ok "DB 가 답하지 않으면 실패다" 'grep -q "답하지 않는다" "$D/stage/auth.result"'
}

t_keys() {
  BACKUP_PUBLIC_KEY="$BASE/sec.asc" run dump
  ok "푸는 키를 넣으면 뜨지 않는다" '[ $RC = 1 ] && [ ! -e "$D/calls" ]'
  BACKUP_PUBLIC_KEY="$D/none" run dump
  ok "공개키가 없으면 뜨지 않는다" '[ $RC = 1 ] && [ ! -e "$D/calls" ]'
}

t_no_marker() {
  staged auth plan
  rm "$D/disk/.myworld-backup-disk"
  run store
  ok "표식이 없으면 아무것도 쓰지 않고 실패한다" '[ $RC = 1 ] && [ -z "$(ls -A "$D/disk")" ]'
  rm -rf "$D/disk"
  run store
  ok "폴더가 없으면 만들지 않고 실패한다" '[ $RC = 1 ] && [ ! -e "$D/disk" ]'
}

t_damaged_stage() {
  staged auth plan
  printf 'x' >> "$D/stage/auth.dump.gpg"
  rm "$D/stage/plan.result"
  run store
  ok "크기나 해시가 다르면 온전한 이름으로 남기지 않는다" '[ $RC = 1 ] && [ "$(count auth)" = 0 ] && [ ! -e "$D/disk/db-daily/auth/.incoming" ]'
  ok "결과가 없는 서비스는 실패다" 'grep -q "plan: 덤프 단계의 결과가 없다" "$D/log"'
  staged auth
  tr l L < "$D/stage/auth.dump.gpg" > "$D/x" && mv "$D/x" "$D/stage/auth.dump.gpg"
  run store
  ok "크기가 같고 내용이 다른 조각도 남기지 않는다" '[ $RC = 1 ] && [ "$(count auth)" = 0 ]'
}

t_symlink() {
  staged auth plan
  mkdir -p "$D/elsewhere" "$D/disk/db-daily"
  ln -s "$D/elsewhere" "$D/disk/db-daily/auth"
  # Git Bash 의 ln -s 는 폴더를 복사한다.
  if [ ! -L "$D/disk/db-daily/auth" ]; then echo "  - $NAME: 건너뜀(심볼릭 링크를 만들 수 없는 곳)"; return; fi
  run store
  ok "서비스 폴더가 심볼릭 링크면 쓰지 않는다" '[ $RC = 1 ] && [ -z "$(ls -A "$D/elsewhere")" ] && [ "$(count plan)" = 0 ]'
}

t_lock() {
  if [ -n "${NO_FLOCK:-}" ]; then echo "  - $NAME: 건너뜀(flock 이 없는 곳. CI 가 본다)"; return; fi
  export BACKUP_SERVICES=auth
  # 쓰는 도중에 멈춰 있는 실행을 만든다: 느린 sync 에서 기다린다.
  mkdir "$D/slow" && printf '#!/bin/bash\necho $$ > "%s"\nexec sleep 60\n' "$D/sync.pid" > "$D/slow/sync" && chmod +x "$D/slow/sync"
  start_slow() {
    rm -f "$D/sync.pid"
    PATH="$D/slow:$PATH" bash "$SCRIPT" store > "$D/slow.log" 2>&1 &
    SLOW=$!
    for _ in $(seq 1 100); do [ -s "$D/sync.pid" ] && return; sleep 0.1; done
  }
  # 파드가 강제로 죽을 때처럼 그 실행의 프로세스를 모두 SIGKILL 로 죽인다.
  kill_slow() { kill -9 "$SLOW" "$(cat "$D/sync.pid")" 2>/dev/null; wait "$SLOW" 2>/dev/null; }
  staged auth
  start_slow
  BACKUP_NOW=$((T0 + 90000)) run store
  ok "두 실행이 함께 돌면 뒤의 것이 막힌다(하루 지난 시각이라도)" '[ $RC = 1 ] && grep -q "다른 DB 백업 실행" "$D/log" && [ "$(count auth)" = 0 ] && [ -e "$D/disk/db-daily/auth/.incoming" ]'
  kill_slow
  BACKUP_NOW=$((T0 + 5)) run store
  ok "강제로 죽은 뒤의 재시도는 바로 된다" '[ $RC = 0 ] && [ "$(count auth)" = 1 ]'
  BACKUP_NOW=$((T0 + 30 * DAY)) start_slow
  kill_slow
  BACKUP_NOW=$((T0 + 10)) run store
  ok "시계가 앞서 있던 실행이 죽어도 막히지 않는다" '[ $RC = 0 ] && [ "$(count auth)" = 2 ]'
  # 이 시험이 잠금을 정말 보는지: 잠금이 듣지 않게 하면 두 실행이 함께 돈다.
  BACKUP_NOW=$((T0 + 15)) start_slow
  PATH="$BASE/noflock:$PATH" BACKUP_NOW=$((T0 + 20)) run store
  ok "잠금을 빼면 막히지 않는다(시험의 시험)" '[ $RC = 0 ]'
  kill_slow
}

t_shrink() {
  export BACKUP_SERVICES=auth
  local i
  # 지울 것이 있게 20일치를 둔다. 하루만 크고 나머지는 작다.
  for ((i = 1; i <= 20; i++)); do old_size $i 1000; done
  # 첫 실행에서는 최근 14일 안에 있고, 백업이 두 번 더 쌓이면 밀려난다.
  old_size 12 2001
  before=$(count auth)
  staged_size 1000
  run store
  ok "가장 큰 것의 절반보다 작으면 실패하고 옛것을 지우지 않는다" '[ $RC = 1 ] && grep -q "auth: 새 백업(1000B).*(2001B)" "$D/log" && [ "$(count auth)" = $((before + 1)) ] && [ ! -e "$D/disk/db-daily/state/last-success" ]'
  BACKUP_NOW=$((T0 + DAY)) run store
  ok "다음 날 작은 것이 기준이 되지 않는다" '[ $RC = 1 ] && [ "$(count auth)" = $((before + 2)) ]'
  BACKUP_NOW=$((T0 + 30 * DAY)) run store
  ok "큰 것이 최근 14일에서 밀려나도 남아 있으면 견준다" '[ $RC = 1 ] && [ "$(count auth)" = $((before + 3)) ]'
  day=$(kst $((T0 - 11 * DAY)) | cut -d- -f1)
  BACKUP_ACCEPT_SMALLER="plan=20270101 auth=0103" BACKUP_NOW=$((T0 + 31 * DAY)) run store
  ok "다른 서비스나 꼴이 틀린 값으로는 받아들이지 않는다" '[ $RC = 1 ] && grep -q "주의: BACKUP_ACCEPT_SMALLER" "$D/log" && [ "$(count auth)" = $((before + 4)) ]'
  BACKUP_ACCEPT_SMALLER="auth=$day" BACKUP_NOW=$((T0 + 32 * DAY)) run store
  ok "받아들이면 주의만 찍고 평소처럼 지운다" '[ $RC = 0 ] && grep -q "주의: auth.*받아들인다" "$D/log" && [ "$(count auth)" = $((before + 5 - 3)) ]'
  staged_size 400
  BACKUP_ACCEPT_SMALLER="auth=$day" BACKUP_NOW=$((T0 + 33 * DAY)) run store
  ok "받아들인 뒤 또 작아지면 다시 잡는다" '[ $RC = 1 ]'
}

t_accept_day() {
  export BACKUP_SERVICES=auth
  local v n=3
  # T0 은 한국 시각 2027-01-15 17:00 이다. 어제의 큰 백업 하나와 작은 새 백업.
  old_size 1 2001
  staged_size 1000
  BACKUP_ACCEPT_SMALLER=auth=20270115 run store
  ok "오늘은 받는다" '[ $RC = 0 ] && grep -q "받아들인다" "$D/log"'
  BACKUP_ACCEPT_SMALLER=auth=20270116 BACKUP_NOW=$((T0 + 1)) run store
  ok "내일은 받는다" '[ $RC = 0 ] && grep -q "받아들인다" "$D/log"'
  BACKUP_ACCEPT_SMALLER=auth=20270117 BACKUP_NOW=$((T0 + 2)) run store
  ok "모레는 주의를 한 줄 찍고 크기를 그대로 견준다" '[ $RC = 1 ] && [ "$(grep -c "주의: auth: BACKUP_ACCEPT_SMALLER" "$D/log")" = 1 ] && grep -q "절반보다 작다" "$D/log"'
  # 한국은 16일 00:30, UTC 로는 아직 15일이다.
  BACKUP_ACCEPT_SMALLER=auth=20270117 BACKUP_NOW=$((T0 + 27000)) run store
  ok "내일은 한국 시각으로 센다" '[ $RC = 0 ]'
  for v in auth=2027-01-15 auth=270115 auth= auth AUTH=20270115; do
    BACKUP_ACCEPT_SMALLER=$v BACKUP_NOW=$((T0 + n)) run store
    ok "꼴이 틀린 값($v)은 주의를 한 줄 찍고 크기를 그대로 견준다" '[ $RC = 1 ] && [ "$(grep -c "주의: BACKUP_ACCEPT_SMALLER" "$D/log")" = 1 ] && grep -q "절반보다 작다" "$D/log"'
    n=$((n + 1))
  done
  # 3월 2일에 2월 28일의 큰 백업과 견준다. 2월 30일은 글자로는 그 사이다.
  rm "$D"/disk/db-daily/auth/auth-*
  old_size -44 2001
  BACKUP_ACCEPT_SMALLER=auth=20270230 BACKUP_NOW=$((T0 + 46 * DAY)) run store
  ok "없는 날은 주의를 한 줄 찍고 크기를 그대로 견준다" '[ $RC = 1 ] && [ -e "$D/disk/db-daily/auth/auth-20270228-170000.dump.gpg" ] && [ "$(grep -c "주의: auth: BACKUP_ACCEPT_SMALLER" "$D/log")" = 1 ] && grep -q "절반보다 작다" "$D/log"'
  BACKUP_ACCEPT_SMALLER=auth=20270301 BACKUP_NOW=$((T0 + 46 * DAY + 1)) run store
  ok "있는 날이면 받는다(견줄 값)" '[ $RC = 0 ]'
}

t_apply_signal() {
  local sig pid
  mkdir "$D/slow" && printf '#!/bin/bash\n: > "%s"\nexec sleep 60\n' "$D/started" > "$D/slow/gpg" && chmod +x "$D/slow/gpg"
  : > "$D/applied"
  # 창이 닫힐 때처럼 프로세스 묶음 전체에 신호를 보낸다. set -m 이라야 묶음이 따로 생기고 INT 가 무시되지 않는다.
  set -m
  for sig in HUP INT TERM; do
    rm -f "$D/started"
    PATH="$D/slow:$PATH" bash "$HERE/db-backup-apply.sh" --remote fake --public-key "$BASE/pub.asc" > "$D/log" 2>&1 &
    pid=$!
    for _ in $(seq 1 150); do [ -e "$D/started" ] && break; sleep 0.1; done
    made=$(ls -A "$D/tmp" | wc -l)
    SECONDS=0
    kill -"$sig" -- "-$pid"
    wait "$pid" 2>/dev/null; RC=$?
    took=$SECONDS
    ok "$sig 를 받으면 바로 1 로 끝나고 임시 폴더를 지운다" '[ $made = 1 ] && [ $RC = 1 ] && [ $took -lt 15 ] && [ -z "$(ls -A "$D/tmp")" ] && [ ! -s "$D/applied" ]'
    [ $BAD = 0 ] || echo "    만든폴더=$made 코드=$RC 걸린시간=$took 남은것=$(ls -A "$D/tmp" | wc -l)"
  done
  set +m
}

t_shrink_baseline() {
  export BACKUP_SERVICES=auth
  mkdir -p "$D/disk/db-daily/auth"
  head -c 9000 /dev/zero > "$D/disk/db-daily/auth/손으로-둔-것.dump.gpg"
  staged_size 100
  run store
  ok "첫 백업과 이름이 다른 파일은 견주지 않는다" '[ $RC = 0 ]'
  old_size 1 200
  BACKUP_NOW=$((T0 + 1)) run store
  ok "꼭 절반이면 괜찮다" '[ $RC = 0 ]'
  # 달마다 첫 것으로만 남은 큰 파일은 견주지 않는다.
  local i
  rm "$D"/disk/db-daily/auth/auth-*
  for ((i = 1; i <= 13; i++)); do old_size $i 100; done
  head -c 9000 /dev/zero > "$D/disk/db-daily/auth/auth-20260801-030000.dump.gpg"
  run store
  ok "달마다 첫 것으로만 남은 큰 파일과는 견주지 않는다" '[ $RC = 0 ]'
}

t_key_expiry() {
  # gpg-agent 의 소켓 경로가 길어지지 않게 짧은 폴더를 쓴다.
  (umask 077 && mkdir "$BASE/k")
  GNUPGHOME="$BASE/k" gpg --batch --quiet --passphrase '' --quick-generate-key 'db backup dated' default default 1y 2>/dev/null
  GNUPGHOME="$BASE/k" gpg --armor --export > "$D/dated.asc"
  GNUPGHOME="$BASE/k" gpgconf --kill gpg-agent 2>/dev/null
  # 진짜 gpg 를 두 해 뒤의 시각으로 돌리면 같은 키가 만료된 키가 된다.
  mkdir "$D/later" && printf '#!/bin/bash\nexec "%s" --faked-system-time %s "$@"\n' "$(command -v gpg)" "$(($(date +%s) + 730 * DAY))" > "$D/later/gpg" && chmod +x "$D/later/gpg"
  BACKUP_PUBLIC_KEY="$D/dated.asc" run dump
  ok "기한 안이면 뜬다(견줄 값)" '[ $RC = 0 ] && [ -s "$D/calls" ]'
  rm -f "$D/calls"
  PATH="$D/later:$PATH" BACKUP_PUBLIC_KEY="$D/dated.asc" run dump
  ok "만료된 키로는 뜨지 않는다" '[ $RC = 1 ] && [ ! -e "$D/calls" ] && grep -q "기한" "$D/log"'
  : > "$D/applied"
  bash "$HERE/db-backup-apply.sh" --remote fake --public-key "$D/dated.asc" > "$D/log" 2>&1; RC=$?
  ok "기한이 있는 키는 적용하지 않는다" '[ $RC = 1 ] && [ ! -s "$D/applied" ] && grep -q "기한" "$D/log"'
}

t_retention() {
  # 날마다 백업해 온 것과 달마다의 옛 파일. 한 번에 셋씩만 지우므로 여러 번 돌려 다 정리되게 한다.
  seed 1 17
  local i m
  # 달마다 첫 파일로 셀 옛 파일: 2~9달 전의 두 개씩(3일과 20일)
  for m in 202604 202605 202606 202607 202608 202609 202610 202611; do
    printf old > "$D/disk/db-daily/auth/auth-${m}03-030000.dump.gpg"
    printf old > "$D/disk/db-daily/auth/auth-${m}20-030000.dump.gpg"
  done
  before=$(count auth)
  for ((i = 0; i < 5; i++)); do
    BACKUP_NOW=$((T0 + i)); staged auth; BACKUP_SERVICES=auth run store
    [ $i = 0 ] && first=$(count auth)
  done
  ls "$D/disk/db-daily/auth" | grep '\.gpg$' | cut -d- -f2 | sort -u > "$D/days"
  ok "한 번에 셋까지만 지운다" '[ $first = $((before + 1 - 3)) ]'
  ok "최근 14일이 남는다" '[ "$(tail -n 14 "$D/days" | head -n 1)" = "$(kst $((T0 - 13 * DAY)) | cut -d- -f1)" ]'
  ok "여섯 달의 첫 파일이 남는다" '[ "$(head -n -14 "$D/days" | tr "\n" " ")" = "20260803 20260903 20261003 20261103 $(kst $((T0 - 17 * DAY)) | cut -d- -f1) 20270101 " ]'
}

t_odd_files_and_clock() {
  seed 1 20
  before=$(count auth)
  printf keep > "$D/disk/db-daily/auth/손으로-둔-것.txt"
  printf keep > "$D/disk/db-daily/auth/auth-20269999-030000.dump.gpg"
  staged auth
  BACKUP_SERVICES=auth BACKUP_NOW=$((T0 - 400 * DAY)) run store
  ok "시계가 뒤처졌으면 지우지 않는다" '[ $RC = 0 ] && [ "$(count auth)" = $((before + 2)) ] && grep -q 시계 "$D/log"'
  BACKUP_SERVICES=auth BACKUP_NOW=$((T0 + 3000 * DAY)) run store
  ok "시계가 크게 앞서도 셋까지만 지운다" '[ $RC = 0 ] && [ "$(count auth)" = $((before + 3 - 3)) ]'
  ok "이름이 뜻밖인 파일은 그대로 둔다" '[ -e "$D/disk/db-daily/auth/손으로-둔-것.txt" ] && [ -e "$D/disk/db-daily/auth/auth-20269999-030000.dump.gpg" ]'
}

t_service_list() {
  # 02-configmaps.yaml 에 DB 가 있는 서비스는 스크립트, 매니페스트, 적용 스크립트에 모두 있어야 한다.
  want=$(tr -d '\r' < "$HERE/02-configmaps.yaml" | awk '/^  name: /{n=$2} /^  (DB_URL|SPRING_DATASOURCE_URL):/{sub(/^myworld-/,"",n); sub(/-config$/,"",n); print n}' | sort | tr '\n' ' ')
  got=$(sed -n 's/^SERVICES="${BACKUP_SERVICES:-\(.*\)}"$/\1/p' "$SCRIPT" | tr ' ' '\n' | sort | tr '\n' ' ')
  app=$(sed -n 's/^SERVICES=(\(.*\))$/\1/p' "$HERE/db-backup-apply.sh" | tr ' ' '\n' | sort | tr '\n' ' ')
  man=$(tr -d '\r' < "$HERE/36-db-backup.yaml" | sed -n 's/.*name: \([A-Z]*\)_DB_URL$/\1/p' | tr 'A-Z' 'a-z' | sort | tr '\n' ' ')
  ok "DB 가 있는 서비스가 모두 백업된다" '[ -n "$want" ] && [ "$want" = "$got" ] && [ "$want" = "$app" ] && [ "$want" = "$man" ]'
}

t_apply() {
  local s
  for s in portfolio invest plan blog yuunnmy notify; do echo "myworld-$s-config postgres://10.0.0.9:15432/x"; done > "$D/config"
  echo "myworld-auth-config jdbc:postgresql://10.0.0.9:15432/x" >> "$D/config"
  apply() { : > "$D/applied"; bash "$HERE/db-backup-apply.sh" --remote fake "$@" > "$D/log" 2>&1; RC=$?; }
  apply
  ok "공개키가 없으면 적용하지 않는다" '[ $RC = 1 ] && [ ! -s "$D/applied" ]'
  apply --public-key "$BASE/sec.asc"
  ok "푸는 키가 든 파일은 거절한다" '[ $RC = 1 ] && [ ! -s "$D/applied" ]'
  apply --public-key "$BASE/pub.asc"
  ok "공개키, 스크립트, 매니페스트를 적용한다" '[ $RC = 0 ] && grep -q "BEGIN PGP PUBLIC KEY" "$D/applied" && grep -q "kind: CronJob" "$D/applied"'
  ok "DB 주소와 포트를 바꿔 넣고 자리 이름이 남지 않는다" 'grep -q "cidr: 10.0.0.9/32" "$D/applied" && grep -q "port: 15432" "$D/applied" && ! grep -qE "(cidr|port): HOST_" "$D/applied"'
  ok "주소를 화면에 찍지 않는다" '! grep -q "10\.0\.0" "$D/log"'
  # 읽지 못하는 설정이 든 gpg 폴더: 이 폴더를 쓰면 gpg 가 실패한다.
  (umask 077 && mkdir "$D/broken") && echo 'no-such-option' > "$D/broken/gpg.conf"
  GNUPGHOME="$D/broken" apply --public-key "$BASE/pub.asc"
  ok "기본 gpg 폴더의 설정에 기대지 않는다" '! GNUPGHOME="$D/broken" gpg --batch --show-keys "$BASE/pub.asc" >/dev/null 2>&1 && [ $RC = 0 ]'
  mkdir "$D/slow" && printf '#!/bin/bash\nexec sleep 60\n' > "$D/slow/gpg" && chmod +x "$D/slow/gpg"
  PATH="$D/slow:$PATH" GPG_TIMEOUT=1 apply --public-key "$BASE/pub.asc"
  ok "gpg 가 멈추면 기다리지 않고 실패한다" '[ $RC = 1 ] && [ ! -s "$D/applied" ] && grep -q "끝나지 않아" "$D/log"'
  ok "gpg 의 임시 폴더를 지운다" '[ -z "$(ls -A "$D/tmp")" ]'
  FAKE_KEY_FOUND=configmap/myworld-db-backup-public-key apply
  ok "공개키가 있으면 그대로 두고 나머지를 적용한다" '[ $RC = 0 ] && ! grep -q "BEGIN PGP" "$D/applied"'
  sed -i 's/^\(myworld-blog-config .*\)10.0.0.9/\110.0.0.8/' "$D/config"
  FAKE_KEY_FOUND=configmap/myworld-db-backup-public-key apply
  ok "DB 가 여러 곳이면 멈춘다" '[ $RC = 1 ] && [ ! -s "$D/applied" ]'
}

"t_$NAME"
exit $BAD
