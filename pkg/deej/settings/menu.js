"use strict";

// deej's own tray menu (right-click on the tray icon, windows). drawn in the app's theme; the
// window sizes itself to the page (deejFit) and closes on click-off like the quick popup

function closeMenu() {
  if (typeof window.deejClose === "function") window.deejClose();
  else window.close();
}

function renderPower(paused) {
  $("power").checked = !paused;
  $("powerItem").setAttribute("aria-checked", String(!paused));
  $("powerLabel").textContent = paused ? "Volume control is off" : "Volume control is on";
}

function fitWindow() {
  if (typeof window.deejFit !== "function") return;
  const scale = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--user-scale")) || 1;
  window.deejFit(Math.ceil($("menu").getBoundingClientRect().height), window.devicePixelRatio || 1, Math.round(250 * Math.max(1, scale)));
}

window.deejClosing = () => motion($("menu"), {}, { opacity: 0, transform: "translateY(4px)" }, { duration: 110, key: "fade", clear: false });
window.deejOpened = () => motion($("menu"), {}, { opacity: 1, transform: "none" }, { duration: 140, key: "fade" });

(async function start() {
  hydrateIcons();

  $("power").onchange = async (e) => {
    const paused = !e.target.checked;
    try {
      await api("/api/quick", { method: "POST", body: JSON.stringify({ key: "paused", value: paused }) });
      renderPower(paused);
    } catch (err) {
      e.target.checked = !e.target.checked;
      toast(err.message, true);
    }
  };

  for (const b of document.querySelectorAll(".menu-item[data-action]")) {
    b.onclick = async () => {
      try { await api("/api/menu", { method: "POST", body: JSON.stringify({ action: b.dataset.action }) }); }
      catch (err) { toast(err.message, true); return; }
      closeMenu();
    };
  }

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
    renderPower(!!live.paused);
    const waiting = (live.pending || []).length;
    $("reviewItem").hidden = !waiting;
    $("reviewCount").textContent = waiting ? String(waiting) : "";
    $("version").textContent = state.versionTag ? `deej ${state.versionTag}` : "";
    $("version").hidden = !state.versionTag;
  } catch (e) { /* the menu still works without the state */ }

  new ResizeObserver(fitWindow).observe($("menu"));
  fitWindow();
  enter($("menu"), "6px");
})();
