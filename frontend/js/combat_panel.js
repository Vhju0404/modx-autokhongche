(function () {
  'use strict';

  var KC = (window.KC = window.KC || {});

  function buildPinLookup(acc) {
    var map = {};
    var shared = (KC.state.settings && KC.state.settings.sharedPinnedTargets) || [];
    for (var i = 0; i < shared.length; i++) {
      map[KC.pinKey(shared[i])] = true;
    }
    if (acc && acc.auto && acc.auto.pinnedTargets) {
      for (var j = 0; j < acc.auto.pinnedTargets.length; j++) {
        map[KC.pinKey(acc.auto.pinnedTargets[j])] = true;
      }
    }
    return map;
  }

  function isCharPinned(c, lookup) {
    if (c.charId > 0 && lookup['id:' + c.charId]) return true;
    if (c.name && lookup['name:' + c.name.trim().toLowerCase()]) return true;
    if (c.clanId >= 0 && lookup['clan:' + c.clanId]) return true;
    return false;
  }

  function renderStatusTags(c) {
    var tags = [];
    if (c.hp <= 0 || c.status === 5 || c.status === 14) {
      tags.push('<span class="cc-tag is-dead">Chết</span>');
    }
    if (c.cFlag > 0) {
      tags.push('<span class="cc-tag is-flag">' + KC.esc(KC.flagName(c.cFlag)) + '</span>');
    }
    if (c.holdEffId) {
      tags.push('<span class="cc-tag is-cc">Trói</span>');
    }
    if (c.hasStatusEff2) {
      tags.push('<span class="cc-tag is-cc">Thôi miên</span>');
    }
    if (c.hasStatusEff1) {
      tags.push('<span class="cc-tag is-cc">Choáng</span>');
    }
    if (c.isVisible && c.rideBlockCount >= 1) {
      tags.push('<span class="cc-tag is-cc">TDHS ' + c.rideBlockCount + 's</span>');
    }
    var now = Date.now();
    if (c.monkeyEndTimeMs > now) {
      tags.push('<span class="cc-tag is-invul">Bất tử</span>');
    }
    return tags.join('');
  }

  KC.renderCombatPanel = function () {
    var acc = KC.getAccount(KC.state.activeAccountId);
    var rt = acc ? (KC.state.runtimes[acc.id] || {}) : null;

    var titleEl = document.getElementById('active-acc-title');
    var metaEl = document.getElementById('active-acc-meta');
    var locEl = document.getElementById('radar-loc');
    var toggleBtn = document.getElementById('btn-active-toggle-auto');
    var useSharedChk = document.getElementById('chk-use-shared');

    if (!acc) {
      titleEl.textContent = 'Chưa chọn tài khoản';
      metaEl.textContent = 'Thêm acc hoặc click 1 dòng bên trái để quét khu & ghim mục tiêu';
      locEl.textContent = '--';
      document.getElementById('radar-tbody').innerHTML =
        '<tr><td colspan="3" class="empty-cell">Chưa chọn tài khoản.</td></tr>';
      renderPinChips(null);
      return;
    }

    titleEl.textContent = '#' + acc.id + ' · ' + KC.maskUser(acc) + (rt.charName ? ' (' + (KC.state.settings.privacyMode ? 'NV ***' : rt.charName) + ')' : '');
    var metaParts = [KC.serverName(acc.serverId, acc.customServer)];
    if (rt.inGameConnected) {
      metaParts.push('HP ' + KC.fmtNum(rt.hp) + '/' + KC.fmtNum(rt.maxHp));
      metaParts.push(KC.flagName(rt.cFlag));
      metaParts.push(rt.controlMode || 'AutoActive');
    } else {
      metaParts.push(rt.statusText || 'Chưa mở game');
    }
    metaEl.textContent = metaParts.join(' · ');

    if (toggleBtn) {
      toggleBtn.textContent = acc.autoEnabled ? '⚔️ Auto: BẬT' : '⏸ Auto: TẮT';
      toggleBtn.className = acc.autoEnabled ? 'btn btn-primary btn-xs' : 'btn btn-secondary btn-xs';
    }
    if (useSharedChk) {
      useSharedChk.checked = acc.auto ? !!acc.auto.useSharedPins : true;
    }

    var scanMap = rt.lastScanMapId >= 0 ? rt.lastScanMapId : rt.mapId;
    var scanZone = rt.lastScanZoneId >= 0 ? rt.lastScanZoneId : rt.zoneId;
    locEl.textContent = scanMap >= 0 ? (KC.mapShort(scanMap) + ' · K' + scanZone) : 'Chưa vào map';

    renderRadarTable(acc, rt);
    renderPinChips(acc);
  };

  function renderRadarTable(acc, rt) {
    var tbody = document.getElementById('radar-tbody');
    var chars = (rt && rt.lastScanChars) || [];
    var filtered = chars.filter(function (c) {
      if (KC.state.hidePet && c.isPet) return false;
      if (KC.state.onlyFlag && c.cFlag <= 0 && c.cTypePk !== 3 && c.cTypePk !== 5) return false;
      return true;
    });

    if (filtered.length === 0) {
      var hint = rt && rt.ipcConnected
        ? 'Không thấy nhân vật nào khớp bộ lọc — bấm <b>Quét (F5)</b> để làm mới.'
        : 'Mở tab game và vào khu để Radar tự động hiện danh sách người chơi.';
      tbody.innerHTML = '<tr><td colspan="3" class="empty-cell">' + hint + '</td></tr>';
      return;
    }

    var lookup = buildPinLookup(acc);
    var rows = [];
    for (var i = 0; i < filtered.length; i++) {
      var c = filtered[i];
      var pinned = isCharPinned(c, lookup);
      var clanBtn = c.clanId >= 0
        ? '<button type="button" class="pbtn pbtn-clan" data-pin="clan" data-cid="' + c.charId + '" data-name="' + KC.esc(c.name) + '" data-clan="' + c.clanId + '" title="Ghim cả Bang (ClanID ' + c.clanId + ') cho TẤT CẢ acc">Bang</button>'
        : '';

      rows.push(
        '<tr class="' + (pinned ? 'is-pinned' : '') + '">' +
          '<td>' +
            '<div class="r-name">' + (pinned ? '🎯 ' : '') + KC.esc(c.name || ('ID ' + c.charId)) + '</div>' +
            '<div class="r-meta">ID:' + c.charId + (c.clanId >= 0 ? ' · Bang:' + c.clanId : '') + '</div>' +
          '</td>' +
          '<td>' +
            '<span class="r-meta">' + KC.fmtNum(c.hp) + '</span>' +
            renderStatusTags(c) +
          '</td>' +
          '<td class="col-pin-ops">' +
            '<div class="pin-btn-row">' +
              '<button type="button" class="pbtn pbtn-acc" data-pin="acc" data-cid="' + c.charId + '" data-name="' + KC.esc(c.name) + '" data-clan="-1" title="Ghim riêng cho acc đang chọn">Acc</button>' +
              '<button type="button" class="pbtn pbtn-all" data-pin="shared" data-cid="' + c.charId + '" data-name="' + KC.esc(c.name) + '" data-clan="-1" title="Ghim dùng chung cho TẤT CẢ acc">All</button>' +
              clanBtn +
            '</div>' +
          '</td>' +
        '</tr>'
      );
    }
    tbody.innerHTML = rows.join('');
  }

  function renderPinChips(acc) {
    var shared = (KC.state.settings && KC.state.settings.sharedPinnedTargets) || [];
    var sharedEl = document.getElementById('shared-pin-chips');
    var sharedCnt = document.getElementById('shared-pin-count');
    if (sharedCnt) sharedCnt.textContent = String(shared.length);
    if (sharedEl) {
      if (shared.length === 0) {
        sharedEl.innerHTML = '<span style="color:var(--text-muted);font-size:11.5px;">Chưa ghim mục tiêu chung nào</span>';
      } else {
        sharedEl.innerHTML = shared.map(function (p) {
          var cls = p.clanId >= 0 && p.charId <= 0 && !p.charName ? 'is-clan' : 'is-shared';
          var key = KC.pinKey(p);
          return '<span class="pin-chip ' + cls + '">' + KC.esc(KC.pinLabel(p)) +
            '<button type="button" data-unpin="shared" data-key="' + KC.esc(key) + '" title="Gỡ">×</button></span>';
        }).join('');
      }
    }

    var accPins = (acc && acc.auto && acc.auto.pinnedTargets) || [];
    var accEl = document.getElementById('acc-pin-chips');
    var accCnt = document.getElementById('acc-pin-count');
    if (accCnt) accCnt.textContent = String(accPins.length);
    if (accEl) {
      if (!acc || accPins.length === 0) {
        accEl.innerHTML = '<span style="color:var(--text-muted);font-size:11.5px;">Chưa ghim riêng cho acc này</span>';
      } else {
        accEl.innerHTML = accPins.map(function (p) {
          var cls = p.clanId >= 0 && p.charId <= 0 && !p.charName ? 'is-clan' : 'is-acc';
          var key = KC.pinKey(p);
          return '<span class="pin-chip ' + cls + '">' + KC.esc(KC.pinLabel(p)) +
            '<button type="button" data-unpin="account" data-key="' + KC.esc(key) + '" title="Gỡ">×</button></span>';
        }).join('');
      }
    }
  }

  async function submitQuickPin(scope) {
    var type = document.getElementById('pin-type').value;
    var raw = document.getElementById('pin-value').value.trim();
    if (!raw) return KC.toast('Nhập ID, Tên hoặc ClanID trước!', 'err');
    if (scope === 'account' && KC.state.activeAccountId <= 0) {
      return KC.toast('Chọn 1 tài khoản bên trái trước!', 'err');
    }

    var pin = { charId: -1, charName: '', clanId: -1, enabled: true, priority: 0 };
    if (type === 'id') {
      var idVal = parseInt(raw, 10);
      if (isNaN(idVal) || idVal <= 0) return KC.toast('CharID phải là số nguyên dương!', 'err');
      pin.charId = idVal;
    } else if (type === 'clan') {
      var clanVal = parseInt(raw, 10);
      if (isNaN(clanVal) || clanVal < 0) return KC.toast('ClanID phải là số >= 0!', 'err');
      pin.clanId = clanVal;
    } else {
      pin.charName = raw;
    }

    var res = await KC.postJSON('/api/pins/add', {
      scope: scope,
      accountId: KC.state.activeAccountId,
      pin: pin
    });
    if (res && res.ok) {
      document.getElementById('pin-value').value = '';
      KC.toast(scope === 'shared' ? 'Đã ghim cho TẤT CẢ acc!' : 'Đã ghim cho Acc #' + KC.state.activeAccountId, 'ok');
      await KC.fetchSnapshot();
    }
  }

  KC.triggerScanActive = async function () {
    if (KC.state.activeAccountId <= 0) {
      return KC.toast('Chọn 1 acc đang mở game để quét khu!', 'err');
    }
    var res = await KC.postJSON('/api/accounts/scan', { accountId: KC.state.activeAccountId });
    if (res && res.sent) {
      KC.toast('Đã gửi lệnh quét khu Acc #' + KC.state.activeAccountId, 'ok');
    } else {
      KC.toast('Acc #' + KC.state.activeAccountId + ' chưa kết nối IPC với game', 'err');
    }
  };

  KC.bindCombatPanelEvents = function () {
    document.getElementById('btn-scan-now').addEventListener('click', KC.triggerScanActive);

    document.getElementById('radar-hide-pet').addEventListener('change', function (ev) {
      KC.state.hidePet = ev.target.checked;
      KC.renderCombatPanel();
    });
    document.getElementById('radar-only-flag').addEventListener('change', function (ev) {
      KC.state.onlyFlag = ev.target.checked;
      KC.renderCombatPanel();
    });

    document.getElementById('radar-tbody').addEventListener('click', async function (ev) {
      var btn = ev.target.closest('button[data-pin]');
      if (!btn) return;
      var mode = btn.dataset.pin;
      var cid = parseInt(btn.dataset.cid, 10) || -1;
      var name = btn.dataset.name || '';
      var clan = parseInt(btn.dataset.clan, 10);
      if (isNaN(clan)) clan = -1;

      var scope = mode === 'acc' ? 'account' : 'shared';
      var pin = mode === 'clan'
        ? { charId: -1, charName: '', clanId: clan, enabled: true, priority: 1 }
        : { charId: cid, charName: name, clanId: -1, enabled: true, priority: 0 };

      var res = await KC.postJSON('/api/pins/add', {
        scope: scope,
        accountId: KC.state.activeAccountId,
        pin: pin
      });
      if (res && res.ok) {
        KC.toast('Đã ghim ' + KC.pinLabel(pin) + (scope === 'shared' ? ' (Tất cả)' : ' (Acc #' + KC.state.activeAccountId + ')'), 'ok');
        await KC.fetchSnapshot();
      }
    });

    document.getElementById('btn-pin-acc').addEventListener('click', function () { submitQuickPin('account'); });
    document.getElementById('btn-pin-shared').addEventListener('click', function () { submitQuickPin('shared'); });
    document.getElementById('pin-value').addEventListener('keydown', function (ev) {
      if (ev.key === 'Enter') {
        ev.preventDefault();
        submitQuickPin('shared');
      }
    });

    document.querySelector('.pin-groups').addEventListener('click', async function (ev) {
      var btn = ev.target.closest('button[data-unpin]');
      if (!btn) return;
      await KC.postJSON('/api/pins/remove', {
        scope: btn.dataset.unpin,
        accountId: KC.state.activeAccountId,
        key: btn.dataset.key
      });
      await KC.fetchSnapshot();
    });

    document.getElementById('btn-clear-shared-pins').addEventListener('click', async function () {
      await KC.postJSON('/api/pins/clear', { scope: 'shared' });
      KC.toast('Đã xóa toàn bộ mục tiêu chung');
      await KC.fetchSnapshot();
    });
    document.getElementById('btn-clear-acc-pins').addEventListener('click', async function () {
      if (KC.state.activeAccountId <= 0) return;
      await KC.postJSON('/api/pins/clear', { scope: 'account', accountId: KC.state.activeAccountId });
      KC.toast('Đã xóa mục tiêu riêng của Acc #' + KC.state.activeAccountId);
      await KC.fetchSnapshot();
    });

    document.getElementById('chk-use-shared').addEventListener('change', async function (ev) {
      if (KC.state.activeAccountId <= 0) return;
      await KC.postJSON('/api/accounts/bulk-assign', {
        ids: [KC.state.activeAccountId],
        useSharedPins: ev.target.checked
      });
    });

    document.getElementById('btn-active-focus').addEventListener('click', async function () {
      if (KC.state.activeAccountId <= 0) return;
      await KC.postJSON('/api/windows', { op: 'focus', ids: [KC.state.activeAccountId] });
    });
    document.getElementById('btn-active-resume').addEventListener('click', async function () {
      if (KC.state.activeAccountId <= 0) return;
      await KC.postJSON('/api/accounts/auto', { ids: [KC.state.activeAccountId], mode: 'resume' });
      KC.toast('Acc #' + KC.state.activeAccountId + ' đã tiếp tục Auto!', 'ok');
    });
    document.getElementById('btn-active-toggle-auto').addEventListener('click', async function () {
      var acc = KC.getAccount(KC.state.activeAccountId);
      if (!acc) return;
      await KC.postJSON('/api/accounts/auto', { ids: [acc.id], mode: acc.autoEnabled ? 'disable' : 'enable' });
    });
  };
})();
