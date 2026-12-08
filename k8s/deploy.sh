#!/bin/bash
# ==========================================================================
# [myworld] k3s 전체 빌드 & 배포 스크립트
# 사용법: ./k8s/deploy.sh [옵션]
#   --registry <레지스트리>  컨테이너 레지스트리 주소 (기본: ghcr.io/so01057)
#   --skip-build             이미지 빌드 생략 (이미 빌드된 이미지 사용)
#   --skip-push              이미지 푸시 생략 (로컬 k3s 이미지 직접 주입)
#   --apply                  kubectl apply 실행
#   --local                  로컬 k3s에 이미지 직접 임포트 (레지스트리 없이)
# ==========================================================================

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(dirname "$SCRIPT_DIR")"

# .env 파일 로드 (시크릿 관리)
ENV_FILE="${ROOT_DIR}/.env"
if [ -f "$ENV_FILE" ]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
  echo "  .env 로드 완료"
else
  echo "  경고: .env 파일 없음 (${ENV_FILE})"
fi

REGISTRY="ghcr.io/so01057"
SKIP_BUILD=false
SKIP_PUSH=false
DO_APPLY=false
LOCAL_MODE=false

while [[ "$#" -gt 0 ]]; do
  case $1 in
    --registry) REGISTRY="$2"; shift ;;
    --skip-build) SKIP_BUILD=true ;;
    --skip-push) SKIP_PUSH=true ;;
    --apply) DO_APPLY=true ;;
    --local) LOCAL_MODE=true; SKIP_PUSH=true ;;
    *) echo "알 수 없는 옵션: $1"; exit 1 ;;
  esac
  shift
done

IMAGES=(
  "myworld-gateway:${REGISTRY}/myworld-gateway:latest:${ROOT_DIR}/myworld-gateway/Dockerfile:${ROOT_DIR}"
  "myworld-auth:${REGISTRY}/myworld-auth:latest:${ROOT_DIR}/myworld-auth/Dockerfile:${ROOT_DIR}"
  "myworld-portfolio:${REGISTRY}/myworld-portfolio:latest:${ROOT_DIR}/myworld-portfolio/Dockerfile:${ROOT_DIR}"
  "myworld-invest:${REGISTRY}/myworld-invest:latest:${ROOT_DIR}/myworld-invest/Dockerfile:${ROOT_DIR}"
  "myworld-plan:${REGISTRY}/myworld-plan:latest:${ROOT_DIR}/myworld-plan/Dockerfile:${ROOT_DIR}"
  "myworld-auth-ui-web:${REGISTRY}/myworld-auth-ui-web:latest:${ROOT_DIR}/apps/myworld-auth-ui-web/Dockerfile:${ROOT_DIR}"
  "myworld-portfolio-ui-web:${REGISTRY}/myworld-portfolio-ui-web:latest:${ROOT_DIR}/apps/myworld-portfolio-ui-web/Dockerfile:${ROOT_DIR}"
  "myworld-invest-ui-web:${REGISTRY}/myworld-invest-ui-web:latest:${ROOT_DIR}/apps/myworld-invest-ui-web/Dockerfile:${ROOT_DIR}"
  "myworld-plan-ui-web:${REGISTRY}/myworld-plan-ui-web:latest:${ROOT_DIR}/apps/myworld-plan-ui-web/Dockerfile:${ROOT_DIR}"
  "myworld-blog:${REGISTRY}/myworld-blog:latest:${ROOT_DIR}/myworld-blog/Dockerfile:${ROOT_DIR}"
  "myworld-blog-ui-web:${REGISTRY}/myworld-blog-ui-web:latest:${ROOT_DIR}/apps/myworld-blog-ui-web/Dockerfile:${ROOT_DIR}"
)

echo "=========================================="
echo "  myworld k3s 배포 시작"
echo "  레지스트리: ${REGISTRY}"
echo "=========================================="

# 이미지 빌드
if [ "$SKIP_BUILD" = false ]; then
  echo ""
  echo "[1/4] 컨테이너 이미지 빌드..."
  for entry in "${IMAGES[@]}"; do
    IFS=':' read -r name image tag dockerfile context <<< "$entry"
    full_image="${image}:${tag}"
    echo "  빌드: ${full_image}"
    docker build -t "${image}:latest" -f "${dockerfile}" "${context}"
  done
  echo "  빌드 완료"
fi

# 로컬 k3s 이미지 임포트 (레지스트리 없이 사용할 경우)
if [ "$LOCAL_MODE" = true ]; then
  echo ""
  echo "[2/4] 로컬 k3s에 이미지 임포트 (k3s ctr images import)..."
  for entry in "${IMAGES[@]}"; do
    IFS=':' read -r name image tag dockerfile context <<< "$entry"
    echo "  임포트: ${image}:latest"
    docker save "${image}:latest" | sudo k3s ctr images import -
  done
  echo "  임포트 완료"
fi

# 이미지 푸시
if [ "$SKIP_PUSH" = false ]; then
  echo ""
  echo "[2/4] 컨테이너 이미지 레지스트리 푸시..."
  for entry in "${IMAGES[@]}"; do
    IFS=':' read -r name image tag dockerfile context <<< "$entry"
    echo "  푸시: ${image}:latest"
    docker push "${image}:latest"
  done
  echo "  푸시 완료"
fi

# manifest 내 REGISTRY 치환 후 임시 생성
echo ""
echo "[3/4] k8s 매니페스트 준비 (레지스트리 주소 치환)..."
TEMP_DIR=$(mktemp -d)
for f in "${SCRIPT_DIR}"/*.yaml; do
  basename=$(basename "$f")
  if [[ "$basename" == 01-secrets.* ]]; then
    continue
  fi
  sed "s|REGISTRY|${REGISTRY}|g" "$f" > "${TEMP_DIR}/${basename}"
done
echo "  매니페스트 준비 완료: ${TEMP_DIR}"

# kubectl apply
if [ "$DO_APPLY" = true ]; then
  echo ""
  echo "[4/4] k3s 클러스터에 배포 (JVM CPU 스파이크 방지: 순차 기동)..."

  # namespace 먼저
  [ -f "${TEMP_DIR}/00-namespace.yaml" ] && kubectl apply -f "${TEMP_DIR}/00-namespace.yaml"

  # 시크릿: git에 없는 k8s/01-secrets.local.yaml 이 있을 때만 적용한다.
  # 없으면 클러스터에 있는 값을 그대로 둔다. (템플릿: k8s/01-secrets.example.yaml)
  if [ -f "${SCRIPT_DIR}/01-secrets.local.yaml" ]; then
    echo "  [시크릿 적용: 01-secrets.local.yaml]"
    kubectl apply -f "${SCRIPT_DIR}/01-secrets.local.yaml"
  else
    echo "  [시크릿 건너뜀: k8s/01-secrets.local.yaml 없음, 클러스터 값 유지]"
  fi

  [ -f "${TEMP_DIR}/02-configmaps.yaml" ] && kubectl apply -f "${TEMP_DIR}/02-configmaps.yaml"

  # UI/ingress는 CPU 부하 없으므로 한번에
  for f in 06-auth-ui.yaml 07-portfolio-ui.yaml 08-ingress.yaml 09-clusterissuer.yaml 10-ingress-prod.yaml 11-https-redirect.yaml 16-invest-ui.yaml 22-plan-ui.yaml; do
    [ -f "${TEMP_DIR}/$f" ] && kubectl apply -f "${TEMP_DIR}/$f"
  done
  [ -f "${TEMP_DIR}/25-blog-ui.yaml" ] && kubectl apply -f "${TEMP_DIR}/25-blog-ui.yaml"

  # JVM 백엔드: 60초 간격 순차 기동으로 CPU 스파이크 분산
  echo "  [gateway 기동...]"
  kubectl apply -f "${TEMP_DIR}/03-gateway.yaml"
  echo "  60초 대기 (gateway JVM 안정화)..."
  sleep 60

  echo "  [auth 기동...]"
  kubectl apply -f "${TEMP_DIR}/04-auth-backend.yaml"
  echo "  60초 대기 (auth JVM 안정화)..."
  sleep 60

  echo "  [portfolio 기동...]"
  kubectl apply -f "${TEMP_DIR}/05-portfolio-backend.yaml"
  echo "  60초 대기 (portfolio JVM 안정화)..."
  sleep 60

  echo "  [invest 기동...]"
  kubectl apply -f "${TEMP_DIR}/17-invest-backend.yaml"
  echo "  60초 대기 (invest JVM 안정화)..."
  sleep 60

  echo "  [plan 기동...]"
  kubectl apply -f "${TEMP_DIR}/21-plan-backend.yaml"

  # Go 서비스는 JVM처럼 CPU를 몰아 쓰지 않아 대기 없이 띄운다
  echo "  [blog 기동...]"
  kubectl apply -f "${TEMP_DIR}/24-blog-backend.yaml"

  echo ""
  echo "  배포 현황 확인 중..."
  sleep 5
  kubectl get all -n myworld
else
  echo ""
  echo "[4/4] 배포 생략 (--apply 플래그 없음)"
  echo "  다음 명령어로 배포하세요:"
  echo "  kubectl apply -f ${TEMP_DIR} --recursive"
  echo ""
  echo "  또는 스크립트 재실행:"
  echo "  ./k8s/deploy.sh --apply"
fi

echo ""
echo "=========================================="
echo "  완료!"
echo ""
echo "  접속 정보 (hosts 파일 등록 필요):"
echo "  <k3s-노드-IP>  api.myworld.local"
echo "  <k3s-노드-IP>  admin.myworld.local"
echo "  <k3s-노드-IP>  portfolio.myworld.local"
echo ""
echo "  NodePort 직접 접근:"
echo "  http://<k3s-노드-IP>:30080  (API 게이트웨이)"
echo "=========================================="

# 임시 파일 정리
rm -rf "${TEMP_DIR}"
