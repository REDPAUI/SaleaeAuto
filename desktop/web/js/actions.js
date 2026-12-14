'use strict';

  /* ---------------- actions ---------------- */
  async function editSessionConfig(name) {
    try {
      const sess = state.sessions.find((s) => s.name === name) || {};
      const cfg = await api('GET', `/api/v1/sessions/${encodeURIComponent(name)}/config`, null, 10000);
      state.editingSession = name;
      state.editingSessionConfigPath = sess.config || '';
      const statusKind = sess.status && (sess.status.device_kind || (sess.status.devices && sess.status.devices[0] && sess.status.devices[0].kind));
      const known = state.devices.find((d) => cfg && cfg.logic2 && d.id === cfg.logic2.device_id);
      state.editingDeviceKind = statusKind || (known && known.kind) || '';
      state.configSeq++;
      state.configDirty = false;
      state.cfg = normalizeConfig(cfg);
      fillConfigWidgets();
      renderStatus();
      showPage('channels');
      toast(`正在编辑会话 ${name}`, 'ok', 3000);
    } catch (e) {
      toast(e.message, 'err', 5000);
    }
  }
  async function exitSessionEdit() {
    const name = state.editingSession;
    state.editingSession = '';
    state.editingSessionConfigPath = '';
    state.editingDeviceKind = '';
    renderStatus();
    showPage('sessions');
    void loadSessions();
    try {
      const cfg = await api('GET', '/api/v1/config', null, 8000);
      state.configSeq++;
      state.configDirty = false;
      state.cfg = normalizeConfig(cfg);
      fillConfigWidgets();
    } catch (_) {}
    if (name) toast(`已退出会话 ${name} 的编辑`, 'info', 2500);
  }
  async function applySessionConfig() {
    const name = state.editingSession;
    if (!name) return;
    let cfg;
    try { cfg = collectConfig(); } catch (e) {
      setConfigFeedback(e.message, 'err');
      toast(e.message, 'err', 6000);
      return;
    }
    const seq = ++state.configSeq;
    state.configDirty = true;
    await queueConfigWrite(async () => {
      if (seq !== state.configSeq) return;
      try {
        const applied = await api('PUT', `/api/v1/sessions/${encodeURIComponent(name)}/config`, cfg, 15000);
        if (seq !== state.configSeq) return;
        state.cfg = normalizeConfig(applied || cfg);
        fillConfigWidgets();
        const path = state.editingSessionConfigPath || ((state.sessions.find((s) => s.name === name) || {}).config);
        if (path) {
          const written = await ipcCall('config.write', [{ path, mode: 'Headless_server', config: state.cfg }]);
          if (!written || !written.ok) throw new Error((written && written.error) || '写入设备 YAML 失败');
        }
        setConfigFeedback(`会话 ${name} 配置已应用。`, 'ok');
        toast(`会话 ${name} 配置已应用`, 'ok', 4000);
        void loadSessions();
      } catch (e) {
        if (seq !== state.configSeq) return;
        setConfigFeedback(e.message, 'err');
        toast(e.message, 'err', 6000);
      }
    });
  }
  async function applyConfig() {
    if (state.editingSession) { await applySessionConfig(); return; }
    let cfg;
    try { cfg = collectConfig(); } catch (e) {
      setConfigFeedback(e.message, 'err');
      toast(e.message, 'err', 5000);
      return;
    }
    const seq = ++state.configSeq;
    state.configDirty = true;
    await queueConfigWrite(async () => {
      if (seq !== state.configSeq) return;
      try {
        const applied = await api('PUT', '/api/v1/config', cfg, 12000);
        if (seq !== state.configSeq) return;
        state.cfg = normalizeConfig(applied || cfg);
        fillConfigWidgets();
        persistConfig(state.cfg);
        await autoSaveYaml(state.cfg);
        setConfigFeedback('配置已应用。', 'ok');
        toast('配置已应用', 'ok');
      } catch (e) {
        if (seq !== state.configSeq) return;
        setConfigFeedback(e.message, 'err');
        toast(e.message, 'err', 5000);
      }
    });
  }

  async function startCapture() {
    if (state.editingSession || state.multiMode || state.pending) return;
    if (state.status.state === 'CAPTURING') return;
    if (!state.online) {
      toast('控制器服务未连接', 'warn');
      return;
    }
    let cfg;
    try {
      cfg = collectConfig();
    } catch (e) {
      flash('captureError', e.message, 'err');
      toast(e.message, 'err', 5000);
      return;
    }
    state.pending = true;
    state.configSeq++;
    state.configDirty = true;
    renderStatus();
    try {
      const st = await api('POST', '/api/v1/capture/start', { config: cfg }, 20000);
      state.cfg = cfg;
      persistConfig(cfg);
      autoSaveYaml(cfg);
      state.status = st || state.status;
      $('captureError').textContent = '';
      flash('captureMsg', `已开始采集（${modeLabel(cfg.capture.mode)}）`, 'ok');
      toast('采集已开始', 'ok');
      await pollStatus();
    } catch (e) {
      flash('captureError', e.message, 'err');
      toast(e.message, 'err', 6000);
    } finally {
      state.pending = false;
      renderStatus();
    }
  }

  async function stopCapture(discard) {
    if (state.editingSession || state.multiMode || state.pending) return;
    if (state.status.state !== 'CAPTURING') return;
    const ok = await confirmDialog(
      discard ? '停止（不保存）' : '保存并停止',
      discard
        ? '停止当前采集，并且不保存本次数据？下次开始后本次数据不可恢复。'
        : '停止当前采集并保存 .sal 文件？保存可能需要数分钟。',
      discard ? '停止不保存' : '保存并停止',
      true
    );
    if (!ok) return;
    state.pending = true;
    renderStatus();
    try {
      const body = discard ? { discard: true } : { force_save: true };
      const st = await api('POST', '/api/v1/capture/stop', body, 180000);
      state.status = st || state.status;
      toast(discard ? '采集已停止，本次数据未保存' : '采集已停止并保存', discard ? 'warn' : 'ok');
      await pollStatus();
    } catch (e) {
      toast(e.message, 'err', 6000);
      flash('captureError', e.message, 'err');
    } finally {
      state.pending = false;
      renderStatus();
    }
  }

  async function navAction() {
    if (state.editingSession) { await exitSessionEdit(); return; }
    if (state.multiMode) showPage('sessions');
  }

  async function refreshDevices() {
    try {
      const data = await api('POST', '/api/v1/devices/refresh', {}, 12000);
      applyDevices(data && data.devices ? data.devices : []);
      toast(`设备：${state.devices.length} 个`, 'ok');
      await pollStatus();
    } catch (e) { toast(e.message, 'err', 5000); }
  }

  async function connectLogic() {
    try {
      const address = $('logicAddress').value.trim();
      const st = await api('POST', '/api/v1/connect', { address }, 20000);
      state.status = st || state.status;
      if (state.cfg) state.cfg.logic2.address = address;
      toast('正在连接 Logic 2…', 'ok');
      await pollStatus();
    } catch (e) {
      flash('captureError', e.message, 'err');
      toast(e.message, 'err', 6000);
    }
  }

  async function refreshAll() {
    await pollStatus();
    try { await loadDevices(); } catch (_) {}
    toast('状态已刷新', 'ok');
  }

  async function deviceChanged() {
    if (!state.cfg) return;
    const d = selectedDevice();
    if (!d) return;
    state.cfg.logic2.device_id = d.id;
    const changed = updateCaps(true);
    if (changed) {
      state.cfg = normalizeConfig(state.cfg);
      fillConfigWidgets();
    }
    let cfg;
    try { cfg = collectConfig(); } catch (e) {
      toast(e.message, 'err', 5000);
      return;
    }
    const seq = ++state.configSeq;
    state.configDirty = true;
    await queueConfigWrite(async () => {
      if (seq !== state.configSeq) return;
      try {
        const applied = await api('PUT', '/api/v1/config', cfg, 12000);
        if (seq !== state.configSeq) return;
        state.cfg = normalizeConfig(applied || cfg);
        fillConfigWidgets();
        persistConfig(state.cfg);
        autoSaveYaml(state.cfg);
        toast('已选择设备 ' + d.id, 'ok');
      } catch (e) {
        if (seq !== state.configSeq) return;
        toast(e.message, 'err', 5000);
      }
    });
  }

  async function loadCalibration() {
    const btn = $('calibBtn');
    btn.disabled = true;
    flash('calibMsg', '正在扫描校准目录…');
    $('calibOut').textContent = '扫描中…';
    try {
      const dir = ($('calibDir') && $('calibDir').value.trim()) || '';
      const path = dir ? '/api/v1/calibration?dir=' + encodeURIComponent(dir) : '/api/v1/calibration';
      const report = await api('GET', path, null, 15000);
      $('calibOut').textContent = JSON.stringify(report, null, 2);
      flash('calibMsg', '校准目录扫描完成。', 'ok');
    } catch (e) {
      $('calibOut').textContent = e.message;
      flash('calibMsg', e.message, 'err');
    } finally {
      btn.disabled = false;
    }
  }

