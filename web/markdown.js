/* Reader helpers are also loaded by the Node behavior tests. */
(function (global) {
  'use strict';
  const preferenceKey = 'file-browser-reader';
  function preferences(value) {
    return { theme: ['light', 'dark', 'system'].includes(value?.theme) ? value.theme : 'system', size: ['small', 'medium', 'large'].includes(value?.size) ? value.size : 'medium' };
  }
  function pageURL(page, path, hash = '') {
    return `${page}?${new URLSearchParams({ path })}${hash}`;
  }
  function resolveReference(reference, currentPath) {
    const raw = reference.trim();
    if (!raw) return { kind: 'invalid' };
    if (raw.startsWith('#')) return { kind: 'anchor', hash: raw };
    if (/^https?:\/\//i.test(raw) || raw.startsWith('//')) return { kind: 'external', url: raw };
    if (/^[a-z][a-z\d+.-]*:/i.test(raw) || raw.includes('\\') || /[\u0000-\u001f]/.test(raw)) return { kind: 'invalid' };
    const hashIndex = raw.indexOf('#');
    const hash = hashIndex < 0 ? '' : raw.slice(hashIndex);
    const resource = (hashIndex < 0 ? raw : raw.slice(0, hashIndex)).split('?')[0];
    if (!resource) return { kind: 'anchor', hash };
    const parts = resource.startsWith('/') ? [] : currentPath.split('/').slice(0, -1);
    try {
      for (const encoded of resource.split('/')) {
        const part = decodeURIComponent(encoded);
        if (!part || part === '.') continue;
        if (part.includes('/') || part.includes('\\') || /[\u0000-\u001f]/.test(part)) return { kind: 'invalid' };
        if (part === '..') { if (!parts.length) return { kind: 'invalid' }; parts.pop(); }
        else parts.push(part);
      }
    } catch { return { kind: 'invalid' }; }
    return { kind: 'local', path: parts.join('/'), hash };
  }
  function headingID(text, used) {
    const base = text.trim().toLowerCase().replace(/[^\p{L}\p{N}\p{M}_\s-]/gu, '').replace(/\s/g, '-') || 'section';
    let id = base, suffix = 1;
    while (used.has(id)) id = `${base}-${suffix++}`;
    used.add(id);
    return id;
  }
  function filePreviewURL(path, hash = '') {
    const query = new URLSearchParams({ path: path.split('/').slice(0, -1).join('/'), file: path });
    return `/?${query}${hash}`;
  }
  if (typeof module !== 'undefined' && module.exports) module.exports = { preferences, resolveReference, headingID, pageURL, filePreviewURL };
  if (typeof document === 'undefined') return;

  let settings;
  try { settings = preferences(JSON.parse(localStorage.getItem(preferenceKey))); } catch { settings = preferences(); }
  function applyPreferences() {
    document.documentElement.dataset.readerTheme = settings.theme;
    document.documentElement.dataset.readerSize = settings.size;
  }
  applyPreferences();
  document.addEventListener('DOMContentLoaded', start);

  async function start() {
    const q = (selector) => document.querySelector(selector);
    const reader = q('#reader');
    const path = new URL(location.href).searchParams.get('path') || '';
    const esc = (value) => String(value).replace(/[&<>"']/g, (char) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
    const icon = (name) => `<i data-lucide="${name}" aria-hidden="true"></i>`;
    const bytes = (size) => size < 1024 ? `${size} B` : size < 1048576 ? `${(size / 1024).toFixed(1)} KB` : `${(size / 1048576).toFixed(1)} MB`;
    let linkRequest = 0;
    async function api(url, isCurrent = () => true) {
      const response = await fetch(url);
      if (!isCurrent()) throw new Error('请求已被新的导航替代');
      if (response.status === 401) { location.assign('/login.html'); throw new Error('登录已过期'); }
      const data = await response.json().catch(() => ({}));
      if (!isCurrent()) throw new Error('请求已被新的导航替代');
      if (!response.ok) { const error = new Error(data.error || '请求失败，请稍后重试。'); error.status = response.status; throw error; }
      return data;
    }
    function message(text, error = false) {
      q('#reader-status').textContent = text;
      q('#reader-status').classList.toggle('is-error', error);
    }
    function jumpToHash() {
      if (!location.hash) return;
      try {
        const id = decodeURIComponent(location.hash.slice(1));
        const headings = [...q('.reader-content .markdown-body').querySelectorAll('h1,h2,h3,h4,h5,h6')];
        // A note title can collide with a reader control id (for example
        // "Reader Body"). Prefer article headings, including their unique id.
        const heading = headings.find((node) => node.id === id) || headings.find((node) => headingID(node.textContent, new Set()) === id);
        (heading || document.getElementById(id))?.scrollIntoView();
      } catch { /* Malformed hashes do not prevent reading. */ }
    }
    try {
      const info = await api(pageURL('/api/info', path));
      if (info.preview !== 'markdown') throw new Error('该文件不是可预览的 Markdown 文件。');
      const preview = await api(pageURL('/api/preview', path));
      if (preview.truncated) throw new Error('文件超过 5 MiB，请下载查看完整内容。');
      reader.className = '';
      reader.removeAttribute('role');
      reader.removeAttribute('aria-live');
      reader.innerHTML = `<header class="reader-header"><div class="reader-heading"><span class="reader-file-label">MARKDOWN</span><h1 class="reader-title">${esc(info.name)}</h1></div><div class="reader-actions"><a class="reader-icon-button" title="下载文件" aria-label="下载文件" href="${esc(pageURL('/api/download', path))}">${icon('download')}</a><button class="reader-icon-button" id="close-reader" title="关闭窗口" aria-label="关闭窗口" type="button">${icon('x')}</button></div></header>
        <div class="reader-toolbar"><button id="toc-toggle" class="reader-icon-button reader-toc-toggle" title="章节目录" aria-label="章节目录" aria-controls="reader-toc" aria-expanded="false" type="button">${icon('list')}</button><details class="reader-info"><summary>文件信息</summary><dl><div><dt>路径</dt><dd>${esc(info.path)}</dd></div><div><dt>大小</dt><dd>${bytes(info.size)}</dd></div><div><dt>修改时间</dt><dd>${esc(new Date(info.modified).toLocaleString('zh-CN'))}</dd></div><div><dt>字符 / 行数</dt><dd>${Number(preview.characters).toLocaleString()} / ${Number(preview.lines).toLocaleString()}</dd></div></dl></details><div class="reader-preferences"><label><span class="sr-only">主题</span><select id="reader-theme" aria-label="主题"><option value="system">跟随系统</option><option value="light">浅色</option><option value="dark">深色</option></select></label><label><span class="sr-only">字号</span><select id="reader-size" aria-label="字号"><option value="small">小字号</option><option value="medium">标准字号</option><option value="large">大字号</option></select></label></div></div>
        <div class="reader-layout"><nav id="reader-toc" class="reader-toc" aria-label="章节目录"><div class="reader-toc-label">目录</div><div id="toc-links"></div></nav><article id="reader-body" class="reader-content" tabindex="-1"><div class="markdown-body">${preview.html}</div></article></div><p id="reader-status" class="reader-status" role="status" aria-live="polite"></p><button id="reader-top" class="reader-icon-button reader-top" title="回到顶部" aria-label="回到顶部" type="button">${icon('arrow-up')}</button>`;
      document.title = `${info.name} · Markdown 阅读`;
      q('#close-reader').addEventListener('click', () => { window.close(); setTimeout(() => { if (!window.closed) location.assign('/'); }, 100); });
      q('#reader-top').addEventListener('click', () => { window.scrollTo({ top: 0 }); q('.reader-title').setAttribute('tabindex', '-1'); q('.reader-title').focus({ preventScroll: true }); });
      for (const key of ['theme', 'size']) {
        const select = q(`#reader-${key}`);
        select.value = settings[key];
        select.addEventListener('change', () => {
          settings[key] = select.value; applyPreferences();
          try { localStorage.setItem(preferenceKey, JSON.stringify(settings)); } catch { message('当前浏览器无法保存阅读设置，本次设置仍已生效。'); }
        });
      }

      const body = q('.reader-content .markdown-body');
      const headings = [...body.querySelectorAll('h1,h2,h3,h4,h5,h6')];
      const used = new Set([...document.querySelectorAll('[id]')].map((node) => node.id));
      headings.forEach((heading) => { if (!heading.id) heading.id = headingID(heading.textContent, used); heading.tabIndex = -1; });
      const links = q('#toc-links');
      const minimumLevel = Math.min(...headings.map((heading) => Number(heading.tagName[1])));
      if (!headings.length) links.textContent = '本文没有章节标题';
      headings.forEach((heading) => {
        const link = document.createElement('a');
        link.href = `#${encodeURIComponent(heading.id)}`;
        link.textContent = heading.textContent;
        link.style.setProperty('--toc-depth', Math.min(3, Number(heading.tagName[1]) - minimumLevel));
        link.addEventListener('click', () => { q('#reader-toc').classList.remove('is-open'); q('#toc-toggle').setAttribute('aria-expanded', 'false'); heading.focus({ preventScroll: true }); });
        links.append(link);
      });
      q('#toc-toggle').addEventListener('click', () => {
        const open = q('#reader-toc').classList.toggle('is-open'); q('#toc-toggle').setAttribute('aria-expanded', String(open));
      });
      q('#reader-toc').addEventListener('keydown', (event) => { if (event.key === 'Escape') { q('#reader-toc').classList.remove('is-open'); q('#toc-toggle').setAttribute('aria-expanded', 'false'); q('#toc-toggle').focus(); } });
      let ticking = false;
      function updateSection() {
        let active = headings[0];
        for (const heading of headings) { if (heading.getBoundingClientRect().top <= 120) active = heading; else break; }
        [...links.querySelectorAll('a')].forEach((link, index) => { if (headings[index] === active) link.setAttribute('aria-current', 'location'); else link.removeAttribute('aria-current'); });
        q('#reader-top').classList.toggle('is-visible', window.scrollY > 400);
        ticking = false;
      }
      window.addEventListener('scroll', () => { if (!ticking) { ticking = true; requestAnimationFrame(updateSection); } }, { passive: true });
      window.addEventListener('hashchange', jumpToHash);

      body.querySelectorAll('table').forEach((table) => {
        const wrapper = document.createElement('div'); wrapper.className = 'reader-table'; wrapper.tabIndex = 0; wrapper.setAttribute('role', 'region'); wrapper.setAttribute('aria-label', '表格'); table.replaceWith(wrapper); wrapper.append(table);
      });
      body.querySelectorAll('pre').forEach((pre) => {
        const code = pre.querySelector('code'); if (!code) return;
        const text = code.textContent;
        const language = [...code.classList].find((name) => name.startsWith('language-'))?.slice(9);
        if (language && global.hljs?.getLanguage(language) && text.length <= 100000) global.hljs.highlightElement(code);
        const wrapper = document.createElement('div'); wrapper.className = 'reader-code'; pre.replaceWith(wrapper);
        const bar = document.createElement('div'); bar.className = 'reader-code-bar';
        const label = document.createElement('span'); label.textContent = language || '纯文本';
        const copy = document.createElement('button'); copy.type = 'button'; copy.className = 'reader-icon-button'; copy.title = '复制代码'; copy.setAttribute('aria-label', '复制代码'); copy.innerHTML = icon('copy');
        copy.addEventListener('click', async () => {
          try { if (!navigator.clipboard?.writeText) throw new Error(); await navigator.clipboard.writeText(text); message('代码已复制。'); copy.title = '已复制'; }
          catch { message('复制失败，请选中代码手动复制。', true); }
        });
        bar.append(label, copy); wrapper.append(bar, pre); pre.tabIndex = 0;
      });
      body.querySelectorAll('img').forEach((image) => {
        const result = resolveReference(image.getAttribute('src') || '', path);
        image.loading = 'lazy'; image.decoding = 'async'; image.referrerPolicy = 'no-referrer';
        image.addEventListener('error', () => {
          const notice = document.createElement('span'); notice.className = 'reader-image-error'; notice.textContent = `图片加载失败${image.alt ? `：${image.alt}` : ''}`; image.replaceWith(notice);
        }, { once: true });
        if (result.kind === 'local') image.src = pageURL('/api/media', result.path);
        else if (result.kind !== 'external') { image.removeAttribute('src'); image.dispatchEvent(new Event('error')); }
      });
      body.querySelectorAll('a').forEach((link) => {
        link.addEventListener('click', () => { ++linkRequest; });
        // Wiki links already carry a root-bound reader URL from the server.
        // Resolving them again would treat markdown.html as a note filename.
        if (link.getAttribute('data-wikilink') === 'true') {
          const destination = new URL(link.getAttribute('href'), location.href);
          if (destination.pathname === '/markdown.html' && destination.searchParams.get('path') === path) link.href = destination.hash || '#';
          return;
        }
        const result = resolveReference(link.getAttribute('href') || '', path);
        if (result.kind === 'external') { link.target = '_blank'; link.rel = 'noopener noreferrer'; return; }
        if (result.kind === 'anchor') return;
        if (result.kind === 'invalid') { link.removeAttribute('href'); link.setAttribute('aria-disabled', 'true'); link.title = '无法访问此链接'; return; }
        if (/\.md$/i.test(result.path)) { link.href = pageURL('/markdown.html', result.path, result.hash); return; }
        link.href = pageURL('/', result.path);
        link.addEventListener('click', async (event) => {
          event.preventDefault();
          const request = linkRequest;
          const isCurrent = () => request === linkRequest;
          try {
            try { await api(pageURL('/api/info', result.path), isCurrent); }
            catch (error) { if (error.status !== 400) throw error; await api(pageURL('/api/list', result.path), isCurrent); if (isCurrent()) location.assign(pageURL('/', result.path)); return; }
            if (!isCurrent()) return;
            if (/\.html?$/i.test(result.path)) location.assign(pageURL('/html.html', result.path, result.hash));
            else location.assign(filePreviewURL(result.path, result.hash));
          } catch (error) { if (isCurrent()) message(`无法打开链接：${error.message}`, true); }
        });
      });
      global.lucide?.createIcons();
      requestAnimationFrame(() => { jumpToHash(); updateSection(); });
    } catch (error) {
      reader.className = 'error-state'; reader.innerHTML = `<strong>Markdown 加载失败</strong><span>${esc(error.message)}</span><div class="reader-error-actions"><a class="button button-secondary" href="${esc(pageURL('/api/download', path))}">下载文件</a><a class="button button-secondary" href="/">返回文件浏览器</a></div>`;
    }
  }
})(typeof window === 'undefined' ? globalThis : window);
