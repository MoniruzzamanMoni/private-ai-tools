"use strict";
// Remembers something until this tab is closed.
const keep = {
  get(k, or) { try { return JSON.parse(sessionStorage.getItem(TOOL + ":" + k)) ?? or; } catch { return or; } },
  set(k, v) { try { sessionStorage.setItem(TOOL + ":" + k, JSON.stringify(v)); } catch { /* private window or full */ } },
};
const $ = (s, el = document) => el.querySelector(s);
const TOOL = document.body.dataset.tool || "";
// Whatever a person, a file or a model wrote only ever goes in as text.
function h(tag, props = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...kids.flat(Infinity).filter((x) => x != null && x !== false));
  return e;
}
const plural = (n, one, many = one + "s") => `${n} ${n === 1 ? one : many}`;

async function call(url, body, signal) {
  const opt = { signal };
  if (body !== undefined) {
    opt.method = "POST";
    if (body instanceof FormData) opt.body = body;
    else { opt.headers = { "Content-Type": "application/json" }; opt.body = JSON.stringify(body); }
  }
  let r;
  try { r = await fetch(url, opt); } catch (e) {
    throw e.name === "AbortError" ? e : new Error("Private AI Tools isn't running. Start it again in the terminal.");
  }
  let j;
  try { j = await r.json(); } catch { throw new Error("Something went wrong. Reload the page."); }
  if (!r.ok) throw new Error(j.error ? j.error[0].toUpperCase() + j.error.slice(1) : "Something went wrong.");
  return j;
}
const api = (path, body, signal) => call(`/${TOOL}/api/${path}`, body, signal);

// Like api, for slow jobs: onPart hears about progress, the last line is the result.
async function apiStream(path, body, signal, onPart) {
  let r;
  try { r = await fetch(`/${TOOL}/api/${path}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal }); }
  catch (e) { throw e.name === "AbortError" ? e : new Error("Private AI Tools isn't running. Start it again in the terminal."); }
  const rd = r.body.getReader(), dec = new TextDecoder();
  let buf = "", last = null;
  for (;;) {
    const { done, value } = await rd.read();
    buf += done ? dec.decode() : dec.decode(value, { stream: true });
    const lines = buf.split("\n");
    buf = lines.pop();
    for (const l of lines) { last = JSON.parse(l); if (last.total) onPart(last); }
    if (done) break;
  }
  if (!last || last.total) throw new Error("The answer was cut off. Try again.");
  if (last.error) throw new Error(last.error[0].toUpperCase() + last.error.slice(1));
  return last;
}

let toastTimer = 0;
function toast(msg, stay) {
  $("#toast").textContent = msg;
  clearTimeout(toastTimer);
  if (!stay) toastTimer = setTimeout(() => { $("#toast").textContent = ""; }, 6000);
}
// Runs an action and shows its error, unless the person stopped it.
const act = (fn) => async (ev) => { try { await fn(ev); } catch (e) { if (e.name !== "AbortError") toast(e.message); } };
async function copyText(text) {
  try { await navigator.clipboard.writeText(text); toast("Copied."); }
  catch { toast("The browser didn't allow copying. Select the text and copy it yourself."); }
}
// Shows how long the model has been working. Returns a function that stops it.
function clock(el) {
  const t0 = Date.now(), show = () => { el.textContent = Math.floor((Date.now() - t0) / 1000) + " s"; };
  show();
  const t = setInterval(show, 250);
  return () => clearInterval(t);
}

// ---- model menu
// The ranking from Strength Radar, or null in tools without a test.
let RANK = null;
function since(t) {
  const d = Math.floor((new Date().setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5);
  return d <= 0 ? "today" : d === 1 ? "yesterday" : d < 60 ? `${d} days ago` : new Date(t).toLocaleDateString("en-GB", { month: "short", year: "numeric" });
}
let AI = { running: false, models: [], model: "", own: "" };
const modelReady = () => AI.running && !!(AI.own || AI.model);
async function loadModels() {
  AI = await call(`/api/status?tool=${TOOL}`);
  const st = $("#status"), sel = $("#model"), note = $("#notice");
  st.className = "status" + (AI.running ? "" : " off");
  st.textContent = AI.running ? "On this computer" : "Ollama is off";
  const gb = (m) => `${m.name} (${(m.size / 1e9).toFixed(1)} GB)`;
  const names = AI.models.map((m) => m.name), now = AI.own || AI.model;
  const rank = RANK && RANK.models.length ? new Map(RANK.models.map((r) => [r.model, r])) : null;
  // Tested models come first, best on top.
  const place = (m) => (rank && rank.get(m.name) ? RANK.models.indexOf(rank.get(m.name)) : 1e6);
  const say = (m) => {
    const r = rank && rank.get(m.name);
    if (!RANK) return gb(m);
    return r ? `${RANK.old ? "" : r.place + ". "}${m.name} · ${r.percent}%${RANK.old ? ", old questions" : r.equal ? ", about equal" : ""} · ${since(r.tested)}` : `${gb(m)} · not tested yet`;
  };
  const opts = [...AI.models].sort((a, b) => place(a) - place(b)).map((m) => h("option", { value: m.name }, say(m)));
  if (now && !names.includes(now)) opts.unshift(h("option", { value: now }, now));
  if (TOOL && AI.model) opts.unshift(h("option", { value: "" }, `Same everywhere: ${AI.model}`));
  else if (!now) opts.unshift(h("option", { value: "" }, "Choose a model"));
  sel.replaceChildren(...opts);
  sel.value = TOOL && AI.model ? AI.own : now;
  note.textContent = !AI.running ? "Ollama isn't running. Open Ollama on this computer, and this page will notice."
    : !AI.models.length ? "Ollama has no local model yet. Get one in the terminal: ollama pull granite4.2:3b" : !now ? "Choose a model at the top to start." : "";
  if (AI.cloud_hidden && note.textContent && AI.running) note.textContent += ` ${plural(AI.cloud_hidden, "cloud model is", "cloud models are")} left out, because they send your data to a server.`;
  note.hidden = !note.textContent;
  document.dispatchEvent(new Event("model"));
}
$("#model").addEventListener("change", act(async (ev) => {
  // The first choice counts everywhere; later ones made inside a tool are for that tool.
  try { await call("/api/model", { tool: TOOL && AI.model ? TOOL : "", model: ev.target.value }); } finally { await loadModels(); }
}));
setInterval(() => { if (!document.hidden && (!AI.running || !AI.models.length)) loadModels().catch(() => {}); }, 3000);
window.addEventListener("focus", () => loadModels().catch(() => {}));

// ---- colours
{
  const P = [["verdure", "Verdure"], ["coastal-mist", "Coastal Mist"], ["heritage-cedar", "Heritage Cedar"], ["mineral-indigo", "Mineral Indigo"],
    ["wintergreen-tundra", "Wintergreen Tundra"], ["vault-navy", "Vault Navy"], ["federal-slate", "Federal Slate"], ["crimson-ledger", "Crimson Ledger"],
    ["clinical-sage", "Clinical Sage"], ["sun-bleached-sand", "Sun Bleached Sand"], ["petal-champagne", "Petal Champagne"], ["atelier-ochre", "Atelier Ochre"],
    ["workshop-graphite", "Workshop Graphite"], ["studio-aubergine", "Studio Aubergine"], ["onyx-plasma", "Onyx Plasma"]];
  const root = document.documentElement, box = $("#looks"), look = $("#look");
  const set = (p, m) => {
    root.dataset.palette = p; root.dataset.theme = m;
    try { localStorage.setItem("theme", `${p}-${m}`); } catch { /* private window */ }
    draw();
  };
  function draw() {
    const p = root.dataset.palette, m = root.dataset.theme;
    box.replaceChildren(
      h("div", { class: "seg", role: "group", "aria-label": "Light or dark" }, ["dark", "light"].map((x) => h("button", { type: "button", "aria-pressed": String(x === m), onclick: () => set(p, x) }, x === "dark" ? "Dark" : "Light"))),
      h("div", { class: "swatches" }, P.map(([id, name]) => h("button", { type: "button", "aria-pressed": String(id === p), onclick: () => set(id, m) },
        h("i", { "data-theme": m, "data-palette": id, class: "swatch" }), name))));
  }
  draw();
  document.addEventListener("click", (e) => { if (look.open && !look.contains(e.target) && document.contains(e.target)) look.open = false; });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && look.open) { look.open = false; $("summary", look).focus(); } });
}
loadModels().catch((e) => { $("#notice").textContent = e.message; $("#notice").hidden = false; });
