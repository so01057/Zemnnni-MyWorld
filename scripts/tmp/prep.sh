# 이미지, 의존성, 브라우저, 빈 스택을 나란히 준비한다
set -uo pipefail
N=$1; T=$RUNNER_TEMP; mkdir -p $T/w
echo "127.0.0.1 zemnnni.com" | sudo tee -a /etc/hosts >/dev/null
for h in www api auth admin portfolio invest plan blog notify yuunnmy; do echo "127.0.0.1 $h.zemnnni.com"; done | sudo tee -a /etc/hosts >/dev/null
sudo sysctl -qw net.ipv4.ip_unprivileged_port_start=0 net.ipv4.ip_local_reserved_ports=55432,56379
openssl req -x509 -newkey rsa:2048 -nodes -keyout $T/w/k.pem -out $T/w/c.pem -days 2 -subj /CN=zemnnni.com -addext "subjectAltName=DNS:zemnnni.com,DNS:*.zemnnni.com" 2>/dev/null
for i in imgs/img-*; do (zstd -dqc $i/img.tzst | docker load -q) & done
(docker pull -q postgres:16; docker pull -q redis:7-alpine) >/dev/null 2>&1 &
case $N in 1|2) B=chromium ;; 3|4) B=firefox ;; 5|6) B=webkit ;; 7) B="chromium firefox" ;; *) B=chromium ;; esac
(npm ci --ignore-scripts --no-audit --no-fund >$T/w/npm.log 2>&1; npx playwright install --with-deps $B >>$T/w/npm.log 2>&1; echo "준비 $?") &
wait
docker run -d --name myworld-dev-pg -p 127.0.0.1:55432:5432 -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 -c max_connections=300 >/dev/null
docker run -d --name myworld-dev-redis -p 127.0.0.1:56379:6379 redis:7-alpine >/dev/null
for _ in $(seq 60); do docker exec myworld-dev-pg pg_isready -h 127.0.0.1 -U postgres -q && break; sleep 0.5; done
for s in auth notify; do docker exec -i myworld-dev-pg psql -U postgres -qAt -c "create role myworld_$s login password 'local-dev-only'" -c "create database myworld_$s owner myworld_$s"; done
for s in auth gateway notify; do bash scripts/dev-stack.sh env $s | grep -v STORAGE_LOCAL_DIR >$T/w/$s.env; docker run -d --name vf-$s --network host --env-file $T/w/$s.env -e STORAGE_LOCAL_DIR=/tmp/st vf-$s >/dev/null; done
docker run -d --name vf-home -p 127.0.0.1:9101:80 vf-home >/dev/null
docker run -d --name vf-homemain -p 127.0.0.1:9102:80 vf-homemain >/dev/null
docker run -d --name vf-authui -p 127.0.0.1:9103:80 vf-authui >/dev/null
for u in 8080/health 8081/health 8087/health 9101/ 9102/ 9103/; do for _ in $(seq 150); do curl -fsS -m 3 -o /dev/null http://127.0.0.1:$u 2>/dev/null && { echo "떴다 $u"; break; }; sleep 0.5; done; done
exit 0
