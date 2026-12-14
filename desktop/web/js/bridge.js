'use strict';

  /* ---------------- IPC / HTTP bridge ---------------- */
  function ipcCall(name, args) {
    if (window.ipc && typeof window.ipc.emit === 'function') {
      return new Promise((resolve, reject) => {
        try {
          window.ipc.emit(name, args || [], (result) => {
            try {
              if (typeof result === 'string') {
                const t = result.trim();
                if (t.indexOf('__json_b64:') === 0) {
                  const bin = atob(t.slice('__json_b64:'.length));
                  let text = bin;
                  try {
                    if (typeof TextDecoder !== 'undefined') {
                      const bytes = new Uint8Array(bin.length);
                      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
                      text = new TextDecoder('utf-8').decode(bytes);
                    } else {
                      text = decodeURIComponent(escape(bin));
                    }
                  } catch (_) {}
                  result = JSON.parse(text);
                } else if (t.startsWith('{') || t.startsWith('[')) {
                  try { result = JSON.parse(t); } catch (_) { /* keep string */ }
                }
              }
              resolve(result);
            } catch (err) {
              if (window.__reportClientError) window.__reportClientError('IPC 回调(' + name + '): ' + (err && (err.stack || err.message) || err));
              reject(err);
            }
          });
        } catch (e) {
          if (window.__reportClientError) window.__reportClientError('IPC 调用(' + name + '): ' + (e && (e.stack || e.message) || e));
          reject(e);
        }
      });
    }
    return Promise.reject(new Error('IPC 不可用'));
  }

  async function api(method, path, body, timeout = 15000) {
    if (window.ipc) {
      const reply = await ipcCall('api', [{ method, path, body: body == null ? null : body, timeout_ms: timeout }]);
      if (!reply || typeof reply !== 'object') throw new Error('IPC 返回为空');
      if (!reply.ok) throw new Error(reply.error || `请求失败（HTTP ${reply.status || 0}）`);
      return reply.data;
    }
    let timer = null;
    const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
    if (controller) timer = setTimeout(() => controller.abort(), timeout);
    let resp;
    try {
      resp = await fetch(path, {
        method,
        headers: body == null ? {} : { 'Content-Type': 'application/json' },
        body: body == null ? undefined : JSON.stringify(body),
        signal: controller ? controller.signal : undefined,
      });
    } finally {
      if (timer) clearTimeout(timer);
    }
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (_) { data = text; }
    if (!resp.ok) throw new Error((data && data.error && data.error.message) || text || `HTTP ${resp.status}`);
    return data;
  }

  function ipcCallWithTimeout(name, args, ms) {
    return Promise.race([
      ipcCall(name, args),
      new Promise((_, reject) => setTimeout(() => reject(new Error('IPC 超时: ' + name)), ms)),
    ]);
  }

  function reportUILog(level, message) {
    try { ipcCall('log.write', [{ level: level, message: String(message || '') }]).catch(() => {}); } catch (_) {}
  }

  function reportUIError(message) {
    const text = String(message || '未知界面错误');
    reportUILog('error', text);
    try { api('POST', '/api/v1/logs', { level: 'error', message: text }, 3000).catch(() => {}); } catch (_) {}
  }

  function serviceBase() {
    return ((state.info && state.info.base_url) || 'http://127.0.0.1:8765').replace(/\/+$/, '');
  }

  function cliPathValue() {
    return (state.info && state.info.cli_path) || '';
  }

