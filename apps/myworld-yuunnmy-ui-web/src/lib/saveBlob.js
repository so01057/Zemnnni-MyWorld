/**
 * @파일명 : saveBlob
 * @설명 : 받은 Blob을 파일로 저장한다(오토 포스팅 내려받기, 초안 "사진 모두 받기"). a download를 누르고 blob URL은 잠시 뒤 푼다.
 */
export function saveBlob(blob, fileName) {
  const href = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = href;
  a.download = fileName;
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(href), 60_000);
}
