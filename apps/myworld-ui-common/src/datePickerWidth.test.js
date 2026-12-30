/*
 * 날짜 칸의 최소 폭(datepicker.css): 규칙이 DatePicker가 실제로 그리는 요소에 걸리는지, 조각의 폭이 글자보다 넓은지 본다.
 * withPortal인 react-datepicker는 바깥 상자에 클래스를 주지 않아, .react-datepicker-wrapper에 건 규칙은 어느 앱에서도 걸리지 않았다(#448).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './testing/bundle.js';

const css = readFileSync(new URL('./datepicker.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const phoneAt = css.indexOf('@media (max-width: 480px)');

function rules(text) {
  return [...text.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ selector: m[1].trim(), body: m[2] }));
}
function valueOf(text, selector, property) {
  const found = rules(text).filter((r) => r.selector === selector).map((r) => new RegExp(`(?:^|[;\\s])${property}:\\s*([^;]+);`).exec(r.body)?.[1]).filter(Boolean);
  assert.equal(found.length, 1, `${selector}의 ${property}가 ${found.length}개다`);
  return found[0];
}

async function renderDatePicker(props) {
  const { default: render } = await bundle(`
    import { createElement } from 'react';
    import { renderToStaticMarkup } from 'react-dom/server';
    import DatePicker from './DatePicker.jsx';
    export default (props) => renderToStaticMarkup(createElement(DatePicker, props));
  `);
  return render(props);
}

test('최소 폭 규칙은 DatePicker가 그리는 날짜 칸 상자에 걸린다', async () => {
  const sized = rules(css).filter((r) => /min-width:\s*max-content/.test(r.body));
  assert.equal(sized.length, 1);
  const className = /^\.([\w-]+)$/.exec(sized[0].selector)?.[1];
  assert.ok(className, `클래스 하나로 고르지 않는다: ${sized[0].selector}`);
  const html = await renderDatePicker({ selected: null, onChange() {}, locale: 'ko' });
  const classes = [...html.matchAll(/class="([^"]*)"/g)].flatMap((m) => m[1].split(/\s+/));
  assert.ok(classes.includes(className), `.${className}이 그려지지 않는다: ${[...new Set(classes)].join(' ')}`);
});

/* "MM"은 글자 크기의 1.7배, "YYYY"는 2.54배다(Pretendard) */
test('조각의 폭은 글자 100%와 200%에서 "YYYY"와 "MM"보다 넓다', () => {
  const px = (value, em) => {
    const m = /^max\((\d+)px, calc\(([\d.]+)em \+ (\d+)px\)\)$/.exec(value);
    assert.ok(m, `폭을 읽지 못했다: ${value}`);
    return Math.max(Number(m[1]), Number(m[2]) * em + Number(m[3]));
  };
  const side = (value) => Number(/^\d+px (\d+)px$/.exec(value)[1]) * 2;
  const wide = css.slice(0, phoneAt);
  const phone = css.slice(phoneAt);
  for (const [text, sizes] of [[wide, [14.4, 21.6, 28.8]], [phone, [16]]]) {
    const padding = side(valueOf(text, '.myworld-seg', 'padding'));
    for (const em of sizes) {
      assert.ok(px(valueOf(text, '.myworld-seg', 'width'), em) - padding >= 1.7 * em, `MM ${em}px`);
      assert.ok(px(valueOf(text, '.myworld-seg--year', 'width'), em) - padding >= 2.54 * em, `YYYY ${em}px`);
    }
  }
});

/* "MM"의 폭은 Pretendard를 못 받은 Firefox(대체 글꼴)에서 잰 값이다. 글자 크기마다 비율이 다르다. 빈 조각은 양옆 틈이 없다 */
test('빈 조각의 "MM"은 대체 글꼴에서도 잘리지 않는다', () => {
  assert.equal(valueOf(css, '.myworld-seg:placeholder-shown', 'padding-inline'), '0');
  const small = Number(/^([\d.]+)em$/.exec(valueOf(css, '.myworld-seg::placeholder', 'font-size'))[1]);
  for (const [text, em, mm] of [[css.slice(0, phoneAt), 14.4, 28.3], [css.slice(0, phoneAt), 28.8, 54.5], [css.slice(phoneAt), 16, 33.1]]) {
    const [, px, times, extra] = /^max\((\d+)px, calc\(([\d.]+)em \+ (\d+)px\)\)$/.exec(valueOf(text, '.myworld-seg', 'width'));
    assert.ok(Math.max(Number(px), Number(times) * em + Number(extra)) >= mm * small, `${em}px`);
  }
});

test('달력을 여는 단추와 이전 달·다음 달 단추의 누를 곳은 44px이다', () => {
  for (const selector of ['.myworld-seg-calendar-btn', '.myworld-datepicker .react-datepicker__navigation']) {
    for (const text of [css.slice(0, phoneAt), css.slice(phoneAt)]) {
      const size = parseInt(valueOf(text, selector, 'width'), 10);
      const [top, right = top, bottom = top, left = right] = valueOf(text, `${selector}::before`, 'inset').split(' ').map((v) => -parseInt(v, 10));
      assert.ok(size + left + right >= 44 && size + top + bottom >= 44, `${selector} ${size}px + ${top} ${right} ${bottom} ${left}`);
    }
  }
  /* react-datepicker의 기본 overflow: hidden은 넓힌 곳을 잘라 낸다 */
  assert.equal(valueOf(css.slice(0, phoneAt), '.myworld-datepicker .react-datepicker__navigation', 'overflow'), 'visible');
});

/* 넓은 화면의 plan 기프티콘·앨범 칸은 마지막 조각이 달력 단추에 붙어 있어, 왼쪽으로 8px 넓힌 누를 곳이 조각과 같은 자리다.
   그 자리를 누르면 달력이 열리고, 두 번 누르면 날짜가 바뀌었다(#523). 조각이 위에 쌓여 누름을 받아야 한다 */
test('달력 단추의 넓힌 누를 곳은 조각을 덮지 않는다', () => {
  assert.equal(valueOf(css, '.myworld-seg', 'position'), 'relative');
  assert.ok(Number(valueOf(css, '.myworld-seg', 'z-index')) >= 1);
  /* 쌓는 순서는 날짜 칸 안에서만 겨룬다 */
  assert.equal(valueOf(css, '.myworld-segmented-date', 'isolation'), 'isolate');
  const raised = rules(css).filter((r) => r.selector.includes('.myworld-seg-calendar-btn') && /z-index/.test(r.body));
  assert.deepEqual(raised.map((r) => r.selector), []);
});
