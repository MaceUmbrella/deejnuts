"use strict";

// the quick settings popup from the tray icon. every change applies right away

let state = null;
let live = null;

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

function sliderName(idx) {
  const o = (state.config.sliderOptions || {})[String(idx)] || {};
  if (o.name) return o.name;
  const targets = state.config.sliders[idx] || [];
  return targets.length ? sliderSummary(targets) : `Slider ${idx + 1}`;
}

function sliderIcon(idx) {
  for (const t of state.config.sliders[idx] || []) {
    const i = targetIcon(t);
    if (i) return i;
  }
  return "sliders";
}

function renderSliders() {
  const n = Math.max(state.config.sliders.length, (live && live.values || []).length);
  const box = $("sliders");
  if (box.childElementCount !== n) {
    box.replaceChildren(...Array.from({ length: n }, (_, idx) => el("div", { class: "q-slider" },
      el("span", { class: "name", title: sliderName(idx) }, icon(sliderIcon(idx)), sliderName(idx)),
      el("div", { class: "level" }, el("div", { id: `level-${idx}` })),
      el("span", { class: "pct", id: `pct-${idx}` }, "–"))));
  }
  const values = (live && live.values) || [];
  for (let idx = 0; idx < n; idx++) {
    const v = values[idx];
    const bar = $(`level-${idx}`);
    if (!bar) continue;
    bar.style.width = v == null ? "0" : Math.round(v * 100) + "%";
    $(`pct-${idx}`).textContent = v == null ? "–" : Math.round(v * 100) + "%";
  }
}

function renderPower() {
  const on = !live.paused;
  const power = $("power");
  power.classList.toggle("off", !on);
  power.setAttribute("aria-checked", String(on));
  $("powerTitle").textContent = on ? "Volume control on" : "Paused";
  $("powerText").textContent = live.testing ? "Testing mode: volume isn't changed"
    : on ? "Sliders change your volume" : "deej won't change any volume";

  let [cls, text] = statusText(live);
  if (live.virtual && !live.connected) [cls, text] = ["ok", "Keyboard sliders"];
  if (live.testing) [cls, text] = ["wait", "Testing mode"];
  else if (live.paused) [cls, text] = ["wait", "Paused"];
  $("status").className = "status " + cls;
  $("statusText").textContent = text;
  $("testing").checked = live.testing;
}

function renderModes() {
  const a = state.config.automations;
  const rows = Object.entries(CATEGORY_TEXT).filter(([id]) =>
    state.config.sliders.some((list) => list.some((t) => categoryOfTarget(t) === id)));
  if (!rows.length) { $("modes").replaceChildren(); return; }

  $("modes").replaceChildren(el("div", { class: "q-section" }, "New apps join their slider"),
    ...rows.map(([id, t]) => el("div", { class: "q-row" },
      el("span", { class: "q-label" }, icon(t.icon), t.all.replace("All ", "").replace(/^./, (c) => c.toUpperCase())),
      el("div", { class: "segmented", role: "radiogroup", "aria-label": t.all },
        ...[["auto", "Auto"], ["ask", "Ask"], ["off", "Off"]].map(([mode, label]) => el("button", {
          role: "radio", "aria-checked": String((a.modes[id] || "auto") === mode),
          onclick: async () => { if (await quick("mode." + id, mode)) { a.modes[id] = mode; renderModes(); } },
        }, label))))));
}

function renderPending() {
  const items = (live.pending || []).filter((p) => !(p.app in (live.approved || {})) && !(p.app in (live.ignored || {})));
  const box = $("pending");
  box.hidden = !items.length;
  box.replaceChildren(...items.slice(0, 2).map((p) => {
    const t = CATEGORY_TEXT[p.category];
    const answer = async (action) => {
      try { await api("/api/choice", { method: "POST", body: JSON.stringify({ app: p.app, category: p.category, action }) }); }
      catch (e) { toast(e.message, true); }
    };
    return el("div", { class: "pending-item" },
      icon(t.icon, "pending-icon"),
      el("span", { class: "grow small" }, `New ${t.one}: `, el("strong", {}, p.app)),
      el("div", { class: "actions" },
        el("button", { class: "btn small ghost", onclick: () => answer("ignore") }, "No"),
        el("button", { class: "btn small primary", onclick: () => answer("add") }, "Add")));
  }));
}

function renderTheme() {
  const current = state.config.appearance.theme;
  $("theme").replaceChildren(...THEME_ICONS.map(([value, label]) => el("button", {
    role: "radio", "aria-checked": String(current === value),
    onclick: async () => {
      if (await quick("theme", value)) { state.config.appearance.theme = value; applyAppearance(state.config.appearance); renderTheme(); }
    },
  }, label)));
}

async function poll() {
  try {
    const next = await api("/api/live");
    const pendingChanged = !live || JSON.stringify([next.pending, next.approved, next.ignored]) !== JSON.stringify([live.pending, live.approved, live.ignored]);
    live = next;
    renderPower();
    renderSliders();
    if (pendingChanged) renderPending();
  } catch (e) {
    $("status").className = "status bad";
    $("statusText").textContent = "deej isn't responding";
  }
  setTimeout(poll, document.hidden ? 1000 : 150);
}

async function refreshState() {
  state = await api("/api/state");
  state.config.appearance = { ...DEFAULT_APPEARANCE, ...(state.config.appearance || {}) };
  applyAppearance(state.config.appearance);
  const a = state.config.automations;
  $("volumeOverlay").checked = a.volumeOverlay;
  $("smoothVolume").checked = a.smoothVolume;
  $("matchNewApps").checked = a.matchNewApps;
  $("autostart").checked = state.autostart;
  if (state.platform !== "windows") $("autostartLabel").textContent = "Start when you log in";
  renderModes();
  renderTheme();
  $("sliders").replaceChildren();
}

(async function start() {
  hydrateIcons();
  for (const id of ["volumeOverlay", "smoothVolume", "matchNewApps", "autostart", "testing"]) {
    $(id).onchange = async (e) => {
      const on = e.target.checked;
      if (!(await quick(id, on))) e.target.checked = !on;
    };
  }
  $("power").onclick = async () => {
    const pause = !live.paused;
    if (await quick("paused", pause)) { live.paused = pause; renderPower(); }
  };
  $("openSettings").onclick = () => api("/api/show", { method: "POST" }).catch((e) => toast(e.message, true));
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") window.close(); });

  try {
    await refreshState();
    // pick up changes made in the settings window while the popup is open
    document.addEventListener("visibilitychange", () => { if (!document.hidden) refreshState(); });
    setInterval(refreshState, 5000);
    poll();
  } catch (e) {
    $("statusText").textContent = "Couldn't reach deej";
  }
})();
