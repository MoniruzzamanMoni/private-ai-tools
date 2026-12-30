"use strict";
// The Test models button: copies this tool's made-up questions for Strength
// Radar, and shows its ranking in the model menu.
{
  const buttons = { test: $("#test"), import: $("#import") }, box = $("#tests"), name = $(".brand span").textContent;
  let bench = null, state = "off", url = "", shown = "";

  async function refresh() {
    const r = await call(`/api/ranking?tool=${TOOL}`);
    const same = JSON.stringify([RANK && RANK.models, RANK && RANK.old]) === JSON.stringify([r.models, r.old]);
    const moved = state !== r.radar;
    state = r.radar; url = r.url;
    RANK = { models: r.models, old: r.old };
    if (!same) await loadModels();
    if (moved && shown === "test") drawTest();
  }
  // The panel shows one thing at a time: "test", "import" or nothing.
  function show(what) {
    shown = what;
    box.hidden = !what;
    for (const [k, b] of Object.entries(buttons)) b.setAttribute("aria-expanded", String(k === what));
  }
  function close() { const b = buttons[shown]; show(""); if (b) b.focus(); }
  const head = (title) => h("div", { class: "row" }, h("h2", {}, title), h("button", { type: "button", class: "btn2 push", onclick: close }, "Close"));
  function drawTest() {
    const cmd = "go run ./cmd/llm-bench";
    box.replaceChildren(
      head("Which model is best for " + name + "?"),
      h("p", {}, `Copied: ${bench.tasks} made-up questions. Nothing you wrote in ${name} is in them.`),
      state === "on" ? h("p", {}, "Paste them in Strength Radar and press Start. The ranking then appears in the model menu by itself.")
        : h("div", { class: "warn soft" }, state === "old" ? h("p", {}, "Your Strength Radar is too old for this. In its folder, stop it, then run: ", h("code", {}, "git pull && " + cmd))
          : h("p", {}, "Strength Radar isn't running. In its folder (llm-bench), run: ", h("code", {}, cmd), " This page notices when it is ready.")),
      h("div", { class: "row" }, h("a", { class: "btn" + (state === "on" ? "" : " off"), href: url, target: "radar", rel: "noopener" }, "Open Strength Radar"),
        h("button", { type: "button", class: "btn2", onclick: copy }, "Copy again")));
  }
  const copy = () => copyText(bench.text);

  buttons.test.addEventListener("click", act(async () => {
    if (shown === "test") { close(); return; }
    if (!bench) bench = await call(`/api/bench?tool=${TOOL}`);
    const copied = copy();
    if (state === "on") window.open(url, "radar", "noopener");
    drawTest();
    show("test");
    await copied;
    await refresh();
  }));

  // ---- results from a Strength Radar on another computer
  const NOT = "This isn't a results file. In Strength Radar, open the tool's test and press Save results or Copy results.";
  async function take(text) {
    let file;
    try { file = JSON.parse(text); } catch { throw new Error(NOT); }
    const r = await call("/api/ranking", { tool: TOOL, file });
    RANK = { models: r.models, old: r.old };
    await loadModels();
    if (shown === "import") close();
    const here = r.models.filter((m) => AI.models.some((x) => x.name === m.model)).length;
    toast(`Results for ${plural(r.imported, "model")} added. ${plural(here, "ranked model is", "ranked models are")} on this computer, best first in the menu.`);
  }
  function drawImport() {
    const err = h("p", { class: "warn", role: "alert", hidden: true });
    const text = h("textarea", { class: "sheet solid paste", rows: "4", spellcheck: "false", id: "results-text", placeholder: "{ … }" });
    const attempt = async (get) => { err.hidden = true; try { await take(await get()); } catch (e) { err.textContent = e.message; err.hidden = false; } };
    const pick = h("input", { type: "file", id: "results", class: "hide", accept: ".json,application/json", onchange: (ev) => { const f = ev.target.files[0]; ev.target.value = ""; if (f) attempt(() => f.text()); } });
    text.addEventListener("input", (ev) => { if (ev.inputType === "insertFromPaste" && text.value.trim()) attempt(() => text.value); });
    box.replaceChildren(head("Import results"),
      h("p", {}, "For results from another computer. In Strength Radar there, press Save results or Copy results. On this computer, the ranking comes back by itself."),
      h("div", { class: "row" }, h("label", { class: "btn file", for: "results" }, "Choose a file"), pick, h("span", { class: "quiet" }, "or drop it anywhere on this page")),
      h("label", { class: "quiet", for: "results-text" }, "Or paste the JSON"), text,
      h("div", { class: "row" }, h("button", { type: "button", class: "btn2", onclick: () => attempt(() => text.value) }, "Add pasted results")), err);
  }
  buttons.import.addEventListener("click", () => { if (shown === "import") close(); else { drawImport(); show("import"); } });

  // A results file can be dropped anywhere, also onto a text field.
  let over = 0;
  const files = (ev) => ev.dataTransfer && [...ev.dataTransfer.types].includes("Files");
  document.addEventListener("dragover", (ev) => {
    if (!files(ev)) return;
    ev.preventDefault();
    if (![...ev.dataTransfer.items].some((x) => !x.type || x.type === "application/json")) return;
    document.body.classList.add("dropping");
    clearTimeout(over);
    over = setTimeout(() => document.body.classList.remove("dropping"), 200); // dragover stops when the file leaves
  }, true);
  document.addEventListener("drop", act(async (ev) => {
    if (!files(ev)) return;
    ev.preventDefault();
    document.body.classList.remove("dropping");
    const f = [...ev.dataTransfer.files].find((x) => /\.json$/i.test(x.name));
    if (f) await take(await f.text());
  }), true);

  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && shown) close(); });
  window.addEventListener("focus", () => refresh().catch(() => {}));
  // While the panel is open or a test may be running, look now and then.
  setInterval(() => { if (!document.hidden) refresh().catch(() => {}); }, 5000);
  call(`/api/bench?tool=${TOOL}`).then((b) => { bench = b; }).catch(() => {});
  refresh().catch(() => {});
}
