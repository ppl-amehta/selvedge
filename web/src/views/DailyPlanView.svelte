<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let events = $state([]);
  let isLoading = $state(false);
  let startDate = $state(new Date().toISOString().split('T')[0]);
  let daysToShow = $state(14);
  let sectionFilter = $state('ALL');

  // Custom Manual Daily Plan Event Form
  let newDate = $state(new Date().toISOString().split('T')[0]);
  let newSection = $state('RAW MATERIAL IN');
  let newAssignee = $state('');
  let newSummary = $state('');
  let newDirection = $state('in');
  let newQty = $state(0);

  const SECTIONS = [
    'DISPATCH',
    'RAW MATERIAL IN',
    'CUTTING',
    'BRANDING',
    'WASHING',
    'MACHINE',
    'FINISHING',
    'TRIPS FOR RIDERS',
    'RAW MATERIAL TO BE ISSUED FOR ORDERS'
  ];

  let dateColumns = $derived.by(() => {
    const out = [];
    const base = new Date(startDate + 'T00:00:00');
    for (let i = 0; i < daysToShow; i++) {
      const d = new Date(base.getTime() + i * 86400000);
      out.push({
        iso: d.toISOString().split('T')[0],
        label: d.toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short' })
      });
    }
    return out;
  });

  function eventsForCell(sec, isoDate) {
    return events.filter(ev => ev.section === sec && ev.eventDate === isoDate);
  }

  async function loadDailyPlan() {
    isLoading = true;
    try {
      events = await api.getDailyPlan();
    } finally {
      isLoading = false;
    }
  }

  async function addManualEvent(e) {
    e.preventDefault();
    try {
      await api.addDailyPlanEvent({
        eventDate: newDate,
        section: newSection,
        assignee: newAssignee,
        summary: newSummary,
        direction: newDirection,
        qty: Number(newQty) || 0,
      });
      newSummary = '';
      newQty = 0;
      await loadDailyPlan();
      if (window.showToast) window.showToast('Added Daily Plan event', 'success');
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  async function deleteEvent(id) {
    await api.deleteDailyPlanEvent(id);
    await loadDailyPlan();
  }

  onMount(loadDailyPlan);
</script>

<div class="daily-plan-page">
  <div class="dp-header">
    <div>
      <span class="badge-station">Daily Plan Calendar</span>
      <h2 style="margin:4px 0 0;">Factory Daily Schedule & Floor Events</h2>
      <p style="margin:2px 0 0;opacity:0.75;font-size:13px;">Auto-populated from Production Planning dates + manual Raw Material / Rider Trip entries.</p>
    </div>
    <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">
      <label style="font-size:12px;">Start: <input type="date" class="input-sm" bind:value={startDate} /></label>
      <select class="input-sm" bind:value={daysToShow}>
        <option value={7}>7 Days</option>
        <option value={14}>14 Days</option>
        <option value={21}>21 Days</option>
      </select>
      <select class="input-sm" bind:value={sectionFilter}>
        <option value="ALL">All Sections</option>
        {#each SECTIONS as sec}
          <option value={sec}>{sec}</option>
        {/each}
      </select>
      <button type="button" class="btn btn-secondary btn-sm" onclick={loadDailyPlan}>⟳ Refresh</button>
    </div>
  </div>

  <!-- Add Custom Event Form -->
  <form class="panel" onsubmit={addManualEvent} style="margin-bottom:14px;">
    <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:8px;align-items:end;">
      <div>
        <span class="lbl">Date</span>
        <input type="date" class="input-sm" bind:value={newDate} required />
      </div>
      <div>
        <span class="lbl">Section</span>
        <select class="input-sm" bind:value={newSection}>
          {#each SECTIONS as sec}<option value={sec}>{sec}</option>{/each}
        </select>
      </div>
      <div>
        <span class="lbl">Vendor / Person</span>
        <input type="text" class="input-sm" placeholder="Prashant, Vishwa, Rahul..." bind:value={newAssignee} />
      </div>
      <div>
        <span class="lbl">In / Out</span>
        <select class="input-sm" bind:value={newDirection}>
          <option value="in">IN</option>
          <option value="out">OUT</option>
          <option value="info">INFO</option>
        </select>
      </div>
      <div>
        <span class="lbl">Event Summary</span>
        <input type="text" class="input-sm" placeholder="e.g. MD Navy fabric in" bind:value={newSummary} required />
      </div>
      <div>
        <span class="lbl">Qty</span>
        <input type="number" class="input-sm" bind:value={newQty} />
      </div>
      <button type="submit" class="btn btn-primary btn-sm">+ Add Daily Event</button>
    </div>
  </form>

  <!-- Calendar Grid -->
  <div class="panel" style="overflow-x:auto;">
    {#if isLoading}
      <p>Loading daily plan calendar...</p>
    {:else}
      <table class="cal-table">
        <thead>
          <tr>
            <th class="sticky-col">Section</th>
            {#each dateColumns as col}
              <th>{col.label}</th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#each SECTIONS.filter(s => sectionFilter === 'ALL' || s === sectionFilter) as sec}
            <tr>
              <td class="sticky-col sec-name">{sec}</td>
              {#each dateColumns as col}
                {@const cellEvents = eventsForCell(sec, col.iso)}
                <td class="cal-cell">
                  {#each cellEvents as ev}
                    <div class="ev-chip {ev.direction}">
                      <div class="ev-top">
                        <strong>{(ev.direction || '').toUpperCase()}</strong>
                        {#if ev.assignee}<span>• {ev.assignee}</span>{/if}
                        {#if ev.source === 'manual'}
                          <button type="button" class="del-ev" onclick={() => deleteEvent(ev.id)}>×</button>
                        {/if}
                      </div>
                      <div class="ev-body">{ev.summary} {ev.qty ? `(${ev.qty})` : ''}</div>
                    </div>
                  {/each}
                </td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
</div>

<style>
  .daily-plan-page { padding: 20px; max-width: 1600px; margin: 0 auto; }
  .dp-header { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 12px; margin-bottom: 14px; }
  .badge-station { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #10b981; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 14px; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.75; margin-bottom: 3px; }
  .input-sm { padding: 6px 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .cal-table { width: 100%; border-collapse: collapse; font-size: 12px; }
  .cal-table th, .cal-table td { border: 1px solid var(--border); padding: 6px; vertical-align: top; min-width: 145px; }
  .sticky-col { position: sticky; left: 0; background: var(--surface-2, #0f172a); z-index: 2; min-width: 150px !important; font-weight: 700; }
  .sec-name { font-size: 11px; letter-spacing: 0.03em; }
  .ev-chip { padding: 5px 6px; border-radius: 6px; margin-bottom: 4px; background: rgba(59,130,246,0.14); border-left: 3px solid #3b82f6; }
  .ev-chip.in { background: rgba(16,185,129,0.14); border-left-color: #10b981; }
  .ev-chip.out { background: rgba(245,158,11,0.14); border-left-color: #f59e0b; }
  .ev-top { display: flex; justify-content: space-between; align-items: center; font-size: 10px; opacity: 0.85; gap: 4px; }
  .ev-body { font-size: 11px; margin-top: 2px; }
  .del-ev { background: none; border: none; color: inherit; cursor: pointer; padding: 0 2px; }
</style>
