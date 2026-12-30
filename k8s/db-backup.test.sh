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
db=${!#}
printf '%s\n' "$*" >> "$FAKE_LOG"
[ "${PGPASSWORD:-}" = "pw-$db" ] || { echo 'connection to server at "10.0.0.9" failed: authentication failed' >&2; exit 1; }
mode="FAKE_$db"
case "${!mode:-ok}" in
  denied) printf 'PARTIAL'; echo 'pg_dump: error: permission denied for table secret_table' >&2; exit 1 ;;
  garbage) printf 'not a dump' ;;
  empty) printf 'DUMP\n' ;;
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
BAD=0
ok() { if eval "$2"; then echo "  ✓ $NAME: $1"; else echo "  ✗ $NAME: $1"; BAD=1; fi; }
run() { bash "$SCRIPT" "$@" > "$D/log" 2>&1; RC=$?; }
kst() { date -u -d "@$(($1 + 32400))" +%Y%m%d-%H%M%S; }
count() { ls "$D/disk/db-daily/$1" 2>/dev/null | grep -c '\.dump\.gpg$'; }
# 덤프 단계를 건너뛰고 잠긴 파일이 있는 것처럼 만든다.
staged() {
  local s
  for s in "$@"; do
    printf 'locked %s %s' "$s" "$BACKUP_NOW" > "$D/stage/$s.dump.gpg"
    echo "ok $(stat -c %s "$D/stage/$s.dump.gpg") $(sha256sum < "$D/stage/$s.dump.gpg" | cut -d' ' -f1)" > "$D/stage/$s.result"
  done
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
  ok "로그에 주소·계정·DB 이름이 없다" '! grep -qE "10\.0|u1|db_auth|pw-" "$D/log"'
  ok "임시 폴더를 비웠다" '[ -z "$(ls -A "$D/tmp")" ]'
  run store
  ok "store 가 성공한다" '[ $RC = 0 ] && grep -q "DB 백업 성공" "$D/log"'
  f="$D/disk/db-daily/auth/auth-$(kst $T0).dump.gpg"
  ok "한국 시각의 이름으로 둔다" '[ -s "$f" ] && [ "$(count auth)" = 1 ]'
  ok "해시 파일이 맞는다" '(cd "${f%/*}" && sha256sum -c --quiet "${f##*/}.sha256")'
  ok "푸는 키로 풀면 뜬 것과 같다" 'GNUPGHOME="$BASE/home" gpg --batch --quiet --decrypt "$f" 2>/dev/null | grep -q "rows of db_auth"'
  ok "잠금과 받던 파일이 남지 않는다" '[ ! -e "$D/disk/db-daily/state/lock" ] && [ ! -e "${f%/*}/.incoming" ]'
  ok "성공 기록을 남긴다" '[ -s "$D/disk/db-daily/state/last-success" ]'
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
}

t_lock() {
  staged auth plan
  mkdir -p "$D/disk/db-daily/state/lock" "$D/disk/state/lock"
  echo $((T0 - 60)) > "$D/disk/db-daily/state/lock/started"
  run store
  ok "다른 실행의 잠금이 있으면 멈추고 잠금을 두고 간다" '[ $RC = 1 ] && [ "$(count auth)" = 0 ] && [ -e "$D/disk/db-daily/state/lock/started" ]'
  echo $((T0 - 9000)) > "$D/disk/db-daily/state/lock/started"
  run store
  ok "오래된 잠금은 푼다" '[ $RC = 0 ] && [ "$(count auth)" = 1 ]'
  ok "사진 백업의 잠금은 보지도 지우지도 않는다" '[ -d "$D/disk/state/lock" ]'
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
