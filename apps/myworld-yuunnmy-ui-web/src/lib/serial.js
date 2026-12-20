/**
 * @파일명 : serial
 * @설명 : 같은 키의 일을 차례로 한다. 사진 하나의 같은 칸(캡션·메뉴) PATCH를 잇달아 보낼 때, 앞 요청이 끝난 뒤에 다음을 보내
 *        서버에 닿는 순서가 뒤집히지 않게 한다(마지막으로 보낸 값이 마지막으로 남는다). 앞 일이 실패해도 다음 일은 한다.
 */
export function createSerial() {
  const tails = new Map();
  return function run(key, task) {
    const prev = tails.get(key) ?? Promise.resolve();
    const result = prev.then(task, task);
    const tail = result.catch(() => undefined);
    tails.set(key, tail);
    tail.then(() => { if (tails.get(key) === tail) tails.delete(key); });
    return result;
  };
}
