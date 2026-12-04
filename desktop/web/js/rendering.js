'use strict';

  /* ---------------- rendering ---------------- */
  function renderDevices() {
    const sel = $('deviceSelect');
    const prev = sel.value;
    sel.innerHTML = '';
    if (!state.devices.length) {
      const o = document.createElement('option');
      o.value = ''; o.textContent = state.online ? '未发现设备' : '服务未连接';
      sel.appendChild(o);
    } else {
      state.devices.forEach((d) => {
        const o = document.createElement('option');
        o.value = d.id;
        o.textContent = `${d.model || d.kind || '设备'} · ${d.id}`;
        sel.appendChild(o);
      });
      const want = state.cfg && state.cfg.logic2.device_id;
      if (want && state.devices.some((d) => d.id === want)) sel.value = want;
      else if (prev && state.devices.some((d) => d.id === prev)) sel.value = prev;
      else sel.value = state.devices[0].id;
    }
    sel.disabled = isBusy() || state.multiMode;
  }

  function applyDevices(devices) {
    const list = Array.isArray(devices) ? devices.map((d) => ({
      id: d.id, kind: d.kind || 'logic8', model: d.model || '', type: d.type || '', simulation: !!d.is_simulation,
    })) : [];
    const sig = list.map((d) => d.id + ':' + d.kind).join('|');
    const old = state.devices.map((d) => d.id + ':' + d.kind).join('|');
    state.devices = list;
    if (sig !== old) renderDevices();
    const changed = updateCaps(true);
    if (changed && state.cfg) {
      state.cfg = normalizeConfig(state.cfg);
      fillConfigWidgets();
    }
  }

  function renderStatus() {
    const st = state.status || {};
    const online = state.online;
    const stateName = st.state || (online ? 'READY' : '');
    const pill = $('topStatus');
    let cls = 'status-pill';
    if (!online) cls += ' state-offline';
    else if (stateName === 'CAPTURING') cls += ' state-capturing';
    else if (stateName === 'ERROR') cls += ' state-error';
    else if (stateName === 'STOPPING' || stateName === 'SAVING') cls += ' state-saving';
    else if (stateName === 'READY' || stateName === 'COMPLETED') cls += ' state-ready';
    pill.className = cls;
    $('topStatusText').textContent = online ? statusText(stateName) : '服务未连接';
    $('timerLabel').textContent = formatElapsed(st.elapsed_seconds);
    $('stateText').textContent = online ? statusText(stateName) : '服务未连接';
    $('metricMode').textContent = modeLabel(st.mode || (state.cfg && state.cfg.capture.mode));
    $('metricTime').textContent = formatElapsed(st.elapsed_seconds);
    const stageText = ({ saved: '已保存', saving: '正在写入', stopping: '正在停止' })[st.save_stage] || st.save_stage || (stateName === 'SAVING' ? '正在写入' : '—');
    $('metricStage').textContent = stageText;

    let dev = '未选择设备';
    if (st.device_model) dev = `${st.device_model}${st.device_id ? ' · ' + st.device_id : ''}`;
    else if (st.devices && st.devices.length) dev = `${st.devices[0].model} · ${st.devices[0].id}`;
    $('deviceInfo').textContent = dev;

    const ring = $('statusRing');
    let ringCls = 'status-ring';
    if (!online) ringCls += '';
    else if (stateName === 'CAPTURING') ringCls += ' capturing';
    else if (stateName === 'ERROR') ringCls += ' error';
    else if (stateName === 'STOPPING' || stateName === 'SAVING') ringCls += ' saving';
    else if (stateName === 'READY' || stateName === 'COMPLETED') ringCls += ' ready';
    ring.className = ringCls;

    const out = st.save_path || st.output_preview || '';
    $('outputPath').textContent = out ? compactPath(out, 120) : '尚未生成输出文件';
    $('outputPath').title = out || '';
    $('mockBadge').style.display = st.mock ? '' : 'none';
    $('captureError').textContent = st.last_error || '';
    if (!st.last_error && stateName === 'COMPLETED' && out) {
      flash('captureMsg', '采集已完成并保存。', 'ok');
    }
    $('captureProgress').classList.toggle('show', online && (stateName === 'CAPTURING' || stateName === 'SAVING'));
    $('apiBadge').className = 'badge ' + (online ? 'ok' : 'err');
    $('apiBadge').textContent = online ? '已连接' : '未连接';

    const svcFoot = $('sidebarFoot');
    svcFoot.className = 'sidebar-foot ' + (online ? 'online' : 'offline');
    $('sidebarServiceText').textContent = online ? '服务已连接' : '服务未连接';
    $('sidebarAddr').textContent = serviceBase().replace(/^https?:\/\//, '');
    $('serviceBanner').classList.toggle('show', !online);
    if (online) $('serviceBannerText').textContent = '';
    $('aboutAppVersion').textContent = st.app_version || '—';
    $('aboutAPIVersion').textContent = st.api_version || '—';
    $('aboutLogic').textContent = (state.cfg && state.cfg.logic2.address) || st.address || '—';
    $('aboutService').textContent = serviceBase();

    renderServerMode();
    const multi = !!state.multiMode;
    const editing = !!state.editingSession;
    $('multiBanner').classList.toggle('show', multi && !editing);
    $('editSessionBanner').classList.toggle('show', editing);
    if (editing && $('editSessionName')) $('editSessionName').textContent = state.editingSession;
    $('configFileCard').style.display = multi ? 'none' : '';
    renderPrimaryButton();
    applyDisabledState();
  }

  function renderPrimaryButton() {
    const btn = $('primaryBtn');
    if (state.editingSession) {
      btn.className = 'btn primary primary-action';
      btn.textContent = '返回多设备';
      btn.disabled = false;
      return;
    }
    if (state.multiMode) {
      btn.className = 'btn primary primary-action';
      btn.textContent = '多设备 · 查看会话';
      btn.disabled = false;
      return;
    }
    const st = state.status.state;
    let text = '开始采集', cls = 'btn primary primary-action', disabled = false;
    if (state.pending) {
      text = '处理中…'; cls = 'btn primary primary-action'; disabled = true;
    } else if (st === 'CAPTURING') {
      text = '停止并保存'; cls = 'btn danger primary-action';
    } else if (st === 'STOPPING' || st === 'SAVING') {
      text = '正在保存…'; cls = 'btn primary primary-action'; disabled = true;
    } else if (st === 'CONNECTING') {
      text = '连接中…'; cls = 'btn primary primary-action'; disabled = true;
    }
    if (!state.online && !state.pending && st !== 'CAPTURING') disabled = true;
    btn.className = cls;
    btn.textContent = text;
    btn.disabled = disabled;
  }

  function applyDisabledState() {
    const locked = isBusy();
    const offline = !state.online;
    $$('#page-capture input, #page-capture select, #page-channels input, #page-channels select, #page-trigger input, #page-trigger select, #page-automation input').forEach((el) => {
      if (el.id === 'apiBase' || el.id === 'autoSave' || el.id === 'cliPath') return;
      el.disabled = locked;
    });
    $$('.js-apply-config, .mode-option').forEach((b) => { b.disabled = locked || offline; });
    const thresholdSupported = !!(state.caps && state.caps.thresholds && state.caps.thresholds.length);
    if ($('threshold')) $('threshold').disabled = locked || !thresholdSupported;
    $('deviceSelect').disabled = locked || state.multiMode;
    $('refreshDevicesBtn').disabled = locked;
    $('switchServerBtn').disabled = locked;
    $('connectBtn').disabled = locked || offline;
    $('refreshAllBtn').disabled = locked;
    $('sessionStartAll').disabled = state.pending || offline;
    $('sessionStopAll').disabled = state.pending || offline;
    $('calibBtn').disabled = locked || offline;
    const restartLocked = locked || !state.modeReady;
    if ($('restartServiceBtn')) $('restartServiceBtn').disabled = restartLocked;
    if ($('restartHeadlessBtn')) $('restartHeadlessBtn').disabled = restartLocked || !state.headlessPath;
    if ($('cliCopyBtn')) $('cliCopyBtn').disabled = !cliPathValue();
    if ($('cliCommandsCopyBtn')) $('cliCommandsCopyBtn').disabled = !($('cliCommands') && $('cliCommands').textContent.trim());
    if ($('multiCliCopyBtn')) $('multiCliCopyBtn').disabled = !($('multiCliCommands') && $('multiCliCommands').textContent.trim());
    const triggerActive = state.cfg && state.cfg.capture.mode === 'digital_trigger' && !locked;
    ['triggerType', 'triggerChan', 'afterTrigger', 'minPulse', 'maxPulse'].forEach((id) => {
      $(id).disabled = !triggerActive || !state.online;
    });
    refreshGlitchControls();
    updateConfigFileButtons();
  }

  function renderLogs() {
    const view = $('logView');
    const level = $('logLevel').value;
    const rows = state.logs.filter((e) => level === 'all' || String(e.level).toLowerCase() === level);
    view.innerHTML = '';
    if (!rows.length) {
      const empty = document.createElement('div');
      empty.className = 'log-empty';
      empty.textContent = state.online ? '暂时没有日志。' : '服务未连接，等待日志…';
      view.appendChild(empty);
    } else {
      rows.forEach((e) => {
        const line = document.createElement('div');
        line.className = 'log-line';
        const ts = document.createElement('span');
        ts.className = 'ts';
        ts.textContent = e.time || '';
        const lv = document.createElement('span');
        const l = String(e.level || 'info').toLowerCase();
        lv.className = 'lv ' + (['info', 'warn', 'error', 'debug'].includes(l) ? l : 'info');
        lv.textContent = String(e.level || 'INFO').toUpperCase();
        const msg = document.createElement('span');
        msg.className = 'msg';
        msg.textContent = e.message || '';
        line.append(ts, lv, msg);
        view.appendChild(line);
      });
    }
    $('logCount').textContent = String(rows.length);
    const badge = $('logBadge');
    badge.textContent = String(state.unseenErrors);
    $('navLogs').classList.toggle('has-badge', state.unseenErrors > 0);
    if ($('logAuto').checked) view.scrollTop = view.scrollHeight;
  }

  function renderSessions() {
    const body = $('sessionBody');
    body.innerHTML = '';
    $('sessionCount').textContent = `${state.sessions.length} 个会话`;
    if (!state.sessions.length) {
      const tr = document.createElement('tr');
      const td = document.createElement('td');
      td.colSpan = 6;
      td.innerHTML = `<div class="empty-state"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg><b>没有多会话</b>单设备服务下此页为空，使用 --multi 启动多会话服务。</div>`;
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    state.sessions.forEach((s) => {
      const st = s.status || {};
      const tr = document.createElement('tr');
      const name = document.createElement('td'); name.className = 'name'; name.textContent = s.name || '—';
      const status = document.createElement('td');
      const b = document.createElement('span');
      const sc = st.state === 'CAPTURING' ? 'run' : st.state === 'ERROR' ? 'err' : 'info';
      b.className = 'badge ' + sc;
      b.textContent = statusText(st.state);
      status.appendChild(b);
      const dev = document.createElement('td');
      dev.textContent = st.device_model || st.device_id || '—';
      const addr = document.createElement('td');
      addr.textContent = st.address || '—';
      const err = document.createElement('td');
      err.textContent = st.last_error || '—';
      err.title = st.last_error || '';
      const actions = document.createElement('td');
      actions.style.textAlign = 'right';
      const config = document.createElement('button');
      config.className = 'btn sm';
      config.textContent = '配置';
      config.disabled = !state.online || state.pending;
      config.addEventListener('click', () => editSessionConfig(s.name));
      const start = document.createElement('button');
      start.className = 'btn sm'; start.textContent = '启动'; start.style.marginLeft = '6px';
      start.disabled = !state.online || state.pending;
      start.addEventListener('click', () => sessionAction(s.name, 'start'));
      const stop = document.createElement('button');
      stop.className = 'btn sm plain-danger'; stop.textContent = '停止';
      stop.style.marginLeft = '6px';
      stop.disabled = !state.online || state.pending;
      stop.addEventListener('click', () => sessionAction(s.name, 'stop'));
      actions.append(config, start, stop);
      tr.append(name, status, dev, addr, err, actions);
      body.appendChild(tr);
    });
  }

