<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { currentRole = null } = $props();

  let ordersList = $state([]);
  let orderNo = $state('');
  let orderDetail = $state(null);
  let ironedQty = $state(0);
  let cartons = $state([]);

  let cartonNo = $state('');
  let notes = $state('');
  let sizeQtys = $state([{ gender: 'Men', size: '', qty: 0 }]);

  let totalPacked = $derived(cartons.reduce((s, c) => s + (c.totalQty || 0), 0));

  async function loadAll() {
    ordersList = await api.listOrders().catch(() => []);
    if (orderNo) await loadOrderPacking();
  }

  async function loadOrderPacking() {
    if (!orderNo) { orderDetail = null; cartons = []; ironedQty = 0; return; }
    const [oRes, pRes] = await Promise.all([
      api.getOrder(orderNo).catch(() => null),
      api.listPackingCartons(orderNo).catch(() => ({ data: [], ironedQty: 0 })),
    ]);
    orderDetail = oRes?.data || oRes;
    cartons = pRes?.data || [];
    ironedQty = pRes?.ironedQty || 0;
  }

  async function saveCarton(e) {
    e.preventDefault();
    try {
      await api.savePackingCarton({
        orderNo,
        cartonNo,
        sizeQtys: sizeQtys.map(s => ({ ...s, qty: Number(s.qty) || 0 })),
        notes,
      });
      if (window.showToast) window.showToast(`Saved Carton ${cartonNo}`, 'success');
      cartonNo = ''; notes = '';
      sizeQtys = [{ gender: 'Men', size: '', qty: 0 }];
      await loadOrderPacking();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  onMount(loadAll);
</script>

<div class="floor-page">
  <span class="badge-blue">Packing (Tablet)</span>
  <h2 style="margin:4px 0 12px;">Carton-Wise Packing</h2>

  <div class="panel" style="margin-bottom:14px;">
    <span class="lbl">Open Order No</span>
    <select class="input" bind:value={orderNo} onchange={loadOrderPacking}>
      <option value="">Select Order No...</option>
      {#each ordersList as o}
        <option value={o.production_order_no}>{o.production_order_no} — {o.product_name} ({o.color_name})</option>
      {/each}
    </select>

    {#if orderDetail}
      <div class="summary-grid" style="margin-top:12px;">
        <div class="sc"><small>Client</small><strong>{currentRole?.orderView === 'no price and client info' ? 'Hidden' : orderDetail.client_name}</strong></div>
        <div class="sc"><small>Order Qty</small><strong>{orderDetail.total_qty} pcs</strong></div>
        <div class="sc"><small>Ironed Qty</small><strong>{ironedQty} pcs</strong></div>
        <div class="sc"><small>Total Packed</small><strong>{totalPacked} pcs</strong></div>
      </div>
    {/if}
  </div>

  <form class="panel" onsubmit={saveCarton}>
    <div style="display:grid;grid-template-columns:1fr 2fr;gap:10px;margin-bottom:10px;">
      <div><span class="lbl">Carton No</span><input class="input mono" placeholder="e.g. CTN-01" bind:value={cartonNo} required /></div>
      <div><span class="lbl">Packing Notes</span><input class="input" placeholder="Polybag / sticker / courier notes..." bind:value={notes} /></div>
    </div>

    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:6px;">
      <strong style="font-size:12px;">Carton Size Breakdown</strong>
      <button type="button" class="btn btn-secondary btn-sm" onclick={() => sizeQtys = [...sizeQtys, { gender: 'Men', size: '', qty: 0 }]}>+ Add Size</button>
    </div>
    {#each sizeQtys as sq, i}
      <div style="display:grid;grid-template-columns:1fr 1fr 1fr auto;gap:8px;margin-bottom:6px;">
        <select class="input" bind:value={sq.gender}>
          {#each ['Men', 'Women', 'Unisex', 'Kids', 'Jr', 'Infant'] as g}<option value={g}>{g}</option>{/each}
        </select>
        <input class="input" placeholder="Size (S, M, L...)" bind:value={sq.size} required />
        <input type="number" min="1" class="input mono" placeholder="Qty" bind:value={sq.qty} required />
        <button type="button" class="btn btn-secondary btn-sm" onclick={() => sizeQtys = sizeQtys.filter((_, idx) => idx !== i)}>✕</button>
      </div>
    {/each}
    <div style="display:flex;justify-content:flex-end;margin-top:10px;">
      <button type="submit" class="btn btn-primary" disabled={!orderNo}>Save Carton</button>
    </div>
  </form>

  <div class="panel" style="margin-top:14px;overflow-x:auto;">
    <h3 style="margin-top:0;">Packed Cartons ({cartons.length})</h3>
    <table class="tbl">
      <thead><tr><th>Carton No</th><th>Size Breakdown</th><th>Total Qty</th><th>Notes</th></tr></thead>
      <tbody>
        {#each cartons as c}
          <tr>
            <td class="mono"><strong>{c.cartonNo}</strong></td>
            <td>{(c.sizeQtys || []).map(s => `${s.gender} ${s.size}: ${s.qty}`).join(' | ')}</td>
            <td class="mono"><strong>{c.totalQty}</strong></td>
            <td>{c.notes || '-'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .floor-page { padding: 20px; max-width: 1350px; margin: 0 auto; }
  .badge-blue { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #2563eb; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .summary-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 10px; }
  .sc { padding: 8px 12px; border-radius: 8px; border: 1px solid var(--border); display: flex; flex-direction: column; }
  .sc small { font-size: 10px; opacity: 0.7; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.8; margin-bottom: 3px; }
  .input { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tbl th, .tbl td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .mono { font-family: monospace; }
</style>
