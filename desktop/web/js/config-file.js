'use strict';

  /* ---------------- YAML config file ---------------- */
  function currentConfigPath() {
    return state.configPaths[state.serverMode] || state.configPath || '';
  }
  async function ensureDefaultConfigPath(mode) {
    if (state.configPaths[mode]) return;
    const key = 'saleae.configPath.' + mode;
    try {
      if (localStorage.getItem(key) !== null) return;
      const result = await ipcCallWithTimeout('config.default', [{ mode }], 5000);
      if (!result || !result.ok || !result.path) return;
      state.configPaths[mode] = result.path;
      if (mode === state.serverMode) state.configPath = result.path;
      saveServerPrefs();
      syncConfigFileControls();
    } catch (_) {}
  }
  async function initModeConfigPaths() {
    await Promise.all(SERVER_MODES.map((m) => ensureDefaultConfigPath(m)));
    state.configPath = currentConfigPath();
    saveServerPrefs();
    syncConfigFileControls();
  }
  function syncConfigFileControls() {
    const path = currentConfigPath();
    state.configPath = path;
    if ($('configFilePath')) $('configFilePath').value = path;
    if ($('configAutoSave')) $('configAutoSave').checked = !!state.configAutoSave;
    if ($('configLoadOnStart')) $('configLoadOnStart').checked = !!state.configLoadOnStart;
    if ($('modeConfigPath')) $('modeConfigPath').value = path;
    if ($('modeConfigAutoSave')) $('modeConfigAutoSave').checked = !!state.configAutoSave;
    if ($('modeConfigLoad')) $('modeConfigLoad').checked = !!state.configLoadOnStart;
    if ($('configModeBadge')) $('configModeBadge').textContent = state.serverMode;
    updateConfigFileButtons();
  }
  function renderConfigFileWidgets() {
    syncConfigFileControls();
  }
  function updateConfigFileButtons() {
    const hasPath = !!currentConfigPath();
    const locked = isBusy();
    if ($('configSaveBtn')) $('configSaveBtn').disabled = locked || !hasPath;
    if ($('configLoadBtn')) $('configLoadBtn').disabled = locked || !hasPath || !state.online;
    if ($('configClearBtn')) $('configClearBtn').disabled = locked || !hasPath;
    if ($('configBrowseBtn')) $('configBrowseBtn').disabled = locked;
    if ($('configDefaultBtn')) $('configDefaultBtn').disabled = locked;
  }
  function setConfigPath(path) {
    const value = String(path || '').trim();
    state.configPaths[state.serverMode] = value;
    state.configPath = value;
    saveServerPrefs();
    syncConfigFileControls();
  }
  async function autoSaveYaml(cfg) {
    if (state.multiMode || state.serverMode === 'Headless_server') return;
    const path = currentConfigPath();
    if (!state.configAutoSave || !path) return;
    try {
      const result = await ipcCall('config.write', [{ path, mode: state.serverMode, config: cfg }]);
      if (!result || !result.ok) throw new Error((result && result.error) || '写入失败');
      flash('configFileMsg', '已自动写入：' + (result.path || path), 'ok');
    } catch (e) {
      flash('configFileMsg', '自动写入失败：' + e.message, 'err');
    }
  }
  async function saveConfigFile() {
    const path = currentConfigPath();
    if (!path) {
      flash('configFileMsg', '请先选择 YAML 配置文件位置。', 'err');
      return;
    }
    try {
      const cfg = collectConfig();
      const result = await ipcCall('config.write', [{ path, mode: state.serverMode, config: cfg }]);
      if (!result || !result.ok) throw new Error((result && result.error) || '写入失败');
      state.cfg = cfg;
      persistConfig(cfg);
      state.configPaths[state.serverMode] = result.path || path;
      state.configPath = state.configPaths[state.serverMode];
      saveServerPrefs();
      renderConfigFileWidgets();
      flash('configFileMsg', '已保存：' + state.configPath, 'ok');
      toast('配置已写入 YAML', 'ok');
    } catch (e) {
      flash('configFileMsg', '保存失败：' + e.message, 'err');
      toast(e.message, 'err', 5000);
    }
  }
  async function applyYamlConfig(result) {
    if (!result || !result.ok) throw new Error((result && result.error) || '读取配置文件失败');
    if (!state.online) throw new Error('控制器服务未连接，无法应用 YAML 配置');
    const next = normalizeConfig(result.config);
    const seq = ++state.configSeq;
    state.configDirty = true;
    await queueConfigWrite(async () => {
      const applied = await api('PUT', '/api/v1/config', next, 15000);
      if (seq !== state.configSeq) return;
      state.cfg = normalizeConfig(applied || next);
      fillConfigWidgets();
      persistConfig(state.cfg);
    });
    return result.path;
  }
  async function loadConfigFile() {
    const current = currentConfigPath();
    if (!current) {
      flash('configFileMsg', '请先选择 YAML 配置文件位置。', 'err');
      return;
    }
    try {
      const result = await ipcCall('config.read', [{ path: current, mode: state.serverMode }]);
      const path = await applyYamlConfig(result);
      state.configPaths[state.serverMode] = path || current;
      state.configPath = state.configPaths[state.serverMode];
      saveServerPrefs();
      renderConfigFileWidgets();
      flash('configFileMsg', '已从文件载入并应用：' + state.configPath, 'ok');
      toast('YAML 配置已载入', 'ok');
    } catch (e) {
      flash('configFileMsg', '载入失败：' + e.message, 'err');
      toast(e.message, 'err', 5000);
    }
  }
  async function preloadYamlForStartup(path) {
    state.configSeq++;
    state.configDirty = false;
    const result = await ipcCall('config.read', [{ path, mode: state.serverMode }]);
    if (!result || !result.ok) {
      const message = (result && result.error) || '读取失败';
      if (/no such file|cannot find|找不到|不存在/i.test(message)) {
        const template = normalizeConfig(state.cfg || defaultConfig());
        const written = await ipcCall('config.write', [{ path, mode: state.serverMode, config: template }]);
        if (!written || !written.ok) {
          throw new Error((written && written.error) || '生成配置模板失败');
        }
        state.cfg = template;
        state.yamlLoaded = true;
        state.configPaths[state.serverMode] = written.path || path;
        state.configPath = state.configPaths[state.serverMode];
        fillConfigWidgets();
        persistConfig(state.cfg);
        saveServerPrefs();
        syncConfigFileControls();
        const target = state.configPath;
        flash('configFileMsg', '已生成配置模板：' + target + '，可在界面中修改后保存。', 'ok');
        toast('已生成 YAML 配置模板', 'ok', 5000);
        return 'generated';
      }
      throw new Error(message);
    }
    state.cfg = normalizeConfig(result.config);
    state.yamlLoaded = true;
    state.configPaths[state.serverMode] = result.path || path;
    state.configPath = state.configPaths[state.serverMode];
    fillConfigWidgets();
    persistConfig(state.cfg);
    saveServerPrefs();
    syncConfigFileControls();
    flash('configFileMsg', '启动时已导入 YAML：' + state.configPath, 'ok');
    toast('已导入 YAML 配置', 'ok', 4000);
    return 'loaded';
  }

