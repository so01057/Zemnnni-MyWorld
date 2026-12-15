/**
 * @작성자 : zemnnni
 * @파일명 : kakaoSdk
 * @작성일 : 2026-12-15
 * @설명 : 카카오 JS SDK를 필요할 때 한 번만 불러오는 로더. developers.kakao.com이 느리거나 막혀도 첫 화면이 기다리지 않게 한다
 */
export const KAKAO_SDK_URL = 'https://developers.kakao.com/sdk/js/kakao.min.js';
const LOAD_TIMEOUT_MS = 8000;

/* src 스크립트를 한 번만 붙이고, 다 불러오면 window[globalName]을, 실패·시간 초과면 null을 돌려주는 함수를 만든다.
   실패한 뒤 다시 부르면 새로 시도한다(잠깐 끊긴 네트워크 때문에 공유가 계속 막히지 않도록) */
export function createScriptLoader({ src, globalName, doc = globalThis.document, win = globalThis, timeoutMs = LOAD_TIMEOUT_MS }) {
  let pending = null;
  return function load() {
    if (win[globalName]) return Promise.resolve(win[globalName]);
    if (pending) return pending;
    pending = new Promise((resolve) => {
      const script = doc.createElement('script');
      let settled = false;
      const finish = (ok) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        if (!ok || !win[globalName]) {
          script.remove?.();
          pending = null;
          resolve(null);
          return;
        }
        resolve(win[globalName]);
      };
      const timer = setTimeout(() => finish(false), timeoutMs);
      script.src = src;
      script.async = true;
      script.onload = () => finish(true);
      script.onerror = () => finish(false);
      doc.head.appendChild(script);
    });
    return pending;
  };
}

export const loadKakaoSdk = createScriptLoader({ src: KAKAO_SDK_URL, globalName: 'Kakao' });

/* 앞선 호출이 끝나기 전에 다시 부르면 새로 시작하지 않고 그 결과를 같이 받는다.
   SDK를 불러오는 동안 공유 버튼을 여러 번 눌러도 카카오톡 공유 창은 한 번만 뜬다 */
export function createSingleFlight(task) {
  let running = null;
  return function run(...args) {
    if (running) return running;
    running = Promise.resolve()
      .then(() => task(...args))
      .finally(() => { running = null; });
    return running;
  };
}

/* 키가 없거나 SDK를 못 불러오면 false - 부르는 쪽이 다른 공유 방법으로 넘어간다 */
export async function shareInviteViaKakao(calendarName, inviteCode, { jsKey, loadSdk = loadKakaoSdk, origin = globalThis.location?.origin }) {
  if (!jsKey) return false;
  const Kakao = await loadSdk();
  if (!Kakao) return false;
  const joinUrl = `${origin}/?joinCode=${encodeURIComponent(inviteCode)}`;
  /* feed 템플릿은 imageUrl이 PNG/JPG여야 하는데 아직 그런 아이콘 파일이 없어서(svg뿐)
     검증 실패 시 카드 전체가 텍스트로 깨진다 - 이미지가 필요 없는 text 템플릿으로 발송 */
  try {
    if (!Kakao.isInitialized()) Kakao.init(jsKey);
    Kakao.Share.sendDefault({
      objectType: 'text',
      text: `"${calendarName}" 캘린더 초대\n초대 코드: ${inviteCode}\n아래 버튼을 눌러 바로 참여하세요.`,
      link: { mobileWebUrl: joinUrl, webUrl: joinUrl },
      buttons: [
        { title: '캘린더 참여하기', link: { mobileWebUrl: joinUrl, webUrl: joinUrl } },
      ],
    });
    return true;
  } catch (e) {
    console.warn('[kakaoSdk] 카카오톡 공유 실패', e);
    return false;
  }
}
