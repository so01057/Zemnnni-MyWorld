#!/bin/bash
# ==========================================================================
# [myworld] DB 백업을 임시 클러스터에서 끝까지 해 본다: 뜨기 → 잠그기 → 둘째 디스크 → 풀기 → 새 DB 에 되살리기 (T-166)
#   bash k8s/db-backup-restore.test.sh
# CI(.github/workflows/db-backup.yml)가 돌린다. 필요한 것: docker, kind, kubectl, gpg, openssl.
# 이름이 myworld-db-backup-check 인 kind 클러스터와 PostgreSQL 컨테이너 둘을 만들고 끝나면 지운다. 운영에 접속하지 않는다:
# ssh 는 kind 클러스터로만 보내는 가짜이고, DB 주소·계정·내용·키는 모두 여기서 지어낸다.
# 보는 것
#   - 저장소의 매니페스트와 적용 스크립트 그대로 적용되고, 만든 Job 이 성공한다(이미지에 도구가 다 있다, 권한이 맞다)
#   - 둘째 디스크에는 잠긴 파일만 있고, 로그에 주소·계정·표 이름이 없다
#   - 푸는 키로 풀어 새 PostgreSQL 에 되살리면 모든 표의 줄 수와 내용, 시퀀스가 같다
#   - 읽지 못하는 표가 있는 서비스가 있으면 나머지는 백업되고 Job 은 실패한다. 표식 파일이 없으면 아무것도 쓰지 않는다
#   - NetworkPolicy: 백업 파드는 DB 말고 다른 곳에 나가지 못한다
# ==========================================================================
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLUSTER="myworld-db-backup-check"
export CHECK_CTX="kind-${CLUSTER}"
NODE="${CLUSTER}-control-plane"
SRC="${CLUSTER}-source"
DST="${CLUSTER}-restored"
NS="myworld"
DISK="/mnt/myworld-disk2/myworld-backup"
PORT=15432
SERVICES="auth portfolio invest plan blog yuunnmy notify"
WORK="$(mktemp -d)"

k() { kubectl --context "$CHECK_CTX" -n "$NS" "$@"; }
cleanup() {
  kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  docker rm -fv "$SRC" "$DST" >/dev/null 2>&1 || true
  GNUPGHOME="$WORK/home" gpgconf --kill gpg-agent 2>/dev/null || true
  rm -rf "$WORK"
}
trap cleanup EXIT
fail() {
  echo "✗ $*" >&2
  k get pods -o wide >&2 || true
  k describe pods -l app=myworld-db-backup 2>/dev/null | tail -n 40 >&2 || true
  for p in $(k get pods -l app=myworld-db-backup -o name 2>/dev/null); do k logs "$p" --all-containers >&2 || true; done
  exit 1
}

IMAGE="$(sed -n 's/^ *image: *//p' "$ROOT/k8s/36-db-backup.yaml" | sort -u)"
[ "$(wc -l <<< "$IMAGE")" = 1 ] || { echo "두 컨테이너의 이미지가 다르다" >&2; exit 1; }

echo "▶ kind 클러스터와 PostgreSQL 둘(원본, 되살릴 곳)"
docker pull -q "$IMAGE" >/dev/null
kind create cluster --name "$CLUSTER" --wait 180s
export PG_ADMIN
PG_ADMIN="$(openssl rand -hex 16)"
for c in "$SRC" "$DST"; do
  POSTGRES_PASSWORD="$PG_ADMIN" docker run -d --name "$c" --network kind -e POSTGRES_PASSWORD "$IMAGE" -c port="$PORT" >/dev/null
done
sql() { docker exec -i "$1" psql -h /var/run/postgresql -p "$PORT" -U postgres -d "$2" -v ON_ERROR_STOP=1 -qAt; }
for c in "$SRC" "$DST"; do
  # 처음 뜰 때 준비용 서버가 한 번 떴다 꺼진다. TCP 로 답할 때가 진짜다.
  for _ in $(seq 1 60); do if docker exec "$c" pg_isready -q -h 127.0.0.1 -p "$PORT"; then break; fi; sleep 1; done
done
DB_IP="$(docker inspect -f '{{.NetworkSettings.Networks.kind.IPAddress}}' "$SRC")"

echo "▶ 지어낸 DB 일곱 개와 서비스의 ConfigMap·Secret"
kubectl --context "$CHECK_CTX" apply -f "$ROOT/k8s/00-namespace.yaml" >/dev/null
sed -E -e '/^ *#/d' -e "s#://[0-9.]+:[0-9]+/#://${DB_IP}:${PORT}/#" "$ROOT/k8s/02-configmaps.yaml" > "$WORK/config.yaml"
# 바꾼 뒤 지어낸 주소만 남았는지 본다. 하나라도 다르면 시험 클러스터에 넣지 않는다. 주소는 찍지 않는다.
[ "$(grep -cE 'postgres(ql)?://' "$WORK/config.yaml")" = 7 ] \
  && [ "$(grep -cE "postgres(ql)?://${DB_IP//./\\.}:${PORT}/" "$WORK/config.yaml")" = 7 ] \
  && [ "$(grep -cE '^ *(DB_URL|SPRING_DATASOURCE_URL):' "$WORK/config.yaml")" = 7 ] \
  && [ "$(grep -oE '[0-9]{1,3}(\.[0-9]{1,3}){3}' "$WORK/config.yaml" | sort -u)" = "$DB_IP" ] \
  || { echo "✗ 02-configmaps.yaml 의 DB 주소를 지어낸 것으로 다 바꾸지 못했다" >&2; exit 1; }
k apply -f "$WORK/config.yaml" >/dev/null
for s in $SERVICES; do
  pw="$(openssl rand -hex 16)"
  # 되살릴 곳에는 문서대로 계정과 빈 DB 만 만든다.
  for c in "$SRC" "$DST"; do
    printf "CREATE ROLE check_%s LOGIN PASSWORD '%s';\nCREATE DATABASE myworld_%s OWNER check_%s ENCODING 'UTF8' TEMPLATE template0;\n" "$s" "$pw" "$s" "$s" | sql "$c" postgres
  done
  sql "$SRC" "myworld_$s" <<SQL
SET ROLE check_$s;
CREATE TABLE marker_items (id bigserial PRIMARY KEY, name text NOT NULL, body bytea, created_at timestamptz DEFAULT now());
CREATE TABLE marker_links (id bigserial PRIMARY KEY, item_id bigint NOT NULL REFERENCES marker_items (id), note text);
CREATE INDEX marker_items_name ON marker_items (name);
INSERT INTO marker_items (name, body) SELECT '지어낸 이름 ' || i, decode(md5('$s' || i), 'hex') FROM generate_series(1, 20000) i;
INSERT INTO marker_links (item_id, note) SELECT i, E'줄\n바꿈 ''따옴표''' FROM generate_series(1, 500) i;
SQL
  case "$s" in
    auth | portfolio | invest | plan) prefix=SPRING_DATASOURCE ;;
    *) prefix=DB ;;
  esac
  printf '%s_USERNAME=check_%s\n%s_PASSWORD=%s\n' "$prefix" "$s" "$prefix" "$pw" > "$WORK/secret.env"
  k create secret generic "myworld-$s-db-secret" --from-env-file="$WORK/secret.env" >/dev/null
  rm "$WORK/secret.env"
done
docker exec "$NODE" sh -c "mkdir -p $DISK/db-dumps && chmod 700 $DISK && echo keep > $DISK/db-dumps/old.dump && touch $DISK/.myworld-backup-disk"

echo "▶ 키를 만들고 적용 스크립트로 적용"
(umask 077 && mkdir "$WORK/home")
mkdir "$WORK/bin"
GNUPGHOME="$WORK/home" gpg --batch --quiet --passphrase '' --quick-generate-key 'myworld db backup check' default default never
GNUPGHOME="$WORK/home" gpg --armor --export > "$WORK/pub.asc"
# 진짜 ssh 처럼 뒤의 글을 셸에 넘긴다. 'sudo k3s kubectl' 만 kind 의 kubectl 로 바꾼다.
cat > "$WORK/bin/ssh" <<'FAKE'
#!/bin/bash
shift
[[ "$*" == "sudo k3s kubectl "* ]] || exit 9
exec bash -c "kubectl --context $CHECK_CTX ${*#sudo k3s kubectl }"
FAKE
chmod +x "$WORK/bin/ssh"
apply() { PATH="$WORK/bin:$PATH" bash "$ROOT/k8s/db-backup-apply.sh" --remote check "$@"; }
if apply >/dev/null 2>&1; then fail "공개키 없이 적용됐다"; fi
apply --public-key "$WORK/pub.asc"
PATH="$WORK/bin:$PATH" bash "$ROOT/k8s/db-backup-apply.sh" --remote check --render | k apply --dry-run=server -f - >/dev/null || fail "매니페스트가 API 서버의 검사를 통과하지 못했다"

# 문서의 "작아진 것을 받아들이는" 명령이 store 에 값을 그대로 넣는지만 본다(적용하지 않는다).
[ "$(k set env cronjob/myworld-db-backup -c store BACKUP_ACCEPT_SMALLER="plan=20270103 blog=20270104" --dry-run=server \
  -o jsonpath='{.spec.jobTemplate.spec.template.spec.containers[?(@.name=="store")].env[?(@.name=="BACKUP_ACCEPT_SMALLER")].value}')" = "plan=20270103 blog=20270104" ] \
  || fail "BACKUP_ACCEPT_SMALLER 를 넣는 명령이 듣지 않는다"

# Job $1 을 CronJob 에서 만들어 끝날 때까지 기다린다. JOB_END 에 Complete 또는 Failed.
run_job() {
  k create job --from=cronjob/myworld-db-backup "$1" >/dev/null
  JOB_END=""
  for _ in $(seq 1 150); do
    JOB_END="$(k get job "$1" -o jsonpath='{range .status.conditions[?(@.status=="True")]}{.type}{"\n"}{end}' | grep -xE 'Complete|Failed' || true)"
    [ -z "$JOB_END" ] || return 0
    sleep 2
  done
  fail "$1 이 끝나지 않았다"
}
files() { docker exec "$NODE" sh -c "cd $DISK && find db-daily -name '*.dump.gpg' | sort"; }

echo "▶ 백업"
run_job backup-ok
[ "$JOB_END" = Complete ] || fail "백업이 실패했다"
k logs job/backup-ok --all-containers | tee "$WORK/log"
if grep -qE "$DB_IP|check_|marker_|myworld_" "$WORK/log"; then fail "로그에 주소나 이름이 있다"; fi
fpr="$(GNUPGHOME="$WORK/home" gpg --with-colons --fingerprint | awk -F: '$1 == "fpr" { print $10; exit }')"
docker exec "$NODE" grep -q "키지문=$fpr " "$DISK/db-daily/state/last-success" || fail "기록의 키 지문이 만든 키와 다르다"
[ "$(files | wc -l)" = 7 ] || fail "백업 파일이 일곱이 아니다"
docker exec "$NODE" sh -c "cd $DISK && for d in db-daily/*/; do case \$d in */state/) ;; *) (cd \$d && sha256sum -c --quiet *.sha256) || exit 1 ;; esac; done" || fail "해시가 맞지 않는다"
if docker exec "$NODE" grep -rqaE 'PGDMP|marker_' "$DISK/db-daily"; then fail "둘째 디스크에 잠그지 않은 내용이 있다"; fi
[ "$(docker exec "$NODE" sh -c "ls -A $DISK | sort | tr '\n' ' '; cat $DISK/db-dumps/old.dump")" = ".myworld-backup-disk db-daily db-dumps keep" ] || fail "있던 것이 바뀌었거나 뜻밖의 것이 생겼다"
echo "✓ 일곱 서비스, 잠긴 파일만, 해시 맞음, 있던 덤프 그대로"

echo "▶ 되살리기 (문서의 명령과 같다)"
summary() {
  sql "$1" "$2" <<'SQL'
SELECT 'items', count(*), md5(string_agg(t::text, '|' ORDER BY id)) FROM marker_items t;
SELECT 'links', count(*), md5(string_agg(t::text, '|' ORDER BY id)) FROM marker_links t;
SELECT 'seq', last_value FROM marker_items_id_seq;
SELECT 'object', c.relname, c.relkind, pg_get_userbyid(c.relowner) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' ORDER BY 2;
SELECT 'constraint', conname, pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = 'public'::regnamespace ORDER BY 2;
SQL
}
for s in $SERVICES; do
  docker exec "$NODE" sh -c "cat $DISK/db-daily/$s/*.dump.gpg" > "$WORK/$s.dump.gpg"
  GNUPGHOME="$WORK/home" gpg --batch --quiet --decrypt "$WORK/$s.dump.gpg" \
    | docker exec -i "$DST" pg_restore --no-owner --no-privileges --exit-on-error --single-transaction \
      -h /var/run/postgresql -p "$PORT" -U "check_$s" -d "myworld_$s" || fail "$s 를 되살리지 못했다"
  summary "$SRC" "myworld_$s" > "$WORK/want"
  summary "$DST" "myworld_$s" > "$WORK/got"
  grep -q '^items|20000|' "$WORK/want" || fail "$s: 견줄 원본이 비었다"
  diff "$WORK/want" "$WORK/got" || fail "$s: 되살린 것이 원본과 다르다"
  echo "✓ $s: $(grep -c . "$WORK/got") 줄 비교 같음 (표 20000 줄, 500 줄)"
done

echo "▶ 읽지 못하는 표가 하나 있을 때"
before="$(k get cronjob myworld-db-backup -o jsonpath='{.status.lastSuccessfulTime}')"
[ -n "$before" ] || fail "성공한 뒤 lastSuccessfulTime 이 비어 있다"
echo 'CREATE TABLE marker_locked (id int);' | sql "$SRC" myworld_plan
run_job backup-denied
[ "$JOB_END" = Failed ] || fail "읽지 못하는 표를 건너뛰고 성공했다"
[ "$(files | grep -c /plan/)" = 1 ] || fail "plan 의 백업 수가 바뀌었다"
[ "$(files | grep -c /notify/)" -ge 2 ] || fail "plan 뒤의 서비스가 백업되지 않았다"
[ "$(k get cronjob myworld-db-backup -o jsonpath='{.status.lastSuccessfulTime}')" = "$before" ] || fail "실패했는데 lastSuccessfulTime 이 바뀌었다"
echo "✓ 나머지는 백업되고 Job 은 실패, lastSuccessfulTime 그대로"
echo 'DROP TABLE marker_locked;' | sql "$SRC" myworld_plan

echo "▶ 표식 파일이 없을 때"
docker exec "$NODE" rm "$DISK/.myworld-backup-disk"
before="$(files)"
run_job backup-nomarker
[ "$JOB_END" = Failed ] && [ "$(files)" = "$before" ] || fail "표식 없이 썼다"
echo "✓ 아무것도 쓰지 않고 실패"

echo "▶ NetworkPolicy"
api_ip="$(kubectl --context "$CHECK_CTX" -n default get svc kubernetes -o jsonpath='{.spec.clusterIP}')"
for label in myworld-db-backup myworld-other; do
  k run "probe-$label" --image="$IMAGE" --restart=Never --labels="app=$label" --command -- sleep 300 >/dev/null
done
k wait --for=condition=Ready pod/probe-myworld-db-backup pod/probe-myworld-other --timeout=120s >/dev/null || fail "견줄 파드가 뜨지 못했다"
sleep 5
reach() { k exec "probe-$1" -- timeout 5 bash -c "exec 3<>/dev/tcp/$2/$3" 2>/dev/null; }
reach myworld-other "$api_ip" 443 || fail "견줄 파드가 API 서버에 붙지 못한다 (시험이 뜻이 없다)"
reach myworld-db-backup "$DB_IP" "$PORT" || fail "백업 파드가 DB 에 붙지 못한다"
if reach myworld-db-backup "$api_ip" 443; then fail "백업 파드가 DB 밖으로 나간다"; fi
echo "✓ 백업 파드는 DB 에만 닿는다"
echo "✓ DB 백업 되살리기 시험 통과"
