"use strict";
{
  const TRY = { contract: ["What is my notice period?", "Can I take unused holidays to next year?", "Does the company pay for health insurance?"],
    payslip: ["How much money do I get in my account?", "How many holidays do I have left?", "Will anything change next year?"] };
  const KINDS = { money: "Money", date: "Dates", ending: "Ending it", rule: "Rules to watch" };
  let doc = null, job = null, asking = false;
  // "page 2", or with several files "passport.pdf, page 1".
  function label(page) {
    let n = page;
    for (const f of doc.files) {
      if (n < f.pages) return doc.files.length > 1 ? f.name + (f.pages > 1 ? `, page ${n + 1}` : "") : `Page ${n + 1}`;
      n -= f.pages;
    }
    return `Page ${page + 1}`;
  }
  const ready = () => {
    $("#q").disabled = !doc;
    $("#go").disabled = !(job && asking) && (!doc || !!job || !modelReady());
    $("#go").textContent = job && asking ? "Stop" : "Ask";
    $("#facts").disabled = !(job && !asking) && (!doc || !!job || !modelReady());
    $("#facts").textContent = job && !asking ? "Stop" : "Key facts";
  };

  function paper(quote) {
    const box = $("#paper");
    if (!doc) { box.replaceChildren(h("span", { class: "quiet" }, "Open a PDF, a Word file, a photo or a text file. You can also drop files here.")); return; }
    let hit = null;
    box.replaceChildren(...doc.pages.map((text, i) => {
      const parts = [];
      if (quote && quote.page === i) {
        const c = [...text]; // the positions count whole characters
        hit = h("mark", {}, c.slice(quote.from, quote.to).join(""));
        parts.push(c.slice(0, quote.from).join(""), hit, c.slice(quote.to).join(""));
      } else parts.push(text);
      return h("div", { class: "page" }, doc.pages.length > 1 ? h("span", { class: "no" }, label(i)) : null, parts);
    }));
    if (hit) hit.scrollIntoView({ block: "center" });
  }
  // more: the open files stay, and so do the answers about them.
  function show(d, sample, more) {
    if (job) job.abort();
    if (doc) api("close", { id: doc.id }).catch(() => {});
    doc = d;
    $("#name").textContent = d ? d.name : "No document open";
    $("#close").hidden = !d;
    $("#close").textContent = d && d.files.length > 1 ? "Close all" : "Close";
    $("#files").hidden = !d || d.files.length < 2;
    $("#files").replaceChildren(...(d ? d.files.map((f, i) => h("li", {}, h("button", { type: "button", onclick: () => $("#paper").children[d.files.slice(0, i).reduce((n, x) => n + x.pages, 0)].scrollIntoView({ block: "start" }) }, f.name))) : []));
    if (!more) $("#talk").replaceChildren(...(sample ? [h("div", { class: "tries" }, TRY[sample].map((t) => h("button", { type: "button", class: "btn2", onclick: () => { $("#q").value = t; ask(); } }, t)))] : []));
    paper(); ready();
    if (d) $("#q").focus();
  }

  let opening = false;
  async function open(files) {
    if (opening) { toast("Wait until the other file is read."); return; }
    opening = true;
    const bad = [];
    let model = "";
    for (const file of files) {
      toast(`Reading ${file.name}…`, true);
      try {
        const f = await readFile(file);
        show(await api("open", { id: doc ? doc.id : "", name: f.name, pages: f.pages }), null, !!doc);
        model = f.model || model;
      } catch (e) { bad.push(files.length > 1 ? `${file.name}: ${e.message}` : e.message); }
    }
    opening = false;
    toast(bad.length ? bad.join(" ") : model ? `Read from a picture by ${model}. Compare names and numbers with the original.` : "");
  }

  async function facts() {
    if (job) { job.abort(); return; }
    const talk = $("#talk"), secs = h("span", { class: "quiet" }), part = h("span", {}), box = h("div", { class: "it solid facts" }, h("div", { class: "busy" }, "Looking for the key facts", part, secs));
    talk.append(box);
    talk.scrollTop = talk.scrollHeight;
    job = new AbortController(); asking = false;
    ready();
    const stop = clock(secs);
    try {
      const r = await apiStream("facts", { id: doc.id }, job.signal, (p) => { part.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
      box.replaceChildren(...(r.facts.length ? Object.entries(KINDS).map(([k, title]) => [title, r.facts.filter((f) => f.kind === k)]).filter(([, l]) => l.length).map(([title, list]) => h("section", {}, h("h3", {}, title),
        h("ul", {}, list.map((f) => h("li", {}, h("button", { type: "button", title: "Show the line in the document", onclick: () => paper(f.quote) }, h("span", {}, f.name), h("b", {}, f.value), doc.files.length > 1 ? h("small", {}, label(f.quote.page)) : null)))))) : [h("p", {}, "I found no key facts that I can show with a line from the document.")]),
        h("p", { class: "quiet" }, (r.part ? "This document is very long, so I read only the first part. " : "") + "Press a fact to see its line. A small model can miss something."));
    } catch (e) {
      if (e.name === "AbortError") box.remove(); else box.replaceChildren(h("p", { class: "warn" }, e.message));
    } finally { stop(); job = null; ready(); box.scrollIntoView({ block: "nearest" }); }
  }

  async function ask() {
    const text = $("#q").value.trim();
    if (job) { job.abort(); return; }
    if (!doc || !text || !modelReady()) return;
    const talk = $("#talk"), secs = h("span", { class: "quiet" }), box = h("div", { class: "it solid" }, h("div", { class: "busy" }, "Reading the document", secs));
    const you = h("div", { class: "you" }, text);
    talk.append(you, box);
    talk.scrollTop = talk.scrollHeight;
    $("#q").value = "";
    job = new AbortController(); asking = true;
    ready();
    const stop = clock(secs);
    try {
      const a = await api("ask", { id: doc.id, question: text }, job.signal);
      if (!a.found) {
        box.replaceChildren(h("p", {}, "I can't find a line that answers this, so I won't guess."), a.part ? h("p", { class: "quiet" }, "This document is long, and I only read the parts that seemed to fit. Try other words.") : null || "");
      } else {
        box.replaceChildren(...[h("p", {}, a.answer), a.numbers.length ? h("p", { class: "warn" }, `Check this yourself: ${a.numbers.join(", ")} isn't in the quoted line.`) : null,
          ...a.quotes.map((q) => h("button", { type: "button", class: "proof", onclick: () => paper(q) }, `“${q.text}”`, h("small", {}, doc.pages.length > 1 ? `${label(q.page)}. Show in the document` : "Show in the document")))].filter(Boolean));
        paper(a.quotes[0]);
      }
    } catch (e) {
      if (e.name === "AbortError") { you.remove(); box.remove(); $("#q").value ||= text; }
      else box.replaceChildren(h("p", { class: "warn" }, e.message));
    } finally { stop(); job = null; ready(); talk.scrollTop = talk.scrollHeight; $("#q").focus({ preventScroll: true }); }
  }

  $("#ask").addEventListener("submit", (ev) => { ev.preventDefault(); ask(); });
  $("#facts").addEventListener("click", facts);
  $("#file").addEventListener("change", (ev) => { const f = [...ev.target.files]; ev.target.value = ""; if (f.length) open(f); });
  $("#close").addEventListener("click", () => show(null));
  for (const b of document.querySelectorAll("[data-sample]")) b.addEventListener("click", act(async () => show(await api("sample", { name: b.dataset.sample }), b.dataset.sample)));
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = [...ev.dataTransfer.files]; if (f.length) open(f); });
  document.addEventListener("model", ready);
  paper(); ready();
}
