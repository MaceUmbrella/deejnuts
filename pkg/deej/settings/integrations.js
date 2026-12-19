"use strict";

// the Other apps page: OBS, Voicemeeter and "send slider values". The settings are in
// draft.config.obs and draft.config.outputs and are saved with the normal Save button.
// The status lines are runtime state from /api/integrations.

let integ = { obs: { enabled: false, connected: false, text: "" }, voicemeeter: { supported: false, installed: false, text: "" }, outputs: [] };
let obsInputList = { connected: false, inputs: [] };
const MAX_OUTPUTS = 32;

// the extra targets of the slider picker: OBS inputs and Voicemeeter strips and buses
function otherAppTargets() {
  const out = [];
  if (obsInputList.connected) {
    for (const name of obsInputList.inputs) out.push({ value: "obs:" + name, label: "OBS: " + name, hint: "" });
  }
  if (integ.voicemeeter.supported && integ.voicemeeter.installed) {
    for (const kind of ["strip", "bus"]) {
      for (let n = 0; n < 8; n++) out.push({ value: `vm:${kind}${n}`, label: `Voicemeeter: ${kind === "strip" ? "Strip" : "Bus"} ${n + 1}`, hint: "" });
    }
  }
  return out;
}

async function loadIntegrations() {
  try { integ = await api("/api/integrations"); } catch (e) { return; }
  integ.outputs = integ.outputs || [];
  paintIntegrationStatus();
  try { obsInputList = await api("/api/obs/inputs"); obsInputList.inputs = obsInputList.inputs || []; } catch (e) { obsInputList = { connected: false, inputs: [] }; }
}

function setStatusLine(node, ok, text) {
  node.textContent = text;
  node.className = "small status-line " + (ok === true ? "ok-text" : ok === false ? "bad-text" : "muted");
}

function paintIntegrationStatus() {
  const savedObs = saved && saved.config.obs;
  const obsNode = $("obsStatus");
  if (!savedObs || !savedObs.enabled) setStatusLine(obsNode, null, "OBS is off.");
  else setStatusLine(obsNode, integ.obs.connected, integ.obs.connected ? "Connected to OBS." : integ.obs.text || "Not connected.");

  const vm = integ.voicemeeter;
  if (!vm.supported) setStatusLine($("vmStatus"), null, "Voicemeeter works on Windows only.");
  else setStatusLine($("vmStatus"), vm.installed ? true : null, vm.installed ? vm.text + "." : "Voicemeeter is not installed.");

  document.querySelectorAll("#outputsList .output-row").forEach((row, i) => paintOutputStatus(row, i));
}

function outputSame(a, b) { return JSON.stringify(a) === JSON.stringify(b); }

function paintOutputStatus(row, i) {
  const node = row.querySelector(".output-status");
  const mine = draft.config.outputs[i];
  const savedRow = saved.config.outputs[i];
  if (!savedRow || !outputSame(mine, savedRow)) { setStatusLine(node, null, "Save to use this output."); return; }
  const st = integ.outputs[i];
  if (!st || st.state === "idle") setStatusLine(node, null, "Nothing sent yet. Move the slider.");
  else if (st.state === "ok") setStatusLine(node, true, "Sending works.");
  else setStatusLine(node, false, "Problem: " + st.message + ".");
}

function newOutput(type) {
  const base = { slider: 0, type };
  if (type === "mqtt") return { ...base, broker: "localhost:1883", topic: "deej/slider/0", username: "", password: "", retain: false };
  if (type === "osc") return { ...base, host: "127.0.0.1:9000", address: "/deej/slider/0" };
  return { ...base, url: "", method: "GET", body: "" };
}

function renderIntegrations() {
  if (!draft) return;
  const o = draft.config.obs;
  switchRow("obsEnabled", o.enabled);
  for (const [id, key] of [["obsHost", "host"], ["obsPort", "port"], ["obsPassword", "password"]]) {
    const n = $(id);
    if (document.activeElement !== n) n.value = o[key];
  }
  renderOutputs2();
  paintIntegrationStatus();
}

function renderOutputs2() {
  const list = $("outputsList");
  const outputs = draft.config.outputs;
  $("addOutput").disabled = outputs.length >= MAX_OUTPUTS;
  list.replaceChildren();
  if (!outputs.length) list.append(el("p", { class: "muted small" }, "No outputs yet."));
  outputs.forEach((out, i) => {
    const text = (label, key, opts = {}) => el("label", { class: "field" }, el("span", {}, label),
      el("input", {
        type: opts.password ? "password" : "text", value: out[key] || "", maxlength: opts.max || "300", autocomplete: "off", spellcheck: "false",
        placeholder: opts.placeholder || "",
        oninput: (e) => { out[key] = e.target.value; changed(); paintOutputStatus(row, i); },
      }));
    const fields = [];
    if (out.type === "http") {
      fields.push(
        text("Web address", "url", { placeholder: "http://localhost:8080/volume/{value}" }),
        el("div", { class: "field" }, el("span", {}, "Method"), dropdown({
          value: out.method || "GET", label: "Method", options: [{ value: "GET", label: "GET" }, { value: "POST", label: "POST" }],
          onchange: (v) => { out.method = v; renderOutputs2(); paintIntegrationStatus(); changed(); },
        })),
      );
      if ((out.method || "GET") === "POST") fields.push(text("Body", "body", { placeholder: '{"level": {value}}', max: "1000" }));
    } else if (out.type === "mqtt") {
      fields.push(
        text("Broker (host:port)", "broker", { placeholder: "localhost:1883" }),
        text("Topic", "topic", { placeholder: "deej/slider/0" }),
        text("User name (optional)", "username"),
        text("Password (optional)", "password", { password: true }),
        el("label", { class: "setting" }, el("div", { class: "text" }, el("strong", {}, "Retain the message")),
          el("input", { type: "checkbox", class: "switch-input", checked: !!out.retain, onchange: (e) => { out.retain = e.target.checked; changed(); paintOutputStatus(row, i); } }),
          el("span", { class: "switch" })),
      );
    } else {
      fields.push(
        text("Host (host:port)", "host", { placeholder: "127.0.0.1:9000" }),
        text("OSC address", "address", { placeholder: "/deej/slider/0" }),
      );
    }

    const row = el("div", { class: "output-row" },
      el("div", { class: "row output-head" },
        el("div", { class: "field grow" }, el("span", {}, "Slider"), dropdown({
          value: String(out.slider), label: `Slider for output ${i + 1}`,
          options: draft.config.sliders.map((_, n) => ({ value: String(n), label: sliderName(n) })),
          onchange: (v) => { out.slider = parseInt(v, 10); changed(); paintOutputStatus(row, i); },
        })),
        el("div", { class: "field grow" }, el("span", {}, "Type"), dropdown({
          value: out.type, label: `Type of output ${i + 1}`,
          options: [{ value: "http", label: "HTTP" }, { value: "mqtt", label: "MQTT" }, { value: "osc", label: "OSC" }],
          onchange: (v) => { if (v !== out.type) { outputs[i] = { ...newOutput(v), slider: out.slider }; renderOutputs2(); paintIntegrationStatus(); changed(); } },
        })),
        el("button", { class: "btn small danger", title: `Remove output ${i + 1}`, "aria-label": `Remove output ${i + 1}`, onclick: () => { outputs.splice(i, 1); renderOutputs2(); paintIntegrationStatus(); changed(); } }, "Remove"),
      ),
      ...fields,
      el("p", { class: "output-status small muted", role: "status" }),
    );
    list.append(row);
  });
}

function wireIntegrations() {
  const num = (v) => { const n = parseInt(v, 10); return Number.isFinite(n) ? n : 0; };
  $("obsEnabled").onchange = (e) => { draft.config.obs.enabled = e.target.checked; changed(); };
  $("obsHost").oninput = (e) => { draft.config.obs.host = e.target.value; changed(); };
  $("obsPort").oninput = (e) => { draft.config.obs.port = num(e.target.value); changed(); };
  $("obsPassword").oninput = (e) => { draft.config.obs.password = e.target.value; changed(); };
  $("addOutput").onclick = () => {
    if (draft.config.outputs.length >= MAX_OUTPUTS) return;
    draft.config.outputs.push(newOutput("http"));
    renderOutputs2(); paintIntegrationStatus(); changed();
  };
  loadIntegrations();
  setInterval(() => { if (!document.hidden && typeof saved !== "undefined" && saved) loadIntegrations(); }, 3000);
}

wireIntegrations();
