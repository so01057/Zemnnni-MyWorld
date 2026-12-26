/**
 * @작성자 : zemnnni
 * @파일명 : backLayers
 * @작성일 : 2026-12-26
 * @설명 : 떠 있는 창을 브라우저의 뒤로 가기로 닫는 규칙. 화면은 useBackClose로 쓰고, 여기는 React 없이 판단만 두어 node:test로 확인한다.
 *        창이 몇 겹이든, 그 안에서 무엇을 넘기든 기록은 한 칸만 쌓는다. 뒤로 가면 맨 위 창에 알리고, 창이 남으면 그 한 칸을 다시 쌓는다.
 *        창을 다른 길(✕, Escape)로 모두 닫으면 쌓은 칸을 되돌려, 다음 뒤로 가기가 앞 페이지로 간다.
 */
const MARK = 'planBackLayer';

export function createBackLayers(win) {
  const { history } = win;
  const layers = [];
  /* 쌓아 둔 칸 위에 있는지. 창을 띄운 채 새로고침하면 칸만 남으므로 처음 값도 기록에서 읽는다 */
  let onEntry = Boolean(history.state?.[MARK]);
  /* 우리가 부른 history.back()의 popstate를 기다리는 중. 그사이에 칸을 쌓으면 방금 쌓은 칸이 되돌려진다 */
  let leaving = false;

  const push = () => {
    history.pushState({ ...history.state, [MARK]: true }, '');
    onEntry = true;
  };
  const settle = () => {
    if (leaving) return;
    if (layers.length > 0 && !onEntry) push();
    else if (layers.length === 0 && onEntry) { leaving = true; history.back(); }
  };
  /* 곧바로 하지 않는다. 창 하나를 닫으며 다른 창을 열거나 StrictMode가 effect를 두 번 부를 때 기록이 오가지 않게 한다 */
  const settleSoon = () => win.setTimeout(settle, 0);

  win.addEventListener('popstate', () => {
    onEntry = Boolean(history.state?.[MARK]);
    if (leaving) leaving = false;
    else if (!onEntry && layers.length > 0 && layers[layers.length - 1]() !== false) layers.pop();
    /* 앞으로 가기로 빈 칸에 온 것이면 되돌아가고, 창이 남았으면 칸을 다시 쌓는다 */
    settle();
  });
  settleSoon();

  return {
    /* onBack: 뒤로 가기가 이 창에 왔을 때. 창을 닫지 않고 둘 것이면 false를 돌려준다. 돌려받은 함수는 창이 사라질 때 부른다 */
    open(onBack) {
      const layer = () => onBack();
      layers.push(layer);
      settleSoon();
      return () => {
        const at = layers.indexOf(layer);
        if (at >= 0) layers.splice(at, 1);
        settleSoon();
      };
    },
    /* 다른 페이지로 떠나기 직전에 부른다. 칸을 되돌리는 history.back()이 그 이동을 취소하지 않게 한다 */
    abandon() { onEntry = false; },
  };
}
