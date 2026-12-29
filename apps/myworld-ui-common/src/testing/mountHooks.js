/**
 * @작성자 : zemnnni
 * @파일명 : mountHooks
 * @작성일 : 2026-12-27
 * @설명 : 시험에서만 쓴다(앱이 가져오지 않는다). React의 훅 자리에 작은 실행기를 넣어, DOM 없이 컴포넌트나 훅 하나의
 *        상태와 effect를 돌린다. 자식 컴포넌트는 그리지 않는다. 돌려받은 요소 나무는 elementsIn과 textOf로 읽는다.
 */

const settled = async () => {
  for (let i = 0; i < 5; i += 1) await new Promise((resolve) => { setImmediate(resolve); });
};

/*
 * React는 시험할 코드가 쓰는 바로 그 react 묶음이다. component는 훅을 부르는 함수다.
 * settle()은 상태가 더 바뀌지 않을 때까지 그리고 effect를 돌린 뒤 마지막 결과를 돌려준다. 결과는 view.result에도 있다
 */
export function mountHooks(React, component) {
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const cells = [];
  let index = 0;
  let effects = [];
  let dirty = false;
  const view = { result: undefined };

  const changed = (cell, deps) => !cell.deps || !deps || deps.some((d, i) => !Object.is(d, cell.deps[i]));
  const next = (make) => {
    const at = index;
    index += 1;
    cells[at] ??= make();
    return cells[at];
  };
  const update = (cell, value) => {
    if (Object.is(cell.value, value)) return;
    cell.value = value;
    dirty = true;
  };
  const memo = (make, deps) => {
    const cell = next(() => ({}));
    if (changed(cell, deps)) { cell.value = make(); cell.deps = deps; }
    return cell.value;
  };
  /* 다시 그리느라 버린 그림의 effect는 돌지 않게, deps는 effect를 돌릴 때 적는다 */
  const effect = (run, deps) => {
    const cell = next(() => ({}));
    if (changed(cell, deps)) effects.push(() => { cell.cleanup?.(); cell.deps = deps; cell.cleanup = run(); });
  };
  const dispatcher = {
    useState(initial) {
      const cell = next(() => ({ value: typeof initial === 'function' ? initial() : initial }));
      cell.set ??= (value) => update(cell, typeof value === 'function' ? value(cell.value) : value);
      return [cell.value, cell.set];
    },
    useReducer(reducer, arg, init) {
      const cell = next(() => ({ value: init ? init(arg) : arg }));
      cell.set ??= (action) => update(cell, reducer(cell.value, action));
      return [cell.value, cell.set];
    },
    useId: () => next(() => ({ value: `:test-${index}:` })).value,
    useRef: (value) => next(() => ({ current: value })),
    useMemo: memo,
    useCallback: (fn, deps) => memo(() => fn, deps),
    useEffect: effect,
    useLayoutEffect: effect,
  };

  const draw = () => {
    const before = slot.current;
    slot.current = dispatcher;
    try {
      do {
        dirty = false;
        index = 0;
        effects = [];
        view.result = component();
      } while (dirty);
    } finally {
      slot.current = before;
    }
  };

  view.settle = async () => {
    do {
      draw();
      effects.forEach((run) => run());
      await settled();
    } while (dirty);
    return view.result;
  };
  return view;
}

/* 요소 나무의 모든 요소. children만 따라간다 */
export function elementsIn(node) {
  if (Array.isArray(node)) return node.flatMap(elementsIn);
  if (!node || typeof node !== 'object') return [];
  return [node, ...elementsIn(node.props?.children)];
}

/* 요소 안의 글 */
export function textOf(node) {
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (typeof node === 'string' || typeof node === 'number') return String(node);
  return node && typeof node === 'object' ? textOf(node.props?.children) : '';
}
