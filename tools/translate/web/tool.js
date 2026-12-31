"use strict";
(async () => {
  const SAMPLES = [`Beste mevrouw Nair,

Uw huurcontract eindigt op 31 maart 2027. Wilt u langer blijven? Stuur ons dan vóór 15 januari het formulier: https://hillhousing.example/verlengen

De nieuwe huur is € 925,50 per maand. U hoeft geen nieuwe borg te betalen.

Met vriendelijke groet,
Tomas Hill`, `প্রিয় তানভীর,

আগামী রবিবার, ১৭ জানুয়ারি বিকেল ৩:৩০-এ আমাদের মিটিং আছে। তুমি না আসতে পারলে আমাকে আগেই জানিও।

খরচ হয়েছে ১২,৫০০ টাকা, রসিদগুলো তোমার ইমেইলে পাঠিয়েছি।

ধন্যবাদ,
প্রিয়া`];
  let S = keep.get("state", { text: "", from: "", to: "en", other: "bn", out: "", used: "", findings: [], back: "" }), job = null, sample = 0, list = [];
  try { list = (await api("languages")).languages; } catch (e) { toast(e.message); return; }
  const lang = (c) => list.find((l) => l.code === c) || { name: "" };
  const text = $("#text"), out = $("#out");
  $("#from").append(h("option", { value: "" }, "Find it for me"), ...list.map((l) => h("option", { value: l.code }, l.name)));
  $("#to").append(...list.filter((l) => l.only !== "from").map((l) => h("option", { value: l.code }, l.name)));
  const save = () => { S.text = text.value; S.out = out.value; keep.set("state", S); };
  // The old translation belongs to another text or language.
  function forget() { out.value = ""; S.used = ""; S.findings = []; S.back = ""; }

  function draw() {
    $("#from").value = S.from; $("#to").value = S.to;
    out.lang = S.to; out.dir = lang(S.to).dir || "ltr";
    text.lang = S.from || S.used;
    const has = !!out.value.trim(), busy = !!job;
    $("#found").textContent = !S.from && S.used ? `This is ${lang(S.used).name}` : "";
    $("#go").textContent = busy ? "Stop" : "Translate";
    $("#go").disabled = !busy && (!modelReady() || !text.value.trim());
    for (const id of ["from", "to", "swap", "clear"]) $("#" + id).disabled = busy;
    text.readOnly = out.readOnly = busy;
    for (const id of ["copy", "save"]) $("#" + id).disabled = busy || !has;
    $("#check").disabled = busy || !has || !modelReady() || !S.used || lang(S.used).only === "from";
    $("#check").textContent = "Translate it back";
    $("#busy").hidden = !busy;
    const box = (l, cls, title) => l.length ? h("div", { class: "warn " + cls }, h("b", {}, title), h("ul", {}, l.map((f) => h("li", {}, f.text)))) : null;
    $("#findings").hidden = busy || !S.findings.length;
    $("#findings").replaceChildren(...[box(S.findings.filter((f) => f.hard), "", "Check these before you use it:"), box(S.findings.filter((f) => !f.hard), "soft", "Worth a look:")].filter(Boolean));
    $("#back").hidden = !S.back;
    if (S.back) $("#back").replaceChildren(h("b", {}, `What it says, back in ${lang(S.used).name}`), h("p", { lang: S.used, dir: lang(S.used).dir || "ltr" }, S.back), h("p", { class: "quiet" }, "Compare this with your text. If the meaning differs, one of the two translations is wrong."));
    const now = AI.own || AI.model, made = AI.models.find((m) => /translategemma/i.test(m.name));
    $("#tip").hidden = !AI.running || !now || /translategemma/i.test(now);
    $("#tip").replaceChildren(...(made ? [`Tip: choose ${made.name} as the model at the top. It is made for translating.`] : ["Tip: TranslateGemma is a local model made for translating, also into Bangla. Get it in the terminal: ", h("code", {}, "ollama pull translategemma:4b")]));
  }

  async function run(what, body, show) {
    if (job) { job.abort(); return null; }
    const mine = job = new AbortController(), part = h("span", {}), secs = h("span", { class: "quiet" });
    $("#busy").replaceChildren(h("span", {}, what), part, secs);
    draw();
    const stop = clock(secs);
    try {
      let sofar = "";
      return await apiStream("translate", body, mine.signal, (p) => { sofar += p.text; show(sofar, p); part.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
    } finally { stop(); job = null; }
  }

  $("#go").addEventListener("click", act(async () => {
    if (job) { job.abort(); return; }
    forget();
    try {
      const r = await run("Translating", { text: text.value, from: S.from, to: S.to }, (t, p) => { out.value = t; S.used = p.from; });
      if (r) { out.value = r.text; S.used = r.from; S.findings = r.findings; }
    } finally { save(); draw(); }
  }));
  $("#check").addEventListener("click", act(async () => {
    S.back = "";
    try {
      const r = await run("Translating it back", { text: out.value, from: S.to, to: S.used }, () => {});
      if (r) S.back = r.text;
    } finally { save(); draw(); if (S.back) $("#back").scrollIntoView({ block: "nearest" }); }
  }));

  // Never the same language twice: the other menu takes the old one.
  $("#from").addEventListener("change", (ev) => { const old = S.from || S.used; S.from = ev.target.value; if (S.from && S.from === S.to) S.to = old && old !== S.to && lang(old).only !== "from" ? old : S.other; forget(); save(); draw(); });
  $("#to").addEventListener("change", (ev) => { const old = S.to; S.to = ev.target.value; if (S.from === S.to) S.from = old; if (old !== S.to) S.other = old; forget(); save(); draw(); });
  $("#swap").addEventListener("click", () => {
    const from = S.from || S.used || S.other, to = S.to;
    if (lang(from).only === "from" || from === to) S.to = to === "bn" ? "en" : "bn"; else S.to = from;
    S.from = to;
    const t = out.value;
    forget();
    if (t.trim()) text.value = t;
    save(); draw();
  });
  text.addEventListener("input", () => { if (S.used && !S.from) S.used = ""; save(); if (!job) draw(); });
  out.addEventListener("input", () => { S.back = ""; save(); draw(); });
  $("#clear").addEventListener("click", () => { text.value = ""; forget(); save(); draw(); text.focus(); });
  $("#sample").addEventListener("click", () => { if (job) return; text.value = SAMPLES[sample++ % SAMPLES.length]; S.from = ""; forget(); S.to = "en"; save(); draw(); $("#go").focus(); });
  $("#copy").addEventListener("click", () => copyText(out.value));
  $("#save").addEventListener("click", () => saveText(out.value, "translation.txt"));

  const open = act(async (file) => {
    if (job) return;
    toast(`Reading ${file.name}…`, true);
    const f = await readFile(file);
    text.value = f.pages.map((p) => p.trim()).filter(Boolean).join("\n\n");
    S.from = ""; forget(); save(); draw();
    toast(f.model ? `Read from a picture by ${f.model}. Compare names and numbers with the original.` : "");
  });
  $("#file").addEventListener("change", (ev) => { const f = ev.target.files[0]; ev.target.value = ""; if (f) open(f); });
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = ev.dataTransfer.files[0]; if (f) open(f); });
  text.value = S.text; out.value = S.out;
  document.addEventListener("model", draw);
  draw();
})();
