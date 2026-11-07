/* Shared authenticated Markdown resources and accessible image viewing. */
(function (global) {
  'use strict';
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
  const mediaURL = (path) => `/api/media?${new URLSearchParams({ path })}`;
  function imageSource(reference, currentPath, resolved = false) {
    if (resolved) {
      try {
        const url = new URL(reference, 'http://reader.local');
        if (url.origin === 'http://reader.local' && url.pathname === '/api/media' && url.searchParams.has('path')) return url.pathname + url.search;
      } catch { /* Reject malformed server-marked references. */ }
      return '';
    }
    const result = resolveReference(reference, currentPath);
    return result.kind === 'local' ? mediaURL(result.path) : result.kind === 'external' ? result.url : '';
  }
  function isImagePath(path) { return /\.(?:png|jpe?g|gif|webp|svg|avif|bmp|ico|tiff?|apng)$/i.test(path); }
  let viewer;
  function createViewer() {
    const make = (tag, className, text) => {
      const node = document.createElement(tag); node.className = className;
      if (text) node.textContent = text;
      return node;
    };
    const dialog = make('dialog', 'image-viewer');
    dialog.setAttribute('aria-label', '图片预览');
    const toolbar = make('div', 'image-viewer-toolbar');
    const title = make('span', 'image-viewer-title');
    const controls = make('div', 'image-viewer-controls');
    const stage = make('div', 'image-viewer-stage');
    const image = make('img', 'image-viewer-image');
    image.draggable = false; image.referrerPolicy = 'no-referrer';
    const status = make('p', 'image-viewer-status'); status.setAttribute('role', 'status');
    let scale = 1, x = 0, y = 0, trigger, scrollX = 0, scrollY = 0, previousOverflow;
    const points = new Map();
    function render() {
      image.style.transform = `translate(${x}px, ${y}px) scale(${scale})`;
      reset.textContent = `${Math.round(scale * 100)}% · 复位`;
    }
    function zoom(value, center = { x: 0, y: 0 }) {
      const next = Math.min(8, Math.max(1, value));
      const ratio = next / scale;
      x = center.x - (center.x - x) * ratio; y = center.y - (center.y - y) * ratio;
      scale = next;
      if (scale === 1) x = y = 0;
      render();
    }
    function button(label, action, className = '') {
      const node = make('button', `image-viewer-button ${className}`, label); node.type = 'button';
      node.addEventListener('click', action); controls.append(node); return node;
    }
    button('−', () => zoom(scale / 1.4)).setAttribute('aria-label', '缩小图片');
    const reset = button('100% · 复位', () => { scale = 1; x = y = 0; render(); });
    button('+', () => zoom(scale * 1.4)).setAttribute('aria-label', '放大图片');
    const original = make('a', 'image-viewer-button', '打开原图'); original.target = '_blank'; original.rel = 'noopener noreferrer'; controls.append(original);
    const close = button('关闭', () => dialog.close(), 'image-viewer-close');
    toolbar.append(title, controls); stage.append(image, status); dialog.append(toolbar, stage); document.body.append(dialog);
    image.addEventListener('load', () => { status.textContent = ''; });
    image.addEventListener('error', () => { status.textContent = '图片加载失败，请检查文件是否存在或重新登录后重试。'; });
    dialog.addEventListener('close', () => {
      document.documentElement.style.overflow = previousOverflow;
      points.clear(); image.removeAttribute('src');
      global.scrollTo(scrollX, scrollY); if (trigger?.isConnected) trigger.focus({ preventScroll: true });
    });
    dialog.addEventListener('keydown', (event) => {
      if (['+', '=', '-', '0', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
        event.preventDefault();
        if (event.key === '+' || event.key === '=') zoom(scale * 1.4);
        else if (event.key === '-') zoom(scale / 1.4);
        else if (event.key === '0') { scale = 1; x = y = 0; render(); }
        else if (scale > 1) { x += event.key === 'ArrowLeft' ? 40 : event.key === 'ArrowRight' ? -40 : 0; y += event.key === 'ArrowUp' ? 40 : event.key === 'ArrowDown' ? -40 : 0; render(); }
      }
    });
    stage.addEventListener('wheel', (event) => { event.preventDefault(); zoom(scale * (event.deltaY < 0 ? 1.15 : 1 / 1.15), center(event)); }, { passive: false });
    function center(event) {
      const box = stage.getBoundingClientRect();
      return { x: event.clientX - box.left - box.width / 2, y: event.clientY - box.top - box.height / 2 };
    }
    function pair() {
      const [a, b] = [...points.values()];
      return { distance: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
    }
    stage.addEventListener('pointerdown', (event) => {
      if (event.button !== 0) return;
      points.set(event.pointerId, center(event)); stage.setPointerCapture(event.pointerId);
    });
    stage.addEventListener('pointermove', (event) => {
      if (!points.has(event.pointerId)) return;
      const before = points.size >= 2 ? pair() : points.get(event.pointerId);
      const point = center(event); points.set(event.pointerId, point);
      if (points.size >= 2) {
        const after = pair();
        if (before.distance > 0) zoom(scale * after.distance / before.distance, before);
        x += after.x - before.x; y += after.y - before.y;
      } else if (scale > 1) { x += point.x - before.x; y += point.y - before.y; }
      if (scale === 1) x = y = 0;
      render();
    });
    for (const name of ['pointerup', 'pointercancel', 'lostpointercapture']) stage.addEventListener(name, (event) => points.delete(event.pointerId));
    return {
      open(src, label, source) {
        trigger = source; scrollX = global.scrollX; scrollY = global.scrollY;
        previousOverflow = document.documentElement.style.overflow;
        scale = 1; x = y = 0; render(); title.textContent = label || '图片预览'; image.alt = label || '预览图片';
        status.textContent = '正在加载图片…'; original.href = src; image.src = src;
        dialog.showModal(); document.documentElement.style.overflow = 'hidden'; close.focus({ preventScroll: true });
      }
    };
  }
  function open(src, label, source) { (viewer ||= createViewer()).open(src, label, source); }
  function bind(body, currentPath) {
    if (!body) return;
    body.querySelectorAll('img').forEach((image) => {
      const src = imageSource(image.getAttribute('src') || '', currentPath, image.getAttribute('data-wikiimage') === 'true');
      image.loading = 'lazy'; image.decoding = 'async'; image.referrerPolicy = 'no-referrer';
      const fail = () => {
        const notice = document.createElement('span'); notice.className = 'reader-image-error';
        notice.textContent = `图片加载失败${image.alt ? `：${image.alt}` : ''}`; image.replaceWith(notice);
      };
      image.addEventListener('error', fail, { once: true });
      if (!src) { image.removeAttribute('src'); fail(); return; }
      image.src = src; image.classList.add('markdown-image-zoom'); image.tabIndex = 0;
      image.setAttribute('role', 'button'); image.setAttribute('aria-label', `查看大图${image.alt ? `：${image.alt}` : ''}`);
      const show = (event) => { event.preventDefault(); event.stopPropagation(); open(src, image.alt, image); };
      image.addEventListener('click', show);
      image.addEventListener('keydown', (event) => { if (event.key === 'Enter' || event.key === ' ') show(event); });
    });
    body.querySelectorAll('a').forEach((link) => {
      const marked = link.getAttribute('data-wikiimage') === 'true';
      const href = link.getAttribute('href') || '';
      const result = marked ? null : resolveReference(href, currentPath);
      if (!marked && !(result.kind === 'local' && isImagePath(result.path))) return;
      const src = imageSource(href, currentPath, marked);
      if (!src) return;
      link.href = src; link.setAttribute('data-image-preview', 'true');
      link.addEventListener('click', (event) => { if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return; event.preventDefault(); open(src, link.textContent, link); });
    });
  }
  const api = { resolveReference, imageSource, isImagePath, bind };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  global.MarkdownImages = api;
})(typeof window === 'undefined' ? globalThis : window);
