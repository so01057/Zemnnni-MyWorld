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

async function loadLoginPage(page) {
    await mockSilentAuth(page);
    await page.goto(AUTH_UI);
    await page.waitForSelector('input[placeholder="아이디"]', { timeout: 15000 });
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

/* ─── 4. Google 버튼 클릭 → OAuth URL로 이동 ─── */
test('Google 버튼 클릭 → OAuth 인증 페이지로 이동', async ({ page }) => {
    await loadLoginPage(page);

    await Promise.race([
        page.waitForNavigation({ waitUntil: 'commit' }),
        page.click('button:has-text("Google로 계속")')
    ]).catch(() => {});

    const url = page.url();
    expect(url).toMatch(/oauth2\/authorization\/google|accounts\.google\.com/i);
});

/* ─── 5. 카카오 버튼 클릭 → OAuth URL로 이동 ─── */
test('카카오 버튼 클릭 → OAuth 인증 페이지로 이동', async ({ page }) => {
    await loadLoginPage(page);

    await page.waitForNavigation({ timeout: 5000, waitUntil: 'commit' }).catch(() => {});
    await page.click('button:has-text("카카오로 계속")');

    const url = page.url();
    expect(url).toMatch(/oauth2\/authorization\/kakao|kauth\.kakao\.com/i);
});
