<!-- source: .claude/skills/myworld-deploy/SKILL.md sha256:5763607cef2f -->
---
name: myworld-deploy
description: myworld를 k3s 클러스터에 배포하고 운영 상태를 확인한다. 배포, 롤아웃, 이미지 반영, 파드 로그, 인증서, 도메인 변경을 다룰 때 쓴다.
disable-model-invocation: true
---

# myworld deploy

운영 배포는 되돌리기 어렵다. 빌드와 이미지 확인까지는 진행하고, `kubectl rollout restart`나 `kubectl apply` 직전에 멈춰 사용자에게 확인받는다 (zemnnni-mode 자율성 규칙).

## 구조

- 클러스터: 사용자의 WSL2 위 k3s, 네임스페이스 `myworld`. Ingress는 Traefik, 인증서는 Let's Encrypt 자동 갱신이다.
- 외부 요청 경로: 공인 IP의 80/443 → 공유기 포트포워딩 → Windows `netsh portproxy` → WSL2 → Traefik → 서비스.
- 매니페스트: `k8s/NN-*.yaml`. 번호 순으로 적용한다.
- 모든 앱 Deployment가 `imagePullPolicy: Never`다. 외부 레지스트리에서 받지 않고 `k3s ctr images import`로 넣은 이미지만 쓴다.
- 이 저장소에는 `.github/workflows/`가 없다. push 자동 배포가 지금 동작하는지는 이 저장소만으로 확인할 수 없다. 배포는 아래 수동 절차를 기준으로 한다.

## 배포 절차

1. 대상 서비스를 정한다. 바뀐 모듈만 배포한다.
2. **실제 이미지 이름을 먼저 확인한다.** 서비스마다 레지스트리 접두사가 다르다. 다르게 빌드하면 새 이미지가 반영되지 않은 채로 롤아웃이 "성공"한다.

   ```bash
   kubectl get deployment <이름> -n myworld -o jsonpath='{.spec.template.spec.containers[0].image}'
   ```

3. `npm run verify`를 통과시킨다.
4. 확인한 이름 그대로 빌드하고 k3s에 넣는다.

   ```bash
   docker build -t <확인한 이미지 이름> -f <모듈>/Dockerfile .
   docker save <확인한 이미지 이름> | sudo k3s ctr images import -
   ```

   전체를 한 번에 할 때는 `./k8s/deploy.sh --local --apply`다. 이 스크립트는 루트 `.env`에서 비밀 값을 읽는다.
5. **여기서 멈추고 사용자에게 확인받는다.** 무엇을 어떤 이미지로 재시작하는지 적는다.
6. 롤아웃하고 끝날 때까지 기다린다.

   ```bash
   kubectl rollout restart deployment/<이름> -n myworld
   kubectl rollout status deployment/<이름> -n myworld --timeout=120s
   ```

7. 증명한다. 새 파드가 확인한 이미지로 떠 있는지, 헬스체크 엔드포인트가 응답하는지, 바뀐 기능이 운영 도메인에서 동작하는지 출력을 붙인다.

배포는 몇 번을 다시 돌려도 같은 결과가 나와야 한다 (pstack **principle-make-operations-idempotent**).

## 운영 명령

```bash
kubectl get pods -n myworld
kubectl logs -n myworld deployment/<이름> -f
kubectl get certificate -n myworld
kubectl describe certificate <인증서 이름> -n myworld
sudo systemctl restart k3s
```

## 도메인

| 서브도메인 | 서비스 |
|---|---|
| `api.zemnnni.com` | API 게이트웨이 |
| `admin.zemnnni.com` | 인증 어드민 UI |
| `portfolio.zemnnni.com` | 포트폴리오 UI |
| `invest.zemnnni.com` | 투자 UI |
| `storage.zemnnni.com` | 앱 아이콘 오브젝트 스토리지(MinIO). 클러스터 밖 별도 머신. `myworld-storage-secret`의 `STORAGE_ENDPOINT`, `STORAGE_PUBLIC_BASE_URL`이 비어 있으면 아이콘 API만 꺼진다 |

정확한 목록은 `k8s/10-ingress-prod.yaml`과 `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES`가 원본이다.

## 도메인을 바꿀 때

네 곳을 함께 바꾼다. 하나라도 빠지면 CORS나 로그인 리다이렉트가 깨진다.

1. `k8s/02-configmaps.yaml`: 게이트웨이와 auth의 `CORS_ALLOWED_ORIGINS`.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts`와 `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

앱 소스는 고치지 않는다. URL은 모두 `import.meta.env.*`로 들어온다. 로컬 기본값은 각 앱의 `.env`에 있다.

## 비밀 값

- `k8s/01-secrets.example.yaml`은 빈 값 템플릿이다. 실제 값은 git이 무시하는 `k8s/01-secrets.local.yaml`에 두거나 클러스터에 직접 넣고, 커밋하지 않는다. `deploy.sh --apply`는 local 파일이 있을 때만 적용하고, 없으면 클러스터의 시크릿을 건드리지 않는다.
- 비밀, 비밀번호, 키, 원격 호스트는 코드나 기본값(`${VAR:기본값}`, `|| '기본값'`)에 넣지 않는다. 기본값은 로컬 스택을 가리키거나 비워 둔다.
- 메일 비밀(`myworld-mail-secret`)은 [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md)를 따른다.
- Self-hosted runner 설치는 `./scripts/setup-runner.sh <GitHub PAT>`다. PAT는 명령줄 기록에 남지 않게 다룬다.
