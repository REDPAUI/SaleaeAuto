'use strict';

  /* ---------------- IPC / HTTP bridge ---------------- */
  function ipcCall(name, args) {
    if (window.ipc && typeof window.ipc.emit === 'function') {
      return new Promise((resolve, reject) => {
        try {
          window.ipc.emit(name, args || [], (result) => {
            if (typeof result === 'string') {
              const t = result.trim();
              if (t.startsWith('{') || t.startsWith('[')) {
                try { result = JSON.parse(t); } catch (_) { /* keep string */ }
              }
            }
            resolve(result);
          });
        } catch (e) { reject(e); }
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
    const resp = await fetch(path, {
      method,
      headers: body == null ? {} : { 'Content-Type': 'application/json' },
      body: body == null ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(timeout),
    });
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (_) { data = text; }
    if (!resp.ok) throw new Error((data && data.error && data.error.message) || text || `HTTP ${resp.status}`);
    return data;
  }

  function serviceBase() {
    return ((state.info && state.info.base_url) || 'http://127.0.0.1:8765').replace(/\/+$/, '');
  }

  function cliPathValue() {
    return (state.info && state.info.cli_path) || '';
  }

