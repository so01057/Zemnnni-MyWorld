/* 새 서비스 틀(scripts/new-service.sh)의 시험. 스크립트를 임시 폴더에 옮겨 돌려 저장소에는 아무것도 만들지 않는다. 네트워크를 쓰지 않는다. */
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));

/* 틀이 만든 k8s 매니페스트의 글. 자격증명 파일을 읽지 못하게 HOME 을 임시 폴더로 돌린다 */
function scaffold(...args) {
  const root = mkdtempSync(join(tmpdir(), 'new-service-'));
  try {
    mkdirSync(join(root, 'scripts'));
    mkdirSync(join(root, 'k8s'));
    copyFileSync(join(here, 'new-service.sh'), join(root, 'scripts', 'new-service.sh'));
    writeFileSync(join(root, 'k8s', '41-fake.yaml'), '');
    execFileSync('bash', ['scripts/new-service.sh', ...args], { cwd: root, env: { ...process.env, HOME: root, PUBLIC_IP: '' }, stdio: 'pipe' });
    return readFileSync(join(root, 'k8s', `42-${args[1]}.yaml`), 'utf8');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

test('backend 틀의 매니페스트는 처리하던 요청을 마치고 끝내는 값을 env 에 둔다', () => {
  const manifest = scaffold('backend', 'myworld-fake', '8099');
  const env = manifest.slice(manifest.indexOf('          env:\n'), manifest.indexOf('          resources:\n'));
  assert.match(env, /^ {12}- name: SERVER_SHUTDOWN\n {14}value: "graceful"$/m, manifest);
  assert.match(env, /^ {12}- name: SPRING_LIFECYCLE_TIMEOUT_PER_SHUTDOWN_PHASE\n {14}value: "10s"$/m, manifest);
});
