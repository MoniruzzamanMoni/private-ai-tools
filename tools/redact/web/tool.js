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
  const EMPTY = { text: "", items: null, pieces: [], real: {}, answer: "", left: [], from: null };
  let S = { ...EMPTY, ...keep.get("state", {}) }, job = null, restored = "";
  let L = { state: "none", entries: [] }, skip = false; // the private list; skip: go on without it, this time
  const save = () => keep.set("state", S);
  const cleanText = () => S.pieces.map((p) => p.text).join("");

  function draw() {
    const sheet = $("#clean"), on = S.items ? S.items.filter((x) => x.on) : [];
    $("#find").textContent = job ? "Stop" : "Hide private details";
    $("#find").disabled = !job && (!modelReady() || !$("#text").value.trim());
    $("#more").hidden = $("#found").hidden = !S.items || !!job;
    const locked = L.state === "locked" && !skip, stop = !S.items || !!job || locked || S.left.length > 0;
    $("#copy").disabled = $("#file2").disabled = stop;
    $("#mine").textContent = "My private list" + (L.state === "locked" ? " · locked" : L.state === "open" ? ` · ${L.entries.length}` : "");
    $("#from").hidden = !S.from;
    if (S.from) $("#from").textContent = `From ${S.from.name}.${S.from.behind.length ? ` Not in this text: ${S.from.behind.join(", ")}.` : ""}${S.from.pdf ? " Text under black boxes in a PDF is included, so check for it." : ""}`;
    $("#gate").hidden = !S.items || !!job || !(locked || S.left.length);
    $("#gate").classList.toggle("soft", locked);
    if (locked) $("#gate").replaceChildren(h("p", {}, "Your private list is locked, so this text isn't checked against it yet."), h("div", { class: "row" }, h("button", { type: "button", class: "btn2", onclick: () => openList() }, "Unlock my list"), h("button", { type: "button", class: "btn2", onclick: () => { skip = true; draw(); } }, "Go on without it")));
    else if (S.left.length) $("#gate").textContent = `This is on your private list and can still be read: ${S.left.join(", ")}. Hide it below before you copy.`;
    if (job) return;
    const fixed = new Map(S.pieces.filter((p) => p.fixed).map((p) => [p.item, p])), n = on.filter((x) => !fixed.has(x.text)).length + fixed.size;
    const checked = L.state === "open" && L.entries.length && !S.left.length ? " Nothing from your private list is left." : "";
    $("#count").textContent = S.items ? (n ? `${plural(n, "detail")} hidden.${checked} Read it once before you paste it: the model can miss something.` : `Nothing private was found.${checked} Read it once to be sure.`) : "";
    if (!S.items) { sheet.replaceChildren(h("span", { class: "quiet" }, "The safe version appears here.")); return; }
    sheet.replaceChildren(...S.pieces.map((p) => p.item === undefined ? document.createTextNode(p.text)
      : h("button", { type: "button", class: "mark t-" + p.type, title: p.fixed ? `Hides “${p.value}”, from your private list.` : `Hides “${p.value}”. Click to show it.`, onclick: act(() => p.fixed ? toast("This is on your private list, so it is always hidden. Take it off the list to show it.") : toggle(p.item)) }, p.text)));
    const mark = Object.fromEntries(Object.entries(S.real).map(([m, v]) => [v, m]));
    const marks = Object.fromEntries(S.pieces.filter((p) => p.item !== undefined).map((p) => [p.item, p.text]));
    $("#found").replaceChildren(h("ul", {}, [...fixed.values()].map((p) => h("li", {}, h("span", {}, p.value), h("span", { class: "quiet" }, p.text), h("span", { class: "always" }, "On my list"))), S.items.filter((x) => !fixed.has(x.text)).map((x) => h("li", { class: x.on ? "" : "off" }, h("span", {}, x.text),
      h("span", { class: "quiet" }, x.on ? mark[x.text] || marks[x.text] || TYPES[x.type] : "Visible"),
      x.type === "secret" || x.by === "list" ? null : h("button", { type: "button", title: "Put it on your private list", onclick: act(() => always({ text: x.text, type: x.type })) }, "Always hide"),
      h("button", { type: "button", onclick: act(() => toggle(x.text)) }, x.on ? "Show" : "Hide")))));
  }
  async function rebuild() {
    const r = await api("hide", { text: S.text, items: S.items });
    S.pieces = r.pieces; S.real = r.real; S.items = r.items; S.left = r.left;
    if (r.list !== L.state) await refreshList(); // the app was started again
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
      skip = false;
      S.items = r.items.map((x) => ({ ...x, on: true }));
      job = null;
      await rebuild();
    } finally { stop(); job = null; draw(); }
  }));
  $("#text").addEventListener("input", () => { if (!$("#text").value) S.from = null; draw(); });
  $("#sample").addEventListener("click", () => { $("#text").value = SAMPLE; S.from = null; draw(); $("#find").focus(); });
  $("#forget").addEventListener("click", () => {
    if (job) job.abort();
    S = { ...EMPTY };
    $("#text").value = $("#answer").value = "";
    save(); draw(); restore();
    toast("Cleared. The real details are forgotten too.");
  });
  $("#copy").addEventListener("click", () => copyText(cleanText()));
  $("#file2").addEventListener("click", () => {
    // A new file with only the text. Its name says nothing about the old one.
    const a = h("a", { href: URL.createObjectURL(new Blob([cleanText()], { type: "text/plain" })), download: "safe-version.txt" });
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 10000);
  });

  // ---- opening a file
  const MAX = 60000; // the same as in redact.go
  const load = act(async (file) => {
    if (!file) return;
    if (job) throw new Error("Wait until the search is done, or stop it first.");
    toast(`Reading ${file.name}…`, true);
    const f = await readFile(file), text = f.pages.map((p) => p.trim()).join("\n\n"), size = new Blob([text]).size;
    if (size > MAX) throw new Error(`This file is too long: ${Math.ceil(size / 1000)} thousand characters. Redact takes up to 60 thousand, so copy the part you need.`);
    S = { ...EMPTY, answer: S.answer, from: { name: f.name, behind: f.behind, pdf: /\.pdf$/i.test(f.name) } };
    $("#text").value = text;
    $("#text").scrollTop = 0;
    toast("");
    save(); draw(); await restore();
    $("#find").focus();
  });
  $("#file").addEventListener("change", (ev) => { const f = ev.target.files[0]; ev.target.value = ""; load(f); });
  document.addEventListener("dragover", (ev) => { if (ev.dataTransfer.types.includes("Files")) ev.preventDefault(); });
  document.addEventListener("drop", (ev) => { if (ev.dataTransfer.files.length) { ev.preventDefault(); load(ev.dataTransfer.files[0]); } });

  // ---- my private list
  const box = $("#list");
  let waiting = null, sure = 0; // a detail to add once the list is open
  // The page's message line may sit in this window: take it out before the window is emptied.
  const free = () => { if (box.contains($("#toast"))) document.body.append($("#toast")); };
  async function refreshList() { L = await api("list"); }
  async function listDo(what, body = {}) {
    L = await api("list/" + what, body);
    if (S.items) await rebuild(); else draw();
  }
  async function always(entry) {
    if (L.state !== "open") { waiting = entry; openList(); return; }
    await listDo("add", entry);
    toast(`“${entry.text}” is on your private list now.`);
  }
  function openList() { sure = 0; drawList(); if (!box.open) box.showModal(); const f = $("input, textarea", box); if (f) f.focus(); }
  async function opened() {
    const w = waiting;
    waiting = null;
    if (!w) { drawList(); $("textarea", box).focus(); return; }
    box.close();
    await always(w);
  }
  function drawList(rest = "", why = "") {
    const btn = (cls, text, onclick) => h("button", { type: "button", class: cls, onclick }, text);
    const remove = btn("btn2" + (sure ? " sure" : ""), sure ? "Delete it for good?" : "Delete the list", act(async () => {
      if (!sure) { sure = 1; const v = $("textarea", box); drawList(v ? v.value : ""); return; }
      sure = 0; await listDo("delete"); drawList(); toast("The list is deleted.");
    }));
    const pass = (id, text, auto) => h("label", { class: "ask", for: id }, text, h("input", { id, class: "field", type: "password", autocomplete: auto, required: true }));
    let title, body, foot = null;
    if (L.state === "none") {
      title = "Make your private list";
      body = [h("p", {}, "Write down your own private details once: names, address, phone, ID and bank numbers, employer, clients. Redact then always hides them, even when the model misses one."),
        waiting ? h("p", { class: "quiet" }, `“${waiting.text}” will be the first on it.`) : null,
        h("form", { class: "ask-all", onsubmit: act(async (ev) => {
          ev.preventDefault();
          if ($("#pw").value !== $("#pw2").value) throw new Error("The two passwords are not the same.");
          await listDo("create", { password: $("#pw").value }); await opened();
        }) }, pass("pw", "Choose a password, 8 characters or more", "new-password"), pass("pw2", "The same password again", "new-password"), h("button", { class: "btn", type: "submit" }, "Make the list")),
        h("p", { class: "quiet" }, "The list stays on this computer, encrypted with your password. Nobody can bring back a forgotten password: you would have to start a new list.")];
    } else if (L.state === "locked") {
      title = "Unlock your private list";
      body = [h("form", { class: "ask-all", onsubmit: act(async (ev) => { ev.preventDefault(); await listDo("unlock", { password: $("#pw").value }); await opened(); }) },
        pass("pw", "Password", "current-password"), h("button", { class: "btn", type: "submit" }, "Unlock")),
        h("p", { class: "quiet" }, "It stays open until you lock it or stop Private AI Tools.")];
      foot = [h("span", { class: "quiet" }, "Forgot the password?"), remove];
    } else {
      title = "My private list";
      const area = h("textarea", { id: "add", class: "field area", rows: "3", spellcheck: "false", placeholder: "Priya Nair\n14 Elm Street, Bristol, BS1 4DJ\n+44 20 7946 0958" });
      area.value = rest;
      body = [h("p", {}, "Redact always hides these, with other capitals, spaces or accents too. A spelling mistake is another word, so it doesn't find that."),
        h("form", { class: "ask-all", onsubmit: act(async (ev) => {
          ev.preventDefault();
          const bad = []; let msg = "", n = 0;
          for (const t of area.value.split("\n").map((x) => x.trim()).filter(Boolean)) try { L = await api("list/add", { text: t }); n++; } catch (e) { bad.push(t); msg = e.message; }
          if (S.items) await rebuild(); else draw();
          drawList(bad.join("\n"), msg);
          $("#add").focus();
          if (n) toast(`${plural(n, "detail")} added.`);
        }) }, h("label", { class: "ask", for: "add" }, "Add details, one on each line", area), why ? h("p", { class: "warn soft" }, why) : null, h("button", { class: "btn", type: "submit" }, "Add")),
        L.entries.length ? h("ul", { class: "mine" }, L.entries.map((e) => h("li", {}, h("span", {}, e.text),
          h("select", { "aria-label": `Kind of ${e.text}`, onchange: act(async (ev) => { await listDo("add", { text: e.text, type: ev.target.value }); }) }, Object.entries(TYPES).filter(([k]) => k !== "secret").map(([k, v]) => h("option", { value: k, selected: k === e.type }, v))),
          btn("", "Remove", act(async () => { const v = area.value; await listDo("remove", { text: e.text }); drawList(v); }))))) : h("p", { class: "quiet" }, "Nothing on it yet. Good to start with: your full name, family names, address, phone, passport or ID number, bank account and employer.")];
      foot = [btn("btn2", "Lock it now", act(async () => { await listDo("lock"); box.close(); toast("Your private list is locked."); })), remove];
    }
    free();
    box.replaceChildren(h("header", { class: "t-head" }, h("h2", { id: "list-title" }, title), h("div", { class: "row push" }, btn("btn2", "Close", () => box.close()))),
      h("div", { class: "t-body" }, body), foot ? h("footer", { class: "t-foot" }, foot) : "");
  }
  $("#mine").addEventListener("click", act(async () => { waiting = null; await refreshList(); openList(); }));
  box.addEventListener("click", (ev) => { if (ev.target === box) box.close(); });
  box.addEventListener("close", () => { waiting = null; free(); box.replaceChildren(); }); // also takes the password out of the page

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
  restore().then(refreshList).then(() => S.items ? rebuild() : draw()).catch((e) => toast(e.message));
}
