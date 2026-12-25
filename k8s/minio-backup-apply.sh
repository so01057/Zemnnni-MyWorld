#!/bin/bash
# ==========================================================================
# [myworld] 둘째 디스크 백업(T-61b)의 ConfigMap 과 CronJob 을 운영 서버에 적용한다
# 사용법 (저장소 루트에서):
#   ./k8s/minio-backup-apply.sh --remote <ssh 호스트>
#       시크릿 myworld-minio-backup-secret 이 있으면 ConfigMap myworld-minio-backup-script(k8s/minio-backup.sh)와
#       CronJob myworld-minio-backup(k8s/34-minio-backup.yaml)을 적용한다. 없으면 한 줄로 알리고 건너뛴다(0 으로 끝난다).
#       deploy.sh --remote <호스트> --apply 가 맨 끝에 이것을 부른다. 몇 번 돌려도 결과가 같다.
#   ./k8s/minio-backup-apply.sh --remote <ssh 호스트> --render
#       적용하지 않고 적용할 YAML 만 출력한다. 바뀌는 것을 미리 보려면:
#         ./k8s/minio-backup-apply.sh --remote <호스트> --render | ssh <호스트> 'sudo k3s kubectl diff -f -'
#   ./k8s/minio-backup-apply.sh --remote <ssh 호스트> --restore-job restore-test
#   ./k8s/minio-backup-apply.sh --remote <ssh 호스트> --restore-job restore <버킷> [수]
#       복구 Job(k8s/minio-restore-job.yaml)의 YAML 을 출력한다. 적용하지 않는다. 넣으려면 출력을
#       ssh <호스트> 'sudo k3s kubectl apply -f -' 로 넘긴다.
#
# DB 덤프 폴더의 hostPath(HOST_DB_DUMP_DIR)는 서버 계정의 홈 아래 backups 이고, 덤프를 옮기는 initContainer 는
# 그 계정의 uid·gid(HOST_ACCOUNT_UID, HOST_ACCOUNT_GID)로 돈다. 계정 이름과 숫자를 저장소에 적지 않으려고
# 적용할 때 ssh 로 서버의 $HOME, id -u, id -g 를 읽어 바꿔 넣는다. 시크릿은 이름만 묻고 값은 읽지 않는다.
# 원격 서버에는 `sudo k3s` 를 비밀번호 없이 쓸 수 있는 sudoers 설정이 있어야 한다(deploy.sh 와 같다).
# ==========================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KEY_OBJECT="myworld-minio-backup-secret"
REMOTE=""
MODE="apply"
RESTORE_ARGS=()

while [[ "$#" -gt 0 ]]; do
  case $1 in
    --remote) REMOTE="${2:-}"; shift ;;
    --render) MODE="render" ;;
    --restore-job) MODE="restore-job"; shift; RESTORE_ARGS=("$@"); break ;;
    *) echo "알 수 없는 옵션: $1" >&2; exit 1 ;;
  esac
  shift
done
if [ -z "$REMOTE" ]; then
  echo "--remote <ssh 호스트> 가 필요하다. 둘째 디스크 백업은 운영 서버에만 있다." >&2
  exit 1
fi

kctl() { ssh "$REMOTE" "sudo k3s kubectl $*"; }

# 서버 계정의 홈, uid, gid 를 한 번에 읽어 DUMP_DIR, ACCOUNT_UID, ACCOUNT_GID 에 담는다.
# 뜻밖의 값이면 매니페스트에 넣지 않고 멈춘다. root 계정이면 멈춘다(initContainer 는 root 가 아니어야 한다).
read_account() {
  local facts home
  facts=$(ssh "$REMOTE" 'printf "%s\n%s\n%s\n" "$HOME" "$(id -u)" "$(id -g)"') || { echo "  [실패: 서버 계정의 홈과 uid 를 읽지 못했다]" >&2; return 1; }
  { IFS= read -r home; IFS= read -r ACCOUNT_UID; IFS= read -r ACCOUNT_GID; } <<< "$facts" || true
  if [[ ! "$home" =~ ^/[A-Za-z0-9._/-]+$ ]] || [[ "$home" == *..* ]]; then
    echo "  [실패: 서버의 홈 폴더 경로가 뜻밖이다. 매니페스트에 넣지 않았다]" >&2
    return 1
  fi
  if [[ ! "${ACCOUNT_UID:-}" =~ ^[1-9][0-9]*$ ]] || [[ ! "${ACCOUNT_GID:-}" =~ ^[0-9]+$ ]]; then
    echo "  [실패: 서버 계정의 uid·gid 가 뜻밖이다(root 계정으로는 적용하지 않는다). 매니페스트에 넣지 않았다]" >&2
    return 1
  fi
  DUMP_DIR="${home%/}/backups"
}

# k8s/minio-backup.sh 를 ConfigMap 으로 감싼다. kubectl 없이 만들어 어디서 돌려도 같은 글이 나온다.
render_configmap() {
  local script="${SCRIPT_DIR}/minio-backup.sh"
  if grep -q $'\r' "$script"; then
    echo "  [실패: k8s/minio-backup.sh 에 CR 이 있다(CRLF 로 받은 체크아웃). 파드의 sh 가 읽지 못한다]" >&2
    return 1
  fi
  cat <<'EOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: myworld-minio-backup-script
  namespace: myworld
  labels:
    app: myworld-minio-backup
data:
  minio-backup.sh: |
EOF
  sed 's/^\(.\)/    \1/' "$script"
}

render_backup() {
  read_account || return 1
  render_configmap || return 1
  echo "---"
  sed -e "s|HOST_DB_DUMP_DIR|${DUMP_DIR}|g" -e "s|HOST_ACCOUNT_UID|${ACCOUNT_UID}|g" -e "s|HOST_ACCOUNT_GID|${ACCOUNT_GID}|g" \
    "${SCRIPT_DIR}/34-minio-backup.yaml"
}

render_restore_job() {
  local args
  case "${RESTORE_ARGS[0]:-}" in
    restore-test)
      [ "${#RESTORE_ARGS[@]}" = 1 ] || { echo "restore-test 는 인자를 받지 않는다" >&2; return 1; }
      args='"restore-test"'
      ;;
    restore)
      if [ "${#RESTORE_ARGS[@]}" -lt 2 ] || [ "${#RESTORE_ARGS[@]}" -gt 3 ]; then
        echo "쓰는 법: --restore-job restore <버킷> [수]" >&2; return 1
      fi
      if [[ ! "${RESTORE_ARGS[1]}" =~ ^[a-z0-9][a-z0-9.-]*[a-z0-9]$ ]] || [[ "${RESTORE_ARGS[1]}" == *..* ]]; then
        echo "버킷 이름이 아니다" >&2; return 1
      fi
      args="\"restore\", \"${RESTORE_ARGS[1]}\""
      if [ "${#RESTORE_ARGS[@]}" = 3 ]; then
        [[ "${RESTORE_ARGS[2]}" =~ ^[0-9]+$ ]] || { echo "수가 아니다" >&2; return 1; }
        args="${args}, \"${RESTORE_ARGS[2]}\""
      fi
      ;;
    *) echo "쓰는 법: --restore-job restore-test | --restore-job restore <버킷> [수]" >&2; return 1 ;;
  esac
  sed "s|RESTORE_ARGS|${args}|g" "${SCRIPT_DIR}/minio-restore-job.yaml"
}

case "$MODE" in
  render) render_backup ;;
  restore-job) render_restore_job ;;
  apply)
    # 건너뛰는 것은 "없음"이 분명할 때뿐이다(deploy.sh 의 알림 시크릿 확인과 같다).
    if ! found=$(kctl -n myworld get secret "$KEY_OBJECT" --ignore-not-found -o name); then
      echo "  [실패: 시크릿 ${KEY_OBJECT} 이 있는지 확인하지 못했다. 34-minio-backup.yaml 을 적용하지 않았다]"
      exit 1
    fi
    if [ -z "$found" ]; then
      echo "  [34-minio-backup.yaml 건너뜀: 시크릿 ${KEY_OBJECT} 없음. 백업 전용 키를 만든 뒤 다시 적용한다 (myworld-deploy 스킬의 \"둘째 디스크 백업\")]"
      exit 0
    fi
    if [ "$found" != "secret/${KEY_OBJECT}" ]; then
      echo "  [실패: 시크릿 확인의 출력이 뜻밖이다. 34-minio-backup.yaml 을 적용하지 않았다]"
      exit 1
    fi
    rendered=$(render_backup) || { echo "  [실패: 34-minio-backup.yaml 을 만들지 못했다. 적용하지 않았다]"; exit 1; }
    echo "  [34-minio-backup.yaml 적용: ConfigMap myworld-minio-backup-script 와 CronJob myworld-minio-backup]"
    printf '%s\n' "$rendered" | kctl apply -f -
    ;;
esac
