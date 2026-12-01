/* frpc 控制台 —— 移动端优先的单页前端 */
(() => {
  'use strict';

  /* ---------------- 基础工具 ---------------- */
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  const ICONS = {
    overview: '<path d="M4 4h7v7H4zM13 4h7v4h-7zM13 10h7v10h-7zM4 13h7v7H4z"/>',
    nodes: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
    logs: '<path d="M4 5h16v14H4z"/><path d="M8 9l3 3-3 3M13 15h4"/>',
    settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    play: '<path d="M7 4.5l13 7.5-13 7.5z"/>',
    stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
    restart: '<path d="M20 12a8 8 0 1 1-2.6-5.9"/><path d="M20 4v5h-5"/>',
    reload: '<path d="M21 12a9 9 0 1 1-2.9-6.6"/><path d="M21 3v6h-6"/>',
    edit: '<path d="M4 20h4l10-10a3 3 0 0 0-4-4L4 16z"/><path d="M13.5 5.5l4 4"/>',
    trash: '<path d="M4 7h16M9 7V5h6v2M6 7l1 13h10l1-13"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4V5a1 1 0 0 1 1-1h10v1"/>',
    x: '<path d="M6 6l12 12M18 6L6 18"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7"/>',
    alert: '<path d="M12 3l9 17H3z"/><path d="M12 9v5M12 17h.01"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/>',
    download: '<path d="M12 3v12"/><path d="M7 11l5 5 5-5"/><path d="M4 20h16"/>',
    upload: '<path d="M12 16V4"/><path d="M7 8l5-5 5 5"/><path d="M4 20h16"/>',
    back: '<path d="M15 5l-7 7 7 7"/>',
    up: '<path d="M12 19V5M6 11l6-6 6 6"/>',
    down: '<path d="M12 5v14M6 13l6 6 6-6"/>',
    shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    spark: '<path d="M13 2L4 14h6l-1 8 9-12h-6z"/>',
    more: '<circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>',
  };
  const icon = (name, cls = '') => `<svg class="${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ''}</svg>`;

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return `${n} B`;
    const u = ['KB', 'MB', 'GB', 'TB', 'PB'];
    let i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
    return `${n.toFixed(n >= 100 ? 0 : 1)} ${u[i]}`;
  }
  const fmtRate = (n) => `${fmtBytes(n)}/s`;

  // 数值和单位分开渲染，让大数字对齐更稳。
  function statBytes(n) {
    const s = fmtBytes(n);
    const i = s.lastIndexOf(' ');
    if (i < 0) return esc(s);
    return `${esc(s.slice(0, i))}<span class="unit"> ${esc(s.slice(i + 1))}</span>`;
  }

  function fmtDuration(sec) {
    sec = Math.max(0, Math.floor(Number(sec) || 0));
    const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
    if (d > 0) return `${d} 天 ${h} 小时`;
    if (h > 0) return `${h} 小时 ${m} 分`;
    if (m > 0) return `${m} 分钟`;
    return `${sec} 秒`;
  }

  const pad = (n) => String(n).padStart(2, '0');
  function fmtClock(v) {
    const d = new Date(v);
    if (isNaN(d)) return '';
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  }
  function timeAgo(v) {
    const t = new Date(v).getTime();
    if (!t) return '';
    const diff = Math.max(0, Date.now() - t) / 1000;
    if (diff < 45) return '刚刚';
    if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
    if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
    return `${Math.floor(diff / 86400)} 天前`;
  }

  /* ---------------- 状态 ---------------- */
  const S = {
    authed: false,
    data: null,
    page: 'overview',
    nodeId: null,
    tab: 'proxies',
    sig: '',
    es: null,
    esNode: null,
    logs: [],
    logsNode: '',
    logsLevel: 'all',
    logsQuery: '',
    follow: true,
    config: { nodeId: null, text: '' },
    busy: false,
    pollTimer: null,
  };

  const PHASE = {
    connected: { cls: 'ok', label: '已连接' },
    running: { cls: 'ok', label: '运行中' },
    connecting: { cls: 'warn busy', label: '连接中' },
    starting: { cls: 'warn busy', label: '启动中' },
    backoff: { cls: 'warn busy', label: '等待重启' },
    error: { cls: 'err', label: '连接异常' },
    stopped: { cls: 'idle', label: '未运行' },
  };
  const phaseInfo = (rt) => {
    if (!rt || !rt.process) return PHASE.stopped;
    return PHASE[rt.phase] || PHASE.stopped;
  };

  const PROXY_STATUS = {
    running: { cls: 'ok', label: '运行中' },
    waiting: { cls: 'idle', label: '等待中' },
    'start error': { cls: 'err', label: '启动失败' },
    error: { cls: 'err', label: '异常' },
    disabled: { cls: 'idle', label: '已停用' },
    stopped: { cls: 'idle', label: '未运行' },
  };
  const proxyStatus = (st) => PROXY_STATUS[st] || { cls: 'idle', label: st || '未知' };

  /* ---------------- API ---------------- */
  async function api(path, opts = {}) {
    const init = { credentials: 'same-origin', headers: {}, ...opts };
    if (opts.body !== undefined) {
      init.body = JSON.stringify(opts.body);
      init.headers['Content-Type'] = 'application/json';
    }
    const res = await fetch(path, init);
    if (res.status === 401) {
      S.authed = false;
      stopPoll();
      showLogin();
      throw new Error('登录已过期');
    }
    let payload = null;
    const ct = res.headers.get('content-type') || '';
    if (ct.includes('application/json')) payload = await res.json().catch(() => null);
    if (!res.ok) throw new Error((payload && payload.error) || `请求失败 (${res.status})`);
    return payload;
  }

  /* ---------------- 主题 ---------------- */
  const themeMedia = window.matchMedia('(prefers-color-scheme: dark)');

  function preferredTheme() {
    return localStorage.getItem('frpc-theme') || (S.data && S.data.settings.theme) || 'auto';
  }
  function applyTheme() {
    const pref = preferredTheme();
    const dark = pref === 'dark' || (pref === 'auto' && themeMedia.matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    const meta = document.querySelector('meta[name="theme-color"]:not([media])');
    if (!meta) {
      const m = document.createElement('meta');
      m.name = 'theme-color';
      m.content = dark ? '#0a0f1c' : '#f4f7fc';
      document.head.appendChild(m);
    } else {
      meta.content = dark ? '#0a0f1c' : '#f4f7fc';
    }
  }
  themeMedia.addEventListener('change', () => { if (preferredTheme() === 'auto') applyTheme(); });

  /* ---------------- 启动 ---------------- */
  async function boot() {
    applyTheme();
    bindLogin();
    try {
      const s = await api('/api/session');
      if (!s.authenticated) {
        showLogin();
        return;
      }
      S.authed = true;
      await loadState();
      showApp();
      startPoll();
      route();
    } catch {
      showLogin();
    }
  }

  function showLogin() {
    $('#boot').hidden = true;
    $('#app').hidden = true;
    $('#login').hidden = false;
    // 桌面端直接聚焦密码框；移动端不自动弹键盘。
    if (window.matchMedia('(pointer: fine)').matches) {
      setTimeout(() => $('#login input[name=password]')?.focus(), 80);
    }
  }

  function showApp() {
    $('#boot').hidden = true;
    $('#login').hidden = true;
    $('#app').hidden = false;
    buildChrome();
  }

  function bindLogin() {
    $('#login-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      const btn = $('#login-submit');
      const errEl = $('#login-error');
      errEl.hidden = true;
      btn.disabled = true;
      btn.textContent = '登录中…';
      try {
        await api('/api/login', { method: 'POST', body: { username: fd.get('username'), password: fd.get('password') } });
        S.authed = true;
        await loadState();
        showApp();
        startPoll();
        if (!location.hash) location.hash = '#/overview';
        route();
        e.target.reset();
        e.target.elements.username.value = 'admin';
      } catch (err) {
        errEl.textContent = err.message;
        errEl.hidden = false;
      } finally {
        btn.disabled = false;
        btn.textContent = '登录';
      }
    });

    $('[data-toggle-password]').addEventListener('click', () => {
      const input = $('#login input[name=password]');
      input.type = input.type === 'password' ? 'text' : 'password';
    });
  }

  /* ---------------- 数据轮询 ---------------- */
  async function loadState() {
    S.data = await api('/api/state');
    applyTheme();
    renderChrome();
    render();
  }

  function startPoll() {
    stopPoll();
    S.pollTimer = setInterval(async () => {
      if (!S.authed || document.hidden) return;
      try {
        S.data = await api('/api/state');
        renderChrome();
        render();
      } catch { /* 网络抖动忽略，下次再试 */ }
    }, 3000);
  }
  function stopPoll() {
    if (S.pollTimer) clearInterval(S.pollTimer);
    S.pollTimer = null;
  }

  /* ---------------- 路由 ---------------- */
  function route() {
    const raw = location.hash.replace(/^#\/?/, '');
    const parts = raw.split('/').filter(Boolean);
    S.page = parts[0] || 'overview';
    S.nodeId = null;
    S.tab = 'proxies';
    if (S.page === 'nodes' && parts[1]) {
      S.nodeId = parts[1];
      S.tab = parts[2] || 'proxies';
    }
    if (!['overview', 'nodes', 'logs', 'settings'].includes(S.page)) S.page = 'overview';
    S.sig = '';
    renderChrome();
    render();
    $('#view').scrollTop = 0;
    manageSSE();
  }

  window.addEventListener('hashchange', route);

  /* ---------------- 顶栏 / 导航 ---------------- */
  const NAV = [
    { id: 'overview', label: '概览', icon: 'overview', href: '#/overview' },
    { id: 'nodes', label: '节点', icon: 'nodes', href: '#/nodes' },
    { id: 'logs', label: '日志', icon: 'logs', href: '#/logs' },
    { id: 'settings', label: '设置', icon: 'settings', href: '#/settings' },
  ];

  function buildChrome() {
    $('#side-nav').innerHTML = NAV.map((n) => `
      <button class="nav-item" data-href="${n.href}">${icon(n.icon)}<span>${n.label}</span></button>`).join('');
    $('#tabbar').innerHTML = NAV.map((n) => `
      <button class="tab-item" data-href="${n.href}">${icon(n.icon)}<span>${n.label}</span></button>`).join('');
    $('#logout-btn').addEventListener('click', logout);
    $('#theme-btn').addEventListener('click', () => {
      const now = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      localStorage.setItem('frpc-theme', now);
      applyTheme();
      if (S.page === 'settings') { S.sig = ''; render(); }
      toast(now === 'dark' ? '已切换到深色模式' : '已切换到浅色模式', 'info');
    });
  }

  function renderChrome() {
    const node = S.data?.nodes?.find((n) => n.id === S.nodeId);
    const titles = {
      overview: ['概览', '运行状态与系统资源'],
      nodes: ['节点', '管理 frps 节点与 frpc 进程'],
      logs: ['日志', '实时 frpc 输出'],
      settings: ['设置', '面板、日志与运行参数'],
    };
    let title = titles[S.page]?.[0] || '概览';
    let sub = titles[S.page]?.[1] || '';
    if (S.nodeId) {
      title = node ? node.name : '节点详情';
      sub = node ? `${node.serverAddr}:${node.serverPort}` : '';
    }
    $('#page-title').textContent = title;
    $('#page-sub').textContent = sub;
    if (S.data?.settings?.siteName) document.title = `${S.data.settings.siteName} · ${title}`;

    $$('.nav-item').forEach((el) => el.classList.toggle('active', el.dataset.href === `#/${S.page}` || (S.page === 'nodes' && el.dataset.href === '#/nodes')));
    $$('.tab-item').forEach((el) => el.classList.toggle('active', el.dataset.href === `#/${S.page}`));

    const sum = S.data?.summary;
    const pill = $('#conn-pill');
    if (sum) {
      const running = sum.running || 0;
      const total = sum.nodes || 0;
      pill.querySelector('span').textContent = `${running}/${total} 节点运行`;
      pill.querySelector('i').className = `dot ${running > 0 ? 'ok' : 'idle'}`;
    }
    const foot = $('#sidebar-foot');
    if (foot && S.data) {
      foot.innerHTML = `v${esc(S.data.version)} · frpc ${esc(S.data.frpcVersion || '—')}<br>${esc(S.data.system?.hostname || '')}`;
    }
  }

  async function logout() {
    try { await api('/api/logout', { method: 'POST' }); } catch { /* ignore */ }
    S.authed = false;
    stopPoll();
    closeSSE();
    showLogin();
  }

  /* ---------------- 渲染入口 ---------------- */
  function render() {
    if (!S.data) return;
    const view = $('#view');
    if (!view) return;
    const active = document.activeElement;
    if (active && view.contains(active) && /^(INPUT|TEXTAREA|SELECT)$/.test(active.tagName)) return;

    const sig = signature();
    if (sig === S.sig) return;
    S.sig = sig;
    const scroll = view.scrollTop;

    let html = '';
    if (S.page === 'overview') html = renderOverview();
    else if (S.page === 'nodes') html = S.nodeId ? renderNodeDetail() : renderNodes();
    else if (S.page === 'logs') html = renderLogsPage();
    else html = renderSettings();

    view.innerHTML = `<div class="fade-in">${html}</div>`;
    view.scrollTop = scroll;
    afterRender();
  }

  function signature() {
    const d = S.data;
    const sys = d.system || {};
    const base = `${S.page}|${S.nodeId}|${S.tab}|${d.settings.theme}|${d.settings.siteName}`;
    if (S.page === 'overview') {
      const nodes = (d.nodes || []).map((n) => `${n.id}:${n.runtime.phase}:${n.runtime.process}:${n.proxyStates.filter((p) => p.status === 'running').length}:${n.proxies.length}`).join(',');
      return `${base}|${JSON.stringify(d.summary)}|${nodes}|${Math.round(sys.cpuPercent || 0)}|${Math.round((sys.memUsed / (sys.memTotal || 1)) * 100)}|${Math.round((sys.netRxRate || 0) / 1024)}|${Math.round((sys.netTxRate || 0) / 1024)}|${d.events.length}|${d.events[0]?.msg || ''}`;
    }
    if (S.page === 'nodes' && !S.nodeId) {
      return base + (d.nodes || []).map((n) => `${n.id}:${n.name}:${n.runtime.phase}:${n.runtime.process}:${n.runtime.pid}:${n.proxyStates.filter((p) => p.status === 'running').length}:${n.enabled}`).join(',');
    }
    if (S.page === 'nodes' && S.nodeId) {
      const n = d.nodes.find((x) => x.id === S.nodeId);
      if (!n) return base + 'missing';
      const states = (n.proxyStates || []).map((p) => `${p.name}:${p.status}:${p.curConns}:${p.todayIn}:${p.todayOut}`).join(',');
      return `${base}|${JSON.stringify({ ...n, runtime: { ...n.runtime, updatedAt: '' } })}|${states}|${S.config.nodeId}:${S.config.text.length}`;
    }
    if (S.page === 'settings') return base + (d.nodes || []).length;
    return base;
  }

  function afterRender() {
    if (S.page === 'logs' || (S.page === 'nodes' && S.tab === 'logs')) {
      ensureLogsLoaded();
      paintTerminal(true);
    }
    const settingsForm = $('form[data-form="settings"]');
    if (settingsForm) bindSettingsForm(settingsForm);
  }

  /* ---------------- 概览 ---------------- */
  function renderOverview() {
    const d = S.data;
    const sum = d.summary;
    const sys = d.system || {};
    const memPct = sys.memTotal ? (sys.memUsed / sys.memTotal) * 100 : 0;
    const diskPct = sys.diskTotal ? (sys.diskUsed / sys.diskTotal) * 100 : 0;
    const nodes = d.nodes || [];
    const onlineNodes = nodes.filter((n) => n.runtime.process);

    const tiles = [
      {
        label: '运行节点', icon: 'nodes',
        value: `${sum.running}<span class="unit"> / ${sum.nodes}</span>`,
        sub: sum.nodes === 0 ? '还没有节点' : `${onlineNodes.filter((n) => n.runtime.phase === 'connected').length} 个已连上 frps`,
      },
      {
        label: '代理在线', icon: 'spark',
        value: `${sum.online}<span class="unit"> / ${sum.proxies}</span>`,
        sub: sum.proxyErrors > 0 ? `${sum.proxyErrors} 个启动失败` : '全部正常',
      },
      {
        label: '今日流量', icon: 'down',
        value: statBytes(sum.trafficIn),
        sub: sum.proxies === 0
          ? '还没有代理'
          : `上行 ${fmtBytes(sum.trafficOut)}${!nodes.some((n) => n.dashURL) ? ' · 需配置 frps 面板' : ''}`,
      },
      {
        label: '当前连接', icon: 'up',
        value: `${sum.conns}`,
        sub: '所有节点合计',
      },
    ];

    return `
      <div class="stat-grid">
        ${tiles.map((t) => `
          <div class="stat">
            <div class="stat-label">${icon(t.icon)}${esc(t.label)}</div>
            <div class="stat-value">${t.value}</div>
            <div class="stat-sub">${esc(t.sub)}</div>
          </div>`).join('')}
      </div>

      <div class="card">
        <div class="card-head"><div class="card-title">NAS 状态</div><div class="card-actions tiny muted">${esc(sys.platform || '')} · ${esc(sys.arch || '')}</div></div>
        <div class="card-body">
          <div class="mini-grid">
            <div class="mini">
              <div class="mini-label"><span>CPU</span><span>${sys.cpuCores ? `${sys.cpuCores} 核` : ''}</span></div>
              <div class="mini-value">${(sys.cpuPercent || 0).toFixed(1)}<small>%</small></div>
              <div class="bar ${(sys.cpuPercent || 0) > 90 ? 'danger' : (sys.cpuPercent || 0) > 75 ? 'warn' : ''}"><i style="width:${Math.min(100, sys.cpuPercent || 0)}%"></i></div>
            </div>
            <div class="mini">
              <div class="mini-label"><span>内存</span><span>${fmtBytes(sys.memUsed)} / ${fmtBytes(sys.memTotal)}</span></div>
              <div class="mini-value">${memPct.toFixed(0)}<small>%</small></div>
              <div class="bar ${memPct > 88 ? 'danger' : memPct > 70 ? 'warn' : ''}"><i style="width:${Math.min(100, memPct)}%"></i></div>
            </div>
            <div class="mini">
              <div class="mini-label"><span>网络</span><span>↑${fmtRate(sys.netTxRate)}</span></div>
              <div class="mini-value">↓${fmtRate(sys.netRxRate)}</div>
              <div class="mini-label"><span>累计</span><span>↓${fmtBytes(sys.netRxBytes)} ↑${fmtBytes(sys.netTxBytes)}</span></div>
            </div>
            <div class="mini">
              <div class="mini-label"><span>磁盘</span><span>${fmtBytes(sys.diskUsed)} / ${fmtBytes(sys.diskTotal)}</span></div>
              <div class="mini-value">${diskPct.toFixed(0)}<small>%</small></div>
              <div class="bar ${diskPct > 92 ? 'danger' : diskPct > 80 ? 'warn' : ''}"><i style="width:${Math.min(100, diskPct)}%"></i></div>
            </div>
          </div>
          <div class="hr"></div>
          <div class="row wrap tiny muted" style="gap:14px">
            <span>负载 ${(sys.load1 || 0).toFixed(2)} / ${(sys.load5 || 0).toFixed(2)} / ${(sys.load15 || 0).toFixed(2)}</span>
            <span>已运行 ${fmtDuration(sys.uptimeSec)}</span>
            <span>${esc(sys.hostname || '')}</span>
            <span>内核 ${esc(sys.kernel || '')}</span>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div class="card-title">节点</div>
          <div class="card-actions">
            ${nodes.length ? `<button class="btn btn-sm" data-href="#/nodes">查看全部</button>` : ''}
          </div>
        </div>
        <div class="card-body">
          ${nodes.length ? `<div class="node-list">${nodes.map((n) => nodeCard(n, true)).join('')}</div>` : emptyState('nodes', '还没有节点', '添加一个 frps 节点开始使用', 'node-add', '添加节点')}
        </div>
      </div>

      <div class="card">
        <div class="card-head"><div class="card-title">最近事件</div></div>
        <div class="card-body">
          ${d.events.length ? d.events.slice(0, 8).map(eventRow).join('') : `<p class="tiny muted" style="margin:0">暂无事件</p>`}
        </div>
      </div>
    `;
  }

  function emptyState(iconName, title, sub, action, actionLabel) {
    return `<div class="empty">${icon(iconName)}<p>${esc(title)}</p>${sub ? `<p class="tiny">${esc(sub)}</p>` : ''}${action ? `<button class="btn btn-sm btn-primary" data-action="${action}">${esc(actionLabel)}</button>` : ''}</div>`;
  }

  function eventRow(e) {
    const cls = e.level === 'error' ? 'err' : e.level === 'warn' ? 'warn' : 'ok';
    return `<div class="event"><span class="dot ${cls}" style="margin-top:6px"></span><span class="event-time">${timeAgo(e.time)}</span><span class="grow">${esc(e.msg)}</span></div>`;
  }

  /* ---------------- 节点列表 ---------------- */
  function nodeCard(n, flat = false) {
    const rt = n.runtime || {};
    const ph = phaseInfo(rt);
    const states = n.proxyStates || [];
    const online = states.filter((p) => p.status === 'running').length;
    const total = (n.proxies || []).length;
    return `
      <article class="card node-card${flat ? ' flat' : ''}" data-href="#/nodes/${encodeURIComponent(n.id)}">
        <div class="node-card-head">
          <span class="dot ${ph.cls}"></span>
          <div class="grow">
            <div class="row wrap" style="gap:6px">
              <span class="node-name">${esc(n.name)}</span>
              ${n.note ? `<span class="badge">${esc(n.note)}</span>` : ''}
              ${!n.enabled ? '<span class="badge">已停用</span>' : ''}
            </div>
            <div class="node-addr">${esc(n.serverAddr)}:${n.serverPort}</div>
          </div>
          <div class="node-actions">
            ${rt.process
              ? `<button class="btn btn-sm" data-action="node-stop" data-id="${n.id}">停止</button>`
              : `<button class="btn btn-sm btn-primary" data-action="node-start" data-id="${n.id}">启动</button>`}
          </div>
        </div>
        <div class="node-meta">
          <span>代理 ${online}/${total} 在线</span>
          <span>${esc(ph.label)}</span>
          ${n.dashURL && rt.dashOk
            ? `<span>今日 ↓${fmtBytes(rt.trafficIn)} ↑${fmtBytes(rt.trafficOut)}</span>`
            : rt.pid ? `<span>pid ${rt.pid}</span>` : ''}
          ${rt.restarts > 0 ? `<span>重启 ${rt.restarts} 次</span>` : ''}
        </div>
        ${rt.lastError ? `<div class="tiny" style="color:var(--warn);word-break:break-word">${esc(rt.lastError)}</div>` : ''}
      </article>`;
  }

  function renderNodes() {
    const nodes = S.data.nodes || [];
    return `
      <div class="row">
        <div class="tiny muted grow">共 ${nodes.length} 个节点，${nodes.filter((n) => n.runtime.process).length} 个运行中</div>
        <button class="btn btn-sm btn-primary" data-action="node-add">${icon('plus')}添加节点</button>
      </div>
      ${nodes.length
        ? `<div style="display:grid;gap:10px">${nodes.map(nodeCard).join('')}</div>`
        : emptyState('nodes', '还没有节点', '添加 frps 地址和 token 即可开始', 'node-add', '添加节点')}
    `;
  }

  /* ---------------- 节点详情 ---------------- */
  function renderNodeDetail() {
    const n = (S.data.nodes || []).find((x) => x.id === S.nodeId);
    if (!n) return emptyState('alert', '节点不存在', '它可能已被删除', null, null);
    const rt = n.runtime || {};
    const ph = phaseInfo(rt);
    const tabs = [
      { id: 'proxies', label: '代理' },
      { id: 'config', label: '配置' },
      { id: 'logs', label: '日志' },
      { id: 'settings', label: '设置' },
    ];
    return `
      <div class="row">
        <button class="icon-btn" data-href="#/nodes" aria-label="返回">${icon('back')}</button>
        <div class="grow row wrap" style="gap:8px;min-width:0">
          <span class="dot ${ph.cls}"></span>
          <span class="badge ${rt.phase === 'connected' ? 'badge-success' : ''}">${esc(ph.label)}</span>
          ${rt.pid ? `<span class="tiny muted">pid ${rt.pid}</span>` : ''}
          <span class="tiny muted">代理 ${(n.proxyStates || []).filter((p) => p.status === 'running').length}/${(n.proxies || []).length}</span>
        </div>
        ${rt.process
          ? `<button class="btn btn-sm" data-action="node-stop" data-id="${n.id}">停止</button>`
          : `<button class="btn btn-sm btn-primary" data-action="node-start" data-id="${n.id}">启动</button>`}
      </div>

      <div class="row wrap" style="gap:6px">
        <button class="btn btn-sm" data-action="node-reload" data-id="${n.id}">${icon('reload')}重载</button>
        <button class="btn btn-sm" data-action="node-restart" data-id="${n.id}">${icon('restart')}重启</button>
        <button class="btn btn-sm" data-action="node-edit" data-id="${n.id}">${icon('edit')}编辑</button>
        <button class="btn btn-sm btn-danger" data-action="node-delete" data-id="${n.id}">${icon('trash')}删除</button>
      </div>

      <div class="tabs">
        ${tabs.map((t) => `<button class="tab-btn ${S.tab === t.id ? 'active' : ''}" data-action="tab" data-tab="${t.id}">${t.label}</button>`).join('')}
      </div>

      ${S.tab === 'proxies' ? renderProxies(n) : ''}
      ${S.tab === 'config' ? renderConfig(n) : ''}
      ${S.tab === 'logs' ? renderLogPanel(n.id) : ''}
      ${S.tab === 'settings' ? renderNodeSettings(n) : ''}
    `;
  }

  function renderProxies(n) {
    const states = {};
    (n.proxyStates || []).forEach((p) => { states[p.name] = p; });
    const list = n.proxies || [];
    return `
      <div class="row">
        <div class="tiny muted grow">${list.filter((p) => p.enabled).length}/${list.length} 个已启用</div>
        <button class="btn btn-sm" data-action="probe-open" data-id="${n.id}">${icon('search')}扫描本机</button>
        <button class="btn btn-sm btn-primary" data-action="proxy-add" data-id="${n.id}">${icon('plus')}添加代理</button>
      </div>
      <div class="card">
        <div class="card-body" style="padding-top:8px">
          ${list.length ? list.map((p) => proxyRow(n, p, states[p.name])).join('') : emptyState('logs', '还没有代理', '添加一条 TCP 或 HTTP 穿透规则', 'proxy-add', '添加代理')}
        </div>
      </div>
    `;
  }

  function proxyDestination(p) {
    if (p.type === 'http' || p.type === 'https') {
      const domains = [...(p.customDomains || []), p.subdomain ? `${p.subdomain}.` : ''].filter(Boolean).join(', ');
      return `${domains || '未设置域名'} → ${p.localIP}:${p.localPort}`;
    }
    return `${p.localIP}:${p.localPort} → :${p.remotePort}`;
  }

  function proxyRow(n, p, st) {
    const s = proxyStatus(st ? st.status : p.enabled ? 'waiting' : 'disabled');
    const meta = [{ text: s.label, cls: s.cls }];
    if (st && (st.todayIn || st.todayOut)) meta.push({ text: `↓${fmtBytes(st.todayIn)} ↑${fmtBytes(st.todayOut)}` });
    if (st && st.curConns > 0) meta.push({ text: `${st.curConns} 个连接` });
    if (p.bandwidthLimit) meta.push({ text: `限速 ${p.bandwidthLimit}` });
    if (p.maxConns > 0) meta.push({ text: `限连 ${p.maxConns}` });
    return `
      <div class="proxy-row" data-action="proxy-edit" data-id="${n.id}" data-pid="${p.id}">
        <span class="dot ${s.cls}" title="${esc(s.label)}"></span>
        <div class="proxy-main">
          <div class="proxy-name">
            ${p.note
              ? `<span class="name">${esc(p.note)}</span><span class="id-tag">ID:${esc(p.name)}</span>`
              : `<span class="name">${esc(p.name)}</span>`}
            <span class="badge badge-type">${esc(p.type)}</span>
          </div>
          <div class="proxy-sub">${esc(proxyDestination(p))}</div>
          ${meta.length ? `<div class="proxy-meta">${meta.map((m) => `<span class="${m.cls ? `state-${m.cls}` : ''}">${esc(m.text)}</span>`).join('')}</div>` : ''}
          ${st && st.err ? `<div class="tiny" style="color:var(--danger);word-break:break-word;margin-top:3px">${esc(st.err)}</div>` : ''}
        </div>
        <div class="proxy-side">
          <button class="sw ${p.enabled ? 'on' : ''}" data-action="proxy-toggle" data-id="${n.id}" data-pid="${p.id}" aria-label="启用/停用" role="switch" aria-checked="${p.enabled}"></button>
          <button class="icon-btn" data-action="proxy-edit" data-id="${n.id}" data-pid="${p.id}" aria-label="编辑">${icon('edit')}</button>
        </div>
      </div>`;
  }

  function renderConfig(n) {
    if (S.config.nodeId !== n.id) {
      loadConfig(n.id);
      return `<div class="card"><div class="card-body"><p class="tiny muted">正在读取配置…</p></div></div>`;
    }
    return `
      <div class="code-head">
        <span class="tiny muted grow mono">configs/${esc(n.id)}/frpc.toml</span>
        <button class="btn btn-sm" data-action="config-copy">${icon('copy')}复制</button>
        <button class="btn btn-sm" data-action="config-download">${icon('download')}下载</button>
      </div>
      <pre class="code">${esc(S.config.text)}</pre>
      <p class="tiny muted">面板自动生成，修改请在「代理 / 设置」里操作。</p>
    `;
  }

  function renderNodeSettings(n) {
    const rt = n.runtime || {};
    const kv = [
      ['frps 地址', `${n.serverAddr}:${n.serverPort}`],
      ['认证方式', n.authMethod],
      ['传输协议', `${n.protocol}${n.tlsEnable ? ' + TLS' : ''}`],
      ['连接池', n.poolCount || '默认'],
      ['心跳', `${n.heartbeatInterval}s / ${n.heartbeatTimeout}s`],
      ['管理端口', `${n.adminPort}（${n.adminUser}）`],
      ['面板地址', n.dashURL || '未配置'],
      ['进程', rt.process ? `运行中 · pid ${rt.pid}` : '未运行'],
      ['启动时间', rt.process ? new Date(rt.startedAt).toLocaleString('zh-CN') : '—'],
      ['重启次数', `${rt.restarts || 0}`],
    ];
    return `
      <div class="card">
        <div class="card-head"><div class="card-title">节点参数</div><div class="card-actions"><button class="btn btn-sm" data-action="node-edit" data-id="${n.id}">${icon('edit')}编辑</button></div></div>
        <div class="card-body">
          <dl class="kv">${kv.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('')}</dl>
          ${n.note ? `<div class="hr"></div><p class="tiny muted" style="margin:0">${esc(n.note)}</p>` : ''}
        </div>
      </div>
      <div class="card">
        <div class="card-head"><div class="card-title">诊断</div></div>
        <div class="card-body" style="display:grid;gap:8px">
          <div class="row wrap">
            <button class="btn btn-sm" data-action="test-frps" data-id="${n.id}">测试 frps 连通性</button>
            <span class="tiny muted" id="test-out"></span>
          </div>
          <p class="tiny muted" style="margin:0">frpc 运行在 NAS 本机（host 网络），127.0.0.1 指向 NAS 自己。</p>
        </div>
      </div>
      <div class="card">
        <div class="card-body">
          <button class="btn btn-danger btn-block" data-action="node-delete" data-id="${n.id}">${icon('trash')}删除这个节点</button>
        </div>
      </div>
    `;
  }

  async function loadConfig(nodeId) {
    try {
      const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/config`, { credentials: 'same-origin' });
      if (!res.ok) throw new Error('读取失败');
      const text = await res.text();
      S.config = { nodeId, text };
      S.sig = '';
      render();
    } catch (e) {
      S.config = { nodeId, text: `# ${e.message}` };
      S.sig = '';
      render();
    }
  }

  /* ---------------- 日志 ---------------- */
  function renderLogsPage() {
    const nodes = S.data.nodes || [];
    return `
      <div class="log-toolbar">
        <div class="chiprow grow" style="min-width:0">
          <button class="chip ${S.logsNode === '' ? 'active' : ''}" data-action="log-node" data-node="">全部</button>
          ${nodes.map((n) => `<button class="chip ${S.logsNode === n.id ? 'active' : ''}" data-action="log-node" data-node="${n.id}">${esc(n.name)}</button>`).join('')}
        </div>
      </div>
      ${renderLogPanel(S.logsNode)}
    `;
  }

  function renderLogPanel(nodeId) {
    return `
      <div class="log-toolbar">
        <div class="search">
          ${icon('search')}
          <input class="input" id="log-search" placeholder="搜索日志…" value="${esc(S.logsQuery)}" autocapitalize="none" autocorrect="off" spellcheck="false">
        </div>
        <div class="seg">
          ${[['all', '全部'], ['info', '信息'], ['warn', '警告'], ['error', '错误']].map(([k, l]) => `<button class="${S.logsLevel === k ? 'active' : ''}" data-action="log-level" data-level="${k}">${l}</button>`).join('')}
        </div>
      </div>
      <div class="term" id="term" data-node="${esc(nodeId)}" aria-live="off"></div>
      <div class="row wrap" style="margin-top:10px;gap:6px">
        <button class="chip ${S.follow ? 'active' : ''}" data-action="log-follow">自动滚动</button>
        <div class="right row" style="gap:6px">
          <button class="btn btn-sm" data-action="log-download">${icon('download')}下载</button>
          <button class="btn btn-sm" data-action="log-clear">清空</button>
        </div>
      </div>
    `;
  }

  async function ensureLogsLoaded() {
    const node = S.page === 'logs' ? S.logsNode : S.nodeId;
    if (S.logsLoadedFor === node) return;
    S.logsLoadedFor = node;
    S.logs = [];
    try {
      const res = await api(`/api/logs?node=${encodeURIComponent(node)}&limit=400`);
      S.logs = res.lines || [];
      paintTerminal(true);
    } catch { /* ignore */ }
    if (S.page === 'logs') manageSSE();
  }

  function manageSSE() {
    const onLogs = S.page === 'logs' || (S.page === 'nodes' && S.tab === 'logs');
    if (!onLogs) { closeSSE(); return; }
    const node = S.page === 'logs' ? S.logsNode : S.nodeId;
    if (S.es && S.esNode === node) return;
    closeSSE();
    S.esNode = node;
    try {
      S.es = new EventSource(`/api/logs/stream?node=${encodeURIComponent(node)}`);
      S.es.onmessage = (ev) => {
        try {
          const line = JSON.parse(ev.data);
          addLog(line);
        } catch { /* ignore */ }
      };
    } catch { /* EventSource 不可用 */ }
  }

  function closeSSE() {
    if (S.es) S.es.close();
    S.es = null;
    S.esNode = null;
  }

  function addLog(line) {
    S.logs.push(line);
    if (S.logs.length > 800) S.logs.splice(0, S.logs.length - 800);
    if (matchesLogFilter(line)) appendLogLine(line);
  }

  function matchesLogFilter(line) {
    if (S.logsLevel !== 'all' && line.level !== S.logsLevel) return false;
    if (S.logsQuery && !line.text.toLowerCase().includes(S.logsQuery.toLowerCase())) return false;
    return true;
  }

  function paintTerminal(reset) {
    const term = $('#term');
    if (!term) return;
    if (reset) {
      const html = S.logs.filter(matchesLogFilter).map(logLineHtml).join('');
      term.innerHTML = html || `<div class="tiny" style="color:#5b6d8c;padding:8px">暂无日志</div>`;
    }
    if (S.follow) term.scrollTop = term.scrollHeight;
  }

  function logLineHtml(line) {
    return `<div class="term-line lvl-${esc(line.level)}"><span class="term-time">${fmtClock(line.time)}</span><span>${esc(line.text)}</span></div>`;
  }

  function appendLogLine(line) {
    const term = $('#term');
    if (!term) return;
    const empty = term.querySelector('.tiny');
    if (empty) term.innerHTML = '';
    term.insertAdjacentHTML('beforeend', logLineHtml(line));
    while (term.children.length > 600) term.removeChild(term.firstElementChild);
    if (S.follow) term.scrollTop = term.scrollHeight;
  }

  /* ---------------- 设置 ---------------- */
  function renderSettings() {
    const cfg = S.data.settings;
    const d = S.data;
    return `
      <form data-form="settings" class="settings-form" autocomplete="off">
        <div class="card">
          <div class="card-head"><div class="card-title">面板</div></div>
          <div class="card-body form-grid">
            <label class="field"><span class="field-label">站点名称</span><input class="input" name="siteName" value="${esc(cfg.siteName)}" maxlength="40"></label>
            <div class="grid-2">
              <label class="field"><span class="field-label">外观</span>
                <select class="select" name="theme">
                  ${[['auto', '跟随系统'], ['light', '浅色'], ['dark', '深色']].map(([v, l]) => `<option value="${v}" ${cfg.theme === v ? 'selected' : ''}>${l}</option>`).join('')}
                </select>
              </label>
              <label class="field"><span class="field-label">登录有效期（小时）</span><input class="input" type="number" inputmode="numeric" name="sessionHours" value="${cfg.sessionHours}" min="1" max="720"></label>
            </div>
            <div class="grid-2">
              <label class="field"><span class="field-label">登录失败上限</span><input class="input" type="number" inputmode="numeric" name="loginMaxFail" value="${cfg.loginMaxFail}" min="1" max="100"></label>
              <label class="field"><span class="field-label">锁定时长（分钟）</span><input class="input" type="number" inputmode="numeric" name="loginLockMinutes" value="${cfg.loginLockMinutes}" min="1" max="1440"></label>
            </div>
            <label class="field"><span class="field-label">IP 白名单（每行一个 IP 或 CIDR，留空不限制）</span>
              <textarea class="textarea" name="allowedCIDRs" rows="2" placeholder="192.168.31.0/24">${esc((cfg.allowedCIDRs || []).join('\n'))}</textarea>
            </label>
            <div class="row"><button type="button" class="btn btn-sm" data-action="password-change">${icon('shield')}修改登录密码</button></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><div class="card-title">日志</div><div class="card-actions tiny muted">清理周期 6 小时</div></div>
          <div class="card-body form-grid">
            <div class="grid-2">
              <label class="field"><span class="field-label">日志保留天数</span><input class="input" type="number" inputmode="numeric" name="logRetentionDays" value="${cfg.logRetentionDays}" min="1" max="365"></label>
              <label class="field"><span class="field-label">frpc 日志级别</span>
                <select class="select" name="frpcLogLevel">
                  ${[['trace', 'trace'], ['debug', 'debug'], ['info', 'info'], ['warn', 'warn'], ['error', 'error']].map(([v]) => `<option value="${v}" ${cfg.frpcLogLevel === v ? 'selected' : ''}>${v}</option>`).join('')}
                </select>
              </label>
            </div>
            <label class="field"><span class="field-label">单个日志轮转大小（MB）</span><input class="input" type="number" inputmode="numeric" name="frpcLogMaxMB" value="${cfg.frpcLogMaxMB}" min="1" max="500"></label>
            <div class="row wrap">
              <button type="button" class="btn btn-sm" data-action="cleanup">${icon('trash')}立即清理过期日志</button>
              <span class="tiny muted">删除超过保留天数的日志文件与历史快照</span>
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><div class="card-title">运行</div></div>
          <div class="card-body form-grid">
            <div class="grid-2">
              <label class="field"><span class="field-label">状态刷新（秒）</span><input class="input" type="number" inputmode="numeric" name="pollIntervalSec" value="${cfg.pollIntervalSec}" min="2" max="60"></label>
              <label class="field"><span class="field-label">停止超时（秒）</span><input class="input" type="number" inputmode="numeric" name="stopTimeoutSec" value="${cfg.stopTimeoutSec}" min="1" max="60"></label>
            </div>
            <label class="row" style="justify-content:space-between;gap:12px">
              <span class="field-label" style="margin:0">进程看门狗（异常退出自动重启）</span>
              <span class="switch"><input type="checkbox" name="watchdog" ${cfg.watchdog ? 'checked' : ''}><span class="track"></span></span>
            </label>
            <div class="grid-2">
              <label class="field"><span class="field-label">重启退避基数（秒）</span><input class="input" type="number" inputmode="numeric" name="restartBackoffSec" value="${cfg.restartBackoffSec}" min="1" max="60"></label>
              <label class="field"><span class="field-label">最大重试次数（0 = 无限）</span><input class="input" type="number" inputmode="numeric" name="restartMaxRetries" value="${cfg.restartMaxRetries}" min="0" max="100"></label>
            </div>
            <label class="row" style="justify-content:space-between;gap:12px">
              <span class="field-label" style="margin:0">面板启动时自动拉起已启用节点</span>
              <span class="switch"><input type="checkbox" name="autoStartAll" ${cfg.autoStartAll ? 'checked' : ''}><span class="track"></span></span>
            </label>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><div class="card-title">数据与备份</div></div>
          <div class="card-body form-grid">
            <div class="grid-2">
              <label class="field"><span class="field-label">配置历史保留条数</span><input class="input" type="number" inputmode="numeric" name="historyKeep" value="${cfg.historyKeep}" min="1" max="200"></label>
              <label class="field"><span class="field-label">管理端口起始值</span><input class="input" type="number" inputmode="numeric" name="adminPortBase" value="${cfg.adminPortBase}" min="1024" max="60000"></label>
            </div>
            <div class="row wrap" style="gap:6px">
              <button type="button" class="btn btn-sm" data-action="snapshot">${icon('copy')}立即快照</button>
              <button type="button" class="btn btn-sm" data-action="export">${icon('download')}导出配置</button>
              <button type="button" class="btn btn-sm" data-action="import">${icon('upload')}导入配置</button>
              <input type="file" id="import-file" accept="application/json,.json" hidden>
            </div>
            <p class="tiny muted" style="margin:0">数据目录 ${esc(d.dataDir)}</p>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><div class="card-title">frpc 版本</div><div class="card-actions"><span class="badge badge-primary">${esc(d.frpcVersion || '未知')}</span></div></div>
          <div class="card-body form-grid">
            <label class="field"><span class="field-label">下载加速前缀（留空直连 GitHub）</span>
              <input class="input" name="mirrorPrefix" value="${esc(cfg.mirrorPrefix || '')}" placeholder="https://ghfast.top/">
            </label>
            <label class="field"><span class="field-label">指定版本（可选，留空安装最新版）</span>
              <input class="input" id="upgrade-version" placeholder="例如 0.72.0" autocomplete="off" spellcheck="false">
            </label>
            <div class="row wrap" style="gap:6px">
              <button type="button" class="btn btn-sm" data-action="upgrade-check">${icon('reload')}检查更新</button>
              <button type="button" class="btn btn-sm btn-primary" data-action="upgrade-run">${icon('spark')}安装</button>
              <span class="tiny muted" id="upgrade-state"></span>
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><div class="card-title">配置历史</div><div class="card-actions tiny muted">最近 ${cfg.historyKeep} 条</div></div>
          <div class="card-body" id="history-list">
            <p class="tiny muted" style="margin:0">加载中…</p>
          </div>
        </div>

        <div class="sticky-actions">
          <div class="sticky-inner">
            <button type="submit" class="btn btn-primary btn-block">保存设置</button>
          </div>
        </div>
      </form>
    `;
  }

  function bindSettingsForm(form) {
    if (form.dataset.bound) return;
    form.dataset.bound = '1';
    loadHistory();
  }

  async function loadHistory() {
    const box = $('#history-list');
    if (!box) return;
    try {
      const res = await api('/api/history');
      const list = res.history || [];
      box.innerHTML = list.length ? list.map((h) => `
        <div class="list-tile">
          <div class="grow">
            <div style="font-size:13px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(h.reason)}</div>
            <div class="tiny muted">${new Date(h.time).toLocaleString('zh-CN')} · ${h.nodes} 节点 / ${h.proxies} 代理</div>
          </div>
          <button class="btn btn-sm" data-action="history-restore" data-id="${h.id}">恢复</button>
          <button class="icon-btn" data-action="history-delete" data-id="${h.id}" aria-label="删除">${icon('trash')}</button>
        </div>`).join('') : `<p class="tiny muted" style="margin:0">还没有快照，修改配置时会自动记录。</p>`;
    } catch {
      box.innerHTML = `<p class="tiny muted" style="margin:0">读取失败</p>`;
    }
  }

  /* ---------------- 弹层 ---------------- */
  let currentSheet = null;

  function openSheet(opts) {
    closeSheet();
    const root = $('#sheet-root');
    root.innerHTML = `
      <div class="overlay" data-overlay>
        <div class="sheet" role="dialog" aria-modal="true" aria-label="${esc(opts.title)}">
          <div class="sheet-grip"></div>
          <div class="sheet-head">
            <div class="sheet-title grow">${esc(opts.title)}</div>
            <button class="icon-btn" type="button" data-action="sheet-close" aria-label="关闭">${icon('x')}</button>
          </div>
          <form id="sheet-form" novalidate>
            <div class="sheet-body">${opts.body || ''}</div>
            ${opts.noSubmit
              ? `<div class="sheet-foot"><button type="button" class="btn btn-block" data-action="sheet-close">关闭</button></div>`
              : `<div class="sheet-foot">
                   <button type="button" class="btn" data-action="sheet-close">取消</button>
                   <button type="submit" class="btn ${opts.danger ? 'btn-danger' : 'btn-primary'}" id="sheet-submit">${esc(opts.submitText || '保存')}</button>
                 </div>`}
          </form>
        </div>
      </div>`;

    const overlay = root.querySelector('[data-overlay]');
    overlay.addEventListener('click', (e) => { if (e.target === overlay) closeSheet(); });

    const onKey = (e) => { if (e.key === 'Escape') closeSheet(); };
    document.addEventListener('keydown', onKey);

    const form = $('#sheet-form');
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (opts.noSubmit) return;
      const btn = $('#sheet-submit');
      if (btn.disabled) return;
      btn.disabled = true;
      const oldText = btn.textContent;
      btn.textContent = '处理中…';
      try {
        await opts.onSubmit?.(form, btn);
        closeSheet();
      } catch (err) {
        toast(err.message || '操作失败', 'err');
      } finally {
        btn.disabled = false;
        btn.textContent = oldText;
      }
    });

    currentSheet = { close: () => { document.removeEventListener('keydown', onKey); root.innerHTML = ''; currentSheet = null; opts.onClose?.(); } };
    opts.onMount?.(form);
    setTimeout(() => {
      const first = form.querySelector('input:not([type=hidden]):not([disabled]), select, textarea');
      if (first) first.focus({ preventScroll: true });
    }, 120);
  }

  function closeSheet() {
    if (currentSheet) currentSheet.close();
  }

  function confirmDialog(title, message, okText = '确定', danger = false) {
    return new Promise((resolve) => {
      let settled = false;
      const finish = (v) => {
        if (settled) return;
        settled = true;
        resolve(v);
      };
      openSheet({
        title,
        body: `<p class="muted" style="margin:4px 0 8px;line-height:1.65">${esc(message)}</p>`,
        submitText: okText,
        danger,
        onSubmit: async () => { finish(true); },
        onClose: () => finish(false),
      });
    });
  }

  /* ---------------- 表单片段 ---------------- */
  const field = (label, inner, hint = '') => `
    <label class="field"><span class="field-label">${esc(label)}</span>${inner}${hint ? `<span class="tiny muted">${esc(hint)}</span>` : ''}</label>`;

  const input = (name, value = '', attrs = '') => `<input class="input" name="${name}" value="${esc(value)}" ${attrs}>`;

  const toggle = (name, checked, label) => `
    <label class="row" style="justify-content:space-between;gap:12px">
      <span class="field-label" style="margin:0">${esc(label)}</span>
      <span class="switch"><input type="checkbox" name="${name}" ${checked ? 'checked' : ''}><span class="track"></span></span>
    </label>`;

  function nodeFormBody(n) {
    const v = n || {};
    const auth = v.authMethod || 'token';
    return `
      <div class="form-grid">
        ${field('节点名称', input('name', v.name || '', 'placeholder="例如：香港-01" maxlength="40" required'))}
        <div class="grid-2">
          ${field('frps 地址', input('serverAddr', v.serverAddr || '', 'placeholder="frp.example.com" autocapitalize="none" spellcheck="false" required'))}
          ${field('端口', input('serverPort', v.serverPort || 7000, 'type="number" inputmode="numeric" min="1" max="65535" required'))}
        </div>
        <div class="row wrap">
          <button type="button" class="btn btn-sm" data-action="test-frps-form">测试连通性</button>
          <span class="tiny muted" id="test-frps-out"></span>
        </div>
        ${field('认证方式', `<select class="select" name="authMethod">
            <option value="token" ${auth === 'token' ? 'selected' : ''}>Token</option>
            <option value="oidc" ${auth === 'oidc' ? 'selected' : ''}>OIDC</option>
            <option value="none" ${auth === 'none' ? 'selected' : ''}>无认证</option>
          </select>`)}
        ${field('用户 user（可选）', input('user', v.user || '', 'placeholder="服务商配置里的 user = ..." autocapitalize="none" spellcheck="false"'), '服务商把 user 当认证时填这里：认证方式选「无认证」、Token 留空')}
        <div data-auth-block="token" class="form-grid" ${auth === 'token' ? '' : 'hidden'}>
          ${field('Token', input('token', v.token || '', 'placeholder="frps.toml 里的 auth.token" autocapitalize="none" spellcheck="false"'))}
        </div>
        <div data-auth-block="oidc" class="form-grid" ${auth === 'oidc' ? '' : 'hidden'}>
          ${field('Client ID', input('oidcClientID', v.oidcClientID || '', 'autocapitalize="none" spellcheck="false"'))}
          ${field('Client Secret', input('oidcClientSecret', v.oidcClientSecret || '', 'autocapitalize="none" spellcheck="false"'))}
          ${field('Audience', input('oidcAudience', v.oidcAudience || '', 'autocapitalize="none" spellcheck="false"'))}
        </div>
        ${field('备注（可选）', input('note', v.note || '', 'maxlength="80" placeholder="例如：主力线路"'))}

        <details class="adv"><summary>传输与连接</summary><div class="adv-body">
          <div class="grid-2">
            ${field('传输协议', `<select class="select" name="protocol">
              ${['tcp', 'kcp', 'quic', 'websocket'].map((p) => `<option value="${p}" ${(v.protocol || 'tcp') === p ? 'selected' : ''}>${p}</option>`).join('')}
            </select>`)}
            ${field('连接池数量', input('poolCount', v.poolCount ?? 0, 'type="number" inputmode="numeric" min="0" max="100"'))}
          </div>
          ${toggle('tlsEnable', v.tlsEnable ?? true, '启用 TLS')}
          ${field('TLS ServerName（可选）', input('tlsServerName', v.tlsServerName || '', 'placeholder="留空使用 frps 地址" spellcheck="false"'))}
          <div class="grid-2">
            ${field('心跳间隔（秒）', input('heartbeatInterval', v.heartbeatInterval ?? 30, 'type="number" inputmode="numeric" min="0" max="3600"'))}
            ${field('心跳超时（秒）', input('heartbeatTimeout', v.heartbeatTimeout ?? 90, 'type="number" inputmode="numeric" min="0" max="3600"'))}
          </div>
          ${toggle('tcpMux', v.tcpMux ?? true, 'TCP 多路复用')}
          <p class="tiny" style="margin:-4px 0 0">关闭多路复用需要 frps 也关闭 <code>transport.tcpMux</code>，否则会登录失败。</p>
        </div></details>

        <details class="adv"><summary>管理接口与流量统计</summary><div class="adv-body">
          <div class="grid-2">
            ${field('本地管理端口', input('adminPort', v.adminPort || 0, 'type="number" inputmode="numeric" min="1024" max="65535" placeholder="留空自动分配"'))}
            ${field('管理用户', input('adminUser', v.adminUser || 'panel', 'autocapitalize="none" spellcheck="false"'))}
          </div>
          ${field('管理密码', input('adminPass', v.adminPass || '', 'placeholder="留空自动生成" autocapitalize="none" spellcheck="false"'))}
          ${field('frps 面板地址（可选，用于流量统计）', input('dashURL', v.dashURL || '', 'placeholder="http://frps:7500" spellcheck="false"'))}
          <div class="grid-2">
            ${field('面板账号', input('dashUser', v.dashUser || '', 'autocapitalize="none" spellcheck="false"'))}
            ${field('面板密码', input('dashPass', v.dashPass || '', 'autocapitalize="none" spellcheck="false"'))}
          </div>
        </div></details>

        ${toggle('autoStart', v.autoStart ?? true, '面板启动时自动启动此节点')}
        ${!n ? toggle('startNow', false, '创建后立即启动') : ''}
      </div>`;
  }

  function nodeFromForm(form, base) {
    const fd = new FormData(form);
    const num = (k, d) => {
      const v = fd.get(k);
      if (v === null || String(v).trim() === '') return d;
      const n = Number(v);
      return Number.isFinite(n) ? n : d;
    };
    const val = (k) => String(fd.get(k) ?? '').trim();
    return {
      ...base,
      name: val('name'),
      note: val('note'),
      serverAddr: val('serverAddr'),
      serverPort: num('serverPort', 7000),
      user: val('user'),
      authMethod: val('authMethod') || 'token',
      token: fd.get('token') ?? '',
      oidcClientID: val('oidcClientID'),
      oidcClientSecret: fd.get('oidcClientSecret') ?? '',
      oidcAudience: val('oidcAudience'),
      tlsEnable: fd.has('tlsEnable'),
      tlsServerName: val('tlsServerName'),
      protocol: val('protocol') || 'tcp',
      poolCount: num('poolCount', 0),
      tcpMux: fd.has('tcpMux'),
      heartbeatInterval: num('heartbeatInterval', 30),
      heartbeatTimeout: num('heartbeatTimeout', 90),
      autoStart: fd.has('autoStart'),
      adminPort: num('adminPort', 0),
      adminUser: val('adminUser') || 'panel',
      adminPass: fd.get('adminPass') ?? '',
      dashURL: val('dashURL'),
      dashUser: val('dashUser'),
      dashPass: fd.get('dashPass') ?? '',
      proxies: base?.proxies || [],
    };
  }

  function openNodeSheet(node) {
    openSheet({
      title: node ? `编辑节点 · ${node.name}` : '添加节点',
      body: nodeFormBody(node),
      submitText: node ? '保存' : '添加',
      onMount: (form) => {
        const sel = form.querySelector('select[name=authMethod]');
        const sync = () => {
          form.querySelectorAll('[data-auth-block]').forEach((el) => {
            el.hidden = el.dataset.authBlock !== sel.value;
          });
        };
        sel.addEventListener('change', sync);
        sync();
        form.addEventListener('click', (e) => {
          const btn = e.target.closest('[data-action="test-frps-form"]');
          if (!btn) return;
          e.preventDefault();
          testFrpsFromForm(form);
        });
      },
      onSubmit: async (form) => {
        const payload = nodeFromForm(form, node || {});
        let created;
        if (node) {
          await api(`/api/nodes/${encodeURIComponent(node.id)}`, { method: 'PUT', body: payload });
        } else {
          created = await api('/api/nodes', { method: 'POST', body: payload });
          if (form.querySelector('input[name=startNow]')?.checked) {
            await api(`/api/nodes/${encodeURIComponent(created.id)}/start`, { method: 'POST' });
          }
        }
        S.sig = '';
        await loadState();
        toast(node ? '节点已保存' : '节点已添加', 'ok');
      },
    });
  }

  function proxyFormBody(p, node) {
    const v = p || {};
    const type = v.type || 'tcp';
    const isHTTP = type === 'http' || type === 'https';
    return `
      <div class="form-grid">
        <div class="grid-2">
          ${field('代理名称', input('name', v.name || '', 'placeholder="nas-web" maxlength="64" autocapitalize="none" spellcheck="false" required'))}
          ${field('类型', `<select class="select" name="type">
            ${['tcp', 'udp', 'http', 'https'].map((t) => `<option value="${t}" ${type === t ? 'selected' : ''}>${t.toUpperCase()}</option>`).join('')}
          </select>`)}
        </div>
        <div class="grid-2">
          ${field('本地 IP', input('localIP', v.localIP || '127.0.0.1', 'placeholder="127.0.0.1" spellcheck="false"'))}
          ${field('本地端口', input('localPort', v.localPort || '', 'type="number" inputmode="numeric" min="1" max="65535" required'))}
        </div>
        <div class="row wrap">
          <button type="button" class="btn btn-sm" data-action="test-local-form">测试本地端口</button>
          <span class="tiny muted" id="test-local-out"></span>
        </div>
        <div data-type-block="tcp" class="form-grid" ${!isHTTP ? '' : 'hidden'}>
          ${field('远程端口', input('remotePort', v.remotePort || '', 'type="number" inputmode="numeric" min="1" max="65535" placeholder="frps 上暴露的端口"'))}
        </div>
        <div data-type-block="http" class="form-grid" ${isHTTP ? '' : 'hidden'}>
          ${field('自定义域名（逗号或换行分隔）', `<textarea class="textarea" name="customDomains" rows="2" placeholder="nas.example.com">${esc((v.customDomains || []).join('\n'))}</textarea>`)}
          <div class="grid-2">
            ${field('子域名（可选）', input('subdomain', v.subdomain || '', 'spellcheck="false"'))}
            ${field('路径前缀（可选）', input('locations', (v.locations || []).join(','), 'placeholder="/, /api" spellcheck="false"'))}
          </div>
          ${field('Host 重写（可选）', input('hostHeaderRewrite', v.hostHeaderRewrite || '', 'spellcheck="false"'))}
          <div class="grid-2">
            ${field('Basic Auth 用户（可选）', input('httpUser', v.httpUser || '', 'autocapitalize="none" spellcheck="false"'))}
            ${field('Basic Auth 密码（可选）', input('httpPassword', v.httpPassword || '', 'autocapitalize="none" spellcheck="false"'))}
          </div>
        </div>
        <details class="adv" data-hc-section ${isHTTP ? 'hidden' : ''}>
          <summary>健康检查（frp 原生）</summary>
          <div class="adv-body">
            ${field('检查方式', `<select class="select" name="healthCheckType">
              ${[['', '关闭'], ['tcp', 'TCP 端口'], ['http', 'HTTP 请求']].map(([k, l]) => `<option value="${k}" ${(v.healthCheckType || '') === k ? 'selected' : ''}>${l}</option>`).join('')}
            </select>`, '只支持 TCP / UDP 代理；本地服务异常时 frpc 会自动摘除代理')}
            <div data-hc-block="http" ${(v.healthCheckType === 'http') ? '' : 'hidden'}>
              ${field('检查路径', input('healthCheckPath', v.healthCheckPath || '/', 'placeholder="/healthz" spellcheck="false"'))}
            </div>
            <div class="grid-2">
              ${field('间隔（秒）', input('healthCheckInterval', v.healthCheckInterval || 10, 'type="number" inputmode="numeric" min="1" max="3600"'))}
              ${field('超时（秒）', input('healthCheckTimeout', v.healthCheckTimeout || 3, 'type="number" inputmode="numeric" min="1" max="60"'))}
            </div>
            ${field('连续失败次数', input('healthCheckMaxFailed', v.healthCheckMaxFailed || 3, 'type="number" inputmode="numeric" min="1" max="100"'))}
          </div>
        </details>

        <details class="adv">
          <summary>限速与连接数</summary>
          <div class="adv-body">
            <div class="grid-2">
              ${field('带宽限制', input('bandwidthLimit', v.bandwidthLimit || '', 'placeholder="如 2MB，留空不限" spellcheck="false"'), '支持 KB / MB / GB')}
              ${field('限速生效侧', `<select class="select" name="bandwidthLimitMode">
                ${[['client', '客户端'], ['server', '服务端']].map(([k, l]) => `<option value="${k}" ${(v.bandwidthLimitMode || 'client') === k ? 'selected' : ''}>${l}</option>`).join('')}
              </select>`)}
            </div>
            <div class="grid-2">
              ${field('连接数上限', input('maxConns', v.maxConns || 0, 'type="number" inputmode="numeric" min="0" max="100000"'), '0 = 不限')}
              ${field('超限动作', `<select class="select" name="onConnLimit">
                ${[['warn', '仅提醒'], ['disable', '自动停用']].map(([k, l]) => `<option value="${k}" ${(v.onConnLimit || 'warn') === k ? 'selected' : ''}>${l}</option>`).join('')}
              </select>`)}
            </div>
            <p class="tiny" style="margin:0">连接数从 frps 面板读取；节点设置里填了 frps 面板地址后，超限才会生效。</p>
          </div>
        </details>

        <details class="adv">
          <summary>加密与压缩</summary>
          <div class="adv-body">
            ${toggle('useEncryption', v.useEncryption ?? false, '使用加密 transport.useEncryption')}
            ${toggle('useCompression', v.useCompression ?? false, '使用压缩 transport.useCompression')}
            <p class="tiny" style="margin:0">服务商配置里有这两行时才需要打开；启动报错就关掉。</p>
          </div>
        </details>

        ${field('备注（可选）', input('note', v.note || '', 'maxlength="80" placeholder="例如：飞牛管理页"'))}
        ${toggle('enabled', v.enabled ?? true, '启用这个代理')}
        <p class="tiny muted" style="margin:0">host 网络模式下，127.0.0.1 就是 NAS 本机；填其他设备用局域网 IP。</p>
      </div>`;
  }

  function proxyFromForm(form, base, nodeId) {
    const fd = new FormData(form);
    const val = (k) => String(fd.get(k) ?? '').trim();
    const num = (k, d) => {
      const v = fd.get(k);
      if (v === null || String(v).trim() === '') return d;
      const n = Number(v);
      return Number.isFinite(n) ? n : d;
    };
    const splitList = (raw) => String(raw || '').split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
    return {
      ...base,
      name: val('name'),
      type: val('type') || 'tcp',
      localIP: val('localIP') || '127.0.0.1',
      localPort: num('localPort', 0),
      remotePort: num('remotePort', 0),
      customDomains: splitList(fd.get('customDomains')),
      subdomain: val('subdomain'),
      locations: splitList(fd.get('locations')),
      hostHeaderRewrite: val('hostHeaderRewrite'),
      httpUser: val('httpUser'),
      httpPassword: fd.get('httpPassword') ?? '',
      healthCheckType: val('healthCheckType'),
      healthCheckPath: val('healthCheckPath'),
      healthCheckInterval: num('healthCheckInterval', 10),
      healthCheckTimeout: num('healthCheckTimeout', 3),
      healthCheckMaxFailed: num('healthCheckMaxFailed', 3),
      bandwidthLimit: val('bandwidthLimit'),
      bandwidthLimitMode: val('bandwidthLimitMode') || 'client',
      maxConns: num('maxConns', 0),
      onConnLimit: val('onConnLimit') || 'warn',
      useEncryption: fd.has('useEncryption'),
      useCompression: fd.has('useCompression'),
      note: val('note'),
      enabled: fd.has('enabled'),
      id: base?.id || '',
    };
  }

  function openProxySheet(node, proxy) {
    const isEdit = Boolean(proxy && proxy.id);
    const deleteBlock = isEdit
      ? `<div class="hr"></div>
         <button type="button" class="btn btn-danger btn-block" data-action="proxy-delete"
           data-id="${node.id}" data-pid="${proxy.id}">删除这个代理</button>`
      : '';
    openSheet({
      title: isEdit ? `编辑代理 · ${proxy.note || proxy.name}` : '添加代理',
      body: proxyFormBody(proxy, node) + deleteBlock,
      submitText: isEdit ? '保存' : '添加',
      onMount: (form) => {
        const sel = form.querySelector('select[name=type]');
        const hc = form.querySelector('select[name=healthCheckType]');
        const syncHc = () => {
          form.querySelectorAll('[data-hc-block]').forEach((el) => {
            el.hidden = el.dataset.hcBlock !== (hc?.value || '');
          });
        };
        hc?.addEventListener('change', syncHc);
        syncHc();
        const sync = () => {
          const isHTTP = sel.value === 'http' || sel.value === 'https';
          form.querySelectorAll('[data-type-block]').forEach((el) => {
            el.hidden = (el.dataset.typeBlock === 'http') !== isHTTP;
          });
          form.querySelectorAll('[data-hc-section]').forEach((el) => {
            el.hidden = isHTTP;
          });
        };
        sel.addEventListener('change', sync);
        sync();
        form.addEventListener('click', (e) => {
          if (!e.target.closest('[data-action="test-local-form"]')) return;
          e.preventDefault();
          const fd = new FormData(form);
          testTCP(String(fd.get('localIP') || '127.0.0.1'), Number(fd.get('localPort')), '#test-local-out');
        });
      },
      onSubmit: async (form) => {
        const payload = proxyFromForm(form, proxy || {}, node.id);
        if (isEdit) {
          await api(`/api/nodes/${encodeURIComponent(node.id)}/proxies/${encodeURIComponent(proxy.id)}`, { method: 'PUT', body: payload });
        } else {
          await api(`/api/nodes/${encodeURIComponent(node.id)}/proxies`, { method: 'POST', body: payload });
        }
        S.sig = '';
        S.config.nodeId = null;
        await loadState();
        toast(isEdit ? '代理已保存' : '代理已添加', 'ok');
      },
    });
  }

  async function testFrpsFromForm(form) {
    const fd = new FormData(form);
    const host = String(fd.get('serverAddr') || '').trim();
    const port = Number(fd.get('serverPort'));
    await testTCP(host, port, '#test-frps-out');
  }

  async function testTCP(host, port, outSel) {
    const out = $(outSel);
    if (!host || !port) { if (out) out.textContent = '先填写地址和端口'; return; }
    if (out) out.textContent = '测试中…';
    try {
      const r = await api('/api/test/tcp', { method: 'POST', body: { host, port } });
      if (out) out.textContent = r.ok ? `可连通 · ${r.ms}ms` : `不可达：${r.error}`;
      if (out) out.style.color = r.ok ? 'var(--success)' : 'var(--danger)';
    } catch (e) {
      if (out) out.textContent = e.message;
    }
  }

  /* ---------------- 本机服务扫描 ---------------- */
  function openProbeSheet(node) {
    openSheet({
      title: '扫描本机服务',
      noSubmit: true,
      body: '<div id="probe-body"></div>',
      onMount: () => loadProbe(node),
    });
  }

  async function loadProbe(node) {
    const box = document.getElementById('probe-body');
    if (!box) return;
    box.innerHTML = `<div class="empty">${icon('search')}<p>正在扫描本机端口…</p><p class="tiny">识别网页标题与服务类型，最多十几秒</p></div>`;
    try {
      const res = await api(`/api/nodes/${encodeURIComponent(node.id)}/probe`);
      const list = res.services || [];
      if (!list.length) {
        box.innerHTML = `<div class="empty">${icon('alert')}<p>没有发现可识别的监听端口</p><p class="tiny">面板需要 host 网络才能看到 NAS 本机服务</p><button class="btn btn-sm" data-action="probe-refresh" data-id="${node.id}">重新扫描</button></div>`;
        return;
      }
      box.innerHTML = `
        <div class="row" style="margin:2px 0 8px">
          <span class="tiny muted grow">发现 ${list.length} 个监听端口</span>
          <button class="btn btn-sm" data-action="probe-refresh" data-id="${node.id}">重新扫描</button>
        </div>
        ${list.map((s) => probeRow(node, s)).join('')}`;
    } catch (e) {
      box.innerHTML = `<div class="empty">${icon('alert')}<p>扫描失败</p><p class="tiny">${esc(e.message)}</p><button class="btn btn-sm" data-action="probe-refresh" data-id="${node.id}">重试</button></div>`;
    }
  }

  function probeRow(node, s) {
    const proto = s.protocol === 'https' ? 'HTTPS' : s.protocol === 'http' ? 'HTTP' : s.protocol === 'ssh' ? 'SSH' : 'TCP';
    const bits = [`127.0.0.1:${s.port}`];
    if (s.title) bits.push(s.title);
    else if (s.banner) bits.push(s.banner);
    if (s.certDays > 0) bits.push(`证书 ${s.certDays} 天`);
    return `
      <div class="probe-row">
        <div class="grow">
          <div class="proxy-name">
            <span class="name">${esc(s.service)}</span>
            <span class="badge badge-type">${proto}</span>
            ${s.alreadyProxied ? '<span class="badge">已配置</span>' : ''}
          </div>
          <div class="proxy-sub">${esc(bits.join(' · '))}</div>
        </div>
        ${s.alreadyProxied
          ? `<span class="tiny muted nowrap">${esc(s.proxyName || '')}</span>`
          : `<button class="btn btn-sm btn-primary" data-action="probe-add" data-id="${node.id}" data-port="${s.port}" data-name="${esc(s.suggestName)}" data-remote="${s.suggestRemotePort || ''}" data-service="${esc(s.service)}">添加</button>`}
      </div>`;
  }

  /* ---------------- 动作 ---------------- */
  async function handleAction(el) {
    const a = el.dataset.action;
    const id = el.dataset.id;
    const node = S.data?.nodes.find((n) => n.id === id);
    if (S.busy && ['node-start', 'node-stop', 'node-restart', 'node-reload'].includes(a)) return;

    try {
      switch (a) {
        case 'node-add':
          openNodeSheet(null);
          return;
        case 'node-edit':
          if (node) openNodeSheet(node);
          return;
        case 'node-start':
        case 'node-stop':
        case 'node-restart':
        case 'node-reload': {
          S.busy = true;
          el.disabled = true;
          const label = { 'node-start': '启动', 'node-stop': '停止', 'node-restart': '重启', 'node-reload': '重载' }[a];
          toast(`正在${label} ${node?.name || ''}…`, 'info');
          await api(`/api/nodes/${encodeURIComponent(id)}/${a.replace('node-', '')}`, { method: 'POST' });
          S.sig = '';
          await loadState();
          toast(`${node?.name || '节点'} 已${label}`, 'ok');
          return;
        }
        case 'node-delete': {
          if (!node) return;
          const ok = await confirmDialog('删除节点', `确定删除「${node.name}」？它的代理配置会一起移除，删除前会自动存一份快照。`, '删除', true);
          if (!ok) return;
          await api(`/api/nodes/${encodeURIComponent(id)}`, { method: 'DELETE' });
          S.sig = '';
          location.hash = '#/nodes';
          await loadState();
          toast('节点已删除', 'ok');
          return;
        }
        case 'proxy-add':
          if (node) openProxySheet(node, null);
          return;
        case 'probe-open':
          if (node) openProbeSheet(node);
          return;
        case 'probe-refresh':
          if (node) loadProbe(node);
          return;
        case 'proxy-delete': {
          const p = node?.proxies.find((x) => x.id === el.dataset.pid);
          if (!node || !p) return;
          const label = p.note ? `${p.note}（${p.name}）` : p.name;
          const ok = await confirmDialog('删除代理', `确定删除「${label}」？会把这条穿透规则从 frpc 配置里移除，其它代理不受影响。`, '删除', true);
          if (!ok) return;
          closeSheet();
          await api(`/api/nodes/${encodeURIComponent(node.id)}/proxies/${encodeURIComponent(p.id)}`, { method: 'DELETE' });
          S.sig = '';
          S.config.nodeId = null;
          await loadState();
          toast('代理已删除', 'ok');
          return;
        }
        case 'probe-add': {
          if (!node) return;
          const port = Number(el.dataset.port);
          closeSheet();
          openProxySheet(node, {
            name: el.dataset.name || `port-${port}`,
            type: 'tcp',
            localIP: '127.0.0.1',
            localPort: port,
            remotePort: Number(el.dataset.remote) || 0,
            enabled: true,
            note: el.dataset.service || '',
          });
          return;
        }
        case 'proxy-edit': {
          const p = node?.proxies.find((x) => x.id === el.dataset.pid);
          if (node && p) openProxySheet(node, p);
          return;
        }
        case 'proxy-toggle': {
          await api(`/api/nodes/${encodeURIComponent(id)}/proxies/${encodeURIComponent(el.dataset.pid)}/toggle`, { method: 'POST' });
          S.sig = '';
          S.config.nodeId = null;
          await loadState();
          return;
        }
        case 'tab': {
          const tab = el.dataset.tab;
          if (S.nodeId) location.hash = `#/nodes/${encodeURIComponent(S.nodeId)}/${tab}`;
          return;
        }
        case 'config-copy':
          if (S.config.text) await copyText(S.config.text);
          return;
        case 'config-download':
          if (S.config.text) downloadText(`frpc-${node?.name || 'node'}.toml`, S.config.text, 'text/plain');
          return;
        case 'log-node': {
          S.logsNode = el.dataset.node || '';
          S.logs = [];
          S.logsLoadedFor = null;
          S.sig = '';
          render();
          manageSSE();
          ensureLogsLoaded();
          return;
        }
        case 'log-level':
          S.logsLevel = el.dataset.level;
          S.sig = '';
          render();
          paintTerminal(true);
          return;
        case 'log-follow':
          S.follow = !S.follow;
          el.classList.toggle('active', S.follow);
          paintTerminal(true);
          return;
        case 'log-clear': {
          const nodeId = S.page === 'logs' ? S.logsNode : S.nodeId;
          if (!nodeId) { toast('请先选择一个节点', 'err'); return; }
          const ok = await confirmDialog('清空日志', '确定清空当前节点的 frpc 日志？文件也会一起删除。', '清空', true);
          if (!ok) return;
          await api(`/api/logs/clear?node=${encodeURIComponent(nodeId)}`, { method: 'POST' });
          S.logs = [];
          paintTerminal(true);
          toast('日志已清空', 'ok');
          return;
        }
        case 'log-download': {
          const nodeId = S.page === 'logs' ? S.logsNode : S.nodeId;
          if (!nodeId) { toast('请先选择一个节点', 'err'); return; }
          const a2 = document.createElement('a');
          a2.href = `/api/logs/download?node=${encodeURIComponent(nodeId)}`;
          a2.click();
          return;
        }
        case 'sheet-close':
          closeSheet();
          return;
        case 'password-change':
          openPasswordSheet();
          return;
        case 'snapshot':
          await api('/api/history', { method: 'POST', body: { reason: '手动快照' } });
          loadHistory();
          toast('已保存配置快照', 'ok');
          return;
        case 'export':
          location.href = '/api/export';
          return;
        case 'import':
          $('#import-file')?.click();
          return;
        case 'history-restore': {
          const ok = await confirmDialog('恢复配置', '恢复会用快照覆盖当前所有节点与设置（面板密码除外），当前配置会先自动存一份快照。', '恢复', true);
          if (!ok) return;
          await api(`/api/history/${encodeURIComponent(id)}/restore`, { method: 'POST' });
          S.sig = '';
          await loadState();
          loadHistory();
          toast('配置已恢复', 'ok');
          return;
        }
        case 'history-delete': {
          const ok = await confirmDialog('删除快照', '删除后无法找回，确定继续？', '删除', true);
          if (!ok) return;
          await api(`/api/history/${encodeURIComponent(id)}`, { method: 'DELETE' });
          loadHistory();
          return;
        }
        case 'cleanup': {
          const days = Number($('input[name=logRetentionDays]')?.value || S.data.settings.logRetentionDays);
          await saveSettingsForm(false);
          toast(`已按 ${days} 天保留清理日志`, 'ok');
          return;
        }
        case 'test-frps': {
          if (node) {
            await testTCP(node.serverAddr, node.serverPort, '#test-out');
          }
          return;
        }
        case 'upgrade-check':
          await checkUpgrade(true);
          return;
        case 'upgrade-run':
          await runUpgrade();
          return;
        case 'tab-save-settings':
          return;
      }
    } catch (err) {
      toast(err.message || '操作失败', 'err');
    } finally {
      S.busy = false;
      if (el.tagName === 'BUTTON') el.disabled = false;
    }
  }

  function openPasswordSheet() {
    openSheet({
      title: '修改登录密码',
      body: `
        <div class="form-grid">
          ${field('当前密码', `<input class="input" type="password" name="current" autocomplete="current-password" required>`)}
          ${field('新密码', `<input class="input" type="password" name="next" autocomplete="new-password" minlength="6" required>`, '至少 6 位；修改后所有已登录会话会失效')}
          ${field('确认新密码', `<input class="input" type="password" name="confirm" autocomplete="new-password" minlength="6" required>`)}
        </div>`,
      submitText: '修改',
      onSubmit: async (form) => {
        const fd = new FormData(form);
        if (fd.get('next') !== fd.get('confirm')) throw new Error('两次输入的新密码不一致');
        await api('/api/password', { method: 'POST', body: { current: fd.get('current'), next: fd.get('next') } });
        toast('密码已修改，请重新登录', 'ok');
        S.authed = false;
        stopPoll();
        showLogin();
      },
    });
  }

  /* ---------------- 设置表单 ---------------- */
  function collectSettings(form) {
    const fd = new FormData(form);
    const val = (k) => String(fd.get(k) ?? '').trim();
    const num = (k, d) => {
      const v = fd.get(k);
      if (v === null || String(v).trim() === '') return d;
      const n = Number(v);
      return Number.isFinite(n) ? n : d;
    };
    return {
      siteName: val('siteName'),
      theme: val('theme'),
      sessionHours: num('sessionHours', 72),
      loginMaxFail: num('loginMaxFail', 5),
      loginLockMinutes: num('loginLockMinutes', 10),
      allowedCIDRs: val('allowedCIDRs').split('\n').map((s) => s.trim()).filter(Boolean),
      logRetentionDays: num('logRetentionDays', 7),
      frpcLogLevel: val('frpcLogLevel'),
      frpcLogMaxMB: num('frpcLogMaxMB', 10),
      pollIntervalSec: num('pollIntervalSec', 5),
      watchdog: fd.has('watchdog'),
      restartBackoffSec: num('restartBackoffSec', 5),
      restartMaxRetries: num('restartMaxRetries', 0),
      stopTimeoutSec: num('stopTimeoutSec', 5),
      autoStartAll: fd.has('autoStartAll'),
      historyKeep: num('historyKeep', 20),
      adminPortBase: num('adminPortBase', 7410),
      mirrorPrefix: val('mirrorPrefix'),
      checkUpdate: true,
      passwordHash: '',
    };
  }

  async function saveSettingsForm(showToast = true) {
    const form = $('form[data-form="settings"]');
    if (!form) return;
    const payload = collectSettings(form);
    await api('/api/settings', { method: 'PUT', body: payload });
    localStorage.setItem('frpc-theme', payload.theme);
    applyTheme();
    S.sig = '';
    await loadState();
    if (showToast) toast('设置已保存', 'ok');
  }

  async function checkUpgrade(force) {
    const out = $('#upgrade-state');
    if (out) out.textContent = '检查中…';
    try {
      const r = await api(`/api/upgrade/check${force ? '?force=1' : ''}`);
      if (!r.ok) {
        if (out) out.textContent = r.error || '检查失败';
        return null;
      }
      if (out) out.textContent = r.hasUpdate ? `发现新版本 v${r.latest}` : `已是最新（v${r.current}）`;
      return r;
    } catch (e) {
      if (out) out.textContent = e.message;
      return null;
    }
  }

  async function runUpgrade() {
    const manual = ($('#upgrade-version')?.value || '').trim().replace(/^v/, '');
    const r = manual ? { ok: true, latest: manual, hasUpdate: true, current: S.data?.frpcVersion } : await checkUpgrade(true);
    if (!r) return;
    if (!manual && !r.ok) {
      toast(r.error || '检查更新失败，可直接填写版本号', 'err');
      return;
    }
    if (!manual && !r.hasUpdate) { toast('当前已是最新版本', 'info'); return; }
    const ok = await confirmDialog('升级 frpc', `将下载 ${manual ? 'v' + manual : 'v' + r.latest} 并替换现有二进制，运行中的节点会自动重启。`, '升级', false);
    if (!ok) return;
    toast('正在下载并安装，请稍候…', 'info');
    try {
      const res = await api('/api/upgrade', { method: 'POST', body: { version: manual || r.latest } });
      S.sig = '';
      await loadState();
      toast(`已升级到 ${res.version}`, 'ok');
      const out = $('#upgrade-state');
      if (out) out.textContent = `当前 v${res.version}`;
    } catch (e) {
      toast(e.message, 'err');
    }
  }

  /* ---------------- 事件绑定 ---------------- */
  document.addEventListener('click', async (e) => {
    const act = e.target.closest('[data-action]');
    if (act) {
      if (act.tagName === 'BUTTON') e.preventDefault();
      if (act.dataset.action === 'test-frps-form' || act.dataset.action === 'test-local-form') return;
      await handleAction(act);
      return;
    }
    const link = e.target.closest('[data-href]');
    if (link) {
      e.preventDefault();
      const href = link.dataset.href;
      if (location.hash === href) route();
      else location.hash = href;
    }
  });

  document.addEventListener('submit', async (e) => {
    const form = e.target;
    if (form.dataset.form !== 'settings') return;
    e.preventDefault();
    try {
      await saveSettingsForm(true);
    } catch (err) {
      toast(err.message || '保存失败', 'err');
    }
  });

  let logSearchTimer = null;
  document.addEventListener('input', (e) => {
    if (e.target.id !== 'log-search') return;
    S.logsQuery = e.target.value.trim();
    clearTimeout(logSearchTimer);
    logSearchTimer = setTimeout(() => paintTerminal(true), 120);
  });

  document.addEventListener('change', async (e) => {
    if (e.target.id !== 'import-file') return;
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const ok = await confirmDialog('导入配置', '导入会覆盖当前所有节点与设置（面板密码除外），导入前会自动快照。', '导入', true);
      if (!ok) return;
      const res = await fetch('/api/import', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: text,
      });
      const payload = await res.json().catch(() => null);
      if (!res.ok) throw new Error(payload?.error || '导入失败');
      S.sig = '';
      await loadState();
      loadHistory();
      toast(`已导入 ${payload.nodes} 个节点`, 'ok');
    } catch (err) {
      toast(err.message || '导入失败', 'err');
    } finally {
      e.target.value = '';
    }
  });

  /* ---------------- 杂项 ---------------- */
  async function copyText(text) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      }
      toast('已复制到剪贴板', 'ok');
    } catch {
      toast('复制失败，请手动选择', 'err');
    }
  }

  function downloadText(filename, text, type = 'application/json') {
    const blob = new Blob([text], { type });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 1500);
  }

  let toastSeq = 0;
  function toast(msg, type = 'info') {
    const root = $('#toast-root');
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.dataset.seq = String(++toastSeq);
    const ic = type === 'ok' ? 'check' : type === 'err' ? 'alert' : 'info';
    el.innerHTML = `<span class="toast-icon">${icon(ic)}</span><span>${esc(msg)}</span>`;
    root.appendChild(el);
    while (root.children.length > 4) root.removeChild(root.firstElementChild);
    setTimeout(() => { el.remove(); }, 3200);
  }

  /* ---------------- 启动 ---------------- */
  boot();
})();
