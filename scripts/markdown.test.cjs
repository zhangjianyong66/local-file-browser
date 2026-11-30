const assert = require('node:assert/strict');
const test = require('node:test');
const { preferences, resolveReference, headingID, pageURL } = require('../web/markdown.js');

test('relative resources resolve from document directory and preserve encoded file names', () => {
  assert.deepEqual(resolveReference('../图片/中文%20%23%25.png?version=2', '资料/章节/readme.md'), { kind: 'local', path: '资料/图片/中文 #%.png', hash: '' });
  assert.deepEqual(resolveReference('/根目录/a.md#中文标题', '资料/readme.md'), { kind: 'local', path: '根目录/a.md', hash: '#中文标题' });
  assert.deepEqual(resolveReference('./a%2520.md', '文档/readme.md'), { kind: 'local', path: '文档/a%20.md', hash: '' });
  assert.deepEqual(resolveReference('../', '资料/readme.md'), { kind: 'local', path: '', hash: '' });
});

test('resources cannot escape the root or introduce unsafe protocols and separators', () => {
  for (const value of ['../../secret', '%2e%2e/%2e%2e/secret', 'javascript:alert(1)', 'data:image/svg+xml,x', 'file:///etc/passwd', 'a%2fb.png', 'a%5cb.png', '%00.png', '%zz', 'a\\b']) {
    assert.deepEqual(resolveReference(value, 'docs/readme.md'), { kind: 'invalid' }, value);
  }
});

test('anchors and external links are distinguished before local resource resolution', () => {
  assert.deepEqual(resolveReference('#中文', 'docs/a.md'), { kind: 'anchor', hash: '#中文' });
  for (const url of ['https://example.test/a?q=x#b', 'http://example.test/', '//example.test/a']) {
    assert.deepEqual(resolveReference(url, 'docs/a.md'), { kind: 'external', url });
  }
});

test('Chinese, duplicate and punctuation-only headings receive unique stable ids', () => {
  const used = new Set(['reader-body']);
  assert.equal(headingID('安装 与使用', used), '安装-与使用');
  assert.equal(headingID('安装 与使用', used), '安装-与使用-1');
  assert.equal(headingID('Reader Body', used), 'reader-body-1');
  assert.equal(headingID('!!!', used), 'section');
  assert.equal(headingID('???', used), 'section-1');
  assert.equal(headingID('Code: `Hello`', used), 'code-hello');
});

test('preferences reject corrupt or outdated values without losing valid settings', () => {
  assert.deepEqual(preferences(null), { theme: 'system', size: 'medium' });
  assert.deepEqual(preferences({ theme: 'dark', size: 'large' }), { theme: 'dark', size: 'large' });
  assert.deepEqual(preferences({ theme: 'evil', size: '<script>' }), { theme: 'system', size: 'medium' });
  assert.deepEqual(preferences({ theme: 'light' }), { theme: 'light', size: 'medium' });
});

test('reader and local link URLs round-trip special paths and anchors', () => {
  const path = '中文 空格/#%.txt';
  for (const page of ['/open', '/markdown.html']) {
    const url = new URL(pageURL(page, path, '#标题'), 'http://localhost');
    assert.equal(url.searchParams.get('path'), path);
    assert.equal(decodeURIComponent(url.hash), '#标题');
  }
});

test('standalone reader prepares native new-tab links and keeps in-page navigation', async () => {
  const vm = require('node:vm');
  const fs = require('node:fs');
  class Node {
    constructor(href, attributes = {}) { this.attributes = attributes; this.href = href; this.removed = []; }
    addEventListener() {}
    getAttribute(name) { return name === 'href' ? this.href : this.attributes[name]; }
    setAttribute(name, value) { this.attributes[name] = value; }
    removeAttribute(name) { this.removed.push(name); if (name === 'href') delete this.href; }
    querySelectorAll() { return []; }
  }
  const wiki = { 'data-wikilink': 'true' };
  const newTabLinks = [
    [new Node('next.md#chapter'), '/open?path=docs%2Fnext.md#chapter'],
    [new Node('other.txt'), '/open?path=docs%2Fother.txt'],
    [new Node('pages/'), '/open?path=docs%2Fpages'],
    [new Node('https://example.test/'), 'https://example.test/'],
    [new Node('/markdown.html?path=vault%2Fnote.md#heading', wiki), '/markdown.html?path=vault%2Fnote.md#heading'],
  ];
  const inPageLinks = [
    [new Node('#chapter'), '#chapter'],
    [new Node('./readme.md#chapter'), '#chapter'],
    [new Node('/markdown.html?path=docs%2Freadme.md#chapter', wiki), '#chapter'],
    [new Node('/api/media?path=docs%2Fimage.png', { 'data-image-preview': 'true' }), '/api/media?path=docs%2Fimage.png'],
  ];
  const invalid = new Node('../../outside');
  const body = new Node();
  body.querySelectorAll = (selector) => selector === 'a' ? [...newTabLinks, ...inPageLinks].map(([link]) => link).concat(invalid) : [];
  const nodes = new Map([['.reader-content .markdown-body', body]]);
  const q = (selector) => { if (!nodes.has(selector)) nodes.set(selector, new Node()); return nodes.get(selector); };
  let ready;
  const context = {
    URL, URLSearchParams,
    document: { documentElement: { dataset: {} }, querySelector: q, querySelectorAll: () => [], addEventListener: (name, callback) => { if (name === 'DOMContentLoaded') ready = callback; } },
    location: { href: 'http://localhost/markdown.html?path=docs/readme.md', hash: '' },
    localStorage: { getItem: () => null },
    fetch: async (url) => ({
      ok: true,
      json: async () => url.startsWith('/api/preview?') ? { html: '', characters: 0, lines: 0 } : { preview: 'markdown', name: 'readme.md', size: 1, modified: '2026-01-01' },
    }),
    addEventListener() {}, requestAnimationFrame() {},
  };
  context.window = context;
  for (const file of ['../web/markdown-images.js', '../web/markdown.js']) {
    vm.runInNewContext(fs.readFileSync(require.resolve(file), 'utf8'), context);
  }
  await ready();
  assert.deepEqual(q('#reader').removed, ['role', 'aria-live']);
  for (const [link, href] of newTabLinks) {
    assert.equal(link.href, href);
    assert.equal(link.target, '_blank');
    assert.equal(link.rel, 'noopener noreferrer');
  }
  for (const [link, href] of inPageLinks) {
    assert.equal(link.href, href);
    assert.equal(link.target, undefined);
  }
  assert.equal(invalid.href, undefined);
  assert.equal(invalid.getAttribute('aria-disabled'), 'true');
});
