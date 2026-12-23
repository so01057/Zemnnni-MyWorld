/*
 * owner-gate.mjs 판정 시험. 네트워크 없이 돈다. 파일 목록 시험은 임시 저장소에서 git을 쓴다.
 *   node --test scripts/owner-gate.test.mjs
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { changedFiles, printable, securityOk, sensitive } from './owner-gate.mjs';

const HEAD = 'a'.repeat(40);
const NEW_HEAD = 'b'.repeat(40);
const writers = new Set(['owner-bot']);
const isWriter = (login) => writers.has(login);
const passComment = (sha, author = 'owner-bot') => ({ author, body: `보안 점검 통과: ${sha}\n\n- 비밀값·실데이터: 없음` });
const withComment = (body) => securityOk({ labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [{ author: 'owner-bot', body }], headSha: HEAD, isWriter });
const labeledBy = (actor) => [{ event: 'labeled', label: 'security-ok', actor }];

function gate(files, input) {
  const hits = sensitive(files);
  if (!hits.length) return 'pass';
  return securityOk({ labels: [], labelEvents: [], comments: [], headSha: HEAD, isWriter, ...input }).ok ? 'pass' : 'owner';
}

test('일반 PR은 라벨 없이 통과', () => {
  assert.equal(gate(['apps/myworld-plan/src/App.jsx'], {}), 'pass');
});

test('sensitive PR에 라벨이 없으면 소유자 확인', () => {
  assert.equal(gate(['.github/workflows/verify.yml'], {}), 'owner');
});

test('sensitive PR에 write 권한자가 security-ok와 지금 head의 통과 코멘트를 남기면 통과', () => {
  const r = securityOk({ labels: ['security-ok', 'automerge'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: HEAD, isWriter });
  assert.equal(r.ok, true);
  assert.equal(gate(['k8s/a.yaml'], { labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)] }), 'pass');
});

test('security-ok를 권한 없는 사람이 붙였으면 무시', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('outsider'), comments: [passComment(HEAD)], headSha: HEAD, isWriter });
  assert.equal(r.ok, false);
  assert.match(r.reason, /write 권한자가 아니다/);
});

test('마지막으로 붙인 사람을 본다: 권한자가 붙였다 뗀 뒤 외부 사람이 다시 붙이면 무시', () => {
  const events = [...labeledBy('owner-bot'), { event: 'unlabeled', label: 'security-ok', actor: 'owner-bot' }, ...labeledBy('outsider')];
  assert.equal(securityOk({ labels: ['security-ok'], labelEvents: events, comments: [passComment(HEAD)], headSha: HEAD, isWriter }).ok, false);
});

test('통과 코멘트를 권한 없는 사람이 남겼으면 무시', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD, 'outsider')], headSha: HEAD, isWriter });
  assert.equal(r.ok, false);
});

test('security-ok 뒤 새 push: synchronize 실행은 통과가 아니다', () => {
  const r = securityOk({ labels: ['security-ok'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: NEW_HEAD, isWriter, action: 'synchronize' });
  assert.equal(r.ok, false);
});

test('security-ok 뒤 새 push: 라벨이 남아도 통과 코멘트가 옛 커밋이면 통과가 아니다', () => {
  const r = securityOk({ labels: ['security-ok', 'automerge'], labelEvents: labeledBy('owner-bot'), comments: [passComment(HEAD)], headSha: NEW_HEAD, isWriter, action: 'labeled' });
  assert.equal(r.ok, false);
  assert.match(r.reason, /코멘트가 없다/);
});

test('통과 코멘트만 있고 라벨이 없으면 통과가 아니다', () => {
  assert.equal(securityOk({ labels: [], labelEvents: [], comments: [passComment(HEAD)], headSha: HEAD, isWriter }).ok, false);
});

test('통과 코멘트는 첫 줄이 정확히 "보안 점검 통과: <head SHA>"일 때만 인정', () => {
  assert.equal(withComment(`  보안 점검 통과: ${HEAD}  \r\n- 항목`).ok, true);
  assert.equal(withComment(`\n\n보안 점검 통과: ${HEAD}`).ok, true);
});

test('실패 문구는 인정하지 않는다', () => {
  assert.equal(withComment(`보안 점검 통과 실패: ${HEAD}`).ok, false);
  assert.equal(withComment(`보안 점검 통과 실패\n점검한 커밋: ${HEAD}`).ok, false);
  assert.equal(withComment(`보안 점검 통과 아님: ${HEAD}`).ok, false);
});

test('부분 일치는 인정하지 않는다', () => {
  assert.equal(withComment(`보안 점검 통과: ${HEAD} (일부만)`).ok, false);
  assert.equal(withComment(`## 보안 점검 통과: ${HEAD}`).ok, false);
  assert.equal(withComment(`보안 점검 통과:${HEAD}`).ok, false);
  assert.equal(withComment(`보안 점검: 확인 필요\n보안 점검 통과: ${HEAD}`).ok, false);
});

test('짧은 SHA, 대문자 SHA, 다른 SHA는 인정하지 않는다', () => {
  assert.equal(withComment(`보안 점검 통과: ${HEAD.slice(0, 7)}`).ok, false);
  assert.equal(withComment(`보안 점검 통과: ${HEAD.toUpperCase()}`).ok, false);
  assert.equal(withComment(`보안 점검 통과: ${NEW_HEAD}`).ok, false);
});

/*
 * 아래는 파일 목록 읽기 시험이다. 임시 저장소를 만들어 실제 git으로 돌린다.
 * 커밋은 작업 트리 없이 인덱스로만 만든다. 그래야 Windows 파일 시스템이 못 쓰는 이름(따옴표, 줄바꿈)도 시험한다.
 * 저장소마다 diff.renames=copies를 켜서, 사용자 git 설정이 판정을 바꾸지 못하는지도 함께 본다.
 * 경로와 내용은 모두 지어낸 것이다.
 */
const HERE = dirname(fileURLToPath(import.meta.url));
const GIT_ENV = {
  ...process.env,
  GIT_AUTHOR_NAME: 'gate-test',
  GIT_AUTHOR_EMAIL: 'gate-test@example.invalid',
  GIT_COMMITTER_NAME: 'gate-test',
  GIT_COMMITTER_EMAIL: 'gate-test@example.invalid',
};
const body = (name) => Array.from({ length: 30 }, (_, i) => `${name} line ${i}`).join('\n') + '\n';

const FILTER = 'myworld-gateway/src/main/java/com/example/filter/SampleFilter.java';
const APP_YML = 'myworld-auth/src/main/resources/application.yml';
const BASE_FILES = [
  FILTER,
  APP_YML,
  'k8s/sample/deploy.yaml',
  'k8s/sample/service.yaml',
  'myworld-plan/src/main/resources/db/V1__sample.sql',
  'docs/guide.md',
  'apps/sample/src/App.jsx',
];

function tempRepo(t) {
  const dir = realpathSync.native(mkdtempSync(join(tmpdir(), 'owner-gate-test-')));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const git = (args, input) => execFileSync('git', args, { cwd: dir, env: GIT_ENV, encoding: 'utf8', input }).trim();
  git(['init', '-q']);
  git(['config', 'diff.renames', 'copies']);
  git(['config', 'core.protectNTFS', 'false']);
  mkdirSync(join(dir, 'scripts'));
  mkdirSync(join(dir, '.github'));
  copyFileSync(join(HERE, 'owner-gate.mjs'), join(dir, 'scripts', 'owner-gate.mjs'));
  copyFileSync(join(HERE, '..', '.github', 'CODEOWNERS'), join(dir, '.github', 'CODEOWNERS'));

  const blobOf = (path) => git(['ls-files', '-s', '-z', '--', path]).split('\0')[0].split(/\s/)[1];
  const repo = {
    dir,
    git,
    put(path, content) {
      git(['update-index', '--add', '--cacheinfo', '100644', git(['hash-object', '-w', '--stdin'], content), path]);
    },
    remove(path) {
      git(['update-index', '--force-remove', '--', path]);
    },
    move(from, to, content) {
      if (content === undefined) git(['update-index', '--add', '--cacheinfo', '100644', blobOf(from), to]);
      else repo.put(to, content);
      repo.remove(from);
    },
    moveDir(from, to) {
      const paths = git(['ls-files', '-z', '--', `${from}/`]).split('\0').filter(Boolean);
      for (const p of paths) repo.move(p, `${to}/${p.slice(from.length + 1)}`);
      return paths;
    },
    commit(parent) {
      return git(['commit-tree', git(['write-tree']), ...(parent ? ['-p', parent] : []), '-m', 'test']);
    },
  };
  for (const f of BASE_FILES) repo.put(f, body(f));
  repo.base = repo.commit();
  return repo;
}

/* base 위에 변경 하나를 커밋하고, 임시 저장소에 복사한 owner-gate.mjs를 CLI로 돌린 결과. */
function judge(t, change) {
  const repo = tempRepo(t);
  change(repo);
  const head = repo.commit(repo.base);
  const outFile = join(repo.dir, 'github-output.txt');
  const stdout = execFileSync(process.execPath, [join(repo.dir, 'scripts', 'owner-gate.mjs'), repo.base, head], {
    cwd: repo.dir,
    env: { ...GIT_ENV, GITHUB_OUTPUT: outFile, PR: '', GITHUB_REPOSITORY: '', EVENT_ACTION: '' },
    encoding: 'utf8',
  });
  const outputLines = readFileSync(outFile, 'utf8').split('\n').filter(Boolean);
  const output = Object.fromEntries(outputLines.map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]));
  const files = changedFiles(repo.base, head, repo.dir);
  return {
    repo,
    head,
    stdout,
    output,
    outputLines,
    files,
    hits: sensitive(files).map((h) => h.file).sort(),
    plain: repo.git(['diff', '--name-only', `${repo.base}...${head}`]).split('\n').filter(Boolean),
  };
}

function assertOwner(r, hits) {
  assert.deepEqual(r.hits, [...hits].sort());
  assert.equal(r.output.sensitive, 'true');
  assert.equal(r.output.gate, 'owner');
  assert.match(r.stdout, /자동 머지하지 않는다\./);
  assert.doesNotMatch(r.stdout, /자동 머지 가능/);
}

test('파일 목록: 민감하지 않은 파일만 바꾼 보통 PR은 그대로 자동 머지 가능', (t) => {
  const r = judge(t, (repo) => {
    repo.put('apps/sample/src/App.jsx', body('changed'));
    repo.put('docs/new.md', body('new'));
    repo.move('docs/guide.md', 'docs/how-to/guide.md');
  });
  assert.deepEqual(r.files.sort(), ['apps/sample/src/App.jsx', 'docs/guide.md', 'docs/how-to/guide.md', 'docs/new.md']);
  assert.deepEqual(r.hits, []);
  assert.equal(r.output.sensitive, 'false');
  assert.equal(r.output.gate, 'pass');
  assert.match(r.stdout, /민감한 경로 없음 \(파일 4개\)\. 자동 머지 가능\./);
});

test('파일 목록: 민감한 파일을 삭제만 해도 민감', (t) => {
  assertOwner(judge(t, (repo) => repo.remove(FILTER)), [FILTER]);
});

test('파일 목록: 민감한 파일을 민감하지 않은 곳으로 옮기면 옛 경로로 민감', (t) => {
  const r = judge(t, (repo) => repo.move(FILTER, 'docs/Moved.java.md'));
  assert.deepEqual(r.plain, ['docs/Moved.java.md'], '이름 바꾸기 감지가 켜진 git diff는 옛 경로를 찍지 않는다(막으려는 구멍)');
  assert.deepEqual(r.files.sort(), ['docs/Moved.java.md', FILTER].sort());
  assertOwner(r, [FILTER]);
});

test('파일 목록: 민감하지 않은 파일을 민감한 곳으로 옮기면 새 경로로 민감', (t) => {
  assertOwner(judge(t, (repo) => repo.move('docs/guide.md', 'k8s/guide.md')), ['k8s/guide.md']);
});

test('파일 목록: 민감한 곳에서 민감한 곳으로 옮기면 두 경로 다 민감', (t) => {
  const to = 'myworld-auth/src/main/java/com/example/SampleFilter.java';
  assertOwner(judge(t, (repo) => repo.move(FILTER, to)), [FILTER, to]);
});

test('파일 목록: 같은 폴더에서 이름만 바꿔도 두 경로 다 민감', (t) => {
  const to = FILTER.replace('SampleFilter', 'RenamedFilter');
  const r = judge(t, (repo) => repo.move(FILTER, to));
  assert.deepEqual(r.plain, [to]);
  assertOwner(r, [FILTER, to]);
});

test('파일 목록: 내용을 고치면서 옮겨도 옛 경로로 민감', (t) => {
  const r = judge(t, (repo) => repo.move(APP_YML, 'docs/app.md', `${body(APP_YML)}one more line\n`));
  assert.deepEqual(r.plain, ['docs/app.md']);
  assertOwner(r, [APP_YML]);
});

test('파일 목록: 폴더째 옮기면 그 안의 옛 경로가 모두 민감', (t) => {
  const r = judge(t, (repo) => repo.moveDir('k8s/sample', 'docs/sample'));
  assert.deepEqual(r.plain.sort(), ['docs/sample/deploy.yaml', 'docs/sample/service.yaml']);
  assertOwner(r, ['k8s/sample/deploy.yaml', 'k8s/sample/service.yaml']);
});

test('파일 목록: 민감한 파일을 고치고 다른 곳에 복사해도(복사 감지 설정) 민감', (t) => {
  const r = judge(t, (repo) => {
    repo.put('docs/Copied.java.md', body(FILTER));
    repo.put(FILTER, `${body(FILTER)}one more line\n`);
  });
  assertOwner(r, [FILTER]);
});

test('파일 목록: 공백·한글·따옴표가 든 경로를 그대로 읽는다', (t) => {
  const names = ['k8s/한글 설정.yaml', 'k8s/it\'s "quoted".yaml', 'myworld-gateway/새 폴더/a b.txt'];
  const r = judge(t, (repo) => {
    for (const n of names) repo.put(n, body(n));
    repo.move(FILTER, 'docs/옮긴 "필터".md');
  });
  assert.ok(r.plain.some((l) => l.startsWith('"')), 'git은 -z 없이 이런 경로를 따옴표로 감싸 찍는다');
  assert.ok(r.files.includes('docs/옮긴 "필터".md'));
  assertOwner(r, [...names, FILTER]);
  for (const n of names) assert.ok(r.stdout.includes(`  ${n}  ←`));
});

test('파일 목록: 줄바꿈이 든 경로도 민감하고, GITHUB_OUTPUT에 줄을 끼워 넣지 못한다', (t) => {
  const evil = 'k8s/a\ngate=pass\nsensitive=false\n.yaml';
  const r = judge(t, (repo) => {
    repo.put(evil, body('evil'));
    repo.put('docs/a\nb/query.sql', body('sql'));
  });
  assert.deepEqual(r.hits, ['docs/a\nb/query.sql', evil].sort());
  assert.deepEqual(r.outputLines.map((l) => l.slice(0, l.indexOf('='))), ['sensitive', 'security_ok', 'gate', 'files']);
  assert.equal(r.output.sensitive, 'true');
  assert.equal(r.output.gate, 'owner');
  assert.ok(r.output.files.includes('k8s/a\\x0agate=pass\\x0asensitive=false\\x0a.yaml'));
  assert.equal(r.stdout.split('\n').filter((l) => /^(gate|sensitive)=/.test(l)).length, 0);
});

test('파일 목록: git이 실패하면 판정을 내지 않고 실패한다', (t) => {
  const repo = tempRepo(t);
  const outFile = join(repo.dir, 'github-output.txt');
  const run = spawnSync(process.execPath, [join(repo.dir, 'scripts', 'owner-gate.mjs'), '0'.repeat(40), repo.base], {
    cwd: repo.dir,
    env: { ...GIT_ENV, GITHUB_OUTPUT: outFile, PR: '', GITHUB_REPOSITORY: '' },
    encoding: 'utf8',
  });
  assert.notEqual(run.status, 0);
  assert.doesNotMatch(run.stdout, /자동 머지 가능/);
  assert.equal(existsSync(outFile), false);
  assert.throws(() => changedFiles('0'.repeat(40), repo.base, repo.dir));
});

test('검증 스크립트는 민감한 경로다', () => {
  const files = ['scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/verify-reuse.mjs', 'scripts/owner-gate.mjs', 'scripts/owner-gate.test.mjs'];
  assert.deepEqual(sensitive(files).map((h) => h.file), files);
  assert.deepEqual(sensitive(['scripts/e2e-smoke.mjs', 'docs/scripts/verify.sh']), []);
});

test('printable은 제어 문자만 바꾼다', () => {
  assert.equal(printable('k8s/한글 "a".yaml'), 'k8s/한글 "a".yaml');
  assert.equal(printable('a\r\nb\tc\x7f'), 'a\\x0d\\x0ab\\x09c\\x7f');
});
