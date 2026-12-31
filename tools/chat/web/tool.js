"use strict";
{
  const KINDS = [["decided", "Decided"], ["date", "Dates and plans"], ["todo", "To do"], ["question", "Still open"], ["news", "Also good to know"]];
  let chat = null, view = null, sum = null, job = null, opening = false;
  const day = (d, o = { weekday: "short", day: "numeric", month: "short" }) => new Date(d.slice(0, 10) + "T12:00").toLocaleDateString("en-GB", o);
  const me = () => $("#me").value;

  function ready() {
    $("#go").textContent = job ? "Stop" : "Catch me up";
    $("#go").disabled = !job && (!chat || !modelReady());
    $("#me").disabled = !chat || !!job;
    $("#lang").disabled = $("#period").disabled = !!job;
    $("#copy").disabled = !sum || !!job;
    $("#read").disabled = !$("#paste").value.trim();
  }

  // ---- the messages
  function log() {
    const open = !!chat;
    for (const id of ["paste", "start", "how"]) $("#" + id).hidden = open;
    for (const id of ["log", "close", "count"]) $("#" + id).hidden = !open;
    $("#periodbox").hidden = !open || !chat.dated;
    $("#name").textContent = open ? chat.name : "Your chat";
    if (!open) return;
    let last = "", who = "";
    const rows = [];
    for (const m of view.messages) {
      const d = m.at.slice(0, 10);
      if (d !== last) { rows.push(h("li", { class: "day" }, day(d, { weekday: "long", day: "numeric", month: "long", year: "numeric" }))); last = d; who = ""; }
      rows.push(h("li", { id: "m" + m.n, class: "msg" + (m.who === me() ? " me" : "") + (m.media ? " file" : "") }, m.who !== who && m.who !== me() ? h("b", {}, m.who) : null, h("p", { dir: "auto" }, m.text), m.at ? h("small", {}, m.at.slice(11)) : null));
      who = m.who;
    }
    $("#log").replaceChildren(h("ul", {}, rows));
    $("#count").textContent = `${plural(view.total, "message")} from ${plural(new Set(view.messages.map((m) => m.who)).size, "person", "people")}${view.total > view.messages.length ? `. Here you see the last ${view.messages.length}` : ""}. ${view.parts > 1 ? `The model reads ${view.parts} parts, so this takes a while.` : ""}`;
  }
  function show(n) {
    for (const x of document.querySelectorAll(".msg.hit")) x.classList.remove("hit");
    const li = $("#m" + n);
    if (!li) { toast("This message isn't on the page, because the chat is very long. Choose a shorter period."); return; }
    li.classList.add("hit");
    li.scrollIntoView({ block: "center" });
    if (innerWidth <= 900) $("#log").scrollIntoView({ block: "start" });
  }

  // ---- the summary
  function mine() { return sum.items.filter((i) => i.mine); }
  function point(i) {
    const m = view.messages.find((x) => x.n === i.n);
    return h("li", {}, h("button", { type: "button", title: "Show the message", onclick: () => show(i.n) },
      h("span", { dir: "auto" }, i.exact && m ? `${m.who}: “${i.text}”` : i.text),
      h("small", {}, i.who ? h("em", { class: i.who === me() ? "you" : "" }, i.who === me() ? "You" : i.who) : null, i.day ? h("em", { class: "when" }, day(i.day)) : null, m ? `${m.who}${m.at ? `, ${day(m.at)} ${m.at.slice(11)}` : ""}` : "")));
  }
  const part = (title, list, cls) => list.length ? h("section", { class: "solid " + (cls || "") }, h("h3", {}, title), h("ul", {}, list)) : null;
  const facts = () => view && view.facts.length ? part("Just for fun", view.facts.map(([a, b]) => h("li", { class: "fact" }, h("b", {}, a), h("span", {}, b))), "facts") : null;
  function draw() {
    if (job) return;
    const out = $("#out");
    if (!chat) out.replaceChildren(h("p", { class: "quiet" }, "The summary appears here."));
    else if (!sum) out.replaceChildren(...[h("p", { class: "quiet hint" }, me() ? "Press “Catch me up”." : "Choose who you are, so your own points come first. Then press “Catch me up”."), facts()].filter(Boolean));
    else {
      const rest = sum.items.filter((i) => !i.mine), many = sum.briefs.length > 1;
      out.replaceChildren(...[
        sum.briefs.length ? h("div", { class: "brief" }, sum.briefs.map((b) => h("p", { dir: "auto" }, many && b.from ? h("b", {}, b.from.slice(0, 10) === b.to.slice(0, 10) ? `${day(b.from)}: ` : `${day(b.from)} to ${day(b.to)}: `) : null, b.text))) : null,
        part("For you", mine().map(point), "mine"),
        ...KINDS.map(([k, title]) => part(title, rest.filter((i) => i.kind === k).map(point))),
        sum.items.length ? null : h("p", {}, "Nothing that needs you. It was all small talk."),
        sum.skipped ? h("p", { class: "warn soft" }, `This is a long chat, so the first ${sum.skipped} messages weren't read. Choose a shorter period to read all of it.`) : null,
        sum.orders.length ? h("div", { class: "warn soft orders" }, h("p", {}, `${plural(sum.orders.length, "message")} tried to give orders to an AI, so the model never saw ${sum.orders.length === 1 ? "it" : "them"}.`), sum.orders.map((n) => h("button", { type: "button", class: "btn2", onclick: () => show(n) }, sum.orders.length === 1 ? "Show it" : `Show ${view.messages.find((m) => m.n === n)?.who || "it"}`))) : null,
        h("p", { class: "quiet" }, "Press a point to see its message. A small model can miss something or get a joke wrong."), facts()].filter(Boolean));
    }
    ready();
  }
  function text() {
    const l = (i) => `- ${i.who && !i.text.includes(i.who.split(" ")[0]) ? `${i.who}: ` : ""}${i.text}${i.day ? ` (${day(i.day)})` : ""}`, rest = sum.items.filter((i) => !i.mine);
    return [chat.name, ...sum.briefs.map((b) => b.text), ...[["For me", mine()], ...KINDS.map(([k, t]) => [t, rest.filter((i) => i.kind === k)])].filter(([, x]) => x.length).map(([t, x]) => `${t}\n${x.map(l).join("\n")}`)].join("\n\n");
  }

  async function load() {
    view = await api("messages", { id: chat.id, days: chat.dated ? +$("#period").value : 0 });
    sum = null;
    log(); draw();
    $("#log").scrollTop = $("#log").scrollHeight;
  }
  async function open(get) {
    if (opening) return;
    if (job) job.abort();
    opening = true;
    try {
      const c = await get();
      if (chat) api("close", { id: chat.id }).catch(() => {});
      chat = c;
      const old = me();
      $("#me").replaceChildren(h("option", { value: "" }, "not listed"), ...[...c.people].sort((a, b) => a.localeCompare(b)).map((p) => h("option", { value: p }, p)));
      if (c.people.includes(old)) $("#me").value = old;
      $("#period").value = c.dated && c.count > 400 ? "7" : "0"; // most people missed a few days, not a year
      await load();
      toast("");
    } finally { opening = false; ready(); }
  }
  // Files go to the app as they are: it runs on this computer.
  const send = (name, body) => async () => {
    let r;
    try { r = await fetch(`/chat/api/open?name=${encodeURIComponent(name)}`, { method: "POST", body }); } catch { throw new Error("Private AI Tools isn't running. Start it again in the terminal."); }
    const d = await r.json();
    if (!r.ok) throw new Error(d.error[0].toUpperCase() + d.error.slice(1));
    return d;
  };
  const file = act((f) => { toast(`Reading ${f.name}…`, true); return open(send(f.name, f)); });

  $("#go").addEventListener("click", act(async () => {
    if (job) { job.abort(); return; }
    const mineJob = job = new AbortController(), step = h("span", {}), secs = h("span", { class: "quiet" });
    $("#out").replaceChildren(h("div", { class: "busy" }, "Reading the chat", step, secs));
    ready();
    const stop = clock(secs);
    try {
      sum = await apiStream("summary", { id: chat.id, me: me(), days: chat.dated ? +$("#period").value : 0, same: !!$("#lang").value }, mineJob.signal, (p) => { step.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
      $("#out").scrollTop = 0;
    } finally { stop(); if (job === mineJob) job = null; draw(); }
  }));
  $("#file").addEventListener("change", (ev) => { const f = ev.target.files[0]; ev.target.value = ""; if (f) file(f); });
  $("#sample").addEventListener("click", act(async () => { await open(() => api("sample", {})); $("#me").value = "Priya"; log(); draw(); }));
  $("#read").addEventListener("click", act(async () => { await open(send("Pasted chat.txt", $("#paste").value)); $("#paste").value = ""; }));
  $("#paste").addEventListener("input", ready);
  $("#period").addEventListener("change", act(load));
  $("#me").addEventListener("change", () => { sum = null; log(); draw(); });
  $("#lang").addEventListener("change", () => { sum = null; draw(); });
  $("#copy").addEventListener("click", () => copyText(text()));
  $("#close").addEventListener("click", () => { if (job) job.abort(); if (chat) api("close", { id: chat.id }).catch(() => {}); chat = view = sum = job = null; $("#me").replaceChildren(h("option", { value: "" }, "not listed")); log(); draw(); });
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = ev.dataTransfer.files[0]; if (f) file(f); });
  document.addEventListener("model", ready);
  log(); draw();
}
