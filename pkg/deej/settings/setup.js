"use strict";

// the setup guide: a full-window layer over the settings window (index.html: #setup). It works on its
// own draft (S.g, same shape as the settings page draft) and writes once, at the end, with
// POST /api/setup/finish. Leaving the guide changes nothing. Uses helpers from common.js and app.js.
// window.deejSetup.open({ rerun }) opens it.

(function () {
  const root = $("setup");
  const MAX_SLIDERS = 10;
  const BOARD_HELP_MS = 15000;

  const PATHS = {
    new: { title: "I am new to deej", text: "I have a board, or I will build one." },
    used: { title: "I used deej before", text: "My board already runs deej." },
    none: { title: "No board", text: "Control the volume with the keyboard and on the screen." },
  };

  // everything the guide remembers while it is open
  const S = {
    open: false, rerun: false, path: "", g: null, id: "",
    keep: "",            // re-run: "keep" or "fresh"
    fresh: false,        // the draft started from the default settings
    info: null,          // /api/setup
    count: 3,            // path 3: number of sliders
    origKeyboard: false, // keyboard sliders before the guide
    values: [],          // live board values
    connected: false, receiving: false, port: "", liveNoBoard: false,
    searchSince: 0,      // when the board search started
    showPorts: false, detecting: false, detectNote: "",
    flashOpen: false, askNo: false,
    importError: "", importDone: "",
    moved: {}, testValues: {},
    timer: null, busy: false, finishing: false,
  };

  // ---------- the draft ----------

  // the same defaults the settings page sets after it loads the state
  function prep(c) {
    c.sliders = c.sliders && c.sliders.length ? c.sliders : [[]];
    c.sliderOptions = c.sliderOptions || {};
    c.appearance = { ...DEFAULT_APPEARANCE, ...(c.appearance || {}) };
    c.hotkeys = c.hotkeys || { pause: "", keyboardSliders: false };
    c.hotkeys.sliderModifiers = c.hotkeys.sliderModifiers || "alt+shift";
    c.hotkeys.sliderStep = c.hotkeys.sliderStep || 5;
    c.hotkeys.sliderStart = c.hotkeys.sliderStart || "current";
    c.automations = c.automations || {};
    c.comPort = c.comPort || "auto";
    return c;
  }

  function isBoard() { return S.path === "new" || S.path === "used"; }

  function ensureLen(n) {
    const c = S.g.config;
    while (c.sliders.length < n) c.sliders.push([]);
  }

  function trimTo(n) {
    const c = S.g.config;
    c.sliders.length = Math.min(c.sliders.length, n);
    for (const k of Object.keys(c.sliderOptions)) if (parseInt(k, 10) >= n) delete c.sliderOptions[k];
  }

  // slider 0 is the master volume when nothing is set
  function prefill() {
    const c = S.g.config;
    if (c.sliders.every((l) => !l.length)) c.sliders[0] = ["master"];
  }

  function sliderTotal() {
    if (S.path === "none") return S.count;
    return Math.max(S.g.config.sliders.length, S.values.length, 1);
  }

  function nameOf(i) {
    const o = S.g.config.sliderOptions[String(i)];
    return (o && o.name) || `Slider ${i + 1}`;
  }

  function setName(i, v) {
    const c = S.g.config;
    const o = { ...(c.sliderOptions[String(i)] || {}) };
    if (v) o.name = v; else delete o.name;
    if (Object.keys(o).length) c.sliderOptions[String(i)] = o; else delete c.sliderOptions[String(i)];
  }

  // what a path changes in the draft. It runs again when the user picks another path
  function applyPath(p) {
    const c = S.g.config;
    S.path = p;
    if (p === "none") {
      if (!c.noBoard) S.count = 3;
      else S.count = Math.max(1, Math.min(MAX_SLIDERS, c.sliders.length));
      c.noBoard = true;
      c.hotkeys.keyboardSliders = true;
      ensureLen(S.count);
    } else {
      c.noBoard = false;
      c.hotkeys.keyboardSliders = S.origKeyboard;
    }
  }

  function setCount(n) {
    S.count = Math.max(1, Math.min(MAX_SLIDERS, n));
    ensureLen(S.count);
    trimTo(S.count);
  }

  // ---------- targets of one slider (same rules as the Sliders page) ----------

  function otherSlider(name, except) {
    return S.g.config.sliders.findIndex((l, i) => i !== except && l.some((t) => sameTarget(t, name)));
  }

  function toggleFor(i, name) {
    const lists = S.g.config.sliders;
    const list = lists[i];
    const cat = categoryOfTarget(name);
    if (cat) {
      const had = list.some((t) => categoryOfTarget(t) === cat);
      // a category belongs to one slider, and a slider follows one category
      lists.forEach((l, k) => {
        for (let n = l.length - 1; n >= 0; n--) {
          const c = categoryOfTarget(l[n]);
          if (c && (k === i || c === cat)) l.splice(n, 1);
        }
      });
      if (!had) list.unshift("deej." + cat);
      return;
    }
    const at = list.findIndex((t) => sameTarget(t, name));
    if (at >= 0) { list.splice(at, 1); return; }
    const other = otherSlider(name, i);
    if (other >= 0) {
      const ol = lists[other];
      ol.splice(ol.findIndex((t) => sameTarget(t, name)), 1);
    }
    list.push(name);
  }

  function pick(i) {
    openPickerFor({
      title: `Add to ${nameOf(i)}`, groups: true,
      list: () => S.g.config.sliders[i],
      toggle: (name) => toggleFor(i, name),
      where: (name) => { const o = otherSlider(name, i); return o >= 0 ? `on ${nameOf(o)}` : ""; },
      onClose: () => { if (S.open && S.id === "targets") render(); },
    });
  }

  // ---------- small builders ----------

  function switchLine(title, hint, checked, onchange) {
    const input = el("input", { type: "checkbox", class: "switch-input" });
    input.checked = !!checked;
    input.addEventListener("change", () => onchange(input.checked));
    return el("label", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, title), hint ? el("span", { class: "muted small block" }, hint) : null),
      input, el("span", { class: "switch" }));
  }

  function choiceCard(title, text, on, onclick) {
    return el("button", { type: "button", class: "setup-card", "aria-pressed": String(on), onclick },
      el("strong", {}, title), el("span", { class: "muted" }, text));
  }

  function note(text, bad) {
    return el("div", { class: "warning" + (bad ? " bad" : "") }, icon("alert"), el("span", {}, text));
  }

  function statusPill(cls, text) {
    return el("div", { class: "status " + cls }, el("span", { class: "dot" }), el("span", {}, text));
  }

  function linkButton(text, onclick) {
    return el("button", { type: "button", class: "setup-link", onclick }, text);
  }

  // one line of tiles for a list of targets (read only)
  function tiles(targets) {
    if (!targets.length) return el("span", { class: "empty" }, "Nothing assigned");
    return el("div", { class: "chips" }, targets.map((t) => appTile(t, null)));
  }

  function shown(v) { return S.g.config.invertSliders ? 1 - v : v; }

  // ---------- step: re-run ----------

  function renderRerun(box) {
    box.append(el("div", { class: "setup-choices" },
      choiceCard("Keep my settings", "The guide starts with your settings now.", S.keep === "keep", () => chooseKeep("keep")),
      choiceCard("Start fresh", "The guide starts with the default settings. deej nuts makes a backup of your old settings when you finish.", S.keep === "fresh", () => chooseKeep("fresh"))));
  }

  function chooseKeep(which) {
    if (S.keep !== which) {
      S.keep = which;
      S.fresh = which === "fresh";
      S.g = which === "fresh"
        ? { config: prep(clone(S.info.fresh)), autostart: false }
        : { config: prep(clone(saved.config)), autostart: saved.autostart };
      S.origKeyboard = !!S.g.config.hotkeys.keyboardSliders;
      S.path = S.g.config.noBoard ? "none" : "used";
      applyPath(S.path);
      S.importDone = "";
      applyAppearance(S.g.config.appearance);
    }
    next();
  }

  // ---------- step: path ----------

  function renderPath(box) {
    box.append(el("div", { class: "setup-choices three" },
      ...Object.entries(PATHS).map(([id, p]) => choiceCard(p.title, p.text, S.path === id, () => { applyPath(id); next(); }))));
    if (!S.rerun) {
      box.append(el("p", { class: "setup-skip" }, linkButton("Skip setup", skipSetup),
        el("span", { class: "muted small" }, " deej nuts keeps the default settings.")));
    }
  }

  async function skipSetup() {
    try {
      await api("/api/setup/skip", { method: "POST" });
      state.setupDone = true;
      close();
    } catch (e) { toast(e.message, true); }
  }

  // ---------- step: import (path 2) ----------

  function useUpstream(u) {
    const c = S.g.config;
    c.sliders = clone(u.sliders && u.sliders.length ? u.sliders : [[]]);
    c.invertSliders = !!u.invertSliders;
    if (u.comPort) c.comPort = u.comPort;
    if (u.baudRate > 0) c.baudRate = u.baudRate;
    const nr = (u.noiseReduction || "").toLowerCase();
    if (["low", "default", "high"].includes(nr)) c.noiseReduction = nr;
    S.importDone = "deej nuts copied the settings of your old sliders into the guide.";
    S.importError = "";
    next();
  }

  async function readFile(file) {
    if (!file) return;
    try {
      const text = await file.text();
      const u = await api("/api/setup/read", { method: "POST", body: text, headers: { "Content-Type": "text/plain" } });
      useUpstream(u);
    } catch (e) {
      S.importError = e.message;
      render();
    }
  }

  function renderImport(box) {
    const found = (S.info && S.info.upstream) || [];
    if (S.importError) box.append(note(S.importError, true));
    if (S.importDone) box.append(note(S.importDone));
    if (!found.length) box.append(el("p", { class: "muted" }, "deej nuts did not find old settings on this computer."));
    for (const u of found) {
      const meta = [u.comPort ? `Port ${u.comPort}` : "", u.baudRate ? `${u.baudRate} baud` : "", u.invertSliders ? "upside down" : ""].filter(Boolean).join(", ");
      box.append(el("div", { class: "card setup-found" },
        el("div", { class: "card-head" },
          el("div", { class: "text" }, el("strong", {}, "Found old settings"), el("span", { class: "muted small block config-path" }, u.path), meta ? el("span", { class: "muted small block" }, meta) : null),
          el("button", { class: "btn primary", onclick: () => useUpstream(u) }, "Use these sliders")),
        ...(u.sliders || []).map((t, i) => el("div", { class: "setup-map" }, el("span", { class: "setup-map-name" }, `Slider ${i + 1}`), tiles(t)))));
    }
    const input = el("input", { type: "file", accept: ".yaml,.yml,text/yaml", hidden: true, onchange: (e) => { readFile(e.target.files && e.target.files[0]); e.target.value = ""; } });
    box.append(el("div", { class: "row" },
      el("label", { class: "btn file-btn" }, "Choose a file", input),
      el("button", { class: "btn ghost", onclick: () => { S.importError = ""; next(); } }, "Start empty")));
  }

  // ---------- live board data ----------

  function startPoll() { stopPoll(); S.timer = setTimeout(poll, 0); }
  function stopPoll() { clearTimeout(S.timer); S.timer = null; }

  async function poll() {
    if (!S.open || S.busy) return;
    if (document.hidden) { S.timer = null; return; } // visibilitychange starts it again
    S.busy = true;
    try {
      const l = await api("/api/live");
      const wasSignature = JSON.stringify([S.connected, S.receiving, S.port, S.liveNoBoard]);
      const before = S.values;
      S.values = l.values || [];
      S.connected = !!l.connected;
      S.receiving = !!l.receiving;
      S.port = l.port || "";
      S.liveNoBoard = !!l.noBoard;
      if (S.connected) S.searchSince = 0;
      else if (!S.searchSince) S.searchSince = Date.now();
      const changedBoard = wasSignature !== JSON.stringify([S.connected, S.receiving, S.port, S.liveNoBoard]) || before.length !== S.values.length;
      if (S.id === "connect") { if (changedBoard || helpDue()) render(); }
      else if (S.id === "check") { if (S.flashOpen) { /* the board program card stays as it is */ } else if (changedBoard) render(); else paintBoard(before); }
      else if (S.id === "keys") paintKeysLive(before);
    } catch (e) { /* the next poll tries again */ }
    S.busy = false;
    if (S.open && (S.id === "connect" || S.id === "check" || S.id === "keys")) S.timer = setTimeout(poll, 150);
  }

  function helpDue() {
    return !S.helpShown && !!S.searchSince && Date.now() - S.searchSince > BOARD_HELP_MS;
  }

  // ---------- step: connect ----------

  async function loadGuidePorts() {
    try { await loadPorts("quiet"); } catch (e) { /* the list stays as it was */ }
    if (S.id === "connect") render();
  }

  async function guideDetect() {
    S.detecting = true; S.detectNote = ""; render();
    try {
      const found = await api("/api/detect", { method: "POST" });
      const boards = found.filter((r) => r.isDeej);
      if (boards.length) {
        S.g.config.comPort = boards[0].port;
        S.g.config.baudRate = boards[0].baudRate;
        S.detectNote = `Found a board on ${boards[0].port}. deej nuts uses it after you finish.`;
      } else {
        S.detectNote = "No port sends slider data. Make sure that the cable is connected and that the board has the deej program.";
      }
    } catch (e) { S.detectNote = e.message; }
    S.detecting = false;
    render();
  }

  function renderConnect(box) {
    const waitedLong = !S.connected && S.searchSince && Date.now() - S.searchSince > BOARD_HELP_MS;
    if (S.liveNoBoard && !S.connected) {
      box.append(statusPill("wait", "deej nuts does not look for a board now"),
        el("p", { class: "muted" }, "You turned the board off in your settings. deej nuts looks for your board after you finish setup."));
    } else if (S.connected && S.receiving) {
      const n = S.values.length;
      box.append(statusPill("ok", `Board found on ${S.port}. ${n} slider${n === 1 ? "" : "s"}.`));
    } else if (S.connected) {
      box.append(statusPill("wait", `Board found on ${S.port}. No data yet.`));
    } else {
      box.append(statusPill("wait", "Looking for your board"),
        el("p", { class: "muted" }, "Connect the board to the computer with a USB cable."));
    }
    S.helpShown = !!waitedLong && !S.liveNoBoard;
    if (S.helpShown) box.append(note("No board found. Use a USB cable that can send data. Try another USB port."));

    box.append(el("div", { class: "setup-more" },
      linkButton(S.showPorts ? "Hide the ports" : "Choose the port", () => { S.showPorts = !S.showPorts; if (S.showPorts) loadGuidePorts(); render(); })));
    if (S.showPorts) box.append(portsBlock());
    box.append(el("p", {}, linkButton("I have no board yet", () => { applyPath("none"); go("count"); })));
  }

  function portsBlock() {
    const c = S.g.config;
    const current = c.comPort || "auto";
    const list = ports;
    const options = [{ value: "auto", label: "Automatic (recommended)", hint: "finds the board automatically" }];
    for (const p of list) options.push({ value: p.name, label: p.name, hint: [p.product, p.likely ? "looks like an Arduino" : ""].filter(Boolean).join(", ") });
    if (current.toLowerCase() !== "auto" && !list.some((p) => p.name.toLowerCase() === current.toLowerCase())) options.push({ value: current, label: current, hint: "not connected" });
    return el("div", { class: "card setup-ports" },
      el("div", { class: "row" },
        dropdown({ label: "COM port", value: current.toLowerCase() === "auto" ? "auto" : current, options, onchange: (v) => { c.comPort = v; render(); } }),
        el("button", { class: "btn", onclick: loadGuidePorts }, icon("refresh"), "Refresh the list"),
        el("button", { class: "btn", disabled: S.detecting, onclick: guideDetect }, S.detecting ? "Looking" : "Find my board")),
      el("p", { class: "muted small" }, "deej nuts uses this port after you finish setup."),
      S.detectNote ? el("p", { class: "small" }, S.detectNote) : null);
  }

  // ---------- step: check the sliders ----------

  function renderCheck(box) {
    const n = S.values.length;
    if (!n) {
      box.append(statusPill("wait", "No slider data yet"),
        el("p", { class: "muted" }, "Go back and connect the board. A new board needs the deej program first."));
    } else {
      box.append(el("p", { class: "muted" }, "Move each slider. Does the right one move?"));
      box.append(el("div", { class: "setup-rows" }, S.values.map((v, i) => el("div", { class: "setup-row", id: `setupRow-${i}` },
        el("span", { class: "setup-row-name" }, `Slider ${i + 1}`),
        fader(`setupFader-${i}`, { class: "fader flat none" }),
        el("span", { class: "setup-row-pct", id: `setupPct-${i}` }, "-"),
        el("span", { class: "setup-tick", id: `setupTick-${i}`, "aria-hidden": "true" }, icon("check"))))));
      paintBoard([]);
      box.append(el("div", { class: "card" }, switchLine("Turn the sliders upside down", "Use this if the top of a slider reads 0.", S.g.config.invertSliders,
        (v) => { S.g.config.invertSliders = v; paintBoard(S.values); })));
      box.append(el("div", { class: "row" },
        el("button", { class: "btn primary", onclick: () => next() }, icon("check"), "Yes, all good"),
        el("button", { class: "btn", onclick: () => { S.askNo = true; render(); } }, "No, a slider is wrong")));
    }
    if (S.askNo || !n) box.append(flashBlock(!n));
    else if (S.path === "used") box.append(el("p", { class: "muted small" }, "Optional: get board lights and other new functions. ", linkButton("Program the board", openFlash)));
  }

  function flashBlock(noData) {
    const parts = [];
    parts.push(el("p", {}, noData
      ? "The board sends no slider data. Program the board with the deej program."
      : "A slider that does not move, or the wrong slider moves? Program the board again and select the pin of each slider."));
    if (S.path === "used") parts.push(el("p", { class: "muted small" }, "Optional: get board lights and other new functions."));
    parts.push(el("button", { class: "btn", onclick: openFlash }, "Program the board"));
    return el("div", { class: "card" }, ...parts);
  }

  // the Program a board card of the Board page moves into the guide while the user programs a board
  const flash = { parent: null, before: null };

  function openFlash() {
    const host = $("flashCard");
    if (!host) { toast("The board program is not available.", true); return; }
    S.flashOpen = true;
    render();
  }

  function putFlashBack() {
    const host = $("flashCard");
    if (flash.parent && host) {
      flash.parent.insertBefore(host, flash.before && flash.before.parentNode === flash.parent ? flash.before : null);
      host.hidden = !!(typeof draft !== "undefined" && draft && draft.config.noBoard);
    }
    flash.parent = null; flash.before = null;
  }

  function renderFlash(box) {
    const host = $("flashCard");
    if (!flash.parent) { flash.parent = host.parentNode; flash.before = host.nextSibling; }
    host.hidden = false;
    box.append(el("p", { class: "muted" }, S.path === "used"
      ? "Optional: get board lights and other new functions. Use the steps below."
      : "Program the board with the deej program. Use the steps below."),
      host,
      el("div", { class: "row" }, el("button", { class: "btn primary", onclick: () => { S.flashOpen = false; render(); } }, icon("up"), "Back to setup")));
  }

  // moves the faders of the check step (S.values are the raw positions)
  function paintBoard(before) {
    S.values.forEach((v, i) => {
      setFader($(`setupFader-${i}`), shown(v));
      const p = $(`setupPct-${i}`);
      if (p) p.textContent = Math.round(shown(v) * 100) + "%";
      if (before[i] != null && Math.abs(before[i] - v) > 0.02) S.moved[i] = true;
      const t = $(`setupTick-${i}`);
      if (t) t.classList.toggle("on", !!S.moved[i]);
    });
  }

  // ---------- step: count (path 3) ----------

  function renderCount(box) {
    const row = el("div", { class: "setup-count" },
      el("button", { class: "btn icon", "aria-label": "Fewer sliders", disabled: S.count <= 1, onclick: () => { setCount(S.count - 1); render(); } }, "-"),
      el("strong", { class: "setup-count-n", "aria-live": "polite" }, String(S.count)),
      el("button", { class: "btn icon", "aria-label": "More sliders", disabled: S.count >= MAX_SLIDERS, onclick: () => { setCount(S.count + 1); render(); } }, "+"));
    box.append(row, el("p", { class: "muted small" }, `Use 1 to ${MAX_SLIDERS} sliders. Every slider has its own keys.`));
  }

  // ---------- step: targets ----------

  function renderTargets(box) {
    prefill();
    const n = sliderTotal();
    ensureLen(n);
    const lists = S.g.config.sliders;
    box.append(el("div", { class: "setup-sliders" }, Array.from({ length: n }, (_, i) => {
      const targets = lists[i];
      const chips = targets.map((t) => appTile(t, () => { targets.splice(targets.indexOf(t), 1); render(); }));
      chips.push(el("button", { class: "app-tile add-tile", type: "button", title: "Add an app", "aria-label": `Add an app to ${nameOf(i)}`, onclick: () => pick(i) }, icon("plus")));
      const name = el("input", {
        type: "text", class: "slider-name", maxlength: "32", placeholder: `Slider ${i + 1}`, value: (S.g.config.sliderOptions[String(i)] || {}).name || "",
        "aria-label": `Name for slider ${i + 1}`, oninput: (e) => setName(i, e.target.value.trim()),
      });
      return el("div", { class: "slider setup-slider" }, name,
        targets.length ? null : el("span", { class: "empty" }, "Nothing assigned"),
        el("div", { class: "chips" }, chips));
    })));
    if (S.path === "none" && n > 0 && !lists[n - 1].length) {
      box.append(note("The last slider has no apps. When you finish, deej nuts removes it."));
    }
  }

  // ---------- step: keys (path 3) ----------

  function modText() {
    return S.g.config.hotkeys.sliderModifiers.split("+").map((m) => m[0].toUpperCase() + m.slice(1)).join("+");
  }

  function keyName(k) { return (k || "").toUpperCase(); }

  function renderKeys(box) {
    const h = S.g.config.hotkeys;
    const cols = (state.sliderKeys || []).slice(0, S.count);
    const mods = (m) => {
      let block = null; const warn = new Set();
      for (const c of cols) for (const k of c.slice(0, 2)) {
        const issue = shortcutIssue(m.split("+"), k);
        if (!issue) continue;
        if (issue.block) block = block || issue.text; else warn.add(issue.text);
      }
      return { block, warn: [...warn] };
    };
    const choices = MODIFIER_CHOICES.includes(h.sliderModifiers) ? MODIFIER_CHOICES : [h.sliderModifiers, ...MODIFIER_CHOICES];
    const dd = dropdown({
      label: "Modifier keys", value: h.sliderModifiers,
      options: choices.map((m) => {
        const r = mods(m);
        return { value: m, label: prettyHotkey(m), hint: m === "alt+shift" ? "Recommended" : r.block ? "Windows uses some of these keys" : r.warn.length ? `Can clash with ${r.warn.length} shortcut${r.warn.length === 1 ? "" : "s"}` : "" };
      }),
      onchange: (v) => { h.sliderModifiers = v; render(); },
    });
    const step = dropdown({
      label: "Step size", value: String(h.sliderStep),
      options: [1, 2, 5, 10].map((n) => ({ value: String(n), label: `${n}%`, hint: n === 5 ? "default" : "" })),
      onchange: (v) => { h.sliderStep = parseInt(v, 10); render(); },
    });
    box.append(el("div", { class: "card" },
      el("div", { class: "setting" }, el("div", { class: "text" }, el("strong", {}, "Modifier keys"), el("span", { class: "muted small block" }, "Hold these keys with the key of a slider.")), el("div", { class: "dd-slot" }, dd)),
      el("div", { class: "setting" }, el("div", { class: "text" }, el("strong", {}, "Step size"), el("span", { class: "muted small block" }, "How much one key push changes the volume.")), el("div", { class: "dd-slot" }, step))));
    const issue = mods(h.sliderModifiers);
    if (issue.block) box.append(note(issue.block, true));
    else if (issue.warn.length) box.append(note(issue.warn[0] + (issue.warn.length > 1 ? ` ${issue.warn.length - 1} more of these keys can clash with app shortcuts.` : "")));

    box.append(el("p", { class: "muted" }, "Try it. Hold the modifier keys and push a slider key. The slider on the screen moves."));
    box.append(el("div", { class: "setup-rows" }, cols.map((c, i) => {
      const f = fader(`setupKey-${i}`, { class: "fader flat" });
      const start = S.testValues[i] != null ? S.testValues[i] : 0.5;
      draggableFader(f, `${nameOf(i)} test`, start, (v) => { S.testValues[i] = v; });
      return el("div", { class: "setup-row keys" },
        el("span", { class: "setup-row-name" }, nameOf(i)),
        f,
        el("span", { class: "setup-keys" }, `${modText()}+${keyName(c[0])} louder, ${modText()}+${keyName(c[1])} softer`));
    })));
    if (state.platform !== "windows") box.append(el("p", { class: "muted small" }, "At this time, global shortcuts work only on Windows."));
  }

  const KEY_CODES = { ",": "Comma", ".": "Period", ";": "Semicolon", "/": "Slash", "'": "Quote", "-": "Minus", "=": "Equal" };
  function codeOf(ch) {
    if (/^[a-z]$/.test(ch)) return "Key" + ch.toUpperCase();
    if (/^[0-9]$/.test(ch)) return "Digit" + ch;
    return KEY_CODES[ch] || "";
  }

  // the test in the window: the same keys move the fader on the screen (the real keys work after the guide)
  function onKeyTest(e) {
    if (!S.open || S.id !== "keys") return;
    const h = S.g.config.hotkeys;
    const mods = h.sliderModifiers.split("+");
    const have = [e.ctrlKey && "ctrl", e.altKey && "alt", e.shiftKey && "shift", e.metaKey && "win"].filter(Boolean);
    if (mods.length !== have.length || !mods.every((m) => have.includes(m))) return;
    const cols = (state.sliderKeys || []).slice(0, S.count);
    for (let i = 0; i < cols.length; i++) {
      const dir = codeOf(cols[i][0]) === e.code ? 1 : codeOf(cols[i][1]) === e.code ? -1 : 0;
      if (!dir) continue;
      e.preventDefault();
      const v = Math.max(0, Math.min(1, Math.round(((S.testValues[i] != null ? S.testValues[i] : 0.5) + dir * h.sliderStep / 100) * 100) / 100));
      S.testValues[i] = v;
      const f = $(`setupKey-${i}`);
      setFader(f, v);
      if (f) f.setAttribute("aria-valuenow", String(Math.round(v * 100)));
      return;
    }
  }

  // a key that the program handles (global keys) moves the board value: show it
  function paintKeysLive(before) {
    S.values.forEach((v, i) => {
      if (before[i] != null && Math.abs(before[i] - v) > 0.005 && $(`setupKey-${i}`)) { S.testValues[i] = v; setFader($(`setupKey-${i}`), v); }
    });
  }

  // ---------- step: start (path 3) ----------

  function renderStart(box) {
    const h = S.g.config.hotkeys;
    const options = [
      { value: "current", label: "Use the current volume", text: "deej nuts changes nothing at start. The first key push starts from the volume of the app now." },
      { value: "remember", label: "Use the last positions", text: "deej nuts sets the sliders to where they were when it stopped. Master is not changed." },
      { value: "full", label: "Set apps to 100%", text: "deej nuts sets all apps to full volume at start. Master is not changed." },
    ];
    box.append(el("div", { class: "setup-choices three" }, options.map((o) =>
      choiceCard(o.label, o.text, h.sliderStart === o.value, () => { h.sliderStart = o.value; render(); }))));
  }

  // ---------- step: basics ----------

  function renderBasics(box) {
    const c = S.g.config;
    const a = c.appearance;
    const rows = [];
    if (state.platform === "windows") {
      rows.push(switchLine("Start deej nuts with Windows", "deej nuts starts in the system tray when you sign in.", S.g.autostart, (v) => { S.g.autostart = v; }));
    }
    rows.push(switchLine("Volume popup", "Show the volume on the screen when a slider changes.", c.automations.volumeOverlay !== false, (v) => { c.automations.volumeOverlay = v; }));
    box.append(el("div", { class: "card" }, ...rows));

    const preview = () => { applyAppearance(a); render(); };
    box.append(el("div", { class: "card" }, el("h3", {}, "Theme"),
      el("div", { class: "themes", role: "radiogroup", "aria-label": "Theme" }, THEMES.map((t) => el("button", {
        class: "theme-card", type: "button", role: "radio", "aria-checked": String(a.theme === t.value),
        onclick: () => { a.theme = t.value; preview(); },
      }, el("span", { class: `swatch sw-${t.value}` }, el("i"), el("i")), el("span", {}, t.label))))));
    box.append(el("div", { class: "card" }, el("h3", {}, "Accent color"),
      el("div", { class: "accents", role: "radiogroup", "aria-label": "Accent color" },
        el("button", { class: "accent-dot", type: "button", role: "radio", style: `background:${a.accentResolved || ACCENTS[0]}`,
          "aria-checked": String(a.accent === "system"), "aria-label": "Windows color", title: "Use the accent color of Windows",
          onclick: () => { a.accent = "system"; preview(); } }),
        ACCENTS.map((col) => el("button", { class: "accent-dot", type: "button", role: "radio", style: `background:${col}`,
          "aria-checked": String(a.accent.toLowerCase() === col), "aria-label": col,
          onclick: () => { a.accent = col; preview(); } })))));
    box.append(el("p", { class: "setup-safe" }, icon("lock"), el("span", {}, "Hearing protection is on. It stops a sudden loud master volume.")));
  }

  // ---------- step: summary ----------

  function finalConfig() {
    const c = clone(S.g.config);
    c.noBoard = S.path === "none";
    if (S.path === "none") { c.hotkeys.keyboardSliders = true; ensureLenOn(c, S.count); c.sliders.length = Math.max(S.count, 1); }
    return normalized(c);
  }
  function ensureLenOn(c, n) { while (c.sliders.length < n) c.sliders.push([]); }

  function renderSummary(box) {
    const c = finalConfig();
    const lines = [];
    lines.push(["Setup", S.path ? PATHS[S.path].title : ""]);
    if (S.path === "none") lines.push(["Board", "No board. You use the keyboard and the screen."]);
    else lines.push(["Board", c.comPort.toLowerCase() === "auto" ? "deej nuts finds the board by itself" : `Port ${c.comPort}`]);
    if (S.path === "none") {
      lines.push(["Keys", `${modText()} with the slider keys, ${c.hotkeys.sliderStep}% for each push`]);
      lines.push(["When deej starts", { current: "Use the current volume", remember: "Use the last positions", full: "Set apps to 100%" }[c.hotkeys.sliderStart]]);
    }
    if (state.platform === "windows") lines.push(["Start with Windows", S.g.autostart ? "On" : "Off"]);
    lines.push(["Volume popup", c.automations.volumeOverlay !== false ? "On" : "Off"]);
    lines.push(["Theme", (THEMES.find((t) => t.value === c.appearance.theme) || {}).label || c.appearance.theme]);
    box.append(el("div", { class: "card" }, ...lines.map(([k, v]) => el("div", { class: "setting" },
      el("div", { class: "text" }, el("strong", {}, k)), el("span", { class: "setup-sum" }, v)))));
    box.append(el("div", { class: "card" }, el("h3", {}, c.sliders.length === 1 ? "1 slider" : `${c.sliders.length} sliders`),
      ...c.sliders.map((t, i) => el("div", { class: "setup-map" }, el("span", { class: "setup-map-name" }, nameOf(i)), tiles(t)))));
    if (S.fresh) box.append(note("You chose to start fresh. deej nuts makes a backup of your old settings in your Downloads folder."));
  }

  async function finish() {
    if (S.finishing) return;
    S.finishing = true; renderFooter();
    try {
      const r = await api("/api/setup/finish", { method: "POST", body: JSON.stringify({ config: finalConfig(), autostart: !!S.g.autostart, fresh: S.fresh }) });
      state.setupDone = true;
      await loadState();
      close();
      toast(r && r.backup ? `Setup is done. Backup: ${r.backup.replace(/^.*[\\/]/, "")} in your Downloads folder.` : "Setup is done. deej nuts uses your settings now.");
    } catch (e) {
      toast(e.message, true);
    }
    S.finishing = false;
    if (S.open) renderFooter();
  }

  // ---------- the steps ----------

  const STEPS = [
    { id: "rerun", title: "Keep your settings or start fresh?", lead: "Choose how the guide starts.", show: () => S.rerun, render: renderRerun, valid: () => !!S.keep, hideNext: true },
    { id: "path", title: "What do you want to do?", lead: "Choose the one that fits you. You can change all settings later.", show: () => true, render: renderPath, valid: () => !!S.path },
    { id: "import", title: "Bring your old settings", lead: "deej nuts can use the sliders of the original deej.", show: () => S.path === "used", render: renderImport },
    { id: "connect", title: "Connect your board", lead: "Plug in your board. deej nuts finds it by itself.", show: isBoard, render: renderConnect, live: true },
    { id: "check", title: "Check the sliders", lead: "Make sure that each slider does the right thing.", show: isBoard, render: renderCheck, live: true },
    { id: "count", title: "How many sliders?", lead: "Choose how many sliders you want on the screen and on the keyboard.", show: () => S.path === "none", render: renderCount },
    { id: "targets", title: "What each slider controls", lead: "Add the apps that each slider controls. You can give a slider a name.", show: () => true, render: renderTargets },
    { id: "keys", title: "Your keys", lead: "Each slider has two keys: one for louder and one for softer.", show: () => S.path === "none", render: renderKeys, live: true },
    { id: "start", title: "When deej starts", lead: "Choose the volume that the sliders have when deej nuts starts.", show: () => S.path === "none", render: renderStart },
    { id: "basics", title: "Basics", lead: "Choose how deej nuts looks and starts.", show: () => true, render: renderBasics },
    { id: "summary", title: "Ready to finish", lead: "Check your choices. Nothing is saved until you select Finish.", show: () => true, render: renderSummary, last: true },
  ];

  function visible() { return STEPS.filter((s) => s.show()); }
  function current() { return STEPS.find((s) => s.id === S.id); }

  function go(id) {
    putFlashBack();
    S.id = id; S.flashOpen = false; S.askNo = false;
    if (id === "targets") prefill();
    render(true);
    window.scrollTo({ top: 0 });
    if (current().live) startPoll(); else stopPoll();
  }

  function next() {
    const list = visible();
    const at = list.findIndex((s) => s.id === S.id);
    if (at >= 0 && at < list.length - 1) go(list[at + 1].id);
  }

  function back() {
    const list = visible();
    const at = list.findIndex((s) => s.id === S.id);
    if (at > 0) go(list[at - 1].id);
  }

  // ---------- shell ----------

  const ui = {};

  function build() {
    ui.dots = el("div", { class: "setup-dots", role: "img" });
    ui.close = el("button", { class: "btn icon ghost", type: "button", "aria-label": "Leave setup", title: "Leave setup", onclick: () => leave() }, icon("x"));
    ui.title = el("h2", { id: "setupTitle" });
    ui.lead = el("p", { class: "muted" });
    ui.body = el("div", { class: "setup-body" });
    ui.back = el("button", { class: "btn", type: "button", onclick: back }, "Back");
    ui.skip = el("button", { class: "btn ghost", type: "button", onclick: next }, "Skip");
    ui.next = el("button", { class: "btn primary", type: "button", onclick: () => (current().last ? finish() : next()) }, "Next");
    root.replaceChildren(
      el("div", { class: "setup-top" },
        el("div", { class: "brand" }, el("span", { class: "logo", "aria-hidden": "true" }, icon("sliders")), el("strong", {}, "deej nuts setup")),
        ui.dots, ui.close),
      el("main", { class: "setup-main", "aria-labelledby": "setupTitle" }, ui.title, ui.lead, ui.body),
      el("footer", { class: "setup-foot" }, ui.back, el("div", { class: "grow" }), ui.skip, ui.next));
  }

  function renderFooter() {
    const s = current();
    const list = visible();
    const at = list.findIndex((x) => x.id === S.id);
    ui.back.disabled = at <= 0 || S.finishing;
    ui.skip.hidden = !!s.last || !!s.hideNext || s.id === "path";
    ui.next.hidden = !!s.hideNext;
    ui.next.disabled = (s.valid && !s.valid()) || S.finishing;
    ui.next.textContent = s.last ? (S.finishing ? "Saving" : "Finish") : "Next";
    ui.dots.setAttribute("aria-label", `Step ${at + 1} of ${list.length}`);
    ui.dots.replaceChildren(...list.map((x, i) => el("span", { class: "setup-dot" + (i === at ? " on" : i < at ? " done" : "") })));
  }

  function render(animate) {
    const s = current();
    if (!s) return;
    ui.title.textContent = s.title;
    ui.lead.textContent = s.lead || "";
    ui.lead.hidden = !s.lead || (s.id === "check" && S.flashOpen);
    if (s.id === "check" && S.flashOpen) ui.title.textContent = "Program the board";
    putFlashBack();
    ui.body.replaceChildren();
    if (s.id === "check" && S.flashOpen) renderFlash(ui.body); else s.render(ui.body);
    renderFooter();
    // the footer of the flash view has its own button; Next and Back stay for the step
    if (animate) enter(ui.body.parentNode, "0.5rem");
    ui.skip.hidden = ui.skip.hidden || (s.id === "check" && S.flashOpen);
    hydrateIcons(root);
  }

  // ---------- open and close ----------

  async function open({ rerun }) {
    if (S.open) return;
    try {
      S.info = await api("/api/setup");
    } catch (e) { toast(e.message, true); return; }
    S.rerun = !!rerun;
    S.fresh = false; S.keep = ""; S.count = 3;
    S.values = []; S.connected = false; S.receiving = false; S.port = ""; S.searchSince = 0; S.helpShown = false;
    S.showPorts = false; S.detectNote = ""; S.importError = ""; S.importDone = ""; S.moved = {}; S.testValues = {};
    S.g = { config: prep(clone(saved.config)), autostart: saved.autostart };
    S.origKeyboard = !!S.g.config.hotkeys.keyboardSliders;
    S.path = rerun ? (S.g.config.noBoard ? "none" : "used") : "";
    if (S.path) applyPath(S.path);
    S.open = true;
    build();
    root.hidden = false;
    document.documentElement.classList.add("setup-open");
    window.scrollTo({ top: 0 });
    go(rerun ? "rerun" : "path");
  }

  // the guide closes. Nothing is saved: the settings page keeps the saved settings
  function close() {
    S.open = false;
    stopPoll();
    putFlashBack();
    root.hidden = true;
    root.replaceChildren();
    document.documentElement.classList.remove("setup-open");
    if (saved) applyAppearance(saved.config.appearance);
    window.scrollTo({ top: 0 });
  }

  async function leave() {
    if (S.finishing) return;
    const choice = await confirmDialog({
      title: "Leave setup?", text: "Nothing is saved.",
      buttons: [{ label: "Stay", value: "stay", cls: "ghost" }, { label: "Leave setup", value: "leave", cls: "danger" }],
    });
    if (choice === "leave") close();
  }

  // a hidden window does no polling; it starts again when the window shows and a live step is open
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) { stopPoll(); return; }
    if (S.open && current().live && S.timer === null) startPoll();
  });

  // Esc asks to leave, unless a picker, menu or dialog is open (they use Esc first)
  document.addEventListener("keydown", (e) => {
    if (!S.open) return;
    if (e.key === "Escape") {
      if (openDropdown || document.querySelector(".modal-backdrop.open")) return;
      e.preventDefault();
      leave();
      return;
    }
    onKeyTest(e);
  }, true);

  window.deejSetup = { open };
})();
