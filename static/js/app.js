// ===== CONFIG =====
const API = '';
const NODE_COLORS = {
  'cache-node-1': '#f43f5e',
  'cache-node-2': '#06b6d4',
  'cache-node-3': '#eab308',
  'cache-node-4': '#8b5cf6',
  'cache-node-5': '#ec4899',
};

// ===== STATE =====
let autoRefresh = true;
let refreshInterval = null;
let ringData = null;
let products = [];

// ===== INIT =====
document.addEventListener('DOMContentLoaded', async () => {
  initTheme();
  await loadProducts();
  await refreshAll();
  startAutoRefresh();
  checkOnline();
});

// ===== THEME LOGIC =====
function initTheme() {
  const themeToggleBtn = document.getElementById('theme-toggle');
  const savedTheme = localStorage.getItem('theme');
  const systemDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
  const currentTheme = savedTheme || (systemDark ? 'dark' : 'light');
  
  setTheme(currentTheme);
  
  themeToggleBtn.addEventListener('click', () => {
    const isDark = document.documentElement.classList.contains('dark');
    const nextTheme = isDark ? 'light' : 'dark';
    setTheme(nextTheme);
  });
}

function setTheme(theme) {
  if (theme === 'dark') {
    document.documentElement.classList.add('dark');
  } else {
    document.documentElement.classList.remove('dark');
  }
  localStorage.setItem('theme', theme);
  
  // Re-render ring canvas with new theme colors if data exists
  if (ringData) {
    renderRingCanvas(ringData);
  }
}

async function refreshAll() {
  await Promise.all([loadRing(), loadStats(), loadEvents(), loadDistribution()]);
}

function startAutoRefresh() {
  refreshInterval = setInterval(async () => {
    if (autoRefresh) {
      await loadEvents();
      await loadStats();
      await loadRing();
    }
  }, 2500);
}

function toggleAutoRefresh() {
  autoRefresh = !autoRefresh;
  document.getElementById('auto-label').textContent = autoRefresh ? '⏸ Pause' : '▶ Resume';
}

// ===== EVENT LOG CLEAR =====
function clearLog() {
  document.getElementById('event-log').innerHTML = '';
}

async function checkOnline() {
  const dot = document.getElementById('status-dot');
  const txt = document.getElementById('status-text');
  try {
    const res = await fetch(`${API}/api/ring`);
    if (res.ok) {
      dot.className = 'w-2 h-2 rounded-full bg-emerald-500 shadow-[0_0_8px_rgba(16,185,129,0.6)]';
      txt.textContent = 'Connected · Live';
    }
  } catch {
    dot.className = 'w-2 h-2 rounded-full bg-rose-500 shadow-[0_0_8px_rgba(244,63,94,0.6)]';
    txt.textContent = 'Disconnected';
  }
}

// ===== PRODUCTS =====
async function loadProducts() {
  try {
    const res = await fetch(`${API}/api/products`);
    products = await res.json();
    const sel = document.getElementById('lookup-select');
    sel.innerHTML = '<option value="">— Pilih Produk —</option>';
    products.forEach(p => {
      const opt = document.createElement('option');
      opt.value = p.id;
      opt.textContent = `${p.id} — ${p.name}`;
      sel.appendChild(opt);
    });
  } catch (e) {
    console.error('loadProducts:', e);
  }
}

// ===== RING =====
async function loadRing() {
  try {
    const res = await fetch(`${API}/api/ring`);
    ringData = await res.json();
    renderRingCanvas(ringData);
    renderLegend(ringData);
    renderNodeGrid(ringData);
    renderVnodeDistribution(ringData);
    document.getElementById('node-count-badge').textContent = `${ringData.node_count} Nodes`;
  } catch (e) {
    console.error('loadRing:', e);
  }
}

function renderRingCanvas(data) {
  const canvas = document.getElementById('ring-canvas');
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  const cx = W / 2, cy = H / 2;
  const R = 125, innerR = 75;

  const isDark = document.documentElement.classList.contains('dark');
  const ringBgColor = isDark ? '#1e293b' : '#e2e8f0';
  const innerCircleBg = isDark ? '#0f172a' : '#ffffff';
  const innerCircleBorder = isDark ? '#1e293b' : '#cbd5e1';
  const centerTextColor = isDark ? '#f8fafc' : '#0f172a';
  const centerSubTextColor = isDark ? '#64748b' : '#94a3b8';
  const numberColor = isDark ? '#a5b4fc' : '#6366f1';

  ctx.clearRect(0, 0, W, H);

  // Background ring track
  ctx.beginPath();
  ctx.arc(cx, cy, R, 0, Math.PI * 2);
  ctx.strokeStyle = ringBgColor;
  ctx.lineWidth = 14;
  ctx.stroke();

  // Draw arc segments per node
  const maxPos = Math.pow(2, 32);
  const nodeRanges = computeNodeRanges(data.ring_points || []);

  Object.entries(nodeRanges).forEach(([node, ranges]) => {
    const color = NODE_COLORS[node] || '#888';
    ranges.forEach(([start, end]) => {
      const startAngle = (start / maxPos) * Math.PI * 2 - Math.PI / 2;
      const endAngle   = (end   / maxPos) * Math.PI * 2 - Math.PI / 2;
      ctx.beginPath();
      ctx.arc(cx, cy, R, startAngle, endAngle);
      ctx.strokeStyle = color;
      ctx.lineWidth = 12;
      ctx.lineCap = 'round';
      ctx.stroke();
    });
  });

  // Inner circle background
  ctx.beginPath();
  ctx.arc(cx, cy, innerR, 0, Math.PI * 2);
  ctx.fillStyle = innerCircleBg;
  ctx.fill();
  ctx.strokeStyle = innerCircleBorder;
  ctx.lineWidth = 1;
  ctx.stroke();

  // Center text
  ctx.fillStyle = numberColor;
  ctx.font = '800 28px Outfit, sans-serif';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(data.node_count, cx, cy - 10);
  
  ctx.fillStyle = centerTextColor;
  ctx.font = '700 11px Outfit, sans-serif';
  ctx.fillText('ACTIVE NODES', cx, cy + 14);
  
  ctx.fillStyle = centerSubTextColor;
  ctx.font = '500 11px Outfit, sans-serif';
  ctx.fillText(`${data.total_vnodes} vnodes`, cx, cy + 28);

  // Draw all virtual nodes as tiny glowing dots on the ring
  if (data.ring_points && data.ring_points.length > 0) {
    data.ring_points.forEach(pt => {
      const angle = (pt.position / maxPos) * Math.PI * 2 - Math.PI / 2;
      const x = cx + R * Math.cos(angle);
      const y = cy + R * Math.sin(angle);
      const color = NODE_COLORS[pt.node] || '#888';

      // Draw dot
      ctx.beginPath();
      ctx.arc(x, y, 3, 0, Math.PI * 2);
      ctx.fillStyle = color;
      ctx.fill();

      // Dot outline for contrast
      ctx.beginPath();
      ctx.arc(x, y, 3, 0, Math.PI * 2);
      ctx.strokeStyle = innerCircleBg;
      ctx.lineWidth = 0.5;
      ctx.stroke();
    });
  }
}

function computeNodeRanges(ringPoints) {
  const nodeRanges = {};
  const maxPos = Math.pow(2, 32);

  if (!ringPoints || ringPoints.length === 0) return nodeRanges;

  ringPoints.forEach((pt, i) => {
    const node = pt.node;
    if (!nodeRanges[node]) nodeRanges[node] = [];
    const start = pt.position;
    const end = i + 1 < ringPoints.length ? ringPoints[i + 1].position : maxPos;
    nodeRanges[node].push([start, end]);
  });

  return nodeRanges;
}

function renderLegend(data) {
  const el = document.getElementById('ring-legend');
  if (!data.nodes || data.nodes.length === 0) {
    el.innerHTML = '<span class="text-slate-500 text-xs">No active nodes</span>';
    return;
  }
  el.innerHTML = data.nodes.map(n => `
    <div class="flex items-center gap-1.5 font-mono text-[10px] text-slate-600 dark:text-slate-400">
      <div class="w-2.5 h-2.5 rounded-full flex-shrink-0" style="background:${n.color || NODE_COLORS[n.name]}; box-shadow: 0 0 6px ${n.color || NODE_COLORS[n.name]}"></div>
      <span>${n.name.replace('cache-', '')}</span>
    </div>
  `).join('');
}

function renderNodeGrid(data) {
  const el = document.getElementById('node-grid');
  const allNodes = ['cache-node-1','cache-node-2','cache-node-3','cache-node-4','cache-node-5'];
  const activeSet = new Set((data.nodes || []).map(n => n.name));

  el.innerHTML = allNodes.map(name => {
    const active = activeSet.has(name);
    const color = NODE_COLORS[name];
    const shortName = name.replace('cache-', '');
    return `
      <button class="flex items-center gap-3 p-3 border rounded-xl bg-white dark:bg-slate-900/40 hover:bg-slate-50 dark:hover:bg-slate-800/80 transition-all font-mono text-xs w-full group relative overflow-hidden ${active ? 'border-slate-300 dark:border-slate-700 shadow-sm text-slate-800 dark:text-slate-200' : 'border-slate-200 dark:border-slate-800/60 text-slate-400 dark:text-slate-600'}"
              style="${active ? `color:${color}; border-left: 4px solid ${color}` : ''}"
              onclick="${active ? `removeNode('${name}')` : `addNode('${name}')`}">
        <div class="w-2.5 h-2.5 rounded-full flex-shrink-0 transition-transform group-hover:scale-110" style="background:${color}; ${active ? `box-shadow: 0 0 8px ${color}` : 'opacity: 0.4'}"></div>
        <span class="flex-1 text-left font-bold uppercase tracking-wider">${shortName}</span>
        <span class="text-sm font-bold w-6 h-6 flex items-center justify-center rounded-full bg-slate-100 dark:bg-slate-800 border border-slate-200/60 dark:border-slate-700 transition-colors group-hover:bg-indigo-600 dark:group-hover:bg-indigo-500 group-hover:text-white group-hover:border-transparent ${active ? 'group-hover:bg-rose-500 dark:group-hover:bg-rose-500' : ''}">
          ${active ? '−' : '+'}
        </span>
      </button>
    `;
  }).join('');
}

function renderVnodeDistribution(data) {
  const el = document.getElementById('vnode-distribution');
  if (!data.nodes || data.nodes.length === 0) {
    el.innerHTML = '<div class="text-center text-slate-400 py-4 text-xs italic">No active nodes</div>';
    return;
  }
  const totalVnodes = data.total_vnodes || 1;
  el.innerHTML = data.nodes.map(n => {
    const count = data.distribution ? (data.distribution[n.name] || 0) : 0;
    const pct = (count / totalVnodes * 100).toFixed(1);
    const color = n.color || NODE_COLORS[n.name];
    return `
      <div class="flex items-center gap-3">
        <div class="font-mono text-xs text-slate-600 dark:text-slate-400 w-20 flex-shrink-0 font-bold" style="color:${color}">${n.name.replace('cache-','')}</div>
        <div class="flex-1 h-3.5 bg-slate-100 dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-full overflow-hidden relative">
          <div class="h-full rounded-full transition-all duration-500" style="width:${pct}%; background:${color}; box-shadow: 0 0 6px ${color}"></div>
        </div>
        <div class="font-mono text-xs text-slate-700 dark:text-slate-300 w-11 text-right font-bold">${pct}%</div>
      </div>
    `;
  }).join('');
}

// ===== NODE CONTROL =====
async function addNode(name) {
  try {
    const res = await fetch(`${API}/api/node/add`, {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({node_name: name})
    });
    const data = await res.json();
    if (!res.ok) { alert(data.error); return; }
    await refreshAll();
    appendLogEntry({event_type:'NODE_ADD', cache_node:name, product_id:'', latency_ms:0, created_at:new Date().toISOString()});
  } catch(e) { console.error(e); }
}

async function removeNode(name) {
  try {
    const res = await fetch(`${API}/api/node/remove`, {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({node_name: name})
    });
    const data = await res.json();
    if (!res.ok) { alert(data.error); return; }
    await refreshAll();
    appendLogEntry({event_type:'NODE_REMOVE', cache_node:name, product_id:'', latency_ms:0, created_at:new Date().toISOString()});
  } catch(e) { console.error(e); }
}

// ===== LOOKUP =====
async function lookupProduct() {
  const id = document.getElementById('lookup-select').value;
  if (!id) return;
  try {
    const res = await fetch(`${API}/api/product/${id}`);
    const data = await res.json();
    const el = document.getElementById('lookup-result');
    const color = NODE_COLORS[data.cache_node] || '#888';
    el.classList.remove('hidden');
    el.innerHTML = `
      <div class="flex justify-between py-1.5 border-b border-dashed border-slate-200 dark:border-slate-800">
        <span class="text-slate-500">Product ID</span>
        <span class="text-slate-800 dark:text-slate-200 font-bold">${data.product?.id || id}</span>
      </div>
      <div class="flex justify-between py-1.5 border-b border-dashed border-slate-200 dark:border-slate-800">
        <span class="text-slate-500">Source</span>
        <span class="font-bold ${data.source==='CACHE'?'text-emerald-500':'text-orange-500'}">${data.source}</span>
      </div>
      <div class="flex justify-between py-1.5 border-b border-dashed border-slate-200 dark:border-slate-800">
        <span class="text-slate-500">Ring Position</span>
        <span class="text-slate-800 dark:text-slate-200 font-bold">${data.ring_pos?.toLocaleString()}</span>
      </div>
      <div class="flex justify-between py-1.5 border-b border-dashed border-slate-200 dark:border-slate-800">
        <span class="text-slate-500">Latency</span>
        <span class="text-slate-800 dark:text-slate-200 font-bold">${data.latency_ms}ms</span>
      </div>
      <div class="pt-2">
        <span class="text-slate-500">Cache Node</span><br>
        <span class="inline-block px-3 py-1 bg-slate-200 dark:bg-slate-800 text-[10px] tracking-wider rounded-full font-bold uppercase mt-1.5" style="color:${color}; border: 1px solid ${color}">${data.cache_node}</span>
      </div>
      ${data.product ? `
      <div class="mt-3 pt-3 border-t border-slate-200 dark:border-slate-800 space-y-1.5">
        <div class="flex justify-between">
          <span class="text-slate-500">Nama</span>
          <span class="text-slate-800 dark:text-slate-200 font-bold text-xs text-right max-w-[200px] truncate">${data.product.name}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-slate-500">Harga</span>
          <span class="text-slate-800 dark:text-slate-200 font-bold">Rp ${data.product.price?.toLocaleString('id-ID')}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-slate-500">Kategori</span>
          <span class="text-slate-800 dark:text-slate-200 font-bold">${data.product.category}</span>
        </div>
      </div>
      ` : ''}
    `;
  } catch(e) { console.error(e); }
}

// ===== SIMULATION =====
async function runSimulation() {
  const count = parseInt(document.getElementById('sim-count').value) || 50;
  const btn = document.querySelector('[onclick="runSimulation()"]');
  btn.disabled = true;
  btn.textContent = '⟳ Running...';

  try {
    const res = await fetch(`${API}/api/simulate`, {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({count})
    });
    const data = await res.json();
    const el = document.getElementById('sim-result');
    el.classList.remove('hidden');
    const hitPct = data.hit_ratio || '0%';
    el.innerHTML = `
      <div class="grid grid-cols-2 gap-3 text-center">
        <div class="bg-white dark:bg-slate-900 border border-slate-100 dark:border-slate-800 p-2.5 rounded-xl">
          <div class="font-mono text-xl font-bold text-indigo-500">${data.simulated}</div>
          <div class="text-[10px] text-slate-500 uppercase tracking-wider mt-0.5">Total Request</div>
        </div>
        <div class="bg-white dark:bg-slate-900 border border-slate-100 dark:border-slate-800 p-2.5 rounded-xl border-l-4 border-l-emerald-500">
          <div class="font-mono text-xl font-bold text-emerald-500">${data.cache_hits}</div>
          <div class="text-[10px] text-slate-500 uppercase tracking-wider mt-0.5">Cache Hits</div>
        </div>
        <div class="bg-white dark:bg-slate-900 border border-slate-100 dark:border-slate-800 p-2.5 rounded-xl border-l-4 border-l-rose-500">
          <div class="font-mono text-xl font-bold text-rose-500">${data.cache_misses}</div>
          <div class="text-[10px] text-slate-500 uppercase tracking-wider mt-0.5">Cache Misses</div>
        </div>
        <div class="bg-white dark:bg-slate-900 border border-slate-100 dark:border-slate-800 p-2.5 rounded-xl border-l-4 border-l-purple-500">
          <div class="font-mono text-xl font-bold text-purple-500">${hitPct}</div>
          <div class="text-[10px] text-slate-500 uppercase tracking-wider mt-0.5">Hit Ratio</div>
        </div>
      </div>
    `;
    await Promise.all([loadStats(), loadEvents(), loadRing()]);
  } catch(e) { console.error(e); }

  btn.disabled = false;
  btn.textContent = '▶ Jalankan Simulasi';
}

// ===== STATS =====
async function loadStats() {
  try {
    const res = await fetch(`${API}/api/stats`);
    const data = await res.json();
    const ev = data.event_stats || {};

    document.getElementById('stat-total').textContent  = ev.total_requests ?? '—';
    document.getElementById('stat-hits').textContent   = ev.cache_hits ?? '—';
    document.getElementById('stat-misses').textContent = ev.cache_misses ?? '—';
    document.getElementById('stat-ratio').textContent  = ev.total_requests ? `${ev.hit_ratio?.toFixed(1)}%` : '—';

    const breakdown = document.getElementById('node-stats-breakdown');
    if (ev.node_events && ev.node_events.length > 0) {
      breakdown.innerHTML = ev.node_events.map(n => {
        const color = NODE_COLORS[n.node] || '#888';
        return `
          <div class="flex items-center justify-between p-2.5 border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/40 rounded-xl">
            <div class="font-mono text-xs flex items-center gap-2 font-bold" style="color:${color}">
              <div class="w-2.5 h-2.5 rounded-full flex-shrink-0" style="background:${color}; box-shadow: 0 0 6px ${color}"></div>
              ${n.node.replace('cache-','')}
            </div>
            <div class="font-mono text-xs flex gap-3 font-semibold">
              <span class="text-emerald-500">↑${n.hit_count} hits</span>
              <span class="text-rose-500">↓${n.miss_count} miss</span>
            </div>
          </div>
        `;
      }).join('');
    } else {
      breakdown.innerHTML = '<div class="text-center text-slate-400 py-3 text-xs italic">No node data yet</div>';
    }
  } catch(e) { console.error('loadStats:', e); }
}

// ===== DISTRIBUTION =====
async function loadDistribution() {
  try {
    const res = await fetch(`${API}/api/product-distribution`);
    const data = await res.json();
    const el = document.getElementById('distribution-panel');

    if (!data.buckets || data.buckets.length === 0) {
      el.innerHTML = '<div class="empty-state">No active nodes</div>';
      return;
    }

    el.innerHTML = data.buckets.map(bucket => {
      const color = bucket.color || NODE_COLORS[bucket.node] || '#888';
      const tags = (bucket.products || []).map(p =>
        `<span class="font-mono text-[10px] font-bold px-2 py-0.5 rounded text-white shadow-sm flex-shrink-0" style="background:${color}">${p.product_id}</span>`
      ).join('');
      return `
        <div class="border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/40 rounded-xl overflow-hidden shadow-sm">
          <div class="flex items-center justify-between p-3 bg-slate-50 dark:bg-slate-900/80 border-b border-slate-200 dark:border-slate-800 cursor-pointer select-none font-bold text-xs transition-colors hover:bg-slate-100 dark:hover:bg-slate-800" style="color:${color}" onclick="this.nextElementSibling.classList.toggle('hidden')">
            <span>${bucket.node}</span>
            <span class="bg-indigo-50 dark:bg-indigo-950/40 text-indigo-600 dark:text-indigo-400 text-[10px] px-2 py-0.5 rounded-full font-bold border border-indigo-100 dark:border-indigo-900/40">${bucket.product_count} produk</span>
          </div>
          <div class="flex flex-wrap gap-1.5 p-3">${tags || '<span class="text-slate-400 italic text-[11px]">No products</span>'}</div>
        </div>
      `;
    }).join('');
  } catch(e) { console.error('loadDistribution:', e); }
}

// ===== EVENTS =====
async function loadEvents() {
  try {
    const res = await fetch(`${API}/api/events`);
    const events = await res.json();
    const el = document.getElementById('event-log');
    el.innerHTML = '';
    (events || []).forEach(e => appendLogEntry(e));
  } catch(e) { console.error('loadEvents:', e); }
}

function appendLogEntry(event) {
  const el = document.getElementById('event-log');
  const row = document.createElement('div');
  
  let borderLeftColor = 'border-l-slate-400';
  let badgeBg = 'bg-slate-100 dark:bg-slate-800';
  let badgeText = 'text-slate-600 dark:text-slate-400';
  
  if (event.event_type === 'HIT') {
    borderLeftColor = 'border-l-emerald-500';
    badgeBg = 'bg-emerald-50 dark:bg-emerald-950/20';
    badgeText = 'text-emerald-500';
  } else if (event.event_type === 'MISS') {
    borderLeftColor = 'border-l-rose-500';
    badgeBg = 'bg-rose-50 dark:bg-rose-950/20';
    badgeText = 'text-rose-500';
  } else if (event.event_type === 'NODE_ADD') {
    borderLeftColor = 'border-l-indigo-500';
    badgeBg = 'bg-indigo-50 dark:bg-indigo-950/20';
    badgeText = 'text-indigo-500';
  } else if (event.event_type === 'NODE_REMOVE') {
    borderLeftColor = 'border-l-orange-500';
    badgeBg = 'bg-orange-50 dark:bg-orange-950/20';
    badgeText = 'text-orange-500';
  }

  row.className = `flex items-center gap-3 p-2 bg-slate-50 dark:bg-slate-900/40 border border-slate-200/60 dark:border-slate-800/80 border-l-4 ${borderLeftColor} rounded-lg animate-slide-in hover:translate-x-0.5 transition-transform`;

  const color = NODE_COLORS[event.cache_node] || '#888';
  const time = event.created_at ? new Date(event.created_at).toLocaleTimeString('id-ID') : '';
  const latency = event.latency_ms > 0 ? `${event.latency_ms}ms` : '';
  const nodeChip = event.cache_node
    ? `<span style="color:${color}; font-weight: 700;">${event.cache_node?.replace('cache-','')}</span>`
    : '';
  const productEl = event.product_id
    ? `<span class="text-slate-600 dark:text-slate-300 font-semibold w-16">${event.product_id}</span>`
    : '<span class="text-slate-400 dark:text-slate-600 w-16">—</span>';

  row.innerHTML = `
    <span class="w-[72px] font-bold text-[9px] uppercase tracking-wider px-2 py-0.5 rounded ${badgeBg} ${badgeText} text-center">${event.event_type.replace('_',' ')}</span>
    ${productEl}
    <span class="w-16">${nodeChip}</span>
    <span class="text-slate-500 dark:text-slate-400 font-semibold ml-auto text-[10px]">${latency}</span>
    <span class="text-slate-400 dark:text-slate-500 font-bold text-[10px] w-12 text-right">${time}</span>
  `;

  el.insertBefore(row, el.firstChild);

  // Keep log trim
  while (el.children.length > 80) {
    el.removeChild(el.lastChild);
  }
}
