(function () {
  var root = document.documentElement;
  var button = document.getElementById("theme-toggle");
  function current() { return root.dataset.theme === "light" ? "light" : "dark"; }
  function render() {
    var next = current() === "light" ? "dark" : "light";
    button.textContent = next === "light" ? "☀ Light" : "☾ Dark";
    button.setAttribute("aria-label", "Switch to " + next + " theme");
  }
  button.addEventListener("click", function () {
    var next = current() === "light" ? "dark" : "light";
    root.dataset.theme = next;
    try { localStorage.setItem("amlang-theme", next); } catch (e) {}
    render();
  });
  render();
})();
