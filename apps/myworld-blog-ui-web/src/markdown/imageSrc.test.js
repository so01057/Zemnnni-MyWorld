import test from 'node:test';
import assert from 'node:assert/strict';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ReactMarkdown from 'react-markdown';
import { isDrawableImageSrc, markdownUrlTransform } from './imageSrc.js';

const render = (source) => renderToStaticMarkup(createElement(ReactMarkdown, { urlTransform: markdownUrlTransform }, source));

test('https 주소와 data:image 주소는 그린다', () => {
  assert.equal(isDrawableImageSrc('https://example.invalid/x.png'), true);
  assert.equal(isDrawableImageSrc('data:image/png;base64,AAAA'), true);
});

test('상대 경로, /로 시작하는 경로, 빈 값은 그리지 않는다', () => {
  assert.equal(isDrawableImageSrc('./a.png'), false);
  assert.equal(isDrawableImageSrc('a.png'), false);
  assert.equal(isDrawableImageSrc('/a.png'), false);
  assert.equal(isDrawableImageSrc(''), false);
  assert.equal(isDrawableImageSrc(undefined), false);
});

test('http 주소와 data:image 가 아닌 data 주소는 그리지 않는다', () => {
  assert.equal(isDrawableImageSrc('http://example.invalid/x.png'), false);
  assert.equal(isDrawableImageSrc('data:text/html;base64,AAAA'), false);
});

test('Markdown 렌더에서 img의 data:image 주소가 지워지지 않는다', () => {
  assert.match(render('![d](data:image/png;base64,AAAA)'), /<img src="data:image\/png;base64,AAAA" alt="d"\/>/);
  assert.match(render('![b](https://example.invalid/x.png)'), /src="https:\/\/example.invalid\/x.png"/);
});

test('Markdown 렌더에서 링크의 data·javascript 주소와 img의 다른 data 주소는 지운다', () => {
  assert.match(render('[x](data:image/png;base64,AAAA)'), /<a href="">x<\/a>/);
  assert.match(render('[x](javascript:alert(1))'), /<a href="">x<\/a>/);
  assert.match(render('![t](data:text/html;base64,AAAA)'), /<img src="" alt="t"\/>/);
});
