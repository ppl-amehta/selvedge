<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { masters = {} } = $props();

  const ACCESSORIES = ['zip', 'button', 'fusing', 'thread', 'cord', 'snap button', 'eyelet', 'elastic', 'velcro'];

  let sheets = $state([]);
  let id = $state('');
  let costingDate = $state(new Date().toISOString().split('T')[0]);
  let sampleNo = $state('');
  let clientName = $state('');
  let productName = $state('');
  let productDescription = $state('');
  let fabrics = $state([{ vendor: '', fabricName: '', average: 0, rate: 0 }]);
  let accessories = $state([{ accType: '', vendor: '', rate: 0, average: 0 }]);
  let cuttingCost = $state(0);
  let machineCost = $state(0);
  let finishingCost = $state(0);
  let labelCost = $state(0);
  let brandings = $state([{ vendor: '', cost: 0 }]);
  let rejectionPct = $state(5.0);
  let finalMrp = $state(0);
  let customerPrice = $state(0);
  let customerBrandingCost = $state(0);
  let isSaving = $state(false);

  // Live financial calculations matching Costing sheet
  let fabricsTotal = $derived(fabrics.reduce((s, f) => s + (Number(f.average) || 0) * (Number(f.rate) || 0), 0));
  let accessoriesTotal = $derived(accessories.reduce((s, a) => s + (Number(a.average) || 0) * (Number(a.rate) || 0), 0));
  let brandingsTotal = $derived(brandings.reduce((s, b) => s + (Number(b.cost) || 0), 0));
  let baseCost = $derived(fabricsTotal + accessoriesTotal + brandingsTotal + (Number(cuttingCost) || 0) + (Number(machineCost) || 0) + (Number(finishingCost) || 0) + (Number(labelCost) || 0));
  let productionCost = $derived(baseCost * (1 + (Number(rejectionPct) || 0) / 100));
  let suggestedMrp = $derived(productionCost * 4);
  let activeMrp = $derived((Number(finalMrp) || 0) > 0 ? Number(finalMrp) : suggestedMrp);
  let gstPct = $derived(activeMrp < 2500 ? 5 : 12);
  let sellingPrice = $derived(activeMrp / (1 + gstPct / 100));
  let profitRs = $derived(sellingPrice - productionCost);
  let profitPct = $derived(sellingPrice > 0 ? (profitRs / sellingPrice) * 100 : 0);

  let custProfitRs = $derived((Number(customerPrice) || 0) > 0 ? (Number(customerPrice) - productionCost - (Number(customerBrandingCost) || 0)) : 0);
  let custProfitPct = $derived((Number(customerPrice) || 0) > 0 ? (custProfitRs / Number(customerPrice)) * 100 : 0);

  async function loadSheets() {
    sheets = await api.listCostingSheets().catch(() => []);
  }

  async function handleSave(e) {
    e.preventDefault();
    isSaving = true;
    try {
      await api.saveCostingSheet({
        id, costingDate, sampleNo, clientName, productName, productDescription,
        fabrics, accessories, cuttingCost: Number(cuttingCost) || 0,
        machineCost: Number(machineCost) || 0, finishingCost: Number(finishingCost) || 0,
        labelCost: Number(labelCost) || 0, brandings, rejectionPct: Number(rejectionPct) || 5,
        finalMrp: Number(finalMrp) || 0, customerPrice: Number(customerPrice) || 0,
        customerBrandingCost: Number(customerBrandingCost) || 0,
      });
      if (window.showToast) window.showToast('Costing Sheet saved', 'success');
      id = '';
      await loadSheets();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    } finally {
      isSaving = false;
    }
  }

  onMount(loadSheets);
</script>

<div class="floor-page">
  <span class="badge-green">Product Costing & Margin Calculator</span>
  <h2 style="margin:4px 0 12px;">Garment Costing, MRP & Customer Quote Sheet</h2>

  <form class="panel" onsubmit={handleSave}>
    <div class="grid-4">
      <div><span class="lbl">Date</span><input type="date" class="input" bind:value={costingDate} /></div>
      <div><span class="lbl">Sample #</span><input class="input" placeholder="D26120001" bind:value={sampleNo} /></div>
      <div>
        <span class="lbl">Client</span>
        <select class="input" bind:value={clientName}>
          <option value="">Select Client...</option>
          {#each (masters.clients || []) as cl}<option value={cl.name}>{cl.name}</option>{/each}
        </select>
      </div>
      <div>
        <span class="lbl">Product Name (optional until ready)</span>
        <input class="input" placeholder="Product Name..." bind:value={productName} />
      </div>
      <div style="grid-column:span 4;"><span class="lbl">Product Description</span><input class="input" bind:value={productDescription} /></div>
    </div>

    <!-- Multi-Fabric -->
    <div style="margin-top:14px;">
      <div class="row-head"><strong>Fabrics (Multiple)</strong><button type="button" class="btn btn-secondary btn-sm" onclick={() => fabrics = [...fabrics, { vendor: '', fabricName: '', average: 0, rate: 0 }]}>+ Add Fabric</button></div>
      {#each fabrics as fb, i}
        <div class="line-grid">
          <input class="input" placeholder="Vendor Name" bind:value={fb.vendor} />
          <input class="input" placeholder="Fabric Name" bind:value={fb.fabricName} />
          <input type="number" step="0.001" class="input mono" placeholder="Average" bind:value={fb.average} />
          <input type="number" step="0.01" class="input mono" placeholder="Rate ₹" bind:value={fb.rate} />
          <span class="mono">₹{((Number(fb.average) || 0) * (Number(fb.rate) || 0)).toFixed(2)}</span>
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => fabrics = fabrics.filter((_, idx) => idx !== i)}>✕</button>
        </div>
      {/each}
    </div>

    <!-- Multi-Accessories -->
    <div style="margin-top:14px;">
      <div class="row-head"><strong>Accessories (Multiple)</strong><button type="button" class="btn btn-secondary btn-sm" onclick={() => accessories = [...accessories, { accType: '', vendor: '', rate: 0, average: 0 }]}>+ Add Accessory</button></div>
      {#each accessories as ac, i}
        <div class="line-grid">
          <select class="input" bind:value={ac.accType}>
            <option value="">Accessory...</option>
            {#each ACCESSORIES as a}<option value={a}>{a}</option>{/each}
          </select>
          <input class="input" placeholder="Acc Vendor" bind:value={ac.vendor} />
          <input type="number" step="0.001" class="input mono" placeholder="Acc Avg" bind:value={ac.average} />
          <input type="number" step="0.01" class="input mono" placeholder="Acc Rate ₹" bind:value={ac.rate} />
          <span class="mono">₹{((Number(ac.average) || 0) * (Number(ac.rate) || 0)).toFixed(2)}</span>
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => accessories = accessories.filter((_, idx) => idx !== i)}>✕</button>
        </div>
      {/each}
    </div>

    <!-- Operations + Brandings -->
    <div class="grid-5" style="margin-top:14px;">
      <div><span class="lbl">Cutting (₹)</span><input type="number" step="0.01" class="input mono" bind:value={cuttingCost} /></div>
      <div><span class="lbl">Machine (₹)</span><input type="number" step="0.01" class="input mono" bind:value={machineCost} /></div>
      <div><span class="lbl">Finishing (₹)</span><input type="number" step="0.01" class="input mono" bind:value={finishingCost} /></div>
      <div><span class="lbl">Label (₹)</span><input type="number" step="0.01" class="input mono" bind:value={labelCost} /></div>
      <div><span class="lbl">Rejection (%)</span><input type="number" step="0.1" class="input mono" bind:value={rejectionPct} /></div>
    </div>

    <div style="margin-top:14px;">
      <div class="row-head"><strong>Design Branding (Multiple)</strong><button type="button" class="btn btn-secondary btn-sm" onclick={() => brandings = [...brandings, { vendor: '', cost: 0 }]}>+ Add Branding</button></div>
      {#each brandings as br, i}
        <div style="display:grid;grid-template-columns:2fr 1fr auto;gap:8px;margin-bottom:6px;">
          <input class="input" placeholder="Branding Vendor" bind:value={br.vendor} />
          <input type="number" step="0.01" class="input mono" placeholder="Branding Cost ₹" bind:value={br.cost} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => brandings = brandings.filter((_, idx) => idx !== i)}>✕</button>
        </div>
      {/each}
    </div>

    <!-- Pricing & Customer Quote Calculator -->
    <div class="calc-box" style="margin-top:16px;">
      <div class="calc-item"><small>Production Cost (+{rejectionPct}% rej)</small><strong class="mono">₹{productionCost.toFixed(2)}</strong></div>
      <div class="calc-item"><small>MRP * 4 (Reference)</small><strong class="mono">₹{suggestedMrp.toFixed(2)}</strong></div>
      <div class="calc-item"><small>Final MRP (Editable)</small><input type="number" step="1" class="input mono" bind:value={finalMrp} placeholder={suggestedMrp.toFixed(0)} /></div>
      <div class="calc-item"><small>GST ({gstPct}%) → SP (MRP - GST)</small><strong class="mono">₹{sellingPrice.toFixed(2)}</strong></div>
      <div class="calc-item"><small>MRP Profit</small><strong class="mono">₹{profitRs.toFixed(2)} ({profitPct.toFixed(1)}%)</strong></div>
    </div>

    <div class="calc-box" style="margin-top:10px;border-color:rgba(16,185,129,0.4);">
      <div class="calc-item"><small>Customer Price (₹)</small><input type="number" step="0.01" class="input mono" bind:value={customerPrice} /></div>
      <div class="calc-item"><small>Addl. Customer Branding (₹)</small><input type="number" step="0.01" class="input mono" bind:value={customerBrandingCost} /></div>
      <div class="calc-item"><small>Customer Profit (₹)</small><strong class="mono" style="color:#34d399;">₹{custProfitRs.toFixed(2)}</strong></div>
      <div class="calc-item"><small>Customer Profit (%)</small><strong class="mono" style="color:#34d399;">{custProfitPct.toFixed(1)}%</strong></div>
    </div>

    <div style="display:flex;justify-content:flex-end;margin-top:14px;">
      <button type="submit" class="btn btn-primary" disabled={isSaving}>{isSaving ? 'Saving...' : 'Save Costing Sheet'}</button>
    </div>
  </form>

  <div class="panel" style="margin-top:16px;overflow-x:auto;">
    <h3 style="margin-top:0;">Saved Costing Sheets ({sheets.length})</h3>
    <table class="tbl">
      <thead><tr><th>Date</th><th>Sample #</th><th>Product</th><th>Prod Cost</th><th>Final MRP (GST)</th><th>Profit (₹ / %)</th><th>Customer Quote Profit</th></tr></thead>
      <tbody>
        {#each sheets as s}
          <tr>
            <td>{s.costingDate}</td>
            <td class="mono">{s.sampleNo || '-'}</td>
            <td><strong>{s.productName || '-'}</strong><br/><small>{s.clientName || ''}</small></td>
            <td class="mono">₹{s.productionCost.toFixed(2)}</td>
            <td class="mono">₹{s.finalMrp.toFixed(2)} ({s.gstPct}%)</td>
            <td class="mono">₹{s.profitRs.toFixed(2)} ({s.profitPct.toFixed(1)}%)</td>
            <td class="mono">{s.customerPrice > 0 ? `₹${s.customerProfitRs.toFixed(2)} (${s.customerProfitPct.toFixed(1)}%)` : '-'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .floor-page { padding: 20px; max-width: 1450px; margin: 0 auto; }
  .badge-green { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #059669; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .grid-4 { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 10px; }
  .grid-5 { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 10px; }
  .line-grid { display: grid; grid-template-columns: 1.5fr 1.5fr 1fr 1fr auto auto; gap: 8px; margin-bottom: 6px; align-items: center; }
  .row-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px; font-size: 13px; }
  .calc-box { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 10px; padding: 12px; border: 1px solid var(--border); border-radius: 10px; background: rgba(255,255,255,0.02); }
  .calc-item { display: flex; flex-direction: column; gap: 3px; }
  .calc-item small { font-size: 10px; opacity: 0.75; }
  .lbl { display: block; font-size: 11px; font-weight: 600; opacity: 0.8; margin-bottom: 3px; }
  .input { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .tbl { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tbl th, .tbl td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .mono { font-family: monospace; }
</style>
