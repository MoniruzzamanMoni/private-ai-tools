"use strict";
{
  const TRY = { contract: ["What is my notice period?", "Can I take unused holidays to next year?", "Does the company pay for health insurance?"],
    payslip: ["How much money do I get in my account?", "How many holidays do I have left?", "Will anything change next year?"] };
  let doc = null, job = null;
  const ready = () => {
    $("#q").disabled = !doc;
    $("#go").disabled = !job && (!doc || !modelReady());
    $("#go").textContent = job ? "Stop" : "Ask";
  };

  function paper(quote) {
    const box = $("#paper");
    if (!doc) { box.replaceChildren(h("span", { class: "quiet" }, "Open a PDF, a Word file or a text file. You can also drop it here.")); return; }
    let hit = null;
    box.replaceChildren(...doc.pages.map((text, i) => {
      const parts = [];
      if (quote && quote.page === i) {
        const c = [...text]; // the positions count whole characters
        hit = h("mark", {}, c.slice(quote.from, quote.to).join(""));
        parts.push(c.slice(0, quote.from).join(""), hit, c.slice(quote.to).join(""));
      } else parts.push(text);
      return h("div", { class: "page" }, doc.pages.length > 1 ? h("span", { class: "no" }, `Page ${i + 1}`) : null, parts);
    }));
    if (hit) hit.scrollIntoView({ block: "center" });
  }
  function show(d, sample) {
    if (job) job.abort();
    if (doc) api("close", { id: doc.id }).catch(() => {});
    doc = d;
    $("#name").textContent = d ? d.name : "No document open";
    $("#close").hidden = !d;
    $("#talk").replaceChildren(...(sample ? [h("div", { class: "tries" }, TRY[sample].map((t) => h("button", { type: "button", class: "btn2", onclick: () => { $("#q").value = t; ask(); } }, t)))] : []));
    paper(); ready();
    if (d) $("#q").focus();
  }

  let pdf = null;
  async function readPDF(file) {
    pdf ||= await import("./pdf/pdf.min.mjs");
    pdf.GlobalWorkerOptions.workerSrc = "pdf/pdf.worker.min.mjs";
    let d;
    try { d = await pdf.getDocument({ data: await file.arrayBuffer(), isEvalSupported: false, disableFontFace: true, useSystemFonts: false }).promise; }
    catch (e) { throw new Error(e.name === "PasswordException" ? "This PDF has a password. Save a copy without it first." : "This PDF can't be read."); }
    const pages = [];
    for (let n = 1; n <= d.numPages; n++) {
      const items = (await (await d.getPage(n)).getTextContent()).items;
      let text = "", last = null;
      for (const it of items) {
        // Text in columns, such as a payslip, has no spaces of its own: go by position.
        if (last && it.str) {
          const line = Math.abs(it.transform[5] - last.transform[5]) > Math.max(2, last.height * 0.5);
          if (line && !text.endsWith("\n")) text += "\n";
          else if (!line && !/\s$/.test(text) && !/^\s/.test(it.str) && it.transform[4] - (last.transform[4] + last.width) > Math.max(1, it.height * 0.15)) text += " ";
        }
        text += it.str;
        if (it.hasEOL && !text.endsWith("\n")) text += "\n";
        if (it.str) last = it;
      }
      pages.push(text);
    }
    d.destroy();
    return pages;
  }
  async function open(file) {
    toast(`Reading ${file.name}…`, true);
    try {
      const ext = file.name.toLowerCase().split(".").pop();
      let d;
      if (ext === "docx") {
        const r = await fetch(`/documents/api/word?name=${encodeURIComponent(file.name)}`, { method: "POST", body: file });
        d = await r.json();
        if (!r.ok) throw new Error(d.error[0].toUpperCase() + d.error.slice(1));
      } else if (["pdf", "txt", "md", "csv"].includes(ext)) {
        d = await api("open", { name: file.name, pages: ext === "pdf" ? await readPDF(file) : [await file.text()] });
      } else throw new Error("Open a PDF, a Word (.docx) file or a text file.");
      show(d);
      toast("");
    } catch (e) { toast(e.message); }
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
    job = new AbortController();
    ready();
    const stop = clock(secs);
    try {
      const a = await api("ask", { id: doc.id, question: text }, job.signal);
      if (!a.found) {
        box.replaceChildren(h("p", {}, "I can't find a line that answers this, so I won't guess."), a.part ? h("p", { class: "quiet" }, "This document is long, and I only read the parts that seemed to fit. Try other words.") : null || "");
      } else {
        box.replaceChildren(...[h("p", {}, a.answer), a.numbers.length ? h("p", { class: "warn" }, `Check this yourself: ${a.numbers.join(", ")} isn't in the quoted line.`) : null,
          ...a.quotes.map((q) => h("button", { type: "button", class: "proof", onclick: () => paper(q) }, `“${q.text}”`, h("small", {}, doc.pages.length > 1 ? `Page ${q.page + 1}. Show in the document` : "Show in the document")))].filter(Boolean));
        paper(a.quotes[0]);
      }
    } catch (e) {
      if (e.name === "AbortError") { you.remove(); box.remove(); $("#q").value ||= text; }
      else box.replaceChildren(h("p", { class: "warn" }, e.message));
    } finally { stop(); job = null; ready(); talk.scrollTop = talk.scrollHeight; $("#q").focus({ preventScroll: true }); }
  }

  $("#ask").addEventListener("submit", (ev) => { ev.preventDefault(); ask(); });
  $("#file").addEventListener("change", (ev) => { const f = ev.target.files[0]; ev.target.value = ""; if (f) open(f); });
  $("#close").addEventListener("click", () => show(null));
  for (const b of document.querySelectorAll("[data-sample]")) b.addEventListener("click", act(async () => show(await api("sample", { name: b.dataset.sample }), b.dataset.sample)));
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = ev.dataTransfer.files[0]; if (f) open(f); });
  document.addEventListener("model", ready);
  paper(); ready();
}
