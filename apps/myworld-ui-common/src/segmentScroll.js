/* 가로로 밀리는 칸 묶음에서 고른 칸이 다 보이게 하는 scrollLeft. box와 item은 화면 좌표(getBoundingClientRect)다.
   칸이 묶음보다 넓으면 앞쪽 끝을 보인다. INSET은 묶음의 테두리(1px)와 안쪽 여백(3px)이다 */
const INSET = 4;

export function scrollLeftToShow(scrollLeft, box, item) {
  const before = item.left - (box.left + INSET);
  if (before < 0) return scrollLeft + before;
  const after = item.right - (box.right - INSET);
  if (after > 0) return scrollLeft + Math.min(after, before);
  return scrollLeft;
}
