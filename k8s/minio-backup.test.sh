#!/bin/sh
# ==========================================================================
# [myworld] k8s/minio-backup.sh 시험. 가짜 mc 와 임시 폴더로만 돈다(네트워크·Docker·운영 접속 없음).
#
#   bash k8s/minio-backup.test.sh          통과하면 0, 하나라도 틀리면 1
#
# 가짜 mc 는 버킷을 "키<TAB>내용" 줄의 파일 하나로 흉내 낸다. 그래서 ../ 나 / 로 시작하는 키도 만들 수 있다.
# 객체 이름·내용·접속 값은 모두 지어낸 것이다. 임시 폴더는 저장소 밖(mktemp)에 만들고 끝나면 지운다.
# ==========================================================================
set -u

SCRIPT="$(cd "$(dirname "$0")" && pwd)/minio-backup.sh"
BASE=$(mktemp -d "${TMPDIR:-/tmp}/minio-backup-test.XXXXXX") || exit 1
trap 'rm -rf "$BASE"' EXIT
TAB=$(printf '\t')
DAY=86400
T0=1800000000
PASSED=0
FAILED=0
CASE=""

mkdir "$BASE/bin"
cat > "$BASE/bin/mc" <<'FAKE'
#!/bin/sh
# 가짜 mc. $FAKE_S3/buckets/<버킷>.tsv 한 줄이 객체 하나("키<TAB>내용").
set -u
S3="$FAKE_S3"
[ -n "${MC_CONFIG_DIR:-}" ] || { echo "MC_CONFIG_DIR 없이 불렸다" >&2; exit 9; }
cmd="$1"; shift
target=""
local_file=""
flags=""
for arg in "$@"; do
  case "$arg" in
    --*) flags="$flags $arg" ;;
    backup/* | restore/*) target="$arg" ;;
    set | backup | restore | http*) ;;
    *) local_file="$arg" ;;
  esac
done
alias_name=${target%%/*}
rest=${target#*/}
bucket=${rest%%/*}
case "$rest" in
  */*) key=${rest#*/} ;;
  *) key="" ;;
esac
file="$S3/buckets/$bucket.tsv"
printf '%s %s%s\n' "${alias_name:-$1}" "$cmd" "$flags" >> "$S3/calls"

case "$cmd" in
  pipe | cp | rm)
    if [ "$alias_name" = backup ]; then echo "Access Denied" >&2; exit 1; fi
    ;;
esac

listing() {
  LC_ALL=C awk -v prefix="$key" -v bucket="$bucket" '
    BEGIN { tab = sprintf("%c", 9); q = sprintf("%c", 34); b = sprintf("%c", 92) }
    {
      p = index($0, tab); k = substr($0, 1, p - 1); body = substr($0, p + 1)
      if (substr(k, 1, length(prefix)) != prefix) next
      tag = body; gsub(/[^A-Za-z0-9]/, "", tag)
      out = ""
      for (i = 1; i <= length(k); i++) {
        c = substr(k, i, 1)
        if (c == b) out = out b b
        else if (c == q) out = out b q
        else if (c == "<") out = out b "u003c"
        else out = out c
      }
      printf "{\"status\":\"success\",\"type\":\"file\",\"lastModified\":\"2026-12-01T00:00:00Z\",\"size\":%d,\"key\":\"%s\",\"etag\":\"%s\",\"url\":\"http://fake/%s/\",\"versionOrdinal\":1,\"metadata\":{\"a\":\"b,c\"}}\n", length(body), out, tag, bucket
    }' "$file"
}

case "$cmd" in
  alias)
    IFS= read -r access || exit 1
    IFS= read -r secret || exit 1
    [ -n "$access" ] && [ -n "$secret" ] || exit 1
    printf 'stored\n' > "$MC_CONFIG_DIR/config.json"
    ;;
  ls)
    case "$flags" in
      *--recursive*)
        [ -f "$file" ] || exit 1
        if [ "${FAKE_FAIL_LS:-}" = "$bucket" ]; then exit 1; fi
        # FAKE_TRUNC_LS=<버킷> 이면 그 버킷의 목록을 FAKE_TRUNC_KEEP 줄에서 끊고 0 으로 끝난다.
        # FAKE_TRUNC_CALLS 는 끊을 호출 번호들(한 실행 안에서 그 버킷의 몇 번째 목록 읽기인가) 또는 all.
        n=0
        if [ -f "$S3/ls-n.$bucket" ]; then IFS= read -r n < "$S3/ls-n.$bucket"; fi
        n=$((n + 1))
        printf '%s\n' "$n" > "$S3/ls-n.$bucket"
        cut_here=""
        if [ "${FAKE_TRUNC_LS:-}" = "$bucket" ]; then
          case " ${FAKE_TRUNC_CALLS:-all} " in
            *" all "* | *" $n "*) cut_here="y" ;;
          esac
        fi
        if [ -n "$cut_here" ]; then listing | head -n "${FAKE_TRUNC_KEEP:-1}"; else listing; fi
        if [ "${FAKE_BAD_LINE:-}" = "$bucket" ]; then printf '{"status":"error","error":{"message":"x"}}\n'; fi
        ;;
      *)
        for f in "$S3"/buckets/*.tsv; do
          [ -f "$f" ] || continue
          name=${f##*/}
          printf '{"status":"success","type":"folder","lastModified":"2026-12-01T00:00:00Z","size":0,"key":"%s/","etag":"","url":"http://fake/","versionOrdinal":1}\n' "${name%.tsv}"
        done
        ;;
    esac
    ;;
  stat) [ -f "$file" ] || exit 1 ;;
  cat)
    case "${FAKE_FAIL_CAT:-}" in
      '') ;;
      *) case "$key" in *"$FAKE_FAIL_CAT"*) exit 1 ;; esac ;;
    esac
    LC_ALL=C awk -v want="$key" -v short="${FAKE_SHORT_CAT:-}" '
      BEGIN { tab = sprintf("%c", 9); found = 0 }
      { p = index($0, tab); if (substr($0, 1, p - 1) == want) { body = substr($0, p + 1); if (short != "" && index(want, short)) body = substr(body, 2); printf "%s", body; found = 1 } }
      END { exit(found ? 0 : 1) }' "$file"
    ;;
  pipe | cp)
    [ -f "$file" ] || exit 1
    if [ "$cmd" = cp ]; then body=$(cat "$local_file") || exit 1; else body=$(cat); fi
    LC_ALL=C awk -v want="$key" 'BEGIN { tab = sprintf("%c", 9) } { p = index($0, tab); if (substr($0, 1, p - 1) != want) print }' "$file" > "$file.new"
    printf '%s\t%s\n' "$key" "$body" >> "$file.new"
    mv "$file.new" "$file"
    ;;
  rm)
    LC_ALL=C awk -v prefix="$key" 'BEGIN { tab = sprintf("%c", 9) } { p = index($0, tab); if (substr($0, 1, length(prefix)) != prefix) print }' "$file" > "$file.new"
    mv "$file.new" "$file"
    ;;
  *) exit 2 ;;
esac
FAKE
chmod +x "$BASE/bin/mc"

# 시험 하나마다 새 폴더: s3(가짜 MinIO), disk/backup(둘째 디스크의 백업 폴더), dumps, tmp.
fresh() {
  CASE="$1"
  ENV="$BASE/$2"
  mkdir -p "$ENV/s3/buckets" "$ENV/disk/backup" "$ENV/dumps" "$ENV/tmp" "$ENV/stage"
  : > "$ENV/disk/backup/.myworld-backup-disk"
  : > "$ENV/s3/calls"
  ROOT="$ENV/disk/backup"
}

put() { printf '%s\t%s\n' "$2" "$3" >> "$ENV/s3/buckets/$1.tsv"; }
bucket() { : >> "$ENV/s3/buckets/$1.tsv"; }
drop() {
  LC_ALL=C awk -v want="$2" 'BEGIN { tab = sprintf("%c", 9) } { p = index($0, tab); if (substr($0, 1, p - 1) != want) print }' "$ENV/s3/buckets/$1.tsv" > "$ENV/s3/x"
  mv "$ENV/s3/x" "$ENV/s3/buckets/$1.tsv"
}

# $1 = 날(T0 에서 며칠 뒤), 나머지 = 명령. 출력은 $ENV/out, 종료 코드는 CODE. SHIFT_SECONDS 가 있으면 그만큼 초를 더한다.
# run 이면 CronJob 처럼 먼저 stage-dumps(initContainer)를 돌린다. 그 출력은 $ENV/stage-out, 종료 코드는 STAGE_CODE.
# 매일 도는 CronJob 을 흉내 낸다: state/clock 이 있으면 어제도 돌았던 것으로 맞춘다. 시계 시험은 CLOCK_AS_IS=y 로 이것을 끈다.
run_at() {
  day="$1"; shift
  rm -f "$ENV/s3"/ls-n.*
  if [ -z "${CLOCK_AS_IS:-}" ] && [ -f "$ROOT/state/clock" ]; then
    printf '%s\n' $((T0 + (day - 1) * DAY)) > "$ROOT/state/clock"
    rm -f "$ROOT/state/clock.pending"
  fi
  if [ "$1" = run ] && [ "$#" = 1 ]; then
    BACKUP_DUMPS_DIR="$ENV/dumps" BACKUP_STAGE_DIR="$ENV/stage" bash "$SCRIPT" stage-dumps > "$ENV/stage-out" 2>&1
    STAGE_CODE=$?
  fi
  FAKE_S3="$ENV/s3" MC_BIN="$BASE/bin/mc" BACKUP_ROOT="$ROOT" BACKUP_STAGE_DIR="$ENV/stage" TMPDIR="$ENV/tmp" \
    BACKUP_NOW=$((T0 + day * DAY + ${SHIFT_SECONDS:-0})) BACKUP_ACCESS_KEY="fake-access" BACKUP_SECRET_KEY="fake-secret-value" \
    MINIO_ROOT_USER="fake-root" MINIO_ROOT_PASSWORD="fake-root-secret" \
    env ${NO_SIGNAL:+"BASH_FUNC_kill%%=() { return 1; }"} bash "$SCRIPT" "$@" > "$ENV/out" 2>&1
  CODE=$?
}

ok() { PASSED=$((PASSED + 1)); }
bad() { FAILED=$((FAILED + 1)); printf '✗ [%s] %s\n' "$CASE" "$1"; if [ -f "$ENV/out" ]; then sed 's/^/    | /' "$ENV/out"; fi; }
check() { if "$@"; then ok; else bad "기대와 다르다: $*"; fi; }
check_not() { if "$@"; then bad "일어나면 안 된다: $*"; else ok; fi; }
is() { [ "$1" = "$2" ]; }
has_text() { grep -q -- "$1" "$2"; }
content_is() { [ -f "$1" ] && [ "$(cat "$1")" = "$2" ]; }
exists() { [ -e "$1" ]; }
# 폴더 $1 을 가리키는 링크 $2 를 만든다. 심볼릭 링크를 못 만드는 Windows 에서는 junction 을 쓴다(bash 는 그것도 링크로 본다).
link_dir() {
  ln -s "$1" "$2" 2>/dev/null
  if [ -L "$2" ]; then return 0; fi
  rm -rf "$2" 2>/dev/null
  if command -v cygpath >/dev/null 2>&1 && command -v cmd >/dev/null 2>&1; then
    cmd //c "mklink /J $(cygpath -w "$2") $(cygpath -w "$1")" >/dev/null 2>&1
  fi
  [ -L "$2" ]
}
# 폴더 아래의 파일 수
files_in() { find "$1" -type f 2>/dev/null | LC_ALL=C awk 'END { print NR }'; }

# -------------------------------------------------------------------------
fresh "표식 파일이 없으면 아무것도 쓰지 않는다" marker
rm "$ROOT/.myworld-backup-disk"
bucket photos; put photos a/one.txt hello
run_at 0 run
check_not is "$CODE" 0
check is "$(files_in "$ENV/disk")" 0
check is "$(ls -A "$ROOT" | LC_ALL=C awk 'END { print NR }')" 0
check is "$(LC_ALL=C awk 'END { print NR }' "$ENV/s3/calls")" 0
check has_text "표식 파일" "$ENV/out"

fresh "백업 폴더가 없으면(디스크가 빠짐) 만들지 않고 실패한다" nodisk
rmdir "$ROOT" 2>/dev/null || rm -rf "$ROOT"
bucket photos; put photos a/one.txt hello
run_at 0 run
check_not is "$CODE" 0
check_not exists "$ROOT"

# -------------------------------------------------------------------------
fresh "모든 버킷을 버킷별 폴더로 담고 성공 기록을 남긴다" basic
bucket photos; bucket files
put photos "reviews/R1/SECRETNAME one.jpg" "first photo"
put photos "reviews/R1/thumb.jpg" "t"
put photos "desktop/app v1.zip" "zipzipzip"
put files "icons/한글 이름.png" "icon"
put files "icons/a<b.png" "angle"
printf 'dump-one' > "$ENV/dumps/DUMPNAME-1.sql.gz"
mkdir "$ENV/dumps/sub"; printf 'manifest' > "$ENV/dumps/sub/copy.yaml"
run_at 0 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/reviews/R1/SECRETNAME one.jpg" "first photo"
check content_is "$ROOT/buckets/photos/data/desktop/app v1.zip" "zipzipzip"
check content_is "$ROOT/buckets/files/data/icons/한글 이름.png" "icon"
check content_is "$ROOT/buckets/files/data/icons/a<b.png" "angle"
check content_is "$ROOT/db-dumps/DUMPNAME-1.sql.gz" "dump-one"
check content_is "$ROOT/db-dumps/sub/copy.yaml" "manifest"
check has_text "성공 버킷=2" "$ROOT/state/last-success"
check has_text "photos 원본=3개/21B 사본=3개/21B" "$ROOT/state/last-success"
check has_text "files 원본=2개/9B 사본=2개/9B" "$ROOT/state/last-success"
check has_text "db-dumps 원본=2개/16B 사본=2개/16B" "$ROOT/state/last-success"
check has_text "백업 성공" "$ENV/out"
check_not has_text "SECRETNAME" "$ENV/out"
check_not has_text "DUMPNAME" "$ENV/out"
check_not has_text "DUMPNAME" "$ENV/stage-out"
check has_text "ok 2 16" "$ENV/stage/result"
check_not has_text "fake-secret-value" "$ENV/out"
check_not has_text "SECRETNAME" "$ROOT/state/last-success"
check is "$(ls -A "$ENV/tmp" | LC_ALL=C awk 'END { print NR }')" 0
check_not exists "$ROOT/state/lock"
check_not grep -q -E "^backup (pipe|cp|rm)" "$ENV/s3/calls"
check content_is "$ENV/dumps/DUMPNAME-1.sql.gz" "dump-one"

# 같은 것을 다시 돌리면 받는 것이 없고, 버킷이 늘면 그 버킷도 담는다.
run_at 1 run
check is "$CODE" 0
check has_text "photos 원본=3개/21B 사본=3개/21B 받음=0" "$ENV/out"
check is "$(grep -c "^backup cat" "$ENV/s3/calls")" 5
bucket third; put third "x/new.bin" "third bucket"
drop photos "reviews/R1/thumb.jpg"; put photos "reviews/R1/thumb.jpg" "T2"
run_at 2 run
check is "$CODE" 0
check content_is "$ROOT/buckets/third/data/x/new.bin" "third bucket"
check has_text "성공 버킷=3" "$ROOT/state/last-success"
check content_is "$ROOT/buckets/photos/data/reviews/R1/thumb.jpg" "T2"
check is "$(LC_ALL=C awk 'END { print NR }' "$ROOT/state/history.log")" 3
# 목록에 같은 키가 두 번 나오면 둘째는 담지 않는 키로 세어 실패한다.
put photos "reviews/R1/thumb.jpg" "T3"
run_at 3 run
check_not is "$CODE" 0
check has_text "담을 수 없는 키가 1 개" "$ENV/out"
check is "$(LC_ALL=C awk 'END { print NR }' "$ROOT/state/history.log")" 3

fresh "내용이 바뀐 객체는 크기가 같아도 다시 받는다" changed
bucket photos; put photos "a/one.txt" "aaaa"; put photos "a/two.txt" "keep"
run_at 0 run
check is "$CODE" 0
drop photos "a/one.txt"; put photos "a/one.txt" "bbbb"
run_at 1 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/a/one.txt" "bbbb"
check has_text "받음=1" "$ENV/out"
check_not exists "$ROOT/buckets/photos/deleted/a/one.txt"

# -------------------------------------------------------------------------
fresh "폴더 밖을 가리키는 키는 담지 않고 실패한다" traversal
mkdir "$ENV/disk/other"; printf 'untouched' > "$ENV/disk/other/keep.txt"
bucket photos
put photos "good/one.txt" "good"
put photos "../other/escape.txt" "evil1"
put photos "../../escape.txt" "evil2"
put photos "/abs/escape.txt" "evil3"
put photos "a/../../../other/escape.txt" "evil4"
put photos "a//b.txt" "evil5"
put photos "a/./b.txt" "evil6"
put photos 'a\..\..\escape.txt' "evil7"
put photos "dir/" "evil8"
run_at 0 run
check_not is "$CODE" 0
check has_text "담을 수 없는 키가 8 개" "$ENV/out"
check content_is "$ROOT/buckets/photos/data/good/one.txt" "good"
check is "$(files_in "$ROOT/buckets/photos/data")" 1
check is "$(files_in "$ENV/disk/other")" 1
check content_is "$ENV/disk/other/keep.txt" "untouched"
check is "$(find "$ENV/disk" "$ENV/tmp" "$BASE" -name 'escape.txt' 2>/dev/null | LC_ALL=C awk 'END { print NR }')" 0
check is "$(ls -A "$ENV/disk" | LC_ALL=C awk 'END { print NR }')" 2
check_not exists "$ROOT/state/last-success"
check has_text "실패" "$ROOT/state/last-failure"
check_not has_text "escape" "$ENV/out"

# -------------------------------------------------------------------------
fresh "원본에서 사라진 객체는 30일 뒤에 지운다" retention
bucket photos
put photos "reviews/R1/gone.jpg" "old content"
put photos "reviews/R1/stay.jpg" "stay"
put photos "reviews/R2/back.jpg" "before"
run_at 0 run
check is "$CODE" 0
drop photos "reviews/R1/gone.jpg"; drop photos "reviews/R2/back.jpg"
run_at 1 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/data/reviews/R1/gone.jpg"
check content_is "$ROOT/buckets/photos/deleted/reviews/R1/gone.jpg" "old content"
check content_is "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg" "before"
check_not exists "$ROOT/buckets/photos/data/reviews/R2"
check has_text "원본=1개/4B 사본=1개/4B 받음=0 삭제대기로옮김=2 삭제대기=2 지움=0" "$ENV/out"
# 30일 안에 같은 키가 다시 생기면 data/ 에 새 내용, deleted/ 의 옛 내용은 제 날짜까지 둔다.
put photos "reviews/R2/back.jpg" "after!"
run_at 5 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/reviews/R2/back.jpg" "after!"
check content_is "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg" "before"
run_at 30 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/deleted/reviews/R1/gone.jpg" "old content"
check has_text "삭제대기=2 지움=0" "$ENV/out"
run_at 31 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/reviews/R1/gone.jpg"
check_not exists "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg"
check_not exists "$ROOT/buckets/photos/deleted/reviews"
check content_is "$ROOT/buckets/photos/data/reviews/R2/back.jpg" "after!"
check content_is "$ROOT/buckets/photos/data/reviews/R1/stay.jpg" "stay"
check has_text "삭제대기=0 지움=2" "$ENV/out"
# 다시 생긴 키가 또 사라지면 그때부터 30일을 다시 센다.
drop photos "reviews/R2/back.jpg"
run_at 40 run
check content_is "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg" "after!"
run_at 69 run
check content_is "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg" "after!"
run_at 70 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/reviews/R2/back.jpg"
# 기록이 없는 deleted/ 파일(상태 파일을 잃은 경우)도 30일 뒤에는 지운다.
mkdir -p "$ROOT/buckets/photos/deleted/lost"; printf 'x' > "$ROOT/buckets/photos/deleted/lost/orphan.jpg"
run_at 71 run
check exists "$ROOT/buckets/photos/deleted/lost/orphan.jpg"
run_at 101 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/lost/orphan.jpg"

# -------------------------------------------------------------------------
fresh "중간에 실패하면 성공 기록을 남기지 않는다" failures
bucket photos; bucket files
put photos "a/one.txt" "one"; put photos "a/two.txt" "two"; put files "f/three.txt" "three"
run_at 0 run
check is "$CODE" 0
cp "$ROOT/state/last-success" "$ENV/first-success"
put photos "a/broken.txt" "broken"; put photos "a/fine.txt" "fine"
FAKE_FAIL_CAT=broken; export FAKE_FAIL_CAT
run_at 1 run
unset FAKE_FAIL_CAT
check_not is "$CODE" 0
check has_text "객체 1 개를 받지 못했다" "$ENV/out"
check cmp -s "$ROOT/state/last-success" "$ENV/first-success"
check is "$(LC_ALL=C awk 'END { print NR }' "$ROOT/state/history.log")" 1
check content_is "$ROOT/buckets/photos/data/a/fine.txt" "fine"
check_not exists "$ROOT/buckets/photos/data/a/broken.txt"
check_not has_text "백업 성공" "$ENV/out"
check_not exists "$ROOT/state/lock"
# 받은 크기가 목록의 크기와 다르면 담지 않는다.
FAKE_SHORT_CAT=broken; export FAKE_SHORT_CAT
run_at 2 run
unset FAKE_SHORT_CAT
check_not is "$CODE" 0
check_not exists "$ROOT/buckets/photos/data/a/broken.txt"
# 목록을 읽지 못한 버킷은 사본을 건드리지 않는다(사라진 것으로 보지 않는다). 다른 버킷은 끝까지 간다.
FAKE_FAIL_LS=photos; export FAKE_FAIL_LS
put files "f/four.txt" "four"
run_at 3 run
unset FAKE_FAIL_LS
check_not is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/a/one.txt" "one"
check is "$(files_in "$ROOT/buckets/photos/deleted")" 0
check content_is "$ROOT/buckets/files/data/f/four.txt" "four"
check cmp -s "$ROOT/state/last-success" "$ENV/first-success"
# 목록에 읽지 못하는 줄이 섞이면 그 버킷은 건드리지 않는다.
drop photos "a/one.txt"
FAKE_BAD_LINE=photos; export FAKE_BAD_LINE
run_at 4 run
unset FAKE_BAD_LINE
check_not is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/a/one.txt" "one"
check is "$(files_in "$ROOT/buckets/photos/deleted")" 0
put photos "a/one.txt" "one"
# 디스크에 쓰지 못하면(폴더가 있어야 할 자리에 파일이 있다) 실패한다. 그 파일은 원본에 없는 것이라 deleted/ 로 옮긴다.
put photos "blocked/inner.txt" "inner"
printf 'in the way' > "$ROOT/buckets/photos/data/blocked"
run_at 5 run
check_not is "$CODE" 0
check has_text "객체 1 개를 받지 못했다" "$ENV/out"
check_not exists "$ROOT/buckets/photos/data/blocked/inner.txt"
check content_is "$ROOT/buckets/photos/deleted/blocked" "in the way"
check cmp -s "$ROOT/state/last-success" "$ENV/first-success"
# 까닭이 사라지면 다음 실행은 성공한다.
run_at 6 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/data/a/broken.txt" "broken"
check content_is "$ROOT/buckets/photos/data/blocked/inner.txt" "inner"
check_not cmp -s "$ROOT/state/last-success" "$ENV/first-success"
# 버킷이 하나도 안 보이면(키 권한이 틀림) 실패한다.
mv "$ENV/s3/buckets" "$ENV/s3/hidden"; mkdir "$ENV/s3/buckets"
run_at 7 run
check_not is "$CODE" 0
check has_text "버킷이 하나도 보이지 않는다" "$ENV/out"
check content_is "$ROOT/buckets/photos/data/a/one.txt" "one"

# -------------------------------------------------------------------------
fresh "시계가 뒤로 갔다가 돌아와도 30일 전에는 지우지 않는다" clockback
CLOCK_AS_IS=y
bucket photos
put photos "a/gone.jpg" "gone"; put photos "a/later.jpg" "later"; put photos "a/stay.jpg" "stay"
run_at 0 run
check is "$CODE" 0
check content_is "$ROOT/state/clock" "$T0"
drop photos "a/gone.jpg"
run_at 1 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/state/deleted.tsv" "a/gone.jpg$TAB$((T0 + DAY))"
cp "$ROOT/buckets/photos/state/deleted.tsv" "$ENV/moved-before"
# 시계가 400일 뒤로 간 채 한 번 돈다. 지우지 않고, 적힌 옮긴 시각을 바꾸지 않고, 새로 옮긴 것에는 믿은 시각을 적는다.
drop photos "a/later.jpg"
run_at -400 run
check is "$CODE" 0
check has_text "마지막으로 믿은 실행 시각보다 이르다" "$ENV/out"
check has_text "지우기건너뜀=시계" "$ROOT/state/last-success"
check has_text "삭제대기로옮김=1 삭제대기=2 지움=0" "$ENV/out"
check content_is "$ROOT/state/clock" "$((T0 + DAY))"
check grep -q -x "a/gone.jpg$TAB$((T0 + DAY))" "$ROOT/buckets/photos/state/deleted.tsv"
check grep -q -x "a/later.jpg$TAB$((T0 + DAY))" "$ROOT/buckets/photos/state/deleted.tsv"
check_not has_text "gone" "$ENV/out"
# 시계가 돌아온 뒤: 옮긴 지 30일이 되기 전에는 그대로 있다.
run_at 2 run
check is "$CODE" 0
check_not has_text "지우기건너뜀" "$ROOT/state/last-success"
check content_is "$ROOT/buckets/photos/deleted/a/gone.jpg" "gone"
check content_is "$ROOT/buckets/photos/deleted/a/later.jpg" "later"
unset CLOCK_AS_IS
run_at 30 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/deleted/a/gone.jpg" "gone"
check has_text "삭제대기=2 지움=0" "$ENV/out"
run_at 31 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/a/gone.jpg"
check_not exists "$ROOT/buckets/photos/deleted/a/later.jpg"
check content_is "$ROOT/buckets/photos/data/a/stay.jpg" "stay"

fresh "시계가 한 번 크게 앞서 돌아도 지우지 않는다" clockahead
CLOCK_AS_IS=y
bucket photos
put photos "a/gone.jpg" "gone"; put photos "a/later.jpg" "later"; put photos "a/stay.jpg" "stay"
run_at 0 run
drop photos "a/gone.jpg"
run_at 1 run
check is "$CODE" 0
# 500일 앞선 시각으로 한 번 돈다. 지우지 않고, 그 시각을 아직 믿지 않는다.
drop photos "a/later.jpg"
run_at 500 run
check is "$CODE" 0
check has_text "3 일 넘게 앞선다" "$ENV/out"
check has_text "삭제대기로옮김=1 삭제대기=2 지움=0" "$ENV/out"
check content_is "$ROOT/buckets/photos/deleted/a/gone.jpg" "gone"
check content_is "$ROOT/state/clock" "$((T0 + DAY))"
check content_is "$ROOT/state/clock.pending" "$((T0 + 500 * DAY))"
# 시계가 돌아오면 평소대로 간다. 앞선 시각으로 적힌 것은 그 시각에서 30일을 센다(더 이른 값으로 바꾸지 않는다).
run_at 2 run
check is "$CODE" 0
check_not exists "$ROOT/state/clock.pending"
check has_text "옮긴 시각이 지금보다 뒤인 삭제 대기가 1 개" "$ENV/out"
check grep -q -x "a/later.jpg$TAB$((T0 + 500 * DAY))" "$ROOT/buckets/photos/state/deleted.tsv"
unset CLOCK_AS_IS
run_at 31 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/a/gone.jpg"
check content_is "$ROOT/buckets/photos/deleted/a/later.jpg" "later"
# 오래 쉬었다가 다시 도는 것도 같은 길이다: 첫 실행은 지우지 않고 다음 날부터 지운다.
CLOCK_AS_IS=y
drop photos "a/stay.jpg"; put photos "a/new.jpg" "new"
run_at 32 run
run_at 80 run
check is "$CODE" 0
check has_text "3 일 넘게 앞선다" "$ENV/out"
check content_is "$ROOT/buckets/photos/deleted/a/stay.jpg" "stay"
run_at 81 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/a/stay.jpg"
check content_is "$ROOT/buckets/photos/deleted/a/later.jpg" "later"
# 알려진 한계: 틀린 앞선 시각으로 두 번 이어 돌면 그 시각을 믿는다.
drop photos "a/new.jpg"
run_at 82 run
run_at 300 run
check content_is "$ROOT/buckets/photos/deleted/a/new.jpg" "new"
run_at 301 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/a/new.jpg"
# state/clock 을 잃었는데 삭제 대기가 있으면 견줄 것이 없으므로 그 실행은 지우지 않는다.
drop photos "a/new.jpg" 2>/dev/null; put photos "b/one.jpg" "one"; put photos "b/two.jpg" "two"
run_at 302 run
drop photos "b/one.jpg"
run_at 303 run
rm "$ROOT/state/clock"
run_at 400 run
check is "$CODE" 0
check has_text "지우기건너뜀=시계" "$ROOT/state/last-success"
check content_is "$ROOT/buckets/photos/deleted/b/one.jpg" "one"
run_at 401 run
check is "$CODE" 0
check_not exists "$ROOT/buckets/photos/deleted/b/one.jpg"
unset CLOCK_AS_IS

fresh "앞선 시각으로 곧바로 다시 돌아도 믿지 않는다" clocksettle
CLOCK_AS_IS=y
bucket photos
put photos "a/gone.jpg" "gone"; put photos "a/stay.jpg" "stay"
run_at 0 run
drop photos "a/gone.jpg"
run_at 1 run
check is "$CODE" 0
check content_is "$ROOT/buckets/photos/deleted/a/gone.jpg" "gone"
# 500일 앞선 시각으로 한 번 돌고, 몇 초·몇 분·11시간 뒤에 다시 돈다(같은 밤의 재시도). 어느 것도 지우지 않고 clock.pending 은 처음 값 그대로다.
run_at 500 run
check is "$CODE" 0
check content_is "$ROOT/state/clock.pending" "$((T0 + 500 * DAY))"
for SHIFT_SECONDS in 5 600 39600 43199; do
  run_at 500 run
  check is "$CODE" 0
  check has_text "처음 본 지 반나절이 지나지 않았다" "$ENV/out"
  check has_text "지우기건너뜀=시계" "$ROOT/state/last-success"
  check content_is "$ROOT/buckets/photos/deleted/a/gone.jpg" "gone"
  check content_is "$ROOT/state/clock.pending" "$((T0 + 500 * DAY))"
  check content_is "$ROOT/state/clock" "$((T0 + DAY))"
done
unset SHIFT_SECONDS
# 12시간이 지나 이어지는 실행은 믿는다(알려진 한계: 틀린 앞선 시각이 그만큼 이어진 경우).
SHIFT_SECONDS=43200
run_at 500 run
unset SHIFT_SECONDS
check is "$CODE" 0
check_not exists "$ROOT/state/clock.pending"
check content_is "$ROOT/state/clock" "$((T0 + 500 * DAY + 43200))"
check_not exists "$ROOT/buckets/photos/deleted/a/gone.jpg"
check content_is "$ROOT/buckets/photos/data/a/stay.jpg" "stay"
unset CLOCK_AS_IS

# -------------------------------------------------------------------------
fresh "종료 코드 0 으로 끊긴 목록을 믿지 않는다" listing
bucket photos; bucket files
for i in 1 2 3 4 5 6; do put photos "p/$i.jpg" "photo$i"; done
put files "f/one.txt" "one"
run_at 0 run
check is "$CODE" 0
cp "$ROOT/state/last-success" "$ENV/before"
# 한 번만 끊기면 다시 읽어 맞춘 뒤 평소대로 간다.
: > "$ENV/s3/calls"
FAKE_TRUNC_LS=photos FAKE_TRUNC_KEEP=2 FAKE_TRUNC_CALLS="1"; export FAKE_TRUNC_LS FAKE_TRUNC_KEEP FAKE_TRUNC_CALLS
run_at 1 run
check is "$CODE" 0
check is "$(files_in "$ROOT/buckets/photos/data")" 6
check is "$(files_in "$ROOT/buckets/photos/deleted")" 0
check is "$(cat "$ENV/s3/ls-n.photos")" 3
check is "$(cat "$ENV/s3/ls-n.files")" 2
# 읽을 때마다 다르면 아무것도 옮기지 않고 실패하며 성공 기록을 바꾸지 않는다. 다른 버킷은 끝까지 간다.
cp "$ROOT/state/last-success" "$ENV/before"
put files "f/two.txt" "two"
FAKE_TRUNC_CALLS="1 3"
run_at 2 run
check_not is "$CODE" 0
check has_text "목록을 세 번 읽었는데 잇달아 같은 것이 없다" "$ENV/out"
check is "$(files_in "$ROOT/buckets/photos/data")" 6
check is "$(files_in "$ROOT/buckets/photos/deleted")" 0
check content_is "$ROOT/buckets/files/data/f/two.txt" "two"
check cmp -s "$ROOT/state/last-success" "$ENV/before"
check has_text "실패" "$ROOT/state/last-failure"
check_not has_text "백업 성공" "$ENV/out"
# 알려진 한계: 매번 같은 자리에서 끊기면 잡지 못한다. 그래도 지우지 않고 deleted/ 로 옮긴다.
FAKE_TRUNC_CALLS="all"
run_at 3 run
check is "$(files_in "$ROOT/buckets/photos/data")" 2
check is "$(files_in "$ROOT/buckets/photos/deleted")" 4
unset FAKE_TRUNC_LS FAKE_TRUNC_KEEP FAKE_TRUNC_CALLS
# 목록이 돌아오면 다시 받는다.
run_at 4 run
check is "$CODE" 0
check is "$(files_in "$ROOT/buckets/photos/data")" 6

# -------------------------------------------------------------------------
fresh "history.log 를 쓰지 못하면 last-success 도 바꾸지 않는다" history
bucket photos; put photos "a/one.txt" "one"
run_at 0 run
check is "$CODE" 0
cp "$ROOT/state/last-success" "$ENV/before"
mv "$ROOT/state/history.log" "$ENV/history.keep"; mkdir "$ROOT/state/history.log"
put photos "a/two.txt" "two"
run_at 1 run
check_not is "$CODE" 0
check has_text "성공 기록을 쓰지 못했다" "$ENV/out"
check cmp -s "$ROOT/state/last-success" "$ENV/before"
check_not has_text "백업 성공" "$ENV/out"
rmdir "$ROOT/state/history.log"; mv "$ENV/history.keep" "$ROOT/state/history.log"
run_at 2 run
check is "$CODE" 0
check_not cmp -s "$ROOT/state/last-success" "$ENV/before"

# -------------------------------------------------------------------------
fresh "덤프 폴더의 줄바꿈 든 이름은 옮기지 않고 실패로 센다" dumpname
bucket photos; put photos "a/one.txt" "one"
printf 'good' > "$ENV/dumps/good.sql"
NLNAME="$ENV/dumps/bad
7 x[\$(touch INJECTED)]"
if : > "$NLNAME" 2>/dev/null && [ -f "$NLNAME" ]; then
  run_at 0 run
  check is "$STAGE_CODE" 0
  check has_text "담을 수 없는 이름 1 개" "$ENV/stage/result"
  check_not is "$CODE" 0
  check has_text "stage-dumps)가 실패했다" "$ENV/out"
  check content_is "$ROOT/buckets/photos/data/a/one.txt" "one"
  check_not exists "$ROOT/state/last-success"
  check is "$(find "$BASE" "$PWD" -maxdepth 3 -name INJECTED 2>/dev/null | LC_ALL=C awk 'END { print NR }')" 0
  rm -f "$NLNAME"
  run_at 1 run
  check is "$CODE" 0
  check content_is "$ROOT/db-dumps/good.sql" "good"
else
  echo "  (건너뜀: 이 파일 시스템은 줄바꿈 든 이름을 만들지 못한다)"
fi

# -------------------------------------------------------------------------
fresh "사본 폴더에 미리 놓인 링크는 따라가지 않는다" links
bucket photos; put photos "a/one.txt" "one"
run_at 0 run
check is "$CODE" 0
mkdir -p "$ENV/outside"
if link_dir "$ENV/outside" "$ROOT/buckets/photos/data/evil"; then
  # 쓸 자리의 위 폴더가 링크다.
  put photos "evil/in.txt" "through the link"
  run_at 1 run
  check_not is "$CODE" 0
  check has_text "객체 1 개를 받지 못했다" "$ENV/out"
  check is "$(files_in "$ENV/outside")" 0
  drop photos "evil/in.txt"; rm "$ROOT/buckets/photos/data/evil"
  # 버킷의 사본 폴더 자체가 링크다.
  mv "$ROOT/buckets/photos/deleted" "$ENV/deleted.keep"; link_dir "$ENV/outside" "$ROOT/buckets/photos/deleted"
  drop photos "a/one.txt"; put photos "a/two.txt" "two"
  run_at 2 run
  check_not is "$CODE" 0
  check has_text "사본 폴더 자리에 심볼릭 링크가 있다" "$ENV/out"
  check is "$(files_in "$ENV/outside")" 0
  check content_is "$ROOT/buckets/photos/data/a/one.txt" "one"
  rm "$ROOT/buckets/photos/deleted"; mv "$ENV/deleted.keep" "$ROOT/buckets/photos/deleted"
  # state 자리가 링크면 시작하지 않는다.
  mv "$ROOT/state" "$ENV/state.keep"; link_dir "$ENV/outside" "$ROOT/state"
  run_at 3 run
  check_not is "$CODE" 0
  check has_text "심볼릭 링크가 있다. 아무것도 쓰지 않았다" "$ENV/out"
  check is "$(files_in "$ENV/outside")" 0
  rm "$ROOT/state"; mv "$ENV/state.keep" "$ROOT/state"
  run_at 4 run
  check is "$CODE" 0
else
  echo "  (건너뜀: 이 파일 시스템은 링크를 만들지 못한다)"
fi

fresh "원본 버킷이 비어 보이면 사본을 비우지 않는다" emptyguard
bucket photos
for i in 1 2 3 4 5 6 7 8 9 10; do put photos "p/$i.jpg" "photo$i"; done
run_at 0 run
check is "$CODE" 0
cp "$ROOT/state/last-success" "$ENV/before"
: > "$ENV/s3/buckets/photos.tsv"
run_at 1 run
check_not is "$CODE" 0
check has_text "원본 버킷이 비어 있는데 사본에는 10 개가 있다" "$ENV/out"
check is "$(files_in "$ROOT/buckets/photos/data")" 10
check is "$(files_in "$ROOT/buckets/photos/deleted")" 0
check cmp -s "$ROOT/state/last-success" "$ENV/before"
# 하나라도 남아 있으면 평소처럼 나머지를 삭제 대기로 옮긴다.
put photos "p/1.jpg" "photo1"
run_at 2 run
check is "$CODE" 0
check is "$(files_in "$ROOT/buckets/photos/data")" 1
check is "$(files_in "$ROOT/buckets/photos/deleted")" 9

fresh "원본에 없는 버킷의 사본은 지우지 않고 알린다" orphan
bucket photos; bucket old
put photos "a/one.txt" "one"; put old "b/two.txt" "two"
run_at 0 run
rm "$ENV/s3/buckets/old.tsv"
run_at 1 run
check is "$CODE" 0
check content_is "$ROOT/buckets/old/data/b/two.txt" "two"
check has_text "사본에만 있는 버킷 폴더가 1 개" "$ENV/out"

# -------------------------------------------------------------------------
fresh "DB 덤프는 사본에서 지우지 않고 원본은 읽기만 한다" dumps
bucket photos
printf 'first' > "$ENV/dumps/a.sql.gz"; printf 'second' > "$ENV/dumps/b.sql.gz"
run_at 0 run
check is "$CODE" 0
rm "$ENV/dumps/a.sql.gz"; printf 'second-longer' > "$ENV/dumps/b.sql.gz"; printf 'third' > "$ENV/dumps/c.sql"
run_at 1 run
check is "$CODE" 0
check content_is "$ROOT/db-dumps/a.sql.gz" "first"
check content_is "$ROOT/db-dumps/b.sql.gz" "second-longer"
check content_is "$ROOT/db-dumps/c.sql" "third"
check has_text "db-dumps 원본=2개/18B 사본=3개/23B 받음=2" "$ENV/out"
check is "$(files_in "$ENV/dumps")" 2
# 덤프를 옮기는 단계가 실패해도(폴더 없음) 그 단계는 0 으로 끝나 버킷 백업은 돌고, run 이 끝에 실패로 끝난다.
cp "$ROOT/state/last-success" "$ENV/before"
put photos "new/after.txt" "after"
rm -rf "$ENV/dumps"
run_at 2 run
check is "$STAGE_CODE" 0
check has_text "failed 덤프 폴더가 없다" "$ENV/stage/result"
check_not is "$CODE" 0
check has_text "stage-dumps)가 실패했다" "$ENV/out"
check content_is "$ROOT/buckets/photos/data/new/after.txt" "after"
check cmp -s "$ROOT/state/last-success" "$ENV/before"
check content_is "$ROOT/db-dumps/a.sql.gz" "first"
# 옮기는 단계가 아예 돌지 않았으면(결과 파일 없음) 실패한다.
mkdir "$ENV/dumps"; printf 'again' > "$ENV/dumps/d.sql.gz"
rm -rf "$ENV/stage"; mkdir "$ENV/stage"
FAKE_S3="$ENV/s3" MC_BIN="$BASE/bin/mc" BACKUP_ROOT="$ROOT" BACKUP_STAGE_DIR="$ENV/stage" TMPDIR="$ENV/tmp" \
  BACKUP_NOW=$((T0 + 3 * DAY)) BACKUP_ACCESS_KEY="fake-access" BACKUP_SECRET_KEY="fake-secret-value" bash "$SCRIPT" run > "$ENV/out" 2>&1
check_not is "$?" 0
check has_text "결과가 없다" "$ENV/out"
run_at 5 run
check is "$CODE" 0
check content_is "$ROOT/db-dumps/d.sql.gz" "again"
# 옮겨 둔 사본은 원본이 600 이어도 capability 없는 root 가 읽을 수 있는 모드다(모드가 있는 파일 시스템에서만 본다).
chmod 600 "$ENV/dumps/d.sql.gz"
if [ "$(stat -c %a "$ENV/dumps/d.sql.gz")" = 600 ]; then
  run_at 6 run
  check is "$(stat -c %a "$ENV/stage/files/d.sql.gz")" 644
  check is "$(stat -c %a "$ENV/dumps/d.sql.gz")" 600
fi

# -------------------------------------------------------------------------
fresh "다른 실행이 돌고 있으면 시작하지 않고, 오래된 잠금은 푼다" lock
bucket photos; put photos "a/one.txt" "one"
mkdir -p "$ROOT/state/lock"; printf '%s\n' $((T0 + 10 * DAY - 60)) > "$ROOT/state/lock/started"
run_at 10 run
check_not is "$CODE" 0
check has_text "다른 백업·복구 실행이 돌고 있다" "$ENV/out"
check exists "$ROOT/state/lock"
check_not exists "$ROOT/buckets"
run_at 11 run
check is "$CODE" 0
check has_text "오래된 잠금을 풀었다" "$ENV/out"
check_not exists "$ROOT/state/lock"

# -------------------------------------------------------------------------
fresh "복구 시험: 올리고, 백업하고, 사본에서 되살려 sha256 을 견주고, 정리한다" restoretest
bucket yuunnmy-review; bucket myworld-files
put yuunnmy-review "reviews/R1/one.jpg" "one"; put yuunnmy-review "desktop/app.zip" "zip"
run_at 0 run
check is "$CODE" 0
: > "$ENV/s3/calls"
run_at 1 restore-test
check is "$CODE" 0
check has_text "복구 시험 통과: 개수가 시작과 같다" "$ENV/out"
check has_text "시작: 현재 객체 2 개, 버전 2 개, 사본 2 개" "$ENV/out"
check has_text "끝: 현재 객체 2 개, 버전 2 개, 사본 2 개" "$ENV/out"
check is "$(LC_ALL=C awk 'END { print NR }' "$ENV/s3/buckets/yuunnmy-review.tsv")" 2
check_not exists "$ROOT/buckets/yuunnmy-review/data/ops-restore-test"
check_not grep -q "ops-restore-test" "$ROOT/buckets/yuunnmy-review/state/etags.tsv"
check_not grep -q -E "^backup (pipe|cp|rm)" "$ENV/s3/calls"
check grep -q "^restore rm --recursive --versions --force" "$ENV/s3/calls"
check is "$(ls -A "$ENV/tmp" | LC_ALL=C awk 'END { print NR }')" 0
# 끊긴 전 시험이 사본에 남긴 시험 파일은 다음 시험이 지우고 시작한다.
mkdir -p "$ROOT/buckets/yuunnmy-review/data/ops-restore-test"; printf 'left' > "$ROOT/buckets/yuunnmy-review/data/ops-restore-test/backup-probe-1.txt"
run_at 1 restore-test
check is "$CODE" 0
check has_text "전 시험이 사본에 남긴 시험 파일을 지웠다" "$ENV/out"
check has_text "복구 시험 통과" "$ENV/out"
check_not exists "$ROOT/buckets/yuunnmy-review/data/ops-restore-test"
# 백업이 실패하면 시험도 실패하고 시험 객체는 남기지 않는다.
FAKE_FAIL_CAT=one.jpg; export FAKE_FAIL_CAT
rm "$ROOT/buckets/yuunnmy-review/data/reviews/R1/one.jpg"
run_at 2 restore-test
unset FAKE_FAIL_CAT
check_not is "$CODE" 0
check_not has_text "복구 시험 통과" "$ENV/out"
check is "$(LC_ALL=C awk 'END { print NR }' "$ENV/s3/buckets/yuunnmy-review.tsv")" 2
check_not exists "$ROOT/buckets/yuunnmy-review/data/ops-restore-test"

# -------------------------------------------------------------------------
fresh "되살리기: 버킷에 없는 것만, 수를 다시 적어야 올린다" restore
bucket photos
put photos "a/one.txt" "one"; put photos "a/two.txt" "two"; put photos "b/three.txt" "three"; put photos "b/gone.txt" "gone"
run_at 0 run
drop photos "b/gone.txt"
run_at 1 run
check is "$CODE" 0
# 버킷을 잃었다가 새로 만든 상황: 비어 있는 버킷에 하나만 새 내용으로 있다.
: > "$ENV/s3/buckets/photos.tsv"; put photos "a/one.txt" "newer!"
run_at 2 restore photos
check is "$CODE" 0
check has_text "사본 3 개, 버킷의 현재 객체 1 개, 사본에 있고 버킷에 없는 것 2 개" "$ENV/out"
check has_text "크기가 다른 객체 1 개는 건드리지 않는다" "$ENV/out"
check has_text "아무것도 올리지 않았다" "$ENV/out"
check is "$(LC_ALL=C awk 'END { print NR }' "$ENV/s3/buckets/photos.tsv")" 1
run_at 2 restore photos 5
check_not is "$CODE" 0
check is "$(LC_ALL=C awk 'END { print NR }' "$ENV/s3/buckets/photos.tsv")" 1
run_at 2 restore photos 2
check is "$CODE" 0
check has_text "사본에서 2 개를 버킷 photos 에 올렸다" "$ENV/out"
check grep -q "^a/two.txt${TAB}two$" "$ENV/s3/buckets/photos.tsv"
check grep -q "^b/three.txt${TAB}three$" "$ENV/s3/buckets/photos.tsv"
check grep -q "^a/one.txt${TAB}newer!$" "$ENV/s3/buckets/photos.tsv"
check_not grep -q "gone" "$ENV/s3/buckets/photos.tsv"
check_not has_text "three" "$ENV/out"
run_at 2 restore nosuch
check_not is "$CODE" 0
run_at 2 restore ../photos
check_not is "$CODE" 0

# -------------------------------------------------------------------------
fresh "신호를 보낼 수 없어도 살아 있는 실행의 임시 폴더는 두고 죽은 실행의 것만 지운다" sweep
sh -c 'exit 0' & dead=$!
wait "$dead"
mkdir "$ENV/tmp/minio-backup-$$" "$ENV/tmp/minio-backup-$dead"
bucket photos; put photos a/one.txt hello
NO_SIGNAL=y
run_at 0 run
NO_SIGNAL=""
check is "$CODE" 0
check exists "$ENV/tmp/minio-backup-$$"
check_not exists "$ENV/tmp/minio-backup-$dead"

# -------------------------------------------------------------------------
fresh "명령이 틀리면 아무것도 하지 않는다" usage
run_at 0 purge
check is "$CODE" 2
run_at 0 run extra
check is "$CODE" 2
check is "$(ls -A "$ROOT" | LC_ALL=C awk 'END { print NR }')" 1

if [ "$FAILED" = 0 ]; then
  printf '✓ minio-backup 시험 %s 개 통과\n' "$PASSED"
  exit 0
fi
printf '실패: minio-backup 시험 %s 개가 틀렸다 (통과 %s 개)\n' "$FAILED" "$PASSED"
exit 1
