#!/bin/bash
# ==========================================================================
# [myworld] MinIO 버킷과 DB 덤프를 서버의 둘째 디스크로 백업 (T-61b)
#
# CronJob myworld-minio-backup(k8s/34-minio-backup.yaml)이 매일 한 번 stage-dumps 와 run 을 돌린다. 이 파일은 ConfigMap
# myworld-minio-backup-script 로 파드에 실린다(k8s/minio-backup-apply.sh 가 만든다). 절차와 조심할 점은
# myworld-deploy 스킬의 "둘째 디스크 백업" 절에 있다.
#
# MinIO 이미지(cgr.dev/chainguard/minio) 안에서 돈다. 그 이미지에는 bash, GNU coreutils, mc 만 있고
# awk, find, sed, grep 이 없다. 그래서 bash 와 coreutils(stat, sort, comm, join, cut, tr, uniq, wc)만 쓴다.
#
# 명령:
#   stage-dumps            (initContainer, 서버 계정의 uid) 서버 ~/backups 의 DB 덤프를 파드 안 임시 폴더로 옮겨 둔다
#   run                    모든 버킷의 현재 객체와, 옮겨 둔 DB 덤프를 백업 폴더로 복사한다. 백업 전용 키(읽기·목록만)로 돈다
#   restore-test           지어낸 시험 객체 하나로 백업(버킷만) → 사본에서 되살리기 → sha256 비교 → 정리까지 해 본다 (관리자 자격)
#   restore <버킷> [수]    사본에 있고 버킷에 없는 객체를 버킷에 다시 올린다. 수 없이 돌리면 개수만 보여 주고,
#                          그 수를 끝에 적어 다시 돌려야 올린다. 버킷에 이미 있는 객체는 덮어쓰지 않는다 (관리자 자격)
#
# 백업 폴더(BACKUP_ROOT, 파드에서는 /backup = 둘째 디스크의 myworld-backup 폴더) 안:
#   .myworld-backup-disk              표식 파일. 주인이 디스크를 마운트할 때 만든다. 없으면 아무것도 쓰지 않고 실패한다
#   buckets/<버킷>/data/<객체 키>     원본의 현재 객체와 같은 것. 버전 보관의 지난 버전은 담지 않는다
#   buckets/<버킷>/deleted/<객체 키>  원본에서 사라진 객체. 사라진 것을 처음 본 실행에서 여기로 옮기고 30일 뒤 지운다
#   buckets/<버킷>/state/             etags.tsv(키·크기·etag), deleted.tsv(키·옮긴 시각)
#   buckets/<버킷>/tmp/               받는 중인 객체 하나. 다 받아 크기가 맞으면 data/ 로 이름을 바꾼다
#   db-dumps/                         서버 ~/backups 의 사본. 사본에서는 지우지 않는다
#   state/                            last-success, last-failure, history.log, lock/
#
# DB 덤프가 두 단계인 까닭: 덤프는 서버 계정 소유의 600 이고, 둘째 디스크는 root 만 쓸 수 있다. 백업 컨테이너는 uid 0 이지만
#   capability 를 모두 내려서 남의 600 파일을 읽지 못한다. 그래서 서버 계정의 uid 로 도는 initContainer 가 덤프를
#   파드의 emptyDir(BACKUP_STAGE_DIR)에 누구나 읽을 수 있는 모드(644, 폴더 755)로 옮겨 두고, root 컨테이너가 그것을 디스크에 쓴다.
#   emptyDir 는 이 파드만 보고 파드가 끝나면 사라진다. stage-dumps 는 실패해도 0 으로 끝나고 결과를 result 파일에 적는다:
#   그래야 덤프를 못 옮긴 날에도 버킷 백업은 돌고, run 이 끝에 실패로 끝난다(성공 기록 없음).
#
# 지키는 것:
#   - 표식 파일이 없으면 디스크에 아무것도 쓰지 않는다(디스크가 빠져 빈 폴더가 보일 때 주 디스크에 쓰지 않게).
#   - 객체 키는 이 스크립트가 검사한 뒤 직접 경로를 만든다. 빈 마디, . 와 .. 마디, / 로 시작하거나 끝나는 키, 역슬래시,
#     제어 글자, 255바이트를 넘는 마디, 풀 수 없는 JSON escape 가 든 키는 담지 않고 실패로 센다(백업 폴더 밖에 쓰지 않는다).
#   - mc ls --json 의 한 줄은 정해진 칸 순서(status, type, lastModified, size, key, etag)와 정확히 맞을 때만 읽는다.
#     맞지 않는 줄이 하나라도 있으면 그 버킷의 사본은 건드리지 않고 실패한다(잘못 읽은 목록으로 옮기거나 지우지 않게).
#   - 원본에서 사라진 객체(삭제 표시가 붙은 것 포함)는 바로 지우지 않고 deleted/ 로 옮긴 뒤 RETAIN_DAYS 일 뒤에 지운다.
#     그 안에 같은 키가 원본에 다시 생기면 data/ 에 새 내용을 담고, deleted/ 의 옛 내용은 제 날짜에 지운다.
#   - 원본 버킷이 비어 보이는데 사본에 EMPTY_GUARD_MIN 개 이상 있으면 그 버킷의 사본은 건드리지 않고 실패한다.
#   - 하나라도 실패하면(목록 읽기, 객체 읽기, 디스크 쓰기, 개수·크기 불일치) 0 이 아닌 코드로 끝나고 성공 기록을 남기지 않는다.
#   - 출력에는 객체 이름과 파일 이름이 없다(개수와 크기만). 접속 값은 mc 에 표준 입력으로 넘기고,
#     별칭은 임시 폴더(minio-backup-<pid>)에만 저장하고 끝나면 지운다.
#
# 환경 변수: BACKUP_ACCESS_KEY, BACKUP_SECRET_KEY (run, restore-test), MINIO_ROOT_USER, MINIO_ROOT_PASSWORD (restore-test, restore).
# BACKUP_ROOT, BACKUP_DUMPS_DIR, BACKUP_STAGE_DIR, MINIO_ENDPOINT, MC_BIN, BACKUP_NOW(초 단위 시각)는 시험할 때만 바꾼다(k8s/minio-backup.test.sh).
# ==========================================================================
set -euo pipefail
export LC_ALL=C
shopt -s globstar dotglob nullglob

RETAIN_DAYS=30
# 원본 버킷이 비어 보이는데 사본에 이 수 이상 있으면 사본을 건드리지 않고 실패한다(잃었다가 새로 만든 빈 버킷이 사본을 비우지 않게).
EMPTY_GUARD_MIN=10
LOCK_STALE_SECONDS=21600
MARKER=".myworld-backup-disk"
BACKUP_ALIAS="backup"
ADMIN_ALIAS="restore"
TEST_BUCKET="yuunnmy-review"

ROOT="${BACKUP_ROOT:-/backup}"
DUMPS_SOURCE="${BACKUP_DUMPS_DIR:-/dumps}"
STAGE="${BACKUP_STAGE_DIR:-/staging}"
DUMPS="$STAGE/files"
MC="${MC_BIN:-mc}"
ENDPOINT="${MINIO_ENDPOINT:-http://myworld-minio:9000}"
TMP_ROOT="${TMPDIR:-/tmp}"
WORK=""
LOCKED=""
PROBE=""
ADMIN_CONNECTED=""
NOW=""
TAB=$'\t'

say() { printf '%s\n' "$*"; }
die() { printf '실패: %s\n' "$*" >&2; exit 1; }

# mc ls --json 의 한 줄. 칸 순서가 이것과 다르면 읽지 않는다. 키 안의 따옴표와 역슬래시는 \ 로 감싸여 온다.
RE_ENTRY='^\{"status":"success","type":"[a-z]+","lastModified":"[^"]*","size":([0-9]+),"key":"(([^"\\]|\\.)*)","etag":"([^"\\]*)"[,}]'

# 한 줄을 읽어 P_SIZE, P_KEY, P_ETAG 에 담는다. 줄이 맞지 않으면 1.
# 키의 \" \\ \/ 와 \u00XX(보이는 ASCII, mc 가 < > & 를 이렇게 적는다)는 풀고, 그 밖의 escape 가 있으면 P_BAD=y.
parse_entry() {
  [[ $1 =~ $RE_ENTRY ]] || return 1
  P_SIZE=${BASH_REMATCH[1]}
  P_ETAG=${BASH_REMATCH[4]}
  P_BAD=""
  local raw=${BASH_REMATCH[2]}
  if [[ $raw != *\\* ]]; then
    P_KEY=$raw
    return 0
  fi
  local out="" i=0 n=${#raw} c hex ch
  while [ "$i" -lt "$n" ]; do
    c=${raw:i:1}
    if [[ $c == \\ ]]; then
      i=$((i + 1))
      c=${raw:i:1}
      case "$c" in
        '"' | \\ | /) out+=$c ;;
        u)
          hex=${raw:i+1:4}
          i=$((i + 4))
          case "$hex" in
            00[2-6][0-9a-fA-F] | 007[0-9a-eA-E])
              printf -v ch '%b' "\\x${hex:2:2}"
              out+=$ch
              ;;
            *) P_BAD="y" ;;
          esac
          ;;
        *) P_BAD="y" ;;
      esac
    else
      out+=$c
    fi
    i=$((i + 1))
  done
  P_KEY=$out
  return 0
}

# 키(또는 덤프의 상대 경로)를 본다. KC 에 0 = 그대로 담는다, 1 = 담지만 Windows 에서는 못 읽는 이름이다, 2 = 담지 않는다.
key_class() {
  local k=$1 rest=$1 p base
  KC=2
  if [[ -z $k || $k == /* || $k == */ || ${#k} -gt 1024 || $k == *[[:cntrl:]]* || $k == *\\* ]]; then return 0; fi
  KC=0
  while :; do
    p=${rest%%/*}
    if [[ -z $p || $p == . || $p == .. || ${#p} -gt 255 ]]; then KC=2; return 0; fi
    if [[ $p == *[\*:\?\"\<\>\|]* || $p == *[.\ ] ]]; then KC=1; fi
    base=${p%%.*}
    case "${base^^}" in
      CON | PRN | AUX | NUL | COM[1-9] | LPT[1-9]) KC=1 ;;
    esac
    if [[ $rest != */* ]]; then break; fi
    rest=${rest#*/}
  done
  return 0
}

# 키가 폴더 밖을 가리키지 않는지 한 번 더 본다. 목록에서 온 키는 key_class 가 이미 걸렀고, 이것은 쓰고 옮기고 지우기 직전의 둘째 확인이다.
safe_key() {
  case "$1" in
    '' | /* | */ | *//* | . | .. | ./* | ../* | */. | */.. | */./* | */../* | *\\*) return 1 ;;
  esac
  return 0
}

need_tools() {
  local tool
  for tool in stat sort comm join cut tr uniq wc mv rm mkdir rmdir date cp cat sha256sum "$@"; do
    command -v "$tool" >/dev/null 2>&1 || die "필요한 도구가 없다: $tool. 아무것도 쓰지 않았다."
  done
}

# 디스크에 쓰기 전에 돈다. 표식 파일이 없으면 여기서 끝난다.
preflight() {
  need_tools "$MC"
  if [ -n "${BACKUP_NOW:-}" ]; then NOW="$BACKUP_NOW"; else NOW=$(date +%s); fi
  case "$NOW" in
    '' | *[!0-9]*) die "시각을 읽지 못했다. 아무것도 쓰지 않았다." ;;
  esac
  [ -d "$ROOT" ] || die "백업 폴더가 없다($ROOT). 둘째 디스크가 마운트되지 않았다. 아무것도 쓰지 않았다."
  if [ ! -f "$ROOT/$MARKER" ] || [ -L "$ROOT/$MARKER" ]; then
    die "표식 파일 $MARKER 이 백업 폴더에 없다. 둘째 디스크가 아닌 곳일 수 있다. 아무것도 쓰지 않았다."
  fi
}

cleanup() {
  trap '' INT TERM HUP PIPE
  if [ -n "$PROBE" ]; then
    clean_test_copy 2>/dev/null || true
    if [ -n "$ADMIN_CONNECTED" ]; then purge_test 2>/dev/null || true; fi
  fi
  if [ -n "$LOCKED" ]; then rm -rf "$ROOT/state/lock"; fi
  if [ -n "$WORK" ] && [ -d "$WORK" ]; then rm -rf "$WORK"; fi
}

start_work() {
  local dir pid
  umask 077
  for dir in "$TMP_ROOT"/minio-backup-*; do
    [ -d "$dir" ] || continue
    pid=${dir##*-}
    case "$pid" in
      '' | *[!0-9]*) continue ;;
    esac
    kill -0 "$pid" 2>/dev/null || rm -rf "$dir"
  done
  WORK="$TMP_ROOT/minio-backup-$$"
  trap cleanup EXIT
  trap 'exit 1' INT TERM HUP PIPE
  mkdir "$WORK" || { WORK=""; die "임시 폴더를 만들지 못했다."; }
  MC_CONFIG_DIR="$WORK/mc"
  export MC_CONFIG_DIR
  mkdir "$MC_CONFIG_DIR"
}

# 두 실행이 같은 폴더를 함께 고치지 않게 한다. 강제로 죽은 실행이 남긴 잠금은 LOCK_STALE_SECONDS 뒤에 푼다.
take_lock() {
  local started=""
  mkdir -p "$ROOT/state" || die "백업 폴더에 쓰지 못했다."
  if ! mkdir "$ROOT/state/lock" 2>/dev/null; then
    if [ -f "$ROOT/state/lock/started" ]; then IFS= read -r started < "$ROOT/state/lock/started" || true; fi
    case "$started" in
      '' | *[!0-9]*) started=0 ;;
    esac
    if [ $((NOW - started)) -lt "$LOCK_STALE_SECONDS" ]; then
      die "다른 백업·복구 실행이 돌고 있다(잠금 state/lock). 끝난 뒤 다시 돌린다."
    fi
    say "주의: 오래된 잠금을 풀었다(강제로 죽은 전 실행이 남긴 것)."
    rm -rf "$ROOT/state/lock"
    mkdir "$ROOT/state/lock" || die "잠금을 잡지 못했다."
  fi
  LOCKED="y"
  say "$NOW" > "$ROOT/state/lock/started"
}

# $1 = 별칭, $2 = 접속 키, $3 = 비밀 키. 값은 인자가 아니라 표준 입력으로 mc 에 넘긴다.
connect() {
  "$MC" alias set "$1" "$ENDPOINT" >/dev/null 2>&1 <<EOF || die "MinIO 에 접속하지 못했다($ENDPOINT, 별칭 $1)."
$2
$3
EOF
}

connect_backup() {
  [ -n "${BACKUP_ACCESS_KEY:-}" ] || die "BACKUP_ACCESS_KEY 가 없다(시크릿 myworld-minio-backup-secret)."
  [ -n "${BACKUP_SECRET_KEY:-}" ] || die "BACKUP_SECRET_KEY 가 없다(시크릿 myworld-minio-backup-secret)."
  connect "$BACKUP_ALIAS" "$BACKUP_ACCESS_KEY" "$BACKUP_SECRET_KEY"
}

connect_admin() {
  [ -n "${MINIO_ROOT_USER:-}" ] || die "MINIO_ROOT_USER 가 없다(시크릿 myworld-minio-secret)."
  [ -n "${MINIO_ROOT_PASSWORD:-}" ] || die "MINIO_ROOT_PASSWORD 가 없다(시크릿 myworld-minio-secret)."
  connect "$ADMIN_ALIAS" "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD"
  ADMIN_CONNECTED="y"
}

# stat 한 묶음의 "크기 경로" 줄을 "상대 경로<TAB>크기" 로 바꾼다. $1 = 훑는 폴더.
scan_batch() {
  local dir=$1 line
  shift
  stat -c '%s %n' -- "$@" | while IFS= read -r line; do
    printf '%s\t%s\n' "${line#* "$dir"/}" "${line%% *}"
  done
}

# 폴더 $1 아래의 파일(심볼릭 링크 제외)을 "상대 경로<TAB>크기" 줄로 $2 에 적는다. 폴더가 없으면 빈 파일. find 없이 돈다.
# 들어가 볼 수 없는 폴더가 있으면 1 (** 는 그런 폴더를 말없이 건너뛰므로 직접 본다).
scan() {
  local dir=$1 out=$2 path
  local -a batch=()
  : > "$out"
  [ -d "$dir" ] || return 0
  if [ ! -r "$dir" ] || [ ! -x "$dir" ]; then return 1; fi
  for path in "$dir"/**; do
    if [ -L "$path" ]; then continue; fi
    if [ -d "$path" ]; then
      if [ ! -r "$path" ] || [ ! -x "$path" ]; then return 1; fi
      continue
    fi
    if [ ! -f "$path" ]; then continue; fi
    batch+=("$path")
    if [ "${#batch[@]}" -ge 400 ]; then
      scan_batch "$dir" "${batch[@]}" >> "$out" || return 1
      batch=()
    fi
  done
  if [ "${#batch[@]}" -gt 0 ]; then
    scan_batch "$dir" "${batch[@]}" >> "$out" || return 1
  fi
  return 0
}

# "키<TAB>크기..." 줄들의 수와 크기 합을 TOTAL_N, TOTAL_BYTES 에 담는다.
totals() {
  local key size rest
  TOTAL_N=0
  TOTAL_BYTES=0
  while IFS="$TAB" read -r key size rest; do
    TOTAL_N=$((TOTAL_N + 1))
    TOTAL_BYTES=$((TOTAL_BYTES + size))
  done < "$1"
}

count_lines() {
  local n
  n=$(wc -l < "$1")
  say "$((n))"
}

# 빈 폴더를 $2 바로 아래까지 거슬러 올라가며 지운다.
prune_up() {
  local pdir=$1
  while [ "$pdir" != "$2" ] && [ "${pdir#"$2"/}" != "$pdir" ]; do
    rmdir "$pdir" 2>/dev/null || break
    pdir=${pdir%/*}
  done
}

file_size() { stat -c %s -- "$1" 2>/dev/null || say "-1"; }

SUMMARY=""
PROBLEMS=""
problem() {
  PROBLEMS="${PROBLEMS:+$PROBLEMS; }$*"
  say "  ✗ $*"
}

# mc ls --recursive --json 의 출력 $1 을 "키<TAB>크기<TAB>etag" 줄로 $2 에 적는다.
# LIST_N(객체 수), LIST_BYTES, LIST_BAD(담지 않는 키), LIST_UNSAFE(Windows 에서 못 읽는 이름), LIST_ERR(읽지 못한 줄)을 채운다.
read_listing() {
  local line
  LIST_N=0 LIST_BYTES=0 LIST_BAD=0 LIST_UNSAFE=0 LIST_ERR=0
  while IFS= read -r line || [ -n "$line" ]; do
    [ -n "$line" ] || continue
    if ! parse_entry "$line"; then LIST_ERR=$((LIST_ERR + 1)); continue; fi
    LIST_N=$((LIST_N + 1))
    LIST_BYTES=$((LIST_BYTES + P_SIZE))
    key_class "$P_KEY"
    if [ -n "$P_BAD" ] || [ "$KC" = 2 ]; then LIST_BAD=$((LIST_BAD + 1)); continue; fi
    if [ "$KC" = 1 ]; then LIST_UNSAFE=$((LIST_UNSAFE + 1)); fi
    printf '%s\t%s\t%s\n' "$P_KEY" "$P_SIZE" "${P_ETAG:--}"
  done < "$1" > "$2"
}

# 버킷 하나. 실패하면 problem 을 남기고 1.
backup_bucket() {
  local bucket=$1
  local bdir="$ROOT/buckets/$bucket"
  local data="$bdir/data" deleted="$bdir/deleted" state="$bdir/state" w="$WORK/$bucket"
  local bad_bucket=0 unique dup case_dup key size etag dest tmp from to when line
  local copied=0 copy_failed=0 moved=0 purged=0 pending=0
  mkdir -p "$data" "$deleted" "$state" "$bdir/tmp" "$w" || { problem "$bucket: 백업 폴더에 쓰지 못했다"; return 1; }

  if ! "$MC" ls --recursive --json "$BACKUP_ALIAS/$bucket/" > "$w/listing.json" 2>/dev/null </dev/null; then
    problem "$bucket: 목록을 읽지 못했다. 이 버킷의 사본은 건드리지 않았다"
    return 1
  fi
  read_listing "$w/listing.json" "$w/listed"
  local src_n=$LIST_N src_bytes=$LIST_BYTES key_bad=$LIST_BAD key_unsafe=$LIST_UNSAFE
  if [ "$LIST_ERR" != 0 ]; then
    problem "$bucket: 목록에서 읽지 못한 줄이 $LIST_ERR 개다. 이 버킷의 사본은 건드리지 않았다"
    return 1
  fi
  # 같은 키가 두 번 나오면 첫 줄만 담고 나머지는 담지 않는 키로 센다.
  sort -t "$TAB" -k1,1 -u -s "$w/listed" > "$w/new.bykey" || { problem "$bucket: 목록을 정리하지 못했다"; return 1; }
  unique=$(count_lines "$w/new.bykey")
  dup=$(($(count_lines "$w/listed") - unique))
  key_bad=$((key_bad + dup))
  if [ "$key_bad" != 0 ]; then
    problem "$bucket: 담을 수 없는 키가 $key_bad 개다(빈 마디, . 이나 .. 마디, / 로 시작하거나 끝남, 역슬래시, 제어 글자, 255바이트를 넘는 마디, 겹친 키)"
    bad_bucket=1
  fi
  case_dup=$(cut -f1 "$w/new.bykey" | tr 'A-Z' 'a-z' | sort | uniq -d | wc -l)
  case_dup=$((case_dup))

  scan "$data" "$w/disk" || { problem "$bucket: 사본 폴더를 읽지 못했다"; return 1; }
  if [ -f "$state/etags.tsv" ]; then cp "$state/etags.tsv" "$w/index"; else : > "$w/index"; fi
  # have = 사본에 그 크기로 있고 기록의 etag 도 아는 것. new 에 있고 have 에 똑같은 줄이 없으면 받는다.
  sort -t "$TAB" -k1,1 "$w/disk" > "$w/disk.bykey" \
    && sort -t "$TAB" -k1,1 "$w/index" > "$w/index.bykey" \
    && join -t "$TAB" -o 0,1.2,2.3 "$w/disk.bykey" "$w/index.bykey" | sort > "$w/have" \
    && sort "$w/new.bykey" > "$w/new" \
    && comm -23 "$w/new" "$w/have" > "$w/copy" \
    && cut -f1 "$w/disk" | sort > "$w/disk.keys" \
    && cut -f1 "$w/new" | sort > "$w/new.keys" \
    && comm -23 "$w/disk.keys" "$w/new.keys" > "$w/gone" \
    || { problem "$bucket: 할 일을 정하지 못했다. 이 버킷의 사본은 건드리지 않았다"; return 1; }

  if [ "$src_n" = 0 ] && [ "$(count_lines "$w/disk")" -ge "$EMPTY_GUARD_MIN" ]; then
    problem "$bucket: 원본 버킷이 비어 있는데 사본에는 $(count_lines "$w/disk") 개가 있다. 버킷을 잃었다가 새로 만든 것일 수 있어 사본을 건드리지 않았다(되살리기는 restore)"
    return 1
  fi

  : > "$w/done"
  : > "$w/moved"
  while IFS="$TAB" read -r key size etag; do
    if ! safe_key "$key"; then copy_failed=$((copy_failed + 1)); continue; fi
    dest="$data/$key"
    tmp="$bdir/tmp/incoming"
    rm -f "$tmp"
    if "$MC" cat "$BACKUP_ALIAS/$bucket/$key" > "$tmp" 2>/dev/null </dev/null \
      && [ "$(file_size "$tmp")" = "$size" ] \
      && [ ! -d "$dest" ] && mkdir -p "${dest%/*}" 2>/dev/null && mv -f "$tmp" "$dest" 2>/dev/null; then
      printf '%s\t%s\t%s\n' "$key" "$size" "$etag" >> "$w/done"
      copied=$((copied + 1))
    else
      copy_failed=$((copy_failed + 1))
    fi
  done < "$w/copy"
  rm -f "$bdir/tmp/incoming"
  if [ "$copy_failed" != 0 ]; then
    problem "$bucket: 객체 $copy_failed 개를 받지 못했다(원본 읽기 실패, 크기 불일치, 디스크 쓰기 실패)"
    bad_bucket=1
  fi

  while IFS= read -r key; do
    safe_key "$key" || continue
    from="$data/$key"
    to="$deleted/$key"
    [ -f "$from" ] || continue
    if [ ! -d "$to" ] && mkdir -p "${to%/*}" 2>/dev/null && mv -f "$from" "$to" 2>/dev/null; then
      printf '%s\t%s\n' "$key" "$NOW" >> "$w/moved"
      moved=$((moved + 1))
      prune_up "${from%/*}" "$data"
    else
      problem "$bucket: 원본에서 사라진 객체를 deleted/ 로 옮기지 못했다"
      bad_bucket=1
    fi
  done < "$w/gone"

  # deleted/ 에 실제로 있는 파일마다 옮긴 시각을 붙인다. 이번에 옮긴 것이 옛 기록을 덮고, 기록이 없는 파일은 지금 옮긴 것으로 친다.
  scan "$deleted" "$w/deldisk" || { problem "$bucket: deleted/ 를 읽지 못했다"; return 1; }
  if [ -f "$state/deleted.tsv" ]; then cp "$state/deleted.tsv" "$w/deleted.old"; else : > "$w/deleted.old"; fi
  cat "$w/moved" "$w/deleted.old" | sort -t "$TAB" -k1,1 -u -s > "$w/when" \
    && cut -f1 "$w/deldisk" | sort -t "$TAB" -k1,1 > "$w/deldisk.keys" \
    && join -t "$TAB" -a 1 -e none -o 0,2.2 "$w/deldisk.keys" "$w/when" > "$w/aged" \
    || { problem "$bucket: 삭제 대기 목록을 풀지 못했다"; return 1; }
  : > "$w/keep"
  while IFS="$TAB" read -r key when; do
    safe_key "$key" || continue
    case "$when" in
      '' | *[!0-9]*) when=$NOW ;;
    esac
    if [ "$when" -gt "$NOW" ]; then when=$NOW; fi
    if [ $((NOW - when)) -lt $((RETAIN_DAYS * 86400)) ]; then
      printf '%s\t%s\n' "$key" "$when" >> "$w/keep"
      pending=$((pending + 1))
    elif rm -f "$deleted/$key" 2>/dev/null && [ ! -e "$deleted/$key" ]; then
      purged=$((purged + 1))
      prune_up "$deleted/${key%/*}" "$deleted"
    else
      printf '%s\t%s\n' "$key" "$when" >> "$w/keep"
      pending=$((pending + 1))
      problem "$bucket: $RETAIN_DAYS 일이 지난 사본을 지우지 못했다"
      bad_bucket=1
    fi
  done < "$w/aged"

  # 다음 etags.tsv: 이번에 받지 않아도 됐던 것 + 받는 데 성공한 것.
  comm -23 "$w/new" "$w/copy" > "$w/etags" && cat "$w/done" >> "$w/etags" \
    && cp "$w/etags" "$state/etags.tsv.tmp" && mv -f "$state/etags.tsv.tmp" "$state/etags.tsv" \
    && cp "$w/keep" "$state/deleted.tsv.tmp" && mv -f "$state/deleted.tsv.tmp" "$state/deleted.tsv" \
    || { problem "$bucket: 상태 파일을 쓰지 못했다"; return 1; }

  scan "$data" "$w/disk" || { problem "$bucket: 사본 폴더를 다시 읽지 못했다"; return 1; }
  totals "$w/disk"
  if [ "$TOTAL_N" != "$src_n" ] || [ "$TOTAL_BYTES" != "$src_bytes" ]; then
    problem "$bucket: 사본이 원본과 다르다(원본 $src_n 개 $src_bytes 바이트, 사본 $TOTAL_N 개 $TOTAL_BYTES 바이트)"
    bad_bucket=1
  fi
  line="$bucket 원본=${src_n}개/${src_bytes}B 사본=${TOTAL_N}개/${TOTAL_BYTES}B 받음=$copied 삭제대기로옮김=$moved 삭제대기=$pending 지움=$purged"
  if [ "$key_unsafe" != 0 ] || [ "$case_dup" != 0 ]; then
    line="$line Windows에서못읽는이름=$key_unsafe 대소문자만다른키=$case_dup"
  fi
  say "  $line"
  SUMMARY="${SUMMARY:+$SUMMARY | }$line"
  return "$bad_bucket"
}

# initContainer(stage-dumps)가 옮겨 둔 DB 덤프를 db-dumps/ 로 복사한다. 사본에서는 지우지 않는다.
backup_dumps() {
  local dst="$ROOT/db-dumps" w="$WORK/db-dumps" staged="" bad_dumps=0 copied=0 copy_failed=0
  local key size dest tmp src_n src_bytes missing line
  if [ -f "$STAGE/result" ]; then IFS= read -r staged < "$STAGE/result" || true; fi
  case "$staged" in
    "ok "*) ;;
    "failed "*) problem "db-dumps: 덤프를 옮기는 단계(stage-dumps)가 실패했다: ${staged#failed }"; return 1 ;;
    *) problem "db-dumps: 덤프를 옮기는 단계(stage-dumps)의 결과가 없다"; return 1 ;;
  esac
  [ -d "$DUMPS" ] || { problem "db-dumps: 옮겨 둔 덤프 폴더가 없다"; return 1; }
  mkdir -p "$dst" "$w" || { problem "db-dumps: 백업 폴더에 쓰지 못했다"; return 1; }
  if ! scan "$DUMPS" "$w/src.raw" || ! scan "$dst" "$w/dst.raw"; then problem "db-dumps: 폴더를 읽지 못했다"; return 1; fi
  totals "$w/src.raw"
  src_n=$TOTAL_N src_bytes=$TOTAL_BYTES
  if [ "$staged" != "ok $src_n $src_bytes" ]; then
    problem "db-dumps: 옮겨 둔 덤프가 stage-dumps 가 적은 것과 다르다"
    bad_dumps=1
  fi
  sort "$w/src.raw" > "$w/src" && sort "$w/dst.raw" > "$w/dst" && comm -23 "$w/src" "$w/dst" > "$w/copy" \
    || { problem "db-dumps: 목록을 풀지 못했다"; return 1; }
  while IFS="$TAB" read -r key size; do
    key_class "$key"
    if [ "$KC" = 2 ] || ! safe_key "$key"; then copy_failed=$((copy_failed + 1)); continue; fi
    dest="$dst/$key"
    tmp="$dst/.incoming"
    rm -f "$tmp"
    if cp -- "$DUMPS/$key" "$tmp" 2>/dev/null && [ "$(file_size "$tmp")" = "$size" ] \
      && [ ! -d "$dest" ] && mkdir -p "${dest%/*}" 2>/dev/null && mv -f "$tmp" "$dest" 2>/dev/null; then
      copied=$((copied + 1))
    else
      copy_failed=$((copy_failed + 1))
    fi
  done < "$w/copy"
  rm -f "$dst/.incoming"
  if [ "$copy_failed" != 0 ]; then
    problem "db-dumps: 파일 $copy_failed 개를 복사하지 못했다"
    bad_dumps=1
  fi
  scan "$dst" "$w/dst.raw" && sort "$w/dst.raw" > "$w/dst" && comm -23 "$w/src" "$w/dst" > "$w/missing" \
    || { problem "db-dumps: 사본 폴더를 다시 읽지 못했다"; return 1; }
  missing=$(count_lines "$w/missing")
  if [ "$missing" != 0 ]; then
    problem "db-dumps: 원본 덤프 $missing 개가 사본에 없거나 크기가 다르다"
    bad_dumps=1
  fi
  totals "$w/dst.raw"
  line="db-dumps 원본=${src_n}개/${src_bytes}B 사본=${TOTAL_N}개/${TOTAL_BYTES}B 받음=$copied"
  say "  $line"
  SUMMARY="${SUMMARY:+$SUMMARY | }$line"
  return "$bad_dumps"
}

stamp() { date -u -d "@$NOW" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || say "epoch-$NOW"; }

# $1 = full 이면 모든 버킷과 DB 덤프를 담고 성공 기록을 남긴다. buckets 면 버킷만 담고 기록은 남기지 않는다(복구 시험).
# 하나라도 실패하면 1.
run_backup() {
  local mode=$1 failed=0 count=0 orphans=0 line name dir record
  local -a buckets=()
  SUMMARY=""
  PROBLEMS=""
  if ! "$MC" ls --json "$BACKUP_ALIAS/" > "$WORK/buckets.json" 2>/dev/null </dev/null; then
    problem "버킷 목록을 읽지 못했다"
    return 1
  fi
  while IFS= read -r line || [ -n "$line" ]; do
    [ -n "$line" ] || continue
    if ! parse_entry "$line" || [ -n "$P_BAD" ]; then problem "버킷 목록에 읽지 못한 줄이 있다"; return 1; fi
    name=${P_KEY%/}
    if [[ ! $name =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || [[ $name == *..* ]]; then
      problem "버킷 목록에 뜻밖의 이름이 있다"
      return 1
    fi
    buckets+=("$name")
  done < "$WORK/buckets.json"
  if [ "${#buckets[@]}" = 0 ]; then
    problem "버킷이 하나도 보이지 않는다(백업 전용 키의 권한을 본다)"
    return 1
  fi
  for name in "${buckets[@]}"; do
    count=$((count + 1))
    backup_bucket "$name" || failed=1
  done
  for dir in "$ROOT"/buckets/*; do
    [ -d "$dir" ] || continue
    case " ${buckets[*]} " in
      *" ${dir##*/} "*) ;;
      *) orphans=$((orphans + 1)) ;;
    esac
  done
  if [ "$orphans" != 0 ]; then
    say "  주의: 사본에만 있는 버킷 폴더가 $orphans 개다(원본에 그 버킷이 없다). 지우지 않았다."
    SUMMARY="$SUMMARY | 사본에만있는버킷=$orphans"
  fi
  if [ "$mode" = full ]; then backup_dumps || failed=1; fi
  if [ "$failed" != 0 ]; then
    printf '%s 실패 %s\n' "$(stamp)" "$PROBLEMS" > "$ROOT/state/last-failure" 2>/dev/null || true
    return 1
  fi
  if [ "$mode" != full ]; then
    say "버킷 백업 성공(기록은 남기지 않는다): $SUMMARY"
    return 0
  fi
  record="$(stamp) 성공 버킷=$count | $SUMMARY"
  say "$record" > "$ROOT/state/last-success.tmp" \
    && mv -f "$ROOT/state/last-success.tmp" "$ROOT/state/last-success" \
    && say "$record" >> "$ROOT/state/history.log" \
    || { problem "성공 기록을 쓰지 못했다"; return 1; }
  say "백업 성공: $record"
}

cmd_run() {
  preflight
  start_work
  take_lock
  connect_backup
  say "== 백업 시작 ($(stamp))"
  run_backup full || die "백업이 끝까지 가지 못했다. 위 ✗ 줄을 본다. 성공 기록은 남기지 않았다."
}

# stage-dumps 가 실패를 적고 0 으로 끝난다(머리말의 "DB 덤프가 두 단계인 까닭").
stage_fail() {
  say "failed $*" > "$STAGE/result"
  say "  ✗ db-dumps: $*"
  exit 0
}

# 서버의 DB 덤프 폴더(읽기 전용)를 파드의 임시 폴더로 옮긴다. 서버 계정의 uid 로 돈다. 둘째 디스크는 보지 않는다.
cmd_stage_dumps() {
  local key size dest src_n src_bytes name_bad=0 copy_failed=0
  need_tools
  umask 022
  [ -d "$STAGE" ] || die "임시 폴더가 없다($STAGE)."
  rm -rf "$STAGE/result" "$STAGE/files" "$STAGE/scan"
  mkdir "$STAGE/files" || die "임시 폴더에 쓰지 못했다."
  [ -d "$DUMPS_SOURCE" ] || stage_fail "덤프 폴더가 없다"
  scan "$DUMPS_SOURCE" "$STAGE/scan" 2>/dev/null || stage_fail "덤프 폴더를 읽지 못했다"
  totals "$STAGE/scan"
  src_n=$TOTAL_N src_bytes=$TOTAL_BYTES
  while IFS="$TAB" read -r key size; do
    key_class "$key"
    if [ "$KC" = 2 ] || ! safe_key "$key"; then name_bad=$((name_bad + 1)); continue; fi
    dest="$DUMPS/$key"
    # cp 는 원본의 600 을 그대로 옮긴다. cat 으로 새 파일을 만들어 umask 022 의 644 가 되게 한다.
    if mkdir -p "${dest%/*}" 2>/dev/null && cat -- "$DUMPS_SOURCE/$key" > "$dest" 2>/dev/null && [ "$(file_size "$dest")" = "$size" ]; then
      :
    else
      copy_failed=$((copy_failed + 1))
    fi
  done < "$STAGE/scan"
  rm -f "$STAGE/scan"
  if [ "$name_bad" != 0 ] || [ "$copy_failed" != 0 ]; then
    stage_fail "읽지 못했거나 그사이 크기가 바뀐 파일 $copy_failed 개, 담을 수 없는 이름 $name_bad 개 (전체 $src_n 개)"
  fi
  say "ok $src_n $src_bytes" > "$STAGE/result"
  say "DB 덤프를 옮겨 두었다: ${src_n}개/${src_bytes}B"
}

# 시험 객체의 모든 버전과 삭제 표시를 지운다. 경로는 변수로 잇지 않고 글자 그대로 적는다(k8s/minio-buckets.sh 의 purge_test 와 같다).
purge_test() {
  "$MC" rm --recursive --versions --force "$ADMIN_ALIAS/yuunnmy-review/ops-restore-test/" >/dev/null </dev/null
}

# 사본의 시험 파일과 그 기록을 지운다. 경로는 글자 그대로 적는다.
clean_test_copy() {
  local name file line
  rm -rf "$ROOT/buckets/yuunnmy-review/data/ops-restore-test" "$ROOT/buckets/yuunnmy-review/deleted/ops-restore-test"
  for name in etags.tsv deleted.tsv; do
    file="$ROOT/buckets/yuunnmy-review/state/$name"
    [ -f "$file" ] || continue
    while IFS= read -r line; do
      case "$line" in
        ops-restore-test/*) ;;
        *) say "$line" ;;
      esac
    done < "$file" > "$file.tmp"
    mv -f "$file.tmp" "$file"
  done
}

# 버킷 쪽의 줄 수. $1 = 별칭 뒤 경로, $2 = 더 줄 mc ls 인자(없으면 빈 글)
count_remote() {
  # shellcheck disable=SC2086
  "$MC" ls --recursive $2 --json "$ADMIN_ALIAS/$1" > "$WORK/count-remote" </dev/null || die "$1 목록을 읽지 못했다."
  count_lines "$WORK/count-remote"
}

count_copy() {
  scan "$ROOT/buckets/$TEST_BUCKET/data" "$WORK/count-copy" || die "사본 폴더를 읽지 못했다."
  count_lines "$WORK/count-copy"
}

sha_of() {
  local sum rest
  read -r sum rest < <(sha256sum < "$1")
  say "$sum"
}

cmd_restore_test() {
  local prefix="ops-restore-test/" before_objects before_versions before_copy after_objects after_versions after_copy want copy restored
  preflight
  start_work
  take_lock
  connect_backup
  connect_admin
  [ "$(count_remote "$TEST_BUCKET/$prefix" --versions)" = 0 ] || die "버킷의 시험 접두 $prefix 에 남은 것이 있다. 먼저 k8s/minio-buckets.sh clean-test."
  if [ -e "$ROOT/buckets/$TEST_BUCKET/data/ops-restore-test" ] || [ -e "$ROOT/buckets/$TEST_BUCKET/deleted/ops-restore-test" ]; then
    # 버킷의 시험 접두가 비어 있는 것을 방금 보았으므로, 사본에 남은 것은 끊긴 전 시험의 시험 파일뿐이다.
    clean_test_copy || die "사본에 남은 전 시험의 파일을 지우지 못했다."
    say "  전 시험이 사본에 남긴 시험 파일을 지웠다"
  fi
  before_objects=$(count_remote "$TEST_BUCKET/" "")
  before_versions=$(count_remote "$TEST_BUCKET/" --versions)
  before_copy=$(count_copy)
  say "== 복구 시험 ($TEST_BUCKET/$prefix, 지어낸 시험 객체)"
  say "  시작: 현재 객체 $before_objects 개, 버전 $before_versions 개, 사본 $before_copy 개"

  PROBE="${prefix}backup-probe-$$.txt"
  printf 'myworld backup restore-test %s %s' "$$" "$NOW" > "$WORK/probe"
  "$MC" pipe "$ADMIN_ALIAS/$TEST_BUCKET/$PROBE" < "$WORK/probe" >/dev/null 2>&1 || die "시험 객체를 올리지 못했다."
  want=$(sha_of "$WORK/probe")
  say "  ✓ 시험 객체를 올렸다"

  run_backup buckets || die "시험 객체를 올린 뒤의 백업이 실패했다. 위 ✗ 줄을 본다."
  copy="$ROOT/buckets/$TEST_BUCKET/data/$PROBE"
  [ -f "$copy" ] || die "백업 뒤 사본에 시험 객체가 없다."
  [ "$(sha_of "$copy")" = "$want" ] || die "사본의 시험 객체가 올린 것과 다르다(sha256)."
  say "  ✓ 백업 전용 키로 돈 백업이 시험 객체를 사본에 담았다 (sha256 같음)"

  restored="${prefix}restored-$$.txt"
  "$MC" cp --quiet "$copy" "$ADMIN_ALIAS/$TEST_BUCKET/$restored" >/dev/null 2>&1 </dev/null || die "사본에서 버킷으로 되살리지 못했다."
  "$MC" cat "$ADMIN_ALIAS/$TEST_BUCKET/$restored" > "$WORK/restored" </dev/null || die "되살린 객체를 읽지 못했다."
  [ "$(sha_of "$WORK/restored")" = "$want" ] || die "되살린 객체가 올린 것과 다르다(sha256)."
  say "  ✓ 사본에서 시험 접두로 되살린 객체가 올린 것과 바이트까지 같다 (sha256 같음)"

  purge_test || die "시험 객체의 버전을 지우지 못했다. k8s/minio-buckets.sh clean-test 를 돌린다."
  clean_test_copy || die "사본의 시험 파일을 지우지 못했다."
  PROBE=""
  [ "$(count_remote "$TEST_BUCKET/$prefix" --versions)" = 0 ] || die "버킷의 시험 접두에 버전이 남았다. k8s/minio-buckets.sh clean-test 를 돌린다."
  say "  ✓ 시험 객체의 모든 버전·삭제 표시와 사본의 시험 파일을 지웠다"

  after_objects=$(count_remote "$TEST_BUCKET/" "")
  after_versions=$(count_remote "$TEST_BUCKET/" --versions)
  after_copy=$(count_copy)
  say "  끝: 현재 객체 $after_objects 개, 버전 $after_versions 개, 사본 $after_copy 개"
  if [ "$after_objects" != "$before_objects" ] || [ "$after_versions" != "$before_versions" ] || [ "$after_copy" != "$before_copy" ]; then
    die "개수가 시작과 다르다. 시험 접두는 비었으니 그 사이 서비스가 올리거나 지운 것인지 다시 본다."
  fi
  say "복구 시험 통과: 개수가 시작과 같다"
}

# 사본(data/)과 버킷의 현재 객체를 견준다. PLAN_COPY(사본 수), PLAN_REMOTE(버킷 객체 수), PLAN_MISSING(버킷에 없는 수),
# PLAN_DIFFER(크기가 다른 수)를 채우고 버킷에 없는 키를 $WORK/missing 에 담는다.
restore_plan() {
  local only
  "$MC" ls --recursive --json "$ADMIN_ALIAS/$1/" > "$WORK/listing.json" 2>/dev/null </dev/null || die "버킷 목록을 읽지 못했다."
  read_listing "$WORK/listing.json" "$WORK/remote.raw"
  [ "$LIST_ERR" = 0 ] || die "버킷 목록에서 읽지 못한 줄이 $LIST_ERR 개다. 아무것도 올리지 않았다."
  scan "$2" "$WORK/disk" || die "사본 폴더를 읽지 못했다."
  cut -f1,2 "$WORK/remote.raw" | sort > "$WORK/remote" && sort "$WORK/disk" > "$WORK/disk.sorted" \
    && cut -f1 "$WORK/remote" | sort > "$WORK/remote.keys" && cut -f1 "$WORK/disk" | sort > "$WORK/disk.keys" \
    && comm -23 "$WORK/disk.keys" "$WORK/remote.keys" > "$WORK/missing" \
    && comm -23 "$WORK/disk.sorted" "$WORK/remote" > "$WORK/only" || die "목록을 풀지 못했다."
  PLAN_COPY=$(count_lines "$WORK/disk")
  PLAN_REMOTE=$LIST_N
  PLAN_MISSING=$(count_lines "$WORK/missing")
  only=$(count_lines "$WORK/only")
  PLAN_DIFFER=$((only - PLAN_MISSING))
}

cmd_restore() {
  local bucket=$1 confirm=$2 data key uploaded=0 upload_failed=0
  if [[ ! $bucket =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || [[ $bucket == *..* ]]; then die "버킷 이름이 아니다."; fi
  preflight
  data="$ROOT/buckets/$bucket/data"
  [ -d "$data" ] || die "사본에 그 버킷이 없다(buckets/$bucket/data)."
  start_work
  take_lock
  connect_admin
  "$MC" stat "$ADMIN_ALIAS/$bucket" >/dev/null 2>&1 </dev/null || die "버킷 $bucket 이 MinIO 에 없다. 먼저 버킷을 만들고(버전 보관과 규칙은 k8s/minio-buckets.sh apply) 다시 돌린다."
  restore_plan "$bucket" "$data"
  say "== $bucket: 사본 $PLAN_COPY 개, 버킷의 현재 객체 $PLAN_REMOTE 개, 사본에 있고 버킷에 없는 것 $PLAN_MISSING 개"
  if [ "$PLAN_DIFFER" != 0 ]; then
    say "  사본과 크기가 다른 객체 $PLAN_DIFFER 개는 건드리지 않는다(버킷 쪽이 더 새 것이다)."
  fi
  if [ "$PLAN_MISSING" = 0 ]; then
    say "올릴 것이 없다"
    return 0
  fi
  if [ -z "$confirm" ]; then
    say "아무것도 올리지 않았다. 이 $PLAN_MISSING 개를 버킷에 올리려면 같은 명령 끝에 수 $PLAN_MISSING 을 붙여 다시 돌린다."
    return 0
  fi
  [ "$confirm" = "$PLAN_MISSING" ] || die "적은 수($confirm)가 지금 올릴 수($PLAN_MISSING)와 다르다. 아무것도 올리지 않았다."
  cp "$WORK/missing" "$WORK/upload"
  while IFS= read -r key; do
    if safe_key "$key" && "$MC" cp --quiet "$data/$key" "$ADMIN_ALIAS/$bucket/$key" >/dev/null 2>&1 </dev/null; then
      uploaded=$((uploaded + 1))
    else
      upload_failed=$((upload_failed + 1))
    fi
  done < "$WORK/upload"
  restore_plan "$bucket" "$data"
  say "  올린 뒤: 사본 $PLAN_COPY 개, 버킷의 현재 객체 $PLAN_REMOTE 개, 아직 없는 것 $PLAN_MISSING 개 (올림 $uploaded, 실패 $upload_failed)"
  if [ "$upload_failed" != 0 ] || [ "$PLAN_MISSING" != 0 ]; then
    die "다 올리지 못했다. 같은 명령을 수 없이 다시 돌려 남은 수를 본다."
  fi
  say "사본에서 $uploaded 개를 버킷 $bucket 에 올렸다"
}

usage() {
  cat >&2 <<EOF
쓰는 법: bash minio-backup.sh <명령>
  stage-dumps | run | restore-test | restore <버킷> [수]
EOF
  exit 2
}

main() {
  local cmd="${1:-}"
  case "$cmd" in
    stage-dumps) [ "$#" = 1 ] || usage; cmd_stage_dumps ;;
    run) [ "$#" = 1 ] || usage; cmd_run ;;
    restore-test) [ "$#" = 1 ] || usage; cmd_restore_test ;;
    restore)
      if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then usage; fi
      cmd_restore "$2" "${3:-}"
      ;;
    *) usage ;;
  esac
}

main "$@" </dev/null
