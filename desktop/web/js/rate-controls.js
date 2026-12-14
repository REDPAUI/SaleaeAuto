'use strict';

  /* ---------------- config <-> widgets ---------------- */
  function updateCaps(force) {
    const kind = activeKind();
    const cap = capsFor(kind);
    const changed = state.capsKind !== kind || !state.caps;
    if (!force && !changed) return false;
    state.capsKind = kind;
    state.caps = cap;
    $('capsBadge').textContent = `${cap.model} · 数字 ${cap.digital} / 模拟 ${cap.analog}`;
    return changed;
  }

  function refreshModeButtons() {
    const mode = state.cfg.capture.mode || 'manual';
    $$('.mode-option').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.mode === mode);
      btn.disabled = isBusy();
    });
    const hint = $('triggerModeHint');
    if (hint) hint.textContent = '当前：' + modeLabel(mode);
    const active = mode === 'digital_trigger' && !isBusy();
    $('triggerForm').classList.toggle('disabled', !active);
    $('triggerBadge').className = 'badge ' + (mode === 'digital_trigger' ? 'ok' : '');
    $('triggerBadge').textContent = mode === 'digital_trigger' ? '已启用' : '未启用';
    $('triggerNoteText').textContent = mode === 'digital_trigger'
      ? '仅支持已启用的数字通道；联动通道请在配置文件中设置。'
      : '当前不是 Trigger 模式，触发参数不会生效。联动通道请在配置文件中设置。';
  }

  function trimRateNumber(v) {
    return String(Number(Number(v).toFixed(6)));
  }
  function splitRate(rate) {
    const r = num(rate);
    if (r >= 1000000) return [trimRateNumber(r / 1000000), '1000000'];
    if (r >= 1000) return [trimRateNumber(r / 1000), '1000'];
    return [String(r), '1'];
  }
  function setRateInput(prefix, rate) {
    const [v, u] = splitRate(rate);
    $(prefix + 'Rate').value = v;
    const sel = $(prefix + 'RateUnit');
    sel.value = u;
    sel.dataset.prevUnit = u;
  }
  function rateUnitLabel(sel) {
    return sel.options[sel.selectedIndex] ? sel.options[sel.selectedIndex].textContent : 'S/s';
  }
  function updateRateDatalist(prefix, rates) {
    const sel = $(prefix + 'RateUnit');
    const unit = Number(sel.value) || 1;
    const list = $(prefix + 'RateList');
    list.innerHTML = '';
    const seen = new Set();
    rates.forEach((r) => {
      const v = trimRateNumber(r / unit);
      if (seen.has(v)) return;
      seen.add(v);
      const o = document.createElement('option');
      o.value = v;
      list.appendChild(o);
    });
  }
  function updateRateHint(prefix, rates, dCount, aCount, enabled) {
    const hint = $(prefix + 'RateHint');
    if (!hint) return;
    const max = rates[0] || 0;
    if (enabled) {
      hint.textContent = `官方档位上限 ${formatRate(max)}（${dCount} 数字 / ${aCount} 模拟）；输入后需匹配官方档位。`;
    } else {
      hint.textContent = `未启用${prefix === 'digital' ? '数字' : '模拟'}通道；可保持 0。`;
    }
  }
  function refreshRateConstraints() {
    const cap = state.caps;
    if (!cap) return;
    const dCount = enabledDigitalIndexes().length;
    const aCount = enabledAnalogCount();
    const dRates = allowedDigitalRates(cap.kind, dCount, aCount);
    const aRates = allowedAnalogRates(cap.kind, aCount);
    updateRateDatalist('digital', dRates);
    updateRateDatalist('analog', aRates);
    updateRateHint('digital', dRates, dCount, aCount, dCount > 0);
    updateRateHint('analog', aRates, dCount, aCount, aCount > 0);
    const supported = !!(cap.thresholds && cap.thresholds.length);
    const th = $('threshold');
    if (th) th.disabled = isBusy() || !supported;
    const thList = $('thresholdList');
    if (thList) {
      thList.innerHTML = '';
      (cap.thresholds || []).forEach((t) => {
        const o = document.createElement('option');
        o.value = String(t);
        thList.appendChild(o);
      });
    }
    $('thresholdHint').textContent = supported
      ? `单位 V；可选 ${cap.thresholds.map((t) => t.toFixed(1)).join(' / ')} V，0 表示设备默认值。`
      : `${cap.model} 不支持数字阈值设置（仅 Logic Pro 8/16）。`;
  }
  function convertRateUnit(prefix) {
    const input = $(prefix + 'Rate');
    const sel = $(prefix + 'RateUnit');
    const next = Number(sel.value) || 1;
    const prev = Number(sel.dataset.prevUnit) || next;
    const v = Number(input.value);
    if (input.value.trim() !== '' && Number.isFinite(v)) {
      input.value = trimRateNumber(v * prev / next);
    }
    sel.dataset.prevUnit = String(next);
    refreshRateConstraints();
  }
  function readRate(prefix, label, allowed, enabled) {
    const input = $(prefix + 'Rate');
    const sel = $(prefix + 'RateUnit');
    const raw = input.value.trim();
    const unit = Number(sel.value) || 1;
    const v = Number(raw);
    if (!enabled) {
      if (raw === '') return 0;
      if (!Number.isFinite(v) || v < 0) {
        throw new Error(`${label}必须是数字（当前“${raw}”）`);
      }
      return Math.round(v * unit);
    }
    if (raw === '' || !Number.isFinite(v) || v < 0) {
      throw new Error(`${label}必须是数字（当前“${raw}”）`);
    }
    const rate = Math.round(v * unit);
    if (rate <= 0) {
      throw new Error(`${label}必须大于 0（当前 ${raw} ${rateUnitLabel(sel)}）`);
    }
    if (!allowed.includes(rate)) {
      throw new Error(`${label} ${formatRate(rate)} 不是当前设备/通道组合的官方档位。可用：${allowed.map(formatRate).join('、')}`);
    }
    return rate;
  }
  function refreshTriggerChannels() {
    const sel = $('triggerChan');
    const enabled = enabledDigitalIndexes();
    sel.innerHTML = '';
    if (!enabled.length) {
      const o = document.createElement('option');
      o.value = '0'; o.textContent = '无已启用数字通道';
      sel.appendChild(o);
      return;
    }
    enabled.forEach((i) => {
      const o = document.createElement('option');
      o.value = String(i); o.textContent = 'D' + i;
      sel.appendChild(o);
    });
    const want = String(num(state.cfg.capture.trigger.channel_index));
    sel.value = enabled.map(String).includes(want) ? want : String(enabled[0]);
    state.cfg.capture.trigger.channel_index = num(sel.value);
  }

