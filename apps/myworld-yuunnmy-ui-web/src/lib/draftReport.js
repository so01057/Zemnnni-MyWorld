/**
 * @파일명 : draftReport
 * @설명 : 편집장 보고서(editorReport)에서 초안 화면에 보일 것을 고르는 순수 함수.
 *        쓴 컨셉 이름, "웹에서 찾은 정보"(사실 + 출처 링크), 출처를 확인하지 못한 웹 사실(web.dropped),
 *        사진·웹 검색이 빠진 이유(CLI로 씀, 위치 없음, 사진 없이 씀). 옛 초안(T-40q 전)에는 concept·images·web이 없다.
 */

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
 */
export function draftReportView(report) {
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
  };
}

export const DROPPED_WARNING = '출처를 확인하지 못한 내용이 초안에 남아 있을 수 있어요';
