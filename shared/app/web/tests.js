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
  function page(title, body, foot, back, tabs) {
    Graphs.hideTip();
    box.classList.toggle("wide", !!tabs);
    const head = h("header", { class: "t-head" }, h("div", {}, h("h2", { id: "tests-title", tabindex: "-1" }, title)));
    head.append(h("div", { class: "row push" }, back ? btn("btn2", "Back", () => go(back === "choose" ? home() : back)) : null, view === "run" || !back ? btn("btn2", "Close", close) : null));
    const restore = spare();
    box.replaceChildren(head, tabs || "", h("div", { class: "t-body" }, body), foot ? h("footer", { class: "t-foot" }, foot) : "");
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
  function lane(run, model, count = S.questions, old = false, tested = "") {
    const key = [run, model, run === LATEST ? tested : ""].join(" ");
    if (!lanes.has(key)) lanes.set(key, newLane(run, model, count, old));
    return lanes.get(key);
  }
  function newLane(run, model, count, old) {
    const cells = h("div", { class: "t-cells", role: "group", "aria-label": `Answers of ${model}` });
    const score = h("span", { class: "t-score" }), place = h("span", { class: "t-place" }), note = h("p", { class: "quiet" }), avg = h("span");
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
    const row = h("li", { class: "t-lane" }, h("div", { class: "t-line" }, place, h("b", {}, model), h("div", { class: "t-rate" }, score, avg), h("div", { class: "t-under" }, cells, note, room)));
    // Only new boxes are filled, so the others don't move again.
    function fill(marks, now) {
      [...cells.children].forEach((c, i) => {
        const m = marks[i];
        if (m && c.disabled) { c.disabled = false; c.classList.add(m, "fresh"); c.setAttribute("aria-label", `Question ${i + 1}: ${NAMES[m]}`); }
        c.classList.toggle("now", !!now && i === marks.length);
      });
    }
    return { row, fill, score, place, note, avg };
  }
  const legend = () => h("p", { class: "t-legend quiet" }, h("i", { class: "t-cell r" }), "Right", h("i", { class: "t-cell w" }), "Wrong", h("span", {}, "Press a box to see the question and the answer."));
  const time = (s) => s < 60 ? `${Math.round(s)} s` : `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;

  // ---- 2. while it runs
  function live() { // the numbers of the running test
    const j = S.job, all = S.questions, asked = j.marks.length, total = j.models.length * all, sum = j.at * all + asked;
    const right = [...j.marks].filter((x) => x === "r").length;
    return { j, all, asked, total, sum, right, percent: Math.round(100 * sum / total), model: j.models[j.at], rate: asked ? Math.round(100 * right / asked) + "%" : "–", avg: asked ? `${(j.seconds / asked).toFixed(1)} s avg` : "" };
  }
  const pauseText = (j) => j.pause ? "Continue" : "Pause";
  const pause = act(async () => { await call("/api/test/pause", { pause: !S.job.pause }); await tick(); });
  function fillLive(l) { // the row of the model that is tested now
    const x = live();
    l.fill(x.j.marks, !x.j.held);
    l.score.textContent = x.rate;
    l.avg.textContent = x.avg;
    l.place.textContent = "";
    l.note.textContent = x.asked ? `${x.right} of ${x.asked} right so far` : "Loading the model…";
  }
  function fillDone(l, m, more) {
    l.fill(m.marks);
    l.score.textContent = m.percent + "%";
    l.avg.textContent = `${m.seconds.toFixed(1)} s avg`;
    l.row.classList.remove("wait");
    l.note.textContent = [`${m.right} of ${m.total} right`, more && m.equal ? "about equal" : "", ...(more ? S.groups : []).filter((g) => (m.scores || {})[g]).map((g) => `${g} ${m.scores[g][0]}/${m.scores[g][1]}`)].filter(Boolean).join(" · ");
  }
  let R = null; // the parts of this page that change
  function drawRun() {
    const x = live(), j = x.j;
    if (shown !== "run" || !R || R.run !== j.run) {
      R = { run: j.run, percent: h("b", { class: "t-big" }), avg: h("span"), count: h("p"), track: bar(0, "Test progress"), ask: h("p", { class: "t-now" }), clock: h("p", { class: "quiet" }), pause: btn("btn", "Pause", pause), results: btn("btn2", "Results so far", () => openResult(j.run)) };
      page(`Testing ${plural(j.models.length, "model")} for ${name}`, [
        h("div", { class: "t-top" }, h("div", { class: "t-main" }, R.percent, R.avg), h("div", {}, R.count, R.clock)), R.track, R.ask,
        h("ul", { class: "t-lanes" }, j.models.map((m) => lane(j.run, m).row)), legend(),
      ], [R.pause, btn("btn2 sure", "Stop", act(async () => { await call("/api/test/stop", {}); await tick(); }), { title: "Finished models keep their result" }),
        h("span", { class: "push" }), R.results, btn("btn2", "View questions", () => go("questions"))]);
    }
    const done = S.runs.find((r) => r.id === j.run) || { models: [], failed: [] };
    R.percent.textContent = x.percent + "%";
    R.avg.textContent = x.avg ? x.avg.replace("avg", "average") : "";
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
    $(".t-mini p", strip).textContent = `${x.model} · ${x.j.held ? "paused" : `question ${Math.min(x.asked + 1, x.all)} of ${x.all}`} · ${x.rate} right${x.avg ? ` · ${x.avg}` : ""}`;
    [...$(".t-dots", strip).children].forEach((d, i) => { d.className = x.j.marks[i] || (i === x.asked && !x.j.held ? "now" : ""); });
    $("button", strip).textContent = pauseText(x.j);
  }

  // ---- 3. results
  const applied = (id) => S.applied === id;
  async function apply(id) {
    await post("apply", { run: id });
    await refresh();
    drawn = "";
    draw();
    toast("Applied. The model menu now shows the best model first.");
  }
  function table(r) {
    return h("ol", { class: "t-lanes" }, r.models.map((m) => {
      const l = lane(r.id, m.model, m.total, r.old, m.tested);
      fillDone(l, m, true);
      l.place.textContent = m.place + ".";
      return l.row;
    }),
    r.failed.map((m) => h("li", { class: "t-lane" }, h("div", { class: "t-line" }, h("span"), h("b", {}, m.model), h("span", { class: "quiet" }, "Not tested"), h("p", { class: "t-under quiet" }, m.error)))));
  }
  function applyButton(id, text, cls) { return applied(id) ? h("span", { class: "t-tag" }, "In the menu") : btn(cls, text, act(() => apply(id))); }
  let result = "";
  const openResult = act(async (id) => { await load(); result = id; drawn = ""; go("result"); });
  // The result has four parts, and all of them also work while the test runs.
  const TABS = [["pick", "Best pick"], ["ranking", "Ranking"], ["graphs", "Graphs"], ["answers", "Answers"]];
  let tab = "pick", drawn = "";
  const limits = { size: Infinity, time: Infinity };
  const sizeOf = (m) => { const x = AI.models.find((a) => a.name === m.model); return x ? x.size / 1e9 : 0; }; // 0: it was removed since
  const secs = (n) => `${n.toFixed(1)} s`, gb = (n) => n ? `${n.toFixed(1)} GB` : "size unknown";
  const panel = (title, about, ...kids) => h("section", { class: "g-panel" }, h("h3", {}, title), about ? h("p", { class: "quiet" }, about) : null, kids);
  const wide = () => Math.max(280, Math.min(box.clientWidth || innerWidth, 1120) - (innerWidth <= 560 ? 72 : 96)); // the room for a graph

  function pickTab(r) {
    const sizes = r.models.map(sizeOf), topSize = Math.max(1, Math.ceil(Math.max(...sizes))), topTime = Math.max(.5, Math.ceil(Math.max(...r.models.map((m) => m.seconds)) * 2) / 2);
    const hero = h("div", { class: "g-hero" }), plot = h("div");
    const fits = (m) => (limits.size >= topSize || (sizeOf(m) && sizeOf(m) <= limits.size)) && (limits.time >= topTime || m.seconds <= limits.time);
    const fact = (value, label, big) => h("div", {}, h("b", { class: big ? "g-num" : "" }, value), h("span", { class: "quiet" }, label));
    function show() {
      const good = r.models.filter(fits), best = good[0];
      if (!best) hero.replaceChildren(h("p", { class: "t-label" }, "Nothing fits"), h("p", { class: "g-model" }, "No tested model is this small and fast."), h("p", { class: "quiet" }, "Move a limit to the right."));
      else {
        const [lo, hi] = Graphs.range(best.right, best.total), now = AI.own || AI.model, here = AI.models.some((m) => m.name === best.model);
        const near = good.filter((m) => m !== best && m.place === best.place).sort((a, b) => a.seconds - b.seconds)[0];
        const times = near && near.seconds > 0 ? best.seconds / near.seconds : 0;
        hero.replaceChildren(h("p", { class: "t-label" }, good.length < r.models.length ? "Best within your limits" : `Best for ${name}`), h("p", { class: "g-model" }, best.model),
          h("div", { class: "g-facts" }, fact(best.percent + "%", `right, likely ${lo} to ${hi}%`, true), fact(secs(best.seconds), "for a question"), fact(gb(sizeOf(best)), sizeOf(best) ? "model size" : ""), fact(`${best.right} of ${best.total}`, "questions right")),
          near ? h("p", {}, `${near.model} is about equal (${near.percent}%)${times >= 1.3 ? ` and ${times >= 1.95 ? `${Math.round(times)} times faster` : "faster"}` : ""}.`) : "",
          h("div", { class: "row" }, !here ? null : now === best.model ? h("span", { class: "t-tag" }, `${name} uses it now`) : btn("btn2", `Use ${best.model}`, act(async () => {
            await call("/api/model", { tool: AI.model ? TOOL : "", model: best.model });
            await loadModels(); show(); toast(`${name} now uses ${best.model}.`);
          }))));
      }
      const known = r.models.filter(sizeOf);
      plot.replaceChildren(known.length ? Graphs.scatter({ width: wide(), unit: " GB", label: "Model size", limit: limits.size < topSize ? limits.size : null,
        points: known.map((m) => ({ name: m.model, x: sizeOf(m), y: m.percent, tip: `${m.percent}%, ${gb(sizeOf(m))}, ${secs(m.seconds)}`, off: !fits(m), best: m === best })) }) : h("p", { class: "quiet" }, "These models are no longer on this computer, so their size is unknown."));
    }
    function slider(key, text, max, step, unit) {
      const out = h("output", {}), say = () => { out.textContent = limits[key] >= max ? "Any" : `${limits[key]} ${unit}`; };
      const input = h("input", { type: "range", min: step, max, step, value: Math.min(max, limits[key]), oninput: () => { limits[key] = +input.value >= max ? Infinity : +input.value; say(); show(); } });
      say();
      return h("label", { class: "g-slider" }, h("span", {}, text, out), input);
    }
    show();
    return [h("div", { class: "g-two" }, hero, h("div", { class: "g-panel" }, h("h3", {}, "Your limits"), slider("size", "Model size up to", topSize, .5, "GB"), slider("time", "Time for a question up to", topTime, topTime > 10 ? .5 : .1, "s"))),
      panel("Is a bigger model worth it?", "Higher is better, further left is smaller. The line joins the models that no smaller one beats.", plot)];
  }

  function rankingTab(r) {
    const top = r.models[0], [lo, hi] = Graphs.range(top.right, top.total), same = r.models.filter((m) => m !== top && m.place === top.place);
    return [panel("Score", `${top.model} got ${top.percent}%. With only ${top.total} questions, its true score is likely between ${lo} and ${hi}%.${same.length ? ` ${same.map((m) => m.model).join(" and ")} ${same.length > 1 ? "are" : "is"} about equal.` : ""}`,
      h("div", { class: "g-scroll" }, h("table", { class: "g-table" }, h("thead", {}, h("tr", {}, ["", "Model", "Score", "Likely range", "Right", ...S.groups, "Average time", "Size"].map((t) => h("th", { scope: "col" }, t)))),
        h("tbody", {}, r.models.map((m) => {
          const [a, b] = Graphs.range(m.right, m.total), band = h("i", { class: "band" }), fill = h("i");
          band.style.left = a + "%"; band.style.width = b - a + "%"; fill.style.width = m.percent + "%";
          return h("tr", {}, h("td", {}, m.place + "."), h("th", { scope: "row" }, m.model), h("td", {}, h("div", { class: "g-score" }, h("b", {}, m.percent + "%"), h("span", { class: "g-track", "aria-hidden": "true" }, band, fill))),
            h("td", {}, `${a}–${b}%`), h("td", {}, `${m.right}/${m.total}`), S.groups.map((g) => { const x = (m.scores || {})[g]; return h("td", {}, x ? `${x[0]}/${x[1]}` : "–"); }), h("td", {}, secs(m.seconds)), h("td", {}, sizeOf(m) ? gb(sizeOf(m)) : "–"));
        })))), h("p", { class: "g-key quiet" }, h("i"), "Score", h("i", { class: "band" }), "Likely range (95%)")),
      r.failed.length ? panel("Not tested", "", r.failed.map((m) => h("p", { class: "keep-words" }, h("b", {}, m.model), ` ${m.error}`))) : null];
  }

  function graphsTab(r) {
    // The topics of the questions; after the questions changed, only the kinds of checks are known.
    const topics = r.old ? S.groups : [...new Set(questions.map((q) => q.topic))];
    const cells = (m) => topics.map((t) => {
      if (r.old) { const x = (m.scores || {})[t] || [0, 0]; return { right: x[0], total: x[1] }; }
      const list = [...m.marks].filter((_, i) => questions[i] && questions[i].topic === t);
      return { right: list.filter((x) => x === "r").length, total: list.length };
    });
    const rows = r.models.map((m) => ({ name: m.model, cells: [...cells(m), m] }));
    const hard = r.old ? [] : questions.map((q, i) => ({ q, i, by: r.models.filter((m) => m.marks[i] === "w") })).filter((x) => x.by.length).sort((a, b) => b.by.length - a.by.length || a.i - b.i).slice(0, 5);
    return [panel("What is each model good at?", "Percent of the questions right, for each topic.", Graphs.heat([...topics, "All"], rows)),
      topics.length > 2 ? panel("The shape of each model", "The further out, the better. A full shape means good at everything.", h("div", { class: "g-webs" }, r.models.slice(0, 6).map((m) => h("figure", {}, h("figcaption", {}, h("b", {}, m.model), h("span", { class: "quiet" }, m.percent + "%")),
        Graphs.web(topics, cells(m).map((c) => c.total ? c.right / c.total : 0), m.model))))) : null,
      panel("Is a slower model worth the wait?", "Higher is better, further left is faster.", Graphs.scatter({ width: wide(), unit: " s", label: "Time for a question", points: r.models.map((m, i) => ({ name: m.model, x: m.seconds, y: m.percent, tip: `${m.percent}%, ${secs(m.seconds)} for a question`, best: i === 0 })) })),
      hard.length ? panel("The hardest questions", "", h("ol", { class: "g-hard" }, hard.map((x) => h("li", {}, h("div", { class: "t-dots", role: "img", "aria-label": `Wrong: ${x.by.map((m) => m.model).join(", ")}` }, r.models.map((m) => h("i", { class: m.marks[x.i] }))),
        h("p", {}, h("b", {}, `${x.i + 1}. `), x.q.ask.replace(/\s+/g, " ")), h("p", { class: "quiet" }, x.by.length === r.models.length ? "Every model got it wrong" : `Wrong: ${x.by.map((m) => m.model).join(", ")}`))))) : null];
  }

  function drawResult() {
    const r = result === LATEST ? { id: LATEST, models: S.latest.models, failed: [], old: S.latest.old, status: "done" } : S.runs.find((x) => x.id === result);
    if (!r) { go("choose"); return; }
    if (finished === r.id) finished = "";
    const now = mine() && S.job.run === r.id, best = r.models[0], at = best ? tab : "answers";
    let last = null;
    if (now) {
      last = lane(r.id, S.job.models[S.job.at]);
      fillLive(last);
      const key = [r.id, r.models.length, r.failed.length].join();
      if (shown === "result" && drawn === key) return; // nothing new but the running row: leave the page alone
      drawn = key;
    }
    const old = $(".t-body", box), top = shown === "result" && old ? old.scrollTop : 0;
    const title = !best ? (now ? "The first answers" : "No model could be tested") : !best.right ? "No model got a question right"
      : at === "pick" ? `${best.model} ${best.equal && r.models.length > 1 ? "is on top, but it's close" : now ? "is ahead" : "is the best pick"}` : { ranking: "How do they rank?", graphs: "What is each one good at?", answers: "What did they answer?" }[at];
    const tabs = h("div", { class: "t-tabs" }, h("div", { class: "seg", role: "group", "aria-label": "Parts of the result" }, TABS.map(([id, text]) => h("button", { type: "button", "data-tab": id, "aria-pressed": String(id === at), disabled: !best && id !== "answers", onclick: () => {
      tab = id; drawn = ""; drawResult(); $(".t-body", box).scrollTop = 0; $(`[data-tab="${id}"]`, box).focus();
    } }, text))), h("p", { class: "quiet" }, now ? `${r.models.length} of ${S.job.models.length} models done` : r.id === LATEST ? "The latest score of each model" : `${when(r.started)}${r.status === "stopped" ? ` · stopped early${r.note ? `: ${r.note}` : ""}` : ""}`));
    const others = r.id !== LATEST && !now && S.latest.models.length > r.models.length;
    page(title, [
      r.old ? h("p", { class: "warn soft" }, `${name}'s questions or instructions have changed since then. Test again for a fair result.`) : null,
      at === "pick" ? pickTab(r) : at === "ranking" ? rankingTab(r) : at === "graphs" ? graphsTab(r) : [table(r), last ? h("ul", { class: "t-lanes" }, last.row) : null, best || last ? legend() : null],
      at === "ranking" && r.models.some((m) => m.equal) ? h("p", { class: "quiet" }, "Models within 10 points share a place: with this few questions, the difference can be chance.") : null,
    ], [best ? applyButton(r.id, now ? "Apply so far" : "Apply this ranking", "btn") : h("span", { class: "quiet" }, now ? "The graphs appear when the first model is done." : ""),
      now && best ? h("span", { class: "quiet" }, "Models that finish later are added by themselves.") : null,
      best && others && !r.old ? (applied(LATEST) ? h("span", { class: "t-tag" }, "Combined ranking in the menu") : btn("btn2", "Apply with earlier tests", act(() => apply(LATEST)), { title: "Uses the latest score of each model" })) : null,
      btn("btn2 push", "View questions", () => go("questions")), S.job ? null : btn("btn2", "Test again", () => { off = null; go("choose"); })], !now && S.runs.length > 1 ? "past" : "choose", tabs);
    Graphs.tint(box);
    $(".t-body", box).scrollTop = top;
  }
  let size = innerWidth;
  addEventListener("resize", () => { if (box.open && view === "result" && innerWidth !== size) { size = innerWidth; drawn = ""; draw(); } });

  // ---- 4. earlier tests
  function drawPast() {
    page("Past tests", [
      S.latest.models.length ? h("div", { class: "t-box" }, h("div", {}, h("b", {}, "All tests together"), h("p", { class: "quiet" }, `The latest score of each of ${plural(S.latest.models.length, "model")}. New tests are added by themselves.`)), h("div", { class: "row" }, btn("btn2", "View", () => openResult(LATEST)), applyButton(LATEST, "Apply", "btn"))) : null,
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
