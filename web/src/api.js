// FPCC Selvedge Unified API Client
import { uploadMediaSmart } from './lib/mediaClient.js';

const API_BASE = '/api';

export function getActiveUserEmail() {
  try {
    return localStorage.getItem('selvedge-user-email') || 'rimpy@firstpromotional.com';
  } catch {
    return 'rimpy@firstpromotional.com';
  }
}

export function setActiveUserEmail(email) {
  try {
    localStorage.setItem('selvedge-user-email', email);
  } catch {
    // ignore
  }
}

function authHeaders(extra = {}) {
  return { ...extra };
}

async function parseJsonSafe(res, fallbackMsg) {
  const ct = res.headers.get('content-type') || '';
  if (!ct.includes('application/json')) {
    const txt = (await res.text().catch(() => '')).trim();
    if (res.status === 413) {
      throw new Error('File exceeds maximum serverless upload size (4 MB limit)');
    }
    throw new Error(txt ? `${fallbackMsg} (HTTP ${res.status})` : `${fallbackMsg} (HTTP ${res.status})`);
  }
  const json = await res.json();
  if (!res.ok || json.success === false) {
    throw new Error(json.error || fallbackMsg);
  }
  return json;
}

export const api = {
  async health() {
    const res = await fetch(`${API_BASE}/health`);
    return res.json();
  },

  async getMasters() {
    const res = await fetch(`${API_BASE}/masters/all`);
    const json = await res.json();
    return json.data || {};
  },

  async registerMaster(type, value, meta = {}) {
    const res = await fetch(`${API_BASE}/masters/register`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type, value, meta }),
    });
    return res.json();
  },

  async getNextOrderNo() {
    const res = await fetch(`${API_BASE}/orders/next-order-no`);
    const json = await res.json();
    return json.nextOrderNo || '';
  },

  async fetchZohoOrder(salesOrderNo) {
    const res = await fetch(`${API_BASE}/orders/zoho/fetch?salesOrderNo=${encodeURIComponent(salesOrderNo)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to fetch sales order from Zoho');
    }
    return json.data;
  },

  async uploadFile(file, opts = {}) {
    return uploadMediaSmart(file, opts);
  },

  async getProductGallery(productId) {
    const res = await fetch(`${API_BASE}/media/product/${encodeURIComponent(productId)}`);
    const json = await res.json();
    return json.data || [];
  },

  async createOrder(payload) {
    const res = await fetch(`${API_BASE}/orders`, {
      method: 'POST',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to create production order');
  },

  async updateOrder(orderNo, payload) {
    const res = await fetch(`${API_BASE}/orders/${encodeURIComponent(orderNo)}`, {
      method: 'PUT',
      credentials: 'include',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to update production order');
  },

  async dispatchOrder(orderNo) {
    const res = await fetch(`${API_BASE}/orders/${encodeURIComponent(orderNo)}/dispatch`, {
      method: 'POST',
      credentials: 'include',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
    });
    return parseJsonSafe(res, 'Failed to mark order dispatched');
  },

  async getOrder(orderNo) {
    const res = await fetch(`${API_BASE}/orders/${encodeURIComponent(orderNo)}`, {
      headers: authHeaders(),
    });
    return res.json();
  },

  async listOrders() {
    const res = await fetch(`${API_BASE}/orders`, { headers: authHeaders() });
    const json = await res.json();
    return json.data || [];
  },

  async login(email, password) {
    const res = await fetch(`${API_BASE}/auth/login`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password }),
    });
    return parseJsonSafe(res, 'Sign in failed');
  },

  async logout() {
    const res = await fetch(`${API_BASE}/auth/logout`, {
      method: 'POST',
      credentials: 'include',
    });
    return parseJsonSafe(res, 'Sign out failed');
  },

  async getMe() {
    const res = await fetch(`${API_BASE}/auth/me`, { credentials: 'include' });
    if (res.status === 401) return null;
    const json = await res.json();
    return json.data || null;
  },

  async getRoles() {
    const res = await fetch(`${API_BASE}/roles`, { credentials: 'include' });
    if (!res.ok) return [];
    const json = await res.json();
    return json.data || [];
  },

  async saveUserRole(payload) {
    const res = await fetch(`${API_BASE}/roles`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to save user role');
  },

  async deleteUserRole(email) {
    const res = await fetch(`${API_BASE}/roles/${encodeURIComponent(email)}`, {
      method: 'DELETE',
      credentials: 'include',
    });
    return parseJsonSafe(res, 'Failed to delete user role');
  },

  async getOrderAlerts() {
    const res = await fetch(`${API_BASE}/orders/alerts`, { credentials: 'include' });
    const json = await res.json();
    return json.data || [];
  },

  async acknowledgeOrderAlert(id) {
    const res = await fetch(`${API_BASE}/orders/alerts/${encodeURIComponent(id)}/ack`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({}),
    });
    return parseJsonSafe(res, 'Failed to acknowledge alert');
  },

  async getSimplePlans() {
    const res = await fetch(`${API_BASE}/planning/simple`, { headers: authHeaders() });
    const json = await res.json();
    return json.data || [];
  },

  async saveSimplePlan(plan) {
    const res = await fetch(`${API_BASE}/planning/simple`, {
      method: 'POST',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(plan),
    });
    return parseJsonSafe(res, 'Failed to save plan');
  },

  async deleteSimplePlan(id) {
    const res = await fetch(`${API_BASE}/planning/simple/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      headers: authHeaders(),
    });
    return parseJsonSafe(res, 'Failed to delete plan');
  },

  async getDailyPlan() {
    const res = await fetch(`${API_BASE}/planning/daily`, { headers: authHeaders() });
    const json = await res.json();
    return json.data || [];
  },

  async addDailyPlanEvent(ev) {
    const res = await fetch(`${API_BASE}/planning/daily`, {
      method: 'POST',
      headers: authHeaders({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(ev),
    });
    return parseJsonSafe(res, 'Failed to add daily plan event');
  },

  async deleteDailyPlanEvent(id) {
    const res = await fetch(`${API_BASE}/planning/daily/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      headers: authHeaders(),
    });
    return parseJsonSafe(res, 'Failed to delete daily plan event');
  },

  // Floor Operations: Cutting Marker/Entries, Branding, Stitching, Finishing, Packing & Costing
  async listCuttingEntries(orderNo = '') {
    const url = orderNo ? `${API_BASE}/floor/cutting-entries?orderNo=${encodeURIComponent(orderNo)}` : `${API_BASE}/floor/cutting-entries`;
    const res = await fetch(url, { credentials: 'include' });
    const json = await res.json();
    return json.data || [];
  },

  async addCuttingEntry(entry) {
    const res = await fetch(`${API_BASE}/floor/cutting-entries`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(entry),
    });
    return parseJsonSafe(res, 'Failed to save cutting entry');
  },

  async listBrandingChallans(orderNo = '') {
    const url = orderNo ? `${API_BASE}/floor/branding?orderNo=${encodeURIComponent(orderNo)}` : `${API_BASE}/floor/branding`;
    const res = await fetch(url, { credentials: 'include' });
    return res.json();
  },

  async createBrandingChallan(payload) {
    const res = await fetch(`${API_BASE}/floor/branding`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to create branding challan');
  },

  async receiveBrandingChallan(id, payload) {
    const res = await fetch(`${API_BASE}/floor/branding/${encodeURIComponent(id)}/receive`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to record branding receipt');
  },

  async listStitching(orderNo = '') {
    const url = orderNo ? `${API_BASE}/floor/stitching?orderNo=${encodeURIComponent(orderNo)}` : `${API_BASE}/floor/stitching`;
    const res = await fetch(url, { credentials: 'include' });
    const json = await res.json();
    return json.data || [];
  },

  async saveStitching(payload) {
    const res = await fetch(`${API_BASE}/floor/stitching`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to save stitching record');
  },

  async listFinishing(orderNo = '') {
    const url = orderNo ? `${API_BASE}/floor/finishing?orderNo=${encodeURIComponent(orderNo)}` : `${API_BASE}/floor/finishing`;
    const res = await fetch(url, { credentials: 'include' });
    return res.json();
  },

  async addFinishing(payload) {
    const res = await fetch(`${API_BASE}/floor/finishing`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to add finishing record');
  },

  async listPackingCartons(orderNo = '') {
    const url = orderNo ? `${API_BASE}/floor/packing?orderNo=${encodeURIComponent(orderNo)}` : `${API_BASE}/floor/packing`;
    const res = await fetch(url, { credentials: 'include' });
    return res.json();
  },

  async savePackingCarton(payload) {
    const res = await fetch(`${API_BASE}/floor/packing`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to save packing carton');
  },

  async listCostingSheets() {
    const res = await fetch(`${API_BASE}/floor/costing`, { credentials: 'include' });
    const json = await res.json();
    return json.data || [];
  },

  async saveCostingSheet(payload) {
    const res = await fetch(`${API_BASE}/floor/costing`, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return parseJsonSafe(res, 'Failed to save costing sheet');
  },

  async getNextParentCode() {
    const res = await fetch(`${API_BASE}/inventory/next-parent-code`);
    const json = await res.json();
    return json.nextParentCode || '';
  },

  async searchInvoices(query = '') {
    const url = query ? `${API_BASE}/inventory/invoices?q=${encodeURIComponent(query)}` : `${API_BASE}/inventory/invoices`;
    const res = await fetch(url);
    const json = await res.json();
    return json.data || [];
  },

  async getInvoice(invoiceNo) {
    const res = await fetch(`${API_BASE}/inventory/invoices/${encodeURIComponent(invoiceNo)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to fetch invoice ${invoiceNo}`);
    }
    return json.data;
  },

  async inwardParentLot(payload) {
    const res = await fetch(`${API_BASE}/inventory/inward`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to inward parent lot');
    }
    return json;
  },

  async gateInward(payload) {
    const res = await fetch(`${API_BASE}/inventory/gate-inward`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to submit gate inward');
    }
    return json;
  },

  async recordFloorCount(payload) {
    const res = await fetch(`${API_BASE}/inventory/floor-count`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to record floor count');
    }
    return json;
  },

  async recordBundleQC(payload) {
    const res = await fetch(`${API_BASE}/inventory/qc-inspect`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to submit bundle QC inspection');
    }
    return json;
  },

  async resolveDiscrepancy(parentCode, action, remarks = '') {
    const res = await fetch(`${API_BASE}/inventory/resolve-discrepancy`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ parentCode, action, remarks }),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to resolve discrepancy');
    }
    return json;
  },

  async listLots(stage = '') {
    const url = stage ? `${API_BASE}/inventory/lots?stage=${encodeURIComponent(stage)}` : `${API_BASE}/inventory/lots`;
    const res = await fetch(url);
    const json = await res.json();
    return json.data || [];
  },

  async getLot(parentCode) {
    const res = await fetch(`${API_BASE}/inventory/lots/${encodeURIComponent(parentCode)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to fetch lot ${parentCode}`);
    }
    return json.data;
  },

  async returnRemnant(payload) {
    const res = await fetch(`${API_BASE}/inventory/return-remnant`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to return remnant');
    }
    return json;
  },

  async listDiscrepancies() {
    const res = await fetch(`${API_BASE}/inventory/discrepancies`);
    const json = await res.json();
    return json.data || [];
  },

  async getGraphNode(nodeId) {
    const res = await fetch(`${API_BASE}/graph/nodes/${encodeURIComponent(nodeId)}`);
    return res.json();
  },

  async traverseGraph(start, edge, direction = 'OUT') {
    const params = new URLSearchParams({ start, edge: edge || '', direction });
    const res = await fetch(`${API_BASE}/graph/traverse?${params.toString()}`);
    return res.json();
  },

  async dispatchWorkflows() {
    const res = await fetch(`${API_BASE}/workflows/dispatch`, { method: 'POST' });
    return res.json();
  },

  // --- Station 2 & 3: Order Preparation & Planning ---
  async listOrdersForPrep() {
    const res = await fetch(`${API_BASE}/planning/orders`);
    const json = await res.json();
    return json.data || [];
  },

  async getOrderPrepAndPlan(orderId) {
    const res = await fetch(`${API_BASE}/planning/orders/${encodeURIComponent(orderId)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to fetch prep details for order ${orderId}`);
    }
    return json.data;
  },

  async savePharma(payload) {
    const res = await fetch(`${API_BASE}/planning/pharma`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to save pharma tech pack');
    }
    return json.data;
  },

  async saveBomLine(payload) {
    const res = await fetch(`${API_BASE}/planning/bom`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to save BOM line');
    }
    return json.data;
  },

  async deleteBomLine(lineId) {
    const res = await fetch(`${API_BASE}/planning/bom/${encodeURIComponent(lineId)}`, {
      method: 'DELETE'
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to delete BOM line');
    }
    return json;
  },

  async raiseProcurementPO(payload) {
    const res = await fetch(`${API_BASE}/planning/raise-po`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to raise procurement requisition');
    }
    return json.data;
  },

  async saveRoutingSteps(orderId, steps) {
    const res = await fetch(`${API_BASE}/planning/routing-steps`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ orderId, steps })
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to save routing steps');
    }
    return json.data;
  },

  async advanceOrderState(orderId, targetState, reason = '') {
    const res = await fetch(`${API_BASE}/planning/advance-state`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ orderId, targetState, reason })
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to advance order state to ${targetState}`);
    }
    return json.data;
  },

  // --- Station 4: Floor Cutting Station ---
  async listCuttingOrders() {
    const res = await fetch(`${API_BASE}/cutting/orders`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to list cutting orders');
    }
    return json.data || [];
  },

  async getCuttingJob(idOrOrderNo) {
    const res = await fetch(`${API_BASE}/cutting/job/${encodeURIComponent(idOrOrderNo)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to fetch cutting job ${idOrOrderNo}`);
    }
    return json.data;
  },

  async issueRollToJob(payload) {
    const res = await fetch(`${API_BASE}/cutting/issue-roll`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to issue roll to cutting job');
    }
    return json;
  },

  async recordCutLay(payload) {
    const res = await fetch(`${API_BASE}/cutting/record-lay`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to record cut lay');
    }
    return json.data;
  },

  async recordCuttingRemnant(payload) {
    const res = await fetch(`${API_BASE}/cutting/record-remnant`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to record remnant roll');
    }
    return json.data;
  },

  async getBundleSlip(bundleId) {
    const res = await fetch(`${API_BASE}/cutting/bundle-slip/${encodeURIComponent(bundleId)}`, {
      method: 'POST'
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || `Failed to fetch bundle slip ${bundleId}`);
    }
    return json.data;
  },

  // --- Sample Development & Product Creation ---

  async getNextDevelopmentNo() {
    const res = await fetch(`${API_BASE}/samples/next-development-no`);
    const json = await res.json();
    return json.nextDevelopmentNo || '';
  },

  async createSampleDevelopment(payload) {
    const res = await fetch(`${API_BASE}/samples`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to save sample development');
    }
    return json;
  },

  async getSampleDevelopment(id) {
    const res = await fetch(`${API_BASE}/samples/${encodeURIComponent(id)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Sample development not found');
    }
    return json.data;
  },

  async listSampleDevelopments(limit = 50, offset = 0) {
    const res = await fetch(`${API_BASE}/samples?limit=${limit}&offset=${offset}`);
    const json = await res.json();
    return json.data || [];
  },

  async updateSampleStatus(id, status, reworkNotes = '') {
    const res = await fetch(`${API_BASE}/samples/${encodeURIComponent(id)}/status`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status, reworkNotes })
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to update sample status');
    }
    return json;
  },

  async suggestSKU(brandLabel, genre, productName) {
    const url = `${API_BASE}/products/suggest-sku?brandLabel=${encodeURIComponent(brandLabel || '')}&genre=${encodeURIComponent(genre || '')}&productName=${encodeURIComponent(productName || '')}`;
    const res = await fetch(url);
    const json = await res.json();
    return json.skuCode || '';
  },

  async createMasterProduct(payload) {
    const res = await fetch(`${API_BASE}/products`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to create master product');
    }
    return json;
  },

  async getMasterProduct(id) {
    const res = await fetch(`${API_BASE}/products/${encodeURIComponent(id)}`);
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Master product not found');
    }
    return json.data;
  },

  async listMasterProducts(limit = 500, offset = 0) {
    const res = await fetch(`${API_BASE}/products?limit=${limit}&offset=${offset}`);
    const json = await res.json();
    return json.data || [];
  },

  async setClientProductPricing(payload) {
    const res = await fetch(`${API_BASE}/client-pricing`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'Failed to set client pricing');
    }
    return json;
  },

  async listClientProductPricing(clientId = '') {
    const url = clientId ? `${API_BASE}/client-pricing?clientId=${encodeURIComponent(clientId)}` : `${API_BASE}/client-pricing`;
    const res = await fetch(url);
    const json = await res.json();
    return json.data || [];
  }
};
