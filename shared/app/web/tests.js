"use strict";
// Test models: runs this tool's made-up questions with the models on this
// computer, and ranks them in the model menu when the person applies a result.
{
  const box = $("#tests"), name = $(".brand span").textContent, LATEST = "latest";
  let S = null, view = "choose", shown = "", off = null, questions = null, timer = 0, started = 0;
  const get = () => call(`/api/test?tool=${TOOL}`);
  const post = (what, body) => call(`/api/test/${what}`, { tool: TOOL, ...body });
  const mine = () => S.job && S.job.tool === TOOL;

  async function refresh() {
    const before = S && JSON.stringify([S.ranking, S.old]);
    S = await get();
    if (JSON.stringify([S.ranking, S.old]) !== before) {
      RANK = { models: S.ranking, old: S.old };
      await loadModels();
    }
  }
  const usable = () => [...AI.models].sort((a, b) => a.size - b.size);
  const when = (t) => new Date(t).toLocaleString("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  const btn = (cls, text, onclick, more = {}) => h("button", { type: "button", class: cls, onclick, ...more }, text);
  const go = (v) => { view = v; draw(); $(".t-body", box).scrollTop = 0; };
  const close = () => box.close();

  // The page's message line may sit in the dialog: put it back before the dialog is redrawn.
  const spare = () => { const t = $("#toast"); if (box.contains(t)) { document.body.append(t); return () => box.append(t); } return () => {}; };
  function page(title, body, foot, back) {
    if (view === "run" && shown === "run") { // only the numbers change, so Stop keeps its place and focus
      $("#tests-title").textContent = title;
      $(".t-body", box).replaceChildren(...body);
      return;
    }
    const head = h("header", { class: "t-head" }, h("div", {}, h("h2", { id: "tests-title", tabindex: "-1" }, title)));
    if (!mine()) head.append(back ? btn("btn2 push", "Back", () => go(back)) : btn("btn2 push", "Close", close));
    const restore = spare();
    box.replaceChildren(head, h("div", { class: "t-body" }, body), foot ? h("footer", { class: "t-foot" }, foot) : "");
    restore();
    if (shown !== view) { shown = view; $("#tests-title").focus(); }
  }
  // A bar whose width is a number. Styles in the markup are not allowed here.
  function bar(percent, label) {
    const i = h("i");
    i.style.width = percent + "%";
    return h("div", { class: "t-bar", role: label ? "progressbar" : null, "aria-label": label, "aria-valuenow": label ? Math.round(percent) : null, "aria-valuemin": label ? "0" : null, "aria-valuemax": label ? "100" : null }, i);
  }

  // ---- 1. choose the models
  function drawChoose() {
    const known = new Map((S.latest.old ? [] : S.latest.models).map((m) => [m.model, m]));
    const list = usable();
    if (!off) { // untested models are ticked; when all are tested, all are
      const fresh = list.some((m) => !known.has(m.name));
      off = new Set(fresh ? list.filter((m) => known.has(m.name)).map((m) => m.name) : []);
    }
    const chosen = () => list.filter((m) => !off.has(m.name)).map((m) => m.name);
    const start = btn("btn", "Start test", act(async () => {
      start.disabled = true;
      try { await post("start", { models: chosen() }); off = null; started = Date.now(); await refresh(); go("run"); follow(); } finally { start.disabled = false; }
    }));
    const sum = h("span", { class: "quiet" });
    const count = () => {
      const n = chosen().length;
      sum.textContent = n ? `${plural(n, "model")} × ${plural(S.questions, "question")}` : "Tick at least one model";
      start.disabled = !n || !!S.job;
    };
    page(`Which model is best for ${name}?`, [
      h("p", {}, `Each model answers ${S.questions} made-up questions in the same way as ${name} works. Nothing you wrote is used.`),
      S.job ? h("p", { class: "warn soft" }, `A test for ${S.job.name} is still running. Wait until it is done.`) : null,
      list.length ? h("div", { class: "t-models", role: "group", "aria-label": "Models to test" }, list.map((m) => {
        const k = known.get(m.name);
        return h("label", { class: "t-model" },
          h("input", { type: "checkbox", checked: !off.has(m.name), onchange: (e) => { if (e.target.checked) off.delete(m.name); else off.add(m.name); count(); } }),
          h("span", {}, h("b", {}, m.name), h("span", { class: "quiet" }, `${(m.size / 1e9).toFixed(1)} GB · ${k ? `${k.percent}%, tested ${since(k.tested)}` : "not tested"}`)));
      })) : h("p", { class: "warn soft" }, AI.running ? "Ollama has no local model yet. Get one in the terminal: ollama pull granite4.2:3b" : "Ollama isn't running. Open Ollama on this computer first."),
    ], [start, sum, btn("btn2 push", "View questions", act(async () => { await load(); go("questions"); })),
      S.runs.length ? btn("btn2", `Past tests (${S.runs.length})`, () => go("past")) : null]);
    count();
  }

  // ---- 2. while it runs
  function drawRun() {
    const j = S.job, all = S.questions, done = S.runs.find((r) => r.id === j.run) || { models: [], failed: [] };
    const got = new Map([...done.models.map((m) => [m.model, `${m.percent}%`]), ...done.failed.map((m) => [m.model, "couldn't run"])]);
    const secs = Math.floor((Date.now() - started) / 1000);
    page(`Testing ${plural(j.models.length, "model")} for ${name}`, [
      h("p", {}, `Model ${j.at + 1} of ${j.models.length}: ${j.models[j.at]}`),
      bar(100 * (j.at * all + j.asked) / (j.models.length * all), "Test progress"),
      h("p", { class: "quiet" }, `Your computer is busy now, so other tools are slow until the test is done. ${started ? `Running for ${secs < 60 ? `${secs} s` : `${Math.floor(secs / 60)} min ${secs % 60} s`}.` : ""}`),
      h("ul", { class: "t-list" }, j.models.map((m, i) => h("li", {}, h("div", { class: "t-line" }, h("span", { class: "t-place" }, i < j.at || got.has(m) ? "✓" : ""), h("b", {}, m),
        h("span", { class: "quiet" }, got.get(m) || (i === j.at ? `Question ${Math.min(j.asked + 1, all)} of ${all}` : "Waiting")))))),
    ], [btn("btn2 sure", "Stop", act(async () => { await call("/api/test/stop", {}); await tick(); })), h("span", { class: "quiet" }, "Models that are already done keep their result.")]);
  }

  // ---- 3. results
  const applied = (id) => S.applied === id;
  async function apply(id) {
    await post("apply", { run: id });
    await refresh();
    draw();
    toast("Applied. The model menu now shows the best model first.");
  }
  function table(models, failed) {
    const wrong = (m) => h("details", {}, h("summary", {}, `${plural(m.wrong.length, "wrong answer")}`),
      h("div", { class: "t-miss" }, m.wrong.map((w) => h("div", {}, h("p", { class: "t-ask" }, questions && questions[w.question] ? questions[w.question].ask : `Question ${w.question + 1}`), h("p", {}, w.why.join(". "))))));
    return h("ol", { class: "t-list" }, models.map((m) => h("li", {}, h("div", { class: "t-line" },
      h("span", { class: "t-place" }, m.place + "."), h("b", {}, m.model, m.equal ? h("span", { class: "quiet" }, "  about equal") : null), h("span", { class: "t-score" }, m.percent + "%"),
      h("div", { class: "t-under" }, bar(m.percent),
        h("p", { class: "quiet" }, [`${m.right} of ${m.total} right`, `${m.seconds.toFixed(1)} s for a question`, ...S.groups.filter((g) => (m.scores || {})[g]).map((g) => `${g} ${m.scores[g][0]}/${m.scores[g][1]}`)].join(" · ")),
        m.wrong && m.wrong.length ? wrong(m) : null)))),
    failed.map((m) => h("li", {}, h("div", { class: "t-line" }, h("span"), h("b", {}, m.model), h("span", { class: "quiet" }, "Not tested"), h("p", { class: "t-under quiet" }, m.error)))));
  }
  function applyButton(id, text, cls) { return applied(id) ? h("span", { class: "t-tag" }, "In the menu") : btn(cls, text, act(() => apply(id))); }
  let result = "";
  const openResult = act(async (id) => { await load(); result = id; go("result"); });
  function drawResult() {
    const r = S.runs.find((x) => x.id === result);
    if (!r) { go("choose"); return; }
    const best = r.models[0], others = S.latest.models.length > r.models.length;
    page(best ? (!best.right ? "No model got a question right" : best.equal && r.models.length > 1 ? `${best.model} is on top, but it's close` : r.models.length > 1 ? `${best.model} did best in this test` : `${best.model}: ${best.percent}% right`) : "No model could be tested", [
      h("p", { class: "quiet" }, `Tested on ${when(r.started)}.${r.status === "stopped" ? ` The test was stopped early.${r.note ? ` ${r.note}.` : ""}` : ""}`),
      r.old ? h("p", { class: "warn soft" }, `${name}'s questions or instructions have changed since then. Test again for a fair result.`) : null,
      table(r.models, r.failed),
      r.models.some((m) => m.equal) ? h("p", { class: "quiet" }, "Models within 10 points are about equal: with this few questions, the difference can be chance.") : null,
    ], [best ? applyButton(r.id, "Apply this ranking", "btn") : null,
      best && others && !r.old ? (applied(LATEST) ? h("span", { class: "t-tag" }, "Combined ranking in the menu") : btn("btn2", "Apply with earlier tests", act(() => apply(LATEST)), { title: "Uses the latest score of each model" })) : null,
      btn("btn2 push", "Test again", () => { off = null; go("choose"); })], view === "result" && S.runs.length > 1 ? "past" : "choose");
  }

  // ---- 4. earlier tests
  function drawPast() {
    page("Past tests", [
      S.latest.models.length ? h("div", { class: "t-box" }, h("div", {}, h("b", {}, "All tests together"), h("p", { class: "quiet" }, `The latest score of each of ${plural(S.latest.models.length, "model")}. New tests are added by themselves.`)), applyButton(LATEST, "Apply", "btn")) : null,
      h("ul", { class: "t-list" }, S.runs.map((r) => h("li", {}, h("div", { class: "t-run" },
        h("div", {}, h("p", {}, h("b", {}, when(r.started)), " ", r.old ? h("span", { class: "t-tag old" }, "Older questions") : null),
          h("p", { class: "quiet" }, (r.models.map((m) => `${m.model} ${m.percent}%`).join(" · ") || "No results") + (r.status === "stopped" ? " · stopped early" : ""))),
        h("div", { class: "row" }, btn("btn2", "View", () => openResult(r.id)), r.models.length ? applyButton(r.id, "Apply", "btn2") : null))))),
    ], null, "choose");
  }

  // ---- 5. the questions
  async function load() { if (!questions) questions = await call(`/api/test/questions?tool=${TOOL}`); }
  function drawQuestions() {
    page(`${plural(questions.length, "question")} for ${name}`, [
      h("p", { class: "quiet" }, "All texts are made up. A model gets a question right only when every rule under it is met. Code checks the rules, not another AI."),
      h("ol", { class: "t-list" }, questions.map((q, i) => h("li", {}, h("div", { class: "t-line" }, h("span", { class: "t-place" }, i + 1), h("div", { class: "t-ask" }, q.ask), h("span"),
        h("ul", { class: "t-rules t-under" }, q.rules.map((r) => h("li", {}, r))))))),
    ], null, "choose");
  }

  function draw() {
    if (mine()) view = "run"; else if (view === "run") view = "choose";
    ({ choose: drawChoose, run: drawRun, result: drawResult, past: drawPast, questions: drawQuestions })[view]();
  }
  function follow() { clearTimeout(timer); timer = setTimeout(tick, 700); }
  // Follows a running test, and shows its result at the end.
  async function tick() {
    clearTimeout(timer);
    const run = mine() ? S.job.run : "";
    try { await refresh(); } catch (e) { toast(e.message); }
    if (run && !mine()) {
      const r = S.runs.find((x) => x.id === run);
      await load();
      if (r) { result = run; view = "result"; } else { view = "choose"; toast("Stopped. No model was done yet."); }
      if (r && r.note) toast(r.note + ".");
    }
    if (box.open && (run || mine())) draw();
    if (S.job) follow();
    else if (box.open && view === "choose" && run === "") draw();
  }
  function open() {
    if (!mine() && view === "run") view = "choose";
    shown = "";
    draw();
    if (!box.open) box.showModal();
    if (S.job) follow();
  }
  $("#test").addEventListener("click", act(async () => { await refresh(); off = null; view = "choose"; open(); }));
  box.addEventListener("cancel", (ev) => { if (mine()) ev.preventDefault(); }); // Stop is the way out
  box.addEventListener("close", () => { spare(); if (mine()) open(); }); // browsers let a second Escape through
  box.addEventListener("click", (ev) => { if (ev.target === box && !mine()) close(); });
  refresh().then(() => { if (mine()) { started = 0; open(); } }).catch((e) => toast(e.message));
}
