'use strict';

  async function copyText(text, label) {
    if (!text) { toast('没有可复制的内容', 'warn'); return; }
    try {
      await navigator.clipboard.writeText(text);
      toast(label + '已复制', 'ok');
      return;
    } catch (_) {}
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      ta.remove();
      if (ok) { toast(label + '已复制', 'ok'); return; }
    } catch (_) {}
    toast('复制失败，请手动选择文本', 'err', 5000);
  }

  function renderAutomationHelp() {
    const path = cliPathValue();
    if ($('cliPath')) {
      $('cliPath').value = path;
      $('cliPath').title = path;
    }
    const base = serviceBase();
    const isWindows = (state.info && state.info.platform === 'windows') || /^Win/i.test(navigator.platform || '');
    const headless = state.serverMode === 'Headless_server';
    const sessionName = (state.sessions && state.sessions[0] && state.sessions[0].name) || 'DUT-A';
    const sessionArg = /^[\w.-]+$/.test(sessionName) ? sessionName : `"${sessionName}"`;
    const curl = isWindows ? 'curl.exe' : 'curl';
    const cli = [];
    if (path) {
      cli.push(
        headless ? '# 当前：Headless 模式（默认会话也支持 saleae start/stop）' : '# 当前：Logic 2 模式（单设备）',
        '# 应用启动时已自动安装 saleae 命令',
        isWindows ? '# Windows：新开 cmd/PowerShell 即可' : '# macOS/Linux：首次使用请重开终端，或 source ~/.zshrc / ~/.bashrc',
        '',
        '# 开始 / 查看状态',
        'saleae status',
        'saleae devices',
        'saleae start',
        '',
        '# 停止（不保存 / 保存并停止 / 指定路径）',
        'saleae stop --discard',
        'saleae stop --force-save',
        'saleae stop --save ./captures/wave.sal',
        '',
        '# 若 saleae 命令不可用，可使用当前运行时 CLI 路径：',
        isWindows ? `& "${path}" status` : `"${path}" status`
      );
    } else {
      const err = state.info && state.info.cli_error;
      cli.push(err ? `# 无法获取 CLI 路径：${err}` : '# 启动应用后这里会显示控制器 CLI 路径');
    }
    if ($('cliCommands')) $('cliCommands').textContent = cli.join('\n');

    const multi = [];
    if (path) {
      multi.push(
        '# Headless 多会话（最多 4 台设备）',
        'saleae sessions',
        '',
        `# 单会话（${sessionName} 替换为实际名称；1 台设备也这样用）`,
        `saleae start --session ${sessionArg}`,
        `saleae status --session ${sessionArg}`,
        `saleae stop --session ${sessionArg} --discard`,
        `saleae stop --session ${sessionArg} --force-save`,
        '',
        '# 全部会话',
        'saleae start --all',
        'saleae stop --all --discard',
        'saleae stop --all --force-save',
        '',
        '# 备注：Logic 2 模式不使用 --session/--all'
      );
    } else {
      multi.push('# 启动应用后这里会显示多设备命令');
    }
    if ($('multiCliCommands')) $('multiCliCommands').textContent = multi.join('\n');

    const encoded = encodeURIComponent(sessionName);
    const examples = [
      '# Logic 2 单设备 / Headless 默认会话（使用控制器当前配置）',
      `${curl} -s ${base}/api/v1/capture/status`,
      `${curl} -s -X POST ${base}/api/v1/capture/start`,
      `${curl} -s -X POST -H "Content-Type: application/json" -d '{"discard":true}' ${base}/api/v1/capture/stop`,
      `${curl} -s -X POST -H "Content-Type: application/json" -d '{"force_save":true}' ${base}/api/v1/capture/stop`,
      '# stop 默认按 output.auto_save；discard 不保存；force_save 强制保存',
      '',
      '# Headless 多会话（DUT-A 替换为实际会话名）',
      `${curl} -s ${base}/api/v1/sessions`,
      `${curl} -s -X POST ${base}/api/v1/sessions/${encoded}/start`,
      `${curl} -s -X POST -H "Content-Type: application/json" -d '{"discard":true}' ${base}/api/v1/sessions/${encoded}/stop`,
      `${curl} -s -X POST -H "Content-Type: application/json" -d '{"force_save":true}' ${base}/api/v1/sessions/${encoded}/stop`,
      `${curl} -s -X POST ${base}/api/v1/sessions/start-all`,
      `${curl} -s -X POST -H "Content-Type: application/json" -d '{"force_save":true}' ${base}/api/v1/sessions/stop-all`,
    ];
    if ($('apiCommands')) $('apiCommands').textContent = examples.join('\n');
  }

  function updateServiceControls() {
    const headless = state.serverMode === 'Headless_server';
    if ($('serviceControlMode')) $('serviceControlMode').textContent = state.serverMode;
    if ($('restartServiceBtn')) $('restartServiceBtn').textContent = headless ? '重启多会话控制器' : '重启控制器服务';
    const badge = $('serviceControlBadge');
    if (badge) {
      badge.className = 'badge ' + (state.online ? 'ok' : 'err');
      badge.textContent = state.pending ? '处理中' : state.online ? '运行中' : '未运行';
    }
    const text = $('serviceControlText');
    if (text) {
      text.textContent = headless
        ? 'Headless_server：重启控制器会重新读取 sessions YAML；“重启 Headless Server”会先重启应用拉起的 logic_automation_server，再重启多会话控制器。'
        : 'logic2_server：重启本地控制器，并用当前配置重新连接 Logic 2。Logic 2 本身由外部启动，应用不会关闭它。';
    }
    if ($('restartHeadlessBtn')) $('restartHeadlessBtn').style.display = headless ? '' : 'none';
    if ($('multiCliSection')) $('multiCliSection').style.display = headless ? '' : 'none';
  }

  async function hasActiveCaptures() {
    if (state.multiMode) {
      const data = await api('GET', '/api/v1/sessions', null, 5000);
      const sessions = (data && data.sessions) || [];
      return sessions.some((s) => STATE_BUSY.includes((s.status && s.status.state) || ''));
    }
    const st = await api('GET', '/api/v1/capture/status', null, 5000);
    return STATE_BUSY.includes((st && st.state) || '');
  }

  async function restartCurrentService(headlessFull = false) {
    if (isBusy() || state.pending) { toast('当前有任务进行中，暂不能重启服务', 'warn'); return; }
    if (state.editingSession) { toast('请先应用或退出当前设备配置编辑', 'warn'); return; }
    if (!state.modeReady) { toast('请先在服务器选择中进入控制台', 'warn'); return; }
    const headless = state.serverMode === 'Headless_server';
    if (headless && !currentConfigPath()) {
      flash('serviceControlMsg', 'Headless 模式需要先选择 sessions YAML。', 'err');
      return;
    }
    if (headlessFull && !state.headlessPath) {
      flash('serviceControlMsg', '没有记录 Headless server 可执行文件，无法重启它。', 'err');
      return;
    }
    let cfg = null;
    if (!headless) {
      try { cfg = collectConfig(); } catch (e) {
        flash('serviceControlMsg', '当前配置无效：' + e.message, 'err');
        return;
      }
    }
    if (state.online) {
      try {
        if (await hasActiveCaptures()) {
          flash('serviceControlMsg', '采集中或正在保存，已取消重启。', 'err');
          toast('采集中或正在保存，已取消重启', 'warn', 5000);
          return;
        }
      } catch (e) {
        flash('serviceControlMsg', '无法确认采集状态，已取消重启：' + e.message, 'err');
        return;
      }
    }
    const what = headlessFull ? 'Headless Server 与多会话控制器' : '控制器服务';
    const ok = await confirmDialog('重启服务', `确定重启${what}？正在进行的连接会被关闭，配置会重新载入。`, '重启', false);
    if (!ok) return;

    state.pending = true;
    renderStatus();
    flash('serviceControlMsg', '正在重启服务…');
    let external = false;
    try {
      if (headless) {
        if (headlessFull) {
          await ipcCall('headless.stop', []);
          const hr = await ipcCall('headless.ensure', [{
            path: state.headlessPath,
            address: state.serverAddr.Headless_server || DEFAULT_SERVER_ADDR,
            allow_uncalibrated: !!state.headlessUncal,
          }]);
          if (!hr || !hr.ok) throw new Error((hr && hr.error) || 'Headless server 启动失败');
          external = !!hr.existing;
        }
        const sr = await ipcCall('service.restart', [{
          mode: 'Headless_server',
          multi_path: currentConfigPath(),
          force: true,
        }]);
        if (!sr || !sr.ok) throw new Error((sr && sr.error) || '多会话控制器重启失败');
        external = external || !!sr.reused;
        state.multiMode = true;
        state.editingSession = '';
        state.editingSessionConfigPath = '';
        state.editingDeviceKind = '';
        state.pendingServer = false;
        await loadSessions();
        renderAutomationHelp();
        flash('serviceControlMsg', external
          ? '服务已就绪；外部占用的进程不会被应用重启。'
          : headlessFull
            ? 'Headless Server 与多会话控制器已重启，sessions YAML 已重新载入。'
            : '多会话控制器已重启，并已重新载入 sessions YAML。', external ? 'warn' : 'ok');
      } else {
        const seq = ++state.configSeq;
        state.configDirty = true;
        const sr = await ipcCall('service.restart', [{ mode: 'logic2_server', force: true }]);
        if (!sr || !sr.ok) throw new Error((sr && sr.error) || '控制器重启失败');
        external = !!sr.reused;
        if (cfg) {
          await queueConfigWrite(async () => {
            if (seq !== state.configSeq) return;
            const applied = await api('PUT', '/api/v1/config', cfg, 15000);
            if (seq !== state.configSeq) return;
            state.cfg = normalizeConfig(applied || cfg);
            const addr = (state.serverAddr.logic2_server || '').trim();
            if (addr) {
              await api('POST', '/api/v1/connect', { address: addr }, 20000);
              state.cfg.logic2.address = addr;
            }
            state.pendingServer = false;
            persistConfig(state.cfg);
          });
        }
        await loadDevices().catch(() => {});
        renderAutomationHelp();
        flash('serviceControlMsg', external
          ? '8765 由外部控制器占用，已复用并重新应用当前配置。'
          : '控制器已重启，并已重新应用当前配置。', external ? 'warn' : 'ok');
      }
      await pollStatus();
      toast(external ? '服务已就绪（外部进程未被应用重启）' : '服务已重启', external ? 'warn' : 'ok', 4500);
    } catch (e) {
      flash('serviceControlMsg', '重启失败：' + e.message, 'err');
      toast('重启失败：' + e.message, 'err', 6000);
    } finally {
      state.pending = false;
      renderStatus();
      applyDisabledState();
    }
  }

