"use strict";

// the quick settings popup from the tray icon. every change applies immediately.
// the popup never scrolls: the window takes the height of the page (deejFit, Windows) and the
// sections collapse

let state = null;
let live = null;
let collapsed = new Set();

const THEME_ICONS = [["system", "Auto"], ["light", "Light"], ["dark", "Dark"], ["midnight", "Midnight"]];

async function quick(key, value) {
  try {
    await api("/api/quick", { method: "POST", body: JSON.stringify({ key, value }) });
    return true;
  } catch (e) {
    toast(e.message, true);
    return false;
  }
}

function isModeSlider(idx) {
  return (state.config.sliders[idx] || []).some((t) => t.toLowerCase() === "deej.mode");
}

// modeSlider gives the active mode's override for a slider ({name, targets}), or {}
function modeSlider(idx) {
  const active = (live && live.mode && live.mode.active) || "Default";
  const m = ((state.config.modes) || []).find((x) => x.name === active);
  return (m && m.sliders && m.sliders[String(idx)]) || {};
}

// sliderTargets gives what a slider controls now: the active mode's apps, else the config's
function sliderTargets(idx) {
  const t = modeSlider(idx).targets;
  return t && t.length ? t : (state.config.sliders[idx] || []);
}

function sliderName(idx) {
  const mo = modeSlider(idx);
  if (mo.name) return mo.name;
  const o = (state.config.sliderOptions || {})[String(idx)] || {};
  if (o.name) return o.name;
  if (isModeSlider(idx)) return "Mode";
  const targets = sliderTargets(idx);
  return targets.length ? sliderSummary(targets) : `Slider ${idx + 1}`;
}

function sliderIcon(idx) {
  for (const t of sliderTargets(idx)) {
    const i = targetIcon(t);
    if (i) return i;
  }
  return "sliders";
}

// ---------- sliders ----------

// without a board the faders are draggable: they act as virtual sliders
function canDrag() {
  const kb = !!(state.config.hotkeys && state.config.hotkeys.keyboardSliders);
  return !!(live && (live.noBoard || (kb && !live.connected)));
}

// one request per 50 ms for each slider. the last value is always sent
const dragSend = {};
const dragHold = {};

function sendVirtual(idx, v) {
  dragHold[idx] = Date.now() + 600;
  const t = dragSend[idx] || (dragSend[idx] = { last: 0, timer: 0, value: 0 });
  t.value = v;
  const fire = () => {
    t.timer = 0;
    t.last = Date.now();
    api("/api/virtual", { method: "POST", body: JSON.stringify({ slider: idx, value: t.value }) }).catch((e) => toast(e.message, true));
  };
  if (t.timer) return;
  const wait = 50 - (Date.now() - t.last);
  if (wait <= 0) fire(); else t.timer = setTimeout(fire, wait);
}

function renderSliders() {
  const n = Math.max(state.config.sliders.length, (live && live.values || []).length);
  const box = $("sliders");

  // rebuild only when what's shown changes: a rebuild resets the faders and the window height
  const drag = canDrag();
  const sig = JSON.stringify([n, drag, Array.from({ length: n }, (_, i) => [sliderName(i), sliderIcon(i), isModeSlider(i)])]);
  if (box.dataset.sig !== sig) {
    box.dataset.sig = sig;
    box.replaceChildren(...Array.from({ length: n }, (_, idx) => el("div", { class: "q-slider" },
      el("span", { class: "name", title: sliderName(idx) }, icon(sliderIcon(idx)), el("span", {}, sliderName(idx))),
      drag
        ? draggableFader(fader(`level-${idx}`, {}, true), `Move ${sliderName(idx)}`, ((live && live.values) || [])[idx] ?? 0, (v) => {
          const p = $(`pct-${idx}`);
          if (p && !isModeSlider(idx)) p.textContent = Math.round(v * 100) + "%";
          sendVirtual(idx, v);
        })
        : fader(`level-${idx}`, {}, true),
      el("span", { class: isModeSlider(idx) ? "pct mode-name" : "pct", id: `pct-${idx}` }, "–"))));
  }

  const values = (live && live.values) || [];
  for (let idx = 0; idx < n; idx++) {
    const v = values[idx];
    const f = $(`level-${idx}`);
    // do not move a fader the user holds: the board value comes back a little late
    if (!(drag && (f.classList.contains("dragging") || Date.now() < (dragHold[idx] || 0)))) setFader(f, v);
    setLevel($(`level-${idx}`), live && live.levels && live.levels[idx]);
    const pct = $(`pct-${idx}`);
    // the mode selector shows the active mode, not a volume
    const text = isModeSlider(idx) ? ((live && live.mode && live.mode.active) || "Default")
      : v == null ? "–" : Math.round(v * 100) + "%";
    if (pct) pct.textContent = text;
  }
}

// ---------- status ----------
// a small status at the top. turning volume control on and off is in the tray menu (right-click)

function renderPower() {
  let [cls, text] = statusText(live);
  if (live.virtual && !live.connected) [cls, text] = ["ok", "Keyboard sliders"];
  // no board mode: the pill says "Keyboard sliders" when they are on, else nothing
  if (live.noBoard) [cls, text] = state.config.hotkeys && state.config.hotkeys.keyboardSliders ? ["ok", "Keyboard sliders"] : ["", ""];
  if (live.testing) [cls, text] = ["wait", "Testing mode"];
  else if (live.paused) [cls, text] = ["wait", "Paused"];
  $("status").className = "status " + cls;
  $("statusText").textContent = text;
  $("status").hidden = !text;
  $("testing").checked = live.testing;
}

// ---------- automation modes ----------

function renderModes() {
  const a = state.config.automations;
  const rows = Object.entries(CATEGORY_TEXT).filter(([id]) =>
    state.config.sliders.some((list) => list.some((t) => categoryOfTarget(t) === id)));
  $("modesSec").hidden = !rows.length;

  const sig = JSON.stringify([rows.map(([id]) => id), a.modes]);
  if ($("modes").dataset.sig === sig) return;
  $("modes").dataset.sig = sig;

  $("modes").replaceChildren(...rows.map(([id, t]) => el("div", { class: "q-row" },
    el("span", { class: "q-label" }, icon(t.icon), t.all.replace("All ", "").replace(/^./, (c) => c.toUpperCase())),
    el("div", { class: "segmented", role: "radiogroup", "aria-label": t.all },
      ...[["auto", "Auto"], ["ask", "Ask"], ["off", "Off"]].map(([mode, label]) => el("button", {
        role: "radio", "aria-checked": String((a.modes[id] || "auto") === mode),
        onclick: async () => { if (await quick("mode." + id, mode)) { a.modes = { ...a.modes, [id]: mode }; renderModes(); } },
      }, label))))));
}

// ---------- mode chips ----------

function paintModeChips() {
  const box = $("modeChips");
  const names = ["Default", ...((state && state.config.modes) || []).map((m) => m.name)];
  const mode = (live && live.mode) || { active: "Default", locked: false };
  const sig = JSON.stringify([names, mode]);
  if (box.dataset.sig === sig) return;
  box.dataset.sig = sig;
  renderModeChips(box, names, mode, async (name) => {
    try {
      await api("/api/modes/activate", { method: "POST", body: JSON.stringify({ name }) });
      live.mode = { active: name, locked: name !== "Default" };
      paintModeChips();
    } catch (e) { toast(e.message, true); }
  }, async () => {
    try {
      await api("/api/modes/unlock", { method: "POST", body: "{}" });
      live.mode = { active: live.mode.active, locked: false };
      paintModeChips();
    } catch (e) { toast(e.message, true); }
  });
}

// ---------- new app prompt ----------

let shownPending = new Set();

function renderPending() {
  const items = (live.pending || []).filter((p) => !(p.app in (live.approved || {})) && !(p.app in (live.ignored || {})));
  const box = $("pending");
  box.hidden = !items.length;
  const now = new Set();
  box.replaceChildren(...items.slice(0, 2).map((p) => {
    const t = CATEGORY_TEXT[p.category];
    const answer = async (action) => {
      try { await api("/api/choice", { method: "POST", body: JSON.stringify({ app: p.app, category: p.category, action }) }); }
      catch (e) { toast(e.message, true); }
    };
    const item = el("div", { class: "pending-item" },
      icon(t.icon, "pending-icon"),
      el("span", { class: "grow small" }, `New ${t.one}: `, el("strong", {}, p.app)),
      el("div", { class: "actions" },
        el("button", { class: "btn small ghost", onclick: () => answer("ignore") }, "No"),
        el("button", { class: "btn small primary", onclick: () => answer("add") }, "Add")));
    now.add(p.app);
    if (!shownPending.has(p.app)) enter(item);
    return item;
  }));
  shownPending = now;
}

// ---------- theme ----------

function renderTheme() {
  const current = state.config.appearance.theme;
  $("theme").replaceChildren(...THEME_ICONS.map(([value, label]) => el("button", {
    role: "radio", "aria-checked": String(current === value),
    onclick: async () => {
      if (await quick("theme", value)) { state.config.appearance.theme = value; applyAppearance(state.config.appearance); renderTheme(); }
    },
  }, label)));
}

// ---------- collapsible sections ----------

function applyCollapsed() {
  for (const sec of document.querySelectorAll(".q-sec:has(.q-sec-head)")) {
    const closed = collapsed.has(sec.dataset.sec);
    sec.classList.toggle("collapsed", closed);
    sec.querySelector(".q-sec-head").setAttribute("aria-expanded", String(!closed));
    // keep focus out of a closed section
    sec.querySelector(".q-sec-body").inert = closed;
  }
}

function toggleSection(name) {
  if (collapsed.has(name)) collapsed.delete(name);
  else collapsed.add(name);
  applyCollapsed();
  api("/api/ui-state", { method: "POST", body: JSON.stringify({ key: "quickClosed", value: [...collapsed] }) }).catch(() => {});
}

// ---------- window size and fade ----------

// tell the window the page color, so a resize never shows a white flash (deejBackground, Windows)
function syncBackground() {
  if (typeof window.deejBackground !== "function") return;
  const probe = document.createElement("span");
  probe.style.color = getComputedStyle(document.documentElement).getPropertyValue("--card").trim();
  document.body.append(probe);
  const m = getComputedStyle(probe).color.match(/\d+/g) || [0, 0, 0];
  probe.remove();
  window.deejBackground((+m[0] << 16) | (+m[1] << 8) | +m[2]);
}

// the window follows the page's height, also while a section opens or closes. its width grows
// with the interface size setting (360 px at 100%), so larger text never gets cut off
function watchHeight() {
  if (typeof window.deejFit !== "function") return;
  let last = "";
  const fit = () => {
    const scale = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--user-scale")) || 1;
    const w = Math.round(360 * Math.max(1, scale));
    // natural height: the header and footer plus the content, not the stretched body
    const body = $("qContent").parentElement;
    const extra = $("q").getBoundingClientRect().height - body.getBoundingClientRect().height;
    const cs = getComputedStyle(body);
    const h = Math.ceil(extra + $("qContent").getBoundingClientRect().height + parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom));
    if (`${h}x${w}` === last) return;
    last = `${h}x${w}`;
    window.deejFit(h, window.devicePixelRatio || 1, w);
  };
  new ResizeObserver(fit).observe($("qContent"));
  fit();
}

// deej calls these when the popup loses focus (fade out) and gets it back during the fade
window.deejClosing = () => motion($("q"), {}, { opacity: 0, transform: "translateY(6px) scale(.985)" }, { duration: 130, key: "fade", clear: false });
window.deejOpened = () => motion($("q"), {}, { opacity: 1, transform: "none" }, { duration: 160, key: "fade" });

// ---------- data ----------

// the poll runs only while the popup is visible. pollTimer is the one pending timer, pollBusy is
// set while a request is in flight
let pollTimer = null;
let pollBusy = false;
let refreshTimer = null;

function startPoll() {
  clearTimeout(pollTimer);
  if (!pollBusy) poll();
}

async function poll() {
  if (document.hidden || pollBusy) return;
  pollBusy = true;
  try {
    const next = await api("/api/live?levels=1");
    const pendingChanged = !live || JSON.stringify([next.pending, next.approved, next.ignored]) !== JSON.stringify([live.pending, live.approved, live.ignored]);
    live = next;
    renderPower();
    renderSliders();
    paintModeChips();
    if (pendingChanged) renderPending();
  } catch (e) {
    $("status").className = "status bad";
    $("statusText").textContent = "deej nuts does not respond";
  }
  pollBusy = false;
  clearTimeout(pollTimer);
  if (!document.hidden) pollTimer = setTimeout(poll, 150);
}

async function refreshState() {
  state = await api("/api/state");
  state.config.appearance = { ...DEFAULT_APPEARANCE, ...(state.config.appearance || {}) };
  applyAppearance(state.config.appearance);
  syncBackground();
  const a = state.config.automations;
  $("volumeOverlay").checked = a.volumeOverlay;
  $("smoothVolume").checked = a.smoothVolume;
  $("matchNewApps").checked = a.matchNewApps;
  $("autostart").checked = state.autostart;
  if (state.platform !== "windows") $("autostartLabel").textContent = "Start when you log in";
  renderModes();
  renderTheme();
  if (live) { renderSliders(); paintModeChips(); }
}

(async function start() {
  hydrateIcons();
  for (const id of ["volumeOverlay", "smoothVolume", "matchNewApps", "autostart", "testing"]) {
    $(id).onchange = async (e) => {
      const on = e.target.checked;
      if (!(await quick(id, on))) e.target.checked = !on;
    };
  }
  for (const sec of document.querySelectorAll(".q-sec:has(.q-sec-head)")) {
    sec.querySelector(".q-sec-head").onclick = () => toggleSection(sec.dataset.sec);
  }
  $("openSettings").onclick = () => api("/api/show", { method: "POST" }).catch((e) => toast(e.message, true));
  // the connection status opens the Board page of the settings
  $("status").onclick = () => api("/api/show", { method: "POST", body: JSON.stringify({ page: "connection" }) }).catch((e) => toast(e.message, true));
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    if (typeof window.deejClose === "function") window.deejClose();
    else window.close();
  });

  try {
    const ui = await api("/api/ui-state").catch(() => ({}));
    // first time: only the sliders are open (the sliders section cannot close)
    collapsed = new Set(Array.isArray(ui.quickClosed) ? ui.quickClosed : ["toggles", "modes"]);
    collapsed.delete("sliders");
    // no animation for the first layout
    document.documentElement.style.setProperty("--t3", "0ms");
    applyCollapsed();
    await refreshState();
    live = await api("/api/live");
    renderPower();
    renderSliders();
    paintModeChips();
    renderPending();
    requestAnimationFrame(() => document.documentElement.style.removeProperty("--t3"));

    watchHeight();
    enter($("q"), "10px");

    // pick up changes made in the settings window while the popup is open
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) {
        clearTimeout(pollTimer);
        clearInterval(refreshTimer);
        return;
      }
      refreshState();
      clearInterval(refreshTimer);
      refreshTimer = setInterval(refreshState, 5000);
      startPoll();
    });
    refreshTimer = setInterval(refreshState, 5000);
    startPoll();
  } catch (e) {
    $("statusText").textContent = "Cannot connect to deej nuts";
    watchHeight();
  }
})();
