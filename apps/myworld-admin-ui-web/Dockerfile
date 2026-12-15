# ==========================================================================
# [myworld-admin-ui-web] SaaS/Kubernetes 대응 React UI 웹 Nginx Dockerfile 명세
# ==========================================================================

# 1. Vite 정적 번들 빌더 스테이지 선언
FROM node:20-alpine AS builder
WORKDIR /workspace

# 모노레포 의존성 캐싱 패키징 복사
COPY package.json package-lock.json .npmrc ./
COPY apps/myworld-admin-ui-web/package.json ./apps/myworld-admin-ui-web/
COPY apps/myworld-ui-common/package.json ./apps/myworld-ui-common/

# 의존성 일괄 셋업 (npm workspaces)
RUN npm ci

# 앱과 공용 UI 소스만 복사한다. 저장소 전체를 복사하면 PC 의 node_modules 가 컨테이너 것을 덮어쓴다.
COPY apps/myworld-admin-ui-web/ ./apps/myworld-admin-ui-web/
COPY apps/myworld-ui-common/ ./apps/myworld-ui-common/
# lockfile로 설치한 Vite를 그대로 쓴다. npx는 설치본을 못 찾으면 최신판을 내려받아 빌드가 매번 달라질 수 있다.
# build 스크립트(npm run build)는 앱에 따라 eslint를 먼저 돌리므로 쓰지 않는다.
# 로컬 검증용 이미지는 --build-arg VITE_MODE=development 로 굽는다. .env.production(운영 주소) 대신 .env·.env.development(로컬 게이트웨이)를 읽는다.
ARG VITE_MODE=production
RUN cd apps/myworld-admin-ui-web && ../../node_modules/.bin/vite build --mode "$VITE_MODE"

# 2. 프로덕션 Nginx 정적 SPA 웹서버 호스팅 스테이지 선언
FROM nginx:1.25-alpine

# React Router 새로고침 시 404 에러를 완전 차단하는 SPA 전용 Nginx Config 파일 인젝션
RUN echo $' \n\
server { \n\
    listen 80; \n\
    server_name localhost; \n\
 \n\
    location / { \n\
        root /usr/share/nginx/html; \n\
        index index.html index.htm; \n\
        try_files $uri $uri/ /index.html; \n\
    } \n\
 \n\
    location = /index.html { \n\
        root /usr/share/nginx/html; \n\
        add_header Cache-Control "no-cache, no-store, must-revalidate"; \n\
    } \n\
 \n\
    error_page 500 502 503 504 /50x.html; \n\
    location = /50x.html { \n\
        root /usr/share/nginx/html; \n\
    } \n\
} \n\
' > /etc/nginx/conf.d/default.conf

# 빌더 스테이지에서 구워진 정적 번들(dist) 복사
COPY --from=builder /workspace/apps/myworld-admin-ui-web/dist /usr/share/nginx/html

# 웹서버 기본 포트 80 오픈
EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
