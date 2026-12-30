#!/bin/bash
# ==========================================================================
# [myworld] k8s/db-backup.sh 의 store 를 둘째 디스크와 같은 NTFS(ntfs-3g, root 전용 마운트)에서 돌려 본다 (T-166)
#   bash k8s/db-backup-ntfs.test.sh
# CI(.github/workflows/db-backup.yml)가 돌린다. 필요한 것: docker, sudo, apt. 파일로 만든 임시 디스크를 마운트하고 끝나면 지운다.
# 컨테이너의 조건은 36-db-backup.yaml 의 store 와 같다: uid 0, capability 없음, 읽기 전용 루트.
# 보는 것: 쓰고 이름을 바꾸고 기록이 남는다. 서로 다른 컨테이너의 두 실행이 함께 돌면 뒤의 것이 막힌다.
#         앞의 것이 강제로 죽으면 재시도가 바로 된다.
# ==========================================================================
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="$(sed -n 's/^ *image: *//p' "$ROOT/k8s/36-db-backup.yaml" | sort -u)"
WORK="$(mktemp -d)"
HOLD="myworld-db-backup-ntfs-hold"
cleanup() {
  docker rm -f "$HOLD" >/dev/null 2>&1 || true
  if mountpoint -q "$WORK/mnt"; then sudo umount "$WORK/mnt" || true; fi
  rm -rf "$WORK"
}
trap cleanup EXIT
fail() { echo "✗ $*" >&2; cat "$WORK/log" >&2 2>/dev/null || true; exit 1; }

command -v mkfs.ntfs >/dev/null && command -v ntfs-3g >/dev/null \
  || { sudo apt-get update -qq; sudo apt-get install -y -qq --no-install-recommends ntfs-3g >/dev/null; }
docker pull -q "$IMAGE" >/dev/null
mkdir "$WORK/mnt" "$WORK/stage" "$WORK/slow"
truncate -s 64M "$WORK/disk.img"
mkfs.ntfs -F -Q -q "$WORK/disk.img" >/dev/null
sudo mount -t ntfs-3g -o loop,uid=0,gid=0,umask=077 "$WORK/disk.img" "$WORK/mnt"
sudo mkdir "$WORK/mnt/myworld-backup"
sudo touch "$WORK/mnt/myworld-backup/.myworld-backup-disk"

# 덤프 단계를 거친 것처럼 만든다. 내용은 지어낸 것이다.
head -c 300000 /dev/urandom > "$WORK/stage/auth.dump.gpg"
echo "ok 300000 $(sha256sum < "$WORK/stage/auth.dump.gpg" | cut -d' ' -f1)" > "$WORK/stage/auth.result"
printf 'AB%.0s' {1..20} > "$WORK/stage/key.fpr"
echo >> "$WORK/stage/key.fpr"
printf '#!/bin/bash\n: > /tmp/holding\nexec sleep 120\n' > "$WORK/slow/sync"
chmod 755 "$WORK" "$WORK/stage" "$WORK/slow" "$WORK/slow/sync"
chmod 644 "$WORK"/stage/*

# $@ = docker run 의 인자를 더한다. 끝의 명령은 늘 store 다.
store() {
  docker run --user 0:0 --cap-drop ALL --security-opt no-new-privileges --read-only --network none --tmpfs /tmp \
    -v "$WORK/mnt/myworld-backup:/backup" -v "$WORK/stage:/staging:ro" -v "$WORK/slow:/slow:ro" \
    -v "$ROOT/k8s/db-backup.sh:/scripts/db-backup.sh:ro" -e BACKUP_SERVICES=auth "$@" "$IMAGE" bash /scripts/db-backup.sh store
}
count() { sudo sh -c "ls '$WORK/mnt/myworld-backup/db-daily/auth'" | grep -c '\.dump\.gpg$' || true; }

echo "▶ 쓰는 도중에 멈춰 있는 실행과 함께 돌리기"
store -d --name "$HOLD" -e PATH=/slow:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/lib/postgresql/14/bin >/dev/null
for _ in $(seq 1 30); do if docker exec "$HOLD" test -e /tmp/holding 2>/dev/null; then break; fi; sleep 1; done
docker exec "$HOLD" test -e /tmp/holding || { docker logs "$HOLD" > "$WORK/log" 2>&1; fail "앞의 실행이 쓰는 데까지 가지 못했다"; }
if store --rm > "$WORK/log" 2>&1; then fail "두 실행이 함께 돌았다"; fi
grep -q '다른 DB 백업 실행이 돌고 있다' "$WORK/log" || fail "뒤의 실행이 다른 까닭으로 실패했다"
[ "$(count)" = 0 ] || fail "막힌 실행이 파일을 두었다"
echo "✓ 뒤의 실행이 막힌다"

echo "▶ 앞의 실행을 강제로 죽인 뒤 재시도"
docker kill --signal KILL "$HOLD" >/dev/null
store --rm > "$WORK/log" 2>&1 || fail "남은 잠금에 막혔거나 NTFS 에 쓰지 못했다"
[ "$(count)" = 1 ] || fail "백업 파일이 하나가 아니다"
sudo sh -c "cd '$WORK/mnt/myworld-backup/db-daily/auth' && sha256sum -c --quiet *.sha256 && [ ! -e .incoming ] && [ -s ../state/last-success ]" || fail "NTFS 에 둔 것이 온전하지 않다"
echo "✓ 바로 되고, NTFS 에 둔 파일의 해시와 기록이 맞다"
