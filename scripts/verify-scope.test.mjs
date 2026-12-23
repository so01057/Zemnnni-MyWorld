/* node --test scripts/verify-scope.test.mjs — 바뀐 파일로 검증 단위를 고르는 규칙. git·네트워크를 쓰지 않는다 */
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { classify, forcedAllReason, repoLayout, report, selectScope, shellVars } from './verify-scope.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/* 지어낸 저장소 모양. 실제 목록은 맨 아래 시험이 저장소에서 읽어 본다 */
const LAYOUT = {
  goModules: ['go-common', 'myworld-blog', 'myworld-notify', 'myworld-plan', 'myworld-yuunnmy'],
  javaModules: ['myworld-common', 'myworld-gateway', 'myworld-auth'],
  webApps: ['myworld-home-web', 'myworld-plan-ui-web', 'myworld-yuunnmy-ui-web'],
  webCommon: ['myworld-ui-common'],
  pythonApps: ['myworld-yuunnmy-autopost'],
};
const pick = (...files) => selectScope(files, LAYOUT);
const brief = (s) => ({
  all: s.all, java: s.java.all ? 'all' : s.java.names, go: s.go.all ? 'all' : s.go.names, web: s.web.all ? 'all' : s.web.names,
  python: s.python, e2e: s.e2e,
});
const NONE = { all: false, java: [], go: [], web: [], python: false, e2e: false };

test('yuunnmy 서비스만: 그 Go 모듈과 스택', () => {
  const s = pick('myworld-yuunnmy/internal/review/blocks/plan.go', 'myworld-yuunnmy/internal/review/blocks/plan_test.go');
  assert.deepEqual(brief(s), { ...NONE, go: ['myworld-yuunnmy'], e2e: true });
});

test('plan 화면만: 그 앱과 스택', () => {
  const s = pick('apps/myworld-plan-ui-web/src/App.jsx');
  assert.deepEqual(brief(s), { ...NONE, web: ['myworld-plan-ui-web'], e2e: true });
});

test('go-common 과 go.work: Go 전부', () => {
  for (const f of ['go-common/notifyevent/publish.go', 'go.work']) {
    const s = pick(f);
    assert.deepEqual(brief(s), { ...NONE, go: 'all', e2e: true }, f);
    assert.deepEqual(s.go.names, LAYOUT.goModules, f);
  }
});

test('setup 이 만드는 go.work.sum 은 보지 않는다', () => {
  assert.deepEqual(brief(pick('go.work.sum')), NONE);
  assert.deepEqual(brief(pick('go.work.sum', 'myworld-blog/a.go')).go, ['myworld-blog']);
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
    assert.deepEqual(brief(pick(f)), { ...NONE, web: 'all', e2e: true }, f);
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
  assert.match(report(s, '시험'), /건너뜀 {2}java, go, web, python, e2e/);
});

test('단위 폴더 안의 문서는 그 단위로 본다', () => {
  assert.deepEqual(brief(pick('myworld-blog/README.md')).go, ['myworld-blog']);
  assert.equal(pick('apps/myworld-yuunnmy-autopost/README.md').python, true);
});

test('.github 와 scripts 의 검증·스택 스크립트: 전부', () => {
  for (const f of ['.github/workflows/verify.yml', '.github/CODEOWNERS', 'scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/dev-stack.sh', 'scripts/lint/engine.mjs', 'scripts/owner-gate.mjs']) {
    const s = pick(f, 'docs/README.md');
    assert.deepEqual(brief(s), { all: true, java: 'all', go: 'all', web: 'all', python: true, e2e: true }, f);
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

test('오토 포스팅 앱만: python 만, 스택은 띄우지 않는다', () => {
  assert.deepEqual(brief(pick('apps/myworld-yuunnmy-autopost/autopost/app.py')), { ...NONE, python: true });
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
