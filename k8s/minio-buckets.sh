#!/bin/sh
# ==========================================================================
# [myworld] MinIO 버킷 보호 설정 (버전 보관 + 지난 버전 정리 규칙)
#
# 버킷 yuunnmy-review 에 버전 보관을 켜고, 지난 버전과 혼자 남은 삭제 표시만 지우는 lifecycle 규칙을 건다.
# 현재 버전을 만료시키는 규칙은 걸지 않는다. 걸려 있으면 check 가 실패한다.
#
#   reviews/  지난 버전 30일 (지우거나 덮어쓴 리뷰 사진을 되살릴 여유)
#   desktop/  지난 버전 7일  (데스크톱 앱 zip 은 커서 짧게 둔다)
#
# MinIO 파드 안에서 돈다. 접속 값은 파드에 이미 있는 MINIO_ROOT_USER / MINIO_ROOT_PASSWORD 환경 변수에서 읽는다.
# 값은 명령줄 인자·출력에 나오지 않고(mc 에는 표준 입력으로 넘긴다), 별칭은 임시 설정 폴더에만 저장하고 끝나면 지운다.
# 객체 이름은 출력하지 않는다(개수와 최상위 접두만). 실제 객체는 읽지 않는다.
#
# 쓰는 법 (PC 에서, 저장소 루트):
#   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- <명령>' < k8s/minio-buckets.sh
#
# 명령:
#   status            두 버킷의 버전 보관·규칙·개수·최상위 접두를 보여 준다. 아무것도 바꾸지 않는다
#   apply             버킷이 없으면 만들고, 버전 보관을 켜고, 규칙을 통째로 다시 건다. 몇 번 돌려도 결과가 같다. 끝에 check
#   check             버전 보관이 켜졌는지, 규칙이 위 두 개뿐이고 현재 버전 만료가 없는지, 규칙이 덮지 않는 접두가 없는지 본다
#   restore-test      지어낸 작은 시험 객체로 덮어쓰기·지우기·되살리기를 해 보고 시험 객체의 모든 버전을 지운다
#   clean-test        restore-test 가 중간에 끊겨 남은 시험 객체(접두 ops-restore-test/)를 모든 버전까지 지운다
#   suspend           되돌리기 1: 버전 보관을 멈춘다. 규칙은 그대로 둔다(이미 생긴 지난 버전을 규칙이 지워야 한다)
#   remove-lifecycle  되돌리기 2: 규칙을 모두 지운다. 지난 버전이나 삭제 표시가 남아 있으면 거절한다
#   forget-alias      파드의 기본 mc 설정 폴더($HOME/.mc)에 남은 접속 별칭을 지운다
#
# 절차와 조심할 점은 myworld-deploy 스킬의 "오브젝트 저장소 (MinIO)" 절에 있다.
# MC_BIN, MINIO_ENDPOINT 는 로컬에서 시험할 때만 바꾼다.
# ==========================================================================
set -eu

BUCKET="yuunnmy-review"
OTHER_BUCKET="myworld-files"
ALIAS="protect"
TEST_PREFIX="ops-restore-test/"
COVERED_PREFIXES="reviews/ desktop/"
MC="${MC_BIN:-mc}"
ENDPOINT="${MINIO_ENDPOINT:-http://localhost:9000}"
TEST_KEY=""
CONNECTED=""

say() { printf '%s\n' "$*"; }
die() { printf '실패: %s\n' "$*" >&2; exit 1; }

# 시험 접두 아래의 모든 버전과 삭제 표시를 지운다. 경로는 변수로 잇지 않고 글자 그대로 적는다(빈 변수로 버킷 전체를 지우는 일이 없게).
# 키 하나에 --versions 만 주면 mc 가 아무것도 지우지 않아서 접두에 --recursive 로 지운다.
purge_test() {
  "$MC" rm --recursive --versions --force "$ALIAS/yuunnmy-review/ops-restore-test/" >/dev/null
}

cleanup() {
  if [ -n "$TEST_KEY" ] && [ -n "$CONNECTED" ]; then
    purge_test 2>/dev/null || true
  fi
  if [ -n "${MC_CONFIG_DIR:-}" ] && [ -d "$MC_CONFIG_DIR" ]; then
    rm -rf "$MC_CONFIG_DIR"
  fi
}

connect() {
  [ -n "${MINIO_ROOT_USER:-}" ] || die "MINIO_ROOT_USER 가 없다. MinIO 파드 안에서 돌린다."
  [ -n "${MINIO_ROOT_PASSWORD:-}" ] || die "MINIO_ROOT_PASSWORD 가 없다. MinIO 파드 안에서 돌린다."
  umask 077
  MC_CONFIG_DIR="${TMPDIR:-/tmp}/mc-buckets-$$"
  export MC_CONFIG_DIR
  mkdir "$MC_CONFIG_DIR" || die "임시 설정 폴더를 만들지 못했다."
  trap cleanup EXIT
  trap 'exit 1' INT TERM HUP
  "$MC" alias set "$ALIAS" "$ENDPOINT" >/dev/null 2>&1 <<EOF || die "MinIO 에 접속하지 못했다($ENDPOINT)."
$MINIO_ROOT_USER
$MINIO_ROOT_PASSWORD
EOF
  CONNECTED="y"
}

# 표준 입력의 줄 수.
count_lines() {
  n=0
  while IFS= read -r _line; do n=$((n + 1)); done
  say "$n"
}

# 현재 객체 수. $1 = 별칭 뒤 경로
count_objects() {
  out=$("$MC" ls --recursive "$ALIAS/$1") || die "$1 목록을 읽지 못했다."
  if [ -z "$out" ]; then say 0; else printf '%s\n' "$out" | count_lines; fi
}

# 버전 수(현재 버전 + 지난 버전 + 삭제 표시). $1 = 별칭 뒤 경로
count_versions() {
  out=$("$MC" ls --recursive --versions "$ALIAS/$1") || die "$1 버전 목록을 읽지 못했다."
  if [ -z "$out" ]; then say 0; else printf '%s\n' "$out" | count_lines; fi
}

bucket_exists() { "$MC" stat "$ALIAS/$1" >/dev/null 2>&1; }

# 공백·줄바꿈을 뺀 한 줄. JSON 을 글자 그대로 견주려고 쓴다.
compact() {
  (
    set -f
    IFS='
'
    # shellcheck disable=SC2086
    set -- $1
    IFS=''
    printf '%s' "$*"
  )
}

versioning_state() {
  info=$("$MC" version info --json "$ALIAS/$1" 2>/dev/null) || { say "모름"; return; }
  info=$(compact "$info")
  case "$info" in
    *'"status":"Enabled"'*) say "켜짐" ;;
    *'"status":"Suspended"'*) say "멈춤" ;;
    *) say "꺼짐" ;;
  esac
}

# 최상위 접두를 한 줄에 하나씩. 최상위에 바로 놓인 객체는 이름 대신 "(객체)" 로만 낸다.
top_prefixes() {
  out=$("$MC" ls "$ALIAS/$1/") || die "$1 최상위를 읽지 못했다."
  [ -n "$out" ] || return 0
  printf '%s\n' "$out" | while IFS= read -r line; do
    name=${line##* }
    case "$name" in
      */) say "$name" ;;
      *) say "(객체)" ;;
    esac
  done
}

# 최상위 항목을 겹치지 않게 한 줄로.
top_names() {
  seen=" "
  for p in $(top_prefixes "$1"); do
    case "$seen" in
      *" $p "*) ;;
      *) seen="$seen$p " ;;
    esac
  done
  say "${seen# }"
}

# 규칙이 덮지 않는 최상위 접두가 있으면 알리고 1.
check_coverage() {
  bad=0
  for p in $(top_names "$BUCKET"); do
    hit=""
    for c in $COVERED_PREFIXES; do
      [ "$p" = "$c" ] && hit="y"
    done
    if [ -z "$hit" ]; then
      say "  ✗ 규칙이 덮지 않는 최상위 항목: $p (여기의 지난 버전은 지워지지 않는다)"
      bad=1
    fi
  done
  [ "$bad" -eq 0 ] && say "  ✓ 최상위 접두가 모두 규칙 안에 있다 ($COVERED_PREFIXES)"
  return "$bad"
}

show_bucket() {
  b="$1"
  say "== $b"
  if ! bucket_exists "$b"; then
    say "  버킷 없음"
    return 0
  fi
  objects=$(count_objects "$b")
  versions=$(count_versions "$b")
  say "  버전 보관: $(versioning_state "$b")"
  say "  현재 객체 $objects 개, 버전(지난 버전·삭제 표시 포함) $versions 개"
  say "  최상위: $(top_names "$b")"
  say "  lifecycle 규칙:"
  "$MC" ilm rule ls "$ALIAS/$b" 2>/dev/null || say "  (없음)"
}

cmd_status() {
  connect
  show_bucket "$BUCKET"
  show_bucket "$OTHER_BUCKET"
}

lifecycle_json() {
  cat <<'EOF'
{
  "Rules": [
    {
      "ID": "reviews-noncurrent-30d",
      "Status": "Enabled",
      "Filter": { "Prefix": "reviews/" },
      "Expiration": { "ExpiredObjectDeleteMarker": true },
      "NoncurrentVersionExpiration": { "NoncurrentDays": 30 }
    },
    {
      "ID": "desktop-noncurrent-7d",
      "Status": "Enabled",
      "Filter": { "Prefix": "desktop/" },
      "Expiration": { "ExpiredObjectDeleteMarker": true },
      "NoncurrentVersionExpiration": { "NoncurrentDays": 7 }
    }
  ]
}
EOF
}

# $1 안에 $2 가 몇 번 나오는지.
occurrences() {
  rest="$1"
  n=0
  while :; do
    case "$rest" in
      *"$2"*) rest=${rest#*"$2"}; n=$((n + 1)) ;;
      *) break ;;
    esac
  done
  say "$n"
}

run_check() {
  ok=0
  state=$(versioning_state "$BUCKET")
  if [ "$state" = "켜짐" ]; then
    say "  ✓ 버전 보관 켜짐"
  else
    say "  ✗ 버전 보관: $state"
    ok=1
  fi

  raw=$("$MC" ilm rule export "$ALIAS/$BUCKET" 2>/dev/null) || raw=""
  rules=$(compact "$raw")
  if [ -z "$rules" ]; then
    say "  ✗ lifecycle 규칙이 없다"
    return 1
  fi
  # 현재 버전을 지우거나 옮기는 설정은 하나도 있으면 안 된다.
  for key in '"Days"' '"Date"' '"Transition"' '"NoncurrentVersionTransition"' '"ExpiredObjectAllVersions"' '"DelMarkerExpiration"' '"NewerNoncurrentVersions"'; do
    case "$rules" in
      *"$key"*)
        say "  ✗ 규칙에 있으면 안 되는 설정이 있다: $key"
        ok=1
        ;;
    esac
  done
  [ "$ok" -eq 0 ] && say "  ✓ 현재 버전을 만료시키거나 옮기는 설정 없음"
  for want in '"ID":"reviews-noncurrent-30d"' '"Prefix":"reviews/"' '"NoncurrentDays":30' \
    '"ID":"desktop-noncurrent-7d"' '"Prefix":"desktop/"' '"NoncurrentDays":7'; do
    case "$rules" in
      *"$want"*) ;;
      *)
        say "  ✗ 규칙에 없다: $want"
        ok=1
        ;;
    esac
  done
  if [ "$(occurrences "$rules" '"ID":')" != "2" ] || [ "$(occurrences "$rules" '"NoncurrentDays":')" != "2" ]; then
    say "  ✗ 규칙이 두 개가 아니다"
    ok=1
  fi
  if [ "$(occurrences "$rules" '"ExpiredObjectDeleteMarker":true')" != "2" ]; then
    say "  ✗ 혼자 남은 삭제 표시를 지우는 설정이 두 규칙 모두에 있지 않다"
    ok=1
  fi
  [ "$ok" -eq 0 ] && say "  ✓ 규칙은 reviews/ 지난 버전 30일, desktop/ 지난 버전 7일 두 개뿐"
  check_coverage || ok=1
  return "$ok"
}

cmd_check() {
  connect
  say "== $BUCKET 확인"
  if run_check; then
    say "확인 통과"
  else
    "$MC" ilm rule ls "$ALIAS/$BUCKET" 2>/dev/null || true
    die "확인에서 걸렸다. 위 ✗ 줄을 본다."
  fi
}

cmd_apply() {
  connect
  "$MC" mb --ignore-existing "$ALIAS/$BUCKET" >/dev/null || die "버킷을 만들지 못했다."
  before_objects=$(count_objects "$BUCKET")
  "$MC" version enable "$ALIAS/$BUCKET" >/dev/null || die "버전 보관을 켜지 못했다."
  lifecycle_json > "$MC_CONFIG_DIR/lifecycle.json"
  "$MC" ilm rule import "$ALIAS/$BUCKET" < "$MC_CONFIG_DIR/lifecycle.json" >/dev/null || die "규칙을 걸지 못했다."
  say "== $BUCKET 적용"
  "$MC" ilm rule ls "$ALIAS/$BUCKET"
  after_objects=$(count_objects "$BUCKET")
  say "  현재 객체: 적용 전 $before_objects 개, 적용 후 $after_objects 개"
  if run_check; then
    say "적용과 확인 통과"
  else
    die "적용했지만 확인에서 걸렸다. 위 ✗ 줄을 본다."
  fi
}

put_text() {
  printf '%s' "$2" | "$MC" pipe "$ALIAS/$BUCKET/$1" >/dev/null || die "시험 객체를 올리지 못했다."
}

# 시험 객체의 버전 목록(JSON, 한 줄에 버전 하나).
test_versions_json() {
  "$MC" ls --versions --json "$ALIAS/$BUCKET/$TEST_KEY" || die "시험 객체의 버전 목록을 읽지 못했다."
}

version_id_of() {
  v=${1#*\"versionId\":\"}
  say "${v%%\"*}"
}

cmd_restore_test() {
  connect
  [ "$(versioning_state "$BUCKET")" = "켜짐" ] || die "버전 보관이 켜져 있지 않다. 먼저 apply."
  [ "$(count_versions "$BUCKET/$TEST_PREFIX")" = "0" ] || die "시험 접두 $TEST_PREFIX 에 남은 것이 있다. 먼저 clean-test."
  before_objects=$(count_objects "$BUCKET")
  before_versions=$(count_versions "$BUCKET")
  say "== 되살리기 시험 ($BUCKET/$TEST_PREFIX, 지어낸 시험 객체)"
  say "  시작: 현재 객체 $before_objects 개, 버전 $before_versions 개"

  TEST_KEY="${TEST_PREFIX}probe-$$.txt"
  put_text "$TEST_KEY" "restore-test v1"
  put_text "$TEST_KEY" "restore-test v2"
  [ "$(count_versions "$BUCKET/$TEST_KEY")" = "2" ] || die "덮어쓴 뒤 버전이 2개가 아니다."
  say "  ✓ 덮어쓰면 지난 버전이 남는다 (버전 2개)"

  v1_id=""
  list=$(test_versions_json)
  for line in $(printf '%s\n' "$list" | while IFS= read -r l; do compact "$l"; printf '\n'; done); do
    id=$(version_id_of "$line")
    body=$("$MC" cat --version-id "$id" "$ALIAS/$BUCKET/$TEST_KEY") || die "지난 버전을 읽지 못했다."
    [ "$body" = "restore-test v1" ] && v1_id="$id"
  done
  [ -n "$v1_id" ] || die "덮어쓰기 전 버전을 찾지 못했다."
  say "  ✓ 덮어쓰기 전 버전을 버전 id 로 읽는다"

  "$MC" rm "$ALIAS/$BUCKET/$TEST_KEY" >/dev/null || die "시험 객체를 지우지 못했다."
  if "$MC" stat "$ALIAS/$BUCKET/$TEST_KEY" >/dev/null 2>&1; then
    die "지운 뒤에도 시험 객체가 보인다."
  fi
  [ "$(count_versions "$BUCKET/$TEST_KEY")" = "3" ] || die "지운 뒤 버전이 3개(삭제 표시 포함)가 아니다."
  say "  ✓ 지우면 최신에서는 안 보이고 삭제 표시가 생긴다 (버전 3개)"

  marker_id=""
  list=$(test_versions_json)
  for line in $(printf '%s\n' "$list" | while IFS= read -r l; do compact "$l"; printf '\n'; done); do
    case "$line" in
      *'"isDeleteMarker":true'*) marker_id=$(version_id_of "$line") ;;
    esac
  done
  [ -n "$marker_id" ] || die "삭제 표시를 찾지 못했다."
  "$MC" rm --version-id "$marker_id" "$ALIAS/$BUCKET/$TEST_KEY" >/dev/null || die "삭제 표시를 지우지 못했다."
  body=$("$MC" cat "$ALIAS/$BUCKET/$TEST_KEY") || die "되살린 객체를 읽지 못했다."
  [ "$body" = "restore-test v2" ] || die "삭제 표시를 지웠는데 지우기 전 내용이 아니다."
  say "  ✓ 삭제 표시를 지우면 지운 객체가 되살아난다"

  "$MC" cp --version-id "$v1_id" "$ALIAS/$BUCKET/$TEST_KEY" "$ALIAS/$BUCKET/$TEST_KEY" >/dev/null || die "지난 버전을 최신으로 복사하지 못했다."
  body=$("$MC" cat "$ALIAS/$BUCKET/$TEST_KEY") || die "되돌린 객체를 읽지 못했다."
  [ "$body" = "restore-test v1" ] || die "지난 버전을 복사했는데 덮어쓰기 전 내용이 아니다."
  say "  ✓ 지난 버전을 최신으로 복사하면 덮어쓰기 전 내용으로 돌아간다"

  purge_test || die "시험 객체의 버전을 지우지 못했다."
  TEST_KEY=""
  [ "$(count_versions "$BUCKET/$TEST_PREFIX")" = "0" ] || die "시험 접두에 버전이 남았다. clean-test 를 돌린다."
  say "  ✓ 시험 객체의 모든 버전과 삭제 표시를 지웠다 (시험 접두 0개)"

  after_objects=$(count_objects "$BUCKET")
  after_versions=$(count_versions "$BUCKET")
  say "  끝: 현재 객체 $after_objects 개, 버전 $after_versions 개"
  if [ "$after_objects" != "$before_objects" ] || [ "$after_versions" != "$before_versions" ]; then
    die "개수가 시작과 다르다. 시험 접두는 비었으니 그 사이 서비스가 올리거나 지운 것인지 status 로 다시 본다."
  fi
  say "되살리기 시험 통과: 개수가 시작과 같다"
}

cmd_clean_test() {
  connect
  left=$(count_versions "$BUCKET/$TEST_PREFIX")
  if [ "$left" = "0" ]; then
    say "시험 접두 $TEST_PREFIX 에 남은 것이 없다"
    return 0
  fi
  purge_test || die "시험 객체를 지우지 못했다."
  [ "$(count_versions "$BUCKET/$TEST_PREFIX")" = "0" ] || die "시험 접두에 버전이 남았다."
  say "시험 접두 $TEST_PREFIX 의 버전 $left 개를 지웠다"
}

cmd_suspend() {
  connect
  "$MC" version suspend "$ALIAS/$BUCKET" >/dev/null || die "버전 보관을 멈추지 못했다."
  say "== $BUCKET 버전 보관: $(versioning_state "$BUCKET")"
  say "  현재 객체 $(count_objects "$BUCKET") 개, 버전 $(count_versions "$BUCKET") 개"
  say "  이미 생긴 지난 버전은 규칙이 지울 때까지(최대 30일 남짓) 남는다. 규칙은 지우지 않았다."
  say "  두 수가 같아지면 remove-lifecycle 로 규칙을 지울 수 있다."
}

cmd_remove_lifecycle() {
  connect
  objects=$(count_objects "$BUCKET")
  versions=$(count_versions "$BUCKET")
  if [ "$objects" != "$versions" ]; then
    die "지난 버전이나 삭제 표시가 남아 있다(현재 객체 $objects 개, 버전 $versions 개). 규칙을 지우면 이것들이 영영 남는다."
  fi
  if [ "$(versioning_state "$BUCKET")" = "켜짐" ]; then
    die "버전 보관이 켜져 있다. 규칙만 지우면 지난 버전이 끝없이 쌓인다. 먼저 suspend."
  fi
  "$MC" ilm rule rm --all --force "$ALIAS/$BUCKET" >/dev/null || die "규칙을 지우지 못했다."
  say "== $BUCKET lifecycle 규칙을 모두 지웠다"
}

cmd_forget_alias() {
  dir="${HOME:-/tmp}/.mc"
  if [ -e "$dir/config.json" ]; then
    rm -rf "$dir"
    say "$dir 를 지웠다(저장된 접속 별칭 포함)"
  else
    say "$dir/config.json 이 없다. 지울 것이 없다"
  fi
}

main() {
  case "${1:-}" in
    status) cmd_status ;;
    apply) cmd_apply ;;
    check) cmd_check ;;
    restore-test) cmd_restore_test ;;
    clean-test) cmd_clean_test ;;
    suspend) cmd_suspend ;;
    remove-lifecycle) cmd_remove_lifecycle ;;
    forget-alias) cmd_forget_alias ;;
    *)
      say "쓰는 법: sh -s -- <status|apply|check|restore-test|clean-test|suspend|remove-lifecycle|forget-alias> < k8s/minio-buckets.sh" >&2
      exit 2
      ;;
  esac
}

main "$@" </dev/null
