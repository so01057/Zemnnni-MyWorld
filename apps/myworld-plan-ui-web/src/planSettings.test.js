import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { settingsPayload } from './planSettings.js';

const current = { showHolidays: true, showAnniversaries: false, showPeriod: true, defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:30' };

test('다른 설정을 저장해도 "내일 일정" 알림 시각은 그대로이고 dueDateNotificationYn은 보내지 않는다', () => {
  assert.deepEqual(settingsPayload(current, { showHolidaysYn: 'N' }), {
    showHolidaysYn: 'N', showAnniversariesYn: 'N', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:30',
  });
  assert.doesNotMatch(readFileSync(new URL('./App.jsx', import.meta.url), 'utf8'), /dueDateNotificationYn/i);
});

test('알림 시각을 바꾸면 그 값만 바뀐다', () => {
  assert.deepEqual(settingsPayload(current, { notificationTime: '21:00' }), { ...settingsPayload(current), notificationTime: '21:00' });
});
