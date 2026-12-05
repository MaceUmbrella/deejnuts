"use strict";

const token = new URLSearchParams(location.search).get("token") || "";

const SPECIALS = [
  { value: "master", label: "Master volume", hint: "your default speakers" },
  { value: "mic", label: "Microphone", hint: "default recording device" },
  { value: "system", label: "System sounds", hint: "Windows only" },
  { value: "deej.current", label: "Current app", hint: "whatever window is focused" },
  { value: "deej.unmapped", label: "Everything else", hint: "apps not on any slider" },
];
const SPECIAL_LABELS = Object.fromEntries(SPECIALS.map((s) => [s.value, s.label]));

// slider categories: a "deej.<id>" target makes the slider follow every app of that kind
const CATEGORY_TEXT = {
  games: { all: "All games", one: "game", icon: "🎮" },
  music: { all: "All music players", one: "music app", icon: "🎵" },
  voice: { all: "All voice chat apps", one: "voice chat app", icon: "🎧" },
  browsers: { all: "All browsers", one: "browser", icon: "🌐" },
};
for (const [id, t] of Object.entries(CATEGORY_TEXT)) SPECIAL_LABELS["deej." + id] = `${t.icon} ${t.all}`;

let categoryMatches = {};   // category -> running apps it controls right now
let pending = [];           // new apps waiting for a yes (automation "ask")
let choices = { approved: {}, ignored: {} };
let classified = {};        // app name (lowercase) -> category, from the server

let state = null;      // last state from the server
let saved = null;      // config + autostart as last saved, for dirty checks
let draft = null;      // what the user is editing
let processes = [];
let ports = [];
let pickerSlider = -1;
let pickerTimer = null;
let lastValues = [];
let classifyPending = false;
let moveTimers = {};

const $ = (id) => document.getElementById(id);

// ---------- api ----------

async function api(path, options = {}) {
  const res = await fetch(path, {
    ...options,
    headers: { "X-Deej-Token": token, "Content-Type": "application/json", ...(options.headers || {}) },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `Request failed (${res.status})`);
  return body;
}

// ---------- helpers ----------

function clone(v) { return JSON.parse(JSON.stringify(v)); }

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") node.className = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else if (v === true) node.setAttribute(k, "");
    else if (v !== false && v != null) node.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c != null) node.append(c instanceof Node ? c : document.createTextNode(c));
  }
  return node;
}

function toast(message, isError = false) {
  const t = $("toast");
  t.textContent = message;
  t.className = "toast" + (isError ? " error" : "");
  t.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => (t.hidden = true), isError ? 6000 : 2600);
}

function sameTarget(a, b) { return a.toLowerCase() === b.toLowerCase(); }

function targetLabel(t) {
  return SPECIAL_LABELS[t.toLowerCase()] || t;
}

function sliderCount() {
  const live = (state && state.serial.values) ? state.serial.values.length : 0;
  return Math.max(draft.config.sliders.length, live, 1);
}

function ensureSliders(n) {
  while (draft.config.sliders.length < n) draft.config.sliders.push([]);
}

function sliderOf(target) {
  return draft.config.sliders.findIndex((list) => list.some((t) => sameTarget(t, target)));
}

function categoryOfTarget(t) {
  const lower = t.toLowerCase();
  return lower.startsWith("deej.") && CATEGORY_TEXT[lower.slice(5)] ? lower.slice(5) : "";
}

function sliderCategory(idx) {
  for (const t of draft.config.sliders[idx]) {
    const c = categoryOfTarget(t);
    if (c) return c;
  }
  return "";
}

function categorySlider(category) {
  return draft.config.sliders.findIndex((list) => list.some((t) => categoryOfTarget(t) === category));
}

function setSliderCategory(idx, category) {
  // a category belongs to one slider, and a slider follows one category
  draft.config.sliders.forEach((list, i) => {
    for (let k = list.length - 1; k >= 0; k--) {
      const c = categoryOfTarget(list[k]);
      if (c && (i === idx || c === category)) list.splice(k, 1);
    }
  });
  if (category) draft.config.sliders[idx].unshift("deej." + category);
  renderSliders();
  renderAutomations();
  changed();
}

// ask the server what kind of app each named target is, for the pairing suggestions
async function classifyTargets() {
  const names = [...new Set(draft.config.sliders.flat().filter((t) => !t.toLowerCase().startsWith("deej.")
    && !SPECIAL_LABELS[t.toLowerCase()] && !(t.toLowerCase() in classified)))];
  if (!names.length || classifyPending) return;
  classifyPending = true;
  try {
    const result = await api("/api/classify", { method: "POST", body: JSON.stringify(names) });
    for (const [k, v] of Object.entries(result)) classified[k.toLowerCase()] = v;
    renderSliders();
  } catch (e) { /* suggestions are optional */ }
  finally { classifyPending = false; }
}

// "spotify.exe is a music app, pair other music players with this slider?"
function suggestionFor(idx) {
  if (!draft.config.automations.suggestSimilar || sliderCategory(idx)) return null;
  for (const t of draft.config.sliders[idx]) {
    const c = classified[t.toLowerCase()];
    if (c && CATEGORY_TEXT[c] && categorySlider(c) < 0) return { target: t, category: c };
  }
  return null;
}

function isDirty() {
  const trim = (cfg) => {
    const c = clone(cfg);
    while (c.sliders.length && c.sliders[c.sliders.length - 1].length === 0) c.sliders.pop();
    return c;
  };
  return JSON.stringify({ c: trim(draft.config), a: draft.autostart }) !==
         JSON.stringify({ c: trim(saved.config), a: saved.autostart });
}

function changed() {
  $("saveBar").hidden = !isDirty();
}

// ---------- rendering ----------

function renderSliders() {
  ensureSliders(sliderCount());
  const wrap = $("sliders");
  wrap.replaceChildren();

  draft.config.sliders.forEach((targets, idx) => {
    // the mode dropdown already shows a category target, so it gets no chip
    const shown = targets.filter((t) => !categoryOfTarget(t));
    const chips = shown.length
      ? shown.map((t) => el("span", { class: "chip" + (SPECIAL_LABELS[t.toLowerCase()] ? " special" : ""), title: t },
          el("span", {}, targetLabel(t)),
          el("button", { "aria-label": `Remove ${t}`, onclick: () => { targets.splice(targets.indexOf(t), 1); renderSliders(); changed(); } }, "✕")))
      : sliderCategory(idx) ? [] : [el("span", { class: "empty" }, "Nothing assigned")];

    const category = sliderCategory(idx);
    const mode = el("select", { class: "mode", "aria-label": `What Slider ${idx + 1} controls`,
      onchange: (e) => setSliderCategory(idx, e.target.value) },
      el("option", { value: "" }, "Apps I pick"),
      ...Object.entries(CATEGORY_TEXT).map(([id, t]) => {
        const other = categorySlider(id);
        const note = other >= 0 && other !== idx ? ` (on Slider ${other + 1})` : "";
        return el("option", { value: id }, `${t.icon} ${t.all}${note}`);
      }));
    mode.value = category;

    const suggestion = suggestionFor(idx);

    wrap.append(el("div", { class: "slider", id: `slider-${idx}` },
      el("div", { class: "slider-head" },
        el("strong", {}, `Slider ${idx + 1}`),
        el("span", { class: "idx", title: "Index used in config.yaml" }, `#${idx}`)),
      el("div", { class: "level-row" },
        el("div", { class: "level" }, el("div", { id: `level-${idx}` })),
        el("span", { class: "pct", id: `pct-${idx}` }, "–")),
      mode,
      chips.length ? el("div", { class: "chips" }, chips) : null,
      category ? el("div", { class: "matches small muted", id: `matches-${idx}` }) : null,
      el("div", { class: "spacer" }),
      suggestion ? el("div", { class: "suggest small" },
        el("span", {}, `${suggestion.target} is a ${CATEGORY_TEXT[suggestion.category].one}. Pair other ${CATEGORY_TEXT[suggestion.category].all.replace("All ", "")} with this slider too?`),
        el("button", { class: "btn", onclick: () => setSliderCategory(idx, suggestion.category) }, `Yes, follow ${CATEGORY_TEXT[suggestion.category].all.toLowerCase()}`)) : null,
      el("button", { class: "btn ghost add-target", onclick: () => openPicker(idx) }, "+ Add app")));
  });

  paintMatches();
  classifyTargets();

  $("removeSlider").disabled = draft.config.sliders.length <= 1;
  paintLevels(lastValues);
}

function paintLevels(values) {
  values = values || [];
  draft.config.sliders.forEach((_, idx) => {
    const bar = $(`level-${idx}`);
    const pct = $(`pct-${idx}`);
    if (!bar) return;
    let v = values[idx];
    if (v == null) { bar.style.width = "0"; pct.textContent = "–"; return; }
    if (draft.config.invertSliders) v = 1 - v;
    const p = Math.round(v * 100);
    bar.style.width = p + "%";
    pct.textContent = p + "%";

    // highlight the card whose slider is being moved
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
    const apps = categoryMatches[category] || [];
    const mode = draft.config.automations.modes[category] || "auto";
    const join = {
      auto: "New ones join this slider when they start.",
      ask: "deej asks before adding new ones.",
      off: "New ones aren't added.",
    }[mode];

    if (!apps.length) {
      box.replaceChildren(`No ${CATEGORY_TEXT[category].one} on this slider right now. ${join}`);
      return;
    }

    box.replaceChildren(el("span", {}, "Controlling now:"),
      el("div", { class: "chips" }, apps.map((a) => el("span", { class: "chip", title: a },
        el("span", {}, a),
        el("button", {
          "aria-label": `Keep ${a} off this slider`,
          title: `Not a ${CATEGORY_TEXT[category].one}? Keep it off this slider`,
          onclick: () => choose(a, category, "ignore"),
        }, "✕")))));
  });
}

async function choose(app, category, action) {
  try {
    await api("/api/choice", { method: "POST", body: JSON.stringify({ app, category, action }) });
    const done = {
      add: `Added ${app}.`,
      ignore: `${app} will stay off that slider.`,
      reset: `Forgot your choice for ${app}.`,
    }[action];
    toast(done);
  } catch (e) {
    toast(e.message, true);
  }
}

// the "GeForce style" prompt: new apps found while a category is set to "Ask me"
function renderPending() {
  const box = $("pending");
  const items = pending.filter((p) => !(p.app in choices.approved) && !(p.app in choices.ignored));
  box.hidden = !items.length;
  box.replaceChildren(...items.map((p) => {
    const t = CATEGORY_TEXT[p.category];
    return el("div", { class: "pending-item" },
      el("span", {}, `${t.icon} New ${t.one} found: `, el("strong", {}, p.app), `. Add it to Slider ${p.slider + 1}?`),
      el("div", { class: "actions" },
        el("button", { class: "btn ghost", onclick: () => choose(p.app, p.category, "ignore") }, "Not this one"),
        el("button", { class: "btn primary", onclick: () => choose(p.app, p.category, "add") }, "Add to slider")));
  }));
}

function renderAutomations() {
  const a = draft.config.automations;

  $("automationRows").replaceChildren(...Object.entries(CATEGORY_TEXT).map(([id, t]) => {
    const slider = categorySlider(id);
    const current = a.modes[id] || "auto";

    const seg = el("div", { class: "segmented", role: "radiogroup", "aria-label": `New ${t.one}s` },
      ...["auto", "ask", "off"].map((mode) => el("button", {
        role: "radio",
        "aria-checked": String(current === mode),
        onclick: () => { a.modes[id] = mode; renderAutomations(); paintMatches(); changed(); },
      }, MODE_TEXT[mode])));

    const where = slider >= 0
      ? `Slider ${slider + 1} follows ${t.all.toLowerCase()}.`
      : `No slider follows ${t.all.toLowerCase()} yet. Pick it in a slider's dropdown.`;

    return el("div", { class: "automation-row" },
      el("span", {}, el("strong", {}, `${t.icon} New ${t.one}s`), el("span", { class: "muted small block" }, where)),
      seg);
  }));

  $("notifyNewApps").checked = a.notifyNewApps;
  $("suggestSimilar").checked = a.suggestSimilar;
  $("matchNewApps").checked = a.matchNewApps;
  $("smoothVolume").checked = a.smoothVolume;
  $("volumeOverlay").checked = a.volumeOverlay;
  renderRemembered();
}

function renderRemembered() {
  const list = (map, label, title) => {
    const names = Object.keys(map).sort();
    if (!names.length) return null;
    return el("div", {},
      el("span", { class: "muted small" }, label),
      el("div", { class: "chips" }, names.map((n) => el("span", { class: "chip", title },
        el("span", {}, `${CATEGORY_TEXT[map[n]] ? CATEGORY_TEXT[map[n]].icon + " " : ""}${n}`),
        el("button", { "aria-label": `Forget your choice for ${n}`, onclick: () => choose(n, map[n], "reset") }, "✕")))));
  };

  $("remembered").replaceChildren(...[
    list(choices.approved, "Apps you added:", "Remove to forget this choice"),
    list(choices.ignored, "Apps you keep off category sliders:", "Remove to let it join again"),
  ].filter(Boolean));
}


function renderStatus(serial) {
  const box = $("status");
  const text = $("statusText");
  box.className = "status";

  if (serial.paused) {
    box.classList.add("wait");
    text.textContent = "Looking for your board…";
  } else if (serial.connected && serial.receiving) {
    box.classList.add("ok");
    const n = serial.values ? serial.values.length : 0;
    text.textContent = `Connected on ${serial.port} · ${n} slider${n === 1 ? "" : "s"}`;
  } else if (serial.connected) {
    box.classList.add("wait");
    text.textContent = `Connected on ${serial.port}, waiting for data`;
  } else if (serial.reconnecting) {
    box.classList.add("wait");
    text.textContent = serial.configuredPort.toLowerCase() === "auto"
      ? "Waiting for your board…" : `Waiting for ${serial.configuredPort}…`;
  } else {
    box.classList.add("bad");
    text.textContent = "Not connected";
  }
}

function renderPorts() {
  const sel = $("comPort");
  const current = draft.config.comPort;
  sel.replaceChildren(el("option", { value: "auto" }, "Automatic (find the board at startup)"));

  const names = new Set();
  for (const p of ports) {
    names.add(p.name.toLowerCase());
    const desc = p.product ? ` – ${p.product}` : "";
    sel.append(el("option", { value: p.name }, `${p.name}${desc}${p.likely ? "  ★" : ""}`));
  }
  if (current && current.toLowerCase() !== "auto" && !names.has(current.toLowerCase())) {
    const active = state && state.serial.connected && state.serial.port.toLowerCase() === current.toLowerCase();
    sel.append(el("option", { value: current }, active ? current : `${current} (not plugged in)`));
  }

  sel.value = current && current.toLowerCase() === "auto" ? "auto" : current;
}

function renderGeneral() {
  const c = draft.config;
  $("baudRate").value = String(c.baudRate);
  if ($("baudRate").value !== String(c.baudRate)) {
    $("baudRate").append(el("option", {}, String(c.baudRate)));
    $("baudRate").value = String(c.baudRate);
  }
  $("autostart").checked = draft.autostart;
  $("autoReconnect").checked = c.autoReconnect;
  $("invertSliders").checked = c.invertSliders;

  const refresh = $("sessionRefresh");
  refresh.value = String(c.sessionRefreshInterval);
  if (refresh.value !== String(c.sessionRefreshInterval)) {
    refresh.append(el("option", { value: c.sessionRefreshInterval }, `Every ${c.sessionRefreshInterval} s`));
    refresh.value = String(c.sessionRefreshInterval);
  }

  for (const b of $("noiseReduction").querySelectorAll("button")) {
    b.setAttribute("aria-checked", String(b.dataset.value === c.noiseReduction));
  }
}

function renderAll() {
  renderSliders();
  renderAutomations();
  renderPorts();
  renderGeneral();
  changed();
}

// ---------- picker ----------

function openPicker(idx) {
  pickerSlider = idx;
  $("pickerTitle").textContent = `Add to Slider ${idx + 1}`;
  $("pickerSearch").value = "";
  $("picker").hidden = false;
  renderPicker();
  loadProcesses(true);
  $("pickerSearch").focus();
  schedulePickerRefresh();
}

function closePicker() {
  $("picker").hidden = true;
  pickerSlider = -1;
  clearInterval(pickerTimer);
  renderSliders();
  changed();
}

function schedulePickerRefresh() {
  clearInterval(pickerTimer);
  if ($("pickerAuto").checked) pickerTimer = setInterval(() => loadProcesses(false), 3000);
}

async function loadProcesses(rescan) {
  try {
    processes = await api("/api/processes" + (rescan ? "?rescan=1" : ""));
    if (!$("picker").hidden) renderPicker();
  } catch (e) {
    toast(e.message, true);
  }
}

function toggleTarget(name) {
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
    // a target only makes sense on one slider, so move it here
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
  const on = draft.config.sliders[pickerSlider].some((t) => sameTarget(t, name));
  const other = sliderOf(name);
  const where = !on && other >= 0 ? `on Slider ${other + 1}` : hint;
  return el("button", { class: "opt", "aria-pressed": String(on), onclick: () => toggleTarget(name), title: name },
    el("span", { class: "box" }, on ? "✓" : ""),
    el("span", { class: "name" }, label),
    badge ? el("span", { class: "badge" }, badge) : null,
    where ? el("span", { class: "hint" }, where) : null);
}

function renderPicker() {
  if (pickerSlider < 0) return;
  const q = $("pickerSearch").value.trim().toLowerCase();
  const match = (s) => !q || s.toLowerCase().includes(q);
  const body = $("pickerBody");
  body.replaceChildren();

  // things already on this slider that aren't in any list below (closed apps, typed names)
  const known = new Set([
    ...processes.map((p) => p.name.toLowerCase()),
    ...SPECIALS.map((s) => s.value),
    ...Object.keys(CATEGORY_TEXT).map((id) => "deej." + id),
    ...(state.audioDevices || []),
  ]);
  const assignedElsewhere = draft.config.sliders[pickerSlider].filter((t) => !known.has(t.toLowerCase()) && match(t));

  const playing = processes.filter((p) => p.hasAudio && match(p.name));
  const running = processes.filter((p) => !p.hasAudio && match(p.name));
  const specials = SPECIALS.filter((s) => match(s.label) || match(s.value));
  const devices = (state.audioDevices || []).filter(match);

  if (assignedElsewhere.length) {
    body.append(el("div", { class: "group-title" }, "On this slider"));
    assignedElsewhere.forEach((t) => body.append(option(t, t, "not running")));
  }
  const cats = Object.entries(CATEGORY_TEXT).filter(([id, t]) => match(t.all) || match(id));
  if (cats.length) {
    body.append(el("div", { class: "group-title" }, "Categories (new apps join automatically)"));
    cats.forEach(([id, t]) => body.append(option("deej." + id, `${t.icon} ${t.all}`, "")));
  }
  if (specials.length) {
    body.append(el("div", { class: "group-title" }, "Special"));
    specials.forEach((s) => body.append(option(s.value, s.label, s.hint)));
  }
  if (playing.length) {
    body.append(el("div", { class: "group-title" }, "Playing audio"));
    playing.forEach((p) => body.append(option(p.name, p.name, categoryHint(p), "audio")));
  }
  if (running.length) {
    body.append(el("div", { class: "group-title" }, "Running apps"));
    running.forEach((p) => body.append(option(p.name, p.name, categoryHint(p))));
  }
  if (devices.length) {
    body.append(el("div", { class: "group-title" }, "Audio devices"));
    devices.forEach((d) => body.append(option(d, d, "")));
  }

  if (q && !processes.some((p) => p.name.toLowerCase() === q) && !SPECIALS.some((s) => s.value === q)) {
    const name = normalizeExe($("pickerSearch").value.trim());
    body.append(el("div", { class: "group-title" }, "Not running right now?"));
    body.append(option(name, `Add "${name}"`, "press Enter"));
  } else if (!body.childElementCount) {
    body.append(el("p", { class: "empty" }, "No matches."));
  }
}

function categoryHint(p) {
  if (p.category) classified[p.name.toLowerCase()] = p.category;
  return p.category && CATEGORY_TEXT[p.category] ? `${CATEGORY_TEXT[p.category].icon} ${CATEGORY_TEXT[p.category].one}` : "";
}

function normalizeExe(name) {
  name = name.replace(/^.*[\\/]/, "");
  if (state.platform === "windows" && !/\.exe$/i.test(name) && !name.includes(" ") && !name.startsWith("deej.")) {
    name += ".exe";
  }
  return name;
}

// ---------- detection ----------

async function detect() {
  const btn = $("detect");
  const results = $("detectResults");
  btn.disabled = true;
  btn.textContent = "Looking…";
  results.replaceChildren(el("p", { class: "muted small" }, "Listening on every port. This takes a few seconds."));

  try {
    const found = await api("/api/detect", { method: "POST" });
    results.replaceChildren();
    const boards = found.filter((r) => r.isDeej);

    if (!boards.length) {
      results.append(el("p", { class: "muted small" },
        found.length ? "No port is sending slider data. Check the cable, and that the deej sketch is uploaded to the board."
                     : "No serial ports found. Plug the board in and try again."));
    }

    for (const r of found) {
      const label = r.isDeej
        ? `${r.port}: deej board, ${r.numSliders} slider${r.numSliders === 1 ? "" : "s"} at ${r.baudRate} baud`
        : `${r.port}: ${r.error ? r.error : "no slider data"}`;
      results.append(el("div", { class: "result" + (r.isDeej ? " found" : "") },
        el("span", {}, label),
        r.isDeej ? el("button", { class: "btn", onclick: () => useBoard(r) }, "Use this port") : null));
    }

    // one board and nothing chosen yet: just take it
    if (boards.length === 1 && draft.config.comPort.toLowerCase() !== boards[0].port.toLowerCase()) {
      useBoard(boards[0]);
    }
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
  toast(`Using ${r.port}. Save to apply.`);
}

// ---------- load / save ----------

const MODE_TEXT = { auto: "Automatically", ask: "Ask me", off: "Off" };

async function loadState() {
  state = await api("/api/state");
  if (!state.config.automations || !state.config.automations.modes) {
    state.config.automations = { modes: {}, notifyNewApps: true, suggestSimilar: true,
      matchNewApps: true, smoothVolume: true, volumeOverlay: true };
  }
  saved = { config: clone(state.config), autostart: state.autostart };
  draft = clone(saved);
  lastValues = state.serial.values || [];

  $("version").textContent = state.version || "";
  $("configDir").textContent = state.configDir || "";
  if (state.platform !== "windows") {
    $("autostartLabel").textContent = "Start deej on login";
  }

  renderStatus(state.serial);
  renderAll();
}

async function loadPorts(announce) {
  try {
    const before = new Set(ports.map((p) => p.name));
    ports = await api("/api/ports");
    if (announce) {
      const added = ports.filter((p) => !before.has(p.name));
      if (before.size && added.length) toast(`${added.map((p) => p.name).join(", ")} plugged in`);
    }
    if (draft) renderPorts();
  } catch (e) {
    if (announce !== "quiet") toast(e.message, true);
  }
}

async function save() {
  const btn = $("save");
  btn.disabled = true;
  try {
    const cfg = clone(draft.config);
    await api("/api/save", { method: "POST", body: JSON.stringify({ config: cfg, autostart: draft.autostart }) });
    saved = clone(draft);
    changed();
    toast("Saved. deej applied your changes.");
  } catch (e) {
    toast(e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function pollLive() {
  try {
    const serial = await api("/api/live");
    state.serial = serial;
    const nextChoices = { approved: serial.approved || {}, ignored: serial.ignored || {} };
    if (JSON.stringify(nextChoices) !== JSON.stringify(choices) || JSON.stringify(serial.pending || []) !== JSON.stringify(pending)) {
      choices = nextChoices;
      pending = serial.pending || [];
      renderPending();
      renderRemembered();
    }
    const matches = JSON.stringify(serial.categoryMatches || {});
    if (matches !== JSON.stringify(categoryMatches)) {
      categoryMatches = serial.categoryMatches || {};
      paintMatches();
    }
    renderStatus(serial);

    const values = serial.values || [];
    if (values.length > draft.config.sliders.length) {
      ensureSliders(values.length);
      renderSliders();
    }
    paintLevels(values);
    lastValues = values;
  } catch (e) {
    $("status").className = "status bad";
    $("statusText").textContent = "deej isn't responding";
  }
  setTimeout(pollLive, 120);
}

// ---------- wiring ----------

function wire() {
  $("addSlider").onclick = () => { draft.config.sliders.push([]); renderSliders(); changed(); };
  $("removeSlider").onclick = () => {
    const last = draft.config.sliders[draft.config.sliders.length - 1];
    if (last.length && !confirm(`Slider ${draft.config.sliders.length} has apps on it. Remove it anyway?`)) return;
    draft.config.sliders.pop();
    renderSliders();
    changed();
  };

  $("comPort").onchange = (e) => { draft.config.comPort = e.target.value; changed(); };
  $("baudRate").onchange = (e) => { draft.config.baudRate = parseInt(e.target.value, 10); changed(); };
  $("refreshPorts").onclick = () => loadPorts(true);
  $("detect").onclick = detect;

  $("autostart").onchange = (e) => { draft.autostart = e.target.checked; changed(); };
  $("autoReconnect").onchange = (e) => { draft.config.autoReconnect = e.target.checked; changed(); };
  $("invertSliders").onchange = (e) => { draft.config.invertSliders = e.target.checked; paintLevels(lastValues); changed(); };
  $("sessionRefresh").onchange = (e) => { draft.config.sessionRefreshInterval = parseInt(e.target.value, 10); changed(); };
  $("noiseReduction").onclick = (e) => {
    const v = e.target.dataset && e.target.dataset.value;
    if (!v) return;
    draft.config.noiseReduction = v;
    renderGeneral();
    changed();
  };
  $("rescan").onclick = async () => {
    try { await api("/api/rescan", { method: "POST" }); toast("Audio sessions re-scanned."); }
    catch (e) { toast(e.message, true); }
  };

  $("notifyNewApps").onchange = (e) => { draft.config.automations.notifyNewApps = e.target.checked; changed(); };
  $("suggestSimilar").onchange = (e) => { draft.config.automations.suggestSimilar = e.target.checked; renderSliders(); changed(); };
  for (const id of ["matchNewApps", "smoothVolume", "volumeOverlay"]) {
    $(id).onchange = (e) => { draft.config.automations[id] = e.target.checked; changed(); };
  }

  $("save").onclick = save;
  $("revert").onclick = () => { draft = clone(saved); renderAll(); };

  $("pickerClose").onclick = closePicker;
  $("pickerDone").onclick = closePicker;
  $("picker").onclick = (e) => { if (e.target === $("picker")) closePicker(); };
  $("pickerSearch").oninput = renderPicker;
  $("pickerSearch").onkeydown = (e) => {
    if (e.key === "Enter") {
      const raw = e.target.value.trim();
      if (!raw) return;
      // Enter adds the top match, or the typed name when nothing matches
      const top = $("pickerBody").querySelector('.opt[aria-pressed="false"]');
      if (top) {
        top.click();
      } else {
        const name = normalizeExe(raw);
        if (!draft.config.sliders[pickerSlider].some((t) => sameTarget(t, name))) toggleTarget(name);
      }
      e.target.value = "";
      renderPicker();
    }
  };
  $("pickerAuto").onchange = schedulePickerRefresh;
  $("pickerRefresh").onclick = () => loadProcesses(true);
  $("pickerBrowse").onchange = (e) => {
    // deej matches by process name, so the file name is all we need
    const file = e.target.files && e.target.files[0];
    if (file && !draft.config.sliders[pickerSlider].some((t) => sameTarget(t, file.name))) toggleTarget(file.name);
    e.target.value = "";
  };

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !$("picker").hidden) closePicker();
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); if (isDirty()) save(); }
  });

  window.addEventListener("beforeunload", (e) => { if (draft && isDirty()) { e.preventDefault(); e.returnValue = ""; } });
}

(async function start() {
  wire();
  try {
    await Promise.all([loadState(), loadPorts(false)]);
    renderPorts();
    $("loading").hidden = true;
    $("app").hidden = false;
    pollLive();
    setInterval(() => loadPorts("quiet"), 4000);
  } catch (e) {
    $("loading").textContent = "Couldn't load settings: " + e.message;
  }
})();
