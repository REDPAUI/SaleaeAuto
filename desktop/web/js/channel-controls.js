'use strict';

  function renderChannelTables() {
    renderChannelTable('digitalRows', state.cfg.capture.digital.channels, 'digital');
    renderChannelTable('analogRows', state.cfg.capture.analog.channels, 'analog');
    const dOn = enabledDigitalIndexes().length;
    const aOn = enabledAnalogCount();
    $('dCount').textContent = `${dOn} / ${state.caps.digital} 已启用`;
    $('aCount').textContent = `${aOn} / ${state.caps.analog} 已启用`;
  }

  function formatSeconds(v) {
    return Number(v).toFixed(9).replace(/0+$/, '').replace(/\.$/, '');
  }
  function refreshGlitchControls() {
    if (!state.cfg) return;
    $$('#digitalRows tr').forEach((tr) => {
      const idx = num(tr.dataset.index);
      const ch = state.cfg.capture.digital.channels[idx];
      const cb = tr.querySelector('[data-glitch-toggle]');
      const inp = tr.querySelector('[data-glitch-value]');
      if (!ch || !cb || !inp) return;
      cb.disabled = isBusy() || !ch.enabled;
      inp.disabled = isBusy() || !ch.enabled || !cb.checked;
    });
  }
  function onGlitchToggle(e) {
    const tr = e.target.closest('tr');
    const idx = num(tr.dataset.index);
    const ch = state.cfg.capture.digital.channels[idx];
    const inp = tr.querySelector('[data-glitch-value]');
    if (!ch || !inp) return;
    if (!e.target.checked) {
      ch.glitch_filter_seconds = 0;
      inp.value = '';
      inp.disabled = true;
    } else {
      const v = ch.glitch_filter_seconds > 0 ? ch.glitch_filter_seconds : 0.000001;
      ch.glitch_filter_seconds = v;
      inp.value = formatSeconds(v);
      inp.disabled = false;
    }
    setConfigFeedback('毛刺滤波已修改，应用配置后生效。');
  }
  function onGlitchValue(e) {
    const tr = e.target.closest('tr');
    const idx = num(tr.dataset.index);
    const ch = state.cfg.capture.digital.channels[idx];
    if (!ch) return;
    const v = Number(e.target.value);
    ch.glitch_filter_seconds = Number.isFinite(v) && v > 0 ? v : 0;
    const cb = tr.querySelector('[data-glitch-toggle]');
    if (cb) cb.checked = ch.glitch_filter_seconds > 0;
  }
  function renderChannelTable(tbodyId, channels, group) {
    const tbody = $(tbodyId);
    tbody.innerHTML = '';
    const count = group === 'digital' ? state.caps.digital : state.caps.analog;
    for (let i = 0; i < count; i++) {
      const ch = channels[i] || { index: i, enabled: false, name: (group === 'digital' ? 'D' : 'A') + i };
      const tr = document.createElement('tr');
      tr.dataset.index = String(i);
      tr.className = ch.enabled ? 'row-enabled' : 'row-disabled';

      const tdEn = document.createElement('td');
      tdEn.className = 'en';
      const label = document.createElement('label');
      label.className = 'check';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.checked = !!ch.enabled;
      cb.dataset.group = group;
      cb.dataset.index = String(i);
      cb.addEventListener('change', onChannelToggle);
      label.appendChild(cb);
      tdEn.appendChild(label);

      const tdIdx = document.createElement('td');
      tdIdx.className = 'idx';
      tdIdx.innerHTML = `<span class="ch-dot"></span>${group === 'digital' ? 'D' : 'A'}${i}`;

      const tdName = document.createElement('td');
      const input = document.createElement('input');
      input.type = 'text';
      input.value = ch.name || '';
      input.dataset.group = group;
      input.dataset.index = String(i);
      input.addEventListener('input', onChannelRename);
      tdName.appendChild(input);

      const tdSt = document.createElement('td');
      tdSt.className = 'st';
      const badge = document.createElement('span');
      badge.className = 'badge ' + (ch.enabled ? 'ok' : '');
      badge.textContent = ch.enabled ? '启用' : '关闭';
      tdSt.appendChild(badge);

      if (group === 'digital') {
        const tdGl = document.createElement('td');
        tdGl.className = 'gl';
        const wrap = document.createElement('div');
        wrap.className = 'glitch-cell';
        const label = document.createElement('label');
        label.className = 'check';
        const cb = document.createElement('input');
        cb.type = 'checkbox';
        cb.dataset.glitchToggle = '1';
        cb.checked = num(ch.glitch_filter_seconds) > 0;
        cb.addEventListener('change', onGlitchToggle);
        label.appendChild(cb);
        const gi = document.createElement('input');
        gi.type = 'number';
        gi.min = '0';
        gi.step = 'any';
        gi.placeholder = 's';
        gi.dataset.glitchValue = '1';
        gi.value = num(ch.glitch_filter_seconds) > 0 ? formatSeconds(ch.glitch_filter_seconds) : '';
        gi.disabled = !ch.enabled || !cb.checked;
        gi.addEventListener('input', onGlitchValue);
        wrap.append(label, gi);
        tdGl.appendChild(wrap);
        tr.append(tdEn, tdIdx, tdName, tdGl, tdSt);
      } else {
        tr.append(tdEn, tdIdx, tdName, tdSt);
      }
      tbody.appendChild(tr);
    }
    applyDisabledState();
  }

  function onChannelToggle(e) {
    const group = e.target.dataset.group;
    const idx = num(e.target.dataset.index);
    if (!state.cfg || !state.cfg.capture[group]) return;
    const ch = state.cfg.capture[group].channels[idx];
    if (!ch) return;
    ch.enabled = e.target.checked;
    const tr = e.target.closest('tr');
    if (tr) {
      tr.classList.toggle('row-enabled', ch.enabled);
      tr.classList.toggle('row-disabled', !ch.enabled);
      const badge = tr.querySelector('.badge');
      if (badge) {
        badge.className = 'badge ' + (ch.enabled ? 'ok' : '');
        badge.textContent = ch.enabled ? '启用' : '关闭';
      }
    }
    const glCb = tr ? tr.querySelector('[data-glitch-toggle]') : null;
    const glInput = tr ? tr.querySelector('[data-glitch-value]') : null;
    if (glCb && glInput) {
      glCb.disabled = isBusy() || !ch.enabled;
      glInput.disabled = isBusy() || !ch.enabled || !glCb.checked;
    }
    refreshRateConstraints();
    refreshTriggerChannels();
    $('dCount').textContent = `${enabledDigitalIndexes().length} / ${state.caps.digital} 已启用`;
    $('aCount').textContent = `${enabledAnalogCount()} / ${state.caps.analog} 已启用`;
    setConfigFeedback('通道已修改，应用配置后生效。');
  }

  function onChannelRename(e) {
    const group = e.target.dataset.group;
    const idx = num(e.target.dataset.index);
    const ch = state.cfg.capture[group].channels[idx];
    if (ch) ch.name = e.target.value;
  }

