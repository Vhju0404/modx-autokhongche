(function () {
  'use strict';

  var KC = (window.KC = window.KC || {});

  KC.state = {
    httpPort: 0,
    tcpPort: 0,
    settings: {},
    servers: [],
    accounts: [],
    runtimes: {},
    logs: [],
    selectedIds: {},
    activeAccountId: 0,
    search: '',
    hidePet: true,
    onlyFlag: false
  };

  KC.esc = function (s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  };

  KC.fmtNum = function (v) {
    var n = Number(v || 0);
    if (n >= 1e9) return (n / 1e9).toFixed(2) + 'B';
    if (n >= 1e6) return (n / 1e6).toFixed(2) + 'M';
    if (n >= 1e3) return (n / 1e3).toFixed(1) + 'K';
    return String(Math.floor(n));
  };

  KC.flagName = function (f) {
    var n = parseInt(f, 10) || 0;
    if (n <= 0) return 'Không cờ';
    if (n === 8) return 'Cờ đen';
    return 'Cờ ' + n;
  };

  KC.pinKey = function (p) {
    if (!p) return '';
    if (p.charId > 0) return 'id:' + p.charId;
    if (p.charName && p.charName.trim()) return 'name:' + p.charName.trim().toLowerCase();
    if (p.clanId >= 0) return 'clan:' + p.clanId;
    return '';
  };

  KC.pinLabel = function (p) {
    var parts = [];
    if (p.charId > 0) parts.push('ID:' + p.charId);
    if (p.charName) parts.push(p.charName);
    if (p.clanId >= 0) parts.push('Bang:' + p.clanId);
    return parts.join(' · ') || 'Trống';
  };

  KC.maskUser = function (acc) {
    if (!acc) return '';
    if (KC.state.settings && KC.state.settings.privacyMode) {
      return 'Acc #' + acc.id;
    }
    return acc.username || ('Acc #' + acc.id);
  };

  KC.serverName = function (srvId, customSrv) {
    if (customSrv) return customSrv;
    var srvs = KC.state.servers || [];
    for (var i = 0; i < srvs.length; i++) {
      if (srvs[i].id === srvId) return srvs[i].name;
    }
    return 'SV ' + (srvId + 1);
  };

  KC.getAccount = function (id) {
    var list = KC.state.accounts || [];
    for (var i = 0; i < list.length; i++) {
      if (list[i].id === id) return list[i];
    }
    return null;
  };

  KC.getSelectedIds = function () {
    var ids = [];
    var list = KC.state.accounts || [];
    for (var i = 0; i < list.length; i++) {
      if (KC.state.selectedIds[list[i].id]) ids.push(list[i].id);
    }
    if (ids.length === 0 && KC.state.activeAccountId > 0 && KC.getAccount(KC.state.activeAccountId)) {
      ids.push(KC.state.activeAccountId);
    }
    return ids;
  };

  KC.toast = function (msg, kind) {
    var wrap = document.getElementById('toast-wrap');
    if (!wrap) return;
    var el = document.createElement('div');
    el.className = 'toast' + (kind ? ' ' + kind : '');
    el.textContent = msg;
    wrap.appendChild(el);
    setTimeout(function () {
      if (el.parentNode) el.parentNode.removeChild(el);
    }, 2600);
  };

  KC.postJSON = async function (url, body) {
    try {
      var res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body || {})
      });
      var data = await res.json().catch(function () { return {}; });
      if (!res.ok || data.ok === false) {
        KC.toast(data.error || ('Lỗi HTTP ' + res.status), 'err');
        return null;
      }
      return data;
    } catch (e) {
      KC.toast('Mất kết nối tới QLTK: ' + e.message, 'err');
      return null;
    }
  };

  KC.fetchSnapshot = async function () {
    try {
      var res = await fetch('/api/snapshot');
      if (!res.ok) return;
      var snap = await res.json();
      KC.applySnapshot(snap);
    } catch (_) {}
  };

  var sseSource = null;
  KC.connectSSE = function () {
    if (sseSource) {
      try { sseSource.close(); } catch (_) {}
    }
    var pill = document.getElementById('sse-pill');
    var label = document.getElementById('sse-label');

    sseSource = new EventSource('/api/events');
    sseSource.onopen = function () {
      if (pill) pill.className = 'status-pill is-ok';
      if (label) label.textContent = 'Realtime';
    };
    sseSource.onmessage = function (ev) {
      try {
        var snap = JSON.parse(ev.data);
        KC.applySnapshot(snap);
      } catch (_) {}
    };
    sseSource.onerror = function () {
      if (pill) pill.className = 'status-pill is-err';
      if (label) label.textContent = 'Đang nối lại...';
    };
  };
})();
