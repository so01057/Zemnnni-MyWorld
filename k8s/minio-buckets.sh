#!/bin/sh
# ==========================================================================
# [myworld] MinIO 버킷 보호 설정 (버전 보관 + 지난 버전 정리 규칙)
#
# 버킷 yuunnmy-review 에 버전 보관을 켜고, 지난 버전과 혼자 남은 삭제 표시만 지우는 lifecycle 규칙을 건다.
# 현재 버전을 만료시키는 규칙은 걸지 않는다. 접두와 보관 일수는 아래 RULES 한 곳에서만 정한다.
# check 는 버킷의 규칙과 버전 보관 설정을 값으로 읽어 RULES 와 정확히 같을 때만 통과한다(다르면 무엇이든 실패).
#
# MinIO 파드 안에서 돈다. 접속 값은 파드에 이미 있는 MINIO_ROOT_USER / MINIO_ROOT_PASSWORD 환경 변수에서 읽는다.
# 값은 명령줄 인자·출력에 나오지 않고(mc 에는 표준 입력으로 넘긴다), 별칭은 임시 설정 폴더(mc-buckets-<pid>)에만
# 저장하고 끝나면 지운다. 끝나기 전에 강제로 죽어 남은 폴더는 다음 실행이나 forget-alias 가 지운다.
# 객체 이름은 출력하지 않는다(개수와 최상위 접두만). 실제 객체는 읽지 않는다.
#
# 쓰는 법 (PC 에서, 저장소 루트). 출력은 자르지 말고(head, grep -m 금지) 통째로 받는다:
#   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- <명령> [인자]' < k8s/minio-buckets.sh
#
# 명령 (바꾸는 명령은 버킷 이름 yuunnmy-review 를 인자로 다시 적어야 돈다):
#   status                         두 버킷의 버전 보관·규칙·개수·최상위 접두를 보여 준다. 아무것도 바꾸지 않는다
#   check                          버전 보관과 규칙이 RULES 와 정확히 같은지, 규칙이 덮지 않는 접두가 없는지 본다. 바꾸지 않는다
#   apply yuunnmy-review           지금 상태를 찍고, 버킷이 없으면 만들고, 버전 보관을 켜고, 규칙을 통째로 다시 건 뒤 check.
#                                  객체는 지우지도 다시 쓰지도 않는다. 몇 번 돌려도 결과가 같다
#   restore-test                   지어낸 작은 시험 객체로 덮어쓰기·지우기·되살리기를 해 보고 시험 객체의 모든 버전을 지운다
#   clean-test                     restore-test 가 중간에 끊겨 남은 시험 객체(접두 ops-restore-test/)를 모든 버전까지 지운다
#   purge-versions yuunnmy-review reviews/<리뷰 id>/ [수]
#                                  서비스에서 리뷰를 지운 뒤에만, 주인 확인을 받고 쓴다. 평소 적용 절차에 없다.
#                                  그 리뷰의 남은 지난 버전과 삭제 표시를 30일을 기다리지 않고 되돌릴 수 없게 지운다.
#                                  그 접두에 현재 객체가 하나라도 있으면(살아 있는 리뷰) 거절하고 아무것도 지우지 않는다.
#                                  접두는 끝에 / 가 있어야 한다. 수 없이 돌리면 개수만 보여 주고, 그 수를 끝에 적어 다시 돌려야 지운다.
#                                  출력이 끊겨도 지우기는 끝까지 간다. 끊겼으면 수 없이 다시 돌려 남은 수가 0 인지 본다
#   suspend yuunnmy-review         되돌리기 1: 버전 보관을 멈춘다. 규칙은 그대로 둔다(이미 생긴 지난 버전을 규칙이 지워야 한다)
#   remove-lifecycle yuunnmy-review  되돌리기 2: 규칙을 모두 지운다. 지난 버전이나 삭제 표시가 남아 있으면 거절한다
#   forget-alias                   파드에 남은 접속 별칭을 지운다: 기본 mc 설정 폴더($HOME/.mc)와 남은 mc-buckets-* 폴더.
#                                  다른 명령이 돌고 있을 때는 돌리지 않는다
#   backup-key                     둘째 디스크 백업(T-61b)이 쓰는 백업 전용 계정 myworld-backup 을 만든다. 이미 있으면 비밀 키를 새로 바꾼다.
#                                  정책 myworld-backup-read(모든 버킷의 읽기와 목록만, 서비스 계정과 비밀 키 바꾸기는 Deny)를 붙이고,
#                                  계정에 딸린 임시 키를 모두 거두고, 그 키로 목록·읽기는 되고 쓰기·삭제·관리 명령·자기 서비스 계정
#                                  만들기·자기 비밀 키 바꾸기는 거절되는지 확인한 뒤, 표준 출력에 BACKUP_ACCESS_KEY=..., BACKUP_SECRET_KEY=...
#                                  두 줄만 낸다. 안내와 확인 결과는 표준 오류로 나온다. 표준 출력은 화면에 받지 않고 서버에서
#                                  kubectl create secret 으로만 넘긴다(명령은 myworld-deploy 스킬의 "둘째 디스크 백업").
#                                  확인에서 걸리면 계정을 꺼 두고 키를 내지 않는다
#   backup-key-status              그 계정이 켜져 있는지, 정책이 기대와 정확히 같은지, 계정에 딸린 서비스 계정·임시 키가 0개인지 본다.
#                                  키 값은 내지 않는다. 바꾸지 않는다
#   backup-key-remove              되돌리기: 딸린 임시 키를 거두고 그 계정(딸린 서비스 계정 포함)과 정책을 지운다
#
# 절차와 조심할 점은 myworld-deploy 스킬의 "오브젝트 저장소 (MinIO)" 절에 있다.
# MC_BIN, MINIO_ENDPOINT 는 로컬에서 시험할 때만 바꾼다.
# ==========================================================================
set -eu

BUCKET="yuunnmy-review"
OTHER_BUCKET="myworld-files"
ALIAS="protect"
TEST_PREFIX="ops-restore-test/"
BACKUP_USER="myworld-backup"
BACKUP_POLICY="myworld-backup-read"
CHECK_ALIAS="backupcheck"

# 규칙은 여기 한 곳에서만 정한다. 한 칸이 규칙 하나: "최상위 접두:규칙 ID:지난 버전을 지우는 날 수".
# apply 가 거는 규칙, check 가 기대하는 규칙, 규칙이 덮는 접두 목록이 모두 여기서 나온다.
#   reviews/  지우거나 덮어쓴 리뷰 사진을 되살릴 여유
#   desktop/  데스크톱 앱 zip 은 커서 짧게 둔다
RULES="reviews/:reviews-noncurrent:30 desktop/:desktop-noncurrent:7"

MC="${MC_BIN:-mc}"
ENDPOINT="${MINIO_ENDPOINT:-http://localhost:9000}"
TMP_ROOT="${TMPDIR:-/tmp}"
TEST_KEY=""
CONNECTED=""
NL='
'
CR=$(printf '\r')

say() { printf '%s\n' "$*"; }
note() { printf '%s\n' "$*" >&2; }
die() { printf '실패: %s\n' "$*" >&2; exit 1; }

rule_prefix() { say "${1%%:*}"; }
rule_id() { r=${1#*:}; say "${r%%:*}"; }
rule_days() { say "${1##*:}"; }

covered_prefixes() {
  sep=""
  for rule in $RULES; do
    printf '%s%s' "$sep" "$(rule_prefix "$rule")"
    sep=" "
  done
}

# 시험 접두 아래의 모든 버전과 삭제 표시를 지운다. 경로는 변수로 잇지 않고 글자 그대로 적는다(빈 변수로 버킷 전체를 지우는 일이 없게).
# 키 하나에 --versions 만 주면 mc 가 아무것도 지우지 않아서 접두에 --recursive 로 지운다.
purge_test() {
  "$MC" rm --recursive --versions --force "$ALIAS/yuunnmy-review/ops-restore-test/" >/dev/null
}

# 끝날 때마다 돈다(정상 종료, 실패, INT·TERM·HUP·PIPE). 출력은 하지 않는다: 읽는 쪽이 이미 없을 수 있다.
cleanup() {
  trap '' INT TERM HUP PIPE
  if [ -n "$TEST_KEY" ] && [ -n "$CONNECTED" ]; then
    purge_test 2>/dev/null || true
  fi
  if [ -n "${MC_CONFIG_DIR:-}" ] && [ -d "$MC_CONFIG_DIR" ]; then
    rm -rf "$MC_CONFIG_DIR"
  fi
}

# 전 실행이 강제로 죽어 남긴 임시 설정 폴더(접속 값이 들어 있다)를 지운다. 그 pid 가 살아 있으면 건드리지 않고 알린다.
sweep_stale() {
  for dir in "$TMP_ROOT"/mc-buckets-*; do
    [ -d "$dir" ] || continue
    pid=${dir##*-}
    case "$pid" in
      '' | *[!0-9]*) continue ;;
    esac
    # 신호를 보낼 수 없다는 답을 죽었다로 읽지 않도록 /proc 으로 본다.
    if [ -d "/proc/$pid" ]; then
      say "주의: 다른 실행(pid $pid)의 임시 설정 폴더가 있다. 그 실행이 끝났는데도 남아 있으면 forget-alias 로 지운다." >&2
    else
      rm -rf "$dir"
      say "전 실행이 남긴 임시 설정 폴더 하나를 지웠다(pid $pid)." >&2
    fi
  done
}

connect() {
  [ -n "${MINIO_ROOT_USER:-}" ] || die "MINIO_ROOT_USER 가 없다. MinIO 파드 안에서 돌린다."
  [ -n "${MINIO_ROOT_PASSWORD:-}" ] || die "MINIO_ROOT_PASSWORD 가 없다. MinIO 파드 안에서 돌린다."
  umask 077
  sweep_stale
  MC_CONFIG_DIR="$TMP_ROOT/mc-buckets-$$"
  export MC_CONFIG_DIR
  trap cleanup EXIT
  trap 'exit 1' INT TERM HUP PIPE
  mkdir "$MC_CONFIG_DIR" || { MC_CONFIG_DIR=""; die "임시 설정 폴더를 만들지 못했다."; }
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

# 글 $1 의 줄 수. 빈 글은 0.
lines_in() {
  if [ -z "$1" ]; then say 0; else printf '%s\n' "$1" | count_lines; fi
}

# 현재 객체 수. $1 = 별칭 뒤 경로
count_objects() {
  out=$("$MC" ls --recursive "$ALIAS/$1") || die "$1 목록을 읽지 못했다."
  lines_in "$out"
}

# 버전 수(현재 버전 + 지난 버전 + 삭제 표시). $1 = 별칭 뒤 경로
count_versions() {
  out=$("$MC" ls --recursive --versions "$ALIAS/$1") || die "$1 버전 목록을 읽지 못했다."
  lines_in "$out"
}

bucket_exists() { "$MC" stat "$ALIAS/$1" >/dev/null 2>&1; }

# 공백·줄바꿈을 뺀 한 줄. mc ls --json 의 한 줄에서 버전 id 를 꺼낼 때만 쓴다.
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

# JSON 을 "경로=값" 줄들로 푼다. 값을 글자열로 찾지 않고 칸마다 견주려고 쓴다.
#   {"Rules":[{"ID":"a","X":{"Days":30}}]}  →  Rules.0.ID="a"  /  Rules.0.X.Days=30
# 글자 값은 따옴표째, 숫자·true·false·null 은 그대로 낸다. 빈 {} 와 [] 도 한 줄로 낸다(칸이 있다는 것을 놓치지 않게).
# JSON 이 아니거나 중간에 끊겼거나 키에 . 이 있으면 1 로 끝난다.
flatten() {
  fs=$1
  fpath=""
  fkinds=""
  fstate="value"
  ffresh=0
  fseen=0
  while [ -n "$fs" ]; do
    fc=${fs%"${fs#?}"}
    fs=${fs#?}
    case "$fc" in
      ' ' | '	' | "$NL" | "$CR") ;;
      '{')
        fkinds="${fkinds}o"
        fstate="key"
        ffresh=1
        fseen=1
        ;;
      '[')
        fkinds="${fkinds}a"
        fpath="$fpath.0"
        fstate="value"
        ffresh=1
        fseen=1
        ;;
      '}')
        case "$fkinds" in *o) ;; *) return 1 ;; esac
        if [ "$ffresh" = 1 ]; then printf '%s=%s\n' "${fpath#.}" "{}"; fi
        ffresh=0
        fkinds=${fkinds%?}
        case "$fkinds" in *o) fpath=${fpath%.*} ;; esac
        ;;
      ']')
        case "$fkinds" in *a) ;; *) return 1 ;; esac
        fpath=${fpath%.*}
        if [ "$ffresh" = 1 ]; then printf '%s=%s\n' "${fpath#.}" "[]"; fi
        ffresh=0
        fkinds=${fkinds%?}
        case "$fkinds" in *o) fpath=${fpath%.*} ;; esac
        ;;
      ':') fstate="value" ;;
      ',')
        ffresh=0
        case "$fkinds" in
          *a)
            flast=${fpath##*.}
            fpath="${fpath%.*}.$((flast + 1))"
            fstate="value"
            ;;
          *o) fstate="key" ;;
          *) return 1 ;;
        esac
        ;;
      '"')
        fstr=""
        while :; do
          [ -n "$fs" ] || return 1
          fc=${fs%"${fs#?}"}
          fs=${fs#?}
          case "$fc" in
            '"') break ;;
            "$NL") return 1 ;;
            '\')
              fstr="$fstr$fc${fs%"${fs#?}"}"
              fs=${fs#?}
              ;;
            *) fstr="$fstr$fc" ;;
          esac
        done
        ffresh=0
        fseen=1
        if [ "$fstate" = "key" ]; then
          case "$fstr" in
            '' | *.* | *=*) return 1 ;;
          esac
          fpath="$fpath.$fstr"
          fstate="colon"
        else
          printf '%s="%s"\n' "${fpath#.}" "$fstr"
          case "$fkinds" in *o) fpath=${fpath%.*} ;; esac
        fi
        ;;
      *)
        [ "$fstate" = "value" ] || return 1
        flit="$fc"
        while [ -n "$fs" ]; do
          fc=${fs%"${fs#?}"}
          case "$fc" in
            ',' | '}' | ']' | ' ' | '	' | "$NL" | "$CR") break ;;
          esac
          flit="$flit$fc"
          fs=${fs#?}
        done
        ffresh=0
        fseen=1
        printf '%s=%s\n' "${fpath#.}" "$flit"
        case "$fkinds" in *o) fpath=${fpath%.*} ;; esac
        ;;
    esac
  done
  [ -z "$fkinds" ] && [ "$fseen" = 1 ]
}

# 글 $1 에 줄 $2 가 통째로 있는가.
has_line() {
  case "$NL$1$NL" in
    *"$NL$2$NL"*) return 0 ;;
  esac
  return 1
}

# 줄 묶음 $1 과 $2 가 같은 묶음인가(순서는 보지 않는다). $2 의 줄은 서로 달라야 한다.
same_lines() {
  [ "$(lines_in "$1")" = "$(lines_in "$2")" ] || return 1
  rest_lines=$2
  while [ -n "$rest_lines" ]; do
    one_line=${rest_lines%%"$NL"*}
    has_line "$1" "$one_line" || return 1
    case "$rest_lines" in
      *"$NL"*) rest_lines=${rest_lines#*"$NL"} ;;
      *) rest_lines="" ;;
    esac
  done
  return 0
}

# 줄 묶음 $1 에서 "$2" 로 시작하는 줄만, 그 머리를 떼고 낸다.
lines_under() {
  [ -n "$1" ] || return 0
  printf '%s\n' "$1" | while IFS= read -r l; do
    case "$l" in
      "$2"*) printf '%s\n' "${l#"$2"}" ;;
    esac
  done
}

# 버전 보관 상태를 한 낱말로: 켜짐 / 켜짐-예외 / 멈춤 / 꺼짐 / 모름.
# "켜짐" 은 status 가 Enabled 이고 그 밖의 칸(제외 접두, 폴더 제외 등)이 하나도 없을 때뿐이다.
versioning_state() {
  info=$("$MC" version info --json "$ALIAS/$1" 2>/dev/null) || { say "모름"; return 0; }
  flat=$(flatten "$info") || { say "모름"; return 0; }
  vlines=$(lines_under "$flat" "versioning.")
  vstatus=""
  vextra=""
  rest_lines=$vlines
  while [ -n "$rest_lines" ]; do
    one_line=${rest_lines%%"$NL"*}
    case "$one_line" in
      'status="Enabled"') vstatus="enabled" ;;
      'status="Suspended"') vstatus="suspended" ;;
      'status=""') ;;
      'MFADelete=""') ;;
      *) vextra="y" ;;
    esac
    case "$rest_lines" in
      *"$NL"*) rest_lines=${rest_lines#*"$NL"} ;;
      *) rest_lines="" ;;
    esac
  done
  case "$vstatus$vextra" in
    enabled) say "켜짐" ;;
    enabledy) say "켜짐-예외" ;;
    suspended*) say "멈춤" ;;
    y) say "모름" ;;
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
  covered=$(covered_prefixes)
  for p in $(top_names "$BUCKET"); do
    hit=""
    for c in $covered; do
      if [ "$p" = "$c" ]; then hit="y"; fi
    done
    if [ -z "$hit" ]; then
      say "  ✗ 규칙이 덮지 않는 최상위 항목: $p (여기의 지난 버전은 지워지지 않는다)"
      bad=1
    fi
  done
  if [ "$bad" -eq 0 ]; then say "  ✓ 최상위 접두가 모두 규칙 안에 있다 ($covered)"; fi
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

# apply 가 거는 규칙. RULES 에서 만든다.
lifecycle_json() {
  printf '{"Rules":['
  sep=""
  for rule in $RULES; do
    printf '%s{"ID":"%s","Status":"Enabled","Filter":{"Prefix":"%s"},"Expiration":{"ExpiredObjectDeleteMarker":true},"NoncurrentVersionExpiration":{"NoncurrentDays":%s}}' \
      "$sep" "$(rule_id "$rule")" "$(rule_prefix "$rule")" "$(rule_days "$rule")"
    sep=","
  done
  printf ']}\n'
}

# 규칙 하나가 가져야 하는 칸 전부(flatten 모양). 이 밖의 칸이 하나라도 있으면 다른 규칙으로 본다.
expected_rule() {
  printf 'ID="%s"\nStatus="Enabled"\nFilter.Prefix="%s"\nExpiration.ExpiredObjectDeleteMarker=true\nNoncurrentVersionExpiration.NoncurrentDays=%s' \
    "$(rule_id "$1")" "$(rule_prefix "$1")" "$(rule_days "$1")"
}

# 버킷의 lifecycle 이 RULES 와 정확히 같은가. 규칙 수, 규칙마다 모든 칸의 값이 같아야 하고 남는 칸이 없어야 한다.
check_rules() {
  raw=$("$MC" ilm rule export "$ALIAS/$BUCKET" 2>/dev/null) || raw=""
  if [ -z "$raw" ]; then
    say "  ✗ lifecycle 규칙이 없다"
    return 1
  fi
  flat=$(flatten "$raw") || {
    say "  ✗ 내보낸 규칙을 읽지 못했다(JSON 모양이 아니다)"
    return 1
  }
  total=$(lines_in "$flat")
  want_count=0
  for rule in $RULES; do want_count=$((want_count + 1)); done

  bad=0
  used=0
  i=0
  while :; do
    got=$(lines_under "$flat" "Rules.$i.")
    [ -n "$got" ] || break
    used=$((used + $(lines_in "$got")))
    eval "rule_lines_$i=\$got"
    i=$((i + 1))
  done
  have_count=$i
  if [ "$used" != "$total" ]; then
    say "  ✗ 규칙 밖에 기대하지 않은 칸이 있다"
    bad=1
  fi
  if [ "$have_count" != "$want_count" ]; then
    say "  ✗ 규칙이 $have_count 개다(기대 $want_count 개)"
    bad=1
  fi
  for rule in $RULES; do
    want=$(expected_rule "$rule")
    matches=0
    i=0
    while [ "$i" -lt "$have_count" ]; do
      eval "got=\$rule_lines_$i"
      if same_lines "$got" "$want"; then matches=$((matches + 1)); fi
      i=$((i + 1))
    done
    label="$(rule_prefix "$rule") 지난 버전 $(rule_days "$rule")일 + 혼자 남은 삭제 표시 ($(rule_id "$rule"), Enabled)"
    if [ "$matches" = 1 ]; then
      say "  ✓ 규칙이 기대와 정확히 같다: $label"
    else
      say "  ✗ 기대와 정확히 같은 규칙이 없다: $label"
      bad=1
    fi
  done
  if [ "$bad" -eq 0 ]; then say "  ✓ 그 밖의 규칙·칸 없음(현재 버전 만료·이동, 크기·태그 필터, 꺼진 규칙 등)"; fi
  return "$bad"
}

run_check() {
  ok=0
  state=$(versioning_state "$BUCKET")
  case "$state" in
    켜짐) say "  ✓ 버전 보관 켜짐(제외 접두 없음)" ;;
    켜짐-예외)
      say "  ✗ 버전 보관이 켜져 있지만 제외 접두 같은 예외 설정이 있다(그 접두는 버전이 남지 않는다)"
      ok=1
      ;;
    *)
      say "  ✗ 버전 보관: $state"
      ok=1
      ;;
  esac
  check_rules || ok=1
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
    die "확인에서 걸렸다. 위 ✗ 줄을 본다. 다음 단계로 가지 않는다."
  fi
}

cmd_apply() {
  connect
  say "-- 적용 전"
  show_bucket "$BUCKET"
  "$MC" mb --ignore-existing "$ALIAS/$BUCKET" >/dev/null || die "버킷을 만들지 못했다."
  before_objects=$(count_objects "$BUCKET")
  before_versions=$(count_versions "$BUCKET")
  "$MC" version enable "$ALIAS/$BUCKET" >/dev/null || die "버전 보관을 켜지 못했다."
  lifecycle_json > "$MC_CONFIG_DIR/lifecycle.json"
  "$MC" ilm rule import "$ALIAS/$BUCKET" < "$MC_CONFIG_DIR/lifecycle.json" >/dev/null || die "규칙을 걸지 못했다."
  say "-- 적용 후"
  say "== $BUCKET"
  "$MC" ilm rule ls "$ALIAS/$BUCKET"
  after_objects=$(count_objects "$BUCKET")
  after_versions=$(count_versions "$BUCKET")
  say "  현재 객체: 적용 전 $before_objects 개, 적용 후 $after_objects 개"
  say "  버전: 적용 전 $before_versions 개, 적용 후 $after_versions 개"
  if run_check; then
    say "적용과 확인 통과"
  else
    die "적용했지만 확인에서 걸렸다. 위 ✗ 줄을 본다. 다음 단계로 가지 않는다."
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
    if [ "$body" = "restore-test v1" ]; then v1_id="$id"; fi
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

# 서비스에서 이미 지운 리뷰 하나의 남은 지난 버전과 삭제 표시를 지운다. 되돌릴 수 없다.
# 살아 있는 사진은 지우지 않는다. 두 겹으로 막는다:
#   1) 그 접두에 현재 객체(삭제 표시가 아닌 최신 버전)가 하나라도 있으면 거절한다. 개수만 보는 실행에서도,
#      지우는 실행에서도 보고, 지우는 실행은 지우기 바로 앞에서 다시 센다.
#   2) 지울 때 mc rm 에 --non-current 를 준다. 이것은 지난 버전과, 최신이 삭제 표시인 객체만 지우고
#      살아 있는 현재 버전은 남긴다. 검사와 지우기 사이에 사진이 올라와도 그 사진은 남는다.
# 접두는 reviews/<리뷰 id>/ 꼴만 받는다. 끝 / 가 없으면 reviews/R00A 가 reviews/R00AB/ 까지 지우므로 거절한다.
refuse_live() {
  live=$(count_objects "$BUCKET/reviews/$1/")
  if [ "$live" != "0" ]; then
    die "거절: 그 접두에 현재 객체 $live 개가 있다(살아 있는 리뷰). 아무것도 지우지 않았다. 이 명령은 서비스에서 리뷰를 지운 뒤 남은 지난 버전만 지운다."
  fi
}

cmd_purge_versions() {
  prefix="$1"
  confirm="$2"
  case "$prefix" in
    reviews/*/) ;;
    *) die "접두는 reviews/<리뷰 id>/ 꼴이어야 한다. 끝에 / 를 붙인다." ;;
  esac
  seg=${prefix#reviews/}
  seg=${seg%/}
  case "$seg" in
    '' | *[!A-Za-z0-9_-]*) die "접두는 reviews/<리뷰 id>/ 한 단계만 받는다(리뷰 id 는 글자·숫자·-·_ 만)." ;;
  esac
  connect
  refuse_live "$seg"
  versions=$(count_versions "$BUCKET/reviews/$seg/")
  say "== 그 리뷰 접두: 현재 객체 0 개, 지난 버전·삭제 표시 $versions 개"
  if [ "$versions" = "0" ]; then
    say "지울 것이 없다"
    return 0
  fi
  if [ -z "$confirm" ]; then
    say "아무것도 지우지 않았다. 이 $versions 개를 되돌릴 수 없게 지우려면 같은 명령 끝에 수 $versions 을 붙여 다시 돌린다."
    return 0
  fi
  [ "$confirm" = "$versions" ] || die "적은 수($confirm)가 지금 지난 버전·삭제 표시 수($versions)와 다르다. 아무것도 지우지 않았다."
  before_all=$(count_versions "$BUCKET")
  refuse_live "$seg"
  "$MC" rm --recursive --versions --non-current --force "$ALIAS/yuunnmy-review/reviews/$seg/" >/dev/null || die "지우지 못했다. 같은 명령을 수 없이 다시 돌려 남은 수를 본다."
  left=$(count_versions "$BUCKET/reviews/$seg/")
  live=$(count_objects "$BUCKET/reviews/$seg/")
  after_all=$(count_versions "$BUCKET")
  say "  지운 뒤 그 접두: 현재 객체 $live 개, 버전 $left 개. 버킷 전체 버전: $before_all 개 → $after_all 개"
  if [ "$live" != "0" ]; then
    die "지우는 사이에 그 접두에 현재 객체 $live 개가 올라왔다. 그 현재 객체는 지우지 않았다. status 로 다시 본다."
  fi
  [ "$left" = "0" ] || die "그 접두에 버전 $left 개가 남았다. 같은 명령을 수 없이 다시 돌려 본다."
  if [ "$after_all" != "$((before_all - versions))" ]; then
    die "버킷 전체 버전 수가 지운 만큼만 줄지 않았다. 그 사이 서비스가 올리거나 지운 것인지 status 로 다시 본다."
  fi
  say "그 리뷰 접두의 지난 버전·삭제 표시 $versions 개를 지웠다"
}

cmd_suspend() {
  connect
  say "-- 멈추기 전"
  show_bucket "$BUCKET"
  "$MC" version suspend "$ALIAS/$BUCKET" >/dev/null || die "버전 보관을 멈추지 못했다."
  say "-- 멈춘 뒤"
  say "== $BUCKET 버전 보관: $(versioning_state "$BUCKET")"
  say "  현재 객체 $(count_objects "$BUCKET") 개, 버전 $(count_versions "$BUCKET") 개"
  say "  이제 지우거나 덮어쓴 것은 되살릴 수 없다. 다시 켜려면 apply."
  say "  이미 생긴 지난 버전은 규칙이 지울 때까지 남는다. 규칙은 지우지 않았다."
  say "  두 수가 같아지면 remove-lifecycle 로 규칙을 지울 수 있다."
}

cmd_remove_lifecycle() {
  connect
  objects=$(count_objects "$BUCKET")
  versions=$(count_versions "$BUCKET")
  if [ "$objects" != "$versions" ]; then
    die "지난 버전이나 삭제 표시가 남아 있다(현재 객체 $objects 개, 버전 $versions 개). 규칙을 지우면 이것들이 영영 남는다."
  fi
  case "$(versioning_state "$BUCKET")" in
    켜짐*) die "버전 보관이 켜져 있다. 규칙만 지우면 지난 버전이 끝없이 쌓인다. 먼저 suspend." ;;
  esac
  "$MC" ilm rule rm --all --force "$ALIAS/$BUCKET" >/dev/null || die "규칙을 지우지 못했다."
  say "== $BUCKET lifecycle 규칙을 모두 지웠다"
}

# 백업 전용 계정의 정책. 모든 버킷의 읽기와 목록만 준다(버킷이 늘어도 백업에서 빠지지 않게). 쓰기·삭제·설정·관리는 없다.
# 둘째 문장(Deny)이 없으면 MinIO 는 사용자가 자기 서비스 계정(접속 키)을 만들고 자기 비밀 키를 바꾸게 둔다. 그래서 그 액션들을
# Deny 한다. 관리자가 하는 키 재발급(backup-key)은 이 Deny 와 상관없이 된다.
# 임시 키 발급은 정책으로 막을 수 없다. 그래서 backup-key 와 backup-key-remove 가 딸린 임시 키를 거두고(revoke_temp_keys),
# backup-key-status 가 남은 것이 없는지 본다.
backup_policy_json() {
  printf '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:GetBucketLocation","s3:GetObject","s3:ListAllMyBuckets","s3:ListBucket"],"Resource":["arn:aws:s3:::*"]},{"Effect":"Deny","Action":["admin:CreateServiceAccount","admin:CreateUser","admin:ListServiceAccounts","admin:RemoveServiceAccount","admin:UpdateServiceAccount"]}]}\n'
}

# 정책이 가져야 하는 칸 전부(flatten 모양). MinIO 는 Action 의 순서를 부를 때마다 다르게 돌려주므로 Action 은 자리 번호를 떼고 견준다.
expected_backup_policy() {
  printf 'Version="2012-10-17"\nStatement.0.Effect="Allow"\nStatement.0.Action="s3:GetBucketLocation"\nStatement.0.Action="s3:GetObject"\nStatement.0.Action="s3:ListAllMyBuckets"\nStatement.0.Action="s3:ListBucket"\nStatement.0.Resource.0="arn:aws:s3:::*"\nStatement.1.Effect="Deny"\nStatement.1.Action="admin:CreateServiceAccount"\nStatement.1.Action="admin:CreateUser"\nStatement.1.Action="admin:ListServiceAccounts"\nStatement.1.Action="admin:RemoveServiceAccount"\nStatement.1.Action="admin:UpdateServiceAccount"'
}

# 줄 묶음 $1 에서 Statement.<문장>.Action.<자리>= 의 자리 번호를 뗀다(문장 번호는 둔다).
without_action_index() {
  [ -n "$1" ] || return 0
  printf '%s\n' "$1" | while IFS= read -r l; do
    case "$l" in
      Statement.[0-9].Action.[0-9]=*) printf '%s=%s\n' "${l%%.[0-9]=*}" "${l#*=}" ;;
      *) printf '%s\n' "$l" ;;
    esac
  done
}

# 백업 계정에 딸린 임시 키를 모두 거둔다. 계정이 없어도 그 이름으로 남은 것을 거둔다.
revoke_temp_keys() {
  "$MC" admin accesskey sts-revoke "$ALIAS" "$BACKUP_USER" --all >/dev/null 2>&1
}

# 백업 계정에 딸린 서비스 계정(접속 키)과 임시 키가 하나도 없으면 0. 읽지 못했거나 모양이 뜻밖이어도 1.
no_extra_keys() {
  keys=$("$MC" admin accesskey ls --json "$ALIAS" "$BACKUP_USER" 2>/dev/null) || return 1
  case "$keys" in
    *'"status":"success"'*) ;;
    *) return 1 ;;
  esac
  case "$keys" in
    *'"svcaccs":null'*) ;;
    *) return 1 ;;
  esac
  case "$keys" in
    *'"stsKeys":null'*) ;;
    *) return 1 ;;
  esac
  return 0
}

# 계정이 켜져 있고 정책 하나만 붙어 있으며 그 정책이 기대와 정확히 같은가. 결과 줄은 표준 오류로 낸다.
check_backup_account() {
  ok=0
  info=$("$MC" admin user info --json "$ALIAS" "$BACKUP_USER" 2>/dev/null) || info=""
  flat=$(flatten "$info") || flat=""
  if has_line "$flat" 'userStatus="enabled"'; then
    note "  ✓ 계정 $BACKUP_USER 이 켜져 있다"
  else
    note "  ✗ 계정 $BACKUP_USER 이 없거나 꺼져 있다"
    ok=1
  fi
  if has_line "$flat" "policyName=\"$BACKUP_POLICY\"" && [ -z "$(lines_under "$flat" "memberOf")" ]; then
    note "  ✓ 붙은 정책은 $BACKUP_POLICY 하나다(그룹 없음)"
  else
    note "  ✗ 붙은 정책이 $BACKUP_POLICY 하나가 아니다"
    ok=1
  fi
  raw=$("$MC" admin policy info --json "$ALIAS" "$BACKUP_POLICY" 2>/dev/null) || raw=""
  flat=$(flatten "$raw") || flat=""
  if same_lines "$(without_action_index "$(lines_under "$flat" "policyInfo.Policy.")")" "$(expected_backup_policy)"; then
    note "  ✓ 정책이 기대와 정확히 같다: 모든 버킷의 GetObject, ListBucket, GetBucketLocation, ListAllMyBuckets 허용과 서비스 계정·비밀 키 바꾸기 Deny 뿐"
  else
    note "  ✗ 정책 $BACKUP_POLICY 가 없거나 기대와 다르다"
    ok=1
  fi
  if no_extra_keys; then
    note "  ✓ 계정에 딸린 서비스 계정·임시 키가 0개다"
  else
    note "  ✗ 계정에 딸린 서비스 계정이나 임시 키가 있다(또는 목록을 읽지 못했다). 주인에게 알린 뒤 backup-key 로 키를 다시 낸다(임시 키를 거두고 비밀 키를 바꾼다). 그래도 걸리면 backup-key-remove 뒤 backup-key"
    ok=1
  fi
  return "$ok"
}

# 확인에서 걸리면 계정을 꺼 두고 끝낸다. 키는 내지 않는다.
refuse_backup_key() {
  "$MC" admin user disable "$ALIAS" "$BACKUP_USER" >/dev/null 2>&1 || true
  die "$* 계정 $BACKUP_USER 을 꺼 두었고 키는 내지 않았다."
}

cmd_backup_key() {
  connect
  for tool in od tr; do
    command -v "$tool" >/dev/null 2>&1 || die "필요한 도구가 없다: $tool"
  done
  bucket_exists "$BUCKET" || die "버킷 $BUCKET 이 없다."
  [ "$(count_versions "$BUCKET/$TEST_PREFIX")" = "0" ] || die "시험 접두 $TEST_PREFIX 에 남은 것이 있다. 먼저 clean-test."
  before_objects=$(count_objects "$BUCKET")
  before_versions=$(count_versions "$BUCKET")
  note "== 백업 전용 계정 $BACKUP_USER (정책 $BACKUP_POLICY)"

  backup_policy_json > "$MC_CONFIG_DIR/backup-policy.json"
  "$MC" admin policy create "$ALIAS" "$BACKUP_POLICY" "$MC_CONFIG_DIR/backup-policy.json" >/dev/null 2>&1 || die "정책을 만들지 못했다."
  secret=$(od -An -N20 -tx1 /dev/urandom | tr -d ' \n')
  [ "${#secret}" = 40 ] || die "비밀 키를 만들지 못했다."
  "$MC" admin user add "$ALIAS" >/dev/null 2>&1 <<EOF || die "계정을 만들지 못했다."
$BACKUP_USER
$secret
EOF
  "$MC" admin policy attach "$ALIAS" "$BACKUP_POLICY" --user "$BACKUP_USER" >/dev/null 2>&1 || true
  "$MC" admin user enable "$ALIAS" "$BACKUP_USER" >/dev/null 2>&1 || die "계정을 켜지 못했다."
  # 새 키를 내기 전에 계정에 딸린 임시 키를 모두 거둔다.
  revoke_temp_keys || refuse_backup_key "계정에 딸린 임시 키를 거두지 못했다."
  note "  ✓ 계정에 딸린 임시 키를 모두 거뒀다"
  check_backup_account || refuse_backup_key "계정이나 정책이 기대와 다르다."

  "$MC" alias set "$CHECK_ALIAS" "$ENDPOINT" >/dev/null 2>&1 <<EOF || refuse_backup_key "새 키로 접속하지 못했다."
$BACKUP_USER
$secret
EOF
  TEST_KEY="${TEST_PREFIX}backup-key-probe-$$.txt"
  put_text "$TEST_KEY" "backup-key probe"

  listed=$("$MC" ls --json "$CHECK_ALIAS/" 2>/dev/null) || refuse_backup_key "새 키로 버킷 목록을 읽지 못했다."
  [ "$(lines_in "$listed")" != "0" ] || refuse_backup_key "새 키에 버킷이 하나도 보이지 않는다."
  body=$("$MC" cat "$CHECK_ALIAS/$BUCKET/$TEST_KEY" 2>/dev/null) || refuse_backup_key "새 키로 객체를 읽지 못했다."
  [ "$body" = "backup-key probe" ] || refuse_backup_key "새 키로 읽은 내용이 다르다."
  note "  ✓ 새 키로 버킷 목록($(lines_in "$listed")개)과 객체를 읽는다"

  if printf 'x' | "$MC" pipe "$CHECK_ALIAS/$BUCKET/${TEST_PREFIX}backup-key-denied-$$.txt" >/dev/null 2>&1; then
    refuse_backup_key "새 키로 $BUCKET 에 쓰기가 됐다."
  fi
  if bucket_exists "$OTHER_BUCKET"; then
    if printf 'x' | "$MC" pipe "$CHECK_ALIAS/$OTHER_BUCKET/${TEST_PREFIX}backup-key-denied-$$.txt" >/dev/null 2>&1; then
      "$MC" rm --recursive --versions --force "$ALIAS/myworld-files/ops-restore-test/" >/dev/null 2>&1 || true
      refuse_backup_key "새 키로 $OTHER_BUCKET 에 쓰기가 됐다."
    fi
  fi
  note "  ✓ 새 키의 쓰기는 거절된다"
  if "$MC" rm "$CHECK_ALIAS/$BUCKET/$TEST_KEY" >/dev/null 2>&1; then
    refuse_backup_key "새 키로 삭제가 됐다."
  fi
  body=$("$MC" cat "$ALIAS/$BUCKET/$TEST_KEY" 2>/dev/null) || body=""
  [ "$body" = "backup-key probe" ] || refuse_backup_key "새 키의 삭제 시도 뒤 시험 객체가 달라졌다."
  note "  ✓ 새 키의 삭제는 거절된다"
  if "$MC" admin info "$CHECK_ALIAS" >/dev/null 2>&1; then
    refuse_backup_key "새 키로 관리 명령이 됐다."
  fi
  if "$MC" admin user list "$CHECK_ALIAS" >/dev/null 2>&1; then
    refuse_backup_key "새 키로 계정 목록이 보였다."
  fi
  note "  ✓ 새 키의 관리 명령은 거절된다"
  made=0
  if "$MC" admin accesskey create "$CHECK_ALIAS" >/dev/null 2>&1; then made=1; fi
  if "$MC" admin user svcacct add "$CHECK_ALIAS" "$BACKUP_USER" >/dev/null 2>&1; then made=1; fi
  if "$MC" admin accesskey ls "$CHECK_ALIAS" >/dev/null 2>&1; then made=1; fi
  # 새 키로 자기 비밀 키를 바꿀 수 있으면 안 된다. 바뀌었다면 아래에서 계정째 지운다.
  other=$(od -An -N20 -tx1 /dev/urandom | tr -d ' \n')
  if "$MC" admin user add "$CHECK_ALIAS" >/dev/null 2>&1 <<EOF
$BACKUP_USER
$other
EOF
  then made=1; fi
  other=""
  if [ "$made" != 0 ] || ! no_extra_keys; then
    # 만들어진 키가 남지 않게 임시 키를 거두고 계정째 지운다(딸린 서비스 계정도 함께 지워진다).
    revoke_temp_keys || true
    "$MC" admin user remove "$ALIAS" "$BACKUP_USER" >/dev/null 2>&1 || true
    revoke_temp_keys || true
    purge_test || true
    TEST_KEY=""
    die "새 키로 자기 서비스 계정을 만들거나 보거나 자기 비밀 키를 바꿀 수 있었다. 계정 $BACKUP_USER 을 지웠고 키는 내지 않았다."
  fi
  note "  ✓ 새 키로 자기 서비스 계정을 만들거나 볼 수 없고 자기 비밀 키를 바꿀 수 없다(딸린 키 0개)"

  purge_test || die "시험 객체의 버전을 지우지 못했다. clean-test 를 돌린다. 키는 내지 않았다."
  TEST_KEY=""
  after_objects=$(count_objects "$BUCKET")
  after_versions=$(count_versions "$BUCKET")
  note "  현재 객체: 시작 $before_objects 개, 끝 $after_objects 개. 버전: 시작 $before_versions 개, 끝 $after_versions 개"
  if [ "$after_objects" != "$before_objects" ] || [ "$after_versions" != "$before_versions" ]; then
    die "개수가 시작과 다르다. 그 사이 서비스가 올리거나 지운 것인지 status 로 다시 본다. 키는 내지 않았다(다시 돌리면 새 키가 나온다)."
  fi
  # 확인하는 동안 생긴 것이 없게 한 번 더 거두고 본다.
  revoke_temp_keys || refuse_backup_key "계정에 딸린 임시 키를 거두지 못했다."
  no_extra_keys || refuse_backup_key "계정에 딸린 서비스 계정이나 임시 키가 남아 있다."
  note "백업 전용 키 확인 통과. 표준 출력의 두 줄을 시크릿 myworld-minio-backup-secret 으로 넘긴다."
  printf 'BACKUP_ACCESS_KEY=%s\nBACKUP_SECRET_KEY=%s\n' "$BACKUP_USER" "$secret"
}

cmd_backup_key_status() {
  connect
  note "== 백업 전용 계정 $BACKUP_USER"
  if check_backup_account; then
    say "확인 통과"
  else
    die "확인에서 걸렸다. 위 ✗ 줄을 본다."
  fi
}

cmd_backup_key_remove() {
  connect
  # 딸린 임시 키는 계정을 지우기 전과 뒤에 모두 거둔다. 뒤의 것이 실패하면 실패로 끝낸다.
  revoked=0
  if revoke_temp_keys; then revoked=1; fi
  "$MC" admin user remove "$ALIAS" "$BACKUP_USER" >/dev/null 2>&1 || say "계정 $BACKUP_USER 이 없거나 지우지 못했다"
  "$MC" admin policy remove "$ALIAS" "$BACKUP_POLICY" >/dev/null 2>&1 || say "정책 $BACKUP_POLICY 가 없거나 지우지 못했다"
  if revoke_temp_keys; then revoked=2; fi
  [ "$revoked" = 2 ] || die "계정 $BACKUP_USER 에 딸린 임시 키를 거두지 못했다. 같은 명령을 다시 돌린다."
  if "$MC" admin user info "$ALIAS" "$BACKUP_USER" >/dev/null 2>&1; then
    die "계정 $BACKUP_USER 이 아직 있다."
  fi
  if "$MC" admin policy info "$ALIAS" "$BACKUP_POLICY" >/dev/null 2>&1; then
    die "정책 $BACKUP_POLICY 가 아직 있다."
  fi
  say "계정 $BACKUP_USER 과 정책 $BACKUP_POLICY 가 없고 딸린 임시 키를 거뒀다. 시크릿 myworld-minio-backup-secret 은 kubectl 로 따로 지운다."
}

# 파드에 남은 접속 별칭을 모두 지우고, 남은 것이 없는지 본다. MinIO 에 접속하지 않는다.
cmd_forget_alias() {
  dir="${HOME:-/tmp}/.mc"
  if [ -e "$dir" ]; then
    rm -rf "$dir"
    say "$dir 를 지웠다(저장된 접속 별칭 포함)"
  else
    say "$dir 가 없다"
  fi
  removed=0
  for d in "$TMP_ROOT"/mc-buckets-*; do
    [ -d "$d" ] || continue
    rm -rf "$d"
    removed=$((removed + 1))
  done
  say "$TMP_ROOT 의 남은 임시 설정 폴더(mc-buckets-*) $removed 개를 지웠다"
  left=0
  for d in "$TMP_ROOT"/mc-buckets-* "$dir"; do
    if [ -e "$d" ]; then left=$((left + 1)); fi
  done
  [ "$left" = "0" ] || die "접속 별칭이 든 폴더가 $left 개 남았다."
  say "확인: $dir 와 $TMP_ROOT/mc-buckets-* 가 없다"
}

usage() {
  cat >&2 <<EOF
쓰는 법: sh -s -- <명령> [인자] < k8s/minio-buckets.sh
  status | check | restore-test | clean-test | forget-alias
  backup-key | backup-key-status | backup-key-remove
  apply $BUCKET | suspend $BUCKET | remove-lifecycle $BUCKET
  purge-versions $BUCKET reviews/<이미 지운 리뷰 id>/ [수]
EOF
  exit 2
}

# 바꾸는 명령은 버킷 이름을 다시 적어야 돈다.
need_bucket() {
  if [ "${1:-}" != "$BUCKET" ]; then
    say "이 명령은 버킷을 바꾼다. 버킷 이름을 인자로 다시 적어야 돈다: $2 $BUCKET" >&2
    say "아무것도 바꾸지 않았다. 먼저 status 로 지금 상태를 본다." >&2
    exit 2
  fi
}

main() {
  cmd="${1:-}"
  case "$cmd" in
    status) [ "$#" = 1 ] || usage; cmd_status ;;
    check) [ "$#" = 1 ] || usage; cmd_check ;;
    restore-test) [ "$#" = 1 ] || usage; cmd_restore_test ;;
    clean-test) [ "$#" = 1 ] || usage; cmd_clean_test ;;
    forget-alias) [ "$#" = 1 ] || usage; cmd_forget_alias ;;
    backup-key) [ "$#" = 1 ] || usage; cmd_backup_key ;;
    backup-key-status) [ "$#" = 1 ] || usage; cmd_backup_key_status ;;
    backup-key-remove) [ "$#" = 1 ] || usage; cmd_backup_key_remove ;;
    apply) need_bucket "${2:-}" apply; [ "$#" = 2 ] || usage; cmd_apply ;;
    suspend) need_bucket "${2:-}" suspend; [ "$#" = 2 ] || usage; cmd_suspend ;;
    remove-lifecycle) need_bucket "${2:-}" remove-lifecycle; [ "$#" = 2 ] || usage; cmd_remove_lifecycle ;;
    purge-versions)
      need_bucket "${2:-}" "purge-versions"
      if [ "$#" -lt 3 ] || [ "$#" -gt 4 ]; then usage; fi
      cmd_purge_versions "$3" "${4:-}"
      ;;
    *) usage ;;
  esac
}

main "$@" </dev/null
