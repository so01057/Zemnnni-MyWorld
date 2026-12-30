#!/usr/bin/env node
/*
 * 바뀐 파일로 검증할 단위를 고른다. scripts/verify.sh 와 scripts/e2e-screens.mjs 가 같이 쓴다.
 *
 *   node scripts/verify-scope.mjs            고른 단위와 건너뛴 단위, 이유를 찍는다 (dry-run)
 *   node scripts/verify-scope.mjs --shell    verify.sh 가 eval 할 SCOPE_* 변수와 위 보고를 찍는다
 *   node scripts/verify-scope.mjs --json     고른 결과를 JSON 으로
 *
 * 기준: origin/main(또는 main)의 끝. 바뀐 파일은 "main 에 HEAD 를 머지하면 main 에서 실제로 바뀌는 파일"(main 끝과 머지 결과 트리의 차이)에
 * 작업 트리의 커밋 안 한 것과 추적 안 된 새 파일을 더한 것이다. merge-base 부터 읽지 않으므로 merge-base 가 둘 이상인 교차 merge 도,
 * main 보다 뒤처진 브랜치도 같은 방식으로 고른다. main 과 충돌하면 고르지 않고 전부 돈다.
 * (scripts/owner-gate.mjs 는 이 머지 결과에 merge-base 부터 head 까지 바뀐 파일을 더해 판정한다. 여기서는 머지 결과만 본다.)
 * VERIFY_BASE(없으면 E2E_SCREENS_BASE)를 주면 머지하지 않고 그 커밋부터 작업 트리까지를 그대로 견준다.
 * VERIFY_HEAD(없으면 E2E_SCREENS_HEAD)가 있으면 작업 트리 대신 그 커밋을 본다.
 * 바뀐 파일은 이름 바꾸기 감지를 끄고(--no-renames) 읽는다. 켜 두면 옮긴 파일의 옛 경로가 빠져, 파일을 잃은 단위가 검증에서 빠진다.
 *
 * 규칙(classify). 서비스·앱 목록은 저장소에서 읽는다(go.work, settings.gradle, apps/ 아래 폴더).
 *   go.work 의 Go 서비스 폴더              → 그 모듈의 gofmt·vet·test 와 통합 테스트
 *   go-common/, go.work, go.work.sum       → Go 전부 (setup 이 만든 추적 안 된 go.work.sum 은 바뀐 파일로 세지 않는다)
 *   settings.gradle 의 Gradle 모듈 폴더    → 그 모듈. myworld-common/ 과 루트 Gradle 파일은 Java 전부
 *   apps/<Vite 앱>/                        → 그 앱 빌드와 그 앱의 *.test.js
 *   apps/myworld-ui-common/, 루트 npm 파일 → 웹 전부
 *   apps/<Python 앱>/                      → 그 앱의 pytest
 *   apps/myworld-notify-desktop/           → 그 앱의 npm ci 와 시험(desktop). 화면 앱이 아니라 웹 빌드와 e2e 는 돌지 않는다.
 *                                            알림 화면(apps/myworld-notify-ui-web)이나 웹 전부를 고르면 이것도 돈다
 *   k8s/                                   → lint (k8s-local-guard 자체 검사가 lint 에 들어 있다)
 *   myworld-stt/                           → lint 만. 우리 코드 없이 이미지만 만드는 폴더다. 이미지 빌드와 받아쓰기 요청 시험은
 *                                            .github/workflows/stt-image.yml 이 그 폴더가 바뀐 PR에서 따로 돈다
 *   apps/myworld-notify-pet/               → lint 만. Rust 앱의 빌드와 시험은 .github/workflows/notify-pet.yml 이
 *                                            그 폴더가 바뀐 PR에서 따로 돈다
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
/*
 * 루트 workspaces 밖에서 자기 package-lock.json 으로 설치하는 앱. Vite 화면도 공통 UI 도 아니다.
 * 이름으로만 정한다. apps/ 아래 새 폴더를 모양만 보고 여기 넣으면 화면 검증을 조용히 건너뛸 수 있다
 */
const DESKTOP_APP = 'myworld-notify-desktop';
/* 데스크톱 앱의 시험이 읽는 화면 앱(제목 형식 src/lib/rooms.js). 이 앱이 돌면 데스크톱 시험도 돈다.
   공통 UI 의 색 토큰도 읽는데, 공통 UI 가 바뀌면 웹 전부라 이 앱도 골라진다 */
const DESKTOP_READS = 'myworld-notify-ui-web';
/*
 * 우리 코드 없이 이미지만 만드는 폴더(받아쓰기 서비스). go.work 에도 settings.gradle 에도 없고, verify 가 돌릴 시험이 없다.
 * 빌드와 요청 시험은 .github/workflows/stt-image.yml 이 한다. 이름으로만 정한다
 */
const IMAGE_FOLDERS = ['myworld-stt'];
/* 자기 워크플로(.github/workflows/notify-pet.yml)가 Windows 에서 빌드하고 시험하는 Rust 앱. 이름으로만 정한다 */
const RUST_APPS = ['myworld-notify-pet'];
const ROOT_GO_FILES = ['go.work', 'go.work.sum'];
/* setup(go mod download)이 만들고 커밋하지 않는 파일. 워크트리마다 추적 안 된 채로 있어, 세면 로컬에서는 늘 Go 전부가 된다. 추적 안 된 것만 뺀다 */
const UNTRACKED_GENERATED = ['go.work.sum'];
const ROOT_GRADLE_FILES = ['build.gradle', 'settings.gradle', 'gradle.properties', 'gradlew', 'gradlew.bat'];
const ROOT_NPM_FILES = ['package.json', 'package-lock.json', '.npmrc'];
/* 전부 도는 경로 가운데 화면 e2e 도 모든 앱을 도는 것. 스택 기동과 실행기가 달라질 수 있다 */
const SCREENS_ALL_PATHS = [
  'scripts/verify.sh', 'scripts/verify-scope.mjs', 'scripts/dev-stack.sh', 'scripts/e2e-prod-guard.mjs', '.github/workflows/verify.yml',
];
const FULL_EVENTS = ['push', 'schedule', 'workflow_dispatch'];
const SAFE_NAME = /^[A-Za-z0-9_-]+$/;

/* dir 저장소에서 git 을 돈다. gitRaw 는 출력을 다듬지 않는다(-z 출력용) */
export function gitRaw(dir, ...args) {
  return execFileSync('git', args, { cwd: dir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 64 * 1024 * 1024 });
}
export const gitIn = (dir, ...args) => gitRaw(dir, ...args).trim();
export const git = (...args) => gitIn(root, ...args);

/*
 * 바뀐 파일을 읽는 git diff 는 늘 이 옵션으로: 이름 바꾸기·복사 감지를 꺼서 옮긴 파일의 옛 경로와 새 경로가 다 나오게 하고,
 * -z 로 읽어 한글·따옴표가 든 이름을 git 이 따옴표로 감싸 바꿔 찍지 않게 한다(감싸면 어느 단위인지 알 수 없다)
 */
export const DIFF_NAMES = ['diff', '--no-renames', '--name-only', '-z'];

/* 저장소에서 읽은 단위 목록: { goModules, javaModules, webApps, webCommon, desktopApps, pythonApps } */
export function repoLayout(dir = root) {
  const read = (p) => (existsSync(join(dir, p)) ? readFileSync(join(dir, p), 'utf8') : '');
  const goModules = [...read('go.work').matchAll(/^\s*\.\/([A-Za-z0-9_-]+)\s*$/gm)].map((m) => m[1]);
  const javaModules = [...read('settings.gradle').matchAll(/^\s*include\s+['"]:?([A-Za-z0-9_-]+)['"]/gm)].map((m) => m[1]);
  const webApps = [];
  const webCommon = [];
  const desktopApps = [];
  const pythonApps = [];
  const appsDir = join(dir, 'apps');
  for (const e of existsSync(appsDir) ? readdirSync(appsDir, { withFileTypes: true }) : []) {
    if (!e.isDirectory() || !SAFE_NAME.test(e.name)) continue;
    const pkg = read(`apps/${e.name}/package.json`);
    if (pkg && e.name === DESKTOP_APP && existsSync(join(appsDir, e.name, 'package-lock.json'))) desktopApps.push(e.name);
    else if (pkg) (pkg.includes('"vite"') ? webApps : webCommon).push(e.name);
    else if (existsSync(join(appsDir, e.name, 'requirements-dev.txt'))) pythonApps.push(e.name);
  }
  return { goModules, javaModules, webApps: webApps.sort(), webCommon: webCommon.sort(), desktopApps, pythonApps: pythonApps.sort() };
}

/*
 * 파일 하나 → { unit, name?, screensAll?, why }.
 * unit: all | go | goAll | java | javaAll | web | webAll | desktop | python | k8s | image | docs | smoke | screens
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
    if (inApp && layout.desktopApps.includes(second)) return { unit: 'desktop', name: second, why: '따로 설치하는 데스크톱 앱' };
    if (inApp && layout.pythonApps.includes(second)) return { unit: 'python', name: second, why: 'Python 앱' };
    if (inApp && RUST_APPS.includes(second)) return { unit: 'image', why: 'Rust 앱은 lint 만 (빌드와 시험은 notify-pet 워크플로)' };
    return all('apps/ 아래 어느 앱인지 정할 수 없는 경로');
  }
  if (top === 'k8s' && nested) return { unit: 'k8s', why: 'k8s 매니페스트는 lint(k8s-local-guard)' };
  if (nested && IMAGE_FOLDERS.includes(top)) return { unit: 'image', why: '이미지 폴더는 lint 만 (빌드와 요청 시험은 stt-image 워크플로)' };
  if (top === 'docs' && nested) return { unit: 'docs', why: '문서는 lint 만' };
  if (f.endsWith('.md')) return { unit: 'docs', why: '문서는 lint 만' };
  return all('규칙에 없는 경로');
}

const emptyScope = () => ({
  all: false,
  java: { all: false, names: [] },
  go: { all: false, names: [] },
  web: { all: false, names: [] },
  desktop: false,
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
    desktop: true,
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
    else if (c.unit === 'desktop') s.desktop = true;
    else if (c.unit === 'python') s.python = true;
    else if (c.unit === 'k8s') s.k8s = true;
    else if (c.unit === 'smoke') s.smoke = true;
    else if (c.unit === 'screens') s.screens = true;
  }
  s.go.names = layout.goModules.filter((m) => s.go.all || picked.go.has(m));
  s.java.names = layout.javaModules.filter((m) => s.java.all || picked.java.has(m));
  s.web.names = layout.webApps.filter((a) => s.web.all || picked.web.has(a));
  s.desktop ||= s.web.names.includes(DESKTOP_READS);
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
 * base 에 head 를 머지한 결과 트리(작업 폴더와 인덱스를 건드리지 않는다, git 2.38 이상). 충돌하거나 공통 조상이 없거나 git 이 실패하면 null
 */
export function mergedTree(dir, base, head) {
  try {
    const tree = gitIn(dir, 'merge-tree', '--write-tree', '--no-messages', base, head);
    return /^[0-9a-f]{40,64}$/.test(tree) ? tree : null;
  } catch {
    return null;
  }
}

/*
 * main 에 머지하면 바뀌는 파일 → { base, head, range, files, merged }. base 는 main 끝(refs/remotes/origin/main, 없으면 refs/heads/main)이고,
 * files 는 main 끝과 "main 에 head 를 머지한 결과"의 차이다. head 가 없으면 HEAD 를 머지해 보고, 작업 트리의 커밋 안 한 것
 * (스테이징한 것 포함)과 추적 안 된 새 파일을 더한다. 옮기거나 지운 파일은 옛 경로도 나온다.
 * base 를 직접 주면 머지하지 않고 base 부터 head(없으면 작업 트리)까지를 그대로 견준다(verify-reuse.mjs, 지난 PR로 규칙을 시험할 때).
 * range 는 e2e-screens.mjs 가 제 파일의 바뀐 줄을 읽을 때 git diff 에 넘기는 범위다.
 * 기준을 못 찾거나 main 과 충돌하면 null(전부 돈다). cwd 는 시험용
 */
export function changedSince({ base, head, cwd = root } = {}, env = process.env) {
  base ??= env.VERIFY_BASE || env.E2E_SCREENS_BASE || undefined;
  head ??= env.VERIFY_HEAD || env.E2E_SCREENS_HEAD || undefined;
  try {
    const names = (...range) => gitRaw(cwd, ...DIFF_NAMES, ...range, '--').split('\0');
    const merged = !base;
    let diff;
    if (base) {
      diff = names(...(head ? [base, head] : [base]));
    } else {
      for (const ref of ['refs/remotes/origin/main', 'refs/heads/main']) {
        try { base = gitIn(cwd, 'rev-parse', '--verify', '--quiet', `${ref}^{commit}`); } catch { continue; }
        if (base) break;
      }
      if (!base) return null;
      const tree = mergedTree(cwd, base, head || 'HEAD');
      if (!tree) return null;
      diff = [...names(base, tree), ...(head ? [] : names('HEAD'))];
    }
    const range = head ? [base, head] : [base];
    const untracked = head ? [] : gitRaw(cwd, 'ls-files', '--others', '--exclude-standard', '-z').split('\0').filter((f) => !UNTRACKED_GENERATED.includes(f));
    const files = [...new Set([...diff, ...untracked].filter(Boolean))];
    return { base, head, range, files, merged };
  } catch {
    return null;
  }
}

/* 환경과 git 으로 지금 검증 범위를 정한다 → { scope, note } */
export function currentScope(env = process.env, layout = repoLayout(), cwd = root) {
  const forced = forcedAllReason(env);
  if (forced) return { scope: allScope(forced, layout), note: forced };
  const changed = changedSince({ cwd }, env);
  if (!changed) {
    const reason = 'main 에 머지한 결과를 만들지 못했다(얕은 clone, 기준 없음, main 과 충돌)';
    return { scope: allScope(reason, layout), note: reason };
  }
  return { scope: selectScope(changed.files, layout), note: `기준 ${changed.base.slice(0, 9)}${changed.merged ? '(main 끝, 머지 결과와 견줌)' : ''}, 바뀐 파일 ${changed.files.length}개` };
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
  if (scope.desktop) run.push(`desktop: apps/${DESKTOP_APP} 의 npm ci 와 시험`);
  else skip.push('desktop');
  if (scope.python) run.push('python: 오토 포스팅 pytest');
  else skip.push('python');
  if (scope.e2e) {
    const it = scope.go.names.length ? `, Go 통합 테스트 ${list(scope.go)}` : '';
    run.push(`e2e(verify:e2e·verify:full 일 때): 스택과 게이트웨이 스모크는 전체 서비스${it}, 화면은 e2e-screens.mjs 가 고른다`);
  } else skip.push('e2e(스택·스모크·화면)');
  const lines = [`▶ 검증 범위 (scripts/verify-scope.mjs): ${scope.all ? '전부' : '바뀐 단위만'} — ${note}`];
  /* 파일 이름에 든 제어 문자(줄바꿈 등)는 찍을 때만 ? 로 바꾼다. 판정은 원래 이름으로 이미 끝났다 */
  for (const r of scope.reasons) lines.push(`  이유  ${r.replace(/[\u0000-\u001f\u007f]/g, '?')}`);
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
    `SCOPE_DESKTOP=${scope.desktop ? 1 : 0}`,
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
