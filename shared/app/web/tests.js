"use strict";
// The Test models button: copies this tool's made-up questions for Strength
// Radar, and shows its ranking in the model menu.
{
  const btn = $("#test"), box = $("#tests"), name = $(".brand span").textContent;
  let bench = null, state = "off", url = "";

  async function refresh() {
    const r = await call(`/api/ranking?tool=${TOOL}`);
    const same = JSON.stringify([RANK && RANK.models, RANK && RANK.old]) === JSON.stringify([r.models, r.old]);
    state = r.radar; url = r.url;
    RANK = { models: r.models, old: r.old };
    if (!same) await loadModels();
    if (!box.hidden) draw();
  }
  const close = () => { box.hidden = true; btn.setAttribute("aria-expanded", "false"); };
  function draw() {
    const cmd = "go run ./cmd/llm-bench";
    box.replaceChildren(
      h("div", { class: "row" }, h("h2", {}, "Which model is best for " + name + "?"), h("button", { type: "button", class: "btn2 push", onclick: () => { close(); btn.focus(); } }, "Close")),
      h("p", {}, `Copied: ${bench.tasks} made-up questions. Nothing you wrote in ${name} is in them.`),
      state === "on" ? h("p", {}, "Paste them in Strength Radar and press Start. The ranking then appears in the model menu by itself.")
        : h("div", { class: "warn soft" }, state === "old" ? h("p", {}, "Your Strength Radar is too old for this. In its folder, stop it, then run: ", h("code", {}, "git pull && " + cmd))
          : h("p", {}, "Strength Radar isn't running. In its folder (llm-bench), run: ", h("code", {}, cmd), " This page notices when it is ready.")),
      h("div", { class: "row" }, h("a", { class: "btn" + (state === "on" ? "" : " off"), href: url, target: "radar", rel: "noopener" }, "Open Strength Radar"),
        h("button", { type: "button", class: "btn2", onclick: copy }, "Copy again")));
  }
  const copy = () => copyText(bench.text);

  btn.addEventListener("click", act(async () => {
    if (!box.hidden) { close(); return; }
    if (!bench) bench = await call(`/api/bench?tool=${TOOL}`);
    const copied = copy();
    if (state === "on") window.open(url, "radar", "noopener");
    box.hidden = false;
    btn.setAttribute("aria-expanded", "true");
    draw();
    await copied;
    await refresh();
  }));
  $("#results").addEventListener("change", act(async (ev) => {
    const f = ev.target.files[0];
    ev.target.value = "";
    if (!f) return;
    let file;
    try { file = JSON.parse(await f.text()); } catch { throw new Error("This isn't a results file. In Strength Radar, open the tool's test and press Save results."); }
    const r = await call("/api/ranking", { tool: TOOL, file });
    RANK = { models: r.models, old: r.old };
    await loadModels();
    const here = r.models.filter((m) => AI.models.some((x) => x.name === m.model)).length;
    toast(`Results for ${plural(r.imported, "model")} added. ${plural(here, "ranked model is", "ranked models are")} on this computer, best first in the menu.`);
  }));
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && !box.hidden) { close(); btn.focus(); } });
  window.addEventListener("focus", () => refresh().catch(() => {}));
  // While the panel is open or a test may be running, look now and then.
  setInterval(() => { if (!document.hidden) refresh().catch(() => {}); }, 5000);
  call(`/api/bench?tool=${TOOL}`).then((b) => { bench = b; }).catch(() => {});
  refresh().catch(() => {});
}
