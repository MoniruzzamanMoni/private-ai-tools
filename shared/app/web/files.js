"use strict";
// Reads the text of a file on this computer. The result is { name, pages,
// behind, model, pictures }: behind names what the file also holds and what
// isn't in the text. A photo or a scanned page is read by a local model that
// can see; model is its name, and pictures are the pages it looked at.
const PICTURES = ["jpg", "jpeg", "png", "webp", "gif", "bmp", "heic", "heif"], MAX_SCANS = 10, LONG_SIDE = 1800;

// Draws something on a canvas that is big enough to read and not bigger.
function canvasFor(w, h2, paint) {
  const k = Math.min(1, LONG_SIDE / Math.max(w, h2)), c = document.createElement("canvas");
  c.width = Math.round(w * k); c.height = Math.round(h2 * k);
  const g = c.getContext("2d");
  g.fillStyle = "#fff";
  g.fillRect(0, 0, c.width, c.height);
  return Promise.resolve(paint(g, c.width, c.height, k)).then(() => c);
}
async function readPicture(canvas, signal) {
  const blob = await new Promise((ok) => canvas.toBlob(ok, "image/jpeg", 0.92));
  let r;
  try { r = await fetch(`/api/scan?tool=${TOOL}`, { method: "POST", body: blob, signal }); }
  catch (e) { throw e.name === "AbortError" ? e : new Error("Private AI Tools isn't running. Start it again in the terminal."); }
  const d = await r.json();
  if (!r.ok) throw new Error(d.error[0].toUpperCase() + d.error.slice(1));
  return d;
}
let pdf = null;
async function readPDF(file, opt) {
  pdf ||= await import("/shared/pdf/pdf.min.mjs");
  pdf.GlobalWorkerOptions.workerSrc = "/shared/pdf/pdf.worker.min.mjs";
  let d;
  try { d = await pdf.getDocument({ data: await file.arrayBuffer(), isEvalSupported: false, disableFontFace: true, useSystemFonts: false }).promise; }
  catch (e) { throw new Error(e.name === "PasswordException" ? "This PDF has a password. Save a copy without it first." : "This PDF can't be read."); }
  const pages = [], behind = [], scans = [], pictures = [];
  let model = "";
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
    if (text.replace(/\s/g, "").length < 12) scans.push(n); // a picture of a page
  }
  if (scans.length && opt.scan) {
    if (scans.length > MAX_SCANS) throw new Error(`${scans.length} pages of this PDF are pictures. Reading them takes too long: ${MAX_SCANS} is the most.`);
    for (const [i, n] of scans.entries()) {
      opt.progress(`Reading page ${n} as a picture (${i + 1} of ${scans.length}). This can take a minute.`);
      const page = await d.getPage(n), v = page.getViewport({ scale: 1 }), k = LONG_SIDE / Math.max(v.width, v.height), big = page.getViewport({ scale: k });
      const c = await canvasFor(big.width, big.height, (g) => page.render({ canvasContext: g, viewport: big }).promise);
      opt.seen(c);
      const got = await readPicture(c, opt.signal);
      pages[n - 1] = got.text; model = got.model; pictures.push(c);
    }
  }
  d.destroy();
  if (notes) behind.push(plural(notes, "comment"));
  if (fields) behind.push(plural(fields, "filled-in field"));
  return { pages, behind, model, pictures };
}
async function readPhoto(file, opt) {
  let bmp;
  try { bmp = await createImageBitmap(file); } catch { throw new Error("This browser can't open that picture. Save it as a JPG first."); }
  opt.progress("Reading the picture. This can take a minute.");
  const c = await canvasFor(bmp.width, bmp.height, (g, w, h2) => g.drawImage(bmp, 0, 0, w, h2));
  opt.seen(c);
  const got = await readPicture(c, opt.signal);
  return { pages: [got.text], behind: [], model: got.model, pictures: [c] };
}
// opt.scan = false leaves pictures alone, opt.progress hears what is going on,
// opt.seen gets each picture before the model reads it.
async function readFile(file, opt = {}) {
  opt = { scan: true, progress: (t) => toast(t, true), seen: () => {}, ...opt };
  const ext = file.name.toLowerCase().split(".").pop();
  let out;
  if (ext === "pdf") out = await readPDF(file, opt);
  else if (PICTURES.includes(ext) && opt.scan) out = await readPhoto(file, opt);
  else if (ext === "docx") {
    const r = await fetch("/api/word", { method: "POST", body: file }), d = await r.json();
    if (!r.ok) throw new Error(d.error[0].toUpperCase() + d.error.slice(1));
    out = { pages: [d.text], behind: d.behind };
  } else if (["txt", "md", "csv", "log"].includes(ext)) out = { pages: [await file.text()], behind: [] };
  else throw new Error("Open a PDF, a Word (.docx) file, a photo or a text file.");
  if (!out.pages.some((p) => p.trim())) throw new Error(out.model ? "The model found no text in this picture." : ext === "pdf" ? "This PDF holds only pictures, such as a scan. There is no text to read." : "This file has no text.");
  return { name: file.name, model: "", pictures: [], ...out };
}
