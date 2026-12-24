/**
 * @파일명 : sse
 * @설명 : text/event-stream 본문을 이벤트로 나누는 순수 함수. fetch로 받은 조각을 차례로 넣으면 그때까지 완성된 이벤트와
 *        다음 호출에 넘길 상태를 돌려준다. EventSource는 Authorization 헤더를 못 붙여 쓰지 않는다.
 *        끝나지 않은 이벤트가 상한을 넘으면 모은 것을 버리고 overflow를 알린다(부른 쪽이 끊고 다시 붙는다).
 */

/* 아직 줄이 끝나지 않은 글자(buffer)와, 빈 줄을 만나기 전까지 모은 event 이름·id·data 줄 */
export const SSE_INITIAL_STATE = Object.freeze({ buffer: '', event: '', id: '', data: Object.freeze([]), size: 0, started: false });

/* 끝나지 않은 이벤트 하나가 가질 수 있는 글자 수. 알림 하나(제목·본문)는 이보다 훨씬 작다 */
export const SSE_MAX_EVENT_CHARS = 256 * 1024;

const DEFAULT_EVENT = 'message';

function nextLineEnd(text, from) {
  for (let i = from; i < text.length; i += 1) {
    const ch = text[i];
    if (ch === '\n' || ch === '\r') return i;
  }
  return -1;
}

/*
 * 조각 하나를 읽는다. { state, events: [{ event, id, data }], overflow }.
 * - 줄 끝은 LF, CRLF, CR 모두 받는다. 조각이 CR로 끝나면 다음 조각이 LF로 시작할 수 있어 그 줄은 미룬다.
 * - 빈 줄에서 이벤트를 내보낸다. data가 한 줄도 없으면 내보내지 않는다. data가 여러 줄이면 줄바꿈으로 잇는다.
 * - ':'로 시작하는 줄은 주석(heartbeat)이라 버린다. id는 그 이벤트에 적힌 것만 싣는다(없으면 빈 문자열).
 * - 끝나지 않은 이벤트(모은 data + 남은 buffer)가 maxEventChars를 넘으면 overflow: true와 처음 상태를 돌려준다.
 *   그 앞에서 이미 완성된 이벤트는 events에 그대로 있다.
 */
export function parseSseChunk(state, chunk, maxEventChars = SSE_MAX_EVENT_CHARS) {
  let text = state.buffer + chunk;
  let started = state.started;
  if (!started && text.length > 0) {
    if (text.charCodeAt(0) === 0xFEFF) text = text.slice(1);
    started = true;
  }

  let { event, id, size } = state;
  let data = [...state.data];
  const events = [];

  let start = 0;
  while (start < text.length) {
    const end = nextLineEnd(text, start);
    if (end === -1) break;
    const isCr = text[end] === '\r';
    if (isCr && end === text.length - 1) break;
    const line = text.slice(start, end);
    start = end + (isCr && text[end + 1] === '\n' ? 2 : 1);

    if (line === '') {
      if (data.length > 0) events.push({ event: event || DEFAULT_EVENT, id, data: data.join('\n') });
      event = '';
      id = '';
      data = [];
      size = 0;
      continue;
    }
    if (line.startsWith(':')) continue;

    const colon = line.indexOf(':');
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? '' : line.slice(colon + 1);
    if (value.startsWith(' ')) value = value.slice(1);

    if (field === 'event') event = value;
    else if (field === 'id') id = value;
    else if (field === 'data') {
      data.push(value);
      size += value.length + 1;
    }
    if (size > maxEventChars) return { state: { ...SSE_INITIAL_STATE, started }, events, overflow: true };
  }

  const buffer = text.slice(start);
  if (size + buffer.length > maxEventChars) return { state: { ...SSE_INITIAL_STATE, started }, events, overflow: true };
  return { state: { buffer, event, id, data, size, started }, events, overflow: false };
}
