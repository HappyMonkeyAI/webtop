(() => {
  'use strict';

  const MAX = 300;
  const $ = (id) => document.getElementById(id);
  const grid = $('grid');

  const state = {
    cfg: null,
    es: null,
    paused: false,
    lastTick: 0,
    uptime: null,
    hist: { cpu: [], mem: [], diskR: [], diskW: [], gpu: [] },
    netRows: new Map(),
    refs: {},
  };

  const THEMES = [
    { id: 'orbit', name: 'Orbit', group: 'Webtop', dark: true },
    { id: 'daylight', name: 'Daylight', group: 'Webtop', dark: false },
    { id: 'amber', name: 'Amber CRT', group: 'Webtop', dark: true },
    { id: 'matrix', name: 'Phosphor', group: 'Webtop', dark: true },
    { id: 'nord', name: 'Nord', group: 'Webtop', dark: true },
    { id: 'zg-tokyo', name: 'Tokyo Night', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-light', name: 'Light', group: 'ZeroG Terminal', dark: false },
    { id: 'zg-dracula', name: 'Dracula', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-nord', name: 'Nord', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-solarized', name: 'Solarized Dark', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-monokai', name: 'Monokai', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-one', name: 'One Dark', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-synthwave', name: 'Synthwave', group: 'ZeroG Terminal', dark: true },
    { id: 'zg-contrast', name: 'High contrast', group: 'ZeroG Terminal', dark: true },
  ];

  const PANEL_LABELS = {
    cpu: 'CPU', memory: 'Memory', disk: 'Disks', network: 'Network', gpu: 'GPU',
    processes: 'Processes', sensors: 'Sensors', battery: 'Battery', clock: 'Clock',
  };

  const store = {
    get(k) {
      try { return localStorage.getItem(k); } catch (e) { return null; }
    },
    set(k, v) {
      try { localStorage.setItem(k, v); } catch (e) {}
    },
  };

  const themeById = (id) => THEMES.find((t) => t.id === id);
  const prefersLight = matchMedia('(prefers-color-scheme: light)').matches;
  let theme = themeById(store.get('webtop.theme'))
    ? store.get('webtop.theme')
    : (prefersLight ? 'daylight' : 'orbit');
  const savedDark = themeById(store.get('webtop.themeDark'));
  let lastDark = savedDark && savedDark.dark ? savedDark.id : 'orbit';
  const currentTheme = () => themeById(theme) || THEMES[0];

  function applyTheme(id) {
    const th = themeById(id);
    if (!th) return;
    theme = id;
    document.documentElement.dataset.theme = id;
    store.set('webtop.theme', id);
    if (th.dark) {
      lastDark = id;
      store.set('webtop.themeDark', id);
    }
    const sel = $('themeSelect');
    if (sel) sel.value = id;
    const btn = $('themeToggle');
    if (btn) {
      btn.textContent = th.dark ? '☀' : '☾';
      const label = th.dark ? 'Switch to light mode' : 'Switch to dark mode';
      btn.title = label;
      btn.setAttribute('aria-label', label);
    }
  }

  function initTheme() {
    const sel = $('themeSelect');
    if (sel) {
      const groups = new Map();
      for (const t of THEMES) {
        let og = groups.get(t.group);
        if (!og) {
          og = document.createElement('optgroup');
          og.label = t.group;
          groups.set(t.group, og);
          sel.appendChild(og);
        }
        const opt = document.createElement('option');
        opt.value = t.id;
        opt.textContent = t.name;
        og.appendChild(opt);
      }
      sel.addEventListener('change', () => applyTheme(sel.value));
    }
    const btn = $('themeToggle');
    if (btn) btn.addEventListener('click', () => applyTheme(currentTheme().dark ? 'daylight' : lastDark));
    applyTheme(theme);
  }

  let hidden = new Set();
  try {
    const saved = JSON.parse(store.get('webtop.hidden') || '[]');
    if (Array.isArray(saved)) hidden = new Set(saved.filter((k) => k in PANEL_LABELS));
  } catch (e) {}
  const persistHidden = () => store.set('webtop.hidden', JSON.stringify([...hidden]));

  const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

  const clamp = (n, lo, hi) => Math.max(lo, Math.min(hi, n));
  const level = (p) => (p >= 90 ? 'crit' : p >= 70 ? 'warn' : 'ok');
  const fmtPct = (n) => (Number.isFinite(n) ? n.toFixed(1) + '%' : '—');

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return Math.round(n) + ' B';
    const units = ['KB', 'MB', 'GB', 'TB', 'PB'];
    let i = -1;
    do {
      n /= 1024;
      i++;
    } while (n >= 1024 && i < units.length - 1);
    return (n >= 100 ? n.toFixed(0) : n.toFixed(1)) + ' ' + units[i];
  }
  const fmtRate = (n) => fmtBytes(n) + '/s';

  function fmtUptime(sec) {
    sec = Math.max(0, Math.floor(sec));
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    const m = Math.floor((sec % 3600) / 60);
    if (d) return d + 'd ' + h + 'h';
    if (h) return h + 'h ' + m + 'm';
    return m + 'm ' + (sec % 60) + 's';
  }

  function push(arr, v) {
    arr.push(Number.isFinite(v) ? v : 0);
    if (arr.length > MAX) arr.shift();
  }

  function drawSpark(canvas, series, colors, fixedMax) {
    if (!canvas) return;
    const rect = canvas.getBoundingClientRect();
    const w = Math.floor(rect.width);
    const h = Math.floor(rect.height || 48);
    if (w < 2 || h < 2) return;
    const dpr = window.devicePixelRatio || 1;
    if (canvas.width !== Math.floor(w * dpr) || canvas.height !== Math.floor(h * dpr)) {
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
    }
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    let max = fixedMax || 1;
    if (!fixedMax) {
      for (const s of series) for (const v of s) max = Math.max(max, v);
    }
    series.forEach((s, idx) => {
      if (s.length < 2) return;
      ctx.beginPath();
      for (let i = 0; i < s.length; i++) {
        const x = (i / (s.length - 1)) * w;
        const y = h - (clamp(s[i], 0, max) / max) * (h - 2) - 1;
        if (i) ctx.lineTo(x, y);
        else ctx.moveTo(x, y);
      }
      ctx.strokeStyle = colors[idx] || colors[0];
      ctx.lineWidth = 1.5;
      ctx.stroke();
    });
  }

  function card(key, title, html) {
    const sec = document.createElement('section');
    sec.className = 'card';
    sec.dataset.panel = key;
    const head = document.createElement('div');
    head.className = 'card-head';
    const h2 = document.createElement('h2');
    h2.textContent = title;
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'card-close';
    close.setAttribute('aria-label', 'Hide ' + title + ' panel');
    close.title = 'Hide panel';
    close.textContent = '×';
    close.addEventListener('click', () => {
      hidden.add(key);
      persistHidden();
      buildCards(state.cfg && state.cfg.panels);
    });
    head.append(h2, close);
    sec.appendChild(head);
    sec.insertAdjacentHTML('beforeend', html);
    grid.appendChild(sec);
    return sec;
  }

  const ring = (id) =>
    '<svg class="ring" viewBox="0 0 36 36">' +
    '<circle class="ring-bg" cx="18" cy="18" r="15.9155"/>' +
    '<circle id="' + id + '" class="ring-fg ok" cx="18" cy="18" r="15.9155" pathLength="100" stroke-dasharray="0 100"/>' +
    '</svg>';

  function setRing(id, pct) {
    const c = $(id);
    if (!c) return;
    const v = clamp(Number(pct) || 0, 0, 100);
    c.setAttribute('stroke-dasharray', v.toFixed(1) + ' 100');
    c.setAttribute('class', 'ring-fg ' + level(v));
  }

  function addPanelCard(p) {
    const sec = document.createElement('section');
    sec.className = 'card add';
    const toggle = document.createElement('button');
    toggle.type = 'button';
    toggle.className = 'add-toggle';
    toggle.setAttribute('aria-expanded', 'false');
    toggle.setAttribute('aria-label', 'Add a panel');
    toggle.textContent = '+';
    const hint = document.createElement('div');
    hint.className = 'add-hint sub';
    hint.textContent = 'add panel';
    const chooser = document.createElement('div');
    chooser.className = 'add-chooser';
    chooser.hidden = true;

    const avail = Object.keys(PANEL_LABELS).filter((k) => p[k] && hidden.has(k));
    if (!avail.length) {
      const empty = document.createElement('div');
      empty.className = 'sub';
      empty.textContent = 'all panels are shown';
      chooser.appendChild(empty);
    } else {
      for (const k of avail) {
        const chip = document.createElement('button');
        chip.type = 'button';
        chip.className = 'add-chip';
        chip.textContent = '+ ' + PANEL_LABELS[k];
        chip.addEventListener('click', () => {
          hidden.delete(k);
          persistHidden();
          buildCards(state.cfg && state.cfg.panels);
        });
        chooser.appendChild(chip);
      }
    }

    toggle.addEventListener('click', () => {
      chooser.hidden = !chooser.hidden;
      toggle.setAttribute('aria-expanded', String(!chooser.hidden));
      sec.classList.toggle('open', !chooser.hidden);
    });
    sec.append(toggle, hint, chooser);
    grid.appendChild(sec);
  }

  function buildCards(p) {
    p = p || {};
    grid.replaceChildren();
    state.refs = {};
    state.netRows.clear();

    if (p.cpu && !hidden.has('cpu')) {
      card('cpu', 'CPU',
        '<div class="headline"><span id="cpuTotal" class="big">—</span><span class="unit">%</span></div>' +
        '<canvas id="cpuSpark" class="spark"></canvas>' +
        '<div id="cpuCores" class="cores"></div>' +
        '<div id="cpuMeta" class="sub">—</div>');
      state.refs.cpu = true;
    }
    if (p.memory && !hidden.has('memory')) {
      card('memory', 'Memory',
        '<div class="ringrow">' + ring('memRing') +
        '<div><div id="memPct" class="big">—</div><div id="memMeta" class="sub">—</div></div></div>');
      state.refs.mem = true;
    }
    if (p.disk && !hidden.has('disk')) {
      card('disk', 'Disks',
        '<div class="rates"><span>read <b id="diskR">—</b></span><span>write <b id="diskW">—</b></span></div>' +
        '<canvas id="diskSpark" class="spark"></canvas>' +
        '<div id="disks" class="vols"></div>');
      state.refs.disk = true;
    }
    if (p.network && !hidden.has('network')) {
      card('network', 'Network', '<div id="netList" class="netlist"><div class="sub" id="netEmpty">waiting for data…</div></div>');
      state.refs.net = true;
    }
    if (p.gpu && !hidden.has('gpu')) {
      card('gpu', 'GPU',
        '<div class="ringrow">' + ring('gpuRing') +
        '<div><div id="gpuUtil" class="big">—</div><div id="gpuName" class="sub">—</div></div></div>' +
        '<canvas id="gpuSpark" class="spark"></canvas>' +
        '<div id="gpuMeta" class="kv">—</div>');
      state.refs.gpu = true;
    }
    if (p.processes && !hidden.has('processes')) {
      card('processes', 'Processes',
        '<table class="table"><thead><tr><th>process</th><th>cpu</th><th>mem</th></tr></thead>' +
        '<tbody id="procRows"><tr><td colspan="3" class="sub">warming up…</td></tr></tbody></table>');
      state.refs.procs = true;
    }
    if (p.sensors && !hidden.has('sensors')) {
      card('sensors', 'Sensors',
        '<div class="two"><div><h3>temperatures</h3><div id="sensorTemps" class="list sub">unavailable</div></div>' +
        '<div><h3>fans</h3><div id="sensorFans" class="list sub">unavailable</div></div></div>');
      state.refs.sensors = true;
    }
    if (p.battery && !hidden.has('battery')) {
      card('battery', 'Battery',
        '<div class="ringrow">' + ring('battRing') +
        '<div><div id="battPct" class="big">—</div><div id="battState" class="sub">—</div></div></div>');
      state.refs.battery = true;
    }
    if (p.clock && !hidden.has('clock')) {
      card('clock', 'Clock',
        '<div id="clockBig" class="big clock">—</div>' +
        '<div id="clockDate" class="sub">—</div>' +
        '<div id="clockUp" class="sub"></div>');
      state.refs.clock = true;
    }

    addPanelCard(p);
  }

  function renderCPU(c) {
    push(state.hist.cpu, c.total);
    const total = Number(c.total) || 0;
    const el = $('cpuTotal');
    el.textContent = total.toFixed(1);
    el.className = 'big ' + level(total);
    drawSpark($('cpuSpark'), [state.hist.cpu], [cssVar('--accent')], 100);

    const cores = $('cpuCores');
    const list = c.per_core || [];
    if (cores.children.length !== list.length) {
      cores.replaceChildren();
      for (let i = 0; i < list.length; i++) {
        const d = document.createElement('div');
        d.className = 'core';
        d.appendChild(document.createElement('i'));
        cores.appendChild(d);
      }
    }
    for (let i = 0; i < list.length; i++) {
      const v = Number(list[i]) || 0;
      const cell = cores.children[i];
      const fill = cell && cell.firstChild;
      if (!fill) continue;
      fill.style.height = clamp(v, 2, 100).toFixed(0) + '%';
      fill.className = 'fill ' + level(v);
      cell.title = 'core ' + i + ': ' + v.toFixed(0) + '%';
    }
    $('cpuMeta').textContent = (c.cores || list.length) + ' cores · ' + Math.round(c.mhz || 0) + ' MHz';
  }

  function renderMem(m) {
    push(state.hist.mem, m.used_pct);
    setRing('memRing', m.used_pct);
    $('memPct').textContent = Math.round(m.used_pct || 0) + '%';
    $('memMeta').textContent = fmtBytes(m.used) + ' / ' + fmtBytes(m.total) + ' · swap ' + fmtBytes(m.swap_used);
  }

  function renderDisk(d) {
    push(state.hist.diskR, d.read_bps);
    push(state.hist.diskW, d.write_bps);
    $('diskR').textContent = fmtRate(d.read_bps);
    $('diskW').textContent = fmtRate(d.write_bps);
    drawSpark($('diskSpark'), [state.hist.diskR, state.hist.diskW], [cssVar('--accent'), cssVar('--accent-2')]);

    const vols = $('disks');
    vols.replaceChildren();
    for (const v of d.volumes || []) {
      const row = document.createElement('div');
      row.className = 'vol';
      const top = document.createElement('div');
      top.className = 'vol-top';
      const name = document.createElement('span');
      name.textContent = v.mount;
      const free = document.createElement('span');
      free.className = 'sub';
      free.textContent = fmtBytes(v.free) + ' free';
      top.append(name, free);
      const bar = document.createElement('div');
      bar.className = 'bar';
      const fill = document.createElement('i');
      const pct = Number(v.used_pct) || 0;
      fill.style.width = clamp(pct, 0, 100) + '%';
      fill.className = level(pct);
      bar.appendChild(fill);
      row.append(top, bar);
      vols.appendChild(row);
    }
  }

  function ensureNetRow(name) {
    let row = state.netRows.get(name);
    if (row) return row;
    const wrap = document.createElement('div');
    wrap.className = 'net-row';
    const label = document.createElement('div');
    label.className = 'net-name';
    label.textContent = name;
    label.title = name;
    const rates = document.createElement('div');
    rates.className = 'net-rates';
    const down = document.createElement('span');
    down.className = 'down';
    down.textContent = '↓ —';
    const up = document.createElement('span');
    up.className = 'up';
    up.textContent = '↑ —';
    rates.append(down, up);
    const canvas = document.createElement('canvas');
    canvas.className = 'spark net-spark';
    wrap.append(label, rates, canvas);
    const empty = $('netEmpty');
    if (empty) empty.hidden = true;
    $('netList').appendChild(wrap);
    row = { rx: [], tx: [], down, up, canvas };
    state.netRows.set(name, row);
    return row;
  }

  function renderNet(n) {
    for (const i of n.interfaces || []) {
      const row = ensureNetRow(i.name);
      push(row.rx, i.rx_bps);
      push(row.tx, i.tx_bps);
      row.down.textContent = '↓ ' + fmtRate(i.rx_bps);
      row.up.textContent = '↑ ' + fmtRate(i.tx_bps);
      drawSpark(row.canvas, [row.rx, row.tx], [cssVar('--net-down'), cssVar('--net-up')]);
    }
  }

  function renderGPU(g) {
    if (!g) {
      $('gpuName').textContent = 'unavailable';
      return;
    }
    push(state.hist.gpu, g.util);
    setRing('gpuRing', g.util);
    $('gpuUtil').textContent = Math.round(g.util || 0) + '%';
    $('gpuName').textContent = g.name || 'GPU';
    drawSpark($('gpuSpark'), [state.hist.gpu], [cssVar('--ok')], 100);
    const vram = g.vram_total_mb
      ? 'VRAM ' + fmtBytes(g.vram_used_mb * 1048576) + ' / ' + fmtBytes(g.vram_total_mb * 1048576)
      : '';
    $('gpuMeta').textContent = [
      vram,
      Math.round(g.temp_c || 0) + ' °C',
      Math.round(g.power_w || 0) + ' W',
      'fan ' + Math.round(g.fan_pct || 0) + '%',
      Math.round(g.core_mhz || 0) + '/' + Math.round(g.mem_mhz || 0) + ' MHz',
    ].filter(Boolean).join(' · ');
  }

  function renderProcs(list) {
    const body = $('procRows');
    body.replaceChildren();
    if (!list || !list.length) {
      const tr = document.createElement('tr');
      const td = document.createElement('td');
      td.colSpan = 3;
      td.className = 'sub';
      td.textContent = 'warming up…';
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    for (const p of list) {
      const tr = document.createElement('tr');
      const name = document.createElement('td');
      name.textContent = p.name;
      name.title = 'pid ' + p.pid;
      const cpu = document.createElement('td');
      cpu.textContent = fmtPct(p.cpu);
      cpu.className = level(clamp(p.cpu || 0, 0, 100));
      const mem = document.createElement('td');
      mem.textContent = fmtBytes(p.rss);
      tr.append(name, cpu, mem);
      body.appendChild(tr);
    }
  }

  function renderSensors(s) {
    const temps = $('sensorTemps');
    const fans = $('sensorFans');
    temps.replaceChildren();
    fans.replaceChildren();
    const tlist = (s && s.temps) || [];
    const flist = (s && s.fans) || [];
    if (!tlist.length) {
      temps.className = 'list sub';
      temps.textContent = 'unavailable';
    } else {
      temps.className = 'list';
      for (const t of tlist) {
        const row = document.createElement('div');
        row.className = 'sensor';
        const label = document.createElement('span');
        label.textContent = t.label;
        const value = document.createElement('b');
        value.textContent = Math.round(t.c) + ' °C';
        row.append(label, value);
        temps.appendChild(row);
      }
    }
    if (!flist.length) {
      fans.className = 'list sub';
      fans.textContent = 'unavailable';
    } else {
      fans.className = 'list';
      for (const f of flist) {
        const row = document.createElement('div');
        row.className = 'sensor';
        const label = document.createElement('span');
        label.textContent = f.label;
        const value = document.createElement('b');
        value.textContent = Math.round(f.rpm) + ' RPM';
        row.append(label, value);
        fans.appendChild(row);
      }
    }
  }

  function renderBattery(b) {
    if (!b) {
      setRing('battRing', 0);
      $('battPct').textContent = '—';
      $('battState').textContent = 'no battery';
      return;
    }
    setRing('battRing', b.pct);
    $('battPct').textContent = b.pct + '%';
    $('battState').textContent = b.state + (b.ac ? ' · AC' : '');
  }

  function applySample(s) {
    if (!s) return;
    if (s.host) {
      const host = $('host');
      if (host) {
        host.textContent = s.host.name || '—';
        host.title = s.host.os || '';
      }
      if (Number.isFinite(s.host.uptime_s)) {
        state.uptime = { seconds: s.host.uptime_s, at: Date.now() };
      }
    }
    if (s.cpu && state.refs.cpu) renderCPU(s.cpu);
    if (s.mem && state.refs.mem) renderMem(s.mem);
    if (s.disk && state.refs.disk) renderDisk(s.disk);
    if (s.net && state.refs.net) renderNet(s.net);
    if (state.refs.gpu) renderGPU(s.gpu);
    if (s.procs && state.refs.procs) renderProcs(s.procs);
    if (s.sensors && state.refs.sensors) renderSensors(s.sensors);
    if (state.refs.battery) renderBattery(s.battery);
    state.lastTick = Date.now();
    setState('live');
  }

  function setState(text) {
    const badge = $('state');
    if (!badge) return;
    badge.textContent = text;
    let cls = 'badge';
    if (text === 'live') cls += ' ok';
    else if (text === 'reconnecting') cls += ' warn';
    else if (text === 'stale' || text === 'offline') cls += ' crit';
    badge.className = cls;
  }

  function uptimeText() {
    if (!state.uptime) return '';
    const sec = state.uptime.seconds + (Date.now() - state.uptime.at) / 1000;
    return 'up ' + fmtUptime(sec);
  }

  function tickClock() {
    const now = new Date();
    const clock = $('clock');
    if (clock) clock.textContent = now.toLocaleTimeString();
    if (state.refs.clock) {
      const big = $('clockBig');
      if (big) big.textContent = now.toLocaleTimeString([], { hour12: false });
      const date = $('clockDate');
      if (date) {
        date.textContent = now.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
      }
      const up = $('clockUp');
      if (up) up.textContent = uptimeText();
    }
    const headerUp = $('uptime');
    if (headerUp) headerUp.textContent = uptimeText();
    if (!state.paused && state.es && state.lastTick && Date.now() - state.lastTick > (state.cfg ? state.cfg.interval_ms : 1000) * 3) {
      setState('stale');
    }
  }

  function connect() {
    if (state.es) state.es.close();
    const es = new EventSource('/events');
    state.es = es;
    setState('connecting');

    es.addEventListener('hello', (ev) => {
      const msg = JSON.parse(ev.data);
      (msg.samples || []).forEach(applySample);
      setState('live');
    });
    es.addEventListener('tick', (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.sample) applySample(msg.sample);
    });
    es.onerror = () => {
      if (state.paused) return;
      setState(es.readyState === 2 ? 'offline' : 'reconnecting');
    };
  }

  async function boot() {
    try {
      const res = await fetch('/api/config', { credentials: 'same-origin' });
      if (res.status === 401) {
        $('login').hidden = false;
        setState('locked');
        return;
      }
      if (!res.ok) throw new Error('config ' + res.status);
      state.cfg = await res.json();
      buildCards(state.cfg.panels || {});
      connect();
      tickClock();
      setInterval(tickClock, 1000);
    } catch (err) {
      const login = $('login');
      login.hidden = false;
      const p = login.querySelector('p');
      if (p) p.textContent = 'Cannot reach webtop: ' + err.message;
      setState('offline');
    }
  }

  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      state.paused = true;
      if (state.es) state.es.close();
      state.es = null;
      setState('paused');
    } else {
      state.paused = false;
      if (state.cfg) connect();
    }
  });

  initTheme();
  boot();
})();
