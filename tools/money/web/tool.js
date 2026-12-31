"use strict";
{
  const GROUPS = ["Food and drinks", "Shopping", "Home and bills", "Travel", "Fun", "Health", "People", "Cash", "Bank fees", "Other"];
  let files = [], st = null, job = null, only = "", opening = false;
  const group = {}, turned = {}; // what the model or the person chose: payee → group, payment → in or out
  const id = (p) => `${p.date}|${p.cents}|${p.payee}`;
  const isIn = (p) => turned[id(p)] ?? p.in;
  const groupOf = (p) => group[p.key] || "";
  function money(cents, round) {
    const v = cents / 100, digits = round ? 0 : 2, opt = { minimumFractionDigits: digits, maximumFractionDigits: digits };
    return v.toLocaleString("en-GB", st.currency ? { style: "currency", currency: st.currency, currencyDisplay: "narrowSymbol", ...opt } : opt);
  }
  const day = (d, opt = { day: "numeric", month: "short" }) => new Date(d + "T12:00").toLocaleDateString("en-GB", opt);
  const sum = (list) => list.reduce((n, p) => n + p.cents, 0);
  const most = (map) => Object.entries(map).sort((a, b) => b[1] - a[1])[0];

  function ready() {
    const left = st ? new Set(st.payments.filter((p) => !isIn(p) && !groupOf(p)).map((p) => p.key)).size : 0;
    $("#sort").textContent = job ? "Stop" : "Sort into groups";
    $("#sort").hidden = !job && !left;
    $("#sort").disabled = !job && !modelReady();
  }

  function draw() {
    $("#empty").hidden = !!st; $("#result").hidden = !st;
    if (!st) return;
    const all = st.payments, out = all.filter((p) => !isIn(p)), into = all.filter(isIn), spent = sum(out), left = sum(into) - spent;
    $("#totals").replaceChildren(...[["Money out", spent], ["Money in", sum(into)], [left < 0 ? "Spent more than came in" : "Left over", Math.abs(left)]].map(([k, v]) => h("div", {}, h("dt", {}, k), h("dd", {}, money(v)))));
    $("#source").textContent = `${plural(all.length, "payment")}, ${day(all[0].date, { day: "numeric", month: "long", year: "numeric" })} to ${day(all.at(-1).date, { day: "numeric", month: "long", year: "numeric" })}${files.length > 1 ? `, from ${files.length} files` : ""}${st.twice ? `. ${plural(st.twice, "payment")} left out, because two files have ${st.twice === 1 ? "it" : "them"}` : ""}`;
    const unsure = all.filter((p) => !p.sure && turned[id(p)] === undefined).length;
    $("#unsure").hidden = !unsure;
    $("#unsure").textContent = `For ${plural(unsure, "payment")} the balance doesn't prove whether money came in or went out. ${unsure === 1 ? "It has" : "They have"} the label “Check”.`;

    // groups
    const by = {};
    for (const p of out) by[groupOf(p)] = (by[groupOf(p)] || 0) + p.cents;
    const list = Object.entries(by).sort((a, b) => b[1] - a[1]), top = list.length ? list[0][1] : 1;
    $("#bars").replaceChildren(...list.map(([g, v]) => {
      const i = h("i", {});
      i.style.width = `${Math.max(1, v / top * 100)}%`;
      return h("li", {}, h("button", { type: "button", "aria-pressed": String(only === (g || "-")), onclick: () => { only = only === (g || "-") ? "" : g || "-"; draw(); } },
        h("span", {}, g || "Not sorted yet"), h("b", {}, money(v)), h("span", { class: "fill" + (g ? "" : " none") }, i), h("small", {}, v / spent < .01 ? "<1%" : `${Math.round(v / spent * 100)}%`)));
    }));

    // months
    const months = {};
    for (let [y, m] = all[0].date.split("-").map(Number); `${y}-${String(m).padStart(2, "0")}` <= all.at(-1).date.slice(0, 7); m === 12 ? (y++, m = 1) : m++) months[`${y}-${String(m).padStart(2, "0")}`] = 0;
    for (const p of out) months[p.date.slice(0, 7)] += p.cents;
    const cols = Object.entries(months).slice(-12), high = Math.max(1, ...cols.map(([, v]) => v));
    $("#monthbox").hidden = cols.length < 2;
    $("#months").setAttribute("aria-label", cols.map(([m, v]) => `${day(m + "-01", { month: "long" })} ${money(v)}`).join(", "));
    $("#months").replaceChildren(...cols.map(([m, v]) => { const i = h("i", {}); i.style.height = `${Math.max(1, v / high * 100)}%`; return h("div", { title: money(v) }, h("b", {}, money(v, true)), h("span", {}, i), h("small", {}, day(m + "-01", { month: "short" }))); }));

    // good to know
    const times = {}, dates = {}, week = {}, name = {};
    for (const p of out) { times[p.key] = (times[p.key] || 0) + 1; name[p.key] ??= p.payee; if (!p.repeats) { dates[p.date] = (dates[p.date] || 0) + p.cents; const w = day(p.date, { weekday: "long" }); week[w] = (week[w] || 0) + p.cents; } }
    const fun = [], often = most(times), big = most(dates), busy = most(week);
    if (often && often[1] > 2) fun.push([`${often[1]} times ${name[often[0]]}`, `They must know you by now. Together it was ${money(sum(out.filter((p) => p.key === often[0])))}.`]);
    if (big && Object.keys(dates).length > 2) fun.push([`${day(big[0], { day: "numeric", month: "long" })} was the most expensive day`, `${money(big[1])} went out, without the monthly bills.`]);
    if (busy && Object.keys(week).length > 3) fun.push([`${busy[0]} is your spending day`, `${money(busy[1])} in total, without the monthly bills.`]);
    $("#funbox").hidden = !fun.length;
    $("#fun").replaceChildren(...fun.map(([a, b]) => h("li", {}, h("b", {}, a), h("span", {}, b))));

    // comes back every month
    const again = {};
    for (const p of out) if (p.repeats) again[p.key] = p; // the newest one counts
    const bills = Object.values(again).sort((a, b) => b.cents - a.cents);
    $("#repeatbox").hidden = !bills.length;
    $("#repeats").replaceChildren(...bills.map((p) => h("li", {}, h("span", {}, p.payee), h("b", {}, money(p.cents)))), h("li", { class: "sum" }, h("span", {}, "Together each month"), h("b", {}, money(sum(bills)))));

    // payments
    const shown = !only ? all : out.filter((p) => (groupOf(p) || "-") === only);
    $("#listname").textContent = !only ? "All payments" : `${only === "-" ? "Not sorted yet" : only}: ${plural(shown.length, "payment")}`;
    $("#all").hidden = !only;
    $("#rows").replaceChildren(...shown.map((p) => h("tr", {}, h("td", {}, day(p.date)), h("td", {}, p.payee, !p.sure && turned[id(p)] === undefined ? h("span", { class: "check" }, "Check") : null),
      h("td", {}, isIn(p) ? h("span", { class: "quiet" }, "Money in") : pick(p)),
      h("td", { class: "num" }, h("button", { type: "button", class: isIn(p) ? "in" : "", title: isIn(p) ? "This was money out" : "This was money in", onclick: () => { turned[id(p)] = !isIn(p); draw(); } }, (isIn(p) ? "+" : "−") + money(p.cents))))));
    ready();
  }
  function pick(p) {
    const s = h("select", { "aria-label": `Group of ${p.payee}`, onchange: (ev) => { group[p.key] = ev.target.value; draw(); } }, groupOf(p) ? null : h("option", { value: "" }, "Not sorted"), GROUPS.map((g) => h("option", { value: g }, g)));
    s.value = groupOf(p);
    return s;
  }

  async function sort() {
    if (job) { job.abort(); return; }
    const todo = new Map();
    for (const p of st.payments) if (!isIn(p) && !groupOf(p) && !todo.has(p.key)) todo.set(p.key, p.payee);
    if (!todo.size) return;
    const mine = job = new AbortController(), part = h("span", {}), secs = h("span", { class: "quiet" });
    $("#busy").replaceChildren(`Sorting ${plural(todo.size, "payee")}`, part, secs);
    $("#busy").hidden = false;
    ready();
    const stop = clock(secs);
    try {
      const r = await apiStream("sort", { payees: [...todo.values()] }, mine.signal, (p) => { part.textContent = p.total > 1 ? `part ${p.part + 1} of ${p.total}` : ""; });
      [...todo.keys()].forEach((k, i) => { group[k] ||= r.groups[i]; });
    } catch (e) { if (e.name !== "AbortError") toast(e.message); }
    finally { stop(); if (job === mine) job = null; $("#busy").hidden = true; only = ""; draw(); ready(); }
  }

  async function open(list) {
    if (opening) { toast("Wait until the other file is read."); return; }
    if (job) job.abort();
    opening = true;
    const bad = [];
    for (const file of list) {
      toast(`Reading ${file.name}…`, true);
      try {
        if (!/\.pdf$/i.test(file.name)) throw new Error("My Money reads PDF statements only.");
        const f = await readFile(file, { scan: false }), more = [...files, { name: f.name, pages: f.pages }];
        await api("read", { files: [more.at(-1)] }); // each file must be a statement
        st = await api("read", { files: more });
        files = more; only = "";
        draw();
      } catch (e) { bad.push(list.length > 1 ? `${file.name}: ${e.message}` : e.message); }
    }
    opening = false;
    toast(bad.join(" "));
    if (st && !bad.length && modelReady()) sort();
  }
  function close() {
    if (job) job.abort();
    files = []; st = null; only = "";
    for (const o of [group, turned]) for (const k of Object.keys(o)) delete o[k];
    draw();
  }

  $("#file").addEventListener("change", (ev) => { const f = [...ev.target.files]; ev.target.value = ""; if (f.length) open(f); });
  $("#sample").addEventListener("click", act(async () => { const b = await (await fetch("sample.pdf")).blob(); close(); await open([new File([b], "sample.pdf")]); }));
  document.addEventListener("dragover", (ev) => ev.preventDefault());
  document.addEventListener("drop", (ev) => { ev.preventDefault(); const f = [...ev.dataTransfer.files]; if (f.length) open(f); });
  $("#sort").addEventListener("click", sort);
  $("#close").addEventListener("click", close);
  $("#all").addEventListener("click", () => { only = ""; draw(); });
  document.addEventListener("model", ready);
  draw();
}
