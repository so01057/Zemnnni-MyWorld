import { test } from 'node:test';
import assert from 'node:assert/strict';
import { escapeText, sanitizeHtml } from './sanitize.js';

test('허용한 태그와 style은 그대로 남는다', () => {
  const html = '<p style="text-align:center"><b>굵게</b> <strong>강조</strong><br><span style="color:#ff0000">빨강</span></p>';
  assert.equal(sanitizeHtml(html), html);
});

test('script는 내용째 지우고 onclick 같은 속성은 지운다', () => {
  assert.equal(sanitizeHtml('<p onclick="alert(1)">안녕<script>alert(1)</script>하세요</p>'), '<p>안녕하세요</p>');
  assert.equal(sanitizeHtml('<SCRIPT type="x">a</SCRIPT>b'), 'b');
  assert.equal(sanitizeHtml('<style>p{}</style><iframe src="x">y</iframe><svg><svg></svg><script>z</script></svg>끝'), '끝');
});

test('허용하지 않은 태그는 벗기고 글만 남긴다', () => {
  assert.equal(sanitizeHtml('<div><a href="javascript:alert(1)">링크</a><img src=x onerror=alert(1)></div>'), '링크');
  assert.equal(sanitizeHtml('<h1>제목</h1><i>기울임</i>'), '제목기울임');
});

test('허용하지 않은 style 값과 속성은 지운다', () => {
  assert.equal(sanitizeHtml('<p style="color:red;text-align:center">a</p>'), '<p style="text-align:center">a</p>');
  assert.equal(sanitizeHtml('<p style="text-align:expression(alert(1))">a</p>'), '<p>a</p>');
  assert.equal(sanitizeHtml('<span style="color:#abc;background:url(x)" class="k" id="i">a</span>'), '<span style="color:#abc">a</span>');
  assert.equal(sanitizeHtml('<span style="color:rgb(1, 2, 3)">a</span>'), '<span style="color:rgb(1, 2, 3)">a</span>');
  assert.equal(sanitizeHtml('<span style="color&#58;red">a</span>'), '<span>a</span>');
  assert.equal(sanitizeHtml('<b style="color:#fff">a</b>'), '<b>a</b>');
});

test('주석·선언은 지우고 닫히지 않은 태그는 닫고 짝 없는 닫는 태그는 버린다', () => {
  assert.equal(sanitizeHtml('<!-- 숨김 --><!DOCTYPE html>a'), 'a');
  assert.equal(sanitizeHtml('<p><b>열림'), '<p><b>열림</b></p>');
  assert.equal(sanitizeHtml('a</b></p>b'), 'ab');
  assert.equal(sanitizeHtml('<p><b>a</p>b'), '<p><b>a</b></p>b');
});

test('글은 다시 이스케이프하고 올바른 문자 참조는 그대로 둔다', () => {
  assert.equal(sanitizeHtml('1 < 2 & 3 > 2 "따옴표"'), '1 &lt; 2 &amp; 3 &gt; 2 &quot;따옴표&quot;');
  assert.equal(sanitizeHtml('&lt;script&gt;alert(1)&lt;/script&gt; &amp; &#39;'), '&lt;script&gt;alert(1)&lt;/script&gt; &amp; &#39;');
  assert.equal(escapeText('a&b'), 'a&amp;b');
});

test('따옴표 안의 >와 끝나지 않은 태그를 안전하게 다룬다', () => {
  assert.equal(sanitizeHtml('<p title="a>b" onclick="x">c</p>'), '<p>c</p>');
  assert.equal(sanitizeHtml('a<p onclick="x'), 'a');
  assert.equal(sanitizeHtml('<scr<script>ipt>alert(1)</script>'), 'ipt&gt;alert(1)');
});

test('문자열이 아니면 빈 글', () => {
  assert.equal(sanitizeHtml(undefined), '');
  assert.equal(sanitizeHtml(null), '');
});
