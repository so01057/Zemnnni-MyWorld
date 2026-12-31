set -uo pipefail
N=$1; T=$RUNNER_TEMP; U=https://github.com/$GITHUB_REPOSITORY; F=$GITHUB_RUN_ID-$N.enc
for _ in $(seq 120); do git fetch -q --depth 1 $U verify/pr-549-k 2>/dev/null && git show FETCH_HEAD:$F >$T/in.enc 2>/dev/null && break; sleep 5; done
mkdir -p $T/s; node scripts/tmp/box.mjs open $T/k $T/in.enc $T/in.tgz 2>/dev/null && tar xzf $T/in.tgz -C $T/s || { echo "받지 못함"; rm -f $T/k; exit 1; }
rm -f $T/k $T/in.enc $T/in.tgz; mkdir -p $T/ev
timeout 1200 bash $T/s/run.sh $N $T/s $T/ev >$T/ev/all.txt 2>&1
grep -E '^묶음 [0-9]+: 판 [0-9]+ 통과 [0-9]+ 실패 -?[0-9]+$' $T/ev/count.txt 2>/dev/null || echo "센 것 없음"
tar czf $T/ev.tgz -C $T/ev . ; node scripts/tmp/box.mjs seal $T/s/sec.pub $T/ev.tgz out.enc; rm -rf $T/s $T/ev $T/ev.tgz
