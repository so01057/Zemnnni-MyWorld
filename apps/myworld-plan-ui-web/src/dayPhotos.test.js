import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  applyUploadedPhoto, checkPhotoFile, formatLogTime, gatewayImageUrl, mergeDayCovers, mergePhotoLogs, monthGridRange, PHOTO_MAX_BYTES,
  photoActionStatus, photoLabel, replaceDayCover, uploaderName,
} from './dayPhotos.js';

test('대표로·삭제 처리 중과 완료에는 안내 문구, 실패와 상태 없음은 빈 값이다', () => {
  assert.equal(photoActionStatus({ kind: 'cover', phase: 'running' }), '대표 사진을 바꾸는 중이에요…');
  assert.equal(photoActionStatus({ kind: 'delete', phase: 'running' }), '사진을 지우는 중이에요…');
  assert.equal(photoActionStatus({ kind: 'cover', phase: 'done' }), '대표 사진을 바꿨어요');
  assert.equal(photoActionStatus({ kind: 'delete', phase: 'done' }), '사진을 지웠어요');
  /* 실패는 경고색 오류 문구(role="alert")가 알린다 */
  assert.equal(photoActionStatus({ kind: 'cover', phase: 'failed' }), '');
  assert.equal(photoActionStatus({ kind: 'delete', phase: 'failed' }), '');
  assert.equal(photoActionStatus(null), '');
  assert.equal(photoActionStatus({ kind: 'upload', phase: 'running' }), '');
});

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

test('올리기 전 검사: 10MB 초과와 형식 밖은 서버와 같은 문구, 형식을 모르면 서버에 맡긴다', () => {
  assert.equal(checkPhotoFile({ size: PHOTO_MAX_BYTES, type: 'image/jpeg' }), null);
  assert.equal(checkPhotoFile({ size: 1024, type: 'image/webp' }), null);
  assert.equal(checkPhotoFile({ size: 1024, type: 'image/png' }), null);
  assert.equal(checkPhotoFile({ size: PHOTO_MAX_BYTES + 1, type: 'image/jpeg' }), '사진은 10MB까지 올릴 수 있습니다.');
  assert.equal(checkPhotoFile({ size: 1024, type: 'image/gif' }), 'JPEG, PNG, WebP 사진만 올릴 수 있습니다.');
  assert.equal(checkPhotoFile({ size: 1024, type: 'image/heic' }), 'JPEG, PNG, WebP 사진만 올릴 수 있습니다.');
  assert.equal(checkPhotoFile({ size: 1024, type: '' }), null);
  /* 크기를 먼저 본다(서버 순서와 같다) */
  assert.equal(checkPhotoFile({ size: PHOTO_MAX_BYTES + 1, type: 'image/gif' }), '사진은 10MB까지 올릴 수 있습니다.');
});

test('업로드 결과는 목록 끝에 붙고, 새 사진이 대표면 다른 대표를 내린다', () => {
  const first = { id: 'P1', coverYn: 'Y' };
  assert.deepEqual(applyUploadedPhoto([], first), [first]);
  assert.deepEqual(applyUploadedPhoto(undefined, first), [first]);
  const second = { id: 'P2', coverYn: 'N' };
  assert.deepEqual(applyUploadedPhoto([first], second), [first, second]);
  assert.deepEqual(applyUploadedPhoto([first, second], { id: 'P3', coverYn: 'Y' }), [
    { id: 'P1', coverYn: 'N' }, second, { id: 'P3', coverYn: 'Y' },
  ]);
  assert.deepEqual(applyUploadedPhoto([first, second], { id: 'P1', coverYn: 'Y', v: 2 }), [second, { id: 'P1', coverYn: 'Y', v: 2 }]);
});

test('그날 photo-covers만 새 응답으로 바꾸고, 사진이 없어진 날은 빠진다', () => {
  const covers = [
    { date: '2026-12-14', photoCount: 1, coverThumbnailUrl: '/a' },
    { date: '2026-12-15', photoCount: 2, coverThumbnailUrl: '/b?v=1' },
  ];
  assert.deepEqual(replaceDayCover(covers, '2026-12-15', [{ date: '2026-12-15', photoCount: 1, coverThumbnailUrl: '/c?v=1' }]), [
    covers[0], { date: '2026-12-15', photoCount: 1, coverThumbnailUrl: '/c?v=1' },
  ]);
  assert.deepEqual(replaceDayCover(covers, '2026-12-15', []), [covers[0]]);
  assert.deepEqual(replaceDayCover(null, '2026-12-13', [{ date: '2026-12-13', photoCount: 1, coverThumbnailUrl: '/d' }]), [
    { date: '2026-12-13', photoCount: 1, coverThumbnailUrl: '/d' },
  ]);
  assert.deepEqual(replaceDayCover(covers, '2026-12-13', [{ date: '2026-12-13', photoCount: 1, coverThumbnailUrl: '/d' }])
    .map((c) => c.date), ['2026-12-13', '2026-12-14', '2026-12-15']);
});

test('이력 시각은 UTC로 읽어 화면 시간대로 보인다', () => {
  const at = new Date(Date.UTC(2026, 11, 15, 3, 4));
  const h = at.getHours();
  const expected = `${at.getMonth() + 1}월 ${at.getDate()}일 ${h < 12 ? '오전' : '오후'} ${h % 12 || 12}:04`;
  assert.equal(formatLogTime('2026-12-15T03:04:05.123456'), expected);
  assert.equal(formatLogTime('2026-12-15T03:04:05Z'), expected);
  assert.equal(formatLogTime(null), '');
  assert.equal(formatLogTime('nope'), '');
});

test('여러 캘린더 이력을 최신순으로 합쳐 limit건만, 닉네임·행동 이름을 붙인다', () => {
  const entries = [
    {
      calendar: { id: 'A', calendarName: '우리 가족', color: '#f00' },
      members: [{ userId: 'U1', displayName: '지민' }],
      logs: [
        { id: 'L3', actorId: 'U1', action: 'DELETE', actionName: '삭제', createDt: '2026-12-15T03:00:00' },
        { id: 'L1', actorId: 'U1', action: 'UPLOAD', actionName: '등록', createDt: '2026-12-15T01:00:00' },
      ],
    },
    {
      calendar: { id: 'B', calendarName: '회사', color: '#0f0' },
      members: [],
      logs: [{ id: 'L2', actorId: '01HXzzzz', action: 'COVER', actionName: '', createDt: '2026-12-15T02:00:00' }],
    },
  ];
  const merged = mergePhotoLogs(entries);
  assert.deepEqual(merged.map((l) => [l.id, l.calendarId, l.actor, l.actionName]), [
    ['L3', 'A', '지민', '삭제'], ['L2', 'B', '멤버 ZZZZ', 'COVER'], ['L1', 'A', '지민', '등록'],
  ]);
  assert.equal(merged[0].color, '#f00');
  assert.deepEqual(merged.map((l) => l.calendarName), ['우리 가족', '회사', '우리 가족']);
  assert.equal(merged[0].time, formatLogTime('2026-12-15T03:00:00'));
  assert.deepEqual(mergePhotoLogs(entries, 2).map((l) => l.id), ['L3', 'L2']);
  assert.deepEqual(mergePhotoLogs([]), []);
});

test('사진 이름은 같은 사람이 올린 사진끼리도 순번으로 구분되고, 캘린더가 여럿이면 캘린더 이름을 붙인다', () => {
  const labels = [0, 1, 2].map((index) => photoLabel({ uploader: '지민', index, total: 3 }));
  assert.deepEqual(labels, ['지민님 사진 1/3', '지민님 사진 2/3', '지민님 사진 3/3']);
  assert.equal(new Set(labels).size, 3);
  assert.equal(photoLabel({ uploader: '지민', index: 1, total: 2, calendarName: '우리 가족' }), '우리 가족 지민님 사진 2/2');
});
