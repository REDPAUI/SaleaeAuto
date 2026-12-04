'use strict';

  /* ---------------- device capabilities ---------------- */
  const PRO_DIGITAL = [500000000, 100000000, 50000000, 25000000, 12500000, 10000000, 6250000, 5000000, 4000000, 2500000, 2000000, 1000000, 500000, 250000, 200000, 100000, 50000, 20000, 10000, 5000, 2000, 1000];
  const LOGIC8_DIGITAL = [100000000, 50000000, 40000000, 25000000, 20000000, 12500000, 10000000, 5000000, 2500000, 2000000, 1000000, 500000, 250000, 200000, 100000, 50000, 20000, 10000, 5000, 2000, 1000];
  const PRO_ANALOG = [50000000, 25000000, 12500000, 6250000, 3125000, 1562500, 781250, 125000, 5000, 1000, 100, 10];
  const LOGIC8_ANALOG = [10000000, 5000000, 2500000, 1250000, 625000, 125000, 5000, 1000, 100, 10];

  function capsFor(kind) {
    if (kind === 'pro16') return { kind, model: 'Logic Pro 16', digital: 16, analog: 16, thresholds: [1.2, 1.8, 3.3] };
    if (kind === 'pro8') return { kind, model: 'Logic Pro 8', digital: 8, analog: 8, thresholds: [1.2, 1.8, 3.3] };
    return { kind: 'logic8', model: 'Logic 8', digital: 8, analog: 8, thresholds: [] };
  }

  function selectedDevice() {
    const id = $('deviceSelect').value;
    return state.devices.find((d) => d.id === id) || null;
  }

  function activeKind() {
    if (state.editingSession) return state.editingDeviceKind || state.capsKind || 'logic8';
    const d = selectedDevice();
    if (d && d.kind) return d.kind;
    if (state.status.device_kind) return state.status.device_kind;
    if (state.cfg && state.cfg.logic2 && state.cfg.logic2.device_id) {
      const found = state.devices.find((x) => x.id === state.cfg.logic2.device_id);
      if (found && found.kind) return found.kind;
    }
    return state.capsKind || 'logic8';
  }

  function digitalRateMax(kind, digitalCount, analogCount) {
    if (kind === 'pro8' || kind === 'pro16') return digitalCount <= 4 && analogCount === 0 ? 500000000 : 100000000;
    if (kind === 'logic8') {
      if (digitalCount <= 3) return 100000000;
      if (digitalCount <= 6) return 50000000;
      if (digitalCount === 7) return 40000000;
      return 25000000;
    }
    return 0;
  }
  function analogRateMax(kind, analogCount) {
    if (kind === 'pro16') return analogCount <= 3 ? 50000000 : analogCount <= 13 ? 12500000 : 6250000;
    if (kind === 'pro8') return analogCount <= 3 ? 50000000 : 12500000;
    if (kind === 'logic8') return analogCount <= 3 ? 10000000 : 5000000;
    return 0;
  }
  function allowedDigitalRates(kind, dCount, aCount) {
    const base = (kind === 'pro8' || kind === 'pro16') ? PRO_DIGITAL : kind === 'logic8' ? LOGIC8_DIGITAL : [];
    const max = digitalRateMax(kind, dCount, aCount);
    return base.filter((r) => !max || r <= max);
  }
  function allowedAnalogRates(kind, aCount) {
    const base = (kind === 'pro8' || kind === 'pro16') ? PRO_ANALOG : kind === 'logic8' ? LOGIC8_ANALOG : [];
    const max = analogRateMax(kind, aCount);
    return base.filter((r) => !max || r <= max);
  }
  function coerceRate(current, allowed) {
    if (!allowed.length || !current) return current;
    if (allowed.includes(current)) return current;
    const lower = allowed.find((r) => r < current);
    return lower || allowed[allowed.length - 1];
  }
  function formatRate(v) {
    if (!v) return '0';
    if (v >= 1e6 && v % 1e6 === 0) return `${v / 1e6} MS/s`;
    if (v >= 1e6) return `${Number((v / 1e6).toPrecision(4))} MS/s`;
    if (v >= 1e3 && v % 1e3 === 0) return `${v / 1e3} kS/s`;
    if (v >= 1e3) return `${Number((v / 1e3).toPrecision(4))} kS/s`;
    return `${v} S/s`;
  }
  function enabledDigitalIndexes() {
    return (state.cfg.capture.digital.channels || []).filter((c) => c.enabled).map((c) => c.index).sort((a, b) => a - b);
  }
  function enabledAnalogCount() {
    return (state.cfg.capture.analog.channels || []).filter((c) => c.enabled).length;
  }

  /* ---------------- config model ---------------- */
  function makeChannels(count, prefix, enableFirst) {
    return Array.from({ length: count }, (_, i) => ({ index: i, enabled: !!enableFirst && i < enableFirst, name: prefix + i, glitch_filter_seconds: 0 }));
  }
  function defaultConfig() {
    return {
      version: 1,
      logic2: { address: '127.0.0.1:10430', device_id: '' },
      capture: {
        mode: 'manual', duration_seconds: 300, buffer_size_mb: 4096, trim_data_seconds: 0,
        digital: { sample_rate: 10000000, threshold_volts: 3.3, glitch_filter_seconds: 0, channels: makeChannels(8, 'D', 4) },
        analog: { sample_rate: 0, channels: makeChannels(8, 'A', 0) },
        trigger: { type: 'rising', channel_index: 0, after_trigger_seconds: 0, min_pulse_width_seconds: 0, max_pulse_width_seconds: 0, linked_channels: [] },
      },
      output: { directory: './captures', filename: 'capture_{timestamp}.sal', auto_save: true, overwrite: false },
      api: { address: '127.0.0.1:8765' },
      logging: { level: 'info', directory: './logs' },
    };
  }
  function ensureChannels(list, count, prefix) {
    const by = new Map((list || []).map((ch) => [Number(ch.index), ch]));
    return Array.from({ length: count }, (_, i) => {
      const ch = by.get(i) || { index: i, enabled: false, name: prefix + i };
      const out = { ...ch, index: i, enabled: !!ch.enabled, name: ch.name || (prefix + i) };
      if (prefix === 'D') out.glitch_filter_seconds = num(ch.glitch_filter_seconds);
      else delete out.glitch_filter_seconds;
      return out;
    });
  }
  function normalizeConfig(input) {
    const cfg = Object.assign(defaultConfig(), input || {});
    cfg.logic2 = Object.assign({}, defaultConfig().logic2, cfg.logic2 || {});
    cfg.output = Object.assign({}, defaultConfig().output, cfg.output || {});
    cfg.api = Object.assign({}, defaultConfig().api, cfg.api || {});
    cfg.logging = Object.assign({}, defaultConfig().logging, cfg.logging || {});
    const cap = capsFor(activeKind());
    cfg.capture = Object.assign({}, defaultConfig().capture, cfg.capture || {});
    cfg.capture.digital = Object.assign({}, defaultConfig().capture.digital, cfg.capture.digital || {});
    cfg.capture.analog = Object.assign({}, defaultConfig().capture.analog, cfg.capture.analog || {});
    cfg.capture.trigger = Object.assign({}, defaultConfig().capture.trigger, cfg.capture.trigger || {});
    cfg.capture.digital.channels = ensureChannels(cfg.capture.digital.channels, cap.digital, 'D');
    cfg.capture.analog.channels = ensureChannels(cfg.capture.analog.channels, cap.analog, 'A');
    const legacyGlitch = num(cfg.capture.digital.glitch_filter_seconds);
    if (legacyGlitch > 0 && !cfg.capture.digital.channels.some((ch) => num(ch.glitch_filter_seconds) > 0)) {
      cfg.capture.digital.channels.forEach((ch) => { if (ch.enabled) ch.glitch_filter_seconds = legacyGlitch; });
    }
    cfg.capture.digital.glitch_filter_seconds = 0;
    if (!cfg.capture.mode) cfg.capture.mode = 'manual';
    return cfg;
  }

