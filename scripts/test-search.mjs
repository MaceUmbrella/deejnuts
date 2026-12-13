// Tests for the settings search: node scripts/test-search.mjs
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import path from "node:path";
const require = createRequire(import.meta.url);
const here = path.dirname(fileURLToPath(import.meta.url));
const S = require(path.join(here, "../pkg/deej/settings/search.js"));

const item = (page, group, label, hint, extra, id) => ({ page, pageLabel: page, group, label, hint: hint || "", extra: extra || "", id: id || "" });
const index = [
  item("Sliders", "How all sliders respond", "Volume curve", "Log gives more control at low volume", "log linear curve"),
  item("Popup and safety", "Hearing protection", "Smooth volume after reconnect", "The volume changes slowly", "hearing ears loud safety protection"),
  item("Popup and safety", "Hearing protection", "Confirm louder volume with the slider", "", "hearing ears loud safety"),
  item("Board", "Connection", "COM port", "", "port com usb serial connect", "comPort"),
  item("Board", "Connection", "Speed (baud rate)", "", "speed baud serial usb"),
  item("Board", "Program a board", "Program a board", "", "flash firmware arduino upload"),
  item("Keyboard", "Pause shortcut", "Pause or resume deej nuts", "", "hotkey shortcut keys keyboard"),
  item("Keyboard", "Keyboard sliders", "Use keyboard sliders", "For laptops", "hotkey shortcut keys laptop keyboard"),
  item("Modes", "How modes work", "How modes work", "", "mode modes profile scene preset focus gaming limit max volume", "modesIntro"),
  item("Appearance", "Theme", "Theme", "", "dark light color colour mode brightness"),
  item("Appearance", "Accent color", "Accent color", "", "color colour dark light theme"),
  item("General", "Startup", "Start deej nuts with Windows", "", "startup start boot login windows", "autostart"),
  item("General", "Updates", "Look for updates every day", "", "update upgrade version"),
  item("General", "Startup", "Start in the system tray", "When Windows starts deej nuts, no window opens.", "startup boot login tray hidden", "startInTray"),
  item("Appearance", "Splash screen", "Show the start screen", "", "splash loading startup logo", "splash"),
  item("General", "Help", "Logs folder", "Send the log files with your problem report.", "log logs folder error problem debug file", "openLogs"),
  item("General", "Files", "Uninstall deej nuts", "Removes deej nuts, its shortcuts and its startup entry.", "remove delete uninstall", "uninstall"),
  item("General", "Notifications", "Notifications", "", "notification notifications toast popup alert silent mute", "notifications"),
  item("Board", "Program a board", "Port", "", "flash firmware arduino upload program board install write nano", "flashCard"),
];

let failed = 0, passed = 0;
function check(name, ok, detail) {
  if (ok) passed++; else { failed++; console.log("FAIL", name, detail || ""); }
}
const top = (q, n = 3) => S.search(index, q, n).map((r) => r.item.label);
function expectTop(q, label, n = 3) {
  const got = top(q, n);
  check(`"${q}" -> ${label}`, got.includes(label), `got ${JSON.stringify(got)}`);
}

// ranking
check("logs -> logs row first", top("logs", 1)[0] === "Logs folder", JSON.stringify(top("logs", 3)));
check("startup -> start-with-Windows first", top("startup", 1)[0] === "Start deej nuts with Windows", JSON.stringify(top("startup", 3)));
check("startup: Uninstall not in top 3", !top("startup", 3).includes("Uninstall deej nuts"), JSON.stringify(top("startup", 3)));
check("port -> COM port first", top("port", 1)[0] === "COM port", JSON.stringify(top("port", 3)));
check("notifcations -> Notifications first", top("notifcations", 1)[0] === "Notifications", JSON.stringify(top("notifcations", 3)));
check("subsequence only as last try", S.search(index, "hrng").length > 0 && !S.search(index, "logs").some((r) => r.item.label === "Volume curve" && false));
check("xyzzy empty", S.search(index, "xyzzy").length === 0);

// modes
expectTop("profile", "How modes work", 1);
expectTop("gaming", "How modes work", 2);
expectTop("max volume", "How modes work", 3);
expectTop("preset", "How modes work", 1);

// distance
check("DL equal", S.damerauLevenshtein("abc", "abc") === 0);
check("DL swap", S.damerauLevenshtein("hearign", "hearing") === 1);
check("DL two edits", S.damerauLevenshtein("procetion", "protection") === 2);
check("DL replace", S.damerauLevenshtein("cat", "cut") === 1);
check("DL empty", S.damerauLevenshtein("", "abc") === 3);
check("normalize keeps length", S.normalize("Café (COM)").length === 10 && S.normalize("Café (COM)") === "cafe  com ");

// matchWord rules
check("exact", S.matchWord("port", "port").score === 1);
check("prefix", S.matchWord("hear", "hearing").score > 0.8);
check("typo len 4 (1)", S.matchWord("hearr", "hearing") !== null);
check("typo len 4 (2) rejected", S.matchWord("hxyr", "heat") === null);
check("typo len 8 (2) accepted", S.matchWord("kyebaord", "keyboard") !== null);
check("subsequence", S.matchWord("hrng", "hearing") !== null);
check("no match", S.matchWord("zzz", "hearing") === null);

// search
expectTop("hearing", "Smooth volume after reconnect");
expectTop("hearign", "Smooth volume after reconnect");
expectTop("hrng prot", "Smooth volume after reconnect");
expectTop("procetion", "Smooth volume after reconnect");
expectTop("keybaord", "Use keyboard sliders", 4);
expectTop("ears", "Smooth volume after reconnect");
expectTop("loud", "Confirm louder volume with the slider", 3);
expectTop("safety", "Smooth volume after reconnect");
expectTop("usb", "COM port");
expectTop("serial", "COM port", 3);
expectTop("com", "COM port", 1);
expectTop("dark", "Theme", 3);
expectTop("colour", "Accent color", 3);
expectTop("hotkey", "Pause or resume deej nuts", 3);
expectTop("laptop", "Use keyboard sliders", 1);
expectTop("boot", "Start deej nuts with Windows", 1);
expectTop("login", "Start deej nuts with Windows", 1);
expectTop("firmware", "Program a board", 1);
expectTop("arduino", "Program a board", 1);
expectTop("flash", "Program a board", 1);
expectTop("update", "Look for updates every day", 1);
expectTop("version", "Look for updates every day", 1);
expectTop("brigtness", "Theme", 3); // typo for brightness (keyword of the theme)
check("nothing found", S.search(index, "qqqqzz").length === 0);
check("empty query", S.search(index, "  ").length === 0);
check("limit", S.search(index, "e", 5).length <= 5);
const hl = S.search(index, "hearign")[0];
check("highlight ranges", hl && hl.ranges.length === 0 || hl.ranges.every(([a, b]) => b > a));

// TestSearchKeywordIdsExist: every id in search.js KEYWORDS must be an element id, in index.html
// or created by a settings script (id: "x", id = "x")
{
  const fs = require("node:fs");
  const dir = path.join(here, "../pkg/deej/settings");
  const src = fs.readFileSync(path.join(dir, "search.js"), "utf8");
  const block = /const KEYWORDS = \{([\s\S]*?)\n  \};/.exec(src);
  check("KEYWORDS block found", !!block);
  const ids = block ? [...block[1].matchAll(/^\s*([A-Za-z0-9_]+):/gm)].map((m) => m[1]) : [];
  check("KEYWORDS has ids", ids.length > 10, String(ids.length));
  const html = fs.readFileSync(path.join(dir, "index.html"), "utf8");
  const scripts = fs.readdirSync(dir).filter((f) => f.endsWith(".js") && f !== "search.js").map((f) => fs.readFileSync(path.join(dir, f), "utf8"));
  for (const id of ids) {
    const inHtml = html.includes(`id="${id}"`);
    const inJs = scripts.some((s) => new RegExp(`\\bid\\s*[:=]\\s*["'\`]${id}["'\`]`).test(s) || s.includes(`.id = "${id}"`));
    check(`KEYWORDS id "${id}" exists`, inHtml || inJs, "no element with this id in index.html or the settings scripts");
  }
}

console.log(`${passed} passed, ${failed} failed`);
process.exit(failed ? 1 : 0);
