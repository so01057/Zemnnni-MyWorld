/**
 * Auth 일반 로그인 E2E 테스트
 */
const { test, expect } = require('@playwright/test');

const AUTH_UI  = 'https://auth.zemnnni.com';
const AUTH_API = 'https://api.zemnnni.com';

/* 실제 계정은 코드에 두지 않는다. 로그인 성공 테스트는 이 값이 있을 때만 돈다. */
const LOGIN_ID       = process.env.E2E_LOGIN_ID;
const LOGIN_PASSWORD = process.env.E2E_LOGIN_PASSWORD;

/* silent auth 항상 401 반환 (쿠키 없는 상태) */
async function mockSilentAuth(page) {
    await page.route(`${AUTH_API}/api/v1/auth/silent`, route =>
        route.fulfill({ status: 401, contentType: 'application/json', body: '{"success":false}' })
    );
}

/* 화면이 읽는 켜진 소셜 제공자 목록(GET /oauth2/providers)을 같이 받아 둔다.
   화면과 같은 규칙으로 읽는다: 응답이 실패거나 꼴이 다르면 켜진 것이 없는 것으로 본다 */
async function gotoAndReadProviders(page, url) {
    const responded = page.waitForResponse(res => new URL(res.url()).pathname === '/oauth2/providers', { timeout: 15000 });
    await page.goto(url);
    const res = await responded;
    const json = res.ok() ? await res.json().catch(() => null) : null;
    const providers = Array.isArray(json?.data) ? json.data : [];
    /* 읽는 동안 잡아 둔 자리가 걷힌 뒤에야 버튼이 있는지 없는지가 정해진다 */
    await expect(page.locator('.auth-social-area--pending')).toHaveCount(0);
    return providers;
}

async function loadLoginPage(page) {
    await mockSilentAuth(page);
    const providers = await gotoAndReadProviders(page, AUTH_UI);
    await page.waitForSelector('input[placeholder="아이디"]', { timeout: 15000 });
    return providers;
}

/* 켜진 제공자면 버튼을 눌러 인증 주소로 가는지, 꺼져 있으면 버튼이 보이지 않는지 확인한다 */
async function checkSocialButton(page, providers, name, label, urlPattern) {
    const button = page.locator(`button:has-text("${label}")`);
    if (!providers.includes(name)) {
        await expect(button).toHaveCount(0);
        return;
    }
    await Promise.all([
        page.waitForURL(urlPattern, { timeout: 15000, waitUntil: 'commit' }),
        button.click()
    ]);
    expect(page.url()).toMatch(urlPattern);
}

/* ─── 1. 올바른 계정 로그인 → 리다이렉트 ─── */
/* 주소에 토큰이 붙지 않는다. 앱은 돌아온 뒤 refresh 쿠키로 silent 로그인을 해 스스로 토큰을 받는다.
   여기서 silent를 401로 막는 것은 로그인 화면(auth-ui)에서만이고, 로그인 요청을 보내기 전에 푼다 */
test('올바른 계정으로 로그인 시 주소에 토큰 없이 앱으로 돌아와 로그인된 화면이 보인다', async ({ page }) => {
    test.skip(!LOGIN_ID || !LOGIN_PASSWORD, 'E2E_LOGIN_ID, E2E_LOGIN_PASSWORD 환경 변수가 없어 건너뜀');
    const visited = [];
    page.on('framenavigated', frame => { if (frame === page.mainFrame()) visited.push(frame.url()); });
    await loadLoginPage(page);

    await page.fill('input[placeholder="아이디"]', LOGIN_ID);
    await page.fill('input[placeholder="비밀번호"]', LOGIN_PASSWORD);
    await page.unroute(`${AUTH_API}/api/v1/auth/silent`);
    await page.click('button:has-text("로그인")');

    await page.waitForURL(url => url.origin !== AUTH_UI, { timeout: 15000 });
    /* redirect_uri가 없으면 관리자 화면으로 간다. ADMIN이면 머리글이, 아니면 "접근 권한이 없습니다"가 보인다. 둘 다 로그인된 뒤에만 나온다 */
    await expect(page.locator('.app-header').or(page.getByText('접근 권한이 없습니다'))).toBeVisible({ timeout: 15000 });
    expect(new URL(page.url()).origin).not.toBe(AUTH_UI);
    expect(visited.filter(url => /accessToken/i.test(url))).toEqual([]);
});

/* ─── 2. 잘못된 비밀번호 → 에러 ─── */
test('잘못된 비밀번호 → 에러 메시지 표시', async ({ page }) => {
    await loadLoginPage(page);

    await page.fill('input[placeholder="아이디"]', LOGIN_ID || 'e2e-no-such-user');
    await page.fill('input[placeholder="비밀번호"]', 'wrongpassword!');
    await page.click('button:has-text("로그인")');

    await expect(page.getByText(/아이디 또는 비밀번호/)).toBeVisible({ timeout: 8000 });
});

/* ─── 3. 미입력 제출 → 에러 ─── */
test('아이디·비밀번호 미입력 → 에러 메시지 표시', async ({ page }) => {
    await loadLoginPage(page);

    await page.click('button:has-text("로그인")');
    await expect(page.getByText('아이디와 비밀번호를 입력해 주세요')).toBeVisible({ timeout: 5000 });
});

/* ─── 4. Google 버튼: 켜져 있으면 OAuth URL로 이동, 꺼져 있으면 보이지 않음 ─── */
test('Google 버튼 → 켜져 있으면 OAuth 인증 페이지로 이동, 꺼져 있으면 보이지 않는다', async ({ page }) => {
    const providers = await loadLoginPage(page);
    await checkSocialButton(page, providers, 'google', 'Google로 계속', /oauth2\/authorization\/google|accounts\.google\.com/i);
});

/* ─── 5. 카카오 버튼: 켜져 있으면 OAuth URL로 이동, 꺼져 있으면 보이지 않음 ─── */
test('카카오 버튼 → 켜져 있으면 OAuth 인증 페이지로 이동, 꺼져 있으면 보이지 않는다', async ({ page }) => {
    const providers = await loadLoginPage(page);
    await checkSocialButton(page, providers, 'kakao', '카카오로 계속', /oauth2\/authorization\/kakao|kauth\.kakao\.com/i);
});

/* ─── 6. 켜진 제공자가 없으면 "또는" 구분선도 없음 ─── */
test('켜진 소셜 제공자가 없으면 구분선도 보이지 않는다', async ({ page }) => {
    const providers = await loadLoginPage(page);
    await expect(page.locator('.auth-divider')).toHaveCount(providers.length > 0 ? 1 : 0);
});
