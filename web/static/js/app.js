/* OutletAgro Go + NobleUI Frontend Application */
const state = {
  user: null,
  categories: [],
  products: [],
  transactions: [],
  danaKeuangan: [],
  danaTaktisRecords: {},
  users: [],
  settings: { receiptWidth: '42', receiptTheme: 'standard' },
  currentView: 'dashboard',
  selectedDate: new Date().toISOString().slice(0, 10),
  selectedMonth: new Date().toISOString().slice(0, 7),
  adminUnlocked: false,
  pendingAdminView: null,
  charts: { daily: null, category: null },
  posCart: [],
  posPayment: 'Tunai',
  posActiveCategory: 'ALL',
};

// -------------------- Utilities --------------------
function fmtRp(val) {
  const n = Math.round(Number(val) || 0);
  const sign = n < 0 ? '-' : '';
  return sign + 'Rp ' + Math.abs(n).toLocaleString('id-ID');
}

function fmtQty(val) {
  const n = Number(val) || 0;
  return Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/\.?0+$/, '');
}

function esc(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function showToast(msg, variant = 'primary') {
  const el = document.getElementById('appToast');
  el.className = `toast align-items-center text-bg-${variant} border-0`;
  document.getElementById('appToastMsg').textContent = msg;
  bootstrap.Toast.getOrCreateInstance(el, { delay: 2600 }).show();
}

async function apiFetch(url, opts = {}) {
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

// -------------------- Theme (Light / Dark) --------------------
function applyTheme(theme) {
  const t = theme === 'dark' ? 'dark' : 'light';
  document.documentElement.setAttribute('data-bs-theme', t);
  localStorage.setItem('outlet_agro_theme', t);
  if (state.currentView === 'dashboard' && state.user) {
    renderDashboardCharts();
  }
}

function toggleTheme() {
  const current = document.documentElement.getAttribute('data-bs-theme') || 'light';
  applyTheme(current === 'dark' ? 'light' : 'dark');
}

// -------------------- Sidebar & Navigation --------------------
function toggleSidebarFold() {
  if (window.innerWidth < 992) {
    toggleMobileSidebar(false);
    return;
  }
  document.body.classList.toggle('sidebar-folded');
}

function toggleMobileSidebar(open) {
  document.body.classList.toggle('sidebar-open', open);
}

function toggleSubmenu(linkEl, menuId) {
  const menu = document.getElementById(menuId);
  const expanded = linkEl.getAttribute('aria-expanded') === 'true';
  linkEl.setAttribute('aria-expanded', String(!expanded));
  menu.classList.toggle('show', !expanded);
}

function switchView(viewName) {
  if (state.user && state.user.role !== 'admin' && viewName !== 'kasir') {
    viewName = 'kasir';
  }
  state.currentView = viewName;
  document.querySelectorAll('.app-view').forEach(el => el.classList.add('d-none'));
  const target = document.getElementById(`view-${viewName}`);
  if (target) target.classList.remove('d-none');

  document.querySelectorAll('.sidebar .nav-item').forEach(el => el.classList.remove('active'));
  document.querySelectorAll('.sidebar .sub-menu .nav-link').forEach(el => el.classList.remove('active'));

  const directNav = document.querySelector(`.sidebar .nav-item[data-view="${viewName}"]`);
  if (directNav) directNav.classList.add('active');

  const subNav = document.querySelector(`.sidebar .sub-menu .nav-link[data-subview="${viewName}"]`);
  if (subNav) {
    subNav.classList.add('active');
    const grp = document.getElementById('navGroupRekap');
    if (grp) grp.classList.add('active');
  }

  toggleMobileSidebar(false);

  switch (viewName) {
    case 'dashboard': renderDashboard(); break;
    case 'kasir': renderKasirInit(); break;
    case 'pending': renderPending(); break;
    case 'katalog': renderKatalog(); break;
    case 'rekap': renderRekap(); break;
    case 'bulanan': renderBulanan(); break;
    case 'taktis': renderTaktis(); break;
    case 'keuangan': renderKeuangan(); break;
    case 'users': renderUsers(); break;
    case 'sistem': renderSistem(); break;
  }
  lucide.createIcons();
}

function applyRoleVisibility() {
  const isAdmin = state.user && state.user.role === 'admin';
  document.querySelectorAll('.admin-only').forEach(el => {
    el.classList.toggle('d-none', !isAdmin);
  });
}

function requestAdminView(viewName) {
  if (state.adminUnlocked) {
    switchView(viewName);
    return;
  }
  state.pendingAdminView = viewName;
  document.getElementById('adminPinInput').value = '';
  document.getElementById('adminPinError').classList.add('d-none');
  bootstrap.Modal.getOrCreateInstance(document.getElementById('adminPinModal')).show();
}

async function submitAdminPin(e) {
  e.preventDefault();
  const pin = document.getElementById('adminPinInput').value;
  try {
    await apiFetch('/api/admin/verify-pin', { method: 'POST', body: JSON.stringify({ pin }) });
    state.adminUnlocked = true;
    bootstrap.Modal.getInstance(document.getElementById('adminPinModal')).hide();
    showToast('Akses admin dibuka', 'success');
    if (state.pendingAdminView) {
      switchView(state.pendingAdminView);
      state.pendingAdminView = null;
    }
  } catch (err) {
    const errEl = document.getElementById('adminPinError');
    errEl.textContent = err.message;
    errEl.classList.remove('d-none');
  }
}

// -------------------- Auth & Bootstrap --------------------
async function initApp() {
  const savedTheme = localStorage.getItem('outlet_agro_theme') || 'light';
  applyTheme(savedTheme);
  lucide.createIcons();

  try {
    const me = await apiFetch('/api/me');
    if (me.authenticated) {
      await loadBootstrap();
      showAppShell();
    } else {
      showAuthScreen();
    }
  } catch {
    showAuthScreen();
  }
}

function showAuthScreen() {
  document.getElementById('authScreen').classList.remove('d-none');
  document.getElementById('appShell').classList.add('d-none');
  const savedEmail = localStorage.getItem('outlet_agro_remember_email');
  if (savedEmail) {
    document.getElementById('loginEmail').value = savedEmail;
    document.getElementById('loginRememberMe').checked = true;
  }
  lucide.createIcons();
}

function showAppShell() {
  document.getElementById('authScreen').classList.add('d-none');
  document.getElementById('appShell').classList.remove('d-none');
  lucide.createIcons();
}

async function handleLogin(e) {
  e.preventDefault();
  const btn = document.getElementById('btnLoginSubmit');
  const errEl = document.getElementById('loginError');
  errEl.classList.add('d-none');
  btn.disabled = true;
  btn.textContent = 'Memproses...';

  try {
    const email = document.getElementById('loginEmail').value.trim();
    const password = document.getElementById('loginPassword').value;
    const rememberMe = document.getElementById('loginRememberMe').checked;
    await apiFetch('/api/login', { method: 'POST', body: JSON.stringify({ email, password, rememberMe }) });
    if (rememberMe) {
      localStorage.setItem('outlet_agro_remember_email', email);
    } else {
      localStorage.removeItem('outlet_agro_remember_email');
    }
    await loadBootstrap();
    showAppShell();
    showToast('Berhasil login ke OutletAgro!', 'success');
  } catch (err) {
    errEl.textContent = err.message;
    errEl.classList.remove('d-none');
  } finally {
    btn.disabled = false;
    btn.textContent = 'Masuk';
  }
}

async function handleLogout() {
  await apiFetch('/api/logout', { method: 'POST' }).catch(() => {});
  state.user = null;
  state.adminUnlocked = false;
  showAuthScreen();
}

async function loadBootstrap() {
  const data = await apiFetch('/api/bootstrap');
  state.user = data.user;
  state.categories = data.categories || [];
  state.products = data.products || [];
  state.transactions = data.transactions || [];
  state.danaKeuangan = data.danaKeuangan || [];
  state.danaTaktisRecords = data.danaTaktisRecords || {};
  state.users = data.users || [];
  state.settings = data.settings || { receiptWidth: '42', receiptTheme: 'standard' };
  const dbEl = document.getElementById('dbEngineText');
  if (dbEl && data.dbEngine) dbEl.textContent = data.dbEngine;
  if (!state.settings.receiptTheme) state.settings.receiptTheme = 'standard';

  document.documentElement.style.setProperty('--rcpt-w', `${state.settings.receiptWidth || '42'}mm`);
  document.getElementById('rcptWidthSelect').value = state.settings.receiptWidth || '42';

  updateProfileHeaderUI();
  applyRoleVisibility();

  // Pick latest date with sales if today has none, so dashboard/rekap feels alive immediately
  const today = new Date().toISOString().slice(0, 10);
  const hasToday = state.transactions.some(t => t.date === today && t.status === 'LUNAS');
  if (!hasToday && state.transactions.length > 0) {
    const lunasDates = state.transactions.filter(t => t.status === 'LUNAS' && t.date).map(t => t.date).sort();
    if (lunasDates.length > 0) {
      state.selectedDate = lunasDates[lunasDates.length - 1];
      state.selectedMonth = state.selectedDate.slice(0, 7);
    }
  }

  const hdrDate = document.getElementById('headerFilterDate');
  if (hdrDate) hdrDate.value = state.selectedDate;
  document.getElementById('rekapDateInput').value = state.selectedDate;
  document.getElementById('taktisDateInput').value = state.selectedDate;
  document.getElementById('filterMonth').value = state.selectedMonth;
  document.getElementById('txDate').value = today;
  document.getElementById('kasDate').value = today;

  populateCategorySelect();
  updatePendingBadges();
  initPosRows();
  const initialView = (state.user && state.user.role !== 'admin') ? 'kasir' : (state.currentView || 'dashboard');
  switchView(initialView);
  startSpeedtestMonitor();
}

function updateProfileHeaderUI() {
  if (!state.user) return;
  document.getElementById('userProfileName').textContent = state.user.name || 'User';
  document.getElementById('userProfileEmail').textContent = state.user.email || '';
  const roleEl = document.getElementById('userProfileRole');
  if (roleEl) {
    roleEl.textContent = (state.user.role || 'kasir').toUpperCase();
    roleEl.className = `badge ${state.user.role === 'admin' ? 'badge-soft-primary' : 'badge-soft-info'}`;
  }
  document.getElementById('userAvatarInitial').textContent = (state.user.name || 'U')[0].toUpperCase();
}

function populateCategorySelect() {
  const opts = `<option value="">-- Pilih Kategori --</option>` +
    state.categories.map(c => `<option value="${esc(c)}">${esc(c)}</option>`).join('');

  const sel = document.getElementById('prodCategory');
  if (sel) {
    const prev = sel.value;
    sel.innerHTML = opts;
    if (prev) sel.value = prev;
  }
  const customSel = document.getElementById('customItemCategory');
  if (customSel) {
    const prev = customSel.value;
    customSel.innerHTML = opts;
    if (prev) customSel.value = prev;
  }
}

function updatePendingBadges() {
  const pending = state.transactions.filter(t => t.status === 'BELUM_BAYAR');
  document.getElementById('sidebarPendingBadge').textContent = pending.length;
  document.getElementById('notifPendingDot').style.display = pending.length > 0 ? 'block' : 'none';
}

function onGlobalDateChange(val) {
  if (!val) return;
  state.selectedDate = val;
  state.selectedMonth = val.slice(0, 7);
  const hdrDate = document.getElementById('headerFilterDate');
  if (hdrDate) hdrDate.value = val;
  document.getElementById('rekapDateInput').value = val;
  document.getElementById('taktisDateInput').value = val;
  document.getElementById('filterMonth').value = state.selectedMonth;
  if (state.currentView === 'dashboard') renderDashboard();
  if (state.currentView === 'rekap') renderRekap();
  if (state.currentView === 'bulanan') renderBulanan();
  if (state.currentView === 'taktis') renderTaktis();
}

let speedtestTimer = null;
let speedtestBusy = false;

function startSpeedtestMonitor() {
  runSpeedtest(true);
  if (speedtestTimer) clearInterval(speedtestTimer);
  speedtestTimer = setInterval(() => runSpeedtest(false), 2000);
}

async function runSpeedtest(force = false) {
  if (speedtestBusy && !force) return;
  const mbpsEl = document.getElementById('speedMbps');
  const pingEl = document.getElementById('speedPing');
  const dotEl = document.getElementById('speedDot');
  if (!mbpsEl) return;

  speedtestBusy = true;
  try {
    const p0 = performance.now();
    await fetch(`/api/speedtest/ping?_=${Date.now()}`, { cache: 'no-store' });
    const pingMs = Math.max(1, Math.round(performance.now() - p0));

    const d0 = performance.now();
    const res = await fetch(`/api/speedtest/download?_=${Date.now()}`, { cache: 'no-store' });
    const blob = await res.blob();
    const elapsedSec = Math.max(0.002, (performance.now() - d0) / 1000);
    const mbps = (blob.size * 8) / elapsedSec / 1_000_000;

    const conn = navigator.connection || navigator.mozConnection || navigator.webkitConnection;
    const netTag = conn && conn.effectiveType ? ` (${conn.effectiveType.toUpperCase()})` : '';

    mbpsEl.textContent = `${mbps >= 100 ? mbps.toFixed(0) : mbps.toFixed(1)} Mbps`;
    if (pingEl) pingEl.textContent = `${pingMs} ms${netTag}`;

    if (dotEl) {
      const cls = pingMs > 250 || mbps < 2 ? ' bad' : (pingMs > 100 || mbps < 10 ? ' warn' : '');
      dotEl.className = `speed-dot live-pulse${cls}`;
    }
  } catch {
    mbpsEl.textContent = 'Offline';
    if (pingEl) pingEl.textContent = '-- ms';
    if (dotEl) dotEl.className = 'speed-dot bad';
  } finally {
    speedtestBusy = false;
  }
}

// -------------------- 1. DASHBOARD --------------------
function renderDashboard() {
  const monthPrefix = state.selectedMonth;
  const monthLunas = state.transactions.filter(t => t.status === 'LUNAS' && (t.date || '').startsWith(monthPrefix));
  const dayLunas = state.transactions.filter(t => t.status === 'LUNAS' && t.date === state.selectedDate);
  const pending = state.transactions.filter(t => t.status === 'BELUM_BAYAR');

  const monthOmset = monthLunas.reduce((s, t) => s + (t.total || 0), 0);
  const dayTunai = dayLunas.filter(t => t.payment === 'Tunai').reduce((s, t) => s + (t.total || 0), 0);
  const dayQris = dayLunas.filter(t => t.payment === 'QRIS').reduce((s, t) => s + (t.total || 0), 0);
  const pendingTotal = pending.reduce((s, t) => s + (t.total || 0), 0);

  document.getElementById('dashMonthLabel').textContent = monthPrefix;
  document.getElementById('dashMonthOmset').textContent = fmtRp(monthOmset);
  document.getElementById('dashMonthTrx').textContent = `${monthLunas.length} transaksi lunas`;

  document.getElementById('dashDayOmset').textContent = fmtRp(dayTunai + dayQris);
  document.getElementById('dashDayBreakdown').textContent = `Tunai: ${fmtRp(dayTunai)} | QRIS: ${fmtRp(dayQris)}`;

  document.getElementById('dashPendingCount').textContent = pending.length;
  document.getElementById('dashPendingTotal').textContent = `Tagihan: ${fmtRp(pendingTotal)}`;
  document.getElementById('dashProductCount').textContent = state.products.length;

  const recent = [...state.transactions].slice(-8).reverse();
  const tbody = document.getElementById('dashRecentTable');
  tbody.innerHTML = recent.map(t => {
    const itemsStr = (t.items || []).map(i => `${esc(i.description)} (${fmtQty(i.qty)} ${esc(i.satuan)})`).join(', ');
    const badge = t.status === 'BELUM_BAYAR'
      ? `<span class="badge bg-warning text-dark">Belum Bayar</span>`
      : (t.payment === 'QRIS'
        ? `<span class="badge bg-info text-dark">QRIS</span>`
        : `<span class="badge bg-success">Tunai</span>`);
    return `<tr>
      <td><div class="fw-semibold">${esc(t.id)}</div><div class="small text-muted">${esc(t.date)} ${esc(t.timestamp)}</div></td>
      <td>${esc(t.customer || '-')}</td>
      <td class="small">${itemsStr || '-'}</td>
      <td>${badge}</td>
      <td class="text-end fw-semibold">${fmtRp(t.total)}</td>
    </tr>`;
  }).join('') || `<tr><td colspan="5" class="text-center text-muted py-4">Belum ada transaksi.</td></tr>`;

  renderDashboardCharts();
}

function renderDashboardCharts() {
  const isDark = document.documentElement.getAttribute('data-bs-theme') === 'dark';
  const textColor = isDark ? '#7987a1' : '#7987a1';
  const gridColor = isDark ? '#172340' : '#e9ecef';

  const monthPrefix = state.selectedMonth;
  const monthLunas = state.transactions.filter(t => t.status === 'LUNAS' && (t.date || '').startsWith(monthPrefix));

  // Daily Tunai vs QRIS
  const byDay = {};
  monthLunas.forEach(t => {
    const d = (t.date || '').slice(8, 10);
    if (!d) return;
    if (!byDay[d]) byDay[d] = { tunai: 0, qris: 0 };
    if (t.payment === 'QRIS') byDay[d].qris += (t.total || 0);
    else byDay[d].tunai += (t.total || 0);
  });
  const days = Object.keys(byDay).sort();
  const tunaiSeries = days.map(d => Math.round(byDay[d].tunai));
  const qrisSeries = days.map(d => Math.round(byDay[d].qris));

  if (state.charts.daily) state.charts.daily.destroy();
  state.charts.daily = new ApexCharts(document.querySelector('#chartDailyRevenue'), {
    chart: { type: 'bar', height: 280, stacked: true, toolbar: { show: false }, background: 'transparent', fontFamily: 'Roboto, sans-serif' },
    theme: { mode: isDark ? 'dark' : 'light' },
    colors: ['#6571ff', '#66d1d1'],
    series: [
      { name: 'Tunai', data: tunaiSeries },
      { name: 'QRIS', data: qrisSeries },
    ],
    xaxis: { categories: days.map(d => `Tgl ${d}`), labels: { style: { colors: textColor } } },
    yaxis: { labels: { style: { colors: textColor }, formatter: v => 'Rp ' + Math.round(v / 1000) + 'k' } },
    grid: { borderColor: gridColor, strokeDashArray: 3 },
    plotOptions: { bar: { borderRadius: 3, columnWidth: '55%' } },
    dataLabels: { enabled: false },
    tooltip: { y: { formatter: v => fmtRp(v) } },
    legend: { position: 'top', labels: { colors: textColor } },
  });
  state.charts.daily.render();

  // Category Donut
  const catMap = {};
  monthLunas.forEach(t => (t.items || []).forEach(it => {
    const k = it.category || 'Lainnya';
    catMap[k] = (catMap[k] || 0) + (it.total || 0);
  }));
  const sortedCats = Object.entries(catMap).sort((a, b) => b[1] - a[1]).slice(0, 6);

  if (state.charts.category) state.charts.category.destroy();
  state.charts.category = new ApexCharts(document.querySelector('#chartCategoryDonut'), {
    chart: { type: 'donut', height: 280, background: 'transparent', fontFamily: 'Roboto, sans-serif' },
    theme: { mode: isDark ? 'dark' : 'light' },
    colors: ['#6571ff', '#05a34a', '#66d1d1', '#fbbc06', '#ff3366', '#7987a1'],
    labels: sortedCats.length ? sortedCats.map(x => x[0]) : ['Belum Ada Data'],
    series: sortedCats.length ? sortedCats.map(x => Math.round(x[1])) : [1],
    legend: { position: 'bottom', labels: { colors: textColor } },
    dataLabels: { enabled: false },
    stroke: { width: 0 },
    tooltip: { y: { formatter: v => fmtRp(v) } },
  });
  state.charts.category.render();
}

// -------------------- 2. KASIR / MODERN POS --------------------
function initPosRows() {
  renderPosCatalog();
  renderPosCart();
  selectPosPayment(state.posPayment || 'Tunai');
}

function renderKasirInit() {
  renderPosCatalog();
  renderPosCart();
}

function refreshPosCatalogOptions() {
  renderPosCatalog();
}

function selectPosCategory(cat) {
  state.posActiveCategory = cat;
  renderPosCatalog();
}

function renderPosCatalog() {
  const pillsWrap = document.getElementById('posCategoryPills');
  const grid = document.getElementById('posProductGrid');
  if (!pillsWrap || !grid) return;

  const usedCats = Array.from(new Set(state.products.map(p => p.category))).sort();
  const pills = ['ALL', ...usedCats];
  pillsWrap.innerHTML = pills.map(c => `
    <button type="button" class="pos-cat-pill ${state.posActiveCategory === c ? 'active' : ''}" onclick="selectPosCategory('${esc(c)}')">
      ${c === 'ALL' ? `Semua (${state.products.length})` : esc(c)}
    </button>
  `).join('');

  const q = (document.getElementById('posCatalogSearch')?.value || '').toLowerCase();
  const filtered = state.products
    .filter(p => state.posActiveCategory === 'ALL' || p.category === state.posActiveCategory)
    .filter(p => !q || p.name.toLowerCase().includes(q) || p.category.toLowerCase().includes(q))
    .sort((a, b) => a.name.localeCompare(b.name));

  grid.innerHTML = filtered.map(p => {
    const inCart = state.posCart.find(c => c.productId === p.id);
    return `
      <div class="pos-prod-card ${inCart ? 'in-cart' : ''}" onclick="addProductToCart('${esc(p.id)}')">
        ${inCart ? `<span class="pos-prod-qty-badge">${fmtQty(inCart.qty)}</span>` : ''}
        <div>
          <span class="badge badge-soft-primary mb-2" style="font-size:10.5px">${esc(p.category)}</span>
          <div class="fw-semibold" style="font-size:13.5px;line-height:1.3">${esc(p.name)}</div>
        </div>
        <div class="d-flex justify-content-between align-items-end mt-2 pt-1">
          <div class="fw-bold text-primary" style="font-size:14px">${fmtRp(p.price)}</div>
          <span class="small text-muted">/${esc(p.satuan)}</span>
        </div>
      </div>
    `;
  }).join('') || `<div class="text-center text-muted py-5 w-100">Produk tidak ditemukan. Gunakan tombol <strong>Item Bebas</strong> di kanan atas.</div>`;
}

function addProductToCart(prodId) {
  const p = state.products.find(x => x.id === prodId);
  if (!p) return;
  const existing = state.posCart.find(c => c.productId === p.id);
  if (existing) {
    existing.qty = Number((existing.qty + 1).toFixed(3));
    existing.total = Math.round(existing.qty * existing.price);
  } else {
    state.posCart.push({
      uid: 'C-' + Date.now() + '-' + Math.random().toString(36).slice(2, 6),
      productId: p.id,
      description: p.name,
      category: p.category,
      satuan: p.satuan || 'pcs',
      qty: 1,
      price: p.price,
      total: Math.round(p.price),
    });
  }
  renderPosCatalog();
  renderPosCart();
}

function openCustomItemModal() {
  document.getElementById('customItemForm').reset();
  document.getElementById('customItemQty').value = '1';
  document.getElementById('customItemSatuan').value = 'pcs';
  populateCategorySelect();
  bootstrap.Modal.getOrCreateInstance(document.getElementById('customItemModal')).show();
}

function addCustomItemToCart(e) {
  e.preventDefault();
  const qty = parseFloat(document.getElementById('customItemQty').value) || 1;
  const price = parseFloat(document.getElementById('customItemPrice').value) || 0;
  state.posCart.push({
    uid: 'C-' + Date.now() + '-' + Math.random().toString(36).slice(2, 6),
    productId: null,
    description: document.getElementById('customItemDesc').value.trim(),
    category: document.getElementById('customItemCategory').value || 'Produk Outlet',
    satuan: document.getElementById('customItemSatuan').value.trim() || 'pcs',
    qty,
    price,
    total: Math.round(qty * price),
  });
  bootstrap.Modal.getInstance(document.getElementById('customItemModal'))?.hide();
  renderPosCart();
}

function stepCartQty(uid, delta) {
  const item = state.posCart.find(c => c.uid === uid);
  if (!item) return;
  const next = Number((item.qty + delta).toFixed(3));
  if (next <= 0) {
    removeCartItem(uid);
    return;
  }
  item.qty = next;
  item.total = Math.round(item.qty * item.price);
  renderPosCatalog();
  renderPosCart();
}

function setCartQty(uid, val) {
  const item = state.posCart.find(c => c.uid === uid);
  if (!item) return;
  const qty = parseFloat(val);
  if (isNaN(qty) || qty < 0) return;
  item.qty = qty;
  item.total = Math.round(item.qty * item.price);
  updatePosTotalsOnly();
  renderPosCatalog();
}

function setCartPrice(uid, val) {
  const item = state.posCart.find(c => c.uid === uid);
  if (!item) return;
  const price = parseFloat(val);
  if (isNaN(price) || price < 0) return;
  item.price = price;
  item.total = Math.round(item.qty * item.price);
  updatePosTotalsOnly();
}

function removeCartItem(uid) {
  state.posCart = state.posCart.filter(c => c.uid !== uid);
  renderPosCatalog();
  renderPosCart();
}

function clearCart() {
  state.posCart = [];
  document.getElementById('txCustomer').value = '';
  document.getElementById('txNote').value = '';
  const cashEl = document.getElementById('posCashReceived');
  if (cashEl) cashEl.value = '';
  renderPosCatalog();
  renderPosCart();
}

function renderPosCart() {
  const listEl = document.getElementById('posCartList');
  const countEl = document.getElementById('posCartCount');
  if (!listEl) return;

  countEl.textContent = `${state.posCart.length} Item`;

  if (state.posCart.length === 0) {
    listEl.innerHTML = `
      <div class="text-center text-muted py-4 border rounded" style="border-style:dashed !important">
        <div class="small fw-medium mb-1">Keranjang masih kosong</div>
        <div style="font-size:12px">Klik produk di sebelah kiri untuk mulai transaksi</div>
      </div>
    `;
  } else {
    listEl.innerHTML = state.posCart.map(item => `
      <div class="pos-cart-item">
        <div class="d-flex justify-content-between align-items-start gap-2 mb-2">
          <div>
            <div class="fw-semibold" style="font-size:13px">${esc(item.description)}</div>
            <div class="text-muted" style="font-size:11px">${esc(item.category)}</div>
          </div>
          <button type="button" class="btn btn-sm btn-link text-danger p-0 lh-1" onclick="removeCartItem('${esc(item.uid)}')" title="Hapus">&times;</button>
        </div>
        <div class="d-flex justify-content-between align-items-center gap-2">
          <div class="d-flex align-items-center gap-2">
            <div class="pos-qty-stepper">
              <button type="button" onclick="stepCartQty('${esc(item.uid)}', -1)">-</button>
              <input type="number" step="any" min="0" value="${item.qty}" onchange="setCartQty('${esc(item.uid)}', this.value)">
              <button type="button" onclick="stepCartQty('${esc(item.uid)}', 1)">+</button>
            </div>
            <span class="small text-muted">${esc(item.satuan)}</span>
          </div>
          <div class="d-flex align-items-center gap-1">
            <span class="small text-muted">@</span>
            <input type="number" class="form-control form-control-sm text-end py-0 px-1" style="width:76px;font-size:12px" min="0" step="100" value="${item.price}" onchange="setCartPrice('${esc(item.uid)}', this.value)">
          </div>
          <div class="fw-bold text-primary small text-end" style="min-width:74px" id="sub-${esc(item.uid)}">${fmtRp(item.total)}</div>
        </div>
      </div>
    `).join('');
  }
  updatePosTotalsOnly();
}

function getPosGrandTotal() {
  return state.posCart.reduce((s, it) => s + (Number(it.total) || 0), 0);
}

function updatePosTotalsOnly() {
  state.posCart.forEach(item => {
    const el = document.getElementById(`sub-${item.uid}`);
    if (el) el.textContent = fmtRp(item.total);
  });
  document.getElementById('posGrandTotal').textContent = fmtRp(getPosGrandTotal());
  updateCashChange();
}

function selectPosPayment(method) {
  state.posPayment = method;
  document.getElementById('tilePayTunai').className = 'pos-pay-tile' + (method === 'Tunai' ? ' active-tunai' : '');
  document.getElementById('tilePayQRIS').className = 'pos-pay-tile' + (method === 'QRIS' ? ' active-qris' : '');
  document.getElementById('tilePayPending').className = 'pos-pay-tile' + (method === 'BELUM_BAYAR' ? ' active-pending' : '');
  document.getElementById('posCashBox').style.display = method === 'Tunai' ? 'block' : 'none';
  updateCashChange();
}

function setQuickCash(val) {
  const input = document.getElementById('posCashReceived');
  if (!input) return;
  input.value = val === 'exact' ? getPosGrandTotal() : val;
  updateCashChange();
}

function updateCashChange() {
  const changeEl = document.getElementById('posCashChange');
  const cashInput = document.getElementById('posCashReceived');
  if (!changeEl || !cashInput) return;
  const total = getPosGrandTotal();
  const received = parseFloat(cashInput.value) || 0;
  if (!cashInput.value) {
    changeEl.textContent = 'Rp 0';
    changeEl.className = 'fw-bold text-muted';
    return;
  }
  const diff = received - total;
  changeEl.textContent = diff < 0 ? `Kurang ${fmtRp(Math.abs(diff))}` : fmtRp(diff);
  changeEl.className = `fw-bold ${diff < 0 ? 'text-danger' : 'text-success'}`;
}

async function submitPosCheckout(shouldPrint) {
  if (state.posCart.length === 0) {
    showToast('Keranjang masih kosong! Pilih produk terlebih dahulu.', 'warning');
    return;
  }
  const items = state.posCart
    .filter(it => it.qty > 0 || it.total > 0)
    .map(it => ({
      description: it.description,
      category: it.category || 'Produk Outlet',
      qty: it.qty || 1,
      satuan: it.satuan || 'pcs',
      price: it.price || 0,
      total: it.total || Math.round((it.qty || 1) * (it.price || 0)),
    }));
  if (items.length === 0) {
    showToast('Pastikan jumlah item lebih dari 0', 'warning');
    return;
  }

  const payOpt = state.posPayment || 'Tunai';
  const date = document.getElementById('txDate').value || new Date().toISOString().slice(0, 10);
  const payload = {
    date,
    orderDate: date,
    customer: document.getElementById('txCustomer').value.trim() || '-',
    note: document.getElementById('txNote').value.trim(),
    status: payOpt === 'BELUM_BAYAR' ? 'BELUM_BAYAR' : 'LUNAS',
    payment: payOpt === 'BELUM_BAYAR' ? null : payOpt,
    items,
  };

  const b1 = document.getElementById('btnSubmitTxPrint');
  const b2 = document.getElementById('btnSubmitTx');
  b1.disabled = true;
  b2.disabled = true;
  try {
    const saved = await apiFetch('/api/transactions', { method: 'POST', body: JSON.stringify(payload) });
    state.transactions.push(saved);
    updatePendingBadges();
    clearCart();
    showToast(`Transaksi ${saved.id} berhasil disimpan (${fmtRp(saved.total)})`, 'success');
    if (shouldPrint) {
      setTimeout(() => printReceipt(saved.id), 150);
    }
  } catch (err) {
    showToast(err.message, 'danger');
  } finally {
    b1.disabled = false;
    b2.disabled = false;
  }
}

// -------------------- 3. PESANAN BELUM BAYAR --------------------
function renderPending() {
  const q = (document.getElementById('pendingSearch').value || '').toLowerCase();
  const list = state.transactions
    .filter(t => t.status === 'BELUM_BAYAR')
    .filter(t => !q || (t.customer || '').toLowerCase().includes(q) || (t.id || '').toLowerCase().includes(q) ||
      (t.items || []).some(i => (i.description || '').toLowerCase().includes(q)))
    .reverse();

  document.getElementById('pendingCountBadge').textContent = `${list.length} Pesanan`;
  const tbody = document.getElementById('pendingTableBody');
  tbody.innerHTML = list.map(t => {
    const itemsHtml = (t.items || []).map(i => `<div>&bull; ${esc(i.description)} (${fmtQty(i.qty)} ${esc(i.satuan)})</div>`).join('');
    return `<tr>
      <td><div class="fw-semibold">${esc(t.id)}</div><div class="small text-muted">Dipesan: ${esc(t.orderDate || t.date)}<br>Jam: ${esc(t.timestamp)}</div></td>
      <td><div class="fw-medium">${esc(t.customer || '-')}</div>${t.note ? `<div class="small text-muted">Ket: ${esc(t.note)}</div>` : ''}</td>
      <td class="small">${itemsHtml}</td>
      <td class="text-end fw-bold text-warning">${fmtRp(t.total)}</td>
      <td class="text-end">
        <div class="btn-group btn-group-sm">
          <button class="btn btn-success" onclick="settleOrder('${esc(t.id)}','Tunai')">Tunai</button>
          <button class="btn btn-info" onclick="settleOrder('${esc(t.id)}','QRIS')">QRIS</button>
          <button class="btn btn-outline-secondary" onclick="printReceipt('${esc(t.id)}')">Struk</button>
          <button class="btn btn-outline-danger" onclick="deleteTransaction('${esc(t.id)}')">Batal</button>
        </div>
      </td>
    </tr>`;
  }).join('') || `<tr><td colspan="5" class="text-center text-muted py-4">Tidak ada pesanan belum bayar.</td></tr>`;
}

function settleOrder(id, payment) {
  const tx = state.transactions.find(t => t.id === id);
  if (!tx) return;
  document.getElementById('settleTxId').value = tx.id;
  document.getElementById('settleTxLabel').textContent = tx.id;
  document.getElementById('settleCustomerLabel').textContent = tx.customer || '-';
  document.getElementById('settleTotalLabel').textContent = fmtRp(tx.total);
  document.getElementById('settlePaymentSelect').value = payment === 'QRIS' ? 'QRIS' : 'Tunai';
  document.getElementById('settleDateInput').value = new Date().toISOString().slice(0, 10);
  bootstrap.Modal.getOrCreateInstance(document.getElementById('settleModal')).show();
}

async function confirmSettleOrder(e) {
  e.preventDefault();
  const id = document.getElementById('settleTxId').value;
  const payment = document.getElementById('settlePaymentSelect').value;
  const settledDate = document.getElementById('settleDateInput').value || new Date().toISOString().slice(0, 10);
  const btn = document.getElementById('btnConfirmSettle');
  btn.disabled = true;
  try {
    const updated = await apiFetch(`/api/transactions/${encodeURIComponent(id)}/settle`, {
      method: 'POST',
      body: JSON.stringify({ payment, settledDate }),
    });
    const idx = state.transactions.findIndex(t => t.id === id);
    if (idx >= 0) state.transactions[idx] = updated;
    bootstrap.Modal.getInstance(document.getElementById('settleModal'))?.hide();
    updatePendingBadges();
    onGlobalDateChange(settledDate);
    renderPending();
    showToast(`Pesanan ${id} dilunasi (${payment}) → masuk Rekap Harian ${settledDate}!`, 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  } finally {
    btn.disabled = false;
  }
}

async function deleteTransaction(id) {
  if (!confirm(`Hapus transaksi ${id}?`)) return;
  try {
    await apiFetch(`/api/transactions/${encodeURIComponent(id)}`, { method: 'DELETE' });
    state.transactions = state.transactions.filter(t => t.id !== id);
    updatePendingBadges();
    if (state.currentView === 'pending') renderPending();
    if (state.currentView === 'rekap') renderRekap();
    if (state.currentView === 'dashboard') renderDashboard();
    showToast(`Transaksi ${id} dihapus`, 'secondary');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

// -------------------- 4. KATALOG PRODUK --------------------
function renderKatalog() {
  const q = (document.getElementById('searchKatalog').value || '').toLowerCase();
  const list = state.products
    .filter(p => !q || p.name.toLowerCase().includes(q) || p.category.toLowerCase().includes(q))
    .sort((a, b) => a.name.localeCompare(b.name));

  const tbody = document.getElementById('katalogTableBody');
  tbody.innerHTML = list.map(p => `<tr>
    <td class="fw-medium">${esc(p.name)}</td>
    <td><span class="badge badge-soft-primary">${esc(p.category)}</span></td>
    <td>${esc(p.satuan)}</td>
    <td class="text-end fw-semibold">${fmtRp(p.price)}</td>
    <td class="text-end">
      <button class="btn btn-sm btn-outline-primary me-1" onclick="editProduct('${esc(p.id)}')">Ubah</button>
      <button class="btn btn-sm btn-outline-danger" onclick="deleteProduct('${esc(p.id)}')">Hapus</button>
    </td>
  </tr>`).join('') || `<tr><td colspan="5" class="text-center text-muted py-4">Produk tidak ditemukan.</td></tr>`;
}

function openAddProductModal() {
  resetProductForm();
  document.getElementById('prodFormTitle').textContent = 'Tambah Produk Baru';
  document.getElementById('btnSaveProduct').textContent = '+ Simpan Produk';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('productModal')).show();
}

function editProduct(id) {
  const p = state.products.find(x => x.id === id);
  if (!p) return;
  document.getElementById('prodId').value = p.id;
  document.getElementById('prodName').value = p.name;
  document.getElementById('prodCategory').value = p.category;
  document.getElementById('prodSatuan').value = p.satuan;
  document.getElementById('prodPrice').value = p.price;
  document.getElementById('prodFormTitle').textContent = `Ubah Produk (${p.id})`;
  document.getElementById('btnSaveProduct').textContent = 'Simpan Perubahan';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('productModal')).show();
}

function resetProductForm() {
  document.getElementById('productForm').reset();
  document.getElementById('prodId').value = '';
  document.getElementById('prodSatuan').value = 'pcs';
}

async function saveProduct(e) {
  e.preventDefault();
  const payload = {
    id: document.getElementById('prodId').value,
    name: document.getElementById('prodName').value.trim(),
    category: document.getElementById('prodCategory').value,
    satuan: document.getElementById('prodSatuan').value.trim() || 'pcs',
    price: parseFloat(document.getElementById('prodPrice').value) || 0,
  };
  try {
    const saved = await apiFetch('/api/products', { method: 'POST', body: JSON.stringify(payload) });
    const idx = state.products.findIndex(x => x.id === saved.id);
    if (idx >= 0) state.products[idx] = saved;
    else state.products.push(saved);
    state.products.sort((a, b) => a.name.localeCompare(b.name));
    bootstrap.Modal.getInstance(document.getElementById('productModal'))?.hide();
    resetProductForm();
    renderKatalog();
    refreshPosCatalogOptions();
    showToast(`Produk "${saved.name}" tersimpan`, 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

function openCategoryModal() {
  document.getElementById('newCategoryName').value = '';
  renderCategoryList();
  bootstrap.Modal.getOrCreateInstance(document.getElementById('categoryModal')).show();
}

function renderCategoryList() {
  document.getElementById('catTotalCount').textContent = state.categories.length;
  const wrap = document.getElementById('categoryListContainer');
  wrap.innerHTML = state.categories.map(cat => `
    <div class="list-group-item d-flex justify-content-between align-items-center py-2 bg-transparent">
      <span class="small fw-medium">${esc(cat)}</span>
      <button type="button" class="btn btn-sm btn-link text-danger p-0 text-decoration-none" onclick="deleteCategory('${esc(cat)}')">Hapus</button>
    </div>
  `).join('') || `<div class="p-3 text-center text-muted small">Belum ada kategori.</div>`;
}

async function saveCategory(e) {
  e.preventDefault();
  const name = document.getElementById('newCategoryName').value.trim();
  if (!name) return;
  try {
    const res = await apiFetch('/api/categories', { method: 'POST', body: JSON.stringify({ name }) });
    state.categories = res.categories || state.categories;
    document.getElementById('newCategoryName').value = '';
    populateCategorySelect();
    document.getElementById('prodCategory').value = name;
    renderCategoryList();
    showToast(`Kategori "${name}" berhasil ditambahkan`, 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

async function deleteCategory(name) {
  if (!confirm(`Hapus kategori "${name}"?`)) return;
  try {
    const res = await apiFetch(`/api/categories/${encodeURIComponent(name)}`, { method: 'DELETE' });
    state.categories = res.categories || state.categories;
    populateCategorySelect();
    renderCategoryList();
    showToast(`Kategori "${name}" dihapus`, 'secondary');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

async function deleteProduct(id) {
  if (!confirm('Hapus produk ini dari katalog?')) return;
  try {
    await apiFetch(`/api/products/${encodeURIComponent(id)}`, { method: 'DELETE' });
    state.products = state.products.filter(x => x.id !== id);
    renderKatalog();
    refreshPosCatalogOptions();
    showToast('Produk dihapus', 'secondary');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

// -------------------- 5. REKAP HARIAN --------------------
function renderRekap() {
  const date = state.selectedDate;
  document.getElementById('rekapDateLabel').textContent = date;
  document.getElementById('rekapDateInput').value = date;

  const txs = state.transactions.filter(t => t.status === 'LUNAS' && t.date === date);
  const tunai = txs.filter(t => t.payment === 'Tunai').reduce((s, t) => s + (t.total || 0), 0);
  const qris = txs.filter(t => t.payment === 'QRIS').reduce((s, t) => s + (t.total || 0), 0);

  document.getElementById('rekapOmsetTotal').textContent = fmtRp(tunai + qris);
  document.getElementById('rekapQrisTotal').textContent = fmtRp(qris);
  document.getElementById('rekapTunaiTotal').textContent = fmtRp(tunai);

  const catAgg = {};
  txs.forEach(t => (t.items || []).forEach(it => {
    const k = it.category || 'Lainnya';
    if (!catAgg[k]) catAgg[k] = { qty: 0, tunai: 0, qris: 0, total: 0 };
    catAgg[k].qty += (it.qty || 0);
    if (t.payment === 'QRIS') catAgg[k].qris += (it.total || 0);
    else catAgg[k].tunai += (it.total || 0);
    catAgg[k].total += (it.total || 0);
  }));

  const catRows = Object.entries(catAgg).sort((a, b) => b[1].total - a[1].total);
  document.getElementById('rekapCategoryBody').innerHTML = catRows.map(([k, v]) => `<tr>
    <td class="fw-medium">${esc(k)}</td>
    <td class="text-end">${fmtQty(v.qty)}</td>
    <td class="text-end">${fmtRp(v.tunai)}</td>
    <td class="text-end">${fmtRp(v.qris)}</td>
    <td class="text-end fw-bold">${fmtRp(v.total)}</td>
  </tr>`).join('') || `<tr><td colspan="5" class="text-center text-muted py-3">Belum ada data penjualan lunas pada tanggal ini.</td></tr>`;

  document.getElementById('rekapTxBody').innerHTML = [...txs].reverse().map(t => {
    const itemsHtml = (t.items || []).map(i => `<div>&bull; ${esc(i.description)} (${fmtQty(i.qty)} ${esc(i.satuan)} &times; ${fmtRp(i.price)})</div>`).join('');
    const badge = t.payment === 'QRIS' ? `<span class="badge bg-info text-dark">QRIS</span>` : `<span class="badge bg-success">Tunai</span>`;
    return `<tr>
      <td><div class="fw-semibold">${esc(t.id)}</div><div class="small text-muted">${esc(t.timestamp)}</div></td>
      <td>${esc(t.customer || '-')}</td>
      <td class="small text-muted">${esc(t.note || '-')}</td>
      <td class="small">${itemsHtml}</td>
      <td>${badge}</td>
      <td class="text-end fw-bold">${fmtRp(t.total)}</td>
      <td class="text-end">
        <button class="btn btn-sm btn-outline-primary me-1" onclick="printReceipt('${esc(t.id)}')">Cetak</button>
        <button class="btn btn-sm btn-outline-danger" onclick="deleteTransaction('${esc(t.id)}')">Hapus</button>
      </td>
    </tr>`;
  }).join('') || `<tr><td colspan="7" class="text-center text-muted py-4">Belum ada transaksi lunas pada tanggal ini.</td></tr>`;
}

function copyRekapText() {
  const date = state.selectedDate;
  const txs = state.transactions.filter(t => t.status === 'LUNAS' && t.date === date);
  const tunai = txs.filter(t => t.payment === 'Tunai').reduce((s, t) => s + (t.total || 0), 0);
  const qris = txs.filter(t => t.payment === 'QRIS').reduce((s, t) => s + (t.total || 0), 0);
  const text = `REKAP HARIAN OUTLET AGRO (${date})\nTotal Omset: ${fmtRp(tunai + qris)}\nTunai: ${fmtRp(tunai)}\nQRIS: ${fmtRp(qris)}\nJumlah Nota: ${txs.length}`;
  navigator.clipboard.writeText(text).then(() => showToast('Ringkasan rekap disalin ke clipboard', 'success'));
}

function downloadCSV(filename, rows) {
  const csv = rows.map(r => r.map(cell => `"${String(cell ?? '').replace(/"/g, '""')}"`).join(',')).join('\r\n');
  const blob = new Blob(['\uFEFF' + csv], { type: 'text/csv;charset=utf-8;' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
}

function exportDailyPDF() {
  const date = state.selectedDate || new Date().toISOString().slice(0, 10);
  window.open(`/api/reports/daily-pdf?date=${encodeURIComponent(date)}`, '_blank');
  showToast(`Mengunduh PDF Rekap Harian (${date})...`, 'primary');
}

// -------------------- 6. REKAP BULANAN --------------------
function renderBulanan() {
  const ym = document.getElementById('filterMonth').value || state.selectedMonth;
  state.selectedMonth = ym;
  const [yr, mo] = ym.split('-').map(Number);
  const monthNames = ['Januari','Februari','Maret','April','Mei','Juni','Juli','Agustus','September','Oktober','November','Desember'];
  document.getElementById('bulananLabel').textContent = `${monthNames[(mo || 1) - 1]} ${yr}`;

  const txs = state.transactions.filter(t => t.status === 'LUNAS' && (t.date || '').startsWith(ym));
  const tunai = txs.filter(t => t.payment === 'Tunai').reduce((s, t) => s + (t.total || 0), 0);
  const qris = txs.filter(t => t.payment === 'QRIS').reduce((s, t) => s + (t.total || 0), 0);
  const totalOmset = tunai + qris;

  const byDate = {};
  txs.forEach(t => {
    if (!byDate[t.date]) byDate[t.date] = { count: 0, tunai: 0, qris: 0, total: 0 };
    byDate[t.date].count++;
    if (t.payment === 'QRIS') byDate[t.date].qris += (t.total || 0);
    else byDate[t.date].tunai += (t.total || 0);
    byDate[t.date].total += (t.total || 0);
  });
  const activeDays = Object.keys(byDate).length;

  document.getElementById('monthlyTotalOmset').textContent = fmtRp(totalOmset);
  document.getElementById('monthlyTrxCount').textContent = `${txs.length} Transaksi Lunas`;
  document.getElementById('monthlyTotalTunai').textContent = fmtRp(tunai);
  document.getElementById('monthlyTotalQris').textContent = fmtRp(qris);
  document.getElementById('monthlyAvgOmset').textContent = fmtRp(activeDays ? totalOmset / activeDays : 0);
  document.getElementById('monthlyActiveDays').textContent = `${activeDays} hari aktif beroperasi`;

  // Category Breakdown
  const catAgg = {};
  txs.forEach(t => (t.items || []).forEach(it => {
    const k = it.category || 'Lainnya';
    if (!catAgg[k]) catAgg[k] = { qty: 0, tunai: 0, qris: 0, total: 0 };
    catAgg[k].qty += (it.qty || 0);
    if (t.payment === 'QRIS') catAgg[k].qris += (it.total || 0);
    else catAgg[k].tunai += (it.total || 0);
    catAgg[k].total += (it.total || 0);
  }));
  const catRows = Object.entries(catAgg).sort((a, b) => b[1].total - a[1].total);
  document.getElementById('monthlyCatBody').innerHTML = catRows.map(([k, v]) => {
    const pct = totalOmset > 0 ? ((v.total / totalOmset) * 100).toFixed(1) : '0.0';
    return `<tr>
      <td class="fw-medium">${esc(k)}</td>
      <td class="text-end">${fmtQty(v.qty)}</td>
      <td class="text-end">${fmtRp(v.tunai)}</td>
      <td class="text-end">${fmtRp(v.qris)}</td>
      <td class="text-end fw-bold">${fmtRp(v.total)}</td>
      <td class="text-end"><span class="badge badge-soft-primary">${pct}%</span></td>
    </tr>`;
  }).join('') || `<tr><td colspan="6" class="text-center text-muted py-4">Belum ada penjualan pada bulan ini.</td></tr>`;

  // Calendar Grid
  const firstDow = new Date(yr, mo - 1, 1).getDay();
  const daysInMonth = new Date(yr, mo, 0).getDate();
  const grid = document.getElementById('calendarGrid');
  let html = '';
  for (let i = 0; i < firstDow; i++) html += `<div class="calendar-day empty-pad"></div>`;
  for (let d = 1; d <= daysInMonth; d++) {
    const dStr = `${ym}-${String(d).padStart(2, '0')}`;
    const info = byDate[dStr];
    if (info) {
      html += `<div class="calendar-day has-sales" onclick="openCalendarDetail('${dStr}')">
        <div class="d-flex justify-content-between align-items-center">
          <span class="fw-bold">${d}</span>
          <span class="badge badge-soft-primary">${info.count} nota</span>
        </div>
        <div>
          <div class="fw-bold text-primary small">${fmtRp(info.total)}</div>
          <div style="font-size:11px" class="text-muted">T: ${fmtRp(info.tunai)}<br>Q: ${fmtRp(info.qris)}</div>
        </div>
      </div>`;
    } else {
      html += `<div class="calendar-day" onclick="openCalendarDetail('${dStr}')">
        <span class="fw-medium text-muted">${d}</span>
        <span class="text-muted small">-</span>
      </div>`;
    }
  }
  grid.innerHTML = html;
}

function openCalendarDetail(dateStr) {
  document.getElementById('modalDetailDateTitle').textContent = dateStr;
  const txs = state.transactions.filter(t => t.status === 'LUNAS' && t.date === dateStr);
  const tunai = txs.filter(t => t.payment === 'Tunai').reduce((s, t) => s + (t.total || 0), 0);
  const qris = txs.filter(t => t.payment === 'QRIS').reduce((s, t) => s + (t.total || 0), 0);
  document.getElementById('modalDayOmset').textContent = fmtRp(tunai + qris);
  document.getElementById('modalDayTunai').textContent = fmtRp(tunai);
  document.getElementById('modalDayQris').textContent = fmtRp(qris);

  const divMap = {};
  const itemRows = [];
  txs.forEach(t => (t.items || []).forEach(it => {
    const k = it.category || 'Lainnya';
    if (!divMap[k]) divMap[k] = { qty: 0, tunai: 0, qris: 0, total: 0 };
    divMap[k].qty += (it.qty || 0);
    if (t.payment === 'QRIS') divMap[k].qris += (it.total || 0);
    else divMap[k].tunai += (it.total || 0);
    divMap[k].total += (it.total || 0);
    itemRows.push({ ...it, payment: t.payment });
  }));

  document.getElementById('modalDayDivisiBody').innerHTML = Object.entries(divMap).map(([k, v]) => `<tr>
    <td>${esc(k)}</td><td class="text-end">${fmtQty(v.qty)}</td>
    <td class="text-end">${fmtRp(v.tunai)}</td><td class="text-end">${fmtRp(v.qris)}</td>
    <td class="text-end fw-bold">${fmtRp(v.total)}</td>
  </tr>`).join('') || `<tr><td colspan="5" class="text-center text-muted">Tidak ada data</td></tr>`;

  document.getElementById('modalDayItemsBody').innerHTML = itemRows.map(it => `<tr>
    <td>${esc(it.description)}</td><td class="small">${esc(it.category)}</td>
    <td class="text-end">${fmtQty(it.qty)} ${esc(it.satuan)}</td>
    <td class="text-end">${fmtRp(it.price)}</td>
    <td class="text-end fw-semibold">${fmtRp(it.total)}</td>
    <td><span class="badge ${it.payment === 'QRIS' ? 'bg-info text-dark' : 'bg-success'}">${esc(it.payment)}</span></td>
  </tr>`).join('') || `<tr><td colspan="6" class="text-center text-muted">Tidak ada item terjual</td></tr>`;

  document.getElementById('btnJumpToRekapHarian').onclick = () => {
    bootstrap.Modal.getInstance(document.getElementById('calendarDetailModal')).hide();
    onGlobalDateChange(dateStr);
    switchView('rekap');
  };
  bootstrap.Modal.getOrCreateInstance(document.getElementById('calendarDetailModal')).show();
}

function exportMonthlyPDF() {
  const ym = document.getElementById('filterMonth').value || state.selectedMonth || new Date().toISOString().slice(0, 7);
  window.open(`/api/reports/monthly-pdf?month=${encodeURIComponent(ym)}`, '_blank');
  showToast(`Mengunduh PDF Rekap Bulanan (${ym})...`, 'primary');
}

// -------------------- 7. DANA TAKTIS / ALOKASI SETORAN --------------------
function renderTaktis() {
  const date = document.getElementById('taktisDateInput').value || state.selectedDate;
  const rec = state.danaTaktisRecords[date] || {
    date, statusSetor: 'BELUM_DISETOR', waktuSetor: '', checkedItemIds: [],
  };
  const checkedSet = new Set(rec.checkedItemIds || []);

  const badge = document.getElementById('taktisStatusBadge');
  badge.textContent = rec.statusSetor === 'SUDAH_DISETOR' ? `SUDAH DISETOR (${rec.waktuSetor})` : 'BELUM DISETOR';
  badge.className = `badge px-3 py-2 ${rec.statusSetor === 'SUDAH_DISETOR' ? 'bg-success' : 'bg-warning text-dark'}`;

  const tunaiTxs = state.transactions.filter(t => t.status === 'LUNAS' && t.payment === 'Tunai' && t.date === date);
  const rows = [];
  tunaiTxs.forEach(t => (t.items || []).forEach((it, idx) => {
    const key = `${t.id}_${idx}`;
    rows.push({ key, txId: t.id, customer: t.customer, it, checked: checkedSet.has(key) });
  }));

  document.getElementById('taktisItemsBody').innerHTML = rows.map(r => `<tr>
    <td><input type="checkbox" class="form-check-input taktis-chk" data-key="${esc(r.key)}" data-total="${r.it.total || 0}" ${r.checked ? 'checked' : ''} onchange="recalcTaktisPreview()"></td>
    <td class="fw-semibold">${esc(r.txId)}</td>
    <td>${esc(r.customer)}</td>
    <td><div>${esc(r.it.description)}</div><div class="small text-muted">${esc(r.it.category)}</div></td>
    <td class="text-end">${fmtQty(r.it.qty)} ${esc(r.it.satuan)}</td>
    <td class="text-end fw-semibold">${fmtRp(r.it.total)}</td>
  </tr>`).join('') || `<tr><td colspan="6" class="text-center text-muted py-3">Tidak ada transaksi tunai pada tanggal ${esc(date)}.</td></tr>`;

  recalcTaktisPreview();

  const hist = Object.values(state.danaTaktisRecords)
    .filter(r => r.date)
    .sort((a, b) => (b.date || '').localeCompare(a.date || ''));
  document.getElementById('taktisHistoryBody').innerHTML = hist.map(r => `<tr style="cursor:pointer" onclick="document.getElementById('taktisDateInput').value='${esc(r.date)}';renderTaktis();">
    <td class="fw-medium">${esc(r.date)}</td>
    <td><span class="badge ${r.statusSetor === 'SUDAH_DISETOR' ? 'bg-success' : 'bg-warning text-dark'}">${esc(r.statusSetor)}</span></td>
    <td class="small text-muted">${esc(r.waktuSetor || '-')}</td>
    <td class="text-end">${fmtRp(r.totalTunaiKotor)}</td>
    <td class="text-end text-warning">${fmtRp(r.totalDisisihkan)}</td>
    <td class="text-end fw-bold text-success">${fmtRp(r.setoranBersih)}</td>
  </tr>`).join('') || `<tr><td colspan="6" class="text-center text-muted py-3">Belum ada riwayat setoran.</td></tr>`;
}

function recalcTaktisPreview() {
  let kotor = 0, disisihkan = 0;
  document.querySelectorAll('.taktis-chk').forEach(chk => {
    const v = parseFloat(chk.dataset.total) || 0;
    kotor += v;
    if (chk.checked) disisihkan += v;
  });
  document.getElementById('taktisTunaiKotor').textContent = fmtRp(kotor);
  document.getElementById('taktisDisisihkan').textContent = fmtRp(disisihkan);
  document.getElementById('taktisSetoranBersih').textContent = fmtRp(kotor - disisihkan);
}

async function saveTaktisRecord(statusSetor) {
  const date = document.getElementById('taktisDateInput').value || state.selectedDate;
  let kotor = 0, disisihkan = 0;
  const checkedItemIds = [];
  document.querySelectorAll('.taktis-chk').forEach(chk => {
    const v = parseFloat(chk.dataset.total) || 0;
    kotor += v;
    if (chk.checked) {
      disisihkan += v;
      checkedItemIds.push(chk.dataset.key);
    }
  });
  const now = new Date();
  const waktuSetor = statusSetor === 'SUDAH_DISETOR'
    ? `${now.toISOString().slice(0, 10)} ${String(now.getHours()).padStart(2, '0')}.${String(now.getMinutes()).padStart(2, '0')}`
    : '';

  try {
    const saved = await apiFetch('/api/dana-taktis', {
      method: 'POST',
      body: JSON.stringify({
        date,
        statusSetor,
        waktuSetor,
        totalTunaiKotor: kotor,
        totalDisisihkan: disisihkan,
        setoranBersih: kotor - disisihkan,
        checkedItemIds,
      }),
    });
    state.danaTaktisRecords[date] = saved;
    renderTaktis();
    showToast(`Alokasi setoran ${date} disimpan (${statusSetor})`, 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

// -------------------- 8. KAS KEUANGAN --------------------
function renderKeuangan() {
  const q = (document.getElementById('kasSearch').value || '').toLowerCase();
  const all = state.danaKeuangan || [];
  const lastBal = all.length > 0 ? all[all.length - 1].runningBalance : 0;
  const balEl = document.getElementById('kasCurrentBalance');
  balEl.textContent = fmtRp(lastBal);
  balEl.className = `fw-bold mb-0 ${lastBal < 0 ? 'text-danger' : 'text-success'}`;

  const filtered = [...all].reverse().filter(e => !q || (e.note || '').toLowerCase().includes(q) || (e.type || '').toLowerCase().includes(q));
  document.getElementById('kasTableBody').innerHTML = filtered.map(e => {
    const badge = e.type === 'Tambah' ? 'bg-success' : (e.type === 'Kurang' ? 'bg-danger' : 'bg-secondary');
    return `<tr>
      <td><div class="fw-medium">${esc(e.date)}</div><div class="small text-muted">${esc(e.time)}</div></td>
      <td><span class="badge ${badge}">${esc(e.type)}</span></td>
      <td>${esc(e.note)}</td>
      <td class="text-end small text-muted">${fmtQty(e.qty)} &times; ${fmtRp(e.price)}</td>
      <td class="text-end fw-semibold">${fmtRp(e.nominal)}</td>
      <td class="text-end fw-bold ${e.runningBalance < 0 ? 'text-danger' : 'text-success'}">${fmtRp(e.runningBalance)}</td>
      <td class="text-end"><button class="btn btn-sm btn-link text-danger p-0" onclick="deleteKasEntry('${esc(e.id)}')">&times;</button></td>
    </tr>`;
  }).join('') || `<tr><td colspan="7" class="text-center text-muted py-4">Belum ada mutasi kas.</td></tr>`;
}

function openKasModal() {
  document.getElementById('kasForm').reset();
  document.getElementById('kasDate').value = new Date().toISOString().slice(0, 10);
  document.getElementById('kasQty').value = '1';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('kasModal')).show();
}

async function submitKasEntry(e) {
  e.preventDefault();
  const qty = parseFloat(document.getElementById('kasQty').value) || 1;
  const price = parseFloat(document.getElementById('kasPrice').value) || 0;
  const payload = {
    date: document.getElementById('kasDate').value,
    type: document.getElementById('kasType').value,
    note: document.getElementById('kasNote').value.trim(),
    qty,
    price,
    nominal: qty * price,
  };
  try {
    const res = await apiFetch('/api/dana-keuangan', { method: 'POST', body: JSON.stringify(payload) });
    state.danaKeuangan = res.danaKeuangan || [];
    bootstrap.Modal.getInstance(document.getElementById('kasModal'))?.hide();
    document.getElementById('kasNote').value = '';
    document.getElementById('kasQty').value = '1';
    document.getElementById('kasPrice').value = '';
    renderKeuangan();
    showToast('Mutasi kas berhasil disimpan', 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

async function deleteKasEntry(id) {
  if (!confirm(`Hapus entri kas ${id}?`)) return;
  try {
    const res = await apiFetch(`/api/dana-keuangan/${encodeURIComponent(id)}`, { method: 'DELETE' });
    state.danaKeuangan = res.danaKeuangan || [];
    renderKeuangan();
    showToast('Mutasi kas dihapus', 'secondary');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

// -------------------- 9. MANAJEMEN USER & SELF PROFILE --------------------
function renderUsers() {
  const tbody = document.getElementById('usersTableBody');
  if (!tbody) return;
  const list = state.users || [];
  tbody.innerHTML = list.map(u => {
    const isMe = state.user && state.user.id === u.id;
    const roleBadge = u.role === 'admin'
      ? `<span class="badge bg-primary">Admin</span>`
      : `<span class="badge bg-info text-dark">Kasir</span>`;
    return `<tr>
      <td class="fw-medium">${esc(u.name)} ${isMe ? '<span class="badge badge-soft-success ms-1">Anda</span>' : ''}</td>
      <td>${esc(u.email)}</td>
      <td>${roleBadge}</td>
      <td class="text-end">
        <button class="btn btn-sm btn-outline-primary me-1" onclick="openEditUserModal(${u.id})">Ubah / Password</button>
        ${isMe ? '' : `<button class="btn btn-sm btn-outline-danger" onclick="deleteUser(${u.id}, '${esc(u.name)}')">Hapus</button>`}
      </td>
    </tr>`;
  }).join('') || `<tr><td colspan="4" class="text-center text-muted py-4">Belum ada user.</td></tr>`;
}

function openAddUserModal() {
  document.getElementById('userForm').reset();
  document.getElementById('editUserId').value = '';
  document.getElementById('editUserRole').value = 'kasir';
  document.getElementById('editUserPassword').required = true;
  document.getElementById('userModalTitle').textContent = 'Tambah User Baru';
  document.getElementById('editUserPasswordHelp').textContent = 'Wajib diisi (minimal 4 karakter).';
  document.getElementById('btnSaveUser').textContent = '+ Simpan User';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('userModal')).show();
}

function openEditUserModal(id) {
  const u = (state.users || []).find(x => x.id === id);
  if (!u) return;
  document.getElementById('editUserId').value = u.id;
  document.getElementById('editUserName').value = u.name;
  document.getElementById('editUserEmail').value = u.email;
  document.getElementById('editUserRole').value = u.role;
  document.getElementById('editUserPassword').value = '';
  document.getElementById('editUserPassword').required = false;
  document.getElementById('userModalTitle').textContent = `Ubah User: ${u.name}`;
  document.getElementById('editUserPasswordHelp').textContent = 'Kosongkan jika tidak ingin mengubah password.';
  document.getElementById('btnSaveUser').textContent = 'Simpan Perubahan';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('userModal')).show();
}

async function saveUser(e) {
  e.preventDefault();
  const id = document.getElementById('editUserId').value;
  const payload = {
    name: document.getElementById('editUserName').value.trim(),
    email: document.getElementById('editUserEmail').value.trim(),
    role: document.getElementById('editUserRole').value,
    password: document.getElementById('editUserPassword').value,
  };
  try {
    const res = id
      ? await apiFetch(`/api/users/${id}`, { method: 'PUT', body: JSON.stringify(payload) })
      : await apiFetch('/api/users', { method: 'POST', body: JSON.stringify(payload) });
    state.users = res.users || state.users;
    if (state.user && res.user && state.user.id === res.user.id) {
      state.user = res.user;
      updateProfileHeaderUI();
    }
    bootstrap.Modal.getInstance(document.getElementById('userModal'))?.hide();
    renderUsers();
    showToast(id ? 'Data user diperbarui' : 'User baru berhasil ditambahkan', 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

async function deleteUser(id, name) {
  if (!confirm(`Hapus user "${name}"?`)) return;
  try {
    const res = await apiFetch(`/api/users/${id}`, { method: 'DELETE' });
    state.users = res.users || [];
    renderUsers();
    showToast(`User "${name}" dihapus`, 'secondary');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

function openProfileModal() {
  if (!state.user) return;
  document.getElementById('selfName').value = state.user.name || '';
  document.getElementById('selfEmail').value = state.user.email || '';
  document.getElementById('selfPassword').value = '';
  bootstrap.Modal.getOrCreateInstance(document.getElementById('profileModal')).show();
}

async function saveSelfProfile(e) {
  e.preventDefault();
  const payload = {
    name: document.getElementById('selfName').value.trim(),
    email: document.getElementById('selfEmail').value.trim(),
    password: document.getElementById('selfPassword').value,
  };
  try {
    const res = await apiFetch('/api/profile', { method: 'PUT', body: JSON.stringify(payload) });
    if (res.user) {
      state.user = res.user;
      updateProfileHeaderUI();
      if (localStorage.getItem('outlet_agro_remember_email')) {
        localStorage.setItem('outlet_agro_remember_email', res.user.email);
      }
      const idx = (state.users || []).findIndex(u => u.id === res.user.id);
      if (idx >= 0) state.users[idx] = res.user;
    }
    bootstrap.Modal.getInstance(document.getElementById('profileModal'))?.hide();
    if (state.currentView === 'users') renderUsers();
    showToast('Profil & password Anda berhasil diperbarui', 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

// -------------------- 10. SISTEM, BACKUP & THERMAL RECEIPT --------------------
function renderSistem() {
  document.getElementById('dbStatsInfo').textContent =
    `Total data aktif: ${state.products.length} produk, ${state.transactions.length} transaksi, ${state.danaKeuangan.length} mutasi kas, ${Object.keys(state.danaTaktisRecords).length} rekap setoran.`;
  renderReceiptPreview();
}

function buildReceiptHtml(tx, isTest = false) {
  const widthVal = document.getElementById('rcptWidthSelect')?.value || state.settings.receiptWidth || '42';
  const theme = state.settings.receiptTheme || 'standard';

  const data = (isTest || !tx) ? {
    id: `TRX-PREVIEW`,
    date: new Date().toISOString().slice(0, 10),
    timestamp: '10.00',
    customer: 'Contoh Pelanggan',
    statusText: 'Tunai',
    total: 47000,
    items: [
      { description: 'Alpukat Lokal', qty: 1.5, satuan: 'kg', price: 18000, total: 27000 },
      { description: 'Buah Potong', qty: 2, satuan: 'thinwall', price: 10000, total: 20000 },
    ],
  } : {
    id: tx.id,
    date: tx.date,
    timestamp: tx.timestamp,
    customer: tx.customer || '-',
    statusText: tx.status === 'LUNAS' ? (tx.payment || 'LUNAS') : 'BELUM BAYAR',
    total: tx.total,
    items: tx.items || [],
  };

  const totalItems = data.items.length;

  // THEME 2: MODERN
  if (theme === 'modern') {
    const itemsHtml = data.items.map(i => `
      <div style="padding:3px 0;border-bottom:1px dotted #999">
        <div style="font-weight:bold;font-size:10.5px">${esc(i.description)}</div>
        <div style="display:flex;justify-content:space-between;font-size:9.5px">
          <span>${fmtQty(i.qty)} ${esc(i.satuan)} x ${fmtRp(i.price)}</span>
          <span style="font-weight:bold">${fmtRp(i.total)}</span>
        </div>
      </div>
    `).join('');
    return `
      <div style="font-family:Arial,Helvetica,sans-serif;color:#000">
        <div style="background:#000;color:#fff;text-align:center;padding:6px 4px;border-radius:3px">
          <div style="font-weight:900;font-size:13px;letter-spacing:1px">OUTLET AGRO</div>
          <div style="font-size:8.5px;opacity:0.9">UPA Taman Agroteknologi UNEJ</div>
        </div>
        <div style="display:flex;justify-content:space-between;align-items:center;margin:6px 0 4px;font-size:9.5px">
          <span><strong>${esc(data.id)}</strong></span>
          <span style="border:1px solid #000;padding:1px 5px;border-radius:10px;font-weight:bold;font-size:8.5px">${esc(data.statusText.toUpperCase())}</span>
        </div>
        <div style="font-size:9px;margin-bottom:5px;padding-bottom:4px;border-bottom:1.5px solid #000">
          <div>Tgl: ${esc(data.date)} ${esc(data.timestamp)} (${esc(widthVal)}mm)</div>
          <div>Pembeli: ${esc(data.customer)}</div>
        </div>
        ${itemsHtml}
        <div style="margin-top:6px;padding:5px 6px;border:1.5px solid #000;border-radius:3px;display:flex;justify-content:space-between;align-items:center">
          <span style="font-size:10px;font-weight:bold">TOTAL BAYAR</span>
          <span style="font-size:12px;font-weight:900">${fmtRp(data.total)}</span>
        </div>
        <div style="text-align:center;margin-top:7px;font-size:8.5px">Terima kasih atas kunjungan Anda</div>
        <div style="text-align:center;margin-top:2px;font-size:9px;font-weight:bold">@rezkybangga 085942958582</div>
      </div>
    `;
  }

  // THEME 3: PRO
  if (theme === 'pro') {
    const rowsHtml = data.items.map(i => `
      <tr>
        <td style="padding:3px 2px 3px 0;vertical-align:top;border-bottom:1px dotted #aaa">
          <div style="font-weight:bold">${esc(i.description)}</div>
          <div style="font-size:8.5px">${fmtQty(i.qty)} ${esc(i.satuan)} @${fmtRp(i.price)}</div>
        </td>
        <td style="padding:3px 0;text-align:right;vertical-align:top;font-weight:bold;white-space:nowrap;border-bottom:1px dotted #aaa">${fmtRp(i.total)}</td>
      </tr>
    `).join('');
    return `
      <div style="font-family:'Courier New',monospace;color:#000">
        <div style="border-top:2px solid #000;border-bottom:2px solid #000;padding:4px 0;text-align:center">
          <div style="font-weight:bold;font-size:12px;letter-spacing:1.2px">=== OUTLET AGRO ===</div>
          <div style="font-size:8.5px">UPA TAMAN AGROTEKNOLOGI UNEJ</div>
          <div style="font-size:8px;margin-top:1px">STRUK RESMI TRANSAKSI</div>
        </div>
        <div style="margin:5px 0;font-size:9px;line-height:1.4">
          <div style="display:flex;justify-content:space-between"><span>NO NOTA</span><strong>${esc(data.id)}</strong></div>
          <div style="display:flex;justify-content:space-between"><span>TANGGAL</span><span>${esc(data.date)} ${esc(data.timestamp)}</span></div>
          <div style="display:flex;justify-content:space-between"><span>PEMBELI</span><span>${esc(data.customer)}</span></div>
          <div style="display:flex;justify-content:space-between"><span>METODE</span><strong>${esc(data.statusText.toUpperCase())}</strong></div>
        </div>
        <table style="width:100%;border-collapse:collapse;font-size:9.5px;margin-top:3px">
          <thead>
            <tr style="border-top:1.5px solid #000;border-bottom:1.5px solid #000">
              <th style="text-align:left;padding:2px 0;font-size:8.5px">ITEM / RINCIAN</th>
              <th style="text-align:right;padding:2px 0;font-size:8.5px">SUBTOTAL</th>
            </tr>
          </thead>
          <tbody>${rowsHtml}</tbody>
        </table>
        <div style="margin-top:5px;font-size:9px;display:flex;justify-content:space-between">
          <span>JUMLAH ITEM</span><span>${totalItems} item</span>
        </div>
        <div style="margin-top:4px;background:#000;color:#fff;padding:5px 6px;display:flex;justify-content:space-between;font-weight:bold;font-size:11px">
          <span>GRAND TOTAL</span><span>${fmtRp(data.total)}</span>
        </div>
        <div style="text-align:center;margin-top:6px;padding:3px 0;border-top:1px dashed #000;border-bottom:1px dashed #000;font-size:8.5px;letter-spacing:1.5px">
          * ${esc(data.id)} *
        </div>
        <div style="text-align:center;margin-top:5px;font-size:8.5px">Terima kasih atas kepercayaan Anda</div>
        <div style="text-align:center;margin-top:2px;font-size:9px;font-weight:bold">@rezkybangga 085942958582</div>
      </div>
    `;
  }

  // THEME 1: STANDARD (Default Classic Thermal)
  const itemsHtml = data.items.map(i =>
    `<div>${esc(i.description)}</div><div style="display:flex;justify-content:space-between"><span>${fmtQty(i.qty)} ${esc(i.satuan)} x ${fmtRp(i.price)}</span><span>${fmtRp(i.total)}</span></div>`
  ).join('');
  return `
    <div style="text-align:center;font-weight:bold">OUTLET AGRO</div>
    <div style="text-align:center;font-size:9px">UPA Taman Agroteknologi UNEJ</div>
    <div style="border-top:1px dashed #000;margin:4px 0"></div>
    <div>ID: ${esc(data.id)} (${esc(widthVal)}mm)</div>
    <div>Tgl: ${esc(data.date)} ${esc(data.timestamp)}</div>
    <div>Pembeli: ${esc(data.customer)}</div>
    <div>Status: ${esc(data.statusText)}</div>
    <div style="border-top:1px dashed #000;margin:4px 0"></div>
    ${itemsHtml}
    <div style="border-top:1px dashed #000;margin:4px 0"></div>
    <div style="display:flex;justify-content:space-between;font-weight:bold"><span>TOTAL</span><span>${fmtRp(data.total)}</span></div>
    <div style="border-top:1px dashed #000;margin:4px 0"></div>
    <div style="text-align:center;margin-top:4px;font-size:9px">Terima kasih atas kunjungan Anda</div>
    <div style="text-align:center;margin-top:2px;font-size:9px;font-weight:bold">@rezkybangga 085942958582</div>
  `;
}

function updateReceiptThemeButtons() {
  const theme = state.settings.receiptTheme || 'standard';
  const map = { standard: 'btnThemeStandard', modern: 'btnThemeModern', pro: 'btnThemePro' };
  Object.entries(map).forEach(([k, id]) => {
    const btn = document.getElementById(id);
    if (btn) btn.className = `btn ${theme === k ? 'btn-primary' : 'btn-outline-primary'}`;
  });
  const lbl = document.getElementById('previewThemeLabel');
  if (lbl) lbl.textContent = theme.charAt(0).toUpperCase() + theme.slice(1);
}

async function selectReceiptTheme(theme) {
  state.settings.receiptTheme = theme;
  updateReceiptThemeButtons();
  renderReceiptPreview();
  await apiFetch('/api/settings', { method: 'PUT', body: JSON.stringify({ receiptTheme: theme }) }).catch(() => {});
  showToast(`Tema struk diubah ke ${theme.toUpperCase()}`, 'primary');
}

function renderReceiptPreview() {
  const paper = document.getElementById('receiptPreviewPaper');
  const lbl = document.getElementById('previewWidthLabel');
  const w = document.getElementById('rcptWidthSelect')?.value || state.settings.receiptWidth || '42';
  if (lbl) lbl.textContent = `${w}mm`;
  updateReceiptThemeButtons();
  if (paper) paper.innerHTML = buildReceiptHtml(null, true);
}

async function handleRestoreFile(e) {
  const file = e.target.files[0];
  if (!file) return;
  if (!confirm(`Restore database dari "${file.name}"? Data saat ini akan diganti.`)) {
    e.target.value = '';
    return;
  }
  const fd = new FormData();
  fd.append('file', file);
  try {
    const res = await fetch('/api/restore', { method: 'POST', body: fd, credentials: 'same-origin' });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Restore gagal');
    await loadBootstrap();
    showToast(`Restore sukses (${data.transactions} transaksi, ${data.products} produk)`, 'success');
  } catch (err) {
    showToast(err.message, 'danger');
  } finally {
    e.target.value = '';
  }
}

async function saveReceiptWidth(val) {
  state.settings.receiptWidth = val;
  document.documentElement.style.setProperty('--rcpt-w', `${val}mm`);
  renderReceiptPreview();
  await apiFetch('/api/settings', { method: 'PUT', body: JSON.stringify({ receiptWidth: val }) }).catch(() => {});
  showToast(`Lebar struk diatur ke ${val}mm`, 'primary');
}

async function saveNewAdminPin() {
  const pin = document.getElementById('newAdminPin').value.trim();
  if (!pin) return;
  await apiFetch('/api/settings', { method: 'PUT', body: JSON.stringify({ adminPin: pin }) });
  document.getElementById('newAdminPin').value = '';
  showToast('PIN Admin berhasil diperbarui', 'success');
}

function printReceipt(txId) {
  const tx = state.transactions.find(t => t.id === txId);
  if (!tx) return;
  document.getElementById('thermalReceipt').innerHTML = buildReceiptHtml(tx, false);
  window.print();
}

function printTestReceipt() {
  document.getElementById('thermalReceipt').innerHTML = buildReceiptHtml(null, true);
  window.print();
}

document.addEventListener('DOMContentLoaded', initApp);
