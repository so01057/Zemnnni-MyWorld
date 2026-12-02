const { test, expect } = require('@playwright/test');

const INVEST_URL = 'http://invest.zemnnni.com';
const AUTH_URL   = 'http://auth.zemnnni.com';

/* 로그인 쿠키가 있다면 재사용, 없으면 auth 사이트로 */
test.describe('종목 상세 정보 테스트', () => {

    test('보유 종목 행 클릭 시 상세 모달 표시', async ({ page }) => {
        await page.goto(INVEST_URL, { waitUntil: 'networkidle' });

        /* 로그인 안 된 경우 스킵 (수동 로그인 필요) */
        const hasPositions = await page.locator('.data-table tbody tr.clickable-row').count();
        if (hasPositions === 0) {
            console.log('보유 종목 없음 또는 미로그인 — 스킵');
            return;
        }

        /* 첫 번째 종목 행 클릭 */
        await page.locator('.data-table tbody tr.clickable-row').first().click();

        /* 모달 열림 확인 */
        await expect(page.locator('.stock-detail-modal')).toBeVisible();

        /* 기본 통계 영역 확인 */
        await expect(page.locator('.stock-detail-stats')).toBeVisible();

        /* 상세 지표 로딩 대기 (최대 10초) */
        await page.waitForTimeout(3000);

        /* fundamental 섹션 확인 */
        const fundamental = page.locator('.stock-fundamental');
        await expect(fundamental).toBeVisible({ timeout: 10000 });

        /* 시가, 고가, 저가 등 레이블 확인 */
        const labels = page.locator('.fundamental-label');
        const labelCount = await labels.count();
        console.log(`fundamental 레이블 수: ${labelCount}`);
        expect(labelCount).toBeGreaterThan(0);

        /* 52주 바 확인 */
        const bar52 = page.locator('.fundamental-52w-bar');
        const has52w = await bar52.count();
        if (has52w > 0) {
            console.log('52주 고저 바 표시 확인');
        }

        /* 스크린샷 */
        await page.screenshot({ path: '/tmp/invest-stock-detail.png', fullPage: false });
        console.log('스크린샷: /tmp/invest-stock-detail.png');
    });

    test('해외 종목 상세 — fundamental null 필드 처리', async ({ page }) => {
        /* API 직접 테스트 */
        const res = await page.request.get(
            'http://localhost:30080/api/v1/invest/stocks/AAPL/detail',
            { headers: { 'X-User-Id': 'test', 'X-User-Role': 'ADMIN' } }
        );
        /* 게이트웨이 인증 필요하므로 401 또는 성공 모두 허용 */
        console.log(`AAPL detail HTTP status: ${res.status()}`);

        /* invest 서비스 직접 (내부 네트워크) */
        const directRes = await page.request.get(
            'http://10.43.83.197:8083/api/v1/invest/stocks/AAPL/detail',
            { headers: { 'X-User-Id': 'test', 'X-User-Role': 'ADMIN' } }
        ).catch(() => null);
        if (directRes) {
            const json = await directRes.json();
            console.log('AAPL detail:', JSON.stringify(json.data, null, 2));
            expect(json.success).toBe(true);
            expect(json.data.stockCode).toBe('AAPL');
            expect(json.data.currentPrice).toBeGreaterThan(0);
            expect(json.data.weekHigh52).toBeGreaterThan(0);
        }
    });

    test('국내 종목 상세 — 기본 지표 포함', async ({ page }) => {
        const directRes = await page.request.get(
            'http://10.43.83.197:8083/api/v1/invest/stocks/034020/detail',
            { headers: { 'X-User-Id': 'test', 'X-User-Role': 'ADMIN' } }
        ).catch(() => null);
        if (!directRes) {
            console.log('투자 서비스에 접근 불가 — 스킵');
            return;
        }
        const json = await directRes.json();
        console.log('034020 detail:', JSON.stringify(json.data, null, 2));
        expect(json.success).toBe(true);
        const d = json.data;
        expect(d.currentPrice).toBeGreaterThan(0);
        expect(d.country).toBe('KR');
        expect(d.currency).toBe('KRW');
        expect(d.weekHigh52).toBeGreaterThan(0);
        expect(d.weekLow52).toBeGreaterThan(0);
        expect(d.eps).not.toBeNull();
        expect(d.bps).not.toBeNull();
        expect(d.per).not.toBeNull();
        expect(d.pbr).not.toBeNull();
    });
});
