/**
 * @파일명 : title-watch
 * @설명 : 창에 뜬 문서의 실제 제목(document.title)이 바뀔 때마다 알려 준다.
 *         page-title-updated 의 제목은 쓰지 않는다. 그 제목은 문서가 아니라 히스토리 항목의 것이라 history.back() 뒤에
 *         옛 제목이 오고, 그 뒤 문서 제목이 옛 제목과 같아지면 이벤트가 아예 오지 않는다.
 */
/* 화면의 스크립트와 섞이지 않는 자리에서 읽는다. 0(화면)과 999(contextIsolation)가 아닌 번호면 된다 */
const WORLD_ID = 1057;

/* 문서 안에서 도는 코드: 제목이 known 과 다르면 바로, 같으면 바뀔 때 그 제목을 돌려준다 */
export const nextTitleCode = (known) => `new Promise((resolve) => {
  const known = ${JSON.stringify(known)};
  if (document.title !== known) return resolve(document.title);
  const observer = new MutationObserver(() => {
    if (document.title === known) return;
    observer.disconnect();
    resolve(document.title);
  });
  observer.observe(document.head ?? document.documentElement, { childList: true, subtree: true, characterData: true });
})`;

/* 문서가 바뀌면(did-navigate, dom-ready) 새로 지켜본다. 앞 문서에서 늦게 온 제목은 버린다 */
export function watchTitle(contents, onTitle) {
  let current = 0;
  const start = async () => {
    current += 1;
    const mine = current;
    let known = null;
    while (mine === current) {
      let title;
      try {
        title = await contents.executeJavaScriptInIsolatedWorld(WORLD_ID, [{ code: nextTitleCode(known) }]);
      } catch {
        /* 문서가 사라졌다. 다음 문서의 이벤트가 다시 시작한다 */
        return;
      }
      if (mine !== current || typeof title !== 'string') return;
      known = title;
      onTitle(title);
    }
  };
  contents.on('did-navigate', start);
  contents.on('dom-ready', start);
}
