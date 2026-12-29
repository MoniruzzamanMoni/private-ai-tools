"use strict";
{
  const SAMPLE = `Hi Farhana,

I have went to the office yesterday, he dont reply me about the report. The informations we need for the client is still missing, and the meeting is on 14 January at 3:30 pm.

Can you explain me how the export works? The guide is here: https://wiki.shop.example/export

Thanks,
Tanvir`;
  let S = keep.get("state", { text: "", mode: "fix", tone: "clear", changes: null, findings: [] }), job = null, view = true;
  const save = () => { S.text = $("#text").value; keep.set("state", S); };
  const result = () => S.changes.map((c) => (c.undone ? c.old : c.new)).join("");

  // Colours the words, not the spaces around them.
  const mark = (tag, t) => t.trim() ? [t.match(/^\s*/)[0], h(tag, {}, t.trim()), t.match(/\s*$/)[0]] : t ? h(tag, {}, t) : null;
  function draw() {
    for (const b of $("#mode").children) b.setAttribute("aria-pressed", String(b.dataset.mode === S.mode));
    for (const b of $("#tones").children) b.setAttribute("aria-pressed", String(b.dataset.tone === S.tone));
    $("#tones").hidden = S.mode !== "polish";
    $("#go").textContent = job ? "Stop" : S.mode === "fix" ? "Fix mistakes" : "Polish";
    $("#go").disabled = !job && (!modelReady() || !$("#text").value.trim());
    const has = !!S.changes && !job;
    $("#copy").disabled = !has;
    $("#again").hidden = $("#view").hidden = !has;
    $("#findings").hidden = !has || !S.findings.length;
    if (job) return;
    const n = has ? S.changes.filter((c) => c.old !== c.new && !c.undone).length : 0;
    $("#count").textContent = has ? (n ? `${plural(n, "change")}. Click one to undo it.` : "No changes.") : "";
    $("#view").textContent = view ? "Hide changes" : "Show changes";
    $("#view").setAttribute("aria-pressed", String(view));
    if (!has) { $("#out").replaceChildren(h("span", { class: "quiet" }, "The new version appears here.")); return; }
    $("#out").replaceChildren(...S.changes.map((c) => {
      if (c.old === c.new) return document.createTextNode(c.old);
      if (!view) return document.createTextNode(c.undone ? c.old : c.new);
      const flip = () => { c.undone = !c.undone; save(); draw(); };
      if (c.undone) return h("button", { type: "button", class: "chg undone", title: "Click to use the change again", onclick: flip }, c.old || "‸");
      return h("button", { type: "button", class: "chg", title: "Click to undo", onclick: flip }, mark("del", c.old), c.old.trim() && c.new.trim() ? " " : null, mark("ins", c.new));
    }));
    const box = (list, cls, title) => list.length ? h("div", { class: "warn " + cls }, h("b", {}, title), h("ul", {}, list.map((f) => h("li", {}, f.text)))) : null;
    $("#findings").replaceChildren(...[box(S.findings.filter((f) => f.hard), "", "Facts changed. Check these before you send it:"),
      box(S.findings.filter((f) => !f.hard), "soft", "Worth a look:")].filter(Boolean));
  }

  $("#go").addEventListener("click", act(async () => {
    if (job) { job.abort(); return; }
    job = new AbortController();
    const part = h("span", {}), secs = h("span", { class: "quiet" });
    $("#out").replaceChildren(h("div", { class: "busy" }, S.mode === "fix" ? "Looking for mistakes" : "Polishing", part, secs));
    draw();
    const stop = clock(secs);
    try {
      const r = await apiStream("edit", { text: $("#text").value, tone: S.mode === "polish" ? S.tone : "" }, job.signal, (p) => { part.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
      S.changes = r.changes; S.findings = r.findings;
      save();
    } finally { stop(); job = null; draw(); }
  }));
  $("#mode").addEventListener("click", (ev) => { const b = ev.target.closest("button"); if (b && !job) { S.mode = b.dataset.mode; save(); draw(); } });
  $("#tones").addEventListener("click", (ev) => { const b = ev.target.closest("button"); if (b && !job) { S.tone = b.dataset.tone; save(); draw(); } });
  $("#text").addEventListener("input", () => { save(); if (!job) draw(); });
  $("#sample").addEventListener("click", () => { $("#text").value = SAMPLE; save(); draw(); $("#go").focus(); });
  $("#clear").addEventListener("click", () => { if (job) job.abort(); $("#text").value = ""; S.changes = null; S.findings = []; save(); draw(); });
  $("#view").addEventListener("click", () => { view = !view; draw(); });
  $("#copy").addEventListener("click", () => copyText(result()));
  $("#again").addEventListener("click", () => { $("#text").value = result(); S.changes = null; S.findings = []; save(); draw(); $("#text").focus(); });
  $("#text").value = S.text;
  document.addEventListener("model", draw);
  draw();
}
