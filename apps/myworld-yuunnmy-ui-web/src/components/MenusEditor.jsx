/**
 * @파일명 : MenusEditor
 * @설명 : 시킨 메뉴 줄 편집. 줄마다 이름(필수)과 가격(선택, 짧은 칸), 줄마다 빼기, "줄 추가"(1~20줄).
 *        포인트 줄과 같은 손맛: 이름이나 가격 칸에서 Enter는 아래에 새 줄을 만들고 그 줄 이름 칸으로 간다(menus.js).
 *        읽기 전용(확정한 리뷰)이면 입력칸 대신 메뉴 목록을 글로 보인다. 글자 크기 16px(iOS 확대 방지).
 */
import { useEffect, useRef } from 'react';
import {
  MENU_MAX_LINES, cleanMenus, insertMenuLine, menuText, removeMenuLine, setMenuLine,
} from '../lib/menus.js';

export function MenusEditor({ idBase, lines, onChange, errors, readOnly }) {
  const refs = useRef([]);
  const focusAt = useRef(null);

  useEffect(() => {
    if (focusAt.current === null) return;
    refs.current[focusAt.current]?.focus();
    focusAt.current = null;
  }, [lines]);

  if (readOnly) {
    const menus = cleanMenus(lines);
    return menus.length === 0
      ? <p className="muted" id={`${idBase}-menus-hint`}>적은 메뉴가 없어요.</p>
      : <ul className="menu-read" aria-labelledby={`${idBase}-menus-label`}>{menus.map((m, i) => <li key={i}>{menuText(m)}</li>)}</ul>;
  }

  const apply = ({ lines: next, focus }) => {
    focusAt.current = focus;
    onChange(next);
  };

  const onKeyDown = (e, index) => {
    if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
    e.preventDefault();
    const next = insertMenuLine(lines, index);
    if (next.focus !== null) apply(next);
  };

  const full = lines.length >= MENU_MAX_LINES;
  return (
    <div className="menus" role="group" aria-labelledby={`${idBase}-menus-label`} aria-describedby={`${idBase}-menus-hint`}>
      <ol className="menu-list">
        {lines.map((line, i) => {
          const nameError = errors[`menus.${i}`];
          const priceError = errors[`menuPrice.${i}`];
          const empty = !line.name && !line.price;
          return (
            <li key={i} className="menu-row">
              <span className="point-bullet" aria-hidden="true">{i + 1}</span>
              <div className="menu-fields">
                <input
                  id={`${idBase}-menus-${i}`}
                  ref={(el) => { refs.current[i] = el; }}
                  className="input menu-name"
                  value={line.name}
                  placeholder={i === 0 ? '예: 지어낸 국수' : '메뉴 이름'}
                  aria-label={`메뉴 ${i + 1}번째 줄 이름`}
                  aria-invalid={nameError || (errors.menus && i === 0) ? 'true' : undefined}
                  aria-describedby={nameError ? `${idBase}-menus-${i}-error` : (errors.menus && i === 0 ? `${idBase}-menus-error` : undefined)}
                  autoComplete="off"
                  enterKeyHint="next"
                  onChange={(e) => onChange(setMenuLine(lines, i, 'name', e.target.value))}
                  onKeyDown={(e) => onKeyDown(e, i)}
                />
                <input
                  id={`${idBase}-menuPrice-${i}`}
                  className="input menu-price"
                  value={line.price}
                  placeholder="가격(선택)"
                  aria-label={`메뉴 ${i + 1}번째 줄 가격 (선택)`}
                  aria-invalid={priceError ? 'true' : undefined}
                  aria-describedby={priceError ? `${idBase}-menuPrice-${i}-error` : undefined}
                  autoComplete="off"
                  enterKeyHint="next"
                  onChange={(e) => onChange(setMenuLine(lines, i, 'price', e.target.value))}
                  onKeyDown={(e) => onKeyDown(e, i)}
                />
                {(nameError || priceError) && (
                  <div className="menu-errors">
                    {nameError && <span className="field-error" id={`${idBase}-menus-${i}-error`}><span aria-hidden="true">! </span>{nameError}</span>}
                    {priceError && <span className="field-error" id={`${idBase}-menuPrice-${i}-error`}><span aria-hidden="true">! </span>{priceError}</span>}
                  </div>
                )}
              </div>
              <button type="button" className="btn btn-icon" disabled={lines.length === 1 && empty}
                      aria-label={`메뉴 ${i + 1}번째 줄 빼기`} onClick={() => apply(removeMenuLine(lines, i))}>✕</button>
            </li>
          );
        })}
      </ol>
      <div className="points-foot">
        <button type="button" className="btn btn-secondary" disabled={full} onClick={() => apply(insertMenuLine(lines))}>+ 줄 추가</button>
        <span className="muted small" id={`${idBase}-menus-hint`}>{lines.length}/{MENU_MAX_LINES}줄 · 이름은 꼭, 가격은 적고 싶을 때만</span>
      </div>
      {errors.menus && <p className="field-error" id={`${idBase}-menus-error`} role="alert"><span aria-hidden="true">! </span>{errors.menus}</p>}
    </div>
  );
}
