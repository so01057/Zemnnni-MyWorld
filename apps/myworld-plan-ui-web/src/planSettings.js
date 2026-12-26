/**
 * @작성자 : zemnnni
 * @파일명 : planSettings
 * @작성일 : 2026-12-26
 * @설명 : 설정 저장(PUT /settings) 본문. 서버가 전체를 덮어쓰므로 바꾸지 않은 값도 지금 값 그대로 함께 보낸다.
 */
const yn = (on) => (on ? 'Y' : 'N');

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
