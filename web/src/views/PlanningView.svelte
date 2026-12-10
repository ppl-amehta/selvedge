<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { masters = {}, currentRole = null } = $props();

  let plans = $state([]);
  let ordersList = $state([]);
  let masterProducts = $state([]);
  let isLoading = $state(false);
  let isSaving = $state(false);
  let searchQuery = $state('');

  // Form state (everything starts blank)
  let form = $state(createEmptyPlan());

  let newPatternInput = $state('');
  let newPharmaInput = $state('');
  let newVendorInputs = $state({ Cutting: '', Embroidery: '', Printing: '', Machine: '' });
  let customVendors = $state([]);

  const TOP_MEASUREMENT_POINTS = [
    'chest', 'length', 'shoulder', 'Sleeve length', 'sleeve open',
    'Front neck width', 'Front neck drop', 'Back neck width', 'Back neck drop',
    'sleeve hem height', 'Bottom hem height', 'neck rib width', 'sleeve rib width',
    'bottom rib width', 'pocket size', 'chest pocket size'
  ];
  const BOTTOM_MEASUREMENT_POINTS = [
    'Elastic to cut', 'relaxed waist', 'hips', 'Thighs', 'inseam', 'outseam',
    'length', 'bottom open', 'pocket size', 'cord length',
    'bottom rib height', 'bottom rib to cut', 'waist rib height'
  ];

  function createEmptyPlan() {
    return {
      id: '',
      orderId: '',
      orderNo: '',
      bookedDate: '',
      clientName: '',
      productId: '',
      productName: '',
      color: '',
      dispDate: '',
      orderQty: 0,
      balDispQty: 0,
      patternNos: [],
      pharmaNos: [],
      measurementChartNo: '',
      measurementChart: [],
      cuttingVendor: '',
      cuttingOut: '',
      cuttingIn: '',
      brandingVendor: '',
      brandingOut: '',
      brandingIn: '',
      machineVendor: '',
      machineOut: '',
      machineIn: '',
      washingVendor: 'Delux',
      washingOut: '',
      washingIn: '',
      finishingOut: '',
      finishingIn: '',
      notes: ''
    };
  }

  let allProductionVendors = $derived.by(() => {
    const base = masters.production_vendors || [];
    return [...base, ...customVendors];
  });

  function vendorsForStage(stages) {
    return allProductionVendors
      .filter(v => stages.includes((v.meta?.stage || '').trim()))
      .map(v => v.display_name);
  }

  async function addInlineVendor(stage, targetField) {
    const name = (newVendorInputs[stage] || '').trim();
    if (!name) return;
    try {
      await api.registerMaster('production_vendor', name, { stage });
    } catch {
      // still add locally if already registered
    }
    customVendors = [...customVendors, { display_name: name, meta: { stage } }];
    form[targetField] = name;
    newVendorInputs[stage] = '';
    if (window.showToast) window.showToast(`Added ${stage} vendor: ${name}`, 'success');
  }

  function getMeasurementPoints(prodName) {
    const mp = masterProducts.find(p => (p.productName || '').toLowerCase() === (prodName || '').toLowerCase());
    const g = (mp?.genre || '').toLowerCase();
    if (g.includes('jogger') || g.includes('pant') || g.includes('tight') || g.includes('short') || g.includes('skort')) {
      return BOTTOM_MEASUREMENT_POINTS;
    }
    return TOP_MEASUREMENT_POINTS;
  }

  function onSelectOrder(orderNo) {
    const ord = ordersList.find(o => o.production_order_no === orderNo);
    if (!ord) return;
    form.orderId = ord.id || '';
    form.orderNo = ord.production_order_no || '';
    form.bookedDate = ord.booking_date || '';
    form.clientName = currentRole?.orderView === 'no price and client info' ? 'Hidden' : (ord.client_name || '');
    form.productName = ord.product_name || '';
    form.color = ord.color_name || '';
    form.dispDate = ord.target_etd || '';
    form.orderQty = ord.total_qty || 0;
    form.balDispQty = ord.total_qty || 0;
    onSelectProduct(form.productName);
  }

  function onSelectProduct(productName) {
    form.productName = productName;
    const mp = masterProducts.find(p => (p.productName || '').toLowerCase() === (productName || '').toLowerCase());
    if (!mp) return;
    form.productId = mp.id || '';
    form.measurementChartNo = mp.measurementChartNo || mp.meta?.measurement_chart_no || '';
    const ph = mp.pharmaNo || mp.meta?.pharma_no || '';
    if (ph && !form.pharmaNos.includes(ph)) {
      form.pharmaNos = [...form.pharmaNos, ph];
    }
    if (ph && !form.patternNos.includes(ph)) {
      form.patternNos = [...form.patternNos, ph];
    }
    form.measurementChart = getMeasurementPoints(productName);
  }

  function addPatternTag() {
    const v = newPatternInput.trim();
    if (v && !form.patternNos.includes(v)) {
      form.patternNos = [...form.patternNos, v];
    }
    newPatternInput = '';
  }

  function addPharmaTag() {
    const v = newPharmaInput.trim();
    if (v && !form.pharmaNos.includes(v)) {
      form.pharmaNos = [...form.pharmaNos, v];
    }
    newPharmaInput = '';
  }

  async function loadAll() {
    isLoading = true;
    try {
      const [pList, oList, mList] = await Promise.all([
        api.getSimplePlans().catch(() => []),
        api.listOrders().catch(() => []),
        api.listMasterProducts(500, 0).catch(() => []),
      ]);
      plans = pList || [];
      ordersList = oList || [];
      masterProducts = mList || [];
    } finally {
      isLoading = false;
    }
  }

  async function handleSave(e) {
    e.preventDefault();
    if (!form.productName && !form.orderNo) {
      if (window.showToast) window.showToast('Select an Order or Product Name first', 'error');
      return;
    }
    isSaving = true;
    try {
      await api.saveSimplePlan(form);
      if (window.showToast) window.showToast('✓ Production Plan saved & synced to Daily Plan Calendar!', 'success');
      form = createEmptyPlan();
      await loadAll();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    } finally {
      isSaving = false;
    }
  }

  async function handleDelete(id) {
    try {
      await api.deleteSimplePlan(id);
      await loadAll();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  let filteredPlans = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return plans;
    return plans.filter(p =>
      (p.orderNo || '').toLowerCase().includes(q)
      || (p.clientName || '').toLowerCase().includes(q)
      || (p.productName || '').toLowerCase().includes(q)
      || (p.color || '').toLowerCase().includes(q)
    );
  });

  onMount(loadAll);
</script>

<div class="planning-v2">
  <div class="top-strip">
    <div>
      <span class="badge-station">Station 2 & 3 (Simplified)</span>
      <h2 style="margin:4px 0 0;">Production Planning</h2>
      <p style="margin:2px 0 0;opacity:0.75;font-size:13px;">Stage scheduling (Cutting · Branding · Machine · Washing · Finishing) — auto-feeds the Daily Plan Calendar.</p>
    </div>
    <!-- Prominent Client, Product, Color, Qty Header Summary -->
    <div class="summary-pills">
      <div class="sp-pill"><small>CLIENT</small><strong>{currentRole?.orderView === 'no price and client info' ? 'Hidden' : (form.clientName || '—')}</strong></div>
      <div class="sp-pill"><small>PRODUCT</small><strong>{form.productName || '—'}</strong></div>
      <div class="sp-pill"><small>COLOR</small><strong>{form.color || '—'}</strong></div>
      <div class="sp-pill"><small>QTY</small><strong>{form.orderQty || 0} Pcs</strong></div>
    </div>
  </div>

  <form class="panel" onsubmit={handleSave}>
    <div class="grid-4">
      <div class="fg">
        <label for="pl-ord">Order No (Pull Existing)</label>
        <select id="pl-ord" class="input" bind:value={form.orderNo} onchange={() => onSelectOrder(form.orderNo)}>
          <option value="">Select Order No...</option>
          {#each ordersList as o}
            <option value={o.production_order_no}>{o.production_order_no} — {o.product_name}</option>
          {/each}
        </select>
      </div>
      <div class="fg">
        <label for="pl-book">Booked Date</label>
        <input id="pl-book" type="date" class="input" bind:value={form.bookedDate} />
      </div>
      <div class="fg">
        <label for="pl-client">Client Name</label>
        <input id="pl-client" type="text" class="input" placeholder="Client Name" bind:value={form.clientName} readonly={currentRole?.orderView === 'no price and client info'} />
      </div>
      <div class="fg">
        <label for="pl-prod">Product (Master Sheet)</label>
        <select id="pl-prod" class="input" bind:value={form.productName} onchange={() => onSelectProduct(form.productName)}>
          <option value="">Select Product...</option>
          {#each masterProducts as mp}
            <option value={mp.productName}>{mp.productName}</option>
          {/each}
        </select>
      </div>
      <div class="fg">
        <label for="pl-col">Color</label>
        <input id="pl-col" type="text" class="input" placeholder="Color" bind:value={form.color} />
      </div>
      <div class="fg">
        <label for="pl-disp">Disp Date</label>
        <input id="pl-disp" type="date" class="input" bind:value={form.dispDate} />
      </div>
      <div class="fg">
        <label for="pl-oqty">Order Qty</label>
        <input id="pl-oqty" type="number" class="input" bind:value={form.orderQty} />
      </div>
      <div class="fg">
        <label for="pl-bqty">Bal 2 B Disp Qty</label>
        <input id="pl-bqty" type="number" class="input" bind:value={form.balDispQty} />
      </div>
    </div>

    <!-- Multiple Pattern & Pharma Nos + Master Measurement Chart (No Grading Chart) -->
    <div class="grid-3" style="margin-top:14px;">
      <div class="fg">
        <span class="lbl">Pattern Nos (Multiple)</span>
        <div class="tag-row">
          {#each form.patternNos as pat, i}
            <span class="tag">{pat} <button type="button" onclick={() => form.patternNos = form.patternNos.filter((_, idx) => idx !== i)}>×</button></span>
          {/each}
        </div>
        <div class="inline-add">
          <input type="text" class="input" placeholder="Add pattern..." bind:value={newPatternInput} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={addPatternTag}>+</button>
        </div>
      </div>

      <div class="fg">
        <span class="lbl">Pharma Nos (Multiple, auto-populated)</span>
        <div class="tag-row">
          {#each form.pharmaNos as ph, i}
            <span class="tag">{ph} <button type="button" onclick={() => form.pharmaNos = form.pharmaNos.filter((_, idx) => idx !== i)}>×</button></span>
          {/each}
        </div>
        <div class="inline-add">
          <input type="text" class="input" placeholder="Add pharma no..." bind:value={newPharmaInput} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={addPharmaTag}>+</button>
        </div>
      </div>

      <div class="fg">
        <span class="lbl">Master Measurement Chart {form.measurementChartNo ? `(#${form.measurementChartNo})` : ''}</span>
        <div class="mc-box">
          {#if form.productName}
            {#each getMeasurementPoints(form.productName) as pt}
              <span class="mc-chip">{pt}</span>
            {/each}
          {:else}
            <span style="opacity:0.6;font-size:12px;">Select a product to view linked measurement chart</span>
          {/if}
        </div>
      </div>
    </div>

    <!-- Stages Grid matching Planning.csv -->
    <div class="stages-grid" style="margin-top:16px;">
      <div class="stage-card">
        <h4>✂️ Cutting</h4>
        <span class="lbl">C Vendor</span>
        <select class="input" bind:value={form.cuttingVendor}>
          <option value="">Select C Vendor...</option>
          {#each vendorsForStage(['Cutting']) as v}
            <option value={v}>{v}</option>
          {/each}
        </select>
        <div class="inline-add" style="margin-top:4px;">
          <input type="text" class="input" placeholder="+ New Cutting Vendor" bind:value={newVendorInputs.Cutting} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => addInlineVendor('Cutting', 'cuttingVendor')}>Add</button>
        </div>
        <div class="two-col">
          <div><span class="lbl">Out</span><input type="date" class="input" bind:value={form.cuttingOut} /></div>
          <div><span class="lbl">In</span><input type="date" class="input" bind:value={form.cuttingIn} /></div>
        </div>
      </div>

      <div class="stage-card">
        <h4>🎨 Branding</h4>
        <span class="lbl">B Vendor (Embroidery / Printing)</span>
        <select class="input" bind:value={form.brandingVendor}>
          <option value="">Select B Vendor...</option>
          {#each vendorsForStage(['Embroidery', 'Printing']) as v}
            <option value={v}>{v}</option>
          {/each}
        </select>
        <div class="inline-add" style="margin-top:4px;">
          <input type="text" class="input" placeholder="+ New Printing Vendor" bind:value={newVendorInputs.Printing} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => addInlineVendor('Printing', 'brandingVendor')}>Add</button>
        </div>
        <div class="two-col">
          <div><span class="lbl">Out</span><input type="date" class="input" bind:value={form.brandingOut} /></div>
          <div><span class="lbl">In</span><input type="date" class="input" bind:value={form.brandingIn} /></div>
        </div>
      </div>

      <div class="stage-card">
        <h4>🧵 Machine</h4>
        <span class="lbl">M Vendor</span>
        <select class="input" bind:value={form.machineVendor}>
          <option value="">Select M Vendor...</option>
          {#each vendorsForStage(['Machine']) as v}
            <option value={v}>{v}</option>
          {/each}
        </select>
        <div class="inline-add" style="margin-top:4px;">
          <input type="text" class="input" placeholder="+ New Machine Vendor" bind:value={newVendorInputs.Machine} />
          <button type="button" class="btn btn-secondary btn-sm" onclick={() => addInlineVendor('Machine', 'machineVendor')}>Add</button>
        </div>
        <div class="two-col">
          <div><span class="lbl">Out</span><input type="date" class="input" bind:value={form.machineOut} /></div>
          <div><span class="lbl">In</span><input type="date" class="input" bind:value={form.machineIn} /></div>
        </div>
      </div>

      <div class="stage-card">
        <h4>🧼 Washing & ✨ Finishing</h4>
        <div class="two-col">
          <div><span class="lbl">Washing Out</span><input type="date" class="input" bind:value={form.washingOut} /></div>
          <div><span class="lbl">Washing In</span><input type="date" class="input" bind:value={form.washingIn} /></div>
        </div>
        <div class="two-col" style="margin-top:8px;">
          <div><span class="lbl">Finishing Out</span><input type="date" class="input" bind:value={form.finishingOut} /></div>
          <div><span class="lbl">Finishing In</span><input type="date" class="input" bind:value={form.finishingIn} /></div>
        </div>
      </div>
    </div>

    <div style="display:flex;justify-content:flex-end;gap:10px;margin-top:14px;">
      <button type="button" class="btn btn-secondary" onclick={() => form = createEmptyPlan()}>Clear</button>
      <button type="submit" class="btn btn-primary" disabled={isSaving}>
        {isSaving ? 'Saving...' : (form.id ? 'Update Plan Row' : '+ Save Plan Row')}
      </button>
    </div>
  </form>

  <!-- Planning Sheet Table -->
  <div class="panel" style="margin-top:16px;">
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;">
      <h3 style="margin:0;">Active Production Plan Sheet ({filteredPlans.length})</h3>
      <input type="text" class="input" style="width:240px;" placeholder="Filter order, client, product..." bind:value={searchQuery} />
    </div>
    <div style="overflow-x:auto;">
      <table class="plan-table">
        <thead>
          <tr>
            <th>Order No</th><th>Booked</th><th>Client</th><th>Product</th><th>Color</th><th>Disp Date</th>
            <th>Order Qty</th><th>Bal Qty</th><th>Cutting (V/Out/In)</th><th>Branding (V/Out/In)</th>
            <th>Machine (V/Out/In)</th><th>Washing (Out/In)</th><th>Finishing (Out/In)</th><th>Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredPlans as p}
            <tr>
              <td class="mono"><strong>{p.orderNo || '-'}</strong></td>
              <td>{p.bookedDate || '-'}</td>
              <td>{currentRole?.orderView === 'no price and client info' ? 'Hidden' : (p.clientName || '-')}</td>
              <td>{p.productName}</td>
              <td>{p.color || '-'}</td>
              <td>{p.dispDate || '-'}</td>
              <td class="mono">{p.orderQty}</td>
              <td class="mono">{p.balDispQty}</td>
              <td>{p.cuttingVendor || '-'}<br/><small>{p.cuttingOut || ''} → {p.cuttingIn || ''}</small></td>
              <td>{p.brandingVendor || '-'}<br/><small>{p.brandingOut || ''} → {p.brandingIn || ''}</small></td>
              <td>{p.machineVendor || '-'}<br/><small>{p.machineOut || ''} → {p.machineIn || ''}</small></td>
              <td><small>{p.washingOut || '-'} → {p.washingIn || '-'}</small></td>
              <td><small>{p.finishingOut || '-'} → {p.finishingIn || '-'}</small></td>
              <td>
                <button type="button" class="btn btn-secondary btn-sm" onclick={() => form = { ...p }}>Edit</button>
                <button type="button" class="btn btn-secondary btn-sm" onclick={() => handleDelete(p.id)}>✕</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
</div>

<style>
  .planning-v2 { padding: 20px; max-width: 1500px; margin: 0 auto; }
  .top-strip { display: flex; justify-content: space-between; align-items: center; gap: 16px; flex-wrap: wrap; margin-bottom: 16px; }
  .badge-station { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #2563eb; color: #fff; text-transform: uppercase; }
  .summary-pills { display: flex; gap: 10px; flex-wrap: wrap; }
  .sp-pill { background: var(--surface-2, rgba(255,255,255,0.05)); border: 1px solid var(--border); padding: 8px 12px; border-radius: 8px; display: flex; flex-direction: column; min-width: 110px; }
  .sp-pill small { font-size: 10px; opacity: 0.65; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .grid-4 { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 10px; }
  .grid-3 { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 12px; }
  .stages-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 12px; }
  .stage-card { border: 1px solid var(--border); border-radius: 10px; padding: 12px; background: rgba(255,255,255,0.02); }
  .stage-card h4 { margin: 0 0 8px; font-size: 13px; }
  .two-col { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 6px; }
  .fg { display: flex; flex-direction: column; gap: 4px; }
  .fg label, .lbl { font-size: 11px; font-weight: 600; opacity: 0.8; }
  .input { padding: 7px 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 13px; width: 100%; box-sizing: border-box; }
  .inline-add { display: flex; gap: 6px; }
  .tag-row { display: flex; flex-wrap: wrap; gap: 4px; min-height: 24px; }
  .tag { font-size: 11px; padding: 2px 7px; border-radius: 999px; background: rgba(59,130,246,0.2); border: 1px solid rgba(59,130,246,0.4); display: inline-flex; align-items: center; gap: 4px; }
  .tag button { background: none; border: none; color: inherit; cursor: pointer; padding: 0; }
  .mc-box { display: flex; flex-wrap: wrap; gap: 4px; padding: 8px; border: 1px solid var(--border); border-radius: 6px; min-height: 44px; }
  .mc-chip { font-size: 11px; padding: 2px 6px; border-radius: 4px; background: rgba(255,255,255,0.07); }
  .plan-table { width: 100%; border-collapse: collapse; font-size: 12px; }
  .plan-table th, .plan-table td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }
  .mono { font-family: monospace; }
</style>
