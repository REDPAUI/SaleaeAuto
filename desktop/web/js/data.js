'use strict';

  /* ---------------- data loading ---------------- */
  async function loadConfig() {
    const seq = state.configSeq;
    const cfg = await api('GET', '/api/v1/config');
    if (state.configDirty || seq !== state.configSeq) return;
    state.cfg = normalizeConfig(cfg);
    if (!state.cfg.logic2.device_id) {
      const d = selectedDevice();
      if (d) state.cfg.logic2.device_id = d.id;
    }
    fillConfigWidgets();
  }

  async function loadDevices() {
    const data = await api('GET', '/api/v1/devices');
    applyDevices(data && data.devices ? data.devices : []);
  }

  async function loadInfo() {
    try {
      const info = await ipcCall('app.info', []);
      if (info && typeof info === 'object') {
        state.info = info;
        $('aboutVersion').textContent = info.version || '—';
        if (info.headless_version && $('aboutHeadlessVersion')) {
          $('aboutHeadlessVersion').textContent = info.headless_version;
        }
        $('aboutPlatform').textContent = `${info.platform || '—'} / ${info.arch || '—'}`;
        $('apiBase').value = info.base_url || serviceBase();
        $('servicePathBox').textContent = info.base_url || serviceBase();
        $('automationBase').textContent = serviceBase() + '/api/v1/';
      }
    } catch (_) { /* browser dev */ }
    if (!state.info) {
      $('aboutVersion').textContent = 'web';
      $('aboutPlatform').textContent = navigator.platform || 'browser';
    }
    renderAutomationHelp();
    applyDisabledState();
  }

  async function loadSessions() {
    if (state.sessionsLoading) return;
    state.sessionsLoading = true;
    try {
      const data = await api('GET', '/api/v1/sessions');
      state.sessions = (data && data.sessions) || [];
      $('sessionMsg').textContent = state.sessions.length ? `已加载 ${state.sessions.length} 个会话。` : '当前服务未启用多会话。';
      $('sessionMsg').className = 'flash';
    } catch (e) {
      state.sessions = [];
      $('sessionMsg').textContent = '当前服务未启用多会话：' + e.message;
      $('sessionMsg').className = 'flash err';
    } finally {
      state.sessionsLoading = false;
      renderSessions();
    }
  }

  async function sessionAction(name, action) {
    try {
      const path = `/api/v1/sessions/${encodeURIComponent(name)}/${action}`;
      await api('POST', path, action === 'stop' ? null : {}, action === 'stop' ? 180000 : 15000);
      toast(`会话 ${name} ${action === 'start' ? '已启动' : '已停止'}`, 'ok');
      await loadSessions();
    } catch (e) {
      toast(e.message, 'err', 5000);
    }
  }

  async function pollStatus() {
    if (state.polling) return;
    state.polling = true;
    try {
      if (!state._pollReqLogged) {
        state._pollReqLogged = true;
        reportUILog('info', 'pollStatus 请求开始');
      }
      const st = await api('GET', '/api/v1/capture/status', null, 4000);
      if (!state._pollRespLogged) {
        state._pollRespLogged = true;
        reportUILog('info', 'pollStatus API 返回');
      }
      state.lastPollError = '';
      const wasOnline = state.online;
      state.online = true;
      if (!wasOnline) reportUILog('info', '界面已连接控制器 ' + serviceBase());
      state.status = st || {};
      if (Array.isArray(state.status.devices) && state.status.devices.length) {
        applyDevices(state.status.devices);
      }
      renderStatus();
      if (!wasOnline) {
        $('serviceBanner').classList.remove('show');
        try {
          if (state.serverMode === 'logic2_server' && state.configSynced && state.cfg) {
            const cfg = currentConfigForService();
            if (cfg) {
              await queueConfigWrite(async () => {
                await api('PUT', '/api/v1/config', cfg, 12000);
              });
            }
            await loadDevices().catch(() => {});
            renderStatus();
          } else if (state.serverMode !== 'logic2_server') {
            await loadDevices().catch(() => {});
            if (state.modeReady) await applyServerMode();
          } else {
            await Promise.all([loadConfig(), loadDevices()]);
            await restoreSavedConfig();
            state.configSynced = true;
            if (state.modeReady) await applyServerMode();
          }
        } catch (e) {
          flash('captureError', e.message, 'err');
        }
        if (state.page === 'sessions') loadSessions();
      } else if (state.modeReady && state.pendingServer && state.cfg && !state.applyingServer) {
        applyServerMode();
      }
      await pollLogs();
      if (state.page === 'sessions' && !state.sessionsLoading) loadSessions();
    } catch (e) {
      const msg = (e && (e.stack || e.message)) || String(e);
      if (state.lastPollError !== msg) {
        state.lastPollError = msg;
        reportUIError('pollStatus 失败: ' + msg);
      }
      markOffline(e);
    } finally {
      state.polling = false;
    }
  }

  async function pollLogs() {
    try {
      const data = await api('GET', `/api/v1/logs?since=${state.lastSeq}`, null, 5000);
      const entries = (data && data.entries) || [];
      if (data && data.last_seq > state.lastSeq) state.lastSeq = data.last_seq;
      if (entries.length) {
        entries.forEach((e) => {
          state.logs.push(e);
          if (String(e.level).toLowerCase() === 'error' && state.page !== 'logs') state.unseenErrors++;
        });
        if (state.logs.length > 1000) state.logs = state.logs.slice(-1000);
        renderLogs();
      }
    } catch (_) { /* logs are best-effort */ }
  }

  function markOffline(err) {
    const was = state.online;
    state.online = false;
    state.status = { state: '' };
    renderStatus();
    $('serviceBannerText').textContent = ' 正在尝试启动本地控制器服务…';
    $('captureError').textContent = err ? err.message : '无法连接控制器服务';
    if (was) toast('控制器服务连接中断', 'err', 4000);
  }

  async function retryService() {
    const btn = $('retryServiceBtn');
    btn.disabled = true;
    $('serviceBannerText').textContent = ' 正在启动控制器服务…';
    try {
      const res = await ipcCall('service.ensure', []);
      if (res && res.ok === false) throw new Error(res.error || '服务启动失败');
      for (let i = 0; i < 6; i++) {
        await pollStatus();
        if (state.online) break;
        await new Promise((resolve) => setTimeout(resolve, 300));
      }
      if (state.online) {
        toast('控制器服务已连接', 'ok');
      } else {
        reportUILog('warn', '服务仍未就绪: ' + serviceBase());
        toast('服务仍未就绪，请查看日志', 'warn', 5000);
      }
    } catch (e) {
      reportUIError('retryService 失败: ' + ((e && (e.stack || e.message)) || e));
      $('serviceBannerText').textContent = ' ' + e.message;
      toast(e.message, 'err', 6000);
    } finally {
      btn.disabled = false;
    }
  }

