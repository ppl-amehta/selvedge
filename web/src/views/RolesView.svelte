<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  let { currentRole = null } = $props();

  let roles = $state([]);
  let isLoading = $state(false);
  let savingEmail = $state('');
  let passwordEdits = $state({});

  // New user form
  let newUser = $state({
    email: '',
    roleName: '',
    orderView: 'all fields',
    canOrderEntry: true,
    canOrderEdit: false,
    receivesEditMessage: true,
    isMaster: false,
    isAdmin: false,
    isActive: true,
    password: ''
  });

  async function loadRoles() {
    isLoading = true;
    try {
      roles = await api.getRoles();
    } finally {
      isLoading = false;
    }
  }

  async function saveRow(r) {
    savingEmail = r.email;
    try {
      const payload = {
        ...r,
        password: (passwordEdits[r.email] || '').trim() || undefined
      };
      await api.saveUserRole(payload);
      passwordEdits[r.email] = '';
      if (window.showToast) window.showToast(`Updated permissions for ${r.email}`, 'success');
      await loadRoles();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    } finally {
      savingEmail = '';
    }
  }

  async function addUser(e) {
    e.preventDefault();
    try {
      await api.saveUserRole(newUser);
      if (window.showToast) window.showToast(`Created user ${newUser.email}`, 'success');
      newUser = {
        email: '',
        roleName: '',
        orderView: 'all fields',
        canOrderEntry: true,
        canOrderEdit: false,
        receivesEditMessage: true,
        isMaster: false,
        isAdmin: false,
        isActive: true,
        password: ''
      };
      await loadRoles();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  async function removeUser(email) {
    try {
      await api.deleteUserRole(email);
      if (window.showToast) window.showToast(`Removed ${email}`, 'info');
      await loadRoles();
    } catch (err) {
      if (window.showToast) window.showToast(err.message, 'error');
    }
  }

  onMount(loadRoles);
</script>

<div class="roles-admin">
  <div style="margin-bottom:16px;">
    <span class="badge-admin">RBAC & Security</span>
    <h2 style="margin:4px 0 0;">Roles & Rights Management</h2>
    <p style="margin:2px 0 0;opacity:0.75;font-size:13px;">
      Manage authenticated staff accounts, field visibility, Order Entry/Edit rights, Edit Alert subscriptions, Master sample locks, and passwords.
    </p>
  </div>

  <!-- Add User Form -->
  <form class="panel" onsubmit={addUser} style="margin-bottom:16px;">
    <h3 style="margin-top:0;font-size:14px;">+ Add Staff Account</h3>
    <div class="add-grid">
      <input type="email" class="input" placeholder="Email (e.g. name@firstpromotional.com)" bind:value={newUser.email} required />
      <input type="text" class="input" placeholder="Role Name (e.g. Merchandiser)" bind:value={newUser.roleName} required />
      <select class="input" bind:value={newUser.orderView}>
        <option value="all fields">All Fields</option>
        <option value="no price and client info">No Price & Client Info</option>
      </select>
      <input type="password" class="input" placeholder="Initial Password (min 6 chars)" bind:value={newUser.password} required minlength="6" />
    </div>
    <div style="display:flex;gap:16px;flex-wrap:wrap;margin-top:10px;align-items:center;">
      <label class="chk"><input type="checkbox" bind:checked={newUser.canOrderEntry} /> Order Entry</label>
      <label class="chk"><input type="checkbox" bind:checked={newUser.canOrderEdit} /> Order Edit</label>
      <label class="chk"><input type="checkbox" bind:checked={newUser.receivesEditMessage} /> Edit Message</label>
      <label class="chk"><input type="checkbox" bind:checked={newUser.isMaster} /> Pattern Master (Notes Only)</label>
      <label class="chk"><input type="checkbox" bind:checked={newUser.isAdmin} /> Admin</label>
      <button type="submit" class="btn btn-primary btn-sm" style="margin-left:auto;">Create User</button>
    </div>
  </form>

  <!-- Roles Matrix Table -->
  <div class="panel" style="overflow-x:auto;">
    {#if isLoading}
      <p>Loading roles...</p>
    {:else}
      <table class="roles-table">
        <thead>
          <tr>
            <th>Email</th>
            <th>Role Name</th>
            <th>Order View</th>
            <th>Order Entry</th>
            <th>Order Edit</th>
            <th>Edit Msg</th>
            <th>Master</th>
            <th>Admin</th>
            <th>Active</th>
            <th>Reset Password</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each roles as r}
            <tr>
              <td class="mono"><strong>{r.email}</strong></td>
              <td><input type="text" class="input-sm" bind:value={r.roleName} /></td>
              <td>
                <select class="input-sm" bind:value={r.orderView}>
                  <option value="all fields">all fields</option>
                  <option value="no price and client info">no price and client info</option>
                </select>
              </td>
              <td class="center"><input type="checkbox" bind:checked={r.canOrderEntry} /></td>
              <td class="center"><input type="checkbox" bind:checked={r.canOrderEdit} /></td>
              <td class="center"><input type="checkbox" bind:checked={r.receivesEditMessage} /></td>
              <td class="center"><input type="checkbox" bind:checked={r.isMaster} /></td>
              <td class="center"><input type="checkbox" bind:checked={r.isAdmin} /></td>
              <td class="center"><input type="checkbox" bind:checked={r.isActive} /></td>
              <td>
                <input type="password" class="input-sm" placeholder="New password..." bind:value={passwordEdits[r.email]} />
              </td>
              <td style="white-space:nowrap;">
                <button type="button" class="btn btn-primary btn-sm" disabled={savingEmail === r.email} onclick={() => saveRow(r)}>
                  {savingEmail === r.email ? 'Saving...' : 'Save'}
                </button>
                {#if currentRole?.email !== r.email}
                  <button type="button" class="btn btn-secondary btn-sm" onclick={() => removeUser(r.email)}>✕</button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
</div>

<style>
  .roles-admin { padding: 20px; max-width: 1500px; margin: 0 auto; }
  .badge-admin { font-size: 11px; font-weight: 800; padding: 3px 8px; border-radius: 6px; background: #7c3aed; color: #fff; text-transform: uppercase; }
  .panel { background: var(--surface-1, rgba(255,255,255,0.03)); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
  .add-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 10px; }
  .input, .input-sm { padding: 7px 9px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface-2, #111827); color: inherit; font-size: 12px; width: 100%; box-sizing: border-box; }
  .chk { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; cursor: pointer; }
  .roles-table { width: 100%; border-collapse: collapse; font-size: 12px; }
  .roles-table th, .roles-table td { padding: 8px; border-bottom: 1px solid var(--border); text-align: left; }
  .center { text-align: center !important; }
  .mono { font-family: monospace; }
</style>
