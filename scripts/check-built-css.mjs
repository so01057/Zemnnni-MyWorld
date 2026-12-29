#!/usr/bin/env node
/*
 * 빌드한 화면 앱에 ui-common 의 CSS 가 빠지지 않았는지 본다. scripts/verify.sh web 이 빌드 바로 뒤에 부른다.
 *
 *   node scripts/check-built-css.mjs <앱별 빌드 결과가 든 폴더>    예: <폴더>/myworld-plan-ui-web/assets/*.js, *.css
 *
 * CSS 를 부르는 js 가 다시 내보내기만 하면 Rollup 이 그 파일을 건너뛰고 CSS 도 함께 빠진다(ui-common package.json 의 sideEffects).
 * dev 서버에서는 빠지지 않아 화면 시험에 드러나지 않는다.
 *
 * 짝은 apps/myworld-ui-common/src 의 CSS 에서 읽는다. 파일마다 그 파일에만 있는 클래스(이름에 - 가 든 것, 앱의 CSS 에도 있는 이름은 뺀다)를
 * 모으고, 빌드한 JS 가 그 클래스를 쓰는데 빌드한 CSS 에 규칙이 없으면 떨어진다. JS 가 이름의 끝을 붙여 만드는 클래스
 * (`myworld-photo-placeholder-${state}`)는 마지막 - 까지가 JS 에 있으면 쓰는 것으로 본다. 클래스가 없는 파일(themeTokens.css)은
 * 그 파일이 정하는 CSS 변수를 var() 로 쓰는지로 본다.
 *
 * 검사가 살아 있는지는 ui-common 의 소스로 본다: CSS 파일을 하나씩 빼고 지은 것처럼 꾸며, 빠진 그 파일을 잡지 못하면 조용히 넘기지 않고 떨어진다.
 */
import { readdirSync, readFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const appsDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'apps');
const COMMON = 'myworld-ui-common';
/* 공통 UI 를 쓰지 않고 Vite 로 빌드하지도 않는 앱. 이 앱의 CSS 에 같은 이름이 있다고 그 이름을 검사에서 빼지 않는다 */
const NOT_BUILT = ['myworld-notify-desktop'];

/* dir 아래에서 ext 로 끝나는 파일 경로. node_modules 와 dist 는 보지 않는다 */
function filesIn(dir, ext) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    if (e.isDirectory()) return ['node_modules', 'dist'].includes(e.name) ? [] : filesIn(join(dir, e.name), ext);
    return e.name.endsWith(ext) ? [join(dir, e.name)] : [];
  });
}
const readAll = (dir, ext) => filesIn(dir, ext).map((f) => readFileSync(f, 'utf8')).join('\n');

/* 주석과 문자열을 뺀 CSS 에서 클래스 이름과 정하는 변수 이름을 읽는다 */
function namesIn(css) {
  const code = css.replace(/\/\*[\s\S]*?\*\//g, ' ').replace(/"[^"]*"|'[^']*'/g, '""');
  return {
    classes: new Set([...code.matchAll(/\.([A-Za-z_][\w-]*)/g)].map((m) => m[1])),
    vars: new Set([...code.matchAll(/(?<![\w-])(--[\w-]+)\s*:/g)].map((m) => m[1])),
  };
}

/* CSS 파일마다 { file, classes, vars }: 다른 ui-common CSS 와 앱 CSS(others)에는 없는 이름만 */
function ownNames(sheets, others) {
  const outside = namesIn(others);
  const read = sheets.map((s) => ({ file: s.file, ...namesIn(s.css) }));
  return read.map(({ file, ...names }) => {
    const own = (kind) => [...names[kind]].filter((n) => n.includes('-') && !outside[kind].has(n)
      && !read.some((r) => r.file !== file && r[kind].has(n)));
    const classes = own('classes');
    return { file, classes, vars: classes.length ? [] : own('vars') };
  });
}

/* 빌드 결과에서 쓰는데 규칙이 없는 것: [{ file, names }] */
function missingSheets(pairs, js, css) {
  const built = namesIn(css);
  const inJs = new Set(js.match(/[\w-]+/g));
  /* 이름 그대로 있거나, 마지막 - 까지만 있고 끝은 JS 가 붙인다 */
  const used = (c) => inJs.has(c) || inJs.has(c.slice(0, c.lastIndexOf('-') + 1));
  const usedVars = new Set([...`${js}\n${css}`.matchAll(/var\(\s*(--[\w-]+)/g)].map((m) => m[1]));
  return pairs.map(({ file, classes, vars }) => ({
    file,
    names: [
      ...classes.filter((c) => used(c) && !built.classes.has(c)).map((c) => `.${c}`),
      ...vars.filter((v) => usedVars.has(v) && !built.vars.has(v)),
    ],
  })).filter((m) => m.names.length);
}

/* 짝마다 그 CSS 만 통째로 빠진 빌드를 ui-common 소스로 꾸며 검사가 잡는지, 다 들어 있으면 넘기는지 본다 */
function deadPairs(pairs, sheets, js) {
  const without = (file) => sheets.filter((s) => s.file !== file).map((s) => s.css).join('\n');
  if (missingSheets(pairs, js, without(null)).length) return pairs;
  return pairs.filter((p) => !missingSheets(pairs, js, without(p.file)).some((m) => m.file === p.file));
}

const outDir = process.argv[2];
if (!outDir) {
  console.error('사용법: node scripts/check-built-css.mjs <앱별 빌드 결과가 든 폴더>');
  process.exit(2);
}

const sheets = filesIn(join(appsDir, COMMON, 'src'), '.css').map((f) => ({ file: basename(f), css: readFileSync(f, 'utf8') }));
const appCss = readdirSync(appsDir, { withFileTypes: true })
  .filter((e) => e.isDirectory() && e.name !== COMMON && !NOT_BUILT.includes(e.name))
  .map((e) => readAll(join(appsDir, e.name), '.css')).join('\n');
const pairs = ownNames(sheets, appCss);
const dead = deadPairs(pairs, sheets, ['.js', '.jsx'].map((ext) => readAll(join(appsDir, COMMON, 'src'), ext)).join('\n'));
if (!pairs.length || dead.length) {
  console.error(`ui-common CSS 가 통째로 빠져도 이 검사가 잡지 못한다: ${dead.map((p) => p.file).join(', ') || '(CSS 파일이 없다)'}`);
  console.error('그 파일에만 있는 클래스(이름에 - 가 든 것)나 변수를 ui-common 의 JS 가 쓰는지 읽어 내지 못했다.');
  process.exit(1);
}

const apps = readdirSync(outDir, { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => e.name);
let failed = false;
for (const app of apps) {
  const js = readAll(join(outDir, app), '.js');
  if (!js) {
    failed = true;
    console.error(`  ${app}: 빌드한 JS 가 없다`);
    continue;
  }
  for (const { file, names } of missingSheets(pairs, js, readAll(join(outDir, app), '.css'))) {
    failed = true;
    console.error(`  ${app}: JS 는 쓰는데 빌드한 CSS 에 없다: ${file} (${names.join(', ')})`);
  }
}
if (failed) {
  console.error('ui-common CSS 가 빌드에서 빠졌다. CSS 를 부르는 js 가 다시 내보내기만 하면 apps/myworld-ui-common/package.json 의 sideEffects 에 그 파일을 더한다.');
  process.exit(1);
}
console.log(`  ui-common CSS ${pairs.length}개가 빌드에 들어 있는지 ... ok (앱 ${apps.length}개)`);
