#!/bin/sh
# ==========================================================================
# [myworld] k8s/minio-buckets.sh 의 백업 전용 키 명령(backup-key, backup-key-status, backup-key-remove) 시험.
# 가짜 mc 와 임시 폴더로만 돈다(네트워크·Docker·운영 접속 없음).
#
#   bash k8s/minio-buckets.test.sh          통과하면 0, 하나라도 틀리면 1
#
# 가짜 mc 는 계정·정책·딸린 키를 임시 폴더의 파일로 흉내 낸다. 접속 값과 이름은 모두 지어낸 것이다.
# 임시 폴더는 저장소 밖(mktemp)에 만들고 끝나면 지운다.
# ==========================================================================
set -u

SCRIPT="$(cd "$(dirname "$0")" && pwd)/minio-buckets.sh"
BASE=$(mktemp -d "${TMPDIR:-/tmp}/minio-buckets-test.XXXXXX") || exit 1
trap 'rm -rf "$BASE"' EXIT
PASSED=0
FAILED=0
CASE=""

mkdir "$BASE/bin"
cat > "$BASE/bin/mc" <<'FAKE'
#!/bin/sh
# 가짜 mc. 상태는 $FAKE_S3 아래의 파일이다:
#   user(계정이 있다. 내용은 enabled/disabled), secret(지금 비밀 키), policy.json, attached, sts(딸린 임시 키), svc(딸린 서비스 계정),
#   objects(한 줄에 "버킷/키<TAB>내용"), aliases/<별칭>(그 별칭이 쓴 접속 키와 비밀 키)
set -u
S3="$FAKE_S3"
[ -n "${MC_CONFIG_DIR:-}" ] || { echo "MC_CONFIG_DIR 없이 불렸다" >&2; exit 9; }
printf '%s\n' "$*" >> "$S3/calls"
TAB=$(printf '\t')
denied() { echo "Access Denied." >&2; exit 1; }
# 별칭 $1 이 관리자인가(백업 계정이 아닌가)
is_root() { [ -f "$S3/aliases/$1" ] && [ "$(sed -n 1p "$S3/aliases/$1")" = "fake-root" ]; }
# 백업 계정의 별칭이 지금도 쓸 수 있는가
backup_ok() {
  [ -f "$S3/aliases/$1" ] && [ -f "$S3/user" ] && [ "$(cat "$S3/user")" = enabled ] \
    && [ "$(sed -n 2p "$S3/aliases/$1")" = "$(cat "$S3/secret")" ]
}
target_of() { for a in "$@"; do case "$a" in -*) ;; */*) printf '%s' "$a"; return ;; esac; done; }

case "$1" in
  alias)
    name=$3
    IFS= read -r access || exit 1
    IFS= read -r secret || exit 1
    mkdir -p "$S3/aliases"
    if [ "$access" = "fake-root" ]; then
      [ "$secret" = "fake-root-secret" ] || exit 1
    else
      [ -f "$S3/user" ] && [ "$(cat "$S3/user")" = enabled ] && [ "$secret" = "$(cat "$S3/secret")" ] || exit 1
    fi
    printf '%s\n%s\n' "$access" "$secret" > "$S3/aliases/$name"
    ;;
  stat)
    t=$(target_of "$@"); [ -f "$S3/bucket.${t#*/}" ] || exit 1 ;;
  ls)
    t=$(target_of "$@"); a=${t%%/*}; rest=${t#*/}
    if ! is_root "$a"; then backup_ok "$a" || denied; fi
    case " $* " in
      *" --json "*)
        if [ -z "$rest" ]; then
          for f in "$S3"/bucket.*; do [ -f "$f" ] && printf '{"status":"success","type":"folder","key":"%s/"}\n' "${f##*bucket.}"; done
        else
          awk -F "$TAB" -v p="$rest" 'substr($1, 1, length(p)) == p { printf "{\"status\":\"success\",\"key\":\"x\"}\n" }' "$S3/objects"
        fi ;;
      *) awk -F "$TAB" -v p="$rest" 'substr($1, 1, length(p)) == p { print "[date] 1B STANDARD x" }' "$S3/objects" ;;
    esac ;;
  cat)
    t=$(target_of "$@"); a=${t%%/*}; rest=${t#*/}
    if ! is_root "$a"; then backup_ok "$a" || denied; fi
    awk -F "$TAB" -v k="$rest" '$1 == k { printf "%s", $2; f = 1 } END { exit(f ? 0 : 1) }' "$S3/objects" ;;
  pipe)
    t=$(target_of "$@"); a=${t%%/*}; rest=${t#*/}
    is_root "$a" || { [ -n "${FAKE_BACKUP_CAN_WRITE:-}" ] || denied; }
    body=$(cat)
    printf '%s\t%s\n' "$rest" "$body" >> "$S3/objects" ;;
  rm)
    t=$(target_of "$@"); a=${t%%/*}; rest=${t#*/}
    is_root "$a" || denied
    awk -F "$TAB" -v p="$rest" 'substr($1, 1, length(p)) != p' "$S3/objects" > "$S3/objects.new"; mv "$S3/objects.new" "$S3/objects" ;;
  admin)
    shift
    json=""
    args=""
    for a in "$@"; do case "$a" in --json) json=y ;; --all | --user) ;; *) args="$args $a" ;; esac; done
    # shellcheck disable=SC2086
    set -- $args
    sub="$1 ${2:-}"
    case "$sub" in
      "policy create")
        is_root "$3" || denied
        cp "$5" "$S3/policy.json" ;;
      "policy attach")
        is_root "$3" || denied
        : > "$S3/attached" ;;
      "policy info")
        is_root "$3" || denied
        [ -f "$S3/policy.json" ] || exit 1
        printf '{"status":"success","policy":"%s","policyInfo":{"PolicyName":"%s","Policy":%s,"CreateDate":"2026-12-01T00:00:00Z","UpdateDate":"2026-12-01T00:00:00Z"},"isGroup":false}\n' "$4" "$4" "$(tr -d '\n' < "$S3/policy.json")" ;;
      "policy remove")
        is_root "$3" || denied
        [ -f "$S3/policy.json" ] || exit 1
        rm -f "$S3/policy.json" "$S3/attached" ;;
      "user add")
        IFS= read -r who || exit 1
        IFS= read -r secret || exit 1
        if ! is_root "$3"; then [ -n "${FAKE_BACKUP_CAN_REKEY:-}" ] || denied; fi
        [ -f "$S3/user" ] || printf 'enabled\n' > "$S3/user"
        printf '%s\n' "$secret" > "$S3/secret" ;;
      "user enable") is_root "$3" || denied; [ -f "$S3/user" ] || exit 1; printf 'enabled\n' > "$S3/user" ;;
      "user disable") is_root "$3" || denied; [ -f "$S3/user" ] || exit 1; printf 'disabled\n' > "$S3/user" ;;
      "user info")
        is_root "$3" || denied
        [ -f "$S3/user" ] || exit 1
        if [ -f "$S3/attached" ]; then pol=',"policyName":"myworld-backup-read"'; else pol=""; fi
        printf '{"status":"success","accessKey":"%s"%s,"userStatus":"%s"}\n' "$4" "$pol" "$(cat "$S3/user")" ;;
      "user remove")
        is_root "$3" || denied
        [ -f "$S3/user" ] || exit 1
        # 딸린 서비스 계정은 함께 지워진다. 임시 키는 sts-revoke 만 지운다.
        rm -f "$S3/user" "$S3/secret" "$S3/attached" "$S3/svc" ;;
      "user list" | "info "*) is_root "$3" 2>/dev/null || is_root "${2:-}" || denied ;;
      "user svcacct")
        # svcacct add <별칭> <계정>
        is_root "$4" || { [ -n "${FAKE_BACKUP_CAN_MINT:-}" ] || denied; }
        : > "$S3/svc" ;;
      "accesskey create")
        is_root "$3" || { [ -n "${FAKE_BACKUP_CAN_MINT:-}" ] || denied; }
        : > "$S3/svc" ;;
      "accesskey ls")
        is_root "$3" || denied
        [ -z "${FAKE_LS_KEYS_FAIL:-}" ] || exit 1
        if [ -f "$S3/sts" ] && [ -f "$S3/user" ]; then sts='[{"accessKey":"TEMPKEY"}]'; else sts=null; fi
        if [ -f "$S3/svc" ]; then svc='[{"accessKey":"SVCKEY"}]'; else svc=null; fi
        printf '{"status":"success","user":"myworld-backup","stsKeys":%s,"svcaccs":%s}\n' "$sts" "$svc" ;;
      "accesskey sts-revoke")
        is_root "$3" || denied
        [ -z "${FAKE_REVOKE_FAIL:-}" ] || exit 1
        rm -f "$S3/sts" ;;
      *) exit 2 ;;
    esac ;;
  *) exit 2 ;;
esac
FAKE
chmod +x "$BASE/bin/mc"

fresh() {
  CASE="$1"
  ENV="$BASE/$2"
  S3="$ENV/s3"
  mkdir -p "$S3" "$ENV/tmp"
  : > "$S3/objects"; : > "$S3/calls"
  : > "$S3/bucket.yuunnmy-review"; : > "$S3/bucket.myworld-files"
  printf 'yuunnmy-review/reviews/R1/one.jpg\tone\n' >> "$S3/objects"
}

# 출력: 표준 출력은 $ENV/out(키 두 줄이 나오는 곳), 표준 오류는 $ENV/err. 종료 코드는 CODE.
run() {
  FAKE_S3="$S3" MC_BIN="$BASE/bin/mc" TMPDIR="$ENV/tmp" MINIO_ROOT_USER="fake-root" MINIO_ROOT_PASSWORD="fake-root-secret" \
    env ${NO_SIGNAL:+"BASH_FUNC_kill%%=() { return 1; }"} "${NO_SIGNAL:-sh}" "$SCRIPT" "$@" > "$ENV/out" 2> "$ENV/err"
  CODE=$?
}

ok() { PASSED=$((PASSED + 1)); }
bad() { FAILED=$((FAILED + 1)); printf '✗ [%s] %s\n' "$CASE" "$1"; sed 's/^/    | /' "$ENV/err" 2>/dev/null; }
check() { if "$@"; then ok; else bad "기대와 다르다: $*"; fi; }
check_not() { if "$@"; then bad "일어나면 안 된다: $*"; else ok; fi; }
is() { [ "$1" = "$2" ]; }
has_text() { grep -q -- "$1" "$2"; }
exists() { [ -e "$1" ]; }
lines() { LC_ALL=C awk 'END { print NR }' "$1"; }
no_key_out() { [ "$(lines "$ENV/out")" = 0 ]; }

# -------------------------------------------------------------------------
fresh "backup-key 는 계정과 정책을 만들고 키 두 줄만 표준 출력에 낸다" create
run backup-key
check is "$CODE" 0
check is "$(lines "$ENV/out")" 2
check has_text "^BACKUP_ACCESS_KEY=myworld-backup$" "$ENV/out"
check grep -q -E "^BACKUP_SECRET_KEY=[0-9a-f]{40}$" "$ENV/out"
check is "$(sed -n 's/^BACKUP_SECRET_KEY=//p' "$ENV/out")" "$(cat "$S3/secret")"
check has_text "백업 전용 키 확인 통과" "$ENV/err"
check has_text "임시 키를 모두 거뒀다" "$ENV/err"
check_not grep -q -E "[0-9a-f]{40}" "$ENV/err"
check_not grep -q -E "[0-9a-f]{40}" "$S3/calls"
check has_text '"admin:CreateUser"' "$S3/policy.json"
check has_text '"admin:CreateServiceAccount"' "$S3/policy.json"
check is "$(lines "$S3/objects")" 1
check is "$(ls -A "$ENV/tmp" | lines /dev/stdin)" 0
run backup-key-status
check is "$CODE" 0
# 다시 돌리면 비밀 키가 바뀐다.
cp "$S3/secret" "$ENV/secret-before"
run backup-key
check is "$CODE" 0
check_not cmp -s "$S3/secret" "$ENV/secret-before"

# -------------------------------------------------------------------------
fresh "딸린 임시 키가 남아 있으면 status 가 잡고, backup-key 가 거둔 뒤 키를 낸다" revoke
run backup-key
check is "$CODE" 0
: > "$S3/sts"
run backup-key-status
check_not is "$CODE" 0
check has_text "딸린 서비스 계정이나 임시 키가 있다" "$ENV/err"
check has_text "backup-key 로 키를 다시 낸다" "$ENV/err"
: > "$S3/calls"
run backup-key
check is "$CODE" 0
check is "$(lines "$ENV/out")" 2
check_not exists "$S3/sts"
check has_text "임시 키를 모두 거뒀다" "$ENV/err"
# 거두기는 새 키로 하는 확인보다 먼저다.
check is "$(grep -n -m1 "accesskey sts-revoke" "$S3/calls" | cut -d: -f1 | awk -v c="$(grep -n -m1 "alias set backupcheck" "$S3/calls" | cut -d: -f1)" '{ print ($1 < c) ? "before" : "after" }')" before
run backup-key-status
check is "$CODE" 0

fresh "거두기가 실패하면 키를 내지 않고 계정을 꺼 둔다" revokefail
run backup-key
check is "$CODE" 0
: > "$S3/sts"
FAKE_REVOKE_FAIL=y; export FAKE_REVOKE_FAIL
run backup-key
unset FAKE_REVOKE_FAIL
check_not is "$CODE" 0
check no_key_out
check has_text "임시 키를 거두지 못했다" "$ENV/err"
check has_text "키는 내지 않았다" "$ENV/err"
check is "$(cat "$S3/user")" disabled
check exists "$S3/sts"

fresh "딸린 키 목록을 읽지 못하면 없는 것으로 치지 않는다" lsfail
run backup-key
check is "$CODE" 0
FAKE_LS_KEYS_FAIL=y; export FAKE_LS_KEYS_FAIL
run backup-key-status
check_not is "$CODE" 0
run backup-key
unset FAKE_LS_KEYS_FAIL
check_not is "$CODE" 0
check no_key_out

# -------------------------------------------------------------------------
fresh "backup-key-remove 는 딸린 임시 키를 거둔 뒤 계정과 정책을 지운다" remove
run backup-key
check is "$CODE" 0
: > "$S3/sts"
: > "$S3/calls"
run backup-key-remove
check is "$CODE" 0
check_not exists "$S3/user"
check_not exists "$S3/policy.json"
check_not exists "$S3/sts"
check is "$(grep -c "accesskey sts-revoke" "$S3/calls")" 2
check is "$(grep -n -m1 "accesskey sts-revoke" "$S3/calls" | cut -d: -f1 | awk -v c="$(grep -n -m1 "user remove" "$S3/calls" | cut -d: -f1)" '{ print ($1 < c) ? "before" : "after" }')" before
# 지운 뒤 다시 만들어도 옛 임시 키가 살아나지 않는다.
run backup-key
check is "$CODE" 0
run backup-key-status
check is "$CODE" 0
# 아무것도 없을 때 돌려도 된다.
run backup-key-remove
run backup-key-remove
check is "$CODE" 0
# 거두지 못하면 실패로 끝낸다.
run backup-key
: > "$S3/sts"
FAKE_REVOKE_FAIL=y; export FAKE_REVOKE_FAIL
run backup-key-remove
unset FAKE_REVOKE_FAIL
check_not is "$CODE" 0
check has_text "임시 키를 거두지 못했다" "$ENV/err"

# -------------------------------------------------------------------------
fresh "딸린 서비스 계정이 남아 있으면 키를 내지 않는다. 지우고 다시 만들면 된다" svc
run backup-key
check is "$CODE" 0
: > "$S3/svc"
run backup-key-status
check_not is "$CODE" 0
run backup-key
check_not is "$CODE" 0
check no_key_out
check is "$(cat "$S3/user")" disabled
run backup-key-remove
check is "$CODE" 0
run backup-key
check is "$CODE" 0
check is "$(lines "$ENV/out")" 2

fresh "새 키로 딸린 키를 만들 수 있으면 계정째 지우고 키를 내지 않는다" mint
FAKE_BACKUP_CAN_MINT=y; export FAKE_BACKUP_CAN_MINT
run backup-key
unset FAKE_BACKUP_CAN_MINT
check_not is "$CODE" 0
check no_key_out
check_not exists "$S3/user"
check_not exists "$S3/svc"
check is "$(lines "$S3/objects")" 1

fresh "새 키로 자기 비밀 키를 바꿀 수 있으면 계정째 지우고 키를 내지 않는다" rekey
FAKE_BACKUP_CAN_REKEY=y; export FAKE_BACKUP_CAN_REKEY
run backup-key
unset FAKE_BACKUP_CAN_REKEY
check_not is "$CODE" 0
check no_key_out
check_not exists "$S3/user"
check has_text "자기 비밀 키를 바꿀 수 있었다" "$ENV/err"

fresh "새 키로 쓰기가 되면 계정을 꺼 두고 키를 내지 않는다" write
FAKE_BACKUP_CAN_WRITE=y; export FAKE_BACKUP_CAN_WRITE
run backup-key
unset FAKE_BACKUP_CAN_WRITE
check_not is "$CODE" 0
check no_key_out
check is "$(cat "$S3/user")" disabled

fresh "정책이 기대와 다르면 status 가 잡는다" policy
run backup-key
check is "$CODE" 0
printf '%s' '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:GetBucketLocation","s3:GetObject","s3:ListAllMyBuckets","s3:ListBucket"],"Resource":["arn:aws:s3:::*"]},{"Effect":"Deny","Action":["admin:CreateServiceAccount","admin:ListServiceAccounts","admin:RemoveServiceAccount","admin:UpdateServiceAccount"]}]}' > "$S3/policy.json"
run backup-key-status
check_not is "$CODE" 0
check has_text "정책 myworld-backup-read 가 없거나 기대와 다르다" "$ENV/err"
# Action 의 순서만 다른 것은 같은 정책이다.
printf '%s' '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:ListBucket","s3:GetObject","s3:GetBucketLocation","s3:ListAllMyBuckets"],"Resource":["arn:aws:s3:::*"]},{"Effect":"Deny","Action":["admin:UpdateServiceAccount","admin:CreateUser","admin:RemoveServiceAccount","admin:CreateServiceAccount","admin:ListServiceAccounts"]}]}' > "$S3/policy.json"
run backup-key-status
check is "$CODE" 0

# -------------------------------------------------------------------------
fresh "신호를 보낼 수 없어도 살아 있는 실행의 임시 폴더는 두고 죽은 실행의 것만 지운다" sweep
sh -c 'exit 0' & dead=$!
wait "$dead"
mkdir "$ENV/tmp/mc-buckets-$$" "$ENV/tmp/mc-buckets-$dead"
NO_SIGNAL=bash
run backup-key
NO_SIGNAL=""
check has_text "주의: 다른 실행(pid $$)" "$ENV/err"
check is "$CODE" 0
check exists "$ENV/tmp/mc-buckets-$$"
check_not exists "$ENV/tmp/mc-buckets-$dead"

if [ "$FAILED" = 0 ]; then
  printf '✓ minio-buckets 백업 키 시험 %s 개 통과\n' "$PASSED"
  exit 0
fi
printf '실패: minio-buckets 백업 키 시험 %s 개가 틀렸다 (통과 %s 개)\n' "$FAILED" "$PASSED"
exit 1
