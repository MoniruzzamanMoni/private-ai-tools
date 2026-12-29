"use strict";
{
  const SAMPLE = `From: Sam Carter <sam.carter@shop.example>
Subject: Escalation: refund for order 88-41207

Hi team,
Our customer Priya Nair (Nair Design Ltd) called again about order 88-41207. She was charged twice and wants a refund. Her number is +44 20 7946 0958 and she's at 14 Elm Street, Bristol BS1 4DJ.
Priya says the checkout page showed "Payment failed" both times. Can someone check the payment logs for 10.20.3.44 around 14:05?
Thanks,
Sam`;
  const ANSWER = `Hi [PERSON_2],

Sorry about the double charge on order [ID_1]. The payment was taken twice, and we have refunded the second one. It should reach your card in 3 to 5 working days.

If you have any questions, just reply to this email.

Best regards,
[PERSON_1]`;
  const TYPES = { person: "Person", company: "Company", email: "Email", phone: "Phone", address: "Address", id: "ID", ip: "IP address", secret: "Password or key", other: "Private" };
  // items: what was found, each with on = hidden. Kept only until this tab is closed.
  let S = keep.get("state", { text: "", items: null, pieces: [], real: {}, answer: "" }), job = null, restored = "";
  const save = () => keep.set("state", S);
  const cleanText = () => S.pieces.map((p) => p.text).join("");

  function draw() {
    const sheet = $("#clean"), on = S.items ? S.items.filter((x) => x.on) : [];
    $("#find").textContent = job ? "Stop" : "Hide private details";
    $("#find").disabled = !job && (!modelReady() || !$("#text").value.trim());
    $("#more").hidden = $("#found").hidden = !S.items || !!job;
    $("#copy").disabled = !S.items || !!job;
    if (job) return;
    $("#count").textContent = S.items ? (on.length ? `${plural(on.length, "detail")} hidden. Read it once before you paste it: the model can miss something.` : "Nothing private was found. Read it once to be sure.") : "";
    if (!S.items) { sheet.replaceChildren(h("span", { class: "quiet" }, "The safe version appears here.")); return; }
    sheet.replaceChildren(...S.pieces.map((p) => p.item === undefined ? document.createTextNode(p.text)
      : h("button", { type: "button", class: "mark t-" + p.type, title: `Hides “${p.value}”. Click to show it.`, onclick: act(() => toggle(p.item)) }, p.text)));
    const mark = Object.fromEntries(Object.entries(S.real).map(([m, v]) => [v, m]));
    $("#found").replaceChildren(h("ul", {}, S.items.map((x) => h("li", { class: x.on ? "" : "off" }, h("span", {}, x.text),
      h("span", { class: "quiet" }, x.on ? mark[x.text] || TYPES[x.type] : "Visible"),
      h("button", { type: "button", onclick: act(() => toggle(x.text)) }, x.on ? "Show" : "Hide")))));
  }
  async function rebuild() {
    const r = await api("hide", { text: S.text, items: S.items.filter((x) => x.on) });
    S.pieces = r.pieces; S.real = r.real;
    save(); draw(); await restore();
  }
  async function toggle(text) { const x = S.items.find((i) => i.text === text); x.on = !x.on; await rebuild(); }

  $("#find").addEventListener("click", act(async () => {
    if (job) { job.abort(); return; }
    job = new AbortController();
    const text = $("#text").value, part = h("span", {}), secs = h("span", { class: "quiet" });
    $("#clean").replaceChildren(h("div", { class: "busy" }, h("span", {}, "Looking for private details"), part, secs));
    draw();
    const stop = clock(secs);
    try {
      const r = await apiStream("find", { text }, job.signal, (p) => { part.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
      S.text = text;
      S.items = r.items.map((x) => ({ ...x, on: true }));
      job = null;
      await rebuild();
    } finally { stop(); job = null; draw(); }
  }));
  $("#text").addEventListener("input", draw);
  $("#sample").addEventListener("click", () => { $("#text").value = SAMPLE; draw(); $("#find").focus(); });
  $("#forget").addEventListener("click", () => {
    if (job) job.abort();
    S = { text: "", items: null, pieces: [], real: {}, answer: "" };
    $("#text").value = $("#answer").value = "";
    save(); draw(); restore();
    toast("Cleared. The real details are forgotten too.");
  });
  $("#copy").addEventListener("click", () => copyText(cleanText()));
  document.addEventListener("selectionchange", () => {
    const s = getSelection();
    if (s.isCollapsed || !$("#clean").contains(s.anchorNode) || !$("#clean").contains(s.focusNode)) return;
    const t = s.toString().trim();
    if (t && S.text.includes(t)) $("#missed").value = t;
  });
  $("#more").addEventListener("submit", act(async (ev) => {
    ev.preventDefault();
    const t = $("#missed").value.trim();
    if (!t) return;
    if (!S.text.includes(t)) throw new Error("That isn't in your text. Check the spelling and capitals.");
    const old = S.items.find((x) => x.text === t);
    if (old) old.on = true; else S.items.push({ text: t, type: "other", by: "you", on: true });
    $("#missed").value = "";
    await rebuild();
    if (!S.pieces.some((p) => p.item === t)) toast("That is part of a longer word. Select the whole word.");
  }));

  // ---- putting the real details back
  async function restore() {
    S.answer = $("#answer").value;
    save();
    const box = $("#real"), none = !Object.keys(S.real).length;
    if (!S.answer.trim() || none) {
      restored = "";
      $("#copy2").disabled = true; $("#unknown").hidden = true;
      box.replaceChildren(h("span", { class: "quiet" }, none ? "Hide something first in step 1. This page needs to know what each placeholder stands for." : "The answer appears here with the real names and numbers."));
      return;
    }
    const r = await api("restore", { text: S.answer, real: S.real });
    restored = r.pieces.map((p) => p.text).join("");
    box.replaceChildren(...r.pieces.map((p) => p.value ? h("span", { class: "fresh", title: p.value }, p.text) : document.createTextNode(p.text)));
    const u = [...new Set(r.unknown)];
    $("#unknown").hidden = !u.length;
    $("#unknown").textContent = `Not known, so left as they are: ${u.join(", ")}`;
    $("#copy2").disabled = false;
  }
  $("#answer").addEventListener("input", act(restore));
  $("#sample2").addEventListener("click", act(async () => { $("#answer").value = ANSWER; await restore(); }));
  $("#copy2").addEventListener("click", () => copyText(restored));
  $("#mode").addEventListener("click", (ev) => {
    const b = ev.target.closest("button");
    if (!b) return;
    for (const x of $("#mode").children) x.setAttribute("aria-pressed", String(x === b));
    $("#hide").hidden = b.dataset.mode !== "hide";
    $("#back").hidden = b.dataset.mode !== "back";
  });

  $("#text").value = S.text;
  $("#answer").value = S.answer;
  document.addEventListener("model", draw);
  draw();
  restore().catch((e) => toast(e.message));
}
