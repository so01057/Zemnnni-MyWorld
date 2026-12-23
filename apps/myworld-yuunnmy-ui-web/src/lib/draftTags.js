/**
 * @파일명 : draftTags
 * @설명 : 초안 태그 칸(T-40db)의 순수 함수. 태그 정리는 서버 blocks.CleanTag·ValidTag와 같다:
 *        한글·영문·숫자 밖의 글자(#·공백·문장부호)를 지우고, 하나 2~20자, 대소문자 빼고 같은 것은 한 번, 20개까지.
 *        입력 칸 글은 Enter·쉼표(여러 개 붙여 넣으면 쉼표·줄바꿈·공백 뒤 #)로 나눈다. 넘치거나 틀린 것은 넣지 않고 이유를 돌려준다.
 *        빈 입력 칸의 Backspace는 마지막 태그를 지운다(한글 조합 중·키를 누르고 있어 되풀이되는 때는 아니다).
 *        복사 글의 해시태그 줄은 서버 blocks.TagsBlock과 같은 모양("#태그 #태그"를 가운데 정렬 문단으로).
 */

export const TAG_MIN_CHARS = 2;
export const TAG_MAX_CHARS = 20;
export const MAX_TAGS = 20;
export const TAGS_HINT = '10~20개 추천';
/* 입력 칸 아래 안내. 공백만으로는 나누지 않는다(splitTagInput) */
export const TAGS_INPUT_HINT = `Enter나 쉼표로 넣어요. 여러 개는 쉼표·줄바꿈이나 #로 나눠 붙여 넣으세요. 한글·영문·숫자 ${TAG_MIN_CHARS}~${TAG_MAX_CHARS}자, ${TAGS_HINT}.`;

/* 서버 CleanTag: 한글(unicode.Hangul)·영문·숫자만 남긴다 */
export const cleanTag = (s) => String(s ?? '').replace(/[^\p{Script=Hangul}A-Za-z0-9]/gu, '');

export const validTag = (t) => {
  const n = [...t].length;
  return n >= TAG_MIN_CHARS && n <= TAG_MAX_CHARS;
};

/* 서버가 주는 태그 배열을 그대로 믿지 않고 문자열만 남긴다(옛 초안은 없거나 빈 배열) */
export const draftTags = (draft) => (Array.isArray(draft?.tags) ? draft.tags.filter((t) => typeof t === 'string' && t) : []);

/*
 * 입력 칸 글을 태그 후보로 나눈다. 쉼표·줄바꿈은 늘 나누고, "#가 #나"처럼 #으로 시작하는 낱말이 여럿이면 공백에서도 나눈다.
 * "지어낸 국수"처럼 # 없는 공백은 한 태그 안의 공백으로 보고 정리 때 지운다(지어낸국수).
 */
export function splitTagInput(text) {
  return String(text ?? '')
    .split(/[,，、\n\r]+/)
    .flatMap((part) => part.split(/\s+(?=#)/))
    .map((s) => s.trim())
    .filter(Boolean);
}

/*
 * 지금 태그에 입력 칸 글을 더한다. → { tags, added, rejected: [{ raw, reason }] }
 * reason: 'short'·'long'(정리 뒤 길이), 'dup'(이미 있음), 'full'(20개를 넘음)
 */
export function addTags(current, text) {
  const tags = [...current];
  const seen = new Set(tags.map((t) => t.toLowerCase()));
  const rejected = [];
  let added = 0;
  for (const raw of splitTagInput(text)) {
    const t = cleanTag(raw);
    const n = [...t].length;
    if (n < TAG_MIN_CHARS) rejected.push({ raw, reason: 'short' });
    else if (n > TAG_MAX_CHARS) rejected.push({ raw, reason: 'long' });
    else if (seen.has(t.toLowerCase())) rejected.push({ raw, reason: 'dup' });
    else if (tags.length >= MAX_TAGS) rejected.push({ raw, reason: 'full' });
    else {
      seen.add(t.toLowerCase());
      tags.push(t);
      added += 1;
    }
  }
  return { tags, added, rejected };
}

export const removeTag = (tags, index) => tags.filter((_, i) => i !== index);

/*
 * 입력 칸 keydown이 마지막 태그를 지우는 Backspace인지. → 지울 자리, 아니면 -1.
 * 칸이 빈 때만이고, 한글 조합 중(isComposing, 옛 브라우저는 keyCode 229)과 누르고 있어 되풀이되는 키(글자를 지우다 태그까지 지움)는 뺀다
 */
export function backspaceTagIndex({ key, isComposing, keyCode, repeat }, text, tags) {
  if (key !== 'Backspace' || isComposing || keyCode === 229 || repeat) return -1;
  if (text !== '' || tags.length === 0) return -1;
  return tags.length - 1;
}

/* 넣지 못한 이유를 한 줄로. 없으면 '' */
export function rejectedText(rejected) {
  if (!rejected.length) return '';
  const by = (reason) => rejected.filter((r) => r.reason === reason).map((r) => r.raw);
  const lines = [];
  if (by('full').length) lines.push(`태그는 ${MAX_TAGS}개까지예요. ${by('full').length}개는 넣지 않았어요.`);
  if (by('short').length) lines.push(`한글·영문·숫자 ${TAG_MIN_CHARS}자 이상만 넣어요: ${by('short').join(', ')}`);
  if (by('long').length) lines.push(`${TAG_MAX_CHARS}자까지만 넣어요: ${by('long').join(', ')}`);
  if (by('dup').length) lines.push(`이미 있어요: ${by('dup').join(', ')}`);
  return lines.join(' ');
}

/* "태그 12/20개 · 10~20개 추천" */
export const tagCountText = (tags) => `태그 ${tags.length}/${MAX_TAGS}개 · ${TAGS_HINT}`;

/* 지운 뒤 알림 칸 글 */
export const removedTagText = (tag, rest) => `${tag} 태그를 지웠어요. ${tagCountText(rest)}`;

/* 복사용 해시태그 한 줄 "#가 #나". 태그가 없으면 '' */
export const hashtagLine = (tags) => (tags ?? []).map((t) => `#${t}`).join(' ');

export const sameTags = (a, b) => a.length === b.length && a.every((t, i) => t === b[i]);
