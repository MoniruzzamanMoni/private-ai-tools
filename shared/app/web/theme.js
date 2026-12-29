// Runs before the page is drawn, so the colours never flash.
(() => {
  let t = "verdure-dark";
  try { t = localStorage.getItem("theme") || t; } catch { /* private window */ }
  const m = /^([a-z-]+)-(light|dark)$/.exec(t) || [0, "verdure", "dark"];
  document.documentElement.dataset.palette = m[1];
  document.documentElement.dataset.theme = m[2];
})();
