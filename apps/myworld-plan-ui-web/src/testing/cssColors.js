/**
 * @작성자 : zemnnni
 * @파일명 : cssColors
 * @작성일 : 2026-12-29
 * @설명 : 시험에서만 쓴다(앱이 가져오지 않는다). CSS 파일의 규칙에서 색을 읽고 대비(WCAG)를 잰다.
 */
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replace(/\r\n/g, '\n');
export const css = read('../index.css');
export const tokens = read('../../../myworld-ui-common/src/themeTokens.css');
export const datepicker = read('../../../myworld-ui-common/src/datepicker.css');

export const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

export function contrast(a, b) {
  const luminance = (color) => {
    const [r, g, bl] = color.map((v) => v / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

export function block(source, selector) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const found = new RegExp(`(?:^|\\n)[ \\t]*${escaped}\\s*\\{([^{}]*)\\}`).exec(source);
  assert.ok(found, `${selector} 규칙이 없다`);
  return found[1];
}

export const value = (body, name) => new RegExp(`(?:^|[;{\\s])${name}:\\s*([^;]+);`).exec(body)?.[1].trim();

/* rgba()를 바탕색 위에 겹친 색 */
export function over(rgba, background) {
  const [r, g, b, a] = /rgba\(([^)]+)\)/.exec(rgba)[1].split(',').map(Number);
  return background.map((v, i) => [r, g, b][i] * a + v * (1 - a));
}
