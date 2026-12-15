import { useState, useEffect, useRef } from 'react';
import { ACCENT_COLOR_PRESETS } from './theme.js';
import './themeColorPicker.css';

/* AppHeader의 moreChildren 슬롯에 넣는 걸 전제로, 트리거 버튼은 헤더 공용 아이콘 버튼
   클래스(app-header-icon-btn)를 그대로 쓴다 - 서비스마다 따로 만든 .icon-btn과 별개로
   항상 동일한 크기/스타일을 보장하기 위함 */
export default function ThemeColorPicker({ accentColor, onChange }) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (e) => { if (rootRef.current && !rootRef.current.contains(e.target)) setOpen(false); };
    document.addEventListener('mousedown', handleOutside);
    return () => document.removeEventListener('mousedown', handleOutside);
  }, [open]);

  return (
    <div className="theme-color-wrap" ref={rootRef}>
      <button type="button" className="app-header-icon-btn" onClick={() => setOpen((v) => !v)} aria-label="테마 색상" title="테마 색상">
        <span className="theme-color-btn-dot" style={{ background: accentColor }} />
      </button>
      {open && (
        <div className="theme-color-dropdown">
          <p className="theme-color-title">테마 포인트 컬러</p>
          <div className="theme-color-presets">
            {ACCENT_COLOR_PRESETS.map((c) => (
              <button
                key={c}
                type="button"
                className={`theme-color-swatch${c.toUpperCase() === accentColor.toUpperCase() ? ' active' : ''}`}
                style={{ background: c }}
                onClick={() => onChange(c)}
                aria-label={c}
                title={c}
              />
            ))}
          </div>
          <div className="theme-color-custom">
            <label htmlFor="theme-color-custom-input">직접 선택 (RGB)</label>
            <input
              id="theme-color-custom-input"
              type="color"
              value={accentColor}
              onChange={(e) => onChange(e.target.value)}
            />
          </div>
        </div>
      )}
    </div>
  );
}
