/**
 * @작성자 : zemnnni
 * @파일명 : pendingActions
 * @작성일 : 2026-12-26
 * @설명 : 서버를 기다리는 동작(로그아웃 등)을 키마다 한 번만 돌린다. 화면 상태는 다음 렌더에 바뀌므로 연달아 누른 것은 여기서 막는다.
 *        onChange(keys)는 기다리는 키 목록이 바뀔 때마다 불린다.
 */
export function createPendingActions(onChange) {
  const running = new Set();
  const publish = () => onChange([...running]);

  return {
    isRunning: (key) => running.has(key),

    /* action이 Promise를 돌려주면 끝날 때까지 key를 기다리는 것으로 둔다. 끝나면 true, false로 끝났거나 실패했으면 false를 주는 Promise를 돌려준다.
       이미 돌고 있거나 기다릴 것이 없으면 null이다 */
    run(key, action) {
      if (running.has(key)) return null;
      const result = action?.();
      if (typeof result?.then !== 'function') return null;
      running.add(key);
      publish();
      const settle = (ok) => {
        running.delete(key);
        publish();
        return ok;
      };
      return result.then((value) => settle(value !== false), () => settle(false));
    },
  };
}
