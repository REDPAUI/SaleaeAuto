'use strict';

  // 前端不使用打包器：各 js 文件按 index.html 中的顺序加载，
  // 在同一个全局词法作用域中共享常量、state 与函数。


  const $ = (id) => document.getElementById(id);
  const $$ = (sel) => Array.from(document.querySelectorAll(sel));

  const MODES = ['manual', 'timed', 'digital_trigger'];
  const MODE_TEXT = { manual: 'Looping', timed: 'Timer', digital_trigger: 'Trigger' };
  const STATE_BUSY = ['CAPTURING', 'STOPPING', 'SAVING', 'CONNECTING'];
  const SERVER_MODES = ['logic2_server', 'Headless_server'];
  const DEFAULT_SERVER_ADDR = '127.0.0.1:10430';
  const MAX_MULTI_DEVICES = 4;

  const state = {
    cfg: null,
    status: {},
    devices: [],
    caps: null,
    capsKind: '',
    online: false,
    pending: false,
    lastPollError: '',
    configSeq: 0,
    configDirty: false,
    configSynced: false,
    page: 'capture',
    logs: [],
    lastSeq: 0,
    unseenErrors: 0,
    info: null,
    sessions: [],
    polling: false,
    sessionsLoading: false,
    dialogResolve: null,
    restored: false,
    serverMode: 'logic2_server',
    serverAddr: { logic2_server: DEFAULT_SERVER_ADDR, Headless_server: DEFAULT_SERVER_ADDR },
    headlessPath: '',
    headlessUncal: false,
    configPath: '',
    configPaths: { logic2_server: '', Headless_server: '' },
    configAutoSave: true,
    configLoadOnStart: true,
    yamlLoaded: false,
    multiDevices: [],
    scannedDevices: [],
    multiLoadedPath: '',
    multiMode: false,
    editingSession: '',
    editingSessionConfigPath: '',
    editingDeviceKind: '',
    modeReady: false,
    applyingServer: false,
    pendingServer: false,
  };

  /* ---------------- utilities ---------------- */
  function num(v, fallback = 0) {
    const n = Number(v);
    return Number.isFinite(n) ? n : fallback;
  }
  function clone(v) { return JSON.parse(JSON.stringify(v)); }
  function formatElapsed(seconds) {
    let s = Math.max(0, Math.floor(num(seconds)));
    const h = String(Math.floor(s / 3600)).padStart(2, '0');
    const m = String(Math.floor((s % 3600) / 60)).padStart(2, '0');
    const sec = String(s % 60).padStart(2, '0');
    return `${h}:${m}:${sec}`;
  }
  function statusText(s) {
    return ({
      READY: '已连接', CAPTURING: '采集中', STOPPING: '正在停止', SAVING: '正在保存',
      COMPLETED: '已完成', ERROR: '错误', CONNECTING: '连接中',
    })[s] || '未连接';
  }
  function modeLabel(m) { return MODE_TEXT[m] || 'Looping'; }
  function compactPath(p, max = 90) {
    if (!p) return '';
    if (p.length <= max) return p;
    const parts = p.replace(/\\/g, '/').split('/');
    const tail = parts.slice(-2).join('/');
    return '…/' + (tail.length > max - 2 ? tail.slice(-(max - 2)) : tail);
  }
  function isBusy() {
    if (state.multiMode) return !!state.pending;
    return state.pending || STATE_BUSY.includes(state.status.state);
  }
  function toast(message, kind = 'info', ms = 3200) {
    const stack = $('toastStack');
    if (!stack) return;
    const el = document.createElement('div');
    el.className = 'toast ' + kind;
    el.textContent = message;
    stack.appendChild(el);
    setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .2s'; }, ms);
    setTimeout(() => el.remove(), ms + 220);
  }
  function flash(id, text, kind = '') {
    const el = $(id);
    if (!el) return;
    el.textContent = text || '';
    el.className = 'flash' + (kind ? ' ' + kind : '');
  }
  function setConfigFeedback(text, kind = '') {
    ['configMsg', 'channelsMsg', 'triggerMsg', 'automationMsg'].forEach((id) => flash(id, text, kind));
  }
  function persistConfig(cfg) {
    try { localStorage.setItem('saleae.cfg', JSON.stringify(cfg)); } catch (_) {}
  }
  function readSavedConfig() {
    try {
      const raw = localStorage.getItem('saleae.cfg');
      return raw ? JSON.parse(raw) : null;
    } catch (_) { return null; }
  }
  let configWriteChain = Promise.resolve();
  function queueConfigWrite(task) {
    const run = configWriteChain.then(task, task);
    configWriteChain = run.then(() => {}, () => {});
    return run;
  }
  function currentConfigForService() {
    try { return collectConfig(); } catch (_) {
      return state.cfg ? clone(state.cfg) : null;
    }
  }
  async function restoreSavedConfig() {
    if (state.restored) return;
    state.restored = true;
    const saved = readSavedConfig();
    if (!saved || typeof saved !== 'object' || state.configDirty) return;
    const seq = state.configSeq;
    await queueConfigWrite(async () => {
      if (state.configDirty || seq !== state.configSeq) return;
      try {
        const next = normalizeConfig(saved);
        const applied = await api('PUT', '/api/v1/config', next, 12000);
        if (state.configDirty || seq !== state.configSeq) return;
        state.cfg = normalizeConfig(applied || next);
        fillConfigWidgets();
        setConfigFeedback('已恢复上次使用的配置。');
      } catch (_) { /* keep the service configuration */ }
    });
  }

