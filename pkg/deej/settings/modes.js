"use strict";

// the Modes page. A mode is a named set of changes on top of the normal setup (the built-in mode
// "Default"). The modes are in draft.config.modes and are saved with the normal Save button.
// Which mode is active is runtime state (live.mode), not part of the config.

let modeTemplates = [];
let modeTemplatesAsked = false;
let templatesOpen = false;
const MAX_MODES = 40;

async function loadModeTemplates() {
  try { modeTemplates = (await api("/api/modes")).templates || []; }
  catch (e) { toast(e.message, true); }
}

function activeModeName() {
  return (live && live.mode && live.mode.active) || "Default";
}

function uniqueModeName(base) {
  const taken = new Set(["default", ...draft.config.modes.map((m) => (m.name || "").toLowerCase())]);
  if (!taken.has(base.toLowerCase())) return base;
  for (let n = 2; ; n++) if (!taken.has(`${base} ${n}`.toLowerCase())) return `${base} ${n}`;
}

// ---------- shortcut ----------

function captureModeHotkey(e, m, input) {
  e.preventDefault();
  if (e.key === "Escape") { input.blur(); return; }
  if (e.key === "Backspace" || e.key === "Delete") { m.hotkey = ""; input.blur(); changed(); renderModes(); return; }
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
  if (!key) { input.value = prettyHotkey(mods.join("+")) + (mods.length ? " + ..." : ""); return; }
  if (!mods.length) { toast("Use one or more of Ctrl, Alt, Shift or Win with the key.", true); return; }

  const issue = shortcutIssue(mods, key);
  if (issue && issue.block) { toast(issue.text + " Select a different shortcut.", true); return; }
  const h = draft.config.hotkeys;
  const combo = canonicalCombo(mods, key);
  if (h.keyboardSliders && sliderKeyList(h).some((k) => canonicalCombo(h.sliderModifiers.split("+"), k.key) === combo)) {
    toast(`${prettyHotkey(combo)} is a keyboard slider key. Select a different shortcut.`, true);
    return;
  }
  const others = [[h.pause, "the pause shortcut"], [h.switchOutput, "the sound output shortcut"], [h.nextMode, "the next mode shortcut"], [h.previousMode, "the previous mode shortcut"],
    ...draft.config.modes.filter((o) => o !== m).map((o) => [o.hotkey, `the shortcut of the mode ${o.name || "without a name"}`])];
  const taken = others.find(([k]) => k && k === combo);
  if (taken) { toast(`${prettyHotkey(combo)} is already ${taken[1]}. Select a different shortcut.`, true); return; }

  m.hotkey = combo;
  input.blur();
  changed();
  renderModes();
}

// ---------- cards ----------

function defaultModeCard() {
  return el("div", { class: "card mode-card", "data-mode": "Default" },
    el("div", { class: "mode-head" }, el("h3", {}, "Default"), el("span", { class: "badge", hidden: true }, "Active")),
    el("p", { class: "muted small" }, "Your normal slider setup. Other modes change it."));
}

function limitOptions(current) {
  const cur = (current || "").toLowerCase();
  const opts = [];
  if (cur && !cur.startsWith("deej.") && cur !== "system" && cur !== "master") opts.push({ value: cur, label: prettyAppName(cur), icon: "tune" });
  for (const [id, t] of Object.entries(CATEGORY_TEXT)) opts.push({ value: "deej." + id, label: t.all, icon: t.icon });
  opts.push({ value: "system", label: "System sounds", icon: "bell" },
    { value: "master", label: "Master volume", icon: "speaker" },
    { value: "__pick", label: "Choose an app", icon: "plus" });
  return opts;
}

function limitRow(m, limit) {
  const setTarget = (target) => {
    target = target.toLowerCase();
    if (m.limits.some((l) => l !== limit && l.target === target)) { toast("This mode has a limit for that already.", true); renderModes(); return; }
    limit.target = target;
    renderModes();
    changed();
  };
  const pct = el("span", { class: "pct" }, `${limit.max}%`);
  const range = el("input", {
    type: "range", min: "0", max: "100", step: "1", value: String(limit.max), "aria-label": "Highest volume",
    oninput: (e) => { limit.max = parseInt(e.target.value, 10); pct.textContent = `${limit.max}%`; changed(); },
  });
  const row = el("div", { class: "limit-row" },
    dropdown({
      label: "Limit for", value: limit.target, options: limitOptions(limit.target),
      onchange: (v) => {
        if (v !== "__pick") { setTarget(v); return; }
        openPickerFor({ title: "Limit for an app", list: () => (limit.target && !limit.target.startsWith("deej.") ? [limit.target] : []), pick: setTarget });
      },
    }),
    range, pct,
    el("button", { class: "btn icon ghost", title: "Remove this limit", "aria-label": "Remove this limit",
      onclick: () => { m.limits.splice(m.limits.indexOf(limit), 1); renderModes(); changed(); } }, icon("x")));
  paintRange(range);
  return row;
}

function addLimit(m) {
  const used = new Set(m.limits.map((l) => l.target));
  const target = ["deej.music", "system", "deej.games", "deej.browsers", "deej.voice", "master"].find((t) => !used.has(t));
  if (!target) { toast("This mode has all the limits that you can add. Change one of them.", true); return; }
  m.limits.push({ target, max: 30 });
  renderModes();
  changed();
}

function outputRow(m) {
  const names = outputs.devices.map((d) => d.name);
  const options = [{ value: "", label: "Do not change" }, ...names.map((n) => ({ value: n, label: n }))];
  if (m.output && !names.some((n) => n.toLowerCase() === m.output.toLowerCase())) options.push({ value: m.output, label: m.output, hint: "not active now" });
  return el("div", { class: "setting" },
    el("div", { class: "text" }, el("strong", {}, "Sound output"),
      el("span", { class: "muted small block" }, "Windows plays sound on this device while the mode is on. When the mode ends, it goes back.")),
    el("div", { class: "grow" }, dropdown({
      label: "Sound output of this mode", value: m.output || "", options,
      onchange: (v) => { m.output = v; renderModes(); changed(); },
    })));
}

function sliderChangeRow(m, idx) {
  const key = String(idx);
  const cur = m.sliders[key];
  const row = el("div", { class: "mode-slider-row" },
    el("strong", {}, sliderName(idx)),
    dropdown({
      label: `${sliderName(idx)} in this mode`, value: cur ? "change" : "keep",
      options: [{ value: "keep", label: "Same as Default" }, { value: "change", label: "Change" }],
      onchange: (v) => {
        if (v === "keep") delete m.sliders[key];
        else m.sliders[key] = { targets: draft.config.sliders[idx].filter((t) => !isModeSliderTarget(t)), name: "" };
        renderModes();
        changed();
      },
    }));
  if (!cur) return row;

  row.append(
    el("input", {
      type: "text", class: "slider-name", value: cur.name || "", placeholder: sliderName(idx), maxlength: "32",
      "aria-label": `Name of ${sliderName(idx)} in this mode`, oninput: (e) => { cur.name = e.target.value.trim(); changed(); },
    }),
    el("div", { class: "chips" },
      ...cur.targets.map((t) => appTile(t, () => { cur.targets.splice(cur.targets.indexOf(t), 1); renderModes(); changed(); })),
      el("button", { class: "app-tile add-tile", title: "Add an app", "aria-label": "Add an app",
        onclick: () => openPickerFor({ title: `${sliderName(idx)} in ${m.name || "this mode"}`, list: () => cur.targets, groups: true }) }, icon("plus"))));
  return row;
}

function moveMode(i, by) {
  const list = draft.config.modes;
  const j = i + by;
  if (j < 0 || j >= list.length) return;
  [list[i], list[j]] = [list[j], list[i]];
  renderModes();
  renderSliders();
  changed();
}

async function deleteMode(i) {
  const m = draft.config.modes[i];
  const ok = await confirmDialog({
    title: "Delete this mode?",
    text: `The mode ${m.name || "without a name"} goes away when you save.`,
    buttons: [{ label: "Cancel", value: false }, { label: "Delete", value: true, cls: "danger" }],
  });
  if (!ok) return;
  draft.config.modes.splice(i, 1);
  renderModes();
  renderSliders();
  changed();
}

function modeCard(m, i) {
  const n = draft.config.modes.length;
  const card = el("div", { class: "card mode-card", "data-mode": m.name });

  const hk = el("input", { type: "text", class: "hotkey", readonly: true, placeholder: "Off", value: prettyHotkey(m.hotkey || ""), "aria-label": `Shortcut for ${m.name || "this mode"}` });
  hk.onkeydown = (e) => captureModeHotkey(e, m, hk);
  hk.onfocus = () => { hk.value = ""; hk.placeholder = "Push the keys"; };
  hk.onblur = () => { hk.placeholder = "Off"; hk.value = prettyHotkey(m.hotkey || ""); };
  const failed = m.hotkey && (live.hotkeyFailures || []).includes(m.hotkey);

  const parts = [
    el("div", { class: "mode-head" },
      el("input", {
        type: "text", class: "mode-name", value: m.name, maxlength: "32", placeholder: "Mode name", "aria-label": `Name of mode ${i + 1}`,
        oninput: (e) => { m.name = e.target.value; card.dataset.mode = m.name; changed(); paintModeActive(); },
      }),
      el("span", { class: "badge", hidden: true }, "Active"),
      el("div", { class: "actions" },
        el("button", { class: "btn icon ghost", title: "Move up (earlier on the mode slider)", "aria-label": "Move this mode up", disabled: i === 0, onclick: () => moveMode(i, -1) }, icon("up")),
        el("button", { class: "btn icon ghost", title: "Move down (later on the mode slider)", "aria-label": "Move this mode down", disabled: i === n - 1, onclick: () => moveMode(i, 1) }, icon("down")),
        el("button", { class: "btn icon danger", title: "Delete this mode", "aria-label": "Delete this mode", onclick: () => deleteMode(i) }, icon("trash")))),

    el("div", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, "Shortcut"),
        el("span", { class: "muted small block" }, "Click the box, then push the keys.")),
      el("div", { class: "row", style: "flex-wrap:nowrap" }, hk,
        el("button", { class: "btn small ghost", onclick: () => { m.hotkey = ""; renderModes(); changed(); } }, "Clear"))),
    failed ? warningBox("Windows did not accept this shortcut. Another app may use it.", true) : null,

    el("div", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, "Switch on when these apps are in focus"),
        el("span", { class: "muted small block" }, "The mode stays on when you go to other apps. It ends when none of these apps run.")),
      el("div", { class: "grow" }, el("div", { class: "chips" },
        ...m.apps.map((t) => appTile(t, () => { m.apps.splice(m.apps.indexOf(t), 1); renderModes(); changed(); })),
        el("button", { class: "app-tile add-tile", title: "Add an app", "aria-label": "Add an app",
          onclick: () => openPickerFor({ title: `Apps for ${m.name || "this mode"}`, list: () => m.apps }) }, icon("plus"))))),

    el("div", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, "Volume limits"),
        el("span", { class: "muted small block" }, "An app cannot be louder than its limit, also when it is not on a slider.")),
      el("div", { class: "grow" },
        ...m.limits.map((l) => limitRow(m, l)),
        el("div", {}, el("button", { class: "btn small", onclick: () => addLimit(m) }, icon("plus"), "Add a limit")))),

    outputs.supported ? outputRow(m) : null,

    el("div", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, "Slider changes"),
        el("span", { class: "muted small block" }, "Change what a slider controls while this mode is on.")),
      el("div", { class: "grow" },
        ...draft.config.sliders.map((targets, idx) => (targets.some(isModeSliderTarget) ? null : sliderChangeRow(m, idx)))
          .filter(Boolean))),
  ];
  card.append(...parts.filter(Boolean));
  return card;
}

// ---------- page ----------

function renderTemplates() {
  const box = $("modeTemplates");
  box.hidden = !templatesOpen;
  box.replaceChildren(...modeTemplates.map((t) => el("button", { class: "mode-template", type: "button", onclick: () => addModeFrom(t) },
    el("strong", {}, t.id === "blank" ? "Blank" : t.name), el("span", {}, t.description))));
}

function addModeFrom(t) {
  if (draft.config.modes.length >= MAX_MODES) { toast(`There can be at most ${MAX_MODES} modes.`, true); return; }
  draft.config.modes.push({
    name: uniqueModeName(t.name), hotkey: "", apps: [], output: "",
    limits: clone(t.limits || []), sliders: {},
  });
  templatesOpen = false;
  renderModes();
  renderSliders();
  changed();
  const last = $("modesList").lastElementChild;
  if (last) {
    last.scrollIntoView({ block: "nearest" });
    const name = last.querySelector(".mode-name");
    if (name) { name.focus(); name.select(); }
  }
}

function renderModes() {
  if (!draft || !$("modesList")) return;
  if (!modeTemplatesAsked) { modeTemplatesAsked = true; loadModeTemplates().then(renderTemplates); }
  $("modesList").replaceChildren(defaultModeCard(), ...draft.config.modes.map(modeCard));
  $("addMode").disabled = draft.config.modes.length >= MAX_MODES;
  renderTemplates();
  paintModeActive();
}

// Share of the fader (top to bottom, sum 1) that selects each step. Same math as the app:
// the top and bottom steps are shorter by the "ends" setting.
function modeZoneShares(zones, endsPercent) {
  if (zones <= 1) return [1];
  const edge = Math.min(Math.max(endsPercent, 0), 35) / 100;
  const e = Math.min(edge, 0.8 / zones);
  const mid = (1 / zones) / (1 - 2 * e);
  const end = (1 / zones - e) / (1 - 2 * e);
  return Array.from({ length: zones }, (_, i) => (i === 0 || i === zones - 1 ? end : mid));
}

// marks the active mode on the cards and in the zone lists of the mode selector slider
function paintModeActive() {
  if (!draft) return;
  const active = activeModeName().toLowerCase();
  const names = ["Default", ...draft.config.modes.map((m) => m.name || "No name")];
  // the fader runs from the top (Default) down in a vertical layout; in a horizontal one the left
  // end is the last mode, so the names are reversed
  if (document.documentElement.dataset.layout === "horizontal") names.reverse();
  const horizontal = document.documentElement.dataset.layout === "horizontal";
  const shares = modeZoneShares(names.length, draft.config.modeSliderEnds ?? 15);
  if (horizontal) shares.reverse();
  for (const box of document.querySelectorAll(".mode-zones")) {
    box.replaceChildren(...names.map((name, i) => el("span", {
      class: "mode-zone" + (name.toLowerCase() === active ? " active" : ""),
      style: `flex-grow: ${shares[i]}`,
    }, name)));
    // thin lines on the fader at the step borders
    const fd = box.closest(".slider") && box.closest(".slider").querySelector(".fader");
    if (!fd) continue;
    for (const t of fd.querySelectorAll(".fader-tick")) t.remove();
    const knob = fd.querySelector(".fader-knob");
    let sum = 0;
    for (let i = 0; i < shares.length - 1; i++) {
      sum += shares[i];
      // from the top (vertical) or from the left (horizontal)
      const t = el("span", { class: "fader-tick", style: `--f: ${sum}` });
      fd.insertBefore(t, knob);
    }
  }
  for (const card of document.querySelectorAll("#modesList .mode-card")) {
    const on = (card.dataset.mode || "").toLowerCase() === active;
    card.classList.toggle("active", on);
    const badge = card.querySelector(".mode-head .badge");
    if (badge) badge.hidden = !on;
  }
}

$("addMode").onclick = async () => {
  if (!modeTemplates.length) await loadModeTemplates();
  templatesOpen = !templatesOpen;
  renderTemplates();
};
