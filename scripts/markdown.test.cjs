const assert = require('node:assert/strict');
const test = require('node:test');
const { preferences, resolveReference, headingID, pageURL, filePreviewURL } = require('../web/markdown.js');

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

test('reader and file preview URLs round-trip special paths and anchor', () => {
  const path = '中文 空格/#%.txt';
  const url = new URL(filePreviewURL(path), 'http://localhost');
  assert.equal(url.searchParams.get('path'), '中文 空格');
  assert.equal(url.searchParams.get('file'), path);
  const reader = new URL(pageURL('/markdown.html', path, '#标题'), 'http://localhost');
  assert.equal(reader.searchParams.get('path'), path);
  assert.equal(decodeURIComponent(reader.hash), '#标题');
});

// Exercise the actual reader click handlers so stale link requests cannot navigate
// or redirect to login after the user has selected a different destination.
test('new reader links supersede pending navigation and stale authentication responses', async () => {
  const vm = require('node:vm');
  const fs = require('node:fs');
  class Node {
    constructor(href) { this.href = href; this.events = {}; this.dataset = {}; this.removed = []; this.classList = { toggle() {} }; }
    addEventListener(name, callback) { (this.events[name] ||= []).push(callback); }
    getAttribute(name) { return name === 'href' ? this.href : (name === 'data-wikilink' && this.wiki || name === 'data-image-preview' && this.image) ? 'true' : null; }
    setAttribute() {}
    removeAttribute(name) { this.removed.push(name); }
    querySelectorAll() { return []; }
    async click() { await Promise.all((this.events.click || []).map((callback) => callback({ preventDefault() {} }))); }
  }
  for (const staleStatus of [200, 401]) {
    const crossWiki = new Node('/markdown.html?path=vault%2F%E4%B8%AD%E6%96%87%20100%25.md#%E6%A0%87%E9%A2%98');
    crossWiki.wiki = true;
    const sameWiki = new Node('/markdown.html?path=docs%2Freadme.md#%E5%BD%93%E5%89%8D%E6%A0%87%E9%A2%98');
    sameWiki.wiki = true;
    const image = new Node('/api/media?path=docs%2Fimage.png');
    image.image = true;
    const links = [new Node('slow.txt'), new Node('latest.txt'), crossWiki, sameWiki, image];
    const inlineImage = new Node();
    const body = new Node();
    body.querySelectorAll = (selector) => selector === 'a' ? links : selector === 'img.markdown-image-zoom' ? [inlineImage] : [];
    const nodes = new Map();
    const q = (selector) => { if (!nodes.has(selector)) nodes.set(selector, new Node()); return nodes.get(selector); };
    nodes.set('.reader-content .markdown-body', body);
    const navigations = [];
    let ready, finishSlow;
    const response = (data, status = 200) => ({ status, ok: status === 200, json: async () => data });
    const context = {
      URL, URLSearchParams, Set, console,
      document: { documentElement: { dataset: {} }, querySelector: q, querySelectorAll: () => [], addEventListener: (name, callback) => { if (name === 'DOMContentLoaded') ready = callback; }, createElement: () => new Node() },
      location: { href: 'http://localhost/markdown.html?path=docs/readme.md', hash: '', assign: (url) => navigations.push(url) },
      localStorage: { getItem: () => null },
      fetch: async (url) => {
        const parsed = new URL(url, 'http://localhost');
        const path = parsed.searchParams.get('path');
        if (path === 'docs/slow.txt') return new Promise((resolve) => { finishSlow = resolve; });
        if (parsed.pathname === '/api/preview') return response({ html: '', characters: 0, lines: 0 });
        return response({ preview: 'markdown', name: 'readme.md', path, size: 1, modified: '2026-01-01' });
      },
      addEventListener() {}, requestAnimationFrame() {},
    };
    context.window = context;
    vm.runInNewContext(fs.readFileSync(require.resolve('../web/markdown-images.js'), 'utf8'), context);
    vm.runInNewContext(fs.readFileSync(require.resolve('../web/markdown.js'), 'utf8'), context);
    await ready();
    assert.deepEqual(q('#reader').removed, ['role', 'aria-live']);
    assert.equal(crossWiki.href, '/markdown.html?path=vault%2F%E4%B8%AD%E6%96%87%20100%25.md#%E6%A0%87%E9%A2%98');
    assert.equal(sameWiki.href, '#%E5%BD%93%E5%89%8D%E6%A0%87%E9%A2%98');
    const pending = links[0].click();
    await links[1].click();
    finishSlow(response({}, staleStatus));
    await pending;
    assert.deepEqual(navigations, ['/?path=docs&file=docs%2Flatest.txt']);
    assert.equal(q('#reader-status').textContent, undefined);
    // Opening an image is also a newer action: a pending file link must not
    // navigate away from its modal or redirect the reader to login.
    for (const openImage of [() => image.click(), () => inlineImage.click(), () => inlineImage.events.keydown[0]({ key: 'Enter' })]) {
      const beforeImage = links[0].click();
      await openImage();
      finishSlow(response({}, staleStatus));
      await beforeImage;
      assert.deepEqual(navigations, ['/?path=docs&file=docs%2Flatest.txt']);
      assert.equal(q('#reader-status').textContent, undefined);
    }
  }
});
