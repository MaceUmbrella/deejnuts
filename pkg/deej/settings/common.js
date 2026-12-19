"use strict";

// shared by the settings window and the quick settings popup

const token = new URLSearchParams(location.search).get("token") || "";

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    ...options,
    headers: { "X-Deej-Token": token, "Content-Type": "application/json", ...(options.headers || {}) },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `Request failed (${res.status})`);
  return body;
}

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") node.className = v;
    else if (k === "style") node.style.cssText = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else if (v === true) node.setAttribute(k, "");
    else if (v !== false && v != null) node.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c != null && c !== false) node.append(c instanceof Node ? c : document.createTextNode(c));
  }
  return node;
}

function clone(v) { return JSON.parse(JSON.stringify(v)); }

// toasts slide in and out with a CSS transition, so a new message during the slide-out turns it around
function toast(message, isError = false) {
  let t = $("toast");
  if (!t) {
    t = el("div", { id: "toast", class: "toast", role: "status", "aria-live": "polite" });
    document.body.append(t);
  }
  t.textContent = message;
  t.classList.toggle("error", isError);
  requestAnimationFrame(() => t.classList.add("show"));
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => t.classList.remove("show"), isError ? 6000 : 2600);
}

// ---------- motion ----------
// every animation starts from what's on screen now and can be replaced at any time, so a new
// action never waits for (or jumps over) a running one

const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
const EASE = "cubic-bezier(.2, .8, .2, 1)";

// animates el to the keyframe `to`, starting from its current look. a running animation with the
// same key is replaced. with `clear`, the inline styles are removed at the end (for animations that
// end at the element's normal look)
function motion(el, from, to, { duration = 220, easing = EASE, key = "main", clear = true } = {}) {
  el._motion = el._motion || {};
  const running = el._motion[key];
  if (running) {
    // start from where the running animation is right now
    const now = getComputedStyle(el);
    from = Object.fromEntries(Object.keys(to).map((p) => [p, now[p]]));
    running.cancel();
  }
  if (reducedMotion.matches || duration <= 0) {
    if (!clear) Object.assign(el.style, to);
    delete el._motion[key];
    return Promise.resolve();
  }
  const anim = el.animate([from, to], { duration, easing, fill: "forwards" });
  el._motion[key] = anim;
  return anim.finished.then(() => {
    if (el._motion[key] !== anim) return;
    delete el._motion[key];
    if (!clear) Object.assign(el.style, to);
    anim.cancel();
  }, () => {});
}

// a short rise-and-fade for things that just appeared
function enter(el, distance = "0.5rem") {
  return motion(el, { opacity: 0, transform: `translateY(${distance})` }, { opacity: 1, transform: "none" }, { duration: 240 });
}

// shows a [hidden] overlay with an .open class transition; hiding waits for the transition, unless
// it's opened again first. html.lock keeps the page from scrolling under it
function showLayer(layer) {
  clearTimeout(layer._hideTimer);
  layer.hidden = false;
  document.documentElement.classList.add("lock");
  layer.getBoundingClientRect(); // start the transition from the closed look
  layer.classList.add("open");
}

function hideLayer(layer) {
  layer.classList.remove("open");
  clearTimeout(layer._hideTimer);
  layer._hideTimer = setTimeout(() => {
    if (layer.classList.contains("open")) return;
    layer.hidden = true;
    if (!document.querySelector(".modal-backdrop.open") && !openDropdown) document.documentElement.classList.remove("lock");
  }, reducedMotion.matches ? 0 : 320);
}

// ---------- app tiles ----------
// an app on a slider: its icon (from /api/app-icon), with the name as a tooltip. specials and apps
// with no icon show their name, which wraps (never cut off with an ellipsis)

function appIconURL(name) {
  return `/api/app-icon?token=${encodeURIComponent(token)}&name=${encodeURIComponent(name)}`;
}

function prettyAppName(t) {
  return targetLabel(t).replace(/\.exe$/i, "");
}

// onRemove: null for no remove button. removeTitle: tooltip of the remove button
function appTile(t, onRemove, removeTitle) {
  const special = !!SPECIAL_LABELS[t.toLowerCase()];
  const label = prettyAppName(t);
  const remove = onRemove ? el("button", { class: "tile-x", "aria-label": `Remove ${label}`, title: removeTitle || `Remove ${label}`, onclick: onRemove }, icon("x")) : null;

  // built-in targets (Master volume, Microphone, …) are tiles with their own icon
  if (special && targetIcon(t)) {
    const tile = el("span", { class: "app-tile special", title: label, role: "img", "aria-label": label }, icon(targetIcon(t)));
    if (remove) tile.append(remove);
    return tile;
  }

  if (special || !/\.exe$/i.test(t)) {
    return el("span", { class: "chip" + (special ? " special" : ""), title: t },
      targetIcon(t) ? icon(targetIcon(t)) : null, el("span", {}, label), remove);
  }

  const tile = el("span", { class: "app-tile", title: label, role: "img", "aria-label": label });
  const img = el("img", { src: appIconURL(t), alt: "", draggable: "false" });
  // no icon: a rounded square with the first letter, in a color from the name
  img.onerror = () => {
    const base = t.replace(/\.exe$/i, "");
    let hash = 0;
    for (const ch of base.toLowerCase()) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
    tile.classList.add("letter");
    tile.style.setProperty("--hue", String(hash % 360));
    const letter = el("span", { class: "tile-letter", "aria-hidden": "true" }, (base.match(/[a-z0-9]/i) || ["?"])[0].toUpperCase());
    img.replaceWith(letter);
    // right after deej starts, its list of installed apps can still be building: ask one more time
    setTimeout(() => {
      if (!letter.isConnected) return;
      const again = el("img", { src: appIconURL(t) + "&retry=1", alt: "", draggable: "false" });
      again.onload = () => {
        if (!letter.isConnected) return;
        tile.classList.remove("letter");
        tile.style.removeProperty("--hue");
        letter.replaceWith(again);
      };
    }, 2500);
  };
  tile.append(img);
  if (remove) tile.append(remove);
  return tile;
}

// ---------- faders ----------
// a volume slider like the app icon: track, accent fill and a white pill knob. setFader moves it (a
// CSS transition on --v, so it glides and can be turned around mid-way)

function fader(id, attrs = {}, meter = false) {
  return el("div", { class: "fader none", id, ...attrs },
    el("div", { class: "fader-track" },
      el("div", { class: "fader-fill" }, meter ? el("div", { class: "fader-peak" }) : null)),
    el("div", { class: "fader-knob" }));
}

// the sound level (0-1 peak) of a fader made with a meter: a darker shadow inside the fill, on a decibel
// scale (-60 dB .. 0 dB) like a VU meter, so normal listening levels (0.02-0.1) show at 40-80 %.
// the CSS transition on --lv makes it move smoothly, so no animation loop is needed
const meterFloorDb = 60;
function meterLevel(v) {
  if (!(v > 0.001)) return 0;
  return Math.max(0, Math.min(1, 1 + (20 * Math.log10(v)) / meterFloorDb));
}
function setLevel(node, v) {
  if (node) node.style.setProperty("--lv", meterLevel(v).toFixed(3));
}

function setFader(node, v) {
  if (!node) return;
  node.classList.toggle("none", v == null);
  if (v != null) node.style.setProperty("--v", String(Math.max(0, Math.min(1, v))));
}

// makes a fader draggable (mouse, pen and touch) and keyboard-operable. onchange gets 0-1
function draggableFader(node, label, value, onchange) {
  node.classList.add("input");
  node.tabIndex = 0;
  node.setAttribute("role", "slider");
  node.setAttribute("aria-label", label);
  node.setAttribute("aria-valuemin", "0");
  node.setAttribute("aria-valuemax", "100");
  const set = (v) => {
    v = Math.round(Math.max(0, Math.min(1, v)) * 100) / 100;
    setFader(node, v);
    node.setAttribute("aria-valuenow", String(Math.round(v * 100)));
    onchange(v);
  };
  setFader(node, value);
  node.setAttribute("aria-valuenow", String(Math.round(value * 100)));

  const fromPointer = (e) => {
    const r = node.getBoundingClientRect();
    const vertical = document.documentElement.dataset.layout === "vertical";
    const k = node.querySelector(".fader-knob");
    const knob = vertical ? k.offsetHeight : k.offsetWidth;
    const pos = vertical ? (r.bottom - e.clientY - knob / 2) / (r.height - knob) : (e.clientX - r.left - knob / 2) / (r.width - knob);
    set(pos);
  };
  node.addEventListener("pointerdown", (e) => {
    node.setPointerCapture(e.pointerId);
    node.classList.add("dragging");
    node.focus();
    fromPointer(e);
  });
  node.addEventListener("pointermove", (e) => { if (node.hasPointerCapture(e.pointerId)) fromPointer(e); });
  const stop = () => node.classList.remove("dragging");
  node.addEventListener("pointerup", stop);
  node.addEventListener("pointercancel", stop);
  node.addEventListener("keydown", (e) => {
    const now = parseInt(node.getAttribute("aria-valuenow"), 10) / 100;
    const step = { ArrowUp: 0.02, ArrowRight: 0.02, ArrowDown: -0.02, ArrowLeft: -0.02, PageUp: 0.1, PageDown: -0.1 }[e.key];
    if (step != null) { e.preventDefault(); set(now + step); }
    else if (e.key === "Home") { e.preventDefault(); set(0); }
    else if (e.key === "End") { e.preventDefault(); set(1); }
  });
  return node;
}

const SPECIALS = [
  { value: "master", label: "Master volume", hint: "your default speakers" },
  { value: "mic", label: "Microphone", hint: "default recording device" },
  { value: "system", label: "System sounds", hint: "Windows only" },
  { value: "deej.current", label: "Current app", hint: "the app in the active window" },
  { value: "deej.unmapped", label: "Everything else", hint: "apps that are not on a slider" },
];
const SPECIAL_LABELS = Object.fromEntries(SPECIALS.map((s) => [s.value, s.label]));

// slider categories: a "deej.<id>" target makes the slider follow every app of that kind
const CATEGORY_TEXT = {
  games: { all: "All games", one: "game", icon: "gamepad" },
  music: { all: "All music players", one: "music app", icon: "music" },
  voice: { all: "All voice chat apps", one: "voice chat app", icon: "headphones" },
  browsers: { all: "All browsers", one: "browser", icon: "globe" },
};
for (const [id, t] of Object.entries(CATEGORY_TEXT)) SPECIAL_LABELS["deej." + id] = t.all;

// the mode selector (a slider that picks the mode) is not in SPECIALS, so the picker does not offer it
SPECIAL_LABELS["deej.mode"] = "Mode selector";

const SPECIAL_ICONS = { master: "speaker", mic: "mic", system: "bell", "deej.current": "cursor", "deej.unmapped": "layers", "deej.mode": "modes" };

// the row of mode chips (quick popup and tray menu). modes: names with Default first.
// mode: { active, locked }. onPick(name): the user picks a mode. onUnlock(): click on the locked one
function renderModeChips(box, modes, mode, onPick, onUnlock) {
  box.hidden = modes.length < 2;
  if (box.hidden) { box.replaceChildren(); return; }
  box.replaceChildren(...modes.map((name) => {
    const active = name.toLowerCase() === String(mode.active || "Default").toLowerCase();
    const locked = active && mode.locked;
    return el("button", {
      type: "button", class: "mode-chip" + (active ? " active" : ""), "aria-pressed": String(active),
      title: locked ? "Locked. Select to unlock." : active ? "Active mode" : "Switch to " + name,
      onclick: () => (locked ? onUnlock() : active ? null : onPick(name)),
    }, locked ? icon("lock") : null, el("span", {}, name));
  }));
}

// the icon for a slider target, or "" for a plain app
function targetIcon(t) {
  const lower = t.toLowerCase();
  const c = categoryOfTarget(lower);
  return c ? CATEGORY_TEXT[c].icon : SPECIAL_ICONS[lower] || (extTargetLabel(t) ? "layers" : "");
}

const MODE_TEXT = { auto: "Automatically", ask: "Ask me", off: "Off" };

function categoryOfTarget(t) {
  const lower = t.toLowerCase();
  return lower.startsWith("deej.") && CATEGORY_TEXT[lower.slice(5)] ? lower.slice(5) : "";
}

function targetLabel(t) {
  const ext = extTargetLabel(t);
  return ext || SPECIAL_LABELS[t.toLowerCase()] || t;
}

// "OBS: <input>" and "Voicemeeter: Strip 1" for the targets obs:<input>, vm:strip0 and vm:bus0
function extTargetLabel(t) {
  if (/^obs:./i.test(t)) return "OBS: " + t.slice(4).trim();
  const m = /^vm:(strip|bus)([0-7])$/i.exec(t.trim());
  return m ? `Voicemeeter: ${m[1].toLowerCase() === "strip" ? "Strip" : "Bus"} ${+m[2] + 1}` : "";
}

// short description of what a slider controls, e.g. "Spotify + 1 more"
function sliderSummary(targets) {
  if (!targets || !targets.length) return "Nothing assigned";
  const names = targets.map((t) => targetLabel(t).replace(/\.exe$/i, ""));
  return names.length === 1 ? names[0] : `${names[0]} + ${names.length - 1} more`;
}

const DEFAULT_APPEARANCE = { theme: "system", accent: "#3b6cf6", scale: 100, sliderLayout: "vertical", touch: false };

// applies theme, accent color, scale, slider direction and touch mode to the page
function applyAppearance(a) {
  a = { ...DEFAULT_APPEARANCE, ...(a || {}) };
  const root = document.documentElement;
  root.dataset.theme = a.theme;
  root.dataset.layout = a.sliderLayout === "horizontal" ? "horizontal" : "vertical";
  if (typeof paintModeActive === "function") paintModeActive(); // zone order follows the layout
  if (a.touch) root.dataset.touch = "";
  else delete root.dataset.touch;
  root.style.setProperty("--accent", a.accent === "system" ? (a.accentResolved || DEFAULT_APPEARANCE.accent) : a.accent);
  root.style.setProperty("--user-scale", String((a.scale || 100) / 100));
  syncTitleBar();
}

// ---------- window title bar ----------
// the settings window asks Windows for a title bar in the theme's colors (deejTitleBar, bound by
// the Go side; absent in a browser). "system" follows the Windows setting, so listen to it too

function cssColorToInt(value) {
  const probe = document.createElement("span");
  probe.style.color = value;
  probe.style.display = "none";
  document.body.append(probe);
  const m = getComputedStyle(probe).color.match(/\d+(\.\d+)?/g) || [0, 0, 0];
  probe.remove();
  return (Math.round(+m[0]) << 16) | (Math.round(+m[1]) << 8) | Math.round(+m[2]);
}

function syncTitleBar() {
  if (typeof window.deejTitleBar !== "function" || !document.body) return;
  const cs = getComputedStyle(document.documentElement);
  const bg = cssColorToInt(cs.getPropertyValue("--card").trim());
  const text = cssColorToInt(cs.getPropertyValue("--text").trim());
  // dark when the background is darker than middle grey
  const lum = 0.2126 * (bg >> 16) + 0.7152 * ((bg >> 8) & 255) + 0.0722 * (bg & 255);
  window.deejTitleBar(lum < 128, bg, text).catch(() => {});
}

matchMedia("(prefers-color-scheme: dark)").addEventListener("change", syncTitleBar);

function statusText(serial) {
  if (serial.paused) return ["wait", "Looking for your board…"];
  if (serial.connected && serial.receiving) {
    const n = serial.values ? serial.values.length : 0;
    return ["ok", `Connected to ${serial.port} · ${n} slider${n === 1 ? "" : "s"}`];
  }
  if (serial.connected) return ["wait", `Connected to ${serial.port}. No data yet`];
  if (serial.reconnecting) {
    return ["wait", serial.configuredPort.toLowerCase() === "auto" ? "Looking for your board…" : `Looking for ${serial.configuredPort}…`];
  }
  return ["bad", "Not connected"];
}

// ---------- icons ----------
// simple line icons drawn on a 24x24 grid, stroke = currentColor, so they follow the theme and accent

const ICONS = {
  sliders: '<path d="M6 3v18M12 3v18M18 3v18"/><path d="M3.5 14h5M9.5 8h5M15.5 16h5" stroke-width="3"/>',
  sparkles: '<path d="M11 3.5l1.8 4.7 4.7 1.8-4.7 1.8L11 16.5l-1.8-4.7L4.5 10l4.7-1.8z"/><path d="M18.5 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/>',
  popup: '<rect x="3" y="4" width="18" height="13" rx="2.5"/><path d="M8 21l3-4M7 9.5h6M7 12.5h10"/>',
  plug: '<path d="M9 2.5v5M15 2.5v5M6 7.5h12v3.5a6 6 0 0 1-12 0zM12 17v4.5"/>',
  keyboard: '<rect x="2" y="5" width="20" height="14" rx="2.5"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M6 12.5h.01M10 12.5h.01M14 12.5h.01M18 12.5h.01M8 16h8"/>',
  palette: '<path d="M12 3a9 9 0 1 0 0 18c1.1 0 2-.9 2-2 0-.5-.2-.9-.5-1.3-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h2.4A4.6 4.6 0 0 0 21 9.8C21 6 17 3 12 3z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7" r="1"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M12 2.5l1.6 2.6 3-.6.9 2.9 2.9.9-.6 3 2.6 1.7-2.6 1.6.6 3-2.9.9-.9 2.9-3-.6L12 21.5l-1.6-2.6-3 .6-.9-2.9-2.9-.9.6-3L1.6 12l2.6-1.6-.6-3 2.9-.9.9-2.9 3 .6z"/>',
  gamepad: '<path d="M7 7h10a5 5 0 0 1 5 5v1.5a3.5 3.5 0 0 1-6.2 2.2L14.3 14H9.7l-1.5 1.7A3.5 3.5 0 0 1 2 13.5V12a5 5 0 0 1 5-5z"/><path d="M7.5 9.5v4M5.5 11.5h4M15.5 11h.01M18 12.5h.01"/>',
  music: '<path d="M9 18V5.5l11-2V16"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>',
  headphones: '<path d="M3.5 15v-3a8.5 8.5 0 0 1 17 0v3"/><rect x="3" y="14" width="4.5" height="6.5" rx="1.5"/><rect x="16.5" y="14" width="4.5" height="6.5" rx="1.5"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.6 5.6 3.6 9s-1.1 6.4-3.6 9c-2.5-2.6-3.6-5.6-3.6-9S9.5 5.6 12 3z"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  speaker: '<path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z"/><path d="M15.5 9a4.5 4.5 0 0 1 0 6M18.5 6.5a8 8 0 0 1 0 11"/>',
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21"/>',
  bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20.5h4"/>',
  cursor: '<path d="M5 3.5l13 6.5-5.5 1.8L10.7 17.5z"/><path d="M13 13l5 5"/>',
  layers: '<path d="M12 3.5l9 4.5-9 4.5-9-4.5z"/><path d="M3 12.5l9 4.5 9-4.5"/>',
  x: '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  chevron: '<path d="M6.5 9.5l5.5 5.5 5.5-5.5"/>',
  refresh: '<path d="M20 12a8 8 0 1 1-2.4-5.7L20 8.5"/><path d="M20 3.5v5h-5"/>',
  alert: '<path d="M12 3.5l9.5 16.5h-19z"/><path d="M12 10v4.5M12 17.2h.01"/>',
  pause: '<path d="M9 5.5v13M15 5.5v13"/>',
  play: '<path d="M8 5.5l11 6.5-11 6.5z"/>',
  power: '<path d="M12 3v8.5"/><path d="M7 6.2a8 8 0 1 0 10 0"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/>',
  folder: '<path d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4.2l2 2.5h8.8A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z"/>',
  download: '<path d="M12 4v11M7 10.5l5 5 5-5M4.5 20h15"/>',
  upload: '<path d="M12 16V5M7 9.5l5-5 5 5M4.5 20h15"/>',
  trash: '<path d="M4.5 7h15M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13"/>',
  external: '<path d="M14 4.5h5.5V10M19.5 4.5L11 13M17.5 14v4.5a1.5 1.5 0 0 1-1.5 1.5H6A1.5 1.5 0 0 1 4.5 18.5V8.5A1.5 1.5 0 0 1 6 7h4.5"/>',
  tune: '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>',
  modes: '<path d="M12 3.5l9 4.5-9 4.5-9-4.5z"/><path d="M3 12l9 4.5 9-4.5M3 16l9 4.5 9-4.5"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  up: '<path d="M12 19V6M6.5 11.5L12 6l5.5 5.5"/>',
  down: '<path d="M12 5v13M6.5 12.5L12 18l5.5-5.5"/>',
};

function icon(name, cls = "") {
  const span = document.createElement("span");
  span.className = "icon " + cls;
  span.setAttribute("aria-hidden", "true");
  span.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${ICONS[name] || ""}</svg>`;
  return span;
}

// range inputs: --p (0-100) is the filled part of the track
function paintRange(input) {
  const min = +input.min || 0, max = +input.max || 100;
  input.style.setProperty("--p", String(((+input.value - min) / (max - min)) * 100));
}
document.addEventListener("input", (e) => { if (e.target.type === "range") paintRange(e.target); });

// replaces <i data-icon="name"></i> placeholders in static markup
function hydrateIcons(root = document) {
  for (const i of root.querySelectorAll("i[data-icon]")) i.replaceWith(icon(i.dataset.icon, i.className));
}

// ---------- dropdown ----------
// a themed replacement for <select>: a button that opens a menu of options (with icons and hints)

let openDropdown = null;

function closeDropdown(focusButton) {
  if (!openDropdown) return;
  const { menu, button } = openDropdown;
  button.setAttribute("aria-expanded", "false");
  openDropdown = null;
  window.removeEventListener("resize", closeDropdown);
  if (!document.querySelector(".modal-backdrop.open")) document.documentElement.classList.remove("lock");
  if (focusButton) button.focus();

  // fade out, then remove. a new menu can open meanwhile; this one ignores clicks while it goes
  menu.classList.add("closing");
  motion(menu, {}, { opacity: 0, transform: "translateY(-4px) scale(.98)" }, { duration: 120, key: "show", clear: false })
    .then(() => menu.remove());
}

document.addEventListener("pointerdown", (e) => {
  if (openDropdown && !openDropdown.menu.contains(e.target) && !openDropdown.button.contains(e.target)) closeDropdown();
}, true);
document.addEventListener("scroll", (e) => {
  if (openDropdown && !openDropdown.menu.contains(e.target)) closeDropdown();
}, true);

// options: [{ value, label, icon?, hint?, group?, disabled? }]
function dropdown({ value, options, onchange, label = "", className = "" }) {
  const current = options.find((o) => String(o.value) === String(value)) || options[0] || { label: "" };
  const button = el("button", {
    type: "button", class: "dd " + className, "aria-haspopup": "listbox", "aria-expanded": "false", "aria-label": label || null,
  },
    current.icon ? icon(current.icon) : null,
    el("span", { class: "dd-label" }, current.label),
    icon("chevron", "dd-chevron"));

  function open() {
    if (openDropdown && openDropdown.button === button) { closeDropdown(); return; }
    closeDropdown();
    const menu = el("div", { class: "dd-menu", role: "listbox", "aria-label": label || null });
    let lastGroup = null;
    for (const o of options) {
      if (o.group && o.group !== lastGroup) menu.append(el("div", { class: "dd-group" }, o.group));
      lastGroup = o.group;
      const selected = String(o.value) === String(value);
      menu.append(el("button", {
        type: "button", class: "dd-opt", role: "option", "aria-selected": String(selected), "data-value": String(o.value),
        disabled: !!o.disabled, "aria-disabled": o.disabled ? "true" : null,
        onclick: () => { closeDropdown(true); if (!selected) onchange(o.value); },
      },
        o.icon ? icon(o.icon) : null,
        el("span", { class: "dd-text" }, o.label, o.hint ? el("span", { class: "dd-hint" }, o.hint) : null),
        selected ? icon("check", "dd-check") : null));
    }
    document.body.append(menu);

    // place below the button, or above when there's no room
    const r = button.getBoundingClientRect();
    menu.style.minWidth = r.width + "px";
    const mh = Math.min(menu.scrollHeight, window.innerHeight * 0.6);
    const below = window.innerHeight - r.bottom - 8;
    const fitsBelow = below >= mh || below > r.top;
    const top = fitsBelow ? r.bottom + 4 : r.top - mh - 4;
    menu.style.top = Math.max(8, top) + "px";
    menu.style.maxHeight = (fitsBelow ? below : r.top - 12) + "px";
    menu.classList.toggle("above", !fitsBelow);
    const left = Math.min(r.left, window.innerWidth - menu.offsetWidth - 8);
    menu.style.left = Math.max(8, left) + "px";

    button.setAttribute("aria-expanded", "true");
    openDropdown = { menu, button };
    document.documentElement.classList.add("lock");
    window.addEventListener("resize", closeDropdown);
    motion(menu, { opacity: 0, transform: `translateY(${fitsBelow ? -6 : 6}px) scale(.98)` }, { opacity: 1, transform: "none" }, { duration: 160, key: "show" });
    (menu.querySelector('[aria-selected="true"]:not(:disabled)') || menu.querySelector(".dd-opt:not(:disabled)") || button).focus();

    menu.addEventListener("keydown", (e) => {
      const items = [...menu.querySelectorAll(".dd-opt:not(:disabled)")];
      const i = items.indexOf(document.activeElement);
      if (e.key === "ArrowDown") { e.preventDefault(); items[Math.min(i + 1, items.length - 1)].focus(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); items[Math.max(i - 1, 0)].focus(); }
      else if (e.key === "Home") { e.preventDefault(); items[0].focus(); }
      else if (e.key === "End") { e.preventDefault(); items[items.length - 1].focus(); }
      else if (e.key === "Escape" || e.key === "Tab") { e.preventDefault(); e.stopPropagation(); closeDropdown(true); }
    });
  }

  button.addEventListener("click", open);
  button.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); open(); }
  });
  return button;
}

// puts a dropdown into a placeholder element (re-rendering replaces it)
function mountDropdown(id, config) {
  const slot = $(id);
  slot.replaceChildren(dropdown(config));
}

// ---------- tooltips ----------
// themed replacement for the native title tooltip. a title is moved to data-tip when the pointer or
// keyboard focus reaches the element, so the native tooltip never shows. code may set a title again
// later; it is checked on every hover, so the newest text is used

(function () {
  let tipEl = null;
  let host = null;
  let timer = 0;
  let visible = false;
  let hiddenAt = 0;

  function node() {
    if (!tipEl) {
      tipEl = document.createElement("div");
      tipEl.className = "tip";
      tipEl.setAttribute("role", "tooltip");
      document.body.append(tipEl);
    }
    return tipEl;
  }

  // finds the element with a tip for a target and moves its title to data-tip
  function claim(target) {
    const h = target && target.closest ? target.closest("[title], [data-tip]") : null;
    if (!h) return null;
    const title = h.getAttribute("title");
    if (title != null) {
      h.removeAttribute("title");
      if (title.trim()) h.dataset.tip = title;
    }
    const text = h.dataset.tip;
    if (!text) return null;
    if (!h.hasAttribute("aria-label") && !h.hasAttribute("aria-labelledby") && !h.textContent.trim()) h.setAttribute("aria-label", text);
    return h;
  }

  function place() {
    const t = node();
    const r = host.getBoundingClientRect();
    const w = t.offsetWidth;
    const h = t.offsetHeight;
    const vw = document.documentElement.clientWidth;
    const above = r.top - h - 6 >= 8;
    t.style.left = Math.max(8, Math.min(r.left + r.width / 2 - w / 2, vw - w - 8)) + "px";
    t.style.top = (above ? r.top - h - 6 : r.bottom + 6) + "px";
    t.style.setProperty("--tip-dy", above ? "4px" : "-4px");
  }

  function show() {
    if (!host || !host.isConnected) return;
    const text = host.dataset.tip;
    if (!text) return;
    const t = node();
    t.textContent = text;
    place();
    visible = true;
    t.classList.add("show");
  }

  function hide() {
    clearTimeout(timer);
    host = null;
    if (visible) { visible = false; hiddenAt = performance.now(); }
    if (tipEl) tipEl.classList.remove("show");
  }

  function reach(e, fromPointer) {
    const h = claim(e.target);
    if (!h) { if (fromPointer) hide(); return; }
    if (h === host && (visible || timer)) return;
    // moving between tips: switch at once, with no delay
    const instant = visible || performance.now() - hiddenAt < 150;
    clearTimeout(timer);
    timer = 0;
    host = h;
    if (instant) show();
    else timer = setTimeout(() => { timer = 0; show(); }, 450);
  }

  document.addEventListener("pointerover", (e) => { if (e.pointerType === "mouse") reach(e, true); });
  document.addEventListener("pointerout", (e) => {
    if (!host || (e.relatedTarget && host.contains(e.relatedTarget))) return;
    hide();
  });
  document.addEventListener("pointerdown", hide, true);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") hide(); }, true);
  document.addEventListener("scroll", hide, true);
  document.addEventListener("focusin", (e) => {
    let focusVisible = false;
    try { focusVisible = e.target.matches(":focus-visible"); } catch (_) { /* no support */ }
    if (focusVisible) reach(e, false);
  });
  document.addEventListener("focusout", hide);
  window.addEventListener("blur", hide);
})();

// ---------- themed confirm dialog ----------
// confirmDialog({ title, text, buttons: [{ label, value, cls }] }) resolves with the value of the
// button pressed, or null for Escape or a click outside the box. the last button is the main one

function confirmDialog({ title, text, buttons }) {
  return new Promise((resolve) => {
    const backdrop = el("div", { class: "modal-backdrop", hidden: true });
    let done = false;
    const finish = (value) => {
      if (done) return;
      done = true;
      document.removeEventListener("keydown", onKey, true);
      hideLayer(backdrop);
      setTimeout(() => backdrop.remove(), 400);
      resolve(value);
    };
    const onKey = (e) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      finish(null);
    };
    const buttonNodes = buttons.map((b) => el("button", { class: "btn " + (b.cls || ""), type: "button", onclick: () => finish(b.value) }, b.label));
    backdrop.append(el("div", { class: "modal confirm", role: "alertdialog", "aria-modal": "true", "aria-label": title },
      el("div", { class: "modal-head" }, el("h3", {}, title)),
      el("div", { class: "modal-body" }, el("p", {}, text)),
      el("div", { class: "modal-foot confirm-foot" }, ...buttonNodes)));
    backdrop.addEventListener("click", (e) => { if (e.target === backdrop) finish(null); });
    document.body.append(backdrop);
    document.addEventListener("keydown", onKey, true);
    showLayer(backdrop);
    buttonNodes[buttonNodes.length - 1].focus();
  });
}

// links to other sites open in the default browser, not inside this window
document.addEventListener("click", (e) => {
  const a = e.target.closest && e.target.closest("a[href]");
  if (!a || !/^https:\/\//i.test(a.href) || e.defaultPrevented) return;
  e.preventDefault();
  api("/api/open-url", { method: "POST", body: JSON.stringify({ url: a.href }) }).catch((err) => toast(err.message, true));
});
