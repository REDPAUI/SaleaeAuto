'use strict';

  /* ---------------- init ---------------- */
  async function init() {
    loadServerPrefs();
    state.cfg = normalizeConfig(defaultConfig());
    updateCaps(true);
    fillConfigWidgets();
    renderStatus();
    renderLogs();
    renderDevices();
    renderSessions();
    bind();
    loadInfo();

    const hash = (location.hash || '').replace('#', '');
    let page = hash;
    if (!page) { try { page = localStorage.getItem('saleae.page') || ''; } catch (_) {} }
    showPage(page || 'capture');
    renderServerMode();
    renderConfigFileWidgets();
    openModeChooser();
    initModeConfigPaths()
      .then(() => {
        renderServerMode();
        renderConfigFileWidgets();
      })
      .catch((e) => reportUIError('初始化配置路径失败: ' + e.message));

    pollStatus();
    setInterval(pollStatus, 1200);

    // The Go side starts the service at launch; if it is still down, try once
    // more after the window has settled.
    setTimeout(() => { if (!state.online) retryService(); }, 2500);
  }

  document.addEventListener('DOMContentLoaded', init);
