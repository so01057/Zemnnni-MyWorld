/*
 * 아래 고정 바와 위 머리가 키보드 포커스를 가리지 않게 한다(WCAG 2.4.11).
 * 문서의 scroll-padding을 둘의 지금 높이에 맞추고(안내 글이 뜨거나 글자를 키워 높아지면 따라간다),
 * Tab으로 옮긴 칸은 통째로 보이게 한 번 더 내린다(브라우저는 여러 줄 입력칸에서 커서만 보이게 옮긴다).
 * bar가 없으면(null) 머리만 본다. 돌려주는 함수는 모두 되돌린다.
 */
/* 포커스 테두리(2px, 바깥 2px)가 바에 닿지 않을 틈 */
const GAP = 8;

export function keepFocusClear(bar, { doc = document, Observer = window.ResizeObserver } = {}) {
  const root = doc.documentElement;
  const header = doc.querySelector('.app-header');
  const room = (el) => (el ? `${Math.ceil(el.getBoundingClientRect().height) + GAP}px` : '');
  const apply = () => {
    root.style.scrollPaddingTop = room(header);
    root.style.scrollPaddingBottom = room(bar);
  };
  const observer = new Observer(apply);
  for (const el of [bar, header]) if (el) observer.observe(el, { box: 'border-box' });
  apply();
  const reveal = (e) => {
    const el = doc.activeElement;
    if (e.key !== 'Tab' || !el || el === doc.body || bar?.contains(el) || header?.contains(el)) return;
    el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  };
  doc.addEventListener('keyup', reveal);
  return () => {
    doc.removeEventListener('keyup', reveal);
    observer.disconnect();
    root.style.scrollPaddingTop = '';
    root.style.scrollPaddingBottom = '';
  };
}
