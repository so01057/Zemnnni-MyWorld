/**
 * @파일명 : components
 * @설명 : 글 본문에 쓰는 자체 컴포넌트 7개(콜아웃, 탭, 비교, 단계, 배지, 코드 블록, 이미지)와 링크.
 *        지시문 문법은 blog/blog.config.json과 .claude/skills/myworld-blog-post 에 정리돼 있다.
 */
import { Children, isValidElement, useState } from 'react';
import { navigate } from '../router.jsx';
import { Mermaid } from './Mermaid.jsx';

const CALLOUT = {
  note: { icon: 'ℹ️', label: '참고' },
  tip: { icon: '💡', label: '팁' },
  warn: { icon: '⚠️', label: '주의' },
  danger: { icon: '⛔', label: '위험' },
  'java-vs-go': { icon: '☕', label: 'Java와 비교' },
};

export function Callout({ type = 'note', children }) {
  const meta = CALLOUT[type] || CALLOUT.note;
  return (
    <aside className={`callout callout-${CALLOUT[type] ? type : 'note'}`}>
      <p className="callout-title"><span aria-hidden="true">{meta.icon}</span> {meta.label}</p>
      <div className="callout-body">{children}</div>
    </aside>
  );
}

export function Tabs({ children }) {
  const tabs = Children.toArray(children).filter(isValidElement);
  const [active, setActive] = useState(0);
  return (
    <div className="md-tabs">
      <div className="md-tabs-bar" role="tablist">
        {tabs.map((tab, i) => (
          <button key={i} type="button" role="tab" aria-selected={i === active}
                  className={i === active ? 'active' : ''} onClick={() => setActive(i)}>
            {tab.props.label || `탭 ${i + 1}`}
          </button>
        ))}
      </div>
      <div className="md-tabs-panel" role="tabpanel">{tabs[active]}</div>
    </div>
  );
}

export function Tab({ children }) {
  return <>{children}</>;
}

/* 첫 문단과 나머지를 좌우로 나란히. 좁은 화면에서는 위아래 */
export function Compare({ children }) {
  return <div className="md-compare">{children}</div>;
}

export function Steps({ children }) {
  return <div className="md-steps">{children}</div>;
}

export function Badge({ tone = 'info', children }) {
  return <span className={`md-badge md-badge-${tone}`}>{children}</span>;
}

function textOf(node) {
  if (typeof node === 'string') return node;
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (isValidElement(node)) return textOf(node.props.children);
  return '';
}

/* 코드 블록: 언어 이름과 복사 버튼이 달린 머리. mermaid는 흐름도로 */
export function CodeBlock({ children, dark }) {
  const code = Children.toArray(children).find(isValidElement);
  const className = code?.props.className || '';
  const lang = /language-([\w-]+)/.exec(className)?.[1] || '';
  const raw = textOf(code?.props.children).replace(/\n$/, '');
  const [copied, setCopied] = useState(false);

  if (lang === 'mermaid') return <Mermaid code={raw} dark={dark} />;

  const copy = () => {
    navigator.clipboard?.writeText(raw).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    }).catch(() => setCopied(false));
  };
  return (
    <div className="code-block">
      <div className="code-head">
        <span className="code-lang">{lang || 'text'}</span>
        <button type="button" className="code-copy" onClick={copy}>{copied ? '복사됨' : '복사'}</button>
      </div>
      <pre>{children}</pre>
    </div>
  );
}

/* 이미지: 글 폴더 기준 상대 경로를 서버 자산 주소로 바꾸고, 대체 텍스트를 캡션으로. 누르면 크게 */
export function Figure({ src = '', alt = '', assetBase, onOpen }) {
  const url = /^(https?:|data:|\/)/.test(src) ? src : `${assetBase}${src.replace(/^\.\//, '')}`;
  return (
    <span className="md-figure">
      <img src={url} alt={alt} loading="lazy" onClick={() => onOpen({ src: url, alt })} />
      {alt && <span className="md-caption">{alt}</span>}
    </span>
  );
}

/* /posts/<slug> 링크는 앱 안에서 이동, 바깥 링크는 새 탭 */
export function MdLink({ href = '', children }) {
  if (href.startsWith('/posts/')) {
    return <a href={href} onClick={(e) => { e.preventDefault(); navigate(href); }}>{children}</a>;
  }
  if (href.startsWith('#')) return <a href={href}>{children}</a>;
  return <a href={href} target="_blank" rel="noreferrer noopener">{children}</a>;
}
