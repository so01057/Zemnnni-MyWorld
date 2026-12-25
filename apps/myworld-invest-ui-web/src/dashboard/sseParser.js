/**
 * @작성자 : zemnnni
 * @파일명 : sseParser
 * @작성일 : 2026-12-23
 * @설명 : text/event-stream 본문을 이벤트로 나누는 순수 함수. fetch로 받은 조각(청크)을 차례로 넣으면
 *        그때까지 완성된 이벤트와 다음 호출에 넘길 상태를 돌려준다. EventSource를 쓰지 않고 스트림을 읽으려고 둔다
 *        (EventSource는 Authorization 헤더를 못 붙여 토큰이 주소에 실린다).
 */

/* 아직 줄이 끝나지 않은 글자(buffer)와, 빈 줄을 만나기 전까지 모은 event 이름·data 줄 */
export const SSE_INITIAL_STATE = Object.freeze({ buffer: '', event: '', data: Object.freeze([]), started: false });

const DEFAULT_EVENT = 'message';

/* 이벤트 하나가 끝나기 전에 쌓아 둘 수 있는 글자 수(UTF-16 단위). 대시보드 이벤트는 수십 KB라 1MiB면 넉넉하다 */
export const SSE_MAX_PENDING_CHARS = 1024 * 1024;

/**
 * @설명 : 조각 하나를 읽는다. 돌려주는 events는 [{ event, data }], state는 다음 조각과 함께 다시 넘긴다.
 *         - 줄 끝은 LF, CRLF, CR 모두 받는다. 조각이 CR로 끝나면 다음 조각이 LF로 시작할 수 있어 그 줄은 미룬다.
 *         - 빈 줄에서 이벤트를 내보낸다. data가 한 줄도 없으면 내보내지 않는다.
 *         - data가 여러 줄이면 줄바꿈으로 잇는다. ':'로 시작하는 줄은 주석이라 버린다.
 *         - id, retry와 모르는 필드는 쓰지 않는다.
 *         - 끝나지 않은 이벤트(덜 끝난 줄 + 모아 둔 data 줄)가 maxPending을 넘으면 그것을 버리고 overflow: true를
 *           돌려준다. state는 처음으로 돌아간다. 그 전에 완성된 이벤트는 그대로 돌려준다.
 */
export function parseSseChunk(state, chunk, maxPending = SSE_MAX_PENDING_CHARS) {
    let text = state.buffer + chunk;
    let started = state.started;
    if (!started && text.length > 0) {
        if (text.charCodeAt(0) === 0xFEFF) text = text.slice(1);
        started = true;
    }

    let event = state.event;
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
            if (data.length > 0) events.push({ event: event || DEFAULT_EVENT, data: data.join('\n') });
            event = '';
            data = [];
            continue;
        }
        if (line.startsWith(':')) continue;

        const colon = line.indexOf(':');
        const field = colon === -1 ? line : line.slice(0, colon);
        let value = colon === -1 ? '' : line.slice(colon + 1);
        if (value.startsWith(' ')) value = value.slice(1);

        if (field === 'event') event = value;
        else if (field === 'data') data.push(value);
    }

    const pending = text.length - start + event.length + data.reduce((sum, line) => sum + line.length + 1, 0);
    if (pending > maxPending) return { state: SSE_INITIAL_STATE, events, overflow: true };

    return { state: { buffer: text.slice(start), event, data, started }, events, overflow: false };
}

function nextLineEnd(text, from) {
    for (let i = from; i < text.length; i += 1) {
        const ch = text[i];
        if (ch === '\n' || ch === '\r') return i;
    }
    return -1;
}
