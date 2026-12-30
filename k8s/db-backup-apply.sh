#!/bin/bash
# ==========================================================================
# [myworld] DB 백업(T-166)의 ConfigMap, NetworkPolicy, CronJob 을 운영 서버에 적용한다
# 사용법 (저장소 루트에서):
#   ./k8s/db-backup-apply.sh --remote <ssh 호스트> --public-key <공개키 파일>
#       처음 한 번과 키를 바꿀 때. 공개키를 ConfigMap myworld-db-backup-public-key 에 넣고 나머지를 적용한다.
#       공개키 하나만 든 파일이어야 한다. 푸는 키가 들어 있으면 아무것도 하지 않고 멈춘다(이 PC 의 gpg 로 본다).
#   ./k8s/db-backup-apply.sh --remote <ssh 호스트>
#       그 뒤로 k8s/db-backup.sh 나 k8s/36-db-backup.yaml 이 바뀌었을 때, DB 주소가 바뀌었을 때. 넣어 둔 공개키는 그대로 쓴다.
#   ./k8s/db-backup-apply.sh --remote <ssh 호스트> --render
#       적용하지 않고 적용할 YAML 만 출력한다(공개키는 빼고). 미리 보려면:
#         ./k8s/db-backup-apply.sh --remote <호스트> --render | ssh <호스트> 'sudo k3s kubectl diff -f -'
#       출력에 DB 주소가 있다. PR, 문서, 보고에 붙이지 않는다.
#
# deploy.sh 는 이것을 부르지 않는다. DB 주소와 포트(HOST_DB_ADDRESS, HOST_DB_PORT)는 서비스마다 있는 ConfigMap 에서 읽어
# NetworkPolicy 에 넣는다. 시크릿은 읽지 않는다. 원격 서버에는 `sudo k3s` 를 비밀번호 없이 쓸 수 있는 설정이 있어야 한다.
# ==========================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KEY_OBJECT="myworld-db-backup-public-key"
SERVICES=(auth portfolio invest plan blog yuunnmy notify)
REMOTE=""
PUBLIC_KEY=""
# 공개키를 읽는 gpg 의 시간 제한(초). 시험할 때만 바꾼다.
GPG_TIMEOUT="${GPG_TIMEOUT:-30}"
MODE="apply"

fail() { echo "  [실패: $*]" >&2; exit 1; }

while [[ "$#" -gt 0 ]]; do
  case $1 in
    --remote) REMOTE="${2:-}"; shift ;;
    --public-key) PUBLIC_KEY="${2:-}"; [ -n "$PUBLIC_KEY" ] || fail "--public-key 에 파일이 필요하다"; shift ;;
    --render) MODE="render" ;;
    *) fail "알 수 없는 옵션: $1" ;;
  esac
  shift || true
done
[ -n "$REMOTE" ] || fail "--remote <ssh 호스트> 가 필요하다. 둘째 디스크는 운영 서버에만 있다"

kctl() { ssh "$REMOTE" "sudo k3s kubectl $*"; }

# 파일 $2 를 ConfigMap $1 의 키 $3 으로 감싼다. kubectl 없이 만들어 어디서 돌려도 같은 글이 나온다.
render_configmap() {
  printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: %s\n  namespace: myworld\n  labels:\n    app: myworld-db-backup\ndata:\n  %s: |\n' "$1" "$3"
  tr -d '\r' < "$2" | sed 's/^\(.\)/    \1/'
}

# 공개키 하나만 들어 있고 잠글 수 있는지 본다. 기본 gpg 폴더의 설정에 기대지 않게 빈 임시 폴더에서 돌리고, 멈추면 시간 제한으로 끝낸다.
# 지문을 찍어 키를 만든 사람이 견줄 수 있게 한다.
check_public_key() {
  local info rc=0
  [ -s "$PUBLIC_KEY" ] || fail "공개키 파일이 없거나 비었다"
  if grep -q 'PRIVATE KEY' "$PUBLIC_KEY"; then fail "푸는 키가 든 파일이다. 서버에 넣지 않았다"; fi
  grep -q '^-----BEGIN PGP PUBLIC KEY BLOCK-----' "$PUBLIC_KEY" || fail "공개키 글 파일(gpg --armor --export)이 아니다"
  command -v gpg >/dev/null 2>&1 || fail "이 PC 에 gpg 가 없어 공개키를 확인하지 못했다(Git Bash 에 들어 있다)"
  # 터미널 창이 닫히거나 Ctrl+C 로 끊겨도 임시 폴더를 지운다. --foreground 라 gpg 도 그 신호를 바로 받는다.
  KEY_HOME=""
  trap '[ -z "$KEY_HOME" ] || rm -rf "$KEY_HOME"' EXIT
  trap 'exit 1' INT TERM HUP
  KEY_HOME=$(mktemp -d) || fail "임시 폴더를 만들지 못했다"
  info=$(GNUPGHOME="$KEY_HOME" timeout --foreground -k 5 "$GPG_TIMEOUT" gpg --batch --no-autostart --show-keys --with-colons "$PUBLIC_KEY" 2>/dev/null) || rc=$?
  case "$rc" in
    0) ;;
    124 | 137) fail "gpg 가 ${GPG_TIMEOUT}초 안에 끝나지 않아 공개키를 확인하지 못했다. 서버에 넣지 않았다" ;;
    *) fail "공개키를 읽지 못했다" ;;
  esac
  if grep -q '^sec' <<< "$info"; then fail "푸는 키가 든 파일이다. 서버에 넣지 않았다"; fi
  [ "$(grep -c '^pub' <<< "$info")" = 1 ] || fail "공개키 파일에 키가 하나가 아니다"
  awk -F: '$1 == "pub" { ok = ($12 ~ /E/ && $2 !~ /[erdi]/ && $7 == "") } END { exit !ok }' <<< "$info" \
    || fail "잠글 수 없는 키거나 기한이 있는 키다(기한 없이 만든다: 기한이 지나면 백업이 멈춘다)"
  echo "  [공개키 지문: $(awk -F: '$1 == "fpr" { print $10; exit }' <<< "$info"). 키를 만들 때 적어 둔 지문과 같은지 본다]" >&2
}

# 서비스의 DB 주소를 ConfigMap 에서 읽어 DB_ADDRESS, DB_PORT 에 담는다. 하나라도 없거나 서로 다르면 멈춘다. 주소는 찍지 않는다.
read_db_address() {
  local names="" svc lines name url endpoint="" re='^(jdbc:postgresql|postgres|postgresql)://([0-9]{1,3}(\.[0-9]{1,3}){3})(:([0-9]{1,5}))?/'
  for svc in "${SERVICES[@]}"; do names="$names myworld-$svc-config"; done
  lines=$(kctl "-n myworld get configmap$names -o jsonpath='{range .items[*]}{.metadata.name}{\" \"}{.data.DB_URL}{.data.SPRING_DATASOURCE_URL}{\"\\n\"}{end}'") \
    || fail "서비스의 ConfigMap 을 읽지 못했다. 아무것도 적용하지 않았다"
  [ "$(grep -c . <<< "$lines")" = "${#SERVICES[@]}" ] || fail "서비스 ConfigMap 의 수가 다르다. 아무것도 적용하지 않았다"
  while read -r name url; do
    [[ $url =~ $re ]] || fail "$name 의 DB 주소가 IPv4 가 아니다. NetworkPolicy 에 넣을 수 없어 아무것도 적용하지 않았다"
    if [ -n "$endpoint" ] && [ "$endpoint" != "${BASH_REMATCH[2]} ${BASH_REMATCH[5]:-5432}" ]; then
      fail "$name 의 DB 가 다른 서비스와 다른 곳에 있다. 36-db-backup.yaml 의 NetworkPolicy 에 자리를 더한 뒤 적용한다"
    fi
    DB_ADDRESS=${BASH_REMATCH[2]}
    DB_PORT=${BASH_REMATCH[5]:-5432}
    endpoint="$DB_ADDRESS $DB_PORT"
  done <<< "$lines"
}

render_backup() {
  render_configmap myworld-db-backup-script "${SCRIPT_DIR}/db-backup.sh" db-backup.sh
  echo "---"
  sed -e "s|HOST_DB_ADDRESS|${DB_ADDRESS}|g" -e "s|HOST_DB_PORT|${DB_PORT}|g" "${SCRIPT_DIR}/36-db-backup.yaml"
}

if [ -n "$PUBLIC_KEY" ]; then check_public_key; fi
read_db_address
if [ "$MODE" = render ]; then render_backup; exit 0; fi

if [ -n "$PUBLIC_KEY" ]; then
  render_configmap "$KEY_OBJECT" "$PUBLIC_KEY" backup.pub.asc | kctl apply -f -
else
  found=$(kctl -n myworld get configmap "$KEY_OBJECT" --ignore-not-found -o name) || fail "공개키 ConfigMap 이 있는지 확인하지 못했다"
  [ "$found" = "configmap/${KEY_OBJECT}" ] || fail "공개키가 아직 없다. --public-key <파일> 을 붙여 다시 돌린다(myworld-deploy 스킬의 \"DB 백업\")"
fi
echo "  [36-db-backup.yaml 적용: ConfigMap myworld-db-backup-script, NetworkPolicy 와 CronJob myworld-db-backup]"
render_backup | kctl apply -f -
