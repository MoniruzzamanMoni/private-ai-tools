"use strict";
{
const GROUPS = [
  ["action", "Needs action"], ["reply", "Needs a reply"], ["fyi", "For information"],
  ["newsletter", "Newsletters"], ["spam", "Blocked"], ["unsorted", "Not sorted yet"],
];
const LABEL = Object.fromEntries(GROUPS);
let S = null, view = "today", open = null, live = null;
let box = keep.get("box", "demo") === "mine" ? "mine" : "demo";
const mail = (path, body) => api(`${box}/${path}`, body);

const groupOf = (e) => (e.result ? e.result.category : "unsorted");
const sender = (e) => e.from_name || e.from;
const day = (s) => new Date(s + "T12:00:00");
const fmtDay = (d) => d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" });
// Show the time as it was where the email was sent.
const sentAt = (e) => fmtDay(day(e.date.slice(0, 10))) + ", " + e.date.slice(11, 16);
function row(e, { title, when, tag } = {}) {
  const r = e.result, now = S.running && S.current === e.id;
  const li = h("li", {}, h("button", {
    type: "button", class: "mailrow" + (now ? " now" : ""), "data-id": e.id,
    "aria-current": open === e.id ? "true" : null, onclick: () => show(e.id),
  },
  h("strong", {}, title || e.subject),
  h("span", { class: "when" }, when ?? sentAt(e)),
  h("span", {}, sender(e) + (title && title !== e.subject ? " · " + e.subject : "")),
  now ? h("span", { class: "tag" }, "Reading…") : tag || (r && r.scam === "suspicious" ? h("span", { class: "tag" }, "Be careful") : h("span", {})),
  view !== "today" && (e.error || (r && r.reason)) ? h("span", { class: "why" }, e.error || r.reason) : null));
  glow(li.firstChild, "fresh", landed.get(e.id), "c-" + groupOf(e));
  return li;
}
function section(title, rows, cls = "") {
  return rows.length ? h("section", { class: "group " + cls }, h("h2", {}, title), h("ul", { class: "rows solid" }, rows)) : null;
}

function drawToday(by) {
  const items = by.action.map((e) => ({ e, a: e.result.action, due: e.result.action && e.result.action.due }));
  items.sort((x, y) => (x.due || "9999").localeCompare(y.due || "9999"));
  const week = day(S.today); week.setDate(week.getDate() + 7);
  // A big import brings months of mail: Today keeps to the last two weeks.
  const old = day(S.today); old.setDate(old.getDate() - 14);
  const stale = { action: 0, reply: 0 };
  const parts = { late: [], today: [], week: [], later: [], none: [] };
  for (const { e, a, due } of items) {
    if (day(due || e.date.slice(0, 10)) < old) { stale.action++; continue; }
    const key = !due ? "none" : due < S.today ? "late" : due === S.today ? "today" : day(due) <= week ? "week" : "later";
    parts[key].push(row(e, { title: a ? a.task : e.subject, when: due ? fmtDay(day(due)) : "No date" }));
  }
  const replies = by.reply.filter((e) => day(e.date.slice(0, 10)) >= old || !++stale.reply);
  const rest = [["fyi", (n) => `${n} for information`], ["newsletter", (n) => plural(n, "newsletter")],
    ["spam", (n) => `${n} blocked`], ["unsorted", (n) => `${n} not sorted yet`]]
    .filter(([k]) => by[k].length)
    .map(([k, f]) => h("button", { type: "button", class: "btn2", onclick: () => go(k) }, f(by[k].length)));
  for (const [k, name] of [["reply", "older reply"], ["action", "older action"]]) {
    if (stale[k]) rest.unshift(h("button", { type: "button", class: "btn2", onclick: () => go(k) }, plural(stale[k], name, k === "reply" ? "older replies" : undefined)));
  }
  return [
    section("Overdue", parts.late, "late"), section("Due today", parts.today), section("Next 7 days", parts.week),
    section("Later", parts.later), section("No due date", parts.none),
    section("Waiting for your reply", replies.map((e) => row(e))),
    rest.length ? h("section", { class: "group" }, h("h2", {}, "Everything else"), h("div", { class: "rest" }, rest)) : null,
  ].filter(Boolean);
}

// Results that just arrived glow in their group's colour for five seconds.
// The page is redrawn often, so a glow picks up where it was.
const GLOW = 5000, landed = new Map(), bumped = new Map();
function glow(el, cls, since, colour) {
  const age = since ? Date.now() - since : GLOW;
  if (age >= GLOW) return;
  el.classList.add(cls);
  if (colour) el.classList.add(colour);
  el.style.animationDelay = -age + "ms";
}

const runner = { no: 0, seen: 0, watched: false, reading: "", since: 0, ended: 0 };
const outcome = (e) => (e.result ? e.result.category : "failed");
function track() {
  const m = runner;
  if (S.run_no !== m.no) Object.assign(m, { no: S.run_no, seen: S.running ? 0 : S.run.length, watched: S.running, reading: "", ended: 0 });
  if (S.running) m.watched = true;
  if (S.run.length < m.seen) Object.assign(m, { seen: 0, watched: false }); // it was reset
  const byId = new Map(S.emails.map((e) => [e.id, e])), done = S.run.map((id) => byId.get(id)).filter(Boolean);
  if (!m.watched) m.seen = done.length;
  const news = done.slice(m.seen);
  m.seen = done.length;
  for (const e of news) { landed.set(e.id, Date.now()); if (e.result) bumped.set(e.result.category, Date.now()); }
  return { done, news, now: S.running ? byId.get(S.current) : null };
}
let run = { done: [], news: [], now: null };

function drawRunner() {
  const m = runner, { done, news, now } = run, box = $("#runner");
  // Reading one email again shows in the email itself; no need for all this.
  const single = S.total === 1 && open && (S.current === open || S.run[0] === open);
  if (!m.watched || single || (!S.running && !done.length)) { box.hidden = true; $("#trail").replaceChildren(); return; }
  if (box.hidden || m.no !== +box.dataset.no) $("#trail").replaceChildren();
  box.hidden = false;
  box.dataset.no = m.no;
  if (S.running) m.ended = 0;
  else if (!m.ended) { m.ended = Date.now(); setTimeout(() => draw(), GLOW + 50); }

  $("#run-title").textContent = S.running ? `Sorting ${Math.min(done.length + 1, S.total)} of ${S.total}`
    : done.length === S.total ? `${plural(done.length, "email")} sorted` : `Stopped after ${done.length} of ${S.total}`;
  $("#run-model").textContent = S.model;
  const t = $("#track");
  t.setAttribute("aria-valuemax", S.total);
  t.setAttribute("aria-valuenow", done.length);
  t.classList.toggle("many", S.total > 80);
  while (t.childElementCount > S.total) t.lastChild.remove();
  while (t.childElementCount < S.total) t.append(h("i"));
  [...t.children].forEach((b, i) => {
    const c = i < done.length ? "c-" + outcome(done[i]) : i === done.length && now ? "now" : "";
    if ((b.getAttribute("class") || "") !== c) c ? b.setAttribute("class", c) : b.removeAttribute("class");
  });
  const n = {};
  for (const e of done) n[outcome(e)] = (n[outcome(e)] || 0) + 1;
  $("#tally").replaceChildren(...[...GROUPS, ["failed", "Couldn't read"]].filter(([k]) => n[k]).map(([k, name]) => h("span", { class: "c-" + k }, `${name} ${n[k]}`)));

  // The last result stays up for a moment after the run, then only the bar.
  $("#stage").hidden = !S.running && Date.now() - m.ended >= GLOW;
  $("#reading").hidden = !now;
  if (now && m.reading !== now.id) {
    m.reading = now.id;
    m.since = Date.now();
    $("#reading").replaceChildren(
      h("div", { class: "state" }, h("span", {}, "Reading now"), h("span", { id: "clock" }, "0 s")),
      h("h2", {}, now.subject || "(no subject)"), h("p", { class: "from" }, sender(now)),
      h("p", { class: "peek" }, now.text.slice(0, 260).replace(/\s+/g, " ")));
  }
  const trail = $("#trail");
  trail.classList.toggle("hold", S.total >= 3);
  for (const e of news.slice(-3)) {
    const c = outcome(e), a = e.result && e.result.action;
    trail.prepend(h("li", { class: "new c-" + c },
      h("span", { class: "label" }, c === "failed" ? "Couldn't read" : e.result.scam === "phishing" ? "Phishing" : LABEL[c]),
      h("div", {}, h("p", { class: "what" }, a ? a.task + (a.due ? " · " + fmtDay(day(a.due)) : "") : e.subject),
        h("p", { class: "why" }, e.result && e.result.scam === "suspicious" ? h("span", { class: "care" }, "Be careful · ") : null, sender(e) + (e.result && e.result.reason ? " · " + e.result.reason : "")))));
  }
  while (trail.childElementCount > 3) trail.lastChild.remove();
}
setInterval(() => { const c = $("#clock"); if (c && S && S.running) c.textContent = Math.floor((Date.now() - runner.since) / 1000) + " s"; }, 250);

function draw() {
  const by = Object.fromEntries(GROUPS.map(([k]) => [k, []]));
  for (const e of S.emails) by[groupOf(e)].push(e);

  $("#nav").replaceChildren(...[["today", "Today"], ...GROUPS].map(([k, name]) => {
    const n = k === "today" ? null : h("b", {}, String(by[k].length));
    if (n) glow(n, "bump", bumped.get(k));
    return h("button", { type: "button", class: "c-" + k, "aria-current": view === k ? "page" : null, onclick: () => go(k) },
      n && h("i", { class: "dot" }), h("span", { class: "name" }, name), n);
  }));

  $("#title").textContent = view === "today" ? "Today" : LABEL[view];
  $("#sub").textContent = view === "today" ? day(S.today).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric" })
    : plural(by[view].length, "email");

  const left = by.unsorted.length, btn = $("#sort");
  btn.textContent = S.running ? "Stop" : left ? `Sort ${plural(left, "email")}` : "All sorted";
  btn.disabled = !S.running && (!left || !modelReady());
  drawReset();
  drawRunner();
  $("#problem").hidden = !S.problem;
  $("#problem").textContent = S.problem;

  const focus = document.activeElement && document.activeElement.dataset.id;
  let body = view === "today" ? drawToday(by) : [by[view].length ? h("ul", { class: "rows solid" }, by[view].map((e) => row(e, {
    tag: e.result && e.result.scam === "phishing" ? h("span", { class: "tag bad" }, "Phishing") : null }))) : null].filter(Boolean);
  if (!body.length) {
    body = [h("p", { class: "empty solid" }, !S.emails.length ? "No email yet. Import .eml or .mbox files to start. In Gmail, open an email, then the three dots, then Download message."
      : view === "today" ? "Nothing needs you right now." : "Nothing here.")];
  } else if (view === "today" && left === S.emails.length && S.running) {
    body = [];
  } else if (view === "today" && left === S.emails.length) {
    body = [h("p", { class: "empty solid" }, modelReady() ? `${plural(left, "email")} waiting. Press Sort to see what needs you.` : "Choose a model at the top to start sorting.")];
  }
  $("#list").replaceChildren(...body);
  if (focus) { const b = $(`.mailrow[data-id="${focus}"]`); if (b) b.focus({ preventScroll: true }); }
  for (const b of $("#box").children) b.setAttribute("aria-pressed", String(b.dataset.box === box));
  $("#demo-setup").hidden = !S.demo;
  $("#mine-setup").hidden = S.demo;
  drawDelete();
  $("#demo-restore").disabled = !S.saved_run;
  drawReader();
}

function verdict(e) {
  const r = e.result;
  if (!r) return h("div", { class: "verdict c-unsorted" }, h("h3", {}, e.error || (S.current === e.id ? "Reading this email…" : "Not sorted yet")));
  const a = r.action;
  const head = r.scam === "phishing" ? "Blocked: this looks like phishing" : r.scam === "suspicious" ? "Be careful with this one" : a ? a.task : LABEL[r.category];
  return h("div", { class: "verdict c-" + (r.scam === "phishing" ? "spam" : r.scam === "suspicious" ? "action" : r.category) },
    h("h3", {}, head),
    a ? h("p", {}, (r.scam === "suspicious" ? "It asks: " + a.task + ". " : "") + (a.due ? "Due " + fmtDay(day(a.due)) : "No due date") + (a.from ? " · asked by " + a.from : "")) : null,
    r.reason ? h("p", {}, r.reason) : null,
    h("small", {}, `${LABEL[r.category]} · ${r.model} · ${r.seconds.toFixed(1)} s`));
}
let readerKey = "";
function drawReader() {
  const box = $("#reader"), e = S.emails.find((x) => x.id === open);
  const key = e ? JSON.stringify([e.id, e.result, e.error, S.current === e.id, S.running]) : "";
  if (key === readerKey && box.childElementCount) return;
  readerKey = key;
  box.classList.toggle("open", !!e);
  if (!e) { box.replaceChildren(h("p", { class: "hint" }, "Choose an email to read it here.")); return; }
  box.replaceChildren(...[
    h("button", { class: "btn2 goback", type: "button", onclick: close }, "← Back"),
    h("h2", {}, e.subject || "(no subject)"),
    h("p", { class: "meta" }, (e.from_name ? e.from_name + " · " : "") + e.from, h("br"), sentAt(e),
      e.attachments ? [h("br"), "Attached: " + e.attachments.join(", ")] : null),
    verdict(e),
    e.link_sites ? h("p", { class: "sites" }, "Links in this email mention: ", h("strong", {}, e.link_sites.join(", ")), ". Links are shown as plain text.") : null,
    h("div", { class: "text" }, e.text),
    e.truncated ? h("p", { class: "hint" }, "This email is long. Only its first part is shown and was read by the model.") : null,
    h("button", { class: "btn2", type: "button", disabled: S.running || !modelReady(), onclick: act(() => mail("sort", { id: e.id })) }, e.result ? "Read again" : "Read this email")].filter(Boolean));
}
function show(id) { open = id; draw(); const r = $("#reader"); r.scrollTop = 0; if (getComputedStyle($(".goback")).display !== "none") r.focus(); }
function close() { const id = open; open = null; draw(); const b = $(`.mailrow[data-id="${id}"]`); if (b) b.focus(); }
function go(v) { view = v; draw(); $("#main").scrollTop = 0; }

async function refresh() {
  const from = box, s = await mail("state");
  if (from !== box) return; // switched while waiting
  S = s;
  run = track();
  draw();
  run.news = [];
}
// Each mailbox has its own line for news from the app.
function listen() {
  if (live) live.close();
  live = new EventSource(`/inbox/api/${box}/events`);
  live.onmessage = act(refresh);
  let lost = false;
  live.onerror = () => { if (!lost) toast("Lost touch with the app. Is it still running?"); lost = true; };
  live.onopen = () => { lost = false; };
}

$("#sort").addEventListener("click", act(() => mail(S.running ? "stop" : "sort", {})));
$("#files").addEventListener("change", act(async (ev) => {
  const f = new FormData(), box = $("#files");
  for (const x of ev.target.files) f.append("files", x, x.name);
  ev.target.value = "";
  box.disabled = true;
  toast("Reading the file…", true);
  let r;
  try { r = await mail(`import?newest=${$("#newest").value}&spam=${$("#spam").checked ? 1 : 0}`, f); } finally { box.disabled = false; }
  const names = { sent: "sent by you", drafts: "drafts", spam: "in Spam", trash: "in Trash", chats: "chats" };
  const left = Object.keys(names).filter((k) => r.skipped[k]).map((k) => `${r.skipped[k]} ${names[k]}`).join(", ");
  const said = [`${plural(r.added, "email")} added.`, r.known && `${r.known} already here.`, r.older && `${r.older} older left out.`,
    left && `Left out: ${left}.`, r.broken && `${r.broken} couldn't be read.`, r.problems.length && `Skipped: ${r.problems.join("; ")}.`].filter(Boolean).join(" ");
  const nothing = left && !r.added && !r.known;
  $("#imported").textContent = nothing ? `${said} This file has no received mail to sort. ${r.skipped.spam ? "To take the spam, tick “Include Gmail's Spam” above and import it again." : "In Google Takeout, choose the Inbox label for Mail."}` : "";
  $("#imported").hidden = !nothing;
  toast(nothing ? "No emails added." : said);
}));
$("#demo-save").addEventListener("click", act(async () => { await mail("save", {}); toast("Run saved."); }));
$("#demo-restore").addEventListener("click", act(async () => { await mail("restore", { live: 6 }); toast("Saved run restored. 6 emails are left to sort live."); }));
// Reset asks once more, because sorting a big inbox again takes a while.
let sure = 0;
function unsure() { clearTimeout(sure); sure = 0; drawReset(); }
function drawReset() {
  const n = S.emails.filter((e) => e.result || e.error).length, b = $("#reset");
  b.hidden = S.running || !n;
  b.textContent = sure ? `Clear ${plural(n, "result")}?` : "Reset";
  b.classList.toggle("sure", !!sure);
}
$("#reset").addEventListener("click", act(async () => {
  if (!sure) { sure = setTimeout(unsure, 5000); drawReset(); return; }
  unsure();
  await mail("reset", {});
  await refresh();
  $("#sort").focus();
  toast("Results cleared. Your emails are still here.");
}));
let sureDelete = 0;
function drawDelete() {
  const b = $("#delete"), n = S.emails.length;
  b.hidden = !n;
  b.textContent = sureDelete ? `Delete ${plural(n, "email")} for good?` : "Delete all my mail here";
  b.classList.toggle("sure", !!sureDelete);
}
$("#delete").addEventListener("click", act(async () => {
  if (!sureDelete) { sureDelete = setTimeout(() => { sureDelete = 0; drawDelete(); }, 5000); drawDelete(); return; }
  clearTimeout(sureDelete); sureDelete = 0;
  open = null;
  await mail("delete", {});
  await refresh();
  toast("Deleted from this app. The files you imported are untouched.");
}));
$("#box").addEventListener("click", act(async (ev) => {
  const b = ev.target.closest("button");
  if (!b || b.dataset.box === box) return;
  box = b.dataset.box;
  keep.set("box", box);
  clearTimeout(sure); clearTimeout(sureDelete);
  sure = sureDelete = 0; open = null; view = "today";
  landed.clear(); bumped.clear();
  Object.assign(runner, { no: 0, seen: 0, watched: false, reading: "", ended: 0 });
  await refresh();
  listen();
}));
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && open) close(); });
document.addEventListener("model", () => refresh().catch(() => {}));
refresh().then(listen).catch((e) => toast(e.message));
}
