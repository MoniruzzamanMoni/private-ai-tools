"use strict";
// The graphs of the test results. Each function returns an element.
const Graphs = (() => {
  function s(tag, props = {}, ...kids) {
    const e = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const [k, v] of Object.entries(props)) if (v != null && v !== false) e.setAttribute(k, v);
    e.append(...kids.flat(Infinity).filter((x) => x != null && x !== false));
    return e;
  }
  // A small text at the mark, for the mouse and for the keyboard.
  const tip = h("div", { class: "g-tip", role: "tooltip", hidden: true });
  function explain(e, text) {
    const show = () => {
      const r = e.getBoundingClientRect();
      tip.textContent = text;
      tip.hidden = false;
      (e.closest("dialog") || document.body).append(tip);
      const w = tip.offsetWidth, up = r.top > tip.offsetHeight + 16;
      tip.style.left = Math.max(8, Math.min(innerWidth - w - 8, r.left + r.width / 2 - w / 2)) + "px";
      tip.style.top = (up ? r.top - tip.offsetHeight - 8 : r.bottom + 8) + "px";
    };
    const hide = () => { tip.hidden = true; };
    e.addEventListener("pointerenter", show); e.addEventListener("pointerleave", hide);
    e.addEventListener("focus", show); e.addEventListener("blur", hide);
    return e;
  }
  const hideTip = () => { tip.hidden = true; };

  function steps(max) { // round numbers from 0 to at least max
    const raw = max / 5, p = 10 ** Math.floor(Math.log10(raw)), one = [1, 2, 2.5, 5, 10].map((x) => x * p).find((x) => x >= raw);
    const out = [];
    for (let i = 0; i <= Math.ceil(max / one - 1e-9); i++) out.push(+(i * one).toFixed(6));
    return out;
  }

  // Score against size or time. points: {name, x, y, tip, off, best}; limit shades what is allowed.
  function scatter({ width, points, unit, label, limit }) {
    const H = 310, L = 46, R = 18, T = 14, B = 46, W = Math.max(280, width);
    const ticks = steps(Math.max(...points.map((p) => p.x)) * 1.08 || 1), max = ticks[ticks.length - 1];
    const X = (v) => L + (W - L - R) * v / max, Y = (v) => T + (H - T - B) * (1 - v / 100);
    const g = s("svg", { class: "g-plot", width: W, height: H, viewBox: `0 0 ${W} ${H}`, role: "group", "aria-label": `Score against ${label.toLowerCase()}` });
    if (limit != null && limit < max) g.append(s("rect", { class: "g-allowed", x: L, y: T, width: X(limit) - L, height: H - T - B }),
      s("line", { class: "g-limit", x1: X(limit), x2: X(limit), y1: T, y2: H - B }));
    for (const v of [0, 25, 50, 75, 100]) g.append(s("line", { class: "g-grid", x1: L, x2: W - R, y1: Y(v), y2: Y(v) }), s("text", { class: "g-text", x: L - 8, y: Y(v) + 4, "text-anchor": "end" }, v + "%"));
    const every = Math.ceil(ticks.length * 48 / (W - L - R));
    ticks.forEach((v, i) => { if (i % every === 0) g.append(s("text", { class: "g-text", x: X(v), y: H - B + 20, "text-anchor": "middle" }, `${v}${unit}`)); });
    g.append(s("text", { class: "g-text g-axis", x: (L + W - R) / 2, y: H - 6, "text-anchor": "middle" }, label));
    // The line joins the models that no other model beats on both sides.
    const front = points.filter((p) => !points.some((q) => q !== p && q.x <= p.x && q.y >= p.y && (q.x < p.x || q.y > p.y))).sort((a, b) => a.x - b.x || a.y - b.y);
    if (front.length > 1) g.append(s("polyline", { class: "g-front", points: front.map((p) => `${X(p.x)},${Y(p.y)}`).join(" ") }));
    const taken = points.map((p) => [X(p.x) - 9, Y(p.y) - 9, X(p.x) + 9, Y(p.y) + 9]);
    const names = [];
    for (const p of points) {
      const cx = X(p.x), cy = Y(p.y), w = p.name.length * 7.4;
      g.append(explain(s("g", { class: "g-dot" + (p.best ? " best" : "") + (p.off ? " off" : ""), tabindex: "0", role: "img", "aria-label": `${p.name}: ${p.tip}` },
        s("circle", { class: "g-hit", cx, cy, r: 16 }), s("circle", { cx, cy, r: p.best ? 9 : 6 })), `${p.name}: ${p.tip}`));
      // The name goes to the first free side; without one it is left to the text at the mark.
      const spot = [[cx + 14, cy + 5, 0], [cx - 14 - w, cy + 5, 0], [cx - w / 2, cy - 14, 0], [cx - w / 2, cy + 25, 0]].find(([x, y]) => {
        const r = [x, y - 13, x + w, y + 4];
        return r[0] >= L + 2 && r[2] <= W && r[1] >= 0 && r[3] <= H - B && !taken.some((t) => t[0] < r[2] && t[2] > r[0] && t[1] < r[3] && t[3] > r[1]);
      });
      if (spot) { taken.push([spot[0], spot[1] - 13, spot[0] + w, spot[1] + 4]); names.push(s("text", { class: "g-name" + (p.off ? " off" : ""), x: spot[0], y: spot[1] }, p.name)); }
    }
    g.append(...names);
    return g;
  }

  // One shape for one model: the further out, the better at that topic.
  function web(topics, values, label) {
    const W = 320, H = 226, cx = W / 2, cy = 112, r = 70;
    const at = (i, v) => { const a = 2 * Math.PI * i / topics.length - Math.PI / 2; return [cx + r * v * Math.cos(a), cy + r * v * Math.sin(a)]; };
    const ring = (v) => topics.map((_, i) => at(i, v).map((n) => n.toFixed(1)).join(",")).join(" ");
    return s("svg", { class: "g-web", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": `${label}: ${topics.map((t, i) => `${t} ${Math.round(values[i] * 100)}%`).join(", ")}` },
      [.5, 1].map((v) => s("polygon", { class: "g-grid", points: ring(v) })),
      topics.map((_, i) => { const [x, y] = at(i, 1); return s("line", { class: "g-grid", x1: cx, y1: cy, x2: x, y2: y }); }),
      s("polygon", { class: "g-area", points: topics.map((_, i) => at(i, values[i]).join(",")).join(" ") }),
      topics.map((_, i) => { const [x, y] = at(i, values[i]); return s("circle", { class: "g-corner", cx: x, cy: y, r: 4 }); }),
      topics.map((t, i) => { const [x, y] = at(i, 1.17), side = Math.abs(x - cx) < 12 ? "middle" : x > cx ? "start" : "end";
        const words = t.split(" "), two = side !== "middle" && words.length > 1, half = Math.ceil(words.length / 2);
        return s("text", { class: "g-text", x, y: y + (side === "middle" ? (y < cy ? -2 : 10) : two ? -3 : 4), "text-anchor": side }, two ? [s("tspan", { x }, words.slice(0, half).join(" ")), s("tspan", { x, dy: 14 }, words.slice(half).join(" "))] : t); }));
  }

  // rows: {name, cells: [{right, total}]}. The numbers stay readable on every colour: see tint.
  function heat(topics, rows) {
    return h("div", { class: "g-scroll" }, h("table", { class: "g-heat" }, h("thead", {}, h("tr", {}, h("td"), topics.map((t) => h("th", { scope: "col" }, t)))),
      h("tbody", {}, rows.map((r) => h("tr", {}, h("th", { scope: "row" }, r.name), r.cells.map((c, i) => {
        if (!c.total) return h("td", { class: "none" }, "–");
        const v = c.right / c.total, td = explain(h("td", {}, String(Math.round(100 * v))), `${r.name}, ${topics[i]}: ${c.right} of ${c.total} right`);
        td.style.setProperty("--v", Math.round(6 + 94 * v) + "%");
        return td;
      }))))));
  }
  function tint(root) { // black or white numbers, whichever is easier to read
    for (const td of root.querySelectorAll(".g-heat tbody td:not(.none)")) {
      const c = getComputedStyle(td).backgroundColor, n = c.match(/[\d.]+/g).slice(0, 3).map((x) => c.startsWith("color") ? +x : x / 255);
      const [r, g, b] = n.map((x) => x <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4);
      td.classList.toggle("dark", .2126 * r + .7152 * g + .0722 * b > .18);
    }
  }

  // The range the true score is probably in (95%, Wilson), in percent.
  function range(right, total) {
    const z = 1.96, p = right / total, d = 1 + z * z / total, m = (p + z * z / (2 * total)) / d, w = z * Math.sqrt(p * (1 - p) / total + z * z / (4 * total * total)) / d;
    return [Math.max(0, Math.round(100 * (m - w))), Math.min(100, Math.round(100 * (m + w)))];
  }
  return { scatter, web, heat, tint, range, hideTip };
})();
