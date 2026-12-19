import { test } from 'node:test';
import assert from 'node:assert/strict';
import { draftReportView, menuFillLine, safeHref, sourceLabel } from './draftReport.js';

test('링크는 http·https 주소만', () => {
  assert.equal(safeHref('https://example.com/a?b=1'), 'https://example.com/a?b=1');
  assert.equal(safeHref('http://example.com'), 'http://example.com/');
  assert.equal(safeHref('javascript:alert(1)'), null);
  assert.equal(safeHref('data:text/html,x'), null);
  assert.equal(safeHref('/relative'), null);
  assert.equal(safeHref(undefined), null);
});

test('출처 이름은 제목, 없으면 호스트', () => {
  assert.equal(sourceLabel('https://www.example.com/x', ''), 'example.com');
  assert.equal(sourceLabel('https://example.com/x', '지어낸 지도'), '지어낸 지도');
  assert.equal(sourceLabel('not a url'), 'not a url');
});

test('옛 초안(보고서에 concept·web 없음)은 빈 요약', () => {
  const v = draftReportView({ rounds: 1, passed: true });
  assert.deepEqual(v, { concept: null, searched: false, facts: [], dropped: [], sources: [], notes: [], missingMenus: [], menuFill: null });
  assert.deepEqual(draftReportView(null).facts, []);
});

test('웹에서 찾은 정보: 사실과 안전한 링크, 출처 없는 사실은 따로', () => {
  const v = draftReportView({
    concept: '털털한',
    images: { sent: 2, total: 2 },
    web: {
      searched: true, searches: 2,
      facts: [{ fact: '지어낸 영업시간 11시~21시', url: 'https://example.com/a' }, { fact: '나쁜 링크', url: 'javascript:alert(1)' }, { fact: ' ', url: 'https://x' }],
      dropped: [{ fact: '지어낸 주차 정보', url: 'https://example.org/none' }],
      sources: [{ url: 'https://example.com/a', title: '지어낸 가게 정보' }, { url: '' }],
    },
  });
  assert.equal(v.concept, '털털한');
  assert.equal(v.searched, true);
  assert.deepEqual(v.facts.map((f) => [f.fact, f.href]), [['지어낸 영업시간 11시~21시', 'https://example.com/a'], ['나쁜 링크', null]]);
  assert.deepEqual(v.dropped, [{ fact: '지어낸 주차 정보', url: 'https://example.org/none' }]);
  assert.deepEqual(v.sources.map((s) => s.label), ['지어낸 가게 정보']);
  assert.deepEqual(v.notes, []);
});

test('CLI로 쓰면 사진·웹 검색이 빠졌다는 안내, 위치가 없으면 서버 안내 그대로', () => {
  const cli = draftReportView({ backends: ['CLI'], web: { searched: false, note: '웹 검색 없음(CLI로 씀)' }, images: { sent: 0, total: 3, note: '사진 없이 씀(사진 이름·설명만 보고 씀)' } });
  assert.equal(cli.notes.length, 2);
  assert.match(cli.notes[0], /CLI/);
  assert.match(cli.notes[1], /^사진: /);
  const noLocation = draftReportView({ backends: ['API'], web: { searched: false, note: '위치가 없어 웹 검색 안 함' } });
  assert.deepEqual(noLocation.notes, ['위치가 없어 웹 검색 안 함']);
});

test('남은 지적은 "서버 검사에서 걸린 것"에 이미 보이는 지적을 빼고 한 번씩만', async () => {
  const { remainingIssues } = await import('./draftReport.js');
  const report = {
    checks: [
      { code: 'MIN_LENGTH', name: '본문 길이', pass: false, issues: ['본문이 308자입니다.'] },
      { code: 'PHOTO_TEXT', name: '사진 설명', pass: true, issues: [] },
    ],
    remaining: ['[서버 검사: 본문 길이] 본문이 308자입니다.', '[2. 근거 없는 사실] 지어낸 지적', '[2. 근거 없는 사실] 지어낸 지적'],
  };
  assert.deepEqual(remainingIssues(report), ['[2. 근거 없는 사실] 지어낸 지적']);
  assert.deepEqual(remainingIssues({ remaining: ['[서버 검사: 본문 길이] x'] }), ['[서버 검사: 본문 길이] x']);
  assert.deepEqual(remainingIssues(null), []);
});

test('빠진 메뉴: 빈 이름은 빼고 같은 이름은 한 번, 옛 초안은 빈 목록', () => {
  assert.deepEqual(draftReportView({ missingMenus: [' 지어낸 짬뽕 ', '', null, '지어낸 짬뽕', '지어낸 탕수육'] }).missingMenus, ['지어낸 짬뽕', '지어낸 탕수육']);
  assert.deepEqual(draftReportView({ missingMenus: [] }).missingMenus, []);
  assert.deepEqual(draftReportView({}).missingMenus, []);
  assert.deepEqual(draftReportView({ missingMenus: '지어낸 짬뽕' }).missingMenus, []);
  assert.deepEqual(draftReportView(null).missingMenus, []);
});

test('메뉴 채우기 결과 한 줄: 채운 메뉴, 못 채운 이유, 안 했으면 없음(T-40an)', () => {
  assert.equal(menuFillLine(undefined), null);
  assert.equal(draftReportView({}).menuFill, null);
  const applied = draftReportView({ missingMenus: ['지어낸 탕수육'], menuFill: { missing: ['지어낸 짬뽕', '지어낸 탕수육'], applied: true } });
  assert.ok(applied.menuFill.includes('지어낸 짬뽕 문단을 마지막에 더했어요'));
  assert.ok(!applied.menuFill.includes('지어낸 탕수육'));
  const failed = draftReportView({ missingMenus: ['지어낸 짬뽕'], menuFill: { missing: ['지어낸 짬뽕'], applied: false, reason: '지어낸 이유예요.' } });
  assert.equal(failed.menuFill, '메뉴 채우기를 못 했어요: 지어낸 이유예요.');
  assert.equal(menuFillLine({ missing: ['지어낸 짬뽕'], applied: false }), '메뉴 채우기를 못 했어요: 지어낸 짬뽕');
  assert.equal(menuFillLine({ applied: false }), null);
});
