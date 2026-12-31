/*
 * 아래 고정 바와 위 머리가 키보드 포커스를 가리지 않게 한다(WCAG 2.4.11).
 * 문서의 scroll-padding을 둘의 지금 높이에 맞추고(안내 글이 뜨거나 글자를 키워 높아지면 따라간다),
 * Tab으로 옮긴 칸은 통째로 보이게 한 번 더 내린다(브라우저는 여러 줄 입력칸에서 커서만 보이게 옮긴다).
 * 반쯤 가린 글 칸을 눌렀을 때와, 쓰는 중에 안내가 떠 높아진 바가 그 칸을 덮을 때도 내린다(브라우저는 이때 옮기지 않는다).
 * 좁은 화면의 한 줄 메뉴(.review-strip-slot, T-40dr)도 머리 바로 아래에 붙으므로 머리와 함께 센다.
 * bar가 없거나(null) 화면에 붙어 있지 않으면(큰 글자의 좁은 화면, index.css) 머리만 본다. 돌려주는 함수는 모두 되돌린다.
 */
/* 포커스 테두리(2px, 바깥 2px)가 바에 닿지 않을 틈 */
const GAP = 8;
const isTextField = (el) => Boolean(el?.matches?.('input, textarea'));

export function keepFocusClear(bar, { doc = document, Observer = window.ResizeObserver, styleOf = (el) => window.getComputedStyle(el) } = {}) {
  const root = doc.documentElement;
  const header = doc.querySelector('.app-header');
  const tops = [header, doc.querySelector('.review-strip-slot')].filter(Boolean);
  const room = (...els) => (els.length ? `${Math.ceil(els.reduce((sum, el) => sum + el.getBoundingClientRect().height, 0)) + GAP}px` : '');
  const sticks = () => Boolean(bar) && parseFloat(styleOf(bar).bottom) >= 0;
  const apply = () => {
    root.style.scrollPaddingTop = room(...tops);
    root.style.scrollPaddingBottom = sticks() ? room(bar) : '';
  };
  const show = (el) => el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  let barHeight = bar ? bar.getBoundingClientRect().height : 0;
  /* 방금 높아진 만큼에 덮인 칸만 내린다. 이미 화면 밖으로 넘겨 둔 칸은 건드리지 않는다 */
  const resized = () => {
    apply();
    if (!bar) return;
    const { top, height } = bar.getBoundingClientRect();
    const grown = height - barHeight;
    barHeight = height;
    const el = doc.activeElement;
    if (grown <= 0 || !sticks() || !isTextField(el)) return;
    const { bottom } = el.getBoundingClientRect();
    if (bottom > top && bottom <= top + grown) show(el);
  };
  const observer = new Observer(resized);
  for (const el of [bar, ...tops]) if (el) observer.observe(el, { box: 'border-box' });
  apply();
  const reveal = (e) => {
    const el = doc.activeElement;
    if (e.key !== 'Tab' || !el || el === doc.body || bar?.contains(el) || tops.some((top) => top.contains(el))) return;
    show(el);
  };
  const pressed = (e) => { if (e.target === doc.activeElement && isTextField(e.target)) show(e.target); };
  doc.addEventListener('keyup', reveal);
  doc.addEventListener('click', pressed);
  return () => {
    doc.removeEventListener('keyup', reveal);
    doc.removeEventListener('click', pressed);
    observer.disconnect();
    root.style.scrollPaddingTop = '';
    root.style.scrollPaddingBottom = '';
  };
}
