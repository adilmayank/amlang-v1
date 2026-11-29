(function () {
  var ide = document.getElementById("ide");
  var center = document.getElementById("center");
  function wide() { return matchMedia("(min-width: 761px)").matches; }
  function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }
  function saved(key, prop) {
    try { var v = localStorage.getItem(key); if (v) ide.style.setProperty(prop, v); } catch (e) {}
  }
  function save(key, v) { try { localStorage.setItem(key, v); } catch (e) {} }
  saved("amlang-inspector-w", "--inspector-w");
  saved("amlang-output-h", "--output-h");

  function setInspector(px) {
    var total = ide.clientWidth;
    var v = clamp(px, 280, total - 220 - 300) + "px";
    ide.style.setProperty("--inspector-w", v); save("amlang-inspector-w", v);
  }
  function setOutput(px) {
    var total = center.clientHeight;
    var v = clamp(px, 90, total - 140 - 6) + "px";
    ide.style.setProperty("--output-h", v); save("amlang-output-h", v);
  }
  function drag(handle, onMove) {
    handle.addEventListener("pointerdown", function (e) {
      if (!wide()) return;
      handle.setPointerCapture(e.pointerId);
      handle.classList.add("dragging");
      document.body.style.userSelect = "none";
    });
    handle.addEventListener("pointermove", function (e) {
      if (handle.classList.contains("dragging")) onMove(e);
    });
    function end() { handle.classList.remove("dragging"); document.body.style.userSelect = ""; }
    handle.addEventListener("pointerup", end);
    handle.addEventListener("pointercancel", end);
  }
  var vSplit = document.getElementById("split-inspector");
  var hSplit = document.getElementById("split-output");
  drag(vSplit, function (e) { setInspector(ide.getBoundingClientRect().right - e.clientX); });
  drag(hSplit, function (e) { setOutput(center.getBoundingClientRect().bottom - e.clientY); });
  vSplit.addEventListener("keydown", function (e) {
    var w = document.querySelector(".inspector").getBoundingClientRect().width;
    if (e.key === "ArrowLeft") { setInspector(w + 24); e.preventDefault(); }
    if (e.key === "ArrowRight") { setInspector(w - 24); e.preventDefault(); }
  });
  hSplit.addEventListener("keydown", function (e) {
    var h = document.querySelector(".output-panel").getBoundingClientRect().height;
    if (e.key === "ArrowUp") { setOutput(h + 24); e.preventDefault(); }
    if (e.key === "ArrowDown") { setOutput(h - 24); e.preventDefault(); }
  });
})();
