"use strict";
{
  let group = "";
  const tiles = [...document.querySelectorAll(".tile")], find = $("#find"), groups = $("#groups");
  const draw = () => {
    const q = find.value.trim().toLowerCase();
    let n = 0;
    for (const t of tiles) { t.hidden = !((!group || t.dataset.group === group) && t.dataset.search.includes(q)); n += !t.hidden; }
    $("#none").hidden = n > 0;
  };
  find.addEventListener("input", draw);
  groups.addEventListener("click", (e) => {
    const b = e.target.closest("button");
    if (!b) return;
    group = b.dataset.group;
    for (const x of groups.children) x.setAttribute("aria-pressed", x === b);
    draw();
  });
}
