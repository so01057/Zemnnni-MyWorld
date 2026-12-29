/**
 * @작성자 : zemnnni
 * @파일명 : latestRead
 * @작성일 : 2026-12-29
 * @설명 : 같은 것을 겹쳐 읽을 때, 이미 보인 답보다 먼저 보낸 읽기의 답은 버린다. 늦게 온 옛 답이 새 답을 덮지 않는다.
 *        나중 읽기가 실패하면 앞 읽기의 답을 쓴다.
 */
export function createLatestRead() {
  let sent = 0;
  let shown = 0;
  return async (read, show) => {
    sent += 1;
    const mine = sent;
    const answer = await read();
    if (mine < shown) return;
    shown = mine;
    show(answer);
  };
}
