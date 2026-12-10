<script>
  import { onMount } from 'svelte';
  import { api, getActiveUserEmail, setActiveUserEmail } from './api.js';
  import SampleDevelopmentView from './views/SampleDevelopmentView.svelte';
  import OrderTakingView from './views/OrderTakingView.svelte';
  import InwardView from './views/InwardView.svelte';
  import PlanningView from './views/PlanningView.svelte';
  import DailyPlanView from './views/DailyPlanView.svelte';
  import CuttingView from './views/CuttingView.svelte';
  import GraphInspectorModal from './components/GraphInspectorModal.svelte';

  let activeStation = $state('samples'); // 'samples' | 'orders' | 'inward' | 'planning' | 'daily_plan' | 'cutting'
  let masters = $state({});
  let rolesList = $state(/** @type {any[]} */ ([]));
  let activeUserEmail = $state(getActiveUserEmail());
  let currentRole = $state(/** @type {any} */ (null));
  let pendingAlerts = $state(/** @type {any[]} */ ([]));
  let inspectOrderNo = $state('');
  let highlightedFields = $state(/** @type {string[]} */ ([]));
  let isGraphOpen = $state(false);
  let isOnline = $state(false);
  let healthInfo = $state(/** @type {Record<string, any> | null} */ (null));
  let toasts = $state([]);

  // Adaptive Day (Light) / Night (Dark) Theme
  let currentTheme = $state('dark');

  // Global Toast Function
  if (typeof window !== 'undefined') {
    window.showToast = (message, type = 'info') => {
      const id = Date.now() + Math.random();
      toasts = [...toasts, { id, message, type }];
      setTimeout(() => {
        toasts = toasts.filter(t => t.id !== id);
      }, 4000);
    };
  }

  function applyTheme(theme) {
    currentTheme = theme;
    if (typeof document !== 'undefined') {
      document.documentElement.setAttribute('data-theme', theme);
      try {
        localStorage.setItem('selvedge-theme', theme);
      } catch (e) {
        // ignore in private browsing
      }
    }
  }

  function toggleTheme() {
    const next = currentTheme === 'light' ? 'dark' : 'light';
    applyTheme(next);
  }

  onMount(async () => {
    const sp = new URLSearchParams(window.location.search).get('station');
    if (sp && ['1A', '1B', '1C'].includes(sp)) {
      activeStation = 'inward';
    }

    // 1. Initialize Adaptive Theme
    try {
      const savedTheme = localStorage.getItem('selvedge-theme');
      if (savedTheme === 'light' || savedTheme === 'dark') {
        applyTheme(savedTheme);
      } else if (window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches) {
        applyTheme('light');
      } else {
        applyTheme('dark');
      }
    } catch (e) {
      applyTheme('dark');
    }

    // 2. Fetch System Health & Masters
    try {
      const health = await api.health();
      healthInfo = health;
      isOnline = health.status === 'healthy' || health.status === 'ok';

      const [data, roles] = await Promise.all([
        api.getMasters(),
        api.getRoles().catch(() => [])
      ]);
      masters = data;
      rolesList = roles || [];
      await syncRoleAndAlerts();
    } catch (err) {
      console.error('System boot error:', err);
    }
  });

  async function syncRoleAndAlerts() {
    try {
      const [role, alerts] = await Promise.all([
        api.getMyRole(activeUserEmail).catch(() => null),
        api.getOrderAlerts(activeUserEmail).catch(() => []),
      ]);
      currentRole = role;
      pendingAlerts = alerts || [];
    } catch (e) {
      console.error(e);
    }
  }

  async function handleUserSwitch(email) {
    activeUserEmail = email;
    setActiveUserEmail(email);
    await syncRoleAndAlerts();
  }

  async function acknowledgeAlert(alert, openOrder = false) {
    try {
      await api.acknowledgeOrderAlert(alert.id, activeUserEmail);
      if (openOrder) {
        inspectOrderNo = alert.orderNo;
        highlightedFields = (alert.changes || []).map(c => c.field);
        activeStation = 'orders';
      }
      await syncRoleAndAlerts();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }
</script>

<header class="topbar">
  <div style="display:flex;align-items:center;gap:14px;">
    <div class="brand-badge">⚡ SELVEDGE</div>
    <div>
      <div class="brand-title">FPCC Enterprise Operating System</div>
      <div class="brand-sub">Unified Graph System of Record • Bi-Temporal Engine</div>
    </div>
  </div>

  <nav class="station-nav">
    <button
      class="station-btn"
      class:active={activeStation === 'samples'}
      onclick={() => activeStation = 'samples'}
    >
      <span>Sampling & Products</span>
    </button>
    <button
      class="station-btn"
      class:active={activeStation === 'orders'}
      onclick={() => activeStation = 'orders'}
    >
      <span>Station 0: Order Taking</span>
    </button>
    <button
      class="station-btn"
      class:active={activeStation === 'inward'}
      onclick={() => activeStation = 'inward'}
    >
      <span>Station 1: Inward & QR Bundles</span>
    </button>
    <button
      class="station-btn"
      class:active={activeStation === 'planning'}
      onclick={() => activeStation = 'planning'}
    >
      <span>Planning</span>
    </button>
    <button
      class="station-btn"
      class:active={activeStation === 'daily_plan'}
      onclick={() => activeStation = 'daily_plan'}
    >
      <span>Daily Plan</span>
    </button>
    <button
      class="station-btn"
      class:active={activeStation === 'cutting'}
      onclick={() => activeStation = 'cutting'}
    >
      <span>Station 4: Floor Cutting</span>
    </button>
  </nav>

  <div style="display:flex;align-items:center;gap:12px;">
    {#if rolesList.length > 0}
      <select
        class="select-control"
        style="padding:5px 8px;font-size:12px;max-width:210px;"
        value={activeUserEmail}
        onchange={(e) => handleUserSwitch(e.currentTarget.value)}
        title="Active User / Role"
      >
        {#each rolesList as r}
          <option value={r.email}>{r.email.split('@')[0]} ({r.roleName})</option>
        {/each}
      </select>
    {/if}
    <!-- Adaptive Day / Night Labeled Switcher -->
    <button
      class="theme-toggle-btn"
      onclick={toggleTheme}
      title="Current theme: {currentTheme === 'light' ? 'Day (Bright)' : 'Night (Dark)'}. Click to switch."
      aria-label="Toggle Day / Night theme"
    >
      <span class="theme-toggle-pill">
        <span class="theme-toggle-item day-item {currentTheme === 'light' ? 'active' : ''}">
          <span class="theme-icon">☀️</span>
          <span class="theme-label">Day</span>
        </span>
        <span class="theme-toggle-item night-item {currentTheme === 'dark' ? 'active' : ''}">
          <span class="theme-icon">🌙</span>
          <span class="theme-label">Night</span>
        </span>
      </span>
    </button>

    <button class="btn btn-secondary btn-sm" onclick={() => isGraphOpen = true}>
      🕸️ Graph Explorer
    </button>
    <div class="system-badge">
      <span class="system-dot"></span>
      <span>{isOnline ? (healthInfo?.db_mode === 'turso' ? 'ONLINE (Go 1.27 · Turso Cloud · Vercel Blob)' : 'ONLINE (Go 1.27 SQLite WAL)') : 'CONNECTING...'}</span>
    </div>
  </div>
</header>

<main class="main-content" inert={pendingAlerts.length > 0}>
  {#if activeStation === 'samples'}
    <SampleDevelopmentView {masters} {currentRole} />
  {:else if activeStation === 'orders'}
    <OrderTakingView {masters} {currentRole} {inspectOrderNo} {highlightedFields} onOrderEdited={syncRoleAndAlerts} />
  {:else if activeStation === 'inward'}
    <InwardView {masters} />
  {:else if activeStation === 'planning'}
    <PlanningView {masters} {currentRole} />
  {:else if activeStation === 'daily_plan'}
    <DailyPlanView />
  {:else if activeStation === 'cutting'}
    <CuttingView {masters} />
  {/if}
</main>

{#if pendingAlerts.length > 0}
  {@const alert = pendingAlerts[0]}
  <div style="position:fixed;inset:0;background:rgba(0,0,0,0.78);z-index:9999;display:flex;align-items:center;justify-content:center;padding:20px;">
    <div style="background:#0f172a;border:2px solid #f59e0b;border-radius:14px;max-width:680px;width:100%;padding:22px;color:#f8fafc;box-shadow:0 24px 60px rgba(0,0,0,0.6);">
      <div style="display:flex;align-items:center;gap:10px;margin-bottom:10px;">
        <span style="font-size:24px;">🚨</span>
        <div>
          <h3 style="margin:0;color:#fbbf24;">Order Edited — Action Blocked Until Acknowledged</h3>
          <div style="font-size:12px;opacity:0.8;">{alert.summary}</div>
        </div>
      </div>
      <div style="background:rgba(245,158,11,0.08);border:1px solid rgba(245,158,11,0.35);border-radius:8px;padding:12px;margin:12px 0;max-height:260px;overflow-y:auto;">
        <table style="width:100%;border-collapse:collapse;font-size:12px;">
          <thead>
            <tr style="border-bottom:1px solid rgba(255,255,255,0.15);text-align:left;">
              <th style="padding:6px;">Field</th>
              <th style="padding:6px;">Previous</th>
              <th style="padding:6px;">Updated (Highlighted)</th>
            </tr>
          </thead>
          <tbody>
            {#each alert.changes || [] as ch}
              <tr style="border-bottom:1px solid rgba(255,255,255,0.08);">
                <td style="padding:6px;font-weight:700;">{ch.label}</td>
                <td style="padding:6px;opacity:0.7;">{ch.before ?? '-'}</td>
                <td style="padding:6px;background:rgba(245,158,11,0.22);color:#fde68a;font-weight:700;">{ch.after ?? '-'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div style="display:flex;justify-content:flex-end;gap:10px;">
        <button type="button" class="btn btn-secondary" onclick={() => acknowledgeAlert(alert, true)}>
          🔍 Acknowledge & Open Highlighted Order ({alert.orderNo})
        </button>
        <button type="button" class="btn btn-primary" onclick={() => acknowledgeAlert(alert, false)}>
          ✓ Acknowledge ({pendingAlerts.length} remaining)
        </button>
      </div>
    </div>
  </div>
{/if}

<GraphInspectorModal bind:isOpen={isGraphOpen} />

<!-- Global Toast Container -->
<div class="toast-container">
  {#each toasts as t (t.id)}
    <div class="toast {t.type}">
      <span>{t.type === 'success' ? '✓' : t.type === 'error' ? '✕' : 'ℹ'}</span>
      <div>{t.message}</div>
    </div>
  {/each}
</div>
