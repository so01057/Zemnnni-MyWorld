import { useRef } from 'react';
import { rovingIndex } from './rovingIndex.js';
import './themeTokens.css';
import './segmentedControl.css';

/**
 * @파일명 : SegmentedControl
 * @설명 : 하나만 고르는 칸 묶음(radiogroup). 고른 칸만 Tab으로 들어오고, 좌우(위아래) 화살표·Home·End로
 *         옮기면 바로 고른다. 칸 높이는 44px이다.
 *
 * @param options  [{ value, label, count? }] count가 있으면 이름 옆에 개수를 보인다
 * @param value    지금 고른 값
 * @param onChange 새 값을 받는 함수
 * @param label    묶음 이름(스크린 리더용)
 * @param stretch  true면 칸을 같은 폭으로 부모 폭에 채운다
 */
export default function SegmentedControl({ options = [], value, onChange, label, stretch = false, className = '' }) {
  const buttonsRef = useRef([]);
  const selectedIndex = options.findIndex((option) => option.value === value);
  const focusIndex = selectedIndex >= 0 ? selectedIndex : 0;

  const onKeyDown = (event) => {
    const next = rovingIndex(event.key, selectedIndex, options.length, 'both');
    if (next === null) return;
    event.preventDefault();
    buttonsRef.current[next]?.focus();
    if (next !== selectedIndex) onChange?.(options[next].value);
  };

  return (
    <div
      role="radiogroup"
      aria-label={label}
      className={`mw-segmented${stretch ? ' mw-segmented-stretch' : ''} ${className}`.trim()}
      onKeyDown={onKeyDown}
    >
      {options.map((option, index) => {
        const checked = index === selectedIndex;
        return (
          <button
            key={String(option.value)}
            ref={(el) => { buttonsRef.current[index] = el; }}
            type="button"
            role="radio"
            aria-checked={checked}
            tabIndex={index === focusIndex ? 0 : -1}
            className="mw-segmented-option"
            onClick={() => { if (!checked) onChange?.(option.value); }}
          >
            <span className="mw-segmented-label">{option.label}</span>
            {option.count !== undefined && option.count !== null && (
              <span className="mw-segmented-count">{option.count}</span>
            )}
          </button>
        );
      })}
    </div>
  );
}
