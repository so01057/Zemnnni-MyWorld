/**
 * @작성자 : zemnnni
 * @파일명 : useEscape
 * @작성일 : 2026-12-28
 * @설명 : 떠 있는 동안 Escape를 받는다. 위에 다른 창이 있으면(enabled가 false) 받지 않는다. 창과 그 뒤 화면이 저마다
 *        document에서 Escape를 들으면 한 번에 둘 다 닫히므로, 뒤 화면은 enabled로 물러난다.
 *        머리말의 메뉴와 도움말은 공용 컴포넌트가 열고 닫아 앱이 상태를 모른다. 열려 있으면 그 Escape는 그것들의 것이다.
 *        한글 조합을 취소하는 Escape도 받지 않는다.
 */
import { useEffect } from 'react';

/* ui-common Header의 두 메뉴와 OnboardingGuide의 도움말(useEscape.test.js가 이름을 지킨다) */
export const OPEN_MENUS = '.header-more-dropdown:not(.closing), .svc-menu-dropdown, .myworld-onboarding-overlay';

export function useEscape(onEscape, enabled = true) {
  useEffect(() => {
    if (!enabled) return undefined;
    /* 메뉴가 먼저 듣고 닫으면 여기 올 때는 이미 화면에 없다. 아무도 닫기 전인 capture 단계에서 본다 */
    let menuOpen = false;
    const look = (e) => { if (e.key === 'Escape') menuOpen = document.querySelector(OPEN_MENUS) !== null; };
    const handler = (e) => { if (e.key === 'Escape' && !e.isComposing && !menuOpen) onEscape(); };
    document.addEventListener('keydown', look, true);
    document.addEventListener('keydown', handler);
    return () => {
      document.removeEventListener('keydown', look, true);
      document.removeEventListener('keydown', handler);
    };
  }, [onEscape, enabled]);
}
