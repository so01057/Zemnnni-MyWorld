# syntax=docker/dockerfile:1
# ==========================================================================
# [myworld-yuunnmy-ui-web] SaaS/Kubernetes 대응 React UI 웹 Nginx Dockerfile
# ==========================================================================

FROM node:20-alpine AS builder
WORKDIR /workspace

COPY package.json package-lock.json .npmrc ./
COPY apps/myworld-yuunnmy-ui-web/package.json ./apps/myworld-yuunnmy-ui-web/
COPY apps/myworld-ui-common/package.json ./apps/myworld-ui-common/

RUN npm ci

COPY apps/myworld-yuunnmy-ui-web/ ./apps/myworld-yuunnmy-ui-web/
COPY apps/myworld-ui-common/ ./apps/myworld-ui-common/

# lockfile로 설치한 Vite를 그대로 쓴다. npx는 설치본을 못 찾으면 최신판을 내려받아 빌드가 매번 달라질 수 있다.
# build 스크립트(npm run build)는 앱에 따라 eslint를 먼저 돌리므로 쓰지 않는다.
# 로컬 검증용 이미지는 --build-arg VITE_MODE=development 로 굽는다. .env.production(운영 주소) 대신 .env·.env.development(로컬 게이트웨이)를 읽는다.
ARG VITE_MODE=production
RUN cd apps/myworld-yuunnmy-ui-web && ../../node_modules/.bin/vite build --mode "$VITE_MODE"

FROM nginx:1.25-alpine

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
    location = /index.html { \
        root /usr/share/nginx/html; \
        add_header Cache-Control "no-cache, no-store, must-revalidate"; \
    } \
 \
    error_page 500 502 503 504 /50x.html; \n\
    location = /50x.html { \n\
        root /usr/share/nginx/html; \n\
    } \n\
} \n\
' > /etc/nginx/conf.d/default.conf

COPY --from=builder /workspace/apps/myworld-yuunnmy-ui-web/dist /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
