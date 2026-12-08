/**
 * @파일명 : directives
 * @설명 : remark-directive가 읽은 지시문(:::callout 등)을 React 컴포넌트 이름으로 바꾸는 remark 플러그인.
 *        blog/blog.config.json의 directives 목록과 같다. 모르는 지시문은 원문 글자로 되돌려 내용이 사라지지 않게 한다.
 */
import { visit } from 'unist-util-visit';

const CONTAINERS = new Set(['callout', 'tabs', 'tab', 'compare', 'steps']);
const TEXTS = new Set(['badge']);

export function remarkMyworldDirectives() {
  return (tree) => {
    visit(tree, (node) => {
      if (node.type !== 'containerDirective' && node.type !== 'leafDirective' && node.type !== 'textDirective') return;
      const known = node.type === 'textDirective' ? TEXTS.has(node.name) : CONTAINERS.has(node.name);
      const data = node.data || (node.data = {});
      if (known) {
        data.hName = `md-${node.name}`;
        data.hProperties = { ...(node.attributes || {}) };
        return;
      }
      /* 모르는 지시문: 본문에 "시간 12:30" 같은 글자가 지시문으로 읽힌 경우도 여기로 온다 */
      data.hName = node.type === 'textDirective' ? 'span' : 'div';
      node.children = [{ type: 'text', value: `:${node.name}` }, ...(node.children || [])];
    });
  };
}
