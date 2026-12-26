/**
 * @작성자 : zemnnni
 * @파일명 : readLatest
 * @작성일 : 2026-12-27
 * @설명 : 겹친 읽기 가운데 나중 것이 남게 한다. 읽는 사이 목록이 바뀌었으면(version()이 다르다) 읽은 것이 더 옛것일 수 있어 다시 읽는다.
 *        결과는 { value }이고, 읽을 때마다 바뀌었으면 null이다(부르는 쪽은 지금 목록을 그대로 둔다).
 */
const TRIES = 3;

export async function readLatest(read, version) {
  for (let i = 0; i < TRIES; i++) {
    const at = version();
    const value = await read();
    if (at === version()) return { value };
  }
  return null;
}
