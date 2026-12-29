import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createPortfolioApi } from './api/portfolioApi.js';
import { cardPeriod, clearedDate, detailPeriod, portfolioRequest } from './portfolioForm.js';

const filled = {
  name: '지어낸 프로젝트', subtitle: '지어낸 부제', stacks: ['Java', 'React'], startDt: '2024-01-02', endDt: '2024-03-04',
  projectRole: '지어낸 역할', description: '지어낸 설명',
};
const sentFields = {
  subtitle: '지어낸 부제', techStack: 'Java, React', startDt: '2024-01-02', endDt: '2024-03-04', projectRole: '지어낸 역할', description: '지어낸 설명',
};
const emptied = { subtitle: ['subtitle', ''], techStack: ['stacks', []], startDt: ['startDt', ''], endDt: ['endDt', ''], projectRole: ['projectRole', ''], description: ['description', ''] };

async function sentByUpdate(form) {
  let sent;
  const api = createPortfolioApi({ put: async (path, body) => { sent = JSON.parse(JSON.stringify(body)); } });
  await api.updatePortfolio('FAKE-ID', portfolioRequest('edit', form, []));
  return sent;
}

test('고치기에서 비운 선택 칸은 ""로 가고, 손대지 않은 칸은 값 그대로 간다', async () => {
  for (const [field, [key, empty]] of Object.entries(emptied)) {
    const sent = await sentByUpdate({ ...filled, [key]: empty });
    assert.equal(sent[field], '', field);
    for (const [other, value] of Object.entries(sentFields)) {
      if (other !== field) assert.equal(sent[other], value, `${field}를 지울 때 ${other}`);
    }
  }
});

test('날짜 칸의 조각을 모두 지우면 값을 비우고, 일부만 지우면 그대로 둔다', () => {
  assert.equal(clearedDate(['', '', '']), true);
  assert.equal(clearedDate(['2024', '', '']), false);
  assert.equal(clearedDate([]), false);
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  for (const setter of ['setStartDt', 'setEndDt']) assert.ok(app.includes(`onChange={clearWhenEmptied(${setter})}`), setter);
});

test('만들기는 빈 날짜를 null로 보낸다', () => {
  const body = portfolioRequest('create', { ...filled, startDt: '', endDt: '', subtitle: '  ' }, []);
  assert.equal(body.startDt, null);
  assert.equal(body.endDt, null);
  assert.equal(body.subtitle, '');
});

test('서버가 ""로 준 날짜는 값 없음과 똑같이 보인다', () => {
  for (const empty of ['', null, undefined]) {
    assert.equal(cardPeriod({ startDt: '2024-01-02', endDt: empty }), '2024-01-02 ~ 진행 중');
    assert.equal(cardPeriod({ startDt: empty, endDt: empty }), '기간 미설정');
    assert.equal(detailPeriod({ startDt: empty, endDt: empty }), '미설정 ~ 진행 중');
  }
});

test('고치기 창과 카드·상세는 이 함수를 쓴다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /onSave\(portfolioRequest\(mode, \{ name, subtitle, stacks: selectedStacks, startDt, endDt, projectRole, description \}, processedLinks\)\)/);
  assert.match(app, /\{cardPeriod\(portfolio\)\}/);
  assert.match(app, /\{detailPeriod\(portfolio\)\}/);
});
