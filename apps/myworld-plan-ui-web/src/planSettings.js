/**
 * @작성자 : zemnnni
 * @파일명 : planSettings
 * @작성일 : 2026-12-26
 * @설명 : 설정 읽기와 저장(PUT /settings) 본문. 서버가 전체를 덮어쓰므로 바꾸지 않은 값도 지금 값 그대로 함께 보낸다.
 *        showPeriod는 설정 답을 받기 전에는 null(모름)이다. 꺼 둔 사람에게 Pink가 잠깐이라도 보이지 않게, 모르는 동안에는 켜진 것으로 치지 않는다.
 */
const yn = (on) => (on ? 'Y' : 'N');

/* 서버 답(또는 저장 본문)을 화면이 쓰는 값으로 바꾼다 */
export function readSettings(s) {
  return {
    showHolidays: s.showHolidaysYn !== 'N',
    showAnniversaries: s.showAnniversariesYn !== 'N',
    showPeriod: s.showPeriodYn !== 'N',
    defaultCycleLength: s.defaultCycleLength ?? null,
    historyCycleCount: s.historyCycleCount ?? null,
    notificationTime: s.notificationTime ? s.notificationTime.slice(0, 5) : '09:00',
  };
}

/* 저장에 쓸 지금 값. 아직 모르면 먼저 읽는다. 기본값을 보내면 꺼 둔 Pink 표시를 켜 버리기 때문이고, 못 읽으면 저장도 실패한다 */
export async function knownSettings(current, read) {
  return current.showPeriod === null ? readSettings(await read()) : current;
}

export function settingsPayload(current, changed = {}) {
  return {
    showHolidaysYn: yn(current.showHolidays),
    showAnniversariesYn: yn(current.showAnniversaries),
    showPeriodYn: yn(current.showPeriod),
    defaultCycleLength: current.defaultCycleLength,
    historyCycleCount: current.historyCycleCount,
    notificationTime: current.notificationTime,
    ...changed,
  };
}
