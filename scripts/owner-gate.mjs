#!/usr/bin/env node
/*
 * PR이 .github/CODEOWNERS의 민감한 경로를 건드렸는지 판정한다.
 * CI의 자동 머지 여부를 정하는 데 쓴다. 민감한 경로가 있으면 소유자가 직접 머지한다.
 *
 *   node scripts/owner-gate.mjs <base> [head]     기본 head: HEAD
 *   node scripts/owner-gate.mjs --files a b c     파일 목록을 직접 판정 (확인용)
 *
 * 출력: 걸린 파일과 패턴. GITHUB_OUTPUT이 있으면 sensitive=true|false, files=<쉼표 목록>을 쓴다.
 * 판정 결과와 상관없이 종료 코드는 0이다. 실패는 입력 오류일 때만이다.
 */
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/* CODEOWNERS 패턴을 정규식으로 바꾼다. 이 저장소가 쓰는 모양만 지원한다. */
export function toRegex(pattern) {
  const anchored = pattern.startsWith('/');
  const dir = pattern.endsWith('/');
  let body = pattern.replace(/^\//, '').replace(/\/$/, '');
  body = body
    .split('**/')
    .map((part) => part.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '[^/]*').replace(/\?/g, '[^/]'))
    .join('(?:.*/)?');
  const prefix = anchored || pattern.startsWith('**/') ? '^' : '^(?:.*/)?';
  return new RegExp(`${prefix}${body}${dir ? '/' : '(?:/|$)'}`);
}

export function rules() {
  return readFileSync(join(root, '.github', 'CODEOWNERS'), 'utf8')
    .split('\n')
    .map((l) => l.replace(/#.*$/, '').trim())
    .filter(Boolean)
    .map((l) => l.split(/\s+/)[0])
    .map((pattern) => ({ pattern, re: toRegex(pattern) }));
}

export function sensitive(files, list = rules()) {
  return files
    .map((file) => ({ file, rule: list.find((r) => r.re.test(file)) }))
    .filter((x) => x.rule);
}

const args = process.argv.slice(2);
if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  let files;
  if (args[0] === '--files') files = args.slice(1);
  else if (args[0]) {
    files = execFileSync('git', ['diff', '--name-only', `${args[0]}...${args[1] ?? 'HEAD'}`], { cwd: root, encoding: 'utf8' })
      .split('\n')
      .filter(Boolean);
  } else {
    console.error('사용법: node scripts/owner-gate.mjs <base> [head] | --files <파일...>');
    process.exit(2);
  }
  const hits = sensitive(files);
  if (hits.length) {
    console.log(`민감한 경로 ${hits.length}개 (소유자 머지 필요):`);
    for (const h of hits) console.log(`  ${h.file}  ← ${h.rule.pattern}`);
  } else {
    console.log(`민감한 경로 없음 (파일 ${files.length}개). 자동 머지 가능.`);
  }
  if (process.env.GITHUB_OUTPUT) {
    writeFileSync(process.env.GITHUB_OUTPUT, `sensitive=${hits.length > 0}\nfiles=${hits.map((h) => h.file).join(',')}\n`, { flag: 'a' });
  }
}
