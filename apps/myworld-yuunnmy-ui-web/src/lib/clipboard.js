/**
 * @파일명 : clipboard
 * @설명 : 글을 text/html과 text/plain 두 가지로 클립보드에 쓴다(초안 "글 복사", T-40an).
 *        먼저 navigator.clipboard.write + ClipboardItem, 안 되면(권한·오래된 브라우저) 화면 밖 contenteditable에 넣어 고른 뒤
 *        document.execCommand('copy')로 복사하고, 그 copy 이벤트에서 두 형식을 직접 넣는다. html은 부르는 쪽이 이미 이스케이프·거른 것이다.
 *        화면 밖 칸에는 html이 아니라 plain을 글자로 넣는다: html에 든 협찬 코드(T-40bb)의 원격 이미지를 브라우저가 부르지 않게.
 *        성공하면 'clipboard' 또는 'fallback', 둘 다 안 되면 false. nav·doc·Item은 테스트에서 바꾼다.
 */

export async function copyRich({ html, plain }, { nav = globalThis.navigator, doc = globalThis.document, Item = globalThis.ClipboardItem } = {}) {
  if (nav?.clipboard?.write && typeof Item === 'function') {
    try {
      await nav.clipboard.write([new Item({
        'text/html': new Blob([html], { type: 'text/html' }),
        'text/plain': new Blob([plain], { type: 'text/plain' }),
      })]);
      return 'clipboard';
    } catch {
      /* 권한이 없거나 html을 받지 않는 브라우저: 아래 선택 복사로 */
    }
  }
  return fallbackCopy({ html, plain }, doc) ? 'fallback' : false;
}

function fallbackCopy({ html, plain }, doc) {
  if (!doc?.body || typeof doc.execCommand !== 'function') return false;
  const box = doc.createElement('div');
  box.contentEditable = 'true';
  box.setAttribute('aria-hidden', 'true');
  box.style.cssText = 'position:fixed;left:-9999px;top:0;width:1px;height:1px;overflow:hidden;opacity:0';
  box.textContent = plain;
  doc.body.appendChild(box);
  const onCopy = (e) => {
    if (!e.clipboardData) return;
    e.clipboardData.setData('text/html', html);
    e.clipboardData.setData('text/plain', plain);
    e.preventDefault();
  };
  doc.addEventListener('copy', onCopy);
  const selection = doc.getSelection?.();
  const before = selection && selection.rangeCount ? selection.getRangeAt(0) : null;
  try {
    if (selection && doc.createRange) {
      const range = doc.createRange();
      range.selectNodeContents(box);
      selection.removeAllRanges();
      selection.addRange(range);
    }
    return doc.execCommand('copy') === true;
  } catch {
    return false;
  } finally {
    doc.removeEventListener('copy', onCopy);
    selection?.removeAllRanges();
    if (before) selection.addRange(before);
    box.remove();
  }
}
