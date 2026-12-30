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

/* 시험 하나는 30초 안에 끝난다. 스크립트가 멈추면 그보다 먼저 끄고, 그 시험은 떨어진다 */
const LIMIT = { timeout: 30_000 };
const SCRIPT_LIMIT_MS = 25_000;

/* deploy.sh 를 돌린다: { status, out, calls }. calls 는 가짜 명령이 받은 줄이다. 제한 시간에 걸려 끄면 status 는 null 이다 */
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
    /* 가짜 폴더를 PATH 맨 앞에 두고, 정말 가짜가 잡히는지 본 뒤에만 돌린다.
       deploy.sh 가 바로 부르는 것은 같은 파일을 함수로 읽어, 부를 때마다 프로세스를 띄우지 않는다 */
    const script = `d="$1"; shift; command -v cygpath >/dev/null 2>&1 && d="$(cygpath -u "$d")"; PATH="$d:$PATH"
for c in docker ssh kubectl sudo; do [ "$(command -v "$c")" = "$d/$c" ] || { echo "가짜 $c 가 잡히지 않는다"; exit 99; }; done
FAKES="$d"; for c in docker ssh kubectl sudo; do eval "$c"'() { . "$FAKES/'"$c"'" "$@"; }'; done
source k8s/deploy.sh`;
    const { status, out } = await new Promise((done) => {
      const options = { cwd: join(dir, 'root'), env: { ...process.env, DEPLOY_TEST_CALLS: calls }, timeout: SCRIPT_LIMIT_MS, killSignal: 'SIGKILL' };
      const child = execFile('bash', ['-c', script, 'bash', dir.replaceAll('\\', '/'), ...args], options, (error, stdout, stderr) => {
        const stopped = error?.killed ? `\n${SCRIPT_LIMIT_MS / 1000}초 안에 끝나지 않아 껐다` : '';
        done({ status: error ? error.code : 0, out: stdout + stderr + stopped });
      });
      /* 입력을 닫는다. 열어 두면 입력을 읽는 명령이 끝없이 기다린다 */
      child.stdin.end();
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
  test('이미지 목록을 읽었고 Dockerfile 이 모두 있다', LIMIT, async () => {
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
    test(`모르는 이름이면 아무것도 하지 않고 실패한다: ${title}`, LIMIT, async () => {
      const { status, out, calls } = await deploy('--remote', 'fake-host', ...args);
      assert.equal(status, 1, out);
      assert.deepEqual(calls, []);
      assert.ok(out.includes(`모르는 이름이 있다: ${shown}`), out);
      for (const name of names) assert.match(out, new RegExp(`^  ${name}$`, 'm'));
      assert.doesNotMatch(out, /배포 시작/);
    });
  }

  test('모르는 이름이 여럿이면 모두 보여 준다', LIMIT, async () => {
    const { out } = await deploy('--only', 'aa,myworld-auth,bb');
    assert.ok(out.includes("모르는 이름이 있다: 'aa' 'bb'."), out);
  });

  test('아는 이름은 고른 것만 빌드하고 넣는다', LIMIT, async () => {
    const { status, out, calls } = await deploy('--remote', 'fake-host', '--only', 'myworld-notify,myworld-gateway');
    assert.equal(status, 0, out);
    assert.deepEqual(built(calls), ['myworld-gateway', 'myworld-notify']);
    assert.deepEqual(saved(calls), ['myworld-gateway', 'myworld-notify']);
  });

  for (const [title, args] of [['목록의 이름을 모두 줘도', ['--only', names.join()]], ['--only 를 주지 않아도', []]]) {
    test(`${title} 전부 빌드한다`, LIMIT, async () => {
      const { status, out, calls } = await deploy('--skip-push', ...args);
      assert.equal(status, 0, out);
      assert.deepEqual(built(calls), names);
    });
  }

  test('myworld-stt 는 빌드 인자를 그대로 넘긴다', LIMIT, async () => {
    const { status, out, calls } = await deploy('--skip-push', '--only', 'myworld-stt', '--build-arg', 'MODEL_NAME=fake', '--build-arg', 'MODEL_SHA256=0000');
    assert.equal(status, 0, out);
    assert.equal(calls.length, 1, calls.join('\n'));
    assert.match(calls[0], /^docker build --build-arg MODEL_NAME=fake --build-arg MODEL_SHA256=0000 -t ghcr\.io\/so01057\/myworld-stt:latest -f \S*myworld-stt\/Dockerfile /);
  });
});

/* Dependabot 은 FROM 에 바로 적은 이미지만 올린다. ARG 로 빼거나 단계마다 따로 적으면 바탕의 보안 수정이 조용히 멈춘다 */
test('받아쓰기 이미지의 바탕은 Dependabot 이 읽는 한 줄이다', () => {
  const lines = readFileSync(join(root, 'myworld-stt', 'Dockerfile'), 'utf8').split(/\r?\n/);
  assert.match(lines[0], /^# syntax=docker\/dockerfile:1@sha256:[0-9a-f]{64}$/);
  const [base, ...others] = lines.filter((line) => /^\s*FROM\s/i.test(line));
  assert.match(base, /^FROM debian:[\w.-]+@sha256:[0-9a-f]{64} AS base$/);
  assert.ok(others.length > 0);
  for (const line of others) assert.match(line, /^FROM (?:base|toolchain)(?: AS \w+)?$/);
  const config = readFileSync(join(root, '.github', 'dependabot.yml'), 'utf8');
  assert.match(config, /package-ecosystem: docker\r?\n +directory: \/myworld-stt\r?\n/);
});
