/* 테마 포인트 컬러 프리셋 - 기본 파랑 외에 자주 찾는 색조(핑크 포함)를 몇 가지 제공하고,
   원하는 색을 직접 고를 수 있도록 네이티브 컬러피커도 같이 노출한다 */
export const ACCENT_COLOR_PRESETS = ['#3172E0', '#F06595', '#E03131', '#E67700', '#2F9E44', '#0CA678', '#6741D9', '#495057'];
export const DEFAULT_ACCENT_COLOR = '#3172E0';

/* hover 상태용 어두운 톤 계산 - 버튼 hover 배경 등에 --color-primary-hover로 사용 */
export function darkenHex(hex, amount = 0.15) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return hex;
  const num = parseInt(m[1], 16);
  const channel = (shift) => Math.max(0, Math.round(((num >> shift) & 0xff) * (1 - amount)));
  const r = channel(16), g = channel(8), b = channel(0);
  return `#${[r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')}`;
}

/* 옅은 배경/포커스 글로우용 - 포인트 컬러를 낮은 alpha의 rgba로. portfolio-ui의
   --color-primary-light처럼 옅은 강조 배경이 필요한 앱에서 사용 */
export function hexToRgba(hex, alpha = 0.08) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return hex;
  const num = parseInt(m[1], 16);
  const r = (num >> 16) & 0xff, g = (num >> 8) & 0xff, b = num & 0xff;
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

function hexToHsl(hex) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return null;
  const num = parseInt(m[1], 16);
  const r = ((num >> 16) & 0xff) / 255, g = ((num >> 8) & 0xff) / 255, b = (num & 0xff) / 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b);
  let h = 0, s = 0;
  const l = (max + min) / 2;
  if (max !== min) {
    const d = max - min;
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    switch (max) {
      case r: h = (g - b) / d + (g < b ? 6 : 0); break;
      case g: h = (b - r) / d + 2; break;
      default: h = (r - g) / d + 4;
    }
    h /= 6;
  }
  return { h, s, l };
}

function hslToHex(h, s, l) {
  const hue2rgb = (p, q, t) => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 1 / 2) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  let r, g, b;
  if (s === 0) {
    r = g = b = l;
  } else {
    const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
    const p = 2 * l - q;
    r = hue2rgb(p, q, h + 1 / 3);
    g = hue2rgb(p, q, h);
    b = hue2rgb(p, q, h - 1 / 3);
  }
  const toHex = (v) => Math.round(v * 255).toString(16).padStart(2, '0');
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`;
}

function relativeLuminance(r, g, b) {
  return (0.299 * r + 0.587 * g + 0.114 * b) / 255;
}

/* 라이트모드에서 색이 흰색에 가까우면(커스텀 컬러피커로 거의 흰색을 고른 경우) 흰 배경/
   버튼의 흰 텍스트와 구분이 안 되는 문제 보정 - 채널을 검은색 쪽으로 균일 스케일해서
   지각 휘도를 낮춘다. HSL saturation은 흰색 근처에서 실제 채도와 무관하게 과장되므로
   (예: #FFFFDD도 HSL상 채도 100%) hexToHsl 대신 지각 휘도를 직접 기준으로 삼는다 */
function capLuminance(hex, targetLum) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return hex;
  const num = parseInt(m[1], 16);
  const r = (num >> 16) & 0xff, g = (num >> 8) & 0xff, b = num & 0xff;
  const lum = relativeLuminance(r, g, b);
  if (lum <= targetLum) return hex;
  const scale = targetLum / lum;
  const clamp = (v) => Math.max(0, Math.round(v * scale));
  return `#${[clamp(r), clamp(g), clamp(b)].map((v) => v.toString(16).padStart(2, '0')).join('')}`;
}

/* 테마 포인트 컬러 보정 - 다크모드에서는 채도가 낮을수록(무채색에 가까울수록) 어두운 배경과
   구분이 안 되므로 더 밝게("다크 그레이" 프리셋이 다크모드에서 거의 안 보이던 문제), 채도가
   높은 색(빨강/초록/보라 등)은 어두워도 색상 자체가 대비를 만들어주므로 그대로 둔다.
   라이트모드에서는 반대로 색이 흰색에 가까우면(커스텀 컬러피커로 거의 흰색 선택 시) 어둡게
   보정한다. 두 경우 다 이미 대비가 충분한 색은 원본 그대로 반환 */
export function resolveAccentColor(hex, isDarkMode) {
  if (isDarkMode) {
    const hsl = hexToHsl(hex);
    if (!hsl) return hex;
    const minLightness = 0.55 - hsl.s * 0.25;
    if (hsl.l >= minLightness) return hex;
    return hslToHex(hsl.h, hsl.s, minLightness);
  }
  return capLuminance(hex, 0.6);
}
