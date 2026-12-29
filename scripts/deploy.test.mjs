/* 배포 스크립트(k8s/deploy.sh)의 --only 이름 검사 시험. docker, ssh, kubectl, sudo 를 부른 것만 적는 가짜로 바꿔 돌려
   이미지를 빌드하지 않고 서버에 붙지 않는다. 스크립트를 임시 폴더에 옮겨, 지어낸 매니페스트 하나만 두고 돌린다.
   서비스를 띄우는 --apply 길은 보지 않는다. bash scripts/verify.sh lint 가 돌린다. */
import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const source = readFileSync(join(root, 'k8s', 'deploy.sh'), 'utf8').replaceAll('\r\n', '\n');
const images = [...source.slice(source.indexOf('\nIMAGES=(\n')).split('\n)\n')[0].matchAll(/^ {2}"([^:"]+):([^"]+)"$/gm)]
  .map(([, name, dockerfile]) => ({ name, dockerfile }));
const names = images.map((i) => i.name);

/* deploy.sh 를 돌린다: { status, out, calls }. calls 는 가짜 명령이 받은 줄이다 */
async function deploy(...args) {
  const dir = mkdtempSync(join(tmpdir(), 'deploy-test-'));
  try {
    for (const command of ['docker', 'ssh', 'kubectl', 'sudo']) {
      writeFileSync(join(dir, command), `#!/bin/bash\necho "${command} $*" >> "$DEPLOY_TEST_CALLS"\n[ "${command}" != ssh ] || cat > /dev/null\n`);
      chmodSync(join(dir, command), 0o755);
    }
    mkdirSync(join(dir, 'root', 'k8s'), { recursive: true });
    copyFileSync(join(root, 'k8s', 'deploy.sh'), join(dir, 'root', 'k8s', 'deploy.sh'));
    writeFileSync(join(dir, 'root', 'k8s', '99-fake.yaml'), 'image: REGISTRY/fake\n');
    const calls = join(dir, 'calls').replaceAll('\\', '/');
    writeFileSync(calls, '');
    /* 가짜 폴더를 PATH 맨 앞에 두고, 정말 가짜가 잡히는지 본 뒤에만 돌린다 */
    const script = `d="$1"; shift; command -v cygpath >/dev/null 2>&1 && d="$(cygpath -u "$d")"; PATH="$d:$PATH"
for c in docker ssh kubectl sudo; do [ "$(command -v "$c")" = "$d/$c" ] || { echo "가짜 $c 가 잡히지 않는다"; exit 99; }; done
source k8s/deploy.sh`;
    const { status, out } = await new Promise((done) => {
      const options = { cwd: join(dir, 'root'), env: { ...process.env, DEPLOY_TEST_CALLS: calls } };
      execFile('bash', ['-c', script, 'bash', dir.replaceAll('\\', '/'), ...args], options, (error, stdout, stderr) => done({ status: error ? error.code : 0, out: stdout + stderr }));
    });
    return { status, out, calls: readFileSync(calls, 'utf8').split('\n').filter(Boolean) };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
const built = (calls) => calls.filter((c) => c.startsWith('docker build ')).map((c) => c.match(/ -t ghcr\.io\/so01057\/(\S+):latest /)[1]);
const saved = (calls) => calls.filter((c) => c.startsWith('docker save ')).map((c) => c.match(/\/([^/]+):latest$/)[1]);

/* 시험마다 제 임시 폴더를 쓰므로 넷씩 함께 돌린다 */
describe('k8s/deploy.sh --only', { concurrency: 4 }, () => {
  test('이미지 목록을 읽었고 Dockerfile 이 모두 있다', async () => {
    assert.ok(names.includes('myworld-stt') && names.includes('myworld-home-web'), names.join());
    for (const { name, dockerfile } of images) assert.ok(existsSync(join(root, dockerfile)), `${name}: ${dockerfile}`);
  });

  const UNKNOWN = [
    ['하나뿐인 모르는 이름', ['--only', 'myworld-sttt'], "'myworld-sttt'"],
    ['아는 이름 뒤의 모르는 이름', ['--only', 'myworld-auth,myworld-nope'], "'myworld-nope'"],
    ['아는 이름 앞의 모르는 이름', ['--only', 'myworld-nope,myworld-auth'], "'myworld-nope'"],
    ['아는 이름의 앞부분', ['--only', 'myworld'], "'myworld'"],
    ['별표', ['--only', 'myworld-*'], "'myworld-*'"],
    ['쉼표 뒤의 빈칸', ['--only', 'myworld-auth, myworld-plan'], "' myworld-plan'"],
    ['빈 값', ['--only', ''], "''"],
    ['빌드 인자와 함께', ['--only', 'myworld-sttt', '--build-arg', 'A=b'], "'myworld-sttt'"],
    ['--skip-build 와 --apply 와 함께', ['--only', 'myworld-nope', '--skip-build', '--apply'], "'myworld-nope'"],
  ];
  for (const [title, args, shown] of UNKNOWN) {
    test(`모르는 이름이면 아무것도 하지 않고 실패한다: ${title}`, async () => {
      const { status, out, calls } = await deploy('--remote', 'fake-host', ...args);
      assert.equal(status, 1, out);
      assert.deepEqual(calls, []);
      assert.ok(out.includes(`모르는 이름이 있다: ${shown}`), out);
      for (const name of names) assert.match(out, new RegExp(`^  ${name}$`, 'm'));
      assert.doesNotMatch(out, /배포 시작/);
    });
  }

  test('모르는 이름이 여럿이면 모두 보여 준다', async () => {
    const { out } = await deploy('--only', 'aa,myworld-auth,bb');
    assert.ok(out.includes("모르는 이름이 있다: 'aa' 'bb'."), out);
  });

  test('아는 이름은 고른 것만 빌드하고 넣는다', async () => {
    const { status, out, calls } = await deploy('--remote', 'fake-host', '--only', 'myworld-notify,myworld-gateway');
    assert.equal(status, 0, out);
    assert.deepEqual(built(calls), ['myworld-gateway', 'myworld-notify']);
    assert.deepEqual(saved(calls), ['myworld-gateway', 'myworld-notify']);
  });

  test('목록의 이름을 모두 줘도, --only 를 주지 않아도 전부 빌드한다', async () => {
    for (const args of [['--only', names.join()], []]) {
      const { status, out, calls } = await deploy('--skip-push', ...args);
      assert.equal(status, 0, out);
      assert.deepEqual(built(calls), names);
    }
  });

  test('myworld-stt 는 빌드 인자를 그대로 넘긴다', async () => {
    const { status, out, calls } = await deploy('--skip-push', '--only', 'myworld-stt', '--build-arg', 'MODEL_NAME=fake', '--build-arg', 'MODEL_SHA256=0000');
    assert.equal(status, 0, out);
    assert.equal(calls.length, 1, calls.join('\n'));
    assert.match(calls[0], /^docker build --build-arg MODEL_NAME=fake --build-arg MODEL_SHA256=0000 -t ghcr\.io\/so01057\/myworld-stt:latest -f \S*myworld-stt\/Dockerfile /);
  });
});
