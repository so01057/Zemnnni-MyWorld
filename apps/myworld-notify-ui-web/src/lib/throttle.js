/**
 * @파일명 : throttle
 * @설명 : 연달아 불러도 일정 시간에 한 번만 실행한다. 첫 부름은 바로 실행하고, 그 뒤 시간 안에 온 부름은 몇 번이든
 *        시간이 찼을 때 한 번으로 묶는다(마지막 부름을 잃지 않는다). 한 일이 없는 실행(fn이 false)은 세지 않는다.
 *        타이머와 시계를 바꿔 끼워 시험한다(throttle.test.js).
 */
export function createThrottle(fn, ms, { setTimer = setTimeout, clearTimer = clearTimeout, now = Date.now } = {}) {
  let lastAt = null;
  let timer = null;

  /* fn이 false를 돌려주면 한 일이 없는 것이라 시간을 세지 않는다(다음 부름이 바로 실행된다) */
  const run = () => {
    timer = null;
    if (fn() !== false) lastAt = now();
  };
  /* 부른다. 이미 기다리는 실행이 있으면 그 실행에 묶인다 */
  const call = () => {
    if (timer !== null) return;
    const waitMs = lastAt === null ? 0 : lastAt + ms - now();
    if (waitMs <= 0) run();
    else timer = setTimer(run, waitMs);
  };
  /* 기다리는 실행을 버린다(화면을 닫을 때) */
  const cancel = () => {
    if (timer !== null) clearTimer(timer);
    timer = null;
  };
  return { call, cancel };
}
