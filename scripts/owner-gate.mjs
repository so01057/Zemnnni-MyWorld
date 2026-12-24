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
 * 바뀐 파일은 두 기준의 합집합이다(mergeResult()). 하나는 "base에 head를 머지하면 base에서 실제로 바뀌는 파일",
 * 다른 하나는 "merge base부터 head까지 바뀐 파일"(merge base가 여럿이면 모두)이다. 둘 중 하나라도 민감한 경로를 내면 민감이다.
 * 머지가 충돌하거나, 저장소가 얕은 clone이거나, merge base를 읽지 못하면 판정하지 않고 실패한다.
 * 옮기거나 이름을 바꾼 파일은 옛 경로와 새 경로를 둘 다 본다. 경로는 대소문자를 가리지 않고 패턴과 견준다.
 *
 * 출력: 걸린 파일과 패턴. GITHUB_OUTPUT이 있으면 sensitive=true|false, security_ok=true|false,
 * gate=pass|owner, files=<쉼표 목록>을 쓴다.
 * 판정 결과와 상관없이 종료 코드는 0이다. 실패는 입력 오류, 머지 충돌, git이나 gh api 오류일 때만이고, 그때는 GITHUB_OUTPUT을 쓰지 않는다.
 *
 * CI는 PR 쪽이 아니라 base 브랜치 쪽 이 파일과 CODEOWNERS로 판정한다(verify.yml owner-gate job).
 * 그래서 이 파일을 고친 PR은 머지된 뒤부터 그 판정이 쓰인다.
 */
import { execFileSync, spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/*
 * CODEOWNERS 패턴을 정규식으로 바꾼다. 이 저장소가 쓰는 모양만 지원한다. 경로에 줄바꿈이 있어도 걸리게 s 플래그를 쓴다.
 * i 플래그로 대소문자를 가리지 않는다. 대소문자를 가리지 않는 파일 시스템에서는 .GitHub/ 나 K8S/ 가 같은 폴더로 풀린다.
 */
export function toRegex(pattern) {
  const anchored = pattern.startsWith('/');
  const dir = pattern.endsWith('/');
  let body = pattern.replace(/^\//, '').replace(/\/$/, '');
  body = body
    .split('**/')
    .map((part) => part.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '[^/]*').replace(/\?/g, '[^/]'))
    .join('(?:.*/)?');
  const prefix = anchored || pattern.startsWith('**/') ? '^' : '^(?:.*/)?';
  return new RegExp(`${prefix}${body}${dir ? '/' : '(?:/|$)'}`, 'is');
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

const OID = /^[0-9a-f]{40,64}$/;

function gitOut(cwd, args) {
  return execFileSync('git', args, { cwd, encoding: 'utf8', maxBuffer: 64 << 20 });
}

/*
 * 판정에 쓰는 유일한 파일 목록 → { base, head, tree, bases, files, merged, ranged }. files는 아래 둘의 합집합이다.
 *   merged : base 커밋과 "base에 head를 머지한 결과 트리"의 차이. 이 PR을 머지하면 base 브랜치에서 실제로 바뀌는 파일이다.
 *            head가 base의 조상 둘을 합친 교차 merge면 merge base가 둘이고, git diff base...head는 그중 하나만 골라
 *            base의 민감한 파일을 옛 내용으로 되돌리는 변경을 놓칠 수 있다. 머지 결과로 읽으면 놓치지 않는다.
 *   ranged : merge base부터 head까지 바뀐 파일. merge base가 여럿이면 하나를 고르지 않고 모두에 대해 읽어 합친다.
 *            머지 결과만 보면 "base에 이미 들어 있는 것과 똑같은 변경"을 담은 head가 목록에서 빠진다. 판정 뒤 base가 그 변경을
 *            되돌리면, head를 머지할 때 그 변경이 판정 없이 다시 들어간다. 그래서 head가 스스로 고친 파일도 함께 본다.
 * 합집합이라 git diff base...head 하나로 읽던 때보다 느슨해지는 경우가 없다. 대신 과하게 잡는 경우가 있다:
 * 교차 merge인 head는 다른 merge base 쪽에서 온(base에 이미 들어 있는) 변경도 제 변경으로 잡힌다.
 *   merge-tree --write-tree : 작업 폴더와 인덱스를 건드리지 않고 머지 결과 트리만 만든다(git 2.38 이상).
 *   --no-renames            : 옮기거나 이름을 바꾼 파일을 옛 경로 삭제 + 새 경로 추가로 읽는다. 이름 바꾸기 감지가 켜져 있으면
 *                             --name-only가 새 경로만 찍어, 민감한 파일을 밖으로 옮긴 PR이 민감하지 않게 보인다.
 *                             복사 감지도 함께 꺼지고, 사용자 git 설정(diff.renames)보다 앞선다.
 *   -z                      : 경로를 NUL로 끊어 그대로 읽는다. -z가 없으면 git이 한글·따옴표·제어 문자가 든 경로를
 *                             따옴표로 감싸고 바꿔 적어 패턴에 걸리지 않는다.
 * 아래는 모두 던진다. 판정을 내지 않고 끝나므로 자동 머지되지 않는다.
 *   - 얕은 clone(이력이 잘려 merge base와 머지 결과가 실제와 다를 수 있다)
 *   - 머지 충돌, 공통 조상 없음, merge base를 하나도 읽지 못함, git 실패
 */
export function mergeResult(base, head = 'HEAD', cwd = root) {
  if (gitOut(cwd, ['rev-parse', '--is-shallow-repository']).trim() !== 'false') {
    throw new Error('얕은 clone이라 판정하지 않는다. 이력을 모두 받은 저장소에서 돌린다(git fetch --unshallow, CI는 fetch-depth: 0)');
  }
  const commit = (rev) => {
    const sha = gitOut(cwd, ['rev-parse', '--verify', '--end-of-options', `${rev}^{commit}`]).trim();
    if (!OID.test(sha)) throw new Error(`커밋을 읽지 못했다: ${rev}`);
    return sha;
  };
  const names = (from, to) => gitOut(cwd, ['diff', '--no-renames', '--name-only', '-z', from, to, '--']).split('\0').filter(Boolean);
  const baseSha = commit(base);
  const headSha = commit(head);
  const run = spawnSync('git', ['merge-tree', '--write-tree', '--name-only', '--no-messages', '-z', baseSha, headSha], { cwd, encoding: 'utf8', maxBuffer: 64 << 20 });
  const [tree, ...conflicts] = (run.stdout ?? '').split('\0').filter(Boolean);
  if (run.status === 1) {
    throw new Error(`head ${headSha}를 base ${baseSha}에 머지하면 충돌한다: ${[...new Set(conflicts)].map(printable).join(', ') || '충돌 파일을 읽지 못했다'}`);
  }
  if (run.status !== 0 || conflicts.length || !OID.test(tree ?? '')) {
    throw new Error(`머지 결과를 만들지 못했다(git merge-tree, 종료 코드 ${run.status}): ${(run.stderr || run.error?.message || '').trim()}`);
  }
  /* merge-base는 공통 조상이 없으면 종료 코드 1로 던진다. 출력이 비었거나 커밋 SHA가 아닌 줄이 섞여도 빈 목록으로 넘어가지 않는다. */
  const bases = gitOut(cwd, ['merge-base', '--all', baseSha, headSha]).split('\n').map((l) => l.trim()).filter(Boolean);
  if (!bases.length || !bases.every((b) => OID.test(b))) throw new Error(`merge base를 읽지 못했다: base ${baseSha}, head ${headSha}`);
  const merged = names(baseSha, tree);
  const ranged = [...new Set(bases.flatMap((b) => names(b, headSha)))];
  return { base: baseSha, head: headSha, tree, bases, merged, ranged, files: [...new Set([...merged, ...ranged])] };
}

export function changedFiles(base, head = 'HEAD', cwd = root) {
  return mergeResult(base, head, cwd).files;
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
  let headSha;
  if (args[0] === '--files') files = args.slice(1);
  else if (args[0]) {
    try {
      const merged = mergeResult(args[0], args[1]);
      ({ files, head: headSha } = merged);
      console.log(`판정 기준: base ${merged.base}에 head ${merged.head}를 머지한 결과(트리 ${merged.tree})에서 바뀌는 파일 ${merged.merged.length}개 + merge base ${merged.bases.length}개(${merged.bases.map((b) => b.slice(0, 9)).join(', ')})부터 head까지 바뀐 파일 ${merged.ranged.length}개`);
    } catch (e) {
      console.error(`판정 실패: ${e.message}`);
      console.error('판정을 내지 않았다. 자동 머지하지 않는다.');
      process.exit(1);
    }
  } else {
    console.error('사용법: node scripts/owner-gate.mjs <base> [head] | --files <파일...>');
    process.exit(2);
  }
  const hits = sensitive(files);
  let secure = { ok: false, reason: 'PR 번호가 없어 보안 점검 통과를 확인하지 않았다' };
  if (hits.length) {
    console.log(`민감한 경로 ${hits.length}개 (보안 점검 통과 또는 소유자 확인 필요):`);
    for (const h of hits) console.log(`  ${printable(h.file)}  ← ${h.rule.pattern}`);
    const { PR: pr, GITHUB_REPOSITORY: repo, EVENT_ACTION: action } = process.env;
    if (pr && repo && headSha) {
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
