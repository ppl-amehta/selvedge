<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { masters = {}, currentRole = null } = $props();

  let activeMode = $state('FPCC'); // 'FPCC' | 'JOBWORK'
  let jobworkScope = $state('JOBWORK_STITCH_TO_FINISH'); // 'JOBWORK_STITCH_TO_FINISH' | 'JOBWORK_CUT_TO_PACK'
  let ordersList = $state([]);
  let records = $state([]);
  let orderNo = $state('');
  let vendorName = $state('');
  let gender = $state('Men');
  let size = $state('');
  let issuedQty = $state(0);
  let receivedQty = $state(0);
  let rate = $state(0);
  let outDate = $state('');
  let inDate = $state('');
  let notes = $state('');

  let machineVendors = $derived.by(() =>
    (masters.production_vendors || [])
      .filter(v => (v.meta?.stage || '') === 'Machine')
      .map(v => v.display_name)
  );

  async function loadAll() {
    const [oList, sList] = await Promise.all([
      api.listOrders().catch(() => []),
      api.listStitching(orderNo).catch(() => []),
    ]);
    ordersList = oList || [];
    records = sList || [];
  }

  async function handleSave(e) {
    e.preventDefault();
    try {
      await api.saveStitching({
        orderNo,
        mode: activeMode === 'FPCC' ? 'FPCC' : jobworkScope,
        vendorName: activeMode === 'FPCC' ? (vendorName || 'FPCC') : vendorName,
        gender,
        size,
        issuedQty: Number(issuedQty) || 0,
        receivedQty: Number(receivedQty) || 0,
        rate: Number(rate) || 0,
        outDate,
        inDate,
        notes,
      });
      if (window.showToast) window.showToast('Saved Stitching record', 'success');
      issuedQty = 0; receivedQty = 0; notes = '';
      await loadAll();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  onMount(loadAll);
</script>

<div class="floor-page">
  <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:12px;margin-bottom:14px;">
    <div>
      <span class="badge-teal">Stitching Module</span>
      <h2 style="margin:4px 0 0;">Stitching Floor & Jobwork Tracking</h2>
      <p style="margin:2px 0 0;opacity:0.75;font-size:13px;">A: FPCC In-house (Tablet/Phone) · B1: Jobwork Stitch-to-Finish · B2: Jobwork Cut-to-Pack.</p>
    </div>
    <div style="display:flex;gap:8px;">
      <button type="button" class="btn {activeMode === 'FPCC' ? 'btn-primary' : 'btn-secondary'} btn-sm" onclick={() => activeMode = 'FPCC'}>A. FPCC In-House</button>
      <button type="button" class="btn {activeMode === 'JOBWORK' ? 'btn-primary' : 'btn-secondary'} btn-sm" onclick={() => activeMode = 'JOBWORK'}>B. Jobwork</button>
    </div>
  </div>

  <form class="panel" onsubmit={handleSave}>
    <div class="grid-4">
      <div>
        <span class="lbl">Order No</span>
        <select class="input" bind:value={orderNo} onchange={loadAll} required>
          <option value="">Select Order...</option>
          {#each ordersList as o}<option value={o.production_order_no}>{o.production_order_no} — {o.product_name}</option>{/each}
        </select>
      </div>
      {#if activeMode === 'JOBWORK'}
        <div>
          <span class="lbl">Jobwork Scope</span>
          <select class="input" bind:value={jobworkScope}>
            <option value="JOBWORK_STITCH_TO_FINISH">B1. Stitch to Finish</option>
            <option value="JOBWORK_CUT_TO_PACK">B2. Cut to Pack</option>
          </select>
        </div>
      {/if}
      <div>
        <span class="lbl">{activeMode === 'FPCC' ? 'FPCC Line / Floor' : 'Machine Vendor'}</span>
        <select class="input" bind:value={vendorName}>
          <option value="">Select...</option>
          {#each (activeMode === 'FPCC' ? ['FPCC1', 'FPCC2', 'FPCC'] : machineVendors) as v}
            <option value={v}>{v}</option>
          {/each}
        </select>
      </div>
      <div>
        <span class="lbl">Gender</span>
        <select class="input" bind:value={gender}>
          {#each ['Men', 'Women', 'Unisex', 'Kids', 'Jr', 'Infant'] as g}<option value={g}>{g}</option>{/each}
        </select>
      </div>
      <div><span class="lbl">Size</span><input class="input" placeholder="S, M, L, XL..." bind:value={size} /></div>
      <div><span class="lbl">Issued Qty</span><input type="number" class="input" bind:value={issuedQty} min="0" /></div>
      <div><span class="lbl">Received Qty</span><input type="number" class="input" bind:value={receivedQty} min="0" /></div>
      {#if activeMode === 'JOBWORK'}
        <div><span class="lbl">Rate (₹/pc)</span><input type="number" step="0.01" class="input" bind:value={rate} min="0" /></div>
        <div><span class="lbl">Out Date</span><input type="date" class="input" bind:value={outDate} /></div>
        <div><span class="lbl">In Date</span><input type="date" class="input" bind:value={inDate} /></div>
      {/if}
      <div style="grid-column:span 2;"><span class="lbl">Notes</span><input class="input" placeholder="Line instructions / defects..." bind:value={notes} /></div>
    </div>
    <div style="display:flex;justify-content:flex-end;margin-top:12px;">
      <button type="submit" class="btn btn-primary">Save Stitching Entry</button>
    </div>
  </form>

  <div class="panel" style="margin-top:16px;overflow-x:auto;">
    <h3 style="margin-top:0;">Stitching Ledger ({records.length})</h3>
    <table class="tbl">
      <thead><tr><th>Order No</th><th>Mode</th><th>Vendor / Line</th><th>Gender / Size</th><th>Issued</th><th>Received</th><th>Balance</th><th>Dates</th><th>Notes</th></tr></thead>
      <tbody>
        {#each records as r}
          <tr>
            <td class="mono"><strong>{r.orderNo}</strong></td>
            <td>{r.mode}</td>
            <td>{r.vendorName || '-'}</td>
            <td>{r.gender} {r.size}</td>
            <td class="mono">{r.issuedQty}</td>
            <td class="mono">{r.receivedQty}</td>
            <td class="mono">{r.issuedQty - r.receivedQty}</td>
            <td><small>{r.outDate || ''} → {r.inDate || ''}</small></td>
            <td>{r.notes || '-'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .floor-page { padding: 20px; max-width: 1450px; margin: 0 auto; }
  .badge-teal { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #0d9488; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .grid-4 { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 10px; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.8; margin-bottom: 3px; }
  .input { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tbl th, .tbl td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .mono { font-family: monospace; }
</style>
