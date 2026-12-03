(function () {
  'use strict';

  var KC = (window.KC = window.KC || {});
  var settingsHydrated = false;

  KC.syncQuickAssignBarFromActive = function () {
    var acc = KC.getAccount(KC.state.activeAccountId);
    if (!acc || !acc.auto) return;
    var mapEl = document.getElementById('quick-map');
    if (mapEl) mapEl.value = String(acc.auto.targetMapId);
    document.getElementById('quick-zone').value = String(acc.auto.targetZoneId);
    document.getElementById('quick-goback').checked = !!acc.auto.autoGoback;
    document.getElementById('quick-dps').checked = !!acc.auto.normalDpsEnabled;
    document.getElementById('quick-chase').checked = !!acc.auto.chaseMode;
  };

  KC.renderLogs = function () {
    var logs = KC.state.logs || [];
    var badge = document.getElementById('log-count');
    if (badge) badge.textContent = String(logs.length);
    var body = document.getElementById('log-body');
    if (!body) return;
    var lines = [];
    for (var i = logs.length - 1; i >= 0; i--) {
      var l = logs[i];
      lines.push(
        '<div class="log-line">' +
          '<span class="log-time">[' + KC.esc(l.time) + ']</span>' +
          '<span class="log-' + KC.esc(l.level || 'info') + '">' + KC.esc(l.message) + '</span>' +
        '</div>'
      );
    }
    body.innerHTML = lines.join('');
  };

  function hydrateSettingsOnce() {
    var s = KC.state.settings || {};
    var privBtn = document.getElementById('btn-privacy');
    if (privBtn) {
      privBtn.textContent = s.privacyMode ? '👁 Che TK: BẬT' : '👁 Che TK';
      privBtn.className = s.privacyMode ? 'btn btn-amber btn-xs' : 'btn btn-ghost btn-xs';
    }
    var sizeSel = document.getElementById('topbar-win-size');
    var sizeKey = (s.windowWidth || 480) + 'x' + (s.windowHeight || 300);
    if (sizeSel && sizeSel.querySelector('option[value="' + sizeKey + '"]')) {
      sizeSel.value = sizeKey;
    }

    if (settingsHydrated) return;
    settingsHydrated = true;

    document.getElementById('set-client-path').value = s.clientExePath || 'client\\AutoPro250.exe';
    document.getElementById('set-launch-gap').value = s.launchGapMs || 1200;
    document.getElementById('set-yield-ms').value = s.manualYieldMs || 3000;
    document.getElementById('set-http-port').value = s.uiPort || 20295;
    document.getElementById('set-tcp-port').value = s.tcpPort || 20296;

    var srvLines = (KC.state.servers || []).map(function (sv) {
      return sv.name + '|' + sv.host + '|' + sv.port;
    });
    document.getElementById('set-servers-text').value = srvLines.join('\n');
  }

  KC.applySnapshot = function (snap) {
    if (!snap) return;
    var hadActive = KC.state.activeAccountId;
    KC.state.httpPort = snap.httpPort || 0;
    KC.state.tcpPort = snap.tcpPort || 0;
    KC.state.settings = snap.settings || {};
    KC.state.servers = snap.servers || [];
    KC.state.accounts = snap.accounts || [];
    KC.state.runtimes = snap.runtimes || {};
    KC.state.logs = snap.logs || [];

    var portBadge = document.getElementById('port-badge');
    if (portBadge) {
      portBadge.textContent = 'HTTP:' + KC.state.httpPort + ' · IPC:' + KC.state.tcpPort;
    }

    KC.renderAccountsTable();
    if (hadActive !== KC.state.activeAccountId) {
      KC.syncQuickAssignBarFromActive();
    }
    KC.renderCombatPanel();
    KC.renderLogs();
    hydrateSettingsOnce();
  };

  function bindGlobalEvents() {
    // Chuyển tab (chỉ 2 tab tối giản)
    document.querySelectorAll('.nav-tab').forEach(function (tabBtn) {
      tabBtn.addEventListener('click', function () {
        var target = tabBtn.dataset.tab;
        document.querySelectorAll('.nav-tab').forEach(function (b) { b.classList.toggle('active', b === tabBtn); });
        document.querySelectorAll('.tab-pane').forEach(function (p) { p.classList.toggle('active', p.id === 'tab-' + target); });
      });
    });

    // Đóng modal
    document.querySelectorAll('[data-close]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        document.getElementById(btn.dataset.close).classList.add('hidden');
      });
    });

    // Nút hành động chính
    document.getElementById('btn-add-acc').addEventListener('click', function () { KC.openAccountModal(null); });
    document.getElementById('btn-bulk-import').addEventListener('click', KC.openBulkModal);

    document.getElementById('btn-start-sel').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản để mở!', 'err');
      await KC.postJSON('/api/accounts/start', { ids: ids });
      KC.toast('Đang mở ' + ids.length + ' tab game...', 'ok');
    });

    document.getElementById('btn-stop-sel').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản!', 'err');
      await KC.postJSON('/api/accounts/stop', { ids: ids });
      KC.toast('Đã tắt ' + ids.length + ' tab game');
    });

    document.getElementById('btn-auto-on').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản!', 'err');
      await KC.postJSON('/api/accounts/auto', { ids: ids, mode: 'enable' });
      KC.toast('Đã BẬT Auto Khống Chế cho ' + ids.length + ' acc', 'ok');
    });

    document.getElementById('btn-auto-off').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản!', 'err');
      await KC.postJSON('/api/accounts/auto', { ids: ids, mode: 'disable' });
      KC.toast('Đã TẮT Auto cho ' + ids.length + ' acc');
    });

    document.getElementById('btn-auto-resume').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản!', 'err');
      await KC.postJSON('/api/accounts/auto', { ids: ids, mode: 'resume' });
      KC.toast('Đã hủy nhường tay & tiếp tục Auto (' + ids.length + ' acc)', 'ok');
    });

    document.getElementById('btn-goto-now').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản!', 'err');
      await KC.postJSON('/api/accounts/auto', { ids: ids, mode: 'goto_now' });
      KC.toast('Đã gửi lệnh về Map/Khu chỉ định', 'ok');
    });

    // Áp dụng thanh Gán Nhanh Map/Khu/Goback
    document.getElementById('btn-apply-assign').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chọn ít nhất 1 tài khoản để gán!', 'err');
      var mapId = parseInt(document.getElementById('quick-map').value, 10);
      var zoneId = parseInt(document.getElementById('quick-zone').value, 10);
      if (isNaN(mapId)) mapId = -1;
      if (isNaN(zoneId)) zoneId = -1;

      var res = await KC.postJSON('/api/accounts/bulk-assign', {
        ids: ids,
        targetMapId: mapId,
        targetZoneId: zoneId,
        autoGoback: document.getElementById('quick-goback').checked,
        gobackOnDeath: true,
        gobackOnReconnect: true,
        normalDpsEnabled: document.getElementById('quick-dps').checked,
        chaseMode: document.getElementById('quick-chase').checked
      });
      if (res && res.ok) {
        KC.toast('Đã gán & đồng bộ ngay cho ' + res.updated + ' acc!', 'ok');
        await KC.fetchSnapshot();
      }
    });

    document.getElementById('btn-del-sel').addEventListener('click', async function () {
      var ids = KC.getSelectedIds();
      if (ids.length === 0) return KC.toast('Chưa chọn acc để xóa!', 'err');
      if (!window.confirm('Xóa ' + ids.length + ' tài khoản đang chọn?')) return;
      await KC.postJSON('/api/accounts/delete', { ids: ids });
      ids.forEach(function (id) { delete KC.state.selectedIds[id]; });
      KC.toast('Đã xóa ' + ids.length + ' tài khoản');
      await KC.fetchSnapshot();
    });

    // Topbar window controls
    document.getElementById('topbar-win-size').addEventListener('change', async function (ev) {
      var parts = ev.target.value.split('x');
      var w = parseInt(parts[0], 10) || 480;
      var h = parseInt(parts[1], 10) || 300;
      await KC.postJSON('/api/windows', { op: 'resize', width: w, height: h });
      KC.toast('Đã đổi kích thước cửa sổ: ' + w + '×' + h, 'ok');
    });
    document.getElementById('btn-arrange').addEventListener('click', async function () {
      var res = await KC.postJSON('/api/windows', { op: 'arrange' });
      if (res) KC.toast('Đã xếp lưới ' + res.affected + ' cửa sổ', 'ok');
    });
    document.getElementById('btn-show-all').addEventListener('click', async function () {
      await KC.postJSON('/api/windows', { op: 'show' });
    });
    document.getElementById('btn-hide-all').addEventListener('click', async function () {
      await KC.postJSON('/api/windows', { op: 'hide' });
    });
    document.getElementById('btn-privacy').addEventListener('click', async function () {
      var s = Object.assign({}, KC.state.settings, { privacyMode: !KC.state.settings.privacyMode });
      await KC.postJSON('/api/settings', s);
      await KC.fetchSnapshot();
    });

    // Log drawer
    var drawer = document.getElementById('log-drawer');
    document.getElementById('btn-toggle-log').addEventListener('click', function () { drawer.classList.toggle('collapsed'); });
    document.getElementById('btn-close-log').addEventListener('click', function () { drawer.classList.add('collapsed'); });
    document.getElementById('btn-clear-log').addEventListener('click', async function () {
      await KC.postJSON('/api/logs/clear', {});
      await KC.fetchSnapshot();
    });

    // Shutdown
    document.getElementById('btn-shutdown').addEventListener('click', async function () {
      if (!window.confirm('Tắt toàn bộ tab game và thoát QLTK?')) return;
      await KC.postJSON('/api/shutdown', {});
      window.close();
    });

    // Save settings & servers
    document.getElementById('btn-save-settings').addEventListener('click', async function () {
      var s = Object.assign({}, KC.state.settings, {
        clientExePath: document.getElementById('set-client-path').value.trim(),
        launchGapMs: parseInt(document.getElementById('set-launch-gap').value, 10) || 1200,
        manualYieldMs: parseInt(document.getElementById('set-yield-ms').value, 10) || 3000,
        uiPort: parseInt(document.getElementById('set-http-port').value, 10) || 20295,
        tcpPort: parseInt(document.getElementById('set-tcp-port').value, 10) || 20296
      });
      var res = await KC.postJSON('/api/settings', s);
      if (res && res.ok) KC.toast('Đã lưu cài đặt!', 'ok');
    });

    document.getElementById('btn-save-servers').addEventListener('click', async function () {
      var lines = document.getElementById('set-servers-text').value.split('\n');
      var srvs = [];
      for (var i = 0; i < lines.length; i++) {
        var line = lines[i].trim();
        if (!line) continue;
        var p = line.split('|');
        if (p.length < 3) continue;
        var port = parseInt(p[2].trim(), 10);
        if (!p[0].trim() || !p[1].trim() || isNaN(port)) continue;
        srvs.push({ id: srvs.length, name: p[0].trim(), host: p[1].trim(), port: port });
      }
      if (srvs.length === 0) return KC.toast('Danh sách server không hợp lệ!', 'err');
      var res = await KC.postJSON('/api/servers', { servers: srvs });
      if (res && res.ok) {
        KC.toast('Đã lưu ' + srvs.length + ' máy chủ!', 'ok');
        await KC.fetchSnapshot();
      }
    });

    // Phím tắt F5 = Quét khu tức thì (không reload trang)
    window.addEventListener('keydown', function (ev) {
      if (ev.key === 'F5') {
        ev.preventDefault();
        KC.triggerScanActive();
      }
    });
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.getElementById('quick-map').innerHTML = KC.buildMapOptions(-1);
    KC.bindAccountsTableEvents();
    KC.bindCombatPanelEvents();
    bindGlobalEvents();
    KC.fetchSnapshot().then(function () {
      KC.syncQuickAssignBarFromActive();
      KC.connectSSE();
    });
  });
})();
