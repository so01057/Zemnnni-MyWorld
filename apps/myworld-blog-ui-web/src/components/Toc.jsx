/**
 * @파일명 : Toc
 * @설명 : 글 목차. 항목은 서버가 계산해 준 것(toc)을 쓰고, 지금 읽는 제목만 화면에서 강조한다.
 */
import { useEffect, useState } from 'react';

export function Toc({ items }) {
  const [current, setCurrent] = useState('');

  useEffect(() => {
    if (!items.length || !('IntersectionObserver' in window)) return undefined;
    const observer = new IntersectionObserver((entries) => {
      const visible = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
      if (visible[0]) setCurrent(visible[0].target.id);
    }, { rootMargin: '0px 0px -70% 0px' });
    items.forEach((h) => {
      const el = document.getElementById(h.id);
      if (el) observer.observe(el);
    });
    return () => observer.disconnect();
  }, [items]);

  if (!items.length) return null;
  return (
    <nav className="toc" aria-label="목차">
      <p className="toc-title">목차</p>
      <ol>
        {items.map((h) => (
          <li key={h.id} className={`toc-l${h.level}${current === h.id ? ' active' : ''}`}>
            <a href={`#${h.id}`}>{h.text}</a>
          </li>
        ))}
      </ol>
    </nav>
  );
}
