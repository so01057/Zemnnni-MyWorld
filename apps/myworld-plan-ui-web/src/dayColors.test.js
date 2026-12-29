import { test } from 'node:test';
import assert from 'node:assert/strict';
import { block, contrast, css, datepicker, over, rgb, tokens, value } from './testing/cssColors.js';

const THEMES = {
  light: {
    token: block(tokens, ':root'),
    calendar: block(css, ':root'),
    names: ['--color-bg-base', '--color-bg-surface', '--color-bg-alt'],
    tint: '.calendar-cell',
    /* 날짜 고르기가 놓이는 다른 앱의 바탕 */
    others: ['#f8f9fa', '#f1f3f5'],
  },
  dark: {
    token: block(tokens, ':root[data-theme="dark"]'),
    calendar: block(tokens, ':root[data-theme="dark"]'),
    names: ['--mw-color-bg-base', '--mw-color-bg-surface', '--mw-color-bg-raised'],
    tint: '[data-theme="dark"] .calendar-cell',
    others: ['#111418', '#1c2128', '#252b33'],
  },
};

/* 옅게 칠한 칸(생리 기간, 가임기)은 달력의 바탕(surface) 위에 겹친다 */
const tinted = (selector, surface) => over(block(css, selector), rgb(surface));

for (const [name, theme] of Object.entries(THEMES)) {
  const [base, surface, raised] = theme.names.map((token) => value(theme.calendar, token));
  const backgrounds = [
    ...[base, surface, raised, ...theme.others].map((hex) => [hex, rgb(hex)]),
    ...['period-day', 'period-day:hover', 'fertile-day', 'fertile-day:hover'].map((day) => [day, tinted(`${theme.tint}.${day}`, surface)]),
    ...['period-day.predicted:hover', 'fertile-day.predicted:hover'].map((day) => [day, tinted(`.calendar-cell.${day}`, surface)]),
  ];
  for (const token of ['sunday', 'saturday']) {
    test(`${name}: ${token} 글자가 놓이는 바탕마다 4.5:1 이상이다`, () => {
      const fg = value(theme.token, `--mw-color-${token}`);
      for (const [label, bg] of backgrounds) {
        const ratio = contrast(rgb(fg), bg);
        assert.ok(ratio >= 4.5, `${fg} 대 ${label} = ${ratio.toFixed(2)}:1`);
      }
    });
  }
}

test('일·토·공휴일 글자는 공통 토큰을 쓴다', () => {
  const sunday = 'var(--mw-color-sunday)';
  const saturday = 'var(--mw-color-saturday)';
  for (const [selector, expected] of [
    ['.calendar-weekday.sun', sunday], ['.calendar-weekday.sat', saturday],
    ['.calendar-cell-date.holiday', sunday], ['.calendar-cell-date.sun', sunday], ['.calendar-cell-date.sat', saturday],
    ['.week-list-day.holiday, .week-list-day.sun', sunday], ['.week-list-day.sat', saturday],
    ['.day-sheet-holiday', sunday],
  ]) {
    assert.equal(value(block(css, selector), 'color'), expected, selector);
  }
  assert.match(value(block(datepicker, '.myworld-datepicker .react-datepicker__day-name:first-child'), 'color'), /^var\(--mw-color-sunday,/);
  assert.match(value(block(datepicker, '.myworld-datepicker .react-datepicker__day-name:last-child'), 'color'), /^var\(--mw-color-saturday,/);
});
