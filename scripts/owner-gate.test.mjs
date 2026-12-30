/*
 * owner-gate.mjs 판정 시험. 네트워크 없이 돈다. 파일 목록과 머지 결과 시험은 임시 저장소에서 git을 쓴다.
 *   node --test scripts/owner-gate.test.mjs
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { tmpdir } from 'node:os';
import { delimiter, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { changedFiles, mergeResult, printable, securityOk, sensitive } from './owner-gate.mjs';
import { makeRepo } from './verify-testrepo.mjs';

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

/*
 * 아래는 머지 결과로 판정하는지 보는 시험이다. verify-testrepo.mjs 의 임시 저장소(main 에 SEED 한 커밋, 작업 브랜치 pr)에서
 * 실제 git merge 로 이력을 만든다. 민감한 파일은 SEED 의 myworld-gateway/ 아래 것을 쓴다.
 */
const GATEWAY = 'myworld-gateway/src/main/java/JwtFilter.java';

function inRepo(fn) {
  const repo = makeRepo();
  try {
    return fn(repo);
  } finally {
    repo.cleanup();
  }
}

/* 임시 저장소에 owner-gate.mjs 와 CODEOWNERS 를 복사해(커밋하지 않는다) CLI 로 돌린 결과 */
function cli(repo, base, head) {
  mkdirSync(join(repo.dir, 'scripts'), { recursive: true });
  mkdirSync(join(repo.dir, '.github'), { recursive: true });
  copyFileSync(join(HERE, 'owner-gate.mjs'), join(repo.dir, 'scripts', 'owner-gate.mjs'));
  copyFileSync(join(HERE, '..', '.github', 'CODEOWNERS'), join(repo.dir, '.github', 'CODEOWNERS'));
  const outFile = join(repo.dir, 'github-output.txt');
  const run = spawnSync(process.execPath, [join(repo.dir, 'scripts', 'owner-gate.mjs'), base, head], {
    cwd: repo.dir,
    env: { ...GIT_ENV, GITHUB_OUTPUT: outFile, PR: '', GITHUB_REPOSITORY: '', EVENT_ACTION: '' },
    encoding: 'utf8',
  });
  const lines = existsSync(outFile) ? readFileSync(outFile, 'utf8').split('\n').filter(Boolean) : null;
  return { ...run, output: lines && Object.fromEntries(lines.map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)])) };
}

/* 커밋 날짜를 고정한다. git diff base...head 가 merge base 가운데 무엇을 고르는지가 날짜에 달려 있어, 재현을 한쪽으로 못박는다 */
function at(day, fn) {
  const keep = { a: process.env.GIT_AUTHOR_DATE, c: process.env.GIT_COMMITTER_DATE };
  process.env.GIT_AUTHOR_DATE = process.env.GIT_COMMITTER_DATE = `2026-01-${String(day).padStart(2, '0')}T00:00:00Z`;
  try {
    return fn();
  } finally {
    for (const [k, v] of [['GIT_AUTHOR_DATE', keep.a], ['GIT_COMMITTER_DATE', keep.c]]) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
  }
}

/*
 * 교차 merge: main 의 조상 P(문서)와 Hb(민감한 파일을 고침)는 서로 조상이 아니다. main 은 둘을 합친 커밋이고,
 * pr 도 둘을 따로 합친 커밋이다. → { main, head, p, hb }
 *   revert: 'commit' = pr 쪽이 합친 뒤 다음 커밋에서 Hb 의 변경을 옛 내용으로 되돌린다
 *           'merge'  = 합치는 커밋 안에서 되돌린다(되돌리는 커밋이 따로 없다)
 *           false    = 되돌리지 않고 문서만 더한다
 *   hbFirst: Hb 의 커밋 날짜가 P 보다 오래됐는지. git diff base...head 가 고르는 merge base 가 달라진다
 */
function crissCross(repo, { revert, hbFirst = true }) {
  repo.git('checkout', '-q', '-b', 'p', 'main');
  repo.write('docs/p.md', 'p\n');
  const p = at(hbFirst ? 3 : 2, () => repo.commit('P'));
  repo.git('checkout', '-q', '-b', 'hb', 'main');
  repo.write(GATEWAY, 'hardened\n');
  const hb = at(hbFirst ? 2 : 3, () => repo.commit('Hb'));
  repo.git('checkout', '-q', 'main');
  at(4, () => repo.git('merge', '-q', '--no-ff', '-m', 'main: P + Hb', p, hb));
  const main = repo.git('rev-parse', 'HEAD');
  repo.git('checkout', '-q', '-B', 'pr', p);
  let head;
  if (revert === 'merge') {
    repo.git('merge', '-q', '--no-ff', '--no-commit', hb);
    repo.git('checkout', '-q', p, '--', GATEWAY);
    head = at(5, () => repo.commit('pr: P + Hb, Hb 를 되돌림'));
  } else {
    at(5, () => repo.git('merge', '-q', '--no-ff', '-m', 'pr: P + Hb', hb));
    if (revert) repo.git('checkout', '-q', p, '--', GATEWAY);
    else repo.write('docs/pr.md', 'pr\n');
    head = at(6, () => repo.commit(revert ? 'revert Hb' : 'docs'));
  }
  assert.equal(repo.git('merge-base', '--all', head, main).split('\n').length, 2, 'merge base 가 둘이다');
  return { main, head, p, hb };
}

/* 교차 merge 로 되돌리는 세 모양. 셋 다 머지 결과가 main 의 민감한 파일을 옛 내용으로 되돌리고, 셋 다 민감으로 잡혀야 한다 */
for (const [name, opts, threeDotEmpty] of [
  ['다음 커밋에서 되돌림, Hb 가 P 보다 오래됨', { revert: 'commit', hbFirst: true }, true],
  ['다음 커밋에서 되돌림, P 가 Hb 보다 오래됨', { revert: 'commit', hbFirst: false }, false],
  ['합치는 커밋 안에서 되돌림', { revert: 'merge', hbFirst: true }, true],
]) {
  test(`머지 결과: 교차 merge 로 민감한 파일을 옛 내용으로 되돌리는 head 는 민감 (${name})`, () => inRepo((repo) => {
    const { main, head, p } = crissCross(repo, opts);
    const threeDot = repo.git('diff', '--no-renames', '--name-only', `${main}...${head}`);
    if (threeDotEmpty) assert.equal(threeDot, '', 'git diff base...head 는 merge base 로 P 를 골라 바뀐 파일이 없다고 한다(막으려는 구멍)');
    else assert.ok(threeDot.split('\n').includes(GATEWAY), '이 날짜 순서에서는 git diff base...head 도 잡는다');
    const before = repo.git('status', '--porcelain');
    const merged = mergeResult(main, head, repo.dir);
    assert.deepEqual(merged.merged, [GATEWAY], '머지하면 main 에서 바뀌는 파일');
    assert.equal(merged.bases.length, 2);
    assert.deepEqual(sensitive(merged.files).map((h) => h.file), [GATEWAY]);
    assert.equal(repo.git('show', `${merged.tree}:${GATEWAY}`), repo.git('show', `${p}:${GATEWAY}`), '머지 결과가 main 의 파일을 옛 내용으로 되돌린다');
    assert.deepEqual([repo.git('status', '--porcelain'), repo.git('rev-parse', 'HEAD')], [before, head], '작업 폴더와 HEAD 를 건드리지 않는다');
    const r = cli(repo, main, head);
    assert.equal(r.status, 0);
    assert.equal(r.output.sensitive, 'true');
    assert.equal(r.output.gate, 'owner');
    assert.ok(r.stdout.includes(`  ${GATEWAY}  ←`));
    assert.doesNotMatch(r.stdout, /자동 머지 가능/);
  }));
}

/*
 * 과하게 잡는 경우(받아들인다). 교차 merge 인 head 는 문서만 더했어도 민감이다.
 * 머지 결과로는 문서 하나만 바뀌지만, merge base P 부터 head 까지에는 Hb 가 고친 민감한 파일이 들어 있다(head 가 Hb 를 따로 합쳤으므로).
 * main 의 옛 게이트(git diff base...head)는 날짜에 따라 P 를 고르면 민감, Hb 를 고르면 민감 아님이었다. 이제는 늘 민감이다.
 */
test('합집합: 교차 merge 에 문서만 더한 head 도 민감으로 잡는다 (다른 merge base 쪽에서 온 변경이 head 의 변경으로 읽힌다, 과하게 잡는 쪽)', () => inRepo((repo) => {
  const { main, head } = crissCross(repo, { revert: false });
  const merged = mergeResult(main, head, repo.dir);
  assert.deepEqual(merged.merged, ['docs/pr.md'], '머지하면 main 에서 바뀌는 것은 문서 하나다');
  assert.ok(merged.ranged.includes(GATEWAY), 'merge base P 부터 head 까지에는 Hb 의 민감한 파일이 있다');
  const threeDot = repo.git('diff', '--no-renames', '--name-only', `${main}...${head}`).split('\n');
  assert.ok(threeDot.includes(GATEWAY), '이 날짜 순서에서는 옛 게이트(git diff base...head)도 민감으로 봤다');
  const r = cli(repo, main, head);
  assert.equal(r.output.sensitive, 'true');
  assert.equal(r.output.gate, 'owner');
}));

test('머지 결과: 뒤처진 보통 PR은 main 쪽 민감한 변경 때문에 민감으로 잡히지 않는다', () => inRepo((repo) => {
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('docs');
  repo.git('checkout', '-q', 'main');
  repo.write(GATEWAY, 'hardened\n');
  repo.write('k8s/sample/deploy.yaml', 'kind: Sample\n');
  const main = repo.commit('main: sensitive');
  const twoDot = repo.git('diff', '--no-renames', '--name-only', main, head).split('\n');
  assert.ok(twoDot.includes(GATEWAY), 'main 끝과 head 를 그대로 견주면 main 쪽 변경이 섞인다');
  assert.deepEqual(changedFiles(main, head, repo.dir), ['docs/pr.md']);
  const r = cli(repo, main, head);
  assert.equal(r.output.sensitive, 'false');
  assert.equal(r.output.gate, 'pass');
}));

test('머지 결과: 뒤처진 PR이 민감한 파일을 고치면 그 파일만 민감', () => inRepo((repo) => {
  repo.write(GATEWAY, 'weakened\n');
  const head = repo.commit('pr: sensitive');
  repo.git('checkout', '-q', 'main');
  repo.write('k8s/sample/deploy.yaml', 'kind: Sample\n');
  const main = repo.commit('main: k8s');
  assert.deepEqual(changedFiles(main, head, repo.dir), [GATEWAY]);
  assert.equal(cli(repo, main, head).output.gate, 'owner');
}));

test('머지 결과: main 을 PR 브랜치에 merge 하면서 민감한 파일을 되돌리면 민감, 깨끗이 merge 하면 아니다', () => inRepo((repo) => {
  repo.write('docs/pr.md', 'pr\n');
  repo.commit('docs');
  repo.git('checkout', '-q', 'main');
  repo.write(GATEWAY, 'hardened\n');
  const main = repo.commit('main: sensitive');
  repo.git('checkout', '-q', 'pr');
  repo.git('merge', '-q', '--no-ff', '-m', 'pr: merge main', main);
  const clean = repo.git('rev-parse', 'HEAD');
  assert.deepEqual(changedFiles(main, clean, repo.dir), ['docs/pr.md']);
  repo.git('checkout', '-q', 'HEAD~1', '--', GATEWAY);
  const evil = repo.commit('revert main');
  assert.deepEqual(changedFiles(main, evil, repo.dir).sort(), ['docs/pr.md', GATEWAY].sort());
  assert.equal(cli(repo, main, evil).output.gate, 'owner');
}));

/*
 * main1 이 민감한 파일을 X 로 고쳤고, head 는 그 전에서 갈라져 같은 X 와 문서를 따로(조상으로 공유하지 않고) 담는다.
 * 머지 결과만 보면 main1 에서 바뀌는 것은 문서뿐이다. 그런데 판정 뒤 main2 가 X 를 되돌리면, head 를 머지할 때 X 가 다시 들어간다.
 * 점검을 거친 되돌리기를 판정 없이 뒤집는 길이라, head 가 스스로 고친 파일(merge base 부터 head 까지)도 함께 본다.
 */
test('합집합: main 에 이미 들어간 것과 똑같은 민감한 변경을 담은 head 는 민감 (main 이 그 변경을 되돌리면 다시 들어간다)', () => inRepo((repo) => {
  const old = repo.git('show', `main:${GATEWAY}`);
  repo.write(GATEWAY, 'weakened\n');
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('pr: same change');
  repo.git('checkout', '-q', 'main');
  repo.write(GATEWAY, 'weakened\n');
  const main1 = repo.commit('main1: same change');
  const judged = mergeResult(main1, head, repo.dir);
  assert.deepEqual(judged.merged, ['docs/pr.md'], '머지 결과만 보면 민감한 파일이 없다(막으려는 틈)');
  assert.deepEqual(judged.files.sort(), ['docs/pr.md', GATEWAY].sort());
  assert.deepEqual(repo.git('diff', '--no-renames', '--name-only', `${main1}...${head}`).split('\n').sort(), ['docs/pr.md', GATEWAY].sort(), '옛 게이트도 민감으로 봤다');
  const r1 = cli(repo, main1, head);
  assert.equal(r1.output.sensitive, 'true');
  assert.equal(r1.output.gate, 'owner');
  repo.write(GATEWAY, `${old}\n`);
  const main2 = repo.commit('main2: revert');
  const after = mergeResult(main2, head, repo.dir);
  assert.equal(repo.git('show', `${after.tree}:${GATEWAY}`), 'weakened', 'main2 에 head 를 머지하면 되돌린 변경이 다시 들어간다');
  assert.equal(cli(repo, main2, head).output.gate, 'owner');
}));

test('합집합: 옛 기준(git diff base...head)이 민감으로 보는 것은 모두 민감이다', () => inRepo((repo) => {
  /* head 가 민감한 파일을 고쳤다가 main 과 같은 내용으로 맞춘 경우 등, 머지 결과에는 없지만 base...head 에는 있는 파일 */
  repo.write('k8s/sample/deploy.yaml', 'kind: Sample\n');
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('pr: k8s');
  repo.git('checkout', '-q', 'main');
  repo.write('k8s/sample/deploy.yaml', 'kind: Sample\n');
  repo.write(GATEWAY, 'hardened\n');
  const main = repo.commit('main: same k8s + gateway');
  const threeDot = repo.git('diff', '--no-renames', '--name-only', `${main}...${head}`).split('\n');
  const merged = mergeResult(main, head, repo.dir);
  for (const f of threeDot) assert.ok(merged.files.includes(f), f);
  assert.deepEqual(sensitive(merged.files).map((h) => h.file), ['k8s/sample/deploy.yaml'], 'main 쪽 gateway 변경은 잡지 않는다');
}));

/* 얕은 clone 은 이력이 잘려 merge base 와 머지 결과가 실제와 다를 수 있다. 커밋이 다 있어 보여도 판정하지 않는다 */
test('얕은 clone 에서는 판정을 내지 않고 실패한다 (base 와 head 가 다 있어도)', (t) => inRepo((repo) => {
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('pr: docs');
  const main = repo.git('rev-parse', 'main');
  repo.git('checkout', '-q', 'main');
  repo.write('docs/later.md', 'later\n');
  repo.commit('main: later');
  const dir = realpathSync.native(mkdtempSync(join(tmpdir(), 'owner-gate-shallow-')));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  execFileSync('git', ['clone', '-q', '--depth', '2', '--no-single-branch', pathToFileURL(repo.dir).href, dir], { env: GIT_ENV });
  const shallow = { dir, git: (...args) => execFileSync('git', args, { cwd: dir, env: GIT_ENV, encoding: 'utf8' }).trim() };
  assert.equal(shallow.git('rev-parse', '--is-shallow-repository'), 'true');
  assert.equal(shallow.git('merge-tree', '--write-tree', main, head).length, 40, '커밋은 다 있어, 얕은지 보지 않으면 판정이 난다');
  assert.throws(() => mergeResult(main, head, dir), /얕은 clone/);
  const r = cli(shallow, main, head);
  assert.equal(r.status, 1);
  assert.equal(r.output, null, 'GITHUB_OUTPUT 을 쓰지 않는다');
  assert.match(r.stderr, /판정 실패: 얕은 clone/);
  assert.doesNotMatch(r.stdout + r.stderr, /자동 머지 가능/);
}));

/*
 * 워크플로 정적 확인. gate 단계가 실패해도(충돌하는 push 등) 새 push 면 security-ok 와 automerge 를 떼야 한다.
 * 떼는 단계가 gate 의 성공에 묶여 있으면, 충돌하는 커밋을 push 한 PR에 옛 커밋의 보안 점검 통과 라벨이 남는다.
 */
test('verify.yml: gate 가 실패해도 새 push 면 security-ok·automerge 를 떼고, 권한은 그대로다', () => {
  const yml = readFileSync(join(HERE, '..', '.github', 'workflows', 'verify.yml'), 'utf8').replace(/\r\n/g, '\n');
  const job = yml.slice(yml.indexOf('\n  owner-gate:\n'), yml.indexOf('\n  automerge:\n'));
  const steps = job.split(/\n      - /).slice(1);
  const reset = steps.find((st) => st.startsWith('name: Reset security check after push'));
  const gate = steps.findIndex((st) => st.startsWith('id: gate'));
  assert.ok(reset && gate >= 0);
  assert.ok(steps.indexOf(reset) > gate, '떼는 단계는 gate 뒤에 있다');
  const cond = reset.match(/\n        if: (.+)\n/)[1];
  assert.equal(cond, "always() && github.event.action == 'synchronize' && (steps.gate.outputs.sensitive == 'true' || steps.gate.outcome != 'success')");
  for (const label of ['security-ok', 'automerge']) assert.ok(reset.includes(label));
  assert.match(job, /\n    permissions:\n      contents: read\n      pull-requests: write\n      issues: write\n    outputs:/);
  /* 다른 단계는 always() 로 돌지 않는다: gate 가 실패하면 needs-owner 표시와 뒤 단계는 돌지 않고 job 이 실패한다 */
  assert.equal(steps.filter((st) => /\n        if: .*always\(\)/.test(st)).length, 1);
  const merge = yml.slice(yml.indexOf('\n  automerge:\n'));
  assert.match(merge, /needs\.owner-gate\.result == 'success' &&/);
  assert.match(merge, /needs\.owner-gate\.outputs\.gate == 'pass'/);
});

test('머지 결과: 충돌하는 PR은 판정을 내지 않고 실패한다', () => inRepo((repo) => {
  repo.write(GATEWAY, 'pr side\n');
  const head = repo.commit('pr');
  repo.git('checkout', '-q', 'main');
  repo.write(GATEWAY, 'main side\n');
  const main = repo.commit('main');
  assert.throws(() => mergeResult(main, head, repo.dir), /충돌한다: myworld-gateway\/src\/main\/java\/JwtFilter\.java/);
  const r = cli(repo, main, head);
  assert.equal(r.status, 1);
  assert.equal(r.output, null, 'GITHUB_OUTPUT 을 쓰지 않는다');
  assert.match(r.stderr, /판정 실패: .*충돌한다/);
  assert.match(r.stderr, /자동 머지하지 않는다\./);
  assert.doesNotMatch(r.stdout + r.stderr, /자동 머지 가능|gate=pass/);
}));

test('머지 결과: 민감하지 않은 파일끼리 충돌해도 실패한다', () => inRepo((repo) => {
  repo.write('docs/README.md', 'pr side\n');
  const head = repo.commit('pr');
  repo.git('checkout', '-q', 'main');
  repo.write('docs/README.md', 'main side\n');
  const main = repo.commit('main');
  const r = cli(repo, main, head);
  assert.equal(r.status, 1);
  assert.equal(r.output, null);
}));

test('머지 결과: 공통 조상이 없거나 base 가 옵션처럼 생겼으면 실패한다', () => inRepo((repo) => {
  const main = repo.git('rev-parse', 'main');
  repo.git('checkout', '-q', '--orphan', 'lone');
  repo.write('docs/lone.md', 'lone\n');
  const lone = repo.commit('lone');
  assert.throws(() => mergeResult(main, lone, repo.dir), /머지 결과를 만들지 못했다/);
  assert.equal(cli(repo, main, lone).status, 1);
  assert.throws(() => mergeResult('--output=x', lone, repo.dir));
  assert.equal(existsSync(join(repo.dir, 'x')), false);
}));

test('경로는 대소문자를 가리지 않고 견준다', () => {
  const files = [
    '.GitHub/workflows/verify.yml',
    'K8S/sample/deploy.yaml',
    'k8s/Sample/Deploy.YAML',
    'MyWorld-Gateway/src/Sample.java',
    'myworld-auth/src/main/resources/Application.YML',
    'myworld-plan/src/main/resources/DB/V1__sample.txt',
    'docs/Query.SQL',
    'Scripts/Owner-Gate.mjs',
    'scripts/VERIFY.SH',
    '.Claude/Settings.json',
  ];
  assert.deepEqual(sensitive(files).map((h) => h.file), files);
  assert.deepEqual(sensitive(['Docs/Guide.md', 'apps/Sample/src/App.JSX', 'docs/k8s.md', 'docs/sqlite.md']), []);
});

test('파일 목록: 대소문자만 다른 민감한 경로를 더한 PR도 민감', (t) => {
  assertOwner(judge(t, (repo) => repo.put('K8S/sample/extra.yaml', body('extra'))), ['K8S/sample/extra.yaml']);
});

test('검증 스크립트와 그 시험, 운영을 막는 가드는 민감한 경로다', () => {
  const files = [
    'scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/verify-reuse.mjs', 'scripts/owner-gate.mjs', 'scripts/owner-gate.test.mjs',
    'scripts/verify-scope.test.mjs', 'scripts/verify-reuse.test.mjs', 'scripts/verify-testrepo.mjs',
    'scripts/e2e-prod-guard.mjs', 'scripts/k8s-local-guard.mjs', 'eslint.config.mjs', 'scripts/lint-hooks.mjs', 'scripts/lint-hooks.test.mjs',
  ];
  assert.deepEqual(sensitive(files).map((h) => h.file), files);
});

test('받아쓰기 서버도 민감한 경로다', () => {
  const files = ['myworld-stt/Dockerfile', 'myworld-stt/sample/a.txt', 'MyWorld-STT/entrypoint.sh'];
  assert.deepEqual(sensitive(files).map((h) => h.file), files);
  assert.deepEqual(sensitive(['docs/myworld-stt/a.md', 'myworld-stt-sample/a.txt']), []);
});

test('기능 PR이 자주 고치는 스크립트는 민감한 경로가 아니다', () => {
  const files = [
    'scripts/e2e-smoke.mjs', 'scripts/e2e-screens.mjs', 'scripts/dev-stack.sh', 'scripts/lint-conventions.mjs', 'scripts/lint-baseline.json',
    'scripts/lint/project-rules.mjs', 'package.json', 'docs/scripts/verify.sh',
  ];
  assert.deepEqual(sensitive(files), []);
});

test('printable은 제어 문자만 바꾼다', () => {
  assert.equal(printable('k8s/한글 "a".yaml'), 'k8s/한글 "a".yaml');
  assert.equal(printable('a\r\nb\tc\x7f'), 'a\\x0d\\x0ab\\x09c\\x7f');
});

/*
 * 아래는 verify.yml 의 run 블록을 파일에서 꺼내 bash 로 그대로 돌리는 시험이다. gh 는 정해 둔 답을 내고 부른 인자를 적는 가짜다.
 */
const workflow = () => readFileSync(join(HERE, '..', '.github', 'workflows', 'verify.yml'), 'utf8').replace(/\r\n/g, '\n');
const jobText = (name) => workflow().split(/\n(?=  [a-z-]+:\n)/).find((j) => j.startsWith(`  ${name}:\n`));

function runBlock(job, step) {
  const text = jobText(job).split(/\n(?=      - )/).find((st) => st.includes(`name: ${step}\n`));
  const body = text.slice(text.indexOf('\n        run: |\n') + '\n        run: |\n'.length).split('\n');
  const end = body.findIndex((l) => l.trim() && !l.startsWith('          '));
  return body.slice(0, end < 0 ? undefined : end).map((l) => l.slice(10)).join('\n');
}

const FAKE_GH = `#!/usr/bin/env bash
printf '%s\n' "$*" | tr '\n' ' ' >> "$FAKE_DIR/calls"; echo >> "$FAKE_DIR/calls"
case "$1 $2" in
  "api graphql") [ -n "$FAKE_NOW" ] || exit 1; printf '%s\n' "$FAKE_NOW" ;;
  "api "*/labels) [ "$FAKE_LABELS" != fail ] || exit 1; printf '%s\n' $FAKE_LABELS ;;
  "pr comment") while [ $# -gt 0 ]; do [ "$1" = --body-file ] && cat "$2" > "$FAKE_DIR/comment"; shift; done; exit "$FAKE_COMMENT_EXIT" ;;
  "pr merge") exit "$FAKE_MERGE_EXIT" ;;
  *) exit 9 ;;
esac
`;

const BASE_SHA = 'c'.repeat(40);
const NEW_BASE = 'd'.repeat(40);

/* automerge job 의 Merge 단계를 돌린다. judged 는 앞 job 의 출력, now 는 머지 직전에 읽은 PR의 지금 값 → { status, merges, comment, log } */
function mergeStep({ judged = {}, now = {}, labels = 'automerge security-ok', mergeExit = 0, commentExit = 0 } = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'automerge-test-'));
  try {
    writeFileSync(join(dir, 'gh'), FAKE_GH);
    chmodSync(join(dir, 'gh'), 0o755);
    const cur = now && { state: 'OPEN', head: HEAD, base: BASE_SHA, ref: 'main', ...now };
    const run = spawnSync('bash', ['-e', '-c', runBlock('automerge', 'Merge')], {
      cwd: dir,
      encoding: 'utf8',
      env: {
        ...process.env, PATH: `${dir}${delimiter}${process.env.PATH}`, RUNNER_TEMP: '.', GITHUB_REPOSITORY: 'sample/repo', PR: '7',
        JUDGED_REF: 'main', JUDGED_HEAD: HEAD, JUDGED_BASE: BASE_SHA, VERIFIED_BASE: BASE_SHA, AUTOPOST_BASE: BASE_SHA, ...judged,
        FAKE_DIR: '.', FAKE_LABELS: labels, FAKE_NOW: cur ? `${cur.state} ${cur.head} ${cur.base} ${cur.ref}` : '',
        FAKE_MERGE_EXIT: String(mergeExit), FAKE_COMMENT_EXIT: String(commentExit),
      },
    });
    const calls = existsSync(join(dir, 'calls')) ? readFileSync(join(dir, 'calls'), 'utf8').split('\n').map((l) => l.trim()).filter(Boolean) : [];
    const comment = existsSync(join(dir, 'comment')) ? readFileSync(join(dir, 'comment'), 'utf8') : null;
    return { status: run.status, merges: calls.filter((c) => c.startsWith('pr merge')), calls, comment, log: run.stdout + run.stderr };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

function assertStopped(r, why) {
  assert.deepEqual(r.merges, [], r.log);
  assert.equal(r.status, 1, r.log);
  assert.match(r.log, /::error::머지하지 않았다/);
  assert.match(r.log, why);
  assert.match(r.comment, why, 'PR에 까닭을 남긴다');
  assert.match(r.comment, /라벨을 뗐다 다시 붙이면/, '다시 판정받는 법을 남긴다');
}

test('automerge: 판정한 base 와 head 가 그대로면 판정한 head 로 머지한다', () => {
  const r = mergeStep();
  assert.equal(r.status, 0, r.log);
  assert.deepEqual(r.merges, [`pr merge 7 --repo sample/repo --merge --match-head-commit ${HEAD}`]);
  assert.equal(r.comment, null);
  assert.match(r.calls.at(-2), /^api graphql /, '확인 바로 다음이 머지다');
});

test('automerge: 판정한 뒤 main 이 움직였으면 머지하지 않는다', () => {
  assertStopped(mergeStep({ now: { base: NEW_BASE } }), /main 브랜치가 움직였다/);
});

test('automerge: owner-gate, verify, autopost-changes 가운데 하나라도 다른 base 를 봤으면 머지하지 않는다', () => {
  for (const key of ['JUDGED_BASE', 'VERIFIED_BASE', 'AUTOPOST_BASE']) assertStopped(mergeStep({ judged: { [key]: NEW_BASE } }), /움직였다/);
});

test('automerge: 판정한 뒤 head 가 바뀌었으면 머지하지 않는다', () => {
  assertStopped(mergeStep({ now: { head: NEW_HEAD } }), /head 가 바뀌었다/);
});

test('automerge: 판정한 뒤 PR의 base 브랜치 이름이 바뀌었으면 커밋이 같아도 머지하지 않는다', () => {
  assertStopped(mergeStep({ now: { ref: 'release' } }), /base 브랜치가 바뀌었다/);
});

test('automerge: 판정한 값이나 지금 값을 읽지 못하면 머지하지 않는다', () => {
  for (const key of ['JUDGED_REF', 'JUDGED_HEAD', 'JUDGED_BASE', 'VERIFIED_BASE', 'AUTOPOST_BASE']) assertStopped(mergeStep({ judged: { [key]: '' } }), /읽지 못했다/);
  assertStopped(mergeStep({ now: null }), /PR 상태를 읽지 못했다/);
  assertStopped(mergeStep({ now: { state: 'null' } }), /PR 상태를 읽지 못했다/);
  assertStopped(mergeStep({ now: { base: 'null' } }), /움직였다/);
  assertStopped(mergeStep({ labels: 'fail' }), /라벨을 읽지 못했다/);
});

test('automerge: 라벨이 없거나 이미 닫힌 PR이면 머지하지 않고 조용히 끝난다', () => {
  for (const opts of [{ labels: 'security-ok automerge-later' }, { now: { state: 'MERGED' } }, { now: { state: 'CLOSED' } }]) {
    const r = mergeStep(opts);
    assert.deepEqual([r.status, r.merges, r.comment], [0, [], null], r.log);
  }
});

test('automerge: GitHub 가 머지를 거절하거나 코멘트를 남기지 못해도 실패로 끝난다', () => {
  const refused = mergeStep({ mergeExit: 1 });
  assert.equal(refused.status, 1);
  assert.equal(refused.merges.length, 1, '다시 시도하지 않는다');
  assert.match(refused.comment, /받아들이지 않았다/);
  const mute = mergeStep({ now: { base: NEW_BASE }, commentExit: 1 });
  assert.deepEqual([mute.status, mute.merges], [1, []]);
});

/* owner-gate job 의 base 단계를 임시 원격과 clone 에서 돌려 판정한 값을 읽고, 그 값으로 판정과 머지 단계를 이어 돌린다 */
function judgedValues(origin, head) {
  const dir = mkdtempSync(join(tmpdir(), 'owner-gate-base-'));
  try {
    execFileSync('git', ['clone', '-q', origin.dir, join(dir, 'clone')], { stdio: 'ignore' });
    const env = { ...process.env, GITHUB_OUTPUT: '../output', RUNNER_TEMP: '..', BASE_REF: 'main', HEAD_SHA: head };
    const run = spawnSync('bash', ['-e', '-c', runBlock('owner-gate', 'Check out gate from base')], { cwd: join(dir, 'clone'), env, encoding: 'utf8' });
    assert.equal(run.status, 0, run.stderr);
    return Object.fromEntries(readFileSync(join(dir, 'output'), 'utf8').trim().split('\n').map((l) => l.split('=')));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('owner-gate: 이름이 겹치는 다른 ref 가 있어도 원격 브랜치의 끝으로 판정하고, 판정한 값을 출력한다', () => inRepo((repo) => {
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('pr');
  repo.git('tag', 'origin/main', 'main');
  repo.git('checkout', '-q', 'main');
  repo.write('docs/new.md', 'new\n');
  const main = repo.commit('main 이 나아감');
  assert.deepEqual(judgedValues(repo, head), { ref: 'main', sha: main, head });
}));

test('main 이 나아가면 머지하지 않고, 같은 head 를 다시 판정하면 새 main 기준의 결과가 나온다', () => inRepo((repo) => {
  const before = repo.git('show', `main:${GATEWAY}`);
  repo.write(GATEWAY, 'hardened\n');
  const other = repo.commit('다른 PR의 변경');
  repo.write(GATEWAY, `${before}\n`);
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('이 PR의 변경');
  const first = judgedValues(repo, head);
  assert.equal(cli(repo, first.sha, first.head).output.gate, 'pass');

  for (const f of ['scripts', '.github', 'github-output.txt']) rmSync(join(repo.dir, f), { recursive: true, force: true });
  repo.git('checkout', '-q', 'main');
  repo.git('merge', '-q', '--no-ff', '-m', '다른 PR 머지', other);
  const now = repo.git('rev-parse', 'HEAD');
  const judged = { JUDGED_REF: first.ref, JUDGED_HEAD: first.head, JUDGED_BASE: first.sha, VERIFIED_BASE: first.sha, AUTOPOST_BASE: first.sha };
  assertStopped(mergeStep({ judged, now: { head, base: now } }), /main 브랜치가 움직였다/);

  const again = judgedValues(repo, head);
  assert.equal(again.sha, now);
  const r = cli(repo, again.sha, again.head);
  assert.equal(r.output.sensitive, 'true');
  assert.equal(r.output.gate, 'owner');
}));

test('verify.yml: automerge 는 앞 job 의 출력과만 견주고, 권한이 그대로이며, PR 쪽 코드를 돌리지 않는다', () => {
  const merge = jobText('automerge');
  assert.match(merge, /\n    permissions:\n      contents: write\n      pull-requests: write\n    steps:/);
  assert.doesNotMatch(merge, /uses:/, 'checkout 하지 않는다');
  const env = Object.fromEntries([...merge.matchAll(/\n          ([A-Z_]+): (\$\{\{ .+ \}\})/g)].map((m) => [m[1], m[2]]));
  assert.deepEqual(env, {
    GH_TOKEN: '${{ secrets.GITHUB_TOKEN }}',
    PR: '${{ github.event.pull_request.number }}',
    JUDGED_REF: '${{ needs.owner-gate.outputs.base_ref }}',
    JUDGED_HEAD: '${{ needs.owner-gate.outputs.head }}',
    JUDGED_BASE: '${{ needs.owner-gate.outputs.base }}',
    VERIFIED_BASE: '${{ needs.verify.outputs.base }}',
    AUTOPOST_BASE: '${{ needs.autopost-changes.outputs.base }}',
  });
  assert.match(merge, /pullRequest\(number:\$pr\)\{state headRefOid baseRefName baseRef\{target\{oid\}\}\}/, 'base 끝은 브랜치가 지금 가리키는 커밋이다');
  for (const [job, line] of [
    ['owner-gate', 'base_ref: ${{ steps.base.outputs.ref }}'], ['owner-gate', 'base: ${{ steps.base.outputs.sha }}'], ['owner-gate', 'head: ${{ steps.base.outputs.head }}'],
    ['verify-plan', 'base: ${{ steps.merged.outputs.base }}'], ['verify', 'base: ${{ steps.collect.outputs.base }}'], ['autopost-changes', 'base: ${{ steps.diff.outputs.base }}'],
  ]) assert.ok(jobText(job).includes(`\n      ${line}\n`), `${job}: ${line}`);
  const yml = workflow();
  assert.doesNotMatch(yml, /pull_request_target|actions: write|write-all/);
  assert.equal(yml.match(/: write\n/g).length, 4, '쓰기 권한은 owner-gate 둘, automerge 둘뿐이다');
});

/*
 * 나뉜 verify. 필수 check 인 verify 는 앞 job 의 결과와 출력을 모으기만 한다. 아래는 그 단계를 bash 로 그대로 돌린다.
 */
const SEEN = `${BASE_SHA} ${HEAD}`;
const SPLIT_OK = {
  EVENT_NAME: 'pull_request', EVENT_ACTION: 'synchronize', HEAD_SHA: HEAD, GITHUB_SHA: NEW_HEAD, BASE: BASE_SHA,
  PLAN_RESULT: 'success', UNITS_RESULT: 'success', SCREENS_RESULT: 'success', REUSE: 'false', COUNT: '3', SHOTS: '200', UNITS_SEEN: SEEN,
  SEEN_1: SEEN, SEEN_2: SEEN, SEEN_3: SEEN, SEEN_4: '', SHOTS_1: '70', SHOTS_2: '66', SHOTS_3: '64', SHOTS_4: '',
};
const NO_SCREENS = { SCREENS_RESULT: 'skipped', SEEN_1: '', SEEN_2: '', SEEN_3: '', SHOTS_1: '', SHOTS_2: '', SHOTS_3: '' };
const REUSED = { ...NO_SCREENS, REUSE: 'true', EVENT_ACTION: 'labeled', COUNT: '', SHOTS: '' };
const MAIN_SEEN = `none ${NEW_HEAD}`;
const WHOLE = {
  EVENT_NAME: 'schedule', EVENT_ACTION: '', HEAD_SHA: '', BASE: '', COUNT: '4', SHOTS: '260', UNITS_SEEN: MAIN_SEEN,
  SEEN_1: MAIN_SEEN, SEEN_2: MAIN_SEEN, SEEN_3: MAIN_SEEN, SEEN_4: MAIN_SEEN, SHOTS_4: '60',
};

function collect(over = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'verify-collect-'));
  try {
    const run = spawnSync('bash', ['-e', '-c', runBlock('verify', 'Collect split results')], {
      cwd: dir, encoding: 'utf8', env: { ...process.env, RUNNER_TEMP: '.', GITHUB_OUTPUT: 'output', GITHUB_STEP_SUMMARY: 'summary', ...SPLIT_OK, ...over },
    });
    const read = (f) => (existsSync(join(dir, f)) ? readFileSync(join(dir, f), 'utf8') : '');
    return { status: run.status, output: Object.fromEntries(read('output').split('\n').filter(Boolean).map((l) => l.split('='))), summary: read('summary'), log: run.stdout + run.stderr };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
const assertFails = (over, why) => {
  const r = collect(over);
  assert.equal(r.status, 1, `${JSON.stringify(over)}\n${r.log}`);
  assert.match(r.log, /::error::verify 실패/);
  if (why) assert.match(r.log, why);
  assert.deepEqual(r.output, {}, '검증한 base 와 표시를 남기지 않는다');
};

test('verify: 나뉜 job 이 모두 통과하면 통과하고, 검증한 base 와 전체 장 수를 남긴다', () => {
  const r = collect();
  assert.equal(r.status, 0, r.log);
  assert.deepEqual(r.output, { base: BASE_SHA, verified: BASE_SHA });
  assert.match(r.summary, /전체 200장 = 70 \+ 66 \+ 64/);
});

test('verify: job 하나라도 실패·취소·건너뜀이면 실패한다', () => {
  for (const result of ['failure', 'cancelled', 'skipped', '']) {
    for (const key of ['PLAN_RESULT', 'UNITS_RESULT', 'SCREENS_RESULT']) assertFails({ [key]: result });
  }
  assertFails({ ...NO_SCREENS }, /200장을 골랐는데 verify-screens 가 skipped/);
});

test('verify: 나뉜 job 이 다른 base 나 head 를 봤거나 읽지 못하면 실패한다', () => {
  for (const key of ['UNITS_SEEN', 'SEEN_1', 'SEEN_2', 'SEEN_3']) {
    for (const seen of [`${NEW_BASE} ${HEAD}`, `${BASE_SHA} ${NEW_HEAD}`, '']) assertFails({ [key]: seen }, /다른 커밋을 봤다/);
  }
  assertFails({ BASE: '' }, /읽지 못했다/);
  assertFails({ COUNT: '4' }, /4\/4 이 다른 커밋을 봤다/);
});

test('verify: 고른 장 수만큼 찍지 않았거나 개수를 읽지 못하면 실패한다', () => {
  assertFails({ SHOTS_2: '65' }, /200장을 골랐는데 199장/);
  assertFails({ SHOTS_2: '' }, /장 수를 읽지 못했다/);
  for (const COUNT of ['', '5', '-1', '3 ']) assertFails({ COUNT });
  assertFails({ SHOTS: '' });
});

test('verify: 0 으로 시작하는 두 자리 이상의 장 수는 받지 않는다 (bash 가 8진수로 더한다)', () => {
  for (const SHOTS of ['00', '0200', '08']) assertFails({ SHOTS }, /고른 장 수를 읽지 못했다/);
  assertFails({ ...NO_SCREENS, COUNT: '0', SHOTS: '00' }, /고른 장 수를 읽지 못했다/);
  for (const SHOTS_2 of ['00', '066', '08']) assertFails({ SHOTS_2 }, /2\/3 이 찍은 장 수를 읽지 못했다/);
  /* 0102 는 8진수로 66 이라, 받으면 70 + 66 + 64 = 200장으로 맞아 버린다 */
  assertFails({ SHOTS_2: '0102' }, /2\/3 이 찍은 장 수를 읽지 못했다/);
  assert.equal(collect({ SHOTS_1: '136', SHOTS_2: '0' }).status, 0, '0 자체는 정상이다');
});

test('verify: 장 수는 네 자리까지만 받는다', () => {
  for (const SHOTS of ['10000', '18446744073709551816']) assertFails({ SHOTS }, /고른 장 수를 읽지 못했다/);
  for (const SHOTS_2 of ['10000', '18446744073709551682']) assertFails({ SHOTS_2 }, /2\/3 이 찍은 장 수를 읽지 못했다/);
  assert.equal(collect({ SHOTS: '9999', SHOTS_1: '9869' }).status, 0, '네 자리는 정상이다');
});

test('verify: 화면이 안 바뀐 PR은 화면 job 이 없어도 통과한다', () => {
  const r = collect({ ...NO_SCREENS, COUNT: '0', SHOTS: '0' });
  assert.equal(r.status, 0, r.log);
  assert.deepEqual(r.output, { base: BASE_SHA, verified: BASE_SHA });
  assertFails({ ...NO_SCREENS, COUNT: '0', SHOTS: '10' });
  assertFails({ COUNT: '0', SHOTS: '0' }, /고른 화면이 없는데/);
});

test('verify: 앞선 검증을 다시 쓰면 화면 없이 통과하지만, 처음부터 검증했다는 표시는 남기지 않는다', () => {
  const r = collect(REUSED);
  assert.equal(r.status, 0, r.log);
  assert.deepEqual(r.output, { base: BASE_SHA });
  assertFails({ ...REUSED, EVENT_ACTION: 'synchronize' }, /라벨 이벤트가 아닌데/);
  assertFails({ ...REUSED, UNITS_RESULT: 'failure' });
  assertFails({ ...REUSED, UNITS_SEEN: `${NEW_BASE} ${HEAD}` });
  assertFails({ ...REUSED, SCREENS_RESULT: 'failure' });
  assertFails({ ...REUSED, REUSE: '' });
});

test('verify: 새벽 전체 실행과 직접 띄운 실행은 화면까지 다 돌아야 통과한다', () => {
  for (const EVENT_NAME of ['schedule', 'workflow_dispatch', 'push']) {
    const r = collect({ ...WHOLE, EVENT_NAME });
    assert.equal(r.status, 0, r.log);
    assert.deepEqual(r.output, {}, 'PR이 아니면 다시 쓸 표시를 남기지 않는다');
    assertFails({ ...WHOLE, ...NO_SCREENS, SEEN_4: '', SHOTS_4: '', COUNT: '0', SHOTS: '0', EVENT_NAME }, /전체 검증인데/);
    assertFails({ ...WHOLE, SEEN_4: `none ${HEAD}`, EVENT_NAME }, /다른 커밋을 봤다/);
    assertFails({ ...WHOLE, ...REUSED, EVENT_NAME, UNITS_SEEN: MAIN_SEEN }, /라벨 이벤트가 아닌데/);
  }
});

test('verify.yml: 필수 check 인 verify 는 늘 돌고 앞 job 을 모두 기다리며, 권한이 없고 PR 쪽 코드를 돌리지 않는다', () => {
  const job = jobText('verify');
  assert.match(job, /\n    needs: \[verify-plan, verify-units, verify-screens\]\n    if: always\(\)\n/);
  assert.match(job, /\n    permissions: \{\}\n/);
  assert.doesNotMatch(job, /\n    name:/, 'check 이름은 verify 다');
  assert.doesNotMatch(job, /continue-on-error/);
  assert.deepEqual([...job.matchAll(/uses: (\S+)/g)].map((m) => m[1]), ['actions/upload-artifact@v4']);
  const env = Object.fromEntries([...job.matchAll(/\n          ([A-Z_0-9]+): \$\{\{ (.+) \}\}/g)].map((m) => [m[1], m[2]]));
  assert.deepEqual(env, {
    EVENT_NAME: 'github.event_name', EVENT_ACTION: 'github.event.action', HEAD_SHA: 'github.event.pull_request.head.sha',
    PLAN_RESULT: 'needs.verify-plan.result', UNITS_RESULT: 'needs.verify-units.result', SCREENS_RESULT: 'needs.verify-screens.result',
    BASE: 'needs.verify-plan.outputs.base', REUSE: 'needs.verify-plan.outputs.reuse', COUNT: 'needs.verify-plan.outputs.count', SHOTS: 'needs.verify-plan.outputs.shots',
    UNITS_SEEN: 'needs.verify-units.outputs.seen',
    ...Object.fromEntries([1, 2, 3, 4].flatMap((i) => [[`SEEN_${i}`, `needs.verify-screens.outputs.seen_${i}`], [`SHOTS_${i}`, `needs.verify-screens.outputs.shots_${i}`]])),
  });
  /* 본 커밋은 PR 코드를 돌리기 전에 끝난 단계가 적는다 */
  for (const name of ['verify-units', 'verify-screens']) {
    const steps = jobText(name).split(/\n(?=      - )/).slice(1);
    const merged = steps.findIndex((st) => st.includes('\n        id: merged\n'));
    assert.equal(merged, 1, `${name}: checkout 바로 다음이다`);
    assert.match(steps[0], /uses: actions\/checkout@v4/);
    assert.match(jobText(name), /\n    permissions:\n      contents: read\n    outputs:/);
    assert.doesNotMatch(jobText(name), /continue-on-error|secrets\./);
  }
  assert.doesNotMatch(jobText('verify-units').split('\n    steps:')[0], /\n    if:/, 'verify-units 는 건너뛰지 않는다');
});

/* verify-units·verify-screens 가 verify-plan 이 정한 base 에 합치는 단계. main 이 그사이 움직여도 같은 트리를 본다 */
test('나뉜 job 은 main 이 움직여도 verify-plan 이 정한 base 에 합치고 origin/main 도 그 커밋으로 본다', () => inRepo((repo) => {
  const planned = repo.git('rev-parse', 'main');
  repo.write('docs/pr.md', 'pr\n');
  const head = repo.commit('pr');
  repo.git('checkout', '-q', 'main');
  repo.write('docs/new.md', 'new\n');
  const moved = repo.commit('main 이 나아감');
  const step = (job, base) => {
    const dir = mkdtempSync(join(tmpdir(), 'verify-merge-'));
    try {
      const clone = join(dir, 'clone');
      execFileSync('git', ['clone', '-q', repo.dir, clone], { stdio: 'ignore' });
      const env = { ...process.env, GITHUB_OUTPUT: '../output', EVENT_NAME: 'pull_request', BASE_REF: 'main', HEAD_SHA: head, PLAN_BASE: base, SEEN_NAME: 'seen_2' };
      const run = spawnSync('bash', ['-e', '-c', runBlock(job, 'Merge PR head into planned main')], { cwd: clone, env, encoding: 'utf8' });
      const git = (...args) => execFileSync('git', args, { cwd: clone, encoding: 'utf8' }).trim();
      return {
        status: run.status, log: run.stdout + run.stderr, output: existsSync(join(dir, 'output')) ? readFileSync(join(dir, 'output'), 'utf8') : '',
        parents: git('log', '-1', '--format=%P'), main: git('rev-parse', 'refs/remotes/origin/main'),
      };
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  };
  for (const job of ['verify-units', 'verify-screens']) {
    const r = step(job, planned);
    assert.equal(r.status, 0, r.log);
    assert.deepEqual([r.output, r.parents, r.main], [`seen_2=${planned} ${head}\n`, `${planned} ${head}`, planned]);
    assert.notEqual(planned, moved);
  }
  for (const bad of ['', 'main', head]) {
    const r = step('verify-units', bad);
    assert.equal(r.status, 1, r.log);
    assert.equal(r.output, '', 'base 의 커밋이 아니면 봤다고 적지 않는다');
  }
}));

test('워크플로와 관문 스크립트는 base 를 다 쓴 이름으로 읽는다', () => {
  const code = (text) => text.split('\n').filter((l) => !/^\s*(#|\*|\/\*)/.test(l)).join('\n');
  const reads = [...code(workflow()).matchAll(/rev-parse --verify "([^"]*BASE_REF[^"]*)"/g)].map((m) => m[1]);
  /* base 를 스스로 정하는 job 넷: verify-plan, autopost-changes, autopost, owner-gate. 나뉜 verify-* job 은 verify-plan 이 정한 커밋을 쓴다 */
  assert.deepEqual(reads, Array(4).fill('refs/remotes/origin/$BASE_REF^{commit}'));
  const commands = code(workflow()).split('\n').filter((l) => /\$BASE_REF/.test(l) && !/^\s*(\|\| \{ )?echo /.test(l));
  assert.ok(commands.length >= 10);
  for (const l of commands) assert.doesNotMatch(l.replace(/\|\| \{ echo .*/, ''), /(?<!refs\/remotes\/)origin\/\$BASE_REF/, l);
  for (const f of ['owner-gate.mjs', 'verify-scope.mjs', 'verify-reuse.mjs']) {
    assert.doesNotMatch(code(readFileSync(join(HERE, f), 'utf8')), /(?<!refs\/remotes\/)origin\/(main['"`]|\$)/, f);
  }
});
