/**
 * @작성자 : zemnnni
 * @파일명 : planSettings
 * @작성일 : 2026-12-26
 * @설명 : 설정 답과 저장(PUT /settings) 본문을 화면이 쓰는 값과 맞바꾼다. 서버가 전체를 덮어쓰므로 바꾸지 않은 값도 함께 보낸다.
 *        언제 읽고 저장할지는 settingsStore.js가 정한다.
 *        showPeriod는 설정 답을 받기 전에는 null(모름)이다. 꺼 둔 사람에게 Pink가 잠깐이라도 보이지 않게, 모르는 동안에는 켜진 것으로 치지 않는다.
 */
export const UNKNOWN_SETTINGS = Object.freeze({
  showHolidays: true, showAnniversaries: true, showPeriod: null, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00',
});

const yn = (on) => (on ? 'Y' : 'N');

/* 서버 답을 화면이 쓰는 값으로 바꾼다 */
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

export function settingsPayload(settings) {
  return {
    showHolidaysYn: yn(settings.showHolidays),
    showAnniversariesYn: yn(settings.showAnniversaries),
    showPeriodYn: yn(settings.showPeriod),
    defaultCycleLength: settings.defaultCycleLength,
    historyCycleCount: settings.historyCycleCount,
    notificationTime: settings.notificationTime,
  };
}
