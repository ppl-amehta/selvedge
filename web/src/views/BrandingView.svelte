<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { masters = {}, currentRole = null } = $props();

  let challans = $state([]);
  let ordersList = $state([]);
  let nextChallanNo = $state('');
  let challanDate = $state(new Date().toISOString().split('T')[0]);
  let vendorName = $state('');
  let brandingType = $state('');
  let orderNo = $state('');
  let selectedOrderDetail = $state(null);
  let comment = $state('');
  let items = $state([createChallanItem()]);
  let isSaving = $state(false);

  // Receipt / QC Modal State
  let receivingChallan = $state(null);
  let qcComment = $state('');
  let rejectedQty = $state(0);
  let rejectionReason = $state('');
  let vendorDebitAmount = $state(0);
  let reworkQty = $state(0);
  let reworkReason = $state('');
  let reworkPrice = $state(0);

  const PALLA_OPTIONS = [
    'Front Body', 'Back Body', 'Left Sleeve', 'Right Sleeve',
    'Chest Pocket', 'Collar', 'Cuff', 'Hood', 'Lower Leg', 'Full Garment'
  ];

  function createChallanItem() {
    return { brandingFileUrl: '', position: '', color: '', palla: '', noOfPalla: 0, comment: '' };
  }

  let brandingVendors = $derived.by(() => {
    const pvs = (masters.production_vendors || []).filter(v =>
      ['Embroidery', 'Printing'].includes(v.meta?.stage || '')
    );
    return pvs.map(v => v.display_name);
  });

  let brandingTypesList = $derived.by(() => {
    const bt = (masters.branding_types || []).map(b => b.display_name || b.code);
    return bt.length ? bt : ['Print', 'DTF', 'Plastisol Print', 'HD print', 'Waterbased Print', 'Embroidery', 'Unik', 'Engraving'];
  });

  let orderBrandingFiles = $derived.by(() => {
    const list = [];
    for (const it of (selectedOrderDetail?.items || [])) {
      for (const b of (it.brandings || [])) {
        list.push({
          label: `${it.productName} · ${b.brandingType || ''} (${b.position || 'Pos'})`,
          url: b.brandingFileUrl || '',
          position: b.position || '',
          color: b.color || ''
        });
      }
    }
    return list;
  });

  async function onOrderChange() {
    if (!orderNo) { selectedOrderDetail = null; return; }
    try {
      const res = await api.getOrder(orderNo);
      selectedOrderDetail = res?.data || res;
    } catch {
      selectedOrderDetail = null;
    }
  }

  function applyOrderBranding(idx, label) {
    const found = orderBrandingFiles.find(f => f.label === label);
    if (!found) return;
    items[idx].brandingFileUrl = found.url || found.label;
    if (found.position) items[idx].position = found.position;
    if (found.color) items[idx].color = found.color;
  }

  function buildShareText(c) {
    const lines = [
      `Branding Challan: ${c.challanNo} (${c.challanDate})`,
      `Order: ${c.orderNo} | Vendor: ${c.vendorName} | Type: ${c.brandingType}`,
      ...(c.items || []).map((it, i) => `  ${i + 1}. Palla: ${it.palla} x ${it.noOfPalla} | Pos: ${it.position} | Color: ${it.color}`),
      c.comment ? `Note: ${c.comment}` : ''
    ].filter(Boolean);
    return lines.join('\n');
  }

  function shareWhatsApp(c) {
    window.open(`https://wa.me/?text=${encodeURIComponent(buildShareText(c))}`, '_blank');
  }

  function shareEmail(c) {
    window.location.href = `mailto:?subject=${encodeURIComponent('Branding Challan ' + c.challanNo)}&body=${encodeURIComponent(buildShareText(c))}`;
  }

  async function loadAll() {
    const [bRes, oList] = await Promise.all([
      api.listBrandingChallans().catch(() => ({ data: [] })),
      api.listOrders().catch(() => []),
    ]);
    challans = bRes?.data || [];
    nextChallanNo = bRes?.nextChallanNo || '';
    ordersList = oList || [];
  }

  async function handleSubmit(e) {
    e.preventDefault();
    isSaving = true;
    try {
      await api.createBrandingChallan({
        challanNo: nextChallanNo,
        challanDate,
        vendorName,
        brandingType,
        orderNo,
        items,
        comment
      });
      if (window.showToast) window.showToast(`Created Branding Challan ${nextChallanNo}`, 'success');
      vendorName = ''; brandingType = ''; orderNo = ''; comment = '';
      items = [createChallanItem()];
      await loadAll();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    } finally {
      isSaving = false;
    }
  }

  function openReceiveModal(c) {
    receivingChallan = c;
    qcComment = c.qcComment || '';
    rejectedQty = c.rejectedQty || 0;
    rejectionReason = c.rejectionReason || '';
    vendorDebitAmount = c.vendorDebitAmount || 0;
    reworkQty = c.reworkQty || 0;
    reworkReason = c.reworkReason || '';
    reworkPrice = c.reworkPrice || 0;
  }

  async function saveReceipt(e) {
    e.preventDefault();
    if (!receivingChallan) return;
    try {
      await api.receiveBrandingChallan(receivingChallan.id, {
        qcComment,
        rejectedQty: Number(rejectedQty) || 0,
        rejectionReason,
        vendorDebitAmount: Number(vendorDebitAmount) || 0,
        reworkQty: Number(reworkQty) || 0,
        reworkReason,
        reworkPrice: Number(reworkPrice) || 0,
      });
      if (window.showToast) window.showToast(`Recorded QC & Debit/Rework for ${receivingChallan.challanNo}`, 'success');
      receivingChallan = null;
      await loadAll();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  onMount(loadAll);
</script>

<div class="floor-page">
  <div class="page-head">
    <div>
      <span class="badge-purple">Branding Module</span>
      <h2 style="margin:4px 0 0;">Branding Challan, Palla Issue & Receipt QC</h2>
      <p style="margin:2px 0 0;opacity:0.75;font-size:13px;">Issue challans (WhatsApp / Email / Print) and track vendor rejections, debit notes, and rework pricing.</p>
    </div>
  </div>

  <form class="panel" onsubmit={handleSubmit}>
    <div class="grid-4">
      <div><label for="br-no" class="lbl">Challan No (Auto)</label><input id="br-no" class="input mono" bind:value={nextChallanNo} readonly /></div>
      <div><label for="br-dt" class="lbl">Date</label><input id="br-dt" type="date" class="input" bind:value={challanDate} /></div>
      <div>
        <label for="br-vn" class="lbl">Vendor Name</label>
        <select id="br-vn" class="input" bind:value={vendorName} required>
          <option value="">Select Branding Vendor...</option>
          {#each brandingVendors as v}<option value={v}>{v}</option>{/each}
        </select>
      </div>
      <div>
        <label for="br-bt" class="lbl">Branding Type</label>
        <select id="br-bt" class="input" bind:value={brandingType} required>
          <option value="">Select Branding Type...</option>
          {#each brandingTypesList as bt}<option value={bt}>{bt}</option>{/each}
        </select>
      </div>
      <div>
        <label for="br-ord" class="lbl">Production Order No</label>
        <select id="br-ord" class="input" bind:value={orderNo} onchange={onOrderChange} required>
          <option value="">Select Order...</option>
          {#each ordersList as o}
            <option value={o.production_order_no}>{o.production_order_no} — {o.product_name}</option>
          {/each}
        </select>
      </div>
      <div style="grid-column:span 3;"><label for="br-cm" class="lbl">Challan Comment</label><input id="br-cm" class="input" placeholder="Special placement / thread / curing notes..." bind:value={comment} /></div>
    </div>

    <div style="margin-top:14px;">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
        <strong style="font-size:13px;">Branding Line Items (Palla & Artwork)</strong>
        <button type="button" class="btn btn-secondary btn-sm" onclick={() => items = [...items, createChallanItem()]}>+ Add Palla Row</button>
      </div>
      {#each items as it, idx}
        <div class="item-row">
          {#if orderBrandingFiles.length > 0}
            <select class="input" onchange={(e) => applyOrderBranding(idx, e.currentTarget.value)}>
              <option value="">Pick Order Branding File...</option>
              {#each orderBrandingFiles as bf}<option value={bf.label}>{bf.label}</option>{/each}
            </select>
          {/if}
          <input class="input" placeholder="Branding File URL / Ref" bind:value={it.brandingFileUrl} />
          <input class="input" placeholder="Position (e.g. Left Chest)" bind:value={it.position} />
          <input class="input" placeholder="Branding Color" bind:value={it.color} />
          <select class="input" bind:value={it.palla}>
            <option value="">Palla...</option>
            {#each PALLA_OPTIONS as p}<option value={p}>{p}</option>{/each}
          </select>
          <input type="number" class="input mono" placeholder="No of Palla" bind:value={it.noOfPalla} min="0" />
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => items = items.filter((_, i) => i !== idx)}>✕</button>
        </div>
      {/each}
    </div>

    <div style="display:flex;justify-content:flex-end;margin-top:12px;">
      <button type="submit" class="btn btn-primary" disabled={isSaving}>{isSaving ? 'Issuing...' : 'Issue Branding Challan'}</button>
    </div>
  </form>

  <!-- Challans History & Receipt QC -->
  <div class="panel" style="margin-top:16px;overflow-x:auto;">
    <h3 style="margin-top:0;">Branding Challans ({challans.length})</h3>
    <table class="tbl">
      <thead>
        <tr>
          <th>Challan No</th><th>Date</th><th>Order No</th><th>Vendor</th><th>Type</th>
          <th>Pallas</th><th>Status</th><th>QC / Rejection / Rework</th><th>Share & Receive</th>
        </tr>
      </thead>
      <tbody>
        {#each challans as c}
          <tr>
            <td class="mono"><strong>{c.challanNo}</strong></td>
            <td>{c.challanDate}</td>
            <td class="mono">{c.orderNo}</td>
            <td>{c.vendorName}</td>
            <td>{c.brandingType}</td>
            <td>{(c.items || []).map(i => `${i.palla || 'Palla'}×${i.noOfPalla}`).join(', ') || '-'}</td>
            <td><span class="pill {c.status.toLowerCase()}">{c.status}</span></td>
            <td>
              {#if c.rejectedQty > 0 || c.reworkQty > 0 || c.qcComment}
                <small>
                  Rej: {c.rejectedQty} (Dr ₹{c.vendorDebitAmount}) · Rework: {c.reworkQty} (₹{c.reworkPrice})
                  {#if c.qcComment}<br/>{c.qcComment}{/if}
                </small>
              {:else}
                <small style="opacity:0.6;">Awaiting Receipt</small>
              {/if}
            </td>
            <td style="white-space:nowrap;">
              <button type="button" class="btn btn-secondary btn-sm" onclick={() => shareWhatsApp(c)}>WhatsApp</button>
              <button type="button" class="btn btn-secondary btn-sm" onclick={() => shareEmail(c)}>Email</button>
              <button type="button" class="btn btn-primary btn-sm" onclick={() => openReceiveModal(c)}>Receive / QC</button>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

  {#if receivingChallan}
    <div class="modal-bg">
      <form class="modal-card" onsubmit={saveReceipt}>
        <h3 style="margin-top:0;">Receive & QC — {receivingChallan.challanNo}</h3>
        <div class="grid-2">
          <div style="grid-column:span 2;"><span class="lbl">QC Comment</span><input class="input" bind:value={qcComment} placeholder="Inspection remarks..." /></div>
          <div><span class="lbl">No of Pcs Rejected</span><input type="number" class="input" bind:value={rejectedQty} min="0" /></div>
          <div><span class="lbl">Debit to Vendor (₹)</span><input type="number" step="0.01" class="input" bind:value={vendorDebitAmount} min="0" /></div>
          <div style="grid-column:span 2;"><span class="lbl">Rejection Reason</span><input class="input" bind:value={rejectionReason} /></div>
          <div><span class="lbl">No of Pcs Rework</span><input type="number" class="input" bind:value={reworkQty} min="0" /></div>
          <div><span class="lbl">Price for Rework (₹)</span><input type="number" step="0.01" class="input" bind:value={reworkPrice} min="0" /></div>
          <div style="grid-column:span 2;"><span class="lbl">Rework Reason</span><input class="input" bind:value={reworkReason} /></div>
        </div>
        <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:14px;">
          <button type="button" class="btn btn-secondary" onclick={() => receivingChallan = null}>Cancel</button>
          <button type="submit" class="btn btn-primary">Save QC & Debit/Rework</button>
        </div>
      </form>
    </div>
  {/if}
</div>

<style>
  .floor-page { padding: 20px; max-width: 1500px; margin: 0 auto; }
  .badge-purple { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #8b5cf6; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .grid-4 { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 10px; }
  .grid-2 { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.8; margin-bottom: 3px; }
  .input { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .item-row { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 8px; margin-bottom: 8px; align-items: center; }
  .tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tbl th, .tbl td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .mono { font-family: monospace; }
  .pill { font-size: 10px; font-weight: 700; padding: 2px 7px; border-radius: 999px; background: rgba(59,130,246,0.2); }
  .pill.rejected { background: rgba(239,68,68,0.25); color: #fca5a5; }
  .pill.received { background: rgba(16,185,129,0.25); color: #6ee7b7; }
  .modal-bg { position: fixed; inset: 0; background: rgba(0,0,0,0.7); display: flex; align-items: center; justify-content: center; z-index: 9000; padding: 16px; }
  .modal-card { background: #0f172a; border: 1px solid var(--border); border-radius: 12px; padding: 20px; max-width: 520px; width: 100%; }
</style>
