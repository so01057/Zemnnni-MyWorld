/**
 * @작성자 : zemnnni
 * @파일명 : CopyBlock
 * @작성일 : 2026-12-31
 * @설명 : 고정폭 글 한 덩어리와 복사 단추. 클립보드를 쓸 수 없으면 글을 골라 두어 직접 복사하게 한다
 */
import React, { useRef, useState } from 'react';
import { ignoreHeldEnter } from './apiKeys.js';

export default function CopyBlock({ text, label, buttonRef, describedBy }) {
  const [result, setResult] = useState('');
  const textRef = useRef(null);

  const copy = async () => {
    setResult('');
    try {
      await navigator.clipboard.writeText(text);
      setResult('복사했어요.');
    } catch {
      if (!textRef.current) return;
      window.getSelection()?.selectAllChildren(textRef.current);
      setResult('복사하지 못해 글을 골라 두었어요. 직접 복사해 주세요.');
    }
  };

  return (
    <div className="dev-copy">
      <pre className="dev-code"><code ref={textRef}>{text}</code></pre>
      <div className="dev-copy-row">
        <button type="button" className="dev-btn" ref={buttonRef} aria-describedby={describedBy} onKeyDown={ignoreHeldEnter} onClick={copy}>{label}</button>
        <span className="dev-hint" role="status">{result}</span>
      </div>
    </div>
  );
}
