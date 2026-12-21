/**
 * @파일명 : draftReport
 * @설명 : 편집장 보고서(editorReport)에서 초안 화면에 보일 것을 고르는 순수 함수.
 *        쓴 컨셉 이름, "웹에서 찾은 정보"(사실 + 출처 링크), 출처를 확인하지 못한 웹 사실(web.dropped),
 *        사진·웹 검색이 빠진 이유(CLI로 씀, 위치 없음, 사진 없이 씀), 본문에 빠진 시킨 메뉴(missingMenus, T-40ai),
 *        빠진 메뉴 채우기 결과 한 줄(menuFill: 채운 메뉴·못 채운 이유, T-40an), 작가에게 추가 요청 판단 한 줄(extraRequest, T-40bi).
 *        옛 초안(T-40q 전)에는 concept·images·web이, T-40ai 전 초안에는 missingMenus가 없다.
 */
import { CHECK_LABELS } from './messages.js';

/* 링크로 걸 수 있는 주소만(http·https). javascript: 같은 주소는 글로만 보인다 */
export function safeHref(url) {
  try {
    const u = new URL(String(url ?? ''));
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : null;
  } catch {
    return null;
  }
}

/* 출처 링크에 보일 짧은 이름: 호스트(www. 뗌). 주소가 아니면 그대로 */
export function sourceLabel(url, title) {
  if (title && String(title).trim()) return String(title).trim();
  try {
    return new URL(String(url)).hostname.replace(/^www\./, '');
  } catch {
    return String(url ?? '');
  }
}

const facts = (list) => (Array.isArray(list) ? list : [])
  .filter((f) => f && String(f.fact ?? '').trim())
  .map((f) => ({ fact: String(f.fact).trim(), url: String(f.url ?? ''), href: safeHref(f.url) }));

/*
 * 초안 화면에 보일 보고서 요약.
 *   concept   쓴 컨셉 이름(없으면 null)
 *   facts     확인된 웹 사실 [{ fact, url, href }]. href가 null이면 링크 없이 주소를 글로
 *   sources   검색 결과 출처 [{ url, href, label }]
 *   dropped   출처를 확인하지 못한 웹 사실 [{ fact, url }]. 있으면 초안 위와 확정 창에 경고
 *   notes     빠진 것 안내 문구 목록(CLI로 써서 사진·검색이 빠짐, 위치가 없어 검색 안 함, 사진 몇 장 이미지 없이)
 *   searched  웹 검색을 했는지
 *   missingMenus  본문에 없는 시킨 메뉴 이름(빈 이름·같은 이름은 한 번만). 있으면 초안 맨 위와 확정 창에 경고
 *   menuFill  빠진 메뉴 채우기 결과 한 줄(채우기를 안 했으면 null). 빠진 메뉴 경고 아래에 보인다
 *   extraRequest  추가 요청 판단 { applied, text }(요청이 없던 리뷰면 null. 리뷰의 추가 요청이 지금 비었으면 null, #254 리뷰)
 * review는 지금 리뷰(선택). extraRequest 칸이 있고 비었으면 추가 요청 줄을 숨긴다
 */
export function draftReportView(report, review) {
  const requestEmpty = review && typeof review === 'object' && 'extraRequest' in review && !String(review.extraRequest ?? '').trim();
  const web = report?.web ?? null;
  const images = report?.images ?? null;
  const backends = Array.isArray(report?.backends) ? report.backends : [];
  const notes = [];
  const usedCli = backends.includes('CLI') || /CLI/.test(web?.note ?? '');
  if (usedCli) notes.push('Claude CLI로 써서 웹 검색을 하지 않았고, 사진도 보지 못했을 수 있어요.');
  else if (web?.note) notes.push(web.note);
  if (images?.note) notes.push(`사진: ${images.note}`);
  return {
    concept: report?.concept ? String(report.concept) : null,
    searched: !!web?.searched,
    facts: facts(web?.facts),
    dropped: facts(web?.dropped).map(({ fact, url }) => ({ fact, url })),
    sources: (Array.isArray(web?.sources) ? web.sources : [])
      .filter((s) => s?.url)
      .map((s) => ({ url: String(s.url), href: safeHref(s.url), label: sourceLabel(s.url, s.title) })),
    notes,
    missingMenus: missingMenus(report?.missingMenus),
    menuFill: menuFillLine(report?.menuFill, missingMenus(report?.missingMenus)),
    extraRequest: requestEmpty ? null : extraRequestLine(report?.extraRequest),
  };
}

/*
 * 작가에게 추가 요청 판단(editorReport.extraRequest = { applied, note }, T-40bi) → { applied, text }.
 * text는 "추가 요청: 반영됨 · note" 또는 "추가 요청: 못 함 · note". 요청이 없던 리뷰(값 없음)는 null
 */
export function extraRequestLine(value) {
  if (!value || typeof value !== 'object') return null;
  const applied = value.applied === true;
  const note = String(value.note ?? '').trim();
  return { applied, text: `추가 요청: ${applied ? '반영됨' : '못 함'}${note ? ` · ${note}` : ''}` };
}

/*
 * 메뉴 채우기 결과(editorReport.menuFill: { missing, applied, reason }, yuunnmy.md 6번) → 한 줄.
 * 채웠으면 채운 메뉴(채우려던 것 중 지금 본문에 빠지지 않은 것), 못 채웠으면 서버가 남긴 이유. 채우기를 안 했으면 null.
 */
export function menuFillLine(fill, stillMissing = []) {
  if (!fill || typeof fill !== 'object') return null;
  const tried = missingMenus(fill.missing);
  if (fill.applied) {
    const filled = tried.filter((m) => !stillMissing.includes(m));
    return filled.length
      ? `메뉴 채우기: ${filled.join(', ')} 문단을 더했어요. 편집장 검수를 거치지 않았으니 읽어 봐 주세요.`
      : '메뉴 채우기: 빠진 메뉴 문단을 더했어요. 편집장 검수를 거치지 않았으니 읽어 봐 주세요.';
  }
  const reason = String(fill.reason ?? '').trim();
  if (reason) return `메뉴 채우기를 못 했어요: ${reason}`;
  return tried.length ? `메뉴 채우기를 못 했어요: ${tried.join(', ')}` : null;
}

function missingMenus(list) {
  const seen = new Set();
  return (Array.isArray(list) ? list : [])
    .map((m) => String(m ?? '').trim())
    .filter((m) => m && !seen.has(m) && seen.add(m));
}

/*
 * "남은 지적"에 보일 것. 서버는 실패한 서버 검사의 지적을 "[서버 검사: 이름] 지적" 모양으로 remaining에도 넣으므로,
 * 화면이 "서버 검사에서 걸린 것"(checks)에 이미 보이는 지적은 빼서 같은 말이 두 번 보이지 않게 한다(#194 검증 후속).
 */
export function remainingIssues(report) {
  const shown = new Set();
  for (const c of Array.isArray(report?.checks) ? report.checks : []) {
    if (c?.pass) continue;
    for (const issue of c?.issues ?? []) shown.add(`[서버 검사: ${c.name}] ${issue}`);
  }
  const seen = new Set();
  return (Array.isArray(report?.remaining) ? report.remaining : [])
    .map((r) => String(r ?? ''))
    .filter((r) => r.trim() && !shown.has(r) && !seen.has(r) && seen.add(r));
}

export const TRUNCATED_TEXT = '글이 길어 마지막 고침이 잘렸어요. 앞 버전을 남겼어요.';
export const UNREVIEWED_EDIT_TEXT = '고친 뒤 편집장이 다시 보지 않았어요.';

const strings = (list) => (Array.isArray(list) ? list : []).map((r) => String(r ?? '').trim()).filter(Boolean);

/*
 * 사람이 고친 초안을 편집장이 다시 보지 않았을 때의 안내(T-40bu 필드 editorReviewedAfterEdit, editorRemainingAtGeneration).
 * editorReviewedAfterEdit가 false면 안내 + 생성 때 지적(접어서). 필드가 없는 예전 초안은 사람이 고쳤을 때만 안내만. 아니면 null
 */
export function unreviewedEditView(report) {
  if (!report || typeof report !== 'object') return null;
  const flag = report.editorReviewedAfterEdit;
  if (flag === true) return null;
  if (flag !== false && !(report.editedByOwner && flag === undefined)) return null;
  return { text: UNREVIEWED_EDIT_TEXT, issues: flag === false ? strings(report.editorRemainingAtGeneration) : [] };
}

/*
 * 보고서의 "검수" 칸 { text, ok }. 사람이 고친 뒤 편집장이 다시 보지 않았으면(editorReviewedAfterEdit=false)
 * passed가 참이어도 "통과" 대신 그 안내만 보인다(#250 검증 NOTES). 필드가 없는 옛 초안은 passed 그대로
 */
export function reviewVerdict(report) {
  if (report?.editorReviewedAfterEdit === false) return { text: UNREVIEWED_EDIT_TEXT, ok: false };
  return report?.passed ? { text: '통과', ok: true } : { text: '지적이 남음', ok: false };
}

/*
 * 확정 창에서 앰버로 보일 "남은 문제"(막지 않고 주인이 판단). lines는 { kind, text } 목록이고 count는 줄 수.
 *   remaining   초안에 남은 편집장 지적(서버 검사 줄·잘림 줄과 겹치는 것은 뺀다)
 *   check       실패한 서버 검사(예: 본문 분량)
 *   truncated   잘려 버린 고치기 라운드(editor_report.truncated)
 *   generation  사람이 고치기 전 생성 때 지적(고친 뒤 편집장이 다시 보지 않았을 때만)
 */
export function confirmWarningView(report) {
  const lines = [];
  const truncated = report?.truncated && typeof report.truncated === 'object';
  for (const text of remainingIssues(report)) {
    if (truncated && text.startsWith('[작가 고침 잘림]')) continue;
    lines.push({ kind: 'remaining', text });
  }
  for (const c of Array.isArray(report?.checks) ? report.checks : []) {
    if (!c || c.pass) continue;
    const issues = strings(c.issues).join(' ');
    lines.push({ kind: 'check', text: `${CHECK_LABELS[c.code] ?? c.name ?? c.code}${issues ? `: ${issues}` : ''}` });
  }
  if (truncated) lines.push({ kind: 'truncated', text: TRUNCATED_TEXT });
  /* passed가 참이어도 센다(사람이 고치기 전 생성 때 지적은 고친 글에서 다시 보지 않았다) */
  if (report?.editorReviewedAfterEdit === false) {
    for (const text of strings(report.editorRemainingAtGeneration)) lines.push({ kind: 'generation', text: `고치기 전 지적: ${text}` });
  }
  return { count: lines.length, lines };
}

export const DROPPED_WARNING = '출처를 확인하지 못한 내용이 초안에 남아 있을 수 있어요';

export const MISSING_MENUS_HINT = '고치기에서 메뉴 문단을 더하거나 다시 만들어 보세요.';
