"use strict";
// Test models: runs this tool's made-up questions with the models on this
// computer, and ranks them in the model menu when the person applies a result.
{
  const box = $("#tests"), name = $(".brand span").textContent, LATEST = "latest";
  let S = null, view = "choose", shown = "", off = null, questions = null, timer = 0;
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
  const go = (v) => { if (v === "questions") from = view === "result" ? "result" : "choose"; view = v; draw(); $(".t-body", box).scrollTop = 0; };
  const close = () => box.close();
  const home = () => mine() ? "run" : "choose";

  // The page's message line may sit in the dialog: put it back before the dialog is redrawn.
  const spare = () => { const t = $("#toast"); if (box.contains(t)) { document.body.append(t); return () => box.append(t); } return () => {}; };
  function page(title, body, foot, back) {
    const head = h("header", { class: "t-head" }, h("div", {}, h("h2", { id: "tests-title", tabindex: "-1" }, title)));
    head.append(h("div", { class: "row push" }, back ? btn("btn2", "Back", () => go(back === "choose" ? home() : back)) : null, view === "run" || !back ? btn("btn2", "Close", close) : null));
    const restore = spare();
    box.replaceChildren(head, h("div", { class: "t-body" }, body), foot ? h("footer", { class: "t-foot" }, foot) : "");
    restore();
    drawStrip();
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
      try { await load(); await post("start", { models: chosen() }); off = null; await refresh(); go("run"); follow(); } finally { start.disabled = false; }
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

  // ---- a row of boxes for each model, one box for each question
  const NAMES = { r: "right", w: "wrong" };
  const lanes = new Map(); // kept, so an opened answer stays open when the page around it changes
  function lane(run, model, count = S.questions, old = false) {
    const key = run + " " + model;
    if (!lanes.has(key)) lanes.set(key, newLane(run, model, count, old));
    return lanes.get(key);
  }
  function newLane(run, model, count, old) {
    const cells = h("div", { class: "t-cells", role: "group", "aria-label": `Answers of ${model}` });
    const score = h("span", { class: "t-score" }), place = h("span", { class: "t-place" }), note = h("p", { class: "quiet" });
    const room = h("div", { class: "t-open", hidden: true });
    let picked = -1;
    for (let i = 0; i < count; i++) cells.append(h("button", { type: "button", class: "t-cell", tabindex: i ? "-1" : "0", disabled: true, "aria-label": `Question ${i + 1}: not answered yet`, onclick: act(() => pick(i)) }));
    cells.addEventListener("animationend", (ev) => ev.target.classList.remove("fresh"));
    async function pick(i) {
      const all = [...cells.children];
      if (picked >= 0) all[picked].removeAttribute("aria-expanded");
      if (picked === i) { picked = -1; room.hidden = true; return; }
      const a = await call(`/api/test/answer?${new URLSearchParams({ tool: TOOL, run, model, question: i })}`);
      picked = i;
      for (const c of all) c.tabIndex = -1;
      all[i].tabIndex = 0;
      all[i].setAttribute("aria-expanded", "true");
      const q = !old && questions[i], good = !a.why;
      let reply = a.reply || "";
      try { reply = JSON.stringify(JSON.parse(reply), null, 2); } catch { /* shown as it is */ }
      room.replaceChildren(
        h("p", {}, h("span", { class: "t-tag" + (good ? "" : " bad") }, good ? "Right" : "Wrong"), h("b", {}, ` Question ${i + 1}`), a.seconds ? h("span", { class: "quiet" }, ` · ${a.seconds.toFixed(1)} s`) : null),
        good ? "" : h("p", { class: "t-why" }, a.why.join(". ")),
        q ? h("div", {}, h("p", { class: "t-label" }, "Question"), h("p", { class: "t-ask" }, q.ask), h("ul", { class: "t-rules" }, q.rules.map((x) => h("li", {}, x)))) : h("p", { class: "quiet" }, "The questions have changed since this test."),
        h("div", {}, h("p", { class: "t-label" }, "What the model answered"), reply ? h("pre", { class: "t-reply" }, reply) : h("p", { class: "quiet" }, "No answer was kept.")));
      room.hidden = false;
    }
    cells.addEventListener("keydown", (ev) => { // arrows move along the row
      const step = { ArrowRight: 1, ArrowLeft: -1 }[ev.key], to = step && document.activeElement[step > 0 ? "nextElementSibling" : "previousElementSibling"];
      if (to && !to.disabled) { ev.preventDefault(); document.activeElement.tabIndex = -1; to.tabIndex = 0; to.focus(); }
    });
    const row = h("li", { class: "t-lane" }, h("div", { class: "t-line" }, place, h("b", {}, model), score, h("div", { class: "t-under" }, cells, note, room)));
    // Only new boxes are filled, so the others don't move again.
    function fill(marks, now) {
      [...cells.children].forEach((c, i) => {
        const m = marks[i];
        if (m && c.disabled) { c.disabled = false; c.classList.add(m, "fresh"); c.setAttribute("aria-label", `Question ${i + 1}: ${NAMES[m]}`); }
        c.classList.toggle("now", !!now && i === marks.length);
      });
    }
    return { row, fill, score, place, note };
  }
  const legend = () => h("p", { class: "t-legend quiet" }, h("i", { class: "t-cell r" }), "Right", h("i", { class: "t-cell w" }), "Wrong", h("span", {}, "Press a box to see the question and the answer."));
  const time = (s) => s < 60 ? `${Math.round(s)} s` : `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;

  // ---- 2. while it runs
  function live() { // the numbers of the running test
    const j = S.job, all = S.questions, asked = j.marks.length, total = j.models.length * all, sum = j.at * all + asked;
    const right = [...j.marks].filter((x) => x === "r").length;
    return { j, all, asked, total, sum, right, percent: Math.round(100 * sum / total), model: j.models[j.at], rate: asked ? Math.round(100 * right / asked) + "%" : "–" };
  }
  const pauseText = (j) => j.pause ? "Continue" : "Pause";
  const pause = act(async () => { await call("/api/test/pause", { pause: !S.job.pause }); await tick(); });
  function fillLive(l) { // the row of the model that is tested now
    const x = live();
    l.fill(x.j.marks, !x.j.held);
    l.score.textContent = x.rate;
    l.place.textContent = "";
    l.note.textContent = x.asked ? `${x.right} of ${x.asked} right so far · ${(x.j.seconds / x.asked).toFixed(1)} s for a question` : "Loading the model…";
  }
  function fillDone(l, m, more) {
    l.fill(m.marks);
    l.score.textContent = m.percent + "%";
    l.row.classList.remove("wait");
    l.note.textContent = [`${m.right} of ${m.total} right`, more && m.equal ? "about equal" : "", `${m.seconds.toFixed(1)} s for a question`, ...(more ? S.groups : []).filter((g) => (m.scores || {})[g]).map((g) => `${g} ${m.scores[g][0]}/${m.scores[g][1]}`)].filter(Boolean).join(" · ");
  }
  let R = null; // the parts of this page that change
  function drawRun() {
    const x = live(), j = x.j;
    if (shown !== "run" || !R || R.run !== j.run) {
      R = { run: j.run, percent: h("b", { class: "t-big" }), count: h("p"), track: bar(0, "Test progress"), ask: h("p", { class: "t-now" }), clock: h("p", { class: "quiet" }), pause: btn("btn", "Pause", pause), results: btn("btn2", "Results so far", () => openResult(j.run)) };
      page(`Testing ${plural(j.models.length, "model")} for ${name}`, [
        h("div", { class: "t-top" }, R.percent, h("div", {}, R.count, R.clock)), R.track, R.ask,
        h("ul", { class: "t-lanes" }, j.models.map((m) => lane(j.run, m).row)), legend(),
      ], [R.pause, btn("btn2 sure", "Stop", act(async () => { await call("/api/test/stop", {}); await tick(); }), { title: "Finished models keep their result" }),
        h("span", { class: "push" }), R.results, btn("btn2", "View questions", () => go("questions"))]);
    }
    const done = S.runs.find((r) => r.id === j.run) || { models: [], failed: [] };
    R.percent.textContent = x.percent + "%";
    R.count.textContent = j.held ? "Paused" : j.pause ? "Pausing after this question…" : `${x.sum} of ${x.total} questions`;
    R.track.setAttribute("aria-valuenow", x.percent);
    R.track.firstChild.style.width = x.percent + "%";
    R.clock.textContent = `Running for ${time(j.elapsed)}` + (x.asked > 2 && x.asked < x.all ? ` · about ${time(j.seconds / x.asked * (x.all - x.asked))} left for ${x.model}` : "");
    const q = questions && questions[x.asked];
    R.ask.textContent = j.held ? "Other tools are fast again during the pause." : q ? `Now: ${q.ask.replace(/\s+/g, " ")}` : "";
    R.pause.textContent = pauseText(j);
    R.results.disabled = !done.models.length && !x.asked;
    j.models.forEach((m, i) => {
      const l = lane(j.run, m), ok = done.models.find((x) => x.model === m), bad = done.failed.find((x) => x.model === m);
      l.place.textContent = "";
      l.row.classList.toggle("wait", !ok && !bad && i !== j.at);
      if (ok) fillDone(l, ok);
      else if (bad) { l.score.textContent = "–"; l.note.textContent = `Couldn't be tested: ${bad.error}`; }
      else if (i === j.at) fillLive(l);
      else l.note.textContent = "Waiting";
    });
  }

  // The same in small. It stays in sight on every other page, and on the tool's own page.
  const strip = h("aside", { class: "t-strip", "aria-label": "Running test" });
  let finished = ""; // a test that ended while something else was shown
  function drawStrip() {
    if (mine() ? box.open && view === "run" : !finished) { strip.remove(); return; }
    if (box.open) { if (box.lastElementChild !== strip) box.append(strip); }
    else if (strip.parentNode !== document.body) $("#notice").before(strip); // in the page, so it covers nothing
    strip.classList.toggle("float", !box.open);
    if (!mine()) {
      strip.dataset.for = "";
      strip.replaceChildren(h("b", {}, "The test is done"), h("div", { class: "row push" }, btn("btn", "See results", () => { const id = finished; if (!box.open) open(); openResult(id); }), btn("btn2", "Later", () => { finished = ""; drawStrip(); })));
      return;
    }
    const x = live();
    if (strip.dataset.for !== x.model) { // built once for each model, then only filled
      strip.dataset.for = x.model;
      strip.replaceChildren(h("b", { class: "t-pc" }), h("div", { class: "t-mini" }, h("p"), h("div", { class: "t-dots", "aria-hidden": "true" }, Array.from({ length: x.all }, () => h("i")))),
        h("div", { class: "row push" }, btn("btn2", "Pause", pause), btn("btn2", "Show test", () => { if (box.open) go("run"); else { view = "run"; open(); } })));
    }
    $(".t-pc", strip).textContent = x.percent + "%";
    $(".t-mini p", strip).textContent = `${x.model} · ${x.j.held ? "paused" : `question ${Math.min(x.asked + 1, x.all)} of ${x.all}`} · ${x.rate} right`;
    [...$(".t-dots", strip).children].forEach((d, i) => { d.className = x.j.marks[i] || (i === x.asked && !x.j.held ? "now" : ""); });
    $("button", strip).textContent = pauseText(x.j);
  }

  // ---- 3. results
  const applied = (id) => S.applied === id;
  async function apply(id) {
    await post("apply", { run: id });
    await refresh();
    shown = "";
    draw();
    toast("Applied. The model menu now shows the best model first.");
  }
  function table(r) {
    return h("ol", { class: "t-lanes" }, r.models.map((m) => {
      const l = lane(r.id, m.model, m.total, r.old);
      fillDone(l, m, true);
      l.place.textContent = m.place + ".";
      return l.row;
    }),
    r.failed.map((m) => h("li", { class: "t-lane" }, h("div", { class: "t-line" }, h("span"), h("b", {}, m.model), h("span", { class: "quiet" }, "Not tested"), h("p", { class: "t-under quiet" }, m.error)))));
  }
  let drawn = 0; // finished models on the results page
  function applyButton(id, text, cls) { return applied(id) ? h("span", { class: "t-tag" }, "In the menu") : btn(cls, text, act(() => apply(id))); }
  let result = "";
  const openResult = act(async (id) => { await load(); result = id; go("result"); });
  function drawSoFar(r) {
    const l = lane(r.id, S.job.models[S.job.at]);
    fillLive(l);
    if (shown === "result" && drawn === r.models.length + r.failed.length && box.contains(l.row)) return; // the same rows: leave the page alone
    drawn = r.models.length + r.failed.length;
    const top = $(".t-body", box) ? $(".t-body", box).scrollTop : 0;
    page("Results so far", [
      drawn ? table(r) : null,
      h("p", { class: "t-label" }, "Being tested now"), h("ul", { class: "t-lanes" }, l.row), legend(),
    ], [r.models.length ? applyButton(r.id, "Apply so far", "btn") : null, h("span", { class: "quiet" }, r.models.length ? "Models that finish later join the ranking by themselves." : "You can apply the ranking when the first model is done."), btn("btn2 push", "View questions", () => go("questions"))], "choose");
    $(".t-body", box).scrollTop = top;
  }
  function drawResult() {
    const r = S.runs.find((x) => x.id === result);
    if (!r) { go("choose"); return; }
    if (finished === r.id) finished = "";
    if (mine() && S.job.run === r.id) { drawSoFar(r); return; }
    const best = r.models[0], others = S.latest.models.length > r.models.length;
    page(best ? (!best.right ? "No model got a question right" : best.equal && r.models.length > 1 ? `${best.model} is on top, but it's close` : r.models.length > 1 ? `${best.model} did best in this test` : `${best.model}: ${best.percent}% right`) : "No model could be tested", [
      h("p", { class: "quiet" }, `Tested on ${when(r.started)}.${r.status === "stopped" ? ` The test was stopped early.${r.note ? ` ${r.note}.` : ""}` : ""}`),
      r.old ? h("p", { class: "warn soft" }, `${name}'s questions or instructions have changed since then. Test again for a fair result.`) : null,
      table(r), best ? legend() : null,
      r.models.some((m) => m.equal) ? h("p", { class: "quiet" }, "Models within 10 points are about equal: with this few questions, the difference can be chance.") : null,
    ], [best ? applyButton(r.id, "Apply this ranking", "btn") : null,
      best && others && !r.old ? (applied(LATEST) ? h("span", { class: "t-tag" }, "Combined ranking in the menu") : btn("btn2", "Apply with earlier tests", act(() => apply(LATEST)), { title: "Uses the latest score of each model" })) : null,
      btn("btn2 push", "View questions", () => go("questions")), S.job ? null : btn("btn2", "Test again", () => { off = null; go("choose"); })], view === "result" && S.runs.length > 1 ? "past" : "choose");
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
  let from = "choose";
  function drawQuestions() {
    page(`${plural(questions.length, "question")} for ${name}`, [
      h("p", { class: "quiet" }, "All texts are made up. A model gets a question right only when every rule under it is met. Code checks the rules, not another AI."),
      h("ol", { class: "t-list" }, questions.map((q, i) => h("li", {}, h("div", { class: "t-line" }, h("span", { class: "t-place" }, i + 1), h("div", { class: "t-ask" }, q.ask), h("span"),
        h("ul", { class: "t-rules t-under" }, q.rules.map((r) => h("li", {}, r))))))),
    ], null, from);
  }

  function draw() {
    if (mine() ? view === "choose" : view === "run") view = home();
    ({ choose: drawChoose, run: drawRun, result: drawResult, past: drawPast, questions: drawQuestions })[view]();
  }
  function follow() { clearTimeout(timer); timer = setTimeout(tick, 500); }
  // Follows a running test, on whatever page the person is.
  async function tick() {
    clearTimeout(timer);
    const run = mine() ? S.job.run : "", other = S.job && !run;
    try { await refresh(); } catch (e) { toast(e.message); }
    if (run && !mine()) {
      const r = S.runs.find((x) => x.id === run);
      if (!r) toast("Stopped. No model was done yet.");
      else if (r.note) toast(r.note + ".");
      if (r && box.open && (view === "run" || (view === "result" && result === run))) { result = run; view = "result"; shown = ""; } else if (r) finished = run;
      if (box.open && !["questions", "past"].includes(view)) draw();
    } else if (box.open && (run ? view === "run" || (view === "result" && result === run) : other && !S.job && view === "choose")) draw();
    drawStrip();
    if (S.job) follow();
  }
  function open() {
    shown = "";
    if (!box.open) box.showModal();
    draw();
    if (S.job) follow();
  }
  $("#test").addEventListener("click", act(async () => { await load(); await refresh(); off = null; view = home(); open(); }));
  box.addEventListener("close", () => { const t = $("#toast"); if (box.contains(t)) document.body.append(t); drawStrip(); });
  box.addEventListener("click", (ev) => { if (ev.target === box) close(); });
  refresh().then(async () => { if (mine()) { await load(); view = "run"; open(); } }).catch((e) => toast(e.message));
}
