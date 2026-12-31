"use strict";
// Reads the text of a file on this computer. The result is { name, pages,
// behind }: behind names what the file also holds and what isn't in the text.
let pdf = null;
async function readPDF(file) {
  pdf ||= await import("/shared/pdf/pdf.min.mjs");
  pdf.GlobalWorkerOptions.workerSrc = "/shared/pdf/pdf.worker.min.mjs";
  let d;
  try { d = await pdf.getDocument({ data: await file.arrayBuffer(), isEvalSupported: false, disableFontFace: true, useSystemFonts: false }).promise; }
  catch (e) { throw new Error(e.name === "PasswordException" ? "This PDF has a password. Save a copy without it first." : "This PDF can't be read."); }
  const pages = [], behind = [];
  let notes = 0, fields = 0;
  const info = (await d.getMetadata().catch(() => ({}))).info || {};
  if (info.Author) behind.push(`author “${info.Author}”`);
  if (info.Title) behind.push(`title “${info.Title}”`);
  for (let n = 1; n <= d.numPages; n++) {
    const page = await d.getPage(n), items = (await page.getTextContent()).items;
    for (const a of await page.getAnnotations().catch(() => [])) {
      if (a.subtype === "Widget") fields += a.fieldValue && a.fieldValue.length && a.fieldValue !== "Off" ? 1 : 0;
      else if (a.contentsObj && a.contentsObj.str) notes++;
    }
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
  if (notes) behind.push(plural(notes, "comment"));
  if (fields) behind.push(plural(fields, "filled-in field"));
  return { pages, behind };
}
async function readFile(file) {
  const ext = file.name.toLowerCase().split(".").pop();
  let out;
  if (ext === "pdf") out = await readPDF(file);
  else if (ext === "docx") {
    const r = await fetch("/api/word", { method: "POST", body: file }), d = await r.json();
    if (!r.ok) throw new Error(d.error[0].toUpperCase() + d.error.slice(1));
    out = { pages: [d.text], behind: d.behind };
  } else if (["txt", "md", "csv", "log"].includes(ext)) out = { pages: [await file.text()], behind: [] };
  else throw new Error("Open a PDF, a Word (.docx) file or a text file.");
  if (!out.pages.some((p) => p.trim())) throw new Error(ext === "pdf" ? "This PDF holds only pictures, such as a scan. There is no text to read." : "This file has no text.");
  return { name: file.name, ...out };
}
