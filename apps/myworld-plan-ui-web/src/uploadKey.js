/**
 * @작성자 : zemnnni
 * @파일명 : uploadKey
 * @작성일 : 2026-12-27
 * @설명 : 올리기 하나를 가리키는 값(uploadKey). 서버는 같은 값으로 다시 온 올리기를 새로 저장하지 않는다.
 *        같은 것을 다시 보낼 때만 같은 값을 쓴다. 보내는 것(사진, 날짜, 캘린더, 이름, 만료일)이 달라지면 새로 만든다.
 *        crypto.randomUUID는 https와 localhost에만 있어, 없으면 같은 크기의 무작위 값을 16진수로 적는다.
 */
export function newUploadKey(crypto = globalThis.crypto) {
  if (crypto.randomUUID) return crypto.randomUUID();
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');
}
