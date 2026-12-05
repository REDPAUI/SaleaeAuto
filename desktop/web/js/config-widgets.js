'use strict';

  function fillConfigWidgets() {
    const cfg = state.cfg;
    updateCaps();
    cfg.capture.digital.channels = ensureChannels(cfg.capture.digital.channels, state.caps.digital, 'D');
    cfg.capture.analog.channels = ensureChannels(cfg.capture.analog.channels, state.caps.analog, 'A');
    $('logicAddress').value = cfg.logic2.address || '';
    $('apiBase').value = serviceBase();
    $('servicePathBox').textContent = serviceBase();
    $('automationBase').textContent = serviceBase() + '/api/v1/';
    $('duration').value = cfg.capture.duration_seconds;
    $('buffer').value = cfg.capture.buffer_size_mb;
    $('trim').value = cfg.capture.trim_data_seconds;
    const thSupported = !!(state.caps.thresholds && state.caps.thresholds.length);
    $('threshold').value = thSupported ? cfg.capture.digital.threshold_volts : 0;
    setRateInput('digital', cfg.capture.digital.sample_rate);
    setRateInput('analog', cfg.capture.analog.sample_rate);
    $('outputDir').value = cfg.output.directory || '';
    $('outputFile').value = cfg.output.filename || '';
    $('outputDirAuto').value = cfg.output.directory || '';
    $('outputFileAuto').value = cfg.output.filename || '';
    $('autoSave').checked = cfg.output.auto_save !== false;
    $('triggerType').value = cfg.capture.trigger.type || 'rising';
    $('afterTrigger').value = cfg.capture.trigger.after_trigger_seconds;
    $('minPulse').value = cfg.capture.trigger.min_pulse_width_seconds;
    $('maxPulse').value = cfg.capture.trigger.max_pulse_width_seconds;
    refreshRateConstraints();
    renderChannelTables();
    refreshTriggerChannels();
    refreshModeButtons();
    applyDisabledState();
  }

  function collectConfig() {
    const cfg = clone(state.cfg);
    const cap = state.caps;
    const dev = selectedDevice();
    if (dev) cfg.logic2.device_id = dev.id;
    cfg.logic2.address = $('logicAddress').value.trim() || cfg.logic2.address;
    cfg.capture.duration_seconds = readNumber('duration', '采集时长', 0);
    cfg.capture.buffer_size_mb = readInteger('buffer', '缓冲大小', 1);
    cfg.capture.trim_data_seconds = readNumber('trim', '裁剪时长', 0);
    cfg.capture.digital.channels = ensureChannels(cfg.capture.digital.channels, cap.digital, 'D');
    cfg.capture.analog.channels = ensureChannels(cfg.capture.analog.channels, cap.analog, 'A');
    $$('#digitalRows input[type="checkbox"]:not([data-glitch-toggle])').forEach((cb) => {
      const i = num(cb.dataset.index);
      if (cfg.capture.digital.channels[i]) cfg.capture.digital.channels[i].enabled = cb.checked;
    });
    $$('#analogRows input[type="checkbox"]').forEach((cb) => {
      const i = num(cb.dataset.index);
      if (cfg.capture.analog.channels[i]) cfg.capture.analog.channels[i].enabled = cb.checked;
    });
    $$('#digitalRows input[type="text"], #analogRows input[type="text"]').forEach((inp) => {
      const group = inp.dataset.group;
      const i = num(inp.dataset.index);
      if (cfg.capture[group] && cfg.capture[group].channels[i]) cfg.capture[group].channels[i].name = inp.value.trim();
    });
    const dCount = cfg.capture.digital.channels.filter((ch) => ch.enabled).length;
    const aCount = cfg.capture.analog.channels.filter((ch) => ch.enabled).length;
    const dRates = allowedDigitalRates(cap.kind, dCount, aCount);
    const aRates = allowedAnalogRates(cap.kind, aCount);
    cfg.capture.digital.glitch_filter_seconds = 0;
    $$('#digitalRows tr').forEach((tr) => {
      const idx = num(tr.dataset.index);
      const ch = cfg.capture.digital.channels[idx];
      if (!ch) return;
      const cb = tr.querySelector('[data-glitch-toggle]');
      const inp = tr.querySelector('[data-glitch-value]');
      let width = 0;
      if (cb && cb.checked) {
        width = Number(inp.value);
        if (!Number.isFinite(width) || width <= 0) {
          throw new Error(`D${idx} 已启用毛刺滤波，最小脉宽必须大于 0`);
        }
      }
      ch.glitch_filter_seconds = width;
    });
    cfg.capture.digital.sample_rate = readRate('digital', '数字采样率', dRates, dCount > 0);
    cfg.capture.analog.sample_rate = readRate('analog', '模拟采样率', aRates, aCount > 0);
    if (cap.thresholds && cap.thresholds.length) {
      const th = readNumber('threshold', '数字阈值', 0);
      if (th !== 0 && !cap.thresholds.some((t) => Math.abs(t - th) < 1e-9)) {
        throw new Error(`数字阈值 ${th} V 不受支持；可选 ${cap.thresholds.map((t) => t.toFixed(1)).join(' / ')} V，或 0 使用默认值`);
      }
      cfg.capture.digital.threshold_volts = th;
    } else {
      cfg.capture.digital.threshold_volts = 0;
    }
    cfg.capture.trigger.type = $('triggerType').value || 'rising';
    cfg.capture.trigger.channel_index = num($('triggerChan').value);
    cfg.capture.trigger.after_trigger_seconds = readNumber('afterTrigger', '触发后采集', 0);
    cfg.capture.trigger.min_pulse_width_seconds = readNumber('minPulse', '最小脉宽', 0);
    cfg.capture.trigger.max_pulse_width_seconds = readNumber('maxPulse', '最大脉宽', 0);
    cfg.output.directory = $('outputDir').value.trim();
    cfg.output.filename = $('outputFile').value.trim();
    if (!cfg.output.directory) throw new Error('输出目录不能为空');
    if (!cfg.output.filename) throw new Error('文件名不能为空');
    cfg.output.auto_save = true;
    if (!MODES.includes(cfg.capture.mode)) cfg.capture.mode = 'manual';
    return cfg;
  }

  function readNumber(id, label, min) {
    const raw = $(id).value.trim();
    const v = Number(raw);
    if (raw === '' || !Number.isFinite(v)) throw new Error(`${label}必须是数字（当前为“${raw}”）`);
    if (v < min) throw new Error(`${label}不能小于 ${min}（当前为 ${v}）`);
    return v;
  }
  function readInteger(id, label, min) {
    const raw = $(id).value.trim();
    const v = Number(raw);
    if (!Number.isInteger(v)) throw new Error(`${label}必须是整数（当前为“${raw}”）`);
    if (v < min) throw new Error(`${label}不能小于 ${min}（当前为 ${v}）`);
    return v;
  }

