'use strict';
// SOLAKAKA SM809 Pro — native desktop UI (GTK 3 / WebKitGTK 4.1).
// Protocol work happens in the local Go service; this file only edits local
// profiles and asks the service for explicit, acknowledged operations.

const TOKEN = new URLSearchParams(location.search).get('t') || '';
const $ = s => document.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const clone = o => JSON.parse(JSON.stringify(o));
const THEME_KEY = 'sm809pro.theme';
const TAB_KEY = 'sm809pro.tab';

async function api(path, body) {
  const opt = { headers: { 'X-Token': TOKEN } };
  if (body !== undefined) {
    opt.method = 'POST';
    opt.headers['Content-Type'] = 'application/json';
    opt.body = JSON.stringify(body);
  }
  const r = await fetch('/api/' + path, opt);
  let j = null;
  try { j = await r.json(); } catch { /* empty */ }
  if (!r.ok) {
    const e = new Error((j && j.error) || ('Request failed (' + r.status + ')'));
    e.code = j && j.code;
    e.status = r.status;
    throw e;
  }
  return j;
}

let themeSettingValue = 'system';
try { themeSettingValue = localStorage.getItem(THEME_KEY) || 'system'; } catch { /* ignore */ }

let reported = 0;
function reportError(msg, where) {
  if (++reported > 20) return;
  fetch('/api/client-error', {
    method: 'POST', headers: { 'X-Token': TOKEN, 'Content-Type': 'application/json' },
    body: JSON.stringify({ message: String(msg).slice(0, 4000), where: where || '' }),
  }).catch(() => {});
}
window.addEventListener('error', e => reportError((e.error && e.error.stack) || e.message, 'ui'));
window.addEventListener('unhandledrejection', e => reportError((e.reason && e.reason.stack) || e.reason, 'promise'));

function toast(text, err) {
  const d = document.createElement('div');
  d.textContent = text;
  if (err) d.className = 'err';
  $('#toast').appendChild(d);
  setTimeout(() => d.remove(), err ? 7000 : 4200);
}

let modalOpen = false;
let onModalClosed = null;
function modal(html, onMount, onClosed) {
  $('#modalBox').innerHTML = html;
  $('#modal').classList.remove('hidden');
  modalOpen = true;
  onModalClosed = typeof onClosed === 'function' ? onClosed : null;
  if (onMount) onMount($('#modalBox'));
}
function closeModal() {
  if (!modalOpen) return;
  $('#modal').classList.add('hidden');
  $('#modalBox').innerHTML = '';
  modalOpen = false;
  const cb = onModalClosed;
  onModalClosed = null;
  if (cb) cb();
}
$('#modal').addEventListener('mousedown', e => { if (e.target.id === 'modal') closeModal(); });
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && modalOpen) { closeModal(); return; }
  if (e.key === 'Escape') closeMenus();
});
window.addEventListener('resize', () => { if (openMenuEl) closeMenus(); });

function confirmBox(title, text, okLabel, danger) {
  return new Promise(res => {
    modal(`<h2>${esc(title)}</h2><div class="modal-text">${text}</div><div class="foot"><button type="button" data-r="0">Cancel</button><button type="button" class="${danger ? 'danger' : 'primary'}" data-r="1">${esc(okLabel)}</button></div>`,
      box => box.querySelectorAll('[data-r]').forEach(b => b.onclick = () => { closeModal(); res(b.dataset.r === '1'); }));
  });
}
function promptBox(title, value, okLabel = 'OK') {
  return new Promise(res => {
    modal(`<h2>${esc(title)}</h2><input type="text" id="pb" class="modal-input" value="${esc(value)}"><div class="foot"><button type="button" data-r="0">Cancel</button><button type="button" class="primary" data-r="1">${esc(okLabel)}</button></div>`,
      box => {
        const inp = box.querySelector('#pb');
        inp.focus(); inp.select();
        const done = ok => { const v = inp.value.trim(); closeModal(); res(ok ? v : null); };
        inp.onkeydown = e => { if (e.key === 'Enter') done(true); if (e.key === 'Escape') done(false); };
        box.querySelectorAll('[data-r]').forEach(b => b.onclick = () => done(b.dataset.r === '1'));
      });
  });
}

// ---------------------------------------------------------------------------
// icons and theme

const ICONS = {
  profiles: '<path d="M4 7.5 12 3l8 4.5-8 4.5-8-4.5Z"/><path d="m4 12 8 4.5 8-4.5"/><path d="m4 16.5 8 4.5 8-4.5"/>',
  keys: '<rect x="6" y="2.8" width="12" height="18.4" rx="6"/><path d="M12 3.4v6.1"/><path d="M9.5 9.5h5"/>',
  performance: '<path d="M4 18a8 8 0 1 1 16 0"/><path d="m12 18 4.2-6.2"/><path d="M5.5 18h13"/>',
  lighting: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2.5 12h2M19.5 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  device: '<rect x="7" y="2.5" width="10" height="19" rx="5"/><path d="M12 3v7"/><path d="M9.5 10h5"/><path d="M9 15h6"/><path d="M10 18h4"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/>',
  more: '<path d="M12 5h.01M12 12h.01M12 19h.01" stroke-width="3"/>',
  lock: '<rect x="5" y="10.5" width="14" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5"/>',
  chevron: '<path d="m6 9 6 6 6-6"/>',
  check: '<path d="m5 12 4.5 4.5L19 7"/>',
};
function icon(name, cls = '') {
  return `<svg class="ico ${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ''}</svg>`;
}

function applyThemeSetting() {
  const setting = themeSettingValue;
  const light = setting === 'light' || (setting === 'system' && window.matchMedia &&
    window.matchMedia('(prefers-color-scheme: light)').matches);
  document.documentElement.dataset.theme = light ? 'light' : 'dark';
}
if (window.matchMedia) {
  const mq = window.matchMedia('(prefers-color-scheme: light)');
  const fn = () => { if (themeSettingValue === 'system') applyThemeSetting(); };
  if (mq.addEventListener) mq.addEventListener('change', fn); else if (mq.addListener) mq.addListener(fn);
}

// ---------------------------------------------------------------------------
// application state

const TABS = [
  { id: 'profiles', label: 'Profiles', icon: 'profiles' },
  { id: 'keys', label: 'Keys', icon: 'keys' },
  { id: 'performance', label: 'Performance', icon: 'performance' },
  { id: 'lighting', label: 'Lighting', icon: 'lighting' },
  { id: 'device', label: 'Device', icon: 'device' },
];
const TAB_ALIASES = { buttons: 'keys', dpi: 'performance', settings: 'keys', connection: 'device' };
let tab = (() => {
  try {
    let t = localStorage.getItem(TAB_KEY) || 'keys';
    t = TAB_ALIASES[t] || t;
    return TABS.some(x => x.id === t) ? t : 'keys';
  } catch { return 'keys'; }
})();

let S = null;
let draft = null;
let dirty = false;
let selButton = 0;
let selGroup = 'mouse';
let busy = false;
let polling = false;
let lastPagebarSig = '';
let lastHeaderSig = '';
let openMenuEl = null;
let openMenuAnchor = null;
let switchingProfile = '';
let switchRequestPending = false;
let busyNow = () => busy || !!switchingProfile;
let lastDeviceRefreshSig = '';
let osSettings = null;
let osSettingsLoading = false;
let osSettingsError = false;
let osSettingsFor = '';

function activeProfile() {
  if (!S) return null;
  return S.profiles.find(p => p.id === S.activeProfile) || null;
}
function profileById(id) { return (S && S.profiles.find(p => p.id === id)) || null; }
function deviceView() { return S ? S.state.device : null; }
function gate() { return deviceView() ? deviceView().writeGate : 'loading'; }
function mockMode() { return !!(S && (S.state.mock || S.mock)); }
function gateUsable() { const g = gate(); return g === 'ready' || g === 'mock'; }
function currentStatus() { const d = deviceView(); return d ? d.status : null; }

function activeButtons() { return (draft && Array.isArray(draft.buttons)) ? draft.buttons : []; }
function currentButton() { return activeButtons()[selButton] || { kind: 'special', code: [96, 0, 0] }; }
function physicalForButton(number) {
  return (S && Array.isArray(S.physicalButtons)) ? (S.physicalButtons.find(pb => pb.number === number) || null) : null;
}
function lockedForButton(number) { const pb = physicalForButton(number); return !!(pb && pb.locked); }
function defaultSelectableButton() {
  const pbs = (S && Array.isArray(S.physicalButtons)) ? S.physicalButtons.slice() : [];
  const first = pbs.filter(pb => !pb.locked).sort((a, b) => a.number - b.number)[0];
  return first ? first.number - 1 : 0;
}

function codeKey(c) { return (c || []).join(','); }
function codeEq(a, b) { return a && b && a.length === b.length && a.every((v, i) => v === b[i]); }
function kindForCode(c) {
  switch (c && c[0]) {
    case 16: return 'mouse';
    case 48: return 'fire';
    case 64: return 'dpi';
    case 80: return 'dpilock';
    case 96: return 'special';
    case 112: return 'key';
    case 128: return 'media';
    case 144: return 'macro';
    default: return 'special';
  }
}
function groupForButton(b) {
  if (!b) return 'mouse';
  if (b.kind === 'macro' || (b.code && b.code[0] === 144)) return 'macro';
  const k = b.kind || kindForCode(b.code);
  switch (k) {
    case 'mouse': return 'mouse';
    case 'key': return 'keyboard';
    case 'media': return 'media';
    case 'dpi': return 'dpi';
    case 'dpilock': return 'dpilock';
    case 'fire': return 'fire';
    case 'special': return 'special';
    default: return 'mouse';
  }
}

function keyNameMap() {
  const m = {};
  if (S && S.keyboardUsages) {
    for (const list of Object.values(S.keyboardUsages)) {
      for (const k of list) m[k.usage] = k.name;
    }
  }
  Object.assign(m, EXTRA_KEY_NAMES, MOUSE_BUTTON_NAMES);
  return m;
}
let keyNameCache = null;
function keyName(code) {
  if (!keyNameCache) keyNameCache = keyNameMap();
  return keyNameCache[code] || ('Key ' + code);
}
function consumerName(usage) {
  return CONSUMER_NAMES[usage] || ('Consumer 0x' + Number(usage).toString(16).toUpperCase().padStart(4, '0'));
}
function mouseActionName(bits) {
  if (!bits) return 'No mouse button';
  const names = { 1: 'Left click', 2: 'Right click', 4: 'Middle click', 8: 'Back', 16: 'Forward' };
  if (names[bits]) return names[bits];
  const parts = [];
  for (const v of [1, 2, 4, 8, 16]) if (bits & v) parts.push(names[v]);
  return parts.length ? parts.join('+') : ('Mouse action 0x' + Number(bits).toString(16).toUpperCase());
}
function comboLabel(mods, usage) {
  const p = [];
  if (mods & 1) p.push('Ctrl');
  if (mods & 2) p.push('Shift');
  if (mods & 4) p.push('Alt');
  if (mods & 8) p.push('Win');
  if (usage) p.push(keyName(usage));
  return p.join('+') || '—';
}
function macroById(id) { return ((draft && draft.macros) || []).find(m => m.id === id) || null; }
function macroForButton(b) { return b && b.kind === 'macro' ? macroById(b.macroId) : null; }
function macroModeLabel(t) { return t === 2 ? 'Repeat' : t === 3 ? 'Until any key' : 'While held'; }
function buttonLabel(b) {
  if (!b) return '—';
  if (b.kind === 'macro') {
    const m = macroById(b.macroId);
    return m ? ('Macro: ' + m.name) : 'Macro (not selected)';
  }
  const c = b.code || [];
  if (c.length === 3 && c[0] === 255 && c[1] === 255 && c[2] === 255) return 'Unassigned';
  switch (c[0]) {
    case 16: return mouseActionName(c[1]);
    case 48: return c[2] === 0 ? `Rapid fire (${c[1]} ms, while held)` : `Rapid fire (${c[1]} ms, ${c[2]} clicks)`;
    case 64: return c[1] === 1 ? 'DPI cycle' : c[1] === 2 ? 'DPI +' : c[1] === 3 ? 'DPI -' : 'DPI action';
    case 80: return `DPI lock ${(c[1] + 1) * 100}`;
    case 96: return c[1] === 0 ? 'Disabled' : c[1] === 4 ? 'Lighting on/off' : 'Special action';
    case 112: return comboLabel(c[1], c[2]);
    case 128: return consumerName(c[1] | (c[2] << 8));
    case 144: return 'Macro (not selected)';
    default: return `Unsupported action (${(c || []).map(v => Number(v).toString(16).padStart(2, '0').toUpperCase()).join(' ')})`;
  }
}
function lightingModeName(id) {
  const m = (S && S.lightingModes ? S.lightingModes : []).find(x => Number(x.id) === Number(id));
  return m ? m.name : `Mode ${id}`;
}
function chargeLabel(n) { return CHARGE_LABELS[Number(n)] || 'Unknown'; }
function gateLabel(g) {
  switch (g) {
    case 'ready': return 'Ready';
    case 'mock': return 'Demo';
    case 'permission-denied': return 'Permission denied';
    case 'node-missing': return 'Node missing';
    case 'incompatible': return 'Incompatible';
    case 'verification-failed': return 'Verification failed';
    case 'not-verified': return 'Not verified';
    case 'status-pending': return 'Status pending';
    case 'device-offline': return 'Mouse offline';
    case 'device-disconnected': return 'Disconnected';
    case 'no-selection': return 'Select a device';
    default: return 'Not ready';
  }
}
function gateClass(g) {
  if (g === 'ready') return 'ok';
  if (g === 'mock') return 'info';
  if (g === 'permission-denied' || g === 'incompatible') return 'bad';
  return 'warn';
}

function adoptActive() {
  const p = activeProfile();
  if (!p) { draft = null; dirty = false; return; }
  draft = clone(p);
  if (!Array.isArray(draft.macros)) draft.macros = [];
  if (!Array.isArray(draft.buttons)) draft.buttons = [];
  for (let i = 0; i < 16; i++) {
    if (!draft.buttons[i] || !Array.isArray(draft.buttons[i].code)) draft.buttons[i] = { kind: 'special', code: [96, 0, 0] };
  }
  dirty = false;
  if (!Number.isInteger(selButton) || selButton < 0 || selButton > 15) selButton = defaultSelectableButton();
  if (!S.actions || !S.actions.some(g => g.id === selGroup)) selGroup = 'mouse';
  lastDeviceRefreshSig = '';
}

async function reloadAll(adopt) {
  const all = await api('all');
  S = all;
  keyNameCache = null;
  if (S.state && S.state.theme) {
    themeSettingValue = S.state.theme;
    try { localStorage.setItem(THEME_KEY, themeSettingValue); } catch { /* ignore */ }
    applyThemeSetting();
  }
  if (!draft || adopt || !dirty) adoptActive();
  lastPagebarSig = '';
  lastHeaderSig = '';
  lastDeviceRefreshSig = deviceViewSignature();
  renderAll();
}

async function reloadPreservingDraft() {
  const all = await api('all');
  S = all;
  keyNameCache = null;
  if (!draft) adoptActive();
  else if (!S.profiles.some(p => p.id === draft.id)) adoptActive();
  else if (!dirty && draft.id !== S.activeProfile) adoptActive();
  renderAll();
}

async function guardDirty() {
  if (!dirty) return true;
  return confirmBox('Unsaved changes', 'The edits in the current profile have not been saved. They will be discarded. Continue?', 'Discard changes', true);
}

function markDirty(rerender) {
  dirty = true;
  renderPagebar();
  if (rerender !== false) renderView();
}

async function saveDraft(silent) {
  if (!draft) return false;
  if (!dirty) return true;
  if (busyNow()) return false;
  busy = true;
  renderPagebar();
  try {
    await api('profile/save', { profile: draft });
  } catch (e) {
    busy = false;
    renderPagebar();
    toast(friendlyError(e), true);
    return false;
  }
  busy = false;
  try {
    await reloadAll(true);
  } catch (e) {
    renderPagebar();
    toast('Saved, but the window could not be refreshed. Reopen the app if the display looks stale.', true);
    return true;
  }
  if (!silent) toast('Saved locally');
  return true;
}

function discardDraft() {
  if (!dirty || busyNow()) return;
  adoptActive();
  renderAll();
  toast('Changes discarded');
}

const PAGE_GROUPS = {
  keys: ['keys'],
  performance: ['dpi', 'dpiColors', 'poll', 'lod', 'power', 'sensor'],
  lighting: ['light'],
};

function friendlyError(e) {
  const code = e && e.code;
  const msg = String((e && e.message) || '');
  switch (code) {
    case 'name-taken': return 'A profile with that name already exists.';
    case 'last-profile': return 'The only profile cannot be deleted.';
    case 'not-found': return 'That item no longer exists.';
    case 'permission-denied':
    case 'node-missing': return 'The mouse cannot be accessed. Install the SM809 Pro udev rule and reconnect it.';
    case 'device-disconnected': return 'The mouse is disconnected.';
    case 'write-gate-closed': return msg || 'The mouse is not ready. Check the connection and try again.';
    case 'not-acknowledged': return msg || 'The mouse did not acknowledge the command; no confirmation was received.';
    case 'write-partial': return msg || 'Some command groups were acknowledged, but a later group failed.';
    case 'write-not-sent': return msg || 'The settings could not be sent to the mouse.';
    case 'invalid-groups': return msg || 'No valid command groups were selected.';
    case 'invalid-config': return msg || 'Some settings are not valid for this connection.';
    case 'no-selected-device': return 'Select a mouse first.';
    case 'device-not-present': return 'That mouse is no longer connected.';
    case 'scan-failed': return 'The device list could not be refreshed.';
    case 'not-active-profile': return 'Select that profile before applying it.';
    case 'interface-busy': return 'The mouse is busy in another application. Close it and try again.';
    case 'wired-required': return msg || 'This read-only operation is available over wired USB only.';
    case 'readback-unavailable': return msg || 'The wired read-only memory channel is not available on this device.';
    case 'memory-read-failed': return msg || 'The read-only settings memory read failed.';
    case 'memory-decode-failed': return msg || 'The flash read completed, but its contents could not be decoded into a safe profile.';
    case 'status-read-failed': return msg || 'The read-only status poll failed.';
    case 'status-pending': return msg || 'A valid status report is required first.';
    case 'mock-mode': return 'This action is unavailable in demo mode.';
    case 'os-settings-unavailable': return 'KDE pointer settings are not available in this session.';
    case 'os-settings-failed': return 'The KDE pointer settings could not be changed.';
    case 'invalid-os-setting': return 'One of the pointer values is out of range.';
    case 'sequence-mismatch': return 'Internal sequence check failed; no packet was sent.';
    case 'nothing-to-send': return 'There were no packets to send.';
    case 'backup-failed': return msg || 'The local safety backup could not be written; no packet was sent.';
    case 'unsafe-table': return 'The settings are not valid for safety validation.';
    default: break;
  }
  if (/DPI .*outside|must be .* multiple|invalid for PAW|polling rate .*not reported/i.test(msg)) return msg;
  if (/profile name/i.test(msg)) return 'Enter a valid profile name.';
  if (/import|profile file|unsupported import/i.test(msg)) return 'That file is not a valid SM809 Pro profile.';
  return msg || 'Something went wrong. Please try again.';
}

async function applyProfileGroups(groups, opts = {}) {
  if (!S || busyNow()) return null;
  if (!gateUsable()) { showTab('device'); return null; }
  const active = activeProfile();
  if (!active) { toast('Create a profile first', true); return null; }
  if (dirty) {
    const saved = await saveDraft(true);
    if (!saved) return null;
  }
  if (opts.confirm) {
    const ok = await confirmBox(opts.confirmTitle || 'Apply to mouse', opts.confirm, opts.confirmLabel || 'Apply', true);
    if (!ok) return null;
  }
  busy = true;
  renderPagebar();
  try {
    const res = await api('profile/apply', {
      id: S.activeProfile, acknowledge: true, groups, force: !!opts.force,
    });
    busy = false;
    await reloadAll(true);
    if (res.state === 'no-changes') toast(res.message);
    else if (res.mock) toast('Demo: simulated configuration transfer (no hardware addressed)');
    else toast(res.message);
    return res;
  } catch (e) {
    busy = false;
    await reloadAll(false).catch(() => {});
    if (e.code === 'write-partial' || e.code === 'not-acknowledged' || e.code === 'write-not-sent' || e.code === 'device-disconnected') {
      showApplyFailure(e);
    } else {
      toast(friendlyError(e), true);
    }
    return null;
  }
}

function showApplyFailure(e) {
  modal(`<h2>Settings not fully acknowledged</h2>
    <p class="modal-text">${esc(friendlyError(e))}</p>
    <div class="alert warn">A completed USB transfer or a firmware acknowledgement is not a verified flash write. If a group failed part way through, its mouse state is unknown. Reconnect the mouse and apply the remaining groups again.</div>
    <div class="foot"><button type="button" class="primary" data-r="close">Close</button></div>`,
    box => box.querySelector('[data-r=close]').onclick = closeModal);
}

async function applyPage() {
  if (!S || busyNow()) return;
  if (tab === 'device') return;
  const groups = PAGE_GROUPS[tab];
  if (!groups) return;
  await applyProfileGroups(groups);
}

// ---------------------------------------------------------------------------
// rendering: shell

function renderAll() {
  if (!S) return;
  renderHeader();
  renderNav();
  renderPagebar();
  renderView();
}

function deviceStatusInfo() {
  const dev = deviceView();
  if (mockMode()) return { label: 'Demo', dot: 'demo', title: 'Demo mode — no hardware is being accessed' };
  if (!dev.present) return { label: 'Disconnected', dot: 'off', title: 'No target mouse is connected' };
  if (!dev.selected) return { label: 'Select device', dot: 'warn', title: 'More than one target device is present; choose one on the Device page' };
  const sel = dev.selected;
  const g = gate();
  const title = `${sel.product || 'SM809 Pro'} — ${sel.modeLabel || 'Connected'}${dev.writeGateDetail ? ' — ' + dev.writeGateDetail : ''}`;
  if (g === 'ready') return { label: sel.modeLabel || 'Connected', dot: 'ok', title };
  if (g === 'mock') return { label: 'Demo', dot: 'demo', title };
  return { label: sel.modeLabel || 'Connected', dot: 'warn', title };
}

function renderHeader() {
  if (!S) return;
  const p = activeProfile();
  const pb = $('#profileBtn');
  const ds = deviceStatusInfo();
  const db = $('#deviceBtn');
  const sb = $('#settingsBtn');
  const switchingName = switchingProfile ? ((profileById(switchingProfile) || {}).name || '') : '';
  const sig = [p ? p.id : '', p ? p.name : '', S.profiles.length, switchingProfile, ds.label, ds.dot, ds.title].join('|');
  if (sig === lastHeaderSig) return;
  lastHeaderSig = sig;
  pb.className = 'header-btn profile-btn' + (switchingProfile ? ' is-busy' : '');
  pb.innerHTML = `<span class="profile-label">Profile</span><span class="profile-name">${esc(p ? p.name : 'None')}</span>${switchingProfile ? '<span class="profile-progress" aria-hidden="true"></span>' : icon('chevron')}`;
  pb.title = switchingProfile ? (switchingName ? `Switching to ${switchingName}…` : 'Switching profile…') : 'Switch profile';
  pb.disabled = !!switchingProfile || !S.profiles || !S.profiles.length;
  pb.setAttribute('aria-expanded', String(!!(openMenuEl && openMenuAnchor === pb)));
  pb.onclick = () => {
    if (openMenuEl && openMenuAnchor === pb) closeMenus();
    else openProfileMenu();
  };
  db.className = 'header-btn status-btn';
  db.innerHTML = `<span class="dot ${ds.dot}"></span><span>${esc(ds.label)}</span>`;
  db.title = ds.title;
  db.onclick = () => showTab('device');
  sb.innerHTML = icon('settings');
  sb.onclick = openSettingsModal;
}

function showTab(id) {
  if (!TABS.some(t => t.id === id) || id === tab) return;
  tab = id;
  try { localStorage.setItem(TAB_KEY, tab); } catch { /* ignore */ }
  closeMenus();
  renderAll();
}

function renderNav() {
  const nav = $('#tabs');
  nav.innerHTML = TABS.map(t => `<button type="button" class="nav-item ${t.id === tab ? 'on' : ''}" data-tab="${t.id}" ${t.id === tab ? 'aria-current="page"' : ''}>${icon(t.icon)}<span>${esc(t.label)}</span></button>`).join('');
  nav.querySelectorAll('[data-tab]').forEach(b => b.onclick = () => showTab(b.dataset.tab));
}

function pageMeta() {
  switch (tab) {
    case 'profiles': return { title: 'Profiles', sub: 'Save and switch complete sets of local settings. Switching a profile never writes the mouse.' };
    case 'keys': return { title: 'Keys', sub: 'Select a physical button, then choose its action. Left and Right Click are locked.' };
    case 'performance': return { title: 'Performance', sub: 'DPI, polling rate and sensor settings are stored in the mouse. Pointer settings apply to KDE Plasma.' };
    case 'lighting': return { title: 'Lighting', sub: 'Choose one of the verified SM809 lighting modes.' };
    case 'device': return { title: 'Device', sub: 'Connection mode, live status, compatibility evidence and read-only settings memory.' };
    default: return { title: '', sub: '' };
  }
}

function pagebarSignature() {
  const p = activeProfile();
  const d = deviceView();
  return [tab, gate(), mockMode() ? 'm' : '', dirty ? 'd' : '', busy ? 'b' : '', switchingProfile ? 's' : '',
    p ? p.id : '', p ? p.name : '', S.profiles.length, d && d.selected ? d.selected.fingerprint : ''].join('|');
}

function renderPagebar() {
  if (!S) return;
  const sig = pagebarSignature();
  if (sig === lastPagebarSig) return;
  lastPagebarSig = sig;
  const bar = $('#pagebar');
  const meta = pageMeta();
  const working = busyNow();
  let actions = '';
  if (tab === 'profiles') {
    actions = `<button type="button" id="pbNewProfile" class="primary">New profile</button><button type="button" id="pbImport">Import</button>`;
  } else if (tab === 'device') {
    if (dirty) actions += `<button type="button" id="pbDiscard" class="ghost" ${working ? 'disabled' : ''}>Discard</button><button type="button" id="pbSave" ${working ? 'disabled' : ''}>Save</button>`;
    actions += `<button type="button" id="pbRefresh">Refresh</button>`;
  } else {
    if (!gateUsable() && !mockMode()) {
      actions += `<button type="button" id="pbDeviceNote" class="connection-link"><span class="dot warn"></span>${esc(connectionNote())}</button>`;
    }
    if (dirty) actions += `<button type="button" id="pbDiscard" class="ghost" ${working ? 'disabled' : ''}>Discard</button>`;
    actions += `<button type="button" id="pbSave" ${(dirty && !working) ? '' : 'disabled'}>Save</button>`;
    const scope = tab === 'keys' ? 'button mapping and macros' : tab === 'performance' ? 'DPI, polling rate and sensor settings' : 'lighting';
    const applyTitle = !gateUsable() ? 'Connect and verify a mouse to apply settings' : (dirty ? `Save and send ${scope} to the mouse` : `Send changed ${scope} to the mouse`);
    const applyLabel = working ? 'Working…' : 'Apply to mouse';
    actions += `<button type="button" id="pbApply" class="primary" ${(!working && gateUsable()) ? '' : 'disabled'} title="${esc(applyTitle)}">${esc(applyLabel)}</button>`;
  }
  bar.innerHTML = `<div class="page-heading"><h1>${esc(meta.title)}</h1>${meta.sub ? `<p>${esc(meta.sub)}</p>` : ''}${dirty ? '<span class="unsaved-chip">Unsaved changes</span>' : ''}</div><div class="page-actions">${actions}</div>`;
  const bind = (id, fn) => { const el = bar.querySelector('#' + id); if (el) el.onclick = fn; };
  bind('pbNewProfile', createProfile);
  bind('pbImport', importProfile);
  bind('pbDeviceNote', () => showTab('device'));
  bind('pbDiscard', discardDraft);
  bind('pbSave', () => saveDraft(false));
  bind('pbApply', applyPage);
  bind('pbRefresh', refreshDevices);
}

function connectionNote() {
  switch (gate()) {
    case 'no-selection': return 'Select a mouse';
    case 'permission-denied':
    case 'node-missing': return 'Mouse access blocked';
    case 'incompatible': return 'Unsupported device';
    case 'verification-failed':
    case 'not-verified': return 'Mouse not verified';
    case 'device-offline': return 'Mouse offline';
    case 'status-pending': return 'Status pending';
    case 'device-disconnected': return 'Connect a mouse';
    default: return 'Mouse not ready';
  }
}

function renderView() {
  const v = $('#view');
  if (!v || !S) return;
  if (tab === 'profiles') { viewProfiles(v); return; }
  if (tab === 'keys') { viewKeys(v); return; }
  if (tab === 'performance') { viewPerformance(v); return; }
  if (tab === 'lighting') { viewLighting(v); return; }
  if (tab === 'device') { viewDevice(v); return; }
  v.innerHTML = '';
}

// ---------------------------------------------------------------------------
// menus and profiles

function closeMenus() {
  if (!openMenuEl) return;
  openMenuEl.remove();
  openMenuEl = null;
  if (openMenuAnchor) {
    openMenuAnchor.setAttribute('aria-expanded', 'false');
    openMenuAnchor = null;
  }
  document.removeEventListener('mousedown', menuOutside, true);
  document.removeEventListener('keydown', menuEscape, true);
}
function menuOutside(e) {
  if (!openMenuEl || openMenuEl.contains(e.target)) return;
  if (openMenuAnchor && openMenuAnchor.contains(e.target)) return;
  closeMenus();
}
function menuEscape(e) { if (e.key === 'Escape') closeMenus(); }

function positionPopover(menu, anchor) {
  const pad = 8, gap = 6;
  const r = anchor.getBoundingClientRect();
  const mw = menu.offsetWidth;
  const mh = menu.offsetHeight;
  menu.style.left = Math.max(pad, Math.min(window.innerWidth - mw - pad, r.right - mw)) + 'px';
  let top = r.bottom + gap;
  if (top + mh > window.innerHeight - pad) {
    const above = r.top - mh - gap;
    top = above >= pad ? above : Math.max(pad, window.innerHeight - mh - pad);
  }
  menu.style.top = top + 'px';
}

function openMenu(anchor, items) {
  closeMenus();
  const menu = document.createElement('div');
  menu.className = 'popmenu';
  menu.innerHTML = items.map((it, i) => `<button type="button" data-mi="${i}" class="${it.danger ? 'danger' : ''}" ${it.disabled ? 'disabled' : ''}>${esc(it.label)}</button>`).join('');
  document.body.appendChild(menu);
  positionPopover(menu, anchor);
  menu.querySelectorAll('[data-mi]').forEach(b => b.onclick = () => {
    const it = items[+b.dataset.mi];
    closeMenus();
    if (it && it.action) it.action();
  });
  openMenuEl = menu;
  openMenuAnchor = anchor;
  anchor.setAttribute('aria-expanded', 'true');
  setTimeout(() => {
    if (!openMenuEl) return;
    document.addEventListener('mousedown', menuOutside, true);
    document.addEventListener('keydown', menuEscape, true);
  }, 0);
}

function profileRow(p) {
  const active = p.id === S.activeProfile;
  return `<div class="profile-row ${active ? 'is-active' : ''}">
    <div class="profile-main">
      <span class="profile-row-name">${esc(p.name)}</span>
      ${active ? '<span class="badge active">Active</span>' : ''}
      <span class="muted small">${p.performance && p.performance.dpi ? p.performance.dpi.stageCount : '?'} DPI stages${Array.isArray(p.macros) && p.macros.length ? ' · ' + p.macros.length + ' macro' + (p.macros.length === 1 ? '' : 's') : ''}</span>
    </div>
    <div class="profile-row-actions">
      ${active ? '' : `<button type="button" class="small" data-prof="${esc(p.id)}" data-pact="activate">Use</button>`}
      <button type="button" class="small ghost" data-prof="${esc(p.id)}" data-pact="rename">Rename</button>
      <button type="button" class="icon-btn small" data-prof-menu="${esc(p.id)}" title="More actions" aria-label="More actions for ${esc(p.name)}">${icon('more')}</button>
    </div>
  </div>`;
}

function viewProfiles(v) {
  if (!S.profiles.length) {
    v.innerHTML = `<div class="panel empty-state">No profiles yet. Create one to get started.</div>`;
    return;
  }
  v.innerHTML = `<div class="stack">
    <div class="panel profile-panel">${S.profiles.map(profileRow).join('')}</div>
    <div class="panel">
      <div class="panel-head"><div><h2>Local profiles</h2><p class="hint">A profile is a local set of buttons, macros, DPI, lighting and performance settings. Selecting one never writes the mouse. Use <b>Apply to mouse</b> on a page to request a transfer.</p></div></div>
      <p class="hint">Unchanged command groups are skipped using the app's own record of acknowledged writes or a read from the mouse. That record is not a live device read and is not proof of flash persistence.</p>
    </div>
  </div>`;
  v.querySelectorAll('[data-prof]').forEach(b => b.onclick = async () => {
    const p = profileById(b.dataset.prof);
    if (!p) return;
    if (b.dataset.pact === 'activate') await switchProfile(p.id);
    else if (b.dataset.pact === 'rename') await renameProfile(p);
  });
  v.querySelectorAll('[data-prof-menu]').forEach(b => b.onclick = e => {
    e.stopPropagation();
    const p = profileById(b.dataset.profMenu);
    if (!p) return;
    openMenu(b, [
      { label: 'Duplicate', action: () => duplicateProfile(p) },
      { label: 'Export', action: () => exportProfile(p) },
      { label: 'Reset to defaults', action: () => resetProfile(p) },
      { label: 'Delete', danger: true, disabled: S.profiles.length <= 1, action: () => deleteProfile(p) },
    ]);
  });
}

async function switchProfile(id) {
  if (!S || id === S.activeProfile) return false;
  if (switchRequestPending || busyNow()) {
    toast('Wait for the current operation to finish', true);
    return false;
  }
  const target = profileById(id);
  if (!target) {
    toast(friendlyError({ code: 'profile-not-found' }), true);
    return false;
  }
  switchRequestPending = true;
  let activated = false;
  try {
    if (!await guardDirty()) return false;
    if (!S || id === S.activeProfile || busyNow()) return false;
    switchingProfile = id;
    closeMenus();
    renderHeader();
    renderPagebar();
    const st = await api('profile/activate', { id });
    activated = true;
    if (st && st.activeProfile) {
      S.state = st;
      S.activeProfile = st.activeProfile;
    }
    dirty = false;
    await reloadAll(true);
    const now = activeProfile();
    const ok = !!(now && now.id === id);
    if (ok) toast('Active profile: ' + now.name + ' (local only)');
    else toast('Active profile: ' + (now ? now.name : 'None'), true);
    return ok;
  } catch (e) {
    if (activated) {
      dirty = false;
      adoptActive();
      lastPagebarSig = '';
      renderAll();
      toast('Profile switched, but the window could not be refreshed. Reopen the app if the display looks stale.', true);
      return true;
    }
    toast(friendlyError(e), true);
    return false;
  } finally {
    switchRequestPending = false;
    if (switchingProfile) {
      switchingProfile = '';
      renderHeader();
      renderPagebar();
    }
  }
}

async function createProfile() {
  if (busyNow()) return;
  if (!await guardDirty()) return;
  const name = await promptBox('New profile', 'New profile', 'Create');
  if (!name) return;
  try {
    const r = await api('profile/create', { name });
    await api('profile/activate', { id: r.profile.id });
    await reloadAll(true);
    toast('Profile created');
  } catch (e) { toast(friendlyError(e), true); }
}

async function importProfile() {
  if (busyNow()) return;
  if (!await guardDirty()) return;
  const text = await pickTextFile('Import SM809 Pro profile');
  if (!text) return;
  try {
    const r = await api('profile/import', { text });
    await api('profile/activate', { id: r.profile.id });
    await reloadAll(true);
    toast('Profile imported');
  } catch (e) { toast(friendlyError(e), true); }
}

async function renameProfile(p) {
  const name = await promptBox('Rename profile', p.name, 'Rename');
  if (!name || name === p.name) return;
  try {
    await api('profile/rename', { id: p.id, name });
    if (draft && draft.id === p.id) draft.name = name;
    await reloadAll(false);
    toast('Profile renamed');
  } catch (e) { toast(friendlyError(e), true); }
}

async function duplicateProfile(p) {
  if (!await guardDirty()) return;
  try {
    const r = await api('profile/duplicate', { id: p.id, name: '' });
    await api('profile/activate', { id: r.profile.id });
    await reloadAll(true);
    toast('Profile duplicated');
  } catch (e) { toast(friendlyError(e), true); }
}

async function exportProfile(p) {
  try {
    const r = await api('profile/export', { id: p.id });
    await saveTextFile('Export SM809 Pro profile', r.filename, r.content);
  } catch (e) { toast(friendlyError(e), true); }
}

async function resetProfile(p) {
  const active = p.id === S.activeProfile;
  const note = active && dirty ? ' Unsaved changes to this profile will be lost.' : '';
  if (!await confirmBox('Reset profile', `Reset “${esc(p.name)}” to the local defaults?${note}`, 'Reset profile', true)) return;
  try {
    await api('profile/reset', { id: p.id });
    if (active) dirty = false;
    await reloadAll(active);
    toast('Profile reset locally (mouse not written)');
  } catch (e) { toast(friendlyError(e), true); }
}

async function deleteProfile(p) {
  if (S.profiles.length <= 1) return;
  const note = p.id === S.activeProfile && dirty ? ' Unsaved changes to this profile will be lost.' : '';
  if (!await confirmBox('Delete profile', `Delete the profile “${esc(p.name)}”?${note}`, 'Delete profile', true)) return;
  try {
    await api('profile/delete', { id: p.id });
    await reloadAll(false);
    toast('Profile deleted');
  } catch (e) { toast(friendlyError(e), true); }
}

function openProfileMenu() {
  if (!S || busyNow()) return;
  const anchor = $('#profileBtn');
  if (!anchor) return;
  closeMenus();
  const rows = (S.profiles || []).map(p => {
    const active = p.id === S.activeProfile;
    return `<button type="button" role="menuitemradio" aria-checked="${active}" class="profile-option${active ? ' cur' : ''}" data-profile-option="${esc(p.id)}"${active ? ' data-active="1"' : ''}>
      <span class="profile-check" aria-hidden="true">${active ? icon('check') : ''}</span>
      <span class="profile-option-name">${esc(p.name)}</span>
      ${active ? '<span class="badge active">Active</span>' : ''}
    </button>`;
  }).join('');
  const menu = document.createElement('div');
  menu.id = 'profileMenu';
  menu.className = 'popmenu profile-menu';
  menu.setAttribute('role', 'menu');
  menu.setAttribute('aria-label', 'Switch profile');
  menu.innerHTML = `<div class="profile-menu-title">Switch profile</div>
    <div class="profile-menu-list">${rows || '<p class="profile-menu-empty">No profiles yet.</p>'}</div>
    <div class="profile-menu-foot"><button type="button" class="profile-manage" id="profileManage">Manage profiles…</button></div>`;
  document.body.appendChild(menu);
  positionPopover(menu, anchor);
  menu.querySelectorAll('[data-profile-option]').forEach(b => b.onclick = async () => {
    const id = b.dataset.profileOption;
    closeMenus();
    if (id !== S.activeProfile) await switchProfile(id);
  });
  menu.querySelector('#profileManage').onclick = () => { closeMenus(); showTab('profiles'); };
  menu.addEventListener('keydown', e => {
    const options = Array.from(menu.querySelectorAll('button:not(:disabled)'));
    if (!options.length) return;
    const i = options.indexOf(document.activeElement);
    if (e.key === 'ArrowDown') { e.preventDefault(); options[(i + 1 + options.length) % options.length].focus(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); options[(i - 1 + options.length) % options.length].focus(); }
    else if (e.key === 'Home') { e.preventDefault(); options[0].focus(); }
    else if (e.key === 'End') { e.preventDefault(); options[options.length - 1].focus(); }
  });
  openMenuEl = menu;
  openMenuAnchor = anchor;
  anchor.setAttribute('aria-expanded', 'true');
  const current = menu.querySelector('[data-active]') || menu.querySelector('[data-profile-option]');
  if (current) current.focus({ preventScroll: true });
  setTimeout(() => {
    if (!openMenuEl) return;
    document.addEventListener('mousedown', menuOutside, true);
    document.addEventListener('keydown', menuEscape, true);
  }, 0);
}

function openSettingsModal() {
  if (!S) return;
  const t = themeSettingValue;
  modal(`<h2>Settings</h2>
    <div class="modal-section">
      <h3>Appearance</h3>
      <label class="field"><span>Theme</span><select id="themeSel">
        <option value="system" ${t === 'system' ? 'selected' : ''}>Match system</option>
        <option value="dark" ${t === 'dark' ? 'selected' : ''}>Dark</option>
        <option value="light" ${t === 'light' ? 'selected' : ''}>Light</option>
      </select></label>
      <p class="hint">Match system follows the KDE color scheme.</p>
    </div>
    <div class="modal-section">
      <h3>About</h3>
      <p><b>SOLAKAKA SM809 Pro Control</b> <span class="muted">version ${esc(S.version || '')}</span></p>
      <p class="hint">Native GTK/WebKitGTK front end with a token-protected local API. Configuration writes are explicit and acknowledged; the application never runs as root and never detaches unrelated kernel drivers.</p>
      <p class="hint">The reference protocols document 04f3:026e/f/d. This physical mouse reports 04f3:809e/f/d. Both groups require the HID descriptor and live status gate before writes.</p>
    </div>
    <div class="foot"><button type="button" data-r="close" class="primary">Close</button></div>`,
    box => {
      const sel = box.querySelector('#themeSel');
      sel.onchange = async () => {
        const value = sel.value;
        try {
          const st = await api('settings/theme', { theme: value });
          S.state = st;
          themeSettingValue = value;
          try { localStorage.setItem(THEME_KEY, value); } catch { /* ignore */ }
          applyThemeSetting();
          toast('Theme updated');
        } catch (e) {
          sel.value = themeSettingValue;
          toast(friendlyError(e), true);
        }
      };
      box.querySelector('[data-r=close]').onclick = closeModal;
    });
}

// ---------------------------------------------------------------------------
// file helpers

async function saveTextFile(title, suggestedName, content) {
  if (typeof window.smSaveText === 'function') {
    try {
      const ok = await window.smSaveText(title, suggestedName, content);
      if (ok) { toast('Saved'); return true; }
      return false;
    } catch (e) { toast('The save dialog failed.', true); }
  }
  try {
    const blob = new Blob([content], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url; a.download = suggestedName;
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
    toast('Saved ' + suggestedName);
    return true;
  } catch (e) { toast('Could not save the file.', true); return false; }
}

async function pickTextFile(title) {
  if (typeof window.smOpenText === 'function') {
    try {
      const text = await window.smOpenText(title);
      return text || null;
    } catch (e) { toast('The open dialog failed.', true); }
  }
  return await new Promise(resolve => {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = '.json,application/json';
    input.style.display = 'none';
    input.onchange = async () => {
      const f = input.files && input.files[0];
      input.remove();
      if (!f) { resolve(null); return; }
      if (f.size > 8 << 20) { toast('File is larger than 8 MB', true); resolve(null); return; }
      try { resolve(await f.text()); } catch (e) { toast('Could not read the file.', true); resolve(null); }
    };
    if ('oncancel' in input) input.oncancel = () => { input.remove(); resolve(null); };
    document.body.appendChild(input);
    input.click();
  });
}

// ---------------------------------------------------------------------------
// Keys

function physicalOrder() {
  const pbs = (S && Array.isArray(S.physicalButtons)) ? S.physicalButtons.slice() : [];
  if (!pbs.length) return Array.from({ length: 16 }, (_, i) => i + 1);
  return pbs.sort((a, b) => a.number - b.number).map(pb => pb.number);
}
function slotTiles() {
  const entries = activeButtons();
  const saved = activeProfile() ? activeProfile().buttons : entries;
  return physicalOrder().map(number => {
    const i = number - 1;
    const b = entries[i] || { kind: 'special', code: [96, 0, 0] };
    const changed = saved && saved[i] && !codeEq(b.code, saved[i].code);
    const locked = lockedForButton(number);
    const label = buttonLabel(b);
    const title = locked ? `Button ${number} — locked to ${label}` : label;
    return `<button type="button" data-slot="${i}" class="button-tile ${i === selButton ? 'sel' : ''} ${changed ? 'changed' : ''} ${locked ? 'locked' : ''} ${b.kind !== 'macro' && label.startsWith('Unsupported') ? 'unknown' : ''}" title="${esc(title)}">
      <span class="button-num">${number}</span>
      ${locked ? `<span class="lock-badge" aria-label="Locked">${icon('lock')}</span>` : ''}
      <span class="button-label">${esc(label)}</span>
      ${changed ? '<span class="changed-dot"></span>' : ''}
    </button>`;
  }).join('');
}

function mouseHotspotsHTML() {
  const pbs = (S && Array.isArray(S.physicalButtons)) ? S.physicalButtons : [];
  return pbs.map(pb => {
    const pos = SM809PRO_BUTTONS[pb.number];
    if (!pos) return '';
    const i = pb.number - 1;
    const selected = i === selButton;
    const b = activeButtons()[i] || { kind: 'special', code: [96, 0, 0] };
    const title = `Button ${pb.number}: ${buttonLabel(b)}${pb.locked ? ` (locked to ${pb.lockedTo || buttonLabel(b)})` : ''}`;
    return `<button type="button" class="mouse-hotspot${selected ? ' sel' : ''}${pb.locked ? ' locked' : ''}" data-slot="${i}" style="left:${pos.x}%;top:${pos.y}%" title="${esc(title)}" aria-label="${esc(title)}" aria-pressed="${selected}"></button>`;
  }).join('');
}
function mouseMarker() {
  const number = selButton + 1;
  const pos = SM809PRO_BUTTONS[number];
  if (!pos) return '';
  return `<div class="mouse-marker" id="mouseMarker" aria-hidden="true" style="left:${pos.x}%;top:${pos.y}%"><span class="mouse-marker-num">${number}</span></div>`;
}
function selectedButtonSummary() {
  const number = selButton + 1;
  return `<div class="mouse-selection" id="mouseSelection" aria-live="polite">
    <span class="sel-button">Selected: Button ${number}</span>
    <span class="sel-function">${esc(buttonLabel(currentButton()))}</span>
    ${lockedForButton(number) ? `<span class="lock-chip">${icon('lock')}Locked</span>` : ''}
  </div>`;
}
function mouseVisualHTML() {
  return `<div class="mouse-stage">
    <img class="mouse-photo" src="${SM809PRO_PHOTO}" width="1024" height="1024" alt="SOLAKAKA SM809 Pro Tri-Mode mouse with its nine side buttons, top buttons, scroll wheel and a small USB dongle" draggable="false">
    <div class="mouse-overlay">${mouseHotspotsHTML()}${mouseMarker()}</div>
  </div>`;
}

function viewKeys(v) {
  if (!draft) {
    v.innerHTML = `<div class="panel empty-state">Create a profile in Profiles first.</div>`;
    return;
  }
  v.innerHTML = `<div class="keys-layout">
    <section class="panel mouse-panel">
      <div class="panel-head">
        <div><h2>Button layout</h2><p class="hint">Choose a button on the mouse or in the list. The red marker shows the physical button you are editing.</p></div>
        <div class="row"><button type="button" id="manageMacros" class="ghost small">Macros</button><button type="button" id="resetButtons" class="ghost small" title="Reset all button assignments to the SM809 Pro defaults">Reset buttons</button></div>
      </div>
      <div class="mouse-visual">${mouseVisualHTML()}</div>
      <div id="mouseSelectionWrap">${selectedButtonSummary()}</div>
      <div class="button-grid">${slotTiles()}</div>
    </section>
    <section class="panel assign-panel" id="assignPanel"></section>
  </div>`;
  v.querySelectorAll('[data-slot]').forEach(el => el.onclick = () => {
    const i = +el.dataset.slot;
    if (!Number.isInteger(i) || i < 0 || i > 15) return;
    selButton = i;
    selGroup = groupForButton(currentButton());
    renderView();
  });
  v.querySelector('#resetButtons').onclick = async () => {
    if (!await confirmBox('Reset buttons', 'Reset all button assignments to the SM809 Pro defaults? The profile will still need to be saved and applied.', 'Reset buttons', true)) return;
    draft.buttons = clone(S.defaultButtons);
    syncMacroButtonCodes();
    selGroup = groupForButton(currentButton());
    markDirty(true);
  };
  v.querySelector('#manageMacros').onclick = openMacroManager;
  renderButtonEditor(v.querySelector('#assignPanel'));
}

function actionGroups() { return (S && S.actions) || []; }
function groupItems(id) {
  const g = actionGroups().find(x => x.id === id);
  return g ? g.items : [];
}

function renderButtonEditor(box) {
  if (!draft || !box) return;
  const number = selButton + 1;
  const b = currentButton();
  const title = `Button ${number}`;
  const current = buttonLabel(b);
  let h = `<div class="assign-head">
      <div><div class="eyebrow">Assignment</div><h2>${esc(title)}</h2></div>
      <div class="current-action"><span class="muted">Current</span><b>${esc(current)}</b></div>
    </div>`;
  if (lockedForButton(number)) {
    const info = physicalForButton(number);
    h += `<div class="locked-callout">${icon('lock')}<div><b>This button is locked</b><p>Button ${number} is permanently assigned to ${esc(info && info.lockedTo ? info.lockedTo : current)}. Essential click functions cannot be changed, imported, or reset to another action.</p></div></div>`;
    box.innerHTML = h;
    return;
  }
  if (b.kind !== 'macro' && buttonLabel(b).startsWith('Unsupported')) {
    h += `<div class="inline-warning">This button has an action this app does not recognize. Choose an action below to replace it.</div>`;
  }
  h += `<div class="category-tabs">${actionGroups().map(g => `<button type="button" data-group="${esc(g.id)}" class="${g.id === selGroup ? 'on' : ''}">${esc(g.label)}</button>`).join('')}</div><div id="catBody"></div>`;
  box.innerHTML = h;
  box.querySelectorAll('[data-group]').forEach(btn => btn.onclick = () => { selGroup = btn.dataset.group; renderView(); });
  const body = box.querySelector('#catBody');

  if (selGroup === 'keyboard') {
    renderKeyboardEditor(body, b);
    return;
  }
  if (selGroup === 'fire') {
    renderFireEditor(body, b);
    return;
  }
  if (selGroup === 'macro') {
    renderMacroAssignment(body, b);
    return;
  }
  const items = groupItems(selGroup);
  body.innerHTML = `<p class="hint">Choose an action for this physical button.</p><div class="catalog">${items.map(a => `<button type="button" data-fixed="${esc(codeKey(a.code))}" class="${a.kind === 'fixed' && codeEq(b.code, a.code) && b.kind !== 'macro' ? 'cur' : ''}">${esc(a.label)}</button>`).join('')}</div>`;
  body.querySelectorAll('[data-fixed]').forEach(btn => btn.onclick = () => {
    const a = items.find(x => codeKey(x.code) === btn.dataset.fixed);
    if (a) assignButton(a.kind, a.code);
  });
}

function keyboardKeyOptions(selected) {
  const groups = (S && S.keyboardUsages) || {};
  let html = '';
  let found = false;
  for (const [name, list] of Object.entries(groups)) {
    html += `<optgroup label="${esc(name)}">`;
    for (const k of list) {
      if (k.usage === selected) found = true;
      html += `<option value="${k.usage}" ${k.usage === selected ? 'selected' : ''}>${esc(k.name)}</option>`;
    }
    html += '</optgroup>';
  }
  if (selected && !found) html = `<option value="${selected}" selected>${esc(keyName(selected))}</option>` + html;
  return html;
}

function renderKeyboardEditor(body, b) {
  const items = groupItems('keyboard').filter(a => a.kind === 'fixed');
  const isKey = b.kind === 'key';
  let mods = isKey ? (b.code[1] || 0) : 0;
  let key = isKey ? (b.code[2] || 0) : 0;
  body.innerHTML = `<p class="hint">Choose a single key and any modifiers held with it. The firmware form is 112, modifiers, HID usage.</p>
    <div class="mod-row">${['Ctrl', 'Shift', 'Alt', 'Win'].map((m, k) => `<label class="check"><input type="checkbox" data-mod="${1 << k}" ${mods & (1 << k) ? 'checked' : ''}><span>${m}</span></label>`).join('')}</div>
    <div class="keyboard-row">
      <select id="keySelect" aria-label="Key" style="min-width:220px">${keyboardKeyOptions(key)}</select>
      <button type="button" class="primary" id="keyAssign">Assign</button>
    </div>
    <div class="assign-preview" id="keyPreview"></div>
    <div class="preset-row"><span class="muted">Presets</span>${items.map(a => `<button type="button" class="small ghost" data-fixed="${esc(codeKey(a.code))}">${esc(a.label)}</button>`).join('')}</div>`;
  const sel = body.querySelector('#keySelect');
  if (!key) { const first = sel.querySelector('option'); if (first) { key = Number(first.value); sel.value = String(key); } }
  const preview = body.querySelector('#keyPreview');
  const upd = () => { preview.textContent = key ? 'Assigns ' + comboLabel(mods, key) : 'Choose a key first.'; };
  body.querySelectorAll('[data-mod]').forEach(cb => cb.onchange = () => { mods = cb.checked ? mods | +cb.dataset.mod : mods & ~+cb.dataset.mod; upd(); });
  sel.onchange = () => { key = +sel.value; upd(); };
  upd();
  body.querySelector('#keyAssign').onclick = () => {
    if (!key) { toast('Choose a key first', true); return; }
    assignButton('key', [112, mods, key]);
  };
  body.querySelectorAll('[data-fixed]').forEach(btn => btn.onclick = () => {
    const a = items.find(x => codeKey(x.code) === btn.dataset.fixed);
    if (a) assignButton('key', a.code);
  });
}

function renderFireEditor(body, b) {
  const isFire = b.kind === 'fire';
  const interval = isFire ? b.code[1] : 16;
  const count = isFire ? b.code[2] : 2;
  const items = groupItems('fire').filter(a => a.kind === 'fixed');
  body.innerHTML = `<p class="hint">Rapid fire uses the firmware's 48, interval, count action. Set clicks to 0 to fire while the button is held.</p>
    <div class="form-row rapidfire-row">
      <label class="field"><span>Interval</span><span class="input-row"><input type="number" id="rfInterval" min="1" max="255" value="${interval}"><span class="unit">ms</span></span></label>
      <label class="field"><span>Clicks</span><input type="number" id="rfCount" min="0" max="255" value="${count}"></label>
    </div>
    <div class="row-actions"><button type="button" class="primary" id="rfAssign">Assign rapid fire</button></div>
    <div class="preset-row"><span class="muted">Presets</span>${items.map(a => `<button type="button" class="small ghost" data-fixed="${esc(codeKey(a.code))}">${esc(a.label)}</button>`).join('')}</div>`;
  body.querySelector('#rfAssign').onclick = () => {
    const iv = Math.max(1, Math.min(255, Math.floor(Number(body.querySelector('#rfInterval').value) || 0)));
    const ct = Math.max(0, Math.min(255, Math.floor(Number(body.querySelector('#rfCount').value) || 0)));
    if (!iv) { toast('Interval must be 1..255 ms', true); return; }
    assignButton('fire', [48, iv, ct]);
  };
  body.querySelectorAll('[data-fixed]').forEach(btn => btn.onclick = () => {
    const a = items.find(x => codeKey(x.code) === btn.dataset.fixed);
    if (a) assignButton('fire', a.code);
  });
}

function renderMacroAssignment(body, b) {
  const macros = draft.macros || [];
  const current = b.kind === 'macro' ? b.macroId : '';
  body.innerHTML = `<p class="hint">Macros are uploaded with the button mapping. A macro needs at least one keyboard/mouse event. Cursor movement is not offered because the stock firmware does not execute it correctly.</p>
    <div class="macro-list">${macros.length ? macros.map(m => `<div class="macro-row ${m.id === current ? 'sel' : ''}">
      <div><div class="macro-name">${esc(m.name)}</div><div class="macro-meta">${esc(macroModeLabel(m.executeType))}${m.executeType === 2 ? ' × ' + esc(m.repeatCount) : ''} · ${m.events ? m.events.length : 0} event${m.events && m.events.length === 1 ? '' : 's'}</div></div>
      <div class="row"><button type="button" class="small ${m.id === current ? 'primary' : ''}" data-use-macro="${esc(m.id)}">${m.id === current ? 'Assigned' : 'Assign'}</button><button type="button" class="small" data-edit-macro="${esc(m.id)}">Edit</button></div>
    </div>`).join('') : '<div class="macro-empty">No macros in this profile yet.</div>'}</div>
    <div class="row-actions" style="margin-top:12px"><button type="button" class="primary" id="newMacroForButton">New macro</button><button type="button" id="macroManagerFromEditor">Manage macros</button></div>`;
  body.querySelectorAll('[data-use-macro]').forEach(btn => btn.onclick = () => {
    const m = macroById(btn.dataset.useMacro);
    if (m) assignMacro(m);
  });
  body.querySelectorAll('[data-edit-macro]').forEach(btn => btn.onclick = () => {
    const m = macroById(btn.dataset.editMacro);
    if (m) openMacroEditor(m, false, () => { if (tab === 'keys') renderView(); });
  });
  body.querySelector('#newMacroForButton').onclick = () => {
    const m = newMacroTemplate();
    openMacroEditor(m, true, saved => { assignMacro(saved); });
  };
  body.querySelector('#macroManagerFromEditor').onclick = openMacroManager;
}

function assignButton(kind, code) {
  const number = selButton + 1;
  if (lockedForButton(number)) {
    toast(`Button ${number} is locked and cannot be reassigned.`, true);
    return;
  }
  const entries = clone(activeButtons());
  entries[selButton] = { kind: kind || kindForCode(code), code: code.slice(0, 3) };
  draft.buttons = entries;
  markDirty(true);
}

function assignMacro(m) {
  if (!m) return;
  const number = selButton + 1;
  if (lockedForButton(number)) { toast(`Button ${number} is locked and cannot be reassigned.`, true); return; }
  const entries = clone(activeButtons());
  entries[selButton] = { kind: 'macro', macroId: m.id, code: macroButtonCode(number, m) };
  draft.buttons = entries;
  markDirty(true);
}

function macroButtonCode(buttonNumber, m) {
  const h = m.executeType === 2 ? 2 : m.executeType === 3 ? 4 : 1;
  let slot = buttonNumber & 15;
  if (buttonNumber === 16) slot = 12;
  return [144, (h << 4) | slot, m.executeType === 2 ? m.repeatCount : 0];
}

function syncMacroButtonCodes() {
  if (!draft || !Array.isArray(draft.buttons)) return;
  for (let i = 0; i < draft.buttons.length; i++) {
    const b = draft.buttons[i];
    if (b && b.kind === 'macro') {
      const m = macroById(b.macroId);
      if (m) b.code = macroButtonCode(i + 1, m);
    }
  }
}

// ---------------------------------------------------------------------------
// Macro manager and editor

function uid(prefix) {
  if (window.crypto && crypto.randomUUID) return prefix + '-' + crypto.randomUUID();
  return prefix + '-' + Date.now().toString(36) + '-' + Math.floor(Math.random() * 1e9).toString(36);
}

function newMacroTemplate() {
  return {
    id: uid('macro'), name: 'Macro ' + ((draft.macros || []).length + 1), executeType: 1, repeatCount: 1,
    events: [
      { type: 'keydown', code: 4, delay: 0, index: 0 },
      { type: 'keyup', code: 4, delay: 0, index: 1 },
    ],
  };
}

function assignedButtonsForMacro(id) {
  const out = [];
  (draft.buttons || []).forEach((b, i) => { if (b && b.kind === 'macro' && b.macroId === id) out.push(i + 1); });
  return out;
}

function openMacroManager() {
  if (!draft) return;
  const macros = draft.macros || [];
  const rows = macros.length ? macros.map(m => {
    const used = assignedButtonsForMacro(m.id);
    return `<div class="macro-row">
      <div><div class="macro-name">${esc(m.name)}</div><div class="macro-meta">${esc(macroModeLabel(m.executeType))}${m.executeType === 2 ? ' × ' + esc(m.repeatCount) : ''} · ${m.events ? m.events.length : 0} event${m.events && m.events.length === 1 ? '' : 's'}${used.length ? ' · assigned to button' + (used.length === 1 ? ' ' : 's ') + used.join(', ') : ' · not assigned'}</div></div>
      <div class="row"><button type="button" class="small" data-macro-edit="${esc(m.id)}">Edit</button><button type="button" class="small danger" data-macro-delete="${esc(m.id)}">Delete</button></div>
    </div>`;
  }).join('') : '<div class="macro-empty">No macros in this profile yet.</div>';
  modal(`<h2>Macros</h2>
    <p class="modal-text muted">Macros are part of the current local profile. They are only written to the mouse when the profile is saved and you explicitly apply the button mapping.</p>
    <div class="macro-list">${rows}</div>
    <div class="foot"><button type="button" id="macroNew">New macro</button><button type="button" class="primary" data-r="close">Close</button></div>`,
    box => {
      box.querySelector('#macroNew').onclick = () => openMacroEditor(newMacroTemplate(), true, () => openMacroManager());
      box.querySelectorAll('[data-macro-edit]').forEach(btn => btn.onclick = () => {
        const m = macroById(btn.dataset.macroEdit);
        if (m) openMacroEditor(m, false, () => openMacroManager());
      });
      box.querySelectorAll('[data-macro-delete]').forEach(btn => btn.onclick = async () => {
        const id = btn.dataset.macroDelete;
        const m = macroById(id);
        if (!m) return;
        const used = assignedButtonsForMacro(id);
        const note = used.length ? ` It is assigned to button${used.length === 1 ? '' : 's'} ${used.join(', ')}; those buttons will become Disabled.` : '';
        if (!await confirmBox('Delete macro', `Delete the macro “${esc(m.name)}”?${note}`, 'Delete macro', true)) { openMacroManager(); return; }
        draft.macros = (draft.macros || []).filter(x => x.id !== id);
        draft.buttons = (draft.buttons || []).map(b => (b && b.kind === 'macro' && b.macroId === id) ? { kind: 'special', code: [96, 0, 0] } : b);
        markDirty(false);
        openMacroManager();
      });
      box.querySelector('[data-r=close]').onclick = closeModal;
    }, () => { if (tab === 'keys' && S) renderView(); });
}

function macroEventOptions(selected) {
  let html = '';
  let found = false;
  for (const [name, list] of Object.entries((S && S.keyboardUsages) || {})) {
    html += `<optgroup label="${esc(name)}">`;
    for (const k of list) {
      if (k.usage === selected) found = true;
      html += `<option value="${k.usage}" ${k.usage === selected ? 'selected' : ''}>${esc(k.name)}</option>`;
    }
    html += '</optgroup>';
  }
  html += '<optgroup label="Modifier keys">';
  for (const code of [224, 225, 226, 227, 228, 229, 230, 231]) {
    if (code === selected) found = true;
    html += `<option value="${code}" ${code === selected ? 'selected' : ''}>${esc(keyName(code))}</option>`;
  }
  html += '</optgroup><optgroup label="Mouse buttons">';
  for (const code of [240, 241, 242, 243, 244]) {
    if (code === selected) found = true;
    html += `<option value="${code}" ${code === selected ? 'selected' : ''}>${esc(MOUSE_BUTTON_NAMES[code])}</option>`;
  }
  html += '</optgroup>';
  if (selected && !found) html = `<option value="${selected}" selected>${esc(keyName(selected))}</option>` + html;
  return html;
}

function openMacroEditor(macro, isNew, onSaved) {
  const m = clone(macro);
  if (!Array.isArray(m.events)) m.events = [];
  const eventTypes = [['keydown', 'Key down'], ['keyup', 'Key up'], ['delay', 'Delay']];
  modal(`<h2>${isNew ? 'New macro' : 'Edit macro'}</h2>
    <div class="macro-form">
      <label class="field"><span>Name</span><input type="text" id="macName" value="${esc(m.name)}" maxlength="80"></label>
      <div class="form-row">
        <label class="field"><span>Execute</span><select id="macType">
          <option value="1" ${m.executeType === 1 ? 'selected' : ''}>While held</option>
          <option value="2" ${m.executeType === 2 ? 'selected' : ''}>Repeat a number of times</option>
          <option value="3" ${m.executeType === 3 ? 'selected' : ''}>Until any key is pressed</option>
        </select></label>
        <label class="field"><span>Repeat count</span><input type="number" id="macRepeat" min="1" max="255" value="${m.repeatCount || 1}" ${m.executeType === 2 ? '' : 'disabled'}></label>
      </div>
      <p class="hint">Events use the HID keyboard usage (letters, digits, F-keys, navigation), modifier codes 224–231, or mouse buttons 240–244. Delays are 0–4095 ms. Cursor movement is not offered.</p>
      <div class="macro-events" id="macEvents"></div>
      <div class="row">
        <select id="macAddType" aria-label="New event type"><option value="keydown">Key down</option><option value="keyup">Key up</option><option value="delay">Delay</option></select>
        <select id="macAddKey" aria-label="New event key" style="min-width:170px">${macroEventOptions(4)}</select>
        <span class="input-row"><input type="number" id="macAddDelay" min="0" max="4095" value="0" style="width:90px"><span class="unit">ms</span></span>
        <button type="button" id="macAdd">Add event</button>
      </div>
      <div class="hint" id="macCount"></div>
    </div>
    <div class="foot"><button type="button" data-r="close">Cancel</button><button type="button" class="primary" id="macSave">Save macro</button></div>`,
    box => {
      const eventsBox = box.querySelector('#macEvents');
      const countBox = box.querySelector('#macCount');
      const nameInput = box.querySelector('#macName');
      const typeSel = box.querySelector('#macType');
      const repeatInput = box.querySelector('#macRepeat');
      const addType = box.querySelector('#macAddType');
      const addKey = box.querySelector('#macAddKey');
      const addDelay = box.querySelector('#macAddDelay');

      const updateCount = () => { countBox.textContent = `${m.events.length} of ${S.macroLimits.maxActions} allowed events; estimated firmware data ${m.events.length * 3} of ${S.macroLimits.maxDataBytes} bytes.`; };
      const renderRows = () => {
        if (!m.events.length) {
          eventsBox.innerHTML = '<div class="macro-empty">No events yet. A macro must contain at least one event.</div>';
        } else {
          eventsBox.innerHTML = m.events.map((ev, i) => `<div class="macro-event" data-ev-row="${i}">
            <select data-ev-type="${i}" aria-label="Event ${i + 1} type">${eventTypes.map(([v, l]) => `<option value="${v}" ${ev.type === v ? 'selected' : ''}>${l}</option>`).join('')}</select>
            <select data-ev-key="${i}" aria-label="Event ${i + 1} key" ${ev.type === 'delay' ? 'disabled' : ''}>${macroEventOptions(ev.code && ev.code > 0 ? ev.code : 4)}</select>
            <input type="number" min="0" max="4095" data-ev-delay="${i}" value="${Math.max(0, Math.min(4095, Number(ev.delay) || 0))}" aria-label="Event ${i + 1} delay" title="Delay (ms)">
            <div class="ev-actions"><button type="button" class="small" data-ev-up="${i}" ${i === 0 ? 'disabled' : ''} title="Move up">↑</button><button type="button" class="small" data-ev-down="${i}" ${i === m.events.length - 1 ? 'disabled' : ''} title="Move down">↓</button><button type="button" class="small danger" data-ev-del="${i}" title="Delete event">×</button></div>
          </div>`).join('');
        }
        updateCount();
        eventsBox.querySelectorAll('[data-ev-type]').forEach(el => el.onchange = () => {
          const i = +el.dataset.evType; m.events[i].type = el.value;
          if (el.value === 'delay') m.events[i].code = 0;
          else if (!m.events[i].code) m.events[i].code = 4;
          renderRows();
        });
        eventsBox.querySelectorAll('[data-ev-key]').forEach(el => el.onchange = () => { m.events[+el.dataset.evKey].code = +el.value; });
        eventsBox.querySelectorAll('[data-ev-delay]').forEach(el => el.onchange = () => { m.events[+el.dataset.evDelay].delay = Math.max(0, Math.min(4095, Math.floor(Number(el.value) || 0))); });
        eventsBox.querySelectorAll('[data-ev-up]').forEach(el => el.onclick = () => { const i = +el.dataset.evUp; if (i > 0) { const x = m.events[i - 1]; m.events[i - 1] = m.events[i]; m.events[i] = x; renderRows(); } });
        eventsBox.querySelectorAll('[data-ev-down]').forEach(el => el.onclick = () => { const i = +el.dataset.evDown; if (i < m.events.length - 1) { const x = m.events[i + 1]; m.events[i + 1] = m.events[i]; m.events[i] = x; renderRows(); } });
        eventsBox.querySelectorAll('[data-ev-del]').forEach(el => el.onclick = () => { m.events.splice(+el.dataset.evDel, 1); renderRows(); });
      };

      nameInput.oninput = () => { m.name = nameInput.value; };
      typeSel.onchange = () => { m.executeType = +typeSel.value; repeatInput.disabled = m.executeType !== 2; if (m.executeType === 2 && (+repeatInput.value < 1 || +repeatInput.value > 255)) repeatInput.value = 1; };
      repeatInput.oninput = () => { m.repeatCount = Math.max(1, Math.min(255, Math.floor(Number(repeatInput.value) || 1))); };
      addType.onchange = () => { addKey.disabled = addType.value === 'delay'; };
      box.querySelector('#macAdd').onclick = () => {
        if (m.events.length >= S.macroLimits.maxActions) { toast(`A macro can contain at most ${S.macroLimits.maxActions} events`, true); return; }
        const typ = addType.value;
        const ev = { type: typ, code: typ === 'delay' ? 0 : +addKey.value, delay: Math.max(0, Math.min(4095, Math.floor(Number(addDelay.value) || 0))) };
        m.events.push(ev); renderRows(); addDelay.value = 0;
      };
      box.querySelector('[data-r=close]').onclick = closeModal;
      box.querySelector('#macSave').onclick = () => {
        m.name = nameInput.value.trim();
        if (!m.name) { toast('Enter a macro name', true); return; }
        if (!m.events.length) { toast('Add at least one event', true); return; }
        if (m.events.length > S.macroLimits.maxActions) { toast('Too many macro events', true); return; }
        if (m.executeType === 2 && ((m.repeatCount || 0) < 1 || (m.repeatCount || 0) > 255)) { toast('Repeat count must be 1..255', true); return; }
        for (let i = 0; i < m.events.length; i++) {
          const ev = m.events[i];
          ev.delay = Math.max(0, Math.min(4095, Math.floor(Number(ev.delay) || 0)));
          ev.index = i;
          if (ev.type === 'delay') { ev.code = 0; continue; }
          const code = Number(ev.code) || 0;
          const ok = (code > 0 && code < 145) || (code >= 224 && code <= 231) || (code >= 240 && code <= 244);
          if (!ok) { toast(`Macro event ${i + 1} has an unsupported key code`, true); return; }
        }
        if (m.executeType !== 2) m.repeatCount = 1;
        if (isNew) {
          if ((draft.macros || []).some(x => x.id === m.id)) { toast('A macro with this ID already exists', true); return; }
          draft.macros = (draft.macros || []).concat([m]);
        } else {
          draft.macros = (draft.macros || []).map(x => x.id === m.id ? m : x);
        }
        syncMacroButtonCodes();
        markDirty(false);
        closeModal();
        if (onSaved) onSaved(m); else if (tab === 'keys') renderView();
      };
      renderRows();
    });
}

// ---------------------------------------------------------------------------
// Performance

function rgbHex(value) {
  const m = /^#?([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(String(value || ''));
  if (!m) return '#000000';
  return (value || '').startsWith('#') ? String(value).toLowerCase() : ('#' + m[1] + m[2] + m[3]).toLowerCase();
}
function dpiConfig() { return draft && draft.performance && draft.performance.dpi ? draft.performance.dpi : null; }
function sensorInfo() { return (S && S.state && S.state.sensor) ? S.state.sensor : null; }
function slidersForDPI(dpi, sensor) {
  const min = sensor.step * 2;
  const max = sensor.maxDPI;
  const step = sensor.step;
  const count = Math.max(1, Math.min(6, Number(dpi.stageCount) || 1));
  const rows = [];
  for (let i = 0; i < count; i++) {
    const v = Number(dpi.stages[i]) || 0;
    const valid = v >= min && v <= max && v % step === 0;
    const shown = valid ? v : Math.max(min, Math.min(max, v));
    rows.push(`<div class="dpi-row ${Number(dpi.activeStage) === i + 1 ? 'active' : ''}">
      <span class="dpi-badge">${i + 1}</span>
      <span class="dpi-label">Stage ${i + 1}${Number(dpi.activeStage) === i + 1 ? '<em>Active</em>' : ''}${!valid ? '<em style="color:var(--err)">Invalid for this sensor</em>' : ''}</span>
      <span class="dpi-values">
        <input type="range" data-dpi-range="${i}" min="${min}" max="${max}" step="${step}" value="${shown}" aria-label="Stage ${i + 1} DPI">
        <input type="number" class="dpi-number" data-dpi-stage="${i}" min="${min}" max="${max}" step="${step}" value="${v}" aria-label="Stage ${i + 1} DPI">
        <span class="unit">DPI</span>
      </span>
      <input type="color" class="color-input" data-dpi-color="${i}" value="${rgbHex(dpi.colors[i])}" title="Indicator color for stage ${i + 1}" aria-label="Indicator color for stage ${i + 1}">
    </div>`);
  }
  const countOpts = Array.from({ length: 6 }, (_, i) => `<option value="${i + 1}" ${count === i + 1 ? 'selected' : ''}>${i + 1}</option>`).join('');
  const activeOpts = Array.from({ length: count }, (_, i) => `<option value="${i + 1}" ${Number(dpi.activeStage) === i + 1 ? 'selected' : ''}>${i + 1}</option>`).join('');
  return `<div class="form-row">
      <label class="field"><span>Number of stages</span><select id="dpiCount">${countOpts}</select></label>
      <label class="field"><span>Active stage</span><select id="dpiActive">${activeOpts}</select></label>
    </div>
    <div class="dpi-list">
      <div class="dpi-header"><span></span><span>Stage</span><span>DPI</span><span>Indicator</span></div>
      ${rows.join('')}
    </div>
    <p class="hint">Sensor: <b>${esc(sensor.name)}</b> (type 0x${Number(sensor.id).toString(16).toUpperCase().padStart(2, '0')}). Allowed ${min}–${max} DPI in steps of ${step}. Unused stages are padded by the protocol encoder.</p>`;
}

function pollingHTML() {
  const p = draft && draft.performance ? draft.performance : null;
  if (!p) return '';
  const supported = (S.state && S.state.supportedPollingRates) || (S && S.pollingRates) || [125, 250, 500, 1000];
  const current = Number(p.pollingRate) || 0;
  const opts = supported.map(hz => `<option value="${hz}" ${current === hz ? 'selected' : ''}>${hz} Hz</option>`).join('');
  const unsupported = current && !supported.includes(current)
    ? `<option value="${current}" selected disabled>${current} Hz (not reported as supported)</option>`
    : '';
  return `<section class="panel">
    <div class="panel-head"><div><h2>Polling rate</h2><p class="hint">How often the mouse reports its position. Only rates reported as supported on this connection are offered.</p></div></div>
    <label class="field"><span>Report rate</span><select id="pollingRate">${unsupported}${opts}</select></label>
    ${unsupported ? '<div class="alert warn" style="margin-top:10px">The saved profile uses a rate this connection does not report as supported. Choose one of the offered rates before applying.</div>' : ''}
  </section>`;
}

function sensorSettingsHTML() {
  const p = draft && draft.performance ? draft.performance : null;
  if (!p) return '';
  return `<section class="panel">
    <div class="panel-head"><div><h2>Sensor &amp; power</h2><p class="hint">These values use firmware commands, not host driver settings.</p></div></div>
    <div class="form-row">
      <label class="field"><span>Lift-off distance</span><select id="lod">
        <option value="1" ${Number(p.lod) === 1 ? 'selected' : ''}>1 mm</option>
        <option value="2" ${Number(p.lod) === 2 ? 'selected' : ''}>2 mm</option>
      </select></label>
      <label class="field"><span>Sleep after</span><span class="input-row"><input type="number" id="sleepMin" min="1" max="20" value="${Number(p.sleepMinutes) || 20}"><span class="unit">minutes</span></span></label>
    </div>
    <div class="grid-2" style="margin-top:14px">
      <label class="toggle"><input type="checkbox" id="angleSnap" ${p.angleSnap ? 'checked' : ''}><span class="track"></span><span>Angle snap</span></label>
      <label class="toggle"><input type="checkbox" id="motionSync" ${p.motionSync ? 'checked' : ''}><span class="track"></span><span>Motion sync</span></label>
      <label class="toggle"><input type="checkbox" id="ripple" ${p.ripple ? 'checked' : ''}><span class="track"></span><span>Ripple control</span></label>
      <label class="toggle"><input type="checkbox" id="moveWakeup" ${p.moveWakeup ? 'checked' : ''}><span class="track"></span><span>Wake on movement</span></label>
      <label class="toggle"><input type="checkbox" id="moveLightOff" ${p.moveLightOff ? 'checked' : ''}><span class="track"></span><span>Lighting off while moving</span></label>
    </div>
  </section>`;
}

function osAccelerationText(v) {
  const n = Number(v) || 0;
  return (n > 0 ? '+' : '') + n.toFixed(2);
}

function performanceOSHTML() {
  if (osSettingsError) {
    return `<section class="panel pointer-panel"><div class="panel-head"><div><h2>Pointer</h2></div></div>
      <p class="hint">Pointer settings could not be read from KDE Plasma.</p>
      <div class="row-actions"><button type="button" id="osRetry" class="small">Retry</button></div></section>`;
  }
  if (!osSettings) {
    return `<section class="panel pointer-panel"><div class="panel-head"><div><h2>Pointer</h2></div></div>
      <p class="hint">Reading KDE Plasma pointer settings…</p></section>`;
  }
  const os = osSettings;
  if (!os.available) {
    return `<section class="panel pointer-panel"><div class="panel-head"><div><h2>Pointer</h2><p class="hint">Applied in KDE Plasma, not stored on the mouse.</p></div></div>
      <p class="hint">${esc(os.reason || 'Pointer settings are not available in this session.')}</p>
      <p class="hint">You can change them in KDE System Settings → Mouse &amp; Touchpad, or connect a verified mouse and retry.</p>
      <div class="row-actions"><button type="button" id="osRetry" class="small">Retry</button></div></section>`;
  }
  const d = os.device || {};
  const dc = os.doubleClick || {};
  const scrollOpts = (os.scrollFactors || []).map(v => `<option value="${v}" ${Math.abs(v - (d.scrollFactor || 1)) < 1e-9 ? 'selected' : ''}>${v}×</option>`).join('');
  const accelDisabled = d.supportsPointerAcceleration ? '' : 'disabled';
  const profileDisabled = (d.supportsPointerAccelerationProfileAdaptive || d.supportsPointerAccelerationProfileFlat) ? '' : 'disabled';
  const scrollDisabled = d.supportsScrollFactor ? '' : 'disabled';
  const naturalDisabled = d.supportsNaturalScroll ? '' : 'disabled';
  const dcDisabled = dc.available ? '' : 'disabled';
  return `<section class="panel pointer-panel">
    <div class="panel-head"><div><h2>Pointer</h2><p class="hint">Applied in KDE Plasma, not stored on the mouse. These are host settings, not firmware DPI or polling rate.</p></div></div>
    <div class="setting">
      <div class="setting-head"><span>Mouse move speed</span><output id="osAccelValue">${esc(osAccelerationText(d.pointerAcceleration))}</output></div>
      <input type="range" id="osAccel" min="${esc(os.pointerAccelerationMin)}" max="${esc(os.pointerAccelerationMax)}" step="0.01" value="${Number(d.pointerAcceleration || 0).toFixed(2)}" ${accelDisabled} aria-label="Mouse move speed">
      <label class="toggle"><input type="checkbox" id="osAccelOn" ${d.pointerAccelerationProfileAdaptive ? 'checked' : ''} ${profileDisabled}><span class="track"></span><span>Pointer acceleration (enhance precision)</span></label>
    </div>
    <div class="setting">
      <label class="field"><span>Mouse scroll speed</span><select id="osScroll" ${scrollDisabled}>${scrollOpts}</select></label>
      <label class="toggle"><input type="checkbox" id="osNatural" ${d.naturalScroll ? 'checked' : ''} ${naturalDisabled}><span class="track"></span><span>Natural scrolling</span></label>
    </div>
    <div class="setting">
      <div class="setting-head"><span>Double click speed</span><output id="osDoubleClickValue">${esc(dc.intervalMs || 400)} ms</output></div>
      <input type="range" id="osDoubleClick" min="${esc(dc.minMs || 100)}" max="${esc(dc.maxMs || 2000)}" step="10" value="${dc.intervalMs || 400}" ${dcDisabled} aria-label="Double click speed">
      <p class="hint">Applies to all apps.</p>
    </div>
    <div class="row-actions"><button type="button" id="osApply" class="primary">Apply pointer settings</button></div>
  </section>`;
}

function viewPerformance(v) {
  if (!draft) {
    v.innerHTML = `<div class="panel empty-state">Create a profile in Profiles first.</div>`;
    return;
  }
  const sensor = sensorInfo();
  const dpi = dpiConfig();
  const dpiPanel = dpi ? `<section class="panel dpi-panel">
      <div class="panel-head"><div><h2>DPI</h2><p class="hint">Stages, active stage and indicator colors. Values are validated against the sensor reported by the mouse.</p></div></div>
      ${sensor ? slidersForDPI(dpi, sensor) : '<div class="alert warn">Connect and verify a mouse to load the sensor limits. DPI editing is disabled until a sensor type is known; the application will not assume a PAW3311.</div>'}
    </section>` : '';
  v.innerHTML = `<div class="stack">
    <div class="perf-grid">
      ${dpiPanel}
      <div class="side-stack">${pollingHTML()}${sensorSettingsHTML()}</div>
    </div>
    <div class="grid-2">${performanceOSHTML()}<div class="panel"><div class="panel-head"><div><h2>Firmware behavior</h2></div></div>
      <p class="hint">DPI stages use the sensor's step and limits. The encoder sends X and Y tables; the active stage and eight DPI colors are separate command groups. Unchanged groups are skipped using the app's own record.</p>
      <p class="hint">Key response and the global debounce command are not exposed here. Lift-off distance is the LOD control above. The hidden debounce command is known to the protocol but is not part of this application's safe workflow.</p>
    </div></div>
    <p class="page-note">Apply sends the performance groups only. The mouse acknowledges commands in feature report 6; acknowledgement is not a flash-persistence test.</p>
  </div>`;
  bindPerformance(v);
  if (!osSettings && !osSettingsLoading && !osSettingsError) loadOSSettings();
}

function bindPerformance(v) {
  const d = dpiConfig();
  if (!d) return;
  const sensor = sensorInfo();
  if (sensor) {
    const count = v.querySelector('#dpiCount');
    if (count) count.onchange = e => {
      const n = Number(e.target.value);
      if (!Number.isInteger(n) || n < 1 || n > 6) { renderView(); return; }
      d.stageCount = n;
      if (Number(d.activeStage) > n) d.activeStage = n;
      markDirty(true);
    };
    const active = v.querySelector('#dpiActive');
    if (active) active.onchange = e => {
      const n = Number(e.target.value);
      if (!Number.isInteger(n) || n < 1 || n > Number(d.stageCount)) { renderView(); return; }
      d.activeStage = n;
      markDirty(true);
    };
    v.querySelectorAll('[data-dpi-range]').forEach(el => {
      el.oninput = () => {
        const row = el.closest('.dpi-row');
        const num = row && row.querySelector('.dpi-number');
        if (num) num.value = el.value;
      };
      el.onchange = () => applyDPIValue(+el.dataset.dpiRange, el.value);
    });
    v.querySelectorAll('[data-dpi-stage]').forEach(el => {
      el.onchange = () => applyDPIValue(+el.dataset.dpiStage, el.value);
    });
    v.querySelectorAll('[data-dpi-color]').forEach(el => {
      el.onchange = () => {
        const i = Number(el.dataset.dpiColor);
        const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(el.value);
        if (!m) { renderView(); return; }
        d.colors[i] = '#' + m[1].toLowerCase() + m[2].toLowerCase() + m[3].toLowerCase();
        markDirty(true);
      };
    });
  }
  const polling = v.querySelector('#pollingRate');
  if (polling) polling.onchange = e => {
    draft.performance.pollingRate = Number(e.target.value);
    markDirty(true);
  };
  const bindToggle = (id, key) => { const el = v.querySelector('#' + id); if (el) el.onchange = () => { draft.performance[key] = !!el.checked; markDirty(false); }; };
  bindToggle('angleSnap', 'angleSnap');
  bindToggle('motionSync', 'motionSync');
  bindToggle('ripple', 'ripple');
  bindToggle('moveWakeup', 'moveWakeup');
  bindToggle('moveLightOff', 'moveLightOff');
  const lod = v.querySelector('#lod'); if (lod) lod.onchange = () => { draft.performance.lod = Number(lod.value); markDirty(false); };
  const sleep = v.querySelector('#sleepMin'); if (sleep) sleep.onchange = () => { draft.performance.sleepMinutes = Math.max(1, Math.min(20, Math.floor(Number(sleep.value) || 20))); markDirty(false); };
  const osPanel = v.querySelector('.pointer-panel');
  if (osPanel) {
    const accel = osPanel.querySelector('#osAccel');
    const accelValue = osPanel.querySelector('#osAccelValue');
    if (accel && accelValue) accel.oninput = () => { accelValue.textContent = osAccelerationText(accel.value); };
    const dc = osPanel.querySelector('#osDoubleClick');
    const dcValue = osPanel.querySelector('#osDoubleClickValue');
    if (dc && dcValue) dc.oninput = () => { dcValue.textContent = dc.value + ' ms'; };
    const retry = osPanel.querySelector('#osRetry');
    if (retry) retry.onclick = () => { osSettings = null; osSettingsError = false; osSettingsLoading = false; renderView(); };
    const apply = osPanel.querySelector('#osApply');
    if (apply) apply.onclick = applyOSSettings;
  }
}

function applyDPIValue(index, raw) {
  const d = dpiConfig(); const sensor = sensorInfo();
  if (!d || !sensor) return;
  const val = Math.round(Number(raw));
  const min = sensor.step * 2, max = sensor.maxDPI, step = sensor.step;
  if (!Number.isFinite(val) || val < min || val > max || val % step !== 0) {
    toast(`DPI must be ${min}–${max} in steps of ${step} for ${sensor.name}.`, true);
    renderView();
    return;
  }
  d.stages[index] = val;
  markDirty(true);
}

async function loadOSSettings() {
  if (osSettingsLoading) return;
  const dev = deviceView();
  const fp = dev && dev.selected ? dev.selected.fingerprint : '';
  osSettingsLoading = true;
  osSettingsError = false;
  try {
    osSettings = await api('os-settings');
    osSettingsFor = fp;
  } catch (e) {
    osSettingsError = true;
    osSettings = null;
  } finally { osSettingsLoading = false; }
  if (tab === 'performance') renderView();
}

async function applyOSSettings() {
  if (!osSettings || !osSettings.available || !osSettings.device) return;
  const v = $('#view');
  const d = osSettings.device;
  const dc = osSettings.doubleClick || {};
  const body = {};
  const accelEl = v.querySelector('#osAccel');
  const accelOnEl = v.querySelector('#osAccelOn');
  const scrollEl = v.querySelector('#osScroll');
  const naturalEl = v.querySelector('#osNatural');
  const doubleEl = v.querySelector('#osDoubleClick');
  if (accelEl) {
    const accel = Number(accelEl.value);
    if (Number.isFinite(accel) && Math.abs(accel - (d.pointerAcceleration || 0)) > 1e-6) body.pointerAcceleration = accel;
  }
  if (accelOnEl && accelOnEl.checked !== !!d.pointerAccelerationProfileAdaptive) body.accelerationEnabled = accelOnEl.checked;
  if (scrollEl) {
    const scroll = Number(scrollEl.value);
    if (Number.isFinite(scroll) && Math.abs(scroll - (d.scrollFactor || 1)) > 1e-9) body.scrollFactor = scroll;
  }
  if (naturalEl && naturalEl.checked !== !!d.naturalScroll) body.naturalScroll = naturalEl.checked;
  if (doubleEl) {
    const doubleClick = Number(doubleEl.value);
    if (Number.isFinite(doubleClick) && doubleClick !== (dc.intervalMs || 400)) body.doubleClickIntervalMs = doubleClick;
  }
  if (!Object.keys(body).length) { toast('No pointer settings changed'); return; }
  try {
    const res = await api('os-settings', body);
    if (res && res.settings) osSettings = res.settings;
    renderView();
    toast(res && res.applied && res.applied.length ? 'Pointer settings applied' : 'No pointer settings changed');
  } catch (e) { toast(friendlyError(e), true); }
}

// ---------------------------------------------------------------------------
// Lighting

function lightingConfig() { return draft ? draft.lighting : null; }

function viewLighting(v) {
  if (!draft) {
    v.innerHTML = `<div class="panel empty-state">Create a profile in Profiles first.</div>`;
    return;
  }
  const l = lightingConfig();
  if (!l) { v.innerHTML = `<div class="panel empty-state">Lighting settings are not available.</div>`; return; }
  const modes = (S && S.lightingModes) ? S.lightingModes : [];
  v.innerHTML = `<div class="stack">
    <section class="panel lighting-panel">
      <div class="panel-head"><div><h2>Lighting mode</h2><p class="hint">The SM809 lighting command carries only the mode. Brightness, speed, direction and RGB controls are not in this scheme, so they are not shown.</p></div></div>
      <div class="light-mode-grid">${modes.map(m => `<button type="button" class="light-option ${Number(l.mode) === m.id ? 'on' : ''}" data-light="${m.id}"><span class="swatch" style="background:${LIGHT_SWATCH[m.id] || '#333'}"></span><span>${esc(m.name)}</span></button>`).join('')}</div>
      <p class="hint">Mode 0 is Off. Side lighting is controlled by the stock firmware together with the lighting mode.</p>
    </section>
    <div class="grid-2">
      <div class="panel"><div class="panel-head"><div><h2>Verified behavior</h2></div></div><p class="hint">The reference project verified modes 0–10 through the vendor web driver. DPI indicator colours are separate from lighting controls and are edited on the Performance page.</p></div>
      <div class="panel"><div class="panel-head"><div><h2>Advanced zones</h2></div></div><p class="hint">Optional lighting-zone control requires a third-party firmware patch. Stock firmware stores but ignores command 10. This application never flashes firmware and does not expose zone writes; a wired memory read only reports whether the known patch signature was found.</p></div>
    </div>
    <p class="page-note">Apply sends the lighting command group only. This is an explicit action and does not change the active profile or other settings.</p>
  </div>`;
  v.querySelectorAll('[data-light]').forEach(btn => btn.onclick = () => {
    l.mode = Number(btn.dataset.light);
    markDirty(true);
  });
}

// ---------------------------------------------------------------------------
// Device

function deviceViewSignature() {
  const d = deviceView();
  if (!d) return '';
  const s = d.status;
  return JSON.stringify([d.selected ? d.selected.fingerprint : '', d.writeGate, d.compatibility ? d.compatibility.state : '', d.present, d.multiple,
    s ? [s.valid, s.link, s.battery, s.batteryValid, s.charge, s.sensor, s.dpiLevel, s.pollingHz, s.lightingMode] : null,
    d.devices ? d.devices.map(x => x.id).join(',') : '']);
}

function statusErrorText(dev) {
  if (!dev) return '';
  if (dev.statusError) return dev.statusError;
  return '';
}

function deviceFacts(dev) {
  const s = dev.status;
  const battery = (() => {
    if (!s || !s.valid) return { value: '—', sub: 'No valid status report yet' };
    if (!s.link) return { value: s.batteryValid ? s.battery + '%' : '—', sub: 'Mouse offline behind dongle or sleeping' };
    if (!s.batteryValid) return { value: '—', sub: 'Waiting for a stable reading' };
    return { value: s.battery + '%', sub: chargeLabel(s.charge) };
  })();
  const sensor = s && s.valid && s.sensorKnown ? `${s.sensorName} <small>type 0x${Number(s.sensor).toString(16).toUpperCase().padStart(2, '0')}</small>` : '<small>Not reported</small>';
  const polling = s && s.valid ? `${s.pollingHz} Hz <small>code ${s.pollingCode}</small>` : '<small>Not reported</small>';
  const dpi = s && s.valid ? `Stage ${Number(s.dpiLevel) + 1} <small>reported active level</small>` : '<small>Not reported</small>';
  const light = s && s.valid ? esc(lightingModeName(s.lightingMode)) : '<small>Not reported</small>';
  const link = s && s.valid ? (s.link ? 'Online' : 'Offline') : '<small>Not reported</small>';
  const usbRelease = dev.selected && dev.selected.bcdDeviceText ? dev.selected.bcdDeviceText : '—';
  return `<div class="device-facts">
    <div class="fact"><div class="fact-label">Battery</div><div class="fact-value">${esc(battery.value)}<small>${esc(battery.sub)}</small></div></div>
    <div class="fact"><div class="fact-label">Charging state</div><div class="fact-value">${s && s.valid ? esc(chargeLabel(s.charge)) : '—'}<small>reported by the mouse</small></div></div>
    <div class="fact"><div class="fact-label">Sensor</div><div class="fact-value">${sensor}</div></div>
    <div class="fact"><div class="fact-label">Polling</div><div class="fact-value">${polling}</div></div>
    <div class="fact"><div class="fact-label">DPI level</div><div class="fact-value">${dpi}</div></div>
    <div class="fact"><div class="fact-label">Lighting</div><div class="fact-value">${light}</div></div>
    <div class="fact"><div class="fact-label">Link</div><div class="fact-value">${link}<small>${s && s.valid ? 'measured by feature report 5' : 'no valid status'}</small></div></div>
    <div class="fact"><div class="fact-label">USB device release</div><div class="fact-value">${esc(usbRelease)}<small>firmware version is not exposed by the protocol</small></div></div>
  </div>`;
}

function checkRowsHTML(checks) {
  if (!checks || !checks.length) return '<p class="hint">No compatibility checks are available yet.</p>';
  return `<ul class="checks">${checks.map(c => `<li class="check-row ${c.ok ? 'ok' : 'bad'}"><span class="mark">${c.ok ? '✓' : '✗'}</span><div><b>${esc(c.name)}</b><small>${esc(c.detail)}</small></div></li>`).join('')}</ul>`;
}

function deviceNodesHTML(dev) {
  const nodes = (dev.selected && dev.selected.nodes) || [];
  if (!nodes.length) return '<p class="hint">No hidraw nodes were reported for this device.</p>';
  return `<div class="node-list">${nodes.map(n => `<div class="node">
    <div class="node-head"><span class="mono">${esc(n.path)}</span><span class="pill ${n.access && n.access.writable ? 'ok' : 'warn'}">${n.access && n.access.writable ? 'read/write' : 'read-only or blocked'}</span></div>
    <dl>
      <dt>HID name</dt><dd>${esc(n.hidName || '—')}</dd>
      <dt>USB device / phys</dt><dd>${esc(n.usbDevice || '—')} · ${esc(n.phys || '—')}</dd>
      <dt>Report descriptor</dt><dd>${n.reportDescriptorBytes || 0} bytes${n.descriptorError ? ' · ' + esc(n.descriptorError) : ''}</dd>
      <dt>Vendor collections</dt><dd>${n.vendorCollections || 0}</dd>
      <dt>Report sizes</dt><dd>input 4: ${n.inputReport4Bytes || '—'} · feature 5: ${n.featureReport5Bytes || '—'} · feature 6: ${n.featureReport6Bytes || '—'} · feature 0xBF: ${n.featureIAPBytes || '—'}</dd>
      <dt>Node access</dt><dd>${n.access ? `${n.access.exists ? 'exists' : 'missing'} · ${n.access.readable ? 'readable' : 'not readable'} · ${n.access.writable ? 'writable' : 'not writable'}${n.access.error ? ' · ' + esc(n.access.error) : ''}` : '—'}</dd>
    </dl>
    ${n.reportDescriptorHex ? `<pre class="descriptor-hex">${esc(n.reportDescriptorHex)}</pre>` : ''}
  </div>`).join('')}</div>`;
}

function usbTopologyHTML(dev) {
  const usb = dev.selected;
  if (!usb) return '';
  if (!usb.interfaces || !usb.interfaces.length) return '<p class="hint">No USB interface descriptors were available. Bluetooth devices have no USB topology.</p>';
  return `<div class="data-scroll"><table class="data-table"><thead><tr><th>Interface</th><th>Class / driver</th><th>Endpoints</th></tr></thead><tbody>${usb.interfaces.map(i => `<tr>
    <td>${i.number}${i.alternate ? '.' + i.alternate : ''}</td>
    <td>class 0x${Number(i.class).toString(16).padStart(2, '0')} ${esc(i.driver || '')}</td>
    <td>${(i.endpoints || []).map(e => `${esc(e.address)} ${esc(e.direction)} ${esc(e.type)} max ${e.maxPacket}`).join('<br>') || '—'}</td>
  </tr>`).join('')}</tbody></table></div>`;
}

function modeMatrixHTML(dev) {
  const rows = dev.modeCapabilities || [];
  const flags = [
    ['Keys', 'keyMapping'], ['DPI', 'dpi'], ['Polling', 'pollingRate'], ['Lighting', 'lighting'],
    ['Macros', 'macros'], ['Battery', 'battery'],
  ];
  return `<div class="grid-3">${rows.map(r => `<div class="node mode-card">
    <div class="node-head"><b>${esc(r.label)}</b>${dev.selected && r.mode === dev.selected.mode ? '<span class="pill ok">current</span>' : ''}</div>
    <div class="mode-flags">${flags.map(([label, key]) => `<span class="pill ${r[key] ? 'ok' : ''}">${r[key] ? '✓' : '✗'} ${label}</span>`).join('')}<span class="pill ${r.memoryRead ? 'ok' : 'warn'}">${r.memoryRead ? '✓' : '✗'} Memory read</span></div>
    ${r.memoryReadWhy ? `<p class="hint">${esc(r.memoryReadWhy)}</p>` : '<p class="hint">All configuration groups can be written after the shared HID gate passes.</p>'}
  </div>`).join('')}</div>`;
}

function capabilitiesHTML() {
  const rows = (S.state && S.state.capabilities) || [];
  if (!rows.length) return '';
  return `<details><summary>Feature and verification matrix</summary>
    <p class="hint">Protocol fixtures and mock tests are not physical hardware verification. No physical SM809 Pro was attached to the environment where this build was produced.</p>
    <div class="data-scroll"><table class="data-table cap-table"><thead><tr><th>Feature</th><th>Status</th><th>Implemented</th><th>Hardware verified</th><th>Note</th></tr></thead><tbody>
      ${rows.map(c => `<tr><td><b>${esc(c.feature)}</b></td><td>${esc(c.status)}</td><td>${c.implemented ? 'Yes' : 'No'}</td><td>${c.hardwareVerified ? 'Yes' : 'No'}</td><td>${esc(c.note)}</td></tr>`).join('')}
    </tbody></table></div>
  </details>`;
}

function deviceListHTML(dev) {
  if (!dev.devices || !dev.devices.length) return '';
  return `<div class="device-list">${dev.devices.map(d => `<button type="button" class="device-option ${dev.selected && dev.selected.id === d.id ? 'cur' : ''}" data-device="${esc(d.id)}">
      <span><b>${esc(d.product || 'SM809 Pro')}</b><small>${esc(d.modeLabel || 'Unknown')} · ${esc(d.id)}</small></span>
      ${dev.selected && dev.selected.id === d.id ? '<span class="badge active">Selected</span>' : '<span class="link">Use</span>'}
    </button>`).join('')}</div>`;
}

function syncHTML(dev) {
  const sync = S.state.sync || { groups: [] };
  const groups = sync.groups || [];
  if (!groups.length) return `<p class="hint">No sync comparison is available.</p>`;
  return `<div class="data-scroll"><table class="data-table"><thead><tr><th>Group</th><th>App-side record</th><th>Matches active profile</th><th>Source</th></tr></thead><tbody>
    ${groups.map(g => `<tr><td><b>${esc(g.label)}</b></td><td>${g.recorded ? '<span class="pill ok">recorded</span>' : '<span class="pill">not recorded</span>'}</td><td>${g.matches ? '<span class="pill ok">matches</span>' : '<span class="pill warn">differs / unknown</span>'}</td><td>${esc(g.source || '—')}${g.note ? '<br><small class="muted">' + esc(g.note) + '</small>' : ''}</td></tr>`).join('')}
  </tbody></table></div><p class="hint">${esc(sync.note || 'This comparison is app-side evidence, not a live read.')}</p>`;
}

function viewDevice(v) {
  const dev = deviceView();
  if (!dev) { v.innerHTML = '<div class="panel empty-state">Device state is not available.</div>'; return; }
  if (!dev.present) {
    v.innerHTML = `<div class="stack">
      <div class="panel empty-state"><h2>No SM809 Pro detected</h2><p>Connect the mouse with the USB cable, use the 2.4 GHz dongle, or pair Bluetooth. The application scans the supported 04f3 identities read-only.</p><div class="row-actions" style="justify-content:center"><button type="button" id="devRefresh">Refresh devices</button></div></div>
      ${S.state.udev && !S.state.udev.installed ? `<div class="alert warn">${esc(S.state.udev.advice || '')}</div>` : ''}
    </div>`;
    const b = v.querySelector('#devRefresh'); if (b) b.onclick = refreshDevices;
    return;
  }
  if (!dev.selected) {
    v.innerHTML = `<div class="stack">
      <div class="panel"><div class="panel-head"><div><h2>Select a target device</h2><p class="hint">Several supported devices are present. The application will not guess which one to configure.</p></div></div>
        ${deviceListHTML(dev)}<div class="row-actions"><button type="button" id="devRefresh">Refresh</button></div></div>
      ${S.state.udev && !S.state.udev.installed ? `<div class="alert warn">${esc(S.state.udev.advice || '')}</div>` : ''}
    </div>`;
    bindDeviceList(v);
    const b = v.querySelector('#devRefresh'); if (b) b.onclick = refreshDevices;
    return;
  }
  const sel = dev.selected;
  const comp = dev.compatibility || { state: 'not-verified', checks: [] };
  const g = dev.writeGate;
  const mode = (dev.modeCapabilities || []).find(x => x.mode === sel.mode);
  const canReadMemory = selectedIsWired(sel) && dev.readbackSupported && comp.state === 'verified' && !mockMode() && dev.status && dev.status.valid && dev.status.link;
  const memoryReason = mockMode() ? 'Mock mode does not invent memory contents.' : !selectedIsWired(sel) ? (mode && mode.memoryReadWhy ? mode.memoryReadWhy : 'Wired USB only.') : !dev.readbackSupported ? 'The read-only IAP feature report 0xBF is not available.' : comp.state !== 'verified' ? 'Verify the device first.' : 'The mouse must be online.'

  v.innerHTML = `<div class="stack">
    ${mockMode() ? '<div class="alert info">Demo mode is active. No physical mouse is being accessed; battery and memory contents are not invented.</div>' : ''}
    ${S.state.udev && !S.state.udev.installed ? `<div class="alert warn">${esc(S.state.udev.advice || '')}</div>` : ''}
    ${dev.devices.length > 1 ? `<section class="panel"><div class="panel-head"><div><h2>Devices</h2></div></div>${deviceListHTML(dev)}</section>` : ''}
    <section class="panel device-hero ${g === 'ready' || g === 'mock' ? '' : 'offline'} ${g === 'mock' ? 'mock' : ''}">
      <div class="grow">
        <div class="device-badge-row"><span class="pill ${gateClass(g)}">${esc(gateLabel(g))}</span><span class="pill">${esc(sel.identityGroup || 'identity')} PID group</span>${sel.supportedIdentity ? '<span class="pill info">supported identity</span>' : '<span class="pill bad">unsupported identity</span>'}</div>
        <div class="device-mode">${esc(sel.modeLabel || 'Unknown')}</div>
        <div class="device-sub">${esc(sel.product || 'SM809 Pro')} · ${esc(sel.manufacturer || 'Elan Microelectronics Corp.')} · ${esc(sel.vid ? formatID(sel.vid) + ':' + formatID(sel.pid) : '')}</div>
        <div class="device-sub">${esc(dev.writeGateDetail || comp.detail || '')}</div>
      </div>
      <div class="row-actions">
        <button type="button" id="devVerify" class="primary">Verify communication</button>
        <button type="button" id="devReadStatus">Read-only status poll</button>
        <button type="button" id="devRefresh">Refresh</button>
      </div>
      ${statusErrorText(dev) ? `<div class="alert bad" style="width:100%">Last status poll failed: ${esc(statusErrorText(dev))}</div>` : ''}
    </section>
    <section class="panel">
      <div class="panel-head"><div><h2>Connection status</h2><p class="hint">Battery values are smoothed and start-up readings are ignored. Missing or transient values are not shown as real percentages.</p></div></div>
      ${deviceFacts(dev)}
    </section>
    <div class="grid-2">
      <div class="stack">
        <section class="panel">
          <div class="panel-head"><div><h2>Compatibility gate</h2><p class="hint">Read-only verification. A matching VID:PID alone never opens the write gate.</p></div></div>
          <div class="device-badge-row"><span class="pill ${comp.state === 'verified' ? 'ok' : comp.state === 'mock' ? 'info' : 'bad'}">${esc(comp.state || 'not-verified')}</span><span class="hint">${esc(comp.detail || '')}</span></div>
          <div style="margin-top:12px">${checkRowsHTML(comp.checks)}</div>
          ${comp.commandNode ? `<p class="hint">command node: <code>${esc(comp.commandNode)}</code> · status node: <code>${esc(comp.statusNode || '—')}</code> · input node: <code>${esc(comp.inputNode || '—')}</code></p>` : ''}
        </section>
        <section class="panel">
          <div class="panel-head"><div><h2>Connection-mode matrix</h2><p class="hint">Configuration features require the same gate on every mode. Memory read is deliberately wired-only.</p></div></div>
          ${modeMatrixHTML(dev)}
        </section>
        <section class="panel">
          <details><summary>HID report descriptors and access</summary>${deviceNodesHTML(dev)}</details>
          <details><summary>USB interfaces and endpoints</summary>${usbTopologyHTML(dev)}</details>
          ${capabilitiesHTML()}
        </section>
      </div>
      <div class="stack">
        <section class="panel">
          <div class="panel-head"><div><h2>Read-only settings memory</h2><p class="hint">Wired USB only. The IAP read channel is never used to write, erase or flash.</p></div></div>
          <div class="alert ${canReadMemory ? '' : 'warn'}">${esc(memoryReason)}</div>
          <div class="row-actions" style="margin-top:12px"><button type="button" id="devReadMemory" class="primary" ${canReadMemory ? '' : 'disabled'}>Read from mouse (read-only)</button></div>
          <p class="hint">The mouse's config and macro sectors are read twice and compared. A decoded result creates a new local profile; nothing is written or activated automatically.</p>
        </section>
        <section class="panel">
          <div class="panel-head"><div><h2>Write entire profile</h2><p class="hint">This is the only full-profile write action. It sends all command groups, including groups already recorded, and therefore may rewrite settings flash.</p></div></div>
          <div class="row-actions"><button type="button" id="devWriteAll" class="danger" ${gateUsable() ? '' : 'disabled'}>Write entire profile…</button></div>
          <p class="hint">A local safety backup is made before the transfer. Firmware acknowledgements are recorded per group; they do not prove flash persistence.</p>
        </section>
        <section class="panel">
          <div class="panel-head"><div><h2>App-side sync</h2><p class="hint">The application's own record of acknowledged writes or an explicit read from the mouse. It is not a live device read.</p></div></div>
          ${syncHTML(dev)}
        </section>
      </div>
    </div>
    <div class="alert warn">${esc(dev.identityNote || '')}</div>
  </div>`;
  bindDevicePage(v);
}

function formatID(v) { return Number(v).toString(16).padStart(4, '0'); }
function selectedIsWired(sel) { return sel && sel.mode === 'wired'; }

function bindDeviceList(v) {
  v.querySelectorAll('[data-device]').forEach(btn => btn.onclick = async () => {
    try {
      await api('device/select', { id: btn.dataset.device });
      osSettings = null; osSettingsFor = ''; osSettingsError = false;
      await reloadAll(false);
      toast('Mouse selected');
    } catch (e) { toast(friendlyError(e), true); }
  });
}

function bindDevicePage(v) {
  bindDeviceList(v);
  const bind = (id, fn) => { const el = v.querySelector('#' + id); if (el) el.onclick = fn; };
  bind('devRefresh', refreshDevices);
  bind('devVerify', verifyDevice);
  bind('devReadStatus', readStatusProbe);
  bind('devReadMemory', readMemory);
  bind('devWriteAll', writeFullProfile);
}

async function refreshDevices() {
  try {
    await api('device/rescan', {});
    await reloadAll(false);
  } catch (e) { toast(friendlyError(e), true); }
}

async function verifyDevice() {
  if (busyNow()) return;
  busy = true; renderPagebar();
  try {
    await api('device/verify', {});
    await reloadAll(false);
    const d = deviceView();
    const msg = d && d.compatibility ? d.compatibility.detail : 'verification finished';
    toast('Verification: ' + msg, d && d.compatibility && d.compatibility.state !== 'verified');
  } catch (e) { toast(friendlyError(e), true); }
  busy = false; renderPagebar();
}

async function readStatusProbe() {
  if (busyNow()) return;
  busy = true; renderPagebar();
  try {
    const res = await api('device/read-status', {});
    await reloadAll(false);
    const raw = res.rawHex ? `<pre>${esc(res.rawHex)}</pre>` : '<p class="hint">No raw bytes were returned in mock mode.</p>';
    modal(`<h2>Read-only status poll</h2><p class="modal-text">The app sent GET_FEATURE(5) only. No configuration packet was sent.</p>${raw}<p class="hint">Parsed battery validity: ${res.status && res.status.batteryValid ? 'valid' : 'not valid yet'}. Link: ${res.status ? res.status.link : 'unknown'}.</p><div class="foot"><button type="button" class="primary" data-r="close">Close</button></div>`,
      box => box.querySelector('[data-r=close]').onclick = closeModal);
  } catch (e) { toast(friendlyError(e), true); }
  busy = false; renderPagebar();
}

async function readMemory() {
  if (busyNow()) return;
  busy = true; renderPagebar();
  try {
    const res = await api('device/read-memory', {});
    await reloadAll(false);
    const p = res.profile;
    modal(`<h2>Read-only memory read complete</h2>
      <p class="modal-text">Created the local profile <b>${esc(p.name)}</b> with ${res.macros} macro${res.macros === 1 ? '' : 's'}. Nothing was written to the mouse and no profile was activated.</p>
      <p class="hint">Debounce field: ${res.debounce}. Lighting-zones bytes: ${res.zones}. Zones firmware signature: ${res.zonesFirmware ? 'found' : 'not found'}.</p>
      <p class="hint">The read-back signatures were ${res.recordSaved ? 'recorded' : 'not recorded'} for the selected wired identity.</p>
      <div class="foot"><button type="button" data-r="close">Close</button><button type="button" class="primary" id="memActivate">Activate profile</button></div>`,
      box => {
        box.querySelector('[data-r=close]').onclick = closeModal;
        box.querySelector('#memActivate').onclick = async () => {
          closeModal();
          await switchProfile(p.id);
        };
      });
  } catch (e) { toast(friendlyError(e), true); }
  busy = false; renderPagebar();
}

async function writeFullProfile() {
  if (busyNow()) return;
  if (!gateUsable()) { showTab('device'); return; }
  if (dirty) { const saved = await saveDraft(true); if (!saved) return; }
  const active = activeProfile();
  if (!active) { toast('Create a profile first', true); return; }
  const ok = await confirmBox('Write entire profile',
    `Send every command group of “${esc(active.name)}” to the mouse? This forces all groups even if the app already recorded them. The mouse may rewrite settings flash.`,
    'Write all groups', true);
  if (!ok) return;
  await applyProfileGroups(['all'], { force: true });
}

// ---------------------------------------------------------------------------
// status updates

async function pollState() {
  if (!S || polling || switchRequestPending || switchingProfile) return;
  polling = true;
  try {
    const st = await api('state');
    if (switchingProfile || switchRequestPending) return;
    const oldDev = deviceView();
    const activeChanged = !!(st.activeProfile && st.activeProfile !== S.activeProfile);
    const oldFp = oldDev && oldDev.selected ? oldDev.selected.fingerprint : '';
    S.state = st;
    if (activeChanged) {
      await reloadPreservingDraft();
      return;
    }
    const newDev = deviceView();
    const newFp = newDev && newDev.selected ? newDev.selected.fingerprint : '';
    if (newFp !== oldFp) { osSettings = null; osSettingsFor = ''; osSettingsError = false; }
    renderHeader();
    renderPagebar();
    if (!modalOpen && !busyNow()) {
      if (tab === 'device') {
        const sig = deviceViewSignature();
        if (sig !== lastDeviceRefreshSig) { lastDeviceRefreshSig = sig; renderView(); }
      } else if (tab === 'performance') {
        if (osSettingsFor && osSettingsFor !== newFp) { osSettings = null; osSettingsFor = ''; }
        const si = JSON.stringify(sensorInfo());
        if (si !== lastSensorSig) { lastSensorSig = si; renderView(); }
      }
    }
  } catch (e) {
    // The local service is stopped or restarting. Keep the last known state.
  } finally { polling = false; }
}
let lastSensorSig = '';

// ---------------------------------------------------------------------------
// boot

(async function boot() {
  applyThemeSetting();
  try {
    await reloadAll(true);
    pollState();
    setInterval(pollState, 2000);
  } catch (e) {
    reportError((e && e.stack) || String(e), 'boot');
    $('#pagebar').innerHTML = '';
    $('#view').innerHTML = `<div class="panel empty-state"><h2>SOLAKAKA SM809 Pro Control could not start</h2><p>The application's local service is not responding. Restart the application.</p></div>`;
    toast('The application could not start', true);
  }
})();

window.addEventListener('beforeunload', e => {
  if (dirty) { e.preventDefault(); e.returnValue = ''; }
});
