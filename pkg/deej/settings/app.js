"use strict";

// the settings window. common.js has the shared helpers (api, el, toast, labels, appearance)

let state = null;      // last state from the server
let saved = null;      // config + autostart as last saved, for dirty checks
let draft = null;      // what the user is editing
let live = { approved: {}, ignored: {}, pending: [], categoryMatches: {}, paused: false, testing: false };
let classified = {};   // app name (lowercase) -> category, from the server
let processes = [];
let ports = [];
let monitors = [];
let pickerSlider = -1;
let pickerCtx = null;   // the picker for something other than a slider: { title, list(), pick?(name), groups }
let pickerTimer = null;
let lastValues = [];
let classifyPending = false;
let moveTimers = {};
let justAdded = -1;          // slider card that should animate in
let page = "";

const CURVES = [
  { value: "linear", label: "Linear" },
  { value: "log", label: "Log" },
  { value: "exp", label: "Exp" },
];
const ACCENTS = ["#3b6cf6", "#7c4dff", "#e0457b", "#e5534b", "#f08c00", "#2f9e44", "#0ca678", "#1098ad", "#868e96"];
const THEMES = [
  { value: "system", label: "Match Windows" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "midnight", label: "Midnight" },
];
const POSITIONS = ["top-left", "top-center", "top-right", "middle-left", "center", "middle-right",
  "bottom-left", "bottom-center", "bottom-right"];

// ---------- helpers ----------

function sameTarget(a, b) { return a.toLowerCase() === b.toLowerCase(); }

function sliderCount() {
  const live = lastValues.length;
  return Math.max(draft.config.sliders.length, live, 1);
}

function ensureSliders(n) {
  while (draft.config.sliders.length < n) draft.config.sliders.push([]);
}

function sliderOf(target) {
  return draft.config.sliders.findIndex((list) => list.some((t) => sameTarget(t, target)));
}

function sliderCategory(idx) {
  for (const t of draft.config.sliders[idx] || []) {
    const c = categoryOfTarget(t);
    if (c) return c;
  }
  return "";
}

function categorySlider(category) {
  return draft.config.sliders.findIndex((list) => list.some((t) => categoryOfTarget(t) === category));
}

function opts(idx) {
  return draft.config.sliderOptions[String(idx)] || {};
}

function setOpt(idx, key, value) {
  const o = { ...opts(idx) };
  if (value === undefined || value === "" || value === null) delete o[key];
  else o[key] = value;
  if (Object.keys(o).length) draft.config.sliderOptions[String(idx)] = o;
  else delete draft.config.sliderOptions[String(idx)];
  // the popup list shows the slider names: show the new name at once
  if (key === "name") renderPopup();
  changed();
}

function sliderName(idx) {
  const isMode = (draft.config.sliders[idx] || []).some(isModeSliderTarget);
  return opts(idx).name || (isMode ? "Mode" : `Slider ${idx + 1}`);
}

// how a slider maps a raw position to volume, same as the backend (the same for all sliders)
function effective() {
  const c = draft.config;
  return { invert: !!c.invertSliders, curve: c.sliderCurve || "linear", deadzone: c.sliderDeadzone || 0 };
}

function shapeVolume(idx, v) {
  const e = effective();
  if (e.deadzone > 0) {
    const dz = e.deadzone / 100;
    v = Math.max(0, Math.min(1, (v - dz) / (1 - 2 * dz)));
  }
  if (e.invert) v = 1 - v;
  if (e.curve === "log") v = v * v;
  else if (e.curve === "exp") v = Math.sqrt(v);
  return v;
}

function normalized(cfg) {
  const c = clone(cfg);
  while (c.sliders.length && c.sliders[c.sliders.length - 1].length === 0 && !c.sliderOptions[String(c.sliders.length - 1)]) c.sliders.pop();
  return c;
}

function isDirty() {
  return JSON.stringify({ c: normalized(draft.config), a: draft.autostart }) !==
         JSON.stringify({ c: normalized(saved.config), a: saved.autostart });
}

let lastDirtySent = null;

function changed() {
  const dirty = isDirty();
  $("saveBar").classList.toggle("show", dirty);
  $("undoBar").classList.toggle("show", canUndo && !dirty);
  // the window's X button asks about unsaved changes (the Go side cannot see the page state)
  if (dirty !== lastDirtySent && window.deejSetDirty) { lastDirtySent = dirty; window.deejSetDirty(dirty); }
  // refused shortcuts are only shown for saved settings
  if (state) renderKeyWarnings();
}

function switchRow(id, checked) { const n = $(id); if (n) n.checked = !!checked; }

// ---------- navigation ----------

// the status pill in the header opens the Board page. the Go side calls deejShowPage when the quick
// popup's status asks for a page while this window is already open
window.deejShowPage = (name) => { if (document.querySelector(`section.page[data-page="${name}"]`)) showPage(name); };

function showPage(name) {
  const changedPage = page !== name || document.querySelector(`section.page[data-page="${name}"]`).hidden;
  page = name;
  for (const s of document.querySelectorAll("section.page")) {
    s.hidden = s.dataset.page !== name;
    // a page that's hidden mid-animation drops its animation; the new one starts fresh
    if (!s.hidden && changedPage) enter(s, "0.6rem");
  }
  for (const b of document.querySelectorAll(".nav[data-page]")) {
    if (b.dataset.page === name) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  if (changedPage) window.scrollTo({ top: 0 });
  if (name === "connection") pollHealth();
  if (name === "popup" && changedPage) loadMonitors();
  updateStuck();
  history.replaceState(null, "", location.search + "#" + name);
}

// ---------- sliders ----------

function isModeSliderTarget(t) { return t.toLowerCase() === "deej.mode"; }

function setSliderCategory(idx, category) {
  // the name follows the mode selector: "Mode" while it is one, cleared again when it stops
  const wasMode = draft.config.sliders[idx].some(isModeSliderTarget);
  // the mode selector: only one slider can be it, and it controls no apps
  draft.config.sliders.forEach((list, i) => {
    for (let k = list.length - 1; k >= 0; k--) {
      if (isModeSliderTarget(list[k]) && (i === idx || category === "mode")) list.splice(k, 1);
    }
  });
  if (category === "mode") {
    draft.config.sliders[idx] = ["deej.mode"];
    setOpt(idx, "name", "Mode");
    renderSliders();
    renderModes();
    changed();
    return;
  }
  if (wasMode && opts(idx).name === "Mode") setOpt(idx, "name", undefined);
  // a category belongs to one slider, and a slider follows one category
  draft.config.sliders.forEach((list, i) => {
    for (let k = list.length - 1; k >= 0; k--) {
      const c = categoryOfTarget(list[k]);
      if (c && (i === idx || c === category)) list.splice(k, 1);
    }
  });
  if (category) draft.config.sliders[idx].unshift("deej." + category);
  renderModes();
  renderSliders();
  renderAutomations();
  changed();
}

async function classifyTargets() {
  const names = [...new Set(draft.config.sliders.flat().filter((t) => !t.toLowerCase().startsWith("deej.")
    && !SPECIAL_LABELS[t.toLowerCase()] && !(t.toLowerCase() in classified)))];
  if (!names.length || classifyPending) return;
  classifyPending = true;
  try {
    const result = await api("/api/classify", { method: "POST", body: JSON.stringify(names) });
    for (const n of names) classified[n.toLowerCase()] = "";
    for (const [k, v] of Object.entries(result)) classified[k.toLowerCase()] = v;
    renderSliders();
  } catch (e) { /* suggestions are optional */ }
  finally { classifyPending = false; }
}

function suggestionFor(idx) {
  if (!draft.config.automations.suggestSimilar || sliderCategory(idx)) return null;
  for (const t of draft.config.sliders[idx]) {
    const c = classified[t.toLowerCase()];
    if (c && CATEGORY_TEXT[c] && categorySlider(c) < 0) return { target: t, category: c };
  }
  return null;
}

// sliders page: "simple" shows only the faders, "full" the whole cards (saved as ui-state "slidersView")
let slidersView = "simple";

function wireSlidersView() {
  for (const b of $("slidersView").querySelectorAll("button")) {
    b.onclick = () => {
      slidersView = b.dataset.value;
      api("/api/ui-state", { method: "POST", body: JSON.stringify({ key: "slidersView", value: slidersView }) }).catch(() => {});
      if (draft) renderSliders();
    };
  }
  api("/api/ui-state").then((st) => {
    slidersView = st && st.slidersView === "full" ? "full" : "simple";
    if (draft) renderSliders();
  }).catch(() => {});
}

function renderSliders() {
  ensureSliders(sliderCount());
  const wrap = $("sliders");
  wrap.replaceChildren();
  wrap.classList.toggle("simple", slidersView === "simple");
  for (const b of $("slidersView").querySelectorAll("button")) b.setAttribute("aria-checked", String(b.dataset.value === slidersView));
  draft.config.sliders.forEach((targets, idx) => {
    const isMode = targets.some(isModeSliderTarget);
    const shown = targets.filter((t) => !categoryOfTarget(t) && !isModeSliderTarget(t));
    const category = isMode ? "mode" : sliderCategory(idx);
    const chips = shown.length
      ? shown.map((t) => appTile(t, () => { targets.splice(targets.indexOf(t), 1); renderSliders(); changed(); }))
      : [];
    // the last tile adds an app (a "+" tile, so it fits narrow cards)
    if (!isMode) chips.push(el("button", { class: "app-tile add-tile", title: "Add an app", "aria-label": "Add an app", onclick: () => openPicker(idx) }, icon("plus")));

    const mode = dropdown({
      label: `What ${sliderName(idx)} controls`, value: category, className: "mode",
      onchange: (v) => setSliderCategory(idx, v),
      options: [
        { value: "", label: "Apps I pick", icon: "tune" },
        { value: "mode", label: "Mode selector", icon: "modes", hint: "picks the mode" },
        ...Object.entries(CATEGORY_TEXT).map(([id, t]) => {
          const other = categorySlider(id);
          return { value: id, label: t.all, icon: t.icon, hint: other >= 0 && other !== idx ? `now on ${sliderName(other)}` : "" };
        }),
      ],
    });

    const name = el("input", {
      type: "text", class: "slider-name", value: opts(idx).name || "", placeholder: isMode ? "Mode" : `Slider ${idx + 1}`,
      maxlength: "32", "aria-label": `Name for slider ${idx + 1}`, title: "Name shown in the volume popup",
      oninput: (e) => { setOpt(idx, "name", e.target.value.trim() || undefined); label.textContent = e.target.value.trim(); },
    });

    const suggestion = suggestionFor(idx);

    const label = el("span", { class: "slider-label", id: `slider-label-${idx}` }, opts(idx).name || "");
    const card = el("div", { class: "slider", id: `slider-${idx}` },
      label,
      el("div", { class: "slider-head" },
        name),
      mode,
      el("div", { class: "slider-main" },
        el("div", { class: "meter" },
          fader(`level-${idx}`, {}, true),
          el("span", { class: "pct", id: `pct-${idx}`, hidden: isMode }, "–")),
        el("div", { class: "slider-body" },
          !shown.length && !category ? el("span", { class: "empty" }, "Nothing assigned") : null,
          isMode ? el("div", { class: "mode-zones", id: `zones-${idx}` }) : el("div", { class: "chips" }, chips),
          isMode ? modeEndsRow() : null,
          category && !isMode ? el("div", { class: "matches", id: `matches-${idx}` }) : null,
          el("div", { class: "spacer" }))),
      // full card width: next to the fader the column is too narrow for long app names
      suggestion ? el("div", { class: "suggest" },
        el("span", {}, `${suggestion.target} is a ${CATEGORY_TEXT[suggestion.category].one}. Add the other ${CATEGORY_TEXT[suggestion.category].all.replace("All ", "")} to this slider too?`),
        el("button", { class: "btn small", onclick: () => setSliderCategory(idx, suggestion.category) }, `Yes, follow ${CATEGORY_TEXT[suggestion.category].all.toLowerCase()}`)) : null);
    wrap.append(card);
    if (justAdded === idx) { enter(card, "0.8rem"); justAdded = -1; }
  });

  renderSliderEdit();
  paintMatches();
  classifyTargets();
  paintLevels(lastValues);
  paintModeActive();
}

const MAX_SLIDERS = 10;

// the Add slider and Remove slider buttons
function renderSliderEdit() {
  // the cap of 10 applies only when the keyboard sliders drive them
  const capped = !!(draft.config.noBoard || state.serial.noBoard || !state.serial.connected);
  $("sliderEdit").hidden = false;
  $("addSlider").disabled = capped && draft.config.sliders.length >= MAX_SLIDERS;
  $("removeSlider").disabled = draft.config.sliders.length <= 1;
}

async function removeSlider() {
  const n = draft.config.sliders.length;
  const last = draft.config.sliders[n - 1];
  if (last.length) {
    const ok = await confirmDialog({
      title: "Remove this slider?",
      text: `${sliderName(n - 1)} has apps. Do you want to remove it?`,
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Remove", value: true, cls: "danger" }],
    });
    if (!ok) return;
  }
  draft.config.sliders.pop();
  delete draft.config.sliderOptions[String(n - 1)];
  renderSliders();
  renderVirtual();
  changed();
}

function paintLevels(values) {
  values = values || [];
  draft.config.sliders.forEach((_, idx) => {
    const bar = $(`level-${idx}`);
    const pct = $(`pct-${idx}`);
    if (!bar) return;
    if (values[idx] == null) { setFader(bar, null); pct.textContent = "–"; return; }
    const v = shapeVolume(idx, values[idx]);
    setFader(bar, v);
    pct.textContent = Math.round(v * 100) + "%";

    if (lastValues[idx] != null && Math.abs(lastValues[idx] - values[idx]) > 0.015) {
      const card = $(`slider-${idx}`);
      card.classList.add("moving");
      clearTimeout(moveTimers[idx]);
      moveTimers[idx] = setTimeout(() => card.classList.remove("moving"), 700);
    }
  });
}

function paintMatches() {
  draft.config.sliders.forEach((_, idx) => {
    const box = $(`matches-${idx}`);
    if (!box) return;
    const category = sliderCategory(idx);
    const apps = (live.categoryMatches || {})[category] || [];
    const mode = draft.config.automations.modes[category] || "auto";
    const join = { auto: "New apps join automatically.", ask: "deej nuts asks you before it adds new apps.", off: "deej nuts does not add new apps." }[mode];

    if (!apps.length) {
      box.replaceChildren(`No ${CATEGORY_TEXT[category].one} is open. ${join}`);
      return;
    }
    box.replaceChildren(el("span", {}, "This slider controls:"),
      el("div", { class: "chips" }, apps.map((a) => appTile(a, () => choose(a, category, "ignore"),
        `Not a ${CATEGORY_TEXT[category].one}? Remove ${prettyAppName(a)} from this slider`))));
  });
}

function modeEndsRow() {
  const c = draft.config;
  const tip = "Use this if the top and bottom parts feel longer than the others. Most sliders reach their end value before the end of their travel.";
  const value = el("span", { class: "mode-ends-value" }, `${c.modeSliderEnds ?? 15}%`);
  const input = el("input", { type: "range", min: "0", max: "35", step: "1", id: "modeSliderEnds", title: tip,
    "aria-label": "Shorter top and bottom" });
  input.value = String(c.modeSliderEnds ?? 15);
  input.addEventListener("input", () => {
    c.modeSliderEnds = parseInt(input.value, 10);
    value.textContent = `${c.modeSliderEnds}%`;
    paintModeActive();
    changed();
  });
  return el("div", { class: "mode-ends", title: tip },
    el("span", { class: "mode-ends-label" }, "Shorter top and bottom"), input, value);
}

function renderGlobalResponse() {
  const c = draft.config;
  $("globalCurve").replaceChildren(...CURVES.map((x) => el("button", {
    role: "radio", "aria-checked": String((c.sliderCurve || "linear") === x.value),
    onclick: () => { c.sliderCurve = x.value; renderGlobalResponse(); renderSliders(); changed(); },
  }, x.label)));

  mountDropdown("globalDeadzone", {
    label: "Dead zone", value: String(c.sliderDeadzone || 0),
    options: [0, 1, 2, 3, 5, 8, 10].map((n) => ({ value: String(n), label: n ? `${n}% at each end` : "Off" })),
    onchange: (v) => { c.sliderDeadzone = parseInt(v, 10); renderGlobalResponse(); renderSliders(); changed(); },
  });
  switchRow("invertSliders", c.invertSliders);
}

// ---------- choices / pending ----------

async function choose(app, category, action) {
  try {
    await api("/api/choice", { method: "POST", body: JSON.stringify({ app, category, action }) });
    toast({ add: `Added ${app}.`, ignore: `${app} stays off that slider.`, reset: `deej nuts deleted your choice for ${app}.` }[action]);
  } catch (e) {
    toast(e.message, true);
  }
}

function renderPending() {
  const items = (live.pending || []).filter((p) => !(p.app in live.approved) && !(p.app in live.ignored));
  $("pending").hidden = !items.length;
  $("pendingCount").hidden = !items.length;
  $("pendingCount").textContent = items.length;
  const now = new Set();
  $("pending").replaceChildren(...items.map((p) => {
    const t = CATEGORY_TEXT[p.category];
    const item = el("div", { class: "pending-item" },
      icon(t.icon, "pending-icon"),
      el("span", { class: "grow" }, `deej nuts found a new ${t.one}: `, el("strong", {}, p.app), `. Add it to ${sliderName(p.slider)}?`),
      el("div", { class: "actions" },
        el("button", { class: "btn ghost small", onclick: () => choose(p.app, p.category, "ignore") }, "No"),
        el("button", { class: "btn primary small", onclick: () => choose(p.app, p.category, "add") }, "Add to slider")));
    now.add(p.app);
    if (!renderPending.shown.has(p.app)) enter(item);
    return item;
  }));
  renderPending.shown = now;
}
renderPending.shown = new Set();

// ---------- automations ----------

function renderAutomations() {
  const a = draft.config.automations;

  $("automationRows").replaceChildren(...Object.entries(CATEGORY_TEXT).map(([id, t]) => {
    const slider = categorySlider(id);
    const current = a.modes[id] || "auto";
    const seg = el("div", { class: "segmented", role: "radiogroup", "aria-label": `New ${t.one}s` },
      ...["auto", "ask", "off"].map((mode) => el("button", {
        role: "radio", "aria-checked": String(current === mode),
        onclick: () => { a.modes[id] = mode; renderAutomations(); paintMatches(); changed(); },
      }, MODE_TEXT[mode])));
    const where = slider >= 0
      ? `${sliderName(slider)} follows ${t.all.toLowerCase()}.`
      : `No slider follows ${t.all.toLowerCase()} . Select it on the Sliders page.`;
    return el("div", { class: "setting" },
      el("div", { class: "text with-icon" }, icon(t.icon, "row-icon"), el("div", {}, el("strong", {}, `New ${t.one}s`), el("span", { class: "muted small block" }, where))),
      seg);
  }));

  for (const id of ["notifyNewApps", "suggestSimilar", "matchNewApps", "smoothVolume", "volumeOverlay", "followDeviceChange"]) {
    switchRow(id, a[id]);
  }
  switchRow("rampPickup", a.rampPickup !== false);
  const smooth = !!a.smoothVolume;
  $("smoothWarn").hidden = smooth;
  $("rampRow").hidden = !smooth || smoothingName() !== "custom";
  const secs = a.rampSeconds || 2;
  const times = [0.5, 1, 2, 3, 5, 10];
  if (!times.includes(secs)) times.push(secs);
  mountDropdown("rampSeconds", {
    label: "Ramp time", value: String(secs),
    options: times.sort((x, y) => x - y).map((n) => ({ value: String(n), label: `${n} s`, hint: n === 2 ? "default" : "" })),
    onchange: (v) => { a.rampSeconds = parseFloat(v); smoothingCustom = true; renderAutomations(); changed(); },
  });
  renderRemembered();
}

function renderRemembered() {
  const list = (map, label, title) => {
    const names = Object.keys(map || {}).sort();
    if (!names.length) return null;
    return el("div", { class: "remembered-group" },
      el("span", { class: "muted" }, label),
      el("div", { class: "chips" }, names.map((n) => el("span", { class: "chip", title },
        CATEGORY_TEXT[map[n]] ? icon(CATEGORY_TEXT[map[n]].icon) : null,
        el("span", {}, n),
        el("button", { "aria-label": `Forget your choice for ${n}`, onclick: () => choose(n, map[n], "reset") }, icon("x"))))));
  };
  const groups = [
    list(live.approved, "Apps you added:", "Remove it to delete this choice"),
    list(live.ignored, "Apps you removed from category sliders:", "Remove it to let the app join again"),
  ].filter(Boolean);
  $("remembered").replaceChildren(...(groups.length ? groups : [el("span", { class: "muted" }, "No choices yet. Apps that you add or remove show here.")]));
}

// ---------- popup ----------

const POPUP_LOOKS = [
  ["auto", "Auto", "Automatic", "The popup copies the look of your system."],
  ["windows11", "Windows 11", "Windows", "A small flyout at the bottom, with a round knob and a number."],
  ["windows10", "Windows 10", "Windows", "A dark, square box at the top left, with a flat bar and a number."],
  ["macos", "macOS", "Mac", "A round, light capsule at the top right with a thin bar."],
  ["macos-classic", "macOS classic", "Mac", "A dark square with a big speaker and 16 blocks."],
  ["gnome", "GNOME", "Linux", "A dark pill at the bottom with a thin white bar."],
  ["kde", "KDE Plasma", "Linux", "A Breeze box at the bottom with an accent bar and a percent."],
  ["cinnamon", "Cinnamon", "Linux", "A dark, round box at the bottom with a big icon and an accent bar."],
  ["steam", "Steam Gaming Mode", "Other", "A dark panel with a blue bar, like the Steam Deck."],
  ["deej", "deej", "Other", "The deej look: a plain box with a level bar and the percent."],
];
const LOOK_NAMES = { windows11: "Windows 11", windows10: "Windows 10", macos: "macOS", "macos-classic": "macOS classic", gnome: "GNOME", kde: "KDE Plasma", cinnamon: "Cinnamon", steam: "Steam Gaming Mode", deej: "deej" };

function renderPopup() {
  const a = draft.config.automations;
  switchRow("volumeOverlay", a.volumeOverlay);
  const current = a.overlayPosition || "auto";
  const autoBtn = $("positionAuto");
  autoBtn.setAttribute("aria-checked", String(current === "auto"));
  autoBtn.classList.toggle("primary", current === "auto");
  autoBtn.onclick = () => { a.overlayPosition = "auto"; renderPopup(); changed(); preview("auto"); };
  $("positionPicker").replaceChildren(...POSITIONS.map((pos) => el("button", {
    role: "radio", "data-pos": pos, "aria-checked": String(pos === current), title: pos.replace("-", " "),
    "aria-label": pos.replace("-", " "),
    onclick: () => { a.overlayPosition = pos; renderPopup(); changed(); preview(pos); },
  }, el("span", { class: "pill" }))));

  const choice = (id, label, key, def, items, show) => $(id).replaceChildren(...items.map(([value, text]) => el("button", {
    role: "radio", "aria-checked": String((a[key] || def) === value),
    onclick: () => { a[key] = value; renderPopup(); changed(); if (show) preview(); },
  }, text)));
  choice("overlayShow", "What the popup shows", "overlayShow", "moved", [["moved", "Only the slider that you move"], ["all", "All sliders"]]);
  choice("overlayDirection", "Popup direction", "overlayDirection", "horizontal", [["horizontal", "Rows"], ["vertical", "Columns"]]);
  const look = a.overlayLook || "auto";
  const lookOptions = POPUP_LOOKS.map(([value, label, group, hint]) => ({
    value, group, hint,
    label: value === "auto" ? `Auto (${LOOK_NAMES[state.systemLook] || "your system"})` : label,
  }));
  const lookSig = JSON.stringify([look, state.systemLook]);
  if (renderPopup.lookSig !== lookSig || !$("overlayLook").firstChild) {
    renderPopup.lookSig = lookSig;
    mountDropdown("overlayLook", {
      label: "Popup look", value: look, options: lookOptions,
      onchange: (v) => { a.overlayLook = v; renderPopup(); changed(); preview(); },
    });
  }
  $("overlayLookHint").textContent = (POPUP_LOOKS.find(([value]) => value === look) || POPUP_LOOKS[0])[3];
  choice("overlayPercent", "Show the percent", "overlayPercent", "auto", [["auto", "Like the look"], ["on", "Always"], ["off", "Never"]], true);
  choice("overlaySize", "Popup size", "overlaySize", 100, [[85, "Small"], [100, "Normal"], [125, "Large"]], true);
  const opacity = a.overlayOpacity || 100;
  $("overlayOpacity").value = String(opacity);
  paintRange($("overlayOpacity"));
  $("overlayOpacityValue").textContent = `${opacity}%`;
  const seconds = a.overlaySeconds || 1.4;
  $("overlaySeconds").value = String(seconds);
  paintRange($("overlaySeconds"));
  $("overlaySecondsValue").textContent = `${seconds} s`;
  const spacing = a.overlaySpacing || 0;
  $("overlaySpacing").value = String(spacing);
  $("overlaySpacingValue").textContent = `${spacing} px`;

  renderMonitors();

  $("popupSliders").replaceChildren(...draft.config.sliders.map((targets, idx) => {
    const o = opts(idx);
    const box = el("input", { type: "checkbox", "aria-label": `Show ${sliderName(idx)} in the popup` });
    box.checked = !o.hideInPopup;
    box.addEventListener("change", () => setOpt(idx, "hideInPopup", box.checked ? undefined : true));
    const short = el("input", {
      type: "text", class: "popup-short", value: o.shortName || "", maxlength: "12",
      placeholder: targets.some(isModeSliderTarget) ? "M" : (Array.from(sliderName(idx))[0] || ""), "aria-label": `Short name for ${sliderName(idx)}`,
    });
    short.addEventListener("input", () => setOpt(idx, "shortName", short.value.trim()));
    return el("div", { class: "popup-slider-row" },
      el("label", { class: "check" }, box, el("span", {}, sliderName(idx))),
      el("label", { class: "popup-short-label" }, el("span", { class: "muted small" }, "Short name"), short));
  }).filter(Boolean));
}

// the list of screens for "Show the popup on". a saved screen that is not connected stays in the list
function renderMonitors() {
  const current = draft.config.automations.overlayMonitor || "";
  const options = [{ value: "", label: "Screen with the active window", hint: "default" }];
  for (const m of monitors) options.push({ value: m.id, label: m.label, hint: m.detail });
  if (current && !monitors.some((m) => m.id.toLowerCase() === current.toLowerCase())) {
    options.push({ value: current, label: "Monitor not connected", hint: current });
  }
  const sig = JSON.stringify([options, current]);
  if (renderMonitors.sig === sig && $("overlayMonitor").firstChild) return;
  renderMonitors.sig = sig;
  mountDropdown("overlayMonitor", {
    label: "Show the popup on", value: current, options,
    onchange: (v) => { draft.config.automations.overlayMonitor = v; renderMonitors(); changed(); preview(); },
  });
}

async function loadMonitors() {
  try { monitors = await api("/api/monitors"); } catch (e) { monitors = []; }
  if (draft) renderMonitors();
}

// shows the popup with the draft settings, so the user sees them before saving
async function preview(pos) {
  const a = draft.config.automations;
  const body = {
    position: pos || a.overlayPosition || "auto",
    show: a.overlayShow || "moved",
    direction: a.overlayDirection || "horizontal",
    spacing: a.overlaySpacing || 0,
    size: a.overlaySize || 100,
    opacity: a.overlayOpacity || 100,
    seconds: a.overlaySeconds || 1.4,
    monitor: a.overlayMonitor || "",
    look: a.overlayLook || "auto",
    percent: a.overlayPercent || "auto",
  };
  try { await api("/api/overlay-preview", { method: "POST", body: JSON.stringify(body) }); }
  catch (e) { /* the preview is a nicety */ }
}

// ---------- connection ----------

function renderPorts() {
  const current = draft.config.comPort || "auto";
  const options = [{ value: "auto", label: "Automatic (recommended)", hint: "finds the board automatically" }];
  const names = new Set();
  for (const p of ports) {
    names.add(p.name.toLowerCase());
    options.push({ value: p.name, label: p.name, hint: [p.product, p.likely ? "looks like an Arduino" : ""].filter(Boolean).join(" · ") });
  }
  if (current.toLowerCase() !== "auto" && !names.has(current.toLowerCase())) {
    const active = state.serial.connected && state.serial.port.toLowerCase() === current.toLowerCase();
    options.push({ value: current, label: current, hint: active ? "" : "not connected" });
  }
  const sig = JSON.stringify([options, current]);
  if (renderPorts.sig === sig && $("comPort").firstChild) return;
  renderPorts.sig = sig;
  mountDropdown("comPort", {
    label: "COM port", value: current.toLowerCase() === "auto" ? "auto" : current, options,
    onchange: (v) => { draft.config.comPort = v; renderPorts(); changed(); },
  });
}

function renderConnection() {
  const c = draft.config;
  switchRow("noBoard", c.noBoard);
  for (const id of ["healthCard", "flashCard"]) $(id).hidden = !!c.noBoard;
  for (const n of $("connectionCard").querySelectorAll(".board-only")) n.hidden = !!c.noBoard;
  { const cc = $("connectionCard"); let first = true; for (const n of cc.children) { n.classList.remove("first-visible"); if (first && !n.hidden && n.classList.contains("setting")) n.classList.add("first-visible"); if (!n.hidden) first = false; } }
  $("useBoardCard").hidden = !c.noBoard;
  const rates = [9600, 19200, 38400, 57600, 115200];
  if (!rates.includes(c.baudRate)) rates.push(c.baudRate);
  mountDropdown("baudRate", {
    label: "Baud rate", value: String(c.baudRate),
    options: rates.map((r) => ({ value: String(r), label: String(r), hint: r === 9600 ? "deej's default" : "" })),
    onchange: (v) => { c.baudRate = parseInt(v, 10); renderConnection(); changed(); },
  });
  switchRow("autoReconnect", c.autoReconnect);
  mountDropdown("boardLights", {
    label: "Board lights", value: c.boardLights || "normal",
    options: [
      { value: "normal", label: "Normal" },
      { value: "off", label: "Off" },
      { value: "modes", label: "Show modes" },
      { value: "activity", label: "Flash with all data" },
    ],
    onchange: (v) => { c.boardLights = v; renderConnection(); changed(); },
  });
  for (const b of $("noiseReduction").querySelectorAll("button")) {
    b.setAttribute("aria-checked", String(b.dataset.value === c.noiseReduction));
  }
  renderSmoothing();
  renderPorts();
}

// smoothing presets set noise reduction and ramp time together. the preset is not saved: the one
// that matches the values shows, else Custom. "Custom" (clicked) also shows the raw controls
let smoothingCustom = false;

function smoothingName() {
  const c = draft.config;
  const secs = c.automations.rampSeconds || 2;
  const p = (state.smoothingPresets || []).find((x) => x.noiseReduction === c.noiseReduction && x.rampSeconds === secs);
  return smoothingCustom || !p ? "custom" : p.name;
}

function renderSmoothing() {
  const name = smoothingName();
  const presets = [...(state.smoothingPresets || []), { name: "custom", label: "Custom", text: "Set the noise reduction and the ramp time yourself." }];
  $("smoothing").replaceChildren(...presets.map((p) => el("button", {
    role: "radio", "aria-checked": String(p.name === name),
    onclick: () => {
      smoothingCustom = p.name === "custom";
      if (!smoothingCustom) { draft.config.noiseReduction = p.noiseReduction; draft.config.automations.rampSeconds = p.rampSeconds; }
      renderConnection();
      renderAutomations();
      changed();
    },
  }, p.label)));
  $("smoothingText").textContent = presets.find((p) => p.name === name).text;
  $("noiseRow").hidden = name !== "custom";
}

async function detect() {
  const btn = $("detect");
  const results = $("detectResults");
  btn.disabled = true;
  btn.textContent = "Looking…";
  results.replaceChildren(el("p", { class: "muted small" }, "deej nuts listens on all ports. This takes a few seconds."));
  try {
    const found = await api("/api/detect", { method: "POST" });
    results.replaceChildren();
    const boards = found.filter((r) => r.isDeej);
    if (!boards.length) {
      results.append(el("p", { class: "muted small" },
        found.length ? "No port sends slider data. Make sure that the cable is connected and that the board has the deej sketch."
                     : "deej nuts found no serial ports. Connect the board and try again."));
    }
    for (const r of found) {
      const label = r.isDeej
        ? `${r.port}: deej board, ${r.numSliders} slider${r.numSliders === 1 ? "" : "s"} at ${r.baudRate} baud`
        : `${r.port}: ${r.error ? r.error : "no slider data"}`;
      results.append(el("div", { class: "result" + (r.isDeej ? " found" : "") },
        el("span", {}, label),
        r.isDeej ? el("button", { class: "btn small", onclick: () => useBoard(r) }, "Use this port") : null));
    }
    if (boards.length === 1 && draft.config.comPort.toLowerCase() !== boards[0].port.toLowerCase()) useBoard(boards[0]);
  } catch (e) {
    results.replaceChildren();
    toast(e.message, true);
  } finally {
    btn.disabled = false;
    btn.textContent = "Find my board";
  }
}

function useBoard(r) {
  draft.config.comPort = r.port;
  draft.config.baudRate = r.baudRate;
  ensureSliders(r.numSliders);
  renderAll();
  toast(`deej nuts will use ${r.port}. Save to apply the change.`);
}

async function loadPorts(announce) {
  try {
    const before = new Set(ports.map((p) => p.name));
    ports = await api("/api/ports");
    if (announce === true) {
      const added = ports.filter((p) => !before.has(p.name));
      if (before.size && added.length) toast(`${added.map((p) => p.name).join(", ")} connected`);
    }
    if (draft) renderPorts();
  } catch (e) {
    if (announce !== "quiet") toast(e.message, true);
  }
}

// ---------- board health ----------

let healthTimer = null;

async function pollHealth() {
  clearTimeout(healthTimer);
  if (page !== "connection" || document.hidden) return;
  try {
    const h = await api("/api/health");
    renderHealth(h);
  } catch (e) { /* the status pill already says so */ }
  healthTimer = setTimeout(pollHealth, 1000);
}

function renderHealth(h) {
  const total = h.goodLines + h.badLines;
  const garbled = total ? (100 * h.badLines / total) : 0;
  const up = h.connectedSeconds;
  const upText = !up ? "–" : up < 90 ? `${up} s` : up < 5400 ? `${Math.round(up / 60)} min` : `${(up / 3600).toFixed(1)} h`;

  const stat = (label, value, bad) => el("div", { class: "stat" + (bad ? " bad" : "") }, el("strong", {}, value), el("span", { class: "muted small" }, label));
  $("healthStats").replaceChildren(
    stat("updates per second", h.linesPerSecond ? h.linesPerSecond.toFixed(0) : "0", state.serial.connected && h.linesPerSecond < 5),
    stat("garbled lines", total ? `${garbled.toFixed(garbled < 1 ? 1 : 0)}%` : "–", garbled >= 5),
    stat("disconnects (1 h)", String(h.disconnectsHour), h.disconnectsHour >= 3),
    stat("connected for", upText));

  const warnings = h.warnings || [];
  $("healthSummary").textContent = state.serial.noBoard ? "" : !state.serial.connected ? "No board connected" : warnings.length ? "" : "Looks healthy";
  $("healthSummary").className = "small " + (warnings.length || !state.serial.connected ? "" : "good-text");
  $("healthWarnings").replaceChildren(...warnings.map((w) => el("div", { class: "warning" }, icon("alert"), el("span", {}, w))));

  const raw = h.raw || [];
  $("healthSliders").replaceChildren(...raw.map((r, i) => {
    const noise = (h.noise || [])[i] || 0;
    return el("div", { class: "health-slider" },
      el("span", { class: "name" }, sliderName(i)),
      healthFader(r / 1023),
      el("span", { class: "raw" }, String(r)),
      el("span", { class: "noise" + (noise >= 1.5 ? " bad" : "") }, `±${noise.toFixed(1)}%`));
  }));
  if (raw.length) $("healthSliders").prepend(el("div", { class: "health-slider head muted small" },
    el("span", {}, "Slider"), el("span", {}, "Raw position"), el("span", { class: "raw" }, "0–1023"), el("span", { class: "noise" }, "Jitter")));
}

// a read-only fader (same pill knob as the volume faders), always horizontal
function healthFader(v) {
  const f = fader("", { class: "fader flat", role: "img", "aria-label": `Raw position ${Math.round(v * 100)}%` });
  f.removeAttribute("id");
  setFader(f, v);
  return f;
}

// ---------- testing / virtual sliders ----------

const virtualTimers = {};

function renderVirtual() {
  const boardLive = state.serial.connected && state.serial.receiving && !state.serial.virtual;
  $("virtualBox").hidden = boardLive;
  if (boardLive) return;
  const box = $("virtualSliders");
  box.replaceChildren(...draft.config.sliders.map((_, idx) => {
    const pct = el("span", { class: "pct" }, Math.round((lastValues[idx] ?? 0) * 100) + "%");
    const f = draggableFader(fader(null), `Move ${sliderName(idx)}`, lastValues[idx] ?? 0, (v) => {
      pct.textContent = Math.round(v * 100) + "%";
      clearTimeout(virtualTimers[idx]);
      virtualTimers[idx] = setTimeout(() => api("/api/virtual", { method: "POST", body: JSON.stringify({ slider: idx, value: v }) }).catch((err) => toast(err.message, true)), 40);
    });
    return el("div", { class: "virtual-row" }, el("span", { class: "name", title: sliderName(idx) }, sliderName(idx)), f, pct);
  }));
}

async function quick(key, value) {
  try { await api("/api/quick", { method: "POST", body: JSON.stringify({ key, value }) }); return true; }
  catch (e) { toast(e.message, true); return false; }
}

// ---------- keyboard ----------

// ----- shortcut conflicts -----
// deej's shortcuts are global: while deej runs, a key combination it uses stops working everywhere
// else. so combinations that Windows uses are blocked, and likely clashes with apps get a warning

const MOD_ORDER = ["ctrl", "alt", "shift", "win"];

// shortcuts that Windows uses (keys in MOD_ORDER order)
const WINDOWS_SHORTCUTS = {
  "shift+win+s": "the Snipping Tool",
  "shift+win+m": "restoring minimized windows",
  "ctrl+win+d": "a new virtual desktop",
  "ctrl+win+f4": "closing a virtual desktop",
  "ctrl+win+c": "color filters",
  "ctrl+win+n": "Narrator settings",
  "ctrl+win+o": "the on-screen keyboard",
  "ctrl+win+q": "Quick Assist",
  "ctrl+win+s": "speech recognition",
  "ctrl+shift+win+b": "restarting the graphics driver",
  "alt+win+r": "Game Bar recording",
  "alt+win+g": "Game Bar recording",
  "alt+win+t": "Game Bar",
  "alt+win+b": "turning HDR on and off",
  "alt+win+k": "muting the microphone in calls",
  "alt+win+d": "the date and time",
  "alt+f4": "closing windows",
  "ctrl+alt+delete": "the security screen",
};

// Ctrl + Shift shortcuts that many apps use
const APP_SHORTCUTS = {
  t: "it opens a closed browser tab again",
  n: "it opens a private browser window",
  w: "it closes a browser window",
  q: "it closes Firefox",
  i: "it opens the browser developer tools",
  j: "it opens the browser console",
  c: "it inspects a web page",
  b: "it shows the browser bookmarks bar",
  v: "it pastes text without formatting",
  z: "it does an action again after undo",
  s: "it is Save as in many apps",
  p: "it opens the command palette in VS Code",
  m: "it mutes the microphone in Teams and Discord",
  d: "it deafens you in Discord",
  o: "it turns the camera on and off in Teams",
};

function canonicalCombo(mods, key) {
  return [...MOD_ORDER.filter((m) => mods.includes(m)), ...(key ? [key] : [])].join("+");
}

// returns null, { block, text } (Windows uses it, or it breaks typing) or { text } (a warning)
function shortcutIssue(mods, key) {
  const combo = canonicalCombo(mods, key);
  const pretty = prettyHotkey(combo);
  const set = canonicalCombo(mods, "");
  if (WINDOWS_SHORTCUTS[combo]) return { block: true, text: `Windows uses ${pretty} for ${WINDOWS_SHORTCUTS[combo]}.` };
  if (mods.includes("win") && /^[0-9]$/.test(key)) return { block: true, text: "Windows uses the Win key with number keys to open apps on the taskbar." };
  if (set === "win") return { block: true, text: "Windows uses most Win + key shortcuts." };
  if (mods.length === 1 && !/^f\d+$/.test(key)) {
    return { block: true, text: `Apps use ${prettyHotkey(set)} + one key a lot, for example Ctrl + C to copy. Add one more modifier key.` };
  }
  if (set === "ctrl+alt+shift+win") return { text: `Microsoft Office uses Ctrl + Alt + Shift + Win shortcuts. ${pretty} can open an Office app.` };
  if (mods.includes("win")) return { text: `Windows uses many Win key shortcuts. ${pretty} can stop working after a Windows update.` };
  if (set === "ctrl+alt" && /^[a-z0-9]$/.test(key)) {
    return { text: `On many keyboards, Ctrl + Alt is the AltGr key. ${pretty} can stop you from typing characters like @ or €.` };
  }
  if (set === "ctrl+shift" && APP_SHORTCUTS[key]) return { text: `In many apps, ${pretty}: ${APP_SHORTCUTS[key]}. deej nuts takes this shortcut while it runs.` };
  return null;
}

// the keys the keyboard sliders use now: [{ slider, key }]
function sliderKeyList(h) {
  const rows = 2;
  const cols = (state.sliderKeys || []).slice(0, Math.max(draft.config.sliders.length, 1));
  return cols.flatMap((c, slider) => c.slice(0, rows).map((key) => ({ slider, key })));
}

// the problems of a modifier set with the slider keys: { block: text|null, warnings: [text] }
function modifierIssues(mods, h) {
  let block = null;
  const warnings = [];
  for (const { key } of sliderKeyList(h)) {
    const issue = shortcutIssue(mods, key);
    if (!issue) continue;
    if (issue.block) block = block || issue.text;
    else if (!warnings.includes(issue.text)) warnings.push(issue.text);
  }
  return { block, warnings };
}

// only sets with little overlap that a user can work around
const MODIFIER_CHOICES = ["alt+shift", "ctrl+alt+shift", "ctrl+alt", "ctrl+shift"];

function warningBox(text, bad) {
  return el("div", { class: "warning" + (bad ? " bad" : "") }, icon("alert"), el("span", {}, text));
}

function renderKeyWarnings() {
  const h = draft.config.hotkeys;
  $("kbBoardNote").hidden = !live.connected;
  const boxes = [];
  if (h.keyboardSliders) {
    const { warnings } = modifierIssues(h.sliderModifiers.split("+"), h);
    const shown = warnings.slice(0, 4);
    boxes.push(...shown.map((w) => warningBox(w)));
    if (warnings.length > shown.length) boxes.push(warningBox(`${warnings.length - shown.length} more of these keys can clash with app shortcuts. Ctrl + Alt + Shift clashes the least.`));
  }
  const failed = (live.hotkeyFailures || []).map(prettyHotkey);
  if (failed.length && !isDirty()) {
    boxes.push(warningBox(`Windows did not accept ${failed.slice(0, 6).join(", ")}${failed.length > 6 ? " and more" : ""}. Another app possibly uses ${failed.length === 1 ? "it" : "them"}.`, true));
  }
  $("keyWarnings").replaceChildren(...boxes);

  const pauseIssue = h.pause ? shortcutIssue(h.pause.split("+").slice(0, -1), h.pause.split("+").pop()) : null;
  $("pauseWarnings").replaceChildren(...(pauseIssue && !pauseIssue.block ? [warningBox(pauseIssue.text)] : []));
}

function renderKeyboard() {
  const h = draft.config.hotkeys;
  h.sliderModifiers = h.sliderModifiers || "alt+shift";
  h.sliderStep = h.sliderStep || 5;

  $("pauseHotkey").value = prettyHotkey(h.pause);
  $("outputHotkey").value = prettyHotkey(h.switchOutput || "");
  $("micMuteHotkey").value = prettyHotkey(h.micMute || "");
  $("micCard").hidden = !(inputs.supported);
  $("micPushHotkey").value = prettyHotkey(h.micPush || "");
  $("addFocusedHotkey").value = prettyHotkey(h.addFocused || "");
  $("micPushModeRow").hidden = !h.micPush;
  mountDropdown("micPushMode", {
    label: "Mode of the push key", value: h.micPushMode || "talk",
    options: [
      { value: "talk", label: "Push to talk", hint: "Muted until you hold the key" },
      { value: "mute", label: "Push to mute", hint: "On until you hold the key" },
    ],
    onchange: (v) => { h.micPushMode = v; renderKeyboard(); changed(); },
  });
  const sliderCount = Math.max(draft.config.sliders.length, 1);
  if ((h.addFocusedSlider || 0) >= sliderCount) h.addFocusedSlider = 0;
  mountDropdown("addFocusedSlider", {
    label: "Slider that gets the app", value: String(h.addFocusedSlider || 0),
    options: Array.from({ length: sliderCount }, (_, i) => ({ value: String(i), label: sliderName(i) })),
    onchange: (v) => { h.addFocusedSlider = parseInt(v, 10); renderKeyboard(); changed(); },
  });
  $("nextModeHotkey").value = prettyHotkey(h.nextMode || "");
  $("previousModeHotkey").value = prettyHotkey(h.previousMode || "");
  renderOutputs();
  switchRow("keyboardSliders", h.keyboardSliders);

  mountDropdown("sliderModifiers", {
    label: "Modifier keys", value: h.sliderModifiers,
    options: (MODIFIER_CHOICES.includes(h.sliderModifiers) ? MODIFIER_CHOICES : [h.sliderModifiers, ...MODIFIER_CHOICES]).map((m) => {
      const { block, warnings } = modifierIssues(m.split("+"), h);
      const hint = m === "alt+shift" ? "Recommended"
        : block ? "Windows uses some of these keys"
        : warnings.length ? `Can clash with ${warnings.length} shortcut${warnings.length === 1 ? "" : "s"}` : "";
      return { value: m, label: prettyHotkey(m), hint };
    }),
    onchange: (v) => { h.sliderModifiers = v; renderKeyboard(); changed(); },
  });

  mountDropdown("sliderStart", {
    label: "When deej starts", value: h.sliderStart || "current",
    options: [
      { value: "current", label: "Use the current volume" },
      { value: "remember", label: "Use the last positions" },
      { value: "full", label: "Set apps to 100%" },
    ],
    onchange: (v) => { h.sliderStart = v; renderKeyboard(); changed(); },
  });
  mountDropdown("sliderStep", {
    label: "Step size", value: String(h.sliderStep),
    options: [1, 2, 5, 10].map((n) => ({ value: String(n), label: `${n}%`, hint: n === 5 ? "default" : "" })),
    onchange: (v) => { h.sliderStep = parseInt(v, 10); renderKeyboard(); changed(); },
  });

  const cols = (state.sliderKeys || []).slice(0, Math.max(draft.config.sliders.length, 1));
  const rows = [["Up", 0], ["Down", 1]];
  $("keyTable").replaceChildren(el("table", { class: h.keyboardSliders ? "" : "dim" },
    el("thead", {}, el("tr", {}, el("th", {}, prettyHotkey(h.sliderModifiers) + " +"), ...cols.map((_, i) => el("th", { title: sliderName(i) }, sliderName(i))))),
    el("tbody", {}, ...rows.map(([label, row]) => el("tr", {},
      el("th", {}, label), ...cols.map((c) => el("td", {}, el("kbd", {}, c[row].toUpperCase()))))))));
  if (state.platform !== "windows") {
    $("keyTable").append(el("p", { class: "muted small" }, "At this time, global shortcuts work only on Windows."));
  }
  renderKeyWarnings();
}

function prettyHotkey(s) {
  if (!s) return "";
  return s.split("+").map((p) => p.length === 1 ? p.toUpperCase() : p[0].toUpperCase() + p.slice(1)).join(" + ");
}

function captureHotkey(e, field = "pause") {
  e.preventDefault();
  if (e.key === "Escape") { e.target.blur(); return; }
  if (e.key === "Backspace" || e.key === "Delete") { draft.config.hotkeys[field] = ""; renderKeyboard(); changed(); return; }
  const mods = [];
  if (e.ctrlKey) mods.push("ctrl");
  if (e.altKey) mods.push("alt");
  if (e.shiftKey) mods.push("shift");
  if (e.metaKey) mods.push("win");
  let key = "";
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3).toLowerCase();
  else if (/^Digit[0-9]$/.test(e.code)) key = e.code.slice(5);
  else if (/^F([1-9]|1[0-9]|2[0-4])$/.test(e.code)) key = e.code.toLowerCase();
  else if (e.code === "Pause") key = "pause";
  else if (e.code === "Space") key = "space";
  if (!key) { e.target.value = prettyHotkey(mods.join("+")) + (mods.length ? " + ..." : ""); return; }
  if (!mods.length) { toast("Use one or more of Ctrl, Alt, Shift or Win with the key.", true); return; }

  const issue = shortcutIssue(mods, key);
  if (issue && issue.block) { toast(issue.text + " Select a different shortcut.", true); return; }
  const h = draft.config.hotkeys;
  const combo = canonicalCombo(mods, key);
  if (h.keyboardSliders && sliderKeyList(h).some((k) => canonicalCombo(h.sliderModifiers.split("+"), k.key) === combo)) {
    toast(`${prettyHotkey(combo)} is a keyboard slider key. Select a different shortcut.`, true);
    return;
  }
  const other = ["pause", "switchOutput", "micMute", "micPush", "addFocused", "nextMode", "previousMode"].filter((f) => f !== field).map((f) => h[f]).find((v) => v && v === combo);
  if (other) { toast(`${prettyHotkey(combo)} is already another shortcut. Select a different shortcut.`, true); return; }
  h[field] = combo;
  renderKeyboard();
  changed();
}

// ---------- sound output ----------

let outputs = { supported: false, current: "", devices: [] };

// microphones (Windows): the shortcut card and the "Microphone: <name>" slider targets
let inputs = { supported: false, muted: false, devices: [] };

async function loadInputs() {
  try { inputs = await api("/api/inputs"); } catch (e) { inputs = { supported: false, muted: false, devices: [] }; }
  if (draft) renderKeyboard();
}

async function loadOutputs() {
  try { outputs = await api("/api/outputs"); } catch (e) { outputs = { supported: false, current: "", devices: [] }; }
  $("outputCard").hidden = !outputs.supported;
  renderOutputs();
  renderModes();
}

function renderOutputs() {
  if (!outputs.supported || !draft) return;
  const chosen = draft.config.audioOutput.devices;
  const names = outputs.devices.map((d) => d.name);
  // a saved device that is not active now stays in the list, so Save does not drop it
  const all = [...names, ...chosen.filter((n) => !names.some((x) => x.toLowerCase() === n.toLowerCase()))];
  $("outputList").replaceChildren(...all.map((name) => {
    const box = el("input", { type: "checkbox" });
    box.checked = chosen.some((n) => n.toLowerCase() === name.toLowerCase());
    box.onchange = () => {
      const list = draft.config.audioOutput.devices.filter((n) => n.toLowerCase() !== name.toLowerCase());
      if (box.checked) list.push(name);
      draft.config.audioOutput.devices = list;
      changed();
    };
    const note = names.includes(name) ? "" : " (not active now)";
    return el("label", { class: "check" }, box, el("span", {}, name + note + (name === outputs.current ? " (in use)" : "")));
  }));
  renderAppOutputs();
}

// apps that play on a sound output of their own (audio_output.app_devices)
function renderAppOutputs() {
  const box = $("appOutputBox");
  box.hidden = !outputs.appSupported;
  if (!outputs.appSupported) return;
  const map = draft.config.audioOutput.appDevices;
  const names = outputs.devices.map((d) => d.name);
  $("appOutputList").replaceChildren(...Object.keys(map).sort().map((exe) => {
    const value = map[exe];
    const options = names.map((n) => ({ value: n, label: n }));
    // a saved name that matches no active device stays in the list, so Save does not drop it
    if (!names.some((n) => n.toLowerCase().includes(value.toLowerCase()))) options.unshift({ value, label: value + " (not active now)" });
    const current = (options.find((o) => o.value === value) || options.find((o) => o.value.toLowerCase().includes(value.toLowerCase())) || options[0]).value;
    return el("div", { class: "app-output-row" },
      el("span", { class: "app-output-name" }, friendlyApp(exe)),
      dropdown({ value: current, options, label: "Sound output for " + exe, onchange: (v) => { map[exe] = v; changed(); } }),
      el("button", { class: "btn icon ghost", title: "Remove this app", "aria-label": "Remove " + exe,
        onclick: () => { delete map[exe]; renderAppOutputs(); changed(); } }, icon("x")));
  }));
  $("appOutputNote").replaceChildren(...(outputs.appNote ? [warningBox(outputs.appNote)] : []));
}

function friendlyApp(exe) {
  const name = exe.replace(/\.exe$/i, "");
  return name ? name[0].toUpperCase() + name.slice(1) : exe;
}

function addAppOutput() {
  const fallback = outputs.current || (outputs.devices[0] && outputs.devices[0].name) || "";
  if (!fallback) { toast("No sound output is active.", true); return; }
  openPickerFor({
    title: "App for another sound output",
    list: () => Object.keys(draft.config.audioOutput.appDevices),
    pick: (name) => {
      const exe = name.toLowerCase();
      if (!draft.config.audioOutput.appDevices[exe]) draft.config.audioOutput.appDevices[exe] = fallback;
      renderAppOutputs();
    },
  });
}

// ---------- diagnostics ----------

async function copyDiagnostics() {
  try {
    const { text } = await api("/api/diagnostics");
    try {
      await navigator.clipboard.writeText(text);
    } catch (e) {
      const area = el("textarea", { style: "position:fixed;left:-9999px;top:0" });
      area.value = text;
      document.body.append(area);
      area.select();
      const ok = document.execCommand("copy");
      area.remove();
      if (!ok) throw new Error("The browser did not allow the copy.");
    }
    toast("Diagnostics copied. Paste them in your bug report.");
  } catch (e) {
    toast(e.message, true);
  }
}

// ---------- appearance ----------

function renderAppearance() {
  const a = draft.config.appearance;
  $("themes").replaceChildren(...THEMES.map((t) => el("button", {
    class: "theme-card", role: "radio", "aria-checked": String(a.theme === t.value),
    onclick: () => { a.theme = t.value; appearanceChanged(); },
  }, el("span", { class: `swatch sw-${t.value}` }, el("i"), el("i")), el("span", {}, t.label))));

  const isPreset = a.accent === "system" || ACCENTS.includes(a.accent.toLowerCase());
  $("accents").replaceChildren(
    el("button", { class: "accent-dot", role: "radio", style: `background:${a.accentResolved || ACCENTS[0]}`,
      "aria-checked": String(a.accent === "system"), "aria-label": "Windows color", title: "Use the accent color of Windows",
      onclick: () => { a.accent = "system"; appearanceChanged(); } }),
    ...ACCENTS.map((c) => el("button", { class: "accent-dot", role: "radio", style: `background:${c}`,
      "aria-checked": String(a.accent.toLowerCase() === c), "aria-label": c,
      onclick: () => { a.accent = c; appearanceChanged(); } })),
    el("label", { class: "accent-pick" + (isPreset ? "" : " on"), title: "Select a color" },
      el("input", { type: "color", class: "accent-custom", value: a.accent === "system" ? (a.accentResolved || ACCENTS[0]) : a.accent, "aria-label": "Custom accent color",
        oninput: (e) => { a.accent = e.target.value; applyAppearance(a); changed(); },
        onchange: () => appearanceChanged() }),
      el("span", { class: "small" }, "Custom")));

  $("scale").value = String(a.scale);
  paintRange($("scale"));
  $("scaleValue").textContent = a.scale + "%";

  for (const b of $("sliderLayout").querySelectorAll("button")) {
    b.setAttribute("aria-checked", String(b.dataset.value === (a.sliderLayout || "vertical")));
  }
  switchRow("touchMode", a.touch);
}

function appearanceChanged() {
  applyAppearance(draft.config.appearance);
  renderAppearance();
  changed();
}

// ---------- general ----------

function renderGeneral() {
  const c = draft.config;
  switchRow("autostart", draft.autostart);
  const choices = [[0, "Only when needed"], [5, "Every 5 seconds"], [10, "Every 10 seconds"], [30, "Every 30 seconds"], [60, "Every minute"]];
  if (!choices.some(([v]) => v === c.sessionRefreshInterval)) choices.push([c.sessionRefreshInterval, `Every ${c.sessionRefreshInterval} seconds`]);
  mountDropdown("sessionRefresh", {
    label: "Look for new apps", value: String(c.sessionRefreshInterval),
    options: choices.map(([v, label]) => ({ value: String(v), label })),
    onchange: (v) => { c.sessionRefreshInterval = parseInt(v, 10); renderGeneral(); changed(); },
  });
  switchRow("updateCheck", c.updateCheck);
  switchRow("notifications", c.notifications !== false);
  switchRow("splash", c.appearance.splash !== false);
  switchRow("startInTray", c.startInTray !== false);
  $("startInTray").disabled = !draft.autostart;
  $("startInTrayRow").style.opacity = draft.autostart ? "" : "0.5";
  $("splashDelayRow").hidden = c.appearance.splash === false;
  const delay = Number.isInteger(c.appearance.splashDelay) ? c.appearance.splashDelay : 2;
  mountDropdown("splashDelay", {
    label: "Wait before it shows", value: String(delay),
    options: Array.from({ length: 11 }, (_, i) => ({ value: String(i), label: i === 0 ? "At once" : i === 1 ? "1 second" : i + " seconds" })),
    onchange: (v) => { c.appearance.splashDelay = parseInt(v, 10); changed(); },
  });
  $("updateSource").textContent = state.updateRepo ? `New versions come from github.com/${state.updateRepo}.` : "";
  renderUpdate(state.update);
}

function renderUpdate(u) {
  $("currentVersion").textContent = state.versionTag || "a development build";
  const text = $("updateText");
  $("installUpdate").hidden = true;
  $("skipUpdate").hidden = true;
  if (!u || !u.checkedAt) { text.textContent = "deej nuts did not look for updates yet."; return; }
  if (u.error) { text.textContent = `deej nuts could not look for updates: ${u.error}.`; return; }
  if (u.available) {
    const page = u.pageUrl ? el("a", { href: u.pageUrl, rel: "noopener" }, "What's new") : "";
    if (u.skipped) {
      text.replaceChildren(`You skipped ${u.latest}. `, page);
      $("installUpdate").hidden = !u.canInstall;
      $("installUpdate").textContent = "Install anyway";
    } else {
      text.replaceChildren(`${u.latest} is available. `, page);
      $("installUpdate").hidden = !u.canInstall;
      $("installUpdate").textContent = `Update to ${u.latest}`;
      $("skipUpdate").hidden = false;
    }
    if (!u.canInstall && u.pageUrl) text.append(". Download it from the release page.");
    return;
  }
  text.textContent = `You have the latest version. Last check: ${new Date(u.checkedAt * 1000).toLocaleString()}.`;
}

async function skipUpdate() {
  try {
    state.update = await api("/api/update-skip", { method: "POST" });
    renderUpdate(state.update);
    toast(`deej nuts will not tell you about ${state.update.latest} again.`);
  } catch (e) { toast(e.message, true); }
}

// the window's X button, when changes are not saved (called from Go, see deejSetDirty)
let closeAsking = false;
function closeWindow() {
  if (window.deejCloseWindow) window.deejCloseWindow(); else window.close();
}
window.deejConfirmClose = async () => {
  if (closeAsking) return;
  if (!draft || !isDirty()) { closeWindow(); return; }
  closeAsking = true;
  try {
    const choice = await confirmDialog({
      title: "Unsaved changes",
      text: "You have changes that are not saved.",
      buttons: [{ label: "Cancel", value: "cancel", cls: "ghost" }, { label: "Do not save", value: "discard", cls: "danger" }, { label: "Save", value: "save", cls: "primary" }],
    });
    if (choice === "discard") closeWindow();
    else if (choice === "save" && await save()) closeWindow();
  } finally { closeAsking = false; }
};

async function checkUpdate() {
  const btn = $("checkUpdate");
  btn.disabled = true;
  btn.lastChild.textContent = "Looking…";
  try { state.update = await api("/api/update-check", { method: "POST" }); renderUpdate(state.update); }
  catch (e) { toast(e.message, true); }
  finally { btn.disabled = false; btn.lastChild.textContent = "Look now"; }
}

async function installUpdate() {
  const ok = await confirmDialog({
    title: "Install the update?",
    text: `Download and install ${state.update.latest}? deej nuts closes and starts again.`,
    buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Install", value: true }],
  });
  if (!ok) return;
  const btn = $("installUpdate");
  btn.disabled = true;
  btn.textContent = "Downloading…";
  try {
    await api("/api/update-install", { method: "POST" });
    toast("deej nuts installs the update and then starts again.");
  } catch (e) {
    toast(e.message, true);
    btn.disabled = false;
    renderUpdate(state.update);
  }
}

async function backup() {
  try {
    const r = await api("/api/backup", { method: "POST" });
    toast(`deej nuts saved ${r.path.replace(/^.*[\\/]/, "")} in your Downloads folder.`);
  } catch (e) { toast(e.message, true); }
}

async function importBackup(file) {
  if (!file) return;
  if (isDirty()) {
    const ok = await confirmDialog({
      title: "Replace your changes?",
      text: "You have changes that are not saved. The backup replaces them. Continue?",
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Continue", value: true, cls: "danger" }],
    });
    if (!ok) return;
  }
  try {
    const r = await api("/api/import", { method: "POST", body: await file.arrayBuffer(), headers: { "Content-Type": "application/octet-stream" } });
    toast(`Backup restored. deej nuts saved your old settings as ${r.safetyBackup.replace(/^.*[\\/]/, "")}.`);
    setTimeout(async () => { await loadState(); }, 800);
  } catch (e) { toast(e.message, true); }
}

async function importDeej(file) {
  if (!file) return;
  if (isDirty()) {
    const ok = await confirmDialog({
      title: "Replace your changes?",
      text: "You have changes that are not saved. The import replaces them. Continue?",
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Continue", value: true, cls: "danger" }],
    });
    if (!ok) return;
  }
  try {
    const r = await api("/api/import-deej", { method: "POST", body: await file.text(), headers: { "Content-Type": "text/plain" } });
    toast(`deej config imported: ${r.imported.join(", ")}. deej nuts saved a backup in your Downloads folder.`);
    setTimeout(async () => { await loadState(); }, 800);
  } catch (e) { toast(e.message, true); }
}

async function uninstall() {
  const ok = await confirmDialog({
    title: "Uninstall deej nuts?",
    text: "Uninstall deej nuts? The uninstaller asks if you want to keep your settings.",
    buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Uninstall", value: true, cls: "danger" }],
  });
  if (!ok) return;
  try { await api("/api/uninstall", { method: "POST" }); toast("The uninstaller starts…"); }
  catch (e) { toast(e.message, true); }
}

// ---------- status / pause ----------

function renderStatus() {
  renderSliderEdit();
  const s = state.serial;
  let [cls, text] = statusText(s);
  if (s.virtual && !s.connected) [cls, text] = ["ok", "Keyboard sliders (no board)"];
  // no board mode: nothing says that a board is missing
  if (s.noBoard) [cls, text] = (state.config.hotkeys && state.config.hotkeys.keyboardSliders) ? ["ok", "Keyboard sliders"] : ["", ""];
  if (live.testing) [cls, text] = ["wait", "Testing mode: the volume does not change"];
  else if (live.paused) [cls, text] = ["wait", "Paused"];
  $("status").className = "status " + cls;
  $("statusText").textContent = text;
  $("status").hidden = !text;
  const btn = $("pauseBtn");
  btn.replaceChildren(icon(live.paused ? "play" : "pause"), live.paused ? "Resume" : "Pause");
  btn.classList.toggle("primary", live.paused);
  switchRow("testing", live.testing);
}

// ---------- render all ----------

function renderAll() {
  renderModes();
  renderSliders();
  if (typeof renderIntegrations === "function") renderIntegrations();
  renderGlobalResponse();
  renderAutomations();
  renderPopup();
  renderConnection();
  renderVirtual();
  renderKeyboard();
  renderAppearance();
  renderGeneral();
  renderStatus();
  changed();
}

// ---------- picker ----------

// the list of targets the picker changes
function pickerList() { return pickerCtx ? pickerCtx.list() : draft.config.sliders[pickerSlider]; }

// opens the picker for a list that is not a slider (modes.js): ctx = { title, list(), pick?(name), groups }
function openPickerFor(ctx) {
  pickerCtx = ctx;
  pickerSlider = -1;
  $("pickerTitle").textContent = ctx.title;
  $("pickerSearch").value = "";
  showLayer($("picker"));
  renderPicker();
  loadProcesses(true);
  $("pickerSearch").focus();
  schedulePickerRefresh();
}

function openPicker(idx) {
  pickerCtx = null;
  pickerSlider = idx;
  $("pickerTitle").textContent = `Add to ${sliderName(idx)}`;
  $("pickerSearch").value = "";
  showLayer($("picker"));
  renderPicker();
  loadProcesses(true);
  $("pickerSearch").focus();
  schedulePickerRefresh();
}

function closePicker() {
  hideLayer($("picker"));
  const closed = pickerCtx;
  pickerSlider = -1;
  pickerCtx = null;
  clearInterval(pickerTimer);
  renderSliders();
  renderModes();
  changed();
  if (closed && closed.onClose) closed.onClose();
}

function schedulePickerRefresh() {
  clearInterval(pickerTimer);
  if ($("pickerAuto").checked) pickerTimer = setInterval(() => loadProcesses(false), 3000);
}

async function loadProcesses(rescan) {
  try {
    processes = await api("/api/processes" + (rescan ? "?rescan=1" : ""));
    if (!$("picker").hidden) renderPicker();
  } catch (e) { toast(e.message, true); }
}

function toggleTarget(name) {
  if (pickerCtx) {
    // the setup guide changes its own draft: it brings its own toggle
    if (pickerCtx.toggle) { pickerCtx.toggle(name); renderPicker(); return; }
    // one app for a limit: pick it and close. otherwise add it to or remove it from the list
    if (pickerCtx.pick) { pickerCtx.pick(name); closePicker(); return; }
    const list = pickerCtx.list();
    const at = list.findIndex((t) => sameTarget(t, name));
    if (at >= 0) list.splice(at, 1);
    else list.push(pickerCtx.groups ? name : name.toLowerCase());
    renderPicker();
    changed();
    return;
  }
  const cat = categoryOfTarget(name);
  if (cat) {
    setSliderCategory(pickerSlider, sliderCategory(pickerSlider) === cat ? "" : cat);
    renderPicker();
    return;
  }
  const list = draft.config.sliders[pickerSlider];
  const i = list.findIndex((t) => sameTarget(t, name));
  if (i >= 0) {
    list.splice(i, 1);
  } else {
    const other = sliderOf(name);
    if (other >= 0) {
      const ol = draft.config.sliders[other];
      ol.splice(ol.findIndex((t) => sameTarget(t, name)), 1);
    }
    list.push(name);
  }
  renderPicker();
  changed();
}

function option(name, label, hint, badge) {
  const on = pickerList().some((t) => sameTarget(t, name));
  const other = pickerCtx ? -1 : sliderOf(name);
  const elsewhere = pickerCtx && pickerCtx.where && !on ? pickerCtx.where(name) : "";
  const where = elsewhere || (!on && other >= 0 ? `on ${sliderName(other)}` : hint);
  return el("button", { class: "opt", "aria-pressed": String(on), onclick: () => toggleTarget(name), title: name },
    el("span", { class: "box" }, on ? icon("check") : ""),
    targetIcon(name) ? icon(targetIcon(name), "opt-icon") : null,
    el("span", { class: "name" }, label),
    badge ? el("span", { class: "badge" }, badge) : null,
    where ? el("span", { class: "hint" }, where) : null);
}

function categoryHint(p) {
  if (p.category) classified[p.name.toLowerCase()] = p.category;
  return p.category && CATEGORY_TEXT[p.category] ? CATEGORY_TEXT[p.category].one : "";
}

function normalizeExe(name) {
  name = name.replace(/^.*[\\/]/, "");
  if (state.platform === "windows" && !/\.exe$/i.test(name) && !name.includes(" ") && !name.startsWith("deej.")) name += ".exe";
  return name;
}

function renderPicker() {
  if (pickerSlider < 0 && !pickerCtx) return;
  const q = $("pickerSearch").value.trim().toLowerCase();
  const match = (s) => !q || s.toLowerCase().includes(q);
  const body = $("pickerBody");
  body.replaceChildren();

  const known = new Set([
    ...processes.map((p) => p.name.toLowerCase()),
    ...SPECIALS.map((s) => s.value),
    ...Object.keys(CATEGORY_TEXT).map((id) => "deej." + id),
    ...(state.audioDevices || []).map((d) => d.toLowerCase()),
    ...(typeof otherAppTargets === "function" ? otherAppTargets().map((t) => t.value.toLowerCase()) : []),
  ]);
  // apps only (mode apps and limits), or also groups and special targets (slider changes of a mode)
  const withGroups = !pickerCtx || pickerCtx.groups;
  const notRunning = pickerList().filter((t) => !known.has(t.toLowerCase()) && match(t));
  const playing = processes.filter((p) => p.hasAudio && match(p.name));
  const running = processes.filter((p) => !p.hasAudio && match(p.name));
  const specials = withGroups ? SPECIALS.filter((s) => match(s.label) || match(s.value)) : [];
  const devices = withGroups ? (state.audioDevices || []).filter(match) : [];
  const mics = withGroups ? inputs.devices.filter((d) => match(d.name) || match("microphone")) : [];
  const cats = withGroups ? Object.entries(CATEGORY_TEXT).filter(([id, t]) => match(t.all) || match(id)) : [];
  const group = (title) => body.append(el("div", { class: "group-title" }, title));
  const otherApps = withGroups && typeof otherAppTargets === "function" ? otherAppTargets().filter((t) => match(t.label) || match(t.value)) : [];

  if (notRunning.length) { group(pickerCtx ? "In the list" : "On this slider"); notRunning.forEach((t) => body.append(option(t, t, "not open"))); }
  if (playing.length) { group("Playing audio"); playing.forEach((p) => body.append(option(p.name, p.name, categoryHint(p), "audio"))); }
  if (cats.length) { group("Categories (new apps join automatically)"); cats.forEach(([id, t]) => body.append(option("deej." + id, t.all, ""))); }
  if (specials.length) { group("Special"); specials.forEach((s) => body.append(option(s.value, s.label, s.hint))); }
  if (running.length) { group("Other open apps"); running.forEach((p) => body.append(option(p.name, p.name, categoryHint(p)))); }
  if (mics.length) { group("Microphones"); mics.forEach((d) => body.append(option("mic:" + d.name.toLowerCase(), "Microphone: " + d.name, d.default ? "default" : ""))); }
  if (otherApps.length) { group("OBS and Voicemeeter"); otherApps.forEach((t) => body.append(option(t.value, t.label, t.hint || ""))); }
  if (devices.length) { group("Audio devices"); devices.forEach((d) => body.append(option(d, d, ""))); }

  if (q && !processes.some((p) => p.name.toLowerCase() === q) && !SPECIALS.some((s) => s.value === q)) {
    const name = normalizeExe($("pickerSearch").value.trim());
    group("Is the app not open now?");
    body.append(option(name, `Add "${name}"`, "push Enter"));
  } else if (!body.childElementCount) {
    body.append(el("p", { class: "empty" }, "No matches."));
  }
}

// ---------- load / save / poll ----------

async function loadState() {
  state = await api("/api/state");
  const c = state.config;
  c.sliderOptions = c.sliderOptions || {};
  c.appearance = { ...DEFAULT_APPEARANCE, ...(c.appearance || {}) };
  c.hotkeys = c.hotkeys || { pause: "", keyboardSliders: false };
  c.hotkeys.switchOutput = c.hotkeys.switchOutput || "";
  c.hotkeys.micMute = c.hotkeys.micMute || "";
  c.hotkeys.micPush = c.hotkeys.micPush || "";
  c.hotkeys.micPushMode = c.hotkeys.micPushMode || "talk";
  c.hotkeys.addFocused = c.hotkeys.addFocused || "";
  c.hotkeys.addFocusedSlider = c.hotkeys.addFocusedSlider || 0;
  c.hotkeys.nextMode = c.hotkeys.nextMode || "";
  c.hotkeys.previousMode = c.hotkeys.previousMode || "";
  c.audioOutput = c.audioOutput || { devices: [] };
  c.audioOutput.devices = c.audioOutput.devices || [];
  c.audioOutput.appDevices = c.audioOutput.appDevices || {};
  c.outputs = c.outputs || [];
  c.obs = { enabled: false, host: "127.0.0.1", port: 4455, password: "", ...(c.obs || {}) };
  c.modes = c.modes || [];
  for (const m of c.modes) { m.apps = m.apps || []; m.limits = m.limits || []; m.sliders = m.sliders || {}; }
  saved = { config: clone(c), autostart: state.autostart };
  draft = clone(saved);
  lastValues = state.serial.values || [];
  canUndo = !!state.canUndo;
  smoothingCustom = false;
  applyAppearance(c.appearance);

  $("version").textContent = state.versionTag || state.version || "";
  $("configDir").textContent = state.configDir || "";
  $("backupWhere").textContent = `Saves your settings as a .zip file in ${state.downloads || "Downloads"}.`;
  $("uninstallRow").hidden = !state.installed;
  loadOutputs();
  loadInputs();
  if (state.platform !== "windows") {
    $("autostartLabel").textContent = "Start deej nuts when you log in";
    $("followDeviceRow").hidden = true;
  }
  renderAll();
}

async function save() {
  const btn = $("save");
  btn.disabled = true;
  try {
    await api("/api/save", { method: "POST", body: JSON.stringify({ config: normalized(draft.config), autostart: draft.autostart }) });
    saved = clone(draft);
    toast("Saved. deej nuts uses your changes now.");
    showUndo(true);
    return true;
  } catch (e) {
    toast(e.message, true);
    return false;
  } finally {
    btn.disabled = false;
  }
}

// the Undo bar shows while a copy from before the last save exists (and nothing is unsaved)
let canUndo = false;

function showUndo(on) {
  canUndo = on;
  changed();
}

async function undoSave() {
  try {
    await api("/api/undo", { method: "POST" });
    showUndo(false);
    await loadState();
    toast("Undone. deej nuts uses your earlier settings again.");
  } catch (e) { toast(e.message, true); }
}

function revert() {
  draft = clone(saved);
  applyAppearance(draft.config.appearance);
  renderAll();
}

// the live poll runs only while the window is visible (the board is read 120 ms apart for smooth
// faders). liveTimer is the one pending timer, liveBusy is set while a request is in flight
let liveTimer = null;
let liveBusy = false;

function startLivePoll() {
  clearTimeout(liveTimer);
  if (!liveBusy) pollLive();
}

async function pollLive() {
  if (document.hidden || liveBusy) return;
  liveBusy = true;
  try {
    // the sound levels are read only while the sliders page is on screen
    const l = await api(page === "sliders" ? "/api/live?levels=1" : "/api/live");
    const before = JSON.stringify([live.pending, live.approved, live.ignored]);
    const failuresBefore = JSON.stringify(live.hotkeyFailures || []);
    const matchesBefore = JSON.stringify(live.categoryMatches);
    const modeBefore = JSON.stringify(live.mode || null);
    const wasVirtual = state.serial.connected && state.serial.receiving && !state.serial.virtual;
    live = { ...l, approved: l.approved || {}, ignored: l.ignored || {}, pending: l.pending || [], categoryMatches: l.categoryMatches || {} };
    state.serial = l;

    if (JSON.stringify([live.pending, live.approved, live.ignored]) !== before) { renderPending(); renderRemembered(); }
    if (JSON.stringify(live.categoryMatches) !== matchesBefore) paintMatches();
    if (JSON.stringify(live.mode || null) !== modeBefore) paintModeActive();
    if (JSON.stringify(live.hotkeyFailures || []) !== failuresBefore) { renderKeyWarnings(); renderModes(); }
    $("kbBoardNote").hidden = !live.connected;
    renderStatus();

    const values = l.values || [];
    if (values.length > draft.config.sliders.length) { ensureSliders(values.length); renderSliders(); renderVirtual(); }
    const isBoard = l.connected && l.receiving && !l.virtual;
    if (isBoard !== wasVirtual) renderVirtual();
    paintLevels(values);
    if (l.levels) l.levels.forEach((v, idx) => setLevel($(`level-${idx}`), v));
    lastValues = values;
  } catch (e) {
    $("status").className = "status bad";
    $("statusText").textContent = "deej nuts does not respond";
  }
  liveBusy = false;
  clearTimeout(liveTimer);
  if (!document.hidden) liveTimer = setTimeout(pollLive, 120);
}

let portsTimer = null;

function startPortsPoll(now) {
  clearInterval(portsTimer);
  if (document.hidden) return;
  if (now) loadPorts("quiet");
  portsTimer = setInterval(() => loadPorts("quiet"), 4000);
}

function stopPortsPoll() {
  clearInterval(portsTimer);
}

// ---------- side menu ----------
// wide window: the user's choice (saved as ui-state "navCollapsed"). narrow window (760px or less):
// collapsed to icons, and the user can still open it until the window changes size class

let navPref = false;
let navNarrowOpen = false;
const navNarrow = window.matchMedia("(max-width: 760px)");

function applyNav() {
  const collapsed = navNarrow.matches ? !navNarrowOpen : navPref;
  document.documentElement.classList.toggle("nav-collapsed", collapsed);
  const toggle = $("navToggle");
  const text = collapsed ? "Make the menu larger" : "Make the menu smaller";
  toggle.setAttribute("aria-expanded", String(!collapsed));
  toggle.setAttribute("aria-label", text);
  toggle.dataset.tip = text;
  toggle.removeAttribute("title");
  // tooltips with the label, only while the labels are hidden
  for (const b of document.querySelectorAll(".nav[data-page], .nav-toggle")) {
    const label = b === toggle ? text : b.querySelector(".nav-label").textContent;
    if (b === toggle) {
      if (collapsed) b.title = text; else b.removeAttribute("title");
    } else if (collapsed) {
      b.title = label;
    } else {
      b.removeAttribute("title");
      delete b.dataset.tip;
    }
  }
}

function wireNav() {
  $("navToggle").onclick = () => {
    if (navNarrow.matches) {
      navNarrowOpen = !navNarrowOpen;
    } else {
      navPref = !navPref;
      api("/api/ui-state", { method: "POST", body: JSON.stringify({ key: "navCollapsed", value: navPref }) }).catch(() => {});
    }
    applyNav();
  };
  navNarrow.addEventListener("change", () => { navNarrowOpen = false; applyNav(); });
  applyNav();
  api("/api/ui-state").then((st) => {
    navPref = !!(st && st.navCollapsed);
    applyNav();
  }).catch(() => {});
}

// ---------- sticky page title ----------
// .stuck shows the bottom border of the page title while it sits under the top bar

function updateStuck() {
  const top = $("topbar").offsetHeight;
  for (const p of document.querySelectorAll("section.page")) {
    const head = p.querySelector(".page-head");
    if (head) head.classList.toggle("stuck", !p.hidden && p.getBoundingClientRect().top < top - 0.5);
  }
}

// ---------- wiring ----------

function wire() {
  hydrateIcons();
  for (const b of document.querySelectorAll(".nav[data-page]")) b.onclick = () => showPage(b.dataset.page);
  wireNav();
  wireSlidersView();
  window.addEventListener("scroll", updateStuck, { passive: true });
  window.addEventListener("resize", updateStuck);

  const bindSwitch = (id, set) => { $(id).onchange = (e) => { set(e.target.checked); changed(); }; };
  const auto = (k) => (v) => { draft.config.automations[k] = v; };

  bindSwitch("invertSliders", (v) => { draft.config.invertSliders = v; renderSliders(); });

  bindSwitch("notifyNewApps", auto("notifyNewApps"));
  bindSwitch("suggestSimilar", (v) => { draft.config.automations.suggestSimilar = v; renderSliders(); });
  bindSwitch("matchNewApps", auto("matchNewApps"));
  bindSwitch("smoothVolume", (v) => { draft.config.automations.smoothVolume = v; renderAutomations(); });
  bindSwitch("rampPickup", auto("rampPickup"));
  bindSwitch("splash", (v) => { draft.config.appearance.splash = v; renderGeneral(); });
  bindSwitch("startInTray", (v) => { draft.config.startInTray = v; });
  bindSwitch("followDeviceChange", auto("followDeviceChange"));
  bindSwitch("volumeOverlay", auto("volumeOverlay"));
  $("previewOverlay").onclick = () => preview();
  $("overlaySpacing").addEventListener("input", (e) => {
    draft.config.automations.overlaySpacing = parseInt(e.target.value, 10) || 0;
    $("overlaySpacingValue").textContent = `${draft.config.automations.overlaySpacing} px`;
    changed();
  });
  $("overlaySpacing").addEventListener("change", () => preview());
  $("overlayOpacity").addEventListener("input", (e) => {
    draft.config.automations.overlayOpacity = parseInt(e.target.value, 10) || 100;
    $("overlayOpacityValue").textContent = `${draft.config.automations.overlayOpacity}%`;
    changed();
  });
  $("overlayOpacity").addEventListener("change", () => preview());
  $("overlaySeconds").addEventListener("input", (e) => {
    draft.config.automations.overlaySeconds = parseFloat(e.target.value) || 1.4;
    $("overlaySecondsValue").textContent = `${draft.config.automations.overlaySeconds} s`;
    changed();
  });
  $("overlaySeconds").addEventListener("change", () => preview());

  $("undoSave").onclick = undoSave;
  $("undoDismiss").onclick = () => showUndo(false);
  $("refreshPorts").onclick = () => loadPorts(true);
  $("detect").onclick = detect;
  bindSwitch("autoReconnect", (v) => { draft.config.autoReconnect = v; });
  $("noiseReduction").onclick = (e) => {
    const v = e.target.dataset && e.target.dataset.value;
    if (!v) return;
    draft.config.noiseReduction = v;
    smoothingCustom = true;
    renderConnection();
    changed();
  };

  // testing mode and pause act right away, they aren't saved
  $("testing").onchange = async (e) => {
    const on = e.target.checked;
    if (await quick("testing", on)) { live.testing = on; renderStatus(); toast(on ? "Testing mode is on. deej nuts does not change the volume." : "Testing mode is off."); }
  };
  $("pauseBtn").onclick = async () => {
    const next = !live.paused;
    if (await quick("paused", next)) { live.paused = next; renderStatus(); }
  };

  $("addAppOutput").onclick = addAppOutput;
  $("micMuteHotkey").onkeydown = (e) => captureHotkey(e, "micMute");
  $("micMuteHotkey").onfocus = (e) => { e.target.value = ""; e.target.placeholder = "Push the keys"; };
  $("micMuteHotkey").onblur = (e) => { e.target.placeholder = "Off"; renderKeyboard(); };
  $("clearMicMuteHotkey").onclick = () => { draft.config.hotkeys.micMute = ""; renderKeyboard(); changed(); };
  for (const [id, clearId, field] of [["micPushHotkey", "clearMicPushHotkey", "micPush"], ["addFocusedHotkey", "clearAddFocusedHotkey", "addFocused"]]) {
    $(id).onkeydown = (e) => captureHotkey(e, field);
    $(id).onfocus = (e) => { e.target.value = ""; e.target.placeholder = "Push the keys"; };
    $(id).onblur = (e) => { e.target.placeholder = "Off"; renderKeyboard(); };
    $(clearId).onclick = () => { draft.config.hotkeys[field] = ""; renderKeyboard(); changed(); };
  }
  $("outputHotkey").onkeydown = (e) => captureHotkey(e, "switchOutput");
  $("outputHotkey").onfocus = (e) => { e.target.value = ""; e.target.placeholder = "Push the keys"; };
  $("outputHotkey").onblur = (e) => { e.target.placeholder = "Off"; renderKeyboard(); };
  $("clearOutputHotkey").onclick = () => { draft.config.hotkeys.switchOutput = ""; renderKeyboard(); changed(); };
  for (const [field, id] of [["nextMode", "nextModeHotkey"], ["previousMode", "previousModeHotkey"]]) {
    $(id).onkeydown = (e) => captureHotkey(e, field);
    $(id).onfocus = (e) => { e.target.value = ""; e.target.placeholder = "Push the keys"; };
    $(id).onblur = (e) => { e.target.placeholder = "Off"; renderKeyboard(); };
  }
  $("clearNextModeHotkey").onclick = () => { draft.config.hotkeys.nextMode = ""; renderKeyboard(); changed(); };
  $("clearPreviousModeHotkey").onclick = () => { draft.config.hotkeys.previousMode = ""; renderKeyboard(); changed(); };
  $("copyDiagnostics").onclick = copyDiagnostics;
  $("pauseHotkey").onkeydown = captureHotkey;
  $("pauseHotkey").onfocus = (e) => { e.target.value = ""; e.target.placeholder = "Push the keys…"; };
  $("pauseHotkey").onblur = (e) => { e.target.placeholder = "Off"; renderKeyboard(); };
  $("clearHotkey").onclick = () => { draft.config.hotkeys.pause = ""; renderKeyboard(); changed(); };
  bindSwitch("keyboardSliders", (v) => { draft.config.hotkeys.keyboardSliders = v; renderKeyboard(); });
  bindSwitch("noBoard", (v) => { draft.config.noBoard = v; renderConnection(); renderSliders(); });
  $("useBoard").onclick = async () => {
    draft.config.noBoard = false;
    renderConnection();
    renderSliders();
    await save();
  };
  $("addSlider").onclick = () => {
    if ($("addSlider").disabled) return;
    draft.config.sliders.push([]); justAdded = draft.config.sliders.length - 1;
    renderSliders(); renderVirtual(); changed();
  };
  $("removeSlider").onclick = () => { if (draft.config.sliders.length > 1) removeSlider(); };

  $("sliderLayout").onclick = (e) => {
    const v = e.target.dataset && e.target.dataset.value;
    if (!v) return;
    draft.config.appearance.sliderLayout = v;
    appearanceChanged();
  };
  bindSwitch("touchMode", (v) => { draft.config.appearance.touch = v; applyAppearance(draft.config.appearance); });

  // the sidebar sticks below the top bar, whatever its height
  new ResizeObserver(() => {
    document.documentElement.style.setProperty("--topbar-h", $("topbar").offsetHeight + "px");
    updateStuck();
  }).observe($("topbar"));

  $("scale").oninput = (e) => { draft.config.appearance.scale = parseInt(e.target.value, 10); $("scaleValue").textContent = e.target.value + "%"; applyAppearance(draft.config.appearance); changed(); };
  $("scaleReset").onclick = () => { draft.config.appearance.scale = 100; appearanceChanged(); };

  $("autostart").onchange = (e) => { draft.autostart = e.target.checked; renderGeneral(); changed(); };
  $("rescan").onclick = async () => {
    try { await api("/api/rescan", { method: "POST" }); toast("deej nuts scanned the audio again."); }
    catch (e) { toast(e.message, true); }
  };
  $("backup").onclick = backup;
  $("importDeejFile").onchange = (e) => { importDeej(e.target.files && e.target.files[0]); e.target.value = ""; };
  $("importFile").onchange = (e) => { importBackup(e.target.files && e.target.files[0]); e.target.value = ""; };
  bindSwitch("updateCheck", (v) => { draft.config.updateCheck = v; });
  bindSwitch("notifications", (v) => { draft.config.notifications = v; });
  $("checkUpdate").onclick = checkUpdate;
  $("installUpdate").onclick = installUpdate;
  $("skipUpdate").onclick = skipUpdate;
  $("runSetup").onclick = () => window.deejSetup.open({ rerun: true });
  $("openLogs").onclick = () => api("/api/open-folder", { method: "POST", body: JSON.stringify({ folder: "logs" }) }).catch((e) => toast(e.message, true));
  $("openFolder").onclick = () => api("/api/open-folder", { method: "POST" }).catch((e) => toast(e.message, true));
  $("uninstall").onclick = uninstall;

  $("save").onclick = save;
  $("revert").onclick = revert;

  $("pickerClose").onclick = closePicker;
  $("pickerDone").onclick = closePicker;
  $("picker").onclick = (e) => { if (e.target === $("picker")) closePicker(); };
  $("pickerSearch").oninput = renderPicker;
  $("pickerSearch").onkeydown = (e) => {
    if (e.key !== "Enter") return;
    const raw = e.target.value.trim();
    if (!raw) return;
    const top = $("pickerBody").querySelector('.opt[aria-pressed="false"]');
    if (top) top.click();
    else {
      const name = normalizeExe(raw);
      if (!pickerList().some((t) => sameTarget(t, name))) toggleTarget(name);
    }
    e.target.value = "";
    renderPicker();
  };
  $("pickerAuto").onchange = schedulePickerRefresh;
  $("pickerRefresh").onclick = () => loadProcesses(true);
  $("pickerBrowse").onchange = (e) => {
    const file = e.target.files && e.target.files[0];
    if (file && !pickerList().some((t) => sameTarget(t, file.name))) toggleTarget(file.name);
    e.target.value = "";
  };

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && openDropdown) return;
    if (e.key === "Escape" && $("picker").classList.contains("open")) closePicker();
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); if (isDirty()) save(); }
  });
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      // a hidden or minimized window does no background work at all
      clearTimeout(liveTimer);
      clearTimeout(healthTimer);
      stopPortsPoll();
      clearInterval(pickerTimer);
      return;
    }
    startLivePoll();
    pollHealth();
    startPortsPoll(true);
    if ($("picker").classList.contains("open")) schedulePickerRefresh();
  });
  window.addEventListener("beforeunload", (e) => { if (draft && isDirty()) { e.preventDefault(); e.returnValue = ""; } });
}

// ---------- what is new (changelog.md, embedded) ----------
// "## 1.4.0 (date)" starts a version, "- text" is one change. every version starts closed

async function loadChangelog() {
  let text = "";
  try { text = await (await fetch("changelog.md")).text(); } catch (e) { return; }
  const versions = [];
  for (const line of text.split(/\r?\n/)) {
    const head = line.match(/^##\s+(.+)$/);
    if (head) { versions.push({ title: head[1].trim(), items: [] }); continue; }
    const item = line.match(/^-\s+(.+)$/);
    if (item && versions.length) versions[versions.length - 1].items.push(item[1].trim());
  }
  if (!versions.length) { $("whatsNew").hidden = true; return; }

  // every version is one button (the heading, with one chevron) and a list that opens under it
  const block = (v, n) => {
    const list = el("ul", { id: "cl-notes-" + n, hidden: true }, v.items.map((t) => el("li", {}, t)));
    const head = el("button", { class: "cl-head", type: "button", "aria-expanded": "false", "aria-controls": "cl-notes-" + n,
      onclick: () => {
        const open = list.hidden;
        list.hidden = !open;
        head.setAttribute("aria-expanded", String(open));
        if (open) enter(list, "-0.3rem");
      } }, el("span", {}, "Version " + v.title), icon("chevron"));
    return el("div", { class: "cl-version" }, head, list);
  };
  $("changelog").replaceChildren(...versions.map(block));
}

(async function start() {
  wire();
  try {
    await Promise.all([loadState(), loadPorts(false), loadMonitors()]);
    loadChangelog();
    renderPorts();
    $("loading").hidden = true;
    $("status").onclick = () => showPage("connection");
    const OLD_PAGES = { automations: "apps" }; // old links keep working
    const hash = location.hash.slice(1);
    const wanted = OLD_PAGES[hash] || hash;
    showPage(document.querySelector(`section.page[data-page="${wanted}"]`) ? wanted : "sliders");
    startLivePoll();
    startPortsPoll(false);
    // the first start: the setup guide opens over the settings
    if (!state.setupDone) window.deejSetup.open({ rerun: false });
  } catch (e) {
    $("loading").textContent = "Cannot load the settings: " + e.message;
  }
})();
