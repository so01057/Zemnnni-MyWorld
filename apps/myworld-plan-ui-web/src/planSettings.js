/**
 * @작성자 : zemnnni
 * @파일명 : planSettings
 * @작성일 : 2026-12-26
 * @설명 : 설정 답과 저장(PATCH /settings) 본문을 화면이 쓰는 값과 맞바꾼다. 본문에는 바꾼 칸만 담고, 서버는 없는 칸을 그대로 둔다.
 *        언제 읽고 저장할지는 settingsStore.js가 정한다.
 *        showPeriod는 설정 답을 받기 전에는 null(모름)이다. 꺼 둔 사람에게 Pink가 잠깐이라도 보이지 않게, 모르는 동안에는 켜진 것으로 치지 않는다.
 */
export const UNKNOWN_SETTINGS = Object.freeze({
  showHolidays: true, showAnniversaries: true, showPeriod: null, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00',
});

/* 서버에서 "Y"와 "N"인 칸. 서버의 이름에는 Yn이 붙는다 */
const YN_CELLS = ['showHolidays', 'showAnniversaries', 'showPeriod'];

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

/* 바꾼 칸만 담은 저장 본문 */
export function settingsPayload(edit) {
  return Object.fromEntries(Object.entries(edit).map(([cell, value]) => (
    YN_CELLS.includes(cell) ? [`${cell}Yn`, value ? 'Y' : 'N'] : [cell, value]
  )));
}
