"use strict";

// "Program a board" card on the Board page. It writes the deej program to a board.
// Uses helpers from common.js. Talks to /api/flash/*.

(function () {
  const host = document.getElementById("flashCard");
  if (!host) return;

  const state = { boards: [], ports: [], port: "", board: "", sliders: 5, pins: [0, 1, 2, 3, 4], status: { state: "idle" }, timer: null, loaded: false, noBackup: false, lights: "normal" };

  const card = el("div", { class: "card" });
  host.append(card);

  function boardInfo(id) { return state.boards.find((b) => b.id === id); }

  function portLabel(p) {
    const t = p.product ? `${p.name} (${p.product})` : p.name;
    return p.bootloader ? t + " (bootloader)" : t;
  }

  function pickSliders() {
    const b = boardInfo(state.board);
    const have = (b && b.sliders) || [];
    if (!have.includes(state.sliders)) state.sliders = have.includes(5) ? 5 : (have[0] || state.sliders);
    fixPins();
  }

  function pinCount() { const b = boardInfo(state.board); return (b && b.analogPins) || 6; }

  function lowestUnused(used) {
    for (let i = 0; i < pinCount(); i++) if (!used.includes(i)) return i;
    return used.length;
  }

  // Make state.pins fit the slider count and the board. Keep the pins that are valid. Fill the rest.
  function fixPins() {
    const max = pinCount();
    const out = [];
    for (let i = 0; i < state.sliders; i++) {
      const p = state.pins[i];
      out.push(Number.isInteger(p) && p >= 0 && p < max ? p : null);
    }
    for (let i = 0; i < out.length; i++) if (out[i] === null) out[i] = lowestUnused(out.filter((x) => x !== null));
    if (state.sliders === 1) out[0] = 0;
    state.pins = out;
  }

  // Copy the pins that were found on the board into state.pins.
  function usePins(found) {
    const max = pinCount();
    const out = (found || []).filter((p) => Number.isInteger(p) && p >= 0 && p < max).slice(0, state.sliders);
    while (out.length < state.sliders) out.push(lowestUnused(out));
    state.pins = out;
    fixPins();
  }

  function pinText(list) { return list.map((p) => "A" + p).join(", "); }

  function samePins() { return new Set(state.pins).size !== state.pins.length; }

  function pinsField() {
    if (state.sliders === 1) return el("p", { class: "muted small", style: "margin:0 0 .8rem" }, "The firmware for 1 slider reads pin A0.");
    const max = pinCount();
    const options = Array.from({ length: max }, (_, i) => ({ value: i, label: "A" + i }));
    const row = el("div", { class: "row", style: "flex-wrap:wrap;gap:.5rem" });
    state.pins.forEach((pin, i) => {
      const slot = el("div", { class: "dd-slot", style: "min-width:6rem" });
      slot.append(dropdown({
        value: pin, label: `Slider ${i + 1}`, options,
        onchange: (v) => { state.pins[i] = Number(v); render(); },
      }));
      if (running()) slot.style.pointerEvents = "none", slot.style.opacity = ".6";
      row.append(el("div", { class: "field", style: "margin:0" }, el("span", { class: "small" }, `Slider ${i + 1}`), slot));
    });
    return el("div", { class: "field" }, el("span", {}, "Slider pins"), row,
      el("span", { class: "muted small" }, "Select the pin that each slider is connected to. Most boards use A0, A1, A2 and so on."));
  }

  const LIGHT_OPTIONS = [
    { value: "normal", label: "Flash when a slider moves" },
    { value: "off", label: "Always off" },
    { value: "modes", label: "Show the mode (L light blinks)" },
    { value: "activity", label: "Flash with all data" },
  ];

  function lightsField() {
    const slot = el("div", { class: "dd-slot grow" });
    slot.append(dropdown({
      value: state.lights, label: "Lights",
      options: LIGHT_OPTIONS,
      onchange: (v) => { state.lights = v; render(); },
    }));
    if (running()) slot.style.pointerEvents = "none", slot.style.opacity = ".6";
    return el("div", { class: "field" }, el("span", {}, "Lights"), slot,
      el("span", { class: "muted small" }, "On Uno and Nano boards, the USB chip controls the TX and RX lights. They flash when data moves, and the board program cannot stop them. Some copies of other boards can also work differently."));
  }

  async function load() {
    try {
      const data = await api("/api/flash/boards");
      if (!state.loaded) {
        // the pins of the last job (saved as ui-state "flashPins")
        const ui = await api("/api/ui-state").catch(() => ({}));
        // start with the lights choice of the config
        const st = await api("/api/state").catch(() => null);
        if (st && st.config && st.config.boardLights) state.lights = st.config.boardLights;
        if (ui && Array.isArray(ui.flashPins) && ui.flashPins.length) { state.pins = ui.flashPins; state.sliders = ui.flashPins.length; }
      }
      state.boards = data.boards || [];
      state.ports = data.ports || [];
      state.status = data.status || { state: "idle" };
      // a board that waits in its bootloader: select it when it is new, or when the user chose no port
      const boot = state.ports.find((p) => p.bootloader);
      const bootName = boot ? boot.name : "";
      if (boot && (bootName !== state.bootName || !state.ports.some((p) => p.name === state.port))) state.port = bootName;
      state.bootName = bootName;
      if (!state.ports.some((p) => p.name === state.port)) {
        const likely = state.ports.find((p) => p.guess) || state.ports[0];
        state.port = likely ? likely.name : "";
      }
      const p = state.ports.find((x) => x.name === state.port);
      if (p && p.guess) state.board = p.guess;
      if (!boardInfo(state.board)) state.board = state.boards[0] ? state.boards[0].id : "";
      pickSliders();
      state.loaded = true;
    } catch (e) {
      toast(e.message, true);
    }
    render();
    if (state.status.state === "running") poll();
  }

  function running() { return state.status.state === "running"; }

  function render() {
    card.replaceChildren();
    card.append(el("div", { class: "card-head" },
      el("h3", {}, "Program a board"),
      el("button", { class: "btn icon", title: "Refresh the port list", "aria-label": "Refresh the port list", disabled: running(), onclick: load }, icon("refresh"))));
    card.append(el("p", { class: "muted small", style: "margin-bottom:.8rem" },
      "Use this for a new board or to repair a board. It writes the deej program to the board. You do not need the Arduino IDE."));

    const waiting = state.ports.find((p) => p.bootloader);
    if (waiting) {
      card.append(el("p", { class: "small", style: "margin:0 0 .8rem;color:var(--accent)", role: "status" },
        `A board waits in its bootloader on ${waiting.name}. It has no program now. Program it to use it with deej.`));
    }

    const b = boardInfo(state.board);
    const have = (b && b.sliders) || [];

    const portSlot = el("div", { class: "dd-slot grow" });
    portSlot.append(dropdown({
      value: state.port, label: "Port", className: "",
      options: state.ports.length
        ? state.ports.map((p) => ({ value: p.name, label: portLabel(p), hint: p.guess ? "Looks like a board" : "" }))
        : [{ value: "", label: "No port found", disabled: true }],
      onchange: (v) => {
        state.port = v;
        const p = state.ports.find((x) => x.name === v);
        if (p && p.guess) state.board = p.guess;
        pickSliders();
        render();
      },
    }));
    const boardSlot = el("div", { class: "dd-slot grow" });
    boardSlot.append(dropdown({
      value: state.board, label: "Board",
      options: state.boards.map((x) => ({ value: x.id, label: x.name, hint: x.sliders && x.sliders.length ? "" : "No firmware yet" })),
      onchange: (v) => { state.board = v; pickSliders(); render(); },
    }));
    const sliderSlot = el("div", { class: "dd-slot grow" });
    sliderSlot.append(dropdown({
      value: state.sliders, label: "Number of sliders",
      options: [1, 2, 3, 4, 5, 6].map((n) => ({ value: n, label: String(n), disabled: !have.includes(n), hint: have.includes(n) ? "" : "No firmware yet" })),
      onchange: (v) => { state.sliders = Number(v); fixPins(); render(); },
    }));
    if (running()) for (const s of [portSlot, boardSlot, sliderSlot]) s.style.pointerEvents = "none", s.style.opacity = ".6";

    card.append(
      el("label", { class: "field" }, el("span", {}, "Port"), portSlot),
      el("label", { class: "field" }, el("span", {}, "Board"), boardSlot),
      el("label", { class: "field" }, el("span", {}, "Number of sliders"), sliderSlot),
      pinsField(), lightsField());
    if (samePins()) card.append(el("p", { class: "small", style: "margin:0 0 .6rem;color:var(--bad)" }, "Two sliders use the same pin. Select a different pin for each slider."));

    if (state.loaded && !have.length) {
      card.append(el("p", { class: "muted small" }, "No firmware for this board yet."));
    }

    card.append(statusBlock());

    if (state.status.backupFailed && !running()) {
      card.append(el("label", { class: "row small", style: "gap:.5rem;margin:0 0 .6rem" },
        el("input", { type: "checkbox", checked: state.noBackup, onchange: (e) => { state.noBackup = e.target.checked; } }),
        el("span", {}, "Flash without a backup")));
    }

    if (state.status.pinsDiffer && !running()) {
      card.append(el("div", { class: "row", style: "flex-wrap:wrap;gap:.5rem;margin:0 0 .6rem" },
        el("button", { class: "btn", onclick: () => { usePins(state.status.boardPins); render(); start(); } }, "Use the pins of my board"),
        el("button", { class: "btn", onclick: () => start({ allowPinChange: true }) }, "Keep my pins")));
    } else if (state.status.boardPins && state.status.boardPins.length && !running()) {
      card.append(el("div", { class: "row small", style: "flex-wrap:wrap;gap:.5rem;margin:0 0 .6rem" },
        el("span", { class: "muted" }, `Pins of the program on your board: ${pinText(state.status.boardPins.slice(0, state.sliders))}`),
        el("button", { class: "btn", onclick: () => { usePins(state.status.boardPins); render(); } }, "Use these pins")));
    }

    const canStart = !running() && state.port && b && have.includes(state.sliders) && !samePins();
    const actions = el("div", { class: "row", style: "justify-content:flex-end;gap:.5rem" });
    if (running()) actions.append(el("button", { class: "btn", onclick: cancel }, "Stop"));
    actions.append(el("button", { class: "btn primary", disabled: !canStart, onclick: confirmStart }, "Write the program"));
    card.append(actions);
    card.append(el("p", { class: "muted small", style: "margin:.5rem 0 .8rem;text-align:right" },
      "deej saves a copy of the program on your board first. You can restore it at any time."));

    const ready = !running() && state.port && b;
    const hexInput = el("input", { type: "file", accept: ".hex", hidden: true, onchange: (e) => { const f = e.target.files[0]; e.target.value = ""; if (f) useOwnFile(f); } });
    card.append(el("div", { class: "row", style: "flex-wrap:wrap;gap:.5rem;justify-content:flex-end" },
      el("button", { class: "btn", disabled: !ready, onclick: confirmBackup }, "Back up my board"),
      el("button", { class: "btn", disabled: !ready, onclick: openRestore }, "Restore a backup"),
      el("button", { class: "btn", disabled: !ready, onclick: () => hexInput.click() }, "Use my own .hex file"),
      el("button", { class: "btn", onclick: openBackupFolder }, "Open backup folder"),
      hexInput));
  }

  function openBackupFolder() {
    api("/api/open-folder", { method: "POST", body: JSON.stringify({ folder: "firmware-backups" }) }).catch((e) => toast(e.message, true));
  }

  // ---------- backup, restore, own file ----------

  function jobStarted(status) { state.status = status; state.noBackup = false; render(); poll(); }

  async function confirmBackup() {
    const b = boardInfo(state.board);
    const ok = await confirmDialog({
      title: "Back up the board?",
      text: `deej reads the program on the board and saves it. It does not change the board. Port: ${state.port}. Board: ${b ? b.name : state.board}.`,
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Back up", value: true, cls: "primary" }],
    });
    if (!ok) return;
    try { jobStarted(await api("/api/flash/backup", { method: "POST", body: JSON.stringify({ port: state.port, board: state.board }) })); }
    catch (e) { toast(e.message, true); }
  }

  function dateText(iso) {
    const d = new Date(iso);
    return isNaN(d) ? iso : d.toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  }

  function sizeText(n) { return n >= 1024 ? (n / 1024).toFixed(1) + " KB" : n + " bytes"; }

  async function openRestore() {
    let list = [];
    try { list = (await api("/api/flash/backups")).backups || []; }
    catch (e) { toast(e.message, true); return; }
    const backdrop = el("div", { class: "modal-backdrop", hidden: true });
    const close = () => { hideLayer(backdrop); setTimeout(() => backdrop.remove(), 400); };
    const rows = list.length
      ? list.map((x) => el("button", { class: "btn", style: "display:block;width:100%;text-align:left;white-space:normal;margin-bottom:.4rem",
          onclick: () => { close(); confirmRestore(x); } },
          el("strong", {}, dateText(x.created)),
          el("span", { class: "muted small", style: "display:block" }, `${(boardInfo(x.board) || {}).name || x.board}. ${sizeText(x.bytes)}.`)))
      : [el("p", { class: "muted" }, "You have no backups yet. Use Back up my board.")];
    backdrop.append(el("div", { class: "modal", role: "dialog", "aria-modal": "true", "aria-label": "Restore a backup", style: "width:min(28rem,100%)" },
      el("div", { class: "modal-head" }, el("h3", {}, "Restore a backup"),
        el("button", { class: "btn icon ghost", "aria-label": "Close", onclick: close }, icon("x"))),
      el("div", { class: "modal-body", style: "padding-top:.9rem" }, ...rows),
      el("div", { class: "modal-foot" }, el("button", { class: "btn ghost", onclick: close }, "Cancel"))));
    backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
    backdrop.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); });
    document.body.append(backdrop);
    showLayer(backdrop);
  }

  async function confirmRestore(item) {
    const b = boardInfo(state.board);
    const other = b && item.family && b.family !== item.family;
    const ok = await confirmDialog({
      title: "Restore this backup?",
      text: (other ? "This backup is from another type of board. It can stop your board from working. " : "") +
        `deej erases the program on the board and writes the backup of ${dateText(item.created)}. Do not disconnect the board.`,
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Erase and restore", value: true, cls: "danger" }],
    });
    if (!ok) return;
    try {
      jobStarted(await api("/api/flash/restore", { method: "POST",
        body: JSON.stringify({ port: state.port, board: state.board, file: item.file, force: !!other, noBackup: state.noBackup }) }));
    } catch (e) { toast(e.message, true); }
  }

  async function useOwnFile(file) {
    if (file.size > 256 * 1024) { toast("The file is too big. The limit is 256 KB.", true); return; }
    const ok = await confirmDialog({
      title: "Write your .hex file?",
      text: `deej erases the program on the board and writes ${file.name}. deej does not check what the file does. Do not disconnect the board.`,
      buttons: [{ label: "Cancel", value: false, cls: "ghost" }, { label: "Erase and write", value: true, cls: "danger" }],
    });
    if (!ok) return;
    const q = new URLSearchParams({ port: state.port, board: state.board });
    if (state.noBackup) q.set("noBackup", "1");
    try {
      jobStarted(await api("/api/flash/custom?" + q, { method: "POST", body: await file.arrayBuffer(), headers: { "Content-Type": "application/octet-stream" } }));
    } catch (e) { toast(e.message, true); }
  }

  function statusBlock() {
    const st = state.status;
    if (!st || st.state === "idle") return el("div");
    const pct = Math.max(0, Math.min(100, st.percent || 0));
    const color = st.state === "error" ? "var(--bad)" : st.state === "done" ? "var(--accent)" : "var(--accent)";
    const bar = el("div", { style: "height:.5rem;border-radius:.25rem;background:var(--line);overflow:hidden;margin:.4rem 0" },
      el("div", { style: `height:100%;width:${pct}%;background:${color};transition:width .2s` }));
    bar.setAttribute("role", "progressbar");
    bar.setAttribute("aria-valuenow", String(pct));
    bar.setAttribute("aria-valuemin", "0");
    bar.setAttribute("aria-valuemax", "100");

    let result = null;
    if (st.state === "done" && st.kind === "backup") result = el("p", { class: "small", style: "margin:0 0 .6rem;overflow-wrap:anywhere" }, `The backup is saved: ${st.backup || ""}`);
    else if (st.state === "done") result = el("p", { class: "small", style: "margin:0 0 .6rem" }, "The program is on the board. deej connects to the board again." + (st.backup ? " A copy of the old program is saved." : ""));
    else if (st.state === "error") result = el("p", { class: "small", style: "margin:0 0 .6rem;color:var(--bad)" }, st.error || "The job failed.");
    else if (st.state === "cancelled") result = el("p", { class: "small muted", style: "margin:0 0 .6rem" }, "You stopped the job. The board can be without a program. Write the program again.");

    return el("div", { style: "margin:.4rem 0 .8rem" },
      el("div", { class: "row small", style: "justify-content:space-between" },
        el("span", {}, st.phase || ""), el("span", { class: "muted" }, pct + "%")),
      bar, result);
  }

  // ---------- confirm modal ----------

  function confirmStart() {
    const b = boardInfo(state.board);
    const backdrop = el("div", { class: "modal-backdrop", hidden: true });
    const close = () => { hideLayer(backdrop); setTimeout(() => backdrop.remove(), 400); };
    const go = () => { close(); start(); };
    backdrop.append(el("div", { class: "modal", role: "dialog", "aria-modal": "true", "aria-labelledby": "flashConfirmTitle", style: "width:min(28rem,100%)" },
      el("div", { class: "modal-head" }, el("h3", { id: "flashConfirmTitle" }, "Write the program?"),
        el("button", { class: "btn icon ghost", "aria-label": "Close", onclick: close }, icon("x"))),
      el("div", { class: "modal-body", style: "padding-top:.9rem" },
        el("p", { style: "margin:0 0 .6rem" }, el("strong", {}, "This erases the program on the board and writes the deej program. Use it only for a new board or to repair a board.")),
        el("p", { class: "muted small", style: "margin:0" }, `Port: ${state.port}. Board: ${b ? b.name : state.board}. Sliders: ${state.sliders}. Pins: ${pinText(state.pins)}. Do not disconnect the board while deej writes.`)),
      el("div", { class: "modal-foot" },
        el("button", { class: "btn ghost", onclick: close }, "Cancel"),
        el("button", { class: "btn primary", onclick: go }, "Erase and write"))));
    backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
    backdrop.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); });
    document.body.append(backdrop);
    showLayer(backdrop);
    backdrop.querySelector(".btn.ghost:not(.icon)").focus();
  }

  async function start(opts = {}) {
    api("/api/ui-state", { method: "POST", body: JSON.stringify({ key: "flashPins", value: state.pins }) }).catch(() => {});
    try {
      state.status = await api("/api/flash/start", {
        method: "POST",
        body: JSON.stringify({ port: state.port, board: state.board, sliders: state.sliders, pins: state.pins, lights: state.lights, noBackup: state.noBackup, ...(opts.allowPinChange ? { allowPinChange: true } : {}) }),
      });
      state.noBackup = false;
      render();
      poll();
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function cancel() {
    try { state.status = await api("/api/flash/cancel", { method: "POST" }); render(); }
    catch (e) { toast(e.message, true); }
  }

  function poll() {
    clearTimeout(state.timer);
    state.timer = setTimeout(async () => {
      try { state.status = await api("/api/flash/status"); } catch (e) { /* try again */ }
      render();
      if (running()) poll();
      else if (state.status.state === "done") { toast(state.status.kind === "backup" ? "The backup is saved." : "The program is on the board."); }
    }, 500);
  }

  render();
  load();
})();
