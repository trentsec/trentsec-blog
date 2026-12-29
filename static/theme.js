// Light/dark switch. Loaded synchronously in <head> so a stored choice applies
// before the first paint. With no choice, CSS follows the system setting.
(function () {
  "use strict";
  var root = document.documentElement;
  var system = matchMedia("(prefers-color-scheme: dark)");
  var choice = null;
  var button = null;

  function apply() {
    // Storage can be blocked; the choice then lasts for this page only.
    try {
      var stored = localStorage.getItem("theme");
      if (stored === "light" || stored === "dark") choice = stored;
    } catch (e) {}
    if (choice) root.dataset.theme = choice;
    show();
  }

  function dark() {
    return choice ? choice === "dark" : system.matches;
  }

  function show() {
    if (!button) return;
    button.setAttribute("aria-checked", String(dark()));
    button.querySelector(".switch-label").textContent = dark() ? "Dark" : "Light";
  }

  apply();
  system.addEventListener("change", show);
  // A page restored by Back, or another open tab, may be out of date.
  addEventListener("pageshow", apply);
  addEventListener("storage", apply);

  document.addEventListener("DOMContentLoaded", function () {
    button = document.querySelector(".theme-switch");
    if (!button) return;
    button.addEventListener("click", function () {
      choice = dark() ? "light" : "dark";
      root.dataset.theme = choice;
      try { localStorage.setItem("theme", choice); } catch (e) {}
      show();
    });
    show();
    button.hidden = false;
  });
})();
