'use strict';

  /* ---------------- multi-device headless ---------------- */
  function fileSafe(s) {
    return String(s || 'device').replace(/[^A-Za-z0-9_-]+/g, '_').replace(/^_+|_+$/g, '') || 'device';
  }
  function deviceYamlPath(name, sessionsPath = currentConfigPath()) {
    if (!sessionsPath) return '';
    const sep = sessionsPath.includes('\\') ? '\\' : '/';
    const cut = Math.max(sessionsPath.lastIndexOf('\\'), sessionsPath.lastIndexOf('/'));
    const dir = cut >= 0 ? sessionsPath.slice(0, cut) : '';
    const baseFile = cut >= 0 ? sessionsPath.slice(cut + 1) : sessionsPath;
    const base = baseFile.replace(/\.sessions\.ya?ml$/i, '').replace(/\.ya?ml$/i, '');
    return (dir ? dir + sep : '') + base + '.' + fileSafe(name) + '.yaml';
  }
  function nextMultiName() {
    const used = new Set(state.multiDevices.map((d) => d.name));
    for (const ch of 'ABCDEFGHIJKLMNOPQRSTUVWXYZ') {
      const name = 'DUT-' + ch;
      if (!used.has(name)) return name;
    }
    return 'DUT-' + (state.multiDevices.length + 1);
  }
  function newMultiRow() {
    const name = nextMultiName();
    return {
      name,
      deviceId: '',
      outputFile: name + '_{timestamp}.sal',
      configPath: deviceYamlPath(name),
      config: null,
      yamlAuto: true,
    };
  }
  function ensureMultiRows() {
    if (!state.multiDevices.length) state.multiDevices.push(newMultiRow());
  }
  function renderMultiDevices() {
    const box = $('multiDeviceRows');
    if (!box) return;
    ensureMultiRows();
    box.innerHTML = '';
    state.multiDevices.forEach((row, idx) => {
      const el = document.createElement('div');
      el.className = 'multi-row';
      const name = document.createElement('input');
      name.type = 'text';
      name.placeholder = 'DUT-A';
      name.value = row.name || '';
      const devId = document.createElement('select');
      const current = row.deviceId || '';
      const options = [{ id: '', label: state.scannedDevices.length ? '未选择' : '未选择（请先扫描）' }];
      const seenIds = new Set(['']);
      state.scannedDevices.forEach((d) => {
        if (!seenIds.has(d.id)) {
          seenIds.add(d.id);
          options.push({ id: d.id, label: `${d.id} · ${d.model || d.kind || '设备'}${d.is_simulation ? '（模拟）' : ''}` });
        }
      });
      if (current && !seenIds.has(current)) {
        options.push({ id: current, label: `当前设备 · ${current}` });
      }
      options.forEach((opt) => {
        const o = document.createElement('option');
        o.value = opt.id;
        o.textContent = opt.label;
        devId.appendChild(o);
      });
      devId.value = current;
      if (devId.selectedIndex >= 0) devId.title = devId.options[devId.selectedIndex].textContent;
      const output = document.createElement('input');
      output.type = 'text';
      output.placeholder = '{name}_{timestamp}.sal';
      output.value = row.outputFile || '';
      const yaml = document.createElement('input');
      yaml.type = 'text';
      yaml.className = 'mono';
      yaml.placeholder = '设备 YAML 路径';
      yaml.value = row.configPath || '';
      const remove = document.createElement('button');
      remove.type = 'button';
      remove.className = 'remove';
      remove.textContent = '×';
      remove.title = '删除该设备';
      name.addEventListener('input', () => {
        row.name = name.value;
        if (row.yamlAuto) {
          row.configPath = deviceYamlPath(name.value || 'DUT');
          yaml.value = row.configPath;
        }
      });
      devId.addEventListener('change', () => {
        row.deviceId = devId.value;
        if (devId.selectedIndex >= 0) devId.title = devId.options[devId.selectedIndex].textContent;
      });
      output.addEventListener('input', () => { row.outputFile = output.value; });
      yaml.addEventListener('input', () => { row.configPath = yaml.value; row.yamlAuto = false; });
      remove.addEventListener('click', () => {
        state.multiDevices.splice(idx, 1);
        renderMultiDevices();
      });
      el.append(name, devId, output, yaml, remove);
      box.appendChild(el);
    });
    $('multiHint').textContent = `${state.multiDevices.length} / ${MAX_MULTI_DEVICES} 台设备；每个会话独立 YAML 与 .sal，服务以 --multi 启动。`;
    if ($('multiAddBtn')) $('multiAddBtn').disabled = state.multiDevices.length >= MAX_MULTI_DEVICES;
    applyDisabledState();
  }
  function addMultiDevice() {
    if (state.multiDevices.length >= MAX_MULTI_DEVICES) {
      toast(`最多支持 ${MAX_MULTI_DEVICES} 台设备`, 'warn', 4000);
      return;
    }
    state.multiDevices.push(newMultiRow());
    renderMultiDevices();
  }
  async function scanMultiDevices() {
    const btn = $('multiScanBtn');
    const addr = $('modeAddress').value.trim();
    if (!addr) { toast('请先填写 Headless server 地址', 'warn'); return; }
    if (!state.headlessPath) { toast('请先选择 Headless server 可执行文件', 'warn'); return; }
    btn.disabled = true;
    btn.textContent = '扫描中…';
    let switched = false;
    const prevAddr = state.status.address || (state.cfg && state.cfg.logic2 && state.cfg.logic2.address) || '';
    try {
      if (!state.online) {
        await ipcCall('service.ensure', []);
        await pollStatus();
      }
      const hr = await ipcCall('headless.ensure', [{
        path: state.headlessPath,
        address: addr,
        allow_uncalibrated: !!state.headlessUncal,
      }]);
      if (!hr || !hr.ok) throw new Error((hr && hr.error) || 'Headless server 未就绪');
      await api('POST', '/api/v1/connect', { address: addr }, 20000);
      switched = true;
      const data = await api('GET', '/api/v1/devices', null, 10000);
      const all = (data && data.devices) || [];
      if (!all.length) throw new Error('未发现可用设备');
      state.scannedDevices = all.map((d) => ({
        id: d.id,
        model: d.model || '',
        kind: d.kind || '',
        is_simulation: !!d.is_simulation,
      }));
      renderMultiDevices();
      const realCount = state.scannedDevices.filter((d) => !d.is_simulation).length;
      $('modeHintText').textContent = realCount
        ? `扫描到 ${realCount} 台真实设备（共 ${all.length} 台），请在“设备 ID”下拉框中选择。`
        : `仅发现 ${all.length} 台模拟设备，请在“设备 ID”下拉框中选择。`;
      toast(`扫描到 ${all.length} 台设备，请在设备 ID 下拉框选择`, 'ok', 5000);
    } catch (e) {
      $('modeHintText').textContent = '扫描设备失败：' + e.message;
      toast(e.message, 'err', 5000);
    } finally {
      if (switched && prevAddr && prevAddr !== addr) {
        try { await api('POST', '/api/v1/connect', { address: prevAddr }, 8000); } catch (_) {}
      }
      btn.disabled = false;
      btn.textContent = '扫描设备';
    }
  }
  async function loadMultiDevicesFromSessions(force = false) {
    const path = currentConfigPath();
    if (!path) {
      ensureMultiRows();
      renderMultiDevices();
      return;
    }
    if (!force && state.multiLoadedPath === path && state.multiDevices.length) {
      renderMultiDevices();
      return;
    }
    const result = await ipcCall('multi.read', [{ path }]);
    if (result && result.ok) {
      if ((result.devices || []).length > MAX_MULTI_DEVICES) {
        const msg = `sessions 中包含 ${result.devices.length} 台设备，超过最多 ${MAX_MULTI_DEVICES} 台`;
        if (force) throw new Error(msg);
        $('modeHintText').textContent = msg;
        ensureMultiRows();
        renderMultiDevices();
        return;
      }
      if (state.multiLoadedPath !== path) state.multiDevices = [];
      state.multiDevices = (result.devices || []).map((d) => {
        const cfg = d.config || {};
        return {
          name: d.name || '',
          deviceId: (cfg.logic2 && cfg.logic2.device_id) || '',
          outputFile: (cfg.output && cfg.output.filename) || '',
          configPath: d.config_path || '',
          config: cfg,
          yamlAuto: false,
        };
      });
      state.multiLoadedPath = path;
      ensureMultiRows();
      const firstAddr = state.multiDevices[0] && state.multiDevices[0].config && state.multiDevices[0].config.logic2 && state.multiDevices[0].config.logic2.address;
      if (firstAddr) {
        state.serverAddr.Headless_server = firstAddr;
        state.currentAddr = firstAddr;
        if ($('modeAddress') && state.serverMode === 'Headless_server') $('modeAddress').value = firstAddr;
      }
      renderMultiDevices();
      $('modeHintText').textContent = `已导入 ${state.multiDevices.length} 个设备，可在进入控制台前修改。`;
      return;
    }
    const error = (result && result.error) || '';
    const sessionsMissing = /读取 sessions YAML 失败/i.test(error) && /no such file|cannot find|The system cannot find|找不到|不存在/i.test(error);
    if (sessionsMissing) {
      state.multiLoadedPath = path;
      ensureMultiRows();
      renderMultiDevices();
      $('modeHintText').textContent = 'sessions YAML 不存在，将按当前多设备列表生成模板。';
      return;
    }
    const single = await ipcCall('config.read', [{ path, mode: 'Headless_server' }]);
    if (single && single.ok && single.config && single.config.capture) {
      const def = await ipcCall('config.default', [{ mode: 'Headless_server' }]);
      const nextPath = (def && def.ok && def.path) ? def.path : path;
      const cfg = single.config;
      state.configPaths.Headless_server = nextPath;
      state.configPath = nextPath;
      state.multiDevices = [{
        name: 'DUT-A',
        deviceId: (cfg.logic2 && cfg.logic2.device_id) || '',
        outputFile: (cfg.output && cfg.output.filename) || 'DUT-A_{timestamp}.sal',
        configPath: deviceYamlPath('DUT-A', nextPath),
        config: cfg,
        yamlAuto: true,
      }];
      state.multiLoadedPath = '';
      saveServerPrefs();
      syncConfigFileControls();
      renderMultiDevices();
      $('modeHintText').textContent = '检测到旧版单设备 YAML，已转换为多设备模板；确认后另存为 sessions YAML。';
      return;
    }
    if (force) throw new Error(error || '导入 sessions YAML 失败');
    $('modeHintText').textContent = '导入 sessions 失败：' + (error || '格式无效');
    ensureMultiRows();
    renderMultiDevices();
  }
  function buildMultiDeviceSpecs(addr) {
    ensureMultiRows();
    if (!state.multiDevices.length) throw new Error('至少需要配置一个设备');
    if (state.multiDevices.length > MAX_MULTI_DEVICES) throw new Error(`最多支持 ${MAX_MULTI_DEVICES} 台设备`);
    const names = new Set();
    const ids = new Set();
    const paths = new Set();
    const outputs = new Set();
    const specs = [];
    state.multiDevices.forEach((row, idx) => {
      const name = String(row.name || '').trim();
      if (!name) throw new Error(`第 ${idx + 1} 个设备缺少名称`);
      if (names.has(name)) throw new Error(`设备名称重复：${name}`);
      names.add(name);
      const deviceId = String(row.deviceId || '').trim();
      if (state.multiDevices.length > 1 && !deviceId) throw new Error(`设备 ${name} 缺少 Device ID`);
      if (deviceId) {
        if (ids.has(deviceId)) throw new Error(`Device ID 重复：${deviceId}`);
        ids.add(deviceId);
      }
      let cfgPath = String(row.configPath || '').trim() || deviceYamlPath(name);
      if (!cfgPath) throw new Error(`设备 ${name} 缺少 YAML 路径`);
      if (paths.has(cfgPath)) throw new Error(`设备 YAML 路径重复：${cfgPath}`);
      paths.add(cfgPath);
      const base = row.config ? clone(row.config) : clone(state.cfg || defaultConfig());
      if (!base.capture) throw new Error(`设备 ${name} 的配置缺少 capture 段`);
      base.logic2 = Object.assign({}, base.logic2 || {}, { address: addr, device_id: deviceId });
      const outName = String(row.outputFile || '').trim() || `${fileSafe(name)}_{timestamp}.sal`;
      base.output = Object.assign({}, base.output || {}, { filename: outName, auto_save: true });
      const outKey = String(base.output.directory || '').toLowerCase() + '|' + outName.toLowerCase();
      if (outputs.has(outKey)) throw new Error(`设备 ${name} 的输出文件与其它设备重复：${outName}`);
      outputs.add(outKey);
      row.name = name;
      row.deviceId = deviceId;
      row.configPath = cfgPath;
      row.outputFile = outName;
      row.config = base;
      specs.push({ name, config_path: cfgPath, config: base });
    });
    return specs;
  }

