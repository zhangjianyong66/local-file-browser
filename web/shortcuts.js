(function (global) {
  'use strict';
  global.createShortcuts = function ({navigate, directoryURL, loginURL, esc}) {
    const q = (selector) => document.querySelector(selector);
    const all = (selector) => document.querySelectorAll(selector);
    const symbol = (name) => `<i data-lucide="${name}" aria-hidden="true"></i>`;
    const icons = () => global.lucide?.createIcons();
    let snapshot = null, error = '', busy = false, sequence = 0;
    let directory = '', ready = false, failed = false, returnFocus;
    const drafts = new Map();
    const mobile = q('#shortcuts-mobile'), manager = q('#shortcuts-manager');
    const has = (path) => Boolean(snapshot?.entries.some((entry) => entry.path === path));
    function message(text, isError = false) {
      q('#shortcuts-message').textContent = text;
      if (!manager.open) {
        q('#message').textContent = text;
        q('#message').className = `message${isError ? ' is-error' : ''}`;
      }
    }
    async function request(options, valid) {
      const response = await fetch('/api/shortcuts', options);
      if (response.status === 401 && valid()) location.assign(loginURL());
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        const failure = new Error(data.error || '快捷路径请求失败，请重试。');
        failure.status = response.status;
        throw failure;
      }
      if (!Number.isSafeInteger(data.revision) || !Array.isArray(data.entries) || data.entries.some((entry) => typeof entry.path !== 'string' || typeof entry.name !== 'string')) throw new Error('快捷路径数据无效，请重试。');
      return data;
    }
    function updateButtons() {
      q('#shortcuts-retry').hidden = !error;
      q('#shortcuts-retry').disabled = busy;
      const current = q('#shortcut-current');
      current.disabled = !ready || !snapshot || busy || Boolean(error);
      current.setAttribute('aria-pressed', String(has(directory)));
      current.title = current.getAttribute('aria-pressed') === 'true' ? '取消收藏当前目录' : '收藏当前目录';
      current.setAttribute('aria-label', current.title);
      all('[data-shortcut-add]').forEach((button) => {
        button.disabled = !snapshot || busy || Boolean(error);
        button.setAttribute('aria-pressed', String(has(button.dataset.shortcutAdd)));
        button.title = has(button.dataset.shortcutAdd) ? '取消收藏目录' : '收藏目录';
        button.setAttribute('aria-label', `${button.title} ${button.dataset.shortcutAdd}`);
      });
      const failedActions = q('#shortcut-failed-actions');
      if (failedActions) {
        failedActions.innerHTML = failed && has(directory) ? `<button class="button button-secondary" type="button" id="shortcut-remove-failed" ${busy ? 'disabled' : ''}>移除收藏</button>` : '';
        q('#shortcut-remove-failed')?.addEventListener('click', () => mutate('remove', directory));
      }
    }
    function renderEditor() {
      const editor = q('#shortcuts-editor');
      if (!snapshot) { editor.innerHTML = ''; return; }
      editor.innerHTML = snapshot.entries.length ? snapshot.entries.map((entry, index) => `<form class="shortcut-edit" data-shortcut-path="${esc(entry.path)}"><label><span class="sr-only">收藏名称 ${esc(entry.name)}</span><input name="name" aria-label="收藏名称 ${esc(entry.name)}" maxlength="120" required value="${esc(drafts.get(entry.path) ?? entry.name)}" ${busy ? 'disabled' : ''}></label><span class="shortcut-path">${esc(entry.path || '根目录')}</span><div class="shortcut-actions"><button class="button button-secondary shortcut-icon" type="submit" title="保存名称" aria-label="保存 ${esc(entry.name)} 的名称" ${busy ? 'disabled' : ''}>${symbol('check')}</button><button class="button button-ghost shortcut-icon" type="button" data-move="up" title="上移" aria-label="上移 ${esc(entry.name)}" ${busy || index === 0 ? 'disabled' : ''}>${symbol('arrow-up')}</button><button class="button button-ghost shortcut-icon" type="button" data-move="down" title="下移" aria-label="下移 ${esc(entry.name)}" ${busy || index === snapshot.entries.length - 1 ? 'disabled' : ''}>${symbol('arrow-down')}</button><button class="button button-ghost shortcut-icon shortcut-remove" type="button" data-remove title="移除收藏" aria-label="移除 ${esc(entry.name)}" ${busy ? 'disabled' : ''}>${symbol('trash-2')}</button></div></form>`).join('') : '<p class="shortcut-empty">暂无收藏</p>';
      editor.querySelectorAll('form').forEach((form) => {
        const path = form.dataset.shortcutPath, input = form.querySelector('input');
        input.maxLength = 400;
        input.addEventListener('input', () => {
          drafts.set(path, input.value);
          input.setCustomValidity([...input.value.trim()].length > 200 ? '名称不能超过 200 个字符。' : '');
        });
        form.addEventListener('submit', (event) => { event.preventDefault(); mutate('rename', path, {name: input.value.trim()}); });
        form.querySelector('[data-remove]').addEventListener('click', () => mutate('remove', path));
        form.querySelectorAll('[data-move]').forEach((button) => button.addEventListener('click', () => mutate('move', path, {direction: button.dataset.move})));
      });
      icons();
    }
    function render() {
      all('[data-shortcut-list]').forEach((list) => {
        if (error) list.innerHTML = `<div class="shortcut-empty is-error">${esc(error)}<button class="button button-secondary" type="button" data-shortcut-retry>重试</button></div>`;
        else if (!snapshot) list.innerHTML = '<p class="shortcut-empty" role="status">正在读取…</p>';
        else list.innerHTML = snapshot.entries.length ? snapshot.entries.map((entry) => `<a class="shortcut-link" href="${esc(directoryURL(entry.path))}" data-shortcut-path="${esc(entry.path)}" ${ready && entry.path === directory ? 'aria-current="page"' : ''}>${symbol('folder')}<span><strong>${esc(entry.name)}</strong><span class="shortcut-path">${esc(entry.path || '根目录')}</span></span></a>`).join('') : '<p class="shortcut-empty">暂无收藏</p>';
        list.querySelectorAll('[data-shortcut-path]').forEach((link) => link.addEventListener('click', (event) => {
          if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
          event.preventDefault(); close(mobile); navigate(link.dataset.shortcutPath);
        }));
        list.querySelector('[data-shortcut-retry]')?.addEventListener('click', () => refresh());
      });
      updateButtons();
      icons();
    }
    async function refresh({editor = false, force = false} = {}) {
      if (busy || (manager.open && drafts.size && !editor && !force)) return;
      const version = ++sequence;
      try {
        const data = await request({cache: 'no-store'}, () => version === sequence);
        if (version !== sequence) return;
        snapshot = data; error = '';
        if (editor) message('');
        if (editor || (manager.open && !drafts.size)) renderEditor();
      } catch (failure) {
        if (version !== sequence) return;
        error = failure.message;
        if (manager.open) message(error, true);
      }
      render();
    }
    async function mutate(action, path, extra = {}) {
      if (busy || !snapshot) return;
      busy = true;
      const version = ++sequence;
      const active = document.activeElement;
      const focusPath = active?.closest?.('[data-shortcut-path]')?.dataset.shortcutPath;
      const focusName = active?.getAttribute?.('data-move');
      message('正在保存…'); updateButtons(); renderEditor();
      let conflict = false;
      try {
        const data = await request({method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({revision: snapshot.revision, action, path, ...extra})}, () => version === sequence);
        if (version !== sequence) return;
        snapshot = data; error = '';
        if (action === 'rename' || action === 'remove') drafts.delete(path);
        message('已保存');
      } catch (failure) {
        if (version !== sequence) return;
        conflict = failure.status === 409;
        error = conflict ? '' : failure.message;
        message(conflict ? '收藏已在其他设备更新，正在刷新，请重试本次操作。' : `保存失败：${failure.message}`, true);
      } finally {
        busy = false; render(); renderEditor();
      }
      if (conflict) { await refresh({force: true}); message(error ? `刷新失败：${error}` : '收藏已在其他设备更新，请重试本次操作。', true); renderEditor(); }
      if (manager.open && focusPath !== undefined) {
        const form = [...q('#shortcuts-editor').querySelectorAll('form')].find((item) => item.dataset.shortcutPath === focusPath);
        (focusName ? form?.querySelector(`[data-move="${focusName}"]`) : form?.querySelector('input'))?.focus();
      }
    }
    function toggle(path) { return mutate(has(path) ? 'remove' : 'add', path); }
    function close(dialog) { if (dialog.open) dialog.close(); }
    function open(dialog, trigger) {
      returnFocus = trigger;
      dialog.showModal();
    }
    all('[data-shortcut-close]').forEach((button) => button.addEventListener('click', () => close(button.closest('dialog'))));
    [mobile, manager].forEach((dialog) => dialog.addEventListener('close', () => returnFocus?.focus()));
    q('#shortcuts-toggle').addEventListener('click', () => { open(mobile, q('#shortcuts-toggle')); refresh(); });
    all('[data-shortcut-manage]').forEach((button) => button.addEventListener('click', () => {
      const trigger = mobile.open ? q('#shortcuts-toggle') : button;
      close(mobile); drafts.clear(); open(manager, trigger); message('正在读取…'); renderEditor(); refresh({editor: true});
    }));
    q('#shortcut-current').addEventListener('click', () => { if (ready) toggle(directory); });
    q('#shortcuts-retry').addEventListener('click', () => refresh({editor: true, force: true}));
    global.addEventListener('focus', () => refresh());
    render(); refresh();
    return {
      setDirectory(path, state) { directory = path; ready = state === 'ready'; failed = state === 'failed'; render(); },
      bindListing() {
        all('[data-shortcut-add]').forEach((button) => button.addEventListener('click', () => toggle(button.dataset.shortcutAdd)));
        updateButtons(); icons();
      },
    };
  };
})(window);
