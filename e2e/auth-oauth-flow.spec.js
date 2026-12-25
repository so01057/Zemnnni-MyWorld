/**
 * Auth OAuth Pending Flow - E2E Tests
 *
 * 직접 OAuth Provider 리디렉트를 시뮬레이션할 수 없으므로,
 * 실제 pending API를 통해 각 화면 상태를 검증합니다.
 *
 * 1. 로그인 화면 — 켜진 제공자의 버튼만 보이는지 확인
 * 2. oauth-confirm 화면 — ?oauth_pending=xxx&status=existing 쿼리로 진입
 * 3. oauth-register 화면 — ?oauth_pending=xxx&status=new 쿼리로 진입
 * 4. 만료된 토큰 — 에러 메시지 표시 확인
 */

const { test, expect } = require('@playwright/test');

const AUTH_UI  = 'https://auth.zemnnni.com';
const AUTH_API = 'https://api.zemnnni.com';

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

/* ─── 헬퍼: pending 토큰 API 직접 발급 (stub) ─── */
async function seedPendingToken(page, status) {
    /* pending 토큰을 직접 API로 만들 수 없으므로
       auth-ui에 쿼리파람을 넣고 pending API가 GONE 반환하는 것으로
       에러 분기를 확인. 정상 분기는 mock으로 검증. */
    await page.route(`${AUTH_API}/api/v1/auth/oauth/pending/**`, async route => {
        await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: JSON.stringify({
                success: true,
                data: {
                    status,
                    provider: status === 'existing' ? 'KAKAO' : 'GOOGLE',
                    email: status === 'existing' ? 'u***@example.com' : '',
                    nickname: status === 'existing' ? '테스트유저' : ''
                }
            })
        });
    });
}

/* ─── 1. 로그인 화면 UI 검증 ─── */
test('로그인 화면에 켜진 제공자의 소셜 버튼만 표시된다', async ({ page }) => {
    await mockSilentAuth(page);
    const providers = await gotoAndReadProviders(page, AUTH_UI);

    await expect(page.getByRole('heading', { name: '로그인' })).toBeVisible({ timeout: 10000 });
    await expect(page.getByText('Google로 계속')).toHaveCount(providers.includes('google') ? 1 : 0);
    await expect(page.getByText('카카오로 계속')).toHaveCount(providers.includes('kakao') ? 1 : 0);
    await expect(page.locator('.auth-divider')).toHaveCount(providers.length > 0 ? 1 : 0);
    await expect(page.getByText('회원가입')).toBeVisible();
});

/* ─── 2. oauth-confirm 화면 ─── */
test('oauth_pending + status=existing 쿼리 → 기존 계정 확인 화면 표시', async ({ page }) => {
    await seedPendingToken(page, 'existing');

    await page.goto(`${AUTH_UI}?oauth_pending=testtoken123&status=existing`);
    await page.waitForLoadState('networkidle');

    await expect(page.getByText('연동된 계정이 있어요')).toBeVisible();
    await expect(page.getByText('이 계정으로 로그인')).toBeVisible();
    await expect(page.getByText('다른 방법으로 로그인')).toBeVisible();
});

/* ─── 3. oauth-register 화면 ─── */
test('oauth_pending + status=new 쿼리 → 신규 가입 화면 표시', async ({ page }) => {
    await seedPendingToken(page, 'new');

    await page.goto(`${AUTH_UI}?oauth_pending=testtoken456&status=new`);
    await page.waitForLoadState('networkidle');

    await expect(page.getByText(/으로 가입/)).toBeVisible();
    await expect(page.getByText('처음 오셨군요')).toBeVisible();
    await expect(page.getByPlaceholder('표시 이름을 입력해 주세요')).toBeVisible();
    await expect(page.getByText('가입 완료')).toBeVisible();
});

/* ─── 4. 만료/유효하지 않은 토큰 → 에러 + 로그인 화면 ─── */
test('만료된 oauth_pending 토큰 → 에러 메시지 + 로그인 화면으로 폴백', async ({ page }) => {
    await page.route(`${AUTH_API}/api/v1/auth/oauth/pending/**`, async route => {
        await route.fulfill({
            status: 410,
            contentType: 'application/json',
            body: JSON.stringify({ success: false, message: '인증 세션이 만료되었습니다.' })
        });
    });

    await page.goto(`${AUTH_UI}?oauth_pending=expiredtoken&status=existing`);
    await page.waitForLoadState('networkidle');

    await expect(page.getByText('인증 세션이 만료되었습니다')).toBeVisible();
    await expect(page.getByRole('heading', { name: '로그인' })).toBeVisible();
});

/* ─── 5. 회원가입 화면 전환 ─── */
test('회원가입 버튼 클릭 → 가입 폼으로 전환', async ({ page }) => {
    await mockSilentAuth(page);
    await page.goto(AUTH_UI);
    await page.waitForSelector('button:has-text("회원가입")', { timeout: 10000 });

    await page.click('text=회원가입');
    await expect(page.getByText('myworld 통합 계정을 만드세요.')).toBeVisible();
    await expect(page.getByPlaceholder('표시 이름')).toBeVisible();
});

/* ─── 6. 닉네임 빈칸 제출 → 에러 메시지 ─── */
test('oauth-register 화면에서 닉네임 없이 가입 시도 → 에러 표시', async ({ page }) => {
    await seedPendingToken(page, 'new');

    await page.goto(`${AUTH_UI}?oauth_pending=testtoken456&status=new`);
    await page.waitForLoadState('networkidle');
    await page.waitForSelector('text=가입 완료');

    /* 닉네임 비운 채로 제출 */
    await page.click('button:has-text("가입 완료")');
    await expect(page.getByText('닉네임을 입력해 주세요')).toBeVisible();
});
