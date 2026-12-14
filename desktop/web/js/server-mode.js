'use strict';

  /* ---------------- server mode ---------------- */
  function loadServerPrefs() {
    try {
      const mode = localStorage.getItem('saleae.serverMode');
      if (SERVER_MODES.includes(mode)) state.serverMode = mode;
      SERVER_MODES.forEach((m) => {
        const v = localStorage.getItem('saleae.addr.' + m);
        if (v && v.trim()) state.serverAddr[m] = v.trim();
      });
      state.headlessPath = localStorage.getItem('saleae.headlessPath') || '';
      state.headlessUncal = localStorage.getItem('saleae.headlessUncal') === '1';
      SERVER_MODES.forEach((m) => {
        const v = localStorage.getItem('saleae.configPath.' + m);
        if (v !== null) state.configPaths[m] = v;
      });
      const legacyPath = localStorage.getItem('saleae.configPath');
      if (legacyPath && localStorage.getItem('saleae.configPath.' + state.serverMode) === null) {
        state.configPaths[state.serverMode] = legacyPath;
        localStorage.setItem('saleae.configPath.' + state.serverMode, legacyPath);
      }
      state.configPath = state.configPaths[state.serverMode] || '';
      const autoSave = localStorage.getItem('saleae.configAutoSave');
      if (autoSave !== null) state.configAutoSave = autoSave === '1';
      const loadOnStart = localStorage.getItem('saleae.configLoadOnStart');
      if (loadOnStart !== null) state.configLoadOnStart = loadOnStart === '1';
    } catch (_) {}
  }
  function saveServerPrefs() {
    try {
      localStorage.setItem('saleae.serverMode', state.serverMode);
      SERVER_MODES.forEach((m) => localStorage.setItem('saleae.addr.' + m, state.serverAddr[m] || DEFAULT_SERVER_ADDR));
      localStorage.setItem('saleae.headlessPath', state.headlessPath || '');
      localStorage.setItem('saleae.headlessUncal', state.headlessUncal ? '1' : '0');
      SERVER_MODES.forEach((m) => localStorage.setItem('saleae.configPath.' + m, state.configPaths[m] || ''));
      localStorage.setItem('saleae.configAutoSave', state.configAutoSave ? '1' : '0');
      localStorage.setItem('saleae.configLoadOnStart', state.configLoadOnStart ? '1' : '0');
    } catch (_) {}
  }
  function renderModeChooser() {
    $$('.server-choice').forEach((card) => {
      card.classList.toggle('active', card.dataset.server === state.serverMode);
    });
    const addr = state.serverAddr[state.serverMode] || DEFAULT_SERVER_ADDR;
    const input = $('modeAddress');
    if (input) input.value = addr;
    const headless = state.serverMode === 'Headless_server';
    $('headlessSettings').style.display = headless ? '' : 'none';
    if (headless) {
      $('headlessPath').value = state.headlessPath || '';
      $('headlessUncal').checked = !!state.headlessUncal;
    }
    syncConfigFileControls();
    if ($('modeConfigLabel')) $('modeConfigLabel').innerHTML = headless
      ? 'Sessions YAML <span class="hint">--multi</span>'
      : '配置文件 YAML <span class="hint">可选</span>';
    if ($('modeConfigPath')) $('modeConfigPath').placeholder = headless ? 'sessions.yaml' : '留空则使用界面内配置';
    if ($('modeConfigDesc')) $('modeConfigDesc').textContent = headless
      ? '进入控制台时导入；不存在则按多设备列表生成 sessions 模板。选文件夹会自动使用 Headless_server.sessions.yaml。'
      : '进入控制台时载入；不存在则生成模板。选文件夹会自动使用 logic2_server.yaml。';
    if ($('modeConfigAutoSaveLabel')) $('modeConfigAutoSaveLabel').style.display = headless ? 'none' : '';
    if (headless) renderMultiDevices();
    $('modeAddressDesc').textContent = headless
      ? 'Headless server 地址；应用会自动启动你选择的可执行文件。'
      : 'Logic 2 默认监听 127.0.0.1:10430。';
    $('modeHintText').textContent = headless
      ? '多设备会话会写入 sessions YAML，并用 --multi 启动控制器；每个设备输出独立 .sal。'
      : '请在 Logic 2 中启用 Automation Server 后再开始采集。地址可在此修改。';
    $('modeConfirm').disabled = false;
    $('modeConfirm').textContent = '进入控制台';
  }
  function openModeChooser() {
    renderModeChooser();
    $('modeOverlay').classList.add('show');
    setTimeout(() => $('modeAddress').focus(), 60);
    if (state.serverMode === 'Headless_server') {
      void loadMultiDevicesFromSessions(false).catch(() => {});
    }
  }
  function selectServerMode(mode) {
    if (!SERVER_MODES.includes(mode)) return;
    const cur = state.serverMode;
    const input = $('modeAddress');
    if (input && input.value.trim()) state.serverAddr[cur] = input.value.trim();
    const pathInput = $('modeConfigPath');
    if (pathInput) state.configPaths[cur] = pathInput.value.trim();
    state.serverMode = mode;
    state.configPath = currentConfigPath();
    saveServerPrefs();
    renderModeChooser();
    ensureDefaultConfigPath(mode);
    if (mode === 'Headless_server') {
      void loadMultiDevicesFromSessions(false).catch(() => {});
    }
  }
  function renderServerMode() {
    const addr = state.serverAddr[state.serverMode] || DEFAULT_SERVER_ADDR;
    const badge = $('serverModeBadge');
    if (badge) {
      badge.textContent = state.serverMode;
      badge.classList.toggle('headless', state.serverMode === 'Headless_server');
      badge.title = `${state.serverMode} · ${addr}`;
    }
    if ($('aboutServerMode')) $('aboutServerMode').textContent = `${state.serverMode} · ${addr}`;
    updateServiceControls();
  }
  async function confirmServerMode() {
    const addr = $('modeAddress').value.trim();
    if (!addr || /\s/.test(addr) || !addr.includes(':')) {
      $('modeHintText').textContent = '请输入 host:port 格式的 Automation Server 地址，例如 127.0.0.1:10430。';
      $('modeAddress').focus();
      return;
    }
    const headless = state.serverMode === 'Headless_server';
    state.headlessPath = $('headlessPath').value.trim();
    state.headlessUncal = $('headlessUncal').checked;
    if (headless && !state.headlessPath) {
      $('modeHintText').textContent = '请选择 Headless server 可执行文件，确认后会自动启动。';
      $('headlessPath').focus();
      return;
    }
    state.serverAddr[state.serverMode] = addr;
    state.configPaths[state.serverMode] = $('modeConfigPath').value.trim();
    state.configPath = state.configPaths[state.serverMode];
    state.configAutoSave = $('modeConfigAutoSave').checked;
    state.configLoadOnStart = $('modeConfigLoad').checked;
    saveServerPrefs();
    syncConfigFileControls();
    const btn = $('modeConfirm');

    if (headless && !state.configPath) {
      try {
        const def = await ipcCall('config.default', [{ mode: 'Headless_server' }]);
        if (def && def.ok && def.path) {
          state.configPaths.Headless_server = def.path;
          state.configPath = def.path;
          syncConfigFileControls();
        }
      } catch (_) {}
    }

    if (headless) {
      btn.disabled = true;
      btn.textContent = '正在准备多设备…';
      $('modeHintText').textContent = '正在生成 sessions YAML 与设备模板…';
      try {
        if (state.configLoadOnStart && state.multiLoadedPath !== state.configPath) {
          await loadMultiDevicesFromSessions(true);
        } else {
          ensureMultiRows();
        }
        const specs = buildMultiDeviceSpecs(addr);
        const written = await ipcCall('multi.write', [{ path: state.configPath, devices: specs }]);
        if (!written || !written.ok) throw new Error((written && written.error) || '写入 sessions YAML 失败');
        state.configPath = written.path || state.configPath;
        state.configPaths.Headless_server = state.configPath;
        state.multiDevices = specs.map((spec, i) => ({
          ...state.multiDevices[i],
          name: spec.name,
          deviceId: spec.config.logic2 ? spec.config.logic2.device_id : '',
          outputFile: spec.config.output ? spec.config.output.filename : '',
          configPath: spec.config_path,
          config: spec.config,
          yamlAuto: false,
        }));
        state.multiLoadedPath = state.configPath;
        saveServerPrefs();
        syncConfigFileControls();
        btn.textContent = '正在启动 Headless…';
        $('modeHintText').textContent = '正在启动 Headless server，并等待端口就绪…';
        const hr = await ipcCall('headless.ensure', [{
          path: state.headlessPath,
          address: addr,
          allow_uncalibrated: !!state.headlessUncal,
        }]);
        if (!hr || typeof hr !== 'object' || !hr.ok) throw new Error((hr && hr.error) || 'Headless server 启动失败');
        btn.textContent = '正在启动多会话服务…';
        $('modeHintText').textContent = '正在用 --multi 启动控制器服务…';
        const sr = await ipcCall('service.restart', [{ mode: 'Headless_server', multi_path: state.configPath, force: true }]);
        if (!sr || !sr.ok) throw new Error((sr && sr.error) || '多会话服务启动失败');
        state.multiMode = true;
        state.editingSession = '';
        state.editingSessionConfigPath = '';
        state.editingDeviceKind = '';
        state.modeReady = true;
        state.yamlLoaded = true;
        state.pendingServer = false;
        $('modeOverlay').classList.remove('show');
        renderServerMode();
        btn.disabled = false;
        btn.textContent = '进入控制台';
        showPage('sessions');
        await loadSessions();
        toast(`多会话服务已启动（${specs.length} 个设备）`, 'ok', 5000);
        await pollStatus();
      } catch (e) {
        $('modeHintText').textContent = '多设备启动失败：' + e.message;
        btn.disabled = false;
        btn.textContent = '进入控制台';
      }
      return;
    }

    if (state.configLoadOnStart && state.configPath) {
      btn.disabled = true;
      btn.textContent = '正在载入 YAML…';
      $('modeHintText').textContent = '正在载入 YAML 配置…';
      try {
        await preloadYamlForStartup(state.configPath);
      } catch (e) {
        $('modeHintText').textContent = 'YAML 配置载入失败：' + e.message;
        btn.disabled = false;
        btn.textContent = '进入控制台';
        return;
      }
    }

    btn.disabled = true;
    btn.textContent = '正在切换单设备服务…';
    try {
      const sr = await ipcCall('service.restart', [{ mode: 'logic2_server' }]);
      if (!sr || !sr.ok) throw new Error((sr && sr.error) || '单设备服务切换失败');
      try { await ipcCall('headless.stop', []); } catch (_) {}
    } catch (e) {
      $('modeHintText').textContent = '切换单设备服务失败：' + e.message;
      btn.disabled = false;
      btn.textContent = '进入控制台';
      return;
    }
    state.multiMode = false;
    state.editingSession = '';
    state.editingSessionConfigPath = '';
    state.editingDeviceKind = '';
    state.modeReady = true;
    state.pendingServer = true;
    $('modeOverlay').classList.remove('show');
    renderServerMode();
    btn.disabled = false;
    btn.textContent = '进入控制台';
    if (state.cfg) {
      state.cfg.logic2.address = addr;
      $('logicAddress').value = addr;
    }
    await applyServerMode();
  }

  async function applyServerMode() {
    if (state.multiMode) return;
    if (!state.modeReady || !state.cfg) return;
    const addr = (state.serverAddr[state.serverMode] || '').trim();
    if (!addr) return;
    if (state.cfg.logic2.address !== addr) state.cfg.logic2.address = addr;
    $('logicAddress').value = addr;
    if (!state.online) { state.pendingServer = true; return; }
    if (state.applyingServer) { state.pendingServer = true; return; }
    state.applyingServer = true;
    state.pendingServer = false;
    try {
      await queueConfigWrite(async () => {
        let cfg;
        try { cfg = collectConfig(); } catch (_) { cfg = clone(state.cfg); }
        cfg.logic2.address = addr;
        const applied = await api('PUT', '/api/v1/config', cfg, 12000);
        state.cfg = normalizeConfig(applied || cfg);
        persistConfig(state.cfg);
        if (!state.multiMode) autoSaveYaml(state.cfg);
        const st = await api('POST', '/api/v1/connect', { address: addr }, 20000);
        state.status = st || state.status;
        $('logicAddress').value = addr;
        $('captureError').textContent = '';
        flash('captureMsg', `服务器：${state.serverMode} · ${addr}`, 'ok');
        toast(`${state.serverMode} 已连接`, 'ok');
        renderServerMode();
        await pollStatus();
      });
    } catch (e) {
      flash('captureError', e.message, 'err');
      toast(e.message, 'err', 6000);
    } finally {
      state.applyingServer = false;
    }
  }

