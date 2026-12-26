/* node --test scripts/verify-reuse.test.mjs — 라벨 이벤트에서 앞선 검증을 다시 쓸지 정하는 판정. 네트워크를 쓰지 않는다. 맨 아래 시험은 임시 저장소에서 실제 git 을 거친다 */
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { decide, findVerified, markerName, overlap, readRepo } from './verify-reuse.mjs';
import { changedSince, repoLayout, selectScope } from './verify-scope.mjs';
import { makeRepo } from './verify-testrepo.mjs';

/* 지어낸 SHA 와 저장소 모양 */
const HEAD = 'a'.repeat(40);
const OTHER_HEAD = 'b'.repeat(40);
const OLD_MAIN = 'c'.repeat(40);
const NEW_MAIN = 'd'.repeat(40);
const LAYOUT = {
  goModules: ['go-common', 'myworld-blog', 'myworld-yuunnmy'],
  javaModules: ['myworld-common', 'myworld-gateway', 'myworld-auth'],
  webApps: ['myworld-notify-ui-web', 'myworld-plan-ui-web', 'myworld-yuunnmy-ui-web'],
  webCommon: ['myworld-ui-common'],
  desktopApps: ['myworld-notify-desktop'],
  pythonApps: ['myworld-yuunnmy-autopost'],
};
const scope = (...files) => selectScope(files, LAYOUT);
const run = (over = {}) => ({ id: 100, event: 'pull_request', headSha: HEAD, verify: 'success', artifacts: ['verify-evidence', markerName(OLD_MAIN)], ...over });

/* PR은 yuunnmy 서비스를 고쳤다. mainFiles 는 앞선 검증 뒤 main 에 들어온 파일 */
const input = (over = {}, mainFiles = []) => ({
  eventName: 'pull_request', action: 'labeled', headSha: HEAD, currentRunId: 200,
  runs: [run()], mergeHead: HEAD, mergeBase: NEW_MAIN, currentBase: NEW_MAIN, isAncestor: (base) => base === OLD_MAIN,
  scopes: (verifiedBase) => {
    assert.equal(verifiedBase, OLD_MAIN, '앞선 실행이 검증한 main 부터 본다');
    return { pr: scope('myworld-yuunnmy/internal/app/review.go'), main: scope(...mainFiles) };
  },
  ...over,
});

test('이미 success: 다시 쓴다', () => {
  const r = decide(input());
  assert.equal(r.reuse, true, r.reason);
  assert.match(r.reason, /실행 100/);
});

test('취소됨: 다시 돈다 (라벨 이벤트가 진행 중인 실행을 취소한 경우)', () => {
  assert.equal(decide(input({ runs: [run({ verify: 'cancelled' })] })).reuse, false);
  assert.equal(decide(input({ runs: [run({ verify: 'cancelled', artifacts: [markerName(OLD_MAIN)] })] })).reuse, false, '아티팩트가 있어도 job 이 success 가 아니면 안 쓴다');
});

test('실패: 다시 돈다', () => {
  assert.equal(decide(input({ runs: [run({ verify: 'failure' })] })).reuse, false);
});

test('건너뜀·진행 중(결과 없음): 다시 돈다', () => {
  assert.equal(decide(input({ runs: [run({ verify: 'skipped' })] })).reuse, false);
  assert.equal(decide(input({ runs: [run({ verify: null })] })).reuse, false);
  assert.equal(decide(input({ runs: [] })).reuse, false, '앞선 실행이 없다');
});

test('조회 오류: 다시 돈다', () => {
  const r = decide(input({ runs: null }));
  assert.equal(r.reuse, false);
  assert.match(r.reason, /조회하지 못했다/);
});

test('main 이 관련 단위를 바꿈: 다시 돈다', () => {
  const r = decide(input({}, ['myworld-yuunnmy/internal/review/writer/writer.go']));
  assert.equal(r.reuse, false);
  assert.match(r.reason, /myworld-yuunnmy/);
});

test('main 이 관련 없는 단위를 바꿈: 다시 쓴다', () => {
  assert.equal(decide(input({}, ['myworld-blog/internal/app/posts.go', 'apps/myworld-plan-ui-web/src/App.jsx', 'docs/README.md', 'myworld-auth/src/main/java/A.java'])).reuse, true);
  assert.equal(decide(input({}, [])).reuse, true, 'main 이 그대로다');
});

test('main 이 공통을 바꿈: 다시 돈다', () => {
  for (const f of ['go-common/pgdb/pgdb.go', 'go.work', 'myworld-common/src/main/java/A.java', 'apps/myworld-ui-common/src/index.js', 'package-lock.json',
    '.github/workflows/verify.yml', 'scripts/verify.sh', 'scripts/dev-stack.sh', 'scripts/e2e-smoke.mjs', 'scripts/e2e-screens.mjs', 'orca.yaml']) {
    assert.equal(decide(input({}, [f])).reuse, false, f);
  }
});

test('다른 커밋의 success 는 쓰지 않는다', () => {
  assert.equal(decide(input({ runs: [run({ headSha: OTHER_HEAD })] })).reuse, false);
  assert.equal(decide(input({ runs: [run({ event: 'schedule' })] })).reuse, false, 'PR 실행만 근거가 된다');
  assert.equal(decide(input({ runs: [run({ id: 200 })] })).reuse, false, '지금 실행 자신은 근거가 아니다');
});

test('검증한 main 을 남기지 않은 success(검증을 다시 쓴 실행)는 근거가 아니다', () => {
  assert.equal(decide(input({ runs: [run({ artifacts: ['verify-evidence'] })] })).reuse, false);
  assert.equal(decide(input({ runs: [run({ artifacts: ['verified-base-zzzz', 'verified-base-'] })] })).reuse, false, '모양이 다른 이름');
  const found = findVerified([run({ id: 300, artifacts: [] }), run({ id: 100 })], { headSha: HEAD, currentRunId: 200 });
  assert.deepEqual(found, { runId: 100, base: OLD_MAIN }, '그 앞의 실제 검증 실행을 찾는다');
});

test('검증한 main 이 지금 main 의 조상이 아니면(다른 base 브랜치로 검증) 다시 돈다', () => {
  const r = decide(input({ isAncestor: () => false }));
  assert.equal(r.reuse, false);
  assert.match(r.reason, /조상이 아니다/);
  assert.equal(decide(input({ isAncestor: undefined })).reuse, false, '확인할 수 없으면 다시 돈다');
});

test('라벨 이벤트가 아니면 늘 처음부터', () => {
  for (const action of ['opened', 'synchronize', 'reopened']) assert.equal(decide(input({ action })).reuse, false, action);
  for (const eventName of ['push', 'schedule', 'workflow_dispatch']) assert.equal(decide(input({ eventName, action: undefined })).reuse, false, eventName);
});

test('checkout 이 이 head 의 merge 커밋이 아니거나 변경을 못 읽으면 다시 돈다', () => {
  assert.equal(decide(input({ mergeHead: OTHER_HEAD })).reuse, false);
  assert.equal(decide(input({ currentBase: undefined })).reuse, false);
  assert.equal(decide(input({ scopes: () => null })).reuse, false);
  assert.equal(decide(input({ headSha: undefined })).reuse, false);
});

test('checkout 한 merge 커밋의 첫 부모가 지금 main 이 아니면 다시 돈다 (옛 main 에 합친 트리)', () => {
  const r = decide(input({ mergeBase: OLD_MAIN }));
  assert.equal(r.reuse, false);
  assert.match(r.reason, /옛 main/);
  assert.equal(decide(input({ mergeBase: null })).reuse, false, '부모를 읽지 못했다');
  assert.equal(decide(input({ currentBase: null, mergeBase: null })).reuse, false, '둘 다 못 읽어 같아 보여도 다시 돈다');
});

test('PR이 전부를 고른 경우: main 의 어떤 단위 변경에도 다시 돌고, 문서만 바뀌면 다시 쓴다', () => {
  const pr = scope('.github/workflows/verify.yml');
  assert.match(overlap(pr, scope('myworld-blog/a.go')), /myworld-blog/);
  assert.match(overlap(pr, scope('apps/myworld-yuunnmy-autopost/autopost/app.py')), /오토 포스팅/);
  assert.equal(overlap(pr, scope('docs/README.md', 'k8s/03-gateway.yaml')), null);
});

test('문서만 고친 PR: main 의 서비스 변경과 겹치지 않는다', () => {
  assert.equal(overlap(scope('docs/README.md'), scope('myworld-blog/a.go', 'apps/myworld-yuunnmy-autopost/autopost/app.py')), null);
});

test('알림 Windows 앱만 고친 PR: main 에서 그 앱이나 알림 화면이 바뀌었을 때만 다시 돈다', () => {
  const pr = scope('apps/myworld-notify-desktop/src/main.js');
  assert.match(overlap(pr, scope('apps/myworld-notify-desktop/package-lock.json')), /알림 Windows 앱/);
  assert.match(overlap(pr, scope('apps/myworld-notify-ui-web/src/lib/rooms.js')), /알림 Windows 앱/);
  assert.equal(overlap(pr, scope('apps/myworld-plan-ui-web/src/App.jsx', 'myworld-blog/a.go')), null);
  assert.equal(overlap(scope('myworld-blog/a.go'), scope('apps/myworld-notify-desktop/src/main.js')), null);
});

/* 임시 저장소에서 main 에 커밋을 더하고, 그 사이 변경을 verify-reuse.mjs 와 같은 방법(changedSince 두 커밋 비교)으로 읽는다 */
function mainMoved(change) {
  const repo = makeRepo();
  try {
    repo.git('checkout', '-q', 'main');
    const verifiedBase = repo.git('rev-parse', 'HEAD');
    change(repo);
    const currentBase = repo.commit('main 에 들어온 변경');
    const layout = repoLayout(repo.dir);
    const main = changedSince({ base: verifiedBase, head: currentBase, cwd: repo.dir }, {});
    return decide({
      eventName: 'pull_request', action: 'labeled', headSha: HEAD, currentRunId: 200,
      runs: [run({ artifacts: [markerName(verifiedBase)] })], mergeHead: HEAD, mergeBase: currentBase, currentBase,
      isAncestor: (base) => { repo.git('merge-base', '--is-ancestor', base, currentBase); return true; },
      scopes: () => ({ pr: selectScope(['myworld-yuunnmy/internal/review.go'], layout), main: selectScope(main.files, layout) }),
    });
  } finally {
    repo.cleanup();
  }
}

test('git: main 에 PR 단위의 파일을 밖으로 옮기는 이동이 들어오면 다시 돈다', () => {
  const r = mainMoved((repo) => repo.git('mv', 'myworld-yuunnmy/internal/review.go', 'docs/review.md'));
  assert.equal(r.reuse, false, r.reason);
  assert.match(r.reason, /myworld-yuunnmy/);
});

test('git: main 에 PR 단위의 파일을 다른 서비스로 옮기는 이동이 들어오면 다시 돈다', () => {
  assert.equal(mainMoved((repo) => repo.git('mv', 'myworld-yuunnmy/internal/review.go', 'myworld-blog/internal/review.go')).reuse, false);
});

test('git: main 에서 PR 단위의 파일이 지워지면 다시 돈다', () => {
  assert.equal(mainMoved((repo) => repo.git('rm', '-q', 'myworld-yuunnmy/internal/review.go')).reuse, false);
});

test('git: main 에 관련 없는 단위 안의 이동만 들어오면 다시 쓴다', () => {
  const r = mainMoved((repo) => repo.git('mv', 'myworld-blog/internal/draft.go', 'docs/draft.md'));
  assert.equal(r.reuse, true, r.reason);
});

/*
 * 워크플로가 보는 모습을 임시 저장소에 그대로 만든다: 앞선 실행은 seed(main) 로 이 PR head 를 검증했고,
 * 그 뒤 main 에 mainChange 가 들어왔다. origin/main 은 fetch 한 지금 main, HEAD 는 onto 에 PR head 를 합친 커밋이다.
 *   onto 'old' = 옛 main 에 합친 커밋(GitHub 가 refs/pull/N/merge 를 다시 만들지 않은 경우), 'new' = 지금 main 에 새로 합친 커밋
 * readRepo 가 git 에서 읽은 값으로 판정한다 → { result, repoState, oldMain, newMain, head }
 */
function labeled({ prFile = 'myworld-yuunnmy/internal/review.go', mainChange, onto = 'new', origin = true }) {
  const repo = makeRepo();
  try {
    const oldMain = repo.git('rev-parse', 'main');
    repo.write(prFile, 'PR 이 고친 내용\n');
    const head = repo.commit('PR 변경');
    repo.git('checkout', '-q', 'main');
    if (mainChange) { mainChange(repo); repo.commit('main 에 들어온 변경'); }
    const newMain = repo.git('rev-parse', 'main');
    if (origin) repo.git('update-ref', 'refs/remotes/origin/main', newMain);
    repo.git('checkout', '-q', '--detach', onto === 'old' ? oldMain : newMain);
    repo.git('merge', '-q', '--no-ff', '-m', 'merge', head);
    const repoState = readRepo(repo.dir);
    const result = decide({
      eventName: 'pull_request', action: 'labeled', headSha: head, currentRunId: 200,
      runs: [run({ headSha: head, artifacts: [markerName(oldMain)] })], ...repoState,
    });
    return { result, repoState, oldMain, newMain, head };
  } finally {
    repo.cleanup();
  }
}

test('git: merge 커밋의 첫 부모가 origin/main 보다 뒤처지면 다시 돌고, 지금 main 은 origin/main 으로 잡힌다', () => {
  const { result, repoState, oldMain, newMain, head } = labeled({
    onto: 'old', mainChange: (repo) => repo.write('myworld-yuunnmy/internal/writer.go', 'main 이 같은 서비스를 고쳤다\n'),
  });
  assert.notEqual(oldMain, newMain);
  assert.equal(repoState.currentBase, newMain, '지금 main 은 origin/main 이다');
  assert.equal(repoState.mergeBase, oldMain, 'checkout 한 커밋의 첫 부모는 옛 main 이다');
  assert.equal(repoState.mergeHead, head);
  assert.equal(result.reuse, false, result.reason);
  assert.match(result.reason, /옛 main/);
});

test('git: 뒤처진 merge 커밋은 main 에 관련 없는 변경만 들어왔어도 다시 돈다 (검증할 트리가 지금 main 이 아니다)', () => {
  const { result } = labeled({ onto: 'old', mainChange: (repo) => repo.write('docs/new.md', '# 새 문서\n') });
  assert.equal(result.reuse, false, result.reason);
});

test('git: 지금 main 에 새로 합친 커밋이고 main 이 PR 단위를 고쳤으면 다시 돈다', () => {
  const { result, repoState, newMain } = labeled({ mainChange: (repo) => repo.write('myworld-yuunnmy/internal/writer.go', 'main 이 같은 서비스를 고쳤다\n') });
  assert.equal(repoState.mergeBase, newMain);
  assert.equal(result.reuse, false, result.reason);
  assert.match(result.reason, /myworld-yuunnmy/);
});

test('git: 전부를 고르는 PR(scripts 변경)에서 main 이 scripts 를 고치면 다시 돈다', () => {
  for (const onto of ['old', 'new']) {
    const { result } = labeled({ prFile: 'scripts/verify.sh', onto, mainChange: (repo) => repo.write('scripts/dev-stack.sh', 'main 이 고친 스크립트\n') });
    assert.equal(result.reuse, false, `${onto}: ${result.reason}`);
  }
});

test('git: 전부를 고르는 PR(scripts 변경)에서 main 에 새 단위가 생기면 다시 돈다', () => {
  for (const onto of ['old', 'new']) {
    const { result } = labeled({
      prFile: 'scripts/verify.sh', onto,
      mainChange: (repo) => {
        repo.write('apps/myworld-notify-ui-web/package.json', '{ "devDependencies": { "vite": "1" } }\n');
        repo.write('apps/myworld-notify-ui-web/src/App.jsx', '새 앱\n');
      },
    });
    assert.equal(result.reuse, false, `${onto}: ${result.reason}`);
  }
  const { result } = labeled({ prFile: 'scripts/verify.sh', mainChange: (repo) => repo.write('myworld-blog/internal/post.go', 'main 이 다른 서비스를 고쳤다\n') });
  assert.equal(result.reuse, false, result.reason);
  assert.match(result.reason, /myworld-blog/);
});

test('git: origin/main 을 읽지 못하면 다시 돈다', () => {
  const { result, repoState } = labeled({ origin: false });
  assert.equal(repoState.currentBase, null);
  assert.equal(result.reuse, false, result.reason);
  assert.match(result.reason, /읽지 못했다/);
  assert.equal(repoState.isAncestor('0'.repeat(40)), false);
  assert.equal(repoState.scopes('0'.repeat(40)), null);
});

test('git: 이름이 겹치는 다른 ref 가 있어도 지금 main 은 원격 브랜치에서 읽는다', () => {
  const { result, repoState, oldMain, newMain } = labeled({
    mainChange: (repo) => { repo.git('tag', 'origin/main', 'main'); repo.write('docs/new.md', '# 새 문서\n'); },
  });
  assert.notEqual(oldMain, newMain);
  assert.equal(repoState.currentBase, newMain);
  assert.equal(result.reuse, true, result.reason);
});

test('git: 두 커밋의 트리가 다른데 바뀐 파일이 0개로 읽히면 믿지 않고, 트리가 정말 같으면 믿는다', () => {
  const repo = makeRepo();
  try {
    const verified = repo.git('rev-parse', 'main');
    repo.write('myworld-yuunnmy/internal/review.go', 'PR 이 고친 내용\n');
    const head = repo.commit('PR 변경');
    const scopesAt = (main) => {
      repo.git('update-ref', 'refs/remotes/origin/main', main);
      repo.git('checkout', '-q', '--detach', main);
      repo.git('merge', '-q', '--no-ff', '-m', 'merge', head);
      return readRepo(repo.dir).scopes(verified);
    };
    repo.git('checkout', '-q', 'main');
    const same = repo.commit('빈 커밋');
    assert.notEqual(same, verified);
    assert.deepEqual(scopesAt(same).main.reasons, [], '트리가 같으면 바뀐 것이 없다고 믿는다');
    /* 하위 모듈 커밋만 바뀌고 저장소 설정이 하위 모듈을 무시하면, 트리는 다른데 git diff 는 파일을 내지 않는다 */
    repo.git('checkout', '-q', 'main');
    repo.git('update-index', '--add', '--cacheinfo', `160000,${verified},vendor/sample`);
    repo.git('commit', '-q', '-m', '하위 모듈');
    const differs = repo.git('rev-parse', 'HEAD');
    repo.git('config', 'diff.ignoreSubmodules', 'all');
    assert.equal(changedSince({ base: verified, head: differs, cwd: repo.dir }, {}).files.length, 0, '바뀐 파일이 0개로 읽힌다');
    assert.equal(scopesAt(differs), null);
  } finally {
    repo.cleanup();
  }
});

test('git: main 이 그대로면 다시 쓴다', () => {
  const { result, repoState, oldMain } = labeled({});
  assert.equal(repoState.currentBase, oldMain);
  assert.equal(repoState.mergeBase, oldMain);
  assert.equal(result.reuse, true, result.reason);
});

test('git: 지금 main 에 새로 합친 커밋이고 main 에 관련 없는 변경만 들어왔으면 다시 쓴다', () => {
  const { result } = labeled({ mainChange: (repo) => { repo.write('myworld-blog/internal/post.go', '다른 서비스\n'); repo.write('docs/new.md', '# 새 문서\n'); } });
  assert.equal(result.reuse, true, result.reason);
  const all = labeled({ prFile: 'scripts/verify.sh', mainChange: (repo) => repo.write('docs/new.md', '# 새 문서\n') });
  assert.equal(all.result.reuse, true, all.result.reason);
});

test('git: 앞선 실행이 검증한 main 을 저장소에서 찾지 못하면 다시 돈다', () => {
  const repo = makeRepo();
  try {
    repo.git('update-ref', 'refs/remotes/origin/main', repo.git('rev-parse', 'main'));
    const state = readRepo(repo.dir);
    assert.equal(state.isAncestor('0'.repeat(40)), false);
    assert.equal(state.scopes('0'.repeat(40)), null);
    assert.equal(state.mergeHead, null, 'merge 커밋이 아니다');
  } finally {
    repo.cleanup();
  }
});
