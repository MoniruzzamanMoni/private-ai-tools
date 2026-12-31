"use strict";
{
  let job = null;
  const text = $("#text"), view = $("#look-at");
  function ready() {
    for (const id of ["copy", "save", "redact"]) $("#" + id).disabled = !text.value.trim() || !!job;
    text.readOnly = !!job;
  }
  function empty() { view.replaceChildren(h("span", { class: "quiet" }, "Open a photo or a scanned PDF. You can also drop it here, or paste it.")); }

  async function open(file) {
    if (job) job.abort();
    const mine = job = new AbortController(), say = h("span", {}, "Opening the file"), secs = h("span", { class: "quiet" });
    $("#name").textContent = file.name || "Picture";
    $("#by").textContent = ""; $("#check").hidden = true; text.value = ""; empty();
    $("#busy").hidden = false;
    $("#busy").replaceChildren(h("div", { class: "busy" }, say, secs), h("button", { type: "button", class: "btn2 push", onclick: () => mine.abort() }, "Stop"));
    ready();
    const stop = clock(secs);
    try {
      const f = await readFile(file, { signal: mine.signal, progress: (t) => { say.textContent = t; }, seen: (c) => {
        if (view.querySelector("canvas")) view.append(c); else view.replaceChildren(c); // show it while the model reads
      } });
      if (job !== mine) return;
      text.value = f.pages.map((p) => p.trim()).filter(Boolean).join("\n\n");
      const lost = (text.value.match(/\[\?\]/g) || []).length;
      if (f.model) $("#by").textContent = `Read by ${f.model}`;
      if (!f.pictures.length) view.replaceChildren(h("span", { class: "quiet" }, "This file already has real text, so no picture had to be read."));
      $("#check").hidden = !f.model;
      $("#check").textContent = `${lost ? `${plural(lost, "word")} could not be read: look for [?]. ` : ""}Compare names and numbers with the picture. A model can misread them.`;
    } catch (e) {
      if (job === mine && e.name !== "AbortError") { $("#check").hidden = false; $("#check").textContent = e.message; }
    } finally {
      stop();
      if (job === mine) { job = null; $("#busy").hidden = true; ready(); }
    }
  }

  $("#file").addEventListener("change", (ev) => { const f = ev.target.files[0]; ev.target.value = ""; if (f) open(f); });
  for (const b of document.querySelectorAll("[data-sample]")) b.addEventListener("click", act(async () => {
    const r = await fetch("samples/" + b.dataset.sample);
    await open(new File([await r.blob()], b.dataset.sample, { type: "image/jpeg" }));
  }));
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = ev.dataTransfer.files[0]; if (f) open(f); });
  document.addEventListener("paste", (ev) => { const f = [...ev.clipboardData.files][0]; if (f) { ev.preventDefault(); open(new File([f], f.name || "picture.png", { type: f.type })); } });
  text.addEventListener("input", ready);
  $("#copy").addEventListener("click", () => copyText(text.value));
  $("#save").addEventListener("click", () => saveText(text.value, "text-from-picture.txt"));
  $("#redact").addEventListener("click", () => { // Redact starts with this text
    try { sessionStorage.setItem("redact:state", JSON.stringify({ text: text.value })); } catch { toast("This browser can't pass the text on. Copy it instead."); return; }
    location.href = "/redact/";
  });
  empty(); ready();
}
