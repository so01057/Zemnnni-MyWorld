<!-- source: .claude/skills/myworld-deploy/SKILL.md sha256:5713cdcc935b -->
---
name: myworld-deploy
description: myworld를 k3s 클러스터에 배포하고 운영 상태를 확인한다. 배포, 롤아웃, 이미지 반영, 파드 로그, 인증서, 도메인 변경을 다룰 때 쓴다.
disable-model-invocation: true
---

# myworld deploy

운영 배포는 되돌리기 어렵다. 빌드와 이미지 확인까지는 진행하고, `kubectl rollout restart`나 `kubectl apply` 직전에 멈춰 사용자에게 확인받는다 (zemnnni-mode 자율성 규칙).

## 구조

- 클러스터: SSH 별칭 `myworld-srv`로 접속하는 우분투 서버의 k3s, 네임스페이스 `myworld`. Ingress는 Traefik, 인증서는 Let's Encrypt 자동 갱신이다. 시크릿은 디스크에 암호화되어 저장된다.
- 외부 요청 경로: 공인 IP의 80/443 → 공유기 포트포워딩 → `myworld-srv` → Traefik → 서비스. 서버의 크론(`~/myworld/myworld-ddns.sh`)이 공인 IP가 바뀌면 Cloudflare A 레코드를 고친다.
- 빌드는 PC에서, 실행은 서버에서 한다. 서버에는 Docker가 없다. 서버에서 비밀번호 없는 `sudo`는 `/usr/local/bin/k3s`만 허용되므로, 아래 명령은 모두 `ssh myworld-srv 'sudo k3s kubectl ...'` 형태로 쓴다.
- 매니페스트: `k8s/NN-*.yaml`. `k8s/deploy.sh`가 안전한 순서로 적용한다.
- 모든 앱 Deployment가 `imagePullPolicy: Never`다. 외부 레지스트리에서 받지 않고 `k3s ctr images import`로 넣은 이미지만 쓴다. 서드파티 이미지는 `imagePullPolicy: IfNotPresent`로 고정한다. `redis`는 태그로, MinIO(`cgr.dev/chainguard/minio`, 공식 MinIO 서버 이미지를 더는 받을 수 없어서)는 digest로 고정한다. MinIO는 처음 적용하기 전에 서버에서 digest로 직접 받고(`ssh myworld-srv "sudo k3s crictl pull <image@digest>"`), `sudo k3s crictl images --digests`에 매니페스트와 같은 digest가 보이는지 확인한다. digest 참조를 `docker save`해 `ctr import`하지 않는다. tar에 RepoTags가 없고 매니페스트 digest도 달라져 매니페스트의 참조로 이미지를 찾지 못한다. 미리 받지 않아도 `IfNotPresent`라 apply 때 kubelet이 받는다.

## 배포 절차

1. 대상 서비스를 정한다. 바뀐 모듈만 배포한다.
2. **실제 이미지 이름을 먼저 확인한다.** 서비스마다 레지스트리 접두사가 다르다. 다르게 빌드하면 새 이미지가 반영되지 않은 채로 롤아웃이 "성공"한다.

   ```bash
   ssh myworld-srv "sudo k3s kubectl -n myworld get deployment <이름> -o jsonpath='{.spec.template.spec.containers[0].image}'"
   ```

3. `npm run verify`를 통과시킨다.
4. 확인한 이름 그대로 빌드하고 서버 k3s에 넣는다. PC에서 Docker Desktop이 떠 있어야 한다.

   ```bash
   ./k8s/deploy.sh --remote myworld-srv --only <레지스트리를 뺀 이미지 이름>
   ```

   전체를 한 번에 할 때는 `./k8s/deploy.sh --remote myworld-srv --apply`다. JVM 서비스를 하나씩, 앞 서비스가 준비될 때까지 기다리며 띄운다. `k8s/01-secrets.local.yaml`이 없으면 시크릿은 건드리지 않는다.
5. **여기서 멈추고 사용자에게 확인받는다.** 무엇을 어떤 이미지로 재시작하는지 적는다.
6. 롤아웃하고 끝날 때까지 기다린다.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout restart deployment/<이름>'
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout status deployment/<이름> --timeout=420s'
   ```

   Flyway를 쓰는 서비스는 시작할 때 DB를 마이그레이션한다. 예전 DB로 처음 띄우기 전에는 V1 기준선과 실제 스키마를 비교한다. 기준선(baseline)은 V1을 확인하지 않고 적용된 것으로 기록한다.

7. 증명한다. 새 파드가 확인한 이미지로 떠 있는지, 헬스체크 엔드포인트가 응답하는지, 바뀐 기능이 운영 도메인에서 동작하는지 출력을 붙인다.

배포는 몇 번을 다시 돌려도 같은 결과가 나와야 한다 (pstack **principle-make-operations-idempotent**).

## 운영 명령

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld get pods'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs deployment/<이름> --tail=200'
ssh myworld-srv 'sudo k3s kubectl -n myworld get certificate'
ssh myworld-srv 'sudo k3s kubectl -n myworld describe certificate <인증서 이름>'
```

소유자는 PC의 Headlamp로도 클러스터를 볼 수 있다. `powershell -ExecutionPolicy Bypass -File "$HOME\myworld-gui.ps1"`이 SSH 터널을 열고, `myworld` 네임스페이스로 제한된 서비스 계정을 쓴다.

## 도메인

| 서브도메인 | 서비스 |
|---|---|
| `api.zemnnni.com` | API 게이트웨이 |
| `admin.zemnnni.com` | 인증 어드민 UI |
| `portfolio.zemnnni.com` | 포트폴리오 UI |
| `invest.zemnnni.com` | 투자 UI |
| `plan.zemnnni.com` | 일정 UI |
| `blog.zemnnni.com` | 블로그 UI |
| `zemnnni.com` | 홈 |

`api.zemnnni.com/myworld-files/icons/`는 게이트웨이가 아니라 MinIO로 간다(`k8s/27-minio-public-ingress.yaml`). 브라우저가 앱 아이콘을 여기서 받는다.

정확한 목록은 `k8s/10-ingress-prod.yaml`과 `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES`가 원본이다.

## 도메인을 바꿀 때

네 곳을 함께 바꾼다. 하나라도 빠지면 CORS나 로그인 리다이렉트가 깨진다.

1. `k8s/02-configmaps.yaml`: 게이트웨이와 auth의 `CORS_ALLOWED_ORIGINS`.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts`와 `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

앱 소스는 고치지 않는다. URL은 모두 `import.meta.env.*`로 들어온다. 로컬 기본값은 각 앱의 `.env`에 있다.

## 오브젝트 저장소 (MinIO)

`k8s/26-minio.yaml`이 MinIO 하나를 띄운다(StatefulSet `myworld-minio`, Service `myworld-minio:9000`, `local-path` PVC `myworld-minio-data`). plan 날짜 사진(`plan/day-photos/...`)과 auth 앱 아이콘(`icons/...`)이 버킷 `myworld-files`를 함께 쓴다. 두 서비스는 `myworld-storage-secret`으로 path-style 요청을 보낸다. 공개되는 것은 아이콘뿐이다. plan은 멤버십을 확인한 뒤 사진을 직접 내려준다.

- `myworld-minio-secret`에 루트 사용자(`MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`)가 있다. 서버에서 만들고 저장소에는 넣지 않는다. MinIO 파드만 읽는다.
- 앱은 루트 키를 쓰지 않는다. 정책이 `myworld-files`에만 닿는 접근 키를 쓴다. 버킷 정책은 익명 사용자에게 `icons/*`의 `GetObject`만 허용한다. 끝에 `/`를 붙여 `mc anonymous set download local/myworld-files/icons/`로 건다. `/`가 없으면 리소스가 `myworld-files/icons*`가 되어 `icons-private/...` 같은 키도 공개된다.
- `mc`는 파드 안에서 돌린다: `ssh myworld-srv 'sudo k3s kubectl -n myworld exec statefulset/myworld-minio -- mc ...'`. 먼저 같은 `sh -c` 안에서 시크릿의 루트 사용자로 alias를 잡아, 값이 대화에 나오지 않게 한다.
- 백업은 서버 디스크 밖에 둔다. `ssh -L 9000:localhost:9000 myworld-srv 'sudo k3s kubectl -n myworld port-forward svc/myworld-minio 9000:9000'`을 열고 PC에서 `mc mirror`로 로컬 폴더에 받는다. PVC는 다른 데이터와 같은 디스크에 있어서 그 자체로는 백업이 아니다. PVC를 지우면 데이터도 지워진다(`local-path` 회수 정책이 `Delete`).

## 비밀 값

- 운영 시크릿은 서버 클러스터에만 두고, 백업은 소유자의 비밀번호 관리자에 둔다. 서버의 `~/myworld/myworld-secrets.sh`로 관리한다 (`status`는 값을 출력하지 않고 채워졌는지만 보여 주고, `set`은 외부 키를 입력받고, `rotate`는 내부 키를 새로 만든다). 값은 대화에 출력하지 않는다.
- `k8s/01-secrets.example.yaml`은 모든 키를 나열한 빈 값 템플릿이다. `deploy.sh --apply`는 git이 무시하는 `k8s/01-secrets.local.yaml`이 있을 때만 적용하고, 없으면 클러스터의 시크릿을 건드리지 않는다.
- 비밀, 비밀번호, 키, 원격 호스트는 코드나 기본값(`${VAR:기본값}`, `|| '기본값'`)에 넣지 않는다. 기본값은 로컬 스택을 가리키거나 비워 둔다.
- 메일 비밀(`myworld-mail-secret`)은 [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md)를 따른다.
- Self-hosted runner 설치는 `./scripts/setup-runner.sh <GitHub PAT>`다. PAT는 명령줄 기록에 남지 않게 다룬다.
