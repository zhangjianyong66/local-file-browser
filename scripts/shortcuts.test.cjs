const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const test = require('node:test');
const source = fs.readFileSync('web/shortcuts.js', 'utf8');

function harness() {
  const nodes = new Map(), pending = [], events = {}, lists = [node(), node()], manages = [node()];
  const decode = (value) => value.replace(/&quot;/g, '"').replace(/&amp;/g, '&');
  function node() {
    return {innerHTML: '', textContent: '', dataset: {}, attrs: {}, open: false,
      addEventListener(type, callback) { this[type] = callback; },
      setAttribute(key, value) { this.attrs[key] = value; }, getAttribute(key) { return this.attrs[key]; },
      focus() {}, showModal() { this.open = true; }, close() { this.open = false; },
      querySelector() { return null; }, querySelectorAll() { return []; },
    };
  }
  function q(selector) { if (!nodes.has(selector)) nodes.set(selector, node()); return nodes.get(selector); }
  let forms = [];
  Object.defineProperty(q('#shortcuts-editor'), 'innerHTML', {
    get() { return this.html; },
    set(html) {
      this.html = html;
      forms = [...html.matchAll(/<form[^>]*data-shortcut-path="([^"]*)"[\s\S]*?<\/form>/g)].map(([markup, path]) => {
        const form = node(), input = node(), up = node(), down = node(), remove = node();
        form.dataset.shortcutPath = decode(path);
        input.value = decode(markup.match(/value="([^"]*)"/)[1]);
        input.setCustomValidity = (value) => { input.validity = value; };
        up.dataset.move = 'up'; down.dataset.move = 'down';
        form.querySelector = (selector) => ({input, '[data-remove]': remove, '[data-move="up"]': up, '[data-move="down"]': down})[selector];
        form.querySelectorAll = (selector) => selector === '[data-move]' ? [up, down] : [];
        return form;
      });
    },
  });
  q('#shortcuts-editor').querySelectorAll = (selector) => selector === 'form' ? forms : [];
  const window = {addEventListener(type, listener) { events[type] = listener; }};
  const location = {assign(value) { this.redirect = value; }};
  const document = {querySelector: q, querySelectorAll(selector) {
    return selector === '[data-shortcut-list]' ? lists : selector === '[data-shortcut-manage]' ? manages : [];
  }};
  vm.runInNewContext(source, {window, document, location, fetch: (url, options) => new Promise((resolve) => pending.push({url, options, resolve}))});
  const controller = window.createShortcuts({navigate() {}, directoryURL: (path) => `/?${new URLSearchParams({path})}`, loginURL: () => '/login', esc: (value) => String(value).replace(/[&"<>]/g, (char) => ({'&': '&amp;', '"': '&quot;', '<': '&lt;', '>': '&gt;'}[char]))});
  return {q, lists, manages, pending, events, controller, location, forms: () => forms,
    async respond(index, data, status = 200) {
      pending[index].resolve({status, ok: status === 200, json: async () => data});
      await new Promise(setImmediate);
    },
  };
}
const snapshot = (revision = 0, name = '目录') => ({revision, entries: [{path: '中文 #%', name}]});

test('current directory is disabled until loaded and writes only on server acknowledgement', async () => {
  const h = harness();
  h.controller.setDirectory('docs', 'ready');
  assert.equal(h.q('#shortcut-current').disabled, true);
  await h.respond(0, {revision: 0, entries: []});
  h.q('#shortcut-current').click();
  assert.deepEqual(JSON.parse(h.pending[1].options.body), {revision: 0, action: 'add', path: 'docs'});
  assert.equal(h.q('#shortcut-current').getAttribute('aria-pressed'), 'false');
  assert.equal(h.q('#shortcut-current').disabled, true);
  await h.respond(1, {revision: 1, entries: [{path: 'docs', name: 'docs'}]});
  assert.equal(h.q('#shortcut-current').getAttribute('aria-pressed'), 'true');
});

test('old reads and old authentication failures cannot overwrite a newer mutation', async () => {
  const h = harness();
  await h.respond(0, snapshot());
  h.events.focus();
  h.controller.setDirectory('中文 #%', 'ready');
  h.q('#shortcut-current').click();
  await h.respond(2, {revision: 1, entries: []});
  await h.respond(1, {}, 401);
  assert.equal(h.location.redirect, undefined);
  assert.match(h.lists[0].innerHTML, /暂无收藏/);
});

test('rename conflict refreshes revision while preserving the unsaved draft', async () => {
  const h = harness();
  await h.respond(0, snapshot());
  h.manages[0].click();
  await h.respond(1, snapshot());
  let form = h.forms()[0], input = form.querySelector('input');
  input.value = '我的草稿'; input.input();
  form.submit({preventDefault() {}});
  await h.respond(2, {error: 'conflict'}, 409);
  assert.equal(h.pending.length, 4, 'conflict must fetch despite dirty manager inputs');
  await h.respond(3, snapshot(2, '另一台设备'));
  form = h.forms()[0];
  assert.equal(form.querySelector('input').value, '我的草稿');
  form.submit({preventDefault() {}});
  assert.equal(JSON.parse(h.pending[4].options.body).revision, 2);
  await h.respond(4, snapshot(3, '我的草稿'));
  assert.match(h.lists[0].innerHTML, /我的草稿/);
});

test('background focus does not discard an editing draft and Unicode length matches the API', async () => {
  const h = harness();
  await h.respond(0, snapshot());
  h.manages[0].click(); await h.respond(1, snapshot());
  const input = h.forms()[0].querySelector('input');
  input.value = '😀'.repeat(200); input.input();
  assert.equal(input.validity, '');
  assert.equal(input.maxLength, 400);
  input.value += '文'; input.input();
  assert.match(input.validity, /200/);
  h.events.focus();
  assert.equal(h.pending.length, 2);
});

test('errors are visible and dynamic names and paths are escaped', async () => {
  const h = harness();
  await h.respond(0, snapshot(0, '<img src=x onerror=alert(1)>'));
  assert.match(h.lists[0].innerHTML, /&lt;img/);
  assert.doesNotMatch(h.lists[0].innerHTML, /<img/);
  h.controller.setDirectory('中文 #%', 'ready'); h.q('#shortcut-current').click();
  await h.respond(1, {error: '磁盘不可写'}, 500);
  assert.match(h.lists[0].innerHTML, /磁盘不可写/);
  assert.match(h.q('#message').textContent, /保存失败：磁盘不可写/);
  assert.match(h.q('#message').className, /is-error/);
  assert.equal(h.q('#shortcut-current').getAttribute('aria-pressed'), 'true');
});

test('main-page revision conflicts stay visible after refreshing the shared list', async () => {
  const h = harness();
  await h.respond(0, snapshot());
  h.controller.setDirectory('中文 #%', 'ready'); h.q('#shortcut-current').click();
  await h.respond(1, {error: 'conflict'}, 409);
  await h.respond(2, snapshot(1, '其他设备'));
  assert.match(h.q('#message').textContent, /请重试本次操作/);
  assert.match(h.q('#message').className, /is-error/);
});

test('an open manager refreshes pristine fields and offers a visible retry on read errors', async () => {
  const h = harness();
  await h.respond(0, snapshot());
  h.manages[0].click(); await h.respond(1, snapshot());
  h.events.focus(); await h.respond(2, snapshot(1, '新的名称'));
  assert.equal(h.forms()[0].querySelector('input').value, '新的名称');
  h.events.focus(); await h.respond(3, {error: '暂时无法读取'}, 500);
  assert.equal(h.q('#shortcuts-retry').hidden, false);
  assert.match(h.q('#shortcuts-message').textContent, /暂时无法读取/);
  h.q('#shortcuts-retry').click(); await h.respond(4, snapshot(2, '重试成功'));
  assert.equal(h.q('#shortcuts-retry').hidden, true);
  assert.equal(h.forms()[0].querySelector('input').value, '重试成功');
});
