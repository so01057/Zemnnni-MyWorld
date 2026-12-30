/* node --test scripts/verify-scope.test.mjs — 바뀐 파일로 검증 단위를 고르는 규칙. 네트워크를 쓰지 않는다. 아래쪽 시험은 임시 저장소에서 실제 git 을 거친다 */
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, rmSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { selectApps } from './e2e-screens.mjs';
import { changedSince, classify, currentScope, forcedAllReason, repoLayout, report, selectScope, shellVars } from './verify-scope.mjs';
import { makeRepo } from './verify-testrepo.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/* 지어낸 저장소 모양. 실제 목록은 맨 아래 시험이 저장소에서 읽어 본다 */
const LAYOUT = {
  goModules: ['go-common', 'myworld-blog', 'myworld-notify', 'myworld-plan', 'myworld-yuunnmy'],
  javaModules: ['myworld-common', 'myworld-gateway', 'myworld-auth'],
  webApps: ['myworld-home-web', 'myworld-notify-ui-web', 'myworld-plan-ui-web', 'myworld-yuunnmy-ui-web'],
  webCommon: ['myworld-ui-common'],
  desktopApps: ['myworld-notify-desktop'],
  pythonApps: ['myworld-yuunnmy-autopost'],
};
const pick = (...files) => selectScope(files, LAYOUT);
const brief = (s) => ({
  all: s.all, java: s.java.all ? 'all' : s.java.names, go: s.go.all ? 'all' : s.go.names, web: s.web.all ? 'all' : s.web.names,
  desktop: s.desktop, python: s.python, e2e: s.e2e,
});
const NONE = { all: false, java: [], go: [], web: [], desktop: false, python: false, e2e: false };

test('yuunnmy 서비스만: 그 Go 모듈과 스택', () => {
  const s = pick('myworld-yuunnmy/internal/review/blocks/plan.go', 'myworld-yuunnmy/internal/review/blocks/plan_test.go');
  assert.deepEqual(brief(s), { ...NONE, go: ['myworld-yuunnmy'], e2e: true });
});

test('plan 화면만: 그 앱과 스택', () => {
  const s = pick('apps/myworld-plan-ui-web/src/App.jsx');
  assert.deepEqual(brief(s), { ...NONE, web: ['myworld-plan-ui-web'], e2e: true });
});

test('go-common 과 go.work: Go 전부', () => {
  for (const f of ['go-common/notifyevent/publish.go', 'go.work', 'go.work.sum']) {
    const s = pick(f);
    assert.deepEqual(brief(s), { ...NONE, go: 'all', e2e: true }, f);
    assert.deepEqual(s.go.names, LAYOUT.goModules, f);
  }
});

test('커밋된 go.work.sum 이 바뀌면 Go 전부', () => {
  assert.deepEqual(brief(pick('go.work.sum')), { ...NONE, go: 'all', e2e: true });
});

test('myworld-common 과 루트 Gradle 파일: Java 전부', () => {
  for (const f of ['myworld-common/src/main/java/com/zemnnni/common/util/Dates.java', 'build.gradle', 'settings.gradle', 'gradle.properties', 'gradle/wrapper/gradle-wrapper.properties']) {
    assert.deepEqual(brief(pick(f)), { ...NONE, java: 'all', e2e: true }, f);
  }
});

test('myworld-auth·myworld-gateway: 그 Gradle 모듈', () => {
  assert.deepEqual(brief(pick('myworld-auth/src/main/java/A.java')), { ...NONE, java: ['myworld-auth'], e2e: true });
  assert.deepEqual(brief(pick('myworld-gateway/src/test/java/B.java', 'myworld-auth/build.gradle')).java, ['myworld-gateway', 'myworld-auth']);
});

test('ui-common 과 루트 npm 파일: 웹 전부, 화면도 전부', () => {
  for (const f of ['apps/myworld-ui-common/src/tokens.css', 'package.json', 'package-lock.json', '.npmrc']) {
    assert.deepEqual(brief(pick(f)), { ...NONE, web: 'all', desktop: true, e2e: true }, f);
    assert.equal(classify(f, LAYOUT).screensAll, true, f);
  }
});

test('마이그레이션: 그 서비스(Go 는 통합 테스트까지, Java 는 그 모듈)와 스택', () => {
  assert.deepEqual(brief(pick('myworld-yuunnmy/migrations/00018_review_draft_tags_cover.sql')), { ...NONE, go: ['myworld-yuunnmy'], e2e: true });
  assert.deepEqual(brief(pick('myworld-auth/src/main/resources/db/migration/V9__x.sql')), { ...NONE, java: ['myworld-auth'], e2e: true });
});

test('문서만: lint 만', () => {
  const s = pick('docs/how-to/orca-bot-team.md', 'CLAUDE.md', 'CLAUDE.ko.md', '.claude/skills/verify-myworld/SKILL.md', 'docs/reference/img/a.png');
  assert.deepEqual(brief(s), NONE);
  assert.match(report(s, '시험'), /건너뜀 {2}java, go, web, desktop, python, e2e/);
});

test('단위 폴더 안의 문서는 그 단위로 본다', () => {
  assert.deepEqual(brief(pick('myworld-blog/README.md')).go, ['myworld-blog']);
  assert.equal(pick('apps/myworld-yuunnmy-autopost/README.md').python, true);
});

test('.github 와 scripts 의 검증·스택 스크립트: 전부', () => {
  for (const f of ['.github/workflows/verify.yml', '.github/CODEOWNERS', 'scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/dev-stack.sh', 'scripts/lint/engine.mjs', 'scripts/owner-gate.mjs']) {
    const s = pick(f, 'docs/README.md');
    assert.deepEqual(brief(s), { all: true, java: 'all', go: 'all', web: 'all', desktop: true, python: true, e2e: true }, f);
  }
  assert.equal(classify('scripts/verify.sh', LAYOUT).screensAll, true);
  assert.equal(classify('scripts/lint/engine.mjs', LAYOUT).screensAll, false);
});

test('모르는 경로: 전부', () => {
  for (const f of ['orca.yaml', 'myworld-newsvc/main.go', 'apps/myworld-new-ui-web/src/x.jsx', 'apps/README.md', '.claude/settings.json', 'e2e/auth-login.spec.js', 'Makefile']) {
    assert.equal(pick(f).all, true, f);
  }
});

test('서비스와 화면 함께: 둘 다', () => {
  const s = pick('myworld-plan/internal/app/events.go', 'apps/myworld-plan-ui-web/src/lib/date.js', 'docs/reference/services/plan.md');
  assert.deepEqual(brief(s), { ...NONE, go: ['myworld-plan'], web: ['myworld-plan-ui-web'], e2e: true });
  assert.equal(s.reasons.length, 3);
});

test('k8s 만: lint 만 (k8s-local-guard 는 lint 에 들어 있다)', () => {
  const s = pick('k8s/03-gateway.yaml');
  assert.deepEqual(brief(s), NONE);
  assert.equal(s.k8s, true);
});

test('받아쓰기 이미지 폴더만: lint 만 (빌드와 요청 시험은 stt-image 워크플로)', () => {
  const s = pick('myworld-stt/Dockerfile', 'myworld-stt/whisper-server.patch', 'k8s/35-stt.yaml');
  assert.deepEqual(brief(s), NONE);
  assert.equal(s.all, false);
  assert.equal(classify('myworld-stt/smoke.sh', repoLayout()).unit, 'image');
  assert.equal(classify('myworld-stt', repoLayout()).unit, 'all', '폴더가 아닌 같은 이름의 파일은 모르는 경로다');
});

test('알림 캐릭터 앱만: lint 만 (빌드와 시험은 notify-pet 워크플로)', () => {
  const s = pick('apps/myworld-notify-pet/src/main.rs', 'apps/myworld-notify-pet/Cargo.lock');
  assert.deepEqual(brief(s), NONE);
  assert.equal(s.all, false);
  assert.equal(classify('apps/myworld-notify-pet', repoLayout()).unit, 'all', '폴더가 아닌 같은 이름의 파일은 모르는 경로다');
});

test('오토 포스팅 앱만: python 만, 스택은 띄우지 않는다', () => {
  assert.deepEqual(brief(pick('apps/myworld-yuunnmy-autopost/autopost/app.py')), { ...NONE, python: true });
});

test('알림 Windows 앱만: 그 앱의 시험만, 웹 빌드·스택·화면은 돌지 않는다', () => {
  const files = ['apps/myworld-notify-desktop/src/main.js', 'apps/myworld-notify-desktop/package-lock.json', 'docs/reference/services/notify.md'];
  assert.deepEqual(brief(pick(...files)), { ...NONE, desktop: true });
  assert.deepEqual(selectApps(files, null, LAYOUT).apps, [], '화면 job 이 0개다');
  assert.match(shellVars(pick(...files), '시험'), /^SCOPE_DESKTOP=1$/m);
  assert.match(shellVars(pick('docs/README.md'), '시험'), /^SCOPE_DESKTOP=0$/m);
});

test('알림 Windows 앱 + 화면 앱: 그 화면 앱의 규칙이 그대로 더해진다', () => {
  const files = ['apps/myworld-notify-desktop/src/main.js', 'apps/myworld-plan-ui-web/src/App.jsx'];
  assert.deepEqual(brief(pick(...files)), { ...NONE, web: ['myworld-plan-ui-web'], desktop: true, e2e: true });
  assert.deepEqual(selectApps(files, null, LAYOUT).apps, ['plan']);
});

test('알림 Windows 앱 + 공통 UI: 웹 전부와 화면 전부', () => {
  const files = ['apps/myworld-notify-desktop/src/main.js', 'apps/myworld-ui-common/src/tokens.css'];
  assert.deepEqual(brief(pick(...files)), { ...NONE, web: 'all', desktop: true, e2e: true });
  assert.equal(selectApps(files, null, LAYOUT).all, true);
});

test('알림 화면이 바뀌면 그 제목 형식을 읽는 Windows 앱 시험도 돌고, 다른 화면이면 돌지 않는다', () => {
  assert.deepEqual(brief(pick('apps/myworld-notify-ui-web/src/lib/rooms.js')), { ...NONE, web: ['myworld-notify-ui-web'], desktop: true, e2e: true });
  assert.equal(pick('apps/myworld-plan-ui-web/src/App.jsx').desktop, false);
  assert.match(readFileSync(join(root, 'apps/myworld-notify-desktop/src/lib/desktop.test.js'), 'utf8'), /myworld-notify-ui-web\/src\/lib\/rooms\.js/);
});

test('스모크·화면 e2e 스크립트: 스택은 돌고 다른 단위는 돌지 않는다', () => {
  assert.deepEqual(brief(pick('scripts/e2e-smoke.mjs')), { ...NONE, e2e: true });
  assert.deepEqual(brief(pick('scripts/e2e-screens.mjs')), { ...NONE, e2e: true });
});

test('바뀐 파일이 없으면 lint 만', () => {
  assert.deepEqual(brief(pick()), NONE);
});

test('Windows 경로 구분자도 같은 결과', () => {
  assert.deepEqual(brief(pick('myworld-yuunnmy\\internal\\a.go')).go, ['myworld-yuunnmy']);
});

test('VERIFY_ALL=1 과 CI 의 push·schedule·workflow_dispatch 는 전부, pull_request 는 고른다', () => {
  assert.equal(forcedAllReason({ VERIFY_ALL: '1' }), 'VERIFY_ALL=1');
  for (const e of ['push', 'schedule', 'workflow_dispatch']) assert.match(forcedAllReason({ GITHUB_EVENT_NAME: e }), /전부/);
  assert.equal(forcedAllReason({ GITHUB_EVENT_NAME: 'pull_request' }), null);
  assert.equal(forcedAllReason({}), null);
  assert.equal(forcedAllReason({ E2E_SCREENS_ALL: '1' }), null, 'E2E_SCREENS_ALL 은 화면에만');
  assert.equal(forcedAllReason({ E2E_SCREENS_ALL: '1' }, { screens: true }), 'E2E_SCREENS_ALL=1');
});

test('verify.sh 가 eval 하는 변수', () => {
  const out = shellVars(pick('myworld-yuunnmy/a.go', 'apps/myworld-plan-ui-web/a.jsx'), '시험');
  assert.match(out, /^SCOPE_ALL=0$/m);
  assert.match(out, /^SCOPE_GO='myworld-yuunnmy'$/m);
  assert.match(out, /^SCOPE_WEB='myworld-plan-ui-web'$/m);
  assert.match(out, /^SCOPE_JAVA=''$/m);
  assert.match(out, /^SCOPE_PYTHON=0$/m);
  assert.match(out, /^SCOPE_E2E=1$/m);
  assert.match(shellVars(pick('go.work'), '시험'), /^SCOPE_GO='all'$/m);
});

test('저장소의 서비스·앱이 빠짐없이 단위로 잡힌다', () => {
  const layout = repoLayout();
  for (const name of ['go-common', 'myworld-yuunnmy', 'myworld-blog']) assert.ok(layout.goModules.includes(name), `go.work: ${name}`);
  for (const name of ['myworld-common', 'myworld-auth', 'myworld-gateway']) assert.ok(layout.javaModules.includes(name), `settings.gradle: ${name}`);
  assert.ok(layout.webCommon.includes('myworld-ui-common'));
  assert.deepEqual(layout.desktopApps, ['myworld-notify-desktop']);
  assert.ok(layout.pythonApps.includes('myworld-yuunnmy-autopost'));
  const dirs = (p) => readdirSync(join(root, p), { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => e.name);
  for (const d of dirs('.').filter((n) => n.startsWith('myworld-') || n === 'go-common')) {
    assert.notEqual(classify(`${d}/x`, layout).unit, 'all', `${d}/ 는 go.work 나 settings.gradle 에 있어야 한다`);
  }
  for (const d of dirs('apps')) assert.notEqual(classify(`apps/${d}/x`, layout).unit, 'all', `apps/${d}/ 는 어느 단위인지 정해져야 한다`);
});

test('통합 테스트가 있는 Go 모듈은 verify.sh 의 e2e 단계에 줄이 있다', () => {
  const verify = readFileSync(join(root, 'scripts/verify.sh'), 'utf8');
  const walk = (dir) => readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    if (e.isDirectory()) return e.name === 'node_modules' || e.name.startsWith('.') ? [] : walk(join(dir, e.name));
    return e.name.endsWith('integration_test.go') ? [join(dir, e.name)] : [];
  });
  for (const mod of repoLayout().goModules) {
    if (!walk(join(root, mod)).length) continue;
    assert.ok(verify.includes(`if in_scope "$SCOPE_GO" ${mod}; then`), `${mod} 통합 테스트 줄이 scripts/verify.sh run_e2e 에 없다`);
  }
});

/*
 * 여기부터는 임시 저장소에서 실제 git 을 거친다. 파일 목록을 직접 넣는 위 시험은 git 이 무엇을 찍는지를 보지 못한다.
 * 저장소 모양은 verify-testrepo.mjs 의 SEED: Go(go-common, myworld-blog, myworld-yuunnmy), Gradle(myworld-common, myworld-gateway),
 * 웹앱(myworld-home-web, myworld-plan-ui-web). main 에 SEED 한 커밋, 작업은 pr 브랜치
 */
function inRepo(fn) {
  const repo = makeRepo();
  try {
    const scope = (opts = {}) => {
      const changed = changedSince({ cwd: repo.dir, ...opts }, {});
      return changed && { ...brief(selectScope(changed.files, repoLayout(repo.dir))), files: changed.files.sort() };
    };
    return fn(repo, scope);
  } finally {
    repo.cleanup();
  }
}
const units = ({ java, go, web, e2e }) => ({ java, go, web, e2e });

test('git: 자기 lockfile 이 없는 Windows 앱과 이름이 다른 새 앱은 웹 전부, package.json 이 없으면 전부', () => inRepo((repo, scope) => {
  repo.write('apps/myworld-notify-desktop/package.json', '{ "devDependencies": { "electron": "1" } }\n');
  assert.equal(scope().web, 'all', 'lockfile 이 없다');
  repo.write('apps/myworld-notify-desktop/package-lock.json', '{}\n');
  assert.deepEqual([scope().desktop, scope().web, scope().e2e], [true, [], false]);
  repo.write('apps/myworld-new-desktop/package.json', '{ "devDependencies": { "electron": "1" } }\n');
  repo.write('apps/myworld-new-desktop/package-lock.json', '{}\n');
  assert.equal(scope().web, 'all', '이름을 정해 둔 앱만 따로 본다');
  rmSync(join(repo.dir, 'apps/myworld-new-desktop/package.json'));
  assert.equal(scope().all, true);
}));

test('git: 서비스 → docs 로 옮기면 옛 서비스도 고른다', () => inRepo((repo, scope) => {
  repo.git('mv', 'myworld-gateway/src/main/java/JwtFilter.java', 'docs/Moved.java.md');
  repo.commit('mv');
  const s = scope();
  assert.deepEqual(s.files, ['docs/Moved.java.md', 'myworld-gateway/src/main/java/JwtFilter.java']);
  assert.deepEqual(units(s), { java: ['myworld-gateway'], go: [], web: [], e2e: true });
}));

test('git: 서비스 → 다른 서비스로 옮기면 둘 다 고른다 (고쳐서 옮겨도)', () => inRepo((repo, scope) => {
  repo.git('mv', 'myworld-blog/internal/draft.go', 'myworld-yuunnmy/internal/moved_draft.go');
  repo.write('myworld-yuunnmy/internal/moved_draft.go', `${readFileSync(join(repo.dir, 'myworld-yuunnmy/internal/moved_draft.go'), 'utf8')}// 한 줄 더함\n`);
  repo.commit('mv');
  assert.deepEqual(units(scope()), { java: [], go: ['myworld-blog', 'myworld-yuunnmy'], web: [], e2e: true });
}));

test('git: 앱 → 다른 앱으로 옮기면 둘 다 고른다', () => inRepo((repo, scope) => {
  repo.git('mv', 'apps/myworld-plan-ui-web/src/date.js', 'apps/myworld-home-web/src/date.js');
  repo.commit('mv');
  assert.deepEqual(units(scope()), { java: [], go: [], web: ['myworld-home-web', 'myworld-plan-ui-web'], e2e: true });
}));

test('git: 커밋 안 한 git mv (스테이징만 한 이동)도 옛 단위를 고른다', () => inRepo((repo, scope) => {
  repo.git('mv', 'myworld-gateway/src/main/java/JwtFilter.java', 'docs/Moved.java.md');
  assert.match(repo.git('status', '--short'), /^R /, 'git 은 이름 바꾸기로 본다');
  assert.deepEqual(units(scope()), { java: ['myworld-gateway'], go: [], web: [], e2e: true });
}));

test('git: 스테이징하지 않은 이동(옛 파일 지움 + 새 파일 추적 안 됨)도 둘 다 고른다', () => inRepo((repo, scope) => {
  repo.write('myworld-yuunnmy/internal/moved_draft.go', readFileSync(join(repo.dir, 'myworld-blog/internal/draft.go'), 'utf8'));
  rmSync(join(repo.dir, 'myworld-blog/internal/draft.go'));
  assert.deepEqual(units(scope()), { java: [], go: ['myworld-blog', 'myworld-yuunnmy'], web: [], e2e: true });
}));

test('git: 커밋한 이동 위에 커밋 안 한 이동을 더해도 모두 고른다', () => inRepo((repo, scope) => {
  repo.git('mv', 'myworld-blog/internal/draft.go', 'docs/draft.md');
  repo.commit('mv 1');
  repo.git('mv', 'apps/myworld-plan-ui-web/src/date.js', 'docs/date.md');
  assert.deepEqual(units(scope()), { java: [], go: ['myworld-blog'], web: ['myworld-plan-ui-web'], e2e: true });
}));

test('git: 한글·공백·따옴표가 든 파일 이름도 제 단위로 고른다 (git 이 이름을 따옴표로 감싸 바꿔 찍지 않게 읽는다)', () => inRepo((repo, scope) => {
  repo.write('myworld-blog/internal/한글 이름.go', '커밋한 파일\n');
  repo.commit('한글 이름');
  repo.write("apps/myworld-plan-ui-web/src/새 '화면'.jsx", '추적 안 된 파일\n');
  const s = scope();
  assert.deepEqual(s.files, ["apps/myworld-plan-ui-web/src/새 '화면'.jsx", 'myworld-blog/internal/한글 이름.go']);
  assert.deepEqual(units(s), { java: [], go: ['myworld-blog'], web: ['myworld-plan-ui-web'], e2e: true });
}));

test('git: 지우기만 해도 그 단위를 고른다', () => inRepo((repo, scope) => {
  repo.git('rm', '-q', 'myworld-blog/internal/post.go');
  repo.commit('rm');
  assert.deepEqual(units(scope()), { java: [], go: ['myworld-blog'], web: [], e2e: true });
  rmSync(join(repo.dir, 'myworld-common/src/main/java/Dates.java'));
  assert.deepEqual(units(scope()).java, 'all', '커밋 안 한 삭제');
}));

test('git: 복사 감지를 켠 설정(diff.renames=copies)에서도 옛 경로가 나온다', () => inRepo((repo, scope) => {
  repo.git('config', 'diff.renames', 'copies');
  repo.git('mv', 'myworld-gateway/src/main/java/JwtFilter.java', 'docs/Moved.java.md');
  repo.commit('mv');
  assert.deepEqual(units(scope()).java, ['myworld-gateway']);
}));

test('git: VERIFY_HEAD 로 커밋 범위만 볼 때도 옛 경로가 나온다', () => inRepo((repo, scope) => {
  const base = repo.git('rev-parse', 'HEAD');
  repo.git('mv', 'myworld-blog/internal/draft.go', 'docs/draft.md');
  const head = repo.commit('mv');
  assert.deepEqual(units(scope({ base, head })).go, ['myworld-blog']);
}));

test('git: 추적 안 된 go.work.sum 은 세지 않고, 커밋된 go.work.sum 은 Go 전부', () => inRepo((repo, scope) => {
  repo.write('go.work.sum', 'x\n');
  assert.deepEqual(scope().files, []);
  repo.commit('sum');
  assert.equal(scope().go, 'all');
}));

/*
 * 교차 merge: main 의 조상 P(문서)와 Hb(gateway 를 고침)는 서로 조상이 아니다. main 은 둘을 합친 커밋, pr 도 둘을 따로 합친 커밋.
 * revert 면 pr 쪽이 Hb 의 변경을 옛 내용으로 되돌린다
 */
function crissCross(repo, { revert }) {
  const file = 'myworld-gateway/src/main/java/JwtFilter.java';
  repo.git('checkout', '-q', '-b', 'p', 'main');
  repo.write('docs/p.md', 'p\n');
  const p = repo.commit('P');
  repo.git('checkout', '-q', '-b', 'hb', 'main');
  repo.write(file, 'changed\n');
  const hb = repo.commit('Hb');
  repo.git('checkout', '-q', 'main');
  repo.git('merge', '-q', '--no-ff', '-m', 'main: P + Hb', p, hb);
  repo.git('checkout', '-q', '-B', 'pr', p);
  repo.git('merge', '-q', '--no-ff', '-m', 'pr: P + Hb', hb);
  if (revert) repo.git('checkout', '-q', p, '--', file);
  else repo.write('myworld-blog/internal/draft.go', 'changed\n');
  repo.commit(revert ? 'revert Hb' : 'blog');
  assert.equal(repo.git('merge-base', '--all', 'HEAD', 'main').split('\n').length, 2);
  return { p, hb, file };
}

test('git: 교차 merge 로 main 의 변경을 되돌리면 그 단위를 고른다 (merge-base 하나로 읽으면 빠진다)', () => inRepo((repo, scope) => {
  const { p, file } = crissCross(repo, { revert: true });
  assert.equal(repo.git('diff', '--no-renames', '--name-only', p, 'HEAD'), '', 'merge-base 가운데 P 로 읽으면 바뀐 파일이 없다');
  const s = scope();
  assert.deepEqual(s.files, [file]);
  assert.deepEqual(units(s), { java: ['myworld-gateway'], go: [], web: [], e2e: true });
  const cur = currentScope({}, repoLayout(repo.dir), repo.dir);
  assert.equal(cur.scope.all, false);
  assert.match(cur.note, /머지 결과와 견줌/);
}));

test('git: 교차 merge 여도 main 쪽 변경은 고르지 않는다', () => inRepo((repo, scope) => {
  crissCross(repo, { revert: false });
  const s = scope();
  assert.deepEqual(s.files, ['myworld-blog/internal/draft.go']);
  assert.deepEqual(units(s), { java: [], go: ['myworld-blog'], web: [], e2e: true });
}));

test('git: main 보다 뒤처진 브랜치는 main 쪽 변경을 고르지 않고, 커밋 안 한 것은 더한다', () => inRepo((repo, scope) => {
  repo.write('myworld-blog/internal/draft.go', 'changed\n');
  repo.commit('pr: blog');
  repo.git('checkout', '-q', 'main');
  repo.write('myworld-common/src/main/java/Dates.java', 'changed\n');
  repo.write('apps/myworld-home-web/src/App.jsx', 'changed\n');
  repo.commit('main: common + home');
  repo.git('checkout', '-q', 'pr');
  assert.deepEqual(scope().files, ['myworld-blog/internal/draft.go']);
  repo.write('apps/myworld-plan-ui-web/src/date.js', 'uncommitted\n');
  repo.write('myworld-yuunnmy/internal/new.go', 'untracked\n');
  const s = scope();
  assert.deepEqual(s.files, ['apps/myworld-plan-ui-web/src/date.js', 'myworld-blog/internal/draft.go', 'myworld-yuunnmy/internal/new.go']);
  assert.deepEqual(units(s), { java: [], go: ['myworld-blog', 'myworld-yuunnmy'], web: ['myworld-plan-ui-web'], e2e: true });
  assert.equal(repo.git('rev-parse', '--abbrev-ref', 'HEAD'), 'pr', '머지해 보느라 작업 폴더를 건드리지 않는다');
}));

test('git: main 과 충돌하면 고르지 않고 전부', () => inRepo((repo, scope) => {
  repo.write('myworld-blog/internal/draft.go', 'pr side\n');
  repo.commit('pr');
  repo.git('checkout', '-q', 'main');
  repo.write('myworld-blog/internal/draft.go', 'main side\n');
  repo.commit('main');
  repo.git('checkout', '-q', 'pr');
  assert.equal(scope(), null, 'changedSince 가 null 을 준다');
  const cur = currentScope({}, repoLayout(repo.dir), repo.dir);
  assert.equal(cur.scope.all, true);
  assert.match(cur.note, /main 과 충돌/);
}));

test('git: main 과 공통 조상이 없으면 전부', () => inRepo((repo, scope) => {
  repo.git('checkout', '-q', '--orphan', 'lone');
  repo.commit('lone');
  assert.equal(scope(), null);
}));

test('git: VERIFY_BASE 를 주면 머지하지 않고 그 커밋부터 그대로 견준다', () => inRepo((repo) => {
  const base = repo.git('rev-parse', 'main');
  repo.write('docs/pr.md', 'pr\n');
  repo.commit('pr: docs');
  repo.git('checkout', '-q', 'main');
  repo.write('myworld-blog/internal/draft.go', 'main side\n');
  const main = repo.commit('main');
  repo.git('checkout', '-q', 'pr');
  const changed = changedSince({ cwd: repo.dir }, { VERIFY_BASE: main });
  assert.equal(changed.merged, false);
  assert.deepEqual(changed.files.sort(), ['docs/pr.md', 'myworld-blog/internal/draft.go']);
  assert.deepEqual(changedSince({ cwd: repo.dir }, { VERIFY_BASE: base }).files, ['docs/pr.md']);
  assert.equal(changedSince({ cwd: repo.dir }, {}).merged, true);
}));

test('git: 기준 브랜치가 없으면 전부', () => inRepo((repo) => {
  repo.git('checkout', '-q', '--detach');
  repo.git('branch', '-q', '-D', 'main', 'pr');
  assert.equal(changedSince({ cwd: repo.dir }, {}), null);
  assert.equal(currentScope({}, repoLayout(repo.dir), repo.dir).scope.all, true);
}));

test('git: 이름이 겹치는 다른 ref 가 있어도 기준은 원격 브랜치이고, 없으면 로컬 main 브랜치다', () => {
  const repo = makeRepo();
  try {
    const old = repo.git('rev-parse', 'main');
    repo.git('tag', 'origin/main', old);
    repo.git('tag', 'main', old);
    repo.git('checkout', '-q', '-B', 'work', 'refs/heads/main');
    repo.write('docs/new.md', '# 새 문서\n');
    const now = repo.commit('main 이 나아감');
    repo.git('update-ref', 'refs/heads/main', now);
    assert.equal(changedSince({ cwd: repo.dir }, {}).base, now, '로컬 main 브랜치');
    repo.write('docs/newer.md', '# 더 새 문서\n');
    const remote = repo.commit('원격 main 이 더 나아감');
    repo.git('update-ref', 'refs/remotes/origin/main', remote);
    assert.equal(changedSince({ cwd: repo.dir }, {}).base, remote, '원격 브랜치');
  } finally {
    repo.cleanup();
  }
});
