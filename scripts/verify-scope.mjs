#!/usr/bin/env node
/*
 * 바뀐 파일로 검증할 단위를 고른다. scripts/verify.sh 와 scripts/e2e-screens.mjs 가 같이 쓴다.
 *
 *   node scripts/verify-scope.mjs            고른 단위와 건너뛴 단위, 이유를 찍는다 (dry-run)
 *   node scripts/verify-scope.mjs --shell    verify.sh 가 eval 할 SCOPE_* 변수와 위 보고를 찍는다
 *   node scripts/verify-scope.mjs --json     고른 결과를 JSON 으로
 *
 * 기준: VERIFY_BASE(없으면 E2E_SCREENS_BASE), 없으면 origin/main(또는 main)과의 merge-base 부터 작업 트리까지
 * (커밋 안 한 것, 추적 안 된 새 파일 포함). VERIFY_HEAD(없으면 E2E_SCREENS_HEAD)가 있으면 기준..HEAD 커밋만 본다.
 *
 * 규칙(classify). 서비스·앱 목록은 저장소에서 읽는다(go.work, settings.gradle, apps/ 아래 폴더).
 *   go.work 의 Go 서비스 폴더              → 그 모듈의 gofmt·vet·test 와 통합 테스트
 *   go-common/, go.work                    → Go 전부 (go.work.sum 은 setup 이 만들고 커밋하지 않는 파일이라 보지 않는다)
 *   settings.gradle 의 Gradle 모듈 폴더    → 그 모듈. myworld-common/ 과 루트 Gradle 파일은 Java 전부
 *   apps/<Vite 앱>/                        → 그 앱 빌드와 그 앱의 *.test.js
 *   apps/myworld-ui-common/, 루트 npm 파일 → 웹 전부
 *   apps/<Python 앱>/                      → 그 앱의 pytest
 *   k8s/                                   → lint (k8s-local-guard 자체 검사가 lint 에 들어 있다)
 *   docs/, 단위 폴더 밖의 *.md             → lint 만
 *   scripts/e2e-smoke.mjs, e2e-screens.mjs → 스택·스모크·화면 (화면은 e2e-screens.mjs 가 앱을 고른다)
 *   .github/, 그 밖의 scripts/, 규칙에 없는 경로 → 전부
 * lint 는 늘 저장소 전체를 본다. 스택 기동과 게이트웨이 스모크는 서비스·화면·스모크 가운데 하나라도 바뀌면 전체 서비스로 돈다.
 * VERIFY_ALL=1 이거나 CI 의 push·schedule·workflow_dispatch 실행이면, 기준 커밋을 못 찾으면 전부.
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

export const SCREENS_SCRIPT = 'scripts/e2e-screens.mjs';
const SMOKE_SCRIPT = 'scripts/e2e-smoke.mjs';
const GO_COMMON = 'go-common';
const JAVA_COMMON = 'myworld-common';
const ROOT_GO_FILES = ['go.work'];
/* setup(go mod download)이 만들고 커밋하지 않는 파일. 워크트리마다 추적 안 된 채로 있어, 보면 로컬에서는 늘 Go 전부가 된다 */
const GENERATED_FILES = ['go.work.sum'];
const ROOT_GRADLE_FILES = ['build.gradle', 'settings.gradle', 'gradle.properties', 'gradlew', 'gradlew.bat'];
const ROOT_NPM_FILES = ['package.json', 'package-lock.json', '.npmrc'];
/* 전부 도는 경로 가운데 화면 e2e 도 모든 앱을 도는 것. 스택 기동과 실행기가 달라질 수 있다 */
const SCREENS_ALL_PATHS = [
  'scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/dev-stack.sh', 'scripts/e2e-prod-guard.mjs', '.github/workflows/verify.yml',
];
const FULL_EVENTS = ['push', 'schedule', 'workflow_dispatch'];
const SAFE_NAME = /^[A-Za-z0-9_-]+$/;

export function git(...args) {
  return execFileSync('git', args, { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 64 * 1024 * 1024 }).trim();
}

/* 저장소에서 읽은 단위 목록: { goModules, javaModules, webApps, webCommon, pythonApps } */
export function repoLayout(dir = root) {
  const read = (p) => (existsSync(join(dir, p)) ? readFileSync(join(dir, p), 'utf8') : '');
  const goModules = [...read('go.work').matchAll(/^\s*\.\/([A-Za-z0-9_-]+)\s*$/gm)].map((m) => m[1]);
  const javaModules = [...read('settings.gradle').matchAll(/^\s*include\s+['"]:?([A-Za-z0-9_-]+)['"]/gm)].map((m) => m[1]);
  const webApps = [];
  const webCommon = [];
  const pythonApps = [];
  const appsDir = join(dir, 'apps');
  for (const e of existsSync(appsDir) ? readdirSync(appsDir, { withFileTypes: true }) : []) {
    if (!e.isDirectory() || !SAFE_NAME.test(e.name)) continue;
    const pkg = read(`apps/${e.name}/package.json`);
    if (pkg) (pkg.includes('"vite"') ? webApps : webCommon).push(e.name);
    else if (existsSync(join(appsDir, e.name, 'requirements-dev.txt'))) pythonApps.push(e.name);
  }
  return { goModules, javaModules, webApps: webApps.sort(), webCommon: webCommon.sort(), pythonApps: pythonApps.sort() };
}

/*
 * 파일 하나 → { unit, name?, screensAll?, why }.
 * unit: all | go | goAll | java | javaAll | web | webAll | python | k8s | docs | smoke | screens | generated
 */
export function classify(file, layout) {
  const f = file.replace(/\\/g, '/');
  const [top, second] = f.split('/');
  const nested = f.includes('/');
  const all = (why) => ({ unit: 'all', screensAll: SCREENS_ALL_PATHS.includes(f), why });

  if (top === '.github') return all('.github/ 는 전부');
  if (f === SCREENS_SCRIPT) return { unit: 'screens', why: '화면 e2e 스크립트' };
  if (f === SMOKE_SCRIPT) return { unit: 'smoke', why: '게이트웨이 스모크 스크립트' };
  if (top === 'scripts') return all('scripts/ 의 검증·스택 스크립트는 전부');
  if (!nested && ROOT_NPM_FILES.includes(f)) return { unit: 'webAll', screensAll: true, why: '루트 npm 파일은 웹 전부' };
  if (!nested && GENERATED_FILES.includes(f)) return { unit: 'generated', why: 'setup 이 만드는 파일이라 보지 않는다' };
  if (!nested && ROOT_GO_FILES.includes(f)) return { unit: 'goAll', why: 'go.work 는 Go 전부' };
  if ((!nested && ROOT_GRADLE_FILES.includes(f)) || top === 'gradle') return { unit: 'javaAll', why: '루트 Gradle 파일은 Java 전부' };
  if (nested && top === GO_COMMON && layout.goModules.includes(top)) return { unit: 'goAll', why: `${GO_COMMON} 은 Go 전부` };
  if (nested && layout.goModules.includes(top)) return { unit: 'go', name: top, why: 'Go 서비스' };
  if (nested && top === JAVA_COMMON && layout.javaModules.includes(top)) return { unit: 'javaAll', why: `${JAVA_COMMON} 은 Java 전부` };
  if (nested && layout.javaModules.includes(top)) return { unit: 'java', name: top, why: 'Gradle 모듈' };
  if (top === 'apps') {
    const inApp = f.split('/').length > 2;
    if (inApp && layout.webApps.includes(second)) return { unit: 'web', name: second, why: '웹앱' };
    if (inApp && layout.webCommon.includes(second)) return { unit: 'webAll', screensAll: true, why: `${second} 은 웹 전부` };
    if (inApp && layout.pythonApps.includes(second)) return { unit: 'python', name: second, why: 'Python 앱' };
    return all('apps/ 아래 어느 앱인지 정할 수 없는 경로');
  }
  if (top === 'k8s' && nested) return { unit: 'k8s', why: 'k8s 매니페스트는 lint(k8s-local-guard)' };
  if (top === 'docs' && nested) return { unit: 'docs', why: '문서는 lint 만' };
  if (f.endsWith('.md')) return { unit: 'docs', why: '문서는 lint 만' };
  return all('규칙에 없는 경로');
}

const emptyScope = () => ({
  all: false,
  java: { all: false, names: [] },
  go: { all: false, names: [] },
  web: { all: false, names: [] },
  python: false,
  k8s: false,
  smoke: false,
  screens: false,
  e2e: false,
  reasons: [],
});

export function allScope(reason, layout) {
  return {
    ...emptyScope(),
    all: true,
    java: { all: true, names: [...layout.javaModules] },
    go: { all: true, names: [...layout.goModules] },
    web: { all: true, names: [...layout.webApps] },
    python: true,
    k8s: true,
    smoke: true,
    screens: true,
    e2e: true,
    reasons: [reason],
  };
}

/* 바뀐 파일 목록 → 검증 범위. names 는 저장소 목록 순서 */
export function selectScope(files, layout) {
  const groups = new Map();
  const picked = { java: new Set(), go: new Set(), web: new Set() };
  const s = emptyScope();
  for (const file of files) {
    const c = classify(file, layout);
    if (c.unit === 'all') return allScope(`${file.replace(/\\/g, '/')}: ${c.why}`, layout);
    const key = c.name ? `${c.unit}:${c.name}` : c.unit;
    const g = groups.get(key) ?? { ...c, file: file.replace(/\\/g, '/'), count: 0 };
    g.count += 1;
    groups.set(key, g);
    if (c.unit === 'go' || c.unit === 'java' || c.unit === 'web') picked[c.unit].add(c.name);
    else if (c.unit === 'goAll') s.go.all = true;
    else if (c.unit === 'javaAll') s.java.all = true;
    else if (c.unit === 'webAll') s.web.all = true;
    else if (c.unit === 'python') s.python = true;
    else if (c.unit === 'k8s') s.k8s = true;
    else if (c.unit === 'smoke') s.smoke = true;
    else if (c.unit === 'screens') s.screens = true;
  }
  s.go.names = layout.goModules.filter((m) => s.go.all || picked.go.has(m));
  s.java.names = layout.javaModules.filter((m) => s.java.all || picked.java.has(m));
  s.web.names = layout.webApps.filter((a) => s.web.all || picked.web.has(a));
  s.e2e = Boolean(s.go.names.length || s.java.names.length || s.web.names.length || s.smoke || s.screens);
  s.reasons = [...groups.values()].map((g) => `${g.name ?? g.unit}: ${g.why} (${g.file}${g.count > 1 ? ` 외 ${g.count - 1}개` : ''})`);
  return s;
}

/* 전부 돌아야 하면 그 이유, 아니면 null. screens 면 화면 e2e 의 E2E_SCREENS_ALL 도 본다 */
export function forcedAllReason(env = process.env, { screens = false } = {}) {
  if (env.VERIFY_ALL === '1') return 'VERIFY_ALL=1';
  if (screens && env.E2E_SCREENS_ALL === '1') return 'E2E_SCREENS_ALL=1';
  if (FULL_EVENTS.includes(env.GITHUB_EVENT_NAME)) return `CI ${env.GITHUB_EVENT_NAME} 실행은 전부 돈다`;
  return null;
}

/*
 * main과 갈라진 뒤 바뀐 파일 → { base, head, range, files }. head 가 없으면 작업 트리까지(커밋 안 한 것, 추적 안 된 새 파일 포함),
 * 있으면 기준..head 커밋만 본다(지난 PR로 규칙을 시험할 때). 기준을 못 찾으면 null
 */
export function changedSince({ base, head } = {}, env = process.env) {
  base ??= env.VERIFY_BASE || env.E2E_SCREENS_BASE || undefined;
  head ??= env.VERIFY_HEAD || env.E2E_SCREENS_HEAD || undefined;
  try {
    if (!base) {
      for (const ref of ['origin/main', 'main']) {
        try { base = git('merge-base', head || 'HEAD', ref); break; } catch { /* 다음 기준 */ }
      }
    }
    if (!base) return null;
    const range = head ? [base, head] : [base];
    const diff = git('diff', '--name-only', ...range);
    const untracked = head ? '' : git('ls-files', '--others', '--exclude-standard');
    const files = [...new Set([diff, untracked].join('\n').split('\n').filter(Boolean))];
    return { base, head, range, files };
  } catch {
    return null;
  }
}

/* 환경과 git 으로 지금 검증 범위를 정한다 → { scope, note } */
export function currentScope(env = process.env, layout = repoLayout()) {
  const forced = forcedAllReason(env);
  if (forced) return { scope: allScope(forced, layout), note: forced };
  const changed = changedSince({}, env);
  if (!changed) {
    const reason = 'main과의 기준 커밋을 찾지 못했다(얕은 clone 등)';
    return { scope: allScope(reason, layout), note: reason };
  }
  return { scope: selectScope(changed.files, layout), note: `기준 ${changed.base.slice(0, 9)}, 바뀐 파일 ${changed.files.length}개` };
}

const list = (part) => (part.all ? '전부' : part.names.join(', '));

/* 무엇을 왜 골랐고 무엇을 건너뛰는지 */
export function report(scope, note) {
  const run = ['lint: 늘 저장소 전체'];
  const skip = [];
  for (const [key, label] of [['java', 'java'], ['go', 'go'], ['web', 'web']]) {
    if (scope[key].names.length) run.push(`${label}: ${list(scope[key])}`);
    else skip.push(label);
  }
  if (scope.python) run.push('python: 오토 포스팅 pytest');
  else skip.push('python');
  if (scope.e2e) {
    const it = scope.go.names.length ? `, Go 통합 테스트 ${list(scope.go)}` : '';
    run.push(`e2e(verify:e2e·verify:full 일 때): 스택과 게이트웨이 스모크는 전체 서비스${it}, 화면은 e2e-screens.mjs 가 고른다`);
  } else skip.push('e2e(스택·스모크·화면)');
  const lines = [`▶ 검증 범위 (scripts/verify-scope.mjs): ${scope.all ? '전부' : '바뀐 단위만'} — ${note}`];
  for (const r of scope.reasons) lines.push(`  이유  ${r}`);
  if (!scope.reasons.length) lines.push('  이유  바뀐 파일이 없다');
  for (const r of run) lines.push(`  돈다  ${r}`);
  if (skip.length) lines.push(`  건너뜀  ${skip.join(', ')} (바뀐 파일이 없다. 전부 돌리려면 VERIFY_ALL=1)`);
  return lines.join('\n');
}

/* verify.sh 가 eval 하는 글. 값은 저장소에서 읽은 이름뿐이고 SAFE_NAME 으로 한 번 더 거른다 */
export function shellVars(scope, note) {
  const names = (part) => (part.all ? 'all' : part.names.filter((n) => SAFE_NAME.test(n)).join(' '));
  const eof = 'VERIFY_SCOPE_REPORT_EOF';
  const text = report(scope, note).split('\n').filter((l) => l.trim() !== eof).join('\n');
  return [
    `SCOPE_ALL=${scope.all ? 1 : 0}`,
    `SCOPE_JAVA='${names(scope.java)}'`,
    `SCOPE_GO='${names(scope.go)}'`,
    `SCOPE_WEB='${names(scope.web)}'`,
    `SCOPE_PYTHON=${scope.python ? 1 : 0}`,
    `SCOPE_E2E=${scope.e2e ? 1 : 0}`,
    `cat <<'${eof}'`,
    '',
    text,
    eof,
  ].join('\n');
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const { scope, note } = currentScope();
  const mode = process.argv[2];
  if (mode === '--shell') console.log(shellVars(scope, note));
  else if (mode === '--json') console.log(JSON.stringify({ ...scope, note }, null, 2));
  else console.log(report(scope, note));
}
