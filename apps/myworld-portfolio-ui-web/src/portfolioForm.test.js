import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createPortfolioApi } from './api/portfolioApi.js';
import { cardPeriod, clearedDate, createRequest, detailPeriod, formOf, updateRequest } from './portfolioForm.js';

const CODES = [{ code: 'GITHUB', codeName: 'GitHub', etcYn: 'N' }, { code: 'ETC', codeName: '기타', etcYn: 'Y' }];
const saved = {
  id: 'FAKE-ID', portfolioName: '지어낸 프로젝트', subtitle: '지어낸 부제', techStack: 'Java, React', startDt: '2024-01-02', endDt: '2024-03-04',
  projectRole: '지어낸 역할', description: '지어낸 설명',
  links: [{ linkType: 'GITHUB', linkLabel: 'GitHub', linkUrl: 'https://example.com/a', sortOrder: 0 }],
};
const optional = { subtitle: ['subtitle', ''], techStack: ['stacks', []], startDt: ['startDt', ''], endDt: ['endDt', ''], projectRole: ['projectRole', ''], description: ['description', ''] };

/* 창을 portfolio로 열어 edits만큼 고치고 저장할 때 서버로 가는 몸. 요청이 없으면 null */
async function sentByUpdate(portfolio, edits) {
  const opened = formOf(portfolio);
  const body = updateRequest(opened, { ...opened, ...edits }, CODES);
  if (!body) return null;
  let sent;
  const api = createPortfolioApi({ put: async (path, json) => { sent = JSON.parse(JSON.stringify(json)); } });
  await api.updatePortfolio(portfolio.id, body);
  return sent;
}

test('고치기에서 지운 칸은 ""로 가고, 손대지 않은 칸은 가지 않는다', async () => {
  for (const [field, [key, empty]] of Object.entries(optional)) {
    assert.deepEqual(await sentByUpdate(saved, { [key]: empty }), { [field]: '' }, field);
  }
});

test('낡은 값으로 연 창에서 이름만 고치면 이름만 간다', async () => {
  for (const none of [null, '', undefined]) {
    const stale = { ...saved, subtitle: none, techStack: none, startDt: none, endDt: none, projectRole: none, description: none, links: none || null };
    assert.deepEqual(await sentByUpdate(stale, { name: '새 이름' }), { portfolioName: '새 이름' });
  }
});

test('바꾼 칸은 새 값으로 가고, 처음 값으로 되돌린 칸은 가지 않는다', async () => {
  assert.deepEqual(await sentByUpdate(saved, { endDt: '2025-06-07', stacks: ['Java'] }), { endDt: '2025-06-07', techStack: 'Java' });
  assert.deepEqual(await sentByUpdate(saved, { name: '새 이름', endDt: '2024-03-04', stacks: ['Java', 'React'] }), { portfolioName: '새 이름' });
});

test('아무것도 바꾸지 않으면 보낼 것이 없다', async () => {
  assert.equal(await sentByUpdate(saved, {}), null);
  assert.equal(await sentByUpdate({ ...saved, techStack: 'Java,React', subtitle: ' 지어낸 부제 ' }, {}), null);
});

test('링크는 바꿨을 때만 가고, 모두 지우면 빈 목록이 간다', async () => {
  const [link] = formOf(saved).links;
  assert.deepEqual(await sentByUpdate(saved, { links: [] }), { links: [] });
  assert.deepEqual(await sentByUpdate(saved, { links: [{ ...link, linkUrl: 'https://example.com/b' }] }), { links: [{ ...saved.links[0], linkUrl: 'https://example.com/b' }] });
  assert.equal(await sentByUpdate(saved, { links: [link, { linkType: '', linkLabel: '', linkUrl: '' }] }), null, '주소를 적지 않은 줄은 바꾼 것이 아니다');
});

test('날짜 칸의 조각을 모두 지우면 값을 비우고, 일부만 지우면 그대로 둔다', () => {
  assert.equal(clearedDate(['', '', '']), true);
  assert.equal(clearedDate(['2024', '', '']), false);
  assert.equal(clearedDate([]), false);
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  for (const setter of ['setStartDt', 'setEndDt']) assert.ok(app.includes(`onChange={clearWhenEmptied(${setter})}`), setter);
});

test('만들기는 모든 칸을 보내고 빈 날짜는 null이다', () => {
  assert.deepEqual(createRequest({ ...formOf(undefined), name: ' 새 프로젝트 ', subtitle: '  ' }, CODES), {
    portfolioName: '새 프로젝트', subtitle: '', techStack: '', startDt: null, endDt: null, projectRole: '', description: '', links: [],
  });
});

test('서버가 ""로 준 날짜는 값 없음과 똑같이 보인다', () => {
  for (const empty of ['', null, undefined]) {
    assert.equal(cardPeriod({ startDt: '2024-01-02', endDt: empty }), '2024-01-02 ~ 진행 중');
    assert.equal(cardPeriod({ startDt: empty, endDt: empty }), '기간 미설정');
    assert.equal(detailPeriod({ startDt: empty, endDt: empty }), '미설정 ~ 진행 중');
  }
});

test('고치기 창과 카드·상세는 이 함수를 쓰고, 보낼 것이 없으면 요청 없이 창을 닫는다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\r\n/g, '\n');
  assert.match(app, /const \[opened\] = useState\(\(\) => formOf\(initial\)\);/);
  assert.match(app, /mode === 'create' \? createRequest\(form, linkTypeCodes\) : updateRequest\(opened, form, linkTypeCodes, unsureFields\(\)\);\n\s*if \(body\) onSave\(body\);\n\s*else onClose\(\);/);
  assert.match(app, /\{cardPeriod\(portfolio\)\}/);
  assert.match(app, /\{detailPeriod\(portfolio\)\}/);
});
