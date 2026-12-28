import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { readSettings, settingsPayload } from './planSettings.js';

test('저장 본문은 바꾼 칸만 담는다. 자동(null)도 담고, dueDateNotificationYn은 보내지 않는다', () => {
  assert.deepEqual(settingsPayload({ showPeriod: false }), { showPeriodYn: 'N' });
  assert.deepEqual(settingsPayload({ showHolidays: true, showAnniversaries: false }), { showHolidaysYn: 'Y', showAnniversariesYn: 'N' });
  assert.deepEqual(settingsPayload({ defaultCycleLength: null, historyCycleCount: 6 }), { defaultCycleLength: null, historyCycleCount: 6 });
  assert.deepEqual(settingsPayload({ notificationTime: '07:30' }), { notificationTime: '07:30' });
  assert.doesNotMatch(readFileSync(new URL('./App.jsx', import.meta.url), 'utf8'), /dueDateNotificationYn/i);
});

test('설정 답의 빈 값은 기본값으로 읽고, "N"만 끈다', () => {
  assert.deepEqual(readSettings({ showHolidaysYn: 'N', showAnniversariesYn: 'Y', showPeriodYn: 'Y' }), {
    showHolidays: false, showAnniversaries: true, showPeriod: true, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00',
  });
});
