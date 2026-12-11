<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { masters = {}, currentRole = null } = $props();

  let ordersList = $state([]);
  let orderNo = $state('');
  let orderDetail = $state(null);
  let records = $state([]);
  let processName = $state('');
  let gender = $state('Men');
  let size = $state('');
  let finishedQty = $state(0);
  let operatorName = $state('');
  let recordedDate = $state(new Date().toISOString().split('T')[0]);
  let notes = $state('');

  const DEFAULT_PROCESSES = [
    'Kaaj', 'button', 'Snap button', 'eyelet', 'heatseal', 'bartak',
    'draw cord', 'Thread cutting', 'checking', 'ironing', 'final QC', 'Packing'
  ];

  let processOptions = $derived.by(() => {
    const dbProcs = (masters.order_processes || []).map(p => p.display_name || p.code);
    return Array.from(new Set([...DEFAULT_PROCESSES, ...dbProcs]));
  });

  async function loadAll() {
    ordersList = await api.listOrders().catch(() => []);
    if (orderNo) await loadOrderFinishing();
  }

  async function loadOrderFinishing() {
    if (!orderNo) { orderDetail = null; records = []; return; }
    const [oRes, fRes] = await Promise.all([
      api.getOrder(orderNo).catch(() => null),
      api.listFinishing(orderNo).catch(() => ({ data: [] })),
    ]);
    orderDetail = oRes?.data || oRes;
    records = fRes?.data || [];
  }

  async function handleSave(e) {
    e.preventDefault();
    try {
      await api.addFinishing({
        orderNo,
        processName,
        gender,
        size,
        finishedQty: Number(finishedQty) || 0,
        operatorName,
        recordedDate,
        notes,
      });
      if (window.showToast) window.showToast(`Recorded ${finishedQty} pcs for ${processName}`, 'success');
      finishedQty = 0; notes = '';
      await loadOrderFinishing();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  onMount(loadAll);
</script>

<div class="floor-page">
  <span class="badge-amber">Finishing (Mobile / Tablet)</span>
  <h2 style="margin:4px 0 12px;">Finishing Process Counter</h2>

  <div class="panel" style="margin-bottom:14px;">
    <span class="lbl">Open Production Order</span>
    <select class="input" bind:value={orderNo} onchange={loadOrderFinishing}>
      <option value="">Select Order No...</option>
      {#each ordersList as o}
        <option value={o.production_order_no}>{o.production_order_no} — {o.product_name} ({o.color_name})</option>
      {/each}
    </select>

    {#if orderDetail}
      <div class="summary-grid" style="margin-top:12px;">
        <div class="sc">
          <small>Client Name</small>
          <strong>{currentRole?.orderView === 'no price and client info' ? 'Hidden' : (orderDetail.client_name || '-')}</strong>
        </div>
        <div class="sc"><small>Product</small><strong>{orderDetail.product_name}</strong></div>
        <div class="sc"><small>Color</small><strong>{orderDetail.color_name || '-'}</strong></div>
        <div class="sc"><small>Order Qty</small><strong>{orderDetail.total_qty} pcs</strong></div>
      </div>
    {/if}
  </div>

  <form class="panel" onsubmit={handleSave}>
    <div class="grid-4">
      <div>
        <span class="lbl">Order Process</span>
        <select class="input" bind:value={processName} required>
          <option value="">Select Process...</option>
          {#each processOptions as pr}<option value={pr}>{pr}</option>{/each}
        </select>
      </div>
      <div>
        <span class="lbl">Gender</span>
        <select class="input" bind:value={gender}>
          {#each ['Men', 'Women', 'Unisex', 'Kids', 'Jr', 'Infant'] as g}<option value={g}>{g}</option>{/each}
        </select>
      </div>
      <div><span class="lbl">Size</span><input class="input" placeholder="S, M, L..." bind:value={size} /></div>
      <div><span class="lbl">Pieces Finished</span><input type="number" min="1" class="input" bind:value={finishedQty} required /></div>
      <div><span class="lbl">Operator</span><input class="input" placeholder="Operator name" bind:value={operatorName} /></div>
      <div><span class="lbl">Date</span><input type="date" class="input" bind:value={recordedDate} /></div>
      <div style="grid-column:span 2;"><span class="lbl">Notes</span><input class="input" bind:value={notes} /></div>
    </div>
    <div style="display:flex;justify-content:flex-end;margin-top:12px;">
      <button type="submit" class="btn btn-primary" disabled={!orderNo}>Record Finished Pieces</button>
    </div>
  </form>

  <div class="panel" style="margin-top:14px;overflow-x:auto;">
    <h3 style="margin-top:0;">Finishing Log ({records.length})</h3>
    <table class="tbl">
      <thead><tr><th>Date</th><th>Process</th><th>Gender / Size</th><th>Finished Qty</th><th>Operator</th><th>Notes</th></tr></thead>
      <tbody>
        {#each records as r}
          <tr>
            <td>{r.recordedDate}</td>
            <td><strong>{r.processName}</strong></td>
            <td>{r.gender} {r.size}</td>
            <td class="mono">{r.finishedQty}</td>
            <td>{r.operatorName || '-'}</td>
            <td>{r.notes || '-'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .floor-page { padding: 20px; max-width: 1350px; margin: 0 auto; }
  .badge-amber { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #d97706; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .summary-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 10px; }
  .sc { padding: 8px 12px; border-radius: 8px; border: 1px solid var(--border); display: flex; flex-direction: column; }
  .sc small { font-size: 10px; opacity: 0.7; }
  .grid-4 { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 10px; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.8; margin-bottom: 3px; }
  .input { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tbl th, .tbl td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .mono { font-family: monospace; }
</style>
