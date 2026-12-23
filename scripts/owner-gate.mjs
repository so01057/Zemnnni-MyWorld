#!/usr/bin/env node
/*
 * PR이 .github/CODEOWNERS의 민감한 경로를 건드렸는지, 건드렸다면 보안 점검을 통과했는지 판정한다.
 * CI의 자동 머지 여부를 정하는 데 쓴다. 민감한 경로가 있으면 verifier의 보안 점검 통과(security-ok)가
 * 있어야 자동 머지하고, 없으면 needs-owner로 소유자 확인을 기다린다.
 *
 *   node scripts/owner-gate.mjs <base> [head]     기본 head: HEAD
 *   node scripts/owner-gate.mjs --files a b c     파일 목록을 직접 판정 (확인용)
 *
 * 환경 변수 PR(번호)과 GITHUB_REPOSITORY가 있으면 민감한 PR의 보안 점검 통과를 gh api로 확인한다.
 * 통과 조건은 securityOk()에 있다. EVENT_ACTION=synchronize(새 push)면 통과로 보지 않는다.
 *
 * 바뀐 파일은 changedFiles()가 읽는다. 옮기거나 이름을 바꾼 파일은 옛 경로와 새 경로를 둘 다 본다.
 *
 * 출력: 걸린 파일과 패턴. GITHUB_OUTPUT이 있으면 sensitive=true|false, security_ok=true|false,
 * gate=pass|owner, files=<쉼표 목록>을 쓴다.
 * 판정 결과와 상관없이 종료 코드는 0이다. 실패는 입력 오류나 gh api 오류일 때만이다.
 *
 * CI는 PR 쪽이 아니라 base 브랜치 쪽 이 파일과 CODEOWNERS로 판정한다(verify.yml owner-gate job).
 * 그래서 이 파일을 고친 PR은 머지된 뒤부터 그 판정이 쓰인다.
 */
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/* CODEOWNERS 패턴을 정규식으로 바꾼다. 이 저장소가 쓰는 모양만 지원한다. 경로에 줄바꿈이 있어도 걸리게 s 플래그를 쓴다. */
export function toRegex(pattern) {
  const anchored = pattern.startsWith('/');
  const dir = pattern.endsWith('/');
  let body = pattern.replace(/^\//, '').replace(/\/$/, '');
  body = body
    .split('**/')
    .map((part) => part.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '[^/]*').replace(/\?/g, '[^/]'))
    .join('(?:.*/)?');
  const prefix = anchored || pattern.startsWith('**/') ? '^' : '^(?:.*/)?';
  return new RegExp(`${prefix}${body}${dir ? '/' : '(?:/|$)'}`, 's');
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

/*
 * base...head 사이에 바뀐 파일 경로. 판정에 쓰는 유일한 파일 목록이다.
 *   --no-renames : 옮기거나 이름을 바꾼 파일을 옛 경로 삭제 + 새 경로 추가로 읽는다. 이름 바꾸기 감지가 켜져 있으면
 *                  --name-only가 새 경로만 찍어, 민감한 파일을 밖으로 옮긴 PR이 민감하지 않게 보인다.
 *                  복사 감지도 함께 꺼지고, 사용자 git 설정(diff.renames)보다 앞선다.
 *   -z           : 경로를 NUL로 끊어 그대로 읽는다. -z가 없으면 git이 한글·따옴표·제어 문자가 든 경로를
 *                  따옴표로 감싸고 바꿔 적어 패턴에 걸리지 않는다.
 * git이 실패하면 던진다. 판정을 내지 않고 끝나므로 자동 머지되지 않는다.
 */
export function changedFiles(base, head = 'HEAD', cwd = root) {
  return execFileSync('git', ['diff', '--no-renames', '--name-only', '-z', `${base}...${head}`, '--'], { cwd, encoding: 'utf8', maxBuffer: 64 << 20 })
    .split('\0')
    .filter(Boolean);
}

/* 출력에 쓸 경로. 제어 문자를 \xNN으로 바꿔, 줄바꿈이 든 경로가 GITHUB_OUTPUT이나 PR 코멘트에 줄을 끼워 넣지 못하게 한다. */
export function printable(file) {
  return file.replace(/[\x00-\x1f\x7f]/g, (c) => `\\x${c.charCodeAt(0).toString(16).padStart(2, '0')}`);
}

export const SECURITY_OK_LABEL = 'security-ok';
export const SECURITY_OK_TITLE = '보안 점검 통과';
const WRITER_ROLES = new Set(['admin', 'maintain', 'write']);

/*
 * 민감한 PR의 보안 점검 통과 여부. 셋 다 맞아야 통과다.
 *   1. 지금 PR에 security-ok 라벨이 있다.
 *   2. 그 라벨을 마지막으로 붙인 사람이 저장소 write 이상 권한자다(triage·read·외부 사람의 라벨은 무시).
 *   3. write 이상 권한자가 남긴 코멘트의 비어 있지 않은 첫 줄이 정확히 `보안 점검 통과: <지금 head SHA 40자>`다.
 *      앞뒤 공백만 허용한다. "보안 점검 통과 실패", 짧은 SHA, 다른 SHA, 뒤에 붙은 말은 인정하지 않는다.
 * 3이 점검을 커밋에 묶는다. 점검 뒤 새 커밋이 push되면 head SHA가 달라져 통과가 풀린다.
 * action이 synchronize(새 push)면 조건과 상관없이 통과가 아니다.
 */
/* 코멘트의 비어 있지 않은 첫 줄, 앞뒤 공백을 뗀 것. */
export function passLine(body) {
  return (body ?? '').split(/\r?\n/).map((l) => l.trim()).find(Boolean) ?? '';
}

export function securityOk({ labels, labelEvents, comments, headSha, isWriter, action }) {
  if (action === 'synchronize') return { ok: false, reason: '새 커밋이 push되어 보안 점검 통과가 풀렸다' };
  if (!labels.includes(SECURITY_OK_LABEL)) return { ok: false, reason: `${SECURITY_OK_LABEL} 라벨 없음` };
  const added = labelEvents.filter((e) => e.event === 'labeled' && e.label === SECURITY_OK_LABEL).at(-1);
  if (!added || !isWriter(added.actor)) {
    return { ok: false, reason: `${SECURITY_OK_LABEL} 라벨을 붙인 사람(${added?.actor ?? '알 수 없음'})이 write 권한자가 아니다` };
  }
  const expected = `${SECURITY_OK_TITLE}: ${headSha}`;
  const passed = /^[0-9a-f]{40}$/.test(headSha ?? '') && comments.some((c) => passLine(c.body) === expected && isWriter(c.author));
  if (!passed) return { ok: false, reason: `write 권한자의 "${SECURITY_OK_TITLE}: ${headSha}" 코멘트가 없다` };
  return { ok: true, reason: `${added.actor}가 head ${headSha}의 보안 점검 통과를 남겼다` };
}

function ghJson(path) {
  const out = execFileSync('gh', ['api', '--paginate', '--slurp', path], { cwd: root, encoding: 'utf8', maxBuffer: 64 << 20 });
  return JSON.parse(out).flat();
}

function fetchSecurityInputs(repo, pr) {
  const labels = ghJson(`repos/${repo}/issues/${pr}/labels`).map((l) => l.name);
  const labelEvents = ghJson(`repos/${repo}/issues/${pr}/events`)
    .filter((e) => e.event === 'labeled' || e.event === 'unlabeled')
    .map((e) => ({ event: e.event, label: e.label?.name, actor: e.actor?.login }));
  const comments = ghJson(`repos/${repo}/issues/${pr}/comments`).map((c) => ({ author: c.user?.login, body: c.body ?? '' }));
  const cache = new Map();
  const isWriter = (login) => {
    if (!login) return false;
    if (!cache.has(login)) {
      const p = JSON.parse(execFileSync('gh', ['api', `repos/${repo}/collaborators/${login}/permission`], { cwd: root, encoding: 'utf8' }));
      cache.set(login, WRITER_ROLES.has(p.role_name) || WRITER_ROLES.has(p.permission));
    }
    return cache.get(login);
  };
  return { labels, labelEvents, comments, isWriter };
}

const args = process.argv.slice(2);
if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  let files;
  if (args[0] === '--files') files = args.slice(1);
  else if (args[0]) files = changedFiles(args[0], args[1]);
  else {
    console.error('사용법: node scripts/owner-gate.mjs <base> [head] | --files <파일...>');
    process.exit(2);
  }
  const hits = sensitive(files);
  let secure = { ok: false, reason: 'PR 번호가 없어 보안 점검 통과를 확인하지 않았다' };
  if (hits.length) {
    console.log(`민감한 경로 ${hits.length}개 (보안 점검 통과 또는 소유자 확인 필요):`);
    for (const h of hits) console.log(`  ${printable(h.file)}  ← ${h.rule.pattern}`);
    const { PR: pr, GITHUB_REPOSITORY: repo, EVENT_ACTION: action } = process.env;
    if (pr && repo && args[0] !== '--files') {
      const headSha = execFileSync('git', ['rev-parse', args[1] ?? 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
      secure = securityOk({ ...fetchSecurityInputs(repo, pr), headSha, action });
    }
    console.log(`보안 점검: ${secure.ok ? '통과' : '미통과'} (${secure.reason})`);
    console.log(secure.ok ? '자동 머지 가능.' : '자동 머지하지 않는다.');
  } else {
    console.log(`민감한 경로 없음 (파일 ${files.length}개). 자동 머지 가능.`);
  }
  const gate = !hits.length || secure.ok ? 'pass' : 'owner';
  if (process.env.GITHUB_OUTPUT) {
    writeFileSync(
      process.env.GITHUB_OUTPUT,
      `sensitive=${hits.length > 0}\nsecurity_ok=${hits.length > 0 && secure.ok}\ngate=${gate}\nfiles=${hits.map((h) => printable(h.file)).join(',')}\n`,
      { flag: 'a' },
    );
  }
}
