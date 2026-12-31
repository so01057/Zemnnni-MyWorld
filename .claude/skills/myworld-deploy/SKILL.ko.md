<!-- source: .claude/skills/myworld-deploy/SKILL.md sha256:61f8aac52f6f -->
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

   `--apply`는 `--only`와 상관없이 적용 목록의 매니페스트를 모두 적용한다(`--only`는 이미지 범위만 줄인다). `--only`에 스크립트의 `IMAGES` 목록에 없는 이름이 있으면 아무것도 하지 않고 아는 이름을 보여 준 뒤 1로 끝난다. 알림 백엔드(`k8s/30-notify-backend.yaml`)는 게이트웨이보다 먼저 적용하고, `myworld-notify-db-secret`이 없으면 한 줄 알리고 건너뛴다. 그 확인 자체가 실패하면(ssh 끊김, kubectl의 다른 오류) 건너뛰지 않고 거기서 멈춘다. 알림 백엔드를 적용했는데 준비되지 못하면 경고를 찍고 다른 서비스를 이어서 적용한 뒤 맨 끝에 종료 코드 1로 끝난다(게이트웨이는 알림 백엔드 없이도 뜬다). `k8s/33-notify-ingress.yaml`(`notify.zemnnni.com` Ingress)이 목록에 있으므로 `--apply`는 그 이름이 풀리는 클러스터에만 맞다.

   `k8s/32-yuunnmy-redis.yaml`(yuunnmy를 Redis에 붙이고 알림을 켠다. 탈퇴 정리가 함께 시작되고 되돌릴 수 없다)은 `--enable-yuunnmy-notify`를 주지 않으면 한 줄 알리고 건너뛴다. 건너뛸 때 클러스터의 ConfigMap은 그대로 둔다. 인자를 주면 알림 백엔드가 준비된 뒤 맨 끝에 적용하고 곧바로 yuunnmy를 다시 띄운다. ConfigMap이 같아도 인자를 줄 때마다 다시 띄운다: 만들던 초안이 끊기고, 알림이 켜져 있으면 끊긴 초안마다 실패 알림이 나간다. 그래서 이미 켜진 클러스터에서는 평소 배포에 이 인자를 주지 않는다. 인자는 `docs/reference/services/notify.md`("운영 배포" → "순서"의 "yuunnmy를 Redis에 붙이고 알림 켜기")의 확인을 마친 뒤에만 준다. ConfigMap이 들어간 뒤 다시 띄우기가 실패하면 스크립트가 그 사실과 켜는 방법, 끄는 방법을 찍는다: yuunnmy 컨테이너가 다시 뜨는 순간 켜진다.

   `k8s/35-stt.yaml`(plan만 부르는 받아쓰기 서비스 `myworld-stt`)은 다른 서비스 뒤에 적용하고 준비되기를 기다린다. 이미지에 모델이 들어 있고 레지스트리에서 받지 않으므로(`imagePullPolicy: Never`), 이미지를 넣지 않은 클러스터에서는 파드가 뜨지 못한다. 그때 스크립트는 경고를 찍고 이어 간 뒤 맨 끝에 종료 코드 1로 끝난다. 먼저 `--only myworld-stt`로 이미지를 넣는다. 다른 모델로 빌드하려면 `--build-arg MODEL_NAME=<이름> --build-arg MODEL_SHA256=<sha256>`을 더한다(값은 `myworld-stt/MODELS.md`). `--build-arg`는 `--only`로 이미지 하나만 고를 때만 받는다. 무엇을 고정했는지, 요청 규격, 처음 올리는 순서는 [`docs/reference/services/stt.md`](../../../docs/reference/services/stt.md)에 있다.
5. **여기서 멈추고 사용자에게 확인받는다.** 무엇을 어떤 이미지로 재시작하는지 적는다.
6. 롤아웃하고 끝날 때까지 기다린다.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout restart deployment/<이름>'
   ssh myworld-srv 'sudo k3s kubectl -n myworld rollout status deployment/<이름> --timeout=420s'
   ```

   화면을 배포할 때는 요청마다 시각과 응답 코드를 적고, 옛 pod가 내려가기 시작한 시각과 없어진 시각을 함께 적는다. 화면 매니페스트의 `preStop` 대기(다시 띄우기가 아니라 `--apply`로 들어간다)는 요청이 실패한 까닭으로 짐작한 것을 겨냥했고, 확인한 까닭은 아니다.

   서버 매니페스트는 `lifecycle.preStop.sleep`으로 10초 기다리고(Go 이미지 대부분에는 셸도 `sleep` 명령도 없다. Kubernetes 1.30 이상이 필요하다) `terminationGracePeriodSeconds`를 둔다. 둘 다 다시 띄우기가 아니라 apply로만 클러스터에 들어가고, apply 뒤 첫 롤아웃에서 내려가는 옛 pod에는 아직 없으므로 그다음 롤아웃부터 잰다.

   yuunnmy는 옛 pod가 만들던 초안을 끝낼 시간을 주려고 `terminationGracePeriodSeconds`가 1800이다. 옛 pod가 길게는 30분 `Terminating`으로 남는 것이 정상이며 강제로 지우지 않는다. 초안을 끝까지 쓰는 코드(T-131)가 나가기 전에는 초안이 바로 취소되어 1분 안팎이면 끝난다. 그때 1분 넘게 남으면 로그를 본다.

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

알림 Windows 앱은 클러스터에 올리지 않고 태그로 GitHub 릴리스에 낸다. [`docs/reference/services/notify.md`](../../../docs/reference/services/notify.md)의 "데스크톱 앱 릴리스"를 본다.

## 도메인

| 서브도메인 | 서비스 |
|---|---|
| `api.zemnnni.com` | API 게이트웨이 |
| `admin.zemnnni.com` | 인증 어드민 UI |
| `portfolio.zemnnni.com` | 포트폴리오 UI |
| `invest.zemnnni.com` | 투자 UI |
| `plan.zemnnni.com` | 일정 UI |
| `blog.zemnnni.com` | 블로그 UI |
| `notify.zemnnni.com` | 알림 UI (`k8s/33-notify-ingress.yaml`) |
| `zemnnni.com` | 홈 |

`api.zemnnni.com/myworld-files/icons/`는 게이트웨이가 아니라 MinIO로 간다(`k8s/27-minio-public-ingress.yaml`). 브라우저가 앱 아이콘을 여기서 받는다.

정확한 목록은 `k8s/10-ingress-prod.yaml`, `k8s/33-notify-ingress.yaml`과 `apps/myworld-ui-common/src/Header.jsx`의 `SERVICES`가 원본이다.

## 도메인을 바꿀 때

네 곳을 함께 바꾼다. 하나라도 빠지면 CORS나 로그인 리다이렉트가 깨진다.

1. `k8s/02-configmaps.yaml`: 게이트웨이와 auth의 `CORS_ALLOWED_ORIGINS`.
2. `k8s/10-ingress-prod.yaml`: TLS `hosts`와 `rules[].host`.
3. `apps/myworld-auth-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_URL`.
4. `apps/myworld-portfolio-ui-web/.env.production`: `VITE_GATEWAY_URL`, `VITE_AUTH_UI_URL`.

앱 소스는 고치지 않는다. URL은 모두 `import.meta.env.*`로 들어온다. 로컬 기본값은 각 앱의 `.env`에 있다.

## 오브젝트 저장소 (MinIO)

`k8s/26-minio.yaml`이 MinIO 하나를 단일 노드·단일 드라이브로 띄운다(StatefulSet `myworld-minio`, Service `myworld-minio:9000`, `local-path` PVC `myworld-minio-data`). 버킷은 2개다(2026-12-23 운영 확인):

| 버킷 | 들어가는 것 | 접근 | 상태 |
|---|---|---|---|
| `yuunnmy-review` | yuunnmy 리뷰 사진(`reviews/...`)과 데스크톱 앱 zip(`desktop/...`) | 비공개. yuunnmy는 전용 앱 키(`myworld-yuunnmy-storage-secret`)를 쓴다 | 데이터가 모두 여기 있다. 버전 보관 켜짐 |
| `myworld-files` | plan 날짜 사진(`plan/day-photos/...`), 기프티콘(`plan/gifticons/...`)과 auth 앱 아이콘(`icons/...`). `myworld-storage-secret`으로 붙는다 | 익명은 `icons/` 아래 `GetObject`만. plan은 멤버십을 확인한 뒤 사진을 직접 내려준다 | 비어 있음: plan과 auth가 가리키지만 아직 올라온 파일이 없다. 버전 보관 꺼짐. 지우지 않고 그대로 둔다 |

서비스는 path-style 요청을 보낸다.

- `myworld-minio-secret`에 루트 사용자(`MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`)가 있다. 서버에서 만들고 저장소에는 넣지 않는다. MinIO 파드만 읽는다.
- 앱은 루트 키를 쓰지 않는다. 저마다 정책이 자기 버킷에만 닿는 접근 키를 쓴다. `myworld-files` 버킷 정책은 익명 사용자에게 `icons/*`의 `GetObject`만 허용한다. 끝에 `/`를 붙여 `mc anonymous set download <alias>/myworld-files/icons/`로 건다. `/`가 없으면 리소스가 `myworld-files/icons*`가 되어 `icons-private/...` 같은 키도 공개된다. `yuunnmy-review`에는 익명 정책이 없다.
- `mc`는 파드 안에서 돌리고(`ssh myworld-srv 'sudo k3s kubectl -n myworld exec statefulset/myworld-minio -- sh -c "..."'`) 별칭을 파드에 남기지 않는다. `HOME`이 `/tmp`라서 그냥 `mc alias set`을 하면 키가 `/tmp/.mc/config.json`에 적히고 파드가 다시 뜰 때까지 남는다. `sh -c` 하나 안에서: `export MC_CONFIG_DIR=/tmp/mc-$$`, 그 폴더를 만들고, `trap 'rm -rf "$MC_CONFIG_DIR"' EXIT`와 `trap 'exit 1' INT TERM HUP PIPE`를 걸어 출력을 읽는 쪽이 먼저 끝나도 지워지게 하고, 파드에 이미 있는 환경 변수의 키 두 개를 `mc alias set <alias> http://localhost:9000`의 표준 입력으로 넘기고(두 줄. 명령줄 인자가 아니다), 명령을 돌린다. `k8s/minio-buckets.sh`가 꼭 이렇게 하고, 전에 강제로 죽은 실행이 남긴 폴더도 지운다. 키는 출력하지 않는다. 실제 사진의 객체 이름도 출력하지 않는다(개수와 크기만).
- 데이터는 서버의 주 디스크에 있다. CronJob이 매일 모든 버킷을 서버의 둘째 디스크로 복사한다(아래 "둘째 디스크 백업"). 서버 밖 백업은 아직 없다. PVC는 다른 데이터와 같은 디스크에 있어서 그 자체로는 백업이 아니다. PVC를 지우면 데이터도 지워진다(`local-path` 회수 정책이 `Delete`): 마지막 백업이 성공했는지 확인하지 않고 PVC나 네임스페이스를 지우지 않는다. 손으로 받으려면 `ssh -L 9000:localhost:9000 myworld-srv 'sudo k3s kubectl -n myworld port-forward svc/myworld-minio 9000:9000'`을 열고 PC에서 `mc mirror`로 로컬 폴더에 받는다.

### `yuunnmy-review`의 버전 보관

버전 보관은 지우거나 덮어쓸 때 사라질 것을 남겨 둔다. 그래서 실수로 지운 사진을 30일쯤은 되살릴 수 있다. 디스크 고장이나 PVC 삭제는 막지 못한다.

- lifecycle 규칙은 지난 버전과, 뒤에 버전이 하나도 안 남은 삭제 표시만 지운다. **현재 버전을 만료시키는 규칙은 없다.** 규칙은 접두마다 하나라서 두 규칙이 같은 객체에 걸리지 않는다:

  | 규칙 ID | 접두 | 지난 버전을 지우는 때 |
  |---|---|---|
  | `reviews-noncurrent` | `reviews/` | 30일 뒤 |
  | `desktop-noncurrent` | `desktop/` | 7일 뒤(zip이 크다) |

  접두와 날 수는 한 곳, `k8s/minio-buckets.sh` 맨 위의 `RULES`에서 정한다. `apply`, `check`, 규칙이 덮는 접두 목록이 모두 그것을 읽는다. 숫자는 거기서 바꾸고 `apply`를 돌린 뒤 이 표와 `docs/reference/services/yuunnmy.md`를 고친다.
- 두 규칙이 한 객체에 함께 걸리면 MinIO는 먼저 때가 되는 쪽을 실행한다. 곧 짧은 기간이 이긴다. 이것은 문서에 적힌 것이 아니라 서버 소스(`internal/bucket/lifecycle`)에서 읽은 것이라, 규칙을 접두별로 나눴다. 규칙이 없는 최상위 접두의 지난 버전은 영영 남는다: `check`가 그런 접두를 찾으면 실패한다. 서비스가 새 접두에 쓰기 전에 `RULES`에 규칙을 더한다.
- 날짜는 그 버전이 최신이 아니게 된 때부터 센다. 규칙은 뒤에서 도는 스캐너가 적용하고 다음 UTC 자정으로 올림하므로, 기간이 끝난 바로 그 시각이 아니라 하루쯤 더 지나서 지워진다.
- 서비스는 버전을 모른다. 최신만 읽고 쓰고 지운다. 지운 사진의 내용(리뷰와 함께 지운 것, 탈퇴 뒤 yuunnmy 정리가 지운 것도)은 지난 버전으로 최대 30일, 스캐너 때문에 하루쯤 더 남았다가 완전히 사라진다.
- 설정은 매니페스트가 아니라 버킷에 있다. `k8s/minio-buckets.sh`가 다시 만들고, 키는 파드의 환경 변수에서 읽는다. 저장소 루트에서 돌린다:

  ```bash
  ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- <명령> [인자]' < k8s/minio-buckets.sh
  ```

  **출력은 통째로 받는다. `head`, `grep -m`처럼 먼저 읽기를 끝내는 것에 잇지 않는다.** 스크립트는 잡을 수 있는 모든 종료(끊긴 파이프 포함)에서 임시 폴더(키가 들어 있다)를 지우지만, 잘린 출력에서는 그 단계가 통과했는지 말하는 줄도 보이지 않는다.

  | 명령 | 하는 일 |
  |---|---|
  | `status` | 두 버킷의 버전 보관, 규칙, 객체 수와 버전 수, 최상위 접두. 아무것도 바꾸지 않는다 |
  | `check` | 버전 보관 설정과 내보낸 규칙을 값으로 읽어 `RULES`와 정확히 같을 때만 통과한다: 버전 보관이 켜져 있고 제외 접두·폴더가 없고, 규칙 수가 같고, 규칙마다 모든 칸이 같고, 그 밖의 것이 없어야 한다. 규칙이 없는 최상위 접두가 있어도 실패한다. 아무것도 바꾸지 않는다 |
  | `apply yuunnmy-review` | 적용 전 상태를 찍고, 버킷이 없으면 만들고, 버전 보관을 켜고, lifecycle 규칙을 모두 `RULES`로 바꾼 뒤 `check`를 돌린다. 몇 번 돌려도 결과가 같다 |
  | `restore-test` | `ops-restore-test/` 아래 지어낸 작은 객체로: 덮어쓰고, 지우고, 지운 객체를 되살리고, 덮어쓰기 전 내용을 되살린 뒤, 그 객체의 모든 버전과 삭제 표시를 지우고 개수를 처음과 견준다 |
  | `clean-test` | `restore-test`가 중간에 끊겨 `ops-restore-test/`에 남은 것을 지운다 |
  | `purge-versions yuunnmy-review reviews/<지운 리뷰 id>/ [수]` | 서비스에서 리뷰를 지운 뒤에만, 주인 확인을 받은 뒤에만: 그 리뷰의 남은 지난 버전과 삭제 표시를 완전히 지운다. 접두에 현재 객체가 하나라도 있으면 거절한다. 적용 절차에는 들어 있지 않다(아래) |
  | `suspend yuunnmy-review`, `remove-lifecycle yuunnmy-review` | 되돌리기(아래) |
  | `forget-alias` | 파드의 `/tmp/.mc`와 남은 `/tmp/mc-buckets-*`를 지우고, 남은 것이 없는지 확인한다. 다른 명령이 도는 동안에는 돌리지 않는다 |

  버킷을 바꾸는 명령은 버킷 이름을 인자로 다시 적어야만 돈다. 없으면 아무것도 바꾸지 않고 exit 2로 끝난다.

운영에는 이 순서로 건다. 재시작도 매니페스트 변경도 필요 없다. **어느 단계가 실패하거나 출력이 그 단계에 적힌 것과 다르면 거기서 멈춘다. 다음 단계로 가지 않는다.**

`apply`는 객체를 지우지도 다시 쓰지도 않는다. 버전 보관을 켜고 지난 버전만 건드리는 규칙을 걸 뿐이고, 그 순간에는 지난 버전이 하나도 없다. 그래서 버킷의 사본을 다른 곳에 두지 않고 돌린다.

1. `status`를 언제나 먼저. `yuunnmy-review`의 객체 수와 버전 수를 적어 둔다(버전 보관이 꺼져 있는 동안은 같다). 최상위에 `reviews/`와 `desktop/`만 있는지 본다. 다른 것이 있으면 멈춘다.
2. **멈추고 사용자에게 확인받는다.** `status` 출력을 보여 준다.
3. `apply yuunnmy-review`. "적용과 확인 통과"로 끝나고 객체 수와 버전 수가 앞뒤로 같아야 한다. 이미 있던 객체는 버전 id `null`을 받는다. 찍혀 나온 규칙 표에서 "Expiration for latest version"의 `DAYS TO EXPIRE`는 `0`이고(이 표는 삭제 표시 때문에만 있다), "Expiration for older versions"는 `30`과 `7`이다. "실패"로 끝나면 멈춘다: `restore-test`를 돌리지 않는다. ✗ 줄을 읽고 `status`를 돌려 보고한다.
4. `check`. "확인 통과"로 끝나야 한다. 아니면 멈춘다.
5. `restore-test`. "되살리기 시험 통과"로 끝나고 개수가 처음과 같아야 한다. 중간에 멈추거나 연결이 끊기면 `clean-test`를 돌리고 `status`를 본다. `check`가 다시 통과할 때까지 다음으로 가지 않는다.
6. 운영 도메인에서 시험 계정으로 서비스를 본다: 리뷰에 사진을 올리고, 열어 보고, 지운다. 셋 다 전과 같다. 지운 시험 사진마다 지난 버전 하나와 삭제 표시 하나가 30일 동안 남으므로, 이제 버전 수가 객체 수보다 그만큼 많다.
7. `forget-alias`. "확인:"으로 끝나야 한다. 파드에서 `/tmp/.mc`와 `/tmp/mc-buckets-*`가 없어졌다는 말이다. 그리고 배포 보고에 적을 `status`를 한 번 더(개수, 버전 보관 켜짐, 규칙 두 개).

나중에 실제 객체를 되살릴 때는 키를 DB(yuunnmy `yu_review_photo.object_key`)에서 찾는다. 버킷 목록을 대화에 찍어서 찾지 않는다. 위처럼 임시 `MC_CONFIG_DIR`을 쓰고 `EXIT INT TERM HUP PIPE`를 trap으로 잡아 그것을 지우는 `sh -c` 하나 안에서: `mc ls --versions <alias>/yuunnmy-review/<key>`가 버전을 보여 준다. 지운 객체는 삭제 표시를 지운다: `mc rm --version-id <DEL 줄의 id> <alias>/yuunnmy-review/<key>`. 덮어쓴 객체는 지난 버전을 최신 위로 복사한다: `mc cp --version-id <id> <alias>/yuunnmy-review/<key> <alias>/yuunnmy-review/<key>`.

### 지운 리뷰의 지난 버전을 일찍 없애기 (`purge-versions`)

배포나 위 적용 절차에 들어 있지 않다. 평소에는 lifecycle 규칙이 30일 뒤에 이 버전들을 스스로 지운다.

- **언제**: 서비스에서 리뷰를 지운 뒤에만(주인이 지웠거나 탈퇴 정리가 지웠거나), 그 리뷰의 지난 버전을 30일 뒤가 아니라 지금 없애야 할 때. 예: 주인이 사용자 요청으로 바로 지우기로 정했을 때.
- **누가**: ops가, **그 실행에 대해 주인 확인을 받은 뒤에만**. 둘째 단계 전에 첫 단계의 출력을 주인에게 보여 준다.
- **되돌릴 수 없다.** 돌린 뒤에는 어떤 방법으로도 그 사진을 되살릴 수 없다.
- **살아 있는 리뷰는 거절한다.** 접두에 현재 객체(삭제 표시가 아닌 최신 버전)가 하나라도 있으면 아무것도 지우지 않고, 까닭과 현재 객체 수를 한 줄로 찍고, 0이 아닌 코드로 끝난다. 두 단계 모두에서 보고, 지우기 바로 앞에서 다시 본다. 지우기 자체는 `mc rm --non-current`를 쓴다. 이것은 지난 버전과 최신이 삭제 표시인 객체만 가져가므로, 그 사이에 올라온 사진은 남는다.

순서:

1. DB에 그 리뷰 행이 없는 것을 먼저 확인한다(`yu_review`, 그리고 그 리뷰의 `yu_review_photo` 행이 없음). 아직 있으면 멈춘다: 서비스에서 리뷰를 먼저 지운다.
2. `purge-versions yuunnmy-review reviews/<리뷰 id>/`는 그 접두 아래 지난 버전과 삭제 표시가 몇 개인지 찍고 아무것도 지우지 않는다.
3. 주인 확인을 받은 뒤, 끝에 그 수를 붙여 같은 명령을 돌린다. 그 수가 여전히 맞고 현재 객체가 여전히 없을 때만 지우고, 접두가 비었는지와 버킷에서 꼭 그만큼의 버전이 줄었는지 확인한다.

**접두는 `/`로 끝나야 한다.** 이 명령은 끝 `/`가 없는 접두, `reviews/<리뷰 id>/` 밖의 것, 그보다 깊거나 넓은 것을 거절한다. 이 일을 손으로 `mc rm`을 쳐서 하지 않는다: 끝 `/` 없이 `reviews/R00A`에 `mc rm --recursive --versions --force`를 하면 `reviews/R00AB/`도 지워지고, 현재 객체도 지워진다.

**3단계 도중 출력이 끊기거나 연결이 끊겨도 지우기는 끝까지 간다. 결과 줄만 보이지 않는다.** 2단계를 다시 돌려 수가 0인지 본다.

확인 못 한 것: 로컬 MinIO에서만 시험했다. 운영 파드의 `sh`와 `mc`가 어떻게 동작하는지, `kubectl exec`가 도중에 끊길 때 어떻게 되는지는 확인하지 못했다. 운영에서 처음 돌릴 때는 더 조심한다: 3단계 전에 2단계의 출력을 통째로 읽는다.

되돌리기:

- 버전 보관은 다시 끌 수 없고 멈출(suspended) 수만 있다. `suspend yuunnmy-review`는 상태를 찍은 뒤 새 버전이 생기지 않게 한다: 그때부터 덮어쓰기나 지우기는 전처럼 최신 내용을 없앤다. 그 전에 생긴 버전은 lifecycle 규칙이 지울 때까지(최대 30일쯤) 남는다. 그래서 `suspend`는 규칙을 그대로 둔다. 돌리기 전에 사용자에게 확인받는다.
- `remove-lifecycle yuunnmy-review`는 규칙을 모두 지운다. 버전 보관이 켜져 있거나(버전이 끝없이 쌓인다) 지난 버전이나 삭제 표시가 하나라도 남아 있으면(영영 남는다) 거절한다. `status`에서 객체 수와 버전 수가 같아진 뒤에 돌린다.
- 두 단계 모두 현재 객체는 건드리지 않는다. `apply yuunnmy-review`가 모두 다시 켠다.

### 둘째 디스크 백업 (T-61b)

CronJob `myworld-minio-backup`이 하루에 한 번 모든 버킷과 서버의 DB 덤프를 서버의 둘째 디스크로 복사한다. 주 디스크 고장과 MinIO 볼륨 삭제를 막는다. 서버 자체를 잃는 것은 막지 못한다(아래).

| | |
|---|---|
| 언제 | 매일 04:30 KST (`k8s/34-minio-backup.yaml`). 03:30의 작업(auth 아이콘 정리, CI의 밤 전체 검증), MinIO의 lifecycle 정리(09:00 KST), 배포 시간대를 피했다 |
| 무엇을 | MinIO가 보여 주는 모든 버킷의 현재 객체와 서버의 `~/backups`(DB 덤프, 매니페스트 복사본) |
| 어디로 | 둘째 디스크(`/mnt/myworld-disk2`)의 폴더 `myworld-backup`. 그 디스크의 다른 것은 읽지도 쓰지도 않는다 |
| 논리 | `k8s/minio-backup.sh`. ConfigMap `myworld-minio-backup-script`로 실린다. `k8s/minio-backup.test.sh`가 가짜 `mc`로 시험한다(`bash k8s/minio-backup.test.sh`, 네트워크 없음. Windows에서는 느리다: 35분쯤). `k8s/minio-buckets.test.sh`가 백업 키 명령을 같은 식으로 시험한다 |
| 키 | `myworld-minio-backup-secret`: MinIO 계정 `myworld-backup`, 정책 `myworld-backup-read`(모든 버킷의 읽기와 목록. 쓰기·삭제·관리 없음. Deny가 있어 이 키로 자기 접속 키를 더 만들거나 자기 비밀 키를 바꾸지 못한다). 버전 보관 버킷의 지난 버전과 지워진 객체도 읽는다: 이 MinIO에서는 읽기 전용 키에서 그것만 떼어 낼 수 없다 |
| 도구 | 서버에 이미 있는 MinIO 이미지의 `mc`를 스크립트가 부른다. 새 이미지도, 서버에 까는 것도 없다 |

`myworld-backup` 안:

| 경로 | 담는 것 |
|---|---|
| `.myworld-backup-disk` | 주인이 마운트할 때 만든 표식 파일. 없으면 스크립트는 아무것도 쓰지 않고 실패한다 |
| `buckets/<버킷>/data/<키>` | 버킷의 현재 객체와 같은 것 |
| `buckets/<버킷>/deleted/<키>` | 버킷에서 사라진 객체. 30일 뒤 지워지기를 기다린다 |
| `buckets/<버킷>/state/` | `etags.tsv`(받은 것), `deleted.tsv`(객체마다 `deleted/`로 옮긴 시각) |
| `db-dumps/` | 서버 `~/backups`의 사본. 이 사본에서는 아무것도 지우지 않는다: 저장소에 덤프 보관 규칙이 없다 |
| `state/` | `last-success`, `last-failure`, `history.log`(실행마다 한 줄: 시각, 버킷별 원본과 사본의 객체 수·바이트), `lock/`, `clock`(시계를 믿은 마지막 실행의 시각), `clock.pending` |

한 번의 실행이 하는 일과 실패하는 모양:

- **모든 버킷.** 버킷 목록을 실행마다 MinIO에서 읽고 키의 정책이 `arn:aws:s3:::*`를 덮으므로, 버킷이 새로 생겨도 여기를 고치지 않고 백업된다.
- **현재 버전만.** `yuunnmy-review`는 버전 보관이 켜져 있지만 지난 버전은 복사하지 않는다. 최신 버전이 삭제 표시인 객체는 지워진 것으로 본다. 객체를 덮어쓰면 사본도 덮어쓰고 옛 내용은 둘째 디스크에 남지 않는다(MinIO의 버전 보관이 주 디스크에 30일 둔다).
- **지워진 객체는 30일 남는다.** 버킷에서 사라진 객체는 그것을 처음 본 실행에서 `data/`에서 `deleted/`로 옮기고, 옮긴 지 30일이 지난 뒤의 첫 실행에서 `deleted/`에서 지운다(스크립트의 `RETAIN_DAYS`. `mc`의 기능이 아니라 스크립트가 한다). 30일은 지운 순간이 아니라 그 실행부터 세고, 그사이 백업이 돌았든 아니든 벽시계로 센다. 30일 안에 같은 키가 다시 생기면 `data/`에 새 내용을 담고 옛 내용은 제 날짜까지 `deleted/`에 둔다. 또 지워지면 더 새 내용이 `deleted/`의 옛 내용을 덮고 30일을 다시 센다. **그래서 사용자가 지운 사진이나 탈퇴 뒤 정리로 지워진 사진은 30일쯤 뒤 사본에서도 사라지고, 그때까지는 둘째 디스크에 있다.**
- **시계가 틀리면 지우지 않는다.** `state/clock`은 시계를 믿은 마지막 실행의 시각이고 뒤로 가지 않는다. 시계가 그보다 이른 실행은 `deleted/`에서 아무것도 지우지 않고, 새로 옮긴 것에는 `state/clock`의 시각을 적는다. 시계가 그보다 3일 넘게 앞선 실행(`CLOCK_JUMP_DAYS`: 오래 쉬었거나 시계가 틀렸다)도 아무것도 지우지 않고 그 시각만 `clock.pending`에 적어 둔다. 12시간(`CLOCK_SETTLE_SECONDS`) 넘게 지나 거기서 이어지는 실행이 오면 시계를 다시 믿으므로, 오래 쉰 뒤에는 지우기가 한 번 늦게 시작한다. 그보다 가까운 재실행(같은 밤의 Job 재시도 같은 것)은 아무것도 믿지 않고 `clock.pending`을 그대로 둔다. 적힌 옮긴 시각은 더 이른 값으로 바꾸지 않는다. 그런 실행도 성공으로 끝나고 `주의:` 줄을 찍으며 성공 줄에 `지우기건너뜀=시계`가 붙는다: 두 번 이어 보이면 서버 시계를 확인하고 주인에게 알린다. 알려진 한계: 틀린 앞선 시각이 12시간 넘게 이어져 두 번 돌면 그 시각을 믿고, 3일 이내로 앞선 시계는 그만큼 일찍 지우며, 앞선 시각으로 돈 실행이 옮긴 객체는 그 앞선 시각에서 30일 뒤까지 기다린다.
- **목록은 두 번 읽는다.** 버킷의 목록은 잇달아 두 번 읽은 것이 같을 때만 믿는다(셋째를 한 번 더 읽어 본다). 아니면 그 버킷의 사본에서 아무것도 옮기지 않고 실행이 실패한다. 종료 코드 0으로 끊긴 목록이 멀쩡한 객체를 `deleted/`로 보내지 않게 하는 것이다. 알려진 한계: 매번 같은 자리에서 끊기는 목록은 잡지 못한다. 그 객체들은 사라지지 않고 `deleted/`로 가며, 다음 멀쩡한 실행에서 `data/`로 돌아온다.
- **경로를 만들기 전에 키를 검사한다.** 빈 마디, `.`이나 `..` 마디, `/`로 시작하거나 끝나는 키, 역슬래시, 제어 글자, 255바이트를 넘는 마디, 스크립트가 풀 수 없는 JSON escape가 든 키는 쓰지 않고 실행이 실패한다: 그런 객체가 하나라도 있으면 그 객체의 이름을 바꾸거나 지울 때까지 그 버킷의 백업이 매일 실패하므로 주인에게 알린다. `mc ls --json`이 찍는 칸 순서와 정확히 맞지 않는 줄이 있으면 아무것도 옮기기 전에 그 버킷이 실패한다.
- **NTFS.** 디스크는 `windows_names` 없이 ntfs-3g로 마운트하므로, Windows가 금지하는 글자(`: * ? " < > |`, 끝의 점이나 공백, `NUL` 같은 예약 이름)가 든 키는 그대로 저장되고 Linux에서는 읽히지만 Windows에서는 읽히지 않는다. 대소문자만 다른 키는 둘 다 저장된다(ntfs-3g는 대소문자를 가린다). 로그가 두 종류의 수를 센다. 파일이면서 다른 키의 폴더이기도 한 키는 저장할 수 없어 실행이 실패한다. 스크립트는 디스크 안의 소유자, 모드, 링크에 기대지 않고, 사본 안에 놓인 심볼릭 링크를 거쳐 쓰지 않는다: 쓸 자리나 그 위 폴더가 링크면 그 쓰기를 거절하고 실행이 실패한다. 2026-12-25 운영에는 이런 키가 하나도 없었다.
- **부분 실패는 실패다.** 어느 버킷이든 덤프든 목록 읽기, 읽기, 쓰기, 마지막의 개수·바이트 비교 가운데 하나라도 실패하면, 나머지는 끝까지 하고 0이 아닌 코드로 끝나며 성공 기록을 남기지 않는다. 비어 보이는 버킷의 사본에 객체가 10개 이상(`EMPTY_GUARD_MIN`) 있으면 그 사본은 건드리지 않고 실행이 실패한다: 잃었다가 비어 있게 새로 만든 버킷이 사본을 비우면 안 된다. 버킷을 일부러 비운 것이면 그 사본을 어떻게 할지는 주인이 정한다.
- **로그에 이름이 없다.** 개수와 바이트만 남는다. 객체 이름과 덤프 파일 이름은 파드 로그에 나오지 않는다.

왜 컨테이너가 둘이고 왜 root인가: 디스크는 root만 볼 수 있게 마운트한다(`uid=0,gid=0,umask=077`. NTFS에는 소유자가 없어 폴더 하나만 다른 사용자에게 열 수 없고 `fsGroup`은 `hostPath`에 먹지 않는다). 그래서 `backup` 컨테이너는 uid 0으로 돌되 capability를 모두 내리고, 권한 상승 없음, 루트 파일 시스템 읽기 전용, 호스트 네트워크·PID 없음, ServiceAccount 토큰 없음이다. 보는 호스트 경로는 백업 폴더 하나뿐이다. capability가 없는 root는 남의 `600` 파일을 읽지 못하는데 덤프가 바로 그렇다. 그래서 init 컨테이너 `stage-dumps`가 서버 계정의 uid로 돌며 `~/backups`를 읽기 전용으로 읽어 `emptyDir`에 모드 `644`로 옮긴다. `DAC_READ_SEARCH`를 주면 root가 바로 읽을 수 있지만 `open_by_handle_at`도 함께 열려 컨테이너 밖으로 나가는 알려진 길이 되므로 주지 않는다. 계정의 홈, uid, gid는 매니페스트를 적용할 때 서버에서 읽고 저장소에는 없다.

디스크가 없을 때: `nofail`로 마운트하므로 디스크 없이 부팅해도 조용하다. 신호는 `hostPath`의 type `Directory`(파드가 `FailedMount` 이벤트와 함께 `ContainerCreating`에 멈추고 2시간 뒤 Job이 실패한다)와 표식 파일 검사 둘뿐이다. 빈 마운트 자리는 `chattr +i`로 잠겨 있어 그 자리의 주 디스크에 쓰이지 않는다. 이 디스크는 2026-12-25까지의 15일 동안 SATA 링크가 14번 재설정됐고 매번 1초 안에 돌아왔다: 그때 걸린 실행은 실패하고 한 번 더 해 본다(`backoffLimit: 1`). 실패가 되풀이되면 주인에게 알린다. 폴더나 표식 파일을 손으로 만들지 않는다.

시크릿이 없으면 `CreateContainerConfigError`로 보이고 같은 식으로 2시간 뒤 실패한다.

이것이 막지 못하는 것:

- **서버를 잃는 것**: 불, 도난, 두 디스크를 함께 태우는 전원 사고, 기계 자체의 고장. 두 사본이 한 기계 안에 있다. 서버 밖 사본은 뒤 작업이다.
- 서버나 클러스터가 뚫린 경우: root 파드를 띄울 수 있으면 사본에 닿는다.
- 같은 키로 덮어쓴 내용(주 디스크의 버전 보관만 지킨다)과 마지막 실행 뒤에 올라온 것.
- MinIO의 계정, 정책, 버킷 설정. 사본에 없다: `k8s/minio-buckets.sh`와 앱 키 절차로 다시 만든다.
- 데이터베이스. 이 서버에 없고, `db-dumps/`에는 배포 전에 누가 손으로 뜬 덤프만 있다. 매일 뜨는 DB 백업은 따로 있는 CronJob이다(아래 "DB 백업").

PVC를 지우면 MinIO의 데이터는 여전히 곧바로 지워진다(`local-path` 회수 정책 `Delete`). 사본은 그것을 마지막 실행 시점까지 되살릴 수 있게 할 뿐, 무해하게 만들지는 않는다.

#### 백업이 돌고 있는지 확인

배포 점검마다 본다. 마지막 성공이 이틀 안이어야 한다:

```bash
last=$(ssh myworld-srv "sudo k3s kubectl -n myworld get cronjob myworld-minio-backup -o jsonpath='{.status.lastSuccessfulTime}'")
if [ -n "$last" ] && [ $(( $(date -u +%s) - $(date -u -d "$last" +%s) )) -lt 172800 ]; then echo "backup ok: last success $last"; else echo "BACKUP NEEDS A LOOK: last success ${last:-never}"; fi
ssh myworld-srv 'sudo k3s kubectl -n myworld get jobs -l app=myworld-minio-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/<job name> --all-containers --tail=40'
ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-status' < k8s/minio-buckets.sh
```

잘 끝난 실행은 `백업 성공:`으로 시작하는 줄로 끝나고, 그 줄에서 버킷마다 `원본`과 `사본`의 개수와 바이트가 같다. 실패한 실행은 무엇이 실패했는지 `✗` 줄로 찍는다(이름 없이). `backup-key-status`는 "확인 통과"로 끝나야 한다: 백업 계정에 딸린 키가 있어도 실패하고, 그때는 아래대로 키를 바꾼다. 손으로 만든 Job이 성공해도 `lastSuccessfulTime`이 바뀌므로, 예약 실행이 도는지는 Job 목록에서 예약 실행을 따로 본다. 실패를 알림 서비스의 system 알림으로 보내는 것은 뒤 작업이다: 그때까지는 이 점검이 알람이다.

#### 설치(한 번)와 키 바꾸기

먼저 주인이 root로 디스크를 마운트한다(`/mnt/myworld-disk2`, 폴더 `myworld-backup`, 표식 파일). **어느 단계가 실패하거나 출력이 그 단계의 설명과 다르면 거기서 멈춘다.**

1. 상태를 읽는다: `findmnt`가 마운트를 보여 주고, `status`가 뒤에 견줄 객체 수를 준다.

   ```bash
   ssh myworld-srv 'findmnt -no FSTYPE,OPTIONS /mnt/myworld-disk2'
   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- status' < k8s/minio-buckets.sh
   ```

2. **멈추고 사용자에게 확인받는다**: 무엇이 만들어지는지(MinIO 계정, Secret, ConfigMap, CronJob)와 첫 실행이 모든 객체를 둘째 디스크로 복사한다는 것.
3. 키를 만든다. `backup-key`는 계정과 정책을 만들고, 계정에 딸린 임시 키를 모두 거두고, 새 키로 목록과 읽기가 되고 쓰기·삭제·관리 명령·서비스 계정 만들기와 보기·자기 비밀 키 바꾸기가 거절되는지 확인한 뒤, `KEY=value` 두 줄을 표준 출력에만 낸다. 그 두 줄은 서버에서 곧바로 Secret으로 들어가고 PC 화면에는 오지 않는다. 표준 오류 출력은 통째로 받는다: 어느 확인이 통과했는지 거기 나온다.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld delete secret myworld-minio-backup-secret --ignore-not-found'
   ssh myworld-srv 'keys=$(sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key) && printf "%s\n" "$keys" | sudo k3s kubectl -n myworld create secret generic myworld-minio-backup-secret --from-env-file=/dev/stdin' < k8s/minio-buckets.sh
   ssh myworld-srv 'sudo k3s kubectl -n myworld describe secret myworld-minio-backup-secret'
   ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-status' < k8s/minio-buckets.sh
   ```

   첫 명령은 "백업 전용 키 확인 통과"와 `secret/myworld-minio-backup-secret created`로 끝나야 한다. `describe`는 `BACKUP_ACCESS_KEY: 14 bytes`와 `BACKUP_SECRET_KEY: 40 bytes`를 보여야 한다(값이 아니라 크기를 찍는다). `backup-key`를 `kubectl create secret`으로 넘기는 파이프 없이 돌리지 않고, Secret의 data를 출력하지 않는다. 이 네 명령을 다시 돌리면 키가 바뀐다: `backup-key`는 돌릴 때마다 비밀 키를 새로 정하므로 첫 줄처럼 옛 Secret을 먼저 지워야 한다. `backup-key-status`는 계정에 딸린 서비스 계정이나 임시 키가 있어도 실패한다(하나도 없어야 한다). 그러면 주인에게 알리고 이 네 명령을 다시 돌린다: `backup-key`가 임시 키를 거두고 비밀 키를 새로 정한다. 그래도 실패하면 `backup-key-remove`(딸린 키를 거두고 계정과 그에 딸린 키를 모두 지운다)를 돌리고 키를 다시 만든다. **백업 키의 비밀 값을 바꾸거나 키가 새어 나갔다고 의심될 때는 `mc`로 직접 바꾸지 않는다: 반드시 `backup-key`로 바꾼다. 계정에 딸린 키를 거둔 뒤 새 키를 낸다.** 그 키로 만든 임시 키의 가장 긴 수명은 365일이라, 비밀 값을 `mc`로만 바꾸면 앞서 만든 임시 키가 그동안 계속 읽을 수 있다. MinIO의 정책으로는 계정에 딸린 키가 발급되는 것 자체를 막지 못하므로, 키를 다시 낼 때와 지울 때 거두고 `backup-key-status`가 탐지한다.
4. 미리 보고, ConfigMap과 CronJob을 적용한다. `kubectl diff`는 차이가 있으면 1로 끝나는데 처음에는 그것이 정상이다.

   ```bash
   ./k8s/minio-backup-apply.sh --remote myworld-srv --render | ssh myworld-srv 'sudo k3s kubectl diff -f -'
   ./k8s/minio-backup-apply.sh --remote myworld-srv
   ssh myworld-srv 'sudo k3s kubectl -n myworld get cronjob myworld-minio-backup'
   ```

   `--render` 출력은 PR·문서·보고에 붙이지 않는다: 서버 계정의 홈 경로와 uid가 들어 있다. 그 뒤로는 `./k8s/deploy.sh --remote myworld-srv --apply`가 맨 끝 단계로 같은 적용을 하므로, 바뀐 스크립트는 다음 전체 배포 때 클러스터에 들어간다. Secret이 없으면 한 줄로 알리고 건너뛴다.
5. 첫 백업을 손으로 돌리고 로그를 통째로 읽는다.

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld create job --from=cronjob/myworld-minio-backup myworld-minio-backup-first'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-backup-first --timeout=3600s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-backup-first --all-containers'
   ```

   `백업 성공:`으로 끝나야 한다. 버킷마다 `원본`과 `사본`이 같아야 하고 개수가 1단계의 `status`와 맞아야 한다(그사이 사용자가 올리거나 지우지 않았다면). `stage-dumps`가 덤프 파일을 몇 개 옮겼는지 말하고 `db-dumps`가 같은 수를 보여야 한다. 설치할 때마다 다음 두 가지도 로그에서 본다: init 컨테이너가 서버 계정으로 `600` 덤프를 읽는 것, capability 없는 root 컨테이너가 `hostPath`(FUSE 마운트)에 쓰는 것. `wait`가 시간 초과하면 `kubectl -n myworld describe job`과 `describe pod`가 까닭을 말한다(디스크나 Secret이 없으면 거기 보인다).
6. 복구 시험(아래).
7. 다음 날 위의 확인을 돌린다: 예약 실행이 성공해 있어야 한다. 세 결과(첫 백업, 복구 시험, 다음 날 실행)를 배포 보고에 적는다.

#### 복구 시험

지어낸 객체 하나가 길 전체를 지나간다: 올리기, 백업 전용 키로 백업, 사본에서 되살리기, 견주기, 정리. 실제 사진은 읽지 않는다. 백업 전용 키는 쓰지 못하므로 MinIO 루트 자격을 가진 Job으로 돈다.

```bash
./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore-test | ssh myworld-srv 'sudo k3s kubectl apply -f -'
ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-restore --timeout=3600s'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-restore'
ssh myworld-srv 'sudo k3s kubectl -n myworld delete job myworld-minio-restore'
```

`yuunnmy-review`에 `ops-restore-test/backup-probe-<n>.txt`를 올리고, 버킷 백업을 돌리고, 사본의 sha256을 확인하고, 그 사본을 `ops-restore-test/restored-<n>.txt`로 올리고, 다시 읽어 sha256을 한 번 더 확인한 뒤, `ops-restore-test/` 아래의 모든 버전과 삭제 표시, 사본의 시험 파일을 지운다. "복구 시험 통과: 개수가 시작과 같다"로 끝나야 하고 객체, 버전, 사본의 수가 시작과 끝에 같아야 한다. `purge-versions`는 여기에 쓰지 않는다. Job이 중간에 죽었으면 `k8s/minio-buckets.sh`의 `clean-test`를 돌린 뒤 복구 시험을 다시 돌린다: 전 시험이 사본에 남긴 것은 다음 시험이 지운다. 로그를 읽은 뒤에는 늘 Job을 지운다(잊은 Job은 7일 뒤 스스로 지워진다, `ttlSecondsAfterFinished`).

#### 잃은 뒤 되살리기

버킷을 잃었거나 비워졌을 때. 사본은 마지막으로 성공한 실행 시점의 것이다.

1. **먼저 CronJob을 멈춘다.** 망가진 버킷을 어떤 실행도 보지 않게:

   ```bash
   ssh myworld-srv "sudo k3s kubectl -n myworld patch cronjob myworld-minio-backup -p '{\"spec\":{\"suspend\":true}}'"
   ```

2. **멈추고 사용자에게 확인받는다.** 어느 버킷인지, 사본이 언제 것인지(`history.log`의 마지막 줄이 마지막 Job의 로그에 있다), 그 뒤에 올라온 객체는 잃는다는 것을 말한다.
3. 볼륨을 잃었으면 MinIO를 다시 띄우고(`k8s/26-minio.yaml` 적용), 사본에 없는 것을 다시 만든다: 버전 보관과 규칙이 걸린 버킷(`k8s/minio-buckets.sh`의 `apply yuunnmy-review`. `myworld-files`는 `mc mb`와 위의 `icons/` 익명 정책), 앱 키, 백업 전용 키(설치 3단계).
4. 세고, 되살린다. 첫 실행은 사본에 있고 버킷에 없는 객체가 몇 개인지 찍고 아무것도 바꾸지 않는다. 그 수를 끝에 붙인 둘째 실행이 꼭 그것들만 올린다. 버킷에 이미 있는 객체는 덮어쓰지 않고, `deleted/`의 것은 가져오지 않는다.

   ```bash
   ./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore yuunnmy-review | ssh myworld-srv 'sudo k3s kubectl apply -f -'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-minio-restore --timeout=3600s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-minio-restore'
   ssh myworld-srv 'sudo k3s kubectl -n myworld delete job myworld-minio-restore'
   ./k8s/minio-backup-apply.sh --remote myworld-srv --restore-job restore yuunnmy-review <count> | ssh myworld-srv 'sudo k3s kubectl apply -f -'
   ```

   다시 기다리고, 로그를 읽고, Job을 지운다. "사본에서 <count> 개를 버킷 yuunnmy-review 에 올렸다"로 끝나야 한다.
5. 시험 계정으로 서비스를 확인하고(사진 열기), `status`를 사본의 수와 견준 뒤, CronJob을 다시 켜고(`"suspend":false`) 백업을 손으로 한 번 돌린다. 그 실행은 되살린 객체를 모두 다시 읽는데(되살린 객체는 ETag가 달라진다) 정상이다.

지운 지 30일이 안 된 객체는 `data/`가 아니라 `deleted/`에 있다. 그것을 되돌려 놓는 것은 주인이 정하고(사용자가 일부러 지운 사진일 수 있다), 되살리기 전에 서버의 root가 파일을 `deleted/`에서 `data/`로 옮겨야 한다. `db-dumps/`의 덤프도 같은 식으로 서버의 root가 읽는다.

#### 없애기

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld delete cronjob myworld-minio-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld delete configmap myworld-minio-backup-script'
ssh myworld-srv 'sudo k3s kubectl -n myworld exec -i statefulset/myworld-minio -- sh -s -- backup-key-remove' < k8s/minio-buckets.sh
ssh myworld-srv 'sudo k3s kubectl -n myworld delete secret myworld-minio-backup-secret'
```

Secret이 없으면 `deploy.sh --apply`가 백업을 다시 건너뛴다. 사본은 주인이 root로 폴더를 지울 때까지 디스크에 남는다. 이 가운데 무엇이든 하기 전에 사용자에게 확인받는다.

운영 이미지로 띄운 로컬 MinIO에서 확인한 것(컨테이너 하나, capability 전부 drop, 루트 파일 시스템 읽기 전용): uid 0으로 `run`, 날짜를 옮긴 30일 지연 삭제, `restore-test`, `restore`, 빈 버킷 방어, 거절되는 키, 표식 파일 없음. 다른 uid로 돈 `stage-dumps`가 capability 없는 root는 읽지 못하는 `600` 파일을 읽는 것. `backup-key`, `backup-key-status`, `backup-key-remove`와 키 바꾸기, 그 키로 서비스 계정을 만들거나 자기 비밀 키를 바꾸지 못하는 것(Deny가 없으면 할 수 있었다), `backup-key`와 `backup-key-remove`가 계정에 딸린 키를 거두는 것. 알려진 한계: 받은 객체는 목록과 크기로만 견주고 해시로는 견주지 않는다. 운영에서 확인된 것: capability 없는 root가 `hostPath`에 쓰는 것, init 컨테이너가 `600` 덤프를 읽는 것, 덤프가 4Gi `emptyDir`에 들어가는 것, `timeZone`을 단 예약(04:30 KST에 실제로 떠서 9초에 끝났다. 새로 받을 사진이 없던 날이다), 첫 전체 백업이 56초(약 1GB), 지어낸 객체 하나의 복구 시험 통과, 손으로 만든 Job도 `lastSuccessfulTime`을 바꾸는 것, 표준 입력으로 Secret을 만드는 `kubectl create secret --from-env-file=/dev/stdin`. 아직 보지 못한 것: 지연 삭제와 재시도, 금지 글자가 든 이름을 ntfs-3g가 저장하는지(컨테이너 시험은 NTFS가 아니었다. 저장하지 못하면 개수 비교에 걸려 실행이 실패한다), 대소문자만 다른 키.

### DB 백업 (T-166)

CronJob `myworld-db-backup`이 하루에 한 번 모든 서비스의 DB를 떠서 하나씩 잠근 뒤 둘째 디스크에 둔다. 일정, 투자, 블로그, 리뷰, 계정을 마지막 실행 시점까지 되살릴 수 있다. 사진 사본과 마찬가지로 서버 자체를 잃는 것은 막지 못한다.

| | |
|---|---|
| 언제 | 매일 03:00 KST (`k8s/36-db-backup.yaml`). 늦어도 04:10에는 Job을 실패로 끝내 auth의 정리(04:20)와 사진 백업(04:30)보다 앞선다 |
| 무엇을 | auth, portfolio, invest, plan, blog, yuunnmy, notify를 하나씩 `pg_dump -Fc`로. 접속 정보는 서비스마다 이미 있는 ConfigMap과 Secret이다. 역할은 담지 않는다: 앱 계정으로는 뜰 수 없다 |
| 어디로 | 폴더 `myworld-backup` 안의 `db-daily/<서비스>/<서비스>-YYYYMMDD-HHMMSS.dump.gpg`(한국 시각). 옆에 `.sha256`이 있다. `db-dumps/`와 사진 사본은 읽지도 바꾸지도 않는다 |
| 남기는 것 | 서비스마다 백업이 있는 최근 14일치와, 최근 6달의 달마다 첫 백업. **그래서 사용자가 지운 것이나 탈퇴로 지워진 데이터가 잠긴 덤프에는 길게 6달쯤 남는다** |
| 잠그기 | `gpg`. 공개키는 ConfigMap `myworld-db-backup-public-key`에 있다. 푸는 키는 서버에 두지 않는다: 그 키 없이는 서버를 포함해 아무도 백업을 읽지 못한다 |
| 논리 | `k8s/db-backup.sh`. ConfigMap `myworld-db-backup-script`로 실린다. `k8s/db-backup.test.sh`가 가짜 `pg_dump`로 규칙을 시험하고, `k8s/db-backup-restore.test.sh`가 CI(`db-backup` 워크플로)의 임시 kind 클러스터에 매니페스트를 그대로 올려 뜨기, 잠그기, 풀기, 새 서버에 되살리기, 모든 줄 견주기를 한다. `k8s/db-backup-ntfs.test.sh`는 둘째 디스크와 같은 NTFS에서 `store`를 돌린다 |
| 이미지 | 공식 `postgres:14-bookworm`, digest로 고정. 서버와 같은 판의 `pg_dump`와 `gpg`가 들어 있어 이미지를 만들지 않는다 |

어떻게 도는가:

- **컨테이너가 둘이다.** `dump`(root 아님)는 DB 비밀번호를 갖고 디스크를 보지 못한다. `store`(디스크가 root 전용이라 uid 0, capability 없음)는 잠긴 파일만 본다. NetworkPolicy로 이 파드는 DB와 클러스터 DNS에만 나가고, 들어오는 것은 없다.
- **잠그지 않은 덤프는 파일이 되지 않는다.** `pg_dump`의 출력이 파이프로 `gpg`에 들어가고, 같은 흐름을 `pg_restore`가 읽어 본다(`--list`와 처음부터 끝까지). 잠긴 파일은 `emptyDir`(4Gi까지)에서 기다리다 파드와 함께 사라진다. 잠긴 덤프가 그보다 커지면 파드가 쫓겨나 Job이 실패한다: `sizeLimit`을 올린다.
- **덜 받은 파일이 온전해 보이지 않는다.** `.incoming`으로 쓰고, 디스크까지 내려 쓰고, 해시를 확인한 뒤에야 이름을 바꾼다.
- **하나가 실패해도 나머지는 돈다.** 실패한 서비스는 `✗` 줄로 남고, 나머지는 그대로 두고, Job은 실패로 끝난다. 계정이 읽지 못하는 표나 시퀀스, 표가 하나도 없는 DB, 없는 Secret, 8분을 넘는 덤프가 모두 실패다. 멈춘 덤프는 기다리지 않는다: 8분 뒤 `시간 초과`로 적고 다음 서비스로 가며, 늦게 나온 결과는 두지 않는다. Job은 처음부터 한 번 더 해 보므로 하루에 파일이 둘일 수 있다.
- **옛것은 새것을 둔 뒤에만 지운다.** 서비스마다, 한 번에 3개까지, 나이가 아니라 있는 날의 수로 센다. 시계가 틀리거나 오래 쉬어도 한꺼번에 지워지지 않는다. 새것보다 뒤 날짜의 파일이 있으면 아무것도 지우지 않고 실행마다 `주의:` 줄을 찍는다: 시계를 확인하고, 날짜가 틀린 파일은 주인이 root로 지운다. 이름이 다른 파일은 세지도 지우지도 않는다.
- **갑자기 작아진 백업은 실패다.** 새 파일이 그 서비스에 남아 있는 하루치 백업 가운데 가장 큰 것의 절반보다 작으면, 새 파일은 두고, 그 서비스의 옛것은 하나도 지우지 않고, 누가 볼 때까지 Job이 날마다 실패한다. 표는 있는데 줄이 사라진 DB가 이렇게 보인다. 달마다 첫 것으로만 남은 파일과는 견주지 않는다. 알려진 한계: 작은 DB는 덤프의 대부분이 구조라서 줄을 잃어도 절반까지 줄지 않을 수 있다. 날마다 조금씩 천천히 줄어드는 것도 잡지 못한다: 새 파일은 남아 있는 하루치하고만 견준다.
- **표식과 잠금.** 표식 파일 `.myworld-backup-disk`는 사진 백업과 함께 쓰고 읽기만 한다. 잠금은 따로다(`db-daily/state/lock`): 두 백업은 같은 폴더에 쓰지 않는다. 커널의 파일 잠금(`flock`)이라 실행이 어떻게 죽어도 그 순간 풀리고, 시계가 틀려도 상관없다. 빈 파일 `lock`은 늘 남아 있다.
- **로그**에는 서비스 이름, 크기, 걸린 시간, 실패한 단계, 공개키의 지문만 있다. 지문은 `last-success`와 `history.log`에도 있어, 어느 백업을 어느 키로 푸는지 알 수 있다.

#### 키 만들기 (한 번, 주인의 PC에서)

`gpg`가 들어 있는 Git Bash에서 한다. 첫 줄은 `gpg`가 쓸 새 폴더를 만들어, 기본 `gpg` 폴더의 설정에 기대지 않게 한다. 암호를 건다. 키에 기한을 두지 않는다: 기한이 지나면 백업이 멈춘다.

```bash
mkdir -p ~/myworld-db-key/gnupg && cd ~/myworld-db-key && export GNUPGHOME=~/myworld-db-key/gnupg
gpg --quick-generate-key 'myworld db backup' default default never
gpg --fingerprint 'myworld db backup'
gpg --armor --export 'myworld db backup' > myworld-db-backup.pub.asc
gpg --armor --export-secret-keys 'myworld db backup' > myworld-db-backup.sec.asc
```

`myworld-db-backup.sec.asc`와 그 암호는 서버가 아닌 곳 두 군데에 두고, `~/myworld-db-key`의 파일은 지운다. 그 안의 폴더 `gnupg`에는 암호로 잠긴 키가 한 벌 더 남는다: 되살려 볼 때 같은 `GNUPGHOME`으로 `gpg --decrypt`를 돌린다. **키를 모두 잃거나 암호를 잃으면 어떤 백업도 열 수 없다.** 적용하는 쪽에는 `myworld-db-backup.pub.asc`만 준다. 두 파일 모두 커밋하지 않는다. 키를 바꾸면 옛 키로 잠근 백업이 모두 없어질 때까지(6달쯤) 옛 푸는 키를 버리지 않는다.

#### 설치, 바꾸기, 확인

1. 사용자에게 확인받고, 미리 보고, 적용한다. 스크립트는 DB 주소를 서비스의 ConfigMap에서 읽고, 푸는 키가 든 파일은 거절하고, 키의 지문을 찍는다: 위의 지문과 견준다. `--render` 출력은 어디에도 붙이지 않는다: 주소가 들어 있다.

   ```bash
   ./k8s/db-backup-apply.sh --remote myworld-srv --render | ssh myworld-srv 'sudo k3s kubectl diff -f -'
   ./k8s/db-backup-apply.sh --remote myworld-srv --public-key myworld-db-backup.pub.asc
   ```

2. 첫 백업을 손으로 돌리고 로그를 통째로 읽는다. `DB 백업 성공:`으로 끝나고 `서비스=7`이어야 하며, `키지문=`이 주인이 만든 키의 지문과 같은지 본다(`gpg --fingerprint`는 빈칸을 넣어 보여 준다).

   ```bash
   ssh myworld-srv 'sudo k3s kubectl -n myworld create job --from=cronjob/myworld-db-backup myworld-db-backup-first'
   ssh myworld-srv 'sudo k3s kubectl -n myworld wait --for=condition=complete job/myworld-db-backup-first --timeout=4200s'
   ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/myworld-db-backup-first --all-containers'
   ```

3. 운영이 아닌 빈 DB에 서비스 하나를 되살려 보고(아래), 다음 날의 예약 실행을 본다.

`deploy.sh`는 이것을 적용하지 않는다. `k8s/db-backup.sh`나 `k8s/36-db-backup.yaml`이 바뀌었거나 DB 주소가 바뀌었으면 `--public-key` 없이 스크립트를 다시 돌린다. DB가 있는 서비스가 새로 생기면 두 스크립트와 매니페스트에 더한다: 더할 때까지 `k8s/db-backup.test.sh`가 실패한다.

아침 점검에서 본다. 마지막 성공이 이틀 안이어야 한다:

```bash
last=$(ssh myworld-srv "sudo k3s kubectl -n myworld get cronjob myworld-db-backup -o jsonpath='{.status.lastSuccessfulTime}'")
if [ -n "$last" ] && [ $(( $(date -u +%s) - $(date -u -d "$last" +%s) )) -lt 172800 ]; then echo "db backup ok: last success $last"; else echo "DB BACKUP NEEDS A LOOK: last success ${last:-never}"; fi
ssh myworld-srv 'sudo k3s kubectl -n myworld get jobs -l app=myworld-db-backup'
ssh myworld-srv 'sudo k3s kubectl -n myworld logs job/<job name> --all-containers --tail=40'
```

- Job이 끝났는지만 보지 말고 `DB 백업 성공:` 줄을 찾아 본다.
- `BACKUP_ACCEPT_SMALLER`에 대한 `주의:` 줄이 나오면 값을 고치거나 지운다.
- 마지막 줄의 `키지문=`이 주인이 만든 키의 지문과 같은지 본다.
- **"절반보다 작다"가 보이면** 먼저 까닭을 찾는다. 그 서비스의 주요 표의 줄 수를 센다. 데이터를 잃은 것이면 서비스를 멈추고 되살린다: 옛 백업은 모두 그대로 있다. 일부러 줄인 것이면 서비스와 작아진 첫 날을 적는다. 그 날보다 앞의 백업과는 더 견주지 않고, 다음 실행부터 평소처럼 옛것을 지운다:

  ```bash
  ssh myworld-srv 'sudo k3s kubectl -n myworld set env cronjob/myworld-db-backup -c store BACKUP_ACCEPT_SMALLER=<service>=<YYYYMMDD>'
  ```

  서비스가 여럿이면 빈칸으로 잇고 따옴표로 묶는다. 그 날에 큰 파일도 있으면 다음 날을 적는다. 없는 날이나 내일(한국 시각)보다 뒤의 날은 쓰지 않는다: `주의:` 줄을 찍고 크기를 그대로 견준다. 값은 그대로 두어도 된다: 그 날 뒤에 또 작아지는 것은 계속 잡는다. 다음에 `db-backup-apply.sh`를 돌리면 값이 비는데, 큰 백업이 다 없어진 뒤(두 주쯤)라면 괜찮다. 아직 남아 있으면 Job이 다시 실패하니 값을 다시 적는다.
- 03:00 앞뒤에는 마이그레이션이 있는 배포를 피한다: `ALTER TABLE`은 돌고 있는 그 서비스의 덤프가 끝날 때까지 기다린다.

#### DB 되살리기

**먼저 멈추고 사용자에게 확인받는다**: 어느 서비스를 어느 백업으로 되살리는지, 그 뒤에 쓴 것은 모두 잃는다는 것. 망가진 DB 위에 덮지 않고 늘 새 빈 DB에 되살린다.

1. CronJob을 멈추고(사진 백업처럼 `"suspend":true`) 서비스를 끈다(`scale deploy/myworld-<서비스> --replicas=0`).
2. 서버의 root가 `db-daily/<서비스>/`에서 고른 파일과 그 `.sha256`을 꺼내, 푸는 키가 있는 PC로 옮기고 확인한다: `sha256sum -c <파일>.sha256`.
3. DB 관리자로, 덤프에 없는 것을 먼저 만든다: 서비스의 로그인 역할과 비밀번호(DB 서버를 잃었을 때만), 그 역할이 주인인 빈 DB.

   ```sql
   CREATE ROLE <계정> LOGIN PASSWORD '<비밀번호>';
   CREATE DATABASE <새 DB> OWNER <계정> ENCODING 'UTF8' TEMPLATE template0;
   ```

   덤프에는 DB의 인코딩과 `ALTER DATABASE ... SET`, `ALTER ROLE ... SET`으로 단 설정이 없다. 달아 둔 설정이 있으면 다시 단다.

4. 그 계정으로 풀면서 되살린다. `pg_restore`는 14 이상이다. 잠그지 않은 덤프는 파일이 되지 않는다. `--single-transaction`이라 하나라도 실패하면 DB는 빈 채로 남는다. `-j`는 붙이지 않는다: 파이프에서는 읽지 못한다. `pipefail`이 있어 `gpg`만 실패해도 명령이 실패한다: `echo $?`가 0인지 본다. `GNUPGHOME`은 키를 만든 폴더다. 다른 PC라면 같은 식으로 빈 폴더를 만들고, 보관한 키를 먼저 넣는다: `gpg --import myworld-db-backup.sec.asc`.

   ```bash
   set -o pipefail
   export GNUPGHOME=~/myworld-db-key/gnupg
   gpg --decrypt <파일> | pg_restore --no-owner --no-privileges --exit-on-error --single-transaction -h <호스트> -p <포트> -U <계정> -d <새 DB>
   ```

   `--no-owner --no-privileges`라 모든 것의 주인이 그 계정이 되고, 서비스에는 그것이면 된다. 다른 역할에 준 권한이 있었다면 다시 준다.
5. 주요 표의 줄 수를 예상과 견준 뒤 서비스를 새 DB로 돌린다: DB 이름을 바꾸거나 ConfigMap을 고친다.
6. **plan은 켜기 전에 DB와 저장소의 시점을 맞춘다.** plan은 뜨자마자 정리를 돌려, 줄이 없는 채로 하루가 넘은 일정 뽑기 원본(`plan/extractions/`)을 지운다. DB만 옛것이면 덤프 뒤에 올린 원본이 모두 그렇게 된다. plan을 켜기 전에 더 새 파일을 다른 곳에 복사해 두거나, 버킷을 덤프와 같은 시점으로 맞춘다(위의 "잃은 뒤 되살리기"). 덤프 뒤에 올린 날짜 사진과 기프티콘은 지워지지 않지만 가리키는 줄이 없어 아무에게도 보이지 않는다. 덤프 뒤에 지운 사진은 줄만 있고 파일이 없다: 사진 사본의 `deleted/`에서 찾는다. yuunnmy의 리뷰 사진도 같다.
7. 덤프 뒤에 탈퇴한 계정이 되살아난다. 서비스를 열기 전에 목록을 만들어 주인에게 알린다: 그 데이터는 다시 지워야 한다.
8. 서비스를 켜고, 시험 계정으로 확인하고, CronJob을 다시 켜고, 백업을 손으로 한 번 돌린다.

DB를 모두 잃었으면 auth부터 되살린다.

#### DB 백업 없애기

```bash
ssh myworld-srv 'sudo k3s kubectl -n myworld delete cronjob/myworld-db-backup networkpolicy/myworld-db-backup configmap/myworld-db-backup-script configmap/myworld-db-backup-public-key'
```

파일은 주인이 root로 `db-daily/`를 지울 때까지 디스크에 남는다. 이 가운데 무엇이든 하기 전에 사용자에게 확인받는다.

## 비밀 값

- 운영 시크릿은 서버 클러스터에만 두고, 백업은 소유자의 비밀번호 관리자에 둔다. 서버의 `~/myworld/myworld-secrets.sh`로 관리한다 (`status`는 값을 출력하지 않고 채워졌는지만 보여 주고, `set`은 외부 키를 입력받고, `rotate`는 내부 키를 새로 만든다). 값은 대화에 출력하지 않는다.
- `k8s/01-secrets.example.yaml`은 모든 키를 나열한 빈 값 템플릿이다. `deploy.sh --apply`는 git이 무시하는 `k8s/01-secrets.local.yaml`이 있을 때만 적용하고, 없으면 클러스터의 시크릿을 건드리지 않는다.
- 비밀, 비밀번호, 키, 원격 호스트는 코드나 기본값(`${VAR:기본값}`, `|| '기본값'`)에 넣지 않는다. 기본값은 로컬 스택을 가리키거나 비워 둔다.
- 메일 비밀(`myworld-mail-secret`)은 [`docs/how-to/send-email.md`](../../../docs/how-to/send-email.md)를 따른다.
- Self-hosted runner 설치는 `./scripts/setup-runner.sh <GitHub PAT>`다. PAT는 명령줄 기록에 남지 않게 다룬다.
