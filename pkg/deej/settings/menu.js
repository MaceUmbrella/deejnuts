"use strict";

// deej's own tray menu (right-click on the tray icon, windows). drawn in the app's theme; the
// window sizes itself to the page (deejFit) and closes on click-off like the quick popup

function closeMenu() {
  if (typeof window.deejClose === "function") window.deejClose();
  else window.close();
}

// each switch row: the label never changes, the row only tells assistive tools the state
function renderSwitch(input) {
  input.closest(".menu-item").setAttribute("aria-checked", String(input.checked));
}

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

function fitWindow() {
  if (typeof window.deejFit !== "function") return;
  const scale = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--user-scale")) || 1;
  window.deejFit(Math.ceil($("menu").getBoundingClientRect().height), window.devicePixelRatio || 1, Math.round(250 * Math.max(1, scale)));
}

window.deejClosing = () => motion($("menu"), {}, { opacity: 0, transform: "translateY(4px)" }, { duration: 110, key: "fade", clear: false });
window.deejOpened = () => motion($("menu"), {}, { opacity: 1, transform: "none" }, { duration: 140, key: "fade" });

// the sound output row shows the current device; it is hidden when switching is not possible
function showOutput(out) {
  const usable = out && out.supported && out.devices.length > 1;
  $("outputItem").hidden = !usable;
  if (usable) $("outputLabel").textContent = "Sound output: " + out.current;
}

// mode chips above the switches. hidden when there are no modes besides Default
let menuModes = { names: ["Default"], mode: { active: "Default", locked: false } };

function paintModeChips() {
  const { names, mode } = menuModes;
  $("modeBox").hidden = $("modeSep").hidden = names.length < 2;
  renderModeChips($("modeChips"), names, mode, async (name) => {
    try {
      await api("/api/modes/activate", { method: "POST", body: JSON.stringify({ name }) });
      menuModes.mode = { active: name, locked: name !== "Default" };
      paintModeChips();
    } catch (err) { toast(err.message, true); }
  }, async () => {
    try {
      await api("/api/modes/unlock", { method: "POST", body: "{}" });
      menuModes.mode = { active: menuModes.mode.active, locked: false };
      paintModeChips();
    } catch (err) { toast(err.message, true); }
  });
}

// the microphone row shows what a click does; it is hidden when there is no microphone
function showMic(inp) {
  const usable = inp && inp.supported && inp.devices.length > 0;
  $("micItem").hidden = !usable;
  if (usable) $("micLabel").textContent = inp.muted ? "Unmute the microphone" : "Mute the microphone";
}

async function loadMic() {
  try { showMic(await api("/api/inputs")); } catch (e) { $("micItem").hidden = true; }
}

async function loadOutput() {
  try { showOutput(await api("/api/outputs")); } catch (e) { $("outputItem").hidden = true; }
}
(async function start() {
  hydrateIcons();
  syncBackground();

  // switches: volume control is the inverse of "paused"; the others are /api/quick keys
  for (const input of document.querySelectorAll(".menu .switch-input")) {
    input.onchange = async (e) => {
      const key = input.dataset.key || "paused";
      const value = key === "paused" ? !input.checked : input.checked;
      try {
        await api("/api/quick", { method: "POST", body: JSON.stringify({ key, value }) });
        renderSwitch(input);
      } catch (err) {
        input.checked = !input.checked;
        toast(err.message, true);
      }
    };
  }

  for (const b of document.querySelectorAll(".menu-item[data-action]")) {
    b.onclick = async () => {
      try { await api("/api/menu", { method: "POST", body: JSON.stringify({ action: b.dataset.action }) }); }
      catch (err) { toast(err.message, true); return; }
      closeMenu();
    };
  }

  $("micItem").onclick = async () => {
    try {
      await api("/api/menu", { method: "POST", body: JSON.stringify({ action: "toggle-mic" }) });
      await loadMic();
    } catch (err) { toast(err.message, true); }
  };

  $("outputItem").onclick = async () => {
    try {
      const out = await api("/api/outputs/switch", { method: "POST", body: "{}" });
      showOutput(out);
    } catch (err) { toast(err.message, true); }
  };

  // keyboard: arrows move between items, Escape closes
  document.addEventListener("keydown", (e) => {
    const items = [...document.querySelectorAll(".menu-item:not([hidden])")];
    const at = items.indexOf(document.activeElement.closest(".menu-item"));
    if (e.key === "Escape") closeMenu();
    else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const next = items[(at + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length];
      (next.querySelector("input") || next).focus();
    }
  });

  try {
    const [state, live] = await Promise.all([api("/api/state"), api("/api/live")]);
    applyAppearance(state.config.appearance);
    syncBackground();
    menuModes = { names: ["Default", ...(state.config.modes || []).map((m) => m.name)], mode: live.mode || menuModes.mode };
    paintModeChips();
    $("power").checked = !live.paused;
    $("volumeOverlay").checked = !!state.config.automations.volumeOverlay;
    $("keyboardSliders").checked = !!(state.config.hotkeys && state.config.hotkeys.keyboardSliders);
    $("testing").checked = !!live.testing;
    // the slider keys do not work while a board is connected, but the setting stays
    $("kbLabel").textContent = live.connected ? "Keyboard sliders (off while a board is connected)" : "Keyboard sliders";
    for (const input of document.querySelectorAll(".menu .switch-input")) renderSwitch(input);
    // apps that wait for a yes show as a count on "Settings"
    const waiting = (live.pending || []).length;
    $("reviewCount").hidden = !waiting;
    $("reviewCount").textContent = waiting ? String(waiting) : "";
    await loadOutput();
    await loadMic();
    $("version").textContent = state.versionTag || "";
  } catch (e) { /* the menu still works without the state */ }

  new ResizeObserver(fitWindow).observe($("menu"));
  fitWindow();
  enter($("menu"), "6px");
})();
