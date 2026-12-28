import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { knownSettings, readSettings, settingsPayload } from './planSettings.js';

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

test('설정을 모르는 동안 다른 설정을 저장하면 먼저 읽어, 꺼 둔 Pink 표시를 켜지 않는다', async () => {
  const answer = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'N', defaultCycleLength: 30, historyCycleCount: null, notificationTime: '21:00:00' };
  const now = await knownSettings({ ...current, showPeriod: null }, async () => answer);
  assert.deepEqual(settingsPayload(now, { showHolidaysYn: 'N' }), { ...answer, showHolidaysYn: 'N', notificationTime: '21:00' });
  await assert.rejects(knownSettings({ ...current, showPeriod: null }, async () => { throw new Error('지어낸 실패'); }));
  assert.equal(await knownSettings(current, () => assert.fail('알고 있으면 다시 읽지 않는다')), current);
});

test('설정 답의 빈 값은 기본값으로 읽고, "N"만 끈다', () => {
  assert.deepEqual(readSettings({ showHolidaysYn: 'N', showAnniversariesYn: 'Y', showPeriodYn: 'Y' }), {
    showHolidays: false, showAnniversaries: true, showPeriod: true, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00',
  });
});
