#!/bin/bash
# ==========================================================================
# [myworld] 서비스 DB 를 매일 떠서 잠근 뒤 서버의 둘째 디스크에 둔다 (T-166)
#
# CronJob myworld-db-backup(k8s/36-db-backup.yaml)이 하루 한 번 dump 와 store 를 차례로 돌린다. 이 파일은 ConfigMap
# myworld-db-backup-script 로 파드에 실린다(k8s/db-backup-apply.sh 가 만든다). 절차와 되살리기는
# myworld-deploy 스킬의 "DB 백업" 절에 있다.
# PostgreSQL 공식 이미지(postgres:14-bookworm) 안에서 돈다. pg_dump, pg_restore, gpg 가 모두 그 이미지에 있다.
#
# 명령:
#   dump     (initContainer, root 아님) 서비스마다 pg_dump -Fc 를 떠서 공개키로 잠가 파드의 임시 폴더에 둔다.
#            둘째 디스크는 보지 못한다. 실패한 서비스가 있어도 0 으로 끝나고 결과를 서비스마다 적는다.
#   store    (uid 0, capability 없음) 잠긴 파일만 둘째 디스크로 옮기고 오래된 것을 정리한다.
#            DB 접속 값과 잠그지 않은 덤프는 보지 못한다. 하나라도 실패했으면 끝에 1 로 끝난다.
#
# 백업 폴더(BACKUP_ROOT, 파드에서는 /backup = 둘째 디스크의 myworld-backup) 안에서 db-daily/ 에만 쓴다:
#   db-daily/<서비스>/<서비스>-YYYYMMDD-HHMMSS.dump.gpg          잠긴 덤프. 이름의 시각은 한국 시각이다
#   db-daily/<서비스>/<서비스>-YYYYMMDD-HHMMSS.dump.gpg.sha256   그 해시(sha256sum -c 로 본다)
#   db-daily/<서비스>/.incoming                                 받는 중인 파일. 해시가 맞으면 위 이름으로 바꾼다
#   db-daily/state/                                              last-success, last-failure, history.log, lock(파일 잠금)
# 사진 백업(k8s/minio-backup.sh)과 함께 쓰는 것은 표식 파일 .myworld-backup-disk 하나이고 읽기만 한다. 잠금은 따로 둔다:
# 두 백업은 쓰는 폴더가 겹치지 않으므로 서로 기다릴 까닭이 없다.
#
# 지키는 것:
#   - 잠그지 않은 덤프는 파일로 만들지 않는다. pg_dump 의 출력이 파이프로 gpg 에 들어가고, 같은 흐름을 pg_restore 가
#     읽어 본다(목차 --list 와 처음부터 끝까지). 어느 하나라도 실패하면 그 서비스는 실패다.
#   - pg_dump 가 읽지 못하는 표나 시퀀스가 있으면 pg_dump 가 실패하고, 그 서비스는 실패로 센다. 표가 하나도 없어도 실패다.
#   - 신호를 듣지 않는 외부 프로그램을 끝없이 기다리지 않는다. 서비스 하나를 뜨고 잠그고 읽어 보는 일은 모두 뒤에서 돌고,
#     본 흐름은 끝났다는 표시를 정한 시간까지만 기다린다. 넘기면 "시간 초과"로 적고 다음 서비스로 간다. 뒤의 것은 임시 이름
#     (<서비스>.partial)으로만 쓰고, 제시간에 끝난 것만 본 흐름이 이름을 바꾼다. 늦게 끝난 것은 store 에 넘어가지 않는다.
#     남은 프로세스는 컨테이너가 끝날 때 함께 사라진다.
#   - 비밀번호는 환경 변수로만 넘긴다. 로그에는 서비스 이름, 크기, 걸린 시간, 성공 여부와 실패한 단계만 있다.
#   - 표식 파일이 없으면 디스크에 아무것도 쓰지 않는다. 심볼릭 링크는 따라가지 않는다.
#   - 남기는 것: 서비스마다 최근 KEEP_DAYS 일치와, 최근 KEEP_MONTHS 달의 달마다 첫 파일.
#     나이가 아니라 남아 있는 날의 수로 센다. 그래서 시계가 틀려도, 오래 쉬었다 돌아도 옛것이 한꺼번에 지워지지 않는다.
#     그 서비스의 새 백업이 성공했을 때만 지우고, 한 번에 MAX_PRUNE 개까지만 지운다. 방금 쓴 것보다 뒤 날짜의
#     파일이 있으면(시계가 앞서 있었거나 지금 뒤처졌다) 지우지 않는다. 이름이 이 꼴이 아닌 파일은 세지도 지우지도 않는다.
#
#   - 새 덤프가 남아 있는 하루치 백업 가운데 가장 큰 것의 절반보다 작으면(표는 있는데 줄이 사라진 DB 일 수 있다) 새 파일은
#     두되 그 서비스의 옛것을 하나도 지우지 않고 실패로 끝난다. 달마다 첫 것으로만 남은 파일과는 견주지 않는다.
#     정말로 줄어든 것이면 BACKUP_ACCEPT_SMALLER="plan=20270103" 처럼 작아진 첫 날을 적는다(여럿이면 빈칸으로 잇는다).
#     없는 날이나 내일(한국 시각)보다 뒤의 날은 쓰지 않는다. 그 날보다 앞의 백업과는 견주지 않는다. 그 뒤에 또 작아지는 것은 계속 잡으므로 지우는 것을 잊어도 된다.
#   - 어느 키로 잠갔는지 공개키의 지문을 로그와 기록에 적는다.
#
# 환경 변수: <서비스>_DB_URL, <서비스>_DB_USERNAME, <서비스>_DB_PASSWORD (dump), BACKUP_ACCEPT_SMALLER (store).
# BACKUP_ROOT, BACKUP_STAGE_DIR, BACKUP_PUBLIC_KEY, BACKUP_NOW(초), BACKUP_SERVICES, DB_WAIT_SECONDS, DUMP_TIMEOUT 은 시험할 때만 바꾼다.
# ==========================================================================
set -euo pipefail
export LC_ALL=C
shopt -s nullglob

SERVICES="${BACKUP_SERVICES:-auth portfolio invest plan blog yuunnmy notify}"
KEEP_DAYS=14
KEEP_MONTHS=6
MAX_PRUNE=3
MARKER=".myworld-backup-disk"

ROOT="${BACKUP_ROOT:-/backup}"
DAILY="$ROOT/db-daily"
STAGE="${BACKUP_STAGE_DIR:-/staging}"
PUBLIC_KEY="${BACKUP_PUBLIC_KEY:-/key/backup.pub.asc}"
# 새 파드에 NetworkPolicy 가 듣기까지 몇 초 걸릴 수 있어, 시작하고 이만큼은 DB 가 답할 때까지 기다린다.
DB_WAIT_SECONDS="${DB_WAIT_SECONDS:-60}"
# 서비스 하나를 기다리는 시간의 상한. DB 가 답하기를 기다리는 시간의 남은 몫만 여기에 더해진다.
# 모두 멈춰도 7 x 480 + 60 = 3420초라 Job 의 activeDeadlineSeconds(4200)까지 780초가 남고, 그 안에 파드가 뜨고 store 가 돈다.
# 실패한 Job 을 한 번 더 할 때 4200초를 넘기면 거기서 끊긴다. 첫 실행이 둔 것은 그대로다.
DUMP_TIMEOUT="${DUMP_TIMEOUT:-480}"
NOW=""
WORK=""
KEY_FPR=""
declare -A ACCEPT=()
PROBLEMS=""

say() { printf '%s\n' "$*"; }
die() { printf '실패: %s\n' "$*" >&2; exit 1; }
problem() {
  PROBLEMS="${PROBLEMS:+$PROBLEMS; }$*"
  say "  ✗ $*"
}

need_tools() {
  local tool
  for tool in "$@"; do
    command -v "$tool" >/dev/null 2>&1 || die "필요한 도구가 없다: $tool"
  done
}

cleanup() {
  trap '' INT TERM HUP PIPE
  # 남은 덤프가 쓰고 있어 다 지우지 못해도 종료 코드를 바꾸지 않는다. dump 가 실패로 끝나면 store 가 돌지 못한다.
  if [ -n "$WORK" ]; then rm -rf "$WORK" 2>/dev/null || true; fi
}

sha_of() {
  local sum rest
  read -r sum rest < <(sha256sum < "$1") && say "$sum"
}

# ---- dump ----------------------------------------------------------------

# jdbc:postgresql://호스트:포트/DB 와 postgres://호스트:포트/DB 를 U_HOST, U_PORT, U_DB, U_SSLMODE 로 푼다.
# 주소 안의 계정(user:pw@)은 받지 않는다. 뒤의 ?옵션 가운데 sslmode 만 쓴다.
parse_url() {
  local re='^(jdbc:postgresql|postgres|postgresql)://([A-Za-z0-9.-]+)(:([0-9]{1,5}))?/([A-Za-z0-9_-]+)(\?(.*))?$'
  local re_ssl='&sslmode=([a-z-]+)' options
  [[ $1 =~ $re ]] || return 1
  U_HOST=${BASH_REMATCH[2]}
  U_PORT=${BASH_REMATCH[4]:-5432}
  U_DB=${BASH_REMATCH[5]}
  U_SSLMODE=prefer
  options="&${BASH_REMATCH[7]:-}"
  if [[ $options =~ $re_ssl ]]; then U_SSLMODE=${BASH_REMATCH[1]}; fi
}

# 공개키 파일을 본다: 공개키 하나, 푸는 키 없음, 잠글 수 있고 기한이 지나지 않은 것. KEY_FPR 에 지문을 담는다.
check_key() {
  local info type validity f10 caps rest pubs=0 usable=""
  [ -s "$PUBLIC_KEY" ] || die "공개키가 없다(ConfigMap myworld-db-backup-public-key)."
  if grep -q 'PRIVATE KEY' "$PUBLIC_KEY"; then die "공개키 자리에 푸는 키가 들어 있다. 아무것도 뜨지 않았다. 그 키는 버리고 새로 만든다."; fi
  info=$(gpg --batch --show-keys --with-colons "$PUBLIC_KEY" 2>/dev/null) || die "공개키를 읽지 못했다."
  while IFS=: read -r type validity _ _ _ _ _ _ _ f10 _ caps rest; do
    case "$type" in
      sec) die "공개키 자리에 푸는 키가 들어 있다. 아무것도 뜨지 않았다. 그 키는 버리고 새로 만든다." ;;
      pub)
        pubs=$((pubs + 1))
        if [[ $caps == *E* && $validity != [erdi] ]]; then usable="y"; fi
        ;;
      fpr) KEY_FPR=${KEY_FPR:-$f10} ;;  # 첫 지문이 주 키의 것이다(gpg --fingerprint 가 보여 주는 것)
    esac
  done <<< "$info"
  [ "$pubs" = 1 ] || die "공개키 파일에 키가 하나가 아니다."
  [ -n "$usable" ] || die "공개키로 잠글 수 없다(기한이 지났거나 잠그기용이 아니다)."
}

# pg_dump 의 오류 글은 로그에 옮기지 않고(주소, 계정, 표 이름이 들어 있다) 갈래만 말한다.
dump_reason() {
  if grep -qiE 'permission denied|row-level security' "$1"; then say "읽을 권한이 없는 것이 있다"
  elif grep -qi 'server version mismatch' "$1"; then say "pg_dump 가 서버보다 낮은 버전"
  elif grep -qiE 'connection to server|could not connect|authentication failed|could not translate' "$1"; then say "접속 실패"
  else say "그 밖"
  fi
}

# 서비스 $1 을 떠서 $3 에 잠근다. $2 는 이 서비스의 임시 폴더다. 뒤에서 돈다(dump_with_limit).
# D_LINE 에 "ok <바이트> <sha256>" 또는 "failed <까닭>" 을 담는다.
dump_one() {
  local w=$2 out=$3 up=${1^^} url user password tables list_pid full_pid list_rc full_rc
  local -a rc
  local v_url="${up}_DB_URL" v_user="${up}_DB_USERNAME" v_password="${up}_DB_PASSWORD"
  url=${!v_url:-} user=${!v_user:-} password=${!v_password:-}
  D_LINE="failed 접속 정보가 없다(ConfigMap 이나 Secret)"
  if [ -z "$url" ] || [ -z "$user" ] || [ -z "$password" ]; then return 0; fi
  D_LINE="failed 접속 주소를 읽지 못했다"
  parse_url "$url" || return 0
  while ! pg_isready -q -h "$U_HOST" -p "$U_PORT" -t 3 >/dev/null 2>&1; do
    if [ "$SECONDS" -ge "$DB_WAIT_SECONDS" ]; then D_LINE="failed 뜨기: DB 가 답하지 않는다"; return 0; fi
    sleep 2
  done

  D_LINE="failed 임시 폴더에 쓰지 못했다"
  mkfifo "$w/list.pipe" "$w/full.pipe" || return 0
  pg_restore --list < "$w/list.pipe" > "$w/list" 2>/dev/null &
  list_pid=$!
  pg_restore -f /dev/null < "$w/full.pipe" >/dev/null 2>&1 &
  full_pid=$!
  # 끊긴 접속은 keepalives 와 tcp_user_timeout 으로 1분쯤 안에 알아챈다. 이 둘은 환경 변수로 줄 수 없어 접속 글에 적는다.
  PGPASSWORD="$password" PGSSLMODE="$U_SSLMODE" PGCONNECT_TIMEOUT=10 PGAPPNAME=myworld-db-backup \
    pg_dump -Fc --no-password --lock-wait-timeout=60000 \
    -h "$U_HOST" -p "$U_PORT" -U "$user" \
    -d "dbname=$U_DB keepalives=1 keepalives_idle=30 keepalives_interval=10 keepalives_count=3 tcp_user_timeout=60000" 2> "$w/err" \
    | tee -p "$w/list.pipe" "$w/full.pipe" \
    | gpg --batch --no-autostart --trust-model always --recipient-file "$PUBLIC_KEY" \
      --cipher-algo AES256 --compress-algo none --output - --encrypt > "$out" 2>/dev/null
  rc=("${PIPESTATUS[@]}")
  wait "$list_pid"; list_rc=$?
  wait "$full_pid"; full_rc=$?
  tables=$(grep -c ' TABLE DATA ' "$w/list" || true)
  if [ "${rc[0]}" != 0 ]; then D_LINE="failed 뜨기: $(dump_reason "$w/err")"
  elif [ "${rc[2]}" != 0 ] || [ ! -s "$out" ]; then D_LINE="failed 잠그기"
  elif [ "${rc[1]}" != 0 ] || [ "$list_rc" != 0 ] || [ "$full_rc" != 0 ]; then D_LINE="failed 읽어 보기: pg_restore 가 덤프를 읽지 못했다"
  elif [ "$tables" = 0 ]; then D_LINE="failed 읽어 보기: 덤프에 표가 하나도 없다"
  else D_LINE="ok $(stat -c %s -- "$out") $(sha_of "$out")"
  fi
}

# dump_one 을 뒤에서 돌리고 끝났다는 표시($w/done)를 상한까지만 기다린다. wait 는 쓰지 않는다: 끊기지 않는 프로그램을 함께 기다리게 된다.
dump_with_limit() {
  local svc=$1 w="$WORK/$1" part="$STAGE/$1.partial" pid limit=$((SECONDS + DUMP_TIMEOUT))
  if [ "$SECONDS" -lt "$DB_WAIT_SECONDS" ]; then limit=$((limit + DB_WAIT_SECONDS - SECONDS)); fi
  D_LINE="failed 임시 폴더에 쓰지 못했다"
  mkdir "$w" || return 0
  # set -m 이라야 뒤의 것이 제 프로세스 묶음을 가져 한꺼번에 끊어 볼 수 있다. 출력을 물려주지 않아 남아도 로그를 붙잡지 않는다.
  set -m
  (
    set +e
    dump_one "$svc" "$w" "$part"
    say "$D_LINE" > "$w/done.tmp" && mv "$w/done.tmp" "$w/done"
  ) < /dev/null > /dev/null 2>&1 &
  pid=$!
  disown "$pid"
  set +m
  D_LINE=""
  while [ -z "$D_LINE" ]; do
    if [ "$SECONDS" -ge "$limit" ]; then
      D_LINE="failed 뜨기: 시간 초과"
      # 끊어 볼 뿐이다. 듣지 않아도 다음으로 간다.
      kill -KILL -- "-$pid" 2>/dev/null || true
    elif [ -e "$w/done" ]; then IFS= read -r D_LINE < "$w/done" || true
    elif [ ! -d "/proc/$pid" ] && [ ! -e "$w/done" ]; then D_LINE="failed 뜨기: 도중에 죽었다"
    else sleep 0.2
    fi
  done
  if [[ $D_LINE == ok* ]] && ! mv -f "$part" "$STAGE/$svc.dump.gpg"; then D_LINE="failed 임시 폴더에 쓰지 못했다"; fi
  # 폴더가 없어지면 아직 시작하지 못한 뒤의 단계도 나아가지 못한다.
  rm -rf "$w" "$part" 2>/dev/null || true
}

cmd_dump() {
  local svc started status size rest
  need_tools pg_dump pg_restore pg_isready gpg tee mkfifo mktemp stat sha256sum grep
  umask 022
  [ -d "$STAGE" ] || die "임시 폴더가 없다."
  rm -f "$STAGE"/*.dump.gpg "$STAGE"/*.partial "$STAGE"/*.result "$STAGE/key.fpr"
  WORK=$(mktemp -d "${TMPDIR:-/tmp}/db-backup.XXXXXX") || die "임시 폴더를 만들지 못했다."
  trap cleanup EXIT
  trap 'exit 1' INT TERM HUP
  GNUPGHOME="$WORK/gnupg"
  export GNUPGHOME
  (umask 077 && mkdir "$GNUPGHOME") || die "임시 폴더를 만들지 못했다."
  check_key
  say "$KEY_FPR" > "$STAGE/key.fpr"
  say "== DB 덤프 (키 지문 $KEY_FPR)"
  for svc in $SERVICES; do
    started=$SECONDS
    dump_with_limit "$svc"
    say "$D_LINE" > "$STAGE/$svc.result"
    read -r status size rest <<< "$D_LINE"
    if [ "$status" = ok ]; then
      say "  $svc 성공 크기=${size}B 걸린시간=$((SECONDS - started))초"
    else
      say "  ✗ $svc 실패 (${D_LINE#failed }) 걸린시간=$((SECONDS - started))초"
    fi
  done
}

# ---- store ---------------------------------------------------------------

preflight() {
  local d svc
  need_tools stat sha256sum cp mv rm mkdir sync date flock
  NOW="${BACKUP_NOW:-$(date +%s)}"
  [[ $NOW =~ ^[1-9][0-9]{0,11}$ ]] || die "시각을 읽지 못했다. 아무것도 쓰지 않았다."
  [ -d "$ROOT" ] || die "백업 폴더가 없다. 둘째 디스크가 마운트되지 않았다. 아무것도 쓰지 않았다."
  if [ ! -f "$ROOT/$MARKER" ] || [ -L "$ROOT/$MARKER" ]; then
    die "표식 파일 $MARKER 이 백업 폴더에 없다. 둘째 디스크가 아닌 곳일 수 있다. 아무것도 쓰지 않았다."
  fi
  for d in "$DAILY" "$DAILY/state" "$DAILY/state/history.log" "$DAILY/state/lock"; do
    if [ -L "$d" ]; then die "백업 폴더의 ${d#"$ROOT"/} 자리에 심볼릭 링크가 있다. 아무것도 쓰지 않았다."; fi
  done
  for svc in $SERVICES; do
    if [ -L "$DAILY/$svc" ]; then die "백업 폴더의 db-daily/$svc 자리에 심볼릭 링크가 있다. 아무것도 쓰지 않았다."; fi
  done
}

# 두 실행이 db-daily 를 함께 고치지 않게 한다. 커널의 파일 잠금(flock)이라 실행이 어떻게 죽어도 그 순간 풀린다:
# 시각도 PID 도 보지 않으므로 강제로 죽은 뒤의 재시도나 틀어진 시계에 막히지 않는다. 잠금 파일은 지우지 않고 둔다.
# 같은 서버의 파드끼리만 듣는다. 둘째 디스크가 그 서버에 붙은 hostPath 라 다른 서버에서는 쓸 수 없다.
take_lock() {
  local rc=0
  mkdir -p "$DAILY/state" 2>/dev/null || die "백업 폴더에 쓰지 못했다."
  { exec 9>> "$DAILY/state/lock"; } 2>/dev/null || die "백업 폴더에 쓰지 못했다."
  flock -n -E 75 9 2>/dev/null || rc=$?
  case "$rc" in
    0) ;;
    75) die "다른 DB 백업 실행이 돌고 있다(잠금 db-daily/state/lock). 끝난 뒤 다시 돌린다." ;;
    *) die "이 디스크에서 파일 잠금을 쓰지 못했다. 아무것도 두지 않았다." ;;
  esac
}

# 잠긴 파일 하나를 둘째 디스크에 둔다. 다른 이름으로 쓰고, 디스크까지 내려 쓴 뒤 해시를 다시 보고 이름을 바꾼다.
store_one() {
  local svc=$1 name=$2 line="" status size sha rest dir="$DAILY/$1"
  local from="$STAGE/$svc.dump.gpg" tmp="$dir/.incoming" dest="$dir/$name"
  if [ -f "$STAGE/$svc.result" ]; then IFS= read -r line < "$STAGE/$svc.result" || true; fi
  read -r status size sha rest <<< "$line"
  if [ "$status" != ok ]; then
    line=${line#failed }
    problem "$svc: ${line:-덤프 단계의 결과가 없다}"
    return 1
  fi
  if [[ ! $size =~ ^[1-9][0-9]*$ || ! $sha =~ ^[0-9a-f]{64}$ || ! -f $from ]]; then problem "$svc: 덤프 단계의 결과가 뜻밖이다"; return 1; fi
  mkdir -p "$dir" 2>/dev/null || { problem "$svc: 백업 폴더에 쓰지 못했다"; return 1; }
  if [ -e "$dest" ] || [ -L "$dest" ]; then problem "$svc: 같은 이름의 백업이 이미 있다"; return 1; fi
  rm -f "$tmp" "$tmp.sha256"
  if cp -- "$from" "$tmp" 2>/dev/null && sync "$tmp" 2>/dev/null \
    && [ "$(stat -c %s -- "$tmp")" = "$size" ] && [ "$(sha_of "$tmp")" = "$sha" ] \
    && printf '%s  %s\n' "$sha" "$name" > "$tmp.sha256" && sync "$tmp.sha256" 2>/dev/null \
    && mv -f "$tmp.sha256" "$dest.sha256" 2>/dev/null && mv -f "$tmp" "$dest" 2>/dev/null; then
    S_SIZE=$size
    return 0
  fi
  rm -f "$tmp" "$tmp.sha256" "$dest.sha256" 2>/dev/null || true
  problem "$svc: 둘째 디스크에 쓰지 못했거나 쓴 것이 원본과 다르다"
  return 1
}

# BACKUP_ACCEPT_SMALLER 를 읽어 ACCEPT[서비스] 에 날(YYYYMMDD)을 담는다. 쓸 수 없는 것은 주의를 찍고 담지 않는다.
# 내일(한국 시각)보다 뒤의 날은 받지 않는다: 그 날이 올 때까지 어떤 백업과도 견주지 않게 되어 크기 확인이 꺼진다.
read_accept() {
  local item svc day tomorrow
  tomorrow=$(date -u -d "@$((NOW + 32400 + 86400))" +%Y%m%d) || die "시각을 풀지 못했다."
  for item in ${BACKUP_ACCEPT_SMALLER:-}; do
    if [[ ! $item =~ ^([a-z]+)=(20[0-9]{6})$ ]] || [[ " $SERVICES " != *" ${BASH_REMATCH[1]} "* ]]; then
      say "  주의: BACKUP_ACCEPT_SMALLER 에 <서비스>=YYYYMMDD 꼴이 아니거나 모르는 서비스인 것이 있다. 그것은 쓰지 않는다."
      continue
    fi
    svc=${BASH_REMATCH[1]} day=${BASH_REMATCH[2]}
    if [[ $day > $tomorrow ]] || [ "$(date -u -d "$day" +%Y%m%d 2>/dev/null)" != "$day" ]; then
      say "  주의: $svc: BACKUP_ACCEPT_SMALLER 의 날 $day 은 없는 날이거나 내일보다 뒤다. 쓰지 않고 크기를 그대로 견준다."
      continue
    fi
    ACCEPT[$svc]=$day
  done
}

# 서비스 $1 의 옛 백업을 정리한다. $2 = 방금 쓴 파일. P_KEPT(남은 수), P_GONE(지운 수)을 채운다.
prune() {
  local svc=$1 new=$2 dir="$DAILY/$1" path name day month prev="" odd=0 i kept_days=0 size biggest=0 ignored=0
  local re="^$1-(20[2-9][0-9](0[1-9]|1[0-2]))(0[1-9]|[12][0-9]|3[01])-[0-9]{6}\.dump\.gpg$"
  local -a files=() days=() firsts=() doomed=() sizes=()
  local -A keep_day=() keep_file=()
  local accept=${ACCEPT[$1]:-}
  P_KEPT=0 P_GONE=0
  # LC_ALL=C 의 글자 순서가 곧 시각 순서다.
  for path in "$dir"/*; do
    name=${path##*/}
    if [[ $name == *.sha256 && ${name%.sha256} =~ $re ]]; then continue; fi
    if [[ ! $name =~ $re ]] || [ -L "$path" ] || [ ! -f "$path" ] || [ ! -s "$path" ]; then odd=$((odd + 1)); continue; fi
    files+=("$name")
    month=${BASH_REMATCH[1]}
    day=$month${BASH_REMATCH[3]}
    if [ "$day" != "$prev" ]; then
      if [ "$month" != "${prev:0:6}" ]; then firsts+=("$name"); fi
      days+=("$day")
      prev=$day
    fi
  done
  P_KEPT=${#files[@]}
  if [ "$odd" != 0 ]; then say "  주의: $svc: 이름이나 모양이 뜻밖인 파일이 $odd 개다. 세지 않고 지우지 않았다."; fi
  if [ "$P_KEPT" = 0 ]; then problem "$svc: 방금 쓴 백업이 보이지 않는다"; return 1; fi
  i=$((${#days[@]} - KEEP_DAYS))
  for ((i = i > 0 ? i : 0; i < ${#days[@]}; i++)); do keep_day[${days[i]}]=y; done
  i=$((${#firsts[@]} - KEEP_MONTHS))
  for ((i = i > 0 ? i : 0; i < ${#firsts[@]}; i++)); do keep_file[${firsts[i]}]=y; done
  mapfile -t sizes < <(cd "$dir" && stat -c %s -- "${files[@]}" 2>/dev/null)
  if [ "${#sizes[@]}" != "$P_KEPT" ]; then problem "$svc: 백업의 크기를 읽지 못했다. 옛것을 지우지 않았다"; return 1; fi
  for ((i = 0; i < P_KEPT; i++)); do
    name=${files[i]} size=${sizes[i]}
    day=${name#"$svc"-}
    day=${day%%-*}
    if [ -z "${keep_day[$day]:-}" ]; then
      if [ -n "${keep_file[$name]:-}" ]; then continue; fi
      doomed+=("$name")
    fi
    if [ "$name" = "$new" ]; then continue; fi
    if [ -n "$accept" ] && [[ $day < $accept ]]; then
      if [ "$size" -gt "$ignored" ]; then ignored=$size; fi
    elif [ "$size" -gt "$biggest" ]; then biggest=$size
    fi
  done
  if [ $((S_SIZE * 2)) -lt "$biggest" ]; then
    problem "$svc: 새 백업(${S_SIZE}B)이 남아 있는 것 가운데 가장 큰 것(${biggest}B)의 절반보다 작다. 새것은 두었고 옛것은 지우지 않았다"
    return 1
  fi
  if [ $((S_SIZE * 2)) -lt "$ignored" ]; then
    say "  주의: $svc: 새 백업(${S_SIZE}B)이 $accept 앞의 것(${ignored}B)의 절반보다 작다. BACKUP_ACCEPT_SMALLER 에 적혀 있어 받아들인다."
  fi
  if [ "${files[P_KEPT - 1]}" != "$new" ]; then
    say "  주의: $svc: 방금 쓴 것이 가장 뒤 날짜의 백업이 아니다(시계를 본다). 옛것을 지우지 않았다."
    return 0
  fi
  if [ "${#days[@]}" -le "$KEEP_DAYS" ]; then return 0; fi
  # 지우기 전에 남을 날을 디스크에서 다시 센다. 모자라면 아무것도 지우지 않는다.
  for day in "${!keep_day[@]}"; do
    for path in "$dir/$svc-$day"-*.dump.gpg; do
      if [ -s "$path" ]; then kept_days=$((kept_days + 1)); break; fi
    done
  done
  if [ "$kept_days" -lt "$KEEP_DAYS" ]; then
    problem "$svc: 지우고 남을 날이 $KEEP_DAYS 일보다 적다. 옛것을 지우지 않았다"
    return 1
  fi
  for name in "${doomed[@]:0:MAX_PRUNE}"; do
    if rm -f -- "$dir/$name" 2>/dev/null && [ ! -e "$dir/$name" ]; then
      rm -f -- "$dir/$name.sha256" 2>/dev/null || true
      P_GONE=$((P_GONE + 1))
    else
      problem "$svc: 오래된 백업을 지우지 못했다"
      return 1
    fi
  done
  P_KEPT=$((P_KEPT - P_GONE))
}

cmd_store() {
  local svc stamp started failed=0 count=0 summary="" record line
  preflight
  trap cleanup EXIT
  trap 'exit 1' INT TERM HUP PIPE
  umask 077
  take_lock
  # 이름의 시각은 한국 시각(UTC+9)이다. 시간대 자료에 기대지 않고 더해서 만든다.
  stamp=$(date -u -d "@$((NOW + 32400))" +%Y%m%d-%H%M%S) || die "시각을 풀지 못했다."
  if [ -f "$STAGE/key.fpr" ]; then IFS= read -r KEY_FPR < "$STAGE/key.fpr" || true; fi
  [[ $KEY_FPR =~ ^([0-9A-F]{40}|[0-9A-F]{64})$ ]] || die "덤프 단계가 적은 키 지문이 없다. 아무것도 두지 않았다."
  say "== 둘째 디스크에 두기 (키 지문 $KEY_FPR)"
  read_accept
  for svc in $SERVICES; do
    started=$SECONDS
    if store_one "$svc" "$svc-$stamp.dump.gpg"; then
      prune "$svc" "$svc-$stamp.dump.gpg" || failed=1
      count=$((count + 1))
      line="$svc 크기=${S_SIZE}B 남은수=$P_KEPT 지움=$P_GONE"
      say "  $line 걸린시간=$((SECONDS - started))초"
      summary="${summary:+$summary | }$line"
    else
      failed=1
    fi
  done
  if [ "$failed" != 0 ]; then
    rm -f "$DAILY/state/last-failure" 2>/dev/null || true
    say "$stamp 실패 키지문=$KEY_FPR | $PROBLEMS" > "$DAILY/state/last-failure" 2>/dev/null || true
    die "DB 백업이 끝까지 가지 못했다(둔 것 $count 개). 위 ✗ 줄을 본다. 성공 기록은 남기지 않았다."
  fi
  record="$stamp 성공 서비스=$count 키지문=$KEY_FPR | $summary"
  rm -f "$DAILY/state/last-success.tmp" \
    && say "$record" >> "$DAILY/state/history.log" \
    && say "$record" > "$DAILY/state/last-success.tmp" \
    && mv -f "$DAILY/state/last-success.tmp" "$DAILY/state/last-success" \
    || die "성공 기록을 쓰지 못했다."
  say "DB 백업 성공: $record"
}

case "${1:-}" in
  dump) cmd_dump ;;
  store) cmd_store ;;
  *) echo "쓰는 법: bash db-backup.sh dump | store" >&2; exit 2 ;;
esac
