#!/bin/bash
# ==========================================================================
# [myworld] k3s 전체 빌드 & 배포 스크립트
# 사용법: ./k8s/deploy.sh [옵션]
#   --remote <ssh 호스트>    운영 서버 k3s 에 SSH 로 이미지를 넣고 배포한다 (예: --remote myworld-srv)
#   --local                  이 PC 의 k3s 에 이미지를 직접 넣는다
#   --apply                  매니페스트를 적용한다 (없으면 빌드·주입만)
#   --enable-yuunnmy-notify  --apply 의 맨 끝에 32-yuunnmy-redis.yaml 을 적용하고 yuunnmy 를 다시 띄운다 (없으면 32 는 건너뛴다)
#                            탈퇴 정리가 함께 시작되고 되돌릴 수 없다. docs/reference/services/notify.md "운영 배포"의
#                            "yuunnmy를 Redis에 붙이고 알림 켜기" 확인(탈퇴 스트림 겹침, DB 백업)을 마친 뒤에만 쓴다.
#                            ConfigMap 이 같아도 줄 때마다 yuunnmy 를 다시 띄운다. 만들던 초안이 끊기고, 알림이 켜져 있으면
#                            끊긴 초안마다 실패 알림이 나간다. 이미 켜진 운영의 평소 배포에는 주지 않는다.
#   --only <이름,...>        이 이미지들만 빌드·주입한다 (예: --only myworld-auth,myworld-auth-ui-web)
#                            아래 IMAGES 에 없는 이름이 하나라도 있으면 아무것도 하지 않고 아는 이름을 보여 준 뒤 1로 끝난다
#   --build-arg <이름=값>    docker build 에 넘기는 빌드 인자. 여러 번 줄 수 있다. --only 로 이미지 하나만 고를 때만 쓴다
#                            (예: --only myworld-stt --build-arg MODEL_NAME=<이름> --build-arg MODEL_SHA256=<sha256>, 값은 myworld-stt/MODELS.md)
#   --skip-build             이미지 빌드 생략 (이미 빌드된 이미지 사용)
#   --registry <레지스트리>  이미지 이름 앞부분 (기본: ghcr.io/so01057)
#   --skip-push              레지스트리 푸시 생략 (--local, --remote 는 자동으로 생략)
#
# --remote 와 --apply 를 함께 주면 맨 끝에 둘째 디스크 백업(34-minio-backup.yaml, k8s/minio-backup-apply.sh)도 적용한다.
# 시크릿 myworld-minio-backup-secret 이 없으면 한 줄로 알리고 건너뛴다. 이 PC 의 k3s(--remote 없음)에는 적용하지 않는다.
#
# 운영 배포: ./k8s/deploy.sh --remote myworld-srv --apply
#   원격 서버에는 `sudo k3s` 를 비밀번호 없이 쓸 수 있는 sudoers 설정이 있어야 한다.
#   시크릿은 이 스크립트가 만들지 않는다. 운영 서버의 클러스터에 있는 값을 그대로 쓴다.
# ==========================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(dirname "$SCRIPT_DIR")"

REGISTRY="ghcr.io/so01057"
SKIP_BUILD=false
SKIP_PUSH=false
DO_APPLY=false
YUUNNMY_NOTIFY=false
LOCAL_MODE=false
REMOTE=""
ONLY=""
BUILD_ARGS=()

while [[ "$#" -gt 0 ]]; do
  case $1 in
    --registry) REGISTRY="$2"; shift ;;
    --skip-build) SKIP_BUILD=true ;;
    --skip-push) SKIP_PUSH=true ;;
    --apply) DO_APPLY=true ;;
    --enable-yuunnmy-notify) YUUNNMY_NOTIFY=true ;;
    --local) LOCAL_MODE=true; SKIP_PUSH=true ;;
    --remote) REMOTE="$2"; SKIP_PUSH=true; shift ;;
    --only) ONLY=",$2,"; shift ;;
    --build-arg) BUILD_ARGS+=(--build-arg "$2"); shift ;;
    *) echo "알 수 없는 옵션: $1"; exit 1 ;;
  esac
  shift
done
if [ "$YUUNNMY_NOTIFY" = true ] && [ "$DO_APPLY" = false ]; then
  echo "--enable-yuunnmy-notify 는 --apply 와 함께만 쓴다"; exit 1
fi
# 빌드 인자는 이미지마다 뜻이 다르다. 여러 이미지에 같은 인자가 들어가지 않게 이미지 하나를 고른 빌드에서만 받는다.
if [ "${#BUILD_ARGS[@]}" -gt 0 ]; then
  if [ -z "$ONLY" ] || [[ "${ONLY:1:${#ONLY}-2}" == *,* ]]; then
    echo "--build-arg 는 --only 로 이미지 하나만 고를 때 쓴다"; exit 1
  fi
  if [ "$SKIP_BUILD" = true ]; then
    echo "--build-arg 는 --skip-build 와 함께 쓸 수 없다"; exit 1
  fi
fi

# kubectl 과 이미지 주입은 원격이면 SSH 로, 아니면 이 PC 에서 한다. 매니페스트는 표준 입력으로 넘긴다.
if [ -n "$REMOTE" ]; then
  kctl() { ssh "$REMOTE" "sudo k3s kubectl $*"; }
  import_image() { docker save "$1" | ssh "$REMOTE" 'sudo k3s ctr -n k8s.io images import -'; }
else
  kctl() { kubectl "$@"; }
  import_image() { docker save "$1" | sudo k3s ctr -n k8s.io images import -; }
fi
kapply() { for f in "$@"; do [ -f "${TEMP_DIR}/$f" ] && kctl apply -f - < "${TEMP_DIR}/$f"; done; return 0; }
wait_ready() {
  echo "  $1 준비 대기..."
  kctl -n myworld rollout status "deploy/$1" --timeout=420s
}

# 이름 : Dockerfile (빌드 컨텍스트는 저장소 루트)
IMAGES=(
  "myworld-gateway:myworld-gateway/Dockerfile"
  "myworld-auth:myworld-auth/Dockerfile"
  "myworld-portfolio:myworld-portfolio/Dockerfile"
  "myworld-invest:myworld-invest/Dockerfile"
  "myworld-plan:myworld-plan/Dockerfile"
  "myworld-blog:myworld-blog/Dockerfile"
  "myworld-yuunnmy:myworld-yuunnmy/Dockerfile"
  "myworld-notify:myworld-notify/Dockerfile"
  "myworld-stt:myworld-stt/Dockerfile"
  "myworld-auth-ui-web:apps/myworld-auth-ui-web/Dockerfile"
  "myworld-portfolio-ui-web:apps/myworld-portfolio-ui-web/Dockerfile"
  "myworld-invest-ui-web:apps/myworld-invest-ui-web/Dockerfile"
  "myworld-plan-ui-web:apps/myworld-plan-ui-web/Dockerfile"
  "myworld-blog-ui-web:apps/myworld-blog-ui-web/Dockerfile"
  "myworld-yuunnmy-ui-web:apps/myworld-yuunnmy-ui-web/Dockerfile"
  "myworld-notify-ui-web:apps/myworld-notify-ui-web/Dockerfile"
  "myworld-admin-ui-web:apps/myworld-admin-ui-web/Dockerfile"
  "myworld-home-web:apps/myworld-home-web/Dockerfile"
)
selected() { [ -z "$ONLY" ] || [[ "$ONLY" == *",$1,"* ]]; }

# --only 의 이름은 docker, ssh, kubectl 을 부르기 전에 모두 확인한다. 빈 이름(--only "", 겹친 쉼표)도 모르는 이름이다.
known_image() {
  local entry
  for entry in "${IMAGES[@]}"; do [ "${entry%%:*}" = "$1" ] && return 0; done
  return 1
}
UNKNOWN=""
rest="${ONLY#,}"
while [ -n "$rest" ]; do
  name="${rest%%,*}"; rest="${rest#*,}"
  known_image "$name" || UNKNOWN="${UNKNOWN} '${name}'"
done
if [ -n "$UNKNOWN" ]; then
  echo "--only 에 모르는 이름이 있다:${UNKNOWN}. 아무것도 하지 않았다. 아는 이름:"
  for entry in "${IMAGES[@]}"; do echo "  ${entry%%:*}"; done
  exit 1
fi

echo "=========================================="
echo "  myworld k3s 배포 시작"
echo "  레지스트리: ${REGISTRY}  대상: ${REMOTE:-$([ "$LOCAL_MODE" = true ] && echo '이 PC k3s' || echo '레지스트리')}"
echo "=========================================="

if [ "$SKIP_BUILD" = false ]; then
  echo ""
  echo "[1/4] 컨테이너 이미지 빌드..."
  for entry in "${IMAGES[@]}"; do
    name=${entry%%:*}; selected "$name" || continue
    echo "  빌드: ${REGISTRY}/${name}:latest"
    docker build ${BUILD_ARGS[@]+"${BUILD_ARGS[@]}"} -t "${REGISTRY}/${name}:latest" -f "${ROOT_DIR}/${entry#*:}" "${ROOT_DIR}"
  done
fi

if [ "$LOCAL_MODE" = true ] || [ -n "$REMOTE" ]; then
  echo ""
  echo "[2/4] k3s 에 이미지 주입 (${REMOTE:-이 PC})..."
  for entry in "${IMAGES[@]}"; do
    name=${entry%%:*}; selected "$name" || continue
    echo "  주입: ${REGISTRY}/${name}:latest"
    import_image "${REGISTRY}/${name}:latest"
  done
elif [ "$SKIP_PUSH" = false ]; then
  echo ""
  echo "[2/4] 컨테이너 이미지 레지스트리 푸시..."
  for entry in "${IMAGES[@]}"; do
    name=${entry%%:*}; selected "$name" || continue
    docker push "${REGISTRY}/${name}:latest"
  done
fi

echo ""
echo "[3/4] k8s 매니페스트 준비 (레지스트리 주소 치환)..."
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "${TEMP_DIR}"' EXIT
for f in "${SCRIPT_DIR}"/*.yaml; do
  basename=$(basename "$f")
  [[ "$basename" == 01-secrets.* ]] && continue
  sed "s|REGISTRY|${REGISTRY}|g" "$f" > "${TEMP_DIR}/${basename}"
done

if [ "$DO_APPLY" = false ]; then
  echo ""
  echo "[4/4] 배포 생략 (--apply 없음). 이미지만 바꿨다면 해당 Deployment 를 rollout restart 하세요."
  exit 0
fi

echo ""
echo "[4/4] 클러스터에 배포 (JVM 서비스는 앞 서비스가 준비된 뒤 하나씩 띄운다)..."
kapply 00-namespace.yaml

# 시크릿: git 에 없는 k8s/01-secrets.local.yaml 이 있을 때만 적용한다. 없으면 클러스터 값을 그대로 둔다.
if [ -f "${SCRIPT_DIR}/01-secrets.local.yaml" ]; then
  echo "  [시크릿 적용: 01-secrets.local.yaml]"
  kctl apply -f - < "${SCRIPT_DIR}/01-secrets.local.yaml"
else
  echo "  [시크릿 건너뜀: k8s/01-secrets.local.yaml 없음, 클러스터 값 유지]"
fi

kapply 02-configmaps.yaml 23-redis.yaml
wait_ready myworld-redis

# 오브젝트 저장소(MinIO). myworld-minio-secret 이 클러스터에 있어야 뜬다. plan·auth 보다 먼저 준비한다.
kapply 26-minio.yaml
echo "  myworld-minio 준비 대기..."
kctl -n myworld rollout status statefulset/myworld-minio --timeout=180s

# 화면과 ingress 는 CPU 를 많이 쓰지 않아 한꺼번에 적용한다. 08-ingress 는 .local 개발용이라 원격 운영에는 넣지 않는다.
kapply 06-auth-ui.yaml 07-portfolio-ui.yaml 16-invest-ui.yaml 19-admin-ui.yaml 20-home-web.yaml 22-plan-ui.yaml 25-blog-ui.yaml 29-yuunnmy-ui.yaml 31-notify-ui.yaml
[ -z "$REMOTE" ] && kapply 08-ingress.yaml
# 33-notify-ingress(notify.zemnnni.com)는 인증서를 HTTP-01 로 받는다. 그 이름이 DNS 에서 풀리는 클러스터에만 맞다(운영은 풀린다).
kapply 09-clusterissuer.yaml 10-ingress-prod.yaml 11-https-redirect.yaml 12-traefik-config.yaml 27-minio-public-ingress.yaml 37-blog-api-limit.yaml 33-notify-ingress.yaml

# 알림 백엔드는 gateway(NOTIFY_SERVICE_URL)보다 먼저 준비한다. myworld-notify-db-secret 이 클러스터에 있어야 뜨므로,
# 없으면 420초를 기다리다 실패하는 대신 건너뛴다. 이름만 묻는다(값은 읽지 않는다).
# 건너뛰는 것은 "없음"이 분명할 때뿐이다: --ignore-not-found 로 물어 성공했는데 출력이 비었을 때.
# ssh 가 끊기거나 kubectl 이 다른 오류를 내면 건너뛰지 않고 실패로 끝낸다.
# 알림 백엔드가 준비되지 못해도 다른 서비스 배포는 막지 않는다(gateway 는 알림 백엔드 없이도 뜬다).
# 경고를 찍고 나머지를 적용한 뒤 맨 끝에 실패로 끝낸다.
NOTIFY_READY=false
FAILED=""
if ! notify_secret=$(kctl -n myworld get secret myworld-notify-db-secret --ignore-not-found -o name); then
  echo "  [실패: 시크릿 myworld-notify-db-secret 이 있는지 확인하지 못했다. 30-notify-backend.yaml 부터 적용하지 않고 멈춘다]"
  exit 1
fi
if [ "$notify_secret" = "secret/myworld-notify-db-secret" ]; then
  kapply 30-notify-backend.yaml
  if wait_ready myworld-notify; then
    NOTIFY_READY=true
  else
    FAILED="30-notify-backend.yaml 은 적용했지만 myworld-notify 가 준비되지 못했다"
    echo "  [경고: ${FAILED}. 다른 서비스(03~28)는 이어서 적용하고, 맨 끝에 실패로 끝낸다]"
  fi
elif [ -z "$notify_secret" ]; then
  echo "  [30-notify-backend.yaml 건너뜀: 시크릿 myworld-notify-db-secret 없음. 그 시크릿을 만든 뒤 다시 --apply (docs/reference/services/notify.md \"운영 배포\"의 \"DB와 시크릿\")]"
else
  echo "  [실패: 시크릿 확인의 출력이 뜻밖이다. 30-notify-backend.yaml 부터 적용하지 않고 멈춘다]"
  exit 1
fi

for pair in 03-gateway.yaml:myworld-gateway 04-auth-backend.yaml:myworld-auth 05-portfolio-backend.yaml:myworld-portfolio \
            17-invest-backend.yaml:myworld-invest 21-plan-backend.yaml:myworld-plan 24-blog-backend.yaml:myworld-blog \
            28-yuunnmy-backend.yaml:myworld-yuunnmy; do
  kapply "${pair%%:*}"
  wait_ready "${pair#*:}"
done

# 음성을 글로 바꾸는 서비스(35-stt.yaml). plan 만 부르고, plan 은 이것 없이도 뜬다(음성으로 일정 추가만 안 된다).
# 그래서 다른 서비스 뒤에 적용하고, 준비되지 못해도(이미지를 아직 넣지 않은 클러스터 등) 경고를 찍고 맨 끝에 실패로 끝낸다.
kapply 35-stt.yaml
if ! wait_ready myworld-stt; then
  FAILED="${FAILED:+${FAILED}. }35-stt.yaml 은 적용했지만 myworld-stt 가 준비되지 못했다(이미지 myworld-stt 를 넣었는지 본다)"
  echo "  [경고: 35-stt.yaml 은 적용했지만 myworld-stt 가 준비되지 못했다. 나머지는 이어서 적용하고, 맨 끝에 실패로 끝낸다]"
fi

# 32-yuunnmy-redis.yaml(yuunnmy 를 Redis 에 붙이고 알림을 켜는 ConfigMap)은 인자를 줬을 때만, 알림 백엔드가 준비된 뒤 맨 끝에 적용한다.
# 적용하는 순간 탈퇴 정리(되돌릴 수 없다)가 함께 켜지므로 곧바로 yuunnmy 를 다시 띄운다. 건너뛸 때는 클러스터의 ConfigMap 을 건드리지 않는다.
if [ "$YUUNNMY_NOTIFY" = false ]; then
  echo "  [32-yuunnmy-redis.yaml 건너뜀: 탈퇴 정리가 함께 켜져 확인(탈퇴 스트림 겹침, DB 백업) 뒤에만 적용한다. 클러스터에 이미 있으면 그대로 둔다. 켜려면 --enable-yuunnmy-notify]"
elif [ "$NOTIFY_READY" = false ]; then
  echo "  [32-yuunnmy-redis.yaml 적용 안 함 (--enable-yuunnmy-notify): 알림 백엔드 myworld-notify 가 준비되지 않았다. 클러스터의 ConfigMap 은 건드리지 않았다]"
  FAILED="${FAILED:+${FAILED}. }32-yuunnmy-redis.yaml 은 적용하지 않았다(알림 백엔드가 준비되지 않음)"
else
  echo "  [32-yuunnmy-redis.yaml 적용 (--enable-yuunnmy-notify): yuunnmy 알림과 탈퇴 정리를 켠다]"
  echo "  [알림: ConfigMap 이 같아도 이 인자를 줄 때마다 yuunnmy 를 다시 띄운다. 만들던 초안이 끊기고, 알림이 켜져 있으면 끊긴 초안마다 실패 알림이 나간다. 이미 켜진 운영의 평소 배포에는 주지 않는다]"
  kapply 32-yuunnmy-redis.yaml
  if ! { kctl -n myworld rollout restart deploy/myworld-yuunnmy && wait_ready myworld-yuunnmy; }; then
    echo "  [실패: ConfigMap myworld-yuunnmy-redis-config 는 이미 들어갔는데 yuunnmy 를 다시 띄우지 못했다. yuunnmy 컨테이너가 다시 뜨는 순간 알림과 탈퇴 정리가 켜진다]"
    echo "  [켜려면: kubectl -n myworld rollout restart deploy/myworld-yuunnmy 를 다시 한다]"
    echo "  [끄려면: kubectl -n myworld delete configmap myworld-yuunnmy-redis-config 뒤 곧바로 kubectl -n myworld rollout restart deploy/myworld-yuunnmy]"
    exit 1
  fi
fi

# 둘째 디스크 백업(34-minio-backup.yaml, CronJob 과 스크립트 ConfigMap)은 운영 서버에만 있다: 둘째 디스크와 백업 전용 키가 있어야 한다.
# 서비스가 아니므로 맨 끝에 적용하고, 적용하지 못해도 위의 서비스 배포는 그대로 둔 채 끝에 실패로 끝낸다.
# 시크릿이 없으면 minio-backup-apply.sh 가 한 줄로 알리고 건너뛴다(0). 저장소의 스크립트가 바뀌면 다음 --apply 가 ConfigMap 을 맞춘다.
if [ -n "$REMOTE" ]; then
  if ! bash "${SCRIPT_DIR}/minio-backup-apply.sh" --remote "$REMOTE"; then
    FAILED="${FAILED:+${FAILED}. }34-minio-backup.yaml(둘째 디스크 백업)을 적용하지 못했다"
    echo "  [경고: 34-minio-backup.yaml(둘째 디스크 백업)을 적용하지 못했다. 서비스 배포는 끝났고, 맨 끝에 실패로 끝낸다]"
  fi
else
  echo "  [34-minio-backup.yaml 건너뜀: 운영 서버의 둘째 디스크와 백업 전용 키가 있어야 한다. --remote 일 때만 적용한다]"
fi

echo ""
kctl -n myworld get pods
echo ""
echo "=========================================="
if [ -n "$FAILED" ]; then
  echo "  실패: ${FAILED}. 그 밖의 매니페스트는 적용됐다."
  echo "=========================================="
  exit 1
fi
echo "  완료! 이미지만 새로 넣은 서비스는 kubectl -n myworld rollout restart deploy/<이름> 으로 다시 띄우세요."
echo "=========================================="
