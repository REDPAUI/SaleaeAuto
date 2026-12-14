'use strict';

  /* ---------------- dialog ---------------- */
  function confirmDialog(title, message, okText = '确认', danger = true) {
    return new Promise((resolve) => {
      const overlay = $('overlay');
      $('modalTitle').textContent = title;
      $('modalBody').textContent = message;
      $('modalOk').textContent = okText;
      $('modalOk').className = 'btn ' + (danger ? 'danger' : 'primary');
      $('modalIcon').className = 'ico' + (danger ? ' danger' : '');
      $('modalCancel').style.display = '';
      overlay.classList.add('show');
      state.dialogResolve = resolve;
      setTimeout(() => $('modalOk').focus(), 30);
    });
  }
  function closeDialog(result) {
    $('overlay').classList.remove('show');
    const r = state.dialogResolve;
    state.dialogResolve = null;
    if (r) r(result);
  }

  /* ---------------- page nav ---------------- */
  function showPage(name) {
    if (!document.getElementById('page-' + name)) name = 'capture';
    state.page = name;
    $$('.page').forEach((p) => p.classList.toggle('active', p.id === 'page-' + name));
    $$('.nav-item').forEach((b) => b.classList.toggle('active', b.dataset.page === name));
    if (name === 'logs') { state.unseenErrors = 0; renderLogs(); }
    if (name === 'sessions') loadSessions();
    if (name === 'automation') { renderAutomationHelp(); applyDisabledState(); }
    if (name === 'about') {
      $('aboutLogic').textContent = (state.cfg && state.cfg.logic2.address) || '—';
      $('aboutService').textContent = serviceBase();
    }
    try { localStorage.setItem('saleae.page', name); } catch (_) {}
    const main = document.querySelector('.main');
    if (main) main.scrollTop = 0;
  }

  function setMode(mode) {
    if (!MODES.includes(mode) || isBusy()) return;
    state.cfg.capture.mode = mode;
    state.configDirty = true;
    refreshModeButtons();
    applyDisabledState();
    setConfigFeedback('模式：' + modeLabel(mode) + '，应用配置后持久化。');
  }

  /* ---------------- bindings ---------------- */
  function bind() {
    $$('.nav-item').forEach((b) => b.addEventListener('click', () => showPage(b.dataset.page)));
    $$('.mode-option').forEach((b) => b.addEventListener('click', () => setMode(b.dataset.mode)));
    $$('.js-apply-config').forEach((b) => b.addEventListener('click', applyConfig));

    $('startBtn').addEventListener('click', startCapture);
    $('stopBtn').addEventListener('click', () => stopCapture(true));
    $('saveStopBtn').addEventListener('click', () => stopCapture(false));
    $('navActionBtn').addEventListener('click', navAction);
    $$('.server-choice').forEach((card) => card.addEventListener('click', () => selectServerMode(card.dataset.server)));
    $('modeConfirm').addEventListener('click', confirmServerMode);
    $('modeAddress').addEventListener('keydown', (e) => { if (e.key === 'Enter') confirmServerMode(); });
    $('switchServerBtn').addEventListener('click', openModeChooser);
    $('headlessBrowse').addEventListener('click', async () => {
      const btn = $('headlessBrowse');
      btn.disabled = true;
      try {
        const result = await ipcCall('pick.executable', []);
        if (result && result.ok && result.path) {
          state.headlessPath = result.path;
          $('headlessPath').value = result.path;
          saveServerPrefs();
        } else if (result && result.error) {
          toast(result.error, 'err', 5000);
        }
      } catch (e) {
        toast('无法打开文件选择器：' + e.message, 'err', 5000);
      } finally {
        btn.disabled = false;
      }
    });
    $('headlessPath').addEventListener('input', () => { state.headlessPath = $('headlessPath').value.trim(); });
    $('headlessUncal').addEventListener('change', () => { state.headlessUncal = $('headlessUncal').checked; });
    $('configFilePath').addEventListener('change', () => setConfigPath($('configFilePath').value));
    $('configAutoSave').addEventListener('change', () => {
      state.configAutoSave = $('configAutoSave').checked;
      saveServerPrefs();
      syncConfigFileControls();
    });
    $('configBrowseBtn').addEventListener('click', async () => {
      const btn = $('configBrowseBtn');
      btn.disabled = true;
      try {
        let initial = currentConfigPath();
        if (!initial) {
          const def = await ipcCall('config.default', [{ mode: state.serverMode }]);
          if (def && def.ok) initial = def.path || '';
        }
        const result = await ipcCall('pick.yaml', [{ path: initial }]);
        if (result && result.ok && result.path) {
          setConfigPath(result.path);
          flash('configFileMsg', '已选择：' + state.configPath);
        } else if (result && result.error) {
          toast(result.error, 'err', 5000);
        }
      } catch (e) {
        toast('无法打开文件选择器：' + e.message, 'err', 5000);
      } finally {
        btn.disabled = false;
      }
    });
    $('configDefaultBtn').addEventListener('click', async () => {
      try {
        const result = await ipcCall('config.default', [{ mode: state.serverMode }]);
        if (result && result.ok && result.path) {
          setConfigPath(result.path);
          flash('configFileMsg', '已使用默认路径：' + state.configPath);
        }
      } catch (e) { toast(e.message, 'err', 5000); }
    });
    $('configSaveBtn').addEventListener('click', saveConfigFile);
    $('configLoadBtn').addEventListener('click', loadConfigFile);
    $('configClearBtn').addEventListener('click', () => {
      setConfigPath('');
      flash('configFileMsg', '已清除配置文件路径，当前使用界面内配置。');
    });
    $('configLoadOnStart').addEventListener('change', () => {
      state.configLoadOnStart = $('configLoadOnStart').checked;
      saveServerPrefs();
      syncConfigFileControls();
    });
    $('modeConfigPath').addEventListener('change', () => {
      setConfigPath($('modeConfigPath').value);
      if (state.serverMode === 'Headless_server') {
        state.multiLoadedPath = '';
        state.multiDevices = [];
        void loadMultiDevicesFromSessions(false).catch(() => {});
      }
    });
    $('modeConfigLoad').addEventListener('change', () => {
      state.configLoadOnStart = $('modeConfigLoad').checked;
      saveServerPrefs();
      syncConfigFileControls();
    });
    $('modeConfigAutoSave').addEventListener('change', () => {
      state.configAutoSave = $('modeConfigAutoSave').checked;
      saveServerPrefs();
      syncConfigFileControls();
    });
    $('multiAddBtn').addEventListener('click', addMultiDevice);
    $('multiScanBtn').addEventListener('click', scanMultiDevices);
    $('multiGoSessions').addEventListener('click', () => showPage('sessions'));
    $('editSessionExitBtn').addEventListener('click', exitSessionEdit);
    $('modeConfigBrowse').addEventListener('click', async () => {
      const btn = $('modeConfigBrowse');
      btn.disabled = true;
      try {
        let initial = currentConfigPath();
        if (!initial) {
          const def = await ipcCall('config.default', [{ mode: state.serverMode }]);
          if (def && def.ok) initial = def.path || '';
        }
        const result = await ipcCall('pick.yaml', [{ path: initial }]);
        if (result && result.ok && result.path) {
          setConfigPath(result.path);
          flash('configFileMsg', '已选择：' + state.configPath);
        } else if (result && result.error) {
          toast(result.error, 'err', 5000);
        }
      } catch (e) {
        toast('无法打开文件选择器：' + e.message, 'err', 5000);
      } finally {
        btn.disabled = false;
      }
    });
    $('modeConfigDefault').addEventListener('click', async () => {
      try {
        const result = await ipcCall('config.default', [{ mode: state.serverMode }]);
        if (result && result.ok && result.path) {
          setConfigPath(result.path);
          flash('configFileMsg', '已使用默认路径：' + state.configPath);
        }
      } catch (e) { toast(e.message, 'err', 5000); }
    });
    $('restartServiceBtn').addEventListener('click', () => restartCurrentService(false));
    $('restartHeadlessBtn').addEventListener('click', () => restartCurrentService(true));
    $('cliCopyBtn').addEventListener('click', () => copyText(cliPathValue(), 'CLI 路径'));
    $('cliCommandsCopyBtn').addEventListener('click', () => copyText(($('cliCommands') && $('cliCommands').textContent) || '', '终端命令'));
    $('multiCliCopyBtn').addEventListener('click', () => copyText(($('multiCliCommands') && $('multiCliCommands').textContent) || '', '多设备命令'));
    $('refreshDevicesBtn').addEventListener('click', refreshDevices);
    $('connectBtn').addEventListener('click', connectLogic);
    $('refreshAllBtn').addEventListener('click', refreshAll);
    $('retryServiceBtn').addEventListener('click', retryService);
    $('deviceSelect').addEventListener('change', deviceChanged);
    $('calibBtn').addEventListener('click', loadCalibration);

    $('sessionRefreshBtn').addEventListener('click', loadSessions);
    $('sessionStartAll').addEventListener('click', async () => {
      try {
        const data = await api('POST', '/api/v1/sessions/start-all', {}, 30000);
        const results = (data && data.results) || [];
        toast(`启动 ${results.length} 个会话`, 'ok');
        await loadSessions();
      } catch (e) { toast(e.message, 'err', 5000); }
    });
    $('sessionStopAll').addEventListener('click', async () => {
      const ok = await confirmDialog('停止全部会话', '停止所有会话并保存各自的采集？', '全部停止', true);
      if (!ok) return;
      try {
        const data = await api('POST', '/api/v1/sessions/stop-all', {}, 180000);
        const results = (data && data.results) || [];
        toast(`停止 ${results.length} 个会话`, 'ok');
        await loadSessions();
      } catch (e) { toast(e.message, 'err', 5000); }
    });

    $('logLevel').addEventListener('change', renderLogs);
    $('logClear').addEventListener('click', () => {
      state.logs = [];
      renderLogs();
      toast('日志显示已清空', 'ok');
    });

    $('outputDirAuto').addEventListener('input', () => { $('outputDir').value = $('outputDirAuto').value; });
    $('outputFileAuto').addEventListener('input', () => { $('outputFile').value = $('outputFileAuto').value; });
    $('outputDir').addEventListener('input', () => { $('outputDirAuto').value = $('outputDir').value; });
    $('outputFile').addEventListener('input', () => { $('outputFileAuto').value = $('outputFile').value; });

    $('modalCancel').addEventListener('click', () => closeDialog(false));
    $('modalOk').addEventListener('click', () => closeDialog(true));
    $('overlay').addEventListener('click', (e) => { if (e.target === $('overlay')) closeDialog(false); });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && $('overlay').classList.contains('show')) closeDialog(false);
    });

    $('digitalRateUnit').addEventListener('change', () => convertRateUnit('digital'));
    $('analogRateUnit').addEventListener('change', () => convertRateUnit('analog'));
    ['capture', 'channels', 'trigger'].forEach((name) => {
      const page = $('page-' + name);
      if (!page) return;
      page.addEventListener('input', () => { state.configDirty = true; });
      page.addEventListener('change', () => { state.configDirty = true; });
    });
    $('triggerChan').addEventListener('change', () => {
      if (state.cfg) state.cfg.capture.trigger.channel_index = num($('triggerChan').value);
    });
    $('triggerType').addEventListener('change', () => {
      if (state.cfg) state.cfg.capture.trigger.type = $('triggerType').value;
    });

    window.addEventListener('error', (e) => {
      const message = e.message || '未知错误';
      reportUIError('界面错误：' + message);
      // WebKit 对跨源/注入脚本只给出 "Script error."，已写入日志，不重复弹错。
      if (message !== 'Script error.') toast('界面错误：' + message, 'err', 5000);
    });
    window.addEventListener('unhandledrejection', (e) => {
      const msg = e.reason && e.reason.message ? e.reason.message : String(e.reason || '未知错误');
      reportUIError('未处理的 Promise 错误：' + msg);
      toast(msg, 'err', 5000);
    });
  }

