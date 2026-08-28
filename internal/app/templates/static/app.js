// config-editor frontend
// Vanilla JS, ES2017+ (no transpile), bundled via go:embed.
(function () {
  'use strict';

  // ============== State ==============
  const state = {
    csrf: getCookie('csrf'),
    isAdmin: document.documentElement.dataset.isAdmin === 'true',
    tabs: new Map(),        // path -> tab object
    activePath: null,
    clipboard: null,
    treeExpanded: new Set(),
    search: { results: null, query: '', totalMatches: 0 },
    editor: null,
    saving: false,
    favorites: new Set(),
    recent: [],
    theme: 'dark',
  };

  // ============== Utilities ==============
  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.from((root || document).querySelectorAll(sel)); }
  function el(tag, attrs, ...children) {
    const e = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (k === 'class') e.className = v;
        else if (k === 'text') e.textContent = v;
        else if (k === 'html') e.innerHTML = v;
        else if (k.startsWith('on') && typeof v === 'function') e.addEventListener(k.slice(2), v);
        else if (k === 'dataset') Object.assign(e.dataset, v);
        else if (v !== null && v !== undefined) e.setAttribute(k, v);
      }
    }
    for (const c of children) {
      if (c == null) continue;
      e.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
    }
    return e;
  }
  function getCookie(name) {
    const m = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
    return m ? decodeURIComponent(m[1]) : '';
  }
  function basename(p) { const i = p.lastIndexOf('/'); return i >= 0 ? p.slice(i + 1) : p; }
  function dirname(p) { const i = p.lastIndexOf('/'); return i >= 0 ? p.slice(0, i) : ''; }
  function modeForFile(name) {
    const ext = (name.split('.').pop() || '').toLowerCase();
    const map = { yaml: 'yaml', yml: 'yaml', json: 'javascript', conf: 'yaml', cfg: 'yaml' };
    return map[ext] || 'yaml';
  }
  function formatBytes(n) {
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    return (n / (1024 * 1024)).toFixed(1) + ' MB';
  }
  function relativeTime(unix) {
    const d = new Date(unix * 1000);
    const diff = (Date.now() - d.getTime()) / 1000;
    if (diff < 60) return 'just now';
    if (diff < 3600) return Math.floor(diff / 60) + 'm ago';
    if (diff < 86400) return Math.floor(diff / 3600) + 'h ago';
    if (diff < 86400 * 30) return Math.floor(diff / 86400) + 'd ago';
    return d.toLocaleDateString();
  }
  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }
  // detectIndent inspects the leading whitespace of the first ~200 non-blank
  // lines and returns the dominant style. Falls back to {tabs:false, size:2}.
  function detectIndent(text) {
    const lines = text.split('\n').slice(0, 200);
    let tabLines = 0;
    const spaceWidths = {};
    for (const ln of lines) {
      const m = ln.match(/^([ \t]+)/);
      if (!m) continue;
      const lead = m[1];
      if (lead.startsWith('\t')) { tabLines++; continue; }
      // Only count "reasonable" widths to avoid one-off oddities.
      if (/^[ ]+$/.test(lead)) {
        spaceWidths[lead.length] = (spaceWidths[lead.length] || 0) + 1;
      }
    }
    const topSpace = Object.entries(spaceWidths).sort((a, b) => b[1] - a[1])[0];
    const topCount = topSpace ? topSpace[1] : 0;
    // Prefer spaces when there's any meaningful space-indented content.
    if (topCount > tabLines && topSpace) {
      // Snap to a common width (2, 4, 8) when within one of the detected size.
      const w = parseInt(topSpace[0], 10);
      let size = w;
      for (const c of [2, 4, 8]) if (Math.abs(w - c) <= 1) size = c;
      return { tabs: false, size: Math.max(2, size) };
    }
    if (tabLines > 0) return { tabs: true, size: 4 };
    return { tabs: false, size: 2 };
  }
  function describeIndent(style) {
    return style.tabs ? '制表符' : ('空格: ' + style.size);
  }

  function readLocalJSON(key, fallback) {
    try {
      const value = JSON.parse(localStorage.getItem(key));
      return value == null ? fallback : value;
    } catch { return fallback; }
  }

  function loadPreferences() {
    state.favorites = new Set(readLocalJSON('ce:favorites', []));
    state.recent = readLocalJSON('ce:recent', []).filter(x => x && x.path).slice(0, 12);
    state.theme = localStorage.getItem('ce:theme') === 'light' ? 'light' : 'dark';
    document.documentElement.dataset.theme = state.theme;
    // Merge server-side prefs (win for favorites; recents merged by time).
    syncPrefsFromServer();
  }

  function savePreferences() {
    localStorage.setItem('ce:favorites', JSON.stringify(Array.from(state.favorites)));
    localStorage.setItem('ce:recent', JSON.stringify(state.recent));
    schedulePrefsPush();
  }

  // ---- Server-side prefs sync (debounced push, one-shot merge on load) ----
  let prefsPushTimer = null;
  function schedulePrefsPush() {
    if (prefsPushTimer) clearTimeout(prefsPushTimer);
    prefsPushTimer = setTimeout(pushPrefsToServer, 2000);
  }

  async function pushPrefsToServer() {
    try {
      await api('/api/user/prefs', {
        method: 'PUT',
        json: {
          favorites: Array.from(state.favorites),
          recents: state.recent.map(r => ({ path: r.path, at: r.at || 0 })),
          theme: state.theme,
        },
      });
    } catch { /* offline or 401 — local storage still holds the data */ }
  }

  async function syncPrefsFromServer() {
    try {
      const { data } = await api('/api/user/prefs');
      if (!data) return;
      const serverFav = data.favorites || [];
      for (const f of serverFav) {
        if (f && !state.favorites.has(f)) state.favorites.add(f);
      }
      const localByPath = new Map(state.recent.map(r => [r.path, r]));
      for (const r of (data.recents || [])) {
        if (r && r.path && !localByPath.has(r.path)) {
          state.recent.push({ path: r.path, at: r.at || 0, mtime: 0 });
        }
      }
      state.recent.sort((a, b) => (b.at || 0) - (a.at || 0));
      state.recent = state.recent.slice(0, 12);
      localStorage.setItem('ce:favorites', JSON.stringify(Array.from(state.favorites)));
      localStorage.setItem('ce:recent', JSON.stringify(state.recent));
      renderSmartLists();
    } catch { /* first run or offline */ }
  }

  // ============== Favorites / Recents views ==============
  function recordRecent(path) {
    state.recent = state.recent.filter(r => r.path !== path);
    state.recent.unshift({ path, at: Math.floor(Date.now() / 1000) });
    state.recent = state.recent.slice(0, 12);
    savePreferences();
    renderSmartLists();
  }

  function updateFavoriteButton() {
    const btn = $('#btn-favorite');
    if (!btn || !state.activePath) return;
    const fav = state.favorites.has(state.activePath);
    btn.textContent = fav ? '★' : '☆';
    btn.title = fav ? '取消收藏' : '收藏当前文件';
    const count = $('#favorite-count');
    if (count) count.textContent = state.favorites.size;
  }

  function toggleFavorite() {
    if (!state.activePath) return;
    if (state.favorites.has(state.activePath)) {
      state.favorites.delete(state.activePath);
      toast('info', '已取消收藏');
    } else {
      state.favorites.add(state.activePath);
      toast('success', '已收藏 ' + basename(state.activePath));
    }
    savePreferences();
    updateFavoriteButton();
    renderSmartLists();
  }

  function smartListRow(path, meta) {
    return el('div', { class: 'smart-row', dataset: { path },
        onclick: () => loadFile(path) },
      el('span', { class: 'tree-icon', text: '📄' }),
      el('span', { class: 'tree-name', text: basename(path), title: path }),
      meta || null
    );
  }

  function renderSmartLists() {
    const favList = $('#favorites-list');
    const recentList = $('#recent-list');
    if (favList) {
      favList.innerHTML = '';
      if (state.favorites.size === 0) {
        favList.appendChild(el('p', { class: 'muted', text: '暂无收藏。打开文件后点击 ☆ 收藏。' }));
      } else {
        for (const p of state.favorites) favList.appendChild(smartListRow(p));
      }
    }
    if (recentList) {
      recentList.innerHTML = '';
      if (state.recent.length === 0) {
        recentList.appendChild(el('p', { class: 'muted', text: '暂无最近访问。' }));
      } else {
        for (const r of state.recent) {
          recentList.appendChild(smartListRow(r.path,
            el('span', { class: 'muted', text: relativeTime(r.at || 0) })));
        }
      }
    }
    const overview = $('#overview-recent');
    if (overview) {
      overview.innerHTML = '';
      const top = state.recent.slice(0, 5);
      if (top.length === 0) {
        overview.appendChild(el('p', { class: 'muted', text: '暂无最近访问' }));
      }
      for (const r of top) {
        overview.appendChild(el('div', { class: 'overview-recent-row', dataset: { path: r.path }, onclick: () => loadFile(r.path) },
          el('span', { text: '📄 ' + basename(r.path), title: r.path }),
          el('span', { class: 'muted', text: relativeTime(r.at || 0) })));
      }
    }
    const count = $('#favorite-count');
    if (count) count.textContent = state.favorites.size;
  }

  function initSidebarTabs() {
    $$('.sidebar-tab').forEach(tab => {
      tab.addEventListener('click', () => {
        $$('.sidebar-tab').forEach(t => t.classList.toggle('active', t === tab));
        const view = tab.dataset.view;
        $('#tree').hidden = view !== 'files';
        $('#favorites-list').hidden = view !== 'favorites';
        $('#recent-list').hidden = view !== 'recent';
      });
    });
    const sidebarBtn = $('#btn-sidebar');
    if (sidebarBtn) {
      sidebarBtn.addEventListener('click', () => $('#sidebar').classList.toggle('mobile-open'));
    }
  }

  // Workspace overview stats: file count, roots, open tabs, dirty tabs.
  function updateWorkspaceStats() {
    let files = 0;
    $$('#tree .tree-row.file').forEach(() => files++);
    const roots = $$('#tree > .tree-children > .tree-row.dir').length || $$('#tree .tree-row.dir').length;
    let open = 0, dirty = 0;
    for (const [, tab] of state.tabs) {
      open++;
      if (tab.dirty) dirty++;
    }
    const set = (id, v) => { const n = $(id); if (n) n.textContent = v; };
    set('#stat-files', files);
    set('#stat-roots', roots);
    set('#stat-open', open);
    set('#stat-dirty', dirty);
    const summary = $('#tree-summary');
    if (summary) summary.textContent = files + ' 个文件';
  }

  // Fetch wrapper: adds JSON content type, CSRF header on writes, parses JSON.
  async function api(path, opts = {}) {
    const method = (opts.method || 'GET').toUpperCase();
    const headers = Object.assign({}, opts.headers || {});
    if (opts.json !== undefined) {
      headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(opts.json);
    }
    if (method !== 'GET' && method !== 'HEAD') {
      headers['X-CSRF-Token'] = state.csrf;
    }
    if (opts.etag) headers['If-Match'] = opts.etag;
    const res = await fetch(path, { method, headers, body: opts.body });
    const text = await res.text();
    let data;
    try { data = text ? JSON.parse(text) : null; } catch { data = { _text: text }; }
    if (!res.ok) {
      const err = new Error((data && data.error) || text || ('HTTP ' + res.status));
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return { headers: res.headers, data };
  }

  // ============== Toast ==============
  function toast(kind, msg, duration) {
    const root = $('#toast-root');
    const t = el('div', { class: 'toast ' + kind, role: kind === 'error' ? 'alert' : 'status' },
      el('span', { text: msg }),
      el('span', { class: 'toast-close', text: '×', title: 'Dismiss', onclick: () => t.remove() })
    );
    root.appendChild(t);
    const ms = duration || (kind === 'error' ? 6000 : 3000);
    setTimeout(() => { if (t.parentNode) t.remove(); }, ms);
  }

  // ============== Modal ==============
  // opts: { title, bodyNode, okText, cancelText, okClass, wide, onOpen }
  // Returns a promise resolving to { action: 'ok'|'cancel', values: {...} }.
  function showModal(opts) {
    return new Promise(resolve => {
      const root = $('#modal-root');
      const card = el('div', { class: 'modal-card' + (opts.wide ? ' wide' : '') });
      const title = el('div', { class: 'modal-title', text: opts.title || '' });
      const body = el('div', { class: 'modal-body' });
      if (opts.bodyNode) body.appendChild(opts.bodyNode);
      const errorBox = el('div', { class: 'modal-error' });
      const actions = el('div', { class: 'modal-actions' });
      const close = (result) => {
        root.hidden = true;
        root.innerHTML = '';
        document.removeEventListener('keydown', onKey);
        resolve(result);
      };
      const onKey = (e) => {
        if (e.key === 'Escape') close({ action: 'cancel' });
      };
      const cancelBtn = el('button', { class: 'btn-secondary', text: opts.cancelText || 'Cancel', onclick: () => close({ action: 'cancel' }) });
      const okBtn = el('button', { class: opts.okClass || 'btn-primary', text: opts.okText || 'OK' });
      okBtn.addEventListener('click', async () => {
        if (opts.onOk) {
          try { await opts.onOk({ errorBox, okBtn, close }); }
          catch (e) { errorBox.textContent = e.message || String(e); }
        } else {
          close({ action: 'ok' });
        }
      });
      actions.appendChild(cancelBtn);
      actions.appendChild(okBtn);
      card.appendChild(title);
      card.appendChild(body);
      card.appendChild(errorBox);
      card.appendChild(actions);
      root.innerHTML = '';
      root.appendChild(card);
      root.hidden = false;
      document.addEventListener('keydown', onKey);
      if (opts.onOpen) opts.onOpen({ body, errorBox, close });
      // Focus first input.
      const firstInput = body.querySelector('input, textarea');
      if (firstInput) firstInput.focus();
    });
  }

  // Convenience: prompt-style modal.
  function promptModal(title, label, defaultValue) {
    const input = el('input', { type: 'text', value: defaultValue || '' });
    const field = el('label', { class: 'field' },
      el('span', { class: 'field-label', text: label }),
      input
    );
    const result = showModal({
      title,
      bodyNode: field,
      okText: 'OK',
      onOk: ({ close }) => close({ action: 'ok', value: input.value }),
    });
    // Enter on the input triggers OK.
    input.addEventListener('keydown', e => {
      if (e.key === 'Enter') {
        e.preventDefault();
        const okBtn = $('#modal-root .modal-actions .btn-primary');
        if (okBtn) okBtn.click();
      }
    });
    return result;
  }

  // Confirm modal.
  function confirmModal(title, message, okClass, okText) {
    return showModal({
      title,
      bodyNode: el('p', { text: message }),
      okText: okText || 'Confirm',
      okClass: okClass || 'btn-primary',
      onOk: ({ close }) => close({ action: 'ok' }),
    });
  }

  // ============== Diff ==============
  // Minimal LCS-based line diff for preview.
  function diffLines(before, after) {
    const a = before.split('\n');
    const b = after.split('\n');
    const n = a.length, m = b.length;
    // DP table — capped to avoid OOM on huge inputs.
    if (n * m > 5_000_000) {
      return [{ kind: 'ctx', line: '<<< diff too large, showing raw new content >>>' }]
        .concat(b.map(line => ({ kind: 'add', line })));
    }
    const dp = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) {
        if (a[i] === b[j]) dp[i][j] = dp[i + 1][j + 1] + 1;
        else dp[i][j] = Math.max(dp[i + 1][j], dp[i][j + 1]);
      }
    }
    const out = [];
    let i = 0, j = 0;
    while (i < n && j < m) {
      if (a[i] === b[j]) { out.push({ kind: 'ctx', line: a[i] }); i++; j++; }
      else if (dp[i + 1][j] >= dp[i][j + 1]) { out.push({ kind: 'del', line: a[i] }); i++; }
      else { out.push({ kind: 'add', line: b[j] }); j++; }
    }
    while (i < n) { out.push({ kind: 'del', line: a[i++] }); }
    while (j < m) { out.push({ kind: 'add', line: b[j++] }); }
    return out;
  }

  function renderDiff(before, after) {
    const lines = diffLines(before, after);
    return lines.map(l => {
      const prefix = l.kind === 'add' ? '+' : l.kind === 'del' ? '-' : ' ';
      return el('div', { class: 'diff-line ' + (l.kind === 'add' ? 'add' : l.kind === 'del' ? 'del' : 'ctx') },
        el('span', { class: 'prefix', text: prefix }),
        el('span', { text: l.line })
      );
    });
  }

  // Side-by-side diff rows: {left, right, kind}. A run of deletions followed
  // by a run of additions is zipped into paired rows so modified lines align
  // horizontally; unpaired lines get null on the other side.
  function diffRows(before, after) {
    const lines = diffLines(before, after);
    const rows = [];
    let i = 0;
    while (i < lines.length) {
      const item = lines[i];
      if (item.kind === 'ctx') {
        rows.push({ left: item.line, right: item.line, kind: 'ctx' });
        i++;
        continue;
      }
      const dels = [], adds = [];
      while (i < lines.length && lines[i].kind === 'del') dels.push(lines[i++].line);
      while (i < lines.length && lines[i].kind === 'add') adds.push(lines[i++].line);
      const n = Math.max(dels.length, adds.length);
      for (let k = 0; k < n; k++) {
        const d = k < dels.length ? dels[k] : null;
        const a = k < adds.length ? adds[k] : null;
        rows.push({ left: d, right: a, kind: d != null && a != null ? 'mod' : (d != null ? 'del' : 'add') });
      }
    }
    return rows;
  }

  function renderDiffSideBySide(before, after, leftTitle, rightTitle) {
    const wrap = el('div', { class: 'diff-sxs' });
    const header = el('div', { class: 'diff-sxs-header' },
      el('span', { class: 'left', text: leftTitle || 'before' }),
      el('span', { class: 'right', text: rightTitle || 'after' })
    );
    const body = el('div', { class: 'diff-sxs-body' });
    const leftPane = el('div', { class: 'diff-pane left' });
    const rightPane = el('div', { class: 'diff-pane right' });
    for (const row of diffRows(before, after)) {
      leftPane.appendChild(el('div', { class: 'diff-line ' + (row.left == null ? 'empty' : row.kind === 'add' ? 'ctx' : row.kind) },
        el('span', { text: row.left == null ? '' : row.left })));
      rightPane.appendChild(el('div', { class: 'diff-line ' + (row.right == null ? 'empty' : row.kind === 'del' ? 'ctx' : row.kind) },
        el('span', { text: row.right == null ? '' : row.right })));
    }
    body.appendChild(leftPane);
    body.appendChild(rightPane);
    wrap.appendChild(header);
    wrap.appendChild(body);
    return wrap;
  }

  // ============== Editor / Tabs ==============
  function initEditor() {
    state.editor = CodeMirror.fromTextArea($('#editor'), {
      mode: 'yaml',
      theme: state.theme === 'light' ? 'default' : 'material-darker',
      lineNumbers: true,
      indentUnit: 2,
      tabSize: 2,
      indentWithTabs: false,
      lineWrapping: false,
      gutters: ['CodeMirror-linenumbers', 'lint-errors'],
      // Render special chars (tab, NBSP, BOM, zero-width) visibly so the
      // user can see mixed indentation and stray invisible bytes.
      specialChars: /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f-\u009f\u00ad\u061c\u200b-\u200f\u2028\u2029\ufeff\ufff9-\ufffc]/g,
      specialCharPlaceholder: specialCharNode,
      extraKeys: {
        'Ctrl-S': saveCurrent,
        'Cmd-S': saveCurrent,
        'Ctrl-Shift-D': previewDiff,
        'Cmd-Shift-D': previewDiff,
      }
    });
    state.editor.on('change', () => {
      const tab = state.tabs.get(state.activePath);
      if (!tab) return;
      const dirty = state.editor.getValue() !== tab.original;
      tab.dirty = dirty;
      updateTabBar();
      $('#btn-save').disabled = !dirty;
      $('#btn-preview').disabled = !dirty;
      scheduleValidate();
      scheduleAutosave();
      updateEditorControls();
      updateWorkspaceStats();
    });
    state.editor.on('cursorActivity', () => {
      const pos = state.editor.getCursor();
      $('#cursor-position').textContent = '行 ' + (pos.line + 1) + '，列 ' + (pos.ch + 1);
    });
  }

  // ============== Real-time syntax validation ==============
  // specialCharNode is the placeholder CodeMirror renders in place of an
  // invisible control character (tab inside text, NBSP, BOM, zero-width).
  // Tab is rendered with an arrow glyph; other chars get a small dot.
  function specialCharNode(ch) {
    const span = document.createElement('span');
    span.className = 'cm-special-char';
    if (ch === '\t') span.textContent = '→';
    else if (ch === ' ') span.textContent = '·';
    else if (ch === '﻿') { span.textContent = '⌧'; span.title = 'BOM'; }
    else span.textContent = '•';
    return span;
  }

  let validateTimer = null;
  let validateMarkers = [];      // CodeMirror TextMarker instances
  let validateGutter = [];       // line numbers that have a gutter marker

  function clearValidateMarkers() {
    const cm = state.editor;
    if (!cm) return;
    for (const m of validateMarkers) if (m.find()) m.clear();
    validateMarkers = [];
    for (const line of validateGutter) {
      try { cm.clearGutter('lint-errors'); } catch { /* gutter may already be empty */ }
      break;  // clearGutter clears the whole named gutter; one call is enough
    }
    validateGutter = [];
  }

  function scheduleValidate() {
    if (validateTimer) clearTimeout(validateTimer);
    validateTimer = setTimeout(runValidate, 500);
  }

  async function runValidate() {
    const cm = state.editor;
    const tab = state.tabs.get(state.activePath);
    if (!cm || !tab) { setValidateStrip(null); return; }
    // Only validate yaml/json.
    if (!/\.(ya?ml|json)$/i.test(tab.path)) { clearValidateMarkers(); setValidateStrip(null); return; }
    // Skip while clean — nothing to validate beyond what's on disk.
    if (!tab.dirty) { clearValidateMarkers(); setValidateStrip(null); return; }
    const content = cm.getValue();
    try {
      const { data } = await api('/api/validate', {
        method: 'POST',
        json: { path: tab.path, content },
      });
      // Drop the result if the user switched files in the meantime.
      if (state.activePath !== tab.path) return;
      clearValidateMarkers();
      if (data.valid) {
        if (data.validated) setValidateStrip({ kind: 'ok' });
        else setValidateStrip(null);
        return;
      }
      const errs = data.errors || [];
      for (const e of errs) {
        const line = (e.line || 1) - 1;
        const from = { line, ch: 0 };
        const to = { line, ch: cm.getLine(line) ? cm.getLine(line).length : 0 };
        const marker = cm.markText(from, to, {
          className: 'cm-error-line',
          title: e.message,
        });
        validateMarkers.push(marker);
        const icon = document.createElement('div');
        icon.className = 'lint-marker';
        icon.innerHTML = '●';
        icon.title = (e.line ? 'L' + e.line + ': ' : '') + e.message;
        icon.addEventListener('click', () => {
          cm.setCursor({ line, ch: 0 });
          cm.focus();
        });
        cm.setGutterMarker(line, 'lint-errors', icon);
        validateGutter.push(line);
      }
      setValidateStrip({
        kind: 'error',
        count: errs.length,
        first: errs[0],
        all: errs,
      });
    } catch (e) {
      // Network/CSRF failure etc — don't spam; show subtle warning.
      setValidateStrip({ kind: 'warn', message: 'validation unavailable: ' + e.message });
    }
  }

  function setValidateStrip(info) {
    const strip = $('#validate-strip');
    if (!strip) return;
    if (!info) { strip.hidden = true; strip.className = ''; strip.innerHTML = ''; return; }
    strip.hidden = false;
    if (info.kind === 'ok') {
      strip.className = 'validate-ok';
      strip.innerHTML = '<span class="validate-icon">✓</span> Syntax OK';
    } else if (info.kind === 'error') {
      strip.className = 'validate-error';
      const total = info.count;
      const first = info.first;
      const label = total === 1
        ? 'L' + (first.line || 1) + ': ' + escapeHtml(first.message)
        : total + ' errors · first at L' + (first.line || 1) + ': ' + escapeHtml(first.message);
      strip.innerHTML = '<span class="validate-icon">✗</span> ' + label;
      strip.style.cursor = 'pointer';
      strip.onclick = () => {
        if (!state.editor || !first) return;
        const line = (first.line || 1) - 1;
        state.editor.setCursor({ line, ch: 0 });
        state.editor.focus();
      };
    } else if (info.kind === 'warn') {
      strip.className = 'validate-warn';
      strip.innerHTML = '<span class="validate-icon">!</span> ' + escapeHtml(info.message || '');
      strip.onclick = null;
      strip.style.cursor = 'default';
    }
  }

  async function loadFile(path) {
    // Save current tab state before switching.
    saveEditorState();

    // If already open, just switch.
    if (state.tabs.has(path)) {
      switchToTab(path);
      recordRecent(path);
      return;
    }

    try {
      const { data } = await api('/api/file?path=' + encodeURIComponent(path));
      const indent = detectIndent(data.content);
      const tab = {
        path,
        original: data.content,
        etag: data.etag,
        size: data.size,
        mtime: data.mtime,
        dirty: false,
        cursor: null,
        scroll: null,
        mode: modeForFile(basename(path)),
        indent,
      };
      state.tabs.set(path, tab);
      switchToTab(path);
      updateBreadcrumb(tab);
      updateTabBar();
      recordRecent(path);
      checkDraftRecovery(path, tab);
      if (window.innerWidth <= 760) $('#sidebar').classList.remove('mobile-open');
    } catch (e) {
      toast('error', '加载失败：' + e.message);
    }
  }

  function saveEditorState() {
    const tab = state.tabs.get(state.activePath);
    if (!tab || !state.editor) return;
    tab.cursor = state.editor.getCursor();
    tab.scroll = state.editor.getScrollInfo();
  }

  function switchToTab(path) {
    const tab = state.tabs.get(path);
    if (!tab) return;
    saveEditorState();
    state.activePath = path;
    // Unhide BEFORE touching the editor so CM can measure a non-zero height.
    // Without this, the first file opens into a display:none container and
    // renders blank until the next layout-triggering event.
    $('#editor-empty').hidden = true;
    $('#editor-wrapper').hidden = false;
    try {
      state.editor.setOption('mode', tab.mode);
      // Apply detected indent style so Tab/auto-indent match the file's
      // existing convention. Without this, a 4-space file would get 2-space
      // inserts and a tab-indented file would get space inserts.
      const ind = tab.indent || { tabs: false, size: 2 };
      state.editor.setOption('indentWithTabs', ind.tabs);
      state.editor.setOption('tabSize', ind.size);
      state.editor.setOption('indentUnit', ind.size);
      state.editor.setValue(tab.original);
      state.editor.clearHistory();
      state.editor.markClean();
      if (tab.cursor) state.editor.setCursor(tab.cursor);
      // Refresh twice: once now (CM has measured), once after paint in case
      // the browser hasn't finished layout when the wrapper unhid.
      state.editor.refresh();
      requestAnimationFrame(() => {
        state.editor.refresh();
        if (tab.scroll) state.editor.scrollTo(tab.scroll.left, tab.scroll.top);
      });
    } catch (e) {
      toast('error', 'Editor init failed: ' + e.message);
      return;
    }
    // Reset validation state for the new tab; if it's clean there's nothing
    // to validate, if dirty we re-check on the next change tick.
    clearValidateMarkers();
    setValidateStrip(null);
    if (tab.dirty) scheduleValidate();
    $('#btn-save').disabled = !tab.dirty;
    $('#btn-preview').disabled = !tab.dirty;
    $('#btn-history').disabled = false;
    $('#btn-favorite').disabled = false;
    $('#btn-format').disabled = !/\.json$/i.test(tab.path);
    updateFavoriteButton();
    updateEditorControls();
    updateBreadcrumb(tab);
    updateTabBar();
    $$('.tree-row.file').forEach(r => r.classList.toggle('active', r.dataset.path === path));
  }

  function updateBreadcrumb(tab) {
    if (!tab) {
      $('#current-file').textContent = '未选择配置文件';
      $('#file-meta').textContent = '';
      return;
    }
    $('#current-file').textContent = tab.path;
    const ind = tab.indent || { tabs: false, size: 2 };
    $('#file-meta').textContent =
      formatBytes(tab.size) + ' · ' + relativeTime(tab.mtime) +
      ' · ' + describeIndent(ind) +
      ' · 版本 ' + tab.etag.slice(0, 8);
    $('#indent-status').textContent = describeIndent(ind);
  }

  function updateTabBar() {
    const bar = $('#tabbar');
    bar.innerHTML = '';
    for (const [path, tab] of state.tabs) {
      const isActive = path === state.activePath;
      const t = el('div', {
        class: 'tab' + (isActive ? ' active' : ''),
        dataset: { path },
        onclick: () => switchToTab(path),
      },
        tab.dirty ? el('span', { class: 'dirty-dot', title: '存在未保存变更' }) : null,
        el('span', { text: basename(path), title: path }),
        el('span', { class: 'tab-close', text: '×', title: '关闭标签页',
          onclick: (e) => { e.stopPropagation(); closeTab(path); } })
      );
      bar.appendChild(t);
    }
    updateWorkspaceStats();
  }

  async function closeTab(path) {
    const tab = state.tabs.get(path);
    if (!tab) return;
    if (tab.dirty) {
      const r = await confirmModal('关闭 ' + basename(path) + '？',
        '该文件有未保存的变更，确认放弃吗？', 'btn-danger', '放弃并关闭');
      if (r.action !== 'ok') return;
    }
    state.tabs.delete(path);
    if (state.activePath === path) {
      const next = state.tabs.keys().next();
      if (next.done) {
        state.activePath = null;
        state.editor.setValue('');
        $('#editor-empty').hidden = false;
        $('#editor-wrapper').hidden = true;
        $('#btn-save').disabled = true;
        $('#btn-preview').disabled = true;
        $('#btn-history').disabled = true;
        $('#btn-favorite').disabled = true;
        $('#btn-format').disabled = true;
        updateBreadcrumb(null);
        $$('.tree-row.file').forEach(r => r.classList.remove('active'));
      } else {
        switchToTab(next.value);
      }
    }
    updateTabBar();
  }

  function updateEditorControls() {
    if (!state.editor || !state.activePath) {
      $('#btn-undo').disabled = true;
      $('#btn-redo').disabled = true;
      return;
    }
    const history = state.editor.historySize();
    $('#btn-undo').disabled = history.undo === 0;
    $('#btn-redo').disabled = history.redo === 0;
  }

  async function saveCurrent() {
    if (state.saving) return;
    const tab = state.tabs.get(state.activePath);
    if (!tab) return;
    state.saving = true;
    $('#btn-save').disabled = true;
    setStatus('saving', 'Saving…');
    try {
      const content = state.editor.getValue();
      const { headers, data } = await api('/api/file?path=' + encodeURIComponent(tab.path), {
        method: 'POST',
        json: { content },
        etag: tab.etag,
      });
      tab.original = content;
      tab.dirty = false;
      tab.etag = data.etag || headers.get('ETag') || tab.etag;
      state.editor.markClean();
      $('#btn-save').disabled = true;
      $('#btn-preview').disabled = true;
      if (autosaveTimer) { clearTimeout(autosaveTimer); autosaveTimer = null; }
      clearValidateMarkers();
      setValidateStrip(null);
      setStatus('success', 'Saved');
      setTimeout(() => clearStatus(), 2500);
      updateTabBar();
      updateBreadcrumb(tab);
    } catch (e) {
      $('#btn-save').disabled = false;
      if (e.status === 412) {
        setStatus('error', 'Conflict');
        const r = await confirmModal('File was modified by someone else',
          'Reload the file? Your local changes will be lost.', 'btn-danger', 'Reload');
        if (r.action === 'ok') {
          state.tabs.delete(tab.path);
          await loadFile(tab.path);
        }
      } else if (e.status === 400) {
        setStatus('error', 'Syntax error');
        toast('error', e.message, 10000);
      } else {
        setStatus('error', 'Save failed');
        toast('error', 'Save failed: ' + e.message);
      }
    } finally {
      state.saving = false;
    }
  }

  async function previewDiff() {
    const tab = state.tabs.get(state.activePath);
    if (!tab || !tab.dirty) return;
    const body = el('div');
    body.appendChild(el('div', { class: 'diff-file-header', text: tab.path }));
    const diffBox = el('div');
    body.appendChild(diffBox);
    const nodes = renderDiff(tab.original, state.editor.getValue());
    for (const n of nodes) diffBox.appendChild(n);
    showModal({
      title: 'Diff preview',
      bodyNode: body,
      okText: 'Save',
      okClass: 'btn-primary',
      wide: true,
      onOk: async ({ close }) => {
        close({ action: 'ok' });
        await saveCurrent();
      }
    });
  }

  function setStatus(kind, msg) {
    const s = $('#save-status');
    s.className = 'status ' + kind;
    s.textContent = msg;
  }
  function clearStatus() {
    $('#save-status').className = 'status';
    $('#save-status').textContent = '';
  }

  // ============== Tree ==============
  function initTree() {
    const tree = $('#tree');
    tree.addEventListener('click', e => {
      const row = e.target.closest('.tree-row');
      if (!row) return;
      if (row.classList.contains('dir')) {
        toggleDir(row);
      } else if (row.classList.contains('file')) {
        loadFile(row.dataset.path);
      }
    });
    tree.addEventListener('contextmenu', e => {
      const row = e.target.closest('.tree-row');
      if (!row) { hideCtxMenu(); return; }
      e.preventDefault();
      showCtxMenu(row, e.pageX, e.pageY);
    });
    // Expand all dirs that have data-path stored as expanded from previous refresh.
    restoreExpanded();
    $('#tree-filter').addEventListener('input', e => filterTree(e.target.value));
  }

  function toggleDir(row) {
    const children = row.nextElementSibling;
    if (!children || !children.classList.contains('tree-children')) return;
    const path = row.dataset.path;
    const open = children.classList.toggle('open');
    const icon = row.querySelector('.tree-icon');
    if (icon) icon.textContent = open ? '▾' : '▸';
    if (open) state.treeExpanded.add(path);
    else state.treeExpanded.delete(path);
  }

  function restoreExpanded() {
    $$('.tree-children').forEach(c => {
      const parent = c.previousElementSibling;
      if (!parent) return;
      if (state.treeExpanded.has(parent.dataset.path)) {
        c.classList.add('open');
        const icon = parent.querySelector('.tree-icon');
        if (icon) icon.textContent = '▾';
      }
    });
  }

  async function refreshTree() {
    // Snapshot current selection & scroll.
    const scrollTop = $('#tree').scrollTop;
    try {
      const res = await fetch('/api/tree');
      const html = await res.text();
      const tree = $('#tree');
      tree.innerHTML = html;
      restoreExpanded();
      tree.scrollTop = scrollTop;
      if (state.activePath) {
        $$('.tree-row.file').forEach(r => r.classList.toggle('active', r.dataset.path === state.activePath));
      }
      // Reapply filter if present.
      const f = $('#tree-filter').value.trim();
      if (f) filterTree(f);
      toast('info', 'Tree refreshed');
    } catch (e) {
      toast('error', 'Refresh failed: ' + e.message);
    }
  }

  function filterTree(query) {
    query = query.trim().toLowerCase();
    if (!query) {
      $$('.tree-row').forEach(r => r.classList.remove('hidden'));
      return;
    }
    $$('.tree-row').forEach(r => {
      const name = (r.querySelector('.tree-name') || {}).textContent || '';
      r.classList.toggle('hidden', !name.toLowerCase().includes(query));
    });
    // Ensure parents of matches are visible & expanded.
    $$('.tree-row.file').forEach(fileRow => {
      if (fileRow.classList.contains('hidden')) return;
      let node = fileRow.previousElementSibling;
      let parent = fileRow.parentElement;
      while (parent && parent.id !== 'tree') {
        const parentRow = parent.previousElementSibling;
        if (parentRow && parentRow.classList.contains('dir')) {
          parentRow.classList.remove('hidden');
          if (!parent.classList.contains('open')) toggleDir(parentRow);
        }
        node = parentRow;
        parent = parent.parentElement.closest('.tree-children');
      }
    });
  }

  // ============== Context menu ==============
  function hideCtxMenu() {
    $('#ctx-menu').hidden = true;
    $('#ctx-menu').innerHTML = '';
  }

  function showCtxMenu(row, x, y) {
    const menu = $('#ctx-menu');
    const isDir = row.classList.contains('dir');
    const path = row.dataset.path;
    const parentPath = isDir ? path : dirname(path);
    menu.innerHTML = '';

    function addItem(label, fn, opts) {
      const item = el('div', { class: 'ctx-item' + (opts && opts.danger ? ' danger' : ''), text: label });
      if (opts && opts.shortcut) {
        item.appendChild(el('span', { class: 'ctx-shortcut', text: opts.shortcut }));
      }
      item.addEventListener('click', () => { hideCtxMenu(); fn(row); });
      menu.appendChild(item);
      return item;
    }
    function addDivider() { menu.appendChild(el('div', { class: 'ctx-divider' })); }

    if (!isDir) {
      addItem('Open', r => loadFile(r.dataset.path));
      addItem('Copy', () => { state.clipboard = path; toast('info', 'Copied ' + basename(path)); });
      addItem('Download', () => downloadPath(path));
      addDivider();
      addItem('Rename…', ctxRename);
      addItem('Delete…', ctxDelete, { danger: true });
      addDivider();
      addItem('New File Here…', () => ctxNewFile(parentPath));
      addItem('New Dir Here…', () => ctxNewDir(parentPath));
    } else {
      if (state.clipboard) {
        addItem('Paste Here…', () => ctxPaste(path));
        addDivider();
      }
      addItem('Upload Here…', () => pickAndUpload(path));
      addItem('Download ZIP', () => downloadPath(path));
      addItem('New File…', () => ctxNewFile(path));
      addItem('New Dir…', () => ctxNewDir(path));
      addDivider();
      addItem('Rename…', ctxRename);
    }

    menu.hidden = false;
    // Clamp to viewport.
    const rect = menu.getBoundingClientRect();
    menu.style.left = Math.min(x, window.innerWidth - rect.width - 8) + 'px';
    menu.style.top = Math.min(y, window.innerHeight - rect.height - 8) + 'px';
  }

  async function ctxNewFile(parentDir) {
    const r = await promptModal('New File', 'Path (under ' + parentDir + ')', parentDir + '/new.yaml');
    if (r.action !== 'ok' || !r.value) return;
    const path = r.value;
    try {
      await api('/api/file/new', { method: 'POST', json: { path, content: '' } });
      toast('success', 'Created ' + basename(path));
      await refreshTree();
      await loadFile(path);
    } catch (e) { toast('error', e.message); }
  }

  async function ctxNewDir(parentDir) {
    const r = await promptModal('New Directory', 'Path (under ' + parentDir + ')', parentDir + '/newdir');
    if (r.action !== 'ok' || !r.value) return;
    try {
      await api('/api/dir/new', { method: 'POST', json: { path: r.value } });
      toast('success', 'Created dir ' + basename(r.value));
      await refreshTree();
    } catch (e) { toast('error', e.message); }
  }

  async function ctxRename(row) {
    const from = row.dataset.path;
    const r = await promptModal('Rename', 'New path', from);
    if (r.action !== 'ok' || !r.value || r.value === from) return;
    try {
      await api('/api/file/rename', { method: 'POST', json: { from, to: r.value } });
      toast('success', 'Renamed to ' + basename(r.value));
      if (state.tabs.has(from)) {
        const t = state.tabs.get(from);
        state.tabs.delete(from);
        t.path = r.value;
        state.tabs.set(r.value, t);
        if (state.activePath === from) state.activePath = r.value;
        updateTabBar();
        updateBreadcrumb(t);
      }
      await refreshTree();
    } catch (e) { toast('error', e.message); }
  }

  async function ctxDelete(row) {
    const path = row.dataset.path;
    const r = await confirmModal('Delete ' + basename(path) + '?',
      'This removes the file from disk. Git auto-backup will preserve history if the root is a repo.',
      'btn-danger', 'Delete');
    if (r.action !== 'ok') return;
    try {
      await api('/api/file?path=' + encodeURIComponent(path), { method: 'DELETE' });
      toast('success', 'Deleted');
      if (state.tabs.has(path)) {
        state.tabs.delete(path);
        if (state.activePath === path) {
          const next = state.tabs.keys().next();
          if (next.done) {
            state.activePath = null;
            state.editor.setValue('');
            $('#editor-empty').hidden = false;
            $('#editor-wrapper').hidden = true;
            updateBreadcrumb(null);
          } else {
            switchToTab(next.value);
          }
        }
        updateTabBar();
      }
      await refreshTree();
    } catch (e) { toast('error', e.message); }
  }

  async function ctxPaste(targetDir) {
    if (!state.clipboard) return;
    const src = state.clipboard;
    const suggested = targetDir + '/' + basename(src);
    const r = await promptModal('Paste', 'Destination path', suggested);
    if (r.action !== 'ok' || !r.value) return;
    try {
      await api('/api/copy', { method: 'POST', json: { source: src, dest: r.value } });
      toast('success', 'Pasted as ' + basename(r.value));
      await refreshTree();
    } catch (e) { toast('error', e.message); }
  }

  // ============== Search ==============
  function initSearch() {
    $('#btn-search').addEventListener('click', doSearch);
    $('#search-input').addEventListener('keydown', e => { if (e.key === 'Enter') doSearch(); });
    $('#btn-close-search').addEventListener('click', closeSearchPanel);
    $('#replace-input').addEventListener('input', e => {
      $('#btn-replace').disabled = !e.target.value;
    });
    $('#btn-replace').addEventListener('click', doReplace);
  }

  async function doSearch() {
    const query = $('#search-input').value.trim();
    if (!query) return;
    const opts = {
      query,
      regex: $('#search-regex').checked,
      case_sensitive: $('#search-case').checked,
      file_glob: $('#search-glob').value.trim(),
    };
    try {
      const { data } = await api('/api/search', { method: 'POST', json: opts });
      state.search = { results: data.results, query, totalMatches: data.total_matches || 0 };
      renderSearchResults(data, query);
    } catch (e) {
      toast('error', 'Search failed: ' + e.message);
    }
  }

  function highlight(line, query, regex, caseSensitive) {
    if (!query) return escapeHtml(line);
    if (regex) {
      try {
        const pattern = caseSensitive ? query : '(?' + 'i)' + query;
        const re = new RegExp(pattern, 'g');
        return escapeHtml(line).replace(new RegExp(escapeHtml(query), 'g'), m => '<mark>' + m + '</mark>');
      } catch { return escapeHtml(line); }
    }
    const hay = caseSensitive ? line : line.toLowerCase();
    const needle = caseSensitive ? query : query.toLowerCase();
    let out = '';
    let i = 0;
    while (i < line.length) {
      const idx = hay.indexOf(needle, i);
      if (idx < 0) { out += escapeHtml(line.slice(i)); break; }
      out += escapeHtml(line.slice(i, idx));
      out += '<mark>' + escapeHtml(line.slice(idx, idx + needle.length)) + '</mark>';
      i = idx + needle.length;
    }
    return out;
  }

  function renderSearchResults(data, query) {
    const panel = $('#search-panel');
    const summary = $('#search-summary');
    const results = $('#search-results');
    const regex = $('#search-regex').checked;
    const caseSensitive = $('#search-case').checked;
    results.innerHTML = '';
    if (!data.results || data.results.length === 0) {
      summary.innerHTML = 'No matches for <b>' + escapeHtml(query) + '</b>';
      $('#replace-input').parentElement.style.display = 'none';
      panel.hidden = false;
      return;
    }
    const totalMatches = data.total_matches || data.results.reduce((n, r) => n + r.matches.length, 0);
    summary.innerHTML = '<b>' + totalMatches + '</b> matches in <b>' + data.results.length + '</b> files';
    $('#replace-input').parentElement.style.display = '';
    for (const file of data.results) {
      const fileBox = el('div', { class: 'result-file' });
      const header = el('div', { class: 'file-header', onclick: () => openFileAtLine(file.path, 1) },
        el('span', { text: '📄 ' + file.path }),
        el('span', { class: 'match-count', text: file.matches.length + ' matches' })
      );
      fileBox.appendChild(header);
      for (const m of file.matches) {
        const lineEl = el('div', { class: 'result-match', onclick: () => openFileAtLine(file.path, m.line) });
        lineEl.appendChild(el('span', { class: 'line-num', text: 'L' + m.line }));
        const span = el('span');
        span.innerHTML = highlight(m.content, query, regex, caseSensitive);
        lineEl.appendChild(span);
        fileBox.appendChild(lineEl);
      }
      results.appendChild(fileBox);
    }
    panel.hidden = false;
  }

  async function openFileAtLine(path, line) {
    await loadFile(path);
    setTimeout(() => {
      state.editor.focus();
      state.editor.setCursor({ line: line - 1, ch: 0 });
      state.editor.scrollIntoView({ line: line - 1, ch: 0 }, 100);
    }, 50);
  }

  function closeSearchPanel() {
    $('#search-panel').hidden = true;
    state.search = { results: null, query: '', totalMatches: 0 };
  }

  async function doReplace() {
    if (!state.search.results || state.search.results.length === 0) return;
    const query = $('#search-input').value.trim();
    const replace = $('#replace-input').value;
    const opts = {
      query,
      replace,
      regex: $('#search-regex').checked,
      case_sensitive: $('#search-case').checked,
      file_glob: $('#search-glob').value.trim(),
    };

    // Dry-run first.
    let preview;
    try {
      const { data } = await api('/api/replace?dry_run=1', { method: 'POST', json: opts });
      preview = data;
    } catch (e) {
      toast('error', 'Preview failed: ' + e.message);
      return;
    }
    if (!preview.files || preview.files.length === 0) {
      toast('info', 'Nothing to replace');
      return;
    }

    // Show diff in modal.
    const body = el('div');
    let totalAdd = 0, totalDel = 0;
    for (const file of preview.files.slice(0, 20)) {
      const box = el('div', { class: 'diff-file' });
      box.appendChild(el('div', { class: 'diff-file-header', text: file.path }));
      const before = file.before.join('\n').split('\n');
      const after = file.after.join('\n').split('\n');
      for (const node of renderDiff(file.before.join('\n'), file.after.join('\n'))) {
        if (node.classList.contains('add')) totalAdd++;
        else if (node.classList.contains('del')) totalDel++;
        box.appendChild(node);
      }
      box.appendChild(el('div', { class: 'diff-line ctx', text: '…' }));
      body.appendChild(box);
    }
    if (preview.files.length > 20) {
      body.appendChild(el('p', { class: 'muted', text: '… and ' + (preview.files.length - 20) + ' more files' }));
    }
    body.insertBefore(el('p', { text: 'About to replace in ' + preview.files_affected + ' file(s): ' + totalAdd + ' add, ' + totalDel + ' delete.' }), body.firstChild);

    showModal({
      title: 'Confirm bulk replace',
      bodyNode: body,
      okText: 'Apply Replace',
      okClass: 'btn-danger',
      wide: true,
      onOk: async ({ close }) => {
        try {
          const { data } = await api('/api/replace', { method: 'POST', json: opts });
          close({ action: 'ok' });
          toast('success', 'Replaced in ' + data.files_changed + ' files');
          // Reload active tab if it was affected.
          if (state.activePath && preview.files.some(f => f.path === state.activePath)) {
            const tab = state.tabs.get(state.activePath);
            const { data: fresh } = await api('/api/file?path=' + encodeURIComponent(state.activePath));
            tab.original = fresh.content;
            tab.etag = fresh.etag;
            tab.dirty = false;
            state.editor.setValue(fresh.content);
            state.editor.markClean();
            $('#btn-save').disabled = true;
            $('#btn-preview').disabled = true;
            updateBreadcrumb(tab);
          }
          await doSearch();
        } catch (e) {
          toast('error', 'Replace failed: ' + e.message);
        }
      }
    });
  }

  // ============== Upload / Download ==============
  function initTransfer() {
    // Upload button in the sidebar heading uploads into the first root (or the
    // active file's directory when one is open).
    const upBtn = $('#btn-upload');
    if (upBtn) {
      upBtn.addEventListener('click', () => {
        const tab = state.tabs.get(state.activePath);
        const target = tab ? dirname(tab.path) : (state.firstRoot || '');
        if (!target) { toast('error', '无法确定上传目标目录'); return; }
        pickAndUpload(target);
      });
    }
    // Hidden file input reused for each upload.
    const input = el('input', { type: 'file', multiple: 'multiple' });
    input.style.display = 'none';
    document.body.appendChild(input);
    input.addEventListener('change', async () => {
      const files = Array.from(input.files || []);
      input.value = '';
      if (!files.length || !input.dataset.target) return;
      await uploadFiles(input.dataset.target, files);
    });
    state.uploadInput = input;
  }

  function pickAndUpload(targetDir) {
    const input = state.uploadInput;
    if (!input) return;
    input.dataset.target = targetDir;
    input.click();
  }

  async function uploadFiles(targetDir, files) {
    const form = new FormData();
    form.append('path', targetDir);
    for (const f of files) form.append('files', f, f.name);
    toast('info', '正在上传 ' + files.length + ' 个文件…');
    try {
      const res = await fetch('/api/upload', {
        method: 'POST',
        headers: { 'X-CSRF-Token': state.csrf },
        body: form,
      });
      const text = await res.text();
      let data;
      try { data = text ? JSON.parse(text) : null; } catch { data = { error: text }; }
      if (!res.ok) throw new Error((data && data.error) || ('HTTP ' + res.status));
      const saved = (data.saved || []).length;
      const failed = (data.failed || []).length;
      if (failed > 0) {
        toast('warning', '上传完成：' + saved + ' 成功，' + failed + ' 失败（' + (data.failed[0].error || '') + '）', 8000);
      } else {
        toast('success', '已上传 ' + saved + ' 个文件到 ' + targetDir);
      }
      await refreshTree();
      // Open the first saved file if none is open.
      if (saved > 0 && !state.activePath && data.saved[0]) {
        await loadFile(data.saved[0].path);
      }
    } catch (e) {
      toast('error', '上传失败：' + e.message);
    }
  }

  function downloadPath(path) {
    const url = '/api/download?path=' + encodeURIComponent(path);
    const a = el('a', { href: url, download: '' });
    document.body.appendChild(a);
    a.click();
    a.remove();
    toast('info', '开始下载 ' + basename(path));
  }

  // ============== Autosave drafts ==============
  // Debounced server-side draft save. A draft is scratch state: it never
  // touches history/git/audit. Cleared on successful save.
  let autosaveTimer = null;
  const AUTOSAVE_DELAY = 30 * 1000;

  function scheduleAutosave() {
    if (autosaveTimer) clearTimeout(autosaveTimer);
    autosaveTimer = setTimeout(saveDraftNow, AUTOSAVE_DELAY);
  }

  async function saveDraftNow() {
    const tab = state.tabs.get(state.activePath);
    if (!tab || !tab.dirty) return;
    try {
      await api('/api/draft', {
        method: 'PUT',
        json: { path: tab.path, content: state.editor.getValue() },
      });
      toast('info', '已自动保存草稿（' + basename(tab.path) + '）', 1500);
    } catch { /* silent — draft save is best-effort */ }
  }

  // Check for a leftover draft right after opening a file.
  async function checkDraftRecovery(path, tab) {
    try {
      const { data } = await api('/api/draft?path=' + encodeURIComponent(path));
      if (!data || !data.exists) return;
      if (data.content === tab.original) {
        // Draft matches disk — stale, clear it.
        await api('/api/draft?path=' + encodeURIComponent(path), { method: 'DELETE' });
        return;
      }
      const when = data.updated_at ? new Date(data.updated_at).toLocaleString() : '';
      const by = data.user && data.user !== (state.username || '') ? '（by ' + data.user + '）' : '';
      const r = await showModal({
        title: '发现未保存的草稿',
        bodyNode: el('div', {},
          el('p', { text: basename(path) + ' 存在 ' + when + by + ' 保存的草稿，与磁盘内容不同。' }),
          el('p', { class: 'muted', text: '恢复草稿将载入编辑器（不写盘）；丢弃将删除服务端草稿。' })
        ),
        okText: '恢复草稿',
        cancelText: '丢弃草稿',
        onOk: ({ close }) => {
          state.editor.setValue(data.content);
          tab.dirty = data.content !== tab.original;
          $('#btn-save').disabled = !tab.dirty;
          $('#btn-preview').disabled = !tab.dirty;
          updateTabBar();
          close({ action: 'ok' });
        },
      });
      if (r.action !== 'ok') {
        await api('/api/draft?path=' + encodeURIComponent(path), { method: 'DELETE' });
      }
    } catch { /* draft check is best-effort */ }
  }

  // ============== History panel ==============
  function initHistory() {
    $('#btn-history').addEventListener('click', () => {
      const tab = state.tabs.get(state.activePath);
      if (tab) showHistoryModal(tab.path);
    });
  }

  async function showHistoryModal(path) {
    const body = el('div');
    const listBox = el('div');
    const diffBox = el('div');
    body.appendChild(el('p', { class: 'muted', text: path + ' — 点击版本行与当前编辑器内容对比；恢复前会再次确认。' }));
    body.appendChild(listBox);
    body.appendChild(diffBox);
    let versions = [];
    let selectedId = null;

    const table = el('table', { class: 'history-table' });
    const renderList = () => {
      table.innerHTML = '';
      const head = el('tr');
      for (const h of ['版本', '时间', '用户', '操作', '备注', '']) head.appendChild(el('th', { text: h }));
      table.appendChild(head);
      if (versions.length === 0) {
        listBox.appendChild(el('p', { class: 'muted', text: '暂无历史版本。保存文件后会自动生成快照。' }));
        return;
      }
      versions.forEach((v, idx) => {
        const tr = el('tr', { class: 'version-row' + (v.id === selectedId ? ' selected' : ''), dataset: { vid: v.id } });
        tr.appendChild(el('td', { text: '#' + (versions.length - idx) }));
        tr.appendChild(el('td', { text: new Date(v.created_at).toLocaleString() }));
        tr.appendChild(el('td', { text: v.user }));
        tr.appendChild(el('td', { text: v.action }));
        tr.appendChild(el('td', { text: v.note || '' }));
        tr.appendChild(el('td', {},
          el('button', { class: 'btn-secondary btn-restore', text: '恢复', dataset: { vid: v.id } })
        ));
        tr.addEventListener('click', e => {
          if (e.target.closest('.btn-restore')) return;
          selectVersion(v);
        });
        table.appendChild(tr);
      });
      listBox.appendChild(table);
    };

    async function selectVersion(v) {
      selectedId = v.id;
      $$('.version-row', listBox).forEach(r => r.classList.toggle('selected', r.dataset.vid === v.id));
      diffBox.innerHTML = '';
      diffBox.appendChild(el('div', { class: 'spinner' }));
      try {
        const { data } = await api('/api/history?path=' + encodeURIComponent(path) + '&id=' + encodeURIComponent(v.id));
        const tab = state.tabs.get(path);
        const current = tab ? (tab.dirty ? state.editor.getValue() : tab.original) : '';
        diffBox.innerHTML = '';
        diffBox.appendChild(el('div', { class: 'diff-file-header', text: '版本对比：快照 ' + v.id.slice(-6) + ' → 当前内容' }));
        diffBox.appendChild(renderDiffSideBySide(v.content || '', current, '历史版本', '当前内容'));
      } catch (e) {
        diffBox.innerHTML = '';
        diffBox.appendChild(el('p', { class: 'muted', text: '加载版本内容失败：' + e.message }));
      }
    }

    // Restore buttons (event delegation on the table).
    table.addEventListener('click', async e => {
      const btn = e.target.closest('.btn-restore');
      if (!btn) return;
      e.stopPropagation();
      const id = btn.dataset.vid;
      const r = await confirmModal('恢复历史版本',
        '将把文件内容回滚到所选快照（当前未保存的修改将丢失），恢复操作本身也会记录为新的历史版本。',
        'btn-danger', '确认恢复');
      if (r.action !== 'ok') return;
      try {
        const { data } = await api('/api/history/restore', { method: 'POST', json: { path, version_id: id } });
        const tab = state.tabs.get(path);
        if (tab) {
          tab.original = data.content;
          tab.etag = data.etag || tab.etag;
          tab.dirty = false;
          tab.mtime = data.mtime || tab.mtime;
          if (state.activePath === path) {
            state.editor.setValue(data.content);
            state.editor.markClean();
            $('#btn-save').disabled = true;
            $('#btn-preview').disabled = true;
            updateBreadcrumb(tab);
          }
        }
        toast('success', '已恢复到版本 ' + id.slice(-6));
        closeModal();
        await reload();
      } catch (err) {
        toast('error', '恢复失败：' + err.message);
      }
    });

    let closeModal = () => {};
    async function reload() {
      listBox.innerHTML = '';
      diffBox.innerHTML = '';
      listBox.appendChild(el('div', { class: 'spinner' }));
      try {
        const { data } = await api('/api/history?path=' + encodeURIComponent(path));
        versions = data.versions || [];
        listBox.innerHTML = '';
        diffBox.innerHTML = '';
        renderList();
      } catch (e) {
        listBox.innerHTML = '';
        listBox.appendChild(el('p', { text: '加载历史失败：' + e.message }));
      }
    }

    showModal({
      title: '历史版本 — ' + basename(path),
      bodyNode: body,
      okText: '关闭',
      okClass: 'btn-secondary',
      wide: true,
      onOpen: () => reload(),
      onOk: ({ close }) => close({ action: 'ok' }),
    });
    // Reuse audit-panel trick: repurpose cancel button as "刷新".
    setTimeout(() => {
      const cancelBtn = $$('#modal-root .modal-actions button')[0];
      if (cancelBtn) {
        cancelBtn.textContent = '刷新';
        cancelBtn.onclick = reload;
      }
      closeModal = () => {
        const btn = $$('#modal-root .modal-actions .btn-secondary')[0];
        if (btn) btn.click();
      };
    }, 0);
  }

  // ============== Audit panel ==============
  function initAudit() {
    $('#btn-activity').addEventListener('click', showAuditPanel);
  }

  async function showAuditPanel() {
    const body = el('div');
    const filters = el('div', { class: 'audit-filters' });
    const userInput = el('input', { type: 'text', placeholder: 'user', style: 'width: 100px' });
    const actionSelect = el('select');
    for (const a of ['', 'login', 'login_failed', 'read', 'save', 'delete', 'new', 'rename', 'mkdir', 'copy', 'search', 'replace']) {
      actionSelect.appendChild(el('option', { value: a, text: a || '(any action)' }));
    }
    const pathInput = el('input', { type: 'text', placeholder: 'path contains…', style: 'width: 200px' });
    const reload = el('button', { class: 'btn-secondary', text: 'Reload' });
    filters.appendChild(userInput);
    filters.appendChild(actionSelect);
    filters.appendChild(pathInput);
    filters.appendChild(reload);
    const tableBox = el('div');
    body.appendChild(filters);
    body.appendChild(tableBox);

    async function loadAudit() {
      tableBox.innerHTML = '';
      tableBox.appendChild(el('div', { class: 'spinner' }));
      const params = new URLSearchParams();
      params.set('limit', '200');
      if (userInput.value) params.set('user', userInput.value);
      if (actionSelect.value) params.set('action', actionSelect.value);
      if (pathInput.value) params.set('path', pathInput.value);
      try {
        const { data } = await api('/api/audit?' + params);
        const table = el('table', { class: 'audit-table' });
        const head = el('tr');
        for (const h of ['Time', 'User', 'Action', 'Path', 'IP']) {
          head.appendChild(el('th', { text: h }));
        }
        table.appendChild(head);
        for (const e of (data.entries || []).reverse()) {
          const tr = el('tr');
          tr.appendChild(el('td', { text: e.time }));
          tr.appendChild(el('td', { text: e.user }));
          tr.appendChild(el('td', { class: 'action', text: e.action }));
          tr.appendChild(el('td', { text: e.path || e.source || '' }));
          tr.appendChild(el('td', { text: e.ip || '' }));
          table.appendChild(tr);
        }
        tableBox.innerHTML = '';
        tableBox.appendChild(table);
        if ((data.entries || []).length === 0) {
          tableBox.appendChild(el('p', { class: 'muted', text: 'No entries match.' }));
        }
      } catch (err) {
        tableBox.innerHTML = '';
        tableBox.appendChild(el('p', { text: 'Load failed: ' + err.message }));
      }
    }
    reload.addEventListener('click', loadAudit);
    showModal({
      title: 'Activity Log',
      bodyNode: body,
      okText: 'Close',
      okClass: 'btn-secondary',
      cancelText: 'Reload',
      onOpen: loadAudit,
      onOk: ({ close }) => close({ action: 'ok' }),
    });
    // Cancel button is "Reload" — rebind.
    setTimeout(() => {
      const cancelBtn = $$('#modal-root .modal-actions button')[0];
      if (cancelBtn) {
        cancelBtn.textContent = 'Reload';
        cancelBtn.onclick = loadAudit;
      }
    }, 0);
  }

  // ============== Topbar / global handlers ==============
  function initTopbar() {
    $('#btn-refresh').addEventListener('click', refreshTree);
    $('#btn-save').addEventListener('click', saveCurrent);
    $('#btn-preview').addEventListener('click', previewDiff);
    $('#btn-favorite').addEventListener('click', toggleFavorite);
    $('#btn-logout').addEventListener('click', () => location.href = '/logout');
    const themeBtn = $('#btn-theme');
    if (themeBtn) {
      themeBtn.addEventListener('click', () => {
        state.theme = state.theme === 'light' ? 'dark' : 'light';
        localStorage.setItem('ce:theme', state.theme);
        document.documentElement.dataset.theme = state.theme;
        if (state.editor) {
          state.editor.setOption('theme', state.theme === 'light' ? 'default' : 'material-darker');
        }
        schedulePrefsPush();
      });
    }
    const pwBtn = $('#btn-passwd');
    if (pwBtn) pwBtn.addEventListener('click', showPasswordModal);
    // btn-activity and btn-search are bound in initAudit/initSearch.
  }

  async function showPasswordModal() {
    const oldInput = el('input', { type: 'password', autocomplete: 'current-password' });
    const newInput = el('input', { type: 'password', autocomplete: 'new-password' });
    const confirmInput = el('input', { type: 'password', autocomplete: 'new-password' });
    const field = (label, input) => el('label', { class: 'field' },
      el('span', { class: 'field-label', text: label }), input);
    const body = el('div', {},
      field('当前密码', oldInput),
      field('新密码（至少 8 位）', newInput),
      field('确认新密码', confirmInput)
    );
    await showModal({
      title: '修改密码',
      bodyNode: body,
      okText: '修改密码',
      onOk: async ({ errorBox, close }) => {
        if (!oldInput.value || !newInput.value) {
          errorBox.textContent = '请填写当前密码和新密码';
          return;
        }
        if (newInput.value !== confirmInput.value) {
          errorBox.textContent = '两次输入的新密码不一致';
          return;
        }
        try {
          await api('/api/user/password', {
            method: 'POST',
            json: { old: oldInput.value, new: newInput.value },
          });
          close({ action: 'ok' });
          toast('success', '密码已修改，其他设备已强制下线');
        } catch (e) {
          errorBox.textContent = e.message;
        }
      },
    });
  }

  function initKeyboard() {
    document.addEventListener('keydown', e => {
      // Command palette on '?'
      if (e.key === '?' && !isTextInput(e.target)) {
        e.preventDefault();
        showShortcuts();
      }
      // Ctrl/Cmd+F focuses search.
      if ((e.ctrlKey || e.metaKey) && e.key === 'f' && !isTextInput(e.target)) {
        e.preventDefault();
        $('#search-input').focus();
      }
      // Ctrl/Cmd+P quick file open (just focuses tree filter).
      if ((e.ctrlKey || e.metaKey) && e.key === 'p' && !isTextInput(e.target)) {
        e.preventDefault();
        $('#tree-filter').focus();
      }
    });
    function isTextInput(t) {
      return t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable);
    }
  }

  function showShortcuts() {
    const items = [
      ['Ctrl/Cmd+S', 'Save current file'],
      ['Ctrl/Cmd+Shift+D', 'Diff preview before save'],
      ['Ctrl/Cmd+F', 'Focus search'],
      ['Ctrl/Cmd+P', 'Focus file filter'],
      ['?', 'Show this help'],
      ['Esc', 'Close modal / menu'],
      ['Right-click', 'Context menu (new/rename/delete/copy/paste)'],
      ['Click folder', 'Expand/collapse'],
    ];
    const body = el('div', { class: 'shortcuts-grid' });
    for (const [k, desc] of items) {
      body.appendChild(el('div', {},
        el('span', { text: desc }),
        el('span', { class: 'kbd', text: k })
      ));
    }
    showModal({ title: 'Keyboard Shortcuts', bodyNode: body, okText: 'Close' });
  }

  function initBeforeUnload() {
    window.addEventListener('beforeunload', e => {
      for (const [, tab] of state.tabs) {
        if (tab.dirty) {
          e.preventDefault();
          e.returnValue = '';
          return '';
        }
      }
    });
  }

  function initClickAwayCtxMenu() {
    document.addEventListener('click', e => {
      const m = $('#ctx-menu');
      if (!m.hidden && !m.contains(e.target)) hideCtxMenu();
    });
    document.addEventListener('contextmenu', e => {
      // Allow default menu outside tree.
      if (!e.target.closest('.tree-row') && !e.target.closest('#tree')) {
        // Default browser menu elsewhere — no preventDefault.
      }
    });
  }

  // ============== Init ==============
  function init() {
    loadPreferences();
    initEditor();
    initTree();
    initSidebarTabs();
    initSearch();
    initTransfer();
    initHistory();
    initAudit();
    initTopbar();
    initKeyboard();
    initBeforeUnload();
    initClickAwayCtxMenu();
    renderSmartLists();
    updateWorkspaceStats();
    // First root label (e.g. "demo") — default upload target.
    const firstRootRow = $('#tree .tree-row.dir');
    if (firstRootRow) state.firstRoot = firstRootRow.dataset.path;
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
