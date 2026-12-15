/**
 * @파일명 : Markdown
 * @설명 : 글 원본(지시문 포함)을 화면으로 그린다. GFM 표·체크리스트, 지시문, 제목 앵커, 코드 강조, 흐름도, 이미지 확대.
 */
import { useEffect, useMemo, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import remarkDirective from 'remark-directive';
import rehypeSlug from 'rehype-slug';
import rehypeHighlight from 'rehype-highlight';
import { remarkMyworldDirectives } from './directives.js';
import { markdownUrlTransform } from './imageSrc.js';
import { Badge, Callout, CodeBlock, Compare, Figure, MdLink, Steps, Tab, Tabs } from './components.jsx';

const REMARK = [remarkGfm, remarkDirective, remarkMyworldDirectives];
const REHYPE = [rehypeSlug, [rehypeHighlight, { plainText: ['mermaid', 'text', 'txt'] }]];

export function Markdown({ source, dark }) {
  const [zoom, setZoom] = useState(null);

  useEffect(() => {
    if (!zoom) return undefined;
    const onKey = (e) => { if (e.key === 'Escape') setZoom(null); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [zoom]);

  const components = useMemo(() => ({
    'md-callout': ({ type, children }) => <Callout type={type}>{children}</Callout>,
    'md-tabs': ({ children }) => <Tabs>{children}</Tabs>,
    'md-tab': ({ label, children }) => <Tab label={label}>{children}</Tab>,
    'md-compare': ({ children }) => <Compare>{children}</Compare>,
    'md-steps': ({ children }) => <Steps>{children}</Steps>,
    'md-badge': ({ tone, children }) => <Badge tone={tone}>{children}</Badge>,
    pre: ({ children }) => <CodeBlock dark={dark}>{children}</CodeBlock>,
    img: ({ src, alt }) => <Figure src={src} alt={alt} onOpen={setZoom} />,
    a: ({ href, children }) => <MdLink href={href}>{children}</MdLink>,
    table: ({ children }) => <div className="table-wrap"><table>{children}</table></div>,
  }), [dark]);

  return (
    <>
      <div className="prose">
        <ReactMarkdown remarkPlugins={REMARK} rehypePlugins={REHYPE} urlTransform={markdownUrlTransform} components={components}>
          {source}
        </ReactMarkdown>
      </div>
      {zoom && (
        <div className="lightbox" role="dialog" aria-label={zoom.alt || '이미지 크게 보기'} onClick={() => setZoom(null)}>
          <img src={zoom.src} alt={zoom.alt} />
          {zoom.alt && <p>{zoom.alt}</p>}
        </div>
      )}
    </>
  );
}
