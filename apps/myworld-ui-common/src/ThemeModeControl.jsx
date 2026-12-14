import { useRef } from 'react';
import { THEME_MODES } from './themeMode.js';
import './themeTokens.css';
import './themeModeControl.css';

const LABELS = { SYSTEM: '시스템', LIGHT: '라이트', DARK: '다크' };

/**
 * @파일명 : ThemeModeControl
 * @설명 : 시스템/라이트/다크 세 칸 세그먼트(radiogroup). 고른 칸만 Tab으로 들어오고,
 *         좌우(위아래) 화살표·Home·End로 옮기면 바로 고른다. 칸 높이는 44px이다.
 *
 * @param mode     지금 모드(useThemePreference의 mode)
 * @param onChange 새 모드를 받는 함수(useThemePreference의 setMode)
 * @param label    묶음 이름(스크린 리더용)
 */
export default function ThemeModeControl({ mode, onChange, label = '화면 테마', className = '' }) {
  const buttonsRef = useRef([]);
  const current = THEME_MODES.includes(mode) ? mode : 'SYSTEM';

  const move = (index) => {
    const next = (index + THEME_MODES.length) % THEME_MODES.length;
    buttonsRef.current[next]?.focus();
    onChange?.(THEME_MODES[next]);
  };

  const onKeyDown = (event) => {
    const index = THEME_MODES.indexOf(current);
    const keys = {
      ArrowRight: index + 1,
      ArrowDown: index + 1,
      ArrowLeft: index - 1,
      ArrowUp: index - 1,
      Home: 0,
      End: THEME_MODES.length - 1,
    };
    if (!(event.key in keys)) return;
    event.preventDefault();
    move(keys[event.key]);
  };

  return (
    <div role="radiogroup" aria-label={label} className={`mw-theme-mode ${className}`.trim()} onKeyDown={onKeyDown}>
      {THEME_MODES.map((value, index) => {
        const checked = value === current;
        return (
          <button
            key={value}
            ref={(el) => { buttonsRef.current[index] = el; }}
            type="button"
            role="radio"
            aria-checked={checked}
            tabIndex={checked ? 0 : -1}
            className="mw-theme-mode-option"
            onClick={() => onChange?.(value)}
          >
            {LABELS[value]}
          </button>
        );
      })}
    </div>
  );
}
