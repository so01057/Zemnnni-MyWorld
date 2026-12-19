/**
 * @파일명 : admin
 * @설명 : 관리자 화면(컨셉, 말투 가이드) 규칙(순수 함수). 컨셉 폼 검사·본문, 쓰는 중/보관 나누기, 순서 바꾸기,
 *        가이드 상태 이름, 생성·수집 실행 진행 표시. 프롬프트·가이드 내용은 화면에 React 글로만 넣는다(HTML로 넣지 않는다).
 */

export const CONCEPT_LIMITS = { name: 20, description: 100, writerPrompt: 4000, editorPrompt: 4000 };

const len = (s) => [...String(s ?? '')].length;

export const emptyConceptForm = () => ({ name: '', description: '', writerPrompt: '', editorPrompt: '' });

export const conceptForm = (c) => ({
  name: c?.name ?? '', description: c?.description ?? '', writerPrompt: c?.writerPrompt ?? '', editorPrompt: c?.editorPrompt ?? '',
});

/* 서버와 같은 한도: 이름 1~20, 설명 1~100, 작가 프롬프트 1~4000, 편집장 프롬프트 0~4000. 괜찮으면 빈 객체 */
export function conceptErrors(form) {
  const errors = {};
  const need = { name: '이름', description: '설명', writerPrompt: '작가 프롬프트' };
  for (const [key, label] of Object.entries(need)) {
    if (!String(form[key] ?? '').trim()) errors[key] = `${label}을(를) 적어 주세요.`;
  }
  for (const [key, max] of Object.entries(CONCEPT_LIMITS)) {
    if (!errors[key] && len(String(form[key] ?? '').trim()) > max) errors[key] = `${max}자까지예요.`;
  }
  return errors;
}

export const conceptBody = (form) => ({
  name: form.name.trim(), description: form.description.trim(), writerPrompt: form.writerPrompt.trim(), editorPrompt: form.editorPrompt.trim(),
});

export const sameConcept = (a, b) => JSON.stringify(conceptBody(conceptForm(a))) === JSON.stringify(conceptBody(b));

/* 목록을 쓰는 중(ACTIVE, 순서대로)과 보관(ARCHIVED, 서버 순서)으로 */
export function splitConcepts(list) {
  const all = Array.isArray(list) ? list : [];
  return {
    active: all.filter((c) => c.status === 'ACTIVE').sort((a, b) => a.sortOrder - b.sortOrder),
    archived: all.filter((c) => c.status !== 'ACTIVE'),
  };
}

/* ACTIVE 컨셉 id 순서에서 index를 delta만큼 옮긴 전체 순서. 못 옮기면 null */
export function movedConceptIds(active, index, delta) {
  const to = index + delta;
  if (index < 0 || index >= active.length || to < 0 || to >= active.length) return null;
  const ids = active.map((c) => c.conceptId);
  const [id] = ids.splice(index, 1);
  ids.splice(to, 0, id);
  return ids;
}

export const GUIDE_STATUS_LABELS = { DRAFT: '검토 전', APPROVED: '쓰는 중', SUPERSEDED: '지난 승인' };
export const guideStatusLabel = (s) => GUIDE_STATUS_LABELS[s] ?? s ?? '';

/* 승인할 수 있는 버전: DRAFT, 되돌리기용 SUPERSEDED. 이미 APPROVED면 버튼을 두지 않는다 */
export const canApprove = (guide) => guide?.status === 'DRAFT' || guide?.status === 'SUPERSEDED';

export const RUN_STATUS_LABELS = { RUNNING: '도는 중', DONE: '끝남', FAILED: '실패' };
export const runStatusLabel = (s) => RUN_STATUS_LABELS[s] ?? s ?? '';

/* 가이드 생성 실행 진행: { done, total, percent, text } */
export function guideRunProgress(run) {
  if (!run) return null;
  const total = Math.max(0, run.batchCount ?? 0);
  const done = Math.min(total, Math.max(0, run.doneBatches ?? 0));
  /* 묶음 요약 다음에 합치기 한 번이 더 있다 */
  const percent = total > 0 ? Math.round((done / (total + 1)) * 100) : 0;
  let text;
  if (run.status === 'RUNNING') text = total > 0 ? `묶음 요약 ${done}/${total}${done === total ? ', 합치는 중' : ''}` : '글을 고르는 중';
  else if (run.status === 'DONE') text = run.guideVersion ? `${run.guideVersion}번째 버전을 만들었어요` : '끝났어요';
  else text = `실패: ${run.error || '이유 없음'}`;
  return { done, total, percent, text };
}

/* 수집 실행 결과 한 줄 */
export function collectRunText(run) {
  if (!run) return '아직 수집한 적이 없어요.';
  const counts = `새 글 ${run.newCount ?? 0} · 건너뜀 ${run.skippedCount ?? 0} · 실패 ${run.failedCount ?? 0}`;
  if (run.status === 'RUNNING') return `수집하는 중 (${counts})`;
  if (run.status === 'FAILED') return `실패 (${counts})${run.error ? `: ${run.error}` : ''}`;
  return `끝남 (${counts})`;
}

/* 도는 실행이 있으면 다시 읽는다 */
export const isRunning = (run) => run?.status === 'RUNNING';
