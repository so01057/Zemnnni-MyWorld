/* 대시보드 SSE 스트림에서 서버가 보낸 event:error를 해석한다.
   data는 JSON {code, message}다. data가 없거나 문구가 없으면 보일 것이 없어 null을 돌려준다 */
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

/* event:quote의 data를 읽는다. 쓰는 것은 종목 코드, 현재가, 통화, 서버가 받은 시각(receivedAt, 없으면 null)뿐이다(전일 대비는 늘 null로 온다).
   읽을 수 없거나 현재가가 0보다 크지 않거나 통화가 없으면 null이고, 부른 쪽은 버린다 */
export function parseQuote(raw) {
    let quote;
    try { quote = JSON.parse(raw); } catch { return null; }
    const { stockCode, currentPrice, currency, receivedAt } = quote ?? {};
    if (typeof stockCode !== 'string' || stockCode === '' || typeof currency !== 'string' || currency === '') return null;
    if (!Number.isFinite(currentPrice) || currentPrice <= 0) return null;
    return { stockCode, currentPrice, currency, receivedAt: Number.isFinite(receivedAt) ? receivedAt : null };
}

/* 대시보드에서 빠진 계좌 목록. 서버는 항상 배열을 주지만, 예전 응답에도 안전하게 빈 배열로 둔다 */
export function failedBrokersOf(dashboard) {
    return Array.isArray(dashboard?.failedBrokers) ? dashboard.failedBrokers : [];
}

export const REASON_DECRYPT_FAILED = 'DECRYPT_FAILED';

export const CODE_ALL_BROKERS_FAILED = 'ALL_BROKERS_FAILED';

/* 오류 배너와 실패 목록을 어떻게 보일지 정한다.
   모든 계좌가 실패했고 실패 목록을 그릴 수 있으면 같은 말을 하는 상자 두 개 대신
   스트림 오류 문구를 실패 목록의 제목으로 올려 상자 하나로 보인다 */
export function errorNoticeLayout(streamError, failedBrokers, hasData) {
    if (!streamError) return { showBanner: false, noticeTitle: null };
    const merge = hasData && streamError.code === CODE_ALL_BROKERS_FAILED && failedBrokers.length > 0;
    return merge
        ? { showBanner: false, noticeTitle: streamError.message }
        : { showBanner: true, noticeTitle: null };
}
