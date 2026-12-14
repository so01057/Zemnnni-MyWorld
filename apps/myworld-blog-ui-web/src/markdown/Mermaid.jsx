/**
 * @파일명 : Mermaid
 * @설명 : ```mermaid 코드 블록을 흐름도로 그린다. mermaid는 무거워서 흐름도가 있는 글을 열 때만 불러온다.
 *        다크 모드가 바뀌면 테마를 바꿔 다시 그린다. 그리기에 실패하면 원문 코드를 그대로 보여준다.
 *        좁은 화면에서 그림이 가로로 넘치면 아직 남은 쪽 가장자리를 흐리게 한다(ScrollFade).
 */
import { useEffect, useId, useState } from 'react';
import { ScrollFade } from '@myworld/ui-common';

let mermaidPromise = null;
const loadMermaid = () => {
  if (!mermaidPromise) mermaidPromise = import('mermaid').then((m) => m.default);
  return mermaidPromise;
};

export function Mermaid({ code, dark }) {
  const id = `mmd-${useId().replace(/[^a-zA-Z0-9]/g, '')}`;
  const [svg, setSvg] = useState('');
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    loadMermaid()
      .then(async (mermaid) => {
        mermaid.initialize({ startOnLoad: false, theme: dark ? 'dark' : 'neutral', securityLevel: 'strict', fontFamily: 'Pretendard, sans-serif' });
        const { svg: out } = await mermaid.render(`${id}-${dark ? 'd' : 'l'}`, code);
        if (!cancelled) { setSvg(out); setFailed(false); }
      })
      .catch(() => { if (!cancelled) setFailed(true); });
    return () => { cancelled = true; };
  }, [code, dark, id]);

  if (failed) return <pre className="code-plain"><code>{code}</code></pre>;
  if (!svg) return <div className="mermaid-box mermaid-loading" aria-busy="true">흐름도를 그리는 중…</div>;
  /* securityLevel strict: mermaid가 스크립트와 클릭 핸들러를 걸러낸 SVG다 */
  /* 테두리는 바깥 상자에 두고 안쪽만 스크롤해 흐림이 테두리를 지우지 않게 한다 */
  return (
    <div className="mermaid-box">
      <ScrollFade className="mermaid-scroll" role="img" dangerouslySetInnerHTML={{ __html: svg }} />
    </div>
  );
}
