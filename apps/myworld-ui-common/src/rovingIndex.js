const KEYS = {
  horizontal: { ArrowRight: 1, ArrowLeft: -1 },
  vertical: { ArrowDown: 1, ArrowUp: -1 },
  both: { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 },
};

/**
 * @파일명 : rovingIndex
 * @설명 : 묶음 안에서 키 하나로 옮겨 갈 칸 번호를 정한다. 끝에서 넘기면 반대쪽 끝으로 돈다.
 *         옮길 키가 아니면 null을 돌려준다.
 *
 * @param key         KeyboardEvent.key
 * @param index       지금 칸 번호(없으면 -1)
 * @param length      칸 수
 * @param orientation 'horizontal'(좌우) | 'vertical'(위아래) | 'both'
 */
export function rovingIndex(key, index, length, orientation = 'both') {
  if (length <= 0) return null;
  if (key === 'Home') return 0;
  if (key === 'End') return length - 1;
  const step = (KEYS[orientation] ?? KEYS.both)[key];
  if (step === undefined) return null;
  if (index < 0) return step > 0 ? 0 : length - 1;
  return (index + step + length) % length;
}

/**
 * @설명 : 포커스가 묶음 밖으로 나갔는지. 다음 포커스가 없으면(창 전환 등) 나간 것으로 보지 않는다.
 */
export function focusLeft(container, nextFocus) {
  return Boolean(container && nextFocus && !container.contains(nextFocus));
}
