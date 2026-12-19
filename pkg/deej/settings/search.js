"use strict";

// Settings search. The first part has pure functions (normalize, damerauLevenshtein, matchWord,
// scoreItem, search). They have no DOM code, so scripts/test-search.mjs can test them with Node.
// The second part builds the index from the page and runs the search box in the side menu.

(function (root) {
  // ---------- pure functions ----------

  // lower case, no accents, and everything that is not a letter or digit becomes a space.
  // The result has the same length as the input, so match positions fit the original text.
  function normalize(s) {
    s = String(s == null ? "" : s).toLowerCase();
    let out = "";
    for (let i = 0; i < s.length; i++) {
      const base = s[i].normalize("NFD")[0] || " ";
      out += /[a-z0-9]/.test(base) ? base : " ";
    }
    return out;
  }

  function tokens(norm) {
    const list = [];
    const re = /[a-z0-9]+/g;
    let m;
    while ((m = re.exec(norm))) list.push({ w: m[0], start: m.index });
    return list;
  }

  // Damerau-Levenshtein distance (optimal string alignment): insert, delete, replace, swap
  function damerauLevenshtein(a, b) {
    const n = a.length, m = b.length;
    if (!n) return m;
    if (!m) return n;
    const d = [];
    for (let i = 0; i <= n; i++) { d.push(new Array(m + 1).fill(0)); d[i][0] = i; }
    for (let j = 0; j <= m; j++) d[0][j] = j;
    for (let i = 1; i <= n; i++) {
      for (let j = 1; j <= m; j++) {
        const cost = a[i - 1] === b[j - 1] ? 0 : 1;
        d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + cost);
        if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) {
          d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
        }
      }
    }
    return d[n][m];
  }

  // the number of typing mistakes that we accept in a query word
  function allowedDistance(len) {
    if (len >= 8) return 2;
    if (len >= 4) return 1;
    return 0;
  }

  function mergeRanges(r) {
    r = r.slice().sort((x, y) => x[0] - y[0]);
    const out = [];
    for (const x of r) {
      const last = out[out.length - 1];
      if (last && x[0] <= last[1]) last[1] = Math.max(last[1], x[1]);
      else out.push([x[0], x[1]]);
    }
    return out;
  }

  // How well does the query word q match the text word w? Returns { score 0..1, ranges } or null.
  // Ranges are character ranges in w. Tries, in this order: exact, prefix, inside the word,
  // a small typing mistake (also on the start of a longer word), then the letters in order.
  function matchWord(q, w, opts) {
    const o = opts || {};
    if (!q || !w) return null;
    if (q === w) return { score: 1, kind: "exact", ranges: [[0, w.length]] };
    if (q.length === 1) {
      return w[0] === q ? { score: 0.5, kind: "prefix", ranges: [[0, 1]] } : null;
    }
    if (w.startsWith(q)) return { score: 0.8 + 0.1 * (q.length / w.length), kind: "prefix", ranges: [[0, q.length]] };
    if (q.length >= 3) {
      const at = w.indexOf(q);
      if (at > 0) return { score: 0.55, kind: "inside", ranges: [[at, at + q.length]] };
    }
    const limit = allowedDistance(q.length);
    if (limit > 0) {
      let best = null;
      const dFull = damerauLevenshtein(q, w);
      if (dFull <= limit) best = { score: 0.78 - 0.15 * dFull, kind: "fuzzy", ranges: [[0, w.length]] };
      if (w.length > q.length) { // a typo in a word that the user did not finish
        const head = w.slice(0, q.length);
        const dHead = damerauLevenshtein(q, head);
        if (dHead <= limit) {
          const s = 0.7 - 0.15 * dHead;
          if (!best || s > best.score) best = { score: s, kind: "fuzzy", ranges: [[0, head.length]] };
        }
      }
      if (best) return best;
    }
    if (!o.noSubsequence && q.length >= 3 && w[0] === q[0] && q.length / w.length >= 0.4) {
      const ranges = [];
      let at = 0;
      for (const ch of q) {
        const found = w.indexOf(ch, at);
        if (found < 0) return null;
        ranges.push([found, found + 1]);
        at = found + 1;
      }
      return { score: 0.3 + 0.3 * (q.length / w.length), kind: "subseq", ranges: mergeRanges(ranges) };
    }
    return null;
  }

  // Ranking tiers (best first): whole word in the title > start of a title word > exact keyword >
  // start of a keyword > word in the group or description > typo (edit distance) > letters in order.
  // The tiers do not overlap, so a weak kind of match in a strong field never beats a strong kind.
  const TIER = {
    label: { exact: 1, prefix: 0.85, inside: 0.5, fuzzy: 0.6 },
    extra: { exact: 0.75, prefix: 0.65, inside: 0.35, fuzzy: 0.5 },
    group: { exact: 0.55, prefix: 0.5, inside: 0.3, fuzzy: 0.4 },
    hint: { exact: 0.55, prefix: 0.5, inside: 0.3, fuzzy: 0.4 },
  };
  const FIELDS = ["label", "extra", "group", "hint"];
  const MIN_WORD_SCORE = 0.2;

  function tierScore(field, m) {
    if (m.kind === "subseq") return 0.2 + (m.score - 0.3) / 6; // 0.2 .. 0.25, below every other tier
    const t = TIER[field];
    if (m.kind === "prefix") return t.prefix + (m.score - 0.8) * 0.2; // longer share of the word is a bit better
    if (m.kind === "fuzzy") return t.fuzzy * m.score;
    return t[m.kind];
  }

  // Small tie-break boost per element id: the main rows win over rows with the same words on a side page.
  const BOOST = { comPort: 0.1, autostart: 0.08, startInTray: 0.05, openLogs: 0.05, flashCard: -0.05, uninstall: -0.03 };

  // an item: { page, pageLabel, group, label, hint, extra, ... }. Token lists are cached on the item.
  function prepare(item) {
    if (item._p) return item._p;
    const f = (s) => tokens(normalize(s));
    item._p = {
      label: f(item.label), group: f((item.group || "") + " " + (item.pageLabel || "")),
      hint: f(item.hint), extra: f(item.extra), labelNorm: normalize(item.label),
    };
    return item._p;
  }

  function queryWords(query) {
    return Array.isArray(query) ? query : tokens(normalize(query)).map((t) => t.w);
  }

  // Score of one item for a query. Returns null when a query word matches nothing.
  // { score, ranges } where ranges are character ranges in item.label to highlight.
  function scoreItem(item, query, noSubsequence) {
    const words = queryWords(query);
    if (!words.length) return null;
    const p = prepare(item);
    let total = 0;
    const ranges = [];
    for (const q of words) {
      let best = 0, bestRanges = null;
      for (const field of FIELDS) {
        for (const t of p[field]) {
          if (q.length === 1 && field !== "label") continue;
          const m = matchWord(q, t.w, { noSubsequence: noSubsequence || field === "hint" });
          if (!m) continue;
          const s = tierScore(field, m);
          if (s > best) {
            best = s;
            bestRanges = field === "label" ? m.ranges.map(([a, b]) => [a + t.start, b + t.start]) : null;
          }
        }
      }
      if (best < MIN_WORD_SCORE) return null;
      total += best;
      if (bestRanges) ranges.push(...bestRanges);
    }
    let score = total / words.length;
    const joined = words.join(" ");
    if (p.labelNorm.includes(joined)) score += 0.15;
    if (p.label.length && p.label[0].w.startsWith(words[0])) score += 0.05;
    score += BOOST[item.id] || 0;
    return { score, ranges: mergeRanges(ranges) };
  }

  // the best items for a query, best first: [{ item, score, ranges }]
  function search(index, query, limit) {
    const words = queryWords(query);
    if (!words.length) return [];
    // Letters-in-order matches are noise when something better matched, so they run only as a last try.
    let found = [];
    for (const noSubsequence of [true, false]) {
      index.forEach((item, order) => {
        const r = scoreItem(item, words, noSubsequence);
        if (r) found.push({ item, score: r.score, ranges: r.ranges, order });
      });
      if (found.length) break;
    }
    found.sort((a, b) => b.score - a.score || a.order - b.order);
    return found.slice(0, limit || 8);
  }

  const lib = { normalize, tokens, damerauLevenshtein, matchWord, scoreItem, search, mergeRanges };
  if (typeof module !== "undefined" && module.exports) module.exports = lib;
  root.DeejSearch = lib;

  if (typeof document === "undefined") return;

  // ---------- words that people type, for each setting (by element id) ----------

  const KEYWORDS = {
    smoothVolume: "hearing ears ear loud loudness safety protect protection volume jump fade ramp reconnect gentle",
    rampSeconds: "hearing ears safety protection ramp seconds time fade duration",
    rampPickup: "hearing ears loud safety protection confirm louder pickup wiggle",
    followDeviceChange: "hearing safety speakers headset headphones output device switch master",
    volumeOverlay: "osd overlay hud notification on screen hide",
    overlayShow: "popup show all sliders moved only osd overlay every",
    overlayLook: "popup look style theme skin auto system mac macos classic windows 10 11 linux gnome kde plasma cinnamon mint steam deck gaming mode osd overlay appearance design",
    overlayPercent: "popup percent number show hide volume level",
    positionAuto: "popup position like the look natural place auto",
    overlayDirection: "popup direction horizontal vertical rows columns mixer layout osd overlay",
    overlaySpacing: "popup space spacing gap between sliders rows columns distance osd overlay",
    overlaySize: "popup size small normal large big bigger smaller scale zoom osd overlay",
    overlayOpacity: "popup opacity transparent transparency see through fade alpha osd overlay",
    overlaySeconds: "popup time seconds duration how long stays on screen hide delay timeout osd overlay",
    popupSliders: "popup short name shortname abbreviation letter hide show slider osd overlay",
    overlayMonitor: "popup show on screen monitor display which second osd overlay active window",
    positionPicker: "place corner top bottom left right center screen monitor location preview",
    comPort: "port com usb serial connect cable device board",
    baudRate: "speed baud serial usb port com",
    autoReconnect: "reconnect port com usb serial connection retry cable",
    noiseReduction: "noise jitter jumpy flicker filter noisy shaking smooth",
    boardLights: "led light lights blink lamp l tx rx board arduino dark off mode modes activity flash data always",
    testing: "test debug diagnose monitor virtual",
    healthStats: "health quality errors diagnostics status noise",
    modesIntro: "mode modes profile profiles scene scenes preset presets focus gaming game movie night call stream limit limits max maximum volume auto switch lock",
    obsCard: "obs studio stream streaming websocket connect input scene source audio host port password",
    vmCard: "voicemeeter vb audio strip bus gain db mixer virtual",
    outputsCard: "send output outputs http mqtt osc webhook url broker topic home assistant lights light dimmer slider value api network",
    modesAdd: "mode modes profile scene preset template focus gaming movie night call stream add new create limit max volume",
    addAppOutput: "app apps program per app sound output audio device speakers headphones play different other route spotify game discord",
    micPushHotkey: "microphone mic push talk mute hold key walkie ptt hotkey shortcut keys keyboard",
    micPushMode: "microphone mic push talk mute hold mode ptt",
    addAppCard: "add app focus focused front current window slider assign hotkey shortcut keys keyboard",
    addFocusedHotkey: "add app focus focused front current window slider assign hotkey shortcut keys keyboard",
    addFocusedSlider: "add app focus focused front current window slider assign choose",
    micMuteHotkey: "microphone mic mute unmute silence talk hotkey shortcut keys keyboard",
    outputHotkey: "sound output audio device speakers headphones switch change hotkey shortcut keys",
    copyDiagnostics: "diagnostics copy report bug problem support log debug",
    nextModeHotkey: "mode modes next switch cycle hotkey shortcut keys keyboard",
    previousModeHotkey: "mode modes previous back switch cycle hotkey shortcut keys keyboard",
    pauseHotkey: "hotkey shortcut keys keyboard pause resume combo key",
    keyboardSliders: "hotkey shortcut keys laptop keyboard no board off connected",
    sliderModifiers: "hotkey shortcut keys ctrl alt shift windows modifier laptop",
    sliderStart: "hotkey shortcut keys start startup remember volume current full laptop",
    noBoard: "laptop no board without board keyboard only",
    sliderStep: "hotkey shortcut keys steps size laptop",
    themes: "dark light color colour mode night day system brightness contrast",
    accents: "color colour dark light theme highlight",
    sliderLayout: "vertical horizontal direction orientation",
    touchMode: "touchscreen finger tablet big",
    scale: "size zoom bigger smaller text font",
    splash: "splash loading startup logo",
    splashDelay: "splash loading startup logo wait",
    autostart: "startup start boot login windows run automatically logon",
    startInTray: "startup boot login tray hidden minimized window",
    updateCheck: "update upgrade version new release download",
    checkUpdate: "update upgrade version new release download",
    backup: "backup restore export import save config zip yaml",
    importFile: "backup restore export import config zip yaml",
    importDeejFile: "import original deej config yaml slider_mapping migrate old deej transfer",
    openFolder: "config folder files yaml directory",
    uninstall: "remove delete uninstall",
    notifications: "notification notifications toast popup pop-up message alert silent mute quiet hide",
    skipUpdate: "update skip ignore hide version later",
    runSetup: "setup set up wizard guide first time first run again reset default defaults restore factory clear all settings start fresh",
    openLogs: "log logs folder error problem debug file",
    userGuide: "help guide manual docs documentation how to",
    reportProblem: "help bug issue report problem feedback github support",
    rescan: "refresh apps audio scan session detect",
    sessionRefresh: "refresh apps audio scan session detect",
    notifyNewApps: "notification toast notify alert join",
    suggestSimilar: "suggest recommend similar music",
    matchNewApps: "memory remember volume new app start later",
    globalCurve: "log linear curve logarithmic response taper",
    globalDeadzone: "deadzone dead zone worn jitter ends",
    modeSliderEnds: "mode selector slider shorter top bottom ends zones travel",
    invertSliders: "invert reverse flip upside down direction",
    flashCard: "flash firmware arduino upload program board install write nano lights led tx rx",
    remembered: "saved choices forget remember ignored approved",
    changelog: "changelog news release notes history version",
    automationRows: "category games music voice browsers automatic new apps join",
    slidersView: "simple full view",
    sliders: "slider name rename assign app target control master mic device card",
  };
  const LABELS = { checkUpdate: "Look for updates now" }; // rows whose title is not fixed text
  const KEEP_HIDDEN = new Set(["rampRow", "splashDelayRow"]); // rows that show only when a switch is on

  // ---------- the index ----------

  function textOf(n) { return n ? n.textContent.replace(/\s+/g, " ").trim() : ""; }

  function keyOf(row) {
    if (row.id && KEYWORDS[row.id]) return row.id;
    for (const n of row.querySelectorAll("[id]")) if (KEYWORDS[n.id]) return n.id;
    for (let n = row.parentElement; n; n = n.parentElement) if (n.id && KEYWORDS[n.id]) return n.id;
    return "";
  }

  function buildIndex() {
    const items = [];
    for (const sec of document.querySelectorAll("section.page")) {
      const nav = document.querySelector(`.nav[data-page="${sec.dataset.page}"] .nav-label`);
      const pageLabel = textOf(nav) || sec.dataset.page;
      const add = (row, label, group, hint) => {
        const key = keyOf(row);
        items.push({
          page: sec.dataset.page, pageLabel, group: group || "", label: LABELS[key] || label, hint: hint || "",
          extra: KEYWORDS[key] || "", id: key, el: row,
        });
      };
      for (const row of sec.querySelectorAll(".setting, label.field, .card")) {
        if (row.closest("#sliders, #pending, #modesList, #outputsList")) continue;
        const hiddenAt = row.closest("[hidden]");
        if (hiddenAt && hiddenAt !== sec && !KEEP_HIDDEN.has(row.id)) continue;
        if (row.classList.contains("card")) {
          if (row.querySelector(".setting, label.field")) continue;
          const label = textOf(row.querySelector("h3"));
          if (label) add(row, label, "", "");
          continue;
        }
        const label = textOf(row.querySelector(".text strong")) || textOf(row.querySelector(":scope > span"));
        if (!label) continue;
        const card = row.closest(".card");
        const hintNode = row.querySelector(".muted.small.block:not(.config-path)");
        add(row, label, textOf(card && card.querySelector("h3")), textOf(hintNode));
      }
    }
    const sliders = document.querySelector('section.page[data-page="sliders"]');
    if (sliders) {
      const synthetic = (id, label, hint) => {
        const n = $(id);
        if (n) items.push({ page: "sliders", pageLabel: "Sliders", group: "", label, hint, extra: KEYWORDS[id] || "", id, el: n });
      };
      synthetic("sliders", "Slider cards", "Select what each slider controls. Give a slider a name.");
      synthetic("slidersView", "Simple or full view", "");
    }
    return items;
  }

  // ---------- the search box ----------

  const box = $("search"), input = $("searchInput"), list = $("searchList"), btn = $("searchBtn");
  if (!box || !input || !list) return;
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)");
  let index = [], results = [], active = -1, hideTimer = null;

  const collapsed = () => document.documentElement.classList.contains("nav-collapsed");

  function placeList() {
    const r = input.getBoundingClientRect();
    const width = Math.min(Math.max(r.width, 22 * 16), window.innerWidth - 16);
    list.style.left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8)) + "px";
    list.style.top = r.bottom + 4 + "px";
    list.style.width = width + "px";
  }

  function highlighted(text, ranges) {
    const out = [];
    let at = 0;
    for (const [a, b] of ranges) {
      if (a > at) out.push(text.slice(at, a));
      out.push(el("mark", {}, text.slice(a, b)));
      at = b;
    }
    if (at < text.length) out.push(text.slice(at));
    return out;
  }

  function setActive(i) {
    active = i;
    list.querySelectorAll(".search-item").forEach((n, k) => {
      n.classList.toggle("active", k === i);
      n.setAttribute("aria-selected", String(k === i));
    });
    const n = list.children[i];
    if (n) input.setAttribute("aria-activedescendant", n.id); else input.removeAttribute("aria-activedescendant");
  }

  function closeList() {
    list.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
    active = -1;
  }

  function render() {
    const q = input.value.trim();
    if (!q) { closeList(); return; }
    results = search(index, q, 8);
    if (!results.length) {
      list.replaceChildren(el("div", { class: "search-empty" },
        el("strong", {}, "No results"),
        el("span", { class: "muted small block" }, "Try a different word, for example \"port\", \"dark\" or \"keys\".")));
    } else {
      list.replaceChildren(...results.map((r, i) => el("div", {
        class: "search-item", role: "option", id: "searchItem" + i, "aria-selected": "false",
        onmousedown: (e) => e.preventDefault(),
        onclick: () => choose(r.item),
        onmousemove: () => { if (active !== i) setActive(i); },
      },
        el("span", { class: "search-label" }, highlighted(r.item.label, r.ranges)),
        el("span", { class: "search-path muted small" }, r.item.group && r.item.group !== r.item.label ? `${r.item.pageLabel} › ${r.item.group}` : r.item.pageLabel))));
    }
    placeList();
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
    setActive(results.length ? 0 : -1);
  }

  // a row that is hidden now (it depends on a switch) points to the row that shows it
  function visibleTarget(node) {
    if (node.offsetParent !== null || getComputedStyle(node).position === "fixed") return node;
    for (let s = node.previousElementSibling; s; s = s.previousElementSibling) {
      if (s.classList.contains("setting") && s.offsetParent !== null) return s;
    }
    return node.closest(".card") || node;
  }

  function choose(item) {
    closeList();
    input.value = "";
    input.blur();
    box.classList.remove("open");
    showPage(item.page);
    setTimeout(() => {
      const target = visibleTarget(item.el);
      const head = document.querySelector(`section.page[data-page="${item.page}"] .page-head`);
      const offset = $("topbar").offsetHeight + (head ? head.offsetHeight : 0) + 12;
      const top = Math.max(0, window.scrollY + target.getBoundingClientRect().top - offset);
      window.scrollTo({ top, behavior: reduced.matches ? "auto" : "smooth" });
      target.classList.remove("search-hit");
      void target.offsetWidth; // restart the animation when it is chosen twice
      target.classList.add("search-hit");
      setTimeout(() => target.classList.remove("search-hit"), 1250);
    }, 80);
  }

  function open() {
    clearTimeout(hideTimer);
    index = buildIndex();
    if (collapsed()) {
      const r = btn.getBoundingClientRect();
      box.classList.add("open");
      input.style.left = r.right + 8 + "px";
      input.style.top = r.top + (r.height - input.offsetHeight) / 2 + "px";
    }
    input.focus();
    input.select();
    if (input.value.trim()) render();
  }

  btn.addEventListener("click", open);
  input.addEventListener("focus", () => { index = buildIndex(); });
  input.addEventListener("input", render);
  input.addEventListener("blur", () => {
    hideTimer = setTimeout(() => { closeList(); box.classList.remove("open"); }, 120);
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (list.hidden) { render(); return; }
      if (!results.length) return;
      setActive((active + (e.key === "ArrowDown" ? 1 : -1) + results.length) % results.length);
    } else if (e.key === "Enter") {
      e.preventDefault();
      const r = results[active];
      if (r && !list.hidden) choose(r.item);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      if (!list.hidden) closeList(); else { input.value = ""; input.blur(); }
    }
  });
  window.addEventListener("resize", () => { if (!list.hidden) placeList(); });
  window.addEventListener("scroll", () => { if (!list.hidden) placeList(); }, { passive: true });

  document.addEventListener("keydown", (e) => {
    const typing = (n) => n && (/^(INPUT|TEXTAREA|SELECT)$/.test(n.tagName) || n.isContentEditable);
    const modalOpen = document.documentElement.classList.contains("lock");
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "f") {
      if (modalOpen) return;
      e.preventDefault();
      open();
    } else if (e.key === "/" && !e.ctrlKey && !e.metaKey && !e.altKey && !typing(document.activeElement) && !modalOpen) {
      e.preventDefault();
      open();
    }
  }, true);
})(typeof window !== "undefined" ? window : globalThis);
