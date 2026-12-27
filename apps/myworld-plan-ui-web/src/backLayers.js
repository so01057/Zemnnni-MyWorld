/**
 * @작성자 : zemnnni
 * @파일명 : backLayers
 * @작성일 : 2026-12-26
 * @설명 : 떠 있는 창을 브라우저의 뒤로 가기로 닫는 규칙. 화면은 useBackClose로 쓰고, 여기는 React 없이 판단만 두어 node:test로 확인한다.
 *        창이 몇 겹이든, 그 안에서 무엇을 넘기든 기록은 RESERVE칸만 쌓는다. 뒤로 가면 맨 위 창에 알린다.
 *        두 칸을 쌓는 까닭: Chrome은 화면을 누르지 않은 채 뒤로 가기가 이어지면 그사이에 쌓은 칸을 건너뛴다. 한 칸이면 창을 남긴 뒤의
 *        두 번째 뒤로 가기가 페이지를 떠난다. 그래서 미리 쌓아 두고, 줄어든 칸은 사람이 화면을 누르거나 키를 누른 때에 채운다.
 *        창을 모두 닫으면 쌓은 칸을 되돌려, 다음 뒤로 가기가 앞 페이지로 간다.
 */
const MARK = 'planBackLayer';
export const RESERVE = 2;

export function createBackLayers(win) {
  const { history } = win;
  const layers = [];
  const depthNow = () => Number(history.state?.[MARK] ?? 0);
  /* 쌓아 둔 칸 가운데 몇 번째에 있는지. 창을 띄운 채 새로고침하면 칸만 남으므로 처음 값도 기록에서 읽는다 */
  let depth = depthNow();
  /* 우리가 부른 history.go()의 popstate를 기다리는 중. 그사이에 칸을 쌓으면 방금 쌓은 칸이 되돌려진다 */
  let leaving = false;

  const fill = () => {
    while (depth < RESERVE) {
      depth += 1;
      history.pushState({ ...history.state, [MARK]: depth }, '');
    }
  };
  const settle = () => {
    if (leaving) return;
    if (layers.length > 0 && depth === 0) fill();
    else if (layers.length === 0 && depth > 0) { leaving = true; history.go(-depth); }
  };
  /* 곧바로 하지 않는다. 창 하나를 닫으며 다른 창을 열거나 StrictMode가 effect를 두 번 부를 때 기록이 오가지 않게 한다 */
  const settleSoon = () => win.setTimeout(settle, 0);

  win.addEventListener('popstate', () => {
    const before = depth;
    depth = depthNow();
    if (leaving) leaving = false;
    else if (depth < before && layers.length > 0 && layers[layers.length - 1]() !== false) layers.pop();
    /* 앞으로 가기로 빈 칸에 온 것이면 되돌아가고, 창이 남았는데 칸이 없으면 다시 쌓는다 */
    settle();
  });
  const refill = () => { if (layers.length > 0 && depth > 0 && !leaving) fill(); };
  win.addEventListener('pointerup', refill, true);
  /* Escape는 브라우저가 누른 것으로 치지 않는다 */
  win.addEventListener('keydown', (e) => { if (e.key !== 'Escape') refill(); }, true);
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
    /* 다른 페이지로 떠나기 직전에 부른다. 칸을 되돌리는 history.go()가 그 이동을 취소하지 않게 한다 */
    abandon() { depth = 0; },
  };
}
