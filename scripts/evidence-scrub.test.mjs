/* 증거 기록 가리기(scripts/evidence-scrub.mjs)의 시험. 값은 모두 지어낸 것이고 토큰 모양 글자는 여기서 조립한다. */
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { scrubText, scrubTokens } from './e2e-screens.mjs';
import { MASK, scrubEvidence } from './evidence-scrub.mjs';
import { replaceTokens } from './token-shapes.mjs';

const jwt = (c) => [`eyJ${c.repeat(12)}`, c.repeat(16), c.repeat(12)].join('.');
const access = jwt('a');
const refresh = ['rt', 'f'.repeat(24)].join('-');
const password = ['Fake', 'pass', '1!'].join('-');

const record = {
  gateway: 'http://localhost:8080', loginId: 'smokefake', failures: 1,
  calls: [
    { method: 'POST', path: '/api/v1/auth/login', request: { loginId: 'smokefake', password }, status: 200, response: { success: true, data: { accessToken: access, refreshToken: refresh, user: { id: '01FAKE' } } } },
    { method: 'POST', path: '/api/v1/users/me/withdrawal', request: { password: `${password}x`, confirmText: '탈퇴' }, status: 400, response: { success: false, code: 'AUTH041', message: `비밀번호 ${password} 가 다름` } },
    { method: 'GET', path: `/api/v1/notify/rooms?access_token=${access}&size=20`, status: 401, response: `Authorization: Bearer ${access}` },
    { method: 'GET', path: '/x', status: 502, response: `<html>refreshToken=${refresh}; {"accessToken":"${refresh}2","code":"X1"}` },
    { method: 'GET', path: '/me', status: 200, response: { passwordRequired: true, accessToken: null, refreshToken: '', items: [{ 'Set-Cookie': `refreshToken=${refresh}` }, jwt('b')] } },
  ],
};

test('토큰, 쿠키, 비밀번호가 어디에도 남지 않는다', () => {
  const out = JSON.stringify(scrubEvidence(record));
  for (const secret of [access, jwt('b'), refresh, password]) assert.ok(!out.includes(secret), out);
  assert.doesNotMatch(out, /eyJ[\w-]{8,}/);
});

test('실패 원인을 볼 값은 남는다', () => {
  const { failures, loginId, calls } = scrubEvidence(record);
  assert.deepEqual([failures, loginId], [1, 'smokefake']);
  assert.deepEqual(calls[0], { method: 'POST', path: '/api/v1/auth/login', request: { loginId: 'smokefake', password: MASK }, status: 200,
    response: { success: true, data: { accessToken: MASK, refreshToken: MASK, user: { id: '01FAKE' } } } });
  assert.deepEqual([calls[1].status, calls[1].response.code, calls[1].response.message], [400, 'AUTH041', `비밀번호 ${MASK} 가 다름`]);
  assert.match(calls[2].path, /^\/api\/v1\/notify\/rooms\?access_token=.*&size=20$/);
  assert.match(calls[3].response, /"code":"X1"/);
  assert.deepEqual([calls[4].response.passwordRequired, calls[4].response.accessToken, calls[4].response.refreshToken], [true, null, '']);
});

test('주소의 쿼리와 로그인 값이 없는 기록은 그대로다', () => {
  const plain = { path: '/api/v1/invest/transactions?types=DIVIDEND&from=2026-01-01', status: 400, response: { code: 'INV022', traceId: 'a'.repeat(32) } };
  assert.deepEqual(scrubEvidence(plain), plain);
});

test('원래 기록은 바꾸지 않는다', () => {
  const before = structuredClone(record);
  scrubEvidence(record);
  assert.deepEqual(record, before);
});

test('스모크는 가린 기록만 저장한다', () => {
  const smoke = readFileSync(new URL('./e2e-smoke.mjs', import.meta.url), 'utf8');
  assert.deepEqual([...smoke.matchAll(/writeFileSync\(.*/g)].map((m) => m[0]),
    ['writeFileSync(file, JSON.stringify(scrubEvidence({ gateway, loginId, failures, calls: evidence }), null, 2));']);
});

const key = ['fk', 'k'.repeat(20)].join('-');
const session = ['fs', 's'.repeat(18)].join('-');
const once = ['Zx9', 'q'.repeat(10), '7w'].join('');
const spaced = ['Fake', 'pa ss', '&1'].join('/');
const short = ['p', '4', 'q'].join('');
const basic = Buffer.from(['fake', spaced].join(':')).toString('base64');
const wide = {
  calls: [
    { path: '/a', request: { passwordConfirm: spaced, pw: short, apiKey: key, sessionId: session, inviteCode: once, resetLink: `http://localhost/reset/${once}x`, code: `${once}y` }, status: 400, response: { code: 'FAKE001', statusCode: 400, stockCode: '000001', serviceKey: 'fake', passwordRequired: false } },
    { path: '/b', status: 200, response: { tokens: [refresh, `${key}1`], token: { value: `${session}1`, expiresIn: 60, issued: true }, 'Set-Cookie': [`sid=${session}2; Path=/`], passwords: { old: `${spaced}3`, next: null } } },
    { path: `/c?code=${once}z&id_token=${key}2&state=s1`, request: `loginId=fake&password=${encodeURIComponent(`${spaced}4`)}&keep=1`, status: 302, response: `Authorization: Basic ${basic}` },
    { path: '/d', status: 500, response: `next=${encodeURIComponent(`/x?access_token=${key}3&n=1`)} sent ${encodeURIComponent(`Bearer ${refresh}4`)} ${encodeURIComponent(spaced)} 값 ${short} 다름, ${session}2` },
    { path: '/e', status: 502, response: `{\\"accessToken\\":\\"${key}5\\",\\"n\\":1} {"sessionKey":123456789012,"password":"${short}9","code":"FAKE002"} Cookie: fake=${session}6` },
  ],
};

test('증거 가리기 범위: 칸 이름으로 아는 값과 그 아래 값이 남지 않는다', () => {
  const { calls } = scrubEvidence(wide);
  assert.deepEqual(calls[0].request, { passwordConfirm: MASK, pw: MASK, apiKey: MASK, sessionId: MASK, inviteCode: MASK, resetLink: MASK, code: MASK });
  assert.deepEqual(calls[1].response, { tokens: [MASK, MASK], token: { value: MASK, expiresIn: MASK, issued: true }, 'Set-Cookie': [MASK], passwords: { old: MASK, next: null } });
});

test('증거 가리기 범위: 글 속의 값이 남지 않는다', () => {
  const out = JSON.stringify(scrubEvidence(wide));
  for (const secret of [key, session, once, spaced, encodeURIComponent(spaced), basic, refresh, '123456789012', `"${short}`, ` ${short} `]) assert.ok(!out.includes(secret), `${secret}: ${out}`);
});

test('증거 가리기 범위: 실패 원인을 볼 값은 남는다', () => {
  const { calls } = scrubEvidence(wide);
  assert.deepEqual(calls[0].response, wide.calls[0].response);
  assert.deepEqual(calls.map((c) => [c.path.split('?')[0], c.status]), [['/a', 400], ['/b', 200], ['/c', 302], ['/d', 500], ['/e', 502]]);
  assert.match(calls[2].path, /&state=s1$/);
  assert.match(calls[2].request, /^loginId=fake&password=.*&keep=1$/);
  assert.match(calls[3].response, / 값 .* 다름, /);
  assert.match(calls[4].response, /\\"n\\":1\} .*"code":"FAKE002"\}/);
});

test('비밀이 아닌 값은 가리지 않는다: 블로그의 분류, 시리즈, 태그', () => {
  const blog = { calls: [
    { method: 'POST', path: '/api/v1/blog/admin/categories', request: { code: 'smoke-m1x2k3q4', name: '지어낸 분류', sortOrder: 99 }, status: 201, response: { success: true } },
    { method: 'GET', path: '/api/v1/blog/admin/categories/smoke-m1x2k3q4', status: 200, response: { data: [{ code: 'smoke-m1x2k3q4', name: '지어낸 분류', sortOrder: 99, useYn: 'Y', postCount: 0 }] } },
    { method: 'GET', path: '/api/v1/blog/series', status: 200, response: { data: [{ code: 'e2e', title: '지어낸 시리즈', description: '설명', useYn: 'Y', postCount: 1 }] } },
    { method: 'GET', path: '/api/v1/blog/tags', status: 200, response: { data: [{ code: 'fake2 태그', name: 'fake2 태그', postCount: 1 }] } },
    { method: 'GET', path: '/api/v1/blog/posts/smoke-m1x2k3q4', status: 200, response: { data: { slug: 'smoke-m1x2k3q4', categoryCode: 'smoke-m1x2k3q4', seriesCode: 'e2e', tags: ['fake2 태그', 'e2e'], body: 'npm run verify:e2e' } } },
  ] };
  assert.deepEqual(scrubEvidence(blog), blog);
});

test('코드 표의 줄이 아니면 code 는 그대로 가린다', () => {
  const rows = [{ code: once }, { code: once, name: '가짜' }, { code: once, name: '가짜', postCount: 1 }, { code: 'fake-m1x2', state: 's1' }, { code: 'fake-m1x2', name: '가짜', useYn: 'Y', loginId: 'fake' }, { code: 483920, name: '가짜', sortOrder: 1 }];
  for (const row of rows) assert.equal(scrubEvidence({ request: row }).request.code, MASK);
  const both = scrubEvidence({ calls: [{ password: 'fake-m1x2' }, { code: 'fake-m1x2', name: '가짜', postCount: 1 }] });
  assert.equal(both.calls[1].code, MASK);
});

test('코드 표의 줄이어도 낱말로 된 code 만 남긴다', () => {
  const item = (code, name = '지어낸 것') => scrubEvidence({ data: [{ code, name, description: '설명', useYn: 'Y' }] }).data[0].code;
  for (const code of ['go-study', 'work-log', 'e2e', 'k3s', 'java21', 'spring-cloud-gateway', 'review-2026', 'smoke-m1x2k3q4']) assert.equal(item(code), code);
  for (const code of ['node.js', '지어낸 태그', 'fresh-m1x2k3q4']) assert.equal(item(code, code), code);
  const hex = ['0a1b2c3d', '4e5f', '6a7b', '8c9d', '0e1f2a3b4c5d'];
  for (const code of [hex.join(''), hex.join('-'), 'q7w8e9r0t1y2', 'a1b-c2d-e3f', 'fake-q7w8e9r0', '01jfakefakefakefake0000000', once, 'Zx9-Qw8', 483920]) {
    assert.equal(item(code), MASK, String(code));
    assert.equal(item(code, String(code)), MASK, String(code));
  }
});

test('이름이 로그인 값인 자리의 값은 끝까지 가린다', () => {
  const [head, tail] = ['fakehead', 'faketail'];
  const texts = [
    ...['token', 'access_token', 'refresh_token', 'accessToken'].flatMap((name) => [',', ';', '\\', '%26', ',;', '%26x='].map((mark) => `/x?${name}=${head}${mark}${tail}&n=1`)),
    `{"otp":"12\n{"password":"${tail}"}`,
    `{"sessionId":"12 {"accessToken" : "${tail}","n":1}`,
    `{"apiKey":["12 {"password":"${tail}"}`,
    `Bearer ${head}%26x=Bearer ${tail}`,
    `Bearer ${head}%3Bx=Bearer ${tail}`,
  ];
  for (const given of texts) {
    const out = scrubEvidence({ response: given }).response;
    assert.ok(!out.includes(tail) && !out.includes(head), out);
  }
  const next = scrubEvidence({ password: head, text: `token: x${head}%26apiKey : ${tail}` }).text;
  assert.ok(!next.includes(tail), next);
  assert.equal(scrubEvidence(`/x?token=${head},${tail}&n=1`), `/x?token=${MASK}&n=1`);
});

test('토큰 모양 규칙은 token-shapes.mjs 한 곳에만 있고 두 스크립트가 가져다 쓴다', () => {
  for (const file of ['e2e-screens.mjs', 'evidence-scrub.mjs']) {
    const source = readFileSync(new URL(`./${file}`, import.meta.url), 'utf8');
    assert.match(source, /^import \{ replaceTokens \} from '\.\/token-shapes\.mjs';$/m, file);
    assert.doesNotMatch(source, /\\beyJ|refresh\)_\?token/, `${file} 에 토큰 모양 규칙이 따로 있다`);
  }
  for (const given of [`a ${jwt('c')}.x, -${jwt('d')}`, `Bearer ${refresh}; x`, `/x?token=${refresh}&n=1`, `${jwt('c')}.${jwt('d')}`]) {
    assert.equal(scrubTokens(given), replaceTokens(given, () => '<token>'));
    assert.notEqual(scrubTokens(given), given);
  }
});

/*
 * 글을 바꾸는 규칙의 목록. 토큰 모양을 한 스크립트에만 더하면 이 목록과 달라진다.
 * 토큰 모양이면 token-shapes.mjs 로 옮기고, 이름이나 자리로 찾는 규칙이면 여기에 더한다.
 */
const REPLACES = /\.(?:replace|replaceAll|matchAll)\((\/(?:\\.|\[(?:\\.|[^\]\\])*\]|[^/\\])+\/\w*|[^\s,()]+)/g;
const rulesIn = (source) => [...new Set([...source.matchAll(REPLACES)].map((m) => m[1]))].sort();
test('토큰 모양을 한 스크립트에만 더하면 드러난다', () => {
  assert.equal(rulesIn(String(scrubText)).length, 2, '화면 기록의 규칙은 주소와 쿼리 둘뿐이다');
  assert.match(String(scrubTokens), /\{\s*return replaceTokens\(String\(text\), \(\) => '<token>'\);\s*\}$/);
  const evidence = readFileSync(new URL('./evidence-scrub.mjs', import.meta.url), 'utf8');
  assert.match(evidence, /^const hideTokens = \(text\) => replaceTokens\(text, fill, \{ overlap: true \}\);\r?$/m);
  assert.deepEqual(rulesIn(evidence), ["'%20'", '/[.*+?^${}()|[\\]\\\\]/g', '/[_-]/g', '/^[\\da-f]{2}/i', '/^[nrt]/', 'API_KEY_ARG', 'AUTH_LINE', 'BASIC', 'BEARER', 'COOKIE_LINE', 'FILL', 'QUERY_VALUE', 'QUERY_VALUE_ENCODED', 'STRICT_FIELD', 'USERINFO', 'new', 's']);
});

test('화면 검사가 토큰 모양으로 보는 글자는 증거에서도 가린다', () => {
  for (const given of [jwt('c'), `a-${jwt('c')}.x`, `eyJ.${jwt('c')}`, `x.eyJshort.${jwt('c')}`, `Bearer ${refresh}`, `token=${refresh},x;y`]) {
    const visible = scrubTokens(given).split('<token>').join('');
    assert.ok(scrubEvidence(given).replaceAll(MASK, '').length <= visible.length, given);
    assert.notEqual(visible, given);
  }
});

test('짝이 없는 서로게이트 글자가 든 값도 가린다', () => {
  assert.deepEqual(scrubEvidence({ password: 'fake\ud800pass', text: 'x fake\ud800pass' }), { password: MASK, text: `x ${MASK}` });
});

test('긴 입력에서도 빨리 끝난다', () => {
  const repeated = ['a', 'A', '0', '-', '_', ' ', '"', '\\', '{', ':', '=', '%3D', '가', 'verif', 'invite', 'reset', 'login', 'token', 'cookie', 'token ', 'code:', '"a":', '-eyJ', 'eyJaaaaaaaa.', '-eyJaaaaaaaa', '://', '://a:', 'pin: a ', 'pin=\\', "pin:'", 'pin:[', 'a, ', '=', '?key=', '&key=Q', '%26key%3DQ', 'p256dh endpoint:', 'endpoint: auth: ', 'mwk_', 'mwk_a\n', 'mwk_a ', 'm\n', '%25', '\\n', 'X-Api-Key ', 'X-Api-Key "', 'keyPrefix key: '];
  for (const length of [1_000, 4_000, 100_000]) {
    for (const unit of repeated) {
      const long = unit.repeat(Math.ceil(length / unit.length));
      const started = performance.now();
      scrubEvidence({ text: long, [long]: 'x', password: long });
      const took = performance.now() - started;
      assert.ok(took < 1_000, `${JSON.stringify(unit)} ${length}자: ${Math.round(took)}ms`);
      for (const scrub of [scrubTokens, scrubEvidence]) {
        const from = performance.now();
        scrub(long);
        const one = performance.now() - from;
        assert.ok(one < 500, `${scrub.name} ${JSON.stringify(unit)} ${length}자: ${Math.round(one)}ms`);
      }
    }
  }
});

test('이름과 값이 이어 붙은 글에서도 값만 가린다', () => {
  const cases = [
    ['a:password:fake1', `a:password:${MASK}`],
    ['next=token=fake1&n=1', `next=token=${MASK}&n=1`],
    ['x%3Dpassword%3Dfake1%26n%3D1', `x%3Dpassword%3D${MASK}%26n%3D1`],
    ['{"a":"apiKey","sessionId" : "fake1","n":1}', `{"a":"apiKey","sessionId" : "${MASK}","n":1}`],
    ['code=FAKE001&code=Zx9fake', `code=FAKE001&code=${MASK}`],
  ];
  for (const [given, expected] of cases) assert.equal(scrubEvidence(given), expected);
});

/* 넓힌 범위의 시험 자료. 이름은 여기서 조립하고, 가려져야 할 값은 tail 하나다 */
const tail = ['Qz7', 'fake', 'V9x'].join('');
const pw = ['pass', 'word'].join('');
const inText = {
  A: [`${pw}: "${tail}"`, `${pw} = '${tail}'`, `{'${pw}':'${tail}','n':1}`, `{${pw}:"${tail}"}`],
  B: [`${pw}: ab ${tail}`, `${pw}=ab,${tail}`, `${pw}=ab;${tail}`, `${pw}: ab "${tail}"`],
  C: [`db://u:${tail}@localhost/x`, `비밀번호: ${tail}`, `Authorization: Digest a="b c", d="${tail}"`, `Authorization: ApiKey a ${tail}`],
  D: [`token=ab\uE000${tail}`, `${pw}=ab\uE000${tail}`],
};
for (const [group, texts] of Object.entries(inText)) {
  test(`넓힌 범위 ${group}: 글 속의 값이 남지 않는다`, () => {
    for (const given of texts) {
      const out = scrubEvidence({ response: given }).response;
      assert.ok(out.includes(MASK) && !out.includes(tail), out);
    }
  });
}

test('넓힌 범위: 새로 보는 이름의 값은 칸에서도 글에서도 남지 않는다', () => {
  for (const name of ['session', 'pinCode', 'x-signature', 'code_verifier', 'csrf', 'passcode', 'databaseUrl', '인증번호']) {
    const out = scrubEvidence({ request: { [name]: tail, n: 1 }, path: `/x?${name}=${tail}&n=1`, response: `앞 ${tail} 뒤` });
    assert.deepEqual(out, { request: { [name]: MASK, n: 1 }, path: `/x?${name}=${MASK}&n=1`, response: `앞 ${MASK} 뒤` });
  }
});

test('넓힌 범위: 이름과 값을 나눠 적은 머리글', () => {
  assert.deepEqual(scrubEvidence({ h: [['set-cookie', `s=${tail}`], ['accept', 'a/b']] }), { h: [['set-cookie', MASK], ['accept', 'a/b']] });
  assert.deepEqual(scrubEvidence([{ name: 'Authorization', value: tail }, { name: 'Accept', value: 'a/b' }]), [{ name: 'Authorization', value: MASK }, { name: 'Accept', value: 'a/b' }]);
});

test('일부러 가리지 않는 이름의 값은 그대로 남는다', () => {
  for (const name of ['state', 'hash', 'key', 'serviceKey', 'link', 'url', 'endpoint', 'auth']) {
    const given = { request: { [name]: tail }, path: `/x?${name}=fake-name&n=1`, response: `${name}: "${tail}"` };
    assert.deepEqual(scrubEvidence(given), given);
  }
});

test('자리로 알아보는 값: 구독 모양의 객체와 글', () => {
  const endpoint = `https://push.localhost/send/${tail}`;
  const nested = { endpoint, expirationTime: null, keys: { p256dh: `${tail}1`, auth: `${tail}2` } };
  const flat = { endpoint, auth: 'a1', name: 'fake' };
  assert.deepEqual(scrubEvidence({ request: nested, response: `앞 ${endpoint} 뒤 ${tail}2` }),
    { request: { endpoint: MASK, expirationTime: null, keys: { p256dh: MASK, auth: MASK } }, response: `앞 ${MASK} 뒤 ${MASK}` });
  assert.deepEqual(scrubEvidence({ list: [flat] }), { list: [{ endpoint: MASK, auth: MASK, name: 'fake' }] });
  for (const given of [nested, flat].flatMap((row) => [JSON.stringify(row), JSON.stringify(JSON.stringify(row))])) {
    const out = scrubEvidence({ response: given }).response;
    assert.ok(out.includes(MASK) && !out.includes(tail), out);
  }
});

test('자리로 알아보는 값: 쿼리에서는 낱말이 아닌 값만 가린다', () => {
  for (const name of ['key', 'auth', 'serviceKey', 'endpoint']) {
    assert.equal(scrubEvidence(`GET /x?${name}=${tail}%2B1,a&n=1 끝`), `GET /x?${name}=${MASK}&n=1 끝`);
    assert.equal(scrubEvidence(`next=%2Fx%3Fn%3D1%26${name}%3D${tail}%26m%3D2`), `next=%2Fx%3Fn%3D1%26${name}%3D${MASK}%26m%3D2`);
    for (const value of ['smoke', 'fake-name', 'FAKE_NAME', '12']) assert.equal(scrubEvidence(`/x?n=1&${name}=${value}`), `/x?n=1&${name}=${value}`);
  }
});

test('자리로 알아보는 값: 더한 예', () => {
  const row = { p256dh: `${tail}1`, auth: `${tail}2` };
  assert.deepEqual(scrubEvidence({ request: row }), { request: { p256dh: MASK, auth: MASK } });
  const out = scrubEvidence({ response: JSON.stringify(row) }).response;
  assert.ok(out.includes(MASK) && !out.includes(tail), out);
  assert.equal(scrubEvidence('/x?key=fake%zz&n=1'), `/x?key=${MASK}&n=1`);
});

test('값 속의 가린 자리 글자는 값을 끊지 않는다', () => {
  for (const gap of ['\n', ' \n  ']) {
    const out = scrubEvidence(`refresh_token:${gap}ab\uE000${tail}`);
    assert.ok(out.includes(MASK) && !out.includes(tail), out);
  }
});

test('넓힌 범위에서도 다음 칸과 빈 값은 남는다', () => {
  const cases = [
    [`Login(${pw}=${tail}, id=1)`, `Login(${pw}=${MASK}, id=1)`],
    [`${pw}: ab ${tail}, status: 500\nnext`, `${pw}: ${MASK}, status: 500\nnext`],
    [`{"message":"${pw}: ab ${tail}","code":"X1"}`, `{"message":"${pw}: ${MASK}","code":"X1"}`],
    ['/x?token= 으로 열기', '/x?token= 으로 열기'],
    ['token: null, n: 1', 'token: null, n: 1'],
  ];
  for (const [given, expected] of cases) assert.equal(scrubEvidence(given), expected);
});

test('이미 가린 기록을 다시 가려도 그대로다', () => {
  const once = scrubEvidence(wide);
  assert.deepEqual(scrubEvidence(once), once);
});

/* 개인 API 키의 시험 자료. 모두 지어낸 것이다. 낱말을 되풀이해 만들어 실제 키와 헷갈리지 않는다 */
const apiBody = 'FAKE'.repeat(11).slice(0, 43);
const apiKeyValue = `mwk_${apiBody}`;
const percent = (s) => [...s].map((c) => `%${c.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')}`).join('');
const unicode = (s) => [...s].map((c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, '0')}`).join('');
const cut = (s, mark, ...at) => [0, ...at].map((from, i) => s.slice(from, at[i])).join(mark);
const apiShapes = {
  '글': `만든 키 ${apiKeyValue} 를 씀`,
  'JSON 글': `{"note":"${apiKeyValue}","n":1}`,
  '주소의 경로': `/api/v1/users/me/api-keys/${apiKeyValue}`,
  '주소의 쿼리': `/x?k=${apiKeyValue}&n=1`,
  '헤더 줄': `X-Api-Key: ${apiKeyValue}`,
  '명령줄': `curl -H "X-Api-Key: ${apiKeyValue}" http://localhost`,
  '명령줄의 인자': `node send.mjs --k ${apiKeyValue} --n 1`,
  '잘린 키': `앞 ${apiKeyValue.slice(0, 20)}`,
  '줄바꿈': `앞 ${cut(apiKeyValue, '\n', 20)} 뒤`,
  '로그인 값 이름 뒤의 줄바꿈': `token=${cut(apiKeyValue, '\n', 20)}`,
  '여러 줄과 들여 쓰기': cut(apiKeyValue, '\r\n    ', 2, 6, 8, 30),
  '명령줄 줄 잇기': cut(apiKeyValue, '\\\n', 17),
  '적어 둔 줄바꿈': `{"m":"${cut(apiKeyValue, '\\n', 25)}"}`,
  '주소에 맞게 바꾼 줄바꿈': cut(apiKeyValue, '%0D%0A', 25),
  '주소 인코딩': `next=${percent(apiKeyValue)}&n=1`,
  '밑줄만 인코딩': apiKeyValue.replace('_', '%5F'),
  '두 번 인코딩': percent(percent(apiKeyValue)),
  '따옴표': `key '${apiKeyValue}'`,
  '이스케이프한 따옴표': JSON.stringify(JSON.stringify({ note: apiKeyValue })),
  '유니코드 이스케이프': `"${unicode(apiKeyValue)}"`,
};
for (const [shape, given] of Object.entries(apiShapes)) {
  test(`개인 API 키를 가린다: ${shape}`, () => {
    for (const scrub of [(s) => scrubEvidence({ response: s }).response, scrubTokens]) {
      const out = scrub(given);
      const plain = decodeURIComponent(decodeURIComponent(out)).replace(/\\+u00([\da-f]{2})/gi, (_, hex) => String.fromCharCode(parseInt(hex, 16))).replace(/\\+[rn]|[\s\\]/g, '');
      assert.ok(out !== given && !plain.includes(apiBody.slice(4, 12)), out);
    }
  });
}

test('개인 API 키 만들기의 답: key 칸은 모양이 달라도 가리고 keyPrefix 는 남긴다', () => {
  for (const value of [apiKeyValue, 'fake-other.shape']) {
    const data = { id: '01FAKE', name: '지어낸 키', keyPrefix: 'mwk_FAKE', scopes: ['notify:send'], key: value };
    const masked = { ...data, key: MASK };
    assert.deepEqual(scrubEvidence({ response: { data }, note: `받은 값 ${value}` }), { response: { data: masked }, note: `받은 값 ${MASK}` });
    assert.deepEqual(JSON.parse(scrubEvidence({ response: JSON.stringify(data) }).response), masked);
    /* 스모크가 손으로 가린 기록과 같은 결과다 */
    assert.deepEqual(scrubEvidence({ data }), scrubEvidence({ data: masked }));
  }
});

test('X-Api-Key 헤더의 값은 모양이 달라도 가린다', () => {
  const value = 'fake-other.shape';
  for (const given of [`X-Api-Key: ${value}`, `curl -H 'x-api-key:${value}'`, `X-Api-Key=${value}`, `set("X-Api-Key", "${value}")`, `--header "X-Api-Key" "${value}"`, `X-Api-Key\t${value}`, `X-Api-Key => "${value}"`]) {
    const out = scrubEvidence({ response: given }).response;
    assert.ok(out.includes(MASK) && !out.includes(value), out);
  }
  assert.deepEqual(scrubEvidence({ headers: { 'X-Api-Key': value } }), { headers: { 'X-Api-Key': MASK } });
});

test('개인 API 키의 앞 8자와 그 둘레는 남는다', () => {
  const plain = [
    { data: [{ id: '01FAKE', keyPrefix: 'mwk_FAKE', lastUsedDt: null }] },
    { log: 'keyPrefix mwk_FAKE\nstatus: 200' },
    { log: '{"keyPrefix":"mwk_FAKE"}\nnext line', serviceKey: 'fake-name' },
  ];
  for (const given of plain) assert.deepEqual(scrubEvidence(given), given);
});

test('개인 API 키: 더한 예 1', () => {
  const head = 'mwk_FAKE';
  const marks = ['\n', '\r\n  ', '\\n', '%0A', '\\\n', ''];
  for (const given of [...marks.map((mark) => `${head}${mark}${apiKeyValue}`), `${head}\nX${apiKeyValue}`, `${apiKeyValue.slice(0, 30)}\n${apiKeyValue}`, `${head}\nmw\n${apiKeyValue.slice(2)}`]) {
    for (const out of [scrubEvidence({ response: given }).response, scrubTokens(given)]) assert.ok(!out.includes(apiBody.slice(4, 12)), out);
  }
});

test('개인 API 키: 더한 예 2', () => {
  const tailText = 'Qz7tail';
  const jwtLike = [`eyJ${'a'.repeat(12)}`, `bbbb${apiKeyValue.slice(0, 20)}`, 'c'.repeat(12)].join('.');
  for (const [given, gone] of [
    [`token=${apiKeyValue}.${tailText}`, tailText],
    [`token=${apiKeyValue},${tailText}`, tailText],
    [`Bearer ${'d'.repeat(8)}.${apiKeyValue}.${tailText}`, tailText],
    [`Bearer ddd${apiKeyValue.slice(0, 7)}`, 'ddd'],
    [jwtLike, 'eyJaaaa'],
    [jwtLike, 'cccc'],
  ]) {
    const out = scrubTokens(given);
    assert.ok(!out.includes(gone), out);
  }
});

test('개인 API 키: 더한 예 3', () => {
  assert.equal(scrubEvidence(`${apiKeyValue}\nnext line`), `${MASK}\nnext line`);
  assert.equal(scrubTokens(`${apiKeyValue}\nnext line`), '<token>\nnext line');
  assert.equal(scrubEvidence(`mwk_FAKE\n${apiKeyValue}`), `mwk_FAKE\n${MASK}`);
  const out = scrubTokens(apiKeyValue.replace('_', '%2525255F'));
  assert.equal(out, '<token>');
});
