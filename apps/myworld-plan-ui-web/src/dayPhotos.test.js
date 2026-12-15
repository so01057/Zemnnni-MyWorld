import { test } from 'node:test';
import assert from 'node:assert/strict';
import { gatewayImageUrl, mergeDayCovers, monthGridRange, uploaderName } from './dayPhotos.js';

test('월 격자 범위는 1일이 든 주의 일요일부터 42일째까지다', () => {
  /* 2026-12-01은 화요일 → 11/29(일)부터 42칸 */
  assert.deepEqual(monthGridRange(2026, 11), { from: '2026-11-29', to: '2027-01-09' });
  /* 2026-02-01은 일요일 → 그날부터 시작 */
  assert.deepEqual(monthGridRange(2026, 1), { from: '2026-02-01', to: '2026-03-14' });
});

test('상대 이미지 경로에 게이트웨이 주소를 붙이고, 절대 URL과 빈 값은 그대로 둔다', () => {
  const path = '/api/v1/plan/calendars/C1/photos/P1/thumbnail?v=2';
  assert.equal(gatewayImageUrl('http://localhost:8080', path), `http://localhost:8080${path}`);
  assert.equal(gatewayImageUrl('https://api.example.com/', path), `https://api.example.com${path}`);
  assert.equal(gatewayImageUrl('https://api.example.com', 'https://cdn.example.com/a.jpg'), 'https://cdn.example.com/a.jpg');
  assert.equal(gatewayImageUrl('https://api.example.com', null), null);
});

test('같은 날 여러 캘린더에 대표가 있으면 캘린더 순서에서 앞선 것을 쓰고, 장수는 합친다', () => {
  const covers = {
    A: [{ date: '2026-12-15', photoCount: 1, coverPhotoId: 'PA', coverThumbnailUrl: '/a?v=1' }],
    B: [
      { date: '2026-12-15', photoCount: 2, coverPhotoId: 'PB', coverThumbnailUrl: '/b?v=1' },
      { date: '2026-12-16', photoCount: 3, coverPhotoId: 'PB2', coverThumbnailUrl: '/b2?v=4' },
    ],
  };
  assert.deepEqual(mergeDayCovers(['B', 'A'], covers, 'http://gw'), {
    '2026-12-15': { calendarId: 'B', coverUrl: 'http://gw/b?v=1', photoCount: 3 },
    '2026-12-16': { calendarId: 'B', coverUrl: 'http://gw/b2?v=4', photoCount: 3 },
  });
  assert.equal(mergeDayCovers(['A', 'B'], covers, 'http://gw')['2026-12-15'].calendarId, 'A');
});

test('실패한 캘린더(null), 목록에 없는 캘린더, 사진 0장인 날은 빠진다', () => {
  const covers = {
    A: null,
    B: [{ date: '2026-12-01', photoCount: 0, coverPhotoId: null, coverThumbnailUrl: null }],
    C: [{ date: '2026-12-02', photoCount: 1, coverPhotoId: 'PC', coverThumbnailUrl: '/c?v=1' }],
  };
  assert.deepEqual(mergeDayCovers(['A', 'B'], covers, 'http://gw'), {});
});

test('대표 URL이 없는 캘린더는 장수만 더하고 다음 캘린더의 대표를 쓴다', () => {
  const covers = {
    A: [{ date: '2026-12-15', photoCount: 1, coverPhotoId: null, coverThumbnailUrl: null }],
    B: [{ date: '2026-12-15', photoCount: 1, coverPhotoId: 'PB', coverThumbnailUrl: '/b?v=1' }],
  };
  assert.deepEqual(mergeDayCovers(['A', 'B'], covers, 'http://gw')['2026-12-15'], { calendarId: 'B', coverUrl: 'http://gw/b?v=1', photoCount: 2 });
});

test('올린 사람은 멤버의 displayName, 없으면 별명, 멤버가 아니면 대체 표시명', () => {
  const members = [
    { userId: '01HXAAAA', displayName: '지민', nickname: null },
    { userId: '01HXBBBB', displayName: '', nickname: '민수' },
  ];
  assert.equal(uploaderName(members, '01HXAAAA'), '지민');
  assert.equal(uploaderName(members, '01HXBBBB'), '민수');
  assert.equal(uploaderName(members, '01HXcccc'), '멤버 CCCC');
  assert.equal(uploaderName(undefined, '01HXdddd'), '멤버 DDDD');
});
