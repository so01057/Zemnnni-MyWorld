#!/usr/bin/env bash
# k8s/35-stt.yaml 을 임시 kind 클러스터에 그대로 올려 본다. CI(.github/workflows/stt-image.yml)가 돌린다.
#   bash myworld-stt/cluster-check.sh <REGISTRY/myworld-stt:latest 꼴의 이미지 이름>
# 필요한 것: docker, kind, kubectl, curl, jq, ffmpeg. 이름이 myworld-stt-check 인 kind 클러스터를 만들고 끝나면 지운다.
# 운영 클러스터에 쓰지 않는다: kubectl 은 늘 이 스크립트가 만든 kind 클러스터의 context 만 가리킨다.
# 보는 것
#   - 매니페스트의 조건(root 아님, 읽기 전용 루트, 권한 없음, 토큰 없음, 메모리에 둔 /tmp, probe)으로 파드가 준비된다
#   - NetworkPolicy: plan 라벨(app=myworld-plan)의 파드만 8080 에 닿고, 다른 파드는 닿지 못한다
#   - 받아쓰기 파드는 밖으로 나가지 못한다(같은 주소에 다른 파드는 닿는다)
#   - 그 파드에 신호음을 보내면 받아쓰기가 되고 /tmp 가 비어 있다
#   - plan 의 설정 자리와 시크릿 예시는 API 서버가 받아들인다(--dry-run=server)
set -euo pipefail

IMAGE="${1:?사용법: bash myworld-stt/cluster-check.sh <이미지 이름>}"
REGISTRY="${IMAGE%/myworld-stt:latest}"
[ "$REGISTRY" != "$IMAGE" ] || { echo "이미지 이름은 <REGISTRY>/myworld-stt:latest 꼴이어야 한다" >&2; exit 1; }
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLUSTER="myworld-stt-check"
CTX="kind-${CLUSTER}"
NS="myworld"
WORK="$(mktemp -d)"
PF_PID=""

k() { kubectl --context "$CTX" "$@"; }
cleanup() {
  [ -z "$PF_PID" ] || kill "$PF_PID" 2>/dev/null || true
  kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT
fail() {
  echo "✗ $*" >&2
  k -n "$NS" get pods -o wide >&2 || true
  k -n "$NS" describe deploy/myworld-stt 2>/dev/null | tail -n 30 >&2 || true
  k -n "$NS" get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 20 >&2 || true
  exit 1
}

echo "▶ kind 클러스터 만들기"
kind create cluster --name "$CLUSTER" --wait 180s
kind load docker-image "$IMAGE" --name "$CLUSTER"

echo "▶ 매니페스트 적용 (k8s/deploy.sh 처럼 REGISTRY 를 바꿔서)"
k apply -f "$ROOT/k8s/00-namespace.yaml"
sed "s|REGISTRY|${REGISTRY}|g" "$ROOT/k8s/35-stt.yaml" | k apply -f -
k -n "$NS" rollout status deploy/myworld-stt --timeout=300s || fail "myworld-stt 가 준비되지 못했다"
echo "✓ 파드 준비됨"

echo "▶ plan 설정 자리와 시크릿 예시를 API 서버가 받는지 (--dry-run=server)"
for f in 02-configmaps.yaml 21-plan-backend.yaml 01-secrets.example.yaml; do
  sed "s|REGISTRY|${REGISTRY}|g" "$ROOT/k8s/$f" | k apply --dry-run=server -f - >/dev/null || fail "$f 가 dry-run 을 통과하지 못했다"
done
echo "✓ 02-configmaps, 21-plan-backend, 01-secrets.example dry-run 통과"

pod="$(k -n "$NS" get pod -l app=myworld-stt -o jsonpath='{.items[0].metadata.name}')"
[ "$(k -n "$NS" exec "$pod" -- id -u)" = "65532" ] || fail "root 가 아닌 사용자로 돌지 않는다"
if k -n "$NS" exec "$pod" -- sh -c 'touch /srv/x' 2>/dev/null; then fail "루트 파일시스템에 쓸 수 있다"; fi
if k -n "$NS" exec "$pod" -- sh -c 'test -e /var/run/secrets/kubernetes.io/serviceaccount/token'; then fail "서비스 어카운트 토큰이 붙어 있다"; fi
echo "✓ uid 65532, 읽기 전용 루트, 토큰 없음"

# 같은 이미지로 잠깐 도는 파드를 띄워 주소 하나에 TCP 로 붙어 본다(이미지에 curl 이 없어 bash 의 /dev/tcp 를 쓴다).
#   probe <파드 이름> <app 라벨> <호스트> <포트>   → 붙어서 HTTP 답을 받으면 0
probe() {
  local name="$1" label="$2" host="$3" port="$4" phase=""
  k -n "$NS" delete pod "$name" --ignore-not-found >/dev/null
  k -n "$NS" run "$name" --image="$IMAGE" --image-pull-policy=Never --restart=Never --labels="app=$label" \
    --command -- timeout 15 bash -c "exec 3<>/dev/tcp/$host/$port && printf 'GET /health HTTP/1.0\r\n\r\n' >&3 && cat <&3" >/dev/null
  for _ in $(seq 1 60); do
    phase="$(k -n "$NS" get pod "$name" -o jsonpath='{.status.phase}' 2>/dev/null || true)"
    case "$phase" in Succeeded|Failed) break ;; esac
    sleep 1
  done
  k -n "$NS" logs "$name" > "$WORK/$name.log" 2>&1 || true
  k -n "$NS" delete pod "$name" --ignore-not-found --wait=false >/dev/null
  [ "$phase" = "Succeeded" ]
}

echo "▶ NetworkPolicy: 들어오는 것"
probe probe-plan myworld-plan myworld-stt-service 8080 || fail "plan 라벨의 파드가 받아쓰기 서비스에 닿지 못한다"
grep -q '"status":"ok"' "$WORK/probe-plan.log" || fail "plan 라벨의 파드가 /health 의 답을 받지 못했다"
echo "✓ app=myworld-plan 파드 → 8080 닿음"
if probe probe-other myworld-other myworld-stt-service 8080; then fail "plan 이 아닌 파드가 받아쓰기 서비스에 닿는다 (NetworkPolicy 가 듣지 않는다)"; fi
echo "✓ 다른 라벨의 파드 → 막힘"

echo "▶ NetworkPolicy: 나가는 것"
api_ip="$(k -n default get svc kubernetes -o jsonpath='{.spec.clusterIP}')"
# 견줄 값: 정책에 걸리지 않는 파드는 같은 주소에 붙는다(붙기만 본다. 443 은 TLS 라 HTTP 답은 없다)
k -n "$NS" run probe-egress --image="$IMAGE" --image-pull-policy=Never --restart=Never --labels="app=myworld-other" \
  --command -- sleep 300 >/dev/null
k -n "$NS" wait --for=condition=Ready pod/probe-egress --timeout=120s >/dev/null || fail "견줄 파드가 뜨지 못했다"
k -n "$NS" exec probe-egress -- timeout 10 bash -c "exec 3<>/dev/tcp/$api_ip/443" || fail "견줄 파드가 API 서버 주소에 붙지 못한다 (시험이 뜻이 없다)"
if k -n "$NS" exec "$pod" -- timeout 10 bash -c "exec 3<>/dev/tcp/$api_ip/443" 2>/dev/null; then fail "받아쓰기 파드가 밖으로 나간다"; fi
k -n "$NS" delete pod probe-egress --wait=false >/dev/null
echo "✓ 받아쓰기 파드 → 밖으로 못 나감 (다른 파드는 같은 주소에 붙음)"

echo "▶ 클러스터 안 파드에 신호음 보내기 (port-forward)"
ffmpeg -hide_banner -loglevel error -f lavfi -i "sine=frequency=440:duration=2" -c:a libopus "$WORK/tone.webm"
k -n "$NS" port-forward "pod/$pod" 18081:8080 >/dev/null 2>&1 &
PF_PID=$!
for _ in $(seq 1 30); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18081/health || true)" = "200" ]; then break; fi
  sleep 1
done
code="$(curl -s -o "$WORK/body" -w '%{http_code}' --max-time 300 \
  -F "file=@$WORK/tone.webm" -F response_format=verbose_json -F token_timestamps=false http://127.0.0.1:18081/inference)"
[ "$code" = "200" ] || fail "클러스터 안 받아쓰기: 상태 코드 $code ($(head -c 300 "$WORK/body" 2>/dev/null))"
jq -e '(.text | type == "string") and (.duration | type == "number") and (.language == "korean")' "$WORK/body" >/dev/null \
  || fail "클러스터 안 받아쓰기: 답의 모양이 다르다"
[ -z "$(k -n "$NS" exec "$pod" -- ls -A /tmp)" ] || fail "요청이 끝났는데 /tmp 에 파일이 남았다"
[ "$(k -n "$NS" get pod "$pod" -o jsonpath='{.status.containerStatuses[0].restartCount}')" = "0" ] || fail "받아쓰기 파드가 다시 떴다"
echo "✓ 받아쓰기 200, duration $(jq -r .duration "$WORK/body"), /tmp 비어 있음, 다시 뜬 적 없음"
echo "✓ myworld-stt 클러스터 확인 통과"
