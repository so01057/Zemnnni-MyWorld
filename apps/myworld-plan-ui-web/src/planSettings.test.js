import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { readSettings, settingsPayload } from './planSettings.js';

const current = { showHolidays: true, showAnniversaries: false, showPeriod: true, defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:30' };

test('저장 본문은 여섯 값을 모두 담고 dueDateNotificationYn은 보내지 않는다', () => {
  assert.deepEqual(settingsPayload(current), {
    showHolidaysYn: 'Y', showAnniversariesYn: 'N', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:30',
  });
  assert.doesNotMatch(readFileSync(new URL('./App.jsx', import.meta.url), 'utf8'), /dueDateNotificationYn/i);
});

test('설정 답의 빈 값은 기본값으로 읽고, "N"만 끈다', () => {
  assert.deepEqual(readSettings({ showHolidaysYn: 'N', showAnniversariesYn: 'Y', showPeriodYn: 'Y' }), {
    showHolidays: false, showAnniversaries: true, showPeriod: true, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00',
  });
});
