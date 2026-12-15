/* 대시보드 SSE 스트림에서 받은 'error' 이벤트를 해석한다.
   EventSource는 서버가 보낸 event:error와 연결 자체의 오류를 같은 'error' 이름으로 넘긴다.
   서버가 보낸 것은 data(JSON {code, message})가 있고, 연결 오류에는 data가 없다 */
export function parseStreamError(event) {
    const raw = event?.data;
    if (typeof raw !== 'string' || raw === '') return null;
    try {
        const parsed = JSON.parse(raw);
        if (!parsed || typeof parsed.message !== 'string' || parsed.message === '') return null;
        return { code: parsed.code ?? '', message: parsed.message };
    } catch {
        return null;
    }
}

/* 대시보드에서 빠진 계좌 목록. 서버는 항상 배열을 주지만, 예전 응답에도 안전하게 빈 배열로 둔다 */
export function failedBrokersOf(dashboard) {
    return Array.isArray(dashboard?.failedBrokers) ? dashboard.failedBrokers : [];
}

export const REASON_DECRYPT_FAILED = 'DECRYPT_FAILED';
