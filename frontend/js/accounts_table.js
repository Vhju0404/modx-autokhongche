(function () {
  'use strict';

  var KC = (window.KC = window.KC || {});

  function getFilteredAccounts() {
    var q = (KC.state.search || '').trim().toLowerCase();
    var accs = KC.state.accounts || [];
    if (!q) return accs;
    return accs.filter(function (a) {
      var rt = KC.state.runtimes[a.id] || {};
      var hay = [
        String(a.id),
        a.username || '',
        rt.charName || '',
        KC.serverName(a.serverId, a.customServer),
        a.note || '',
        rt.statusText || ''
      ].join(' ').toLowerCase();
      return hay.indexOf(q) !== -1;
    });
  }

  KC.renderKPI = function () {
    var accs = KC.state.accounts || [];
    var running = 0;
    var ccActive = 0;
    var yielded = 0;
    for (var i = 0; i < accs.length; i++) {
      var rt = KC.state.runtimes[accs[i].id];
      if (!rt) continue;
      if (rt.running) running++;
      if (rt.statusBadge === 'cc' || rt.statusBadge === 'dps' || rt.statusBadge === 'combat') ccActive++;
      if (rt.controlMode === 'ManualYield' || rt.controlMode === 'ManualMapOverride') yielded++;
    }
    var sharedCount = (KC.state.settings && KC.state.settings.sharedPinnedTargets || []).length;
    var el = document.getElementById('kpi-strip');
    if (!el) return;
    el.innerHTML =
      '<span class="kpi-pill is-green">Đang mở <b>' + running + '/' + accs.length + '</b></span>' +
      '<span class="kpi-pill is-purple">Combat <b>' + ccActive + '</b></span>' +
      '<span class="kpi-pill is-amber">Nhường tay <b>' + yielded + '</b></span>' +
      '<span class="kpi-pill">Ghim chung <b>' + sharedCount + '</b></span>';

    var selCount = Object.keys(KC.state.selectedIds).filter(function (k) { return KC.state.selectedIds[k]; }).length;
    var selLabel = document.getElementById('sel-count-label');
    if (selLabel) {
      selLabel.textContent = selCount > 0
        ? ('Đã tích: ' + selCount + ' acc')
        : (KC.state.activeAccountId > 0 ? ('Đang chọn: Acc #' + KC.state.activeAccountId) : 'Chọn: 0 acc');
    }
  };

  KC.renderAccountsTable = function () {
    var tbody = document.getElementById('acc-tbody');
    if (!tbody) return;
    var list = getFilteredAccounts();

    if (KC.state.activeAccountId > 0 && !KC.getAccount(KC.state.activeAccountId)) {
      KC.state.activeAccountId = 0;
    }
    if (KC.state.activeAccountId === 0 && list.length > 0) {
      KC.state.activeAccountId = list[0].id;
    }

    if (list.length === 0) {
      tbody.innerHTML = '<tr><td colspan="7" class="empty-cell">Chưa có tài khoản nào — bấm <b>+ Thêm Acc</b> hoặc <b>Nhập nhanh</b> ở trên để bắt đầu.</td></tr>';
      KC.renderKPI();
      return;
    }

    var rows = [];
    for (var i = 0; i < list.length; i++) {
      var a = list[i];
      var rt = KC.state.runtimes[a.id] || {};
      var checked = !!KC.state.selectedIds[a.id];
      var isActive = KC.state.activeAccountId === a.id;
      var auto = a.auto || {};

      var curLoc = rt.inGameConnected && rt.mapId >= 0
        ? (KC.mapShort(rt.mapId) + ' · K' + rt.zoneId)
        : (rt.running ? 'Đang vào game...' : '—');

      var dstText = auto.targetMapId >= 0
        ? ('→ ' + KC.mapShort(auto.targetMapId) + (auto.targetZoneId >= 0 ? ' · K' + auto.targetZoneId : ' · K tự do'))
        : '→ Tự do';
      if (auto.autoGoback) dstText += ' [GB]';
      if (auto.chaseMode) dstText += ' [Đuổi]';

      var badgeCls = 'badge-' + (rt.statusBadge || 'idle');
      var stText = rt.statusText || 'Chưa mở';
      var charSub = [];
      if (rt.charName) {
        charSub.push(KC.state.settings.privacyMode ? 'NV ***' : rt.charName);
      }
      if (rt.inGameConnected) {
        charSub.push('HP ' + KC.fmtNum(rt.hp));
      }
      if (a.note) charSub.push(a.note);
      if (a.useProxy) charSub.push('Proxy');

      var pinTotal = (auto.pinnedTargets || []).length;
      if (pinTotal > 0) charSub.push('🎯' + pinTotal);

      rows.push(
        '<tr data-id="' + a.id + '" class="' + (isActive ? 'is-active' : '') + '">' +
          '<td class="col-chk"><input type="checkbox" class="row-chk" data-id="' + a.id + '"' + (checked ? ' checked' : '') + ' /></td>' +
          '<td class="col-id">' + a.id + '</td>' +
          '<td>' +
            '<div class="acc-user">' + KC.esc(KC.maskUser(a)) + '</div>' +
            '<div class="acc-sub">' + KC.esc(charSub.join(' · ') || 'Chưa vào nhân vật') + '</div>' +
          '</td>' +
          '<td>' + KC.esc(KC.serverName(a.serverId, a.customServer)) + '</td>' +
          '<td class="acc-map-cell">' +
            '<div class="map-cur">' + KC.esc(curLoc) + '</div>' +
            '<div class="map-dst">' + KC.esc(dstText) + '</div>' +
          '</td>' +
          '<td>' +
            '<span class="badge ' + badgeCls + '" title="' + KC.esc(rt.lastError || stText) + '">' + KC.esc(stText) + '</span>' +
          '</td>' +
          '<td class="col-ops">' +
            '<div class="row-ops">' +
              (rt.running
                ? '<button type="button" class="icon-btn is-run" data-op="stop" data-id="' + a.id + '" title="Tắt tab game">⏹</button>'
                : '<button type="button" class="icon-btn is-start" data-op="start" data-id="' + a.id + '" title="Mở game">▶</button>') +
              '<button type="button" class="icon-btn ' + (a.autoEnabled ? 'is-on' : '') + '" data-op="toggle-auto" data-id="' + a.id + '" title="Bật/Tắt Auto Khống Chế">⚔️</button>' +
              '<button type="button" class="icon-btn" data-op="focus" data-id="' + a.id + '" title="Đưa cửa sổ game lên trên cùng">👁</button>' +
              '<button type="button" class="icon-btn" data-op="edit" data-id="' + a.id + '" title="Sửa tài khoản">✎</button>' +
            '</div>' +
          '</td>' +
        '</tr>'
      );
    }

    tbody.innerHTML = rows.join('');
    KC.renderKPI();
  };

  KC.openAccountModal = function (acc) {
    var srvSel = document.getElementById('m-acc-server');
    var srvs = KC.state.servers || [];
    srvSel.innerHTML = srvs.map(function (s) {
      return '<option value="' + s.id + '">' + KC.esc(s.name + ' (' + s.host + ':' + s.port + ')') + '</option>';
    }).join('');

    document.getElementById('modal-acc-title').textContent = acc ? ('Sửa Tài Khoản #' + acc.id) : 'Thêm Tài Khoản Mới';
    document.getElementById('m-acc-id').value = acc ? acc.id : 0;
    document.getElementById('m-acc-user').value = acc ? acc.username : '';
    document.getElementById('m-acc-pass').value = '';
    document.getElementById('m-acc-pass-hint').textContent = acc ? '(để trống nếu giữ mật khẩu cũ)' : '(bắt buộc)';
    srvSel.value = acc ? String(acc.serverId) : '6';
    document.getElementById('m-acc-custom-srv').value = acc ? (acc.customServer || '') : '';
    document.getElementById('m-acc-proxy').value = acc ? (acc.proxy || '') : '';
    document.getElementById('m-acc-note').value = acc ? (acc.note || '') : '';
    document.getElementById('m-acc-use-proxy').checked = acc ? !!acc.useProxy : false;
    document.getElementById('m-acc-auto').checked = acc ? !!acc.autoEnabled : true;
    document.getElementById('modal-account').classList.remove('hidden');
    document.getElementById('m-acc-user').focus();
  };

  KC.openBulkModal = function () {
    var srvSel = document.getElementById('m-bulk-server');
    var srvs = KC.state.servers || [];
    srvSel.innerHTML = srvs.map(function (s) {
      return '<option value="' + s.id + '">' + KC.esc(s.name) + '</option>';
    }).join('');
    srvSel.value = '6';
    document.getElementById('m-bulk-text').value = '';
    document.getElementById('modal-bulk').classList.remove('hidden');
    document.getElementById('m-bulk-text').focus();
  };

  KC.bindAccountsTableEvents = function () {
    var tbody = document.getElementById('acc-tbody');
    tbody.addEventListener('click', async function (ev) {
      var chk = ev.target.closest('.row-chk');
      if (chk) {
        var cid = parseInt(chk.dataset.id, 10);
        KC.state.selectedIds[cid] = chk.checked;
        KC.renderKPI();
        return;
      }

      var btn = ev.target.closest('button[data-op]');
      if (btn) {
        ev.stopPropagation();
        var op = btn.dataset.op;
        var id = parseInt(btn.dataset.id, 10);
        if (op === 'start') {
          await KC.postJSON('/api/accounts/start', { ids: [id] });
          KC.toast('Đang mở tab game #' + id, 'ok');
        } else if (op === 'stop') {
          await KC.postJSON('/api/accounts/stop', { ids: [id] });
          KC.toast('Đã tắt tab #' + id);
        } else if (op === 'toggle-auto') {
          var acc = KC.getAccount(id);
          var nextMode = acc && acc.autoEnabled ? 'disable' : 'enable';
          await KC.postJSON('/api/accounts/auto', { ids: [id], mode: nextMode });
        } else if (op === 'focus') {
          await KC.postJSON('/api/windows', { op: 'focus', ids: [id] });
        } else if (op === 'edit') {
          KC.openAccountModal(KC.getAccount(id));
        }
        return;
      }

      var tr = ev.target.closest('tr[data-id]');
      if (tr) {
        var rowId = parseInt(tr.dataset.id, 10);
        KC.state.activeAccountId = rowId;
        KC.syncQuickAssignBarFromActive();
        KC.renderAccountsTable();
        KC.renderCombatPanel();
      }
    });

    tbody.addEventListener('dblclick', async function (ev) {
      if (ev.target.closest('button') || ev.target.closest('input')) return;
      var tr = ev.target.closest('tr[data-id]');
      if (!tr) return;
      var id = parseInt(tr.dataset.id, 10);
      await KC.postJSON('/api/windows', { op: 'focus', ids: [id] });
    });

    document.getElementById('chk-all').addEventListener('change', function (ev) {
      var list = getFilteredAccounts();
      for (var i = 0; i < list.length; i++) {
        KC.state.selectedIds[list[i].id] = ev.target.checked;
      }
      KC.renderAccountsTable();
    });

    document.getElementById('acc-search').addEventListener('input', function (ev) {
      KC.state.search = ev.target.value;
      KC.renderAccountsTable();
    });

    document.getElementById('btn-modal-save-acc').addEventListener('click', async function () {
      var id = parseInt(document.getElementById('m-acc-id').value, 10) || 0;
      var user = document.getElementById('m-acc-user').value.trim();
      var pass = document.getElementById('m-acc-pass').value;
      if (!user) return KC.toast('Nhập tên tài khoản!', 'err');
      if (id === 0 && !pass) return KC.toast('Nhập mật khẩu cho tài khoản mới!', 'err');

      var res = await KC.postJSON('/api/accounts/upsert', {
        id: id,
        username: user,
        password: pass,
        serverId: parseInt(document.getElementById('m-acc-server').value, 10) || 0,
        customServer: document.getElementById('m-acc-custom-srv').value.trim(),
        proxy: document.getElementById('m-acc-proxy').value.trim(),
        useProxy: document.getElementById('m-acc-use-proxy').checked,
        note: document.getElementById('m-acc-note').value.trim(),
        autoEnabled: document.getElementById('m-acc-auto').checked
      });
      if (res && res.ok) {
        document.getElementById('modal-account').classList.add('hidden');
        KC.state.activeAccountId = res.id;
        KC.toast('Đã lưu tài khoản!', 'ok');
        await KC.fetchSnapshot();
      }
    });

    document.getElementById('btn-modal-do-bulk').addEventListener('click', async function () {
      var text = document.getElementById('m-bulk-text').value;
      if (!text.trim()) return KC.toast('Dán danh sách acc vào ô!', 'err');
      var res = await KC.postJSON('/api/accounts/bulk-import', {
        text: text,
        defaultServerId: parseInt(document.getElementById('m-bulk-server').value, 10) || 0,
        autoEnabled: document.getElementById('m-bulk-auto').checked
      });
      if (res && res.ok) {
        document.getElementById('modal-bulk').classList.add('hidden');
        KC.toast('Đã nhập ' + res.added + ' tài khoản!', 'ok');
        await KC.fetchSnapshot();
      }
    });
  };
})();
