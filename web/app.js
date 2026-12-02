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
    // Host clock: skew is host minus browser wall clock in ms (max of recent
    // ticks, since network delay only ever makes it look smaller); offset is
    // the host's UTC offset in seconds.
    hostClock: null,
    skews: [],
    hist: { cpu: [], mem: [], diskR: [], diskW: [], gpu: [], vram: [], power: [] },
    // Every NVIDIA GPU in the latest sample, ordered by index.
    gpuList: [],
    netRows: new Map(),
    // Interface byte counters when this page first saw each adapter, for
    // "this session" totals. Survives card rebuilds, not page reloads.
    netSession: new Map(),
    built: new Set(),
    last: {},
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

  const store = {
    get(k) {
      try { return localStorage.getItem(k); } catch (e) { return null; }
    },
    set(k, v) {
      try { localStorage.setItem(k, v); } catch (e) {}
    },
    del(k) {
      try { localStorage.removeItem(k); } catch (e) {}
    },
  };

  /* ---------- theme ---------- */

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
        const o = document.createElement('option');
        o.value = t.id;
        o.textContent = t.name;
        og.appendChild(o);
      }
      sel.addEventListener('change', () => applyTheme(sel.value));
    }
    const btn = $('themeToggle');
    if (btn) btn.addEventListener('click', () => applyTheme(currentTheme().dark ? 'daylight' : lastDark));
    applyTheme(theme);
  }

  /* ---------- formatting ---------- */

  const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const clamp = (n, lo, hi) => Math.max(lo, Math.min(hi, n));
  const fmtInt = (n) => Math.round(num(n)).toLocaleString();
  const level = (p) => (p >= 90 ? 'crit' : p >= 70 ? 'warn' : 'ok');
  const fmtPct = (n) => (Number.isFinite(n) ? n.toFixed(1) + '%' : '—');
  const num = (n) => Number(n) || 0;

  function fmtBytes(n) {
    n = num(n);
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

  function fmtDuration(sec) {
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
    if (!canvas || canvas.closest('[hidden]')) return;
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

  const ring = (id) =>
    '<svg class="ring" viewBox="0 0 36 36">' +
    '<circle class="ring-bg" cx="18" cy="18" r="15.9155"/>' +
    '<circle id="' + id + '" class="ring-fg ok" cx="18" cy="18" r="15.9155" pathLength="100" stroke-dasharray="0 100"/>' +
    '</svg>';

  function setRing(id, pct) {
    const c = $(id);
    if (!c) return;
    const v = clamp(num(pct), 0, 100);
    c.setAttribute('stroke-dasharray', v.toFixed(1) + ' 100');
    c.setAttribute('class', 'ring-fg ' + level(v));
  }

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }

  // kv keeps one labelled row per id inside container, creating it on first
  // use. A row tied to an option is hidden while that option is off; a row
  // with an empty value is hidden too, so platform-specific fields vanish.
  function kv(container, panel, id, label, value, optId) {
    if (!container) return;
    if (!container._rows) container._rows = new Map();
    let row = container._rows.get(id);
    if (!row) {
      row = el('div', 'kvr');
      row.append(el('span', '', label), el('b'));
      if (optId) row.dataset.opt = optId;
      container._rows.set(id, row);
      container.appendChild(row);
    } else if (row.firstChild.textContent !== label) {
      row.firstChild.textContent = label;
    }
    const empty = value === '' || value === null || value === undefined;
    row.lastChild.textContent = empty ? '' : value;
    row.dataset.empty = empty ? '1' : '';
    row.hidden = empty || (optId ? !opt(panel, optId) : false);
  }

  /* ---------- layout preferences (localStorage only) ---------- */

  // ?kiosk=1: a display-only wall view with no card tools, no add card and
  // no dragging. The saved layout still applies.
  const KIOSK = (() => {
    try {
      const v = new URLSearchParams(location.search).get('kiosk');
      return v !== null && v !== '0' && v !== 'false';
    } catch (e) {
      return false;
    }
  })();

  const COMMON_OPTS = [{ id: 'wide', label: 'Double width', def: false }];

  let layout = { order: [], opts: {} };
  try {
    const saved = JSON.parse(store.get('webtop.layout') || '{}');
    if (saved && typeof saved === 'object') {
      if (Array.isArray(saved.order)) layout.order = saved.order.filter((k) => typeof k === 'string');
      if (saved.opts && typeof saved.opts === 'object') layout.opts = saved.opts;
    }
  } catch (e) {}
  const persistLayout = () => store.set('webtop.layout', JSON.stringify(layout));

  let hidden = new Set();
  try {
    const saved = JSON.parse(store.get('webtop.hidden') || '[]');
    if (Array.isArray(saved)) hidden = new Set(saved.filter((k) => typeof k === 'string'));
  } catch (e) {}
  const persistHidden = () => store.set('webtop.hidden', JSON.stringify([...hidden]));

  function optDefs(key) {
    return (PANELS[key].opts || []).concat(COMMON_OPTS);
  }

  function opt(key, id) {
    const saved = layout.opts[key];
    if (saved && Object.prototype.hasOwnProperty.call(saved, id)) return saved[id];
    const def = optDefs(key).find((o) => o.id === id);
    return def ? def.def : undefined;
  }

  function setOpt(key, id, value) {
    if (!layout.opts[key] || typeof layout.opts[key] !== 'object') layout.opts[key] = {};
    layout.opts[key][id] = value;
    persistLayout();
  }

  function panelOrder() {
    const known = Object.keys(PANELS);
    const seen = new Set();
    const out = [];
    for (const k of layout.order) {
      if (known.includes(k) && !seen.has(k)) {
        out.push(k);
        seen.add(k);
      }
    }
    for (const k of known) if (!seen.has(k)) out.push(k);
    return out;
  }

  // saveOrderFromDOM writes the visible cards' order back into the stored
  // order, leaving hidden panels in the slots they already had.
  function saveOrderFromDOM() {
    const visible = [...grid.querySelectorAll('.card[data-panel]')].map((c) => c.dataset.panel);
    const set = new Set(visible);
    const order = panelOrder();
    let j = 0;
    layout.order = order.map((k) => (set.has(k) ? visible[j++] : k));
    persistLayout();
  }

  /* ---------- panels ---------- */

  const SENSOR_KINDS = [
    ['temperature', 'Temperatures', true],
    ['fan', 'Fans', true],
    ['power', 'Power', true],
    ['load', 'Loads', false],
    ['clock', 'Clocks', false],
    ['voltage', 'Voltages', false],
    ['control', 'Fan control', false],
    ['data', 'Data & throughput', false],
    ['other', 'Everything else', false],
  ];
  const KNOWN_KINDS = new Set(['temperature', 'fan', 'power', 'load', 'clock', 'voltage', 'control', 'data', 'smalldata', 'throughput']);
  const kindGroup = (k) => (k === 'smalldata' || k === 'throughput' ? 'data' : KNOWN_KINDS.has(k) ? k : 'other');

  function fmtReading(r) {
    const v = num(r.v);
    let s;
    switch (r.kind) {
      case 'voltage': s = v.toFixed(3); break;
      case 'fan': case 'clock': s = Math.round(v).toString(); break;
      case 'temperature': case 'load': case 'control': case 'power': case 'level': s = v.toFixed(1); break;
      case 'data':
        if (r.unit === 'GB' && v >= 1000) return (v / 1000).toFixed(2) + ' TB';
        s = Math.abs(v) >= 100 ? Math.round(v).toString() : v.toFixed(2);
        break;
      default: s = Math.abs(v) >= 100 ? Math.round(v).toString() : v.toFixed(2);
    }
    return r.unit ? s + ' ' + r.unit : s;
  }

  const fmtMS = (v) => {
    v = num(v);
    return (v >= 10 ? v.toFixed(0) : v >= 1 ? v.toFixed(1) : v.toFixed(2)) + ' ms';
  };

  // windowLabel names the span n samples cover at the configured interval.
  function windowLabel(n) {
    const secs = Math.round((n * ((state.cfg && state.cfg.interval_ms) || 1000)) / 1000);
    return 'last ' + (secs >= 120 ? Math.round(secs / 60) + 'm' : secs + 's');
  }

  // statLine summarises each series over the graph window; fmts[i] formats
  // series i. Reads "last 5m · min … · avg … · peak …".
  function statLine(id, series, fmts) {
    const node = $(id);
    if (!node || node.hidden) return;
    const n = series[0] ? series[0].length : 0;
    if (n < 2) {
      node.textContent = '';
      return;
    }
    const parts = { min: [], avg: [], peak: [] };
    series.forEach((arr, i) => {
      let mn = Infinity;
      let mx = -Infinity;
      let sum = 0;
      for (const v of arr) {
        if (v < mn) mn = v;
        if (v > mx) mx = v;
        sum += v;
      }
      const f = fmts[i] || fmts[0];
      parts.min.push(f(mn));
      parts.avg.push(f(sum / arr.length));
      parts.peak.push(f(mx));
    });
    // Two series (read/write) do not fit min/avg/peak on one line, so the
    // line shows peaks and the tooltip carries the averages.
    if (series.length === 1) {
      node.textContent = windowLabel(n) + ' · min ' + parts.min[0] + ' · avg ' + parts.avg[0] + ' · peak ' + parts.peak[0];
      node.title = '';
    } else {
      node.textContent = windowLabel(n) + ' · peak ' + parts.peak.join(' · ');
      node.title = 'average ' + parts.avg.join(' · ');
    }
  }

  /* LibreHardwareMonitor lookups. Sensor data arrives every 5 s and is kept
     in state.last.sensors; these read whatever was seen last. */

  function lhmDevices(pred) {
    const s = state.last.sensors;
    return ((s && s.hardware) || []).filter((d) => pred(d.type || '', d));
  }

  function lhmFind(dev, kind, re) {
    if (!dev) return null;
    return (dev.readings || []).find((r) => r.kind === kind && re.test(r.label)) || null;
  }

  const fmtR = (r) => (r ? fmtReading(r) : '');

  function pickGPU(list) {
    list = list || state.gpuList;
    if (!list.length) return undefined;
    const want = opt('gpu', 'index');
    return list.find((g) => g.index === want) || list[0];
  }

  // lhmGPUDevice finds the LHM device for a GPU: the n-th NVIDIA device
  // for nvidia-smi index n, otherwise the first GPU device of any vendor.
  function lhmGPUDevice(g) {
    if (g && !g.via) {
      const nv = lhmDevices((t) => t === 'gpu-nvidia');
      // Only trust a positional match; never show another GPU's readings.
      return nv[g.index] || null;
    }
    return lhmDevices((t) => t.startsWith('gpu'))[0] || null;
  }

  // lhmGPU builds a GPU-card object from LHM when nvidia-smi gave nothing.
  function lhmGPU() {
    const dev = lhmDevices((t) => t.startsWith('gpu'))[0];
    if (!dev) return null;
    const load = lhmFind(dev, 'load', /gpu core|d3d 3d|^core/i) || lhmFind(dev, 'load', /./);
    const used = lhmFind(dev, 'smalldata', /memory used|d3d dedicated memory used/i);
    const total = lhmFind(dev, 'smalldata', /memory total/i);
    const temp = lhmFind(dev, 'temperature', /core|gpu/i) || lhmFind(dev, 'temperature', /./);
    const power = lhmFind(dev, 'power', /package|core|total|gpu/i) || lhmFind(dev, 'power', /./);
    const core = lhmFind(dev, 'clock', /core/i);
    const mem = lhmFind(dev, 'clock', /memory/i);
    return {
      via: 'lhm',
      index: 0,
      name: dev.name,
      util: load ? load.v : 0,
      vram_used_mb: used ? used.v : 0,
      vram_total_mb: total ? total.v : 0,
      temp_c: temp ? temp.v : 0,
      power_w: power ? power.v : 0,
      core_mhz: core ? core.v : 0,
      mem_mhz: mem ? mem.v : 0,
    };
  }

  function renderCPUSensors() {
    const box = $('cpuLHM');
    if (!box) return;
    const dev = lhmDevices((t) => /cpu$/.test(t))[0];
    const temp = lhmFind(dev, 'temperature', /package|tctl|tdie/i) || lhmFind(dev, 'temperature', /./);
    const power = lhmFind(dev, 'power', /package/i) || lhmFind(dev, 'power', /./);
    const volt = lhmFind(dev, 'voltage', /core|vid|svi/i);
    const clocks = dev ? (dev.readings || []).filter((r) => r.kind === 'clock' && /core #?\d/i.test(r.label)) : [];
    let clock = '';
    if (clocks.length) {
      const vals = clocks.map((r) => num(r.v));
      const avg = vals.reduce((a, b) => a + b, 0) / vals.length;
      clock = (avg / 1000).toFixed(2) + ' GHz avg · ' + (Math.max(...vals) / 1000).toFixed(2) + ' max';
    }
    kv(box, 'cpu', 'temp', 'Temperature', fmtR(temp), 'lhm');
    kv(box, 'cpu', 'power', 'Package power', fmtR(power), 'lhm');
    kv(box, 'cpu', 'clock', 'Core clocks', clock, 'lhm');
    kv(box, 'cpu', 'volt', 'Core voltage', fmtR(volt), 'lhm');
  }

  function renderDrives() {
    const box = $('diskDrives');
    if (!box) return;
    const drives = lhmDevices((t) => t === 'nvme' || t === 'hdd' || t === 'ssd' || t === 'storage');
    box.dataset.empty = drives.length ? '' : '1';
    box.hidden = !drives.length || !opt('disk', 'lhm');
    drives.forEach((d, i) => {
      const temp = lhmFind(d, 'temperature', /composite|temperature|^temp/i) || lhmFind(d, 'temperature', /./);
      const used = lhmFind(d, 'level', /percentage used/i);
      const life = lhmFind(d, 'level', /remaining life|life/i);
      const written = lhmFind(d, 'data', /data written|host writes|total.*writ/i);
      const parts = [fmtR(temp)];
      if (life) parts.push(Math.round(num(life.v)) + '% life left');
      else if (used) parts.push(Math.round(num(used.v)) + '% worn');
      if (written) parts.push(fmtR(written) + ' written');
      kv(box, 'disk', 'drv' + i, d.name, parts.filter(Boolean).join(' · '));
    });
  }

  // powerSummary totals CPU package and NVIDIA GPU power. Other GPUs (often
  // integrated, so already inside the CPU package) are listed but not added.
  function powerSummary() {
    const out = { parts: [], total: 0, battery: null };
    const cpu = lhmDevices((t) => /cpu$/.test(t))[0];
    const cpuP = lhmFind(cpu, 'power', /package/i) || lhmFind(cpu, 'power', /./);
    if (cpuP) out.parts.push({ label: 'CPU package', value: num(cpuP.v), inTotal: true });
    if (state.gpuList.length) {
      for (const g of state.gpuList) {
        if (g.power_w) {
          out.parts.push({ label: state.gpuList.length > 1 ? 'GPU ' + g.index : 'GPU', value: num(g.power_w), inTotal: true });
        }
      }
    }
    for (const d of lhmDevices((t) => t.startsWith('gpu'))) {
      if (d.type === 'gpu-nvidia' && state.gpuList.length) continue;
      const r = lhmFind(d, 'power', /package|board|total|gpu power|core/i) || lhmFind(d, 'power', /./);
      if (r) out.parts.push({ label: d.name, value: num(r.v), inTotal: d.type === 'gpu-nvidia' });
    }
    for (const d of lhmDevices((t) => t === 'psu')) {
      const r = lhmFind(d, 'power', /total|output/i) || lhmFind(d, 'power', /./);
      if (r) out.parts.push({ label: d.name + ' (PSU)', value: num(r.v), inTotal: false });
    }
    const batt = lhmDevices((t) => t === 'battery')[0];
    const rate = lhmFind(batt, 'power', /charge|discharge|rate/i);
    if (rate) out.battery = { ...rate, label: rate.label.toLowerCase() };
    out.total = out.parts.filter((x) => x.inTotal).reduce((a, x) => a + x.value, 0);
    return out;
  }

  const CPU_SCALE_OPT = {
    id: 'cpuScale', label: 'Process CPU as', type: 'select', def: 'machine',
    choices: [['machine', '% of whole machine'], ['core', '% of one core']],
  };

  // Process CPU arrives as percent of one logical core; dividing by the
  // thread count gives Task Manager's "% of the whole machine" view.
  function cpuScale(key) {
    if (opt(key, 'cpuScale') !== 'machine') return 1;
    const c = state.last.cpu;
    const y = state.last.system;
    return Math.max(1, num((c && c.cores) || (y && y.logical_cores) || 1));
  }

  // procList picks one of the four ranked lists. Older servers sent a plain
  // array sorted by CPU, which is used as-is.
  function procList(pl, group, sort) {
    if (!pl) return [];
    if (Array.isArray(pl)) return pl;
    const key = (group ? 'apps_' : 'by_') + (sort === 'mem' ? 'mem' : 'cpu');
    return pl[key] || [];
  }

  function renderTopApps(key) {
    if (!state.built.has(key)) return;
    const box = $(key === 'cpu' ? 'cpuTop' : 'memTop');
    const isCPU = key === 'cpu';
    const list = procList(state.last.processes, true, isCPU ? 'cpu' : 'mem').slice(0, 3);
    box.dataset.empty = list.length ? '' : '1';
    box.hidden = !list.length || !opt(key, 'topapps');
    const scale = cpuScale(key);
    for (let i = 0; i < 3; i++) {
      const p = list[i];
      const label = p ? p.name + (p.count > 1 ? ' ×' + p.count : '') : '';
      const value = !p ? '' : isCPU ? fmtPct(num(p.cpu) / scale) : fmtBytes(p.rss);
      kv(box, key, 'top' + i, label, value);
    }
  }

  const PANELS = {
    cpu: {
      title: 'CPU',
      opts: [
        { id: 'spark', label: 'History graph', def: true },
        { id: 'stats', label: 'Min / avg / peak of the graph', def: true },
        { id: 'cores', label: 'Per-core bars', def: true },
        { id: 'split', label: 'User / system split', def: true },
        { id: 'model', label: 'CPU model', def: true },
        { id: 'counts', label: 'Processes, threads, handles (Windows)', def: true },
        { id: 'topapps', label: 'Top apps (needs processes on host)', def: true },
        CPU_SCALE_OPT,
        { id: 'lhm', label: 'Extra readings from Sensors (LHM)', def: true },
        { id: 'alert', label: 'Flag in the tab title when critical', def: true },
      ],
      html:
        '<div class="headline"><span id="cpuTotal" class="big">—</span><span class="unit">%</span>' +
        '<span id="cpuSplit" class="split sub" data-opt="split"></span></div>' +
        '<canvas id="cpuSpark" class="spark" data-opt="spark"></canvas>' +
        '<div id="cpuStats" class="sub stats" data-opt="stats"></div>' +
        '<div id="cpuCores" class="cores" data-opt="cores"></div>' +
        '<div id="cpuModel" class="sub ellipsis" data-opt="model"></div>' +
        '<div id="cpuMeta" class="sub">—</div>' +
        '<div id="cpuKV" class="kvs"></div>' +
        '<div id="cpuLHM" class="kvs" data-opt="lhm"></div>' +
        '<div id="cpuTop" class="kvs top-apps" data-opt="topapps"></div>',
      data: (s) => s.cpu,
      render(c) {
        const total = num(c.total);
        const t = $('cpuTotal');
        t.textContent = total.toFixed(1);
        t.className = 'big ' + level(total);
        $('cpuSplit').textContent = 'user ' + num(c.user).toFixed(0) + '% · sys ' + num(c.system).toFixed(0) + '%' +
          (num(c.irq) >= 1 ? ' · irq ' + num(c.irq).toFixed(0) + '%' : '');
        drawSpark($('cpuSpark'), [state.hist.cpu], [cssVar('--accent')], 100);
        statLine('cpuStats', [state.hist.cpu], [(v) => v.toFixed(0) + '%']);

        const cores = $('cpuCores');
        const list = c.per_core || [];
        if (cores.children.length !== list.length) {
          cores.replaceChildren();
          for (let i = 0; i < list.length; i++) {
            const d = el('div', 'core');
            d.appendChild(document.createElement('i'));
            cores.appendChild(d);
          }
        }
        for (let i = 0; i < list.length; i++) {
          const v = num(list[i]);
          const cell = cores.children[i];
          const fill = cell && cell.firstChild;
          if (!fill) continue;
          fill.style.height = clamp(v, 2, 100).toFixed(0) + '%';
          fill.className = 'fill ' + level(v);
          cell.title = 'core ' + i + ': ' + v.toFixed(0) + '%';
        }
        const model = $('cpuModel');
        model.textContent = c.model || '';
        model.title = c.model || '';
        $('cpuMeta').textContent = (c.cores || list.length) + ' threads · ' + Math.round(num(c.mhz)) + ' MHz base';
        const cbox = $('cpuKV');
        kv(cbox, 'cpu', 'procs', 'Processes', c.processes ? fmtInt(c.processes) : '', 'counts');
        kv(cbox, 'cpu', 'threads', 'Threads', c.threads ? fmtInt(c.threads) : '', 'counts');
        kv(cbox, 'cpu', 'handles', 'Handles', c.handles ? fmtInt(c.handles) : '', 'counts');
        renderCPUSensors();
        renderTopApps('cpu');
      },
    },

    memory: {
      title: 'Memory',
      opts: [
        { id: 'spark', label: 'History graph', def: false },
        { id: 'stats', label: 'Min / avg / peak of the graph', def: false },
        { id: 'avail', label: 'Available', def: true },
        { id: 'swap', label: 'Swap / page file', def: true },
        { id: 'commit', label: 'Committed (Windows)', def: true },
        { id: 'cache', label: 'Cache and buffers (Linux)', def: false },
        { id: 'composition', label: 'Commit peak, system cache, kernel pools (Windows)', def: true },
        { id: 'topapps', label: 'Top apps (needs processes on host)', def: true },
        { id: 'alert', label: 'Flag in the tab title when critical', def: true },
      ],
      html:
        '<div class="ringrow">' + ring('memRing') +
        '<div><div id="memPct" class="big">—</div><div id="memMeta" class="sub">—</div></div></div>' +
        '<canvas id="memSpark" class="spark" data-opt="spark"></canvas>' +
        '<div id="memStats" class="sub stats" data-opt="stats"></div>' +
        '<div id="memKV" class="kvs"></div>' +
        '<div id="memTop" class="kvs top-apps" data-opt="topapps"></div>',
      data: (s) => s.mem,
      render(m) {
        setRing('memRing', m.used_pct);
        $('memPct').textContent = Math.round(num(m.used_pct)) + '%';
        $('memMeta').textContent = fmtBytes(m.used) + ' / ' + fmtBytes(m.total);
        drawSpark($('memSpark'), [state.hist.mem], [cssVar('--accent-2')], 100);
        statLine('memStats', [state.hist.mem], [(v) => v.toFixed(0) + '%']);
        const box = $('memKV');
        kv(box, 'memory', 'avail', 'Available', fmtBytes(m.available), 'avail');
        kv(box, 'memory', 'swap', 'Swap',
          m.swap_total ? fmtBytes(m.swap_used) + ' / ' + fmtBytes(m.swap_total) + ' (' + Math.round(num(m.swap_pct)) + '%)' : '', 'swap');
        kv(box, 'memory', 'commit', 'Committed',
          m.commit_limit ? fmtBytes(m.commit_total) + ' / ' + fmtBytes(m.commit_limit) : '', 'commit');
        kv(box, 'memory', 'cached', 'Cached', m.cached ? fmtBytes(m.cached) : '', 'cache');
        kv(box, 'memory', 'buffers', 'Buffers', m.buffers ? fmtBytes(m.buffers) : '', 'cache');
        kv(box, 'memory', 'commitPeak', 'Commit peak', m.commit_peak ? fmtBytes(m.commit_peak) : '', 'composition');
        kv(box, 'memory', 'sysCache', 'System cache', m.system_cache ? fmtBytes(m.system_cache) : '', 'composition');
        kv(box, 'memory', 'paged', 'Paged pool', m.kernel_paged ? fmtBytes(m.kernel_paged) : '', 'composition');
        kv(box, 'memory', 'nonpaged', 'Non-paged pool', m.kernel_nonpaged ? fmtBytes(m.kernel_nonpaged) : '', 'composition');
        renderTopApps('memory');
      },
    },

    disk: {
      title: 'Disks',
      opts: [
        { id: 'spark', label: 'History graph', def: true },
        { id: 'stats', label: 'Min / avg / peak of the graph', def: true },
        { id: 'iops', label: 'Operations per second', def: true },
        { id: 'latency', label: 'Latency (ms per operation)', def: true },
        { id: 'volumes', label: 'Volumes', def: true },
        { id: 'alert', label: 'Flag in the tab title when a volume is 95% full', def: true },
        { id: 'volio', label: 'Per-volume activity', def: true },
        { id: 'fstype', label: 'File system and size', def: false },
        { id: 'totals', label: 'Totals since boot', def: false },
        { id: 'lhm', label: 'Drive temperature and wear (LHM)', def: true },
      ],
      html:
        '<div class="rates"><span>read <b id="diskR">—</b></span><span>write <b id="diskW">—</b></span></div>' +
        '<canvas id="diskSpark" class="spark" data-opt="spark"></canvas>' +
        '<div id="diskStats" class="sub stats" data-opt="stats"></div>' +
        '<div id="diskKV" class="kvs"></div>' +
        '<div id="diskTotals" class="sub" data-opt="totals"></div>' +
        '<div id="diskDrives" class="kvs labelled" data-label="drives" data-opt="lhm"></div>' +
        '<div id="disks" class="vols" data-opt="volumes"></div>',
      data: (s) => s.disk,
      render(d) {
        $('diskR').textContent = fmtRate(d.read_bps);
        $('diskW').textContent = fmtRate(d.write_bps);
        drawSpark($('diskSpark'), [state.hist.diskR, state.hist.diskW], [cssVar('--accent'), cssVar('--accent-2')]);
        statLine('diskStats', [state.hist.diskR, state.hist.diskW], [(v) => 'r ' + fmtRate(v), (v) => 'w ' + fmtRate(v)]);
        const dkv = $('diskKV');
        kv(dkv, 'disk', 'iops', 'Operations', d.read_iops !== undefined
          ? Math.round(num(d.read_iops)) + ' r/s · ' + Math.round(num(d.write_iops)) + ' w/s' : '', 'iops');
        kv(dkv, 'disk', 'lat', 'Latency', d.read_lat_ms !== undefined
          ? fmtMS(d.read_lat_ms) + ' read · ' + fmtMS(d.write_lat_ms) + ' write' : '', 'latency');
        renderDrives();
        $('diskTotals').textContent = 'since boot: read ' + fmtBytes(d.read_total) + ' · written ' + fmtBytes(d.write_total);

        const vols = $('disks');
        vols.replaceChildren();
        for (const v of d.volumes || []) {
          const row = el('div', 'vol');
          const top = el('div', 'vol-top');
          const name = el('span', '', v.mount);
          if (opt('disk', 'fstype') && v.fstype) name.appendChild(el('span', 'sub tag', v.fstype));
          const free = el('span', 'sub',
            fmtBytes(v.free) + ' free' + (opt('disk', 'fstype') ? ' of ' + fmtBytes(v.total) : ''));
          top.append(name, free);
          const bar = el('div', 'bar');
          const fill = document.createElement('i');
          const pct = num(v.used_pct);
          fill.style.width = clamp(pct, 0, 100) + '%';
          fill.className = level(pct);
          bar.appendChild(fill);
          row.append(top, bar);
          if (opt('disk', 'volio') && v.has_io) {
            const lat = opt('disk', 'latency') && (num(v.read_iops) + num(v.write_iops)) > 0
              ? ' · ' + fmtMS(Math.max(num(v.read_lat_ms), num(v.write_lat_ms))) : '';
            row.appendChild(el('div', 'sub vol-io',
              'r ' + fmtRate(v.read_bps) + ' · w ' + fmtRate(v.write_bps) + ' · active ' + Math.round(num(v.busy_pct)) + '%' + lat));
          }
          vols.appendChild(row);
        }
      },
    },

    network: {
      title: 'Network',
      opts: [
        { id: 'spark', label: 'History graphs', def: true },
        { id: 'totals', label: 'Totals since boot', def: true },
        { id: 'session', label: 'Since this page opened, and peaks', def: false },
        { id: 'packets', label: 'Packets per second', def: false },
        { id: 'errors', label: 'Errors and drops', def: false },
        { id: 'addrs', label: 'Addresses and MTU', def: false },
        { id: 'hideIdle', label: 'Hide idle adapters', def: false },
      ],
      html: '<div id="netList" class="netlist"><div class="sub" id="netEmpty">waiting for data…</div></div>',
      // Adapter picker: 'ifaces' holds the names the viewer has unticked.
      menuExtra(menu) {
        const names = ((state.last.network && state.last.network.interfaces) || []).map((i) => i.name);
        if (!names.length) return;
        menu.appendChild(el('div', 'menu-title menu-sub', 'Adapters'));
        for (const name of names) {
          const label = el('label', 'menu-check');
          const box = el('input');
          box.type = 'checkbox';
          const off = opt('network', 'ifaces');
          box.checked = !(Array.isArray(off) && off.includes(name));
          box.addEventListener('change', () => {
            const cur = new Set(Array.isArray(opt('network', 'ifaces')) ? opt('network', 'ifaces') : []);
            if (box.checked) cur.delete(name);
            else cur.add(name);
            setOpt('network', 'ifaces', [...cur]);
            rerender('network');
          });
          label.append(box, el('span', 'ellipsis', name));
          label.title = name;
          menu.appendChild(label);
        }
      },
      data: (s) => s.net,
      render(n) {
        for (const i of n.interfaces || []) {
          const row = ensureNetRow(i.name);
          row.down.textContent = '↓ ' + fmtRate(i.rx_bps);
          row.up.textContent = '↑ ' + fmtRate(i.tx_bps);
          drawSpark(row.canvas, [row.rx, row.tx], [cssVar('--net-down'), cssVar('--net-up')]);
          kv(row.kv, 'network', 'totals', 'Total', '↓ ' + fmtBytes(i.rx_total) + ' · ↑ ' + fmtBytes(i.tx_total), 'totals');
          const ses = state.netSession.get(i.name);
          kv(row.kv, 'network', 'session', 'This session', ses
            ? '↓ ' + fmtBytes(num(i.rx_total) - ses.rx) + ' · ↑ ' + fmtBytes(num(i.tx_total) - ses.tx) : '', 'session');
          kv(row.kv, 'network', 'peak', 'Peak (' + windowLabel(row.rx.length) + ')',
            '↓ ' + fmtRate(Math.max(0, ...row.rx)) + ' · ↑ ' + fmtRate(Math.max(0, ...row.tx)), 'session');
          kv(row.kv, 'network', 'pps', 'Packets', '↓ ' + Math.round(num(i.rx_pps)) + '/s · ↑ ' + Math.round(num(i.tx_pps)) + '/s', 'packets');
          kv(row.kv, 'network', 'err', 'Errors / drops', num(i.errors) + ' / ' + num(i.drops), 'errors');
          kv(row.kv, 'network', 'addr', 'Addresses', (i.addrs || []).join(', '), 'addrs');
          kv(row.kv, 'network', 'mtu', 'MTU', i.mtu ? String(i.mtu) : '', 'addrs');
          const recent = row.rx.slice(-30).concat(row.tx.slice(-30));
          const picked = opt('network', 'ifaces');
          row.wrap.hidden = (Array.isArray(picked) && picked.includes(i.name)) ||
            (opt('network', 'hideIdle') && recent.length >= 5 && recent.every((v) => v < 1));
        }
      },
    },

    gpu: {
      title: 'GPU',
      always: true,
      opts: [
        { id: 'spark', label: 'History graph', def: true },
        { id: 'stats', label: 'Min / avg / peak of the graph', def: true },
        { id: 'vramGraph', label: 'VRAM line on the graph', def: true },
        { id: 'vram', label: 'VRAM', def: true },
        { id: 'throttle', label: 'Clock limits (throttle reasons)', def: true },
        { id: 'temp', label: 'Temperature', def: true },
        { id: 'power', label: 'Power', def: true },
        { id: 'fan', label: 'Fan', def: true },
        { id: 'clocks', label: 'Clocks', def: true },
        { id: 'memutil', label: 'Memory controller load', def: false },
        { id: 'encdec', label: 'Video encoder / decoder', def: false },
        { id: 'pstate', label: 'Performance state', def: false },
        { id: 'pcie', label: 'PCIe link', def: false },
        { id: 'driver', label: 'Driver version', def: false },
        { id: 'lhm', label: 'Extra readings from Sensors (LHM)', def: true },
        { id: 'alert', label: 'Flag in the tab title at 85 °C or hotter', def: true },
      ],
      html:
        '<div class="ringrow">' + ring('gpuRing') +
        '<div class="grow"><div id="gpuUtil" class="big">—</div><div id="gpuName" class="sub ellipsis">—</div></div></div>' +
        '<canvas id="gpuSpark" class="spark" data-opt="spark"></canvas>' +
        '<div id="gpuStats" class="sub stats" data-opt="stats"></div>' +
        '<div id="gpuKV" class="kvs"></div>',
      data: (s) => {
        state.gpuList = s.gpus || (s.gpu ? [s.gpu] : []);
        return pickGPU();
      },
      // GPU picker, only when nvidia-smi reports more than one.
      menuExtra(menu) {
        if (state.gpuList.length < 2) return;
        const label = el('label', 'menu-row menu-sub');
        label.appendChild(el('span', '', 'Show GPU'));
        const sel = el('select', 'theme-select');
        for (const g of state.gpuList) {
          const o = el('option', '', g.index + ': ' + g.name);
          o.value = String(g.index);
          sel.appendChild(o);
        }
        sel.value = String(opt('gpu', 'index') || state.gpuList[0].index);
        sel.addEventListener('change', () => {
          setOpt('gpu', 'index', Number(sel.value));
          state.hist.gpu = [];
          state.hist.vram = [];
          state.last.gpu = pickGPU();
          rerender('gpu');
        });
        label.appendChild(sel);
        menu.appendChild(label);
      },
      render(g) {
        let via = '';
        if (!g) {
          // No NVIDIA data: fall back to an AMD/Intel (or any) GPU from LHM.
          g = lhmGPU();
          via = g ? ' · via LHM' : '';
        }
        if (!g) {
          $('gpuName').textContent = 'unavailable';
          return;
        }
        setRing('gpuRing', g.util);
        $('gpuUtil').textContent = Math.round(num(g.util)) + '%';
        const many = state.gpuList.length > 1 ? ' (GPU ' + g.index + ' of ' + state.gpuList.length + ')' : '';
        $('gpuName').textContent = (g.name || 'GPU') + many + via;
        $('gpuName').title = g.name || '';
        const series = [state.hist.gpu];
        const colors = [cssVar('--ok')];
        if (opt('gpu', 'vramGraph') && state.hist.vram.some((v) => v > 0)) {
          series.push(state.hist.vram);
          colors.push(cssVar('--accent-2'));
        }
        drawSpark($('gpuSpark'), series, colors, 100);
        statLine('gpuStats', [state.hist.gpu], [(v) => v.toFixed(0) + '%']);
        const box = $('gpuKV');
        const mhz = (cur, max) => (cur || max ? Math.round(num(cur)) + (max ? ' / ' + Math.round(num(max)) : '') + ' MHz' : '');
        kv(box, 'gpu', 'vram', 'VRAM',
          g.vram_total_mb ? fmtBytes(g.vram_used_mb * 1048576) + ' / ' + fmtBytes(g.vram_total_mb * 1048576) : '', 'vram');
        kv(box, 'gpu', 'temp', 'Temperature', g.temp_c ? Math.round(g.temp_c) + ' °C' : '', 'temp');
        kv(box, 'gpu', 'power', 'Power',
          g.power_w ? num(g.power_w).toFixed(0) + ' W' + (g.power_limit_w ? ' / ' + Math.round(g.power_limit_w) + ' W limit' : '') : '', 'power');
        kv(box, 'gpu', 'fan', 'Fan', g.fan_pct ? Math.round(g.fan_pct) + '%' : '', 'fan');
        kv(box, 'gpu', 'core', 'Core clock', mhz(g.core_mhz, g.max_core_mhz), 'clocks');
        kv(box, 'gpu', 'mem', 'Memory clock', mhz(g.mem_mhz, g.max_mem_mhz), 'clocks');
        kv(box, 'gpu', 'memutil', 'Memory controller', g.mem_util !== undefined ? Math.round(num(g.mem_util)) + '%' : '', 'memutil');
        kv(box, 'gpu', 'encdec', 'Encoder / decoder',
          g.enc_util !== undefined ? Math.round(num(g.enc_util)) + '% / ' + Math.round(num(g.dec_util)) + '%' : '', 'encdec');
        kv(box, 'gpu', 'pstate', 'P-state', g.pstate || '', 'pstate');
        kv(box, 'gpu', 'pcie', 'PCIe link', g.pcie_gen ? 'Gen ' + g.pcie_gen + ' x' + num(g.pcie_width) : '', 'pcie');
        kv(box, 'gpu', 'driver', 'Driver', g.driver || '', 'driver');
        kv(box, 'gpu', 'throttle', 'Clock limits', !Array.isArray(g.throttle) ? ''
          : g.throttle.length ? g.throttle.join(', ') : 'none', 'throttle');
        const dev = lhmGPUDevice(g);
        kv(box, 'gpu', 'hotspot', 'Hot spot', fmtR(lhmFind(dev, 'temperature', /hot ?spot/i)), 'lhm');
        kv(box, 'gpu', 'memjn', 'Memory junction', fmtR(lhmFind(dev, 'temperature', /memory junction|mem(ory)? temp/i)), 'lhm');
        kv(box, 'gpu', 'gvolt', 'Core voltage', fmtR(lhmFind(dev, 'voltage', /core/i)), 'lhm');
      },
    },

    system: {
      title: 'System',
      opts: [
        { id: 'os', label: 'Operating system', def: true },
        { id: 'kernel', label: 'Kernel and architecture', def: true },
        { id: 'cpu', label: 'Processor', def: true },
        { id: 'memory', label: 'Installed memory', def: true },
        { id: 'boot', label: 'Boot time', def: true },
        { id: 'procs', label: 'Process count', def: true },
        { id: 'virt', label: 'Virtualisation', def: true },
      ],
      html: '<div id="sysKV" class="kvs"></div>',
      data: (s) => s.system,
      render(y) {
        const box = $('sysKV');
        const cores = (y.physical_cores ? y.physical_cores + ' cores · ' : '') + y.logical_cores + ' threads';
        kv(box, 'system', 'os', 'OS', y.platform || y.os, 'os');
        kv(box, 'system', 'kernel', 'Kernel', y.kernel, 'kernel');
        kv(box, 'system', 'arch', 'Architecture', y.arch, 'kernel');
        kv(box, 'system', 'cpu', 'Processor', y.cpu_model, 'cpu');
        kv(box, 'system', 'cores', 'Cores', cores, 'cpu');
        kv(box, 'system', 'base', 'Base clock', y.base_mhz ? y.base_mhz + ' MHz' : '', 'cpu');
        kv(box, 'system', 'cache', 'Cache', y.cache_kb ? fmtBytes(y.cache_kb * 1024) : '', 'cpu');
        kv(box, 'system', 'mem', 'Memory', y.mem_total ? fmtBytes(y.mem_total) : '', 'memory');
        kv(box, 'system', 'boot', 'Booted', y.boot_time ? fmtHostDateTime(y.boot_time * 1000) : '', 'boot');
        kv(box, 'system', 'procs', 'Processes', y.procs ? String(y.procs) : '', 'procs');
        kv(box, 'system', 'virt', 'Virtualisation', y.virtualization || '', 'virt');
      },
    },

    processes: {
      title: 'Processes',
      opts: [
        {
          id: 'sort', label: 'Sort by', type: 'select', def: 'cpu',
          choices: [['cpu', 'CPU'], ['mem', 'Memory']],
        },
        { id: 'group', label: 'Group by app', def: true },
        CPU_SCALE_OPT,
        { id: 'pid', label: 'Process ID column (ungrouped)', def: false },
      ],
      html:
        '<table class="table"><thead><tr id="procHead"></tr></thead>' +
        '<tbody id="procRows"><tr><td colspan="4" class="sub">warming up…</td></tr></tbody></table>' +
        '<div id="procTotal" class="sub proc-total"></div>',
      data: (s) => s.procs,
      render(pl) {
        const group = opt('processes', 'group');
        const sort = opt('processes', 'sort');
        const list = procList(pl, group, sort);
        const showPid = !group && opt('processes', 'pid');

        // Header: the cpu/mem headings switch the sort when clicked.
        const head = $('procHead');
        head.replaceChildren();
        const th = (text, cls) => head.appendChild(el('th', cls || '', text));
        th(group ? 'app' : 'process');
        if (group) th('#');
        if (showPid) th('pid');
        for (const [key, text] of [['cpu', 'cpu'], ['mem', 'mem']]) {
          const h = th(text + (sort === key ? ' ▾' : ''), 'sortable' + (sort === key ? ' sorted' : ''));
          h.title = 'Sort by ' + (key === 'cpu' ? 'CPU' : 'memory');
          h.addEventListener('click', () => {
            setOpt('processes', 'sort', key);
            rerender('processes');
          });
        }

        const body = $('procRows');
        body.replaceChildren();
        const cols = 3 + (group ? 1 : 0) + (showPid ? 1 : 0);
        if (!list.length) {
          const tr = el('tr');
          const td = el('td', 'sub', 'warming up…');
          td.colSpan = cols;
          tr.appendChild(td);
          body.appendChild(tr);
        }
        const scale = cpuScale('processes');
        for (const p of list) {
          const tr = el('tr');
          const name = el('td', '', p.name);
          name.title = p.count ? p.count + ' processes' : 'pid ' + p.pid;
          tr.appendChild(name);
          if (group) tr.appendChild(el('td', 'sub', String(p.count || 1)));
          if (showPid) tr.appendChild(el('td', 'sub', String(p.pid)));
          const v = num(p.cpu) / scale;
          tr.append(el('td', level(clamp(v, 0, 100)), fmtPct(v)), el('td', '', fmtBytes(p.rss)));
          body.appendChild(tr);
        }
        $('procTotal').textContent = pl && pl.total ? pl.total + ' processes · ' +
          (scale > 1 ? 'cpu as % of the whole machine' : 'cpu as % of one core') : '';
      },
    },

    sensors: {
      title: 'Sensors',
      opts: SENSOR_KINDS.map(([id, label, def]) => ({ id: 'k_' + id, label, def }))
        .concat([{ id: 'minmax', label: 'Min / max columns', def: false }]),
      html: '<div id="sensorList" class="devices sub">unavailable — is LibreHardwareMonitor running?</div>',
      data: (s) => s.sensors,
      render(s) {
        const box = $('sensorList');
        box.replaceChildren();
        let devices = s.hardware;
        if (!devices || !devices.length) {
          // Older servers only send the summary lists.
          const readings = (s.temps || []).map((t) => ({ label: t.label, kind: 'temperature', v: t.c, unit: '°C' }))
            .concat((s.fans || []).map((f) => ({ label: f.label, kind: 'fan', v: f.rpm, unit: 'RPM' })));
          devices = readings.length ? [{ name: 'Sensors', readings }] : [];
        }
        const minmax = opt('sensors', 'minmax');
        let shown = 0;
        for (const d of devices) {
          const rows = (d.readings || []).filter((r) => opt('sensors', 'k_' + kindGroup(r.kind)));
          if (!rows.length) continue;
          const block = el('div', 'device');
          block.appendChild(el('h3', '', d.name));
          for (const r of rows) {
            const row = el('div', 'sensor');
            const label = el('span', 'ellipsis', r.label);
            label.title = r.label + ' (' + r.kind + ')';
            const value = el('b', '', fmtReading(r));
            row.append(label);
            if (minmax) {
              row.appendChild(el('span', 'mm', fmtReading({ ...r, v: r.min }) + ' – ' + fmtReading({ ...r, v: r.max })));
            }
            row.appendChild(value);
            block.appendChild(row);
          }
          box.appendChild(block);
          shown++;
        }
        box.className = shown ? 'devices' : 'devices sub';
        if (!shown) {
          box.textContent = devices.length
            ? 'no sensors of the selected kinds — pick more in ⚙'
            : 'unavailable — is LibreHardwareMonitor running?';
        }
      },
    },

    battery: {
      title: 'Battery',
      always: true,
      opts: [
        { id: 'remaining', label: 'Time remaining', def: true },
        { id: 'lhm', label: 'Charge rate, wear and voltage (LHM)', def: true },
      ],
      html:
        '<div class="ringrow">' + ring('battRing') +
        '<div><div id="battPct" class="big">—</div><div id="battState" class="sub">—</div>' +
        '<div id="battLeft" class="sub" data-opt="remaining"></div></div></div>' +
        '<div id="battKV" class="kvs" data-opt="lhm"></div>',
      data: (s) => s.battery,
      render(b) {
        if (!b) {
          setRing('battRing', 0);
          $('battPct').textContent = '—';
          $('battState').textContent = 'no battery';
          $('battLeft').textContent = '';
          return;
        }
        setRing('battRing', b.pct);
        $('battPct').textContent = b.pct + '%';
        $('battState').textContent = b.state + (b.ac ? ' · AC' : '');
        $('battLeft').textContent = b.remaining_s ? fmtDuration(b.remaining_s) + ' remaining' : '';
        const dev = lhmDevices((t) => t === 'battery')[0];
        const box = $('battKV');
        kv(box, 'battery', 'rate', 'Rate', fmtR(lhmFind(dev, 'power', /charge|discharge|rate/i)), 'lhm');
        kv(box, 'battery', 'wear', 'Wear', fmtR(lhmFind(dev, 'level', /wear|degradation/i)), 'lhm');
        kv(box, 'battery', 'volt', 'Voltage', fmtR(lhmFind(dev, 'voltage', /./)), 'lhm');
        kv(box, 'battery', 'cap', 'Capacity', fmtR(lhmFind(dev, 'energy', /full charged|fully/i)), 'lhm');
      },
    },

    power: {
      title: 'Power',
      needs: 'sensors',
      always: true,
      opts: [
        { id: 'spark', label: 'History graph', def: true },
        { id: 'stats', label: 'Min / avg / peak of the graph', def: true },
        { id: 'parts', label: 'Per-component breakdown', def: true },
      ],
      html:
        '<div class="headline"><span id="powTotal" class="big">—</span><span class="unit">W</span>' +
        '<span id="powNote" class="split sub"></span></div>' +
        '<canvas id="powSpark" class="spark" data-opt="spark"></canvas>' +
        '<div id="powStats" class="sub stats" data-opt="stats"></div>' +
        '<div id="powKV" class="kvs" data-opt="parts"></div>',
      data: () => ({}),
      render() {
        const ps = powerSummary();
        const has = ps.parts.some((x) => x.inTotal);
        $('powTotal').textContent = has ? ps.total.toFixed(0) : '—';
        const inc = ps.parts.filter((x) => x.inTotal).map((x) => (x.label === 'CPU package' ? 'CPU' : 'GPU'));
        $('powNote').textContent = has ? [...new Set(inc)].join(' + ') : 'needs LHM or nvidia-smi';
        drawSpark($('powSpark'), [state.hist.power], [cssVar('--warn')]);
        statLine('powStats', [state.hist.power], [(v) => v.toFixed(0) + ' W']);
        const box = $('powKV');
        if (box._rows) for (const row of box._rows.values()) row.hidden = true;
        ps.parts.forEach((x, i) => {
          kv(box, 'power', 'p' + i, x.label + (x.inTotal ? '' : ' (not in total)'), x.value.toFixed(1) + ' W', 'parts');
        });
        if (ps.battery) kv(box, 'power', 'batt', 'Battery ' + ps.battery.label, fmtR(ps.battery), 'parts');
      },
    },

    clock: {
      title: 'Clock',
      opts: [
        {
          id: 'source', label: 'Time from', type: 'select', def: 'host',
          choices: [['host', 'Monitored host'], ['browser', 'This device']],
        },
        { id: 'h24', label: '24-hour clock', def: true },
        { id: 'seconds', label: 'Seconds', def: true },
        { id: 'date', label: 'Date', def: true },
        { id: 'zone', label: 'Time zone', def: true },
        { id: 'uptime', label: 'Host uptime', def: true },
        { id: 'skew', label: 'Clock difference from this device', def: false },
      ],
      html:
        '<div id="clockBig" class="big clock">—</div>' +
        '<div id="clockDate" class="sub" data-opt="date">—</div>' +
        '<div id="clockZone" class="sub" data-opt="zone"></div>' +
        '<div id="clockUp" class="sub" data-opt="uptime"></div>' +
        '<div id="clockSkew" class="sub" data-opt="skew"></div>',
      render() {}, // driven by tickClock every second
    },
  };

  const DEFAULT_ORDER = ['cpu', 'memory', 'disk', 'network', 'gpu', 'power', 'processes', 'sensors', 'battery', 'clock', 'system'];

  // A panel exists when the host enables it, or, for browser-only panels
  // such as Power, when the host enables the panel it is built from.
  const available = (p, key) => !!(p[key] || (PANELS[key].needs && p[PANELS[key].needs]));
  if (!layout.order.length) layout.order = DEFAULT_ORDER.slice();

  /* ---------- host clock ---------- */

  const browserZone = () => {
    try {
      const part = new Intl.DateTimeFormat([], { timeZoneName: 'short' }).formatToParts(new Date())
        .find((p) => p.type === 'timeZoneName');
      return part ? part.value : '';
    } catch (e) {
      return '';
    }
  };

  // clockNow returns the instant to show and the zone to format it in. Host
  // time is the browser clock corrected by the measured skew, then shifted by
  // the host's UTC offset and formatted as UTC, so it is right even when this
  // device sits in a different zone.
  function clockNow() {
    const hc = state.hostClock;
    if (opt('clock', 'source') === 'host' && hc) {
      return { date: new Date(Date.now() + hc.skew + hc.offset * 1000), tz: 'UTC', label: hc.tz, host: true };
    }
    return { date: new Date(), tz: undefined, label: browserZone(), host: false };
  }

  function fmtHostDateTime(ms) {
    const hc = state.hostClock;
    const useHost = hc && opt('clock', 'source') === 'host';
    const d = new Date(ms + (useHost ? hc.offset * 1000 : 0));
    return d.toLocaleString([], {
      day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
      hourCycle: opt('clock', 'h24') ? 'h23' : 'h12', timeZone: useHost ? 'UTC' : undefined,
    }) + (useHost ? ' ' + hc.tz : '');
  }

  function fmtClock(c, seconds) {
    return c.date.toLocaleTimeString([], {
      hour: '2-digit', minute: '2-digit', second: seconds ? '2-digit' : undefined,
      hourCycle: opt('clock', 'h24') ? 'h23' : 'h12', timeZone: c.tz,
    });
  }

  function noteHostClock(h, live) {
    if (!Number.isFinite(h.time_ms) || !Number.isFinite(h.tz_offset_s)) return;
    // Replayed history in hello is old, so only live ticks measure skew.
    if (live) {
      state.skews.push(h.time_ms - Date.now());
      if (state.skews.length > 10) state.skews.shift();
    }
    state.hostClock = {
      skew: state.skews.length ? Math.max(...state.skews) : 0,
      offset: h.tz_offset_s,
      tz: h.tz || '',
    };
  }

  function uptimeText() {
    if (!state.uptime) return '';
    const sec = state.uptime.seconds + (Date.now() - state.uptime.at) / 1000;
    return 'up ' + fmtDuration(sec);
  }

  function tickClock() {
    const c = clockNow();
    const clock = $('clock');
    if (clock) {
      clock.textContent = fmtClock(c, true) + (c.host && c.label ? ' ' + c.label : '');
      clock.title = c.host ? 'host time' : 'this device\'s time';
    }
    if (state.built.has('clock')) {
      $('clockBig').textContent = fmtClock(c, opt('clock', 'seconds'));
      $('clockDate').textContent = c.date.toLocaleDateString([], {
        weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', timeZone: c.tz,
      });
      const wantHost = opt('clock', 'source') === 'host';
      $('clockZone').textContent = (c.label || 'local') +
        (c.host ? ' · host time' : wantHost ? ' · this device (host time not reported)' : ' · this device');
      $('clockUp').textContent = uptimeText();
      const skew = $('clockSkew');
      if (state.hostClock && state.skews.length) {
        const s = state.hostClock.skew / 1000;
        skew.textContent = Math.abs(s) < 1
          ? 'host clock matches this device'
          : 'host clock is ' + Math.abs(s).toFixed(1) + ' s ' + (s > 0 ? 'ahead of' : 'behind') + ' this device';
      } else {
        skew.textContent = 'measuring clock difference…';
      }
    }
    const headerUp = $('uptime');
    if (headerUp) headerUp.textContent = uptimeText();
    if (!state.paused && state.es && state.lastTick && Date.now() - state.lastTick > (state.cfg ? state.cfg.interval_ms : 1000) * 3) {
      setState('stale');
    }
  }

  /* ---------- cards, settings menu, drag ---------- */

  let openMenu = null;

  function closeMenu() {
    if (!openMenu) return;
    openMenu.menu.remove();
    openMenu.sec.classList.remove('menu-open');
    openMenu.btn.setAttribute('aria-expanded', 'false');
    openMenu = null;
  }

  document.addEventListener('pointerdown', (e) => {
    if (openMenu && !openMenu.menu.contains(e.target) && !openMenu.btn.contains(e.target)) closeMenu();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && openMenu) {
      const btn = openMenu.btn;
      closeMenu();
      btn.focus();
    }
  });

  function applyOpts(sec, key) {
    sec.classList.toggle('wide', !!opt(key, 'wide'));
    for (const node of sec.querySelectorAll('[data-opt]')) {
      node.hidden = node.dataset.empty === '1' || !opt(key, node.dataset.opt);
    }
  }

  function rerender(key) {
    const sec = grid.querySelector('.card[data-panel="' + key + '"]');
    if (sec) applyOpts(sec, key);
    if (key === 'clock') {
      // Clock options change how every timestamp is shown.
      if (state.built.has('system') && state.last.system) PANELS.system.render(state.last.system);
      tickClock();
      return;
    }
    const p = PANELS[key];
    if (state.last[key] !== undefined || p.always) p.render(state.last[key]);
  }

  function moveCard(sec, dir) {
    const cards = [...grid.querySelectorAll('.card[data-panel]')];
    const i = cards.indexOf(sec);
    const j = i + dir;
    if (j < 0 || j >= cards.length) return;
    if (dir < 0) grid.insertBefore(sec, cards[j]);
    else cards[j].after(sec);
    saveOrderFromDOM();
  }

  function toggleMenu(sec, key, btn) {
    if (openMenu && openMenu.sec === sec) {
      closeMenu();
      return;
    }
    closeMenu();
    const menu = el('div', 'card-menu');
    menu.setAttribute('role', 'dialog');
    menu.setAttribute('aria-label', PANELS[key].title + ' settings');
    menu.appendChild(el('div', 'menu-title', PANELS[key].title + ' settings'));

    for (const o of optDefs(key)) {
      if (o.type === 'select') {
        const label = el('label', 'menu-row');
        label.appendChild(el('span', '', o.label));
        const sel = el('select', 'theme-select');
        for (const [v, text] of o.choices) {
          const op = el('option', '', text);
          op.value = v;
          sel.appendChild(op);
        }
        sel.value = opt(key, o.id);
        sel.addEventListener('change', () => {
          setOpt(key, o.id, sel.value);
          rerender(key);
        });
        label.appendChild(sel);
        menu.appendChild(label);
        continue;
      }
      const label = el('label', 'menu-check');
      const box = el('input');
      box.type = 'checkbox';
      box.checked = !!opt(key, o.id);
      box.addEventListener('change', () => {
        setOpt(key, o.id, box.checked);
        rerender(key);
      });
      label.append(box, el('span', '', o.label));
      menu.appendChild(label);
    }

    if (PANELS[key].menuExtra) PANELS[key].menuExtra(menu);

    const actions = el('div', 'menu-actions');
    const mk = (text, title, fn) => {
      const b = el('button', 'add-chip', text);
      b.type = 'button';
      b.title = title;
      b.addEventListener('click', fn);
      actions.appendChild(b);
      return b;
    };
    mk('←', 'Move earlier', () => moveCard(sec, -1));
    mk('→', 'Move later', () => moveCard(sec, 1));
    mk('Defaults', 'Reset this panel\'s settings', () => {
      delete layout.opts[key];
      persistLayout();
      closeMenu();
      rerender(key);
    });
    mk('Hide', 'Hide this panel', () => {
      closeMenu();
      hidePanel(key);
    });
    menu.appendChild(actions);

    sec.appendChild(menu);
    sec.classList.add('menu-open');
    btn.setAttribute('aria-expanded', 'true');
    openMenu = { sec, menu, btn };
    const first = menu.querySelector('input,select');
    if (first) first.focus();
  }

  function hidePanel(key) {
    hidden.add(key);
    persistHidden();
    buildCards(state.cfg && state.cfg.panels);
  }

  // enableDrag lets a card be picked up by its header and dropped elsewhere
  // in the grid. Pointer events cover mouse, pen and touch alike.
  function enableDrag(sec, head) {
    if (KIOSK) {
      head.title = '';
      return;
    }
    head.addEventListener('pointerdown', (e) => {
      if (e.button !== 0 || e.target.closest('button,select,input')) return;
      const start = sec.getBoundingClientRect();
      const grabX = e.clientX - start.left;
      const grabY = e.clientY - start.top;
      const sx = e.clientX;
      const sy = e.clientY;
      let dragging = false;
      let lastTarget = null;
      try { head.setPointerCapture(e.pointerId); } catch (err) {}

      const place = (x, y) => {
        sec.style.transform = '';
        const r = sec.getBoundingClientRect();
        sec.style.transform = 'translate(' + (x - grabX - r.left) + 'px,' + (y - grabY - r.top) + 'px)';
      };

      const move = (ev) => {
        if (!dragging) {
          if (Math.hypot(ev.clientX - sx, ev.clientY - sy) < 6) return;
          dragging = true;
          closeMenu();
          sec.classList.add('dragging');
          document.body.classList.add('is-dragging');
        }
        ev.preventDefault();
        if (ev.clientY < 70) window.scrollBy(0, -14);
        else if (ev.clientY > window.innerHeight - 50) window.scrollBy(0, 14);
        // The dragged card floats under the pointer, so look past it.
        const target = document.elementsFromPoint(ev.clientX, ev.clientY)
          .map((n) => n.closest('.card[data-panel]'))
          .find((c) => c && c !== sec) || null;
        if (target && target !== sec && target !== lastTarget) {
          const cards = [...grid.querySelectorAll('.card[data-panel]')];
          if (cards.indexOf(target) > cards.indexOf(sec)) target.after(sec);
          else grid.insertBefore(sec, target);
        }
        lastTarget = target;
        place(ev.clientX, ev.clientY);
      };

      const end = () => {
        head.removeEventListener('pointermove', move);
        head.removeEventListener('pointerup', end);
        head.removeEventListener('pointercancel', end);
        if (!dragging) return;
        sec.classList.remove('dragging');
        document.body.classList.remove('is-dragging');
        sec.style.transform = '';
        saveOrderFromDOM();
        // Canvases may have changed width.
        for (const k of state.built) rerender(k);
      };

      head.addEventListener('pointermove', move);
      head.addEventListener('pointerup', end);
      head.addEventListener('pointercancel', end);
    });
  }

  function card(key) {
    const p = PANELS[key];
    const sec = el('section', 'card');
    sec.dataset.panel = key;
    const head = el('div', 'card-head');
    head.title = 'Drag to move';
    const h2 = el('h2', '', p.title);
    const tools = el('div', 'card-tools');

    const cog = el('button', 'card-btn', '⚙');
    cog.type = 'button';
    cog.title = 'Panel settings';
    cog.setAttribute('aria-label', p.title + ' settings');
    cog.setAttribute('aria-haspopup', 'dialog');
    cog.setAttribute('aria-expanded', 'false');
    cog.addEventListener('click', () => toggleMenu(sec, key, cog));

    const close = el('button', 'card-btn card-close', '×');
    close.type = 'button';
    close.title = 'Hide panel';
    close.setAttribute('aria-label', 'Hide ' + p.title + ' panel');
    close.addEventListener('click', () => hidePanel(key));

    tools.append(cog, close);
    head.append(h2, tools);
    sec.appendChild(head);
    sec.insertAdjacentHTML('beforeend', p.html);
    grid.appendChild(sec);
    enableDrag(sec, head);
    applyOpts(sec, key);
    return sec;
  }

  function addPanelCard(p) {
    const sec = el('section', 'card add');
    const toggle = el('button', 'add-toggle', '+');
    toggle.type = 'button';
    toggle.setAttribute('aria-expanded', 'false');
    toggle.setAttribute('aria-label', 'Add a panel');
    const hint = el('div', 'add-hint sub', 'add panel');
    const chooser = el('div', 'add-chooser');
    chooser.hidden = true;

    const avail = panelOrder().filter((k) => available(p, k) && hidden.has(k));
    if (!avail.length) {
      chooser.appendChild(el('div', 'sub', 'all panels are shown'));
    } else {
      for (const k of avail) {
        const chip = el('button', 'add-chip', '+ ' + PANELS[k].title);
        chip.type = 'button';
        chip.addEventListener('click', () => {
          hidden.delete(k);
          persistHidden();
          buildCards(state.cfg && state.cfg.panels);
        });
        chooser.appendChild(chip);
      }
    }
    const reset = el('button', 'add-chip reset', 'reset layout');
    reset.type = 'button';
    reset.title = 'Restore default order, settings and visible panels';
    reset.addEventListener('click', () => {
      if (!window.confirm('Reset panel order, settings and hidden panels to the defaults?')) return;
      layout = { order: DEFAULT_ORDER.slice(), opts: {} };
      hidden = new Set();
      store.del('webtop.layout');
      persistHidden();
      buildCards(state.cfg && state.cfg.panels);
    });
    chooser.appendChild(reset);

    const exp = el('button', 'add-chip', 'export layout');
    exp.type = 'button';
    exp.title = 'Save panel order, settings and hidden panels to a file';
    exp.addEventListener('click', exportLayout);
    const imp = el('button', 'add-chip', 'import layout');
    imp.type = 'button';
    imp.title = 'Load a layout saved with "export layout"';
    const file = el('input');
    file.type = 'file';
    file.accept = 'application/json,.json';
    file.hidden = true;
    file.addEventListener('change', () => {
      if (file.files && file.files[0]) importLayout(file.files[0]);
      file.value = '';
    });
    imp.addEventListener('click', () => file.click());
    chooser.append(exp, imp, file);

    toggle.addEventListener('click', () => {
      chooser.hidden = !chooser.hidden;
      toggle.setAttribute('aria-expanded', String(!chooser.hidden));
      sec.classList.toggle('open', !chooser.hidden);
    });
    sec.append(toggle, hint, chooser);
    grid.appendChild(sec);
  }

  function exportLayout() {
    const data = {
      webtop_layout: 1,
      order: panelOrder(),
      opts: layout.opts,
      hidden: [...hidden],
      theme: store.get('webtop.theme') || undefined,
    };
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
    const a = el('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'webtop-layout' + (state.hostName ? '-' + state.hostName.replace(/[^\w.-]+/g, '_') : '') + '.json';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }

  // Only known panel keys, option ids and plain values are taken from the
  // file; everything else in it is ignored.
  function importLayout(fileObj) {
    fileObj.text().then((text) => {
      const d = JSON.parse(text);
      if (!d || d.webtop_layout !== 1) throw new Error('not a webtop layout file');
      const known = (k) => typeof k === 'string' && Object.prototype.hasOwnProperty.call(PANELS, k);
      const order = Array.isArray(d.order) ? d.order.filter(known) : [];
      const opts = {};
      if (d.opts && typeof d.opts === 'object') {
        for (const k of Object.keys(d.opts)) {
          const o = d.opts[k];
          if (!known(k) || !o || typeof o !== 'object') continue;
          opts[k] = {};
          for (const id of Object.keys(o)) {
            const v = o[id];
            if (['boolean', 'number', 'string'].includes(typeof v)) opts[k][id] = v;
            else if (Array.isArray(v) && v.every((x) => typeof x === 'string')) opts[k][id] = v.slice();
          }
        }
      }
      layout = { order, opts };
      hidden = new Set(Array.isArray(d.hidden) ? d.hidden.filter(known) : []);
      persistLayout();
      persistHidden();
      if (typeof d.theme === 'string' && themeById(d.theme)) applyTheme(d.theme);
      buildCards(state.cfg && state.cfg.panels);
    }).catch((err) => window.alert('Could not import layout: ' + err.message));
  }

  function buildCards(p) {
    p = p || {};
    closeMenu();
    grid.replaceChildren();
    state.built.clear();
    state.netRows.clear();
    for (const key of panelOrder()) {
      if (!available(p, key) || hidden.has(key)) continue;
      card(key);
      state.built.add(key);
    }
    if (!KIOSK) addPanelCard(p);
    state.alertSig = undefined;
    for (const k of state.built) {
      if (state.last[k] !== undefined) PANELS[k].render(state.last[k]);
    }
    tickClock();
  }

  function ensureNetRow(name) {
    let row = state.netRows.get(name);
    if (row) return row;
    const wrap = el('div', 'net-row');
    const label = el('div', 'net-name', name);
    label.title = name;
    const rates = el('div', 'net-rates');
    const down = el('span', 'down', '↓ —');
    const up = el('span', 'up', '↑ —');
    rates.append(down, up);
    const canvas = el('canvas', 'spark net-spark');
    canvas.dataset.opt = 'spark';
    canvas.hidden = !opt('network', 'spark');
    const box = el('div', 'kvs net-kv');
    wrap.append(label, rates, canvas, box);
    const empty = $('netEmpty');
    if (empty) empty.hidden = true;
    $('netList').appendChild(wrap);
    row = { rx: [], tx: [], down, up, canvas, kv: box, wrap };
    state.netRows.set(name, row);
    return row;
  }

  /* ---------- samples ---------- */

  // History is kept whether or not the panel is visible, so showing a panel
  // later (or toggling its graph on) has data to draw straight away.
  function record(s) {
    if (s.cpu) push(state.hist.cpu, s.cpu.total);
    if (s.mem) push(state.hist.mem, s.mem.used_pct);
    if (s.disk) {
      push(state.hist.diskR, s.disk.read_bps);
      push(state.hist.diskW, s.disk.write_bps);
    }
    const g = pickGPU(s.gpus || (s.gpu ? [s.gpu] : [])) || lhmGPU();
    if (g) {
      push(state.hist.gpu, g.util);
      push(state.hist.vram, g.vram_total_mb ? (num(g.vram_used_mb) / g.vram_total_mb) * 100 : 0);
    }
    if (s.net) {
      for (const i of s.net.interfaces || []) {
        const ses = state.netSession.get(i.name);
        // A counter that went backwards means the adapter or host reset.
        if (!ses || num(i.rx_total) < ses.rx || num(i.tx_total) < ses.tx) {
          state.netSession.set(i.name, { rx: num(i.rx_total), tx: num(i.tx_total) });
        }
      }
    }
    if (s.net && state.built.has('network')) {
      for (const i of s.net.interfaces || []) {
        const row = ensureNetRow(i.name);
        push(row.rx, i.rx_bps);
        push(row.tx, i.tx_bps);
      }
    }
  }

  function applySample(s, live) {
    if (!s) return;
    if (s.host) {
      const host = $('host');
      if (host) {
        host.textContent = s.host.name || '—';
        host.title = s.host.os || '';
      }
      if (s.host.name && s.host.name !== state.hostName) {
        state.hostName = s.host.name;
        state.alertSig = undefined;
      }
      if (Number.isFinite(s.host.uptime_s)) {
        state.uptime = { seconds: s.host.uptime_s, at: Date.now() };
      }
      noteHostClock(s.host, live);
    }
    record(s);
    for (const key of Object.keys(PANELS)) {
      const p = PANELS[key];
      if (!p.data) continue;
      const d = p.data(s);
      if (d === undefined && !p.always) continue;
      state.last[key] = d;
      if (state.built.has(key)) p.render(d);
    }
    if (state.cfg && state.cfg.panels && (state.cfg.panels.sensors || state.cfg.panels.gpu)) {
      const ps = powerSummary();
      if (ps.parts.some((x) => x.inTotal)) push(state.hist.power, ps.total);
    }
    if (s.procs) {
      renderTopApps('cpu');
      renderTopApps('memory');
    }
    state.lastTick = Date.now();
    updateAlerts();
    setState('live');
  }

  /* ---------- critical flags (visual only) ---------- */

  // Each check returns a short reason, or '' when the panel is fine. CPU and
  // memory use the mean of the last few samples so a single spike does not
  // flash the tab.
  const recentMean = (arr, n) => {
    const tail = arr.slice(-n);
    return tail.length ? tail.reduce((a, b) => a + b, 0) / tail.length : 0;
  };
  const ALERTS = {
    cpu: () => {
      const v = recentMean(state.hist.cpu, 5);
      return v >= 90 ? 'CPU ' + v.toFixed(0) + '%' : '';
    },
    memory: () => {
      const v = recentMean(state.hist.mem, 3);
      return v >= 90 ? 'memory ' + v.toFixed(0) + '%' : '';
    },
    disk: (d) => {
      const full = ((d && d.volumes) || []).filter((v) => num(v.used_pct) >= 95);
      return full.length ? full.map((v) => v.mount + ' ' + Math.round(num(v.used_pct)) + '% full').join(', ') : '';
    },
    gpu: () => {
      const hot = (state.gpuList || []).filter((g) => num(g.temp_c) >= 85);
      return hot.length ? hot.map((g) => 'GPU ' + (g.index || 0) + ' ' + Math.round(num(g.temp_c)) + ' °C').join(', ') : '';
    },
  };

  function updateAlerts() {
    const reasons = [];
    for (const key of Object.keys(ALERTS)) {
      const sec = grid.querySelector('.card[data-panel="' + key + '"]');
      const why = state.built.has(key) && opt(key, 'alert') ? ALERTS[key](state.last[key]) : '';
      if (sec) {
        sec.classList.toggle('alerting', !!why);
        sec.title = why ? 'Critical: ' + why : '';
      }
      if (why) reasons.push(why);
    }
    const sig = reasons.join('; ');
    if (sig === state.alertSig) return;
    state.alertSig = sig;
    const host = state.hostName ? state.hostName + ' · webtop' : 'webtop';
    document.title = sig ? '⚠ ' + sig + ' · ' + host : host;
    setFavicon(sig ? cssVar('--crit') : cssVar('--accent'));
  }

  function setFavicon(color) {
    let link = document.querySelector('link[rel="icon"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'icon';
      document.head.appendChild(link);
    }
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6" fill="' +
      (color || '#888') + '"/></svg>';
    link.href = 'data:image/svg+xml,' + encodeURIComponent(svg);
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

  function connect() {
    if (state.es) state.es.close();
    const es = new EventSource('/events');
    state.es = es;
    state.skews = [];
    setState('connecting');

    es.addEventListener('hello', (ev) => {
      const msg = JSON.parse(ev.data);
      (msg.samples || []).forEach((s) => applySample(s, false));
      setState('live');
    });
    es.addEventListener('tick', (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.sample) applySample(msg.sample, true);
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

  if (KIOSK) document.body.classList.add('kiosk');
  initTheme();
  boot();
})();
