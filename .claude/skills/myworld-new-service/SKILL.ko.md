<!-- source: .claude/skills/myworld-new-service/SKILL.md sha256:aedc282575bc -->
---
name: myworld-new-service
description: myworld에 새 백엔드 마이크로서비스나 새 프론트엔드 앱을 추가한다. 모듈 등록, 보안, 테이블 접두사, Dockerfile, PWA, 헤더 메뉴, k8s 매니페스트, DNS까지 빠뜨리지 않게 한다.
disable-model-invocation: true
---

# myworld new service

빠뜨리기 쉬운 곳이 여러 파일에 흩어져 있다. 단계마다 빈칸 없이 확인한다. 끝나면 `npm run verify`와 로컬 기동(`myworld-local-run`)으로 증명한다.

## 공통 시작

```bash
./scripts/new-service.sh backend  <서비스명> <포트>       # 예: myworld-chat 8085
./scripts/new-service.sh frontend <앱 이름> <서브도메인>  # 예: myworld-chat-ui chat
```

스크립트가 `Dockerfile`과 `k8s/NN-<이름>.yaml`(Deployment와 Service)을 만든다. 프론트엔드는 `k8s/10-ingress-prod.yaml` 라우팅도 추가하고, `~/.gh_token`에 Cloudflare 토큰이 있으면 DNS A 레코드까지 등록한다. 토큰이 없으면 DNS는 사람이 Cloudflare에서 추가한다.

포트는 이미 쓰는 번호를 피한다. 지금은 gateway 8080, auth 8081, portfolio 8082, invest 8083, plan 8084다.

## 백엔드 서비스

1. `settings.gradle`에 `include '<서비스명>'`을 추가하고 `<서비스명>/build.gradle`을 쓴다. 기존 서비스(`myworld-plan`)를 본보기로 한다.
2. 테이블 접두사를 정해 루트 `CLAUDE.md`의 접두사 표에 먼저 추가한다 (zstack **principle-data-identity**).
3. 보안을 건다 (zstack **principle-gateway-trust**, `zstack:spring-conventions`).
   - `spring-boot-starter-security`와 `myworld-common` 의존성을 넣으면 `HeaderAuthenticationFilter`가 자동 등록된다.
   - 인증이 필요한 컨트롤러 클래스에 `@PreAuthorize("isAuthenticated()")`를 단다.
   - 서비스 정회원 개념이 필요하면 멤버십 테이블과 확인 빈을 설계한다.
4. 게이트웨이 라우팅을 추가한다. 공개 API는 게이트웨이 화이트리스트에도 넣는다.
5. 개인화 설정이 필요하면 [`docs/explanation/gateway-auth-integration-design.md`](../../../docs/explanation/gateway-auth-integration-design.md) §5를 따른다.
6. 설정이 필요하면 `k8s/02-configmaps.yaml`에 ConfigMap을, 비밀이 필요하면 `k8s/01-secrets.example.yaml`에 빈 템플릿을 추가한다.
7. DB 접속 정보는 `application.yml`에서 환경 변수로 받는다. 비밀번호 기본값을 파일에 쓰지 않는다.

## 프론트엔드 앱

아래 넷 중 셋은 lint가 검사한다 (`web-workspace-registered`, `docker-no-npx-vite`, `web-pwa-files`).

1. 루트 `package.json`의 `workspaces`에 `apps/<앱 이름>`을 추가한다. 자주 쓰면 `<이름>:dev`, `<이름>:build` 스크립트도 추가한다.
2. Dockerfile은 앱 자체 lockfile로 독립 설치하고 `npm run build`로 빌드한다(`zstack:react-conventions` 참고). `npx vite build`를 쓰면 빌드 때 최신 vite를 받아 깨진다.

   ```dockerfile
   FROM node:20-alpine AS builder
   WORKDIR /app
   COPY apps/<앱 이름>/package.json apps/<앱 이름>/package-lock.json ./
   RUN npm ci
   COPY apps/<앱 이름>/ ./
   RUN npm run build
   ```

3. PWA 파일을 `apps/myworld-plan-ui-web`에서 복사해 이름, 색, 글자만 바꾼다.
   - `public/manifest.json`: `name`, `short_name`, `theme_color`(앱의 `--color-primary`), `background_color`, 아이콘 경로.
   - `public/sw.js`: `CACHE` 상수만 `'<앱>-v1'`로 바꾼다.
   - `public/icon-192.svg`, `public/icon-512.svg`: 브랜드 2색 그라디언트와 `AppHeader`의 `logo`와 같은 한 글자.
   - `index.html`: `manifest` 링크, `theme-color`, `apple-mobile-web-app-*` 세 개, `apple-touch-icon`.
   - `src/main.jsx`: 렌더 뒤 `if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js');`
4. 헤더 서비스 메뉴에 보이게 `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES` 배열에 항목을 추가한다.
5. 공통 컴포넌트는 [`apps/myworld-ui-common/README.md`](../../../apps/myworld-ui-common/README.md)에서 찾아 쓴다.
6. 운영 URL은 `.env.production`의 `VITE_*` 변수로 넣는다. 소스에 도메인을 쓰지 않는다.

## 배포 연결

`k8s/deploy.sh`의 `IMAGES` 배열에 새 이미지를 추가한다. 배포 자체는 `myworld-deploy` 스킬을 따른다.

**Reply:** 추가한 파일 목록, 정한 포트와 접두사, verify 출력, 로컬에서 띄워 확인한 결과.
