#!/bin/bash
# ==========================================================================
# 새 서비스 자동 스캐폴딩 스크립트
# 사용법:
#   ./scripts/new-service.sh backend  <서비스명> <포트>  예) ./scripts/new-service.sh backend myworld-chat 8083
#   ./scripts/new-service.sh frontend <서비스명> <서브도메인>  예) ./scripts/new-service.sh frontend myworld-chat-ui chat
# ==========================================================================

set -e

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TYPE=$1
NAME=$2
PARAM=$3

# Cloudflare 자격증명 로드
CREDS_FILE="$HOME/.gh_token"
CF_TOKEN=$(grep CF_TOKEN "$CREDS_FILE" 2>/dev/null | cut -d= -f2)
CF_ZONE_ID=$(grep CF_ZONE_ID "$CREDS_FILE" 2>/dev/null | cut -d= -f2)
# 공인 IP는 저장소에 적지 않는다: 환경변수 PUBLIC_IP, 없으면 자격증명 파일(~/.gh_token)의 PUBLIC_IP=... 줄
PUBLIC_IP="${PUBLIC_IP:-$(grep PUBLIC_IP "$CREDS_FILE" 2>/dev/null | cut -d= -f2)}"

cf_add_dns() {
  local subdomain=$1
  if [ -z "$PUBLIC_IP" ]; then
    echo "  [DNS] PUBLIC_IP가 없어 DNS 등록을 건너뜀 - PUBLIC_IP 환경변수 또는 ~/.gh_token에 설정 후 ${subdomain}.zemnnni.com A 레코드를 추가하세요"
    return
  fi
  if [ -z "$CF_TOKEN" ] || [ -z "$CF_ZONE_ID" ]; then
    echo "  [DNS] Cloudflare 토큰 없음 - 수동으로 추가하세요: ${subdomain}.zemnnni.com → ${PUBLIC_IP}"
    return
  fi
  # 기존 레코드 확인
  EXISTING=$(curl -s "https://api.cloudflare.com/client/v4/zones/$CF_ZONE_ID/dns_records?name=${subdomain}.zemnnni.com&type=A" \
    -H "Authorization: Bearer $CF_TOKEN" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)
  if [ -n "$EXISTING" ]; then
    echo "  [DNS] ${subdomain}.zemnnni.com 이미 존재 (스킵)"
    return
  fi
  RESULT=$(curl -s -X POST "https://api.cloudflare.com/client/v4/zones/$CF_ZONE_ID/dns_records" \
    -H "Authorization: Bearer $CF_TOKEN" \
    -H "Content-Type: application/json" \
    --data "{\"type\":\"A\",\"name\":\"${subdomain}\",\"content\":\"${PUBLIC_IP}\",\"ttl\":300,\"proxied\":false}" \
    | grep -o '"success":[^,}]*')
  echo "  [DNS] ${subdomain}.zemnnni.com 등록 $RESULT"
}

usage() {
  echo "사용법:"
  echo "  백엔드:   $0 backend  <서비스명> <포트>"
  echo "  프론트:   $0 frontend <서비스명> <서브도메인>"
  echo ""
  echo "예시:"
  echo "  $0 backend  myworld-chat 8083"
  echo "  $0 frontend myworld-chat-ui chat"
  exit 1
}

[ -z "$TYPE" ] || [ -z "$NAME" ] || [ -z "$PARAM" ] && usage
[[ "$TYPE" != "backend" && "$TYPE" != "frontend" ]] && usage

# 다음 매니페스트 번호 계산
NEXT_NUM=$(ls $ROOT_DIR/k8s/[0-9]*.yaml 2>/dev/null | grep -o '[0-9]\+' | sort -n | tail -1)
NEXT_NUM=$(printf "%02d" $((10#$NEXT_NUM + 1)))

if [ "$TYPE" = "backend" ]; then
  PORT=$PARAM
  SVC_DIR="$ROOT_DIR/$NAME"
  MANIFEST="$ROOT_DIR/k8s/${NEXT_NUM}-${NAME}.yaml"

  echo "[1/3] 백엔드 디렉토리 생성: $SVC_DIR"
  mkdir -p "$SVC_DIR/src/main/resources"

  echo "[2/3] Dockerfile 생성..."
  cat > "$SVC_DIR/Dockerfile" <<EOF
FROM gradle:8.7.0-jdk21 AS builder
WORKDIR /workspace
COPY --chown=gradle:gradle . .
RUN chmod +x gradlew && ./gradlew :${NAME}:build -x test --no-daemon

FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
COPY --from=builder /workspace/${NAME}/build/libs/${NAME}-0.0.1-SNAPSHOT.jar app.jar
EXPOSE ${PORT}
ENTRYPOINT ["java", "-XX:+UseG1GC", "-Dfile.encoding=UTF-8", "-jar", "app.jar"]
EOF

  echo "[3/3] k8s 매니페스트 생성: $MANIFEST"
  cat > "$MANIFEST" <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${NAME}
  namespace: myworld
  labels:
    app: ${NAME}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: ${NAME}
  template:
    metadata:
      labels:
        app: ${NAME}
    spec:
      terminationGracePeriodSeconds: 45
      containers:
        - name: ${NAME}
          image: REGISTRY/${NAME}:latest
          imagePullPolicy: Never
          ports:
            - containerPort: ${PORT}
          # 옛 pod가 SIGTERM을 받기 전에 10초 더 답하게 한다. 그사이 Service가 옛 pod로 보내기를 멈춘다
          lifecycle:
            preStop:
              sleep:
                seconds: 10
          env:
            # SIGTERM을 받으면 새 요청은 받지 않고, 처리하던 요청을 10초까지 마친 뒤 끝낸다(Spring Boot 3.2의 기본값은 바로 끄기).
            - name: SERVER_SHUTDOWN
              value: "graceful"
            - name: SPRING_LIFECYCLE_TIMEOUT_PER_SHUTDOWN_PHASE
              value: "10s"
          resources:
            requests:
              memory: "512Mi"
              cpu: "250m"
            limits:
              memory: "1024Mi"
              cpu: "500m"
          livenessProbe:
            httpGet:
              path: /health
              port: ${PORT}
            initialDelaySeconds: 60
            periodSeconds: 15
          readinessProbe:
            httpGet:
              path: /health
              port: ${PORT}
            initialDelaySeconds: 50
            periodSeconds: 10

---

apiVersion: v1
kind: Service
metadata:
  name: ${NAME}-service
  namespace: myworld
spec:
  selector:
    app: ${NAME}
  ports:
    - protocol: TCP
      port: ${PORT}
      targetPort: ${PORT}
  type: ClusterIP
EOF

  # 백엔드에 서브도메인 옵션이 있으면 DNS + Ingress 등록
  if [ -n "$4" ]; then
    SUBDOMAIN=$4
    echo "  [4/4] Cloudflare DNS + Ingress 등록 (${SUBDOMAIN}.zemnnni.com)..."
    cf_add_dns "$SUBDOMAIN"
    cat >> "$ROOT_DIR/k8s/10-ingress-prod.yaml" <<INGRESSEOF

    - host: ${SUBDOMAIN}.zemnnni.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: ${NAME}-service
                port:
                  number: ${PORT}
INGRESSEOF
  fi

  echo ""
  echo "완료! 다음 단계:"
  echo "  1. $SVC_DIR/src 에 소스코드 작성"
  echo "  2. settings.gradle 에 include '${NAME}' 추가"
  echo "  3. git push → 자동 배포"

elif [ "$TYPE" = "frontend" ]; then
  SUBDOMAIN=$PARAM
  SVC_DIR="$ROOT_DIR/apps/$NAME"
  MANIFEST="$ROOT_DIR/k8s/${NEXT_NUM}-${NAME}.yaml"

  echo "[1/3] 프론트엔드 디렉토리 생성: $SVC_DIR"
  mkdir -p "$SVC_DIR/src"

  echo "[2/3] Dockerfile 생성..."
  cat > "$SVC_DIR/Dockerfile" <<EOF
FROM node:20-alpine AS builder
WORKDIR /workspace
COPY package.json package-lock.json ./
COPY apps/${NAME}/package.json ./apps/${NAME}/
RUN npm ci
COPY . .
RUN cd apps/${NAME} && npx vite build

FROM nginx:1.25-alpine
RUN printf 'server {\n  listen 80;\n  location / {\n    root /usr/share/nginx/html;\n    try_files \$uri \$uri/ /index.html;\n  }\n}\n' > /etc/nginx/conf.d/default.conf
COPY --from=builder /workspace/apps/${NAME}/dist /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
EOF

  echo "[3/3] k8s 매니페스트 생성: $MANIFEST"
  cat > "$MANIFEST" <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${NAME}
  namespace: myworld
  labels:
    app: ${NAME}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: ${NAME}
  template:
    metadata:
      labels:
        app: ${NAME}
    spec:
      containers:
        - name: ${NAME}
          image: REGISTRY/${NAME}:latest
          imagePullPolicy: Never
          ports:
            - containerPort: 80
          # 종료 신호 뒤에도 nginx가 10초 더 답하게 한다. Service와 ingress가 옛 pod로 보내기를 멈추기 전에
          # 연결이 닫혀 배포 중 요청이 실패한 것으로 짐작한다(확인한 까닭은 아니다).
          lifecycle:
            preStop:
              exec:
                command: ["sleep", "10"]
          resources:
            requests:
              memory: "64Mi"
              cpu: "50m"
            limits:
              memory: "128Mi"
              cpu: "100m"
          livenessProbe:
            httpGet:
              path: /index.html
              port: 80
            initialDelaySeconds: 10
            periodSeconds: 20
          readinessProbe:
            httpGet:
              path: /index.html
              port: 80
            initialDelaySeconds: 5
            periodSeconds: 10

---

apiVersion: v1
kind: Service
metadata:
  name: ${NAME}-service
  namespace: myworld
spec:
  selector:
    app: ${NAME}
  ports:
    - protocol: TCP
      port: 80
      targetPort: 80
  type: ClusterIP
EOF

  INGRESS="$ROOT_DIR/k8s/10-ingress-prod.yaml"

  echo "  [3/4] Ingress TLS + 라우팅 추가 (${SUBDOMAIN}.zemnnni.com)..."
  # TLS 블록 추가 (마지막 secretName 라인 뒤에 삽입)
  sed -i "/secretName: tls-.*-zemnnni/!b; \$!{n;b}; a\\    - hosts:\\n        - ${SUBDOMAIN}.zemnnni.com\\n      secretName: tls-${SUBDOMAIN}-zemnnni" "$INGRESS" 2>/dev/null || true

  # rules 블록에 추가
  cat >> "$INGRESS" <<INGRESSEOF

    - host: ${SUBDOMAIN}.zemnnni.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: ${NAME}-service
                port:
                  number: 80
INGRESSEOF

  echo "  [4/4] Cloudflare DNS 자동 등록..."
  cf_add_dns "$SUBDOMAIN"

  echo ""
  echo "완료! 다음 단계:"
  echo "  1. $SVC_DIR/src 에 React 소스코드 작성"
  echo "  2. $SVC_DIR/package.json 생성"
  echo "  3. git push → 자동 배포 + SSL 인증서 자동 발급"
  echo ""
  echo "  접속 URL: https://${SUBDOMAIN}.zemnnni.com"
fi
