"use strict";

// "Program a board" card on the Board page. It writes the deej program to a board.
// Uses helpers from common.js. Talks to /api/flash/*.

(function () {
  const host = document.getElementById("flashCard");
  if (!host) return;

  const state = { boards: [], ports: [], port: "", board: "", sliders: 5, status: { state: "idle" }, timer: null, loaded: false };

  const card = el("div", { class: "card" });
  host.append(card);

  function boardInfo(id) { return state.boards.find((b) => b.id === id); }

  function portLabel(p) {
    return p.product ? `${p.name} (${p.product})` : p.name;
  }

  function pickSliders() {
    const b = boardInfo(state.board);
    const have = (b && b.sliders) || [];
    if (!have.includes(state.sliders)) state.sliders = have.includes(5) ? 5 : (have[0] || state.sliders);
  }

  async function load() {
    try {
      const data = await api("/api/flash/boards");
      state.boards = data.boards || [];
      state.ports = data.ports || [];
      state.status = data.status || { state: "idle" };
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
      onchange: (v) => { state.sliders = Number(v); render(); },
    }));
    if (running()) for (const s of [portSlot, boardSlot, sliderSlot]) s.style.pointerEvents = "none", s.style.opacity = ".6";

    card.append(
      el("label", { class: "field" }, el("span", {}, "Port"), portSlot),
      el("label", { class: "field" }, el("span", {}, "Board"), boardSlot),
      el("label", { class: "field" }, el("span", {}, "Number of sliders"), sliderSlot));

    if (state.loaded && !have.length) {
      card.append(el("p", { class: "muted small" }, "No firmware for this board yet."));
    }

    card.append(statusBlock());

    const canStart = !running() && state.port && b && have.includes(state.sliders);
    const actions = el("div", { class: "row", style: "justify-content:flex-end;gap:.5rem" });
    if (running()) actions.append(el("button", { class: "btn", onclick: cancel }, "Stop"));
    actions.append(el("button", { class: "btn primary", disabled: !canStart, onclick: confirmStart }, "Write the program"));
    card.append(actions);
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
    if (st.state === "done") result = el("p", { class: "small", style: "margin:0 0 .6rem" }, "The program is on the board. deej connects to the board again.");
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
        el("p", { class: "muted small", style: "margin:0" }, `Port: ${state.port}. Board: ${b ? b.name : state.board}. Sliders: ${state.sliders}. Do not disconnect the board while deej writes.`)),
      el("div", { class: "modal-foot" },
        el("button", { class: "btn ghost", onclick: close }, "Cancel"),
        el("button", { class: "btn primary", onclick: go }, "Erase and write"))));
    backdrop.addEventListener("click", (e) => { if (e.target === backdrop) close(); });
    backdrop.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); });
    document.body.append(backdrop);
    showLayer(backdrop);
    backdrop.querySelector(".btn.ghost:not(.icon)").focus();
  }

  async function start() {
    try {
      state.status = await api("/api/flash/start", {
        method: "POST",
        body: JSON.stringify({ port: state.port, board: state.board, sliders: state.sliders }),
      });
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
      else if (state.status.state === "done") { toast("The program is on the board."); }
    }, 500);
  }

  render();
  load();
})();
